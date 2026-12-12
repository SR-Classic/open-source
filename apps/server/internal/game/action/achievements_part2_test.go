/*
===========================================================================

achievements_part2_test.go - the deeds of part 2 in the running world, on and off

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
Each deed runs through the lane that notices it: the alchemy's door, a
pickup, a crafted box, the PvP rank's kill door and tick, a team match to
its end, a world boss kill; the tick pays. Every deed is also tried with
the setting off and with its system off.

===========================================================================
*/

package action

import (
	"testing"
	"time"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pk"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/simulation"
)

// part2Systems runs every system a goal of part 2 may need.
var part2Systems = achievements.Systems{PvpRank: true, Battleground: true, Tower: true, WorldBoss: true, DevilSuit: true, PvpRanks: 3}

/*
================
part2Goal

One goal row: the cells the tests vary, ten points, no item, no title.
================
*/
func part2Goal(id, group, category, kind, target, count, first string) []string {
	return []string{"1", id, group, "1", category, group, kind, target, count, "0", "-", "10", "0", "Do it", first}
}

/*
================
part2ActionTable

The titles of the tests (two Server First titles among them) and rows.
================
*/
func part2ActionTable(t *testing.T, systems achievements.Systems, rows ...[]string) *achievements.Table {
	t.Helper()
	table, err := achievements.Compile([][]string{
		{"1", "1", "Hunter", "ffaaaa", "1"}, {"1", "9", "First Climber", "eeffee", "1"}, {"1", "10", "First Party", "eeffee", "1"},
	}, rows, achievements.Sources{Systems: systems})
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
part2Counter
================
*/
func part2Counter(c *enterworld.Character, key string) int64 {
	if c.SrAchievements == nil {
		return 0
	}
	return c.SrAchievements.Counters[key]
}

/*
================
TestAchievementsStonesAndTheDevilSuit

A stone that succeeded counts; one that failed does not. Sabakun's jewel
on the Devil Suit counts its plus for DEVIL_PLUS (a best) and never for
the elixir goals; a failed jewel counts nothing. The Devil Suit's system
off, the jewel counts nothing at all.
================
*/
func TestAchievementsStonesAndTheDevilSuit(t *testing.T) {
	rt, c := alchemyRuntime()
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("1", "STONES", "ALCHEMY", "STONE_SUCCESS", "ANY", "2", "0"),
		part2Goal("2", "DEVIL", "ALCHEMY", "DEVIL_PLUS", "ANY", "4", "0"),
		part2Goal("3", "PLUS", "ALCHEMY", "ALCHEMY_PLUS", "ANY", "9", "0"),
		part2Goal("4", "FAIL", "ALCHEMY", "ALCHEMY_FAIL", "ANY", "9", "0"))}
	rt.countAchievementStoneInDoor(c, alchemy.Outcome{Success: false}, 1)
	rt.countAchievementStoneInDoor(c, alchemy.Outcome{Success: true}, 1)
	if finished := rt.countAchievementStoneInDoor(c, alchemy.Outcome{Success: true}, 1); len(finished) != 1 || finished[0].Goal.ID != 1 {
		t.Fatalf("two stones finished %+v", finished)
	}
	spirit := inventory.Item{Slot: 20, Plus: 4, TypeFlags: wire.PackTypeFlags(3, 1, 14, 1)}
	if finished := rt.countAchievementElixirInDoor(c, alchemy.Outcome{Items: []inventory.Item{spirit}, Target: 20, Success: true}, 1); len(finished) != 1 || finished[0].Goal.ID != 2 {
		t.Fatalf("a jewel to +4 finished %+v", finished)
	}
	spirit.Plus = 2
	rt.countAchievementElixirInDoor(c, alchemy.Outcome{Items: []inventory.Item{spirit}, Target: 20, Success: true}, 1)
	rt.countAchievementElixirInDoor(c, alchemy.Outcome{Items: []inventory.Item{spirit}, Target: 20}, 1)
	if part2Counter(c, "DEVIL_PLUS") != 4 || part2Counter(c, "ALCHEMY_PLUS") != 0 || part2Counter(c, "ALCHEMY_FAIL") != 0 {
		t.Fatalf("the jewel counted %+v", c.SrAchievements.Counters)
	}

	off, plain := alchemyRuntime()
	off.achievements = &achievementsRuntime{table: part2ActionTable(t, achievements.Systems{},
		part2Goal("2", "DEVIL", "ALCHEMY", "DEVIL_PLUS", "ANY", "4", "0"), part2Goal("3", "PLUS", "ALCHEMY", "ALCHEMY_PLUS", "ANY", "9", "0"))}
	spirit.Plus = 5
	off.countAchievementElixirInDoor(plain, alchemy.Outcome{Items: []inventory.Item{spirit}, Target: 20, Success: true}, 1)
	if plain.SrAchievements != nil {
		t.Fatalf("the Devil Suit is off, yet the jewel counted %+v", plain.SrAchievements)
	}
	off.achievements = nil
	if off.countAchievementStoneInDoor(plain, alchemy.Outcome{Success: true}, 1) != nil || plain.SrAchievements != nil {
		t.Fatal("the switch is off, yet a stone counted")
	}
}

