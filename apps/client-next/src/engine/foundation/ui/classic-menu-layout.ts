/*
===========================================================================

classic-menu-layout.ts - the pure layout rules of the shard's own menu

Port-only, not native (classic-menu-hud.ts draws with them). What a
picture's published path is, how a text page wraps into rows, how a row
of tabs fits its window, how a match's time left is written and in which
order a team's players are listed, and the colours its windows share. No
state and no drawing: the HUD owns both.

===========================================================================
*/
import type { ClassicMenuLine, ClassicMenuMatch, ClassicMenuMatchRow } from "@/engine/contracts/classic-menu";
import type { UiControl, UiQuad, UiRect } from "@/engine/contracts/ui";
import type { GlyphStyle } from "@/engine/foundation/rendering/ui-glyphs";
import { textLines } from "@/engine/foundation/ui/text-lines";

// Where the published interface art lives, and the form it is published
// in: the table names the game's own file (.ddj), the build ships a .png.
export const CLASSIC_MENU_IMAGE_ROOT = "/assets/images/Media_extracted/";

// The controls of a team match's plate and statistics: the HUD routes
// their clicks, classic-menu-match.ts presents them.
export const CLASSIC_MENU_MATCH_STATS_ID = "classic-menu-match-stats";
export const CLASSIC_MENU_MATCH_CLOSE_ID = "classic-menu-match-close";

// The colours every window of the menu draws with.
export const CLASSIC_MENU_GOLD = [ 1, 0.84, 0.5, 1 ] as const;
export const CLASSIC_MENU_DIM = [ 0.82, 0.77, 0.66, 1 ] as const;
// The tones a cell or a status may carry (contracts/classic-menu.ts).
export const CLASSIC_MENU_TONES = {
	good: [ 0.47, 0.9, 0.47, 1 ],
	bad: [ 0.95, 0.42, 0.38, 1 ],
	warn: [ 1, 0.65, 0.2, 1 ],
	self: [ 1, 0.84, 0.5, 1 ]
} as const;
export const CLASSIC_MENU_RULE = [ 0.46, 0.4, 0.28, 0.8 ] as const;
// A plain box: its edge and its fill.
export const CLASSIC_MENU_EDGE = [ 0.38, 0.34, 0.25, 1 ] as const;
export const CLASSIC_MENU_FILL = [ 0.05, 0.055, 0.05, 0.9 ] as const;

// The tabs of a window with several views: the gap between two, the
// widest a tab is drawn, and the room a label keeps at each side inside
// its button.
export const CLASSIC_MENU_TAB_GAP = 4;
const TAB_MAX_WIDTH = 96;
const TAB_LABEL_MARGIN = 2;

/*
================
ClassicMenuTabs

A window's tabs as they are placed: every tab equally wide (each), so
many to a row (perRow), and the rows they take.
================
*/
export interface ClassicMenuTabs {
	readonly each: number;
	readonly perRow: number;
	readonly rows: number;
}

// A game mode's plate: beside the target's window, which owns the top
// centre and ends this far right of the middle, and before the minimap and
// its buttons, which own this much of the right edge.
const PLATE_TOP = 4;
const PLATE_TARGET_HALF = 130;
const PLATE_MINIMAP_ROOM = 230;
// Under the target's window, on a screen too narrow for the place beside it.
const PLATE_LOW_TOP = 64;

/*
================
ClassicMenuPlate

Where a game mode's plate stands and how wide it is; room is the width
what hangs under the plate may take.
================
*/
export interface ClassicMenuPlate {
	readonly left: number;
	readonly top: number;
	readonly width: number;
	readonly room: number;
}

/*
================
classicMenuPlate

The plate of every game mode (Tower of Death, the Battleground's matches)
stands at one place on every screen: right of the target's window (it used to
jump left on a narrower screen, over the player's
own health). It is as wide as it likes to be where there is room before
the minimap, and narrower down to its least width where there is not; a
screen too narrow even for that has it under the target's window.
================
*/
export function classicMenuPlate( w: number, wide: number, least: number ): ClassicMenuPlate {
	const left = Math.floor( w / 2 ) + PLATE_TARGET_HALF, room = w - PLATE_MINIMAP_ROOM - left;
	if ( room >= least ) return { left, top: PLATE_TOP, width: Math.min( wide, room ), room };
	const width = Math.min( wide, w );
	return { left: Math.floor( (w - width) / 2 ), top: PLATE_LOW_TOP, width, room: width };
}

/*
================
classicMenuIconPath

The published image of a picture the table names: the same path under
the interface art, as the .png the build ships.
================
*/
export function classicMenuIconPath( icon: string ): string {
	return CLASSIC_MENU_IMAGE_ROOT + icon.replace( /\.[a-z0-9]+$/, ".png" );
}

/*
================
classicMenuPageRows

A page's lines as the rows the window paints: every paragraph wrapped to
the text width, an empty paragraph as one blank row.
================
*/
export function classicMenuPageRows(
	lines: readonly ClassicMenuLine[],
	width: number,
	measure: ( value: string ) => number
): ClassicMenuLine[] {
	const rows: ClassicMenuLine[] = [];
	for ( const line of lines ) {
		if ( !line.text ) {
			rows.push( { style: "text", text: "" } );
			continue;
		}
		for ( const text of textLines( line.text, width, measure ) ) rows.push( { style: line.style, text } );
	}
	return rows;
}

