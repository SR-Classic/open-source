/*
===========================================================================

auraking-hud.ts - AuraKing's settings, its window and the rows it draws

Port-only, not native (server SRO_SR_CLASSIC_AURAKING): the original game
shows another player's buffs only in the target window. AuraKing draws the
ones the player chose over the names of the players around him, and this
owner keeps what he chose.

The settings are kept in the browser, per server and character, written on
every change; nothing of them is stored on the server, and the server is
never asked anything.

The rows are worked out here and held: again only when the effects the
worker publishes, the target, the settings or the catalogue changed, and
once a second (a player turning hostile, a number counting down). A frame
in between costs four comparisons.

The window lists "Status effects" and every mastery at its left, and at
its right what the chosen one holds: the released bad statuses (stun,
dull, division ...), or that mastery's released skills, each with a tick.
A mastery without a released skill is listed too and says so. Over them:
whose icons show, on every player or on the target alone, and the icon's
size.

===========================================================================
*/
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import type { AttachedEffect } from "@/engine/foundation/gameplay/attached-effects";
import {
	AURAKING_KIND_DEBUFF,
	AURAKING_SIZE_MAX,
	AURAKING_SIZE_MIN,
	type AuraKingIcon,
	auraKingRows,
	type AuraKingSettings,
	auraKingSettings,
	type AuraKingSkills,
	auraKingTimeText,
	defaultAuraKingSettings
} from "@/engine/foundation/gameplay/auraking";
import type { SkillMetadata } from "@/engine/foundation/gameplay/skill-catalog";
import { AURAKING_OPEN_ID, AURAKING_PREFIX } from "@/engine/foundation/ui/auraking-layout";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_IMAGE_ROOT as IMAGE_ROOT,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";

const STORAGE_PREFIX = "sr-classic:auraking:1:";
const CLOSE_ID = "auraking:window-close" as const;
const SIDE_PREFIX = AURAKING_PREFIX + "side:";
const SCOPE_PREFIX = AURAKING_PREFIX + "scope:";
const MASTERY_PREFIX = AURAKING_PREFIX + "mastery:";
const SKILL_PREFIX = AURAKING_PREFIX + "skill:";
const STATUS_PREFIX = AURAKING_PREFIX + "status:";
// The book of the bad statuses, among the masteries' ids (all above 0).
const STATUS_BOOK = -1;
const STATUS_BOOK_NAME = "Status effects";
export const AURAKING_SIZE_ID = AURAKING_PREFIX + "size";
// How often the rows are worked out again with nothing changed.
const STEP_MS = 1000;

// The window's measures.
const INSET = 18;
const HEAD = 44;
const FOOT = 18;
const GAP = 10;
const ROW = 28;
const LABEL_WIDTH = 96;
const CHOICE_WIDTH = 124;
const CHOICE_GAP = 6;
const MASTERY_WIDTH = 150;
const SKILL_WIDTH = 214;
const SKILL_COLUMNS = 2;
const SKILL_ICON = 22;
const TICK = 16;
const SLIDER_WIDTH = 200;
const THUMB = 16;
const INNER = MASTERY_WIDTH + GAP + SKILL_COLUMNS * SKILL_WIDTH;
const WIDTH = INNER + 2 * INSET;
const HOVER_BAND = [ 1, 1, 1, 0.06 ] as const;
const GROOVE = [ 0.45, 0.45, 0.45, 1 ] as const;
const DEBUFF_NAME = [ 1, 0.62, 0.55, 1 ] as const;

const SIDES = [ [ "everyone", "Everyone" ], [ "enemies", "Enemies" ], [ "friends", "Friends" ] ] as const;
const SCOPES = [ [ "all", "Every player" ], [ "target", "Only my target" ] ] as const;

