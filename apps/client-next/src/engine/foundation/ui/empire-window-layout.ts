/*
===========================================================================

empire-window-layout.ts - where the Empire window's tabs, workers and history stand

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The pure layout of
the window's row of tabs, the card of one worker and its History tab
(empire-layout-kit.ts says what a layout is; the Workers tab, which shows
the list of the workers beside the card of the chosen one, is
empire-roster-layout.ts, the Send tab empire-send-layout.ts, the Market
tab, the Wanted tab and the Fields card empire-market-layout.ts, the Suit
tab empire-suit-layout.ts).

A column's width is the widest thing in it, so the columns of a card line
up whatever the server names things.

	tabs          one button per tab, as wide as its word needs, side by
	              side; tabs that do not fit one row give up their least
	              width first and go on in the next row only then
	worker card   everything about one worker:
	                head       his face, his name and what he does now
	                Figures    his figures, names and values in two
	                           columns
	                Transport  beside the figures: the animal he leads,
	                           and set apart in a panel the next one: its
	                           picture, its name and the button that buys
	                           it
	                Upgrades   under both, as wide as the card, a row per
	                           track: name, level as pips and in numbers,
	                           what it gives now and next, and the button
	                           that buys the next level
	History       the ended caravans as a table
	foot          under every tab: the server's line, and at its right
	              the account's purse of Empire coins in one line, where
	              the Empire has coins

What a next step changes is not written into the card. An upgrade's row
and the next transport's panel are hover items: the painter makes each a
region of the pointer, and the game's tooltip says the rest for it and for
the button that lies on it (empire-layout.ts, empire-hud.ts tooltip).

The server improves no worker that has a running caravan
(contracts/empire.ts empireWorkerOnRoad). His card greys the button of the
next transport and of every upgrade, and one dim line over the upgrades
says that they wait; the rows and the panel still say what a step would
change.

===========================================================================
*/
import {
	EMPIRE_IMPROVE_TRANSPORT,
	type EmpireCoins,
	type EmpireRecovery,
	type EmpireState,
	type EmpireWorker,
	empireWorkerOnRoad
} from "@/engine/contracts/empire";
import type { UiRect } from "@/engine/contracts/ui";
import {
	EMPIRE_UPGRADES_WAIT_LINE,
	empireHistoryRow,
	empirePurseLine,
	empireTransportOffer,
	empireUpgradeRow,
	empireWorkerFigures,
	empireWorkerStatus
} from "@/engine/foundation/ui/empire-layout";
import {
	EMPIRE_BUTTON_GAP as BUTTON_GAP,
	EMPIRE_BUTTON_HEIGHT as BUTTON_HEIGHT,
	EMPIRE_BUTTON_ROW as BUTTON_ROW,
	EMPIRE_CAPTION_PAD as CAPTION_PAD,
	EMPIRE_CELL_GAP as CELL_GAP,
	type EmpireBlock,
	type EmpireInk,
	type EmpireItem,
	type EmpirePen,
	prose,
	title,
	widest,
	word,
	wrap
} from "@/engine/foundation/ui/empire-layout-kit";

export const EMPIRE_HIRE_ID = "empire-hire";
// The purse's line at the window's foot, a hover item.
export const EMPIRE_COINS_ID = "empire-coins";
// A tab's button: the prefix is followed by the tab. An improve button
// names the worker's id, a colon, and what is improved.
export const EMPIRE_TAB_PREFIX = "empire-tab:";
export const EMPIRE_IMPROVE_PREFIX = "empire-improve:";
// A hover item names its next step as an improve button does.
export const EMPIRE_TIP_PREFIX = "empire-tip:";

// An improve request names a track by its place here plus one
// (contracts/empire.ts EmpireImprovement).
export const EMPIRE_TRACK_ORDER = [ "SPEED", "PROFIT", "ARMOUR", "RECOVERY" ] as const;

// A tab's button is this wide at least, and the row of tabs keeps this
// much under its buttons for its rule.
const TAB_LEAST = 84;
const TAB_FOOT = 6;

