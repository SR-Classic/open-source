/*
===========================================================================

pvpzonerunbuff_test.go - a run's clock and cooldown as buff icons

===========================================================================
*/

package action

import (
	"fmt"
	"testing"
	"time"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/testsupport/gamedatatest"
)

// pvpZoneRunBuffSkill is a timed buff of the game's own table without any
// effect on the game (SKILL_EVENT_FLAG_GET_01, sixty seconds).
const pvpZoneRunBuffSkill uint32 = 30611

/*
================
newPvpZoneRunBuffPair

The run pair with the game's skill table and a run whose clock and
cooldown cells hold the given skills; both times are sixty seconds.
================
*/
func newPvpZoneRunBuffPair(t *testing.T, clock, cooldown uint32) (*Runtime, *fakeClock, *enterworld.Character, *enterworld.Character) {
	t.Helper()
	rt, clockwork, a, v := newPvpZonePair(t, true)
	rt.deps.(*enterworld.Deps).Skills = enterworld.NewTextdataSkills(gamedatatest.TextdataDir(t))
	if err := rt.PvpZones.AddRuns(
		[][]string{{"1", "TEST", pvpZoneRunGate, "2", "1", "0", "60", "60", fmt.Sprint(clock), fmt.Sprint(cooldown)}},
		[][]string{{"1", "TEST", fmt.Sprint(pvpZoneTestRegion), "10", "0", "10"}},
	); err != nil {
		t.Fatal(err)
	}
	placePvpZoneActor(rt, a, pvpZoneRunTown)
	placePvpZoneActor(rt, v, pvpZoneRunTown)
	a.BattleUntilMs, v.BattleUntilMs = 0, 0
	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Order: 7, LeaderID: enterworld.ObjectIDForCharacter(a),
			Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(v)}}}
	}
	return rt, clockwork, a, v
}

/*
================
pvpZoneRunBuffTokens

The instance tokens of the test buff c carries.
================
*/
func pvpZoneRunBuffTokens(rt *Runtime, c *enterworld.Character) []uint32 {
	var tokens []uint32
	for _, effect := range rt.effects.Snapshot(testDivision, c.Name) {
		if effect.SkillID == pvpZoneRunBuffSkill && !effect.StopRequested {
			tokens = append(tokens, effect.InstanceToken)
		}
	}
	return tokens
}