/*
================
AuraKingOffer

What the window lists, handed in by the interface: the masteries in the
skill window's order, the name and picture of every released skill by its
group, and the released bad statuses with theirs.
================
*/
export interface AuraKingOffer {
	readonly masteries: readonly { readonly id: number; readonly name: string; }[];
	readonly skills: ReadonlyMap<number, { readonly name: string; readonly image: string; }>;
	readonly statuses: readonly { readonly bit: number; readonly name: string; readonly image: string; }[];
}

/*
================
AuraKingStep

What the rows are worked out from, on the worker's clock. vitals is only
compared: a new list means some character's status word may have changed.
================
*/
export interface AuraKingStep {
	readonly on: boolean;
	readonly released: AuraKingSkills | undefined;
	readonly statuses: readonly number[] | undefined;
	readonly vitals: unknown;
	readonly effects: readonly AttachedEffect[] | undefined;
	readonly index: ReadonlyMap<number, SkillMetadata> | undefined;
	readonly target: number;
	readonly now: number;
}

/*
================
releasedByMastery

One row of the catalogue for every released skill (its lowest level, for
the name and the picture), under the mastery it belongs to.
================
*/
function releasedByMastery(
	index: ReadonlyMap<number, SkillMetadata>,
	released: AuraKingSkills
): ReadonlyMap<number, readonly SkillMetadata[]> {
	const lowest = new Map<number, SkillMetadata>();
	for ( const skill of index.values() ) {
		if ( !released.has( skill.group ) ) continue;
		const held = lowest.get( skill.group );
		if ( !held || skill.level < held.level ) lowest.set( skill.group, skill );
	}
	const books = new Map<number, SkillMetadata[]>();
	for ( const skill of [ ...lowest.values() ].sort( ( a, b ) => a.id - b.id ) ) {
		const mastery = skill.masteries[0]?.ID ?? 0;
		const book = books.get( mastery );
		if ( book ) book.push( skill );
		else books.set( mastery, [ skill ] );
	}
	return books;
}

