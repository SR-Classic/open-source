/*
===========================================================================

ingame-macro-skills-tab.ts - the Skills tab of the Ingame Macro's window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The window
(ingame-macro-hud.ts) owns the settings and the tab's state; this file
draws the tab, names its controls and says what a click, a drop and a
hover on one of them mean:

	two buttons for the player's two skill presets; each preset holds its
	own imbue, attack sequence and self buffs, and a click changes which
	one the macro works with;
	the imbue in a box of its own, the attack sequence, the self buffs;
	a click on a filled place empties it, and a filled place of the
	sequence or of the buffs can be dragged onto another place of its
	list to change the order;
	below, the learned skills to fill the three from, paged; a click on a
	part (its name or one of its places) turns that list to what fits it.

Every place and every offered skill shows the skill's full tooltip, as the
skill window does: the window asks ingameMacroSkillOf which skill a
control stands for.

===========================================================================
*/
import type { IngameMacroSettings, IngameMacroStep } from "@/engine/contracts/ingame-macro";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	INGAME_MACRO_PREFIX,
	INGAME_MACRO_SEQUENCE_SLOTS,
	INGAME_MACRO_UPKEEP_SLOTS,
	ingameMacroMoved,
	ingameMacroPreset
} from "@/engine/foundation/gameplay/ingame-macro";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_GOLD as GOLD,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_ACTIVE_BAND as ACTIVE_BAND,
	INGAME_MACRO_BUTTON_HEIGHT as BUTTON_HEIGHT,
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_INNER as INNER,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_PAGE_BUTTON_WIDTH as PAGE_BUTTON_WIDTH,
	INGAME_MACRO_SLOT as SLOT,
	INGAME_MACRO_SLOT_GAP as SLOT_GAP
} from "@/engine/foundation/ui/ingame-macro-layout";

const IMBUE_CLEAR_ID = INGAME_MACRO_PREFIX + "imbue-clear";
const STEP_PREFIX = INGAME_MACRO_PREFIX + "step:";
const UPKEEP_PREFIX = INGAME_MACRO_PREFIX + "upkeep:";
const ADD_ATTACK_ID = INGAME_MACRO_PREFIX + "add-attack";
const ADD_SKILL_PREFIX = INGAME_MACRO_PREFIX + "add-skill:";
const ADD_UPKEEP_PREFIX = INGAME_MACRO_PREFIX + "add-upkeep:";
const SET_IMBUE_PREFIX = INGAME_MACRO_PREFIX + "set-imbue:";
const LIST_PREFIX = INGAME_MACRO_PREFIX + "list:";
// A heading and an empty place of a part turn the skill list to the part,
// as the list buttons do. Every control needs an id of its own, so they
// have their own prefixes, and an empty place adds which place it is.
const PART_PREFIX = INGAME_MACRO_PREFIX + "part:";
const PLACE_PREFIX = INGAME_MACRO_PREFIX + "place:";
const PAGE_PREVIOUS_ID = INGAME_MACRO_PREFIX + "page-previous";
const PAGE_NEXT_ID = INGAME_MACRO_PREFIX + "page-next";
const PRESET_PREFIX = INGAME_MACRO_PREFIX + "preset:";

// The band behind the part the skill list belongs to.
const BAND_PAD = 4;
// The rows of places the buffs take.
const UPKEEP_ROWS = INGAME_MACRO_UPKEEP_SLOTS / INGAME_MACRO_SEQUENCE_SLOTS;
// Three choices share a row of the window, and so do the two presets.
const CHOICE_WIDTH = Math.floor( (INNER - 2 * SLOT_GAP) / 3 );
const PRESET_WIDTH = 90;
const PRESET_NAMES = [ "Preset 1", "Preset 2" ] as const;
// One page of the skill picker: three rows of eight.
const PAGE_ROWS = 3;
const PAGE_CELLS = INGAME_MACRO_SEQUENCE_SLOTS * PAGE_ROWS;

