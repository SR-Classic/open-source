/*
===========================================================================

jobsuitbound_test.go - a job suit stays on its account (port-only, not native)

===========================================================================
*/

package action

import (
	"bytes"
	"reflect"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
jobSuitBoundFixture

The Empire's suit fixture with the trader's suit known to the item table
as a tradeable row that may fall on death, and a plain tradeable potion
beside it.
================
*/
func jobSuitBoundFixture(t *testing.T) (*Runtime, *enterworld.Character) {
	t.Helper()
	owner := instanceWorldTestCharacter(11, "Owner")
	rt := empireSuitFixture(t, owner)
	items := rt.deps.ItemReferences().(staticItemSource)
	items["ITEM_TEST_TRADER_SUIT"] = &enterworld.ItemRef{RefObjID: 9001, Codename: "ITEM_TEST_TRADER_SUIT", TypeIDs: [4]int64{3, 1, 7, 1},
		CanDrop: true, CanDropOnDeath: true, NativeFields: enterworld.NewNativeFields(map[string]float64{"canTrade": 1})}
	items["ITEM_TEST_PLAIN"] = &enterworld.ItemRef{RefObjID: 9002, Codename: "ITEM_TEST_PLAIN", TypeIDs: [4]int64{3, 3, 1, 1},
		CanDrop: true, CanDropOnDeath: true, NativeFields: enterworld.NewNativeFields(map[string]float64{"canTrade": 1})}
	if items["ITEM_TEST_TRADER_SUIT"].TypeFlags() != empireTestSuitFlags {
		t.Fatalf("the suit's row has type flags %#x, the bag's suit %#x", items["ITEM_TEST_TRADER_SUIT"].TypeFlags(), empireTestSuitFlags)
	}
	return rt, owner
}

/*
================
TestJobSuitNeverPassesToAnotherPlayerWhileSuitLevelsAreOn

On, the suit cannot be traded, stalled or listed, cannot be dropped and
never falls on death; a plain item still can. Off, the suit moves as
native.
================
*/
func TestJobSuitNeverPassesToAnotherPlayerWhileSuitLevelsAreOn(t *testing.T) {
	rt, owner := jobSuitBoundFixture(t)
	if rt.Tradeable("ITEM_TEST_TRADER_SUIT", false, nil) || !rt.Tradeable("ITEM_TEST_PLAIN", false, nil) {
		t.Fatal("on: the suit is tradeable or the plain item is not")
	}
	if slots := rt.deathDropSlots(owner); !slots[empireTestSuitSlot].Occupied || slots[empireTestSuitSlot].Droppable {
		t.Fatalf("on: the suit's slot on death: %+v", slots[empireTestSuitSlot])
	}
	before := owner.Snapshot()
	r := rt.HandleItemMove(testDivision, owner, encodeMove(t, wire.ItemMoveRequest{MovementType: wire.MoveTypeGroundDrop, SourceSlot: uint8(empireTestSuitSlot)}))
	if len(r.Frames) != 1 || !bytes.Equal(r.Frames[0].Payload, []byte{2, wire.ErrCodeCannotBeDropped}) ||
		!reflect.DeepEqual(before.MissionInventory, owner.MissionInventory) {
		t.Fatalf("on: the drop: %+v", r)
	}

	suit := rt.empire.suit
	rt.empire.suit = nil
	if !rt.Tradeable("ITEM_TEST_TRADER_SUIT", false, nil) || !rt.deathDropSlots(owner)[empireTestSuitSlot].Droppable {
		t.Fatal("off: the suit is still bound")
	}
	r = rt.HandleItemMove(testDivision, owner, encodeMove(t, wire.ItemMoveRequest{MovementType: wire.MoveTypeGroundDrop, SourceSlot: uint8(empireTestSuitSlot)}))
	dropped := false
	for _, frame := range r.Frames {
		dropped = dropped || frame.Opcode == wire.OpItemMoveResponse && len(frame.Payload) > 0 && frame.Payload[0] == 1
	}
	if !dropped || bagCount(owner, "ITEM_TEST_TRADER_SUIT") != 0 {
		t.Fatalf("off: the drop: %+v", r)
	}
	rt.empire.suit = suit
	if rt.jobSuitBound(enterworld.InventoryRow{}.TypeFlags) {
		t.Fatal("a row that is no job suit is bound")
	}
}
