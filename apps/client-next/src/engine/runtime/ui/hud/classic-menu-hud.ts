/*
===========================================================================

classic-menu-hud.ts - the shard's own in-game menu (port-only, not native)

The original has no such menu. It exists only while the worker publishes a
menu (0x3FE0, sent only with the server's SRO_SR_CLASSIC_MENU on): then a
button at the right edge opens a narrow list of entries, and the help key
opens it together with the Game Guide. A click on an entry asks the server
for it; the answer (0x3FE1, a text page) opens in one window beside the
list, and another entry replaces it: a written page, a list the server
built (the uniques, the events, the rankings), or the lobby with its
cards of game modes. A link entry opens its web address in a new browser
tab instead. While the player is inside a team match (Team Deathmatch,
0x3FE4) a plate at the top shows the two scores and the time left, and
its button opens the match statistics (classic-menu-match.ts paints both). The server alone decides which
entries a player sees, so nothing here checks a condition, and there is no
client option: without a published menu this module draws nothing and the
help key is the original's.

This module owns what is open (the list, the chosen entry, the page's
scroll) and paints all three pieces with the building blocks ui.ts hands
in. ui.ts keeps only the hooks: clicks, the help key, Escape, the world
phase and the paint call.

===========================================================================
*/
import type {
	ClassicMenuCard,
	ClassicMenuEntry,
	ClassicMenuMatch,
	ClassicMenuState
} from "@/engine/contracts/classic-menu";
import type { UiControl, UiQuad, UiRect } from "@/engine/contracts/ui";
import type { GlyphStyle } from "@/engine/foundation/rendering/ui-glyphs";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as ROW_EDGE,
	CLASSIC_MENU_FILL as CARD_FILL,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_IMAGE_ROOT as IMAGE_ROOT,
	CLASSIC_MENU_MATCH_CLOSE_ID as MATCH_CLOSE_ID,
	CLASSIC_MENU_MATCH_STATS_ID as MATCH_STATS_ID,
	CLASSIC_MENU_RULE as RULE,
	CLASSIC_MENU_TAB_GAP as TAB_GAP,
	CLASSIC_MENU_TONES as TONES,
	classicMenuIconPath,
	type ClassicMenuKit,
	classicMenuPageRows,
	classicMenuTabs
} from "@/engine/foundation/ui/classic-menu-layout";
import { textLines } from "@/engine/foundation/ui/text-lines";
import { INGAME_MACRO_OPEN_ID } from "@/engine/foundation/gameplay/ingame-macro";

// Every control of the menu starts with this, so ui.ts routes by prefix.
export const CLASSIC_MENU_PREFIX = "classic-menu";
const BUTTON_ID = "classic-menu-button";
const CLOSE_ID = "classic-menu-close";
const ENTRY_PREFIX = "classic-menu-entry:";
// A link entry has its own prefix: its click opens a browser tab (the
// control's href) and asks the server nothing.
const LINK_PREFIX = "classic-menu-link:";
// What the Ingame Macro's row says after its title. Its click belongs to
// the macro's own window (ingame-macro-hud.ts), which it opens.
const MACRO_ON = ": ON";
const MACRO_OFF = ": OFF";
// A tab of the open list (a board of the ranking): its click asks the
// server for that view.
const TAB_PREFIX = "classic-menu-tab:";
// The button of a lobby card (a game mode): its click tells the server
// which mode's button was pressed, and the server decides what happens.
const CARD_PREFIX = "classic-menu-card:";
const PAGE_CLOSE_ID = "classic-menu-page-close";
const PAGE_UP_ID = "classic-menu-page-up";
const PAGE_DOWN_ID = "classic-menu-page-down";

// The button's own picture (scripts classicMenuIcons.mjs publishes it when
// the game data holds the file). Without it the button is drawn plain. It
// is not under icon/: a missing picture there is served the game's default
// icon (resources.ts), which would hide that the file is missing.
const BUTTON_IMAGE = IMAGE_ROOT + "interface/srclassicmenu/button.png";

// The button sits in the right edge's column of 40px guide symbols, under
// the Event Guide (y 179) and the Academy (y 249) symbols.
const BUTTON_SIZE = 40;
const BUTTON_RIGHT = 46;
const BUTTON_TOP = 319;

