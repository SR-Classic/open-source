/*
===========================================================================

empire-window.ts - how the Empire window is painted

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The painting of the
window empire-hud.ts owns: its frame, its tabs, and under them the
server's line and the purse of Empire coins, and the status list at the
screen's left edge. No state: the HUD says what is open, which tab, what is
chosen, which worker the Workers tab shows and how far its list is
scrolled, and this module draws exactly that with the kit ui.ts lends
(classic-menu-layout.ts ClassicMenuKit).

Where things stand is not decided here. The layouts (empire-window-layout.ts,
empire-roster-layout.ts, empire-send-layout.ts, empire-market-layout.ts,
empire-suit-layout.ts) lay the row of tabs and every tab out as a list of
items with their rectangles, measured with the kit's own font, and this
module paints such a list (paintItems): a text, a button, a framed plate, a
transport's picture, a worker's face, an item of the inventory, a panel, a
rule, a pip, a coloured mark, and a hover item as a region of the pointer,
which the game's tooltip answers (empire-hud.ts tooltip).

	Workers       the town's Fields card, and under it the list of the
	              workers (a plate each: his face, his name and what he
	              does now, and a last plate that hires the next one)
	              beside the card of the chosen worker (his figures, his
	              transport and the next one, his upgrades)
	Send caravan  the worker, the town, the route and the load, the
	              caravan written out, the Send button, and beside them
	              a rough map of every route to the chosen town
	              (empire-route-map.ts) over the world map's overview
	Market        this town's market: its price and stock, the price of
	              the last hours as a chart, and what the other towns pay
	History       the last ended caravans, newest first
	Wanted        the highest bounties on thieves
	Suit          the job suit in the player's inventory: its levels and
	              the wheel with its three turns (empire-suit-layout.ts)

The Market tab is there only where the towns' markets are on, the Wanted
tab only from a server that names the bounties, and the Suit tab only
where the suit levels are on (empireTabs). The
tabs' buttons are as wide as their words and go on in a second row when
one row does not hold them.

Every text is written out in full: a line's box is as wide as its words,
and prose is wrapped. The body is as tall as the tallest tab needs, so the
window keeps its size from tab to tab and whichever worker is chosen.

A transport's picture is the icon of its item, looked up from the path the
state carries at every paint: the worker fills it in when the item's
reference is known, before or after the window opened, and until then the
slot shows the transport's first letter. A worker's face is that picture
in a frame of the worker's own colour, with a badge that names his number
(empire-roster-layout.ts empirePortraitSeat): the client ships no drawn
faces of people.

===========================================================================
*/
import type { EmpireMarks, EmpireState, EmpireTransport } from "@/engine/contracts/empire";
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_FILL as FILL,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_RULE as RULE,
	CLASSIC_MENU_TONES as TONES,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	EMPIRE_STATUS_LEFT,
	EMPIRE_STATUS_PITCH,
	EMPIRE_STATUS_TOP,
	empireStatusLines
} from "@/engine/foundation/ui/empire-layout";
import { EMPIRE_PREFIX, type EmpireInk, type EmpireItem } from "@/engine/foundation/ui/empire-layout-kit";
import { empireMarketTab, empireWantedTab } from "@/engine/foundation/ui/empire-market-layout";
import { empirePortraitSeat, empireWorkersTab } from "@/engine/foundation/ui/empire-roster-layout";
import { empireMapRect, empireRouteMap } from "@/engine/foundation/ui/empire-route-map";
import { EMPIRE_SEND_COLUMN, type EmpireChoice, empireSendColumn } from "@/engine/foundation/ui/empire-send-layout";
import { type EmpireBag, empireSuitShown, empireSuitTab } from "@/engine/foundation/ui/empire-suit-layout";
import { empireFoot, empireHistoryTable, empireTabRow } from "@/engine/foundation/ui/empire-window-layout";
import { iconPath } from "@/engine/foundation/ui/icon";
import { textLines } from "@/engine/foundation/ui/text-lines";
import { type WorldMapLayout, worldMapOverviewTiles } from "@/engine/foundation/ui/world-map";

