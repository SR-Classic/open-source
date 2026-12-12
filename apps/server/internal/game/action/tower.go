/*
===========================================================================

tower.go - the Tower of Death: one player's climb in his own arena

Port-only, not native (SRO_SR_CLASSIC_TOWER, off by
default). The pure programme and the floor table live in game/tower; this
adapter owns what touches the world: the admission from the lobby's card,
the player's own arena world, the monsters of each floor, the state the
player's display reads, and the way home.

A climb is entered from the lobby (classicmenu_battleground.go), never from
an NPC. The player gets a solo world of the arena hall, the floors' monsters
come in as he kills (game/tower/run.go) at the strength the table gives the
floor (HP and damage percent, carried by each spawn: monster.NestRow), and
every one of them is his opponent from the moment it stands. Every fifth
floor is closed by a boss, one of the uniques the table names, and followed
by a rest at which the player goes on or leaves (0x7FE5). Power-ups lie on
the floor as in the Survival Arena (tower_powers.go). The monsters pay
nothing: no experience, no gold, no drop (reward_group.go asks
towerPopulation). A death inside costs nothing either and ends the climb;
so does the floor's clock running out. The player is then alive in the
town he came from, and is paid for the last fifth floor he passed
(tower_rewards.go).

An account has a few climbs a day (tunables.TowerDailyClimbs, three unless
the operator says otherwise), counted per UTC day. The count is kept in
memory (towerRuntime.climbs), not in the store: a persisted field is a new
store schema, and the tower's stored fields (this count, the best floor,
the ranking) are to come as one schema step with the ranking's stage. Until
then a restart of the GameWorld gives every account its day's climbs back.

Run fields are read and written only under their division's operation
lock, as the Survival Arena's are.

===========================================================================
*/
package action