// The list: a title bar, then one row per entry.
const LIST_WIDTH = 196;
const LIST_TOP = 180;
const LIST_GAP = 8;
const LIST_HEAD = 40;
const LIST_FOOT = 14;
const ROW_HEIGHT = 40;
const ROW_INSET = 12;
const ICON_SIZE = 32;

// The page: a title bar, the text, and a foot with the scroll buttons.
const PAGE_WIDTH = 380;
// The window is as tall as its text, between these two; a longer page scrolls.
const PAGE_MIN_HEIGHT = 120;
const PAGE_MAX_HEIGHT = 440;
// Without scroll buttons the foot is only a margin.
const PAGE_MARGIN = 16;
const PAGE_HEAD = 44;
const PAGE_FOOT = 48;
const PAGE_INSET = 18;
const LINE_GAP = 5;
const SCROLL_BUTTON_WIDTH = 80;
// Rows one notch of the mouse wheel moves the page.
const WHEEL_ROWS = 3;

// The band behind the reader's own row of a list.
const SELF_BAND: UiQuad["color"] = [ 1, 0.84, 0.5, 0.16 ];
// A list: its heading row, the gap between two columns, and the fewest
// rows its window is tall enough for.
const TABLE_HEAD = 22;
const TABLE_GAP = 8;
const TABLE_MIN_ROWS = 3;
const TABLE_NOTE = 24;
// One row of tabs above a list with several views; more tabs than one row
// holds with every label whole wrap onto more rows (classicMenuTabs).
const TAB_ROW = 34;
// The lobby: a window of fixed width with two columns of cards.
const LOBBY_WIDTH = 600;
const LOBBY_MIN_HEIGHT = 200;
const CARD_HEIGHT = 142;
// The rows a card's line of the moment may take.
const CARD_LINE_ROWS = 3;
const CARD_GAP = 10;
const CARD_PAD = 10;
const CARD_ICON = 40;
const CARD_BAR = 6;
const CARD_BUTTON = 76;
const BAR_BACK: UiQuad["color"] = [ 0.16, 0.15, 0.12, 1 ];
const BAR_FILL: UiQuad["color"] = [ 0.72, 0.6, 0.32, 1 ];
const ROW_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 0.85 ];
const ROW_CHOSEN: UiQuad["color"] = [ 1, 0.84, 0.5, 0.18 ];

const LIST_REQUEST = { kind: "classic-menu", operation: 0, entry: 0 } as const;

/*
================
ClassicMenuCommand

What a click or the help key asks the server: the menu again, one entry
opened, or one view (tab) of the open entry.
================
*/
export type ClassicMenuCommand =
	| typeof LIST_REQUEST
	| { readonly kind: "classic-menu"; readonly operation: 1; readonly entry: number; }
	| { readonly kind: "classic-menu"; readonly operation: 2; readonly entry: number; readonly view: number; }
	| { readonly kind: "classic-menu"; readonly operation: 3; readonly entry: number; readonly mode: number; };

