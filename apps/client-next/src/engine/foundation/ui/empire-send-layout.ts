/*
===========================================================================

empire-send-layout.ts - where everything on the Empire window's Send tab stands

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The pure layout of
the Send tab's column (empire-layout-kit.ts says what a layout is): who
leads, where to, on which route, how large a load, the caravan written out
and the Send button. The map beside the column is the painter's
(empire-window.ts, empire-route-map.ts).

A worker that is under way, or stands with his transport in another town,
is listed greyed with the reason in his button's words and cannot be
chosen. Where the towns' markets move the prices, every destination says
what it pays for this town's goods now, one line under the towns names
the best of them, and the payout is written as an expected one.

A group of choices is a row of buttons while every caption fits one, and a
list of framed plates with wrapped words when one does not, so no choice
is ever cut.

===========================================================================
*/
import type { EmpireOption, EmpireQuote, EmpireRoute, EmpireState, EmpireWorker } from "@/engine/contracts/empire";
import {
	empireFactor,
	empireQuoteLines,
	empireStars,
	empireTravelTime,
	empireWorkerAway,
	empireWorkerBrief
} from "@/engine/foundation/ui/empire-layout";
import {
	EMPIRE_BUTTON_GAP as BUTTON_GAP,
	EMPIRE_BUTTON_HEIGHT as BUTTON_HEIGHT,
	EMPIRE_BUTTON_ROW as BUTTON_ROW,
	EMPIRE_CAPTION_PAD as CAPTION_PAD,
	type EmpireBlock,
	type EmpireInk,
	type EmpireItem,
	type EmpirePen,
	type EmpirePick,
	prose,
	widest,
	wrap
} from "@/engine/foundation/ui/empire-layout-kit";

export const EMPIRE_SEND_ID = "empire-send";
// The choices of the Send tab: each prefix is followed by what is chosen.
export const EMPIRE_WORKER_PREFIX = "empire-worker:";
export const EMPIRE_ROUTE_PREFIX = "empire-route:";
export const EMPIRE_OPTION_PREFIX = "empire-option:";
export const EMPIRE_STARS_PREFIX = "empire-stars:";

// The Send tab's column.
export const EMPIRE_SEND_COLUMN = 420;
const HEADING_GAP = 2;
const SECTION_GAP = 4;
const WORKERS_PER_ROW = 2;
const ROUTES_PER_ROW = 4;
const OPTIONS_PER_ROW = 2;
const STARS_PER_ROW = 5;
const SEND_WIDTH = 170;
const SEND_LEAD = 8;
// A choice too long for a button is a framed plate with wrapped words.
const PLATE_PAD = 5;
const PLATE_GAP = 4;

const NO_ROUTES_LINE = "No caravan can be sent from here right now.";
const NO_WORKER_TO_SEND_LINE = "Hire a worker on the Workers tab first.";
const ALL_BUSY_LINE = "None of your workers is free. A worker can be sent again when his caravan has ended.";
const ALL_AWAY_LINE = "None of your free workers stands here. Send a worker from the board of the town he stands in.";
const NO_LOAD_LINE = "This worker's transport carries none of the loads of this route.";

/*
================
EmpireChoice

What the Send tab shows now. leader is the worker a caravan would be sent
with, null while none is idle and stands here; figures is the worker the times and payouts
are worked out for: the leader, else the worker last chosen, else the
first. quote is null when his transport carries none of the route's loads.
================
*/
export interface EmpireChoice {
	readonly leader: EmpireWorker | null;
	readonly figures: EmpireWorker | null;
	readonly route: EmpireRoute | null;
	readonly option: EmpireOption | null;
	readonly quote: EmpireQuote | null;
}

/*
================
empireQuoteAllowed

Whether a worker's transport carries a load: only loads of his largest
size or less may be chosen for him.
================
*/
export function empireQuoteAllowed( quote: EmpireQuote, worker: EmpireWorker | null ): boolean {
	return !worker || quote.stars <= worker.maxStars;
}

/*
================
picks

A group of choices in a width. While every caption fits a button they are
buttons side by side, perRow to a row, or fewer and wider ones when the
longest caption needs the room. A caption too long for a button even in a
row of its own makes the group a list of framed plates, one to a row, each
with its words wrapped inside it. So no choice is ever cut. Returns where
the next thing would stand.
================
*/
function picks(
	pen: EmpirePen,
	items: EmpireItem[],
	entries: readonly EmpirePick[],
	at: readonly [number, number, number],
	perRow: number
): number {
	const [x, y, width] = at;
	if ( !entries.length ) return y;
	const needed = widest( pen, entries.map( entry => entry.value ) ) + CAPTION_PAD;
	const cell = ( count: number ) => Math.floor( (width - (count - 1) * BUTTON_GAP) / count );
	let columns = perRow;
	while ( columns > 1 && cell( columns ) < needed ) columns--;
	if ( cell( columns ) >= needed ) {
		entries.forEach( ( entry, index ) => {
			items.push( {
				kind: "button",
				rect: [
					x + (index % columns) * (cell( columns ) + BUTTON_GAP),
					y + Math.floor( index / columns ) * BUTTON_ROW,
					cell( columns ),
					BUTTON_HEIGHT
				],
				...entry
			} );
		} );
		return y + Math.ceil( entries.length / columns ) * BUTTON_ROW;
	}
	let top = y;
	for ( const entry of entries ) {
		const plate = items.length, ink = entry.disabled ? "dim" : entry.selected ? "gold" : "white";
		const under = prose( pen, items, entry.value, [ x + PLATE_PAD, top + PLATE_PAD, width - 2 * PLATE_PAD ], ink );
		const height = under - top + PLATE_PAD;
		items.splice( plate, 0, { kind: "choice", rect: [ x, top, width, height ], ...entry } );
		top += height + PLATE_GAP;
	}
	return top + BUTTON_ROW - BUTTON_HEIGHT - PLATE_GAP;
}

