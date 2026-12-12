/*
===========================================================================

ingame-macro-party.ts - the Party tab of the Ingame Macro's window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The window
(ingame-macro-hud.ts) owns the settings and the tab's state; this file
draws the tab and names its controls:

	a row that sets which of the player's resurrection skills raises a
	dead member, or none;
	at the right the members: "everyone", the other players of the party
	as it is now, and the names that still hold skills although their
	player is not in it;
	at the left the skills kept active on the chosen one, in two rows of
	four; a click on one removes it;
	below, the learned skills that can be used on another player, paged;
	a click adds one to the chosen member.

===========================================================================
*/
import type { IngameMacroSettings, IngameMacroStep } from "@/engine/contracts/ingame-macro";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	INGAME_MACRO_PARTY_SLOTS,
	INGAME_MACRO_PREFIX,
	INGAME_MACRO_SEQUENCE_SLOTS
} from "@/engine/foundation/gameplay/ingame-macro";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_GOLD as GOLD,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_ACTIVE_BAND as ACTIVE_BAND,
	INGAME_MACRO_BUTTON_HEIGHT as BUTTON_HEIGHT,
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_INNER as INNER,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_OPTION_HEIGHT as OPTION_HEIGHT,
	INGAME_MACRO_PAGE_BUTTON_WIDTH as PAGE_BUTTON_WIDTH,
	INGAME_MACRO_ROW as ROW,
	INGAME_MACRO_SLOT as SLOT,
	INGAME_MACRO_SLOT_FILL as SLOT_FILL,
	INGAME_MACRO_SLOT_GAP as SLOT_GAP,
	type IngameMacroSettingsRow
} from "@/engine/foundation/ui/ingame-macro-layout";

export const INGAME_MACRO_PARTY_REVIVE_PREFIX = INGAME_MACRO_PREFIX + "party-revive:";
export const INGAME_MACRO_PARTY_MEMBER_PREFIX = INGAME_MACRO_PREFIX + "party-member:";
export const INGAME_MACRO_PARTY_SKILL_PREFIX = INGAME_MACRO_PREFIX + "party-skill:";
export const INGAME_MACRO_PARTY_ADD_PREFIX = INGAME_MACRO_PREFIX + "add-party:";
export const INGAME_MACRO_PARTY_PREVIOUS_ID = INGAME_MACRO_PREFIX + "party-previous";
export const INGAME_MACRO_PARTY_NEXT_ID = INGAME_MACRO_PREFIX + "party-next";

// The chosen member's skills in rows of four at the left, the list of
// members at the right (everyone and a full party), and two rows of the
// skills that can be used on another player.
const COLUMNS = 4;
const GRID = COLUMNS * SLOT + (COLUMNS - 1) * SLOT_GAP;
const LIST_ROWS = 8;
const PAGE_ROWS = 2;
const PAGE_CELLS = INGAME_MACRO_SEQUENCE_SLOTS * PAGE_ROWS;
const EVERYONE = "Everyone in the party";
const REVIVE_OFF = "Off";
const REVIVE_UNLEARNED = "Skill no longer learned";

// The height the tab takes under the window's tab buttons.
export const INGAME_MACRO_PARTY_HEIGHT = ROW + LABEL + GAP + LABEL + LIST_ROWS * OPTION_HEIGHT + GAP + LABEL +
	PAGE_ROWS * (SLOT + SLOT_GAP) + BUTTON_HEIGHT;

/*
================
IngameMacroPartyView

What the tab shows: the settings, the learned skills that can be used on
another player and the learned resurrection skills (each with the step it
stands for, its name and the path of its picture), the names of the other players in the party now, whose
skills are shown ("" everyone), and the page of the skill list.
================
*/
export interface IngameMacroPartyView {
	readonly settings: IngameMacroSettings;
	readonly friend: readonly { readonly step: IngameMacroStep; readonly name: string; readonly image: string; }[];
	readonly revive: readonly { readonly step: IngameMacroStep; readonly name: string; }[];
	readonly members: readonly string[];
	readonly member: string;
	readonly page: number;
}