// A worker's card.
const CARD_PAD = 12;
const HEAD_PAD = 5;
const BLOCK_GAP = 10;
const COLUMN_GAP = 24;
// The worker's face in the head, the square before his status and the room
// after it.
const FACE = 40;
const MARK = 8;
const MARK_GAP = 6;
const FIGURES_WIDTH = 230;
// The least the transport's column beside the figures may be, the room
// between the animal a worker leads and the next one's panel, and the
// least an upgrade's gain keeps beside its button.
const SECOND_COLUMN_LEAST = 240;
const PANEL_LEAD = 6;
const GAIN_LEAST = 110;
const UPGRADE_ROW = 28;
// The room under the line that says a worker's upgrades wait.
const WAIT_GAP = 4;
// A level's pip and the pitch of a row of them. A track of more than
// PIPS_LARGE levels has smaller pips, so that ten of them leave the gain
// beside them its line; a track of more than PIPS_MOST fills that many in
// proportion.
const PIP = 8;
const PIP_PITCH = 11;
const PIPS_LARGE = 5;
const PIP_SMALL = 6;
const PIP_SMALL_PITCH = 8;
const PIPS_MOST = 10;
const UPGRADE_BUTTON = 190;
const TRANSPORT_BUTTON = 210;
const ICON = 32;
const ICON_GAP = 8;
const PANEL_PAD = 6;
// The room the next transport's words keep beside its button.
const NEXT_WORDS_LEAST = 200;

// The History tab: the caravans listed at most, and the room under the
// head's rule.
const HISTORY_MOST = 15;
const HISTORY_RULE = 2;
const HISTORY_HEAD_GAP = 6;
const HISTORY_COLUMN_GAP = 18;

// The least the server's line keeps beside the purse at the window's foot.
const FOOT_MESSAGE_LEAST = 240;

const NO_UPGRADES_LINE = "This worker has nothing to upgrade.";
const FULL_LINE = "Fully upgraded";
const CURRENT_LINE = "Current transport";
const BEST_LINE = "This is the best transport.";
const NO_HISTORY_LINE = "None of your caravans has ended yet.";

/*
================
EmpireTabPick

A tab as its row is told of it: its id, its word and whether it is shown.
================
*/
export interface EmpireTabPick {
	readonly id: string;
	readonly word: string;
	readonly selected: boolean;
}

/*
================
empireTabRow

The row of tabs at a place, in a width: a button per tab, as wide as its
word needs and TAB_LEAST at least, side by side. Tabs that do not fit one
row that way are only as wide as their words need, so six tabs stand in
the row five stood in. A tab that still does not fit the row starts the
next one, so however many tabs the server's state brings and whatever the
font, none is cut and none lies on another. The height is that of its rows
and the room for the rule under them.
================
*/
export function empireTabRow(
	pen: EmpirePen,
	tabs: readonly EmpireTabPick[],
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [];
	const needs = ( word: string, least: number ) =>
		Math.min( width, Math.max( least, pen.measure( word ) + 2 + CAPTION_PAD ) );
	const row = tabs.reduce( ( sum, tab ) => sum + needs( tab.word, TAB_LEAST ), (tabs.length - 1) * BUTTON_GAP );
	const least = row <= width ? TAB_LEAST : 0;
	let left = x, top = y;
	for ( const tab of tabs ) {
		const wide = needs( tab.word, least );
		if ( left > x && left + wide > x + width ) {
			left = x;
			top += BUTTON_ROW;
		}
		items.push( {
			kind: "button",
			rect: [ left, top, wide, BUTTON_HEIGHT ],
			id: EMPIRE_TAB_PREFIX + tab.id,
			value: tab.word,
			disabled: false,
			selected: tab.selected
		} );
		left += wide + BUTTON_GAP;
	}
	return { items, height: top + BUTTON_ROW + TAB_FOOT - y };
}

/*
================
figuresBlock

A worker's figures: the names in one column, the values in the next. The
block is as wide as its widest row, FIGURES_WIDTH at least. Returns its
width and its bottom.
================
*/
function figuresBlock(
	pen: EmpirePen,
	items: EmpireItem[],
	worker: EmpireCardWorker,
	x: number,
	y: number
): { readonly width: number; readonly bottom: number; } {
	const figures = empireWorkerFigures( worker.row, worker.recovery );
	const labels = widest( pen, figures.map( figure => figure.label ) ) + CELL_GAP;
	const width = Math.max( FIGURES_WIDTH, labels + widest( pen, figures.map( figure => figure.value ) ) );
	let top = title( pen, items, "Figures", [ x, y, width ] );
	for ( const figure of figures ) {
		items.push( word( pen, figure.label, x, top, "dim" ), word( pen, figure.value, x + labels, top, "white" ) );
		top += pen.line;
	}
	return { width, bottom: top };
}

