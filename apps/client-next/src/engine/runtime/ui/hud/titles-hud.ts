/*
===========================================================================

titles-hud.ts - the achievements window with its Achievements and Titles tabs (port-only, not native)

Port-only, not native (reworked 2026-12-10; server
SRO_SR_CLASSIC_ACHIEVEMENTS). The original has no such window. A click on
the character window's name bar (titles-layout.ts) opens it on the Titles
tab and asks the server for the player's catalogue (0x7FF3 op 1); the
answer (0x3FF3) holds every achievement and every title.

- Achievements: the categories at the left, the overview, the Hall of
  Fame (part 2: every Server First) or the category's
  achievements as cards at the right (achievements-view.ts paints them);
  a click on a card opens it to every tier.
- Titles: the groups at the left (Owned first, then
  Server First, the achievement categories and Other; titles-layout.ts),
  the chosen group's titles in the table's order at the right: an owned
  title in its own colour with Wear, the worn one marked with Remove, a
  locked one greyed. A click on a row chooses it, and the foot says which
  achievement and tier unlock it, what to do and the count toward it on a
  bar, or the level cap it opens at; for a Server First title, its goal
  and who won it. After a Wear or a Remove the server sends the catalogue
  again.

The wheel scrolls the open list, Escape closes the window. This module
owns what is open (the window, the tab, the chosen group and title,
category or Hall of Fame, the opened card, both scrolls) and paints the
window with
the building blocks ui.ts hands in (ClassicMenuKit). Without published
titles it draws nothing: the server setting is off and the original game
stands.

===========================================================================
*/
import type { AchievementsWindow, TitleEntry, TitlesCommand, TitlesState } from "@/engine/contracts/titles";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_RULE as RULE,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import { hallOfFame, titleServerFirst, titleSource } from "@/engine/foundation/ui/achievements-layout";
import {
	TITLE_GROUP_OWNED,
	titleAction,
	titleGroups,
	TITLES_BUTTON_ID,
	TITLES_NAME_ID,
	TITLES_PREFIX,
	titlesOfGroup
} from "@/engine/foundation/ui/titles-layout";
import {
	ACHIEVEMENTS_CARD_PREFIX,
	ACHIEVEMENTS_CATEGORY_PREFIX,
	ACHIEVEMENTS_HALL_ID,
	ACHIEVEMENTS_OVERVIEW_ID,
	ACHIEVEMENTS_WHEEL_STEP,
	CATEGORY_WIDTH,
	COLUMN_GAP,
	paintAchievements,
	paintCategoryColumn,
	paintLines,
	paintProgress,
	paintServerFirstSource,
	type Pen
} from "./achievements-view";

const CLOSE_ID = "sr-titles-close";
const TAB_ACHIEVEMENTS_ID = "sr-titles-tab:achievements";
const TAB_TITLES_ID = "sr-titles-tab:titles";
const ROW_PREFIX = "sr-titles-row:";
const GROUP_PREFIX = "sr-titles-group:";
const WEAR_PREFIX = "sr-titles-wear:";
const REMOVE_ID = "sr-titles-remove";
const WINDOW_NAME = "Achievements";
const WINDOW_TITLE = "Achievements";
const TAB_ACHIEVEMENTS_WORDS = "Achievements";
const TAB_TITLES_WORDS = "Titles";

// The window: a title bar, a row of tabs, the tab's body.
const WIDTH = 560;
const HEIGHT = 430;
const HEAD = 44;
const INSET = 18;
const TAB_ROW = 32;
const TAB_WIDTH = 120;
const TAB_GAP = 6;
const MARGIN = 14;
// The Titles tab: the list, then the foot that tells the chosen title. The
// foot is written out in full (nothing cut short); the
// list gives up rows to it, down to MIN_LIST_ROWS.
const ROW_HEIGHT = 28;
const LIST_ROWS = 8;
const MIN_LIST_ROWS = 3;
const LIST_GAP = 10;
// A row: the title's name, then on the right its button or its state.
// The kit's button is 24 pixels tall (frame.ts button).
const ROW_PAD = 8;
const BUTTON_HEIGHT = 24;
const ACTION_WIDTH = 72;
const MARK_WIDTH = 40;
const MARK_GAP = 6;
// The rows of a list longer than the window scroll: one notch of the
// wheel moves this many titles (cards move one by one), and a thin bar at
// the right shows where.
const WHEEL_ROWS = 2;
const SCROLL_WIDTH = 4;
const SCROLL_GAP = 4;
const SCROLL_LEAST = 12;

