/*
===========================================================================

achievements-fixture.mjs - a player's catalogue of achievements and titles, and a recording kit

Shared by sr-titles.test.mjs and sr-achievements.test.mjs (port-only,
SRO_SR_CLASSIC_ACHIEVEMENTS): the 0x3FF2 and 0x3FF3 bodies the server sends
(SPEC-part1b: the roster's chat flag; SPEC-part2: the version 3 catalogue
with its Server Firsts), the item references that name the rewards, and a
ClassicMenuKit that records what a paint wrote.

===========================================================================
*/
import "./native-source-loader.mjs";

const { OP_TITLE_ROSTER, OP_TITLE_WINDOW } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/titles/titles.ts"
);

export const PURPLE = "#b98cff";
export const PURPLE_RGBA = [ 0xb9 / 255, 0x8c / 255, 0xff / 255, 1 ];
export const BLUE = "#5fb3ff";
export const BLUE_RGBA = [ 0x5f / 255, 0xb3 / 255, 0xff / 255, 1 ];
export const RED = "#ff4040";
// The colour the part-2 title table gives every Server First title.
export const CYAN = "#5ff0e6";
export const CYAN_RGBA = [ 0x5f / 255, 0xf0 / 255, 0xe6 / 255, 1 ];

// The days the finished goals were finished on, at noon UTC so every time
// zone near Europe reads the same date.
export const DEC_7 = Date.UTC( 2026, 11, 7, 12 );
export const DEC_8 = Date.UTC( 2026, 11, 8, 12 );
export const DEC_9 = Date.UTC( 2026, 11, 9, 12 );
export const DEC_10 = Date.UTC( 2026, 11, 10, 12 );

// The item references the client holds: 3676 has not arrived.
export const ITEM_NAMES = new Map( [ [ 61, "Elixir" ], [ 62, "Weapon Stone" ], [ 3675, "Blue Elixir" ] ] );

/*
================
itemReference

The inventory's reference lookup over ITEM_NAMES.
================
*/
export function itemReference( refObjId ) {
	return { name: ITEM_NAMES.get( refObjId ) };
}

/*
================
tier

One goal of an achievement with the fields a test does not care about filled.
================
*/
function tier( id, number, text, count, done, more = {} ) {
	return { id, tier: number, text, count, done, cap: 0, points: 5, title: 0, items: [], first: 0, ...more };
}

/*
================
catalogue

A version 3 catalogue without Server Firsts: four achievements in two
categories, four titles.
Monster hunting has two of three tiers done and grants Monster Hunter at
III; Mangyang hunting has one of two done and grants Pest Controller at
II; Giant slayer has a single tier; Alchemy's second tier waits for the
level cap 90 and grants Warlord.
================
*/
export function catalogue( more = {} ) {
	return {
		v: 3,
		worn: 4,
		points: 15,
		done: 4,
		total: 8,
		categories: [ "MONSTERS", "ALCHEMY" ],
		titles: [
			{
				id: 4,
				name: "Monster Hunter",
				color: PURPLE,
				chat: 1,
				owned: true,
				from: { group: "MONSTER_HUNTER", tier: 3 }
			},
			{
				id: 6,
				name: "Pest Controller",
				color: BLUE,
				chat: 0,
				owned: false,
				from: { group: "PEST_CONTROL", tier: 2 }
			},
			{ id: 7, name: "Sage", color: "#40ff40", owned: true },
			{ id: 8, name: "Warlord", color: RED, owned: false, from: { group: "ALCHEMIST", tier: 2 } }
		],
		achievements: [
			{
				group: "MONSTER_HUNTER",
				name: "Monster hunting",
				category: "MONSTERS",
				have: 600,
				tiers: [
					tier( 1, 1, "Defeat 100 monsters", 100, DEC_8 ),
					tier( 2, 2, "Defeat 500 monsters", 500, DEC_9, { items: [ { id: 61, n: 5 } ] } ),
					tier( 3, 3, "Defeat 2,500 monsters", 2500, 0, { title: 4, items: [ { id: 62, n: 1 } ] } )
				]
			},
			{
				group: "PEST_CONTROL",
				name: "Mangyang hunting",
				category: "MONSTERS",
				have: 51,
				tiers: [
					tier( 21, 1, "Defeat 40 Mangyang", 40, DEC_10, { items: [ { id: 61, n: 5 } ] } ),
					tier( 22, 2, "Defeat 1,000 Mangyang", 1000, 0, {
						title: 6,
						items: [ { id: 3675, n: 1 }, { id: 3676, n: 2 } ]
					} )
				]
			},
			{
				group: "GIANT_SLAYER",
				name: "Giant slayer",
				category: "MONSTERS",
				have: 3,
				tiers: [ tier( 41, 1, "Defeat 10 giant monsters", 10, 0 ) ]
			},
			{
				group: "ALCHEMIST",
				name: "Alchemy",
				category: "ALCHEMY",
				have: 9,
				tiers: [
					tier( 31, 1, "Reach +8", 8, DEC_7 ),
					tier( 32, 2, "Reach +12", 12, 0, { cap: 90, title: 8 } )
				]
			}
		],
		firsts: [],
		...more
	};
}

