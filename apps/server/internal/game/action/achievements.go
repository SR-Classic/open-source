/*
===========================================================================

achievements.go - the achievements in the running world: what counts, for whom, and the pay

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS). The tables, the counters
and the judging
are package achievements'; this file decides which deed counts and for
which character, and pays a finished goal. Off (rt.achievements nil)
nothing here runs.

Most deeds count inside the door that already writes them, so a count
adds no write of its own:

  - a monster's death, in its settlement (settleMonsterInsideDoorCounted,
    reward_group.go): for the credited killer and for the members of his
    party who share the kill's experience (the same in-range members the
    party EXP split pays). A GM-made monster, the training dummy, a Tower
    of Death monster, a world boss and an Empire caravan count for
    nobody; the last four return from the settlement before it counts;
  - an elixir or a stone on an item (applyAlchemy, alchemy.go): our own
    Advanced Elixir never counts, and its bonus is not part of the plus
    that does; Sabakun's jewel on the Devil Suit counts its plus
    (achievements_deeds.go);
  - a player kill that pays PvP XP, in the fatal hit's door, and a sealed
    item found in a pickup's or a chest's door (achievements_deeds.go).

The rest is written down where it happens and counted by the next tick
in one door of its own per character (settleAchievements): a level gained
(progression Runtime.LevelRaised, whatever paid the experience), a login
whose character holds a level, a PvP rank or a category it has not been
paid for (AchievementsEntryFrames), a PvP rank that rose, a Battleground
match at its end, a Tower of Death floor, a world boss reward and a
reward's sealed items. These are rare beside kills; a login with nothing
waiting writes nothing.

A finished goal is marked on the character inside the door; its notices
and items wait for the tick (advanceAchievements), which runs outside
every character door under the division's lock: the items go into the
bag, else into the account's storage, else they are lost, as a world
boss's reward does (worldboss_rewards.go), and the player is told which.
The tick also decides the Server Firsts of what it pays
(achievements_firsts.go) and keeps the points board current
(achievements_board.go). A goal finished in the last tick before a
shutdown is marked but not paid: the queue is the process's, as the PvP
rank's kills are.

===========================================================================
*/

package action