/*
================
pipRun

The pips of a track of so many levels: how many are shown, a pip's side,
the pitch from one to the next, and how wide the run is. Two pips never
touch: the pitch is wider than the side.
================
*/
function pipRun(
	max: number
): { readonly shown: number; readonly side: number; readonly pitch: number; readonly width: number; } {
	const shown = Math.min( max, PIPS_MOST ), large = shown <= PIPS_LARGE;
	const side = large ? PIP : PIP_SMALL, pitch = large ? PIP_PITCH : PIP_SMALL_PITCH;
	return { shown, side, pitch, width: shown ? shown * pitch - (pitch - side) : 0 };
}

/*
================
upgradesBlock

A worker's upgrades, a row per track in five columns: the track, its
level as pips, its level in numbers, what it gives now and next, and the
button that buys the next level. Every column is as wide as its widest
cell, the pips' as the widest run of them (pipRun); the gain takes what is
left and wraps inside it, which makes its row taller. When the buttons
would leave the gain too little, they stand under their rows instead of
beside them. A row with a level left to buy is a hover item as wide as the
block. While the worker has a running caravan every button is greyed, and
a dim line under the title says that the upgrades wait. Returns the
block's bottom.
================
*/
function upgradesBlock(
	pen: EmpirePen,
	items: EmpireItem[],
	worker: EmpireCardWorker,
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, right = x + width, row = worker.row, onRoad = empireWorkerOnRoad( row );
	let top = title( pen, items, "Upgrades", at );
	if ( !row.upgrades.length ) return prose( pen, items, NO_UPGRADES_LINE, [ x, top, width ], "dim" );
	if ( onRoad ) top = prose( pen, items, EMPIRE_UPGRADES_WAIT_LINE, [ x, top, width ], "dim" ) + WAIT_GAP;
	const rows = row.upgrades.map( upgrade => ({
		upgrade,
		words: empireUpgradeRow( upgrade, worker.recovery, worker.purse )
	}) );
	const pipsX = x + widest( pen, rows.map( entry => entry.words.name ) ) + CELL_GAP;
	const levelX = pipsX + Math.max( ...rows.map( entry => pipRun( entry.upgrade.max ).width ) ) + CELL_GAP;
	const gainX = levelX + widest( pen, rows.map( entry => entry.words.level ) ) + CELL_GAP;
	// A price too long for the block's width has a button as wide as the block.
	const buttonWidth = Math.min(
		width,
		Math.max( UPGRADE_BUTTON, widest( pen, rows.map( entry => entry.words.button ?? FULL_LINE ) ) + CAPTION_PAD )
	);
	// The button stands beside the gain while that leaves the gain its
	// room; else the gain takes the row and the button the next one.
	const buttonX = right - buttonWidth, aside = buttonX - CELL_GAP - gainX >= GAIN_LEAST;
	const gainWidth = (aside ? buttonX - CELL_GAP : right) - gainX;
	for ( const { upgrade, words } of rows ) {
		const gain = wrap( pen, words.effect, gainWidth ), ink = words.button ? "white" : "good";
		const tall = gain.length === 1 ? BUTTON_HEIGHT : gain.length * pen.line;
		const buttonTop = aside ? top : top + tall + (UPGRADE_ROW - BUTTON_HEIGHT);
		const under = Math.max( top + tall, buttonTop + BUTTON_HEIGHT );
		const step = row.id + ":" + (EMPIRE_TRACK_ORDER.indexOf( upgrade.track ) + 1);
		if ( words.button ) {
			items.push( {
				kind: "hover",
				rect: [ x, top, width, under - top ],
				id: EMPIRE_TIP_PREFIX + step,
				value: words.name
			} );
		}
		items.push( word( pen, words.name, x, top, "white", BUTTON_HEIGHT ) );
		const { shown, side, pitch } = pipRun( upgrade.max );
		for ( let pip = 0; pip < shown; pip++ ) {
			items.push( {
				kind: "pip",
				rect: [ pipsX + pip * pitch, top + (BUTTON_HEIGHT - side) / 2, side, side ],
				// A track of more levels than pips fills them in proportion.
				on: pip * upgrade.max < upgrade.level * shown
			} );
		}
		items.push( word( pen, words.level, levelX, top, "dim", BUTTON_HEIGHT ) );
		// One line stands centred beside the button; more stand from the row's top.
		if ( gain.length === 1 ) items.push( word( pen, gain[0]!, gainX, top, ink, BUTTON_HEIGHT ) );
		else gain.forEach( ( text, index ) => items.push( word( pen, text, gainX, top + index * pen.line, ink ) ) );
		if ( words.button ) {
			items.push( {
				kind: "button",
				rect: [ buttonX, buttonTop, buttonWidth, BUTTON_HEIGHT ],
				id: EMPIRE_IMPROVE_PREFIX + step,
				value: words.button,
				disabled: onRoad || !words.affordable,
				selected: false
			} );
		} else {
			items.push( word( pen, FULL_LINE, buttonX, buttonTop, "dim", BUTTON_HEIGHT ) );
		}
		top = under + UPGRADE_ROW - BUTTON_HEIGHT;
	}
	return top;
}

