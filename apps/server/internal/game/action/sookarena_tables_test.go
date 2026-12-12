/*
===========================================================================

sookarena_tables_test.go - the arena chest from the shard's own tables

Port-only, not native (SRO_ARENA_CHEST_TABLES). With the tables in force a
chest holds what they list and nothing else; without them the chest is the
arena's own.

===========================================================================
*/
package action

import (
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/arenachest"
	"opensro.online/server/internal/testsupport/clientdata"
	"opensro.online/server/internal/testsupport/gamedatatest"
)

// tableRows splits "a b c|d e f" into table rows.
func tableRows(text string) [][]string {
	var out [][]string
	for _, line := range strings.Split(text, "|") {
		out = append(out, strings.Fields(line))
	}
	return out
}

/*
================
TestSookChestComesFromTheTables

A sword at plus 3 to 4 and a stack of forty grains, in a chest of exactly
six slots whose first is the promised grain stack. The level tables would
never pay a degree-1 sword to a high character, so its presence proves the
chest is the tables'.
================
*/
func TestSookChestComesFromTheTables(t *testing.T) {
	clientdata.RequireGameData(t)
	c := instanceWorldTestCharacter(11, "TableChest")
	rt, _ := sookFixture(t, c)
	rt.enterSookArena(testDivision, c)
	items := enterworld.NewTextdataItems(gamedatatest.TextdataDir(t))
	rt.deps.(*enterworld.Deps).Items = items
	n := uint32(17)
	rt.DropRoll = func() (uint32, error) { n = n*1664525 + 1013904223; return n >> 17, nil }
	sources := arenachest.Sources{Items: items, MaxStack: func(ref *enterworld.ItemRef) int {
		return int(rt.maxStackFor(ref.TypeFlags(), ref.Codename))
	}}
	chest, err := arenachest.Compile(
		tableRows("1 1 6 6|1 2 6 6|1 3 6 6|1 4 6 6|1 5 6 6"),
		tableRows("1 1 GEAR 1 3 4 0|1 1 GRAIN 0 0 0 1|1 2 GEAR 1 0 0 0|1 3 GEAR 1 0 0 0|1 4 GEAR 1 0 0 0|1 5 GEAR 1 0 0 0"),
		tableRows("1 GEAR ITEM_CH_SWORD_01_A 1 1|1 GRAIN ITEM_ETC_HP_SPOTION_01 40 1"), sources)
	if err != nil {
		t.Fatal(err)
	}
	run := rt.sookRun(testDivision, c)
	native := rt.rollSookChest(run, c, 1)
	for _, row := range native {
		if row.Codename == "ITEM_CH_SWORD_01_A" && row.Plus >= 3 {
			t.Fatal("the arena's own chest already pays the table's sword; the fixture proves nothing")
		}
	}
	rt.ArenaChest = chest
	for range 50 {
		rows := rt.rollSookChest(run, c, 1)
		if len(rows) != 6 {
			t.Fatalf("chest of %d slots, want 6", len(rows))
		}
		if rows[0].Codename != "ITEM_ETC_HP_SPOTION_01" || rows[0].StackCount != 40 {
			t.Fatalf("the sure slot holds %s x%d", rows[0].Codename, rows[0].StackCount)
		}
		for _, row := range rows[1:] {
			if row.Codename != "ITEM_CH_SWORD_01_A" || row.StackCount != 1 || row.Plus < 3 || row.Plus > 4 {
				t.Fatalf("a slot outside the tables: %s x%d +%d", row.Codename, row.StackCount, row.Plus)
			}
		}
	}
}
