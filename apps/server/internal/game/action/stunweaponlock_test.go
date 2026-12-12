/*
===========================================================================

stunweaponlock_test.go - the shard's rule against weapon and shield changes
while stunned, with its switch off and on

===========================================================================
*/

package action

import (
	"testing"

	"opensro.online/server/internal/game/abnormal"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
TestStunLocksWeaponAndShieldOnlyWithTheSwitch

A stunned character asks to take the weapon off, to take the shield off and
to move a piece of armour. Off, the rule refuses none of them. On, the
weapon and the shield answer "cannot equip" and the armour is left to the
ordinary move; once the stun is gone the weapon is free again.
================
*/
func TestStunLocksWeaponAndShieldOnlyWithTheSwitch(t *testing.T) {
	rt, clock, character, source := newCombatTestRuntime(t, 100)
	now := clock.NowMs()
	stun := abnormal.Record{Status: abnormal.Stun, Level: 1, Grade: 1, DurationMs: 5000, SourceGID: source.Gid}
	rt.playerAbnormalPublication(testDivision, character,
		rt.applyPlayerAbnormalInDoor(testDivision, character, false, []abnormal.Record{stun}, now))
	if !rt.playerCastBlocked(testDivision, character.Name) {
		t.Fatal("the fixture's stun did not take")
	}
	const bagSlot, armourSlot = 20, 1
	refused := func(source uint8) bool {
		t.Helper()
		result := rt.HandleItemMove(testDivision, character, encodeMove(t, wire.ItemMoveRequest{
			MovementType: wire.MoveTypeInventory, SourceSlot: source, DestSlot: bagSlot, Quantity: 1}))
		if len(result.Frames) == 0 {
			return false
		}
		payload := result.Frames[0].Payload
		return result.Frames[0].Opcode == wire.OpItemMoveResponse && len(payload) == 2 && payload[0] == 2 && payload[1] == wire.ErrCodeCantEquip
	}

	for _, slot := range []uint8{inventory.SocketWeapon, inventory.SocketShield, armourSlot} {
		if rt.stunLocksWeaponMove(testDivision, character.Name, wire.ItemMoveRequest{SourceSlot: slot, DestSlot: bagSlot}) {
			t.Fatalf("switch off: slot %d is locked", slot)
		}
	}

	rt.StunLocksWeapon = true
	if !refused(inventory.SocketWeapon) || !refused(inventory.SocketShield) {
		t.Fatal("switch on: a stunned character changed weapon or shield")
	}
	// Onto the socket counts as well as off it.
	if !rt.stunLocksWeaponMove(testDivision, character.Name, wire.ItemMoveRequest{SourceSlot: bagSlot, DestSlot: inventory.SocketWeapon}) {
		t.Fatal("switch on: equipping a weapon is not locked")
	}
	if rt.stunLocksWeaponMove(testDivision, character.Name, wire.ItemMoveRequest{SourceSlot: armourSlot, DestSlot: bagSlot}) {
		t.Fatal("switch on: armour is locked too")
	}

	rt.clearPlayerAbnormalInDoor(testDivision, character, now)
	if rt.stunLocksWeaponMove(testDivision, character.Name, wire.ItemMoveRequest{SourceSlot: inventory.SocketWeapon, DestSlot: bagSlot}) {
		t.Fatal("the lock outlived the stun")
	}
}