/*
================
currentTransport

The animal a worker leads: its picture, its name and what it is. Returns
its bottom.
================
*/
function currentTransport(
	pen: EmpirePen,
	items: EmpireItem[],
	row: EmpireWorker,
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, beside = x + ICON + ICON_GAP;
	items.push( { kind: "picture", rect: [ x, y, ICON, ICON ], transport: row.transport } );
	const under = prose( pen, items, row.transport.name, [ beside, y, width - ICON - ICON_GAP ], "white" );
	return Math.max( y + ICON, prose( pen, items, CURRENT_LINE, [ beside, under, width - ICON - ICON_GAP ], "dim" ) );
}

/*
================
nextTransport

The animal a worker can move up to, set apart in a compact panel: its
picture, its name and the button that buys it, and under the name, when
the worker's upgrades start again with it, the few words that say so.
What it changes is in the tooltip of the panel, which is a hover item. The
button stands beside the name, or under it when its caption is so long
that the name would be squeezed. The button is greyed while the worker
has a running caravan. Without a next animal one line says so. Returns the
bottom.
================
*/
function nextTransport(
	pen: EmpirePen,
	items: EmpireItem[],
	worker: EmpireCardWorker,
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, row = worker.row, offer = empireTransportOffer( row, worker.purse );
	if ( !offer || !row.nextTransport ) return prose( pen, items, BEST_LINE, at, "dim" );
	const panel = items.length, step = row.id + ":" + EMPIRE_IMPROVE_TRANSPORT;
	const top = y + PANEL_PAD, beside = x + PANEL_PAD + ICON + ICON_GAP, right = x + width - PANEL_PAD;
	// The button stands beside the name while that leaves the name its
	// room, and names the animal when it can do so there; a long name is in
	// the line beside it anyway. A button that leaves too little stands
	// under the name, where it has the panel's width: it names the animal
	// there unless that is too long for the panel.
	const needs = ( value: string ) => pen.measure( value ) + 2 + CAPTION_PAD;
	const wide = ( value: string ) => Math.min( right - x - PANEL_PAD, Math.max( TRANSPORT_BUTTON, needs( value ) ) );
	const besideRoom = right - beside - CELL_GAP - NEXT_WORDS_LEAST;
	const short = [ offer.button, offer.shortButton ].find( value => wide( value ) <= besideRoom );
	const aside = short !== undefined;
	const caption = short ?? (needs( offer.button ) <= right - x - PANEL_PAD ? offer.button : offer.shortButton);
	const buttonWidth = wide( caption );
	const room = aside ? right - buttonWidth - CELL_GAP - beside : right - beside;
	items.push( { kind: "picture", rect: [ x + PANEL_PAD, top, ICON, ICON ], transport: row.nextTransport } );
	// The name and, under it, the few words of an animal that starts the
	// upgrades again. One line stands centred beside the picture; more stand
	// one under the other, centred while they are lower than the picture.
	const name = wrap( pen, offer.title, room ), note = offer.note ? wrap( pen, offer.note, room ) : [];
	const stack = (name.length + note.length) * pen.line, words = Math.max( ICON, stack );
	if ( name.length + note.length === 1 ) {
		items.push( word( pen, name[0]!, beside, top, "white", Math.max( ICON, pen.line ) ) );
	} else {
		const from = top + Math.floor( (words - stack) / 2 );
		name.forEach( ( text, index ) => items.push( word( pen, text, beside, from + index * pen.line, "white" ) ) );
		note.forEach( ( text, index ) =>
			items.push( word( pen, text, beside, from + (name.length + index) * pen.line, "warn" ) )
		);
	}
	const height = aside ? words : words + PANEL_PAD + BUTTON_HEIGHT;
	items.push( {
		kind: "button",
		rect: [
			right - buttonWidth,
			aside ? top + Math.floor( (height - BUTTON_HEIGHT) / 2 ) : top + words + PANEL_PAD,
			buttonWidth,
			BUTTON_HEIGHT
		],
		id: EMPIRE_IMPROVE_PREFIX + step,
		value: caption,
		disabled: empireWorkerOnRoad( row ) || !offer.affordable,
		selected: false
	} );
	// The panel lies under what stands on it, and the hover on the panel.
	const ground: UiRect = [ x, y, width, height + 2 * PANEL_PAD ];
	items.splice( panel, 0, { kind: "panel", rect: ground, ground: "inset" }, {
		kind: "hover",
		rect: ground,
		id: EMPIRE_TIP_PREFIX + step,
		value: offer.title
	} );
	return y + height + 2 * PANEL_PAD;
}