import (
	"path/filepath"
	"strconv"
	"sync"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// partyShareOption is the party option bit of experience sharing: a
// party with it is one reward group (monsterRewardGroups).
const partyShareOption = 1

// achievementsStateDir is the achievements' directory inside the shard's
// authority directory, beside the tower's and the PvP rank's: it holds
// the Server Firsts (game/achievements/firsts.go).
const achievementsStateDir = "achievements"

/*
================
achievementsRuntime

The running achievements: the table, the Server Firsts, the points board,
the work waiting for the tick, each character's run of PvP XP kills
without dying (memory only, by record key) and which divisions' boards
are built.
================
*/
type achievementsRuntime struct {
	table  *achievements.Table
	firsts *achievements.Firsts

	mu      sync.Mutex
	pending []achievementWork
	streaks map[string]int64
	board   *achievements.Board
	built   map[string]bool
}

/*
================
achievementWork

One character's work for the tick: goals finished inside a door, to be
paid; the LEVEL goals above levelFrom and up to levelTo, to be judged (a
rise of its highest level; levelTo 0 = none); a login (entry), which
judges every value it holds and gives a Server First title it lacks; a
PvP rank that rose; and deeds counted in the tick's door.
================
*/
type achievementWork struct {
	division  string
	name      string
	finished  []achievements.Completion
	levelFrom int64
	levelTo   int64
	entry     bool
	rankRose  bool
	deeds     achievements.Deeds
}

/*
================
achievementWork.door

Whether the work is counted in a door of the tick; work that only pays
what a door already finished is not.
================
*/
func (work achievementWork) door() bool {
	deeds := work.deeds
	return work.levelTo > 0 || work.entry || work.rankRose || deeds.TowerFloor > 0 || len(deeds.Matches) > 0 ||
		deeds.Boss != "" || deeds.Finds != [achievements.SealTiers]int64{}
}

/*
================
Runtime.ConfigureAchievements

Called once at startup, after the systems the goals may need (the PvP
rank, the Battleground, the tower, the world bosses, the alchemy). Off
never reads the tables. On, every monster a goal names must be one the
shard can create, every unique one of rarity 3, and every reward item one
the shard knows; a goal of a system that is off is checked and left out.
stateDir is the shard's authority directory, in which the Server Firsts
are kept; "" keeps them in memory only.
================
*/
func (rt *Runtime) ConfigureAchievements(dir, stateDir string) error {
	enabled, err := achievements.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	sources := achievements.Sources{Item: func(codename string) (uint32, bool) {
		refs := rt.deps.ItemReferences()
		if refs == nil {
			return 0, false
		}
		ref, known := refs.ItemRefByCodename(codename)
		if !known || ref == nil {
			return 0, false
		}
		return ref.RefObjID, true
	}, Systems: rt.achievementSystems()}
	if rt.Monsters != nil {
		uniques := map[string]bool{}
		for _, ref := range rt.Monsters.CreatableRefs() {
			uniques[ref.Codename] = ref.MonsterType&0x0F == achievements.RarityUnique
		}
		sources.Monster = func(codename string) (bool, bool) {
			unique, known := uniques[codename]
			return known, unique
		}
	}
	table, err := achievements.Load(dir, sources, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	if stateDir != "" {
		stateDir = filepath.Join(stateDir, achievementsStateDir)
	}
	firsts, err := achievements.OpenFirsts(stateDir)
	if err != nil {
		return err
	}
	rt.achievements = &achievementsRuntime{table: table, firsts: firsts}
	return nil
}

/*
================
Runtime.achievementSystems

Which of the shard's own systems run, as the goals ask: the PvP rank (and
its number of ranks), the Battleground lobby, the Tower of Death, the
world bosses, and the Devil Suit: the shard's own Devil's Spirit rules
(SRO_SR_CLASSIC_DEVIL_SPIRIT) on a shard whose Spirit can be reinforced
(SRO_NASRUN).
================
*/
func (rt *Runtime) achievementSystems() achievements.Systems {
	systems := achievements.Systems{PvpRank: rt.PvpRankOn(), Battleground: rt.BattlegroundOn, Tower: rt.TowerOpen(),
		WorldBoss: rt.WorldBossOn(), DevilSuit: rt.NasrunRules != nil && rt.Alchemy != nil && rt.Alchemy.Nasrun}
	if rt.pvpRank != nil {
		systems.PvpRanks = len(rt.pvpRank.table.Ranks)
	}
	return systems
}

/*
================
Runtime.AchievementsOn
================
*/
func (rt *Runtime) AchievementsOn() bool {
	return rt.achievements != nil
}

/*
================
Runtime.AchievementsTable

The loaded tables, nil while the setting is off (for the startup line).
================
*/
func (rt *Runtime) AchievementsTable() *achievements.Table {
	if rt.achievements == nil {
		return nil
	}
	return rt.achievements.table
}

/*
================
Runtime.achievementsCap

The level cap the goals are judged at: the progressive cap stage in
force, 0 when none (then no goal waits).
================
*/
func (rt *Runtime) achievementsCap() int64 {
	if !rt.CapStage.Active() {
		return 0
	}
	return rt.CapStage.Level
}

/*
================
achievementsKey

The name the Server Firsts and the points board know a character by: his
division and id, so a rename keeps his standing.
================
*/
func achievementsKey(division string, c *enterworld.Character) string {
	return division + ":" + strconv.FormatInt(c.ID, 10)
}

/*
================
Runtime.achievementsRank

The PvP rank c holds for PVP_RANK goals: 0 without the rank or below its
start level, where the rank shows none.
================
*/
func (rt *Runtime) achievementsRank(division string, c *enterworld.Character) int64 {
	if rt.pvpRank == nil || c == nil || !rt.pvpRankUnlocked(c) {
		return 0
	}
	return int64(rt.pvpRank.table.RankOf(rt.pvpRank.records.XP(pvpRankRecordKey(division, c))).Number)
}

/*
================
Runtime.queueAchievements

Writes work down for the tick. Safe inside a door: it takes only the
queue's own lock.
================
*/
func (rt *Runtime) queueAchievements(work achievementWork) {
	rt.achievements.mu.Lock()
	rt.achievements.pending = append(rt.achievements.pending, work)
	rt.achievements.mu.Unlock()
}

//============================================================================

/*
================
achievementKill

One monster's death as the achievements count it: the credited killer,
his experience-sharing party (nil without one) and the members of it the
kill's split paid, and what died. A nil *achievementKill counts for
nobody; its methods accept it.
================
*/
type achievementKill struct {
	killer  *enterworld.Character
	party   *RewardParty
	members []*enterworld.Character
	kill    achievements.Kill
}

/*
================
Runtime.achievementKillStart

The kill's tally, or nil when it counts for nobody: the setting is off,
nobody is credited, or the monster was made by a GM (countSeals is off on
the GM kill path, and a GM-spawned monster is conjured, not hunted, as
for the seal board).
================
*/
func (rt *Runtime) achievementKillStart(killer *enterworld.Character, roster rewardRoster, impact simulation.MonsterDamageResult, countSeals bool) *achievementKill {
	if rt.achievements == nil || killer == nil || !countSeals || impact.Instance.GMSpawned {
		return nil
	}
	tally := &achievementKill{killer: killer, kill: achievements.Kill{Codename: impact.Instance.Ref.Codename, Rarity: impact.Instance.Rarity()}}
	if a, ok := roster.actors[enterworld.ObjectIDForCharacter(killer)]; ok && a.party != nil && a.party.Options&partyShareOption != 0 {
		tally.party = a.party
	}
	return tally
}

/*
================
achievementKill.share

One reward group of the kill: when it is the killer's party, its members
are the ones the split paid (alive, in the kill's world and in range).
================
*/
func (k *achievementKill) share(party *RewardParty, members []rewardActor) {
	if k == nil || party == nil || party != k.party {
		return
	}
	for _, member := range members {
		k.members = append(k.members, member.character)
	}
}

/*
================
Runtime.countAchievementKillInDoor

Counts the kill for the killer and his sharing members, each once, inside
the settlement's door, and writes the finished goals down for the tick.
================
*/
func (rt *Runtime) countAchievementKillInDoor(division string, k *achievementKill, now int64) {
	if k == nil {
		return
	}
	shardCap := rt.achievementsCap()
	count := func(c *enterworld.Character) {
		if finished := rt.achievements.table.CountKill(c, k.kill, shardCap, now); len(finished) > 0 {
			rt.queueAchievements(achievementWork{division: division, name: c.Name, finished: finished})
		}
	}
	count(k.killer)
	for index, member := range k.members {
		if member == nil || member == k.killer || containsCharacter(k.members[:index], member) {
			continue
		}
		count(member)
	}
}

/*
================
containsCharacter
================
*/
func containsCharacter(list []*enterworld.Character, c *enterworld.Character) bool {
	for _, held := range list {
		if held == c {
			return true
		}
	}
	return false
}

/*
================
Runtime.countAchievementElixirInDoor

Inside the elixir's door: counts a reinforcement of c's item and returns
the finished goals, which the caller writes down once the door committed.
An Advanced Elixir (outcome.Advanced) never counts. The plus that counts
is the item's normal plus: its plus without an Advanced Elixir's bonus.
Sabakun's jewel on the Devil Suit is no elixir: a success counts the
suit's plus for DEVIL_PLUS, and neither it nor a failure counts for the
elixir goals.
================
*/
func (rt *Runtime) countAchievementElixirInDoor(c *enterworld.Character, outcome alchemy.Outcome, now int64) []achievements.Completion {
	if rt.achievements == nil || outcome.Advanced {
		return nil
	}
	var target *inventory.Item
	for index := range outcome.Items {
		if outcome.Items[index].Slot == outcome.Target {
			target = &outcome.Items[index]
			break
		}
	}
	table, shardCap := rt.achievements.table, rt.achievementsCap()
	if target != nil && achievementsDevilSuit(target.TypeFlags) {
		if !outcome.Success {
			return nil
		}
		return table.CountDevilPlus(c, int(target.Plus), shardCap, now)
	}
	plus := 0
	if outcome.Success && target != nil {
		plus = int(target.Plus) - int(rt.Alchemy.AdvancedBonus(*target))
	}
	return table.CountElixir(c, outcome.Success, plus, shardCap, now)
}

/*
================
Runtime.AchievementsLevelRaised

An experience grant raised c's highest level from from to to (progression
Runtime.LevelRaised). It runs inside the grant's transaction, so it only
writes the rise down: the LEVEL goals are judged on the next tick, and
with them the PvP rank, which a character holds from its start level.
================
*/
func (rt *Runtime) AchievementsLevelRaised(division string, c *enterworld.Character, from, to int64) {
	if rt.achievements == nil || c == nil || to <= from {
		return
	}
	rt.queueAchievements(achievementWork{division: division, name: c.Name, levelFrom: from, levelTo: to})
}

//============================================================================

/*
================
achievementSettled

One work's outcome after its door: the character, what it finished, the
Server First titles a login gave back, and the Server Firsts it won this
tick (achievements_firsts.go).
================
*/
type achievementSettled struct {
	work     achievementWork
	finished []achievements.Completion
	restored []*achievements.Title
	won      []*achievements.Goal
	eligible map[uint32]bool
	holder   achievements.Holder
}

/*
================
Runtime.advanceAchievements

One tick, in three steps: every work's door counts what it carries (each
under its division's lock), the Server Firsts of everything finished are
decided together (so the members of one party who finish together win
together), then every finished goal is paid and the winners of a first
are told, everyone online last.
================
*/
func (rt *Runtime) advanceAchievements(now int64) {
	if rt.achievements == nil {
		return
	}
	rt.achievements.mu.Lock()
	pending := rt.achievements.pending
	rt.achievements.pending = nil
	rt.achievements.mu.Unlock()
	if len(pending) == 0 {
		return
	}
	settled := make([]*achievementSettled, 0, len(pending))
	for _, work := range pending {
		unlock := rt.lockDivision(work.division)
		if done := rt.settleAchievements(work, now); done != nil {
			settled = append(settled, done)
		}
		unlock()
	}
	notices := rt.decideAchievementFirsts(settled, now)
	for _, done := range settled {
		unlock := rt.lockDivision(done.work.division)
		rt.payAchievements(done, now)
		unlock()
	}
	rt.announceAchievementFirsts(notices)
}

/*
================
Runtime.settleAchievements

One character's work, under its division's lock: what the work carries is
counted in a door of its own, and what it and the doors before finished
is handed on to be paid; nil when nothing is. A login is judged in the
door named for the level goals, as it always was.
================
*/
func (rt *Runtime) settleAchievements(work achievementWork, now int64) *achievementSettled {
	c := rt.findCharacter(work.division, work.name)
	if c == nil {
		if len(work.finished) > 0 {
			log.WithFields(log.Fields{"character": work.name, "goals": len(work.finished)}).Warn("achievements: a finished goal's character is gone; its reward is not paid")
		}
		return nil
	}
	table := rt.achievements.table
	done := &achievementSettled{work: work, finished: work.finished}
	if work.door() {
		label := "achievements-deeds"
		if work.levelTo > 0 || work.entry {
			label = "achievements-level"
		}
		var reached []achievements.Completion
		var restored []*achievements.Title
		if rt.deps.Update(c, label, func() bool {
			if c.DeletePending {
				return false
			}
			shardCap, deeds := rt.achievementsCap(), work.deeds
			if work.levelTo > 0 || work.entry || work.rankRose {
				deeds.Rank = rt.achievementsRank(work.division, c)
			}
			switch {
			case work.entry:
				reached = table.Enter(c, deeds.Rank, shardCap, now)
				restored = rt.restoreAchievementFirstsInDoor(work.division, c, now)
			case work.levelTo > 0:
				reached = table.ReachLevel(c, work.levelFrom, work.levelTo, shardCap, now)
			}
			reached = append(reached, table.CountDeeds(c, deeds, shardCap, now)...)
			return len(reached) > 0 || len(restored) > 0
		}) {
			done.finished = append(done.finished, reached...)
			done.restored = restored
		}
	}
	if len(done.finished) == 0 && len(done.restored) == 0 {
		return nil
	}
	done.holder = achievements.Holder{Key: achievementsKey(work.division, c), Name: c.Name}
	done.eligible = map[uint32]bool{}
	for _, completion := range done.finished {
		done.eligible[completion.Goal.ID] = table.FirstEligible(c, completion.Goal)
	}
	return done
}

/*
================
Runtime.payAchievements

Pays one character's finished goals, under its division's lock: every
goal's notices and items, the Server First titles he won or got back, his
standing on the points board, and his titles window last.
================
*/
func (rt *Runtime) payAchievements(done *achievementSettled, now int64) {
	division := done.work.division
	c := rt.findCharacter(division, done.work.name)
	if c == nil {
		log.WithFields(log.Fields{"character": done.work.name, "goals": len(done.finished)}).Warn("achievements: a finished goal's character is gone; its reward is not paid")
		return
	}
	var frames []wire.Frame
	for _, completion := range done.finished {
		frames = append(frames, rt.payAchievement(division, c, completion, now)...)
	}
	frames = append(frames, rt.grantAchievementFirsts(division, c, done, now)...)
	rt.updateAchievementsBoard(division, c)
	frames = append(frames, rt.achievementsWindowFrame(division, c))
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, frames)
	}
}