/*
================
empireSendColumn

The Send tab's column at a place, EMPIRE_SEND_COLUMN wide: who leads,
where to, on which route, how large a load, the caravan written out and
the Send button. Its height keeps the room of the line that says no
worker can be sent whether that line stands there or not, so the window
does not jump when a caravan leaves or comes home.

Where the towns' markets are on, the towns' heading says that they name
what they pay for this town's goods now, a destination's words say it
("Hotan, pays 93%"), and the line under the towns names the one that pays
best.
================
*/
export function empireSendColumn(
	pen: EmpirePen,
	empire: EmpireState,
	shown: EmpireChoice,
	at: readonly [number, number]
): EmpireBlock {
	const [x, y] = at, width = EMPIRE_SEND_COLUMN, items: EmpireItem[] = [];
	let top = y;
	const heading = ( value: string ) => {
		top = prose( pen, items, value, [ x, top, width ], "gold" ) + HEADING_GAP;
	};
	const note = ( value: string, ink: EmpireInk ) => {
		top = prose( pen, items, value, [ x, top, width ], ink );
	};
	const busy = Math.max( ...[ ALL_BUSY_LINE, ALL_AWAY_LINE ].map( value => wrap( pen, value, width ).length ) ) *
		pen.line;
	const sales = new Map( (empire.market?.sells ?? []).map( sale => [ sale.id, sale.factor ] ) );
	heading( "Worker" );
	if ( !empire.workers.length ) note( NO_WORKER_TO_SEND_LINE, "dim" );
	top = picks(
		pen,
		items,
		empire.workers.map( row => ({
			id: EMPIRE_WORKER_PREFIX + row.id,
			value: "Worker " + row.number + ": " + empireWorkerBrief( row ),
			disabled: row.state !== "idle" || !row.here,
			selected: row.id === shown.leader?.id
		}) ),
		[ x, top, width ],
		WORKERS_PER_ROW
	) + SECTION_GAP;
	heading( sales.size ? "Destination, and what it pays for " + empire.town + "'s goods now" : "Destination" );
	if ( !empire.routes.length ) note( NO_ROUTES_LINE, "dim" );
	top = picks(
		pen,
		items,
		empire.routes.map( town => ({
			id: EMPIRE_ROUTE_PREFIX + town.id,
			value: town.name + (sales.has( town.id ) ? ", pays " + empireFactor( sales.get( town.id )! ) : ""),
			disabled: false,
			selected: town.id === shown.route?.id
		}) ),
		[ x, top, width ],
		ROUTES_PER_ROW
	);
	// The town that pays best, where more than one names its price.
	const priced = empire.routes.filter( town => sales.has( town.id ) );
	if ( priced.length > 1 ) {
		const best = priced.reduce( ( a, b ) => sales.get( b.id )! > sales.get( a.id )! ? b : a );
		note( "Best price now: " + best.name + ", " + empireFactor( sales.get( best.id )! ), "good" );
	}
	top += SECTION_GAP;
	if ( !shown.route || !shown.option ) return { items, height: top - y };
	const { option, figures, quote } = shown;
	heading( "Route" );
	top = picks(
		pen,
		items,
		shown.route.options.map( row => ({
			id: EMPIRE_OPTION_PREFIX + row.variant,
			value: row.name + (figures ? ", " + empireTravelTime( row, figures ) : ""),
			disabled: false,
			selected: row.variant === option.variant
		}) ),
		[ x, top, width ],
		OPTIONS_PER_ROW
	) + SECTION_GAP;
	heading(
		figures ? "Load (" + figures.transport.name + " carries up to " + empireStars( figures.maxStars ) + ")" : "Load"
	);
	top = picks(
		pen,
		items,
		option.quotes.map( row => ({
			id: EMPIRE_STARS_PREFIX + row.stars,
			value: empireStars( row.stars ),
			disabled: !empireQuoteAllowed( row, figures ),
			selected: row.stars === quote?.stars
		}) ),
		[ x, top, width ],
		STARS_PER_ROW
	) + SECTION_GAP;
	if ( quote && figures ) {
		for ( const value of empireQuoteLines( option, quote, figures, !!empire.market ) ) note( value, "white" );
	} else if ( figures ) {
		note( NO_LOAD_LINE, "warn" );
	}
	const waits = !shown.leader && empire.workers.length > 0;
	// Why none can be sent: every one is under way, or the free ones stand
	// in other towns.
	if ( waits ) note( empire.workers.some( empireWorkerAway ) ? ALL_AWAY_LINE : ALL_BUSY_LINE, "warn" );
	items.push( {
		kind: "button",
		rect: [ x + Math.floor( (width - SEND_WIDTH) / 2 ), top + SEND_LEAD, SEND_WIDTH, BUTTON_HEIGHT ],
		id: EMPIRE_SEND_ID,
		value: "Send caravan",
		disabled: !shown.leader || !quote,
		selected: false
	} );
	return { items, height: top + SEND_LEAD + BUTTON_ROW + (waits ? 0 : busy) - y };
}