/*
================
nextTransportNeed

The least width the next transport's panel must have for its button to
hold its shortest caption whole; nothing for a worker that leads the best
transport.
================
*/
function nextTransportNeed( pen: EmpirePen, worker: EmpireCardWorker ): number {
	const offer = empireTransportOffer( worker.row, worker.purse );
	return offer ? pen.measure( offer.shortButton ) + 2 + CAPTION_PAD + 2 * PANEL_PAD : 0;
}

/*
================
EmpireCardWorker

Whose card is laid out: the worker, how every caravan recovers, which his
recovery is written with (an open window's state is one), and the
account's purse of Empire coins, which says whether a step that costs
coins can be bought; without one nothing is said of coins.
================
*/
export interface EmpireCardWorker {
	readonly row: EmpireWorker;
	readonly recovery: EmpireRecovery;
	readonly purse?: EmpireCoins | null;
}

/*
================
empireWorkerCard

One worker's card at a place, in a width: the head with his face, his name
and under it what he does now; his figures and beside them his transport,
the animal he leads over the next one's panel; and under the taller of the
two, as wide as the card, his upgrades. Figures so wide that the transport
would be squeezed, or the next one's button cut, take the card's width, and
the transport stands under them. The card is as tall as what it holds.
================
*/
export function empireWorkerCard(
	pen: EmpirePen,
	worker: EmpireCardWorker,
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [], row = worker.row;
	const left = x + CARD_PAD, right = x + width - CARD_PAD;
	// The head: the face, and beside it the name over the status behind
	// its mark. The words stand centred beside the face while they are
	// lower than it.
	const status = empireWorkerStatus( row ), ink = status.tone || "white";
	const beside = left + FACE + ICON_GAP, statusX = beside + MARK + MARK_GAP;
	const statusLines = wrap( pen, status.text, right - statusX );
	const words = (1 + statusLines.length) * pen.line, head = 2 * HEAD_PAD + Math.max( FACE, words );
	const faceTop = y + 1 + HEAD_PAD, wordsTop = faceTop + Math.floor( (Math.max( FACE, words ) - words) / 2 );
	items.push(
		{ kind: "panel", rect: [ x + 1, y + 1, width - 2, head ], ground: "head" },
		{ kind: "portrait", rect: [ left, faceTop, FACE, FACE ], transport: row.transport, number: row.number },
		word( pen, "Worker " + row.number, beside, wordsTop, "gold" ),
		{
			kind: "mark",
			rect: [ beside, wordsTop + pen.line + Math.floor( (pen.line - MARK) / 2 ), MARK, MARK ],
			ink
		}
	);
	statusLines.forEach( ( text, index ) =>
		items.push( word( pen, text, statusX, wordsTop + (1 + index) * pen.line, ink ) )
	);
	// The figures and, beside them, the transport.
	const blocks = y + 1 + head + BLOCK_GAP;
	const figures = figuresBlock( pen, items, worker, left, blocks );
	const columns = right - (left + figures.width + COLUMN_GAP) >=
		Math.max( SECOND_COLUMN_LEAST, nextTransportNeed( pen, worker ) );
	const second = columns ? left + figures.width + COLUMN_GAP : left;
	const transport = title( pen, items, "Transport", [
		second,
		columns ? blocks : figures.bottom + BLOCK_GAP,
		right - second
	] );
	const current = currentTransport( pen, items, row, [ second, transport, right - second ] );
	const next = nextTransport( pen, items, worker, [ second, current + PANEL_LEAD, right - second ] );
	// The upgrades, under the taller of the two.
	const bottom = upgradesBlock( pen, items, worker, [
		left,
		Math.max( figures.bottom, next ) + BLOCK_GAP,
		right - left
	] ) + CARD_PAD;
	return {
		items: [ { kind: "panel", rect: [ x, y, width, bottom - y ], ground: "card" }, ...items ],
		height: bottom - y
	};
}