import (
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/tower"
	"opensro.online/server/internal/game/tunables"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

// The pace of the adapter, in milliseconds.
const (
	// towerTickMs is how often one climb is looked at.
	towerTickMs = 100
	// towerStateMs is how often an unchanged state is sent again, so the
	// client's clock never drifts far from the server's.
	towerStateMs = 1000
)

// The place of a climb. Port-only venue: the arena hall the Survival Arena
// uses (region 25580, centre 960/960), in a solo world of its own.
const (
	towerRegion  = 25580
	towerCentreX = 960
	towerCentreZ = 960
)

// towerWorlds are the solo world definitions a climb may open: one player
// each, a hundred layers each (v1150_gameworld.tsv rows 30 and 31).
var towerWorlds = [2]instance.DefinitionID{30, 31}

// The spawn rings around the arena's centre: a monster stands on one of
// four rings between the inner radius and the inner radius plus three
// steps, so at most 120 units from the centre. Around
// the player (80 to 230 units from him) a monster sometimes stood inside a
// pillar of the hall, where nothing could hit it; the middle of the hall
// is free.
const (
	towerSpawnAttempts = 8
	towerSpawnRadius   = 30
	towerSpawnStep     = 30
	towerSpawnSteps    = 4
	// towerSpawnTurn is the golden angle, so successive monsters fan out.
	towerSpawnTurn = 2.399963
)

// The game's own event notice (v1.150 0x3058, handler 7508C0): kind 5 with a
// reference id is "a unique has appeared" (simulation/uniquenotices.go).
const (
	towerOpEventNotice        uint16 = 0x3058
	towerNoticeUniqueAppeared uint8  = 5
	towerNoticeBytes                 = 5
)

// The words of a climb.
const (
	towerTitle          = "Tower of Death"
	towerRefuseState    = towerTitle + ": enter alive, outside another event."
	towerRefuseBusy     = towerTitle + ": close your stall, exchange or storage first."
	towerRefuseVenue    = towerTitle + ": the tower is not reachable right now."
	towerRefuseFull     = towerTitle + ": every tower is occupied. Try again shortly."
	towerRefuseEntry    = towerTitle + ": the way in failed. Try again."
	towerRefuseClimbs   = towerTitle + ": your account has used all %d climbs for today (UTC)."
	towerWelcome        = towerTitle + ": clear each floor before its time runs out. Climb %d of %d today."
	towerFloorCleared   = "Floor %d cleared!"
	towerBossComes      = "Floor %d: the boss appears!"
	towerRest           = "Floor %d cleared! Continue or leave with your reward."
	towerEndedLeft      = towerTitle + ": you left after floor %d."
	towerEndedDeath     = towerTitle + ": you fell on floor %d."
	towerEndedTime      = towerTitle + ": time ran out on floor %d."
	towerEndedTop       = towerTitle + ": you cleared floor %d."
	towerNoScrollsInRun = "Resurrection scrolls cannot be used in the " + towerTitle + "."
)

/*
================
towerRuntime

The mode's state: the floor table, the monsters it names and the climbs
that run now, by player and by arena world.
================
*/
type towerRuntime struct {
	floors  *tower.Tower
	refs    map[string]monster.MonsterRef
	resolve func(*enterworld.Character, simulation.Spawn) (simulation.Spawn, bool)
	runs    sync.Map
	byWorld sync.Map
	// powerupItem is the item a power-up lies on the floor as; "" is the
	// arena's egg.
	powerupItem string
	// rewards is what a secured floor pays; nil pays nothing. results are
	// the finished climbs whose last state is still sent (tower_rewards.go).
	rewards *tower.Rewards
	results sync.Map
	// records are the best floors and the kills of all climbs, per
	// character (tower_records.go); nil remembers nothing.
	records *tower.Records
	// climbs is each account's count of today's climbs, under climbsMu:
	// accounts reach across divisions, whose locks do not cover each other.
	climbsMu sync.Mutex
	climbs   map[string]towerClimbs
}

// towerClimbs is one account's climbs of one UTC day (tower.Day).
type towerClimbs struct {
	day   int32
	count uint8
}

/*
================
towerRun

One climb: whose it is, the arena world it holds and its programme.
================
*/
type towerRun struct {
	division, name string
	lease          instance.Lease
	center         simulation.Spawn
	program        tower.Run
	// sequence numbers the climb's spawns, for their place on the ring.
	sequence int
	nextTick int64
	// sent is the last state pushed and sentAt when, so an unchanged state
	// is repeated only on its clock.
	sent   tower.State
	sentAt int64
	// powers carries the climb's power-ups (tower_powers.go).
	powers *sookArenaRun
	// reward is what the climb pays when it ends, rolled when rewardFor, the
	// fifth floor it stands for, was passed; preview and references are the
	// same items as the player's display draws them (tower_rewards.go).
	reward     []inventory.Item
	rewardFor  int
	preview    []tower.RewardLine
	references []wire.Frame
	// best is the character's highest floor ever, as the records know it;
	// record holds a notice for everyone that the tick has yet to send.
	best   int
	record []simulation.DivisionFrames
}

/*
================
Runtime.ConfigureTower

Called once at startup, after monster and navigation wiring. Off never
reads the table. On, the table is checked against the monsters the shard
can create, so a floor never names one that cannot stand. stateDir is the
shard's authority directory, in which the tower keeps its records; ""
keeps them in memory only.
================
*/
func (rt *Runtime) ConfigureTower(dir, stateDir string) error {
	enabled, err := tower.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	if rt.Monsters == nil {
		return fmt.Errorf("%s is on but the shard runs no monsters", tower.EnvTower)
	}
	authority, ok := rt.deps.(interface {
		ResolvePublicEventSpawn(*enterworld.Character, simulation.Spawn) (simulation.Spawn, bool)
	})
	if !ok {
		return fmt.Errorf("%s is on but the shard has no event navigation", tower.EnvTower)
	}
	refs := map[string]monster.MonsterRef{}
	for _, ref := range rt.Monsters.CreatableRefs() {
		refs[ref.Codename] = ref
	}
	floors, err := tower.Load(dir, tower.Sources{Monster: func(codename string) bool {
		ref, known := refs[codename]
		return known && ref.MaxHP != 0
	}}, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rewards, err := tower.LoadRewards(dir, tower.RewardSources{Item: func(codename string) bool {
		ref, known := rt.deps.ItemReferences().ItemRefByCodename(codename)
		return known && ref != nil
	}}, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	if rewards == nil {
		log.Warnf("tower: no %s, so a climb pays nothing", tower.RewardTableFile)
	}
	recordsDir := ""
	if stateDir != "" {
		recordsDir = filepath.Join(stateDir, towerRecordsDir)
	}
	records, err := tower.OpenRecords(recordsDir)
	if err != nil {
		return err
	}
	rt.tower = &towerRuntime{floors: floors, refs: refs, resolve: authority.ResolvePublicEventSpawn, rewards: rewards, records: records}
	// The tower's power-ups lie on the floor as the shard's own item when it
	// is installed, as the arena's egg otherwise (tower_powers.go).
	if ref, found := rt.deps.ItemReferences().ItemRefByCodename(towerPowerupItem); found && ref != nil {
		rt.tower.powerupItem = towerPowerupItem
	}
	return nil
}

/*
================
Runtime.TowerOpen

Whether the shard runs the tower.
================
*/
func (rt *Runtime) TowerOpen() bool {
	return rt.tower != nil
}

/*
================
Runtime.towerRunOf

The climb c is inside, or nil. A stale world id never names a later
climb's world: the lease must still be the run's.
================
*/
func (rt *Runtime) towerRunOf(division string, c *enterworld.Character) *towerRun {
	if rt.tower == nil || c == nil {
		return nil
	}
	value, ok := rt.tower.runs.Load(simulation.WorldKey(division, c.Name))
	if !ok {
		return nil
	}
	run := value.(*towerRun)
	if uint32(run.lease.ID) != domain.CharacterWorldInstance(c) {
		return nil
	}
	lease, live := rt.Monsters.PopulationLease(division, run.lease.ID)
	if !live || lease != run.lease {
		return nil
	}
	return run
}

/*
================
Runtime.towerPopulation

The climb whose arena world this lease is, or nil: how a monster's death
finds the climb it belongs to.
================
*/
func (rt *Runtime) towerPopulation(division string, lease instance.Lease) *towerRun {
	if rt.tower == nil {
		return nil
	}
	value, ok := rt.tower.byWorld.Load(instanceWorldKey{division, lease.ID})
	if !ok {
		return nil
	}
	run := value.(*towerRun)
	if run.lease != lease {
		return nil
	}
	return run
}

/*
================
Runtime.enterTower

The admission of a climb, from the lobby's card. The card's own rules
(town, level, no job suit, no cape, on foot, in no other mode) were asked
by the caller, who holds the division lock; here follow the checks of the
way in itself. A refusal is a banner that names the reason.
================
*/
func (rt *Runtime) enterTower(division string, c *enterworld.Character) []wire.Frame {
	refuse := func(text string) []wire.Frame {
		log.WithFields(log.Fields{"character": c.Name, "reason": text}).Info("tower: entry refused")
		return []wire.Frame{sookBanner(text)}
	}
	if rt.tower == nil {
		return nil
	}
	// A way back from an arena that no longer exists would refuse the
	// transfer as "already inside" (teammatch.go found it): in the open
	// world it is stale and taken off.
	rt.deps.Update(c, "tower-stale-anchor", func() bool {
		if c.World == nil || c.World.InstanceReturn == nil || domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
			return false
		}
		c.World.InstanceReturn = nil
		return true
	})
	if !enterworld.CharacterAlive(c) || c.DeletePending || domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance || c.SookArenaActive {
		return refuse(towerRefuseState)
	}
	if rt.Stalls.Keeping(division, c.Name) || rt.Exchanges.Trading(division, c.Name) {
		return refuse(towerRefuseBusy)
	}
	if _, open := rt.Stalls.Visiting(division, c.Name); open {
		return refuse(towerRefuseBusy)
	}
	if _, open := rt.storageSession(division, c.Name); open {
		return refuse(towerRefuseBusy)
	}
	// A spent account is refused before an arena world opens for it.
	limit := towerDailyClimbs()
	if rt.towerClimbsUsed(c) >= uint8(limit) {
		return refuse(fmt.Sprintf(towerRefuseClimbs, limit))
	}
	center, valid := rt.tower.resolve(c, simulation.Spawn{RegionID: towerRegion, X: towerCentreX, Z: towerCentreZ})
	if !valid {
		return refuse(towerRefuseVenue)
	}
	var lease instance.Lease
	for _, definition := range towerWorlds {
		var status instance.Status
		lease, status = rt.OpenInstanceWorld(InstanceOpenRequest{Division: division, Definition: definition})
		if status == instance.Success {
			break
		}
	}
	if lease.Generation == 0 {
		return refuse(towerRefuseFull)
	}
	// The climb is spent before the way in and given back when the way in
	// fails, so of two characters of one account entering together only
	// those the day still covers get in.
	spentDay, used, admitted := rt.tower.spendClimb(c.AccountID, limit, rt.Now())
	if !admitted {
		rt.closeInstanceWorld(division, lease)
		return refuse(fmt.Sprintf(towerRefuseClimbs, limit))
	}
	if status := rt.transferCharacterToInstance(division, c, lease, center); status != instance.Success {
		rt.tower.refundClimb(c.AccountID, spentDay)
		rt.closeInstanceWorld(division, lease)
		return refuse(towerRefuseEntry)
	}
	now := rt.Now().UnixMilli()
	// The result of an earlier climb gives way to the new one.
	rt.tower.results.Delete(simulation.WorldKey(division, c.Name))
	run := &towerRun{division: division, name: c.Name, lease: lease, center: center, program: tower.New(now),
		best: rt.tower.records.Of(towerRecordKey(division, c)).Best}
	run.powers = newTowerPowers(run, c)
	rt.tower.runs.Store(simulation.WorldKey(division, c.Name), run)
	rt.tower.byWorld.Store(instanceWorldKey{division, lease.ID}, run)
	log.WithFields(log.Fields{"character": c.Name}).Info("tower: climb started")
	return append([]wire.Frame{sookBanner(fmt.Sprintf(towerWelcome, used, limit))}, rt.towerStateFrames(run, now, true)...)
}

/*
================
towerDailyClimbs

The climbs an account has per day, as the operator set them.
================
*/
func towerDailyClimbs() int {
	return int(tunables.Current().Int(tunables.TowerDailyClimbs))
}

/*
================
towerRuntime.spendClimb

Spends one of the account's climbs of today against limit: the day it was
spent on and the count after it, or false when the day is used up.
================
*/
func (t *towerRuntime) spendClimb(accountID string, limit int, now time.Time) (int32, uint8, bool) {
	t.climbsMu.Lock()
	defer t.climbsMu.Unlock()
	record := t.climbs[accountID]
	day, count, ok := tower.AdmitClimb(record.day, record.count, limit, now)
	if !ok {
		return 0, 0, false
	}
	if t.climbs == nil {
		t.climbs = map[string]towerClimbs{}
	}
	t.climbs[accountID] = towerClimbs{day: day, count: count}
	return day, count, true
}

/*
================
towerRuntime.refundClimb

Gives back the climb spent on spentDay, when the way in failed after it.
================
*/
func (t *towerRuntime) refundClimb(accountID string, spentDay int32) {
	t.climbsMu.Lock()
	defer t.climbsMu.Unlock()
	record := t.climbs[accountID]
	record.count = tower.RefundClimb(record.day, record.count, spentDay)
	t.climbs[accountID] = record
}

/*
================
Runtime.towerClimbsUsed

The climbs the character's account has spent today.
================
*/
func (rt *Runtime) towerClimbsUsed(c *enterworld.Character) uint8 {
	rt.tower.climbsMu.Lock()
	defer rt.tower.climbsMu.Unlock()
	record := rt.tower.climbs[c.AccountID]
	return tower.ClimbsUsed(record.day, record.count, rt.Now())
}

/*
================
Runtime.HandleTowerChoice

0x7FE5: the player's word at a rest, to go on or to leave. Anything else
(no tower, no climb, no rest, a malformed body) is dropped without a word.
Leaving only marks the climb: its next tick takes the player home.
================
*/
func (rt *Runtime) HandleTowerChoice(division string, character *enterworld.Character, payload []byte) OpResult {
	if character == nil || rt.tower == nil {
		return OpResult{DiagnosticRefusal: "tower: the tower is off"}
	}
	choice, ok := tower.DecodeChoice(payload)
	if !ok {
		return OpResult{DiagnosticRefusal: "tower: malformed choice"}
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, character.Name)
	run := rt.towerRunOf(division, c)
	if run == nil {
		return OpResult{DiagnosticRefusal: "tower: a choice outside a climb"}
	}
	now := rt.Now().UnixMilli()
	if choice == tower.ChoiceLeave {
		if !run.program.Leave() {
			return OpResult{DiagnosticRefusal: "tower: a choice outside a rest"}
		}
		return OpResult{}
	}
	if !run.program.Continue(now) {
		return OpResult{DiagnosticRefusal: "tower: a choice outside a rest"}
	}
	return OpResult{Frames: rt.towerStateFrames(run, now, true)}
}

/*
================
Runtime.towerStateFrames

The climb's state for its player's display, when it changed since the last
one sent or its repeat is due; force sends it regardless.
================
*/
func (rt *Runtime) towerStateFrames(run *towerRun, now int64, force bool) []wire.Frame {
	floor, _ := rt.tower.floors.Floor(run.program.Floor)
	state := run.program.State(now, floor)
	state.Reward = rt.tower.rewards.Summary(state.Secured)
	state.Best = run.best
	changed := state.Floor != run.sent.Floor || state.Kills != run.sent.Kills || state.Passed != run.sent.Passed ||
		state.Boss != run.sent.Boss || (state.BreakMs != 0) != (run.sent.BreakMs != 0)
	if !force && !changed && now-run.sentAt < towerStateMs {
		return nil
	}
	run.sent, run.sentAt = state, now
	if state.BreakMs == 0 && !force {
		return []wire.Frame{{Opcode: tower.OpState, Payload: tower.EncodeState(state)}}
	}
	// At a rest the player sees the items leaving now pays, each with its
	// references ahead of it so its picture and tooltip can be drawn. A
	// forced state carries them too (the floor after a rest): the client
	// keeps them while the secured floor stays, so the player can look at
	// what he has secured during the fight without a frame of this size
	// on every kill.
	state.Rewards = run.preview
	return append(append([]wire.Frame{}, run.references...), wire.Frame{Opcode: tower.OpState, Payload: tower.EncodeState(state)})
}

/*
================
Runtime.advanceTower

One tick over every climb. Each is looked at ten times a second, under its
division's lock; a climb whose player is gone is closed. What it answers
is for everyone: the notice of a fallen record.
================
*/
func (rt *Runtime) advanceTower(now int64) []simulation.DivisionFrames {
	if rt.tower == nil {
		return nil
	}
	var notices []simulation.DivisionFrames
	rt.advanceTowerResults(now)
	rt.tower.runs.Range(func(_, value any) bool {
		run := value.(*towerRun)
		unlock := rt.lockDivision(run.division)
		defer unlock()
		if now < run.nextTick {
			return true
		}
		run.nextTick = now + towerTickMs
		c := rt.findCharacter(run.division, run.name)
		if c == nil || rt.towerRunOf(run.division, c) != run {
			rt.forgetTower(run.division, run.name)
			return true
		}
		if _, present := rt.EntryPopulationLease(run.division, run.name); !present {
			rt.forgetTower(run.division, run.name)
			return true
		}
		rt.towerStep(run, c, now)
		notices, run.record = append(notices, run.record...), nil
		return true
	})
	return notices
}

/*
================
Runtime.towerStep

One look at one climb: the programme's verdict, then what it asks for.
================
*/
func (rt *Runtime) towerStep(run *towerRun, c *enterworld.Character, now int64) {
	floor, known := rt.tower.floors.Floor(run.program.Floor)
	if !known {
		rt.endTower(run, c, tower.EndTop)
		return
	}
	alive := 0
	for _, actor := range rt.Monsters.PopulationInstances(run.division, run.lease, []uint16{run.center.RegionID}) {
		if actor.CurrentHP != 0 {
			alive++
		}
	}
	step := run.program.Advance(now, floor, alive, !enterworld.CharacterAlive(c), rt.tower.floors.Last())
	if step.Ended != tower.Running {
		if step.Cleared != 0 {
			// The table's last floor: passed and over in one step.
			run.record = append(run.record, rt.towerFloorPassed(run, c, step.Cleared, now)...)
			run.best = max(run.best, step.Cleared)
		}
		rt.endTower(run, c, step.Ended)
		return
	}
	var frames []wire.Frame
	if step.Cleared != 0 {
		// A passed floor is written down at once, and a fallen record is
		// told to everyone by the tick (tower_records.go).
		run.record = append(run.record, rt.towerFloorPassed(run, c, step.Cleared, now)...)
		run.best = max(run.best, step.Cleared)
		// A fifth floor just passed has its reward rolled now: what the rest
		// shows is what the climb pays, also for a death on a later floor.
		rt.towerReward(run, c)
	}
	switch {
	case step.Break:
		frames = append(frames, sookBanner(fmt.Sprintf(towerRest, step.Cleared)))
	case step.Cleared != 0:
		frames = append(frames, sookBanner(fmt.Sprintf(towerFloorCleared, step.Cleared)))
	}
	if step.Boss {
		if boss, placed := rt.spawnTowerBoss(run, c, floor, now); placed {
			// The game's own "a unique has appeared" line, to this player only,
			// as the Survival Arena tells its boss (sookarena.go).
			frames = append(frames, sookBanner(fmt.Sprintf(towerBossComes, floor.Number)),
				wire.Frame{Opcode: towerOpEventNotice, Payload: wire.NewWriter(towerNoticeBytes).U8(towerNoticeUniqueAppeared).U32(boss).Payload()})
		} else {
			run.program.UnsendBoss()
		}
	}
	if step.Spawn > 0 {
		placed := 0
		for range step.Spawn {
			if rt.spawnTowerMonster(run, c, floor, now) {
				placed++
			}
		}
		run.program.Unsend(step.Spawn - placed)
	}
	frames = append(frames, rt.tickTowerPowers(run, c, now)...)
	frames = append(frames, rt.towerStateFrames(run, now, step.Cleared != 0 || step.Boss)...)
	if len(frames) > 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(run.division, run.name, frames)
	}
}

/*
================
Runtime.spawnTowerMonster

One monster of the floor, drawn among the floor's codenames, at the floor's
strength. False when no ground point took it.
================
*/
func (rt *Runtime) spawnTowerMonster(run *towerRun, c *enterworld.Character, floor tower.Floor, now int64) bool {
	ref := rt.tower.refs[floor.Monsters[rand.IntN(len(floor.Monsters))]]
	return rt.placeTowerMonster(run, c, ref, uint32(floor.HPPercent), uint32(floor.DamagePercent), now)
}

/*
================
Runtime.spawnTowerBoss

The floor's boss, drawn among the uniques the floor names, at the table's
share of its own health and the floor's damage. Its reference id and
whether it stands.
================
*/
func (rt *Runtime) spawnTowerBoss(run *towerRun, c *enterworld.Character, floor tower.Floor, now int64) (uint32, bool) {
	ref := rt.tower.refs[floor.Boss[rand.IntN(len(floor.Boss))]]
	return ref.RefObjID, rt.placeTowerMonster(run, c, ref, uint32(floor.BossHPPercent), uint32(floor.DamagePercent), now)
}

/*
================
Runtime.placeTowerMonster

One monster of a climb on the rings around the arena's centre, at its
strength, and the player's opponent from the moment it stands, wherever
he is: it runs after him at any distance and does not give him up (the
Tower's rule; in the open world a monster walks behind a
distant target). False when no ground point took it.
================
*/
func (rt *Runtime) placeTowerMonster(run *towerRun, c *enterworld.Character, ref monster.MonsterRef, hpPercent, damagePercent uint32, now int64) bool {
	center := run.center
	run.sequence++
	for attempt := range towerSpawnAttempts {
		angle := float64(run.sequence*7+attempt) * towerSpawnTurn
		radius := float64(towerSpawnRadius + (run.sequence+attempt)%towerSpawnSteps*towerSpawnStep)
		at := center
		at.X += math.Cos(angle) * radius
		at.Z += math.Sin(angle) * radius
		at, valid := rt.tower.resolve(c, at)
		if !valid || at.RegionID != run.center.RegionID {
			continue
		}
		created := rt.Monsters.SpawnGMMonstersTracked(simulation.GMMonsterSpawn{
			Division: run.division, Population: run.lease, RefObjID: ref.RefObjID, Count: 1, Position: at, NowMs: now,
			Arena: true, Relentless: true, HPPercent: hpPercent, DamagePercent: damagePercent,
		})
		if len(created) == 0 {
			continue
		}
		for _, gid := range created {
			rt.commitAggression(run.division, gid, simulation.HostilityEvent{Attacker: enterworld.ObjectIDForCharacter(c), Aggression: 1}, now)
		}
		return true
	}
	return false
}

/*
================
towerResult

The word and the line a finished climb says.
================
*/
func towerResult(end tower.End, run *towerRun) (string, string) {
	switch end {
	case tower.EndDeath:
		return tower.ResultDeath, fmt.Sprintf(towerEndedDeath, run.program.Floor)
	case tower.EndTime:
		return tower.ResultTime, fmt.Sprintf(towerEndedTime, run.program.Floor)
	case tower.EndLeft:
		return tower.ResultLeft, fmt.Sprintf(towerEndedLeft, run.program.Passed)
	}
	return tower.ResultTop, fmt.Sprintf(towerEndedTop, run.program.Passed)
}

/*
================
Runtime.endTower

The end of a climb with its player still inside: he is revived where he
fell, taken back to where he came from, paid, told how far he came, and
only then is the arena world closed. A return that fails leaves the climb as
it is; the next tick ends it again.
================
*/
func (rt *Runtime) endTower(run *towerRun, c *enterworld.Character, end tower.End) {
	now := rt.Now().UnixMilli()
	if !enterworld.CharacterAlive(c) {
		rt.deps.Update(c, "tower-revive", func() bool {
			rt.reviveWhereDead(run.division, c, resurrectionOffer{hp: math.MaxInt32}, now)
			return true
		})
	}
	if rt.returnCharacterFromInstance(run.division, c, rt.handlerDoors()) != instance.Success {
		return
	}
	result, line := towerResult(end, run)
	floor, _ := rt.tower.floors.Floor(run.program.Floor)
	state := run.program.State(now, floor)
	state.Result, state.BreakMs, state.Boss, state.Best = result, 0, false, run.best
	rt.towerClimbFinished(run, c)
	// Back in town he is paid for what the climb secured; the result lists
	// it and is sent again while its window stays.
	state.Rewards = rt.payTowerReward(run, c)
	last := rt.keepTowerResult(run, state, run.references, now)
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(run.division, run.name, append(append(sookPowerEnds(run.powers, now, true), last...), sookBanner(line)))
	}
	log.WithFields(log.Fields{"character": run.name, "result": result, "floor": run.program.Floor,
		"passed": run.program.Passed, "kills": run.program.Kills}).Info("tower: climb finished")
	rt.closeTower(run)
}