/*
================
part2FindItems

The test items and the sealed blades of the seal board's tests.
================
*/
func part2FindItems() staticItemSource {
	items := testItems()
	for codename, ref := range sealTestItems() {
		items[codename] = ref
	}
	return items
}

/*
================
TestAchievementsFindsAreMonsterLootAndChests

A sealed piece of a monster's loot picked up counts for its seal; the same
piece dropped by a player does not, nor does an unsealed one. A shard
without the achievements leaves its loot unmarked. A sealed piece out of a
chest counts in the chest's door.
================
*/
func TestAchievementsFindsAreMonsterLootAndChests(t *testing.T) {
	c := testCharacter()
	rt, _ := newTestRuntime(c, part2FindItems())
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("1", "SEAL_STAR", "ALCHEMY", "SEAL_ITEM", "STAR", "2", "0"),
		part2Goal("2", "SEAL_SUN", "ALCHEMY", "SEAL_ITEM", "SUN", "1", "0"))}
	pick := func(codename string, loot bool) {
		t.Helper()
		spawn := simulation.SeedWorldState(c).Spawn
		heap := rt.Ground.Add(testDivision, grounditem.Item{RefObjID: 9000, Codename: codename, TypeFlags: wire.PackTypeFlags(3, 1, 6, 3),
			StackCount: 1, MonsterLoot: loot, Position: grounditem.Point{RegionID: spawn.RegionID, X: float32(spawn.X), Z: float32(spawn.Z)}})
		if out := rt.grantPickup(testDivision, simulation.WorldKey(testDivision, c.Name), c, c.Snapshot(), heap, rt.handlerDoors()); len(out.Frames) == 0 {
			t.Fatalf("the pickup of %s was refused", codename)
		}
	}
	pick("ITEM_CH_BLADE_06_A_RARE", true)
	pick("ITEM_CH_BLADE_06_A_RARE", false)
	pick("ITEM_CH_BLADE_09_C", true)
	if part2Counter(c, "SEAL_ITEM:STAR") != 1 || len(rt.achievements.pending) != 0 {
		t.Fatalf("the finds counted %+v", c.SrAchievements)
	}
	rt.countAchievementFindInDoor(testDivision, c, "ITEM_CH_BLADE_05_C_RARE", 1)
	if part2Counter(c, "SEAL_ITEM:SUN") != 1 || len(rt.achievements.pending) != 1 || rt.achievements.pending[0].finished[0].Goal.ID != 2 {
		t.Fatalf("a chest's Sun piece counted %+v", c.SrAchievements)
	}
	if finds := rt.achievementFinds([]inventory.Item{{Codename: "ITEM_CH_BLADE_08_B_RARE"}, {Codename: "ITEM_CH_BLADE_06_A_RARE"},
		{Codename: "ITEM_ETC_GOLD_02"}}); finds != [achievements.SealTiers]int64{1, 1, 0} {
		t.Fatalf("a reward's finds %v", finds)
	}

	off, _ := newTestRuntime(testCharacter(), part2FindItems())
	at := simulation.Spawn{RegionID: 0x5c5c}
	if drop, ok := off.prepareSelectedDrop(lootDropItem("ITEM_ETC_GOLD_02"), at, "x", off.Now()); !ok || drop.MonsterLoot {
		t.Fatalf("a shard without the achievements marked its loot: %+v %v", drop, ok)
	}
	off.achievements = rt.achievements
	if drop, ok := off.prepareSelectedDrop(lootDropItem("ITEM_ETC_GOLD_02"), at, "x", off.Now()); !ok || !drop.MonsterLoot {
		t.Fatalf("the loot is not marked: %+v %v", drop, ok)
	}
}