// The ids of the window's controls and what the Send tab shows are the
// layouts'; the HUD takes them from here.
export { EMPIRE_PREFIX } from "@/engine/foundation/ui/empire-layout-kit";
export {
	EMPIRE_FIELD_HIRE_ID,
	EMPIRE_FIELD_SELL_ID,
	EMPIRE_FIELD_TIP_ID
} from "@/engine/foundation/ui/empire-market-layout";
export { EMPIRE_HIRE_LINE, EMPIRE_ROSTER_PREFIX } from "@/engine/foundation/ui/empire-roster-layout";
export {
	EMPIRE_OPTION_PREFIX,
	EMPIRE_ROUTE_PREFIX,
	EMPIRE_SEND_ID,
	EMPIRE_STARS_PREFIX,
	EMPIRE_WORKER_PREFIX,
	type EmpireChoice,
	empireQuoteAllowed
} from "@/engine/foundation/ui/empire-send-layout";
export {
	EMPIRE_SUIT_LEVEL_PREFIX,
	EMPIRE_SUIT_TIP_PREFIX,
	EMPIRE_WHEEL_PREFIX,
	type EmpireBag
} from "@/engine/foundation/ui/empire-suit-layout";
export {
	EMPIRE_COINS_ID,
	EMPIRE_HIRE_ID,
	EMPIRE_IMPROVE_PREFIX,
	EMPIRE_TAB_PREFIX,
	EMPIRE_TIP_PREFIX,
	EMPIRE_TRACK_ORDER
} from "@/engine/foundation/ui/empire-window-layout";

export const EMPIRE_CLOSE_ID = "empire-close";

// The tabs in their order, with the words on their buttons.
export type EmpireTab = "workers" | "send" | "market" | "history" | "wanted" | "suit";
export const EMPIRE_TABS: readonly { readonly id: EmpireTab; readonly word: string; }[] = [
	{ id: "workers", word: "Workers" },
	{ id: "send", word: "Send caravan" },
	{ id: "market", word: "Market" },
	{ id: "history", word: "History" },
	{ id: "wanted", word: "Wanted" },
	{ id: "suit", word: "Suit" }
];

/*
================
empireTabs

The tabs a state has: the Market tab only where the towns' markets are on,
the Wanted tab only from a server that names the bounties, the Suit tab
only where the suit levels are on.
================
*/
export function empireTabs( empire: EmpireState ): readonly { readonly id: EmpireTab; readonly word: string; }[] {
	return EMPIRE_TABS.filter( row =>
		row.id === "market" ?
			!!empire.market :
			row.id === "wanted" ?
			!!empire.wanted :
			row.id === "suit" ?
			!!empire.suit :
			true
	);
}

// The frame: its width, its place, and the bands above and below the body.
const WIDTH = 900;
const TOP = 70;
const HEAD = 44;
const INSET = 18;
const FOOT = 14;
const LINE_GAP = 4;
// The rule under the row of tabs stands this far over the body.
const TAB_RULE = 7;
const RULE_ROW = 12;
// The server's line keeps this many lines free, so the window does not
// jump when a line comes and goes.
const MESSAGE_LINES = 2;
// The room the screen keeps under the window when the Workers tab's list
// is given its room: a screen 768 high then holds the Fields card and
// eight workers' plates beside a card with four upgrade rows.
const SCREEN_MARGIN = 36;

