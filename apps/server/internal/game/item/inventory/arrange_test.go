/*
===========================================================================

arrange_test.go - stacking and sorting a bag moves items and nothing else

The tests try to break the step: mixed stacks, a full bag, stacks above
their cap, pinned rows in the way, the same step twice, thousands of
random bags, and results tampered with by hand that the proof must refuse.

===========================================================================
*/
package inventory

import (
	"math/rand"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/item/wire"
)

const (
	arrangeBagStart uint8 = 13
	arrangeBagEnd   uint8 = 45
)

var (
	arrangePotion = wire.PackTypeFlags(3, 3, 1, 1)
	arrangeArrow  = wire.PackTypeFlags(3, 3, 4, 1)
	arrangeStone  = wire.PackTypeFlags(3, 3, 11, 1)
	arrangeSword  = wire.PackTypeFlags(3, 1, 6, 2)
	arrangeScroll = wire.PackTypeFlags(3, 2, 1, 1)
)

/*
================
arrangeTestRules

Potions stack to 50, arrows to 250, stones to 10; a summoning scroll is
pinned; the order is by type word, then reference, then amount.
================
*/
func arrangeTestRules() ArrangeRules {
	return ArrangeRules{
		StackCap: func(item Item) uint16 {
			switch item.TypeFlags {
			case arrangePotion:
				return 50
			case arrangeArrow:
				return 250
			case arrangeStone:
				return 10
			}
			return 1
		},
		Pinned: func(item Item) bool { return wire.IsCosSummoner(item.TypeFlags) || item.Summon != nil },
		Less: func(a, b Item) bool {
			if a.TypeFlags != b.TypeFlags {
				return a.TypeFlags < b.TypeFlags
			}
			if a.RefObjID != b.RefObjID {
				return a.RefObjID < b.RefObjID
			}
			return a.Quantity > b.Quantity
		},
	}
}

/*
================
arrangeAt
================
*/
func arrangeAt(t *testing.T, items []Item, slot uint8) Item {
	t.Helper()
	for _, item := range items {
		if item.Slot == slot {
			return item
		}
	}
	t.Fatalf("no row on slot %d in %+v", slot, items)
	return Item{}
}

/*
================
TestArrangeStackFillsStacksFrontToBack
================
*/
func TestArrangeStackFillsStacksFrontToBack(t *testing.T) {
	before := []Item{
		{Slot: 6, RefObjID: 900, TypeFlags: arrangeSword, Quantity: 1, Plus: 7},
		{Slot: 13, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 30, RecordID: 11},
		{Slot: 14, RefObjID: 2, TypeFlags: arrangeSword, Quantity: 1, Plus: 3, RecordID: 12},
		{Slot: 20, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 45, RecordID: 13},
		{Slot: 21, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 5, RecordID: 14},
		{Slot: 30, RefObjID: 3, TypeFlags: arrangePotion, Quantity: 9, RecordID: 15},
		{Slot: 44, RefObjID: 2, TypeFlags: arrangeSword, Quantity: 1, Plus: 3, RecordID: 16},
	}
	after, placements, changed, err := Arrange(before, arrangeBagStart, arrangeBagEnd, ArrangeStack, arrangeTestRules())
	if err != nil || !changed {
		t.Fatalf("Arrange: changed %v, %v", changed, err)
	}
	// 80 potions of kind 1 fill slot 13 and leave 30 on slot 20; slot 21 is emptied.
	if len(after) != 6 || arrangeAt(t, after, 13).Quantity != 50 || arrangeAt(t, after, 20).Quantity != 30 {
		t.Fatalf("stacks: %+v", after)
	}
	if arrangeAt(t, after, 13).RecordID != 11 || arrangeAt(t, after, 20).RecordID != 13 {
		t.Fatalf("a kept row lost its record: %+v", after)
	}
	// Another potion, the two swords and the worn sword are untouched.
	if arrangeAt(t, after, 30).Quantity != 9 || arrangeAt(t, after, 14).RecordID != 12 || arrangeAt(t, after, 44).RecordID != 16 || arrangeAt(t, after, 6).Plus != 7 {
		t.Fatalf("an unrelated row changed: %+v", after)
	}
	if len(placements) != 5 {
		t.Fatalf("placements: %+v", placements)
	}
	for _, placement := range placements {
		if placement.Slot != placement.From {
			t.Fatalf("a stack moved a row: %+v", placement)
		}
	}
	again, _, changedAgain, err := Arrange(after, arrangeBagStart, arrangeBagEnd, ArrangeStack, arrangeTestRules())
	if err != nil || changedAgain || len(again) != len(after) {
		t.Fatalf("a second stack changed something: %v, %v", changedAgain, err)
	}
}