/*
================
TestAchievementsPvpKillsAndTheirRun

A kill the PvP rank pays counts for the killer in the kill's door, and so
does his run without dying (a best); the brake's fourth kill pays nothing
and counts nothing. A death ends the run. With the switch off nothing is
counted while the rank still pays; with the rank off its goals are out.
================
*/
func TestAchievementsPvpKillsAndTheirRun(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a, v, third := players[0], players[1], players[2]
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("1", "PVP_KILLS", "PVP", "PVP_KILL", "ANY", "3", "0"),
		part2Goal("2", "KILL_STREAK", "PVP", "KILL_STREAK", "ANY", "4", "0"))}
	kill := func(killer, victim *enterworld.Character) {
		t.Helper()
		rt.pvpRankKillInDoor(testDivision, killer, victim, playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, clock.NowMs())
		rt.advancePvpRank(clock.NowMs())
		rt.advanceAchievements(clock.NowMs())
		clock.Advance(time.Second)
	}
	for range 4 {
		kill(a, v)
	}
	if gains := pvpRankGains(t, frames[a.Name]); len(gains) != 3 {
		t.Fatalf("the killer was paid %d times, want 3", len(gains))
	}
	if part2Counter(a, "PVP_KILL") != 3 || part2Counter(a, "KILL_STREAK") != 3 || a.SrAchievements.Done[1] == 0 {
		t.Fatalf("the brake's kill counted: %+v", a.SrAchievements)
	}
	rt.endAchievementStreak(testDivision, a)
	kill(a, third)
	if part2Counter(a, "KILL_STREAK") != 3 || part2Counter(a, "PVP_KILL") != 4 {
		t.Fatalf("the run went on after a death: %+v", a.SrAchievements.Counters)
	}
	for range 3 {
		kill(a, third)
	}
	if part2Counter(a, "KILL_STREAK") != 3 {
		t.Fatalf("the brake let a fifth kill of the same victim run on: %+v", a.SrAchievements.Counters)
	}
	// Past the brake's window the first victim pays again: the run is four.
	clock.Advance(11 * time.Minute)
	kill(a, v)
	if part2Counter(a, "KILL_STREAK") != 4 || a.SrAchievements.Done[2] == 0 {
		t.Fatalf("a run of four: %+v", a.SrAchievements)
	}

	off, offClock, offPlayers, offFrames := newPvpRankTrio(t)
	off.pvpRankKillInDoor(testDivision, offPlayers[0], offPlayers[1], playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, offClock.NowMs())
	off.advancePvpRank(offClock.NowMs())
	if offPlayers[0].SrAchievements != nil || len(pvpRankGains(t, offFrames[offPlayers[0].Name])) != 1 {
		t.Fatal("the switch is off: a kill must pay and count nothing")
	}
	if table := part2ActionTable(t, achievements.Systems{}, part2Goal("1", "PVP_KILLS", "PVP", "PVP_KILL", "ANY", "3", "0"),
		part2Goal("9", "STONES", "ALCHEMY", "STONE_SUCCESS", "ANY", "1", "0")); table.Goal(1) != nil {
		t.Fatal("the PvP rank is off, yet its goal is in the table")
	}
}

