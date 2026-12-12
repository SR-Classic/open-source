/*
===========================================================================

monsterswap_test.go - the shard's monster swaps

Both settings: off reads no table and leaves the template alone; on, the
spots of a replaced monster hold its replacement with the replacement's
own tactics, before the cap stage decides what is placed.

===========================================================================
*/
package monster

import (
	"os"
	"path/filepath"
	"testing"
)

/*
================
TestParseMonsterSwapEnabled
================
*/
func TestParseMonsterSwapEnabled(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "0": false, "false": false, " ON ": true, "1": true, "true": true} {
		if got, err := ParseMonsterSwapEnabled(value); err != nil || got != want {
			t.Errorf("%q = %v, %v; want %v", value, got, err, want)
		}
	}
	if _, err := ParseMonsterSwapEnabled("swap"); err == nil {
		t.Error("a value that is neither on nor off was accepted")
	}
}

/*
================
TestMonsterSwapsFromEnv

Off never reads the table; on without it is an error.
================
*/
func TestMonsterSwapsFromEnv(t *testing.T) {
	read := func(string) [][]string {
		t.Fatal("the table was read with the setting off")
		return nil
	}
	t.Setenv(EnvMonsterSwap, "off")
	if swaps, err := MonsterSwapsFromEnv(t.TempDir(), read); err != nil || swaps != nil {
		t.Fatalf("off: %v, %v", swaps, err)
	}
	t.Setenv(EnvMonsterSwap, "on")
	if _, err := MonsterSwapsFromEnv(t.TempDir(), read); err == nil {
		t.Fatal("on without the table was accepted")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, MonsterSwapTableFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	swaps, err := MonsterSwapsFromEnv(dir, func(string) [][]string { return [][]string{{"1", "mob_above", "MOB_AT_CAP"}} })
	if err != nil || len(swaps) != 1 || swaps[0] != (MonsterSwap{From: "MOB_ABOVE", To: "MOB_AT_CAP"}) {
		t.Fatalf("on: %v, %v", swaps, err)
	}
}

/*
================
TestCompileMonsterSwaps

Rows out of service and comments fall out; a short row, a monster replaced
twice, a swap onto itself and a chain are refused.
================
*/
func TestCompileMonsterSwaps(t *testing.T) {
	swaps, err := CompileMonsterSwaps([][]string{
		{"// service", "from", "to"},
		{"1", "MOB_A", "MOB_X", "a note"},
		{"0", "MOB_B", "MOB_X"},
		{"1", "MOB_C", "MOB_X"},
	})
	if err != nil || len(swaps) != 2 || swaps[1] != (MonsterSwap{From: "MOB_C", To: "MOB_X"}) {
		t.Fatalf("swaps = %v, %v", swaps, err)
	}
	for name, rows := range map[string][][]string{
		"short row":      {{"1", "MOB_A"}},
		"empty name":     {{"1", "MOB_A", " "}},
		"onto itself":    {{"1", "MOB_A", "MOB_A"}},
		"replaced twice": {{"1", "MOB_A", "MOB_X"}, {"1", "MOB_A", "MOB_Y"}},
		"a chain":        {{"1", "MOB_A", "MOB_B"}, {"1", "MOB_B", "MOB_C"}},
	} {
		if _, err := CompileMonsterSwaps(rows); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

/*
================
TestWithMonsterSwapsPutsTheReplacementOnTheSpots

The monster above the cap is replaced by the one at the cap: its field
spot and its hive spot hold the replacement, with the replacement's own
sight and aggression and the spot's own count and hive; the cap stage then
keeps them. Uniques, structures and the dummy are never swapped.
================
*/
func TestWithMonsterSwapsPutsTheReplacementOnTheSpots(t *testing.T) {
	template := capStageTemplate()
	// The replacement's own spot is aggressive and sees far; the replaced
	// monster's spots are neither.
	template.Nests[0].Aggressive, template.Nests[0].SightRange = true, 250
	template.Nests[1].MaxCount = 6
	swapped, count, err := template.WithMonsterSwaps([]MonsterSwap{{From: "MOB_ABOVE", To: "MOB_AT_CAP"}})
	if err != nil || count != 2 {
		t.Fatalf("swapped %d nests, %v", count, err)
	}
	for _, index := range []int{1, 6} {
		nest := swapped.Nests[index]
		if nest.RefObjID != 1 || !nest.Aggressive || nest.SightRange != 250 {
			t.Fatalf("nest %d = %+v", index, nest)
		}
	}
	if swapped.Nests[1].MaxCount != 6 || swapped.Nests[1].RegionID != 100 || swapped.Nests[6].HiveKey != "HIVE" {
		t.Fatalf("a spot lost its count, place or hive: %+v / %+v", swapped.Nests[1], swapped.Nests[6])
	}
	if swapped.Nests[2].RefObjID != 3 || swapped.Nests[3].RefObjID != 4 || swapped.Nests[4].RefObjID != 5 {
		t.Fatal("a unique, a structure or the dummy was swapped")
	}
	if template.Nests[1].RefObjID != 2 || swapped.EvidenceMatches != 7 || len(swapped.SummonRefs) != 1 {
		t.Fatal("the source template changed, or evidence count or summons did not carry over")
	}
	// Before the cap stage: the spots that would have left now stay.
	_, removedNative := template.WithoutNestsAbove(func(level uint8) bool { return level <= 60 })
	kept, removed := swapped.WithoutNestsAbove(func(level uint8) bool { return level <= 60 })
	if removedNative != 3 || removed != 1 || len(kept.Nests) != 6 {
		t.Fatalf("cap after the swap removed %d (native %d), %d nests left", removed, removedNative, len(kept.Nests))
	}
}

/*
================
TestWithMonsterSwapsOffAndRefusals

No rows leave the template as it is. A codename the shard does not have,
and a unique or a structure as the replacement, are errors; a unique named
as the monster to replace keeps its spot.
================
*/
func TestWithMonsterSwapsOffAndRefusals(t *testing.T) {
	template := capStageTemplate()
	if same, count, err := template.WithMonsterSwaps(nil); err != nil || count != 0 || len(same.Nests) != 7 || same.Nests[1].RefObjID != 2 {
		t.Fatalf("no rows changed the template: %d, %v", count, err)
	}
	for name, swap := range map[string]MonsterSwap{
		"unknown from":     {From: "MOB_NOWHERE", To: "MOB_AT_CAP"},
		"unknown to":       {From: "MOB_ABOVE", To: "MOB_NOWHERE"},
		"unique as target": {From: "MOB_ABOVE", To: "MOB_UNIQUE"},
		"structure target": {From: "MOB_ABOVE", To: "STRUCT_GATE"},
	} {
		if _, _, err := template.WithMonsterSwaps([]MonsterSwap{swap}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	kept, count, err := template.WithMonsterSwaps([]MonsterSwap{{From: "MOB_UNIQUE", To: "MOB_AT_CAP"}})
	if err != nil || count != 0 || kept.Nests[2].RefObjID != 3 {
		t.Fatalf("a unique's spot was swapped: %d, %v", count, err)
	}
}
