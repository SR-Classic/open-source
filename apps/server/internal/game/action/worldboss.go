/*
===========================================================================

worldboss.go - the shard's own world bosses in the game: their clock, their kill and its notices

Port-only, not native (game/worldboss). The original
game has no world boss event; with SRO_SR_CLASSIC_WORLD_BOSS off nothing
here runs. On, the shard runs a DAILY and a WEEKLY boss in every division
(game/worldboss/worldboss.go has the tables):

  - At each of an event's times one of its bosses stands up at its own
    place in the open world, as a guard: it attacks by itself and goes
    back when it is pulled away (simulation/worldboss.go). It stays until
    it is killed or its time is over; then it leaves.
  - A boss drops nothing and gives no experience of its own. Every player
    who earned the kill is paid on his own (worldboss_rewards.go). A
    player earned it when he damaged the boss at least once, is of the
    event's minimum level and was near the boss when it died, alive or
    dead. An ACCOUNT is paid once a day by the daily boss and once a week
    by the weekly one (game/worldboss/claims.go).
  - The notices of an event (it comes, it stands, it leaves) go only to
    players whose account is not yet paid in this day or week, so a
    player who is done is not told again and again. A player below the
    minimum level reads one more line that says so. The kill itself is
    told to everyone by the game's own unique notice.
  - The bosses' places are marks on every player's world map, sent at
    login and whenever a boss comes or goes (game/worldboss/wire.go).

The kill is seen inside the damage transaction (reward_group.go asks
worldBossKilled), where nothing may be paid; it is only noted there, and
the event's tick pays it under the division's lock a moment later.

===========================================================================
*/
package action

import (
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	worldgeom "opensro.online/server/internal/game/world"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
	"opensro.online/server/internal/game/worldboss"
)

// worldBossStateDir is the events' directory inside the shard's authority
// directory: it holds who was paid (game/worldboss/claims.go).
const worldBossStateDir = "worldboss"

// worldBossTickMs is how often the events' clock is looked at.
const worldBossTickMs = 1000

// worldBossRetryMs is how long a boss that found no ground waits before it
// is tried again, so a wrong place fills the log slowly.
const worldBossRetryMs = 60000

// worldBossRegionUnits is the width of a region in world units.
const worldBossRegionUnits = 1920

// The lines of the events. The first word of each is the event's name.
const (
	worldBossComes      = "%s appears in %d minutes %s."
	worldBossStands     = "%s has appeared %s!"
	worldBossLeaves     = "%s leaves in %d minutes."
	worldBossLeft       = "%s has left. Nobody defeated it."
	worldBossNeedsLevel = "(You need level %d to earn its reward.)"
	worldBossTooLow     = "You need level %d to earn the %s reward."
	worldBossTooFar     = "You were too far away from %s to earn its reward."
	worldBossPaidToday  = "You already received today's %s reward."
	worldBossPaidWeek   = "You already received this week's %s reward."
)

// worldBossKey names one event of one division.
type worldBossKey struct {
	division string
	kind     worldboss.Kind
}

/*
================
worldBossStanding

A boss that stands in the world: which one, since which spawn, and whether
its leaving was already told.
================
*/
type worldBossStanding struct {
	gid    uint32
	boss   worldboss.Boss
	spawn  time.Time
	warned bool
}

/*
================
worldBossKill

A kill noted inside the damage transaction: where the boss died, who
damaged it and whose was the killing blow (the achievements' party of a
Server First, achievements_deeds.go; the settlement fills party in).
================
*/
type worldBossKill struct {
	division string
	gid      uint32
	at       simulation.Spawn
	damagers map[uint32]bool
	killer   uint32
	party    worldBossParty
}

