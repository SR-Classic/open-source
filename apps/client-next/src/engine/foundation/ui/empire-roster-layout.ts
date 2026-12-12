/*
===========================================================================

empire-roster-layout.ts - the Empire's Workers tab: the list and the chosen worker

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The pure words and
the pure layout of the Workers tab (empire-layout-kit.ts says what a
layout is). The tab is a list beside a card, and nothing in it is paged:

	Fields   the Fields card of the town, where the reader can have field
	         workers, as wide as the tab (empire-market-layout.ts)
	list     at the left, a plate per worker: his face, his name and in
	         one short line what he does now; the chosen one is marked.
	         A last plate hires the next worker and names his price
	card     at the right, everything about the chosen worker and every
	         button that improves him (empire-window-layout.ts
	         empireWorkerCard)

A press on a plate chooses its worker. Which one is chosen is the HUD's to
remember (empire-hud.ts); this module only says who is shown for a choice
(empireRosterPick): the chosen worker while the window lists him, else the
first one that is free in this town, else the first.

A worker's face is his transport's picture in a slot of his own: the frame
and the badge with his number have one of EMPIRE_PORTRAIT_SEATS colours,
told by his number alone (empirePortraitSeat), so worker 1 looks the same
at every board and after every refresh. The client ships no drawn faces of
people, so there is none to show.

The tab is as tall as the tallest worker's card needs, so the window keeps
its size whoever is chosen. The list holds eight plates on a screen 768
high; a longer one shows the plates that fit whole from the scrolled one
on, and a line under them says that the wheel moves it.

===========================================================================
*/
import type { EmpireHire, EmpireState, EmpireWorker } from "@/engine/contracts/empire";
import { empirePrice, empireWorkerAway } from "@/engine/foundation/ui/empire-layout";
import {
	type EmpireBlock,
	type EmpireInk,
	type EmpireItem,
	type EmpirePen,
	prose,
	word,
	wrap
} from "@/engine/foundation/ui/empire-layout-kit";
import { empireFieldCard } from "@/engine/foundation/ui/empire-market-layout";
import { EMPIRE_HIRE_ID, empireWorkerCard } from "@/engine/foundation/ui/empire-window-layout";

// A worker's plate in the list: the prefix is followed by the worker's id.
export const EMPIRE_ROSTER_PREFIX = "empire-roster:";

// The colours a worker's face is told by; a number past them starts again.
export const EMPIRE_PORTRAIT_SEATS = 8;

export const EMPIRE_NO_WORKERS_LINE = "You have no worker yet.";
export const EMPIRE_HIRE_LINE =
	"Every worker leads one caravan at a time. One more worker is one more caravan on the road.";
export const EMPIRE_ROSTER_MORE_LINE = "Turn the mouse wheel for more workers.";

// The list's width, the room between it and the card, and the room under
// the Fields card.
const ROSTER_WIDTH = 250;
const PANE_GAP = 10;
const CARD_GAP = 8;
// A plate: the room around what it holds, the room under it, the face and
// the room beside the face, and the bar that marks the chosen one.
const PLATE_PAD = 4;
const PLATE_GAP = 2;
const FACE = 32;
const FACE_GAP = 8;
const CHOSEN_BAR = 3;

/*
================
empirePortraitSeat

Which of the faces' colours a worker has: told by his number alone, so it
never changes with his transport, his town or the order of the list.
================
*/
export function empirePortraitSeat( number: number ): number {
	return (Math.max( 1, Math.floor( number ) ) - 1) % EMPIRE_PORTRAIT_SEATS;
}

/*
================
empireRosterPick

The worker the tab shows for a choice: the chosen one while the window
lists him, else the first that is idle and stands in this town, else the
first. Null while the account has no worker.
================
*/
export function empireRosterPick( workers: readonly EmpireWorker[], picked: number ): EmpireWorker | null {
	return workers.find( row => row.id === picked ) ??
		workers.find( row => row.state === "idle" && row.here ) ??
		workers[0] ??
		null;
}

/*
================
EmpireRosterStatus

What a worker does now in the few words his plate holds, and their ink.
================
*/
export interface EmpireRosterStatus {
	readonly text: string;
	readonly ink: EmpireInk;
}

