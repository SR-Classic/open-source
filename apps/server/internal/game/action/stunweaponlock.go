/*
===========================================================================

stunweaponlock.go - no weapon or shield change while out of action

Port-only, not native (SRO_SR_CLASSIC_STUN_LOCKS_WEAPON, off by default). While
a character is stunned, asleep, frozen or turned
to stone, a move that puts the weapon or the shield on or takes it off is
refused. Armour and accessories are not touched, and a knock-down is not
one of these states. The check is made once, when the request arrives, so
the refusal is immediate. The goal: a well-timed stun on a player without
his shield out can be used, because he cannot swap it in.

The states are the ones that already forbid every skill
(playerCastBlocked). The original client has no notice of its own for this
refusal, and the reference server was not at hand to read; the answer is
the ordinary "cannot equip the selected item".

===========================================================================
*/

package action

import (
	"os"
	"strings"

	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// EnvStunLocksWeapon forbids weapon and shield changes while stunned,
// asleep, frozen or petrified ("on", "1", "true"). Off is native.
const EnvStunLocksWeapon = "SRO_SR_CLASSIC_STUN_LOCKS_WEAPON"

/*
================
StunLocksWeaponFromEnv
================
*/
func StunLocksWeaponFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvStunLocksWeapon))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
stunLocksWeaponMove

Whether the switch refuses this inventory move: it names the weapon's or
the shield's socket, and the character is in one of the states.
================
*/
func (rt *Runtime) stunLocksWeaponMove(division, name string, request wire.ItemMoveRequest) bool {
	if !rt.StunLocksWeapon {
		return false
	}
	hands := func(slot uint8) bool { return slot == inventory.SocketWeapon || slot == inventory.SocketShield }
	return (hands(request.SourceSlot) || hands(request.DestSlot)) && rt.playerCastBlocked(division, name)
}
