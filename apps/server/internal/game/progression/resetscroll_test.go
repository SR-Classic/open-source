/*
===========================================================================

resetscroll_test.go - a reset gives back exactly what the level and the tables say

The stat reset writes the level's own totals and refuses any record that
does not already add up to them; the skill reset refunds the authored
price of every rank and is whole or nothing.

===========================================================================
*/

package progression

import (
	"encoding/json"
	"reflect"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/resetscroll"
)

/*
================
resetTestCharacter

A character at a level with its points split as told. free is what is
left of the level's points after the two spends.
================
*/
func resetTestCharacter(level, spentStr, spentInt int64) *enterworld.Character {
	c := testCharacter()
	c.Level, c.MaxLevel = int64Ptr(level), int64Ptr(level)
	c.Strength = int64Ptr(level + 19 + spentStr)
	c.Intellect = int64Ptr(level + 19 + spentInt)
	c.StatPoints = int64Ptr(3*(level-1) - spentStr - spentInt)
	return c
}

/*
================
TestStatResetWritesTheLevelsOwnTotals

At every level and every split: STR = INT = level + 19 and the pool is
3 x (level - 1), neither a point more nor a point less.
================
*/
func TestStatResetWritesTheLevelsOwnTotals(t *testing.T) {
	for _, level := range []int64{2, 10, 59, 60, 61, 80, 90, 110} {
		earned := 3 * (level - 1)
		for _, split := range [][2]int64{{earned, 0}, {0, earned}, {1, 0}, {earned / 2, earned - earned/2}, {7, 2}} {
			if split[0]+split[1] > earned {
				continue
			}
			c := resetTestCharacter(level, split[0], split[1])
			frames, outcome := newTestRuntime(c).StatResetUpdater()(c)
			if outcome != resetscroll.OutcomeDone || *c.Strength != level+19 || *c.Intellect != level+19 || *c.StatPoints != earned {
				t.Fatalf("level %d split %v: outcome %d STR %d INT %d points %d; want %d %d %d",
					level, split, outcome, *c.Strength, *c.Intellect, *c.StatPoints, level+19, level+19, earned)
			}
			var word, stats, pool bool
			for _, frame := range frames {
				word = word || frame.Opcode == resetscroll.OpDone
				stats = stats || frame.Opcode == wire.OpBaseStats
				if frame.Opcode == wire.OpPointsUpdate && frame.Payload[0] == wire.PointsTypeStat {
					pool = int64(frame.Payload[1])|int64(frame.Payload[2])<<8 == earned
				}
			}
			if !word || !stats || !pool || frames[0].Opcode != resetscroll.OpDone {
				t.Fatalf("level %d: frames %v lack the word first, the stat block or the absolute pool", level, frames)
			}
		}
	}
}

/*
================
TestStatResetCountsTheHighestLevelReached

A character below its highest level holds the points of that level.
================
*/
func TestStatResetCountsTheHighestLevelReached(t *testing.T) {
	c := resetTestCharacter(60, 100, 77)
	c.Level = int64Ptr(58)
	if _, outcome := newTestRuntime(c).StatResetUpdater()(c); outcome != resetscroll.OutcomeDone ||
		*c.Strength != 79 || *c.Intellect != 79 || *c.StatPoints != 177 {
		t.Fatalf("outcome %d STR %d INT %d points %d; want 79 79 177", outcome, *c.Strength, *c.Intellect, *c.StatPoints)
	}
}