/*
================
TestArrangeStackKeepsApartWhatTheNativeMergeKeepsApart

Stones of another assimilation value, bound and unbound stacks, and a
stack above its cap are never poured together.
================
*/
func TestArrangeStackKeepsApartWhatTheNativeMergeKeepsApart(t *testing.T) {
	before := []Item{
		{Slot: 13, RefObjID: 5, TypeFlags: arrangeStone, Quantity: 2, Plus: 10},
		{Slot: 14, RefObjID: 5, TypeFlags: arrangeStone, Quantity: 3, Plus: 20},
		{Slot: 15, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 4, ForgeBound: true},
		{Slot: 16, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 4},
		{Slot: 17, RefObjID: 7, TypeFlags: arrangePotion, Quantity: 300},
		{Slot: 18, RefObjID: 7, TypeFlags: arrangePotion, Quantity: 10},
	}
	after, _, changed, err := Arrange(before, arrangeBagStart, arrangeBagEnd, ArrangeStack, arrangeTestRules())
	if err != nil || changed || len(after) != len(before) {
		t.Fatalf("something was merged: changed %v, %v, %+v", changed, err, after)
	}
}

/*
================
TestArrangeSortPacksAFullBagAroundPinnedRows
================
*/
func TestArrangeSortPacksAFullBagAroundPinnedRows(t *testing.T) {
	var before []Item
	for slot := arrangeBagStart; slot < arrangeBagEnd; slot++ {
		row := Item{Slot: slot, RefObjID: uint32(100 - slot), TypeFlags: arrangeSword, Quantity: 1, RecordID: uint64(slot)}
		if slot%2 == 0 {
			row.TypeFlags, row.Quantity = arrangePotion, uint16(slot)
		}
		before = append(before, row)
	}
	pet := &domain.CharacterCOS{GID: 77, RefObjID: 4000, InventorySlot: 20}
	before[20-arrangeBagStart] = Item{Slot: 20, RefObjID: 4000, TypeFlags: arrangeScroll, Quantity: 1, Summon: pet}
	before = append(before, Item{Slot: 6, RefObjID: 900, TypeFlags: arrangeSword, Quantity: 1})
	after, placements, changed, err := Arrange(before, arrangeBagStart, arrangeBagEnd, ArrangeSort, arrangeTestRules())
	if err != nil || !changed || len(after) != len(before) {
		t.Fatalf("Arrange: changed %v, %v, %d rows", changed, err, len(after))
	}
	if row := arrangeAt(t, after, 20); row.Summon == nil || row.Summon.InventorySlot != 20 || row.RefObjID != 4000 {
		t.Fatalf("the summoning scroll moved: %+v", row)
	}
	if arrangeAt(t, after, 6).RefObjID != 900 {
		t.Fatal("equipment moved")
	}
	rules := arrangeTestRules()
	var last *Item
	for slot := arrangeBagStart; slot < arrangeBagEnd; slot++ {
		if slot == 20 {
			continue
		}
		row := arrangeAt(t, after, slot)
		if last != nil && rules.Less(row, *last) {
			t.Fatalf("slot %d is out of order: %+v after %+v", slot, row, *last)
		}
		last = &row
	}
	if len(placements) != int(arrangeBagEnd-arrangeBagStart) {
		t.Fatalf("%d placements for a full bag", len(placements))
	}
	if _, _, changedAgain, err := Arrange(after, arrangeBagStart, arrangeBagEnd, ArrangeSort, rules); err != nil || changedAgain {
		t.Fatalf("a second sort changed something: %v, %v", changedAgain, err)
	}
}

