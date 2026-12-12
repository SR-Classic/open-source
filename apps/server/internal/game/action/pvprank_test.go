/*
===========================================================================

pvprank_test.go - which kill pays PvP XP, whom, and what the players are told

===========================================================================
*/

package action

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pk"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/simulation"
	"opensro.online/server/internal/testsupport/gamedatatest"
)

// pvpRankTestStart is the start level of the test table; the zone pair's
// characters are level 5.
const pvpRankTestStart = 5

/*
================
pvpRankTestTable

The rules with the test's start level and three ranks; skill is
every rank's icon skill (0 = none).
================
*/
func pvpRankTestTable(t *testing.T, skill uint32) *pvprank.Table {
	t.Helper()
	table, err := pvprank.Compile([][]string{
		{"1", "start_level", fmt.Sprint(pvpRankTestStart)}, {"1", "kill_xp", "100"}, {"1", "kill_xp_min", "30"},
		{"1", "higher_rank_percent", "25"}, {"1", "lower_rank_percent", "5"},
		{"1", "assist_xp", "25"}, {"1", "assist_seconds", "10"}, {"1", "party_assist_metres", "150"},
		{"1", "brake_kills", "3"}, {"1", "brake_minutes", "10"},
		{"1", "vehicle_xp", "10"}, {"1", "transport_xp", "20"},
		{"1", "win_xp", "150"}, {"1", "flag_xp", "75"}, {"1", "point_xp", "40"},
		{"1", "first_rank_xp", "500"}, {"1", "rank_growth_percent", "40"},
	}, [][]string{
		{"1", "1", "Recruit", fmt.Sprint(skill)}, {"1", "2", "Fighter", fmt.Sprint(skill)}, {"1", "3", "Veteran", fmt.Sprint(skill)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
newPvpRankTrio

The zone pair inside its zone plus a third player beside them, with the
PvP rank running and every pushed frame kept by character name.
================
*/
func newPvpRankTrio(t *testing.T) (*Runtime, *fakeClock, [3]*enterworld.Character, map[string][]wire.Frame) {
	t.Helper()
	rt, clock, a, v := newPvpZonePair(t, true)
	third := *a
	third.ID, third.Name = 5, "third"
	world := *a.World
	spawn := *world.Spawn
	world.Spawn = &spawn
	third.World = &world
	deps := rt.deps.(*enterworld.Deps)
	fixtureCharacters(deps.Characters)[testDivision] = append(fixtureCharacters(deps.Characters)[testDivision], &third)
	placePvpZoneActor(rt, &third, pvpZoneTestRegion)
	rt.pvpRank = &pvpRankRuntime{table: pvpRankTestTable(t, 0), ledger: pvprank.NewLedger(), skills: map[uint32]bool{}}
	rt.pvpRank.records, _ = pvprank.OpenRecords("")
	frames := map[string][]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, pushed []wire.Frame) {
		frames[name] = append(frames[name], pushed...)
	}
	return rt, clock, [3]*enterworld.Character{a, v, &third}, frames
}

/*
================
pvpRankGains

The gains among the frames a character was pushed, oldest first.
================
*/
func pvpRankGains(t *testing.T, frames []wire.Frame) []pvprank.Gain {
	t.Helper()
	var gains []pvprank.Gain
	for _, frame := range frames {
		if frame.Opcode != pvprank.OpState {
			continue
		}
		var state pvprank.State
		if err := json.Unmarshal(frame.Payload, &state); err != nil {
			t.Fatal(err)
		}
		if state.Gain != nil {
			gains = append(gains, *state.Gain)
		}
	}
	return gains
}

/*
================
TestPvpRankOffPaysNothing

Without the setting a kill writes nothing down and tells nobody anything.
================
*/
func TestPvpRankOffPaysNothing(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	rt.pvpRank = nil
	a, v := players[0], players[1]
	rt.notePvpRankHit(testDivision, v, players[2], clock.NowMs())
	rt.notePvpRankHelp(testDivision, players[2], a, clock.NowMs())
	rt.pvpRankKillInDoor(testDivision, a, v, playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, clock.NowMs())
	rt.advancePvpRank(clock.NowMs())
	if len(frames) != 0 || rt.PvpRankEntryFrames(testDivision, a) != nil || rt.PvpRankOn() {
		t.Fatalf("the rank is off, yet %+v was sent", frames)
	}
}

/*
================
TestPvpRankZoneKillPaysKillerAndAssists

A zone kill pays the killer 100 XP on the next tick. The third player
gets one assist of 25 although he both hit the victim and stands in the
killer's party; a party member who did nothing gets the party assist.
================
*/
func TestPvpRankZoneKillPaysKillerAndAssists(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a, v, third := players[0], players[1], players[2]
	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(third)}}}
	}
	now := clock.NowMs()
	rt.notePvpRankHit(testDivision, v, third, now)
	rt.notePvpRankHit(testDivision, v, a, now)
	rt.pvpRankKillInDoor(testDivision, a, v, playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, now)
	if len(frames) != 0 {
		t.Fatal("the kill was paid inside the door, before the tick")
	}
	rt.advancePvpRank(now)
	victim := enterworld.ObjectIDForCharacter(v)
	if gains := pvpRankGains(t, frames[a.Name]); len(gains) != 1 || gains[0].XP != 100 || gains[0].Kind != pvprank.GainKill || gains[0].Target != victim {
		t.Fatalf("the killer read %+v", gains)
	}
	if gains := pvpRankGains(t, frames[third.Name]); len(gains) != 1 || gains[0].XP != 25 || gains[0].Kind != pvprank.GainAssist {
		t.Fatalf("the helper read %+v, want one assist", gains)
	}
	if len(frames[v.Name]) != 0 {
		t.Fatalf("the victim read %+v", frames[v.Name])
	}
	if xp := rt.pvpRank.records.XP(pvpRankRecordKey(testDivision, a)); xp != 100 {
		t.Fatalf("the killer holds %d XP", xp)
	}

	// The same party without a hit: the party assist.
	clock.Advance(time.Minute)
	now = clock.NowMs()
	rt.pvpRankKillInDoor(testDivision, a, v, playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, now)
	rt.advancePvpRank(now)
	if gains := pvpRankGains(t, frames[third.Name]); len(gains) != 2 || gains[1].Kind != pvprank.GainParty || gains[1].XP != 25 {
		t.Fatalf("the party member read %+v", gains)
	}
	// A helping cast on the killer, from outside his party.
	rt.RewardParties = nil
	clock.Advance(time.Minute)
	now = clock.NowMs()
	rt.notePvpRankHelp(testDivision, third, a, now)
	rt.pvpRankKillInDoor(testDivision, a, v, playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, now)
	rt.advancePvpRank(now)
	if gains := pvpRankGains(t, frames[third.Name]); len(gains) != 3 || gains[2].Kind != pvprank.GainAssist {
		t.Fatalf("the healer read %+v", gains)
	}
}