/*
================
Runtime.payAchievement

One finished goal: its notices, its title's, and its items into the bag,
else into the storage, else lost, with one line for each place used.
Called with the division's lock held and no door of c.
================
*/
func (rt *Runtime) payAchievement(division string, c *enterworld.Character, completion achievements.Completion, now int64) []wire.Frame {
	goal := completion.Goal
	frames := []wire.Frame{sookBanner(achievements.CompleteNotice(goal))}
	if completion.Title != nil {
		frames = append(frames, sookBanner(achievements.TitleNotice(completion.Title)))
	}
	inBag, stored, lost := false, false, false
	for _, item := range rt.achievementRewardItems(division, c, goal, now) {
		switch granted, ok := rt.towerRewardIntoBag(c, item); {
		case ok:
			frames = append(frames, granted...)
			inBag = true
		case rt.storeInAccountStorage(c, item):
			stored = true
		default:
			lost = true
			log.WithFields(log.Fields{"character": c.Name, "goal": goal.ID, "item": item.Codename}).Info("achievements: a reward found no room in bag or storage and is lost")
		}
	}
	if inBag {
		frames = append(frames, sookBanner(achievements.NoticeInBag))
	}
	if stored {
		frames = append(frames, sookBanner(achievements.NoticeInStorage))
	}
	if lost {
		frames = append(frames, sookBanner(achievements.NoticeLost))
	}
	log.WithFields(log.Fields{"character": c.Name, "goal": goal.ID, "title": goal.Title}).Info("achievements: goal finished")
	return frames
}