/*
================
TestPvpZoneRunBuffRowsMustAgreeWithTheRun

A buff cell names a buff row of the skill table that lasts as long as its
time of the run row; anything else stops the boot. Empty cells need none.
================
*/
func TestPvpZoneRunBuffRowsMustAgreeWithTheRun(t *testing.T) {
	rt, _, _, _ := newPvpZoneRunBuffPair(t, pvpZoneRunBuffSkill, pvpZoneRunBuffSkill)
	skills := rt.deps.SkillData()
	if err := checkPvpZoneRunBuffs(rt.PvpZones, skills); err != nil {
		t.Fatalf("a buff row that agrees was refused: %v", err)
	}
	for name, row := range map[string][]string{
		"a clock that lasts longer than the buff": {"1", "TEST", pvpZoneRunGate, "2", "1", "0", "61", "60", fmt.Sprint(pvpZoneRunBuffSkill), "0"},
		"a cooldown shorter than the buff":        {"1", "TEST", pvpZoneRunGate, "2", "1", "0", "60", "59", "0", fmt.Sprint(pvpZoneRunBuffSkill)},
		"a skill the table does not hold":         {"1", "TEST", pvpZoneRunGate, "2", "1", "0", "60", "60", "4000000000", "0"},
	} {
		table := compilePvpZone(t, "1", "xxx", nil)
		if err := table.AddRuns([][]string{row}, [][]string{{"1", "TEST", fmt.Sprint(pvpZoneTestRegion), "10", "0", "10"}}); err != nil {
			t.Fatal(err)
		}
		if err := checkPvpZoneRunBuffs(table, skills); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	table := compilePvpZone(t, "1", "xxx", nil)
	if err := table.AddRuns(
		[][]string{{"1", "TEST", pvpZoneRunGate, "2", "1", "0", "61", "59"}},
		[][]string{{"1", "TEST", fmt.Sprint(pvpZoneTestRegion), "10", "0", "10"}},
	); err != nil || checkPvpZoneRunBuffs(table, nil) != nil {
		t.Fatalf("a run without buffs needs skill data: %v", err)
	}
	if err := table.AddRuns([][]string{{"1", "TEST", "GATE_B", "2", "1", "0", "60", "60", "clock", "0"}}, nil); err == nil {
		t.Fatal("a buff cell that is a word was accepted")
	}
}

/*
================
TestPvpZoneRunBuffsFollowTheRun

The start puts the clock on every member; the end of a member's run takes
it off and puts the cooldown on, also on a dead member; a run without a
cooldown buff leaves nothing behind.
================
*/
func TestPvpZoneRunBuffsFollowTheRun(t *testing.T) {
	// The fixture cannot build a world entry with the game's whole skill
	// table, so the members join by hand and take the start's own step.
	rt, clock, a, v := newPvpZoneRunBuffPair(t, pvpZoneRunBuffSkill, pvpZoneRunBuffSkill)
	_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
	joinPvpZoneRun(rt, clock, a, v)
	clocks := map[string]uint32{}
	for _, c := range []*enterworld.Character{a, v} {
		rt.setPvpZoneRunBuff(testDivision, c, run.ClockSkill, int64(run.Seconds)*pvpZoneRunSecondMs)
		rt.setPvpZoneRunBuff(testDivision, c, run.ClockSkill, int64(run.Seconds)*pvpZoneRunSecondMs)
		tokens := pvpZoneRunBuffTokens(rt, c)
		if len(tokens) != 1 {
			t.Fatalf("%s carries %d clock buffs after the start, want 1", c.Name, len(tokens))
		}
		clocks[c.Name] = tokens[0]
	}
	dead := int64(0)
	v.CurrentHP = &dead
	for _, c := range []*enterworld.Character{a, v} {
		rt.endPvpZoneRun(testDivision, c)
		tokens := pvpZoneRunBuffTokens(rt, c)
		if len(tokens) != 1 || tokens[0] == clocks[c.Name] {
			t.Fatalf("%s carries %v after his run, want one new cooldown buff in place of clock %d", c.Name, tokens, clocks[c.Name])
		}
	}

	rt, clock, a, _ = newPvpZoneRunBuffPair(t, pvpZoneRunBuffSkill, 0)
	_, run, _ = rt.PvpZones.RunByGate(pvpZoneRunGate)
	joinPvpZoneRun(rt, clock, a)
	rt.setPvpZoneRunBuff(testDivision, a, run.ClockSkill, int64(run.Seconds)*pvpZoneRunSecondMs)
	rt.endPvpZoneRun(testDivision, a)
	if tokens := pvpZoneRunBuffTokens(rt, a); len(tokens) != 0 {
		t.Fatalf("a run without a cooldown buff left %v behind", tokens)
	}
}

/*
================
TestPvpZoneRunCooldownBuffReturnsAtLogin

A buff without an effect is not kept across a logout, the cooldown is: a
character admitted while he still waits carries the icon again, and one
whose wait is over does not.
================
*/
func TestPvpZoneRunCooldownBuffReturnsAtLogin(t *testing.T) {
	rt, clock, a, _ := newPvpZoneRunBuffPair(t, 0, pvpZoneRunBuffSkill)
	joinPvpZoneRun(rt, clock, a)
	rt.endPvpZoneRun(testDivision, a)
	rt.effects.Forget(testDivision, a.Name)
	if tokens := pvpZoneRunBuffTokens(rt, a); len(tokens) != 0 {
		t.Fatalf("the logout kept %v", tokens)
	}
	rt.restorePvpZoneRunBuffLocked(testDivision, a.Name)
	if tokens := pvpZoneRunBuffTokens(rt, a); len(tokens) != 1 {
		t.Fatalf("a waiting character came back with %d cooldown buffs, want 1", len(tokens))
	}

	rt.effects.Forget(testDivision, a.Name)
	clock.Advance(61 * time.Second)
	rt.restorePvpZoneRunBuffLocked(testDivision, a.Name)
	if tokens := pvpZoneRunBuffTokens(rt, a); len(tokens) != 0 {
		t.Fatalf("a character whose wait is over came back with %v", tokens)
	}
}