/*
================
TestStatResetRefusesARecordThatDoesNotAddUp

A point too many or too few, a stat under its automatic value, a negative
pool: each is refused and the record stays byte for byte.
================
*/
func TestStatResetRefusesARecordThatDoesNotAddUp(t *testing.T) {
	for name, bend := range map[string]func(*enterworld.Character){
		"one point too many in the pool": func(c *enterworld.Character) { *c.StatPoints++ },
		"one point too few in the pool":  func(c *enterworld.Character) { *c.StatPoints-- },
		"a boosted strength":             func(c *enterworld.Character) { *c.Strength += 50 },
		"a boosted intellect":            func(c *enterworld.Character) { *c.Intellect += 1 },
		"strength under its base":        func(c *enterworld.Character) { *c.Strength = 20; *c.StatPoints += 70 },
		"a negative pool":                func(c *enterworld.Character) { *c.StatPoints = -1; *c.Strength += 12 },
		"no strength on record":          func(c *enterworld.Character) { c.Strength = nil },
		"a level past the wire byte":     func(c *enterworld.Character) { *c.MaxLevel = 300 },
	} {
		t.Run(name, func(t *testing.T) {
			c := resetTestCharacter(60, 11, 0)
			bend(c)
			before, _ := json.Marshal(c)
			frames, outcome := newTestRuntime(c).StatResetUpdater()(c)
			after, _ := json.Marshal(c)
			if outcome != resetscroll.OutcomeMismatch || len(frames) != 0 || string(before) != string(after) {
				t.Fatalf("outcome %d with %d frames, changed=%v; want a mismatch that touches nothing",
					outcome, len(frames), string(before) != string(after))
			}
		})
	}
}

/*
================
TestStatResetWithNothingSpentAndUsedAgain

Nothing spent is nothing to reset, and a second use right after a reset
is the same: the totals cannot grow by repeating.
================
*/
func TestStatResetWithNothingSpentAndUsedAgain(t *testing.T) {
	c := resetTestCharacter(60, 0, 0)
	rt := newTestRuntime(c)
	if frames, outcome := rt.StatResetUpdater()(c); outcome != resetscroll.OutcomeNothing || len(frames) != 0 {
		t.Fatalf("nothing spent: outcome %d, %d frames", outcome, len(frames))
	}
	c = resetTestCharacter(60, 50, 60)
	rt = newTestRuntime(c)
	if _, outcome := rt.StatResetUpdater()(c); outcome != resetscroll.OutcomeDone {
		t.Fatalf("first use: outcome %d", outcome)
	}
	for use := 2; use <= 4; use++ {
		if _, outcome := rt.StatResetUpdater()(c); outcome != resetscroll.OutcomeNothing ||
			*c.Strength != 79 || *c.Intellect != 79 || *c.StatPoints != 177 {
			t.Fatalf("use %d: outcome %d STR %d INT %d points %d", use, outcome, *c.Strength, *c.Intellect, *c.StatPoints)
		}
	}
}

/*
================
resetTestSkills

Two paid skills (one of three ranks, one of two), a skill of the creation
set that costs nothing, and a chain child no character may hold.
================
*/
func resetTestSkills() withdrawalTestCatalog {
	return withdrawalTestCatalog{staticSkills{
		1:  {ID: 1, Group: 172, Level: 1},
		10: {ID: 10, Group: 100, Level: 1, SPCost: 2},
		11: {ID: 11, Group: 100, Level: 2, SPCost: 7},
		12: {ID: 12, Group: 100, Level: 3, SPCost: 13},
		20: {ID: 20, Group: 200, Level: 1, SPCost: 5, Prerequisites: [3]enterworld.SkillRequirement{{ID: 100, Level: 2}}},
		21: {ID: 21, Group: 200, Level: 2, SPCost: 40},
		30: {ID: 30, Group: 300, Level: 1, SPCost: 3, ChainSub: true},
	}}
}

/*
================
resetSkillRuntime
================
*/
func resetSkillRuntime(c *enterworld.Character) *Runtime {
	rt := newTestRuntime(c)
	rt.deps.(*enterworld.Deps).Skills = resetTestSkills()
	return rt
}