/*
================
empireRosterStatus

"Free, in Jangan" for a worker that can be sent from this board;
"Elsewhere: in Hotan" for an idle one that stands in another town, dimmer;
"Waiting for a place on the road"; "On the road to Hotan, 9 min". town is
the window's town. The wire names the minutes a caravan has left and not
how far it has come, so the time is written and no percentage.
================
*/
export function empireRosterStatus(
	worker: Pick<EmpireWorker, "state" | "job" | "here" | "town">,
	town: string
): EmpireRosterStatus {
	if ( empireWorkerAway( worker ) ) {
		return { text: worker.town ? "Elsewhere: in " + worker.town : "Elsewhere: in another town", ink: "dim" };
	}
	if ( worker.state === "idle" ) return { text: town ? "Free, in " + town : "Free", ink: "good" };
	if ( worker.state === "queued" ) return { text: "Waiting for a place on the road", ink: "warn" };
	const job = worker.job;
	if ( !job ) return { text: "On the road", ink: "white" };
	const left = job.minutes < 1 ? "under 1 min" : Math.round( job.minutes ) + " min";
	return { text: "On the road to " + job.to + ", " + left, ink: "white" };
}

/*
================
empireHireCaption

"+ Hire worker 3: 25,000,000 gold"
================
*/
export function empireHireCaption( hire: EmpireHire ): string {
	return "+ Hire worker " + hire.number + ": " + empirePrice( hire.cost );
}

/*
================
workerPlate

One worker's plate at a place, in a width: his face, and beside it his
name over what he does now. A status too long for the plate wraps and
makes it taller. The chosen worker's plate has a bar at its left edge.
================
*/
function workerPlate(
	pen: EmpirePen,
	entry: { readonly row: EmpireWorker; readonly town: string; readonly chosen: boolean; },
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, { row } = entry, items: EmpireItem[] = [];
	const name = "Worker " + row.number, status = empireRosterStatus( row, entry.town );
	const beside = x + PLATE_PAD + FACE + FACE_GAP, room = x + width - PLATE_PAD - beside;
	const lines = wrap( pen, status.text, room );
	const words = (1 + lines.length) * pen.line, inner = Math.max( FACE, words ), tall = inner + 2 * PLATE_PAD;
	const wordsTop = y + PLATE_PAD + Math.floor( (inner - words) / 2 );
	items.push( {
		kind: "choice",
		rect: [ x, y, width, tall ],
		id: EMPIRE_ROSTER_PREFIX + row.id,
		value: name,
		disabled: false,
		selected: entry.chosen
	} );
	if ( entry.chosen ) items.push( { kind: "mark", rect: [ x + 1, y + 1, CHOSEN_BAR, tall - 2 ], ink: "gold" } );
	items.push(
		{
			kind: "portrait",
			rect: [ x + PLATE_PAD, y + PLATE_PAD + Math.floor( (inner - FACE) / 2 ), FACE, FACE ],
			transport: row.transport,
			number: row.number
		},
		word( pen, name, beside, wordsTop, entry.chosen ? "gold" : "white" )
	);
	lines.forEach( ( text, index ) =>
		items.push( word( pen, text, beside, wordsTop + (1 + index) * pen.line, status.ink ) )
	);
	return { items, height: tall };
}

/*
================
hirePlate

The plate that hires the next worker, at a place, in a width: its caption
names him and his price, wrapped when the price is long.
================
*/
function hirePlate( pen: EmpirePen, hire: EmpireHire, at: readonly [number, number, number] ): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [], caption = empireHireCaption( hire );
	items.push( {
		kind: "choice",
		rect: [ x, y, width, 0 ],
		id: EMPIRE_HIRE_ID,
		value: caption,
		disabled: false,
		selected: false
	} );
	const under = prose( pen, items, caption, [ x + PLATE_PAD, y + PLATE_PAD, width - 2 * PLATE_PAD ], "gold" );
	const tall = under + PLATE_PAD - y;
	items[0] = { ...items[0]!, rect: [ x, y, width, tall ] };
	return { items, height: tall };
}

/*
================
EmpireWorkersFrame

Where the Workers tab stands and what it shows: its body's left, top and
width, the room the screen leaves it, the worker the player chose (his id,
0 for none) and the first plate of a list too long for the room.
================
*/
export interface EmpireWorkersFrame {
	readonly body: readonly [number, number, number];
	readonly room: number;
	readonly picked: number;
	readonly scroll: number;
}

/*
================
EmpireWorkersTab

The Workers tab laid out: its items, how tall it is whoever is chosen, the
id of the worker whose card it shows (0 while the account has none), and
the most the list can be scrolled, 0 while every plate fits.
================
*/
export interface EmpireWorkersTab {
	readonly items: readonly EmpireItem[];
	readonly height: number;
	readonly shown: number;
	readonly scrollMost: number;
}

