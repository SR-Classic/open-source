/*
===========================================================================

titles-layout.ts - where the character window's name bar opens the achievements window, and what a title's row offers

Port-only, not native (server SRO_SR_CLASSIC_ACHIEVEMENTS).
The original game has no titles. This file owns the rules the character
window's name bar and the achievements window (titles-hud.ts) draw with:
the name bar's place, its Titles button, how the name line fits between
that button and the level, the control ids, what a title's row offers and
the groups of the Titles tab. No state and no drawing.

The worn title stands before the character's name in the blue name bar
at the top of the character window, in the title's colour, the pair
centred as one. While the server runs the titles a
small Titles button stands at the bar's left end (the level stands at its
right end), drawn with the common button's art, so a player sees there
is something to click; the button and the whole bar open the achievements
window on its Titles tab. The native window has no control there. The
name line never reaches the button or the level: the pair stays centred
and only the title is cut shorter when both do not fit (titlesNameFit).

The Titles tab sorts the titles into groups in a column at its left, as
the Achievements tab sorts the achievements (one long
list was hard to read): the titles the player owns first, then the Server
First titles, then one group per achievement category, by the category of
the achievement that grants the title, and last the owned titles no
active goal grants any more. No table names a title's group: it follows
the achievement, so a new title row needs nothing more.

===========================================================================
*/
import type { AchievementsWindow, TitleEntry } from "@/engine/contracts/titles";
import type { UiRect } from "@/engine/contracts/ui";
import { achievementCategoryName } from "./achievements-layout";
import { TITLE_NAME_GAP, titledNameRow } from "./overhead-layout";

// Every control of the titles lives under this prefix, so ui.ts routes by it.
export const TITLES_PREFIX = "sr-titles";
export const TITLES_NAME_ID = "sr-titles-name";
export const TITLES_NAME_HELP = "Achievements and titles";
// The blue bar of the pane's sub frame (sframe_wnd_ top, 36 rows with the
// blue band in its upper part) in the character pane's own pixels; the
// name is drawn in it at y 7, 12 tall (ui.ts, node 1).
const NAME_BAR_LEFT = 10;
const NAME_BAR_TOP = 3;
const NAME_BAR_WIDTH = 344;
const NAME_BAR_HEIGHT = 20;
// The name's own line inside the bar.
const NAME_TOP = 7;
const NAME_HEIGHT = 12;
// The bar lights up a little under the pointer.
export const TITLES_NAME_HOVER = [ 1, 1, 1, 0.08 ] as const;
// The Titles button at the bar's left end, a little lower than the common
// 24-pixel button so it fits the bar, with the common button's caption
// colour (frame.ts button: 254, 251, 216 of 255).
export const TITLES_BUTTON_ID = "sr-titles-button";
export const TITLES_BUTTON_LABEL = "Titles";
export const TITLES_BUTTON_TEXT_COLOR = [ 0.9961, 0.9843, 0.8471, 1 ] as const;
const BUTTON_LEFT = 13;
const BUTTON_TOP = 4;
const BUTTON_WIDTH = 48;
const BUTTON_HEIGHT = 18;
// The level is written right-aligned up to x 9 + 346 (GDR_PI_TEXT_LEVEL).
const LEVEL_RIGHT = 355;
// The space kept between the name line and the button or the level, and
// the least of a title worth writing when it has to be cut.
const NAME_CLEARANCE = 6;
const LEAST_TITLE = 18;
// The Titles tab's own groups, in lower case so no table category (upper
// case codenames) can take their place.
export const TITLE_GROUP_OWNED = "owned";
export const TITLE_GROUP_FIRST = "first";
export const TITLE_GROUP_OTHER = "other";
const TITLE_GROUP_NAMES = {
	owned: "Owned",
	first: "Server First",
	other: "Other"
} as const;

/*
================
titlesNameBarRect

The clickable name bar for a character pane whose corner is at ox, oy.
================
*/
export function titlesNameBarRect( ox: number, oy: number ): UiRect {
	return [ ox + NAME_BAR_LEFT, oy + NAME_BAR_TOP, NAME_BAR_WIDTH, NAME_BAR_HEIGHT ];
}

/*
================
titlesNameRect

The line the name (and the title before it) is written on.
================
*/
export function titlesNameRect( ox: number, oy: number ): UiRect {
	return [ ox + NAME_BAR_LEFT, oy + NAME_TOP, NAME_BAR_WIDTH, NAME_HEIGHT ];
}