/*
================
withServerFirsts

The catalogue with three Server Firsts, each with its own title in the
Server First colour, none of them the player's: Monster hunting III not
claimed yet, Mangyang hunting I won by Hero on 9 Dec, Giant slayer won by
a party of three on 10 Dec.
================
*/
export function withServerFirsts( body = catalogue() ) {
	const won = {
		MONSTER_HUNTER: { tier: 3, title: 9, by: [], at: 0 },
		PEST_CONTROL: { tier: 1, title: 10, by: [ "Hero" ], at: DEC_9 },
		GIANT_SLAYER: { tier: 1, title: 11, by: [ "Hero", "Sage", "Tank" ], at: DEC_10 }
	};
	const achievements = body.achievements.map( achievement => {
		const first = won[achievement.group];
		if ( !first ) return achievement;
		return {
			...achievement,
			tiers: achievement.tiers.map( row => {
				if ( row.tier !== first.tier ) return row;
				return first.by.length ?
					{ ...row, first: first.title, firstBy: first.by, firstAt: first.at } :
					{ ...row, first: first.title };
			} )
		};
	} );
	return {
		...body,
		titles: [
			...body.titles,
			{ id: 9, name: "First Monster Hunter", color: CYAN, chat: 1, owned: false },
			{ id: 10, name: "Pest Pioneer", color: CYAN, chat: 1, owned: false },
			{ id: 11, name: "Giant Pioneer", color: CYAN, chat: 1, owned: false }
		],
		achievements,
		firsts: [
			{ goal: 3, group: "MONSTER_HUNTER", ...won.MONSTER_HUNTER },
			{ goal: 21, group: "PEST_CONTROL", ...won.PEST_CONTROL },
			{ goal: 41, group: "GIANT_SLAYER", ...won.GIANT_SLAYER }
		]
	};
}

/*
================
frame

A frame of the given opcode with a JSON body.
================
*/
export function frame( opcode, body ) {
	return { opcode, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}

/*
================
rosterFrame
================
*/
export function rosterFrame( full, titles ) {
	return frame( OP_TITLE_ROSTER, { v: 1, full, titles } );
}

/*
================
windowFrame

A 0x3FF3 frame of any body, the fixture's catalogue by default.
================
*/
/** @param {any} [body] */
export function windowFrame( body = catalogue() ) {
	return frame( OP_TITLE_WINDOW, body );
}

/*
================
recordingKit

A drawing kit that records the texts (with colour and rect), the plain
boxes, the buttons and the controls of a paint.
================
*/
export function recordingKit() {
	/** @type {{ value: string; color: readonly number[]; rect: readonly number[]; }[]} */
	const texts = [];
	/** @type {{ rect: readonly number[]; color: readonly number[]; }[]} */
	const rects = [];
	/** @type {{ id: string; value: string; selected: boolean; }[]} */
	const buttons = [];
	/** @type {any[]} */
	const controls = [];
	return {
		texts,
		rects,
		buttons,
		controls,
		/**
		 * The first text written with this value.
		 * @param {string} value
		 */
		text: value => texts.find( row => row.value === value ),
		kit: /** @type {any} */ ({
			w: 1280,
			h: 720,
			now: 0,
			masteryIcon: () => "",
			full: [ 0, 0, 1280, 720 ],
			white: [ 1, 1, 1, 1 ],
			lineHeight: 12,
			quads: [],
			controls,
			blocks: [],
			measure: value => value.length * 6,
			textQuads: ( value, rect, _clip, color ) => {
				texts.push( { value, color, rect } );
				return [];
			},
			rect: ( rect, color ) => void rects.push( { rect, color } ),
			image: () => {},
			hasImage: () => true,
			windowOrigin: ( _name, initial ) => initial,
			beginWindow: () => [ 0, 0, 0, 0 ],
			endWindow: () => {},
			windowBox: () => {},
			closeButton: ( x, y, id ) => void controls.push( { id, rect: [ x, y, 16, 16 ] } ),
			button: ( id, value, x, y, width, _disabled, selected = false ) => {
				buttons.push( { id, value, selected } );
				controls.push( { id, rect: [ x, y, width, 24 ] } );
			},
			comboBox: () => {},
			editBox: () => {}
		})
	};
}
