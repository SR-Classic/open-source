/*
===========================================================================

inventorysort_test.go - the stack and sort buttons cannot be used to gain
or lose an item

Both settings: off refuses and reads nothing. On, the tests try what a
player could try around the click: asking inside an exchange, a stall, a
warehouse or dead, asking twice at once, a full bag, and ordinary moves
and drops racing the request from other connections.

===========================================================================
*/
package action

import (
	"sync"
	"testing"
	"time"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/inventorysort"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

const (
	sortTestPotion = "ITEM_ETC_HP_POTION_01"
	sortTestSword  = "ITEM_CH_SWORD_01_A_RARE"
)

/*
================
sortTestRow
================
*/
func sortTestRow(slot int64, codename string, count int64) enterworld.InventoryRow {
	row := enterworld.InventoryRow{Slot: slot, Codename: codename, StackCount: count, VarianceBits: "0"}
	if codename == sortTestPotion {
		row.RefObjID, row.TypeFlags = 3630, wire.PackTypeFlags(3, 3, 1, 1)
	} else {
		row.RefObjID, row.TypeFlags, row.Durability = 11459, wire.PackTypeFlags(3, 1, 6, 2), 96
	}
	return row
}

/*
================
sortTestRuntime

A character whose bag holds the rows, on a shard with the buttons on.
================
*/
func sortTestRuntime(rows ...enterworld.InventoryRow) (*Runtime, *fakeClock, *enterworld.Character) {
	c := testCharacter()
	c.MissionInventory = rows
	rt, clock := newTestRuntime(c, testItems())
	rt.InventorySort = true
	return rt, clock, c
}

/*
================
sortTestCount

How many potions and swords the bag holds, and how many rows.
================
*/
func sortTestCount(c *enterworld.Character) (potions, swords int64, rows int) {
	for _, row := range c.MissionInventory {
		if row.Codename == sortTestPotion {
			potions += row.StackCount
		} else {
			swords += row.StackCount
		}
	}
	return potions, swords, len(c.MissionInventory)
}

/*
================
sortTestAnswer

The one 0x3FE9 frame of a result: its result byte and the byte after it
(the row count of a done answer, the reason of a refusal).
================
*/
func sortTestAnswer(t *testing.T, result OpResult) (uint8, uint8) {
	t.Helper()
	if len(result.Frames) != 1 || result.Frames[0].Opcode != inventorysort.OpResult || len(result.Frames[0].Payload) < 3 {
		t.Fatalf("answer = %+v (refusal %q)", result.Frames, result.DiagnosticRefusal)
	}
	return result.Frames[0].Payload[1], result.Frames[0].Payload[2]
}

/*
================
TestInventorySortOffRefusesAndTouchesNothing
================
*/
func TestInventorySortOffRefusesAndTouchesNothing(t *testing.T) {
	rt, _, c := sortTestRuntime(sortTestRow(20, sortTestPotion, 30), sortTestRow(13, sortTestPotion, 10))
	rt.InventorySort = false
	for _, mode := range []byte{1, 2} {
		if result := rt.HandleInventorySort(testDivision, c, []byte{mode}); len(result.Frames) != 0 || result.DiagnosticRefusal == "" {
			t.Fatalf("mode %d with the switch off answered %+v", mode, result)
		}
	}
	if c.MissionInventory[0].Slot != 20 || c.MissionInventory[0].StackCount != 30 || len(c.MissionInventory) != 2 {
		t.Fatalf("the bag changed: %+v", c.MissionInventory)
	}
}

/*
================
TestInventorySortStacksAndSorts
================
*/
func TestInventorySortStacksAndSorts(t *testing.T) {
	rt, clock, c := sortTestRuntime(
		sortTestRow(40, sortTestSword, 1),
		sortTestRow(30, sortTestPotion, 30),
		sortTestRow(31, sortTestPotion, 45),
		sortTestRow(20, sortTestPotion, 5),
	)
	if result, rows := sortTestAnswer(t, rt.HandleInventorySort(testDivision, c, []byte{1})); result != inventorysort.ResultDone || rows != 3 {
		t.Fatalf("stack answered %d with %d rows", result, rows)
	}
	// 80 potions: the first row in slot order (20) is full, the next (30) holds the rest.
	bag := bagOf(c)
	if first, _ := bag.At(20); first.Quantity != 50 {
		t.Fatalf("slot 20 = %+v", first)
	}
	if second, _ := bag.At(30); second.Quantity != 30 {
		t.Fatalf("slot 30 = %+v", second)
	}
	if potions, swords, rows := sortTestCount(c); potions != 80 || swords != 1 || rows != 3 {
		t.Fatalf("after the stack: %d potions, %d swords, %d rows", potions, swords, rows)
	}

	// A second request at once is refused; the bag stays.
	if result, reason := sortTestAnswer(t, rt.HandleInventorySort(testDivision, c, []byte{2})); result != inventorysort.ResultRefused || reason != inventorysort.ReasonTooSoon {
		t.Fatalf("a second request at once answered %d / %d", result, reason)
	}
	if _, held := bagOf(c).At(40); !held {
		t.Fatal("the refused sort moved the sword")
	}

	clock.Advance(inventorySortCooldownMs * time.Millisecond)
	if result, rows := sortTestAnswer(t, rt.HandleInventorySort(testDivision, c, []byte{2})); result != inventorysort.ResultDone || rows != 3 {
		t.Fatalf("sort answered %d with %d rows", result, rows)
	}
	bag = bagOf(c)
	for slot, want := range map[uint8]uint16{13: 50, 14: 30, 15: 1} {
		if row, ok := bag.At(slot); !ok || row.Quantity != want {
			t.Fatalf("slot %d = %+v, want %d", slot, row, want)
		}
	}
	if sword, _ := bag.At(15); sword.Codename != sortTestSword || sword.Durability != 96 {
		t.Fatalf("the sword changed: %+v", sword)
	}
	if potions, swords, rows := sortTestCount(c); potions != 80 || swords != 1 || rows != 3 {
		t.Fatalf("after the sort: %d potions, %d swords, %d rows", potions, swords, rows)
	}
}

/*
================
TestInventorySortRefusedWhileTheBagIsHeld

Inside an exchange, keeping or visiting a stall, with a warehouse open,
dead, or with a malformed word, nothing is rearranged.
================
*/
func TestInventorySortRefusedWhileTheBagIsHeld(t *testing.T) {
	rows := func() []enterworld.InventoryRow {
		return []enterworld.InventoryRow{sortTestRow(30, sortTestPotion, 30), sortTestRow(31, sortTestPotion, 45)}
	}
	holds := map[string]func(*testing.T, *Runtime, *enterworld.Character){
		"an exchange": func(_ *testing.T, rt *Runtime, c *enterworld.Character) {
			rt.Exchanges.Open(testDivision, c.Name, "Partner")
		},
		"a stall": func(t *testing.T, rt *Runtime, c *enterworld.Character) {
			if err := rt.Stalls.Open(testDivision, c.Name, "stall", 0); err != nil {
				t.Fatalf("open stall: %v", err)
			}
		},
		"a warehouse": func(_ *testing.T, rt *Runtime, c *enterworld.Character) {
			rt.storageSessions.Store(simulation.WorldKey(testDivision, c.Name), uint32(7))
		},
		"a teleport": func(_ *testing.T, _ *Runtime, c *enterworld.Character) { c.NativeTeleportMode = 1 },
	}
	for name, hold := range holds {
		rt, _, c := sortTestRuntime(rows()...)
		hold(t, rt, c)
		for _, mode := range []byte{1, 2} {
			if result, reason := sortTestAnswer(t, rt.HandleInventorySort(testDivision, c, []byte{mode})); result != inventorysort.ResultRefused || reason != inventorysort.ReasonBusy {
				t.Fatalf("%s, mode %d: answered %d / %d", name, mode, result, reason)
			}
		}
		if c.MissionInventory[0].StackCount != 30 || c.MissionInventory[1].StackCount != 45 || c.MissionInventory[0].Slot != 30 {
			t.Fatalf("%s: the bag changed: %+v", name, c.MissionInventory)
		}
	}

	dead := rebirthTestCharacter(80, 0)
	dead.MissionInventory = rows()
	rt, _ := newTestRuntime(dead, testItems())
	rt.InventorySort = true
	if enterworld.CharacterAlive(dead) {
		t.Fatal("the fixture character is not dead")
	}
	if result, reason := sortTestAnswer(t, rt.HandleInventorySort(testDivision, dead, []byte{1})); result != inventorysort.ResultRefused || reason != inventorysort.ReasonDead {
		t.Fatalf("dead: answered %d / %d", result, reason)
	}
	if dead.MissionInventory[0].StackCount != 30 {
		t.Fatalf("dead: the bag changed: %+v", dead.MissionInventory)
	}

	rt, _, c := sortTestRuntime(rows()...)
	for _, word := range [][]byte{nil, {0}, {3}, {1, 13, 14}, {2, 0}} {
		if result := rt.HandleInventorySort(testDivision, c, word); len(result.Frames) != 0 || result.DiagnosticRefusal == "" {
			t.Fatalf("word %v answered %+v", word, result)
		}
	}
	if c.MissionInventory[0].StackCount != 30 || c.MissionInventory[1].StackCount != 45 {
		t.Fatalf("a malformed word changed the bag: %+v", c.MissionInventory)
	}
}

/*
================
TestInventorySortAFullBag

Every slot taken: a sort still only moves, and a stack frees the slots it
empties.
================
*/
func TestInventorySortAFullBag(t *testing.T) {
	var rows []enterworld.InventoryRow
	c := testCharacter()
	end := int64(inventory.BagEnd(c))
	for slot := int64(inventory.EquipmentSlotEnd); slot < end; slot++ {
		if slot%2 == 0 {
			rows = append(rows, sortTestRow(slot, sortTestPotion, 1+slot%7))
		} else {
			rows = append(rows, sortTestRow(slot, sortTestSword, 1))
		}
	}
	rt, clock, c := sortTestRuntime(rows...)
	potions, swords, count := sortTestCount(c)
	if result, placed := sortTestAnswer(t, rt.HandleInventorySort(testDivision, c, []byte{2})); result != inventorysort.ResultDone || int(placed) != count {
		t.Fatalf("sort of a full bag answered %d with %d rows", result, placed)
	}
	if p, s, n := sortTestCount(c); p != potions || s != swords || n != count {
		t.Fatalf("a full bag's sort changed %d/%d/%d to %d/%d/%d", potions, swords, count, p, s, n)
	}
	clock.Advance(inventorySortCooldownMs * time.Millisecond)
	if result, _ := sortTestAnswer(t, rt.HandleInventorySort(testDivision, c, []byte{1})); result != inventorysort.ResultDone {
		t.Fatalf("stack of a full bag answered %d", result)
	}
	if p, s, n := sortTestCount(c); p != potions || s != swords || n >= count {
		t.Fatalf("a full bag's stack: %d/%d potions, %d/%d swords, %d rows of %d", p, potions, s, swords, n, count)
	}
	seen := map[int64]bool{}
	for _, row := range c.MissionInventory {
		if seen[row.Slot] || row.Slot < int64(inventory.EquipmentSlotEnd) || row.Slot >= end || row.StackCount < 1 {
			t.Fatalf("row %+v", row)
		}
		seen[row.Slot] = true
	}
}

/*
================
TestInventorySortRacingMovesKeepsEveryItem

Four connections of one character at once: two stack and sort without
pause while two move and split stacks between random slots. Whatever
order the requests land in, the bag holds the same potions and swords at
the end, on slots of its own.
================
*/
func TestInventorySortRacingMovesKeepsEveryItem(t *testing.T) {
	rt, _, c := sortTestRuntime(
		sortTestRow(13, sortTestPotion, 50), sortTestRow(14, sortTestPotion, 7), sortTestRow(15, sortTestSword, 1),
		sortTestRow(22, sortTestPotion, 33), sortTestRow(23, sortTestSword, 1), sortTestRow(30, sortTestPotion, 1),
		sortTestRow(31, sortTestPotion, 49), sortTestRow(40, sortTestSword, 1),
	)
	potions, swords, _ := sortTestCount(c)
	moves := make([][]byte, 0, 64)
	for n := 0; n < 64; n++ {
		request := wire.ItemMoveRequest{MovementType: wire.MoveTypeInventory, SourceSlot: uint8(13 + n*7%32), DestSlot: uint8(13 + n*11%32), Quantity: uint16(1 + n%9)}
		moves = append(moves, encodeMove(t, request))
	}
	const rounds = 400
	var wait sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for n := 0; n < rounds; n++ {
				if worker < 2 {
					// The cooldown would refuse nearly all of them: this test is
					// about what the admitted ones do between moves.
					rt.inventorySorts.Delete(simulation.WorldKey(testDivision, c.Name))
					rt.HandleInventorySort(testDivision, c, []byte{byte(1 + (n+worker)%2)})
					continue
				}
				rt.HandleItemMove(testDivision, c, moves[(n*3+worker)%len(moves)])
			}
		}(worker)
	}
	wait.Wait()
	unlock := rt.lockDivision(testDivision)
	defer unlock()
	if p, s, _ := sortTestCount(c); p != potions || s != swords {
		t.Fatalf("after the race: %d potions (had %d), %d swords (had %d)", p, potions, s, swords)
	}
	seen := map[int64]bool{}
	for _, row := range c.MissionInventory {
		if seen[row.Slot] || row.StackCount < 1 || row.Codename == sortTestPotion && row.StackCount > 50 {
			t.Fatalf("row %+v in %+v", row, c.MissionInventory)
		}
		seen[row.Slot] = true
	}
}