/*
================
TestAchievementsTheDeathEndsTheRun

Every death settles through settlePlayerDeathInDoor, which ends the run.
================
*/
func TestAchievementsTheDeathEndsTheRun(t *testing.T) {
	rt, clock, players, _ := newPvpRankTrio(t)
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("2", "KILL_STREAK", "PVP", "KILL_STREAK", "ANY", "4", "0"))}
	a := players[0]
	rt.countAchievementPvpKillInDoor(testDivision, a, clock.NowMs())
	rt.countAchievementPvpKillInDoor(testDivision, a, clock.NowMs())
	rt.deps.Update(a, "test-death", func() bool {
		rt.settlePlayerDeathInDoor(testDivision, a, deathKiller{}, clock.NowMs())
		return true
	})
	rt.countAchievementPvpKillInDoor(testDivision, a, clock.NowMs())
	if run := rt.achievements.streaks[achievementsKey(testDivision, a)]; run != 1 || part2Counter(a, "KILL_STREAK") != 2 {
		t.Fatalf("after the death the run is %d, the best %d", run, part2Counter(a, "KILL_STREAK"))
	}
}

/*
================
TestAchievementsPvpRankHeld

The rank a character holds counts like a level: at a login (rank 1 is
held from the start level, rank 2 here by its XP), and when it rises.
================
*/
func TestAchievementsPvpRankHeld(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a := players[0]
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		[]string{"1", "1", "PVP_RANK", "1", "PVP", "PvP rank", "PVP_RANK", "ANY", "1", "0", "-", "10", "0", "Reach rank 1", "0"},
		[]string{"1", "2", "PVP_RANK", "2", "PVP", "PvP rank", "PVP_RANK", "ANY", "2", "0", "-", "10", "0", "Reach rank 2", "0"},
		[]string{"1", "3", "PVP_RANK", "3", "PVP", "PvP rank", "PVP_RANK", "ANY", "3", "0", "-", "10", "0", "Reach rank 3", "0"})}
	rt.pvpRank.records.Add(pvpRankRecordKey(testDivision, a), a.Name, 600)
	rt.AchievementsEntryFrames(testDivision, a)
	rt.advanceAchievements(clock.NowMs())
	if a.SrAchievements == nil || a.SrAchievements.Done[1] == 0 || a.SrAchievements.Done[2] == 0 || a.SrAchievements.Done[3] != 0 {
		t.Fatalf("after the login: %+v", a.SrAchievements)
	}
	window := achievementsWindow(t, frames[a.Name])
	if window == nil || window.Achievements[0].Have != 2 {
		t.Fatalf("the window after the login: %+v", window)
	}
	rt.pvpRankPay(testDivision, a, 2000, pvprank.GainWin, 0)
	rt.advanceAchievements(clock.NowMs())
	if a.SrAchievements.Done[3] == 0 || !hasNotice(frames[a.Name], "Achievement complete: PvP rank III") {
		t.Fatalf("the rise to rank 3: %+v", a.SrAchievements)
	}
}