// ============================================================================

/*
================
empireHistoryTable

The History tab at a place, in a width: the last ended caravans, newest
first, in five columns. When it ended, its load, how it ended and its gold
are as wide as their widest cell; the route takes what is left and wraps
inside it, which makes its row taller. The gold stands against the right
edge, an arrival's in green and a robbery's loss in red. The table keeps
the room of HISTORY_MOST one-line rows at least, so the window does not
grow with the list.
================
*/
export function empireHistoryTable(
	pen: EmpirePen,
	empire: EmpireState,
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, right = x + width, items: EmpireItem[] = [];
	const rows = empire.history.slice( 0, HISTORY_MOST ).map( empireHistoryRow );
	const wayX = x + widest( pen, [ "Ended", ...rows.map( row => row.when ) ] ) + HISTORY_COLUMN_GAP;
	const goldWidth = widest( pen, [ "Gold", ...rows.map( row => row.gold ) ] );
	const outcomeX = right - goldWidth - HISTORY_COLUMN_GAP -
		widest( pen, [ "Outcome", ...rows.map( row => row.outcome ) ] );
	const loadX = outcomeX - HISTORY_COLUMN_GAP - widest( pen, [ "Load", ...rows.map( row => row.load ) ] );
	const wayWidth = loadX - HISTORY_COLUMN_GAP - wayX;
	const gold = ( value: string, top: number, ink: EmpireInk ) =>
		word( pen, value, right - pen.measure( value ) - 2, top, ink );
	items.push(
		word( pen, "Ended", x, y, "dim" ),
		word( pen, "Route", wayX, y, "dim" ),
		word( pen, "Load", loadX, y, "dim" ),
		word( pen, "Outcome", outcomeX, y, "dim" ),
		gold( "Gold", y, "dim" ),
		{ kind: "rule", rect: [ x, y + pen.line + HISTORY_RULE, width, 1 ] }
	);
	let top = y + pen.line + HISTORY_HEAD_GAP;
	const least = top + HISTORY_MOST * pen.line;
	if ( !rows.length ) top = prose( pen, items, NO_HISTORY_LINE, [ x, top, width ], "dim" );
	for ( const row of rows ) {
		items.push(
			word( pen, row.when, x, top, "dim" ),
			word( pen, row.load, loadX, top, "white" ),
			word( pen, row.outcome, outcomeX, top, row.tone ),
			gold( row.gold, top, row.tone )
		);
		top = prose( pen, items, row.way, [ wayX, top, wayWidth ], "white" );
	}
	return { items, height: Math.max( least, top ) - y };
}

// ============================================================================

/*
================
empireFoot

The window's foot at a place, in a width: the server's line in its tone,
wrapped, and against the right edge the purse of Empire coins in one
line, where the Empire has coins. The purse is a hover item, so the game's
tooltip says how coins are earned; the server's line wraps into what the
purse leaves. A purse so long that it leaves the server's line less than
FOOT_MESSAGE_LEAST takes the foot's width, wrapped, and the server's line
stands under it. The foot keeps the room of so many lines at least, so the
window does not jump when a line comes and goes.
================
*/
export function empireFoot(
	pen: EmpirePen,
	empire: Pick<EmpireState, "message" | "tone" | "coins">,
	at: readonly [number, number, number],
	lines: number
): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [];
	let room = width, top = y;
	if ( empire.coins ) {
		const value = empirePurseLine( empire.coins ), wide = pen.measure( value ) + 2;
		const hover = items.length;
		let ground: UiRect;
		if ( width - wide - CELL_GAP >= FOOT_MESSAGE_LEAST ) {
			ground = [ x + width - wide, y, wide, pen.line ];
			items.push( word( pen, value, ground[0], y, "gold" ) );
			room = width - wide - CELL_GAP;
		} else {
			top = prose( pen, items, value, at, "gold" );
			ground = [ x, y, width, top - y ];
		}
		items.splice( hover, 0, { kind: "hover", rect: ground, id: EMPIRE_COINS_ID, value: "Empire coins" } );
	}
	const under = empire.message ? prose( pen, items, empire.message, [ x, top, room ], empire.tone || "white" ) : top;
	return { items, height: Math.max( lines * pen.line, under - y ) };
}