// The lists a learned skill can go on, as the picker names them.
export type IngameMacroPickerList = "attack" | "upkeep" | "imbue";
const LIST_WORDS: readonly (readonly [IngameMacroPickerList, string])[] = [
	[ "attack", "Attack skills" ],
	[ "upkeep", "Self buffs" ],
	[ "imbue", "Imbue" ]
];

// The height the tab takes under the window's tab buttons.
export const INGAME_MACRO_SKILLS_HEIGHT = BUTTON_HEIGHT + GAP + 3 * (LABEL + SLOT + GAP) +
	(UPKEEP_ROWS - 1) * (SLOT + SLOT_GAP) + BUTTON_HEIGHT + GAP + PAGE_ROWS * (SLOT + SLOT_GAP) + BUTTON_HEIGHT;

/*
================
IngameMacroSkillOffer

One thing the tab can put on a list: the step it stands for, its name and
the path of its picture ("" none).
================
*/
interface IngameMacroSkillOffer {
	readonly step: IngameMacroStep;
	readonly name: string;
	readonly image: string;
}

/*
================
IngameMacroSkillsView

What the tab shows: the settings, what the three lists may hold (without
imbue offers the imbue box takes the self buffs'), the list the picker is
turned to and its page.
================
*/
export interface IngameMacroSkillsView {
	readonly settings: IngameMacroSettings;
	readonly attack: readonly IngameMacroSkillOffer[];
	readonly upkeep: readonly IngameMacroSkillOffer[];
	readonly imbue?: readonly IngameMacroSkillOffer[];
	readonly list: IngameMacroPickerList;
	readonly page: number;
}

/*
================
IngameMacroSkillsTools

The window's own drawing the tab uses: a line of text across the window
and a framed skill place.
================
*/
export interface IngameMacroSkillsTools {
	readonly line: ( value: string, y: number, color: UiQuad["color"], hAlign?: number ) => void;
	readonly cell: ( x: number, y: number, image: string, shaded: boolean ) => UiRect;
}

/*
================
sameStep
================
*/
function sameStep( a: IngameMacroStep, b: IngameMacroStep ): boolean {
	return a.kind === "attack" ? b.kind === "attack" : b.kind === "skill" && a.id === b.id;
}

/*
================
ingameMacroSkillsClick

What a click on one of the tab's controls asks for: new settings, the
list the picker turns to, and its page. Null for a control of another
part of the window. pages is how many pages the last paint had.
================
*/
export function ingameMacroSkillsClick(
	settings: IngameMacroSettings,
	id: string,
	shown: { readonly list: IngameMacroPickerList; readonly page: number; readonly pages: number; }
): { settings: unknown; list: IngameMacroPickerList; page: number; } | null {
	const { list, page } = shown, rest = ( prefix: string ) => Number( id.slice( prefix.length ) );
	if ( id.startsWith( PRESET_PREFIX ) ) {
		return { settings: ingameMacroPreset( settings, rest( PRESET_PREFIX ) ), list, page: 0 };
	}
	if ( id.startsWith( LIST_PREFIX ) || id.startsWith( PART_PREFIX ) || id.startsWith( PLACE_PREFIX ) ) {
		// "list:<part>", "part:<part>" or "place:<part>:<which place>".
		const word = id.slice( INGAME_MACRO_PREFIX.length ).split( ":" )[1];
		return { settings, list: LIST_WORDS.find( row => row[0] === word )?.[0] ?? list, page: 0 };
	}
	if ( id === PAGE_PREVIOUS_ID ) return { settings, list, page: Math.max( 0, page - 1 ) };
	if ( id === PAGE_NEXT_ID ) return { settings, list, page: Math.min( shown.pages - 1, page + 1 ) };
	if ( id === IMBUE_CLEAR_ID ) return { settings: { ...settings, imbue: 0 }, list: "imbue", page: 0 };
	if ( id.startsWith( SET_IMBUE_PREFIX ) ) {
		return { settings: { ...settings, imbue: rest( SET_IMBUE_PREFIX ) }, list, page };
	}
	if ( id.startsWith( STEP_PREFIX ) ) {
		const index = rest( STEP_PREFIX );
		return {
			settings: { ...settings, sequence: settings.sequence.filter( ( _, at ) => at !== index ) },
			list: "attack",
			page: 0
		};
	}
	if ( id.startsWith( UPKEEP_PREFIX ) ) {
		const index = rest( UPKEEP_PREFIX );
		return {
			settings: { ...settings, upkeep: settings.upkeep.filter( ( _, at ) => at !== index ) },
			list: "upkeep",
			page: 0
		};
	}
	if ( id === ADD_ATTACK_ID || id.startsWith( ADD_SKILL_PREFIX ) ) {
		const step = id === ADD_ATTACK_ID ? { kind: "attack" } : { kind: "skill", id: rest( ADD_SKILL_PREFIX ) };
		// The check drops a malformed step, a step already there and one
		// past the last place, so a click can add nothing wrong.
		return { settings: { ...settings, sequence: [ ...settings.sequence, step ] }, list, page };
	}
	if ( id.startsWith( ADD_UPKEEP_PREFIX ) ) {
		return { settings: { ...settings, upkeep: [ ...settings.upkeep, rest( ADD_UPKEEP_PREFIX ) ] }, list, page };
	}
	return null;
}

