/*
===========================================================================

arenachest_test.go - the arena chest tables: switch, validation and roll

===========================================================================
*/

package arenachest

import (
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
testItems

The installed items by codename; every other codename is unknown.
================
*/
type testItems map[string]*enterworld.ItemRef

func (items testItems) ItemRefByCodename(codename string) (*enterworld.ItemRef, bool) {
	ref, ok := items[codename]
	return ref, ok
}

func (items testItems) ItemRefByID(uint32) (*enterworld.ItemRef, bool) {
	return nil, false
}

// installed is a sword (equipment), a stackable element and a potion,
// with the stack each holds.
func installed() Sources {
	stacks := map[string]int{"SWORD": 1, "ELEMENT": 100, "POTION": 50}
	return Sources{
		Items: testItems{
			"SWORD":   {RefObjID: 1, Codename: "SWORD", TypeIDs: [4]int64{3, 1, 6, 2}},
			"ELEMENT": {RefObjID: 2, Codename: "ELEMENT", TypeIDs: [4]int64{3, 3, 11, 1}},
			"POTION":  {RefObjID: 3, Codename: "POTION", TypeIDs: [4]int64{3, 3, 1, 1}},
		},
		MaxStack: func(ref *enterworld.ItemRef) int { return stacks[ref.Codename] },
	}
}

// rows splits "a b c|d e f" into table rows.
func rows(text string) [][]string {
	var out [][]string
	for _, line := range strings.Split(text, "|") {
		out = append(out, strings.Fields(line))
	}
	return out
}

// The smallest complete tables: five stages, each with one slot range and
// the GEAR sort; stage 5 also promises one MATERIAL slot.
const (
	testSlots    = "1 1 2 4|1 2 2 4|1 3 2 4|1 4 2 4|1 5 3 6"
	testSorts    = "1 1 GEAR 100 0 2 0|1 2 GEAR 100 0 2 0|1 3 GEAR 100 0 2 0|1 4 GEAR 100 0 2 0|1 5 GEAR 90 2 5 0|1 5 material 10 0 0 1"
	testItemRows = "1 GEAR SWORD 1 10|1 GEAR POTION 20 10|1 MATERIAL ELEMENT 5 1"
)

// cycle is a fixed dice: the same sequence in every run, spread evenly
// enough that each outcome of a small draw comes up.
func cycle() func(n int) int {
	state := uint32(12345)
	return func(n int) int {
		state = state*1664525 + 1013904223
		return int(state>>16) % n
	}
}

/*
================
TestParseEnabledKeepsTheArenaChestUnlessOn
================
*/
func TestParseEnabledKeepsTheArenaChestUnlessOn(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "1": true, "true": true} {
		if got, err := ParseEnabled(text); err != nil || got != want {
			t.Fatalf("%q: %v, %v", text, got, err)
		}
	}
	if _, err := ParseEnabled("yes"); err == nil {
		t.Fatal("a typo passed for a setting")
	}
}

/*
================
TestNilChestRollsNothing
================
*/
func TestNilChestRollsNothing(t *testing.T) {
	var chest *Chest
	if picks := chest.Roll(1, 10, cycle()); picks != nil {
		t.Fatalf("nil chest rolled %v", picks)
	}
}

/*
================
TestRollKeepsToTheSlotsTheSureSlotsAndThePlus
================
*/
func TestRollKeepsToTheSlotsTheSureSlotsAndThePlus(t *testing.T) {
	chest, err := Compile(rows(testSlots), rows(testSorts), rows(testItemRows), installed())
	if err != nil {
		t.Fatal(err)
	}
	draw := cycle()
	for range 200 {
		picks := chest.Roll(5, MaxSlots, draw)
		if len(picks) < 3 || len(picks) > 6 {
			t.Fatalf("stage 5 chest has %d slots, want 3 to 6", len(picks))
		}
		// The MATERIAL row is the stage's second; GEAR has no sure slot, so
		// the promised slot is the chest's first.
		if picks[0].Codename != "ELEMENT" || picks[0].Count != 5 || picks[0].Plus != 0 {
			t.Fatalf("the sure slot holds %+v", picks[0])
		}
		for _, pick := range picks {
			switch pick.Codename {
			case "SWORD":
				if !pick.Equipment || pick.Count != 1 || pick.Plus < 2 || pick.Plus > 5 {
					t.Fatalf("stage 5 sword: %+v", pick)
				}
			case "POTION":
				if pick.Equipment || pick.Count != 20 || pick.Plus != 0 {
					t.Fatalf("potion: %+v", pick)
				}
			case "ELEMENT":
			default:
				t.Fatalf("an item outside the tables: %+v", pick)
			}
		}
	}
	if picks := chest.Roll(1, 1, draw); len(picks) != 1 {
		t.Fatalf("a chest of room 1 has %d slots", len(picks))
	}
	if picks := chest.Roll(6, MaxSlots, draw); picks != nil {
		t.Fatalf("stage 6 rolled %v", picks)
	}
}