/*
================
worldBossRuntime

The events of the shard. mu guards the maps and the list; the division's
lock is always taken first.
================
*/
type worldBossRuntime struct {
	table   *worldboss.Table
	rewards *worldboss.Rewards
	claims  *worldboss.Claims
	refs    map[string]monster.MonsterRef

	mu       sync.Mutex
	standing map[worldBossKey]*worldBossStanding
	// drawn is the boss an event's next spawn brings, drawn when the spawn
	// is announced so the notice can name the place; told is the spawn that
	// was announced; retryAt holds off a spawn that found no ground.
	drawn    map[worldBossKey]worldBossDraw
	told     map[worldBossKey]int64
	retryAt  map[worldBossKey]int64
	kills    []worldBossKill
	nextTick int64
}

// worldBossDraw is the boss drawn for the spawn at the unix second spawn.
type worldBossDraw struct {
	spawn int64
	index int
}

/*
================
Runtime.ConfigureWorldBoss

Called once at startup, after monster and item wiring. Off never reads the
tables. On, the tables are checked against the monsters the shard can
create and its items. stateDir is the shard's authority directory, in
which the events keep who was paid; "" keeps that in memory only.
================
*/
func (rt *Runtime) ConfigureWorldBoss(dir, stateDir string) error {
	enabled, err := worldboss.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	if rt.Monsters == nil {
		return fmt.Errorf("%s is on but the shard runs no monsters", worldboss.EnvWorldBoss)
	}
	refs := map[string]monster.MonsterRef{}
	for _, ref := range rt.Monsters.CreatableRefs() {
		refs[ref.Codename] = ref
	}
	table, err := worldboss.Load(dir, worldboss.Sources{Monster: func(codename string) bool {
		ref, known := refs[codename]
		return known && ref.MaxHP != 0
	}}, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rewards, err := worldboss.LoadRewards(dir, worldboss.RewardSources{Item: func(codename string) bool {
		ref, known := rt.deps.ItemReferences().ItemRefByCodename(codename)
		return known && ref != nil
	}}, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	if rewards == nil {
		log.Warnf("worldboss: no %s, so a kill pays nothing", worldboss.RewardTableFile)
	}
	claimsDir := ""
	if stateDir != "" {
		claimsDir = filepath.Join(stateDir, worldBossStateDir)
	}
	claims, err := worldboss.OpenClaims(claimsDir)
	if err != nil {
		return err
	}
	rt.worldBoss = &worldBossRuntime{table: table, rewards: rewards, claims: claims, refs: refs,
		standing: map[worldBossKey]*worldBossStanding{}, drawn: map[worldBossKey]worldBossDraw{},
		told: map[worldBossKey]int64{}, retryAt: map[worldBossKey]int64{}}
	return nil
}

/*
================
Runtime.WorldBossOn

Whether the shard runs the events.
================
*/
func (rt *Runtime) WorldBossOn() bool {
	return rt.worldBoss != nil
}

/*
================
Runtime.worldBossKilled

Asked for every fatal hit, inside the damage transaction: whether the
monster is a standing boss. Then the kill is noted for the tick, the
game's own "killed by" notice names the player who damaged it most, and
the caller pays nothing of its own: no experience, no gold, no drop.
actor is the player who dealt the killing blow; nil (a companion's blow)
credits it to the player who damaged the boss most.
================
*/
func (rt *Runtime) worldBossKilled(division string, actor *enterworld.Character, roster rewardRoster, impact simulation.MonsterDamageResult, pose monster.Pose) bool {
	bosses := rt.worldBoss
	if bosses == nil {
		return false
	}
	gid := impact.Instance.Gid
	bosses.mu.Lock()
	defer bosses.mu.Unlock()
	stands := false
	for key, standing := range bosses.standing {
		if key.division == division && standing.gid == gid {
			stands = true
			break
		}
	}
	if !stands {
		return false
	}
	kill := worldBossKill{division: division, gid: gid, damagers: map[uint32]bool{},
		at: simulation.Spawn{RegionID: pose.RegionID, X: pose.X, Y: pose.Y, Z: pose.Z}}
	killer, most := "", uint32(0)
	for _, row := range impact.Contributions {
		if row.Damage == 0 {
			continue
		}
		kill.damagers[row.CreditGID] = true
		if a, known := roster.actors[row.CreditGID]; known && row.Damage > most {
			killer, most = a.character.Name, row.Damage
			kill.killer = row.CreditGID
		}
	}
	if actor != nil {
		kill.killer = enterworld.ObjectIDForCharacter(actor)
	}
	bosses.kills = append(bosses.kills, kill)
	rt.Monsters.RecordUniqueKiller(division, gid, killer)
	return true
}

/*
================
Runtime.advanceWorldBoss

One look at the events' clock, once a second, division by division under
its lock: noted kills are paid, then every event is stepped. What it
answers is for everyone: the marks, when a boss came or went.
================
*/
func (rt *Runtime) advanceWorldBoss(nowMs int64) []simulation.DivisionFrames {
	bosses := rt.worldBoss
	if bosses == nil || nowMs < bosses.nextTick {
		return nil
	}
	bosses.nextTick = nowMs + worldBossTickMs
	now := time.UnixMilli(nowMs).UTC()
	var out []simulation.DivisionFrames
	for _, division := range rt.Monsters.StartedDivisions() {
		changed := rt.advanceWorldBossDivision(division, now)
		if changed {
			frame := rt.worldBossStateFrame(division, nil)
			out = append(out, simulation.DivisionFrames{DivisionID: division,
				Frames: []simulation.Frame{{Opcode: frame.Opcode, Payload: frame.Payload}}})
		}
	}
	return out
}

/*
================
Runtime.advanceWorldBossDivision

One division's step. True when a boss came or went, so the marks changed.
================
*/
func (rt *Runtime) advanceWorldBossDivision(division string, now time.Time) bool {
	unlock := rt.lockDivision(division)
	defer unlock()
	bosses := rt.worldBoss
	bosses.mu.Lock()
	var kills []worldBossKill
	rest := bosses.kills[:0]
	for _, kill := range bosses.kills {
		if kill.division == division {
			kills = append(kills, kill)
		} else {
			rest = append(rest, kill)
		}
	}
	bosses.kills = rest
	bosses.mu.Unlock()
	changed := false
	for _, kill := range kills {
		changed = rt.settleWorldBossKill(kill, now) || changed
	}
	for _, kind := range worldboss.Kinds {
		if event := bosses.table.Event(kind); event != nil {
			changed = rt.stepWorldBoss(worldBossKey{division, kind}, event, now) || changed
		}
	}
	return changed
}

/*
================
Runtime.stepWorldBoss

One event of one division at now: a boss whose time is over leaves; the
current spawn's boss stands up when it does not stand yet; the next spawn
is announced. True when a boss came or went.
================
*/
func (rt *Runtime) stepWorldBoss(key worldBossKey, event *worldboss.Event, now time.Time) bool {
	bosses := rt.worldBoss
	bosses.mu.Lock()
	standing := bosses.standing[key]
	bosses.mu.Unlock()
	changed := false
	if standing != nil {
		leavesAt := standing.spawn.Add(event.Stay())
		switch {
		case !rt.Monsters.QuestMonsterAlive(key.division, standing.gid):
			// Gone without a kill the event saw (its population was retired):
			// the spawn is over, nobody is paid.
			rt.endWorldBoss(key, standing)
			log.WithFields(log.Fields{"division": key.division, "event": key.kind}).Warn("worldboss: the boss is gone without a kill")
			return true
		case !now.Before(leavesAt):
			rt.Monsters.Withdraw(key.division, standing.gid, now)
			rt.endWorldBoss(key, standing)
			rt.worldBossTell(key.division, event, now, fmt.Sprintf(worldBossLeft, event.Title))
			log.WithFields(log.Fields{"division": key.division, "event": key.kind, "boss": standing.boss.Codename}).Info("worldboss: the boss left unkilled")
			return true
		case !standing.warned && event.LeaveMinutes > 0 && !now.Before(leavesAt.Add(-time.Duration(event.LeaveMinutes)*time.Minute)):
			standing.warned = true
			rt.worldBossTell(key.division, event, now, fmt.Sprintf(worldBossLeaves, event.Title, int(math.Ceil(leavesAt.Sub(now).Minutes()))))
		}
	} else if spawn, ran := event.Current(now); ran && now.Before(spawn.Add(event.Stay())) && bosses.claims.Settled(key.division, key.kind) < spawn.Unix() {
		changed = rt.spawnWorldBoss(key, event, spawn, now)
	}
	// The next spawn is announced once, when its warning time has come.
	next := event.Next(now)
	bosses.mu.Lock()
	announce := event.WarnMinutes > 0 && bosses.told[key] != next.Unix() && !now.Before(next.Add(-time.Duration(event.WarnMinutes)*time.Minute))
	if announce {
		bosses.told[key] = next.Unix()
	}
	bosses.mu.Unlock()
	if announce {
		boss := rt.drawWorldBoss(key, event, next)
		rt.worldBossTell(key.division, event, now, fmt.Sprintf(worldBossComes, event.Title, int(math.Ceil(next.Sub(now).Minutes())), boss.Place))
	}
	return changed
}

/*
================
Runtime.drawWorldBoss

The boss the event's spawn at the given time brings: drawn once among the
event's bosses and remembered, so the announcement and the spawn name the
same one.
================
*/
func (rt *Runtime) drawWorldBoss(key worldBossKey, event *worldboss.Event, spawn time.Time) worldboss.Boss {
	bosses := rt.worldBoss
	bosses.mu.Lock()
	defer bosses.mu.Unlock()
	draw, drawn := bosses.drawn[key]
	if !drawn || draw.spawn != spawn.Unix() || draw.index >= len(event.Bosses) {
		draw = worldBossDraw{spawn: spawn.Unix(), index: rt.arenaDraw(len(event.Bosses))}
		bosses.drawn[key] = draw
	}
	return event.Bosses[draw.index]
}

/*
================
Runtime.spawnWorldBoss

Stands the event's boss of this spawn up at its place and tells the
players who are not yet paid. False when no ground took it: the place is
tried again a minute later, and the log names it.
================
*/
func (rt *Runtime) spawnWorldBoss(key worldBossKey, event *worldboss.Event, spawn, now time.Time) bool {
	bosses := rt.worldBoss
	bosses.mu.Lock()
	wait := now.UnixMilli() < bosses.retryAt[key]
	bosses.mu.Unlock()
	lease, runs := rt.Monsters.OpenWorldLease(key.division)
	if wait || !runs {
		return false
	}
	boss := rt.drawWorldBoss(key, event, spawn)
	created := rt.Monsters.SpawnGMMonstersTracked(simulation.GMMonsterSpawn{
		Division: key.division, Population: lease, RefObjID: bosses.refs[boss.Codename].RefObjID, Count: 1,
		Position: simulation.Spawn{RegionID: boss.RegionID, X: boss.X, Z: boss.Z}, NowMs: now.UnixMilli(), Guard: true,
	})
	if len(created) == 0 {
		bosses.mu.Lock()
		bosses.retryAt[key] = now.UnixMilli() + worldBossRetryMs
		bosses.mu.Unlock()
		log.WithFields(log.Fields{"division": key.division, "event": key.kind, "boss": boss.Codename, "region": boss.RegionID,
			"x": boss.X, "z": boss.Z}).Error("worldboss: no ground at the boss's place, it does not stand")
		return false
	}
	bosses.mu.Lock()
	bosses.standing[key] = &worldBossStanding{gid: created[0], boss: boss, spawn: spawn}
	bosses.mu.Unlock()
	rt.worldBossTell(key.division, event, now, fmt.Sprintf(worldBossStands, event.Title, boss.Place))
	log.WithFields(log.Fields{"division": key.division, "event": key.kind, "boss": boss.Codename}).Info("worldboss: the boss stands")
	return true
}

/*
================
Runtime.endWorldBoss

The standing boss of the event is gone, killed or not: its spawn is
settled, so a restart does not bring it back.
================
*/
func (rt *Runtime) endWorldBoss(key worldBossKey, standing *worldBossStanding) {
	bosses := rt.worldBoss
	bosses.mu.Lock()
	if bosses.standing[key] == standing {
		delete(bosses.standing, key)
	}
	bosses.mu.Unlock()
	if err := bosses.claims.Settle(key.division, key.kind, standing.spawn.Unix()); err != nil {
		log.WithError(err).Error("worldboss: the settled spawn is not written")
	}
}

/*
================
Runtime.worldBossPresent

The characters of a division that are in the world now.
================
*/
func (rt *Runtime) worldBossPresent(division string) []*enterworld.Character {
	var present []*enterworld.Character
	for _, c := range rt.deps.CharactersForDivision(division) {
		if c == nil || c.DeletePending {
			continue
		}
		if rt.RewardActorPresent != nil && !rt.RewardActorPresent(division, c.Name) {
			continue
		}
		present = append(present, c)
	}
	return present
}

/*
================
worldBossAccount

The name an account is paid under. A character without an account (a test
fixture) is paid under its own name.
================
*/
func worldBossAccount(c *enterworld.Character) string {
	if c.AccountID != "" {
		return c.AccountID
	}
	return "character:" + c.Name
}

/*
================
Runtime.worldBossTell

One line of an event to every player of the division whose account is not
yet paid in this day or week. A player below the event's level reads a
second line that says so; nobody else does.
================
*/
func (rt *Runtime) worldBossTell(division string, event *worldboss.Event, now time.Time, line string) {
	if rt.PushCharacterFrames == nil {
		return
	}
	period := event.Period(now)
	for _, c := range rt.worldBossPresent(division) {
		if rt.worldBoss.claims.Paid(worldBossAccount(c), event.Kind, period) {
			continue
		}
		frames := []wire.Frame{worldBossLine(line)}
		if rewardLevel(c) < int64(event.MinLevel) {
			frames = append(frames, worldBossLine(fmt.Sprintf(worldBossNeedsLevel, event.MinLevel)))
		}
		rt.PushCharacterFrames(division, c.Name, frames)
	}
}

// worldBossLine is one line on the notice channel the shard's events use.
func worldBossLine(text string) wire.Frame {
	return wire.DropPlusNotificationFrame(clampNotice(text), wire.NoticeLink{})
}

/*
================
worldBossNear

Whether a player at b stands within radius of the place a, on the open
map. The distance is planar, as the game measures a reward's range
(withinPartyRewardRange).
================
*/
func worldBossNear(a, b simulation.Spawn, radius float64) bool {
	if simulation.PlaneKindOf(a.RegionID) != simulation.PlaneOutdoor || !worldgeom.SamePlane(a.RegionID, b.RegionID) {
		return false
	}
	dx := b.X - a.X + float64(worldgeom.SectorX(b.RegionID)-worldgeom.SectorX(a.RegionID))*worldBossRegionUnits
	dz := b.Z - a.Z + float64(worldgeom.SectorY(b.RegionID)-worldgeom.SectorY(a.RegionID))*worldBossRegionUnits
	return math.Hypot(dx, dz) <= radius
}

/*
================
Runtime.settleWorldBossKill

Pays a noted kill: every player who damaged the boss is paid, or told why
not. Called with the division's lock held. True when the boss was one of
the events' (it always is; a kill of a boss that is no longer on the
books pays nobody).
================
*/
func (rt *Runtime) settleWorldBossKill(kill worldBossKill, now time.Time) bool {
	bosses := rt.worldBoss
	var key worldBossKey
	var standing *worldBossStanding
	bosses.mu.Lock()
	for each, candidate := range bosses.standing {
		if each.division == kill.division && candidate.gid == kill.gid {
			key, standing = each, candidate
		}
	}
	bosses.mu.Unlock()
	if standing == nil {
		return false
	}
	event := bosses.table.Event(key.kind)
	rt.endWorldBoss(key, standing)
	period := event.Period(now)
	kill.party = rt.worldBossPartyOf(kill, now.UnixMilli())
	paid := 0
	for _, c := range rt.worldBossPresent(kill.division) {
		if !kill.damagers[enterworld.ObjectIDForCharacter(c)] {
			continue
		}
		refusal := ""
		switch {
		case rewardLevel(c) < int64(event.MinLevel):
			refusal = fmt.Sprintf(worldBossTooLow, event.MinLevel, event.Title)
		case domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance ||
			!worldBossNear(kill.at, rt.liveSpawn(simulation.WorldKey(kill.division, c.Name), c, now.UnixMilli()), event.Radius):
			refusal = fmt.Sprintf(worldBossTooFar, event.Title)
		default:
			fresh, err := bosses.claims.Pay(worldBossAccount(c), key.kind, period)
			if err != nil {
				log.WithError(err).Error("worldboss: the claim is not written")
			}
			if !fresh {
				refusal = fmt.Sprintf(worldBossPaidToday, event.Title)
				if key.kind == worldboss.Weekly {
					refusal = fmt.Sprintf(worldBossPaidWeek, event.Title)
				}
			}
		}
		if refusal != "" {
			if rt.PushCharacterFrames != nil {
				rt.PushCharacterFrames(kill.division, c.Name, []wire.Frame{worldBossLine(refusal)})
			}
			continue
		}
		rt.payWorldBoss(kill, c, event, now)
		paid++
	}
	log.WithFields(log.Fields{"division": kill.division, "event": key.kind, "boss": standing.boss.Codename,
		"damagers": len(kill.damagers), "paid": paid}).Info("worldboss: the boss was killed")
	return true
}

/*
================
Runtime.worldBossMarks

The bosses' places for the world map, each with whether its boss stands.
================
*/
func (rt *Runtime) worldBossMarks(division string) []worldboss.Mark {
	bosses := rt.worldBoss
	bosses.mu.Lock()
	defer bosses.mu.Unlock()
	var marks []worldboss.Mark
	for _, kind := range worldboss.Kinds {
		event := bosses.table.Event(kind)
		if event == nil {
			continue
		}
		standing := bosses.standing[worldBossKey{division, kind}]
		for _, boss := range event.Bosses {
			marks = append(marks, worldboss.Mark{Event: kind, Region: boss.RegionID, X: boss.X, Z: boss.Z, Label: boss.Label,
				Alive: standing != nil && standing.boss.Codename == boss.Codename})
		}
	}
	return marks
}

/*
================
Runtime.worldBossStateFrame

The 0x3FE6 frame of a division, with one player's result or without.
================
*/
func (rt *Runtime) worldBossStateFrame(division string, result *worldboss.Result) wire.Frame {
	return wire.Frame{Opcode: worldboss.OpState, Payload: worldboss.EncodeState(rt.worldBossMarks(division), result)}
}

/*
================
Runtime.WorldBossEntryFrames

The marks a character entering the world gets. Without the events nothing
is sent, so the native entry is unchanged.
================
*/
func (rt *Runtime) WorldBossEntryFrames(division string, c *enterworld.Character) []enterworld.Packet {
	if c == nil || rt.worldBoss == nil {
		return nil
	}
	frame := rt.worldBossStateFrame(division, nil)
	return []enterworld.Packet{enterworld.NewPacket(frame.Opcode, frame.Payload)}
}