// The grounds of the layout's panels, a pip not yet bought, and the slot
// of a transport's picture with and without its image.
const HEAD_FILL: UiQuad["color"] = [ 0.13, 0.115, 0.08, 0.95 ];
const INSET_FILL: UiQuad["color"] = [ 0.025, 0.03, 0.025, 0.95 ];
const PLATE_FILL: UiQuad["color"] = [ 0.1, 0.095, 0.075, 1 ];
const PLATE_OFF: UiQuad["color"] = [ 0.06, 0.06, 0.055, 1 ];
const PIP_OFF: UiQuad["color"] = [ 0.2, 0.18, 0.14, 1 ];
const SLOT_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 1 ];
const SLOT_EMPTY: UiQuad["color"] = [ 0.15, 0.14, 0.11, 1 ];
// The colours a worker's face is told by, one per seat
// (empire-roster-layout.ts EMPIRE_PORTRAIT_SEATS): its frame and the badge
// with his number. The badge's figure is dark, and the badge keeps this
// much beside it.
const SEAT_COLORS: readonly UiQuad["color"][] = [
	[ 0.86, 0.68, 0.24, 1 ],
	[ 0.36, 0.62, 0.9, 1 ],
	[ 0.42, 0.78, 0.42, 1 ],
	[ 0.86, 0.4, 0.36, 1 ],
	[ 0.68, 0.5, 0.86, 1 ],
	[ 0.3, 0.78, 0.76, 1 ],
	[ 0.9, 0.56, 0.26, 1 ],
	[ 0.82, 0.82, 0.8, 1 ]
];
const BADGE_INK: UiQuad["color"] = [ 0.05, 0.05, 0.04, 1 ];
const BADGE_PAD = 3;

// The Send tab's map, beside the column of choices.
const COLUMN_GAP = 16;
const MAP_LEAST = 240;
const MAP_GAP = 3;
const MAP_FILL: UiQuad["color"] = [ 0.03, 0.04, 0.035, 1 ];
// Laid over the map's picture so the routes stand out.
const MAP_SHADE: UiQuad["color"] = [ 0, 0, 0, 0.4 ];
const ROUTE_CHOSEN: UiQuad["color"] = [ 1, 0.84, 0.3, 1 ];
const ROUTE_OTHER: UiQuad["color"] = [ 0.82, 0.82, 0.8, 0.9 ];
const TOWN_DOT = 7;
const TOWN_EDGE: UiQuad["color"] = [ 0, 0, 0, 1 ];

const NO_MAP_LINE = "No map of the routes to this town is at hand.";
const MAP_LEGEND = "Gold: the chosen route. Grey: the other routes. Dashed: a ferry.";

// The status list's lines: their height, colour and shadow.
const STATUS_LINE_HEIGHT = 16;
const STATUS_COLOR: UiQuad["color"] = [ 0.93, 0.93, 0.93, 1 ];
const STATUS_SHADOW: UiQuad["color"] = [ 0, 0, 0, 0.75 ];

/*
================
EmpireArt

What ui.ts lends the window's pictures: picture draws an image inside a
clip once it is there and never holds the window back for it (an item's
icon, a tile of the world map), and layout is the world map's layout the
overview tiles are named by. item draws an item of the player's inventory
in a slot as the game draws one, under an id the game's item tooltip
answers. Without it the window draws its own plain shapes alone.
================
*/
export interface EmpireArt {
	readonly picture: ( rect: UiRect, path: string, clip: UiRect ) => void;
	readonly layout?: WorldMapLayout | undefined;
	readonly item?: ( id: string, item: InventoryItem, rect: UiRect ) => void;
}

/*
================
EmpireStatusPen

What the status list is drawn with: the part of the menu kit that writes
text and draws a button, so ui.ts can draw it before any window.
================
*/
export type EmpireStatusPen = Pick<ClassicMenuKit, "measure" | "quads" | "textQuads" | "full" | "button">;

// The Empire button over the caravan lines: its id, its width and how far
// over the first line it stands.
export const EMPIRE_STATUS_BUTTON_ID = EMPIRE_PREFIX + "status";
const STATUS_BUTTON_WIDTH = 56;
const STATUS_BUTTON_RISE = 28;

/*
================
write

One line of text at a place, in full: its box is as wide as its words.
================
*/
function write( kit: EmpireStatusPen, value: string, x: number, y: number, color: UiQuad["color"], height: number ) {
	const r: UiRect = [ x, y, kit.measure( value ) + 2, height ];
	kit.quads.push( ...kit.textQuads( value, r, kit.full, color, { vAlign: 1 } ) );
}