/*
================
createAuraKingHud
================
*/
export function createAuraKingHud( storage: Pick<Storage, "getItem" | "setItem"> | null ) {
	let open = false;
	// scope: the server and character the settings belong to ("" outside a world).
	let scope = "", settings: AuraKingSettings = defaultAuraKingSettings();
	// mastery: the book the window shows (0: the first one listed).
	let mastery = 0;
	// What the held rows were worked out from, and when.
	let rows: ReadonlyMap<number, readonly AuraKingIcon[]> = new Map(), signature = "";
	let seenEffects: unknown, seenIndex: unknown, seenSettings: unknown, seenVitals: unknown;
	let seenTarget = 0, steppedAt = -Infinity;
	// Nothing chosen: there is nothing to work out.
	const idle = () => !settings.groups.length && !settings.statuses.length;
	// The released skills by mastery, for one catalogue and one table.
	let books: ReadonlyMap<number, readonly SkillMetadata[]> = new Map(), booksIndex: unknown, booksReleased: unknown;

	/*
	================
	keep

	Checked settings become the window's and are written to the browser.
	================
	*/
	function keep( raw: unknown ) {
		const next = auraKingSettings( raw );
		if ( JSON.stringify( next ) === JSON.stringify( settings ) ) return;
		settings = next;
		try {
			if ( scope ) storage?.setItem( STORAGE_PREFIX + scope, JSON.stringify( next ) );
		} catch { /* Browser storage can be unavailable; this session still works. */ }
	}

	return {
		/*
		================
		sync

		Follows the character: another scope reads that character's settings.
		================
		*/
		sync( nextScope: string ) {
			if ( scope === nextScope ) return;
			scope = nextScope;
			settings = defaultAuraKingSettings();
			try {
				const raw = scope ? storage?.getItem( STORAGE_PREFIX + scope ) : null;
				if ( raw ) settings = auraKingSettings( JSON.parse( raw ) );
			} catch {
				settings = defaultAuraKingSettings();
			}
		},
		/*
		================
		reconcile

		Without AuraKing on this shard the window closes. True when it did.
		================
		*/
		reconcile( offered: boolean ): boolean {
			if ( offered || !open ) return false;
			open = false;
			return true;
		},
		/*
		================
		escape

		Escape closes the window. True when it did.
		================
		*/
		escape(): boolean {
			if ( !open ) return false;
			open = false;
			return true;
		},
		settings: () => settings,
		isOpen: () => open,
		shown: () => ({ mastery }),
		rows: () => rows,
		/*
		================
		released

		The released skills by mastery, for the window: one row of the
		catalogue each. Held for one catalogue and one table.
		================
		*/
		released( index: ReadonlyMap<number, SkillMetadata>, released: AuraKingSkills ) {
			if ( index !== booksIndex || released !== booksReleased ) {
				books = releasedByMastery( index, released );
				booksIndex = index;
				booksReleased = released;
			}
			return books;
		},
		/*
		================
		due

		Whether the rows have to be worked out again: something they are
		made of changed, or a second has passed. A frame with nothing to do
		stops here, before the players are listed.
		================
		*/
		due( input: AuraKingStep ): boolean {
			if ( !input.on || !input.released || !input.effects || !input.index || idle() ) {
				return rows.size > 0;
			}
			return input.effects !== seenEffects || input.index !== seenIndex || settings !== seenSettings ||
				input.target !== seenTarget || settings.statuses.length > 0 && input.vitals !== seenVitals ||
				input.now - steppedAt >= STEP_MS || input.now < steppedAt;
		},
		/*
		================
		step

		Works the rows out again. players are the other players the
		interface holds, each with whether he is an enemy and his status
		word. True when what
		the boards show is different now: the icons, or a number.
		================
		*/
		step(
			input: AuraKingStep,
			players: readonly { readonly gid: number; readonly enemy: boolean; readonly abnormal?: number; }[]
		): boolean {
			if ( !input.on || !input.released || !input.effects || !input.index || idle() ) {
				seenEffects = undefined;
				if ( !rows.size ) return false;
				rows = new Map();
				signature = "";
				return true;
			}
			seenEffects = input.effects;
			seenIndex = input.index;
			seenSettings = settings;
			seenTarget = input.target;
			seenVitals = input.vitals;
			steppedAt = input.now;
			const next = auraKingRows( {
				effects: input.effects,
				players,
				target: input.target,
				settings,
				released: input.released,
				statuses: input.statuses,
				index: input.index
			} );
			let text = String( settings.size );
			for ( const [gid, icons] of next ) {
				text += "|" + gid;
				for ( const icon of icons ) {
					text += ":" + icon.skill + "/" + (icon.status ?? "") + "," + auraKingTimeText( icon, input.now );
				}
			}
			if ( text === signature ) return false;
			signature = text;
			rows = next;
			return true;
		},
		/*
		================
		resize

		The slider's value becomes the icon's size.
		================
		*/
		resize( value: number ) {
			if ( Number.isFinite( value ) ) keep( { ...settings, size: value } );
		},
		/*
		================
		activate

		A click on one of the window's controls or on the button that opens
		it. False for any other id.
		================
		*/
		activate( id: string ): boolean {
			if ( !id.startsWith( AURAKING_PREFIX ) ) return false;
			if ( id === AURAKING_OPEN_ID ) open = !open;
			else if ( id === CLOSE_ID ) open = false;
			else if ( id.startsWith( SIDE_PREFIX ) ) keep( { ...settings, side: id.slice( SIDE_PREFIX.length ) } );
			else if ( id.startsWith( SCOPE_PREFIX ) ) keep( { ...settings, scope: id.slice( SCOPE_PREFIX.length ) } );
			else if ( id.startsWith( MASTERY_PREFIX ) ) mastery = Number( id.slice( MASTERY_PREFIX.length ) ) || 0;
			else if ( id.startsWith( SKILL_PREFIX ) ) {
				const group = Number( id.slice( SKILL_PREFIX.length ) );
				keep( {
					...settings,
					groups: settings.groups.includes( group ) ?
						settings.groups.filter( held => held !== group ) :
						[ ...settings.groups, group ]
				} );
			} else if ( id.startsWith( STATUS_PREFIX ) ) {
				const bit = Number( id.slice( STATUS_PREFIX.length ) );
				keep( {
					...settings,
					statuses: settings.statuses.includes( bit ) ?
						settings.statuses.filter( held => held !== bit ) :
						[ ...settings.statuses, bit ]
				} );
			} else return false;
			return true;
		},
		/*
		================
		paint

		The window. hover is the control under the pointer.
		================
		*/
		paint( kit: ClassicMenuKit, offer: AuraKingOffer, released: AuraKingSkills, hover: string ) {
			// Every mastery is listed, also one without a released skill; the
			// bad statuses have a book of their own in front of them.
			const listed = [
				...(offer.statuses.length ? [ { id: STATUS_BOOK, name: STATUS_BOOK_NAME } ] : []),
				...offer.masteries
			];
			const shownMastery = listed.some( row => row.id === mastery ) ? mastery : listed[0]?.id ?? 0;
			const skills = books.get( shownMastery ) ?? [];
			const longest = Math.max(
				listed.length,
				Math.ceil( offer.statuses.length / SKILL_COLUMNS ),
				...listed.map( row => Math.ceil( (books.get( row.id )?.length ?? 0) / SKILL_COLUMNS ) )
			);
			const body = Math.max( 1, longest ) * ROW;
			const height = HEAD + 3 * ROW + GAP + body + FOOT;
			const mark = kit.beginWindow();
			const [px, py] = kit.windowOrigin( "AuraKing", [
				Math.max( 0, Math.round( (kit.w - WIDTH) / 2 ) ),
				Math.max( 0, Math.round( (kit.h - height) / 2 ) ),
				WIDTH,
				height
			] );
			kit.windowBox( "AuraKing", px, py, WIDTH, height );
			kit.closeButton( px + WIDTH - 26, py + 10, CLOSE_ID );
			const left = px + INSET;
			const label = ( value: string, y: number ) => {
				const r: UiRect = [ left, y, LABEL_WIDTH, ROW ];
				kit.quads.push( ...kit.textQuads( value, r, r, DIM, { vAlign: 1 } ) );
			};
			const choices = (
				prefix: string,
				options: readonly (readonly [string, string])[],
				chosen: string,
				y: number
			) => {
				for ( const [at, [value, name]] of options.entries() ) {
					kit.button(
						prefix + value,
						name,
						left + LABEL_WIDTH + at * (CHOICE_WIDTH + CHOICE_GAP),
						y + 1,
						CHOICE_WIDTH,
						false,
						chosen === value
					);
				}
			};
			let y = py + HEAD;
			label( "Show on", y );
			choices( SIDE_PREFIX, SIDES, settings.side, y );
			y += ROW;
			label( "Players", y );
			choices( SCOPE_PREFIX, SCOPES, settings.scope, y );
			y += ROW;
			// The size: the option slider's thumb over a drawn groove, as the
			// Experimental window's UI size; the range control owns the drag.
			label( "Icon size", y );
			const groove = left + LABEL_WIDTH, thumbTop = y + (ROW - THUMB) / 2;
			kit.rect( [ groove, y + ROW / 2 - 1, SLIDER_WIDTH, 2 ], GROOVE );
			kit.image(
				[
					groove + Math.trunc(
						(settings.size - AURAKING_SIZE_MIN) * (SLIDER_WIDTH - THUMB) /
							(AURAKING_SIZE_MAX - AURAKING_SIZE_MIN)
					),
					thumbTop,
					THUMB,
					THUMB
				],
				IMAGE_ROOT + "interface/ifcommon/com_scroll_button.png"
			);
			const sizeText: UiRect = [ groove + SLIDER_WIDTH + CHOICE_GAP, y, 60, ROW ];
			kit.quads.push( ...kit.textQuads( settings.size + " px", sizeText, sizeText, kit.white, { vAlign: 1 } ) );
			kit.controls.push( {
				id: AURAKING_SIZE_ID,
				label: "Icon size",
				kind: "range",
				rect: [ groove, thumbTop, SLIDER_WIDTH, THUMB ],
				min: AURAKING_SIZE_MIN,
				max: AURAKING_SIZE_MAX,
				value: String( settings.size ),
				valueText: settings.size + " px",
				helpText: settings.size + " px"
			} );
			y += ROW + GAP;
			kit.rect( [ left, y - GAP / 2, INNER, 1 ], EDGE );
			if ( !listed.length ) {
				const r: UiRect = [ left, y, INNER, ROW ];
				kit.quads.push(
					...kit.textQuads( "This server has released no skills for AuraKing.", r, r, DIM, { vAlign: 1 } )
				);
			} else if ( shownMastery !== STATUS_BOOK && !skills.length ) {
				const r: UiRect = [ left + MASTERY_WIDTH + GAP, y, SKILL_COLUMNS * SKILL_WIDTH, ROW ];
				kit.quads.push(
					...kit.textQuads( "No skills of this mastery are released for AuraKing yet.", r, r, DIM, {
						vAlign: 1
					} )
				);
			}
			// The books at the left: how many of each are chosen, in its name.
			for ( const [at, row] of listed.entries() ) {
				const chosen = row.id === STATUS_BOOK ?
					offer.statuses.filter( status => settings.statuses.includes( status.bit ) ).length :
					(books.get( row.id ) ?? []).filter( skill => settings.groups.includes( skill.group ) ).length;
				kit.button(
					MASTERY_PREFIX + row.id,
					chosen ? row.name + " (" + chosen + ")" : row.name,
					left,
					y + at * ROW + 1,
					MASTERY_WIDTH,
					false,
					row.id === shownMastery
				);
			}
			// The chosen book's lines: a tick, the picture, the name.
			const lines = shownMastery === STATUS_BOOK ?
				offer.statuses.map( status => ({
					id: STATUS_PREFIX + status.bit,
					on: settings.statuses.includes( status.bit ),
					debuff: true,
					name: status.name,
					image: status.image
				}) ) :
				skills.map( skill => ({
					id: SKILL_PREFIX + skill.group,
					on: settings.groups.includes( skill.group ),
					debuff: released.get( skill.group ) === AURAKING_KIND_DEBUFF,
					name: offer.skills.get( skill.group )?.name ?? skill.name,
					image: offer.skills.get( skill.group )?.image ?? ""
				}) );
			const rowsPerColumn = Math.max( 1, Math.ceil( lines.length / SKILL_COLUMNS ) );
			for ( const [at, entry] of lines.entries() ) {
				const r: UiRect = [
					left + MASTERY_WIDTH + GAP + Math.floor( at / rowsPerColumn ) * SKILL_WIDTH,
					y + at % rowsPerColumn * ROW,
					SKILL_WIDTH,
					ROW
				];
				if ( hover === entry.id ) kit.rect( r, HOVER_BAND );
				kit.image(
					[ r[0] + 4, r[1] + (ROW - TICK) / 2, TICK, TICK ],
					IMAGE_ROOT + "interface/ifcommon/com_checkbutton_" + (entry.on ? "on" : "off") + ".png"
				);
				if ( entry.image ) {
					kit.image( [ r[0] + 26, r[1] + (ROW - SKILL_ICON) / 2, SKILL_ICON, SKILL_ICON ], entry.image );
				}
				const words: UiRect = [ r[0] + 54, r[1], SKILL_WIDTH - 58, ROW ];
				const color: UiQuad["color"] = entry.on ? GOLD : entry.debuff ? DEBUFF_NAME : kit.white;
				kit.quads.push(
					...kit.textQuads( entry.name, words, words, color, { vAlign: 1, overflow: "clip" } )
				);
				kit.controls.push( { id: entry.id, label: entry.name, kind: "button", rect: r, selected: entry.on } );
			}
			kit.endWindow( mark, "AuraKing" );
		}
	};
}