/*
================
TestArrangeRefusesAnUnknownModeAndLeavesItsInputAlone
================
*/
func TestArrangeRefusesAnUnknownModeAndLeavesItsInputAlone(t *testing.T) {
	before := []Item{
		{Slot: 14, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 30},
		{Slot: 13, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 30, MagicOptions: []uint64{4}},
	}
	if _, _, _, err := Arrange(before, arrangeBagStart, arrangeBagEnd, 9, arrangeTestRules()); err == nil {
		t.Fatal("mode 9 was accepted")
	}
	for _, mode := range []ArrangeMode{ArrangeStack, ArrangeSort} {
		after, _, _, err := Arrange(before, arrangeBagStart, arrangeBagEnd, mode, arrangeTestRules())
		if err != nil {
			t.Fatalf("mode %d: %v", mode, err)
		}
		after[0].Quantity, after[0].Slot = 1, 40
		if before[0].Slot != 14 || before[0].Quantity != 30 || before[1].Quantity != 30 || before[1].MagicOptions[0] != 4 {
			t.Fatalf("mode %d wrote into its input: %+v", mode, before)
		}
	}
}

/*
================
TestArrangeConservesRefusesEveryTamperedResult

The proof is its own counting: a result with an item more, an item less,
a changed item, a row twice, a row outside the bag, an overfull stack or a
moved fixed row is refused.
================
*/
func TestArrangeConservesRefusesEveryTamperedResult(t *testing.T) {
	rules := arrangeTestRules()
	before := []Item{
		{Slot: 6, RefObjID: 900, TypeFlags: arrangeSword, Quantity: 1},
		{Slot: 13, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 30, RecordID: 1},
		{Slot: 14, RefObjID: 1, TypeFlags: arrangePotion, Quantity: 45, RecordID: 2},
		{Slot: 15, RefObjID: 2, TypeFlags: arrangeSword, Quantity: 1, Plus: 5, RecordID: 3},
		{Slot: 16, RefObjID: 4000, TypeFlags: arrangeScroll, Quantity: 1, RecordID: 4},
	}
	tampers := map[string]func([]Item) []Item{
		"one potion more":      func(rows []Item) []Item { rows[1].Quantity++; return rows },
		"one potion less":      func(rows []Item) []Item { rows[1].Quantity--; return rows },
		"a row dropped":        func(rows []Item) []Item { return append(rows[:3], rows[4:]...) },
		"a row twice":          func(rows []Item) []Item { extra := rows[3]; extra.Slot = 30; return append(rows, extra) },
		"a better sword":       func(rows []Item) []Item { rows[3].Plus = 9; return rows },
		"another item":         func(rows []Item) []Item { rows[3].RefObjID = 3; return rows },
		"a new record":         func(rows []Item) []Item { rows[3].RecordID = 99; return rows },
		"two rows on one slot": func(rows []Item) []Item { rows[3].Slot = rows[2].Slot; return rows },
		"a row past the bag":   func(rows []Item) []Item { rows[3].Slot = arrangeBagEnd; return rows },
		"a row into equipment": func(rows []Item) []Item { rows[3].Slot = 7; return rows },
		"moved equipment":      func(rows []Item) []Item { rows[0].Slot = 7; return rows },
		"moved pinned scroll":  func(rows []Item) []Item { rows[4].Slot = 40; return rows },
		"an overfull stack": func(rows []Item) []Item {
			rows[1].Quantity, rows[2].Quantity = 75, 0
			return append(rows[:2], rows[3:]...)
		},
		"an empty row kept": func(rows []Item) []Item { rows[1].Quantity, rows[2].Quantity = 50, 0; return rows },
	}
	for _, mode := range []ArrangeMode{ArrangeStack, ArrangeSort} {
		honest, _, _, err := Arrange(before, arrangeBagStart, arrangeBagEnd, mode, rules)
		if err != nil {
			t.Fatalf("mode %d: %v", mode, err)
		}
		if err := ArrangeConserves(before, honest, arrangeBagStart, arrangeBagEnd, mode, rules); err != nil {
			t.Fatalf("mode %d: the honest result was refused: %v", mode, err)
		}
		for name, tamper := range tampers {
			rows := tamper(append([]Item(nil), before...))
			if err := ArrangeConserves(before, rows, arrangeBagStart, arrangeBagEnd, mode, rules); err == nil {
				t.Errorf("mode %d: %s passed the proof", mode, name)
			}
		}
	}
	// A sort may not even change how the amounts are spread.
	spread := append([]Item(nil), before...)
	spread[1].Quantity, spread[2].Quantity = 50, 25
	if err := ArrangeConserves(before, spread, arrangeBagStart, arrangeBagEnd, ArrangeSort, rules); err == nil {
		t.Error("a sort that poured stacks together passed the proof")
	}
}