/*
================
box

A framed panel: its edge and its fill.
================
*/
function box( kit: ClassicMenuKit, r: UiRect, fill: UiQuad["color"] = FILL ) {
	kit.rect( r, EDGE );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], fill );
}

/*
================
paintTransport

The picture of a transport in a slot: the item's icon when the client
knows the item and holds its image, over a plain slot with the
transport's first letter, which is what stays when it does not. The path
is read from the transport at every paint, so a picture the worker learns
later appears with the state that brings it.
================
*/
function paintTransport(
	kit: ClassicMenuKit,
	art: EmpireArt | undefined,
	transport: EmpireTransport,
	slot: UiRect,
	edge: UiQuad["color"] = EDGE
) {
	const [x, y, size] = slot;
	kit.rect( [ x - 1, y - 1, size + 2, size + 2 ], edge );
	const path = art ? iconPath( transport.picture ) : null;
	if ( path && art && kit.hasImage( path ) ) {
		kit.rect( slot, SLOT_FILL );
		art.picture( slot, path, slot );
		return;
	}
	// Still asked for while it loads, so it appears when it is there.
	if ( path ) art?.picture( slot, path, slot );
	kit.rect( slot, SLOT_EMPTY );
	kit.quads.push(
		...kit.textQuads( transport.name.slice( 0, 1 ).toUpperCase(), slot, kit.full, DIM, { hAlign: 1, vAlign: 1 } )
	);
}

/*
================
paintPortrait

A worker's face in a slot: his transport's picture in a frame of his
seat's colour, and in the slot's lower right corner a badge of that colour
with his number.
================
*/
function paintPortrait(
	kit: ClassicMenuKit,
	art: EmpireArt | undefined,
	face: { readonly transport: EmpireTransport; readonly number: number; },
	slot: UiRect
) {
	const color = SEAT_COLORS[empirePortraitSeat( face.number )]!, figure = String( face.number );
	paintTransport( kit, art, face.transport, slot, color );
	const wide = Math.min( slot[2], kit.measure( figure ) + 2 * BADGE_PAD ), tall = Math.min( slot[3], kit.lineHeight );
	const badge: UiRect = [ slot[0] + slot[2] + 1 - wide, slot[1] + slot[3] + 1 - tall, wide, tall ];
	kit.rect( badge, color );
	kit.quads.push( ...kit.textQuads( figure, badge, kit.full, BADGE_INK, { hAlign: 1, vAlign: 1 } ) );
}

/*
================
EmpireView

What the HUD has the window paint: the open state, what the Send tab shows
(EmpireChoice), the tab, the worker the player chose on the Workers tab
(his id, 0 for none), the first plate of a workers' list too long for the
screen, and what the Suit tab reads of the player's own (EmpireBag). A tab
the state does not have is shown as the Workers tab.
================
*/
export interface EmpireView {
	readonly empire: EmpireState;
	readonly shown: EmpireChoice;
	readonly tab: EmpireTab;
	readonly picked: number;
	readonly scroll: number;
	readonly bag?: EmpireBag | null | undefined;
}

/*
================
paintBagItem

An item of the player's inventory in a slot: the game's own drawing of it
when ui.ts lends one and the inventory holds an item there, over a plain
empty slot, which is what stays when it does not.
================
*/
function paintBagItem(
	kit: ClassicMenuKit,
	art: EmpireArt | undefined,
	bag: EmpireBag | null | undefined,
	item: { readonly id: string; readonly slot: number; },
	slot: UiRect
) {
	kit.rect( [ slot[0] - 1, slot[1] - 1, slot[2] + 2, slot[3] + 2 ], EDGE );
	const row = bag?.items.find( entry => entry.slot === item.slot );
	kit.rect( slot, row && art?.item ? SLOT_FILL : SLOT_EMPTY );
	if ( row ) art?.item?.( item.id, row, slot );
}