/*
================
titlesButtonRect

The Titles button for a character pane whose corner is at ox, oy.
================
*/
export function titlesButtonRect( ox: number, oy: number ): UiRect {
	return [ ox + BUTTON_LEFT, oy + BUTTON_TOP, BUTTON_WIDTH, BUTTON_HEIGHT ];
}

/*
================
titlesNameFit

The name line between the Titles button and the level (levelWidth wide,
right-aligned), centred on the bar: where the title and the name start,
and how wide the title is written (0: left out). When the pair would
reach the button or the level, the title is cut shorter, and left out
when too little of it would stay; the name itself is never cut.
================
*/
export function titlesNameFit(
	ox: number,
	titleWidth: number,
	nameWidth: number,
	levelWidth: number
): { titleLeft: number; titleWidth: number; nameLeft: number; } {
	const centre = ox + NAME_BAR_LEFT + (NAME_BAR_WIDTH >> 1);
	const free = Math.min(
		centre - (ox + BUTTON_LEFT + BUTTON_WIDTH + NAME_CLEARANCE),
		ox + LEVEL_RIGHT - levelWidth - NAME_CLEARANCE - centre
	);
	const room = Math.max( 0, 2 * free );
	let title = titleWidth;
	if ( title > 0 && title + TITLE_NAME_GAP + nameWidth > room ) {
		title = room - TITLE_NAME_GAP - nameWidth;
		if ( title < LEAST_TITLE ) title = 0;
	}
	const row = titledNameRow( title, nameWidth );
	return { titleLeft: centre + row.left, titleWidth: title, nameLeft: centre + row.nameLeft };
}

/*
================
titleAction

What a title's row offers: an owned title is worn or taken off, a locked
one only shows where it comes from when chosen.
================
*/
export function titleAction( title: TitleEntry, worn: number ): "wear" | "remove" | "locked" {
	if ( !title.owned ) return "locked";
	return title.id === worn ? "remove" : "wear";
}

/*
================
titleGroup

The group a title is listed under (other than Owned): Server First when a
Server First gives it, else the category of the achievement that grants
it, else Other.
================
*/
export function titleGroup( page: AchievementsWindow, title: TitleEntry ): string {
	if ( page.firsts.some( first => first.title === title.id ) ) return TITLE_GROUP_FIRST;
	const group = title.from?.group;
	const achievement = group ? page.achievements.find( row => row.group === group ) : undefined;
	return achievement ? achievement.category : TITLE_GROUP_OTHER;
}

/*
================
titlesOfGroup

The titles of one group in the table's order; Owned holds every title the
player owns, whatever its group.
================
*/
export function titlesOfGroup( page: AchievementsWindow, code: string ): TitleEntry[] {
	if ( code === TITLE_GROUP_OWNED ) return page.titles.filter( title => title.owned );
	return page.titles.filter( title => titleGroup( page, title ) === code );
}

/*
================
TitleGroup

One row of the Titles tab's column: the group's code and name, the titles
of it the player owns and all of them.
================
*/
export interface TitleGroup {
	readonly code: string;
	readonly name: string;
	readonly owned: number;
	readonly total: number;
}

/*
================
titleGroups

The Titles tab's column: Owned (the owned titles and all titles) always,
then Server First, the achievement categories in the table's order and
Other, each only while it holds a title.
================
*/
export function titleGroups( page: AchievementsWindow ): TitleGroup[] {
	const owned = page.titles.filter( title => title.owned ).length;
	const rows: TitleGroup[] = [
		{ code: TITLE_GROUP_OWNED, name: TITLE_GROUP_NAMES.owned, owned, total: page.titles.length }
	];
	const codes = [ TITLE_GROUP_FIRST, ...page.categories, TITLE_GROUP_OTHER ];
	const groups = page.titles.map( title => titleGroup( page, title ) );
	for ( const code of codes ) {
		const titles = page.titles.filter( ( _title, index ) => groups[index] === code );
		if ( !titles.length ) continue;
		const own = (TITLE_GROUP_NAMES as Readonly<Record<string, string>>)[code];
		rows.push( {
			code,
			name: own ?? achievementCategoryName( code ),
			owned: titles.filter( title => title.owned ).length,
			total: titles.length
		} );
	}
	return rows;
}