/*
================
TestArrangeRandomBagsKeepEveryItem

Thousands of random bags, each stacked and sorted in random order several
times: the amount of every kind and every single row's identity are
counted here, apart from the proof inside Arrange.
================
*/
func TestArrangeRandomBagsKeepEveryItem(t *testing.T) {
	rules := arrangeTestRules()
	random := rand.New(rand.NewSource(20261202))
	kinds := []struct {
		flags uint16
		most  int
	}{{arrangePotion, 60}, {arrangeArrow, 300}, {arrangeStone, 12}, {arrangeSword, 1}, {arrangeScroll, 1}}
	for round := 0; round < 3000; round++ {
		var rows []Item
		record := uint64(1)
		for slot := uint8(0); slot < arrangeBagEnd; slot++ {
			if random.Intn(3) == 0 {
				continue
			}
			kind := kinds[random.Intn(len(kinds))]
			if slot < arrangeBagStart {
				kind = kinds[3]
			}
			row := Item{Slot: slot, RefObjID: uint32(1 + random.Intn(3)), TypeFlags: kind.flags, Quantity: uint16(1 + random.Intn(kind.most)), RecordID: record}
			if kind.flags == arrangeStone {
				row.Plus = uint8(random.Intn(2))
			}
			if kind.flags == arrangePotion {
				row.ForgeBound = random.Intn(5) == 0
			}
			record++
			rows = append(rows, row)
		}
		count := func(items []Item) (map[string]uint64, map[uint64]int) {
			amounts, records := make(map[string]uint64), make(map[uint64]int)
			for _, item := range items {
				amounts[arrangeKind(item)] += uint64(item.Quantity)
				records[item.RecordID]++
			}
			return amounts, records
		}
		wantAmounts, wantRecords := count(rows)
		for step := 0; step < 4; step++ {
			mode := ArrangeMode(1 + random.Intn(2))
			next, placements, _, err := Arrange(rows, arrangeBagStart, arrangeBagEnd, mode, rules)
			if err != nil {
				t.Fatalf("round %d step %d mode %d: %v", round, step, mode, err)
			}
			amounts, records := count(next)
			for kind, want := range wantAmounts {
				if amounts[kind] != want {
					t.Fatalf("round %d: kind %s went from %d to %d", round, kind, want, amounts[kind])
				}
			}
			if len(amounts) != len(wantAmounts) {
				t.Fatalf("round %d: a new kind appeared", round)
			}
			for id, times := range records {
				if times != 1 || wantRecords[id] != 1 {
					t.Fatalf("round %d: record %d is there %d times", round, id, times)
				}
			}
			if mode == ArrangeSort && len(next) != len(rows) {
				t.Fatalf("round %d: a sort changed the number of rows", round)
			}
			seen := make(map[uint8]bool)
			for _, placement := range placements {
				if seen[placement.Slot] || placement.Slot < arrangeBagStart || placement.Slot >= arrangeBagEnd {
					t.Fatalf("round %d: placement %+v", round, placement)
				}
				seen[placement.Slot] = true
			}
			rows = next
		}
	}
}