/*
================
inkColor

The colour of one of the layout's inks.
================
*/
function inkColor( kit: ClassicMenuKit, ink: EmpireInk ): UiQuad["color"] {
	if ( ink === "white" ) return kit.white;
	if ( ink === "gold" ) return GOLD;
	if ( ink === "dim" ) return DIM;
	return TONES[ink];
}

/*
================
paintItems

Paints a laid out list (empire-layout-kit.ts EmpireItem) moved by an
offset: the layout stands at the window's own origin, the window where
the player dragged it. bag is the inventory an item of the list is looked
up in.
================
*/
function paintItems(
	kit: ClassicMenuKit,
	art: EmpireArt | undefined,
	items: readonly EmpireItem[],
	offset: readonly [number, number],
	bag?: EmpireBag | null
) {
	for ( const item of items ) {
		const r: UiRect = [ item.rect[0] + offset[0], item.rect[1] + offset[1], item.rect[2], item.rect[3] ];
		if ( item.kind === "text" ) {
			kit.quads.push( ...kit.textQuads( item.value, r, kit.full, inkColor( kit, item.ink ), { vAlign: 1 } ) );
		} else if ( item.kind === "button" ) {
			kit.button( item.id, item.value, r[0], r[1], r[2], item.disabled, item.selected );
		} else if ( item.kind === "choice" ) {
			// A plate too long for a button: pressed like one, its words are
			// the texts that follow it.
			kit.rect( r, item.selected ? GOLD : EDGE );
			kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], item.disabled ? PLATE_OFF : PLATE_FILL );
			kit.controls.push( {
				id: item.id,
				label: item.value,
				kind: "button",
				rect: r,
				disabled: item.disabled,
				selected: item.selected
			} );
		} else if ( item.kind === "picture" ) {
			paintTransport( kit, art, item.transport, r );
		} else if ( item.kind === "portrait" ) {
			paintPortrait( kit, art, item, r );
		} else if ( item.kind === "item" ) {
			paintBagItem( kit, art, bag, item, r );
		} else if ( item.kind === "panel" ) {
			if ( item.ground === "head" ) kit.rect( r, HEAD_FILL );
			else box( kit, r, item.ground === "inset" ? INSET_FILL : FILL );
		} else if ( item.kind === "hover" ) {
			// Nothing to see: the pointer rests here for the tooltip.
			kit.controls.push( { id: item.id, label: item.value, kind: "region", rect: r } );
		} else if ( item.kind === "rule" ) {
			kit.rect( r, RULE );
		} else if ( item.kind === "pip" ) {
			kit.rect( r, item.on ? GOLD : PIP_OFF );
		} else {
			kit.rect( r, inkColor( kit, item.ink ) );
		}
	}
}