/*
================
TestAchievementsBattlegroundMatches

A deathmatch to its end: everyone inside played it, the winners won it in
its mode and in ANY, and the kill the board credits counts. A cancelled
match counts its kills but no match. Off, nothing is noted.
================
*/
func TestAchievementsBattlegroundMatches(t *testing.T) {
	r := newTeamMatchRig(t)
	r.rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("1", "BG_PLAYED", "MODES", "MATCH_PLAYED", "ANY", "1", "0"),
		part2Goal("2", "TDM_WON", "MODES", "MATCH_WON", "TDM", "1", "0"),
		part2Goal("3", "CONQUEST_WON", "MODES", "MATCH_WON", "CONQUEST", "1", "0"),
		part2Goal("4", "BG_KILLS", "MODES", "MATCH_KILL", "ANY", "1", "0"),
		part2Goal("5", "FLAGS", "MODES", "FLAG_CAPTURE", "ANY", "1", "0"))}
	r.start(t)
	alpha, bravo, carol, delta := r.players[0], r.players[1], r.players[2], r.players[3]
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, r.now.UnixMilli())
	r.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond)
	r.rt.advanceAchievements(r.now.UnixMilli())
	for _, c := range []*enterworld.Character{alpha, carol} {
		if part2Counter(c, "MATCH_PLAYED:ANY") != 1 || part2Counter(c, "MATCH_WON:TDM") != 1 || c.SrAchievements.Done[2] == 0 {
			t.Fatalf("winner %s: %+v", c.Name, c.SrAchievements)
		}
	}
	if part2Counter(alpha, "MATCH_KILL") != 1 || part2Counter(carol, "MATCH_KILL") != 0 || part2Counter(alpha, "FLAG_CAPTURE") != 0 ||
		part2Counter(alpha, "MATCH_WON:CONQUEST") != 0 {
		t.Fatalf("the kills and flags: %+v", alpha.SrAchievements.Counters)
	}
	for _, c := range []*enterworld.Character{bravo, delta} {
		if part2Counter(c, "MATCH_PLAYED:ANY") != 1 || part2Counter(c, "MATCH_WON:TDM") != 0 {
			t.Fatalf("loser %s: %+v", c.Name, c.SrAchievements)
		}
	}

	void := newTeamMatchRig(t)
	void.rt.achievements = &achievementsRuntime{table: r.rt.achievements.table}
	cancelled := void.start(t)
	killer := void.players[0]
	void.rt.recordFlagWarDeath(testDivision, void.players[1], killer, void.now.UnixMilli())
	cancelled.mu.Lock()
	cancelled.tdm.cancelled = true
	void.rt.teamMatchEnd(cancelled, void.now.UnixMilli())
	work, _ := void.rt.teamMatchDrain(cancelled, true)
	cancelled.mu.Unlock()
	if len(work.achievementNotes) != 1 || work.achievementNotes[0].name != killer.Name || work.achievementNotes[0].match.Played ||
		work.achievementNotes[0].match.Kills != 1 {
		t.Fatalf("a cancelled match noted %+v", work.achievementNotes)
	}

	off := newTeamMatchRig(t)
	match := off.start(t)
	match.mu.Lock()
	off.rt.teamMatchEnd(match, off.now.UnixMilli())
	quiet, _ := off.rt.teamMatchDrain(match, true)
	match.mu.Unlock()
	if len(quiet.achievementNotes) != 0 {
		t.Fatalf("the switch is off, yet the match noted %+v", quiet.achievementNotes)
	}
}

/*
================
TestAchievementsTowerFloorsAndBossRewards

A floor passed and a world boss reward are counted on the tick; the
reward's own items count as finds. The tower keeps the best floor.
================
*/
func TestAchievementsTowerFloorsAndBossRewards(t *testing.T) {
	rt, c, _, _ := achievementsPayRuntime(t)
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("1", "TOWER", "MODES", "TOWER_FLOOR", "ANY", "10", "0"),
		part2Goal("2", "DAILY_BOSS", "UNIQUES", "BOSS_REWARD", "DAILY", "1", "0"))}
	rt.noteAchievementDeeds(testDivision, c.Name, achievements.Deeds{TowerFloor: 12})
	rt.noteAchievementDeeds(testDivision, c.Name, achievements.Deeds{TowerFloor: 4})
	rt.noteAchievementDeeds(testDivision, c.Name, achievements.Deeds{})
	if len(rt.achievements.pending) != 2 {
		t.Fatalf("%d works written down, want 2 (nothing to count writes nothing)", len(rt.achievements.pending))
	}
	rt.noteAchievementBossReward(worldBossKill{division: testDivision}, c, "DAILY", nil)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if part2Counter(c, "TOWER_FLOOR") != 12 || c.SrAchievements.Done[1] == 0 || c.SrAchievements.Done[2] == 0 {
		t.Fatalf("the tower and the boss: %+v", c.SrAchievements)
	}
}

