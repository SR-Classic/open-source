/*
===========================================================================

crafting_test.go - the box table: its switch, its validation and its roll

===========================================================================
*/

package crafting

import (
	"os"
	"path/filepath"
	"testing"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
testItems

A box, a second box, two contents and an item of another type.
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

func newTestItems() testItems {
	return testItems{
		"BOX_A":  {RefObjID: 1, Codename: "BOX_A", TypeIDs: boxTypeIDs},
		"BOX_B":  {RefObjID: 2, Codename: "BOX_B", TypeIDs: boxTypeIDs},
		"SWORD":  {RefObjID: 3, Codename: "SWORD", TypeIDs: [4]int64{3, 1, 6, 2}},
		"POTION": {RefObjID: 4, Codename: "POTION", TypeIDs: [4]int64{3, 3, 1, 1}},
	}
}

/*
================
TestParseEnabledIsNativeUnlessOn
================
*/
func TestParseEnabledIsNativeUnlessOn(t *testing.T) {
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
TestNilTableHoldsNothing

The native game: no table, no box, no product.
================
*/
func TestNilTableHoldsNothing(t *testing.T) {
	var table *Table
	if table.Holds("BOX_A") || table.Boxes() != nil {
		t.Fatal("a nil table holds a box")
	}
	if _, ok := table.Pick("BOX_A", 0); ok {
		t.Fatal("a nil table rolled")
	}
}

/*
================
TestPickFollowsTheWeightsExactly

Every draw of one full cycle lands on its row: 90 / 5 / 5 of 100.
================
*/
func TestPickFollowsTheWeightsExactly(t *testing.T) {
	table, err := Compile([][]string{
		{"1", "BOX_A", "SWORD", "90", "1", "1"},
		{"1", "BOX_A", "POTION", "5", "2", "4"},
		{"0", "BOX_A", "SWORD", "1000", "1", "1"},
		{"1", "BOX_A", "BOX_B", "5", "1", "1"},
		{"1", "BOX_B", "POTION", "1", "10", "10", "1"},
	}, newTestItems())
	if err != nil {
		t.Fatal(err)
	}
	hits := map[string]int{}
	for draw := uint32(0); draw < 100; draw++ {
		entry, ok := table.Pick("BOX_A", draw)
		if !ok {
			t.Fatalf("draw %d rolled nothing", draw)
		}
		hits[entry.Item]++
	}
	if hits["SWORD"] != 90 || hits["POTION"] != 5 || hits["BOX_B"] != 5 {
		t.Fatalf("shares %v", hits)
	}
	if _, ok := table.Pick("SWORD", 0); ok || table.Holds("SWORD") {
		t.Fatal("an item that is no box rolled")
	}
	if entry, _ := table.Pick("BOX_A", 0); entry.Announce {
		t.Fatal("a row without the flag is announced")
	}
	if entry, _ := table.Pick("BOX_B", 0); !entry.Announce {
		t.Fatal("the announce flag was not read")
	}
	boxes := table.Boxes()
	if len(boxes) != 2 || !boxes["BOX_A"] || !boxes["BOX_B"] {
		t.Fatalf("boxes %v", boxes)
	}
	potion := Entry{Item: "POTION", Weight: 5, Min: 2, Max: 4}
	for draw, want := range map[uint32]uint32{0: 2, 1: 3, 2: 4, 3: 2} {
		if got := potion.Count(draw); got != want {
			t.Fatalf("count for draw %d: %d", draw, got)
		}
	}
}

/*
================
TestCompileRefusesEveryBadRow
================
*/
func TestCompileRefusesEveryBadRow(t *testing.T) {
	for name, rows := range map[string][][]string{
		"no box":            {{"0", "BOX_A", "SWORD", "1", "1", "1"}},
		"short row":         {{"1", "BOX_A", "SWORD", "1", "1"}},
		"unknown box":       {{"1", "BOX_C", "SWORD", "1", "1", "1"}},
		"box of wrong type": {{"1", "POTION", "SWORD", "1", "1", "1"}},
		"unknown item":      {{"1", "BOX_A", "AXE", "1", "1", "1"}},
		"not a number":      {{"1", "BOX_A", "SWORD", "many", "1", "1"}},
		"zero weight":       {{"1", "BOX_A", "SWORD", "0", "1", "1"}},
		"zero count":        {{"1", "BOX_A", "SWORD", "1", "0", "1"}},
		"reversed range":    {{"1", "BOX_A", "SWORD", "1", "3", "2"}},
		"count too large":   {{"1", "BOX_A", "SWORD", "1", "1", "65536"}},
		"bad announce flag": {{"1", "BOX_A", "SWORD", "1", "1", "1", "yes"}},
		"too heavy":         {{"1", "BOX_A", "SWORD", "1048576", "1", "1"}, {"1", "BOX_A", "POTION", "1", "1", "1"}},
	} {
		if table, err := Compile(rows, newTestItems()); err == nil || table != nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

/*
================
TestLoadReadsTheTableFileAndRefusesItsAbsence
================
*/
func TestLoadReadsTheTableFileAndRefusesItsAbsence(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir, newTestItems()); err == nil {
		t.Fatal("a missing table loaded")
	}
	text := "// box\titem\tweight\tmin\tmax\r\n1\tBOX_A\tSWORD\t3\t1\t1\r\n1\tBOX_A\tPOTION\t1\t5\t5\r\n"
	if err := os.WriteFile(filepath.Join(dir, BoxTableFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	table, err := Load(dir, newTestItems())
	if err != nil {
		t.Fatal(err)
	}
	if entry, ok := table.Pick("BOX_A", 3); !ok || entry.Item != "POTION" || entry.Count(7) != 5 {
		t.Fatalf("fourth draw: %+v, %v", entry, ok)
	}
}
