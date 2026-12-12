/*
===========================================================================

weapons.ts - the Ingame Macro's weapon change

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The player
named the quick slots of two weapon sets (foundation ingame-macro-weapons.ts).
Before the macro presses a skill it asks here whether the worn weapon is
one the skill takes; when it is not and one of the two sets is, it is
handed the press of that set's quick slot: the ordinary equip move a
hand's press on the quick slot gives, judged by the server like any other.
This owner holds no item and knows no place of one: every look reads the
quick slots and the inventory anew.

A change takes one look per piece (the weapon, then the shield). The set
is changed again after a wait only, so two skills of two weapons do not
flip it with every press. A piece that does not arrive (a full inventory
for the shield a two-handed weapon pushes out, a stun that locks the
weapon) is pressed once more and then left alone for a while, and the
player is told, instead of being asked for without end.

===========================================================================
*/
import type { IngameMacroWeapons } from "@/engine/contracts/ingame-macro";
import {
	defaultIngameMacroWeapons,
	INGAME_MACRO_SHIELD_SOCKET as SHIELD_SOCKET,
	INGAME_MACRO_WEAPON_FAIL_WAIT_MS as FAIL_WAIT_MS,
	INGAME_MACRO_WEAPON_FAILED_TEXT as FAILED_TEXT,
	INGAME_MACRO_WEAPON_PRESS_RETRY_MS as PRESS_RETRY_MS,
	INGAME_MACRO_WEAPON_SOCKET as WEAPON_SOCKET,
	INGAME_MACRO_WEAPON_STRICT_GAP_MS as STRICT_GAP_MS,
	INGAME_MACRO_WEAPON_SWITCH_GAP_MS as SWITCH_GAP_MS,
	INGAME_MACRO_WEAPON_TELL_MS as TELL_MS,
	INGAME_MACRO_WEAPON_TRIES as TRIES,
	ingameMacroWeaponItem,
	ingameMacroWeaponMissingText
} from "@/engine/foundation/gameplay/ingame-macro-weapons";
import { equipmentAdmits, type EquippedItem, type PressAdmit } from "@/engine/foundation/gameplay/press-admission";
import type { QuickSlot } from "@/engine/foundation/gameplay/quickslots";

/*
================
IngameMacroWeaponsView

What one question sees: the time, the quick slots, the inventory with what
is worn, and whether an item move still waits for the server's answer.
================
*/
export interface IngameMacroWeaponsView {
	readonly now: number;
	readonly quickSlots: readonly QuickSlot[];
	readonly inventory: readonly EquippedItem[];
	readonly pending: boolean;
}

/*
================
IngameMacroWeaponMove

The equip a press on a quick slot gives (quickSlotCommand).
================
*/
export interface IngameMacroWeaponMove {
	readonly kind: "inventory-move";
	readonly source: number;
	readonly destination: number;
	readonly quantity: 0;
}