const ROW_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 0.85 ];
const ROW_CHOSEN: UiQuad["color"] = [ 1, 0.84, 0.5, 0.18 ];
// A locked title's name: grey, whatever its own colour.
const LOCKED: UiQuad["color"] = [ 0.5, 0.5, 0.5, 1 ];
const BAR_BACK: UiQuad["color"] = [ 0.16, 0.15, 0.12, 1 ];
const BAR_FILL: UiQuad["color"] = [ 0.72, 0.6, 0.32, 1 ];

const WORN_WORDS = "Worn";
const LOCKED_WORDS = "Locked";
const LOADING_WORDS = "Loading...";
const EMPTY_WORDS = "No titles yet.";
const GROUP_EMPTY_WORDS = "No titles here.";
const CHOOSE_WORDS = "Choose a title to see how it is earned.";
const OWNED_WORDS = "You own this title. Wear it to show it before your name.";
const WEARING_WORDS = "You wear this title. It shows before your name.";

const OPEN_REQUEST: TitlesCommand = { kind: "titles-open" };
const REMOVE_REQUEST: TitlesCommand = { kind: "titles-remove" };

/*
================
idOf

The title id a control names after its prefix, or 0 for none.
================
*/
function idOf( id: string, prefix: string ): number {
	const value = Number( id.slice( prefix.length ) );
	return Number.isInteger( value ) && value > 0 ? value : 0;
}