/*
================
Runtime.achievementRewardItems

The items of a goal's reward. A stack is handed over in pieces the item's
own cap allows (50 potions may be more than one stack). A piece of
equipment is prepared as a unique's drop is, so it carries rolled stats
and the cap stage's drop rules hold; a piece they refuse is left out and
logged.
================
*/
func (rt *Runtime) achievementRewardItems(division string, c *enterworld.Character, goal *achievements.Goal, now int64) []inventory.Item {
	refs := rt.deps.ItemReferences()
	if refs == nil || len(goal.Items) == 0 {
		return nil
	}
	var items []inventory.Item
	for _, entry := range goal.Items {
		ref, found := refs.ItemRefByCodename(entry.Codename)
		if !found || ref == nil {
			continue
		}
		if enterworld.IsEquipment(ref) {
			at := rt.liveSpawn(simulation.WorldKey(division, c.Name), c, now)
			for range entry.Count {
				drop, ok := rt.prepareSelectedDrop(loot.DropItem{Codename: ref.Codename, Count: 1, FromUnique: true}, at, c.Name, rt.Now())
				if !ok {
					log.WithFields(log.Fields{"character": c.Name, "item": ref.Codename}).Info("achievements: a reward piece is refused by the drop rules and left out")
					continue
				}
				items = append(items, groundInventoryItem(drop, 1))
			}
			continue
		}
		most := max(int(rt.maxStackFor(ref.TypeFlags(), ref.Codename)), 1)
		for left := entry.Count; left > 0; left -= most {
			items = append(items, inventory.Item{RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(),
				Quantity: uint16(min(left, most))})
		}
	}
	return items
}

/*
================
Runtime.achievementsWindowFrame

c's titles window (0x3FF3), with his PvP rank and the server's Server
Firsts. The caller holds the division's lock.
================
*/
func (rt *Runtime) achievementsWindowFrame(division string, c *enterworld.Character) wire.Frame {
	view := achievements.View{Cap: rt.achievementsCap(), PvpRank: rt.achievementsRank(division, c), Firsts: rt.achievements.firsts}
	return wire.Frame{Opcode: achievements.OpWindow, Payload: achievements.EncodeWindow(rt.achievements.table.Window(c, view))}
}