/*
================
TestPvpRankBrakeHoldsTheKillNotTheAssist

In the open world the fourth kill of the same victim inside the window
pays the killer nothing, and still pays the assist.
================
*/
func TestPvpRankBrakeHoldsTheKillNotTheAssist(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a, v, third := players[0], players[1], players[2]
	for kill := 0; kill < 4; kill++ {
		now := clock.NowMs()
		rt.notePvpRankHit(testDivision, v, third, now)
		rt.pvpRankKillInDoor(testDivision, a, v, playerKill{kind: pk.DeathSpecialWorld, victimLevel: 5}, now)
		rt.advancePvpRank(now)
		clock.Advance(time.Second)
	}
	if gains := pvpRankGains(t, frames[a.Name]); len(gains) != 3 {
		t.Fatalf("the killer was paid %d times, want 3", len(gains))
	}
	if gains := pvpRankGains(t, frames[third.Name]); len(gains) != 4 {
		t.Fatalf("the helper was paid %d times, want 4", len(gains))
	}
}

/*
================
TestPvpRankWhichKillsCount

A job kill counts; a cape kill, a murder and a guild war do not; a match
(the special world outside every zone) counts without a brake; a player
under the start level neither pays nor is paid.
================
*/
func TestPvpRankWhichKillsCount(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a, v := players[0], players[1]
	paid := func() int { return len(pvpRankGains(t, frames[a.Name])) }
	kill := func(kind pk.DeathKind, victimLevel int64) {
		rt.pvpRankKillInDoor(testDivision, a, v, playerKill{kind: kind, victimLevel: victimLevel}, clock.NowMs())
		rt.advancePvpRank(clock.NowMs())
	}
	for _, kind := range []pk.DeathKind{pk.DeathTeam, pk.DeathPlayer, pk.DeathGuildWar} {
		kill(kind, 5)
	}
	if paid() != 0 {
		t.Fatalf("a cape kill, a murder or a guild war was paid: %+v", frames[a.Name])
	}
	kill(pk.DeathJob, 5)
	if paid() != 1 {
		t.Fatal("a job kill was not paid")
	}
	kill(pk.DeathJob, 4)
	if paid() != 1 {
		t.Fatal("a victim under the start level was paid for")
	}
	low := int64(4)
	a.Level = &low
	kill(pk.DeathJob, 5)
	if paid() != 1 {
		t.Fatal("a killer under the start level was paid")
	}
	level := int64(5)
	a.Level = &level
	// Outside every zone a special world is a match: five kills, five payments.
	rt.PvpZones = nil
	before := paid()
	for range 5 {
		kill(pk.DeathSpecialWorld, 5)
	}
	if paid() != before+5 {
		t.Fatalf("a match paid %d of 5 kills", paid()-before)
	}
}