/*
================
createTitlesHud
================
*/
export function createTitlesHud() {
	// open: the window shows; tab: which of its two tabs.
	let open = false, tab: "achievements" | "titles" = "titles";
	// The Titles tab: the group listed, the title whose source the foot
	// tells (0 none), the list's first painted row and its last value that
	// still fills the list, known from the last paint.
	let group = TITLE_GROUP_OWNED, chosen = 0, scroll = 0, scrollMax = 0;
	// How many rows of titles the last paint showed (the foot takes the rest).
	let listRows = LIST_ROWS;
	// The Achievements tab: the category ("" the Overview), whether the
	// Hall of Fame shows instead, the opened card ("" none), how far the
	// right side is scrolled and how far it may be.
	let category = "", hall = false, expanded = "", cardScroll = 0, cardScrollMax = 0;
	// Where the window was last painted, for the wheel; null while shut.
	let windowRect: UiRect | null = null;

	/*
	================
	close
	================
	*/
	function close() {
		open = false;
		group = TITLE_GROUP_OWNED;
		chosen = 0;
		scroll = scrollMax = 0;
		category = expanded = "";
		hall = false;
		cardScroll = cardScrollMax = 0;
		windowRect = null;
	}

	/*
	================
	paintRow

	One title: its name in its colour (grey while locked), and on the
	right Wear, the worn mark with Remove, or the locked word.
	================
	*/
	function paintRow( kit: ClassicMenuKit, title: TitleEntry, worn: number, r: UiRect ) {
		const action = titleAction( title, worn );
		kit.rect( r, title.id === chosen ? ROW_CHOSEN : ROW_FILL );
		const actionLeft = r[0] + r[2] - ROW_PAD - ACTION_WIDTH;
		const markLeft = actionLeft - MARK_GAP - MARK_WIDTH;
		// The row's own control leaves the button its own place.
		const pick: UiRect = [ r[0], r[1], (action === "locked" ? r[0] + r[2] : markLeft) - r[0], r[3] ];
		kit.controls.push( { id: ROW_PREFIX + title.id, label: title.name, kind: "button", rect: pick } );
		const name: UiRect = [ r[0] + ROW_PAD, r[1], markLeft - r[0] - ROW_PAD, r[3] ];
		kit.quads.push(
			...kit.textQuads( title.name, name, name, title.owned ? title.color : LOCKED, {
				vAlign: 1,
				overflow: "ellipsis"
			} )
		);
		const buttonTop = r[1] + ((r[3] - BUTTON_HEIGHT) >> 1);
		if ( action === "locked" ) {
			const word: UiRect = [ actionLeft, r[1], ACTION_WIDTH, r[3] ];
			kit.quads.push( ...kit.textQuads( LOCKED_WORDS, word, word, DIM, { hAlign: 1, vAlign: 1 } ) );
			return;
		}
		if ( action === "remove" ) {
			const mark: UiRect = [ markLeft, r[1], MARK_WIDTH, r[3] ];
			kit.quads.push( ...kit.textQuads( WORN_WORDS, mark, mark, GOLD, { hAlign: 2, vAlign: 1 } ) );
			kit.button( REMOVE_ID, "Remove", actionLeft, buttonTop, ACTION_WIDTH, false );
			return;
		}
		kit.button( WEAR_PREFIX + title.id, "Wear", actionLeft, buttonTop, ACTION_WIDTH, false );
	}

	/*
	================
	paintList

	The chosen group's rows the scroll shows, and the bar at the right of a
	list longer than the window. Until the server's first answer it says
	so.
	================
	*/
	function paintList( kit: ClassicMenuKit, page: AchievementsWindow | null, body: UiRect ) {
		const titles = page ? titlesOfGroup( page, group ) : [];
		if ( !titles.length ) {
			const words = !page ? LOADING_WORDS : group === TITLE_GROUP_OWNED ? EMPTY_WORDS : GROUP_EMPTY_WORDS;
			kit.quads.push( ...kit.textQuads( words, body, body, DIM, { hAlign: 1, vAlign: 1 } ) );
			scroll = scrollMax = 0;
			return;
		}
		if ( !page ) return;
		scrollMax = Math.max( 0, titles.length - listRows );
		scroll = Math.min( scroll, scrollMax );
		const width = body[2] - (scrollMax > 0 ? SCROLL_WIDTH + SCROLL_GAP : 0);
		titles.slice( scroll, scroll + listRows ).forEach( ( title, index ) => {
			paintRow( kit, title, page.worn, [ body[0], body[1] + index * ROW_HEIGHT, width, ROW_HEIGHT - 2 ] );
		} );
		if ( scrollMax <= 0 ) return;
		const track: UiRect = [ body[0] + body[2] - SCROLL_WIDTH, body[1], SCROLL_WIDTH, body[3] ];
		const thumb = Math.max( SCROLL_LEAST, Math.round( track[3] * listRows / titles.length ) );
		kit.rect( track, BAR_BACK );
		kit.rect(
			[ track[0], track[1] + Math.round( (track[3] - thumb) * scroll / scrollMax ), SCROLL_WIDTH, thumb ],
			BAR_FILL
		);
	}

	/*
	================
	footBody

	What the chosen title is, from x, y in width, every line wrapped: its
	name in its colour, then for an owned one whether it is worn, for a
	locked one the achievement and tier that unlock it, what to do and the
	count toward it on a bar, or the level cap it opens at. Returns the
	height; draws only with a clip (achievements-view.ts Pen).
	================
	*/
	function footBody( pen: Pen, page: AchievementsWindow | null, x: number, y: number, width: number ): number {
		const white = pen.kit.white, top = y;
		const title = page?.titles.find( row => row.id === chosen );
		if ( !page || !title ) return paintLines( pen, [ { text: CHOOSE_WORDS, color: DIM } ], x, y, width );
		y += paintLines( pen, [ { text: title.name, color: title.color } ], x, y, width );
		if ( title.owned ) {
			const words = title.id === page.worn ? WEARING_WORDS : OWNED_WORDS;
			return y - top + paintLines( pen, [ { text: words, color: white } ], x, y, width );
		}
		// A Server First title is won only by the first to finish its goal:
		// the foot names the goal and who won it, never a bar toward it.
		const first = titleServerFirst( page, title );
		if ( first ) return y - top + paintServerFirstSource( pen, first, x, y, width );
		const source = titleSource( page, title );
		if ( !source ) return y - top + paintLines( pen, [ { text: LOCKED_WORDS, color: DIM } ], x, y, width );
		y += paintLines( pen, [ { text: source.by, color: GOLD } ], x, y, width );
		y += paintLines( pen, [ { text: source.text, color: white } ], x, y, width );
		y += paintProgress( pen, source.progress, x, y, width );
		return y - top;
	}

	/*
	================
	paintTitlesTab

	The groups at the left, then at the right the chosen group's list and
	under it the foot. The foot is measured first, so the list leaves it
	its room.
	================
	*/
	function paintTitlesTab( kit: ClassicMenuKit, page: AchievementsWindow | null, body: UiRect ) {
		const left = body[0] + CATEGORY_WIDTH + COLUMN_GAP, width = body[2] - CATEGORY_WIDTH - COLUMN_GAP;
		if ( page ) {
			paintCategoryColumn(
				kit,
				titleGroups( page ).map( row => ({
					id: GROUP_PREFIX + row.code,
					name: row.name,
					chosen: row.code === group,
					done: row.owned,
					total: row.total
				}) ),
				[ body[0], body[1], CATEGORY_WIDTH, body[3] ]
			);
		}
		const foot = footBody( { kit, clip: null }, page, 0, 0, width );
		listRows = Math.max(
			MIN_LIST_ROWS,
			Math.min( LIST_ROWS, Math.floor( (body[3] - foot - LIST_GAP) / ROW_HEIGHT ) )
		);
		const listHeight = listRows * ROW_HEIGHT, footTop = body[1] + listHeight + LIST_GAP;
		paintList( kit, page, [ left, body[1], width, listHeight ] );
		kit.rect( [ left, footTop - Math.ceil( LIST_GAP / 2 ), width, 1 ], RULE );
		footBody( { kit, clip: [ left, body[1], width, body[3] ] }, page, left, footTop, width );
	}

	/*
	================
	paintTabs
	================
	*/
	function paintTabs( kit: ClassicMenuKit, x: number, y: number ) {
		kit.button( TAB_ACHIEVEMENTS_ID, TAB_ACHIEVEMENTS_WORDS, x, y, TAB_WIDTH, false, tab === "achievements" );
		kit.button( TAB_TITLES_ID, TAB_TITLES_WORDS, x + TAB_WIDTH + TAB_GAP, y, TAB_WIDTH, false, tab === "titles" );
	}

	return {
		visible: () => open,
		tab: () => tab,
		group: () => group,
		chosen: () => chosen,
		scroll: () => scroll,
		category: () => category,
		hall: () => hall,
		expanded: () => expanded,
		cardScroll: () => cardScroll,
		close,
		/*
		================
		activate

		A click on one of the window's controls, or on the character
		window's name bar or its Titles button; handled is false for any
		other id. The bar and the button open the window on its Titles tab
		and ask the server for the catalogue, or close it when that tab
		shows; Wear and Remove ask the server, which answers with the
		catalogue again.
		================
		*/
		activate(
			id: string,
			titles: TitlesState | null | undefined
		): { handled: boolean; command: TitlesCommand | null; } {
			if ( !id.startsWith( TITLES_PREFIX ) ) return { handled: false, command: null };
			if ( id === TITLES_NAME_ID || id === TITLES_BUTTON_ID ) {
				if ( !titles || open && tab === "titles" ) {
					close();
					return { handled: true, command: null };
				}
				const shown = open;
				open = true;
				tab = "titles";
				return { handled: true, command: shown ? null : OPEN_REQUEST };
			}
			if ( id === CLOSE_ID ) {
				close();
				return { handled: true, command: null };
			}
			if ( !open ) return { handled: true, command: null };
			if ( id === TAB_ACHIEVEMENTS_ID || id === TAB_TITLES_ID ) {
				tab = id === TAB_TITLES_ID ? "titles" : "achievements";
				return { handled: true, command: null };
			}
			if (
				id === ACHIEVEMENTS_OVERVIEW_ID || id === ACHIEVEMENTS_HALL_ID ||
				id.startsWith( ACHIEVEMENTS_CATEGORY_PREFIX )
			) {
				category = id.startsWith( ACHIEVEMENTS_CATEGORY_PREFIX ) ?
					id.slice( ACHIEVEMENTS_CATEGORY_PREFIX.length ) :
					"";
				hall = id === ACHIEVEMENTS_HALL_ID;
				expanded = "";
				cardScroll = cardScrollMax = 0;
				return { handled: true, command: null };
			}
			if ( id.startsWith( ACHIEVEMENTS_CARD_PREFIX ) ) {
				const group = id.slice( ACHIEVEMENTS_CARD_PREFIX.length );
				expanded = expanded === group ? "" : group;
				return { handled: true, command: null };
			}
			if ( id.startsWith( GROUP_PREFIX ) ) {
				group = id.slice( GROUP_PREFIX.length );
				chosen = scroll = 0;
				return { handled: true, command: null };
			}
			if ( id === REMOVE_ID ) return { handled: true, command: REMOVE_REQUEST };
			if ( id.startsWith( WEAR_PREFIX ) ) {
				const title = idOf( id, WEAR_PREFIX );
				return { handled: true, command: title ? { kind: "titles-wear", id: title } : null };
			}
			if ( id.startsWith( ROW_PREFIX ) ) {
				chosen = idOf( id, ROW_PREFIX );
				return { handled: true, command: null };
			}
			return { handled: false, command: null };
		},
		/*
		================
		wheel

		The mouse wheel over the open window scrolls the tab's list: the
		titles by rows, the Achievements tab's right side by one line of
		pixels (achievements-view.ts). True when the pointer is over the
		window, so the wheel never also zooms the camera behind it.
		================
		*/
		wheel( x: number, y: number, delta: number ): boolean {
			const r = windowRect;
			if ( !open || !r || x < r[0] || y < r[1] || x >= r[0] + r[2] || y >= r[1] + r[3] ) return false;
			if ( tab === "titles" ) {
				scroll = Math.max( 0, Math.min( scrollMax, scroll + Math.sign( delta ) * WHEEL_ROWS ) );
			} else {
				const step = Math.sign( delta ) * ACHIEVEMENTS_WHEEL_STEP;
				cardScroll = Math.max( 0, Math.min( cardScrollMax, cardScroll + step ) );
			}
			return true;
		},
		/*
		================
		escape

		Escape closes the window. True when it was open.
		================
		*/
		escape(): boolean {
			if ( !open ) return false;
			close();
			return true;
		},
		/*
		================
		reconcile

		Follows what the worker publishes: without titles the window closes;
		a chosen title, a group of titles, a category, an opened card or a
		Hall of Fame the catalogue no longer lists is let go (a group goes
		back to Owned). True when something changed.
		================
		*/
		reconcile( titles: TitlesState | null | undefined ): boolean {
			if ( !titles ) {
				if ( !open && !chosen && !category && !hall && !expanded ) return false;
				close();
				return true;
			}
			const page = titles.window;
			if ( !page ) return false;
			let changed = false;
			if ( chosen && !page.titles.some( title => title.id === chosen ) ) {
				chosen = 0;
				changed = true;
			}
			if ( group !== TITLE_GROUP_OWNED && !titleGroups( page ).some( row => row.code === group ) ) {
				group = TITLE_GROUP_OWNED;
				scroll = 0;
				changed = true;
			}
			if ( hall && !hallOfFame( page ).length ) {
				hall = false;
				cardScroll = 0;
				changed = true;
			}
			if ( category && !page.categories.includes( category ) ) {
				category = expanded = "";
				cardScroll = 0;
				changed = true;
			}
			if ( expanded && !page.achievements.some( achievement => achievement.group === expanded ) ) {
				expanded = "";
				changed = true;
			}
			return changed;
		},
		/*
		================
		paint

		The window while it is open: the tabs, then the open tab's body.
		================
		*/
		paint( kit: ClassicMenuKit, titles: TitlesState ) {
			windowRect = null;
			if ( !open ) return;
			const mark = kit.beginWindow();
			const [px, py] = kit.windowOrigin( WINDOW_NAME, [
				Math.max( 0, Math.floor( (kit.w - WIDTH) / 2 ) ),
				Math.max( 0, Math.floor( (kit.h - HEIGHT) / 2 ) ),
				WIDTH,
				HEIGHT
			] );
			kit.windowBox( WINDOW_TITLE, px, py, WIDTH, HEIGHT );
			windowRect = [ px, py, WIDTH, HEIGHT ];
			kit.closeButton( px + WIDTH - 26, py + 10, CLOSE_ID );
			const left = px + INSET, inner = WIDTH - 2 * INSET, top = py + HEAD + TAB_ROW;
			paintTabs( kit, left, py + HEAD );
			const body: UiRect = [ left, top, inner, HEIGHT - HEAD - TAB_ROW - MARGIN ];
			if ( tab === "achievements" ) {
				cardScrollMax = paintAchievements(
					kit,
					titles.window,
					{ category, hall, expanded, scroll: cardScroll },
					body
				);
				cardScroll = Math.min( cardScroll, cardScrollMax );
			} else {
				paintTitlesTab( kit, titles.window, body );
			}
			kit.endWindow( mark, "titles" );
		}
	};
}