/*
================
roster

The list at a place: a plate per worker and the plate that hires the next
one, in a room. While they all fit, they all stand there. A longer list
shows the plates that fit whole from the scrolled one on, one at least,
over the line that says the wheel moves it. Returns its items, the tallest
any scroll makes it, and the most it can be scrolled.
================
*/
function roster(
	pen: EmpirePen,
	view: { readonly empire: EmpireState; readonly shown: EmpireWorker | null; readonly scroll: number; },
	at: readonly [number, number],
	room: number
): { readonly items: EmpireItem[]; readonly height: number; readonly scrollMost: number; } {
	const [x, y] = at, { empire } = view, count = empire.workers.length + (empire.hire ? 1 : 0);
	const plate = ( index: number, top: number ): EmpireBlock => {
		const row = empire.workers[index];
		return row ?
			workerPlate( pen, { row, town: empire.town, chosen: row === view.shown }, [ x, top, ROSTER_WIDTH ] ) :
			hirePlate( pen, empire.hire!, [ x, top, ROSTER_WIDTH ] );
	};
	const heights = Array.from( { length: count }, ( _, index ) => plate( index, 0 ).height );
	const whole = heights.reduce( ( sum, tall ) => sum + tall, Math.max( 0, count - 1 ) * PLATE_GAP );
	const fits = whole <= room, items: EmpireItem[] = [];
	// A list too long keeps the room of the line under it.
	const more = wrap( pen, EMPIRE_ROSTER_MORE_LINE, ROSTER_WIDTH );
	const within = fits ? room : room - PLATE_GAP - more.length * pen.line;
	const page = ( from: number ) => {
		let end = from + 1, tall = heights[from] ?? 0;
		while ( end < count && tall + PLATE_GAP + heights[end]! <= within ) tall += PLATE_GAP + heights[end++]!;
		return { end, tall };
	};
	let scrollMost = 0;
	while ( !fits && page( scrollMost ).end < count ) scrollMost++;
	let height = 0;
	for ( let from = 0; from <= scrollMost; from++ ) height = Math.max( height, page( from ).tall );
	const first = Math.max( 0, Math.min( view.scroll, scrollMost ) ), last = page( first ).end;
	let top = y;
	for ( let index = first; index < last; index++ ) {
		items.push( ...plate( index, top ).items );
		top += heights[index]! + PLATE_GAP;
	}
	if ( !scrollMost ) return { items, height, scrollMost };
	prose( pen, items, EMPIRE_ROSTER_MORE_LINE, [ x, y + height + PLATE_GAP, ROSTER_WIDTH ], "dim" );
	return { items, height: height + PLATE_GAP + more.length * pen.line, scrollMost };
}

/*
================
empireWorkersTab

Lays the Workers tab out: the Fields card, where there is one, as wide as
the tab; under it the list at the left and the chosen worker's card at the
right. The card's ground is as tall as the tallest worker's card, and so
is the tab, at least: the window does not change its size with the choice.
An account without a worker has the plate that hires the first one, and
beside it the sentence that says what a worker is; where there is none to
hire either, one line says so.
================
*/
export function empireWorkersTab( pen: EmpirePen, empire: EmpireState, frame: EmpireWorkersFrame ): EmpireWorkersTab {
	const [x, y, width] = frame.body, items: EmpireItem[] = [];
	let top = y;
	if ( empire.field ) {
		const card = empireFieldCard( pen, empire.field, [ x, top, width ] );
		items.push( ...card.items );
		top += card.height + CARD_GAP;
	}
	const shown = empireRosterPick( empire.workers, frame.picked );
	if ( !shown && !empire.hire ) {
		const under = prose( pen, items, EMPIRE_NO_WORKERS_LINE, [ x, top, width ], "dim" );
		return { items, height: under - y, shown: 0, scrollMost: 0 };
	}
	const paneX = x + ROSTER_WIDTH + PANE_GAP,
		pane: readonly [number, number, number] = [
			paneX,
			top,
			x + width - paneX
		];
	const card = ( row: EmpireWorker ) => empireWorkerCard( pen, { row, recovery: empire, purse: empire.coins }, pane );
	let paneHeight = Math.max( 0, ...empire.workers.map( row => card( row ).height ) );
	const side: EmpireItem[] = [];
	if ( shown ) {
		// The card's ground is its first item: it is as tall as the tallest card.
		const [ground, ...rest] = card( shown ).items;
		side.push( { ...ground!, rect: [ pane[0], pane[1], pane[2], paneHeight ] }, ...rest );
	} else {
		const under = prose( pen, side, EMPIRE_NO_WORKERS_LINE, pane, "white" );
		paneHeight = prose( pen, side, EMPIRE_HIRE_LINE, [ pane[0], under, pane[2] ], "dim" ) - top;
	}
	const list = roster(
		pen,
		{ empire, shown, scroll: frame.scroll },
		[ x, top ],
		Math.max(
			paneHeight,
			frame.room - (top - y)
		)
	);
	return {
		items: [ ...items, ...list.items, ...side ],
		height: top - y + Math.max( paneHeight, list.height ),
		shown: shown?.id ?? 0,
		scrollMost: list.scrollMost
	};
}
