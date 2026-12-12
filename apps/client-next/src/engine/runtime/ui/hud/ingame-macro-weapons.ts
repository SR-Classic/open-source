/*
===========================================================================

ingame-macro-weapons.ts - the Weapons tab of the Ingame Macro's window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The window
(ingame-macro-hud.ts) owns the settings; this file draws the tab and turns
a click on one of its controls into the new weapon sets.

The tab shows the row that sets when the weapon is changed, and four rows: the
main weapon, its shield, the second weapon and its shield. Each row names
a quick slot, picked from the quick slots that hold such an item now, so
nothing has to be typed and no wrong slot can be picked.

===========================================================================
*/
import type { IngameMacroWeapons } from "@/engine/contracts/ingame-macro";
import type { UiQuad } from "@/engine/contracts/ui";
import { INGAME_MACRO_PREFIX } from "@/engine/foundation/gameplay/ingame-macro";
import { ingameMacroWeaponSlotName } from "@/engine/foundation/gameplay/ingame-macro-weapons";
import { CLASSIC_MENU_DIM as DIM, type ClassicMenuKit } from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_ROW as ROW,
	type IngameMacroSettingsRow
} from "@/engine/foundation/ui/ingame-macro-layout";

export const INGAME_MACRO_WEAPONS_PREFIX = INGAME_MACRO_PREFIX + "weapon-";
const MODE_PREFIX = INGAME_MACRO_WEAPONS_PREFIX + "mode:";
// The modes as their list shows them, and what the chosen one does.
const MODE_WORDS = [
	[ "off", "Off", "The macro never changes your weapon." ],
	[ "smooth", "Smooth", "Changes only when it has to, and returns to the main weapon." ],
	[ "strict", "Strict", "Follows the order of your attack sequence." ]
] as const;
const NONE = "None";

// The four rows, top to bottom: the setting each one names, its words,
// and whether it takes a shield.
const ROWS = [
	[ "main", "Main weapon", false ],
	[ "mainShield", "Main shield", true ],
	[ "second", "Second weapon", false ],
	[ "secondShield", "Second shield", true ]
] as const;

// The height the tab takes under the window's tab buttons: the mode, a
// line, the four rows and the notes under them.
export const INGAME_MACRO_WEAPONS_HEIGHT = ROW + LABEL + GAP + ROWS.length * ROW + GAP + 3 * LABEL;

/*
================
IngameMacroWeaponOffer

A quick slot the window offers for a row: its number and the name of the
item on it.
================
*/
export interface IngameMacroWeaponOffer {
	readonly slot: number;
	readonly name: string;
}

/*
================
IngameMacroWeaponsTools

The window's own drawing the tab uses: a line of text across the window,
and a settings row with its combo box.
================
*/
export interface IngameMacroWeaponsTools {
	readonly line: ( value: string, y: number, color: UiQuad["color"], hAlign?: number ) => void;
	readonly setting: ( row: IngameMacroSettingsRow, y: number ) => void;
}

/*
================
ingameMacroWeaponsClick

The weapon sets after a click on one of the tab's controls.
================
*/
export function ingameMacroWeaponsClick( weapons: IngameMacroWeapons, id: string ): IngameMacroWeapons {
	if ( id.startsWith( MODE_PREFIX ) ) {
		const mode = MODE_WORDS.find( row => row[0] === id.slice( MODE_PREFIX.length ) )?.[0];
		return mode ? { ...weapons, mode } : weapons;
	}
	for ( const [key] of ROWS ) {
		const prefix = INGAME_MACRO_WEAPONS_PREFIX + key + ":";
		if ( id.startsWith( prefix ) ) return { ...weapons, [key]: Number( id.slice( prefix.length ) ) };
	}
	return weapons;
}

/*
================
paintIngameMacroWeapons

Draws the tab from (left, top) down. The offers are the quick slots that
hold a weapon, and a shield, now.
================
*/
export function paintIngameMacroWeapons(
	kit: ClassicMenuKit,
	at: readonly [number, number],
	settings: IngameMacroWeapons,
	offers: {
		readonly weapons?: readonly IngameMacroWeaponOffer[];
		readonly shields?: readonly IngameMacroWeaponOffer[];
	},
	tools: IngameMacroWeaponsTools
) {
	const [left, top] = at;
	let y = top;
	tools.setting( {
		key: "weapon-mode",
		name: "Weapon switch",
		prefix: MODE_PREFIX,
		options: MODE_WORDS,
		chosen: settings.mode
	}, y );
	y += ROW;
	tools.line( MODE_WORDS.find( row => row[0] === settings.mode )?.[2] ?? "", y, DIM );
	y += LABEL + GAP;
	for ( const [key, name, shield] of ROWS ) {
		const offered = (shield ? offers.shields : offers.weapons) ?? [], chosen = settings[key];
		const label = ( offer: IngameMacroWeaponOffer ) =>
			ingameMacroWeaponSlotName( offer.slot ) + (offer.name ? "  " + offer.name : "");
		tools.setting( {
			key: "weapon-" + key,
			name,
			prefix: INGAME_MACRO_WEAPONS_PREFIX + key + ":",
			options: [ [ "0", NONE ], ...offered.map( offer => [ String( offer.slot ), label( offer ) ] as const ) ],
			chosen: String( chosen ),
			// A named quick slot that holds no such item any more is shown as that.
			...(chosen && !offered.some( offer => offer.slot === chosen ) ?
				{ value: ingameMacroWeaponSlotName( chosen ) + " (empty)" } :
				{})
		}, y );
		y += ROW;
	}
	y += GAP;
	tools.line( "Put your weapons on quick slots first, then pick the slots here.", y, DIM );
	y += LABEL;
	tools.line( "A change waits until the running skill is over.", y, DIM );
}