/*
================
Runtime.closeTower

Takes the climb off the books and closes its arena world.
================
*/
func (rt *Runtime) closeTower(run *towerRun) {
	rt.tower.runs.CompareAndDelete(simulation.WorldKey(run.division, run.name), run)
	rt.tower.byWorld.CompareAndDelete(instanceWorldKey{run.division, run.lease.ID}, run)
	rt.closeInstanceWorld(run.division, run.lease)
	rt.Ground.RemovePopulation(run.division, grounditem.Population{World: uint32(run.lease.ID), Generation: run.lease.Generation})
}

/*
================
Runtime.forgetTower

The player's session ended, or he is no longer in his arena: the climb is
over without a word. A character still in memory is put back on the point
he entered from, alive, so his next login starts in town; one who is gone
is put back by the login's own recovery (recoverLostInstance).
================
*/
func (rt *Runtime) forgetTower(division, name string) {
	if rt.tower == nil {
		return
	}
	value, ok := rt.tower.runs.Load(simulation.WorldKey(division, name))
	if !ok {
		return
	}
	run := value.(*towerRun)
	if c := rt.findCharacter(division, name); c != nil && domain.CharacterWorldInstance(c) == uint32(run.lease.ID) {
		stats, _, statsErr := rt.playerCombatStats(division, c)
		maxHP, _, _, _ := keeperVitalsFrom(c, stats, statsErr)
		if rt.deps.Update(c, "tower-forget", func() bool {
			if c.World == nil || c.World.InstanceReturn == nil {
				return false
			}
			anchor := *c.World.InstanceReturn
			state := simulation.SeedWorldState(c)
			state.Spawn = simulation.Spawn{RegionID: anchor.RegionID, X: float64(anchor.X), Y: float64(anchor.Y), Z: float64(anchor.Z), Angle: anchor.Angle}
			state.MoveSegment = nil
			writeBackWorld(c, state)
			setCharacterWorld(c, instance.ID(anchor.PackedInstance))
			c.World.InstanceReturn = nil
			if !enterworld.CharacterAlive(c) {
				hp := max(int64(1), maxHP)
				c.CurrentHP = &hp
				c.DeathKind = 0
				c.LastExpLoss = 0
			}
			return true
		}) {
			// Admission must seed from the restored town, not the arena pose.
			rt.Worlds.Forget(simulation.WorldKey(division, name))
		}
		// A session that ended inside is paid as a death is: the last fifth
		// floor passed.
		rt.payTowerReward(run, c)
		rt.towerClimbFinished(run, c)
	}
	log.WithFields(log.Fields{"character": name, "floor": run.program.Floor, "kills": run.program.Kills}).Info("tower: climb abandoned")
	rt.closeTower(run)
}

/*
================
Runtime.towerHolds

Whether c is inside a climb: the question the doors of the game ask before
they let a scroll, a rebirth or another event take him out of it.
================
*/
func (rt *Runtime) towerHolds(division string, c *enterworld.Character) bool {
	return rt.towerRunOf(division, c) != nil
}
