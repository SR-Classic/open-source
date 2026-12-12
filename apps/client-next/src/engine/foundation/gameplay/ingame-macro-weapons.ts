/*
===========================================================================

ingame-macro-weapons.ts - the Ingame Macro's two weapon sets: limits, check and words

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The player
tells the macro on which quick slots his weapons lie: a main weapon with
its shield and a second weapon with its shield. The macro holds no item
and moves none by a way of its own: it remembers quick slot numbers, and
when a skill needs the other set it gives the press of that quick slot,
which is the equip a hand's press gives. The game keeps a quick slot on
its item wherever a swap puts it (quickslot-inventory.ts), so a number
stays right across every change.

===========================================================================
*/
import type { IngameMacroWeapons } from "@/engine/contracts/ingame-macro";
import { equipmentSocket } from "./item-activation";
import { quickSlotItemSlot, type QuickSlot } from "./quickslots";

// The sockets a weapon and a shield are worn in.
export const INGAME_MACRO_WEAPON_SOCKET = 6;
export const INGAME_MACRO_SHIELD_SOCKET = 7;
// The quick slots of the four bars F1 to F4, ten keys each (hotbarSlot).
export const INGAME_MACRO_WEAPON_SLOT_MAX = 40;
const BAR_KEYS = 10;
// The shortest time between two changes of the set (two to three seconds), and
// between two presses of one quick slot whose
// equip has not shown yet.
export const INGAME_MACRO_WEAPON_SWITCH_GAP_MS = 2500;
// In the strict mode the set follows the order of the sequence, so it may
// change sooner (one second).
export const INGAME_MACRO_WEAPON_STRICT_GAP_MS = 1000;
export const INGAME_MACRO_WEAPON_MODES = [ "off", "smooth", "strict" ] as const;
export const INGAME_MACRO_WEAPON_PRESS_RETRY_MS = 1500;
// A piece that is still not worn after this many presses is given up: the
// set is left alone for the wait, and the player is told once in the
// longer time.
export const INGAME_MACRO_WEAPON_TRIES = 2;
export const INGAME_MACRO_WEAPON_FAIL_WAIT_MS = 10000;
export const INGAME_MACRO_WEAPON_TELL_MS = 30000;
export const INGAME_MACRO_WEAPON_FAILED_TEXT =
	"Ingame Macro: could not switch weapons (full inventory or stunned?). Trying again shortly.";

/*
================
defaultIngameMacroWeapons

Off, and no quick slot named.
================
*/
export function defaultIngameMacroWeapons(): IngameMacroWeapons {
	return { mode: "off", main: 0, mainShield: 0, second: 0, secondShield: 0 };
}

/*
================
slot

A quick slot number of the four bars, or 0 for none.
================
*/
function slot( value: unknown ): number {
	return typeof value === "number" && Number.isInteger( value ) && value >= 1 &&
			value <= INGAME_MACRO_WEAPON_SLOT_MAX ?
		value :
		0;
}

/*
================
ingameMacroWeapons

The weapon sets as they may be used, from anything.
================
*/
export function ingameMacroWeapons( value: unknown ): IngameMacroWeapons {
	if ( !value || typeof value !== "object" ) return defaultIngameMacroWeapons();
	const raw = value as Record<string, unknown>;
	return {
		// The first form of these settings had a tick only: it was what smooth is.
		mode: INGAME_MACRO_WEAPON_MODES.find( mode => mode === raw.mode ) ?? (raw.auto === true ? "smooth" : "off"),
		main: slot( raw.main ),
		mainShield: slot( raw.mainShield ),
		second: slot( raw.second ),
		secondShield: slot( raw.secondShield )
	};
}

/*
================
ingameMacroWeaponSlotName

A quick slot as the player reads it: its bar and its key ("F4 3").
================
*/
export function ingameMacroWeaponSlotName( slot: number ): string {
	const bar = Math.floor( (slot - 1) / BAR_KEYS ) + 1, key = (slot - 1) % BAR_KEYS + 1;
	return "F" + bar + " " + (key % BAR_KEYS);
}

/*
================
ingameMacroWeaponMissingText

The line the player reads when a quick slot he named holds no such item.
================
*/
export function ingameMacroWeaponMissingText( slot: number, shield: boolean ): string {
	return "Ingame Macro: quick slot " + ingameMacroWeaponSlotName( slot ) + " holds no " +
		(shield ? "shield" : "weapon") + ".";
}

/*
================
ingameMacroWeaponItem

The item a quick slot of a set names, when it is one for the socket (a
weapon, or a shield): the row of the inventory, worn or in the bag.
================
*/
export function ingameMacroWeaponItem<Item extends { readonly slot: number; readonly typeFlags: number; }>(
	quickSlots: readonly QuickSlot[],
	inventory: readonly Item[],
	slot: number,
	socket: number
): Item | undefined {
	const row = slot ? quickSlots.find( entry => entry.slot === slot ) : undefined;
	const at = row ? quickSlotItemSlot( row ) : null;
	const item = at === null ? undefined : inventory.find( entry => entry.slot === at );
	return item && equipmentSocket( item.typeFlags ) === socket ? item : undefined;
}

/*
================
ingameMacroWeaponSlots

The quick slots of the four bars that hold an item for the socket, in
their order: what the window offers for a row.
================
*/
export function ingameMacroWeaponSlots(
	quickSlots: readonly QuickSlot[],
	inventory: readonly { readonly slot: number; readonly typeFlags: number; }[],
	socket: number
): number[] {
	return quickSlots.filter( row =>
		row.slot >= 1 && row.slot <= INGAME_MACRO_WEAPON_SLOT_MAX &&
		ingameMacroWeaponItem( quickSlots, inventory, row.slot, socket ) !== undefined
	).map( row => row.slot ).sort( ( a, b ) => a - b );
}