/*
================
paintMap

The rough map of every route to the shown town: the world map's
overview under a shade, each route as a line of squares, the chosen
one in gold on top, and the two towns named at its ends. The line over
the panel and the legend under it are wrapped into the map's width, and
the panel takes what they leave.
================
*/
function paintMap(
	kit: ClassicMenuKit,
	art: EmpireArt | undefined,
	view: EmpireView,
	area: UiRect,
	line: number
) {
	const { empire, shown } = view, town = shown.route;
	let top = area[1];
	const lines = ( value: string, color: UiQuad["color"] ) => {
		for ( const text of textLines( value, area[2], kit.measure ) ) {
			write( kit, text, area[0], top, color, line );
			top += line;
		}
	};
	if ( town ) lines( "Routes from " + empire.town + " to " + town.name, GOLD );
	const legend = textLines( MAP_LEGEND, area[2], kit.measure ).length * line;
	const panel: UiRect = [
		area[0],
		top + MAP_GAP,
		area[2],
		area[1] + area[3] - legend - MAP_GAP - (top + MAP_GAP)
	];
	box( kit, panel, MAP_FILL );
	top = panel[1] + panel[3] + MAP_GAP;
	lines( MAP_LEGEND, DIM );
	const inner: UiRect = [ panel[0] + 1, panel[1] + 1, panel[2] - 2, panel[3] - 2 ];
	const map = town ? empireRouteMap( town.options, shown.option?.variant ?? -1, inner ) : null;
	if ( !map || !town ) {
		const none = textLines( NO_MAP_LINE, inner[2] - 8, kit.measure );
		none.forEach( ( text, index ) => {
			const width = kit.measure( text ) + 2;
			write(
				kit,
				text,
				inner[0] + Math.max( 4, (inner[2] - width) / 2 ),
				inner[1] + inner[3] / 2 + (index - none.length / 2) * line,
				DIM,
				line
			);
		} );
		return;
	}
	if ( art ) {
		for ( const tile of worldMapOverviewTiles( map.box, art.layout ) ) {
			art.picture( empireMapRect( map, inner, tile.left, tile.top, tile.side ), tile.path, inner );
		}
		kit.rect( inner, MAP_SHADE );
	}
	for ( const route of map.lines ) {
		for ( const dot of route.dots ) kit.rect( dot, route.chosen ? ROUTE_CHOSEN : ROUTE_OTHER );
	}
	// The two towns: a framed square each, its name above it, or under
	// it where the panel's top is too near.
	const places = [ [ map.start, empire.town ], [ map.end, town.name ] ] as const;
	for ( const [place, name] of places ) {
		const x = Math.round( place[0] ), y = Math.round( place[1] ), half = Math.floor( TOWN_DOT / 2 );
		kit.rect( [ x - half - 1, y - half - 1, TOWN_DOT + 2, TOWN_DOT + 2 ], TOWN_EDGE );
		kit.rect( [ x - half, y - half, TOWN_DOT, TOWN_DOT ], kit.white );
		const width = kit.measure( name ) + 2;
		const nameX = Math.max(
			inner[0] + 3,
			Math.min( inner[0] + inner[2] - width - 3, x - Math.floor( width / 2 ) )
		);
		const nameY = y - half - line - 2 >= inner[1] ? y - half - line - 2 : y + half + 3;
		write( kit, name, nameX + 1, nameY + 1, STATUS_SHADOW, line );
		write( kit, name, nameX, nameY, kit.white, line );
	}
}

/*
================
paintEmpireStatus

The Empire button and, while shown says so, the status list of the player's
caravans under way; nothing while he has none. ui.ts paints it before any
window, so a window covers it.
================
*/
export function paintEmpireStatus( kit: EmpireStatusPen, marks: EmpireMarks | null | undefined, shown: boolean ) {
	const lines = empireStatusLines( marks ?? undefined );
	if ( !lines.length ) return;
	kit.button(
		EMPIRE_STATUS_BUTTON_ID,
		"Empire",
		EMPIRE_STATUS_LEFT,
		EMPIRE_STATUS_TOP - STATUS_BUTTON_RISE,
		STATUS_BUTTON_WIDTH,
		false,
		shown
	);
	if ( !shown ) return;
	lines.forEach( ( value, row ) => {
		const x = EMPIRE_STATUS_LEFT, y = EMPIRE_STATUS_TOP + row * EMPIRE_STATUS_PITCH;
		// A light shadow keeps the words readable on any ground.
		write( kit, value, x + 1, y + 1, STATUS_SHADOW, STATUS_LINE_HEIGHT );
		write( kit, value, x, y, STATUS_COLOR, STATUS_LINE_HEIGHT );
	} );
}