/*
================
TestSkillResetRefundsEveryAuthoredRank

Skills 12 (2+7+13) and 21 (5+40) and masteries at 6 (0+1+1+1+2+2) and 4
(0+1+1+1): 67 + 7 + 3 = 77 points back on top of the 100 held. The free
skill stays, every mastery is 0, and only the forgotten skills' shortcuts
are emptied.
================
*/
func TestSkillResetRefundsEveryAuthoredRank(t *testing.T) {
	c := testCharacter()
	c.Skills = []uint32{1, 12, 21}
	c.Masteries[0].Level, c.Masteries[1].Level = 6, 4
	c.QuickSlots = []enterworld.QuickSlotBinding{
		{Slot: 0, Kind: 0x49, Payload: 12}, {Slot: 1, Kind: 0x49, Payload: 1},
		{Slot: 2, Kind: 0x46, Payload: 12}, {Slot: 41, Kind: 0x49, Payload: 21},
	}
	frames, forgotten, outcome := resetSkillRuntime(c).SkillResetUpdater()(c)
	if outcome != resetscroll.OutcomeDone || *c.SkillPoints != 177 || !reflect.DeepEqual(c.Skills, []uint32{1}) ||
		!reflect.DeepEqual(forgotten, []uint32{12, 21}) {
		t.Fatalf("outcome %d points %d skills %v forgotten %v; want 177, [1], [12 21]", outcome, *c.SkillPoints, c.Skills, forgotten)
	}
	for _, mastery := range c.Masteries {
		if mastery.Level != 0 {
			t.Fatalf("mastery %d left at level %d", mastery.ID, mastery.Level)
		}
	}
	want := []enterworld.QuickSlotBinding{{Slot: 0}, {Slot: 1, Kind: 0x49, Payload: 1}, {Slot: 2, Kind: 0x46, Payload: 12}, {Slot: 41}}
	if !reflect.DeepEqual(c.QuickSlots, want) {
		t.Fatalf("quick slots %v; want %v", c.QuickSlots, want)
	}
	var body struct {
		Kind      string
		Skills    []uint32
		Masteries [][2]int64
	}
	if frames[0].Opcode != resetscroll.OpDone || json.Unmarshal(frames[0].Payload, &body) != nil ||
		body.Kind != "skill" || !reflect.DeepEqual(body.Skills, []uint32{1}) || len(body.Masteries) != len(c.Masteries) {
		t.Fatalf("the word %s does not carry the lists left", frames[0].Payload)
	}
	points := false
	for _, frame := range frames {
		if frame.Opcode == wire.OpPointsUpdate && frame.Payload[0] == wire.PointsTypeSkill {
			points = frame.Payload[1] == 177
		}
	}
	if !points {
		t.Fatalf("frames %v lack the absolute 177 skill points", frames)
	}
}

/*
================
TestSkillResetIsWholeOrNothing

A skill without its row, a missing rank between, a chain child on the
learned list, a mastery level without its price and a refund the points
field could not hold: each refuses the whole reset and touches nothing.
================
*/
func TestSkillResetIsWholeOrNothing(t *testing.T) {
	for name, bend := range map[string]func(*enterworld.Character, withdrawalTestCatalog){
		"an unknown skill":         func(c *enterworld.Character, _ withdrawalTestCatalog) { c.Skills = append(c.Skills, 999) },
		"a missing rank between":   func(_ *enterworld.Character, data withdrawalTestCatalog) { delete(data.staticSkills, 11) },
		"a chain child learned":    func(c *enterworld.Character, _ withdrawalTestCatalog) { c.Skills = append(c.Skills, 30) },
		"a mastery level unpriced": func(c *enterworld.Character, _ withdrawalTestCatalog) { c.Masteries[2].Level = 9 },
		"a mastery below zero":     func(c *enterworld.Character, _ withdrawalTestCatalog) { c.Masteries[2].Level = -1 },
		"a balance past the field": func(c *enterworld.Character, _ withdrawalTestCatalog) { *c.SkillPoints = 0x7fffffff - 10 },
		"a negative authored price": func(_ *enterworld.Character, data withdrawalTestCatalog) {
			data.staticSkills[11] = enterworld.SkillRow{ID: 11, Group: 100, Level: 2, SPCost: -7}
		},
		"a rank of level zero": func(c *enterworld.Character, data withdrawalTestCatalog) {
			data.staticSkills[40] = enterworld.SkillRow{ID: 40, Group: 400}
			c.Skills = append(c.Skills, 40)
		},
		"no price table for skills":  nil,
		"no price table for mastery": nil,
	} {
		t.Run(name, func(t *testing.T) {
			c := testCharacter()
			c.Skills = []uint32{1, 12, 21}
			c.Masteries[0].Level = 6
			rt := newTestRuntime(c)
			data := resetTestSkills()
			deps := rt.deps.(*enterworld.Deps)
			deps.Skills = data
			switch {
			case bend != nil:
				bend(c, data)
			case name == "no price table for skills":
				deps.Skills = data.staticSkills
			default:
				deps.Levels = nil
			}
			before, _ := json.Marshal(c)
			frames, forgotten, outcome := rt.SkillResetUpdater()(c)
			after, _ := json.Marshal(c)
			if outcome != resetscroll.OutcomeFailed || len(frames) != 0 || len(forgotten) != 0 || string(before) != string(after) {
				t.Fatalf("outcome %d with %d frames, changed=%v; want a failure that touches nothing",
					outcome, len(frames), string(before) != string(after))
			}
		})
	}
}