/*
================
createIngameMacroWeapons
================
*/
export function createIngameMacroWeapons() {
	let settings: IngameMacroWeapons = defaultIngameMacroWeapons();
	// heading: the set being put on (0 none yet). switchedAt: when the
	// change to it began. piece, pressedAt and tries: the socket last
	// pressed for, when, and how often. failedUntil: the sets are left
	// alone until then. toldAt: when the player was last told of a failure.
	let heading = 0, switchedAt = 0, piece = 0, pressedAt = 0, tries = 0, failedUntil = 0, toldAt = 0;
	// The lines owed to the player, and the quick slots he was told of.
	let owed: string[] = [];
	const missing = new Set<string>();

	/*
	================
	gear

	A set's weapon and shield as the quick slots name them now. A named
	quick slot without such an item is told to the player once.
	================
	*/
	function gear( view: IngameMacroWeaponsView, set: number ) {
		const weaponSlot = set === 1 ? settings.main : settings.second;
		const shieldSlot = set === 1 ? settings.mainShield : settings.secondShield;
		const weapon = ingameMacroWeaponItem( view.quickSlots, view.inventory, weaponSlot, WEAPON_SOCKET );
		const shield = ingameMacroWeaponItem( view.quickSlots, view.inventory, shieldSlot, SHIELD_SOCKET );
		for (
			const [slot, item, isShield] of [ [ weaponSlot, weapon, false ], [ shieldSlot, shield, true ] ] as const
		) {
			const key = slot + ":" + isShield;
			if ( !slot || item || missing.has( key ) ) continue;
			missing.add( key );
			owed.push( ingameMacroWeaponMissingText( slot, isShield ) );
		}
		return { weapon, shield };
	}

	/*
	================
	worn

	The equipment as it is once a set is on: its weapon in the weapon's
	socket and its shield in the shield's; a set without a shield keeps
	what the shield's socket holds.
	================
	*/
	function worn( view: IngameMacroWeaponsView, set: number ): EquippedItem[] | null {
		const { weapon, shield } = gear( view, set );
		if ( !weapon ) return null;
		const rest = view.inventory.filter( item =>
			item !== weapon && item !== shield && item.slot !== WEAPON_SOCKET &&
			(!shield || item.slot !== SHIELD_SOCKET)
		);
		return [
			...rest,
			{ ...weapon, slot: WEAPON_SOCKET },
			...(shield ? [ { ...shield, slot: SHIELD_SOCKET } ] : [])
		];
	}

	/*
	================
	next

	The piece of a set that is not worn yet, weapon first, or null.
	================
	*/
	function next( view: IngameMacroWeaponsView, set: number ): { source: number; destination: number; } | null {
		const { weapon, shield } = gear( view, set );
		if ( weapon && weapon.slot !== WEAPON_SOCKET ) return { source: weapon.slot, destination: WEAPON_SOCKET };
		if ( weapon && shield && shield.slot !== SHIELD_SOCKET ) {
			return { source: shield.slot, destination: SHIELD_SOCKET };
		}
		return null;
	}

	return {
		/*
		================
		set

		The player's weapon sets, already checked; what was learned about
		the old ones is forgotten.
		================
		*/
		set( value: IngameMacroWeapons ) {
			settings = value;
			heading = 0;
			switchedAt = 0;
			piece = 0;
			pressedAt = 0;
			tries = 0;
			failedUntil = 0;
			toldAt = 0;
			owed = [];
			missing.clear();
		},
		/*
		================
		fit

		What a skill asks of the weapon: 0 nothing (it takes the worn one,
		or the change is off), 1 or 2 the set to put on first, -1 neither
		set serves it now, so the skill is passed over.
		================
		*/
		fit( view: IngameMacroWeaponsView, admit: PressAdmit | undefined ): number {
			if ( settings.mode === "off" || !settings.main && !settings.second || !admit ) return 0;
			// A change under way is finished first: a set's shield still
			// follows its weapon although the weapon alone already serves.
			if ( heading && next( view, heading ) && view.now >= failedUntil ) {
				const full = worn( view, heading );
				if ( full && equipmentAdmits( admit, full ) ) return heading;
			}
			if ( equipmentAdmits( admit, view.inventory ) ) return 0;
			if ( view.now < failedUntil ) return -1;
			for ( const set of [ 1, 2 ] ) {
				const full = worn( view, set );
				if ( full && next( view, set ) && equipmentAdmits( admit, full ) ) return set;
			}
			return -1;
		},
		/*
		================
		step

		The next press toward a set, or null: nothing is left to put on,
		the last change or the last press is too fresh, or a move still
		waits for its answer.
		================
		*/
		step( view: IngameMacroWeaponsView, set: number ): IngameMacroWeaponMove | null {
			const now = view.now;
			if ( view.pending || now < failedUntil ) return null;
			if ( set !== heading ) {
				const gap = settings.mode === "strict" ? STRICT_GAP_MS : SWITCH_GAP_MS;
				if ( switchedAt && now - switchedAt < gap ) return null;
				heading = set;
				switchedAt = now;
				piece = 0;
			}
			const move = next( view, set );
			if ( !move ) return null;
			if ( move.destination !== piece ) {
				piece = move.destination;
				tries = 0;
				pressedAt = 0;
			}
			if ( pressedAt && now - pressedAt < PRESS_RETRY_MS ) return null;
			if ( tries >= TRIES ) {
				// The server said no (no room for the shield, a stun on the
				// weapon): left alone for a while, and said once in a longer while.
				failedUntil = now + FAIL_WAIT_MS;
				heading = 0;
				piece = 0;
				if ( !toldAt || now - toldAt >= TELL_MS ) {
					toldAt = now;
					owed.push( FAILED_TEXT );
				}
				return null;
			}
			tries++;
			pressedAt = now;
			return { kind: "inventory-move", source: move.source, destination: move.destination, quantity: 0 };
		},
		/*
		================
		takeNotices

		The lines owed to the player, handed over once.
		================
		*/
		takeNotices(): readonly string[] {
			const lines = owed;
			owed = [];
			return lines;
		}
	};
}