/*
================
classicMenuTabs

The tabs of a window width wide, every label written whole (nothing cut short).
They share one row, each at most
TAB_MAX_WIDTH, while the widest label fits every tab; otherwise they
wrap onto as few rows as hold them, spread evenly over the rows. The
ranking's ten boards (the Achievements board joined the Tower's and the
PvP rank's) take two rows; nine short ones keep the one row they had.
================
*/
export function classicMenuTabs(
	titles: readonly string[],
	width: number,
	measure: ( value: string ) => number
): ClassicMenuTabs {
	const count = Math.max( 1, titles.length );
	const widest = titles.reduce( ( most, title ) => Math.max( most, measure( title ) ), 0 );
	const least = Math.min( width, widest + 2 * TAB_LABEL_MARGIN );
	const fit = Math.max( 1, Math.floor( (width + CLASSIC_MENU_TAB_GAP) / (least + CLASSIC_MENU_TAB_GAP) ) );
	const rows = Math.ceil( count / Math.min( count, fit ) );
	const perRow = Math.ceil( count / rows );
	const share = Math.floor( (width - (perRow - 1) * CLASSIC_MENU_TAB_GAP) / perRow );
	return { each: Math.max( least, Math.min( TAB_MAX_WIDTH, share ) ), perRow, rows };
}

/*
================
classicMenuClock

The time left of a match as the plate writes it: minutes and seconds.
================
*/
export function classicMenuClock( remainingMs: number ): string {
	const seconds = Math.max( 0, Math.ceil( remainingMs / 1000 ) );
	return String( Math.floor( seconds / 60 ) ).padStart( 2, "0" ) + ":" + String( seconds % 60 ).padStart( 2, "0" );
}

/*
================
classicMenuTeamRows

One team's rows as the statistics list them: most kills first, then
fewest deaths, then the name.
================
*/
export function classicMenuTeamRows( rows: readonly ClassicMenuMatchRow[], team: number ): ClassicMenuMatchRow[] {
	return rows.filter( row => row.team === team ).sort( ( a, b ) =>
		b.kills - a.kills || a.deaths - b.deaths || a.name.localeCompare( b.name )
	);
}

/*
================
ClassicMenuKit

The frame's arrays and the building blocks of ui.ts for one paint. The
UI keeps ownership of the font, the resources and the window chrome.
================
*/
export interface ClassicMenuKit {
	w: number;
	h: number;
	// The worker's clock (the snapshot's simulationTimeMs): a match's time
	// left is counted on it.
	now: number;
	// The picture of a mastery by its id, or "" when the data has none.
	masteryIcon: ( id: number ) => string;
	full: UiRect;
	white: UiQuad["color"];
	lineHeight: number;
	quads: UiQuad[];
	controls: UiControl[];
	blocks: UiRect[];
	measure: ( value: string ) => number;
	textQuads: ( value: string, rect: UiRect, clip: UiRect, color: UiQuad["color"], style?: GlyphStyle ) => UiQuad[];
	rect: ( rect: UiRect, color: UiQuad["color"] ) => void;
	image: ( rect: UiRect, path: string ) => void;
	// One cell (uv) of a picture, tinted by color; additive adds it to
	// what is behind, as the alchemy window's opaque light sheets are shown.
	sprite: ( rect: UiRect, path: string, uv: UiRect, color: UiQuad["color"], additive: boolean ) => void;
	// A picture the window will draw soon, kept loaded while it is open.
	demand: ( path: string ) => void;
	hasImage: ( path: string ) => boolean;
	windowOrigin: ( name: string, initial: UiRect ) => UiRect;
	beginWindow: () => readonly [number, number, number, number];
	endWindow: ( mark: readonly [number, number, number, number], owner: string ) => void;
	windowBox: ( title: string, x: number, y: number, width: number, height: number ) => void;
	closeButton: ( x: number, y: number, id: `${string}-close` ) => void;
	button: (
		id: string,
		value: string,
		x: number,
		y: number,
		width: number,
		disabled: boolean,
		selected?: boolean
	) => void;
	// The game's own combo box (CIFComboBox's frame and arrow): the box
	// alone; its owner draws the open list.
	comboBox: ( rect: UiRect, id: string, label: string, value: string ) => void;
	// A box to type into, with the caret while it has the keyboard; what
	// is typed reaches its owner as an edit of this id.
	editBox: ( rect: UiRect, id: string, label: string, value: string, maxLength: number ) => void;
}

/*
================
classicMenuFlagPlace

Where the flag of a Capture the Flag is now, for the minimap: the carrier
when he is among the entities the player sees, else the lying flag's
circle; null when the match has no flag or it cannot be placed.
================
*/
export function classicMenuFlagPlace(
	match: ClassicMenuMatch | null | undefined,
	entities: readonly { readonly gid: number; readonly regionId: number; readonly x: number; readonly z: number; }[]
): { readonly regionId: number; readonly x: number; readonly z: number; } | null {
	if ( !match || match.result ) return null;
	if ( match.carrier ) {
		const gid = match.carrier.gid;
		return entities.find( entity => entity.gid === gid ) ?? null;
	}
	return match.points.find( point => point.flag ) ?? null;
}