/*
================
TestPvpRankEntryAndUnlock

A character entering the world reads his standing; below the start level
it says what level unlocks the rank, and reaching the level tells him
anew on his next look.
================
*/
func TestPvpRankEntryAndUnlock(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a := players[0]
	low := int64(pvpRankTestStart - 1)
	a.Level = &low
	if err := rt.AdmitCharacterSession(testDivision, a.Name, 1); err != nil {
		t.Fatal(err)
	}
	packets := rt.PvpRankEntryFrames(testDivision, a)
	if len(packets) != 1 {
		t.Fatalf("%d entry packets", len(packets))
	}
	var state pvprank.State
	if err := json.Unmarshal(packets[0].Payload, &state); err != nil {
		t.Fatal(err)
	}
	if state.Unlocked || state.StartLevel != pvpRankTestStart {
		t.Fatalf("below the start level the entry read %+v", state)
	}
	rt.advancePvpRank(clock.NowMs())
	if len(frames[a.Name]) != 0 {
		t.Fatal("an unchanged player was told again")
	}
	level := int64(pvpRankTestStart)
	a.Level = &level
	clock.Advance(pvpRankCheckMs * time.Millisecond)
	rt.advancePvpRank(clock.NowMs())
	if len(frames[a.Name]) != 1 {
		t.Fatalf("reaching the start level sent %d frames", len(frames[a.Name]))
	}
	if err := json.Unmarshal(frames[a.Name][0].Payload, &state); err != nil || !state.Unlocked || state.Rank != 1 || state.Name != "Recruit" {
		t.Fatalf("at the start level he read %+v (%v)", state, err)
	}
}

/*
================
TestPvpRankIconFollowsWherePvpIsOn

Inside a zone the rank's icon is worn, once; outside it comes off again.
================
*/
func TestPvpRankIconFollowsWherePvpIsOn(t *testing.T) {
	rt, clock, players, _ := newPvpRankTrio(t)
	a := players[0]
	rt.deps.(*enterworld.Deps).Skills = enterworld.NewTextdataSkills(gamedatatest.TextdataDir(t))
	rt.pvpRank.table = pvpRankTestTable(t, pvpZoneRunBuffSkill)
	rt.pvpRank.skills = rt.pvpRank.table.Skills()
	if err := rt.AdmitCharacterSession(testDivision, a.Name, 1); err != nil {
		t.Fatal(err)
	}
	rt.PvpRankEntryFrames(testDivision, a)
	worn := func() int {
		count := 0
		for _, effect := range rt.effects.Snapshot(testDivision, a.Name) {
			if effect.SkillID == pvpZoneRunBuffSkill && !effect.StopRequested {
				count++
			}
		}
		return count
	}
	for range 3 {
		rt.advancePvpRank(clock.NowMs())
		clock.Advance(pvpRankCheckMs * time.Millisecond)
	}
	if worn() != 1 {
		t.Fatalf("inside the zone he wears %d icons, want 1", worn())
	}
	placePvpZoneActor(rt, a, pvpZoneRunTown)
	rt.advancePvpRank(clock.NowMs())
	if worn() != 0 {
		t.Fatalf("outside the zone he still wears %d icons", worn())
	}
	if _, online := rt.pvpRank.present.Load(simulation.WorldKey(testDivision, a.Name)); !online {
		t.Fatal("an online player left the list")
	}
	rt.characterAdmissions.Delete(simulation.WorldKey(testDivision, a.Name))
	clock.Advance(pvpRankCheckMs * time.Millisecond)
	rt.advancePvpRank(clock.NowMs())
	if _, online := rt.pvpRank.present.Load(simulation.WorldKey(testDivision, a.Name)); online {
		t.Fatal("a player who left stayed on the list")
	}
}