/*
================
place

The list and the place a control of the sequence or of the buffs stands
for, filled or empty; null for any other control.
================
*/
function place( id: string ): { list: "attack" | "upkeep"; index: number; } | null {
	for ( const [list, prefix] of [ [ "attack", STEP_PREFIX ], [ "upkeep", UPKEEP_PREFIX ] ] as const ) {
		const empty = PLACE_PREFIX + list + ":" + prefix.slice( INGAME_MACRO_PREFIX.length );
		if ( id.startsWith( prefix ) ) return { list, index: Number( id.slice( prefix.length ) ) };
		if ( id.startsWith( empty ) ) return { list, index: Number( id.slice( empty.length ) ) };
	}
	return null;
}

/*
================
ingameMacroSkillsDrop

The settings after a filled place was dragged onto another place of its
own list: the entry moves there and the others close up. A drop anywhere
else changes nothing (the same object comes back).
================
*/
export function ingameMacroSkillsDrop( settings: IngameMacroSettings, from: string, to: string ): IngameMacroSettings {
	const source = place( from ), target = place( to );
	if ( !source || !target || source.list !== target.list ) return settings;
	if ( source.list === "attack" ) {
		const sequence = ingameMacroMoved( settings.sequence, source.index, target.index );
		return sequence === settings.sequence ? settings : { ...settings, sequence };
	}
	const upkeep = ingameMacroMoved( settings.upkeep, source.index, target.index );
	return upkeep === settings.upkeep ? settings : { ...settings, upkeep };
}

/*
================
ingameMacroSkillOf

The skill a control of the tab stands for, for its tooltip and for the
picture a drag carries; 0 for the Auto Attack and for any other control.
================
*/
export function ingameMacroSkillOf( settings: IngameMacroSettings, id: string ): number {
	if ( id === IMBUE_CLEAR_ID ) return settings.imbue;
	for ( const prefix of [ ADD_SKILL_PREFIX, ADD_UPKEEP_PREFIX, SET_IMBUE_PREFIX ] ) {
		if ( id.startsWith( prefix ) ) return Number( id.slice( prefix.length ) ) || 0;
	}
	if ( id.startsWith( STEP_PREFIX ) ) {
		const step = settings.sequence[Number( id.slice( STEP_PREFIX.length ) )];
		return step?.kind === "skill" ? step.id : 0;
	}
	if ( id.startsWith( UPKEEP_PREFIX ) ) return settings.upkeep[Number( id.slice( UPKEEP_PREFIX.length ) )] ?? 0;
	return 0;
}