/*
================
createClassicMenuHud
================
*/
export function createClassicMenuHud() {
	// open: the list shows. chosen: the entry whose window shows (0 none).
	// scroll: the page's first painted row. scrollMax: the last value that
	// still fills the window, known from the last paint.
	let open = false, chosen = 0, scroll = 0, scrollMax = 0, pageRows = 1;
	// view: the tab of the chosen entry the player asked for last, or -1
	// while he asked for none: then the marked tab is the answer's own.
	let view = -1;
	// Where the page was last painted, for the wheel; null while it is shut.
	let pageRect: UiRect | null = null;
	// stats: the match statistics show. resultSeen: the board whose result
	// already opened them once, so closing them at the end stays closed.
	let stats = false, resultSeen = 0;

	/*
	================
	close
	================
	*/
	function close() {
		open = false;
		chosen = 0;
		scroll = scrollMax = 0;
	}

	/*
	================
	show

	Opens the list and asks the server for it again, so an event that began
	or ended since the login shows or hides its entry.
	================
	*/
	function show(): ClassicMenuCommand {
		open = true;
		return LIST_REQUEST;
	}

	/*
	================
	paintButton
	================
	*/
	function paintButton( kit: ClassicMenuKit ) {
		const r: UiRect = [ Math.max( 0, kit.w - BUTTON_RIGHT ), BUTTON_TOP, BUTTON_SIZE, BUTTON_SIZE ];
		// The picture is always asked for, so it loads; until it is there, and
		// on game data without one, the plain button stands in.
		kit.image( r, BUTTON_IMAGE );
		if ( !kit.hasImage( BUTTON_IMAGE ) ) {
			kit.rect( r, ROW_EDGE );
			kit.rect( [ r[0] + 2, r[1] + 2, r[2] - 4, r[3] - 4 ], open ? [ 0.2, 0.17, 0.1, 0.95 ] : ROW_FILL );
			kit.quads.push( ...kit.textQuads( "i", r, kit.full, GOLD, { hAlign: 1, vAlign: 1 } ) );
		}
		kit.controls.push( { id: BUTTON_ID, label: "SR-Classic Menu", kind: "button", rect: r } );
		kit.blocks.push( r );
	}

	/*
	================
	paintList

	The narrow list under the minimap, left of the symbol column. Returns
	where it was painted, so the page can open beside it.
	================
	*/
	function paintList( kit: ClassicMenuKit, entries: readonly ClassicMenuEntry[], macroRunning: boolean ): UiRect {
		const height = LIST_HEAD + Math.max( 1, entries.length ) * ROW_HEIGHT + LIST_FOOT;
		const mark = kit.beginWindow();
		const [px, py] = kit.windowOrigin( "ClassicMenu", [
			Math.max( 0, kit.w - BUTTON_RIGHT - LIST_GAP - LIST_WIDTH ),
			LIST_TOP,
			LIST_WIDTH,
			height
		] );
		kit.windowBox( "SR-Classic Menu", px, py, LIST_WIDTH, height );
		kit.closeButton( px + LIST_WIDTH - 26, py + 10, CLOSE_ID );
		if ( !entries.length ) {
			const empty: UiRect = [ px + ROW_INSET, py + LIST_HEAD, LIST_WIDTH - 2 * ROW_INSET, ROW_HEIGHT ];
			kit.quads.push(
				...kit.textQuads( "Nothing here right now.", empty, empty, DIM, { hAlign: 1, vAlign: 1 } )
			);
		}
		entries.forEach( ( entry, index ) => {
			const row: UiRect = [
				px + ROW_INSET,
				py + LIST_HEAD + index * ROW_HEIGHT,
				LIST_WIDTH - 2 * ROW_INSET,
				ROW_HEIGHT - 4
			];
			// The macro's row is lit while the macro runs, and says so.
			const lit = entry.id === chosen || entry.kind === "macro" && macroRunning;
			const label = entry.kind === "macro" ? entry.title + (macroRunning ? MACRO_ON : MACRO_OFF) : entry.title;
			kit.rect( row, lit ? ROW_CHOSEN : ROW_FILL );
			kit.image( [ row[0] + 2, row[1] + 2, ICON_SIZE, ICON_SIZE ], classicMenuIconPath( entry.icon ) );
			const title: UiRect = [ row[0] + ICON_SIZE + 10, row[1], row[2] - ICON_SIZE - 14, row[3] ];
			kit.quads.push(
				...kit.textQuads( label, title, title, lit ? GOLD : kit.white, {
					vAlign: 1,
					overflow: "ellipsis"
				} )
			);
			kit.controls.push(
				entry.kind === "link" && entry.url ?
					{ id: LINK_PREFIX + entry.id, label: entry.title, kind: "button", rect: row, href: entry.url } :
					entry.kind === "macro" ?
					{ id: INGAME_MACRO_OPEN_ID, label, kind: "button", rect: row } :
					{ id: ENTRY_PREFIX + entry.id, label: entry.title, kind: "button", rect: row }
			);
		} );
		kit.endWindow( mark, "classic-menu" );
		return [ px, py, LIST_WIDTH, height ];
	}

	/*
	================
	dock

	Where an entry's window opens: beside the list, its top level with the
	list's. Left of it while there is room; right of it when the list was
	dragged to the left edge; and inside the screen in any case. It is
	placed anew on every paint, never remembered: entries have windows of
	different widths, and a remembered corner of a narrow one put a wide
	one over the list and past the screen edge. The list is what the player
	drags; the entry's window follows it.
	================
	*/
	function dock( kit: ClassicMenuKit, list: UiRect, width: number, height: number ): [number, number] {
		const left = list[0] - LIST_GAP - width, right = list[0] + list[2] + LIST_GAP;
		const x = left >= 0 ? left : right + width <= kit.w ? right : Math.max( 0, kit.w - width );
		return [ x, Math.max( 0, Math.min( list[1], kit.h - height ) ) ];
	}

	/*
	================
	paintPage

	The chosen entry's window, left of the list. Until the server's answer
	for this entry is in, it says so: the page of another entry is never
	shown under this entry's title.
	================
	*/
	function paintPage( kit: ClassicMenuKit, menu: ClassicMenuState, entry: ClassicMenuEntry, list: UiRect ) {
		const page = menu.page?.entry === entry.id ? menu.page : null;
		const width = PAGE_WIDTH - 2 * PAGE_INSET, pitch = kit.lineHeight + LINE_GAP;
		const rows = page ? classicMenuPageRows( page.lines, width, kit.measure ) : [];
		// As tall as the text needs; past the tallest window the page scrolls
		// and its foot holds the two buttons.
		const fitted = PAGE_HEAD + Math.max( 1, rows.length ) * pitch + PAGE_MARGIN;
		const scrolls = fitted > PAGE_MAX_HEIGHT;
		const height = scrolls ? PAGE_MAX_HEIGHT : Math.max( PAGE_MIN_HEIGHT, fitted );
		const mark = kit.beginWindow();
		const [px, py] = dock( kit, list, PAGE_WIDTH, height );
		kit.windowBox( page?.title ?? entry.title, px, py, PAGE_WIDTH, height );
		pageRect = [ px, py, PAGE_WIDTH, height ];
		kit.closeButton( px + PAGE_WIDTH - 26, py + 10, PAGE_CLOSE_ID );
		const body: UiRect = [
			px + PAGE_INSET,
			py + PAGE_HEAD,
			width,
			height - PAGE_HEAD - (scrolls ? PAGE_FOOT : PAGE_MARGIN)
		];
		pageRows = Math.max( 1, Math.floor( body[3] / pitch ) );
		scrollMax = Math.max( 0, rows.length - pageRows );
		scroll = Math.min( scroll, scrollMax );
		if ( !page ) kit.quads.push( ...kit.textQuads( "Loading...", body, body, DIM, { hAlign: 1, vAlign: 1 } ) );
		rows.slice( scroll, scroll + pageRows ).forEach( ( row, index ) => {
			if ( !row.text ) return;
			const line: UiRect = [ body[0], body[1] + index * pitch, body[2], pitch ];
			kit.quads.push(
				...kit.textQuads( row.text, line, body, row.style === "head" ? GOLD : kit.white, { vAlign: 1 } )
			);
		} );
		if ( scrollMax > 0 ) {
			const top = py + height - PAGE_FOOT + 10;
			kit.button( PAGE_UP_ID, "Up", px + PAGE_INSET, top, SCROLL_BUTTON_WIDTH, scroll === 0 );
			kit.button(
				PAGE_DOWN_ID,
				"Down",
				px + PAGE_WIDTH - PAGE_INSET - SCROLL_BUTTON_WIDTH,
				top,
				SCROLL_BUTTON_WIDTH,
				scroll >= scrollMax
			);
		}
		kit.endWindow( mark, "classic-menu-page" );
	}

	/*
	================
	tabRows

	How tall the tabs of a window width wide stand: one row each, as many
	rows as classicMenuTabs needs to write every label whole.
	================
	*/
	function tabRows(
		kit: ClassicMenuKit,
		tabs: readonly { readonly id: number; readonly title: string; }[],
		width: number
	): number {
		return classicMenuTabs( tabs.map( tab => tab.title ), width, kit.measure ).rows * TAB_ROW;
	}

	/*
	================
	paintTabs

	One button per view of the open window, row after row when they do not
	fit one (classicMenuTabs). The view asked for last is marked, also
	while its answer is on the way; before any was asked for, the answer's
	own view is.
	================
	*/
	function paintTabs(
		kit: ClassicMenuKit,
		tabs: readonly { readonly id: number; readonly title: string; }[],
		answered: number,
		x: number,
		y: number,
		width: number
	) {
		const { each, perRow } = classicMenuTabs( tabs.map( tab => tab.title ), width, kit.measure );
		const marked = view >= 0 ? view : answered;
		tabs.forEach( ( tab, index ) => {
			kit.button(
				TAB_PREFIX + tab.id,
				tab.title,
				x + (index % perRow) * (each + TAB_GAP),
				y + Math.floor( index / perRow ) * TAB_ROW,
				each,
				false,
				tab.id === marked
			);
		} );
	}

	/*
	================
	paintCard

	One game mode: its picture, title and subtitle on the left, its status
	word on the right, the bar of players signed up against its places,
	and its line of the moment. A mode with a button shows it at the
	bottom right. A missing picture leaves its place empty.
	================
	*/
	function paintCard( kit: ClassicMenuKit, card: ClassicMenuCard, r: UiRect ) {
		kit.rect( r, ROW_EDGE );
		kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], CARD_FILL );
		const x = r[0] + CARD_PAD, y = r[1] + CARD_PAD, inner = r[2] - 2 * CARD_PAD;
		kit.image( [ x, y, CARD_ICON, CARD_ICON ], classicMenuIconPath( card.icon ) );
		const textX = x + CARD_ICON + 10, textWidth = inner - CARD_ICON - 10;
		const title: UiRect = [ textX, y, textWidth - 90, 20 ];
		kit.quads.push( ...kit.textQuads( card.title, title, title, GOLD, { vAlign: 1, overflow: "ellipsis" } ) );
		const status: UiRect = [ r[0] + r[2] - CARD_PAD - 90, y, 90, 20 ];
		kit.quads.push(
			...kit.textQuads( card.status, status, status, card.tone ? TONES[card.tone] : DIM, {
				hAlign: 2,
				vAlign: 1
			} )
		);
		const subtitle: UiRect = [ textX, y + 20, textWidth, 18 ];
		kit.quads.push(
			...kit.textQuads( card.subtitle, subtitle, subtitle, DIM, { vAlign: 1, overflow: "ellipsis" } )
		);
		const barY = y + CARD_ICON + 8;
		if ( card.need > 0 ) {
			// The bar and the count run against the mode's places, not against
			// the players it needs to start: "2 / 2" read as a full match.
			const places = Math.max( card.need, card.max );
			const filled = Math.round( (inner - 70) * Math.min( 1, card.have / places ) );
			kit.rect( [ x, barY + 5, inner - 70, CARD_BAR ], BAR_BACK );
			if ( filled > 0 ) kit.rect( [ x, barY + 5, filled, CARD_BAR ], card.tone ? TONES[card.tone] : BAR_FILL );
			const count: UiRect = [ x + inner - 64, barY, 64, 16 ];
			kit.quads.push(
				...kit.textQuads( card.have + " / " + places, count, count, kit.white, { hAlign: 2, vAlign: 1 } )
			);
		}
		// The line is written out in full, wrapped over the card's width: it
		// is never cut short with dots, a player has to be able to read what
		// the card says. The button has the bottom right corner to itself,
		// under the text.
		const pitch = kit.lineHeight + 3;
		textLines( card.line, inner, kit.measure ).slice( 0, CARD_LINE_ROWS ).forEach( ( text, index ) => {
			const row: UiRect = [ x, barY + 18 + index * pitch, inner, pitch ];
			kit.quads.push( ...kit.textQuads( text, row, row, kit.white, { vAlign: 1 } ) );
		} );
		if ( card.action ) {
			kit.button(
				CARD_PREFIX + card.id,
				card.action,
				x + inner - CARD_BUTTON,
				r[1] + r[3] - CARD_PAD - 24,
				CARD_BUTTON,
				!card.enabled
			);
		}
	}

	/*
	================
	paintLobby

	The Battleground: the categories as tabs, the open category's game modes
	as cards in two columns, a note under them. As tall as its cards. Until
	the server's answer for this entry is in, it says so.
	================
	*/
	function paintLobby( kit: ClassicMenuKit, menu: ClassicMenuState, entry: ClassicMenuEntry, list: UiRect ) {
		const lobby = menu.lobby?.entry === entry.id ? menu.lobby : null;
		const tabs = lobby?.tabs ?? [], cards = lobby?.cards ?? [];
		const inner = LOBBY_WIDTH - 2 * PAGE_INSET;
		const tabRow = tabs.length > 0 ? tabRows( kit, tabs, inner ) : 0, note = lobby?.note ? TABLE_NOTE : 0;
		const cardRows = Math.ceil( cards.length / 2 );
		const height = Math.max(
			LOBBY_MIN_HEIGHT,
			PAGE_HEAD + tabRow + cardRows * (CARD_HEIGHT + CARD_GAP) + note + PAGE_MARGIN
		);
		const mark = kit.beginWindow();
		const [px, py] = dock( kit, list, LOBBY_WIDTH, height );
		kit.windowBox( lobby?.title ?? entry.title, px, py, LOBBY_WIDTH, height );
		pageRect = [ px, py, LOBBY_WIDTH, height ];
		scrollMax = scroll = 0;
		kit.closeButton( px + LOBBY_WIDTH - 26, py + 10, PAGE_CLOSE_ID );
		const left = px + PAGE_INSET, top = py + PAGE_HEAD + tabRow;
		if ( tabRow ) paintTabs( kit, tabs, lobby?.tab ?? 0, left, py + PAGE_HEAD, inner );
		if ( !lobby ) {
			const body: UiRect = [ left, top, inner, height - PAGE_HEAD - tabRow - PAGE_MARGIN ];
			kit.quads.push( ...kit.textQuads( "Loading...", body, body, DIM, { hAlign: 1, vAlign: 1 } ) );
		}
		const cardWidth = Math.floor( (inner - CARD_GAP) / 2 );
		cards.forEach( ( card, index ) => {
			paintCard( kit, card, [
				left + (index % 2) * (cardWidth + CARD_GAP),
				top + Math.floor( index / 2 ) * (CARD_HEIGHT + CARD_GAP),
				cardWidth,
				CARD_HEIGHT
			] );
		} );
		if ( lobby?.note ) {
			const line: UiRect = [ left, top + cardRows * (CARD_HEIGHT + CARD_GAP), inner, TABLE_NOTE - 4 ];
			kit.quads.push( ...kit.textQuads( lobby.note, line, line, DIM, { vAlign: 1, overflow: "ellipsis" } ) );
		}
		kit.endWindow( mark, "classic-menu-lobby" );
	}

	/*
	================
	paintTable

	The chosen entry's list, left of the menu: a heading row, one row per
	line of the list, a note under it. As tall as its rows, up to the
	tallest window; a longer list scrolls with the page's buttons and wheel.
	Until the server's answer for this entry is in, it says so.
	================
	*/
	function paintTable( kit: ClassicMenuKit, menu: ClassicMenuState, entry: ClassicMenuEntry, list: UiRect ) {
		const table = menu.table?.entry === entry.id ? menu.table : null;
		const columns = table?.columns ?? [], rows = table?.rows ?? [];
		const inner = columns.reduce( ( sum, column ) => sum + column.width, 0 ) +
			Math.max( 0, columns.length - 1 ) * TABLE_GAP;
		const width = Math.max( PAGE_WIDTH, inner + 2 * PAGE_INSET ), pitch = kit.lineHeight + LINE_GAP;
		const note = table?.note ? TABLE_NOTE : 0;
		const tabs = table?.tabs ?? [], tabRow = tabs.length > 1 ? tabRows( kit, tabs, width - 2 * PAGE_INSET ) : 0;
		const fixed = PAGE_HEAD + tabRow + TABLE_HEAD + note + PAGE_MARGIN;
		const fitted = fixed + Math.max( TABLE_MIN_ROWS, rows.length ) * pitch;
		const scrolls = fitted > PAGE_MAX_HEIGHT;
		const height = scrolls ? PAGE_MAX_HEIGHT : fitted;
		const mark = kit.beginWindow();
		const [px, py] = dock( kit, list, width, height );
		kit.windowBox( table?.title ?? entry.title, px, py, width, height );
		pageRect = [ px, py, width, height ];
		kit.closeButton( px + width - 26, py + 10, PAGE_CLOSE_ID );
		const left = px + PAGE_INSET, top = py + PAGE_HEAD + tabRow;
		if ( tabRow ) paintTabs( kit, tabs, table?.tab ?? 0, left, py + PAGE_HEAD, width - 2 * PAGE_INSET );
		const body: UiRect = [
			left,
			top + TABLE_HEAD,
			width - 2 * PAGE_INSET,
			height - fixed + PAGE_MARGIN - (scrolls ? PAGE_FOOT : PAGE_MARGIN)
		];
		pageRows = Math.max( 1, Math.floor( body[3] / pitch ) );
		scrollMax = Math.max( 0, rows.length - pageRows );
		scroll = Math.min( scroll, scrollMax );
		if ( !table ) kit.quads.push( ...kit.textQuads( "Loading...", body, body, DIM, { hAlign: 1, vAlign: 1 } ) );
		// Where each column starts, and the alignment the glyph run takes.
		const starts: number[] = [];
		columns.reduce( ( x, column ) => {
			starts.push( x );
			return x + column.width + TABLE_GAP;
		}, left );
		const aligned = ( align: "left" | "center" | "right" ) => align === "center" ? 1 : align === "right" ? 2 : 0;
		columns.forEach( ( column, index ) => {
			const cell: UiRect = [ starts[index]!, top, column.width, TABLE_HEAD - 4 ];
			kit.quads.push(
				...kit.textQuads( column.title, cell, cell, DIM, { hAlign: aligned( column.align ), vAlign: 1 } )
			);
		} );
		if ( table ) kit.rect( [ left, top + TABLE_HEAD - 3, body[2], 1 ], RULE );
		rows.slice( scroll, scroll + pageRows ).forEach( ( row, line ) => {
			// The reader's own row stands on a band, as in the unique damage ranking.
			if ( row[0]?.tone === "self" ) kit.rect( [ left, body[1] + line * pitch, body[2], pitch ], SELF_BAND );
			row.forEach( ( value, index ) => {
				const column = columns[index]!;
				const cell: UiRect = [ starts[index]!, body[1] + line * pitch, column.width, pitch ];
				kit.quads.push(
					...kit.textQuads( value.text, cell, cell, value.tone ? TONES[value.tone] : kit.white, {
						hAlign: aligned( column.align ),
						vAlign: 1,
						overflow: "ellipsis"
					} )
				);
			} );
		} );
		if ( table?.note ) {
			const line: UiRect = [
				left,
				body[1] + Math.min( rows.length, pageRows ) * pitch + 4,
				body[2],
				TABLE_NOTE - 4
			];
			kit.quads.push( ...kit.textQuads( table.note, line, line, DIM, { vAlign: 1, overflow: "ellipsis" } ) );
		}
		if ( scrollMax > 0 ) {
			const buttons = py + height - PAGE_FOOT + 10;
			kit.button( PAGE_UP_ID, "Up", left, buttons, SCROLL_BUTTON_WIDTH, scroll === 0 );
			kit.button(
				PAGE_DOWN_ID,
				"Down",
				px + width - PAGE_INSET - SCROLL_BUTTON_WIDTH,
				buttons,
				SCROLL_BUTTON_WIDTH,
				scroll >= scrollMax
			);
		}
		kit.endWindow( mark, "classic-menu-table" );
	}

	return {
		visible: () => open,
		statsVisible: () => stats,
		/*
		================
		board

		The match the player is inside, until its board has expired; ui.ts
		hands it to classic-menu-match.ts with statsVisible().
		================
		*/
		board( menu: ClassicMenuState, now: number ): ClassicMenuMatch | null {
			return menu.match && now < menu.match.expiresAt ? menu.match : null;
		},
		chosen: () => chosen,
		scroll: () => scroll,
		close,
		/*
		================
		helpKey

		The help key with a published menu: with both closed it opens the
		Game Guide and the menu; with either open it closes whatever is
		open. toggleGuide says whether ui.ts toggles the Game Guide panel;
		command is the request to send, if any.
		================
		*/
		helpKey( guideOpen: boolean ): { toggleGuide: boolean; command: ClassicMenuCommand | null; } {
			if ( guideOpen || open ) {
				close();
				return { toggleGuide: guideOpen, command: null };
			}
			return { toggleGuide: true, command: show() };
		},
		/*
		================
		activate

		A click on one of the menu's controls. handled is false for any other
		id. A click on an entry chooses it and asks the server for it, also
		when it is already open: the answer is the page as it reads now.
		================
		*/
		activate( id: string ): { handled: boolean; command: ClassicMenuCommand | null; } {
			if ( id === BUTTON_ID ) {
				if ( !open ) return { handled: true, command: show() };
				close();
				return { handled: true, command: null };
			}
			if ( id === MATCH_STATS_ID ) stats = !stats;
			else if ( id === MATCH_CLOSE_ID ) stats = false;
			else if ( id === CLOSE_ID ) close();
			else if ( id === PAGE_CLOSE_ID ) chosen = scroll = scrollMax = 0;
			else if ( id === PAGE_UP_ID ) scroll = Math.max( 0, scroll - Math.max( 1, pageRows - 1 ) );
			else if ( id === PAGE_DOWN_ID ) scroll = Math.min( scrollMax, scroll + Math.max( 1, pageRows - 1 ) );
			else if ( id.startsWith( LINK_PREFIX ) ) return { handled: true, command: null };
			else if ( id.startsWith( CARD_PREFIX ) ) {
				const mode = Number( id.slice( CARD_PREFIX.length ) );
				if ( !chosen || !Number.isInteger( mode ) || mode < 1 ) return { handled: true, command: null };
				return { handled: true, command: { kind: "classic-menu", operation: 3, entry: chosen, mode } };
			} else if ( id.startsWith( TAB_PREFIX ) ) {
				const tab = Number( id.slice( TAB_PREFIX.length ) );
				if ( !chosen || !Number.isInteger( tab ) || tab < 0 ) return { handled: true, command: null };
				view = tab;
				scroll = scrollMax = 0;
				return { handled: true, command: { kind: "classic-menu", operation: 2, entry: chosen, view: tab } };
			} else if ( id.startsWith( ENTRY_PREFIX ) ) {
				const entry = Number( id.slice( ENTRY_PREFIX.length ) );
				if ( !Number.isInteger( entry ) || entry < 1 ) return { handled: true, command: null };
				chosen = entry;
				view = -1;
				scroll = scrollMax = 0;
				return { handled: true, command: { kind: "classic-menu", operation: 1, entry } };
			} else return { handled: false, command: null };
			return { handled: true, command: null };
		},
		/*
		================
		wheel

		The mouse wheel over the open page scrolls it by a few rows. True
		when the pointer is over the page, so the wheel never also zooms
		the camera behind it.
		================
		*/
		wheel( x: number, y: number, delta: number ): boolean {
			const r = pageRect;
			if ( !open || !chosen || !r || x < r[0] || y < r[1] || x >= r[0] + r[2] || y >= r[1] + r[3] ) return false;
			scroll = Math.max( 0, Math.min( scrollMax, scroll + Math.sign( delta ) * WHEEL_ROWS ) );
			return true;
		},
		/*
		================
		escape

		Escape closes the page first, then the list. True when it closed one.
		================
		*/
		escape(): boolean {
			if ( stats ) {
				stats = false;
				return true;
			}
			if ( !open ) return false;
			if ( chosen ) chosen = scroll = scrollMax = 0;
			else close();
			return true;
		},
		/*
		================
		reconcile

		Follows what the worker publishes: without a menu everything closes,
		and an entry the server no longer lists loses its window. True when
		something changed.
		================
		*/
		reconcile( menu: ClassicMenuState | null | undefined ): boolean {
			if ( !menu ) {
				if ( !open && !chosen && !stats ) return false;
				close();
				stats = false;
				return true;
			}
			// A decided match opens its statistics once; without a match
			// they close.
			const match = menu.match;
			if ( match?.result && match.sequence !== resultSeen ) {
				resultSeen = match.sequence;
				stats = true;
				return true;
			}
			if ( !match && stats ) {
				stats = false;
				return true;
			}
			if ( !chosen || menu.entries.some( entry => entry.id === chosen ) ) return false;
			chosen = scroll = scrollMax = 0;
			return true;
		},
		/*
		================
		paint

		The button always, the list while it is open, the chosen entry's
		window beside it. The plate of a running team match and its
		statistics are painted by ui.ts through classic-menu-match.ts.
		================
		*/
		paint( kit: ClassicMenuKit, menu: ClassicMenuState, macroRunning = false ) {
			paintButton( kit );
			pageRect = null;
			if ( !open ) return;
			const list = paintList( kit, menu.entries, macroRunning );
			const entry = menu.entries.find( row => row.id === chosen );
			if ( entry?.kind === "lobby" ) paintLobby( kit, menu, entry, list );
			else if ( entry?.kind === "table" ) paintTable( kit, menu, entry, list );
			else if ( entry && entry.kind !== "macro" ) paintPage( kit, menu, entry, list );
		}
	};
}