/*
================
TestSkillResetWithNothingLearnedAndUsedAgain

A character with only its creation skills has nothing to reset, and so
has one that was just reset: the refund is paid once.
================
*/
func TestSkillResetWithNothingLearnedAndUsedAgain(t *testing.T) {
	c := testCharacter()
	c.Skills = []uint32{1}
	rt := resetSkillRuntime(c)
	if frames, _, outcome := rt.SkillResetUpdater()(c); outcome != resetscroll.OutcomeNothing || len(frames) != 0 || *c.SkillPoints != 100 {
		t.Fatalf("nothing learned: outcome %d, %d frames, %d points", outcome, len(frames), *c.SkillPoints)
	}
	c.Skills = []uint32{1, 11}
	c.Masteries[3].Level = 1
	if _, _, outcome := rt.SkillResetUpdater()(c); outcome != resetscroll.OutcomeDone || *c.SkillPoints != 109 {
		t.Fatalf("first use: outcome %d, %d points; want 109 (a first mastery level is free)", outcome, *c.SkillPoints)
	}
	for use := 2; use <= 4; use++ {
		if _, _, outcome := rt.SkillResetUpdater()(c); outcome != resetscroll.OutcomeNothing || *c.SkillPoints != 109 {
			t.Fatalf("use %d: outcome %d, %d points", use, outcome, *c.SkillPoints)
		}
	}
}

/*
================
TestSkillResetReturnsWhatLearningCharged

Learn and train through the real handlers, then reset: the balance is the
one the character started with.
================
*/
func TestSkillResetReturnsWhatLearningCharged(t *testing.T) {
	c := testCharacter()
	c.Skills = []uint32{1}
	rt := resetSkillRuntime(c)
	start := *c.SkillPoints
	mastery := c.Masteries[0].ID
	for range 5 {
		rt.HandleMasteryLevelUp(testDivision, c, wire.NewWriter(5).U32(mastery).U8(1).Payload())
	}
	for _, id := range []uint32{10, 11, 12, 20, 21} {
		rt.HandleSkillLearn(testDivision, c, wire.NewWriter(4).U32(id).Payload())
	}
	if c.Masteries[0].Level != 5 || !reflect.DeepEqual(c.Skills, []uint32{1, 12, 21}) || *c.SkillPoints >= start {
		t.Fatalf("fixture did not learn: mastery %d skills %v points %d", c.Masteries[0].Level, c.Skills, *c.SkillPoints)
	}
	if _, _, outcome := rt.SkillResetUpdater()(c); outcome != resetscroll.OutcomeDone || *c.SkillPoints != start {
		t.Fatalf("outcome %d, %d points after the reset; want the %d the character started with", outcome, *c.SkillPoints, start)
	}
}
