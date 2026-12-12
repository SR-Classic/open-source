/*
===========================================================================

empire-market-layout.ts - the Empire's economy: its words and where they stand

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE and its markets). What
the towns' markets added to the Empire window, as pure words and as pure
layouts (empire-layout-kit.ts says what a layout is):

	Market tab    this town's market at a glance: what it asks for its own
	              goods now, in percent of the normal price and in one word
	              (normal, dear, very dear), its stock, a chart of the
	              price over the last hours, and beside them the table of
	              what every other town pays for this town's goods now,
	              best first; under both the rule in one sentence
	Wanted tab    the highest bounties on thieves, ranked, and the rule
	Fields card   on the Workers tab: the reader's field workers in this
	              town, what they produce and have in store, with a gauge
	              of the store, what the town's market buys of it now, and
	              the two buttons that sell it and hire the next field
	              worker

A factor is written as a percentage of the normal price: the wire's 1120
reads "112%". The chart is a step line, one step per hour and the last one
now, between gridlines named in percent; it never starts at zero, so a
price that moved a little still shows its way.

What a sale brings is the server's figure (EmpireField sells and gold):
the card works out neither, so its button never names a sum the server
would not pay.

Every text is written out in full.

===========================================================================
*/
import {
	EMPIRE_FACTOR_BASE,
	type EmpireBounty,
	type EmpireField,
	type EmpireMarket,
	type EmpireState
} from "@/engine/contracts/empire";
import { empireFactor, empireGold, empireNote, empirePrice, empireTip } from "@/engine/foundation/ui/empire-layout";
import {
	EMPIRE_BUTTON_GAP as BUTTON_GAP,
	EMPIRE_BUTTON_HEIGHT as BUTTON_HEIGHT,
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
import type { UiRect } from "@/engine/contracts/ui";
import type { TooltipRow } from "@/engine/foundation/ui/tooltip-rows";

// The two buttons of the Fields card, and the card itself, a hover item.
export const EMPIRE_FIELD_SELL_ID = "empire-field-sell";
export const EMPIRE_FIELD_HIRE_ID = "empire-field-hire";
export const EMPIRE_FIELD_TIP_ID = "empire-field-tip";

export const EMPIRE_MARKET_RULE =
	"A town asks more for its goods the more of them are bought, and pays less for goods it was brought much of lately.";
export const EMPIRE_WANTED_RULE =
	"A thief who sells stolen goods gets a bounty on his head. It never expires. A hunter who kills him takes all of it.";
export const EMPIRE_NOBODY_WANTED_LINE = "Nobody has a bounty on his head.";
export const EMPIRE_BEST_PRICE = "best price now";
// What the Fields card says of a market that buys less than is in store.
const MARKET_LATER_LINE = "it takes more once traders have bought.";
export const EMPIRE_MARKET_FULL_LINE = "The market is full. It takes more once traders have bought.";
export const EMPIRE_STORE_EMPTY_LINE = "Nothing in store yet.";
export const EMPIRE_STORE_FULL_LINE = "The store is full. Nothing more is produced until you sell.";
const SELL_CAPTION = "Sell to market";

const NO_SALES_LINE = "No other town buys these goods right now.";

// A buying factor from here on is dear, and from here on very dear, in
// tenths of a percent of the normal price: 5% and 30% over it.
const DEAR_FROM = 1050;
const VERY_DEAR_FROM = 1300;

// The Market tab: the room between its two columns and under a block.
const COLUMN_GAP = 24;
const BLOCK_GAP = 10;
// The square before the price's state and the room around it.
const MARK = 8;
const MARK_LEAD = 12;
const MARK_GAP = 6;
// The chart: its panel's padding, the room between the axis' names and
// the plot, the least height of the plot, the step line's thickness, the
// step of the axis' ends (10%) and the least its top is (110%).
const CHART_PAD = 6;
const AXIS_GAP = 6;
const PLOT_LEAST = 84;
const PLOT_LINES = 5;
const STEP_LINE = 2;
const AXIS_STEP = 100;
const AXIS_TOP_LEAST = 1100;
const AXIS_LABEL_LEAD = 2;
// A table's head: the rule under it and the room under the rule.
const HEAD_RULE = 2;
const HEAD_GAP = 6;

// The Fields card.
const FIELD_PAD = 10;
// The least and the most its first column is, and the least its second.
const FIRST_LEAST = 240;
const FIRST_MOST = 360;
const WORDS_LEAST = 320;
const GAUGE_WIDTH = 90;
const GAUGE_HEIGHT = 8;
const GAUGE_LEAD = 4;
const SELL_BUTTON = 150;
const BUTTON_LEAD = 6;

/*
================
EmpirePriceState

What a town asks for its goods in one word, and the tone of the word.
================
*/
export interface EmpirePriceState {
	readonly word: "normal" | "dear" | "very dear";
	readonly ink: "good" | "warn" | "bad";
}

/*
================
empirePriceState

A buying factor in one word: normal up to 5% over the normal price, dear
up to 30% over it, very dear from there.
================
*/
export function empirePriceState( buy: number ): EmpirePriceState {
	if ( buy >= VERY_DEAR_FROM ) return { word: "very dear", ink: "bad" };
	if ( buy >= DEAR_FROM ) return { word: "dear", ink: "warn" };
	return { word: "normal", ink: "good" };
}

/*
================
empirePriceLine, empireStockLine

"Price of Jangan's goods now: 112% of normal", "Stock: 64% of normal".
================
*/
export function empirePriceLine( town: string, market: Pick<EmpireMarket, "buy"> ): string {
	return "Price of " + town + "'s goods now: " + empireFactor( market.buy ) + " of normal";
}
export function empireStockLine( market: Pick<EmpireMarket, "stock"> ): string {
	return "Stock: " + empireGold( market.stock ) + "% of normal";
}

/*
================
EmpireSaleRow

One town of the table of sales: its name, what it pays in percent of the
normal price, and whether it is the one that pays best now.
================
*/
export interface EmpireSaleRow {
	readonly name: string;
	readonly pays: string;
	readonly best: boolean;
}

/*
================
empireSaleRows

What every other town pays for this town's goods now, best first. Towns
that pay the same keep the server's order, and only the first is the best.
================
*/
export function empireSaleRows( market: Pick<EmpireMarket, "sells"> ): EmpireSaleRow[] {
	return [ ...market.sells ].sort( ( a, b ) => b.factor - a.factor ).map( ( sale, index ) => ({
		name: sale.name,
		pays: empireFactor( sale.factor ),
		best: index === 0
	}) );
}

/*
================
EmpireChart

The price chart's figures: its points, oldest first and the last one now,
the ends of its axis in tenths of a percent, the three values the axis
names, top first, and how many hours ago the first point was.
================
*/
export interface EmpireChart {
	readonly points: readonly number[];
	readonly low: number;
	readonly high: number;
	readonly ticks: readonly number[];
	readonly hours: number;
}

/*
================
empireChart

The chart of a market: the buying factor at the start of each of the last
hours and, as the last point, the one now. The axis ends on whole tens of
percent around every point, never above the normal price at its lower end
and at 110% at least at its upper one.
================
*/
export function empireChart( market: Pick<EmpireMarket, "buy" | "history"> ): EmpireChart {
	const points = [ ...market.history, market.buy ];
	const low = Math.min( EMPIRE_FACTOR_BASE, Math.floor( Math.min( ...points ) / AXIS_STEP ) * AXIS_STEP );
	const high = Math.max( AXIS_TOP_LEAST, Math.ceil( Math.max( ...points ) / AXIS_STEP ) * AXIS_STEP );
	return { points, low, high, ticks: [ high, (high + low) / 2, low ], hours: market.history.length };
}

/*
================
empireWantedRows

The bounties as their table says them: the rank, the thief and the gold
on his head: "1.", "Thief", "35,000 gold".
================
*/
export function empireWantedRows(
	wanted: readonly EmpireBounty[]
): { readonly rank: string; readonly name: string; readonly gold: string; }[] {
	return wanted.map( ( bounty, index ) => ({
		rank: index + 1 + ".",
		name: bounty.name,
		gold: empireGold( bounty.gold ) + " gold"
	}) );
}

/*
================
EmpireFieldWords

The Fields card in words, in the order of the chain it explains: workers,
goods, market, gold. Its title, what the workers produce, what is in store
and how full the store is (0 to 1), what the market buys of it now, the
caption of the button that sells it and whether there is anything to sell,
the warning of a full store, and the caption of the button that hires the
next field worker, null when there is none to hire.
================
*/
export interface EmpireFieldWords {
	readonly title: string;
	readonly produce: string;
	readonly store: string;
	readonly filled: number;
	readonly market: string;
	readonly sell: string;
	readonly sellable: boolean;
	readonly full: string | null;
	readonly hire: string | null;
}

/*
================
empireFieldMarket

What the town's market buys of the store now, written out: "The market
buys 900 now at 2,192 gold each." The market buys what it has room for and
no more (the server's figure, EmpireField sells); a store larger than that
says how much of it is bought, and a full market that it buys nothing.
================
*/
export function empireFieldMarket( field: EmpireField ): string {
	if ( field.stored <= 0 ) return EMPIRE_STORE_EMPTY_LINE;
	if ( field.sells <= 0 ) return EMPIRE_MARKET_FULL_LINE;
	const buys = "The market buys " + empireGold( field.sells ),
		each = " now at " + empireGold( field.pay ) + " gold each";
	return field.sells < field.stored ? buys + " of them" + each + "; " + MARKET_LATER_LINE : buys + each + ".";
}

/*
================
empireFieldWords

"Field workers  2 / 3", "They produce Jangan trade goods: 200 per hour.",
"In store: 900 of 1,600", what the market buys, "Sell to market
+1,972,800 gold" and "Hire field worker 3: 8,000,000 gold". The gold is
the server's (EmpireField gold), not worked out here.
================
*/
export function empireFieldWords( field: EmpireField ): EmpireFieldWords {
	const full = field.capacity > 0 && field.stored >= field.capacity, sellable = field.sells > 0;
	return {
		title: "Field workers  " + field.workers + " / " + field.max,
		produce: field.workers > 0 ?
			"They produce " + field.goods + ": " + empireGold( field.perHour ) + " per hour." :
			"You have no field worker here yet. Field workers produce " + field.goods + ".",
		store: "In store: " + empireGold( field.stored ) + " of " + empireGold( field.capacity ),
		filled: field.capacity > 0 ? Math.max( 0, Math.min( 1, field.stored / field.capacity ) ) : 0,
		market: empireFieldMarket( field ),
		sell: sellable ? SELL_CAPTION + "  +" + empireGold( field.gold ) + " gold" : SELL_CAPTION,
		sellable,
		full: full ? EMPIRE_STORE_FULL_LINE : null,
		hire: field.hireCost > 0 && field.workers < field.max ?
			"Hire field worker " + (field.workers + 1) + ": " + empireGold( field.hireCost ) + " gold" :
			null
	};
}

/*
================
empireFieldTooltip

The tooltip of the button that hires the next field worker: what a field
worker does, that he never leaves the town, and his price. Null when
there is none to hire.
================
*/
export function empireFieldTooltip( town: string, field: EmpireField ): TooltipRow[] | null {
	if ( field.hireCost <= 0 || field.workers >= field.max ) return null;
	return empireTip(
		"Field worker " + (field.workers + 1),
		[
			"Grows the goods of " + town + " into your store.",
			"Never leaves the town and leads no caravan.",
			"You sell what is in store at this board.",
			"The market pays for every piece it buys."
		],
		empirePrice( field.hireCost )
	);
}

/*
================
empireFieldStoreTooltip

The tooltip of the Fields card and of the button that sells its store:
what field workers do and what a sale does to the town's market.
================
*/
export function empireFieldStoreTooltip(): TooltipRow[] {
	return empireNote( "Field workers", [
		"Field workers grow this town's trade goods by themselves, also while you are offline.",
		"You sell what is in store to the town's market; the market's stock grows and its price for traders falls."
	] );
}

// ============================================================================

/*
================
priceChart

The chart of the price at a place, in a width: an inset panel, three
gridlines named in percent at its left, and the step line, one step per
point, the last one (now) in white. Under the panel stand how long ago
the line starts and the word now. Returns the bottom.
================
*/
function priceChart(
	pen: EmpirePen,
	items: EmpireItem[],
	market: EmpireMarket,
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, chart = empireChart( market );
	const names = chart.ticks.map( empireFactor );
	const plotHeight = Math.max( PLOT_LEAST, PLOT_LINES * pen.line ), edge = CHART_PAD + Math.ceil( pen.line / 2 );
	const gutter = widest( pen, names ) + AXIS_GAP;
	const plotX = x + CHART_PAD + gutter, plotWidth = x + width - CHART_PAD - plotX, plotTop = y + edge;
	const height = plotHeight + 2 * edge;
	const level = ( factor: number ) =>
		plotTop + Math.round( (chart.high - factor) / (chart.high - chart.low) * plotHeight );
	items.push( { kind: "panel", rect: [ x, y, width, height ], ground: "inset" } );
	chart.ticks.forEach( ( tick, index ) => {
		const name = names[index]!, line = level( tick );
		items.push(
			{ kind: "rule", rect: [ plotX, line, plotWidth, 1 ] },
			word( pen, name, plotX - AXIS_GAP - pen.measure( name ) - 2, line - Math.floor( pen.line / 2 ), "dim" )
		);
	} );
	// One step per point; a riser joins a step to the one before it.
	const count = chart.points.length, edgeOf = ( index: number ) => plotX + Math.floor( index * plotWidth / count );
	chart.points.forEach( ( point, index ) => {
		const left = edgeOf( index ), top = level( point ) - STEP_LINE / 2;
		const ink: EmpireInk = index === count - 1 ? "white" : "gold";
		if ( index > 0 ) {
			const before = level( chart.points[index - 1]! ) - STEP_LINE / 2;
			items.push( {
				kind: "mark",
				rect: [ left, Math.min( before, top ), STEP_LINE, Math.abs( before - top ) + STEP_LINE ],
				ink: "gold"
			} );
		}
		items.push( { kind: "mark", rect: [ left, top, edgeOf( index + 1 ) - left, STEP_LINE ], ink } );
	} );
	// Under the plot: where the line starts, and now at its end. The start
	// is named only while both have their room.
	const under = y + height + AXIS_LABEL_LEAD, start = chart.hours + " h ago", now = "now";
	const nowX = plotX + plotWidth - pen.measure( now ) - 2;
	if ( chart.hours > 0 && plotX + pen.measure( start ) + 2 + CELL_GAP <= nowX ) {
		items.push( word( pen, start, plotX, under, "dim" ) );
	}
	items.push( word( pen, now, nowX, under, "white" ) );
	return under + pen.line;
}

/*
================
salesTable

What every other town pays for this town's goods now, at a place, in a
width: a row per town, best first, in three columns. What it pays and the
words that mark the best are as wide as their widest cell; the town takes
what is left and wraps inside it, which makes its row taller. Returns the
bottom.
================
*/
function salesTable(
	pen: EmpirePen,
	items: EmpireItem[],
	empire: EmpireState,
	market: EmpireMarket,
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, rows = empireSaleRows( market );
	let top = title( pen, items, "Where " + empire.town + "'s goods sell now", at );
	if ( !rows.length ) return prose( pen, items, NO_SALES_LINE, [ x, top, width ], "dim" );
	const noteX = x + width - widest( pen, [ EMPIRE_BEST_PRICE ] );
	const paysWidth = widest( pen, [ "Pays", ...rows.map( row => row.pays ) ] );
	const paysX = noteX - CELL_GAP - paysWidth, nameWidth = paysX - CELL_GAP - x;
	const pays = ( value: string, ink: EmpireInk ) =>
		word( pen, value, paysX + paysWidth - pen.measure( value ) - 2, top, ink );
	items.push( word( pen, "Town", x, top, "dim" ), pays( "Pays", "dim" ), {
		kind: "rule",
		rect: [ x, top + pen.line + HEAD_RULE, width, 1 ]
	} );
	top += pen.line + HEAD_GAP;
	for ( const row of rows ) {
		items.push( pays( row.pays, row.best ? "good" : "white" ) );
		if ( row.best ) items.push( word( pen, EMPIRE_BEST_PRICE, noteX, top, "good" ) );
		top = prose( pen, items, row.name, [ x, top, nameWidth ], "white" );
	}
	return top;
}

/*
================
empireMarketTab

The Market tab at a place, in a width. Left: the price now with its state
in one word behind a square of the state's tone, the stock, and the chart
of the last hours. Right: the table of what the other towns pay. Under
both, across the width, the rule in one sentence.
================
*/
export function empireMarketTab(
	pen: EmpirePen,
	empire: EmpireState,
	market: EmpireMarket,
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [];
	const column = Math.floor( (width - COLUMN_GAP) / 2 ), second = x + column + COLUMN_GAP;
	let top = title( pen, items, "Market of " + empire.town, [ x, y, column ] );
	// The price, and behind its last line the state when it has the room
	// there; else the state stands on a line of its own.
	const price = wrap( pen, empirePriceLine( empire.town, market ), column ), state = empirePriceState( market.buy );
	price.forEach( ( text, index ) => items.push( word( pen, text, x, top + index * pen.line, "white" ) ) );
	const tail = pen.measure( price[price.length - 1]! ) + 2 + MARK_LEAD;
	const beside = tail + MARK + MARK_GAP + pen.measure( state.word ) + 2 <= column;
	const stateX = beside ? x + tail : x, stateY = top + (price.length - (beside ? 1 : 0)) * pen.line;
	items.push(
		{ kind: "mark", rect: [ stateX, stateY + Math.floor( (pen.line - MARK) / 2 ), MARK, MARK ], ink: state.ink },
		word( pen, state.word, stateX + MARK + MARK_GAP, stateY, state.ink )
	);
	top = stateY + pen.line;
	top = prose( pen, items, empireStockLine( market ), [ x, top, column ], "white" ) + BLOCK_GAP;
	const hours = market.history.length;
	const heading = hours > 1 ? "Price over the last " + hours + " hours" : "Price now";
	top = priceChart( pen, items, market, [ x, title( pen, items, heading, [ x, top, column ] ), column ] );
	const sales = salesTable( pen, items, empire, market, [ second, y, x + width - second ] );
	const rule = Math.max( top, sales ) + BLOCK_GAP;
	return { items, height: prose( pen, items, EMPIRE_MARKET_RULE, [ x, rule, width ], "dim" ) - y };
}

/*
================
empireWantedTab

The Wanted tab at a place, in a width: the highest bounties as a table of
rank, thief and gold, highest first, the gold against the right edge; the
thief's name takes what is left and wraps inside it. Under the table the
rule, written out. With nobody wanted one line says so.
================
*/
export function empireWantedTab(
	pen: EmpirePen,
	wanted: readonly EmpireBounty[],
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, right = x + width, items: EmpireItem[] = [], rows = empireWantedRows( wanted );
	let top = title( pen, items, "Wanted thieves", at );
	if ( !rows.length ) {
		top = prose( pen, items, EMPIRE_NOBODY_WANTED_LINE, [ x, top, width ], "dim" );
	} else {
		const nameX = x + widest( pen, rows.map( row => row.rank ) ) + CELL_GAP;
		const goldWidth = widest( pen, [ "Bounty", ...rows.map( row => row.gold ) ] );
		const nameWidth = right - goldWidth - CELL_GAP - nameX;
		const gold = ( value: string, ink: EmpireInk ) =>
			word( pen, value, right - pen.measure( value ) - 2, top, ink );
		items.push( word( pen, "Thief", nameX, top, "dim" ), gold( "Bounty", "dim" ), {
			kind: "rule",
			rect: [ x, top + pen.line + HEAD_RULE, width, 1 ]
		} );
		top += pen.line + HEAD_GAP;
		for ( const row of rows ) {
			items.push( word( pen, row.rank, x, top, "dim" ), gold( row.gold, "gold" ) );
			top = prose( pen, items, row.name, [ nameX, top, nameWidth ], "white" );
		}
	}
	return { items, height: prose( pen, items, EMPIRE_WANTED_RULE, [ x, top + BLOCK_GAP, width ], "dim" ) - y };
}

// ============================================================================

/*
================
empireFieldCard

The Fields card at a place, in a width, kept low so the workers' cards
keep their room. It reads as the chain it explains. At the left its title,
what the workers produce and what is in store, with the gauge of the store
behind that line; at the right what the market buys now, the warning of a
full store, and the two buttons: the sale, which names its gold, and the
next field worker. Words so wide that the market's sentence would be
squeezed, or a button cut, take the card's width, and the sentence stands
under them. The
buttons stand side by side while both fit, else one under the other. A
sale there is none of to make has its button greyed, and the sentence over
it says why. The card is a hover item, so the game's tooltip says what
field workers are; the buttons lie over it.
================
*/
export function empireFieldCard(
	pen: EmpirePen,
	field: EmpireField,
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [], words = empireFieldWords( field );
	const left = x + FIELD_PAD, right = x + width - FIELD_PAD, body = y + FIELD_PAD;
	// The first column is as wide as its widest line and the gauge behind
	// the store's, inside its bounds; a longer line wraps.
	const storeWide = pen.measure( words.store ) + 2 + CELL_GAP + GAUGE_WIDTH;
	const wanted = Math.min(
		FIRST_MOST,
		Math.max( FIRST_LEAST, widest( pen, [ words.title, words.produce ] ), storeWide )
	);
	// The second column holds the market's sentence and either button whole.
	const sellNeed = Math.max( SELL_BUTTON, pen.measure( words.sell ) + 2 + CAPTION_PAD );
	const hireNeed = words.hire ? pen.measure( words.hire ) + 2 + CAPTION_PAD : 0;
	const columns = right - (left + wanted + COLUMN_GAP) >= Math.max( WORDS_LEAST, sellNeed, hireNeed );
	const first = columns ? wanted : right - left;
	let top = prose( pen, items, words.title, [ left, body, first ], "gold" );
	top = prose( pen, items, words.produce, [ left, top, first ], "white" );
	// What is in store, and behind it the gauge. A line too long for the
	// column wraps, and the gauge then stands under it.
	const last = top;
	top = prose( pen, items, words.store, [ left, top, first ], "white" );
	const behind = top - last === pen.line && storeWide <= first;
	const gaugeWidth = Math.min( GAUGE_WIDTH, first );
	const gaugeX = behind ? left + storeWide - GAUGE_WIDTH : left;
	const gaugeY = behind ? last + Math.floor( (pen.line - GAUGE_HEIGHT) / 2 ) : top + GAUGE_LEAD;
	const fill = Math.round( (gaugeWidth - 2) * words.filled );
	items.push( { kind: "panel", rect: [ gaugeX, gaugeY, gaugeWidth, GAUGE_HEIGHT ], ground: "inset" } );
	if ( fill > 0 ) {
		items.push( {
			kind: "mark",
			rect: [ gaugeX + 1, gaugeY + 1, fill, GAUGE_HEIGHT - 2 ],
			ink: words.full ? "warn" : "gold"
		} );
	}
	if ( !behind ) top = gaugeY + GAUGE_HEIGHT;
	const storeBottom = top;
	// What the market buys, and the buttons under it.
	const second = columns ? left + first + COLUMN_GAP : left, room = right - second;
	top = prose( pen, items, words.market, [ second, columns ? body : storeBottom + BLOCK_GAP, room ], "white" );
	if ( words.full ) top = prose( pen, items, words.full, [ second, top, room ], "warn" );
	top += BUTTON_LEAD;
	const sellWidth = Math.min( room, sellNeed );
	items.push( {
		kind: "button",
		rect: [ second, top, sellWidth, BUTTON_HEIGHT ],
		id: EMPIRE_FIELD_SELL_ID,
		value: words.sell,
		disabled: !words.sellable,
		selected: false
	} );
	if ( words.hire ) {
		const aside = sellWidth + BUTTON_GAP + hireNeed <= room;
		if ( !aside ) top += BUTTON_HEIGHT + BUTTON_LEAD;
		items.push( {
			kind: "button",
			rect: [ aside ? second + sellWidth + BUTTON_GAP : second, top, Math.min( hireNeed, room ), BUTTON_HEIGHT ],
			id: EMPIRE_FIELD_HIRE_ID,
			value: words.hire,
			disabled: false,
			selected: false
		} );
	}
	const height = Math.max( storeBottom, top + BUTTON_HEIGHT ) + FIELD_PAD - y;
	const ground: UiRect = [ x, y, width, height ];
	return {
		items: [
			{ kind: "panel", rect: ground, ground: "card" },
			{ kind: "hover", rect: ground, id: EMPIRE_FIELD_TIP_ID, value: "Field workers" },
			...items
		],
		height
	};
}