/*
================
TestAchievementsWorldBossPartyWinsTheFirstTogether

The world boss's first kill: the killing blow's party (the killer and his
mate, both paid) wins the Server First together; a damager outside the
party is paid but wins nothing. Everyone online reads one line naming
both.
================
*/
func TestAchievementsWorldBossPartyWinsTheFirstTogether(t *testing.T) {
	near, mate, other := instanceWorldTestCharacter(11, "Near"), instanceWorldTestCharacter(12, "Mate"), instanceWorldTestCharacter(13, "Other")
	rt, clock, pushed := worldBossFixture(t, "1", near, mate, other)
	firsts, err := achievements.OpenFirsts(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rt.achievements = &achievementsRuntime{firsts: firsts, table: part2ActionTable(t, part2Systems,
		part2Goal("2", "DAILY_BOSS", "UNIQUES", "BOSS_REWARD", "DAILY", "1", "10"))}
	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Members: []uint32{enterworld.ObjectIDForCharacter(near), enterworld.ObjectIDForCharacter(mate)}}}
	}
	var everyone [][]wire.Frame
	rt.PushShardPeerFrames = func(_, except string, frames []wire.Frame) {
		if except == "" {
			everyone = append(everyone, frames)
		}
	}
	rt.UpdateExperience = func(*enterworld.Character, int64, int64, uint32) ([]wire.Frame, bool) { return nil, true }
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	worldBossTestKill(t, rt, clock, near, mate, other)
	rt.advanceAchievements(clock.NowMs())
	claim, taken := firsts.Of(2)
	if !taken || len(claim.By) != 2 || claim.By[0].Name != "Near" || claim.By[1].Name != "Mate" || claim.Party == "" {
		t.Fatalf("the claim %+v", claim)
	}
	for _, c := range []*enterworld.Character{near, mate} {
		if c.SrAchievements.Titles[10] == 0 || !hasNotice(pushed[c.Name], "New title unlocked: First Party") {
			t.Fatalf("%s lacks the party's title: %+v", c.Name, c.SrAchievements)
		}
	}
	if other.SrAchievements.Done[2] == 0 || other.SrAchievements.Titles[10] != 0 {
		t.Fatalf("the damager outside the party: %+v", other.SrAchievements)
	}
	if len(everyone) != 1 || noticeFrameText(everyone[0][0]) != "Near, Mate is the first on the server: DAILY_BOSS!" {
		t.Fatalf("everyone read %+v", everyone)
	}
}

/*
================
TestAchievementsWorldBossWithoutAPartyStaysOpen

A BOSS_REWARD Server First goes to a party of the killing blow only: a
finisher who carries no kill's token leaves it open.
================
*/
func TestAchievementsWorldBossWithoutAPartyStaysOpen(t *testing.T) {
	rt, c, _, _ := achievementsPayRuntime(t)
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("2", "DAILY_BOSS", "UNIQUES", "BOSS_REWARD", "DAILY", "1", "10"))}
	rt.achievements.firsts, _ = achievements.OpenFirsts("")
	rt.noteAchievementBossReward(worldBossKill{division: testDivision}, c, "DAILY", nil)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if _, taken := rt.achievements.firsts.Of(2); taken || c.SrAchievements.Done[2] == 0 {
		t.Fatalf("a reward outside the killing blow's party won the first: %+v", c.SrAchievements)
	}
}

/*
================
lootDropItem

A kill's pick of one codename, as the loot roll hands it over.
================
*/
func lootDropItem(codename string) loot.DropItem {
	return loot.DropItem{Codename: codename, Count: 1, Assigned: true}
}

/*
================
part2Stored

A stored character of the division beside c: same fixture, own id and
name, finished goals done (goal id to Unix ms).
================
*/
func part2Stored(rt *Runtime, base *enterworld.Character, id int64, name string, done map[uint32]int64) *enterworld.Character {
	stored := *base
	stored.ID, stored.Name, stored.MissionInventory = id, name, nil
	stored.SrAchievements = nil
	if done != nil {
		stored.SrAchievements = &domain.SrAchievements{Done: done}
	}
	source := fixtureCharacters(rt.deps.(*enterworld.Deps).Characters)
	source[testDivision] = append(source[testDivision], &stored)
	return &stored
}