/*
================
IngameMacroPartyTools

The window's own drawing the tab uses, so both look alike: a line of text
across the window, a framed skill place, and a settings row with its
combo box.
================
*/
export interface IngameMacroPartyTools {
	readonly line: ( value: string, y: number, color: UiQuad["color"], hAlign?: number ) => void;
	readonly cell: ( x: number, y: number, image: string, shaded: boolean ) => UiRect;
	readonly setting: ( row: IngameMacroSettingsRow, y: number ) => void;
}

/*
================
ingameMacroPartySkills

The skills kept active on a member ("" everyone).
================
*/
export function ingameMacroPartySkills( settings: IngameMacroSettings, member: string ): readonly number[] {
	const party = settings.party;
	return member ? party.members.find( row => row.name === member )?.skills ?? [] : party.everyone;
}

/*
================
paintIngameMacroParty

Draws the tab from (left, top) down. Returns what the window keeps for the
next click: the names it listed, row by row, the member whose skills it
showed (everyone when the chosen one is no longer listed), and the page
and the number of pages of the skill list.
================
*/
export function paintIngameMacroParty(
	kit: ClassicMenuKit,
	at: readonly [number, number],
	view: IngameMacroPartyView,
	tools: IngameMacroPartyTools
): { listed: readonly string[]; member: string; page: number; pages: number; } {
	const [left, top] = at, settings = view.settings;
	let y = top;
	tools.setting( {
		key: "party-revive",
		name: "Resurrect party members",
		prefix: INGAME_MACRO_PARTY_REVIVE_PREFIX,
		options: [
			[ "0", REVIVE_OFF ],
			...view.revive.flatMap( offer =>
				offer.step.kind === "skill" ? [ [ String( offer.step.id ), offer.name ] as const ] : []
			)
		],
		chosen: String( settings.party.revive ),
		// A picked skill the player no longer has is named as that.
		...(settings.party.revive &&
				!view.revive.some( offer => offer.step.kind === "skill" && offer.step.id === settings.party.revive ) ?
			{ value: REVIVE_UNLEARNED } :
			{})
	}, y );
	y += ROW;
	tools.line( "Members inside your hunting range are looked after.", y, DIM );
	y += LABEL + GAP;

	const kept = settings.party.members.map( row => row.name );
	const listed = [ "", ...view.members, ...kept.filter( name => !view.members.includes( name ) ) ]
		.slice( 0, LIST_ROWS );
	const member = listed.includes( view.member ) ? view.member : "";
	const listLeft = left + GRID + SLOT_GAP, listWidth = INNER - GRID - SLOT_GAP;
	const gridHead: UiRect = [ left, y, GRID, LABEL ];
	kit.quads.push(
		...kit.textQuads( "Skills for " + (member || "everyone"), gridHead, gridHead, GOLD, { vAlign: 1 } )
	);
	const listHead: UiRect = [ listLeft, y, listWidth, LABEL ];
	kit.quads.push( ...kit.textQuads( "Party members", listHead, listHead, GOLD, { vAlign: 1 } ) );
	y += LABEL;

	// The chosen member's skills; a click on one removes it.
	const held = ingameMacroPartySkills( settings, member );
	for ( let index = 0; index < INGAME_MACRO_PARTY_SLOTS; index++ ) {
		const skill = held[index];
		const offer = skill === undefined ?
			undefined :
			view.friend.find( candidate => candidate.step.kind === "skill" && candidate.step.id === skill );
		const r = tools.cell(
			left + (index % COLUMNS) * (SLOT + SLOT_GAP),
			y + Math.floor( index / COLUMNS ) * (SLOT + SLOT_GAP),
			offer?.image ?? "",
			false
		);
		if ( skill === undefined ) continue;
		const name = offer?.name ?? "Skill no longer learned";
		kit.controls.push( {
			id: INGAME_MACRO_PARTY_SKILL_PREFIX + index,
			label: "Remove " + name,
			kind: "button",
			rect: r
		} );
	}

	// The members; the chosen one is lit, and each shows how many skills it holds.
	const area: UiRect = [ listLeft, y, listWidth, LIST_ROWS * OPTION_HEIGHT ];
	kit.rect( [ area[0] - 1, area[1] - 1, area[2] + 2, area[3] + 2 ], EDGE );
	kit.rect( area, SLOT_FILL );
	listed.forEach( ( name, index ) => {
		const r: UiRect = [ area[0], area[1] + index * OPTION_HEIGHT, area[2], OPTION_HEIGHT ];
		if ( name === member ) kit.rect( r, ACTIVE_BAND );
		const present = !name || view.members.includes( name );
		const count = ingameMacroPartySkills( settings, name ).length;
		const words: UiRect = [ r[0] + 5, r[1], r[2] - 30, r[3] ];
		const caption = name ? (present ? name : name + " (away)") : EVERYONE;
		kit.quads.push(
			...kit.textQuads( caption, words, r, name === member ? GOLD : present ? kit.white : DIM, { vAlign: 1 } )
		);
		if ( count ) {
			const tally: UiRect = [ r[0] + r[2] - 25, r[1], 20, r[3] ];
			kit.quads.push( ...kit.textQuads( String( count ), tally, r, DIM, { hAlign: 2, vAlign: 1 } ) );
		}
		kit.controls.push( {
			id: INGAME_MACRO_PARTY_MEMBER_PREFIX + index,
			label: caption,
			kind: "button",
			rect: r,
			selected: name === member
		} );
	} );
	y += LIST_ROWS * OPTION_HEIGHT + GAP;

	// The learned skills that can be used on another player, paged. One the
	// member already holds, and every skill while his places are full, is
	// shaded: a click on it adds nothing.
	tools.line( "Skills for other players", y, GOLD );
	tools.line( "Click a skill to add it", y, DIM, 2 );
	y += LABEL;
	const pages = Math.max( 1, Math.ceil( view.friend.length / PAGE_CELLS ) );
	const page = Math.min( view.page, pages - 1 );
	const full = held.length >= INGAME_MACRO_PARTY_SLOTS;
	view.friend.slice( page * PAGE_CELLS, (page + 1) * PAGE_CELLS ).forEach( ( offer, index ) => {
		const skill = offer.step.kind === "skill" ? offer.step.id : 0;
		const r = tools.cell(
			left + (index % INGAME_MACRO_SEQUENCE_SLOTS) * (SLOT + SLOT_GAP),
			y + Math.floor( index / INGAME_MACRO_SEQUENCE_SLOTS ) * (SLOT + SLOT_GAP),
			offer.image,
			full || held.includes( skill )
		);
		kit.controls.push( {
			id: INGAME_MACRO_PARTY_ADD_PREFIX + skill,
			label: "Add " + offer.name,
			kind: "button",
			rect: r
		} );
	} );
	if ( !view.friend.length ) tools.line( "No learned skill can be used on another player yet.", y, DIM );
	y += PAGE_ROWS * (SLOT + SLOT_GAP);
	kit.button( INGAME_MACRO_PARTY_PREVIOUS_ID, "Previous", left, y, PAGE_BUTTON_WIDTH, page === 0 );
	kit.button(
		INGAME_MACRO_PARTY_NEXT_ID,
		"Next",
		left + INNER - PAGE_BUTTON_WIDTH,
		y,
		PAGE_BUTTON_WIDTH,
		page >= pages - 1
	);
	const count: UiRect = [ left + PAGE_BUTTON_WIDTH, y, INNER - 2 * PAGE_BUTTON_WIDTH, BUTTON_HEIGHT ];
	kit.quads.push(
		...kit.textQuads( "Page " + (page + 1) + " of " + pages, count, count, DIM, { hAlign: 1, vAlign: 1 } )
	);
	return { listed, member, page, pages };
}