/*
================
paintEmpireWindow

The window of one visit. The row of tabs and every tab are laid out
first, at the window's own origin, so the body is as tall as the tallest
of them; then the shown one is painted where the window stands. Returns
where it was painted, the id of the worker whose card the Workers tab
shows, and the most its list can be scrolled, for the HUD's wheel.
================
*/
export function paintEmpireWindow(
	kit: ClassicMenuKit,
	art: EmpireArt | undefined,
	view: EmpireView
): { readonly rect: UiRect; readonly picked: number; readonly scrollMost: number; } {
	const { empire, shown } = view, tabs = empireTabs( empire );
	const tab = tabs.some( row => row.id === view.tab ) ? view.tab : "workers";
	const inner = WIDTH - 2 * INSET, line = kit.lineHeight + LINE_GAP, pen = { measure: kit.measure, line };
	const tabRow = empireTabRow(
		pen,
		tabs.map( row => ({ id: row.id, word: row.word, selected: row.id === tab }) ),
		[ INSET, HEAD, inner ]
	);
	const foot = ( top: number ) => empireFoot( pen, empire, [ INSET, top, inner ], MESSAGE_LINES );
	const below = RULE_ROW + foot( 0 ).height + FOOT;
	const bodyTop = HEAD + tabRow.height, band = bodyTop + below;
	const workers = empireWorkersTab( pen, empire, {
		body: [ INSET, bodyTop, inner ],
		room: kit.h - TOP - band - SCREEN_MARGIN,
		picked: view.picked,
		scroll: view.scroll
	} );
	const send = empireSendColumn( pen, empire, shown, [ INSET, bodyTop ] );
	const history = empireHistoryTable( pen, empire, [ INSET, bodyTop, inner ] );
	const market = empire.market ? empireMarketTab( pen, empire, empire.market, [ INSET, bodyTop, inner ] ) : null;
	const wanted = empire.wanted ? empireWantedTab( pen, empire.wanted, [ INSET, bodyTop, inner ] ) : null;
	const suit = empire.suit ?
		empireSuitTab( pen, empire.suit, empireSuitShown( empire.suit, view.bag ), empire.coins, [
			INSET,
			bodyTop,
			inner
		] ) :
		null;
	const bodyHeight = Math.max(
		workers.height,
		send.height,
		MAP_LEAST + 3 * line + 2 * MAP_GAP,
		history.height,
		market?.height ?? 0,
		wanted?.height ?? 0,
		suit?.height ?? 0
	);
	const height = band + bodyHeight;
	const mark = kit.beginWindow();
	const [px, py] = kit.windowOrigin( "Empire", [
		Math.max( 0, Math.floor( (kit.w - WIDTH) / 2 ) ),
		Math.max( 0, Math.min( TOP, kit.h - height ) ),
		WIDTH,
		height
	] );
	kit.windowBox( "Empire - " + empire.town, px, py, WIDTH, height );
	kit.closeButton( px + WIDTH - 26, py + 10, EMPIRE_CLOSE_ID );
	const left = px + INSET;
	paintItems( kit, art, tabRow.items, [ px, py ] );
	kit.rect( [ left, py + bodyTop - TAB_RULE, inner, 1 ], RULE );
	if ( tab === "workers" ) {
		paintItems( kit, art, workers.items, [ px, py ] );
	} else if ( tab === "send" ) {
		paintItems( kit, art, send.items, [ px, py ] );
		const mapLeft = left + EMPIRE_SEND_COLUMN + COLUMN_GAP;
		paintMap( kit, art, view, [ mapLeft, py + bodyTop, left + inner - mapLeft, bodyHeight ], line );
	} else if ( tab === "suit" ) {
		paintItems( kit, art, suit?.items ?? [], [ px, py ], view.bag );
	} else {
		paintItems( kit, art, (tab === "market" ? market : tab === "wanted" ? wanted : history)?.items ?? [], [
			px,
			py
		] );
	}
	// The server's line stands under every tab, in its tone, and beside it
	// the purse of Empire coins.
	const footTop = bodyTop + bodyHeight;
	kit.rect( [ left, py + footTop + Math.floor( RULE_ROW / 2 ), inner, 1 ], RULE );
	paintItems( kit, art, foot( footTop + RULE_ROW ).items, [ px, py ] );
	kit.endWindow( mark, "empire" );
	return { rect: [ px, py, WIDTH, height ], picked: workers.shown, scrollMost: workers.scrollMost };
}