/*
================
paintIngameMacroSkills

Draws the tab from (left, top) down. Returns the page it showed and the
number of pages of the skill list, which the window keeps for the next
click.
================
*/
export function paintIngameMacroSkills(
	kit: ClassicMenuKit,
	at: readonly [number, number],
	view: IngameMacroSkillsView,
	tools: IngameMacroSkillsTools
): { page: number; pages: number; } {
	const [left, top] = at, { settings, list } = view;
	let y = top;
	/*
	================
	part

	The heading of one of the tab's three parts at y: its name, lit while
	the skill list shows what fits it, and a note at the right. A click on
	it turns the skill list to it.
	================
	*/
	const part = ( of: IngameMacroPickerList, name: string, note: string, y: number ) => {
		const head: UiRect = [ left - BAND_PAD, y, INNER + 2 * BAND_PAD, LABEL ];
		if ( list === of ) kit.rect( head, ACTIVE_BAND );
		tools.line( name, y, GOLD );
		if ( note ) tools.line( note, y, DIM, 2 );
		kit.controls.push( { id: PART_PREFIX + of, label: name, kind: "button", rect: head } );
	};
	/*
	================
	spot

	One place of a part: a click on a filled one empties it, a click on an
	empty one turns the skill list to its part. A filled place of a list
	with an order can be dragged onto another place of it.
	================
	*/
	const spot = (
		of: IngameMacroPickerList,
		r: UiRect,
		emptyId: string,
		offer: IngameMacroSkillOffer | undefined,
		filled: boolean
	) => {
		if ( !filled ) {
			kit.controls.push( {
				id: PLACE_PREFIX + of + ":" + emptyId.slice( INGAME_MACRO_PREFIX.length ),
				label: "Choose from the list",
				kind: "button",
				rect: r
			} );
			return;
		}
		// The Auto Attack has no skill tooltip: it keeps its name.
		kit.controls.push( {
			id: emptyId,
			label: "Remove " + (offer?.name ?? "Skill no longer learned"),
			kind: "button",
			rect: r,
			...(offer?.step.kind === "attack" ? { helpText: offer.name } : {}),
			...(of === "imbue" ? {} : { draggable: true })
		} );
	};

	// The two presets; the one in use is lit.
	PRESET_NAMES.forEach( ( name, index ) => {
		kit.button(
			PRESET_PREFIX + index,
			name,
			left + index * (PRESET_WIDTH + SLOT_GAP),
			y,
			PRESET_WIDTH,
			false,
			settings.preset === index
		);
	} );
	const about: UiRect = [
		left + 2 * (PRESET_WIDTH + SLOT_GAP),
		y,
		INNER - 2 * (PRESET_WIDTH + SLOT_GAP),
		BUTTON_HEIGHT
	];
	kit.quads.push( ...kit.textQuads( "Each keeps its own skills", about, about, DIM, { hAlign: 2, vAlign: 1 } ) );
	y += BUTTON_HEIGHT + GAP;

	// The imbue, in a box of its own: it is no step of the sequence.
	part( "imbue", "Imbue", "", y );
	y += LABEL;
	const imbue = settings.imbue ?
		(view.imbue ?? view.upkeep).find( offer => offer.step.kind === "skill" && offer.step.id === settings.imbue ) :
		undefined;
	spot( "imbue", tools.cell( left, y, imbue?.image ?? "", false ), IMBUE_CLEAR_ID, imbue, settings.imbue !== 0 );
	const note: UiRect = [ left + SLOT + 10, y, INNER - SLOT - 10, SLOT ];
	kit.quads.push(
		...kit.textQuads( "Pressed before an attack whenever it is not active.", note, note, DIM, { vAlign: 1 } )
	);
	y += SLOT + GAP;

	part( "attack", "Attack sequence", "Click empties a place, drag reorders", y );
	y += LABEL;
	for ( let index = 0; index < INGAME_MACRO_SEQUENCE_SLOTS; index++ ) {
		const step = settings.sequence[index], x = left + index * (SLOT + SLOT_GAP);
		const offer = step && view.attack.find( candidate => sameStep( candidate.step, step ) );
		const r = tools.cell( x, y, offer?.image ?? "", false );
		if ( !step ) kit.quads.push( ...kit.textQuads( String( index + 1 ), r, r, DIM, { hAlign: 1, vAlign: 1 } ) );
		spot( "attack", r, STEP_PREFIX + index, offer, !!step );
	}
	y += SLOT + GAP;

	part( "upkeep", "Self buffs", "Pressed whenever one is not active", y );
	y += LABEL;
	for ( let index = 0; index < INGAME_MACRO_UPKEEP_SLOTS; index++ ) {
		const skill = settings.upkeep[index];
		const offer = skill === undefined ?
			undefined :
			view.upkeep.find( candidate => candidate.step.kind === "skill" && candidate.step.id === skill );
		const r = tools.cell(
			left + (index % INGAME_MACRO_SEQUENCE_SLOTS) * (SLOT + SLOT_GAP),
			y + Math.floor( index / INGAME_MACRO_SEQUENCE_SLOTS ) * (SLOT + SLOT_GAP),
			offer?.image ?? "",
			false
		);
		spot( "upkeep", r, UPKEEP_PREFIX + index, offer, skill !== undefined );
	}
	y += UPKEEP_ROWS * (SLOT + SLOT_GAP) - SLOT_GAP + GAP;

	// The learned skills to fill the three from, paged.
	LIST_WORDS.forEach( ( [value, caption], index ) => {
		kit.button(
			LIST_PREFIX + value,
			caption,
			left + index * (CHOICE_WIDTH + SLOT_GAP),
			y,
			CHOICE_WIDTH,
			false,
			value === list
		);
	} );
	y += BUTTON_HEIGHT + GAP;
	const offered = list === "attack" ? view.attack : list === "imbue" && view.imbue || view.upkeep;
	const pages = Math.max( 1, Math.ceil( offered.length / PAGE_CELLS ) );
	const page = Math.min( view.page, pages - 1 );
	const full = list === "attack" ?
		settings.sequence.length >= INGAME_MACRO_SEQUENCE_SLOTS :
		list === "upkeep" && settings.upkeep.length >= INGAME_MACRO_UPKEEP_SLOTS;
	offered.slice( page * PAGE_CELLS, (page + 1) * PAGE_CELLS ).forEach( ( offer, index ) => {
		const step = offer.step, skill = step.kind === "skill" ? step.id : 0;
		const taken = list === "attack" ?
			settings.sequence.some( other => sameStep( other, step ) ) :
			list === "upkeep" ?
			settings.upkeep.includes( skill ) :
			settings.imbue === skill;
		// A skill already on the list, and every skill while the list is
		// full, is shaded: a click on it adds nothing.
		const r = tools.cell(
			left + (index % INGAME_MACRO_SEQUENCE_SLOTS) * (SLOT + SLOT_GAP),
			y + Math.floor( index / INGAME_MACRO_SEQUENCE_SLOTS ) * (SLOT + SLOT_GAP),
			offer.image,
			taken || full
		);
		const id = step.kind === "attack" ?
			ADD_ATTACK_ID :
			(list === "attack" ? ADD_SKILL_PREFIX : list === "upkeep" ? ADD_UPKEEP_PREFIX : SET_IMBUE_PREFIX) + skill;
		// The Auto Attack has no skill tooltip: it keeps its name.
		kit.controls.push( {
			id,
			label: "Add " + offer.name,
			kind: "button",
			rect: r,
			...(skill ? {} : { helpText: offer.name })
		} );
	} );
	if ( !offered.length ) tools.line( "No learned skill fits this list yet.", y, DIM );
	y += PAGE_ROWS * (SLOT + SLOT_GAP);
	kit.button( PAGE_PREVIOUS_ID, "Previous", left, y, PAGE_BUTTON_WIDTH, page === 0 );
	kit.button( PAGE_NEXT_ID, "Next", left + INNER - PAGE_BUTTON_WIDTH, y, PAGE_BUTTON_WIDTH, page >= pages - 1 );
	const count: UiRect = [ left + PAGE_BUTTON_WIDTH, y, INNER - 2 * PAGE_BUTTON_WIDTH, BUTTON_HEIGHT ];
	kit.quads.push(
		...kit.textQuads( "Page " + (page + 1) + " of " + pages, count, count, DIM, { hAlign: 1, vAlign: 1 } )
	);
	return { page, pages };
}
