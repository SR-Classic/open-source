/*
===========================================================================

main-popup.ts - the main popup's frame and its shared presentation

The main popup is the one window the Inventory, Character, Skills, Actions,
Party, Quests and Academy pages share (CIFMainPopup). This file owns where
the window stands and which pane, caption and backing a page shows. The
pages draw their own contents.

===========================================================================
*/
import type { AuthoredControl, AuthoredLayout } from "./authored-layout";
import { authoredRect } from "./authored-layout";
import type { UiRect } from "@/engine/contracts/ui";

export type MainPopupPage = "Inventory" | "Character" | "Skills" | "Actions" | "Party" | "Quests" | "Academy";

// The window's size, and how far its native home stands from the view's
// right and bottom edges.
const POPUP_WIDTH = 388;
const POPUP_HEIGHT = 408;
const POPUP_HOME_FROM_BOTTOM = 478;
// The left edge the window never crosses.
const POPUP_MIN_LEFT = 42;
// The space kept between the window and a rectangle it stands clear of.
const POPUP_CLEAR_GAP = 4;

/*
================
mainPopupPresentation

CIFMainPopup::ShowTab (589960): one shared static, with two explicit
geometry overrides. Other pages hide it. This is not a frame-wide fill.
================
*/
export function mainPopupPresentation( page: MainPopupPage, layout: AuthoredLayout, x: number, y: number ) {
	const panes = {
		Inventory: "GDR_INVENTORY",
		Character: "GDR_PLAYERINFO",
		Skills: "GDR_SKILL",
		Actions: "GDR_ACTION",
		Party: "GDR_PARTY",
		Quests: "GDR_QUEST",
		Academy: "GDR_APPRENTICESHIP"
	} as const;
	const captions = {
		Inventory: "UIIT_STT_INVENTORY",
		Character: "UIIT_STT_CHARACTER",
		Skills: "UIIT_STT_SKILL",
		Actions: "UIIT_STT_ACTION",
		Party: "UIIT_STT_PARTY",
		Quests: "UIIT_STT_QUEST",
		Academy: "UIIT_CTL_TC_TRAININGCAMP"
	} as const;
	const pane = layout[panes[page]];
	if ( !pane ) throw Error( "Missing native main-popup pane " + panes[page] );
	const source = layout.GDR_MAINPOPUP_BG_TILE;
	if ( !source ) throw Error( "Missing native main-popup backing" );
	const backing: AuthoredControl | null = page === "Inventory" ?
		{ ...source, rect: [ 189, 68, 9, 292 ] } :
		page === "Actions" ?
		{ ...source, rect: [ 40, 154, 308, 124 ] } :
		null;
	return { caption: captions[page], pane: authoredRect( pane, x, y ), backing };
}

/*
================
isMainPopupPage
================
*/
export function isMainPopupPage( page: string ): page is MainPopupPage {
	return [ "Character", "Inventory", "Skills", "Actions", "Party", "Quests", "Academy" ].includes( page );
}

/*
================
mainPopupStandsClear

Whether the window's home stands clear of the system messages. Port-only,
not native: the player's own Experimental row turns it on, and so does the
shard for all its players (server SRO_SR_CLASSIC_WINDOWS_CLEAR_OF_MESSAGES,
told at world entry as "windowsClearOfMessages"). Both off is the native
home. A shard that turns it on decides for its players: the row cannot
turn it off there, but a dragged window still stays where it was put.
================
*/
export function mainPopupStandsClear(
	row: boolean,
	game: { readonly windowsClearOfMessages?: boolean; } | null | undefined
): boolean {
	return row || game?.windowsClearOfMessages === true;
}

/*
================
mainPopupHome

Where the window stands until the player drags it. The native home is the
view's lower right corner, which is also where the system messages are, so
the window opens on top of them. Port-only, not native (mainPopupStandsClear):
with clear, the system messages' rectangle, the
home moves straight up until the window ends above it; when the view is too
low for that, it moves left of it instead. Without clear this is the native
home.
================
*/
export function mainPopupHome( width: number, height: number, clear: UiRect | null = null ): readonly [number, number] {
	const home = [ width - POPUP_WIDTH, height - POPUP_HOME_FROM_BOTTOM ] as const;
	if ( !clear ) return home;
	const above = clear[1] - POPUP_CLEAR_GAP - POPUP_HEIGHT;
	if ( above >= 0 ) return [ home[0], Math.min( home[1], above ) ];
	return [ clear[0] - POPUP_CLEAR_GAP - POPUP_WIDTH, home[1] ];
}

/*
================
mainPopupFrame

The window's rectangle: the dragged position, or its home, held inside the
view (never left of POPUP_MIN_LEFT, never below the bottom edge).
================
*/
export function mainPopupFrame(
	width: number,
	height: number,
	position: readonly number[] | null,
	clear: UiRect | null = null
): UiRect {
	const home = mainPopupHome( width, height, clear );
	const x = Math.max(
		POPUP_MIN_LEFT,
		Math.min( Math.max( POPUP_MIN_LEFT, width - POPUP_WIDTH ), position?.[0] ?? home[0] )
	);
	const y = Math.max( 0, Math.min( Math.max( 0, height - POPUP_HEIGHT ), position?.[1] ?? home[1] ) );
	return [ x, y, POPUP_WIDTH, POPUP_HEIGHT ];
}

/*
================
mainPopupGeometry
================
*/
export function mainPopupGeometry(
	page: MainPopupPage,
	layout: AuthoredLayout,
	width: number,
	height: number,
	position: readonly number[] | null,
	clear: UiRect | null = null
) {
	const frame = mainPopupFrame( width, height, position, clear );
	return { ...mainPopupPresentation( page, layout, frame[0], frame[1] ), frame };
}