/*
================
TestRollFollowsTheChances

Over many slots the share of a sort is its chance.
================
*/
func TestRollFollowsTheChances(t *testing.T) {
	chest, err := Compile(rows("1 1 100 100|1 2 1 1|1 3 1 1|1 4 1 1|1 5 1 1"),
		rows("1 1 GEAR 3 0 0 0|1 1 MATERIAL 1 0 0 0|1 2 GEAR 1 0 0 0|1 3 GEAR 1 0 0 0|1 4 GEAR 1 0 0 0|1 5 GEAR 1 0 0 0"),
		rows("1 GEAR POTION 1 1|1 MATERIAL ELEMENT 1 1"), installed())
	if err != nil {
		t.Fatal(err)
	}
	material := 0
	for _, pick := range chest.Roll(1, MaxSlots, cycle()) {
		if pick.Codename == "ELEMENT" {
			material++
		}
	}
	if material < 20 || material > 30 {
		t.Fatalf("a quarter of 100 slots should be material, got %d", material)
	}
}

/*
================
TestCompileRefusesBrokenTables

Each case breaks one rule; the complete tables above pass.
================
*/
func TestCompileRefusesBrokenTables(t *testing.T) {
	cases := map[string][3]string{
		"a stage without slots":         {"1 1 2 4|1 2 2 4|1 3 2 4|1 4 2 4", testSorts, testItemRows},
		"a stage without a sort":        {testSlots, "1 1 GEAR 100 0 2 0|1 2 GEAR 100 0 2 0|1 3 GEAR 100 0 2 0|1 4 GEAR 100 0 2 0", testItemRows},
		"a sort without items":          {testSlots, testSorts + "|1 1 JACKPOT 1 0 0 0", testItemRows},
		"an item that is not installed": {testSlots, testSorts, testItemRows + "|1 GEAR GHOST 1 1"},
		"equipment as a stack":          {testSlots, testSorts, "1 GEAR SWORD 2 10|1 MATERIAL ELEMENT 5 1"},
		"a stack above the item's":      {testSlots, testSorts, testItemRows + "|1 GEAR POTION 51 1"},
		"slots the wrong way round":     {"1 1 4 2|1 2 2 4|1 3 2 4|1 4 2 4|1 5 3 6", testSorts, testItemRows},
		"a plus the wrong way round":    {testSlots, strings.Replace(testSorts, "1 5 GEAR 90 2 5 0", "1 5 GEAR 90 5 2 0", 1), testItemRows},
		"more sure slots than slots":    {testSlots, strings.Replace(testSorts, "material 10 0 0 1", "material 10 0 0 4", 1), testItemRows},
		"a stage twice":                 {testSlots + "|1 5 3 6", testSorts, testItemRows},
		"a sort twice in a stage":       {testSlots, testSorts + "|1 1 gear 5 0 0 0", testItemRows},
		"a sort that never comes":       {testSlots, testSorts + "|1 1 MATERIAL 0 0 0 0", testItemRows},
		"a short row":                   {testSlots, testSorts, testItemRows + "|1 GEAR POTION 1"},
		"a number that is none":         {testSlots, testSorts, testItemRows + "|1 GEAR POTION many 1"},
	}
	if _, err := Compile(rows(testSlots), rows(testSorts), rows(testItemRows), installed()); err != nil {
		t.Fatalf("the complete tables: %v", err)
	}
	for name, tables := range cases {
		if _, err := Compile(rows(tables[0]), rows(tables[1]), rows(tables[2]), installed()); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
}

/*
================
TestRowsOutOfServiceAreNotRead

A comment line, a header and a row switched off with 0 never count.
================
*/
func TestRowsOutOfServiceAreNotRead(t *testing.T) {
	items := "// sort item count weight|service sort item count weight|0 GEAR GHOST 1 1|" + testItemRows
	if _, err := Compile(rows(testSlots), rows(testSorts), rows(items), installed()); err != nil {
		t.Fatal(err)
	}
}
