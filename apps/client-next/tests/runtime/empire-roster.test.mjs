/*
===========================================================================

empire-roster.test.mjs - the Empire window's Workers tab: the list and the chosen worker

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). The Workers tab is a list of the
workers beside the card of one of them (empire-roster-layout.ts): a plate
per worker with his face, his name and what he does now in one short line,
and a last plate that hires the next one. A press on a plate shows that
worker's card; the choice is the HUD's (empire-hud.ts), outlives a refresh
by the worker's id and falls back when he is gone. The card's buttons ask
what they always asked, byte for byte. Nothing on the tab is paged.

The proofs that no two things share a pixel and that nothing leaves the
window are the shared ones (helpers/empire-layout-proofs.mjs), held here
against the fullest tab: eight workers with the longest names and prices
and the Fields card, in three fonts and on both screens.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import {
	away,
	busy,
	frame,
	horse,
	idle,
	opening,
	pathless,
	profitTrack,
	recoveryTrack,
	speedTrack,
	trading
} from "../helpers/empire-fixtures.mjs";
import { BODY_WIDTH, disjoint, PENS, within } from "../helpers/empire-layout-proofs.mjs";
import { paint } from "../helpers/empire-paint.mjs";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createEmpire } = await load( "runtime/simulation/worker/session/world/gameplay/empire/empire.ts" );
const {
	EMPIRE_PORTRAIT_SEATS,
	EMPIRE_ROSTER_MORE_LINE,
	empireHireCaption,
	empirePortraitSeat,
	empireRosterPick,
	empireRosterStatus,
	empireWorkersTab
} = await load( "foundation/ui/empire-roster-layout.ts" );
const { EMPIRE_ON_ROAD_TIP, EMPIRE_UPGRADES_WAIT_LINE } = await load( "foundation/ui/empire-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );

// The longest name the lane lets through, with and without spaces.
const LONG_WORDS = "Hidden path through the northern mountain pass of the old silk roads".slice( 0, 64 );
const LONG_WORD = "Supercalifragilisticexpialidocious_and_then_some_more_of_the_same".slice( 0, 64 );
// What a pager would write.
const PAGER_WORDS = /Showing|Previous|^Next$|\d+ to \d+ of \d+/;

/*
================
opened

A lane and a window that hold the given body, on the Workers tab.
================
*/
function opened( body = /** @type {any} */ (opening) ) {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( body ), 0 );
	hud.reconcile( lane.state(), 0 );
	return { lane, hud };
}

/*
================
plates

The list as it is painted: every plate's id, whether it is the chosen one,
and the words that stand on it, top down.
================
*/
function plates( drawn ) {
	return drawn.controls.filter( control => /^empire-(roster:|hire$)/.test( control.id ) ).map( control => {
		const [x, y, width, height] = control.rect;
		const words = drawn.places.filter( ( [value, , rect] ) =>
			value.length > 1 && rect[0] >= x && rect[1] >= y && rect[0] + rect[2] <= x + width &&
			rect[1] + rect[3] <= y + height
		);
		return { id: control.id, selected: !!control.selected, words: words.map( row => row[0] ) };
	} );
}

/*
================
shownWorker

The worker whose card is painted, by the name in its head: the one name
that stands right of the list.
================
*/
function shownWorker( drawn ) {
	const list = drawn.controls.find( control => /^empire-(roster:|hire$)/.test( control.id ) ).rect;
	return drawn.places.filter( ( [value, , rect] ) => /^Worker \d+$/.test( value ) && rect[0] > list[0] + list[2] )
		.map( row => row[0] );
}

/*
================
crowd

The fullest board the wire allows the Workers tab: the Fields card, the
purse, and eight workers. Every one has all four tracks at the largest
prices in gold and coins and a next transport with the longest name; the
towns and transports have the longest names, with and without spaces, and
the workers are in every state.
================
*/
function crowd( count = 8 ) {
	const huge = Number.MAX_SAFE_INTEGER;
	return {
		...trading,
		town: LONG_WORDS,
		coins: { ...trading.coins, balance: 1e9 },
		workers: Array.from( { length: count }, ( _, index ) => ({
			...idle,
			id: index + 1,
			number: index === count - 1 ? 255 : index + 1,
			state: [ "idle", "walking", "queued", "idle" ][index % 4],
			here: index % 4 !== 3,
			town: index % 2 ? LONG_WORD : LONG_WORDS,
			speed: 123456.7,
			profit: 1000000,
			hp: huge,
			recovery: 1000,
			maxStars: 5,
			transport: { ...idle.transport, name: index % 2 ? LONG_WORD : LONG_WORDS },
			nextTransport: { ...horse, name: LONG_WORDS, cost: huge, coins: 1e9, hp: huge, resets: true },
			upgrades: idle.upgrades.map( upgrade => ({
				...upgrade,
				level: 3,
				max: 100,
				percent: upgrade.track === "RECOVERY" ? 1000 : huge,
				nextCost: huge,
				nextCoins: 1e9,
				nextPercent: upgrade.track === "RECOVERY" ? 1000 : huge
			}) ),
			job: index % 4 === 1 ? { to: LONG_WORD, stars: 5, minutes: 99999, payout: huge } : null
		}) ),
		hire: { number: 255, cost: huge }
	};
}

/*
================
busyBoard

The fullest board a live town has today and for some time: the Fields
card, the purse, and eight workers in every state, each with four tracks
of ten levels at prices of tens of millions and coins, and a next
transport that costs coins.
================
*/
function busyBoard() {
	return {
		...trading,
		town: "Constantinople",
		message: "You do not have enough gold for that.",
		tone: "bad",
		workers: Array.from( { length: 8 }, ( _, index ) => ({
			...idle,
			id: index + 1,
			number: index + 1,
			state: [ "idle", "walking", "queued", "idle" ][index % 4],
			here: index % 4 !== 3,
			town: index % 4 === 3 ? "Alexandria South" : "Constantinople",
			nextTransport: { ...horse, name: "Bactrian camel", cost: 250000000, coins: 12, resets: true },
			upgrades: idle.upgrades.map( upgrade => ({
				...upgrade,
				level: 7,
				max: 10,
				nextCost: 75000000,
				nextCoins: 12
			}) ),
			job: index % 4 === 1 ? { to: "Alexandria North", stars: 5, minutes: 128, payout: 123456789 } : null
		}) ),
		hire: null
	};
}

test("a worker's plate says in one short line what he does now", () => {
	const status = ( worker, town = "Jangan" ) => empireRosterStatus( worker, town );
	assert.deepEqual( status( { ...idle, here: true, town: "Jangan" } ), { text: "Free, in Jangan", ink: "good" } );
	// A server that names no town still says he is free.
	assert.deepEqual( status( { ...idle, here: true, town: "" }, "" ), { text: "Free", ink: "good" } );
	assert.deepEqual( status( away ), { text: "Elsewhere: in Hotan", ink: "dim" } );
	assert.deepEqual( status( { ...away, town: "" } ), { text: "Elsewhere: in another town", ink: "dim" } );
	assert.deepEqual( status( { ...busy, here: true } ), { text: "On the road to Hotan, 9 min", ink: "white" } );
	assert.equal(
		status( { ...busy, job: { ...busy.job, minutes: 0.4 } } ).text,
		"On the road to Hotan, under 1 min"
	);
	assert.deepEqual( status( { ...busy, job: null } ), { text: "On the road", ink: "white" } );
	assert.deepEqual( status( { ...idle, state: "queued", here: true } ), {
		text: "Waiting for a place on the road",
		ink: "warn"
	} );
	// A worker on the road is never "elsewhere", wherever he was last seen.
	assert.equal( status( { ...busy, here: false, town: "Hotan" } ).ink, "white" );
	assert.equal( empireHireCaption( { number: 3, cost: 25000000 } ), "+ Hire worker 3: 25,000,000 gold" );
});

test("the list has a plate per worker and one that hires the next, and the card is the chosen worker's alone", () => {
	const { lane, hud } = opened( { ...trading, hire: { number: 4, cost: 25000000 } } );
	const state = lane.state(), drawn = paint( hud, state );
	assert.deepEqual( plates( drawn ), [
		{ id: "empire-roster:12", selected: true, words: [ "Worker 1", "Free, in Jangan" ] },
		{ id: "empire-roster:" + busy.id, selected: false, words: [ "Worker 2", "On the road to Hotan, 9 min" ] },
		{ id: "empire-roster:14", selected: false, words: [ "Worker 3", "Elsewhere: in Hotan" ] },
		{ id: "empire-hire", selected: false, words: [ "+ Hire worker 4: 25,000,000 gold" ] }
	] );
	// Free is green, the road plain, another town dimmer; the chosen name is gold.
	assert.deepEqual( drawn.colors.get( "Free, in Jangan" ), [ 0.47, 0.9, 0.47, 1 ] );
	assert.deepEqual( drawn.colors.get( "On the road to Hotan, 9 min" ), [ 1, 1, 1, 1 ] );
	assert.notDeepEqual( drawn.colors.get( "Elsewhere: in Hotan" ), [ 1, 1, 1, 1 ] );
	assert.notDeepEqual( drawn.colors.get( "Elsewhere: in Hotan" ), drawn.colors.get( "Free, in Jangan" ) );
	// The card shows the chosen worker and nobody else.
	assert.deepEqual( shownWorker( drawn ), [ "Worker 1" ] );
	assert.deepEqual(
		drawn.buttons.filter( button => button.id.startsWith( "empire-improve:" ) ).map( button => button.id ),
		[
			"empire-improve:12:0",
			"empire-improve:12:1",
			"empire-improve:12:2",
			"empire-improve:12:4"
		]
	);
	// Nothing is paged: no such words, no such buttons, and every worker has his plate.
	assert.ok( !drawn.texts.some( value => PAGER_WORDS.test( value ) ), "no pager's words" );
	assert.ok( !drawn.buttons.some( button => PAGER_WORDS.test( button.value ) || button.id.includes( "page" ) ) );
	assert.ok( !drawn.controls.some( control => control.id.includes( "page" ) ) );
	// The Fields card stands over both, as wide as the tab.
	const fields = drawn.places.find( row => row[0] === "Field workers  1 / 3" )[2];
	const first = drawn.controls.find( control => control.id === "empire-roster:12" ).rect;
	assert.ok( fields[1] + fields[3] <= first[1], "the Fields card stands over the list" );
	// The plate that hires asks for the next worker, and only while there is one.
	assert.deepEqual( hud.activate( "empire-hire", state ), {
		handled: true,
		command: { kind: "empire", operation: 5 }
	} );
	const full = opened( { ...trading, hire: null } );
	assert.equal( plates( paint( full.hud, full.lane.state() ) ).some( plate => plate.id === "empire-hire" ), false );
	assert.equal( full.hud.activate( "empire-hire", full.lane.state() ).command, null );
});

test("a press on a plate shows that worker; the choice outlives a refresh and falls back when he is gone", () => {
	const { lane, hud } = opened( trading );
	const chosen = () =>
		plates( paint( hud, lane.state() ) ).filter( plate => plate.selected ).map( plate => plate.id );
	assert.deepEqual( chosen(), [ "empire-roster:12" ] );
	assert.deepEqual( hud.activate( "empire-roster:" + busy.id, lane.state() ), { handled: true, command: null } );
	assert.deepEqual( chosen(), [ "empire-roster:" + busy.id ] );
	assert.deepEqual( shownWorker( paint( hud, lane.state() ) ), [ "Worker 2" ] );
	// A plate of a worker the window does not list chooses nobody.
	hud.activate( "empire-roster:999", lane.state() );
	hud.activate( "empire-roster:x", lane.state() );
	assert.deepEqual( chosen(), [ "empire-roster:" + busy.id ] );
	// A refresh that lists the workers in another order keeps him, by his id.
	const [first, second, third] = trading.workers;
	lane.receive( frame( pathless( { ...trading, workers: [ third, second, first ] } ) ), 0 );
	hud.reconcile( lane.state(), 100 );
	assert.deepEqual( chosen(), [ "empire-roster:" + busy.id ] );
	// So does another tab and back.
	hud.activate( "empire-tab:history", lane.state() );
	hud.activate( "empire-tab:workers", lane.state() );
	assert.deepEqual( chosen(), [ "empire-roster:" + busy.id ] );
	// He is gone: the first worker that is free here is shown, not the first of the list.
	lane.receive( frame( pathless( { ...trading, workers: [ third, first ] } ) ), 0 );
	hud.reconcile( lane.state(), 200 );
	assert.deepEqual( chosen(), [ "empire-roster:12" ] );
	// The one shown stays the chosen one: a worker that becomes free before
	// him in the list does not take his place.
	lane.receive(
		frame( pathless( { ...trading, workers: [ { ...third, here: true, town: "Jangan" }, first ] } ) ),
		0
	);
	hud.reconcile( lane.state(), 300 );
	assert.deepEqual( chosen(), [ "empire-roster:12" ] );
	// Nobody free here: the first of the list.
	const none = opened( { ...trading, workers: [ second, third ] } );
	assert.equal( plates( paint( none.hud, none.lane.state() ) )[0].selected, true );
	assert.equal( empireRosterPick( [], 5 ), null );
	assert.equal( empireRosterPick( none.lane.state().workers, 14 ).id, 14 );
	assert.equal( empireRosterPick( none.lane.state().workers, 0 ).id, busy.id );
	// A new visit starts with the board's own first choice again.
	hud.activate( "empire-roster:14", lane.state() );
	lane.request( hud.activate( "empire-close", lane.state() ).command, 350 );
	hud.reconcile( lane.state(), 350 );
	lane.receive( frame( { ...trading, workers: [ first, second, third ] } ), 0 );
	hud.reconcile( lane.state(), 400 );
	assert.deepEqual( chosen(), [ "empire-roster:12" ] );
});

test("the chosen worker's buttons ask what they always asked, byte for byte", () => {
	const third = { ...away, upgrades: [ profitTrack ], nextTransport: horse };
	const { lane, hud } = opened( { ...trading, workers: [ trading.workers[0], trading.workers[1], third ] } );
	hud.activate( "empire-roster:14", lane.state() );
	const drawn = paint( hud, lane.state() );
	const improve = drawn.buttons.filter( button => button.id.startsWith( "empire-improve:" ) );
	assert.deepEqual( improve.map( button => [ button.id, button.value ] ), [
		[ "empire-improve:14:0", "Buy Horse: 3,000,000 gold" ],
		[ "empire-improve:14:2", "Upgrade: 2,500,000 gold" ]
	] );
	const bytes = id => [ ...lane.request( hud.activate( id, lane.state() ).command, 10000 ).payload ];
	// u8 6, u32 the worker's id, u8 what: 0 his transport, 2 the profit track.
	assert.deepEqual( bytes( "empire-improve:14:0" ), [ 6, 14, 0, 0, 0, 0 ] );
	assert.deepEqual( bytes( "empire-improve:14:2" ), [ 6, 14, 0, 0, 0, 2 ] );
	hud.activate( "empire-roster:12", lane.state() );
	assert.deepEqual( bytes( "empire-improve:12:4" ), [ 6, 12, 0, 0, 0, 4 ] );
	hud.activate( "empire-roster:" + busy.id, lane.state() );
	assert.deepEqual( bytes( "empire-hire" ), [ 5 ] );
	// The tooltips of the chosen worker's steps are there as before.
	hud.activate( "empire-roster:14", lane.state() );
	assert.deepEqual(
		paint( hud, lane.state() ).controls.filter( control => control.kind === "region" ).map( control => control.id )
			.filter( id => id.startsWith( "empire-tip:" ) ),
		[ "empire-tip:14:0", "empire-tip:14:2" ]
	);
	assert.equal( hud.tooltip( "empire-tip:14:2", lane.state() )[0].value, "Profit, level 3 of 5" );
});

test("a worker with a running caravan cannot be improved: his buttons are greyed, ask nothing and say why", () => {
	assert.equal( EMPIRE_ON_ROAD_TIP, "On the road. This worker can be improved once its caravan has arrived." );
	assert.equal( EMPIRE_UPGRADES_WAIT_LINE, "Upgrades wait until the caravan has arrived." );
	// Every worker has a next transport and three tracks to buy. Worker 2
	// leads a caravan and worker 4 waits with his for a place on the road;
	// worker 1 is free here and worker 3 stands free in another town.
	const steps = { nextTransport: horse, upgrades: [ speedTrack, profitTrack, recoveryTrack ] };
	const workers = [
		{ ...trading.workers[0], ...steps },
		{ ...trading.workers[1], ...steps },
		{ ...away, ...steps },
		{ ...trading.workers[0], ...steps, id: 15, number: 4, state: "queued" }
	];
	const { lane, hud } = opened( { ...trading, workers } );
	const state = lane.state();
	for ( const worker of workers ) {
		const onRoad = worker.state !== "idle", what = "worker " + worker.number;
		hud.activate( "empire-roster:" + worker.id, state );
		for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
			const drawn = paint( hud, state, screenHeight, screenWidth );
			const improve = drawn.buttons.filter( button => button.id.startsWith( "empire-improve:" ) );
			// The next transport and all his tracks have their button, greyed on the road and only there.
			assert.deepEqual(
				improve.map( button => [ button.id, button.disabled ] ),
				[ 0, 1, 2, 4 ].map( step => [ "empire-improve:" + worker.id + ":" + step, onRoad ] ),
				what
			);
			// One dim line stands over his upgrades, under their title and over the first row.
			const lines = drawn.places.filter( row => row[0] === EMPIRE_UPGRADES_WAIT_LINE );
			assert.equal( lines.length, onRoad ? 1 : 0, what );
			if ( !onRoad ) continue;
			const [, color, rect] = lines[0];
			const title = drawn.places.find( row => row[0] === "Upgrades" )[2];
			const first = drawn.button( "empire-improve:" + worker.id + ":1" ).rect;
			assert.ok( title[1] + title[3] <= rect[1] && rect[1] + rect[3] <= first[1], what + ": at the top" );
			assert.deepEqual( color, drawn.colors.get( "Current transport" ), what + ": dim" );
			assert.notDeepEqual( color, [ 1, 1, 1, 1 ], what );
		}
		for ( const step of [ 0, 1, 2, 4 ] ) {
			const id = "empire-improve:" + worker.id + ":" + step;
			const pressed = hud.activate( id, state ), tip = hud.tooltip( id, state ).map( row => row.value );
			const under = hud.tooltip( "empire-tip:" + worker.id + ":" + step, state ).map( row => row.value );
			assert.equal( pressed.handled, true, id );
			// The row or panel under the button always says what the step would change.
			assert.ok( under.length > 1 && under.at( -1 ).startsWith( "Price " ), id );
			if ( onRoad ) {
				assert.equal( pressed.command, null, id + ": asks nothing" );
				assert.deepEqual( tip, [ EMPIRE_ON_ROAD_TIP ], id );
				assert.equal( lane.improve( worker.id, step ), null, id + ": nor does the lane" );
			} else {
				assert.deepEqual(
					pressed.command,
					{ kind: "empire", operation: 6, worker: worker.id, what: step },
					id
				);
				assert.deepEqual( [ ...lane.request( pressed.command, 10000 ).payload ], [
					6,
					worker.id,
					0,
					0,
					0,
					step
				] );
				assert.deepEqual( tip, under, id + ": the step's own tooltip" );
			}
		}
	}
	// A step there is none of has no tooltip on the road either: the best transport, a track he lacks.
	const done = opened( trading );
	assert.equal( done.hud.tooltip( "empire-improve:" + busy.id + ":0", done.lane.state() ), null );
	assert.equal( done.hud.tooltip( "empire-improve:" + busy.id + ":1", done.lane.state() ), null );
	assert.equal( done.hud.activate( "empire-improve:" + busy.id + ":1", done.lane.state() ).command, null );
	// A worker without a track to buy has no line that says they wait.
	done.hud.activate( "empire-roster:" + busy.id, done.lane.state() );
	assert.ok( !paint( done.hud, done.lane.state() ).texts.includes( EMPIRE_UPGRADES_WAIT_LINE ) );
});

test("a worker's face is told by his number alone and stays his own", () => {
	assert.equal( EMPIRE_PORTRAIT_SEATS, 8 );
	assert.deepEqual( [ 1, 2, 8, 9, 255 ].map( empirePortraitSeat ), [ 0, 1, 7, 0, 6 ] );
	assert.equal( new Set( Array.from( { length: 8 }, ( _, index ) => empirePortraitSeat( index + 1 ) ) ).size, 8 );
	// The layout hands the painter the worker's number and his transport.
	const lane = createEmpire();
	lane.receive( frame( trading ), 0 );
	const tab = empireWorkersTab( PENS[0], lane.state(), {
		body: [ 18, 80, BODY_WIDTH ],
		room: 520,
		picked: 0,
		scroll: 0
	} );
	assert.deepEqual(
		tab.items.filter( item => item.kind === "portrait" ).map(
			item => [ item.number, item.transport.name, item.rect[2] ]
		),
		[ [ 1, "Donkey", 32 ], [ 2, "Camel", 32 ], [ 3, "Donkey", 32 ], [ 1, "Donkey", 40 ] ]
	);
	// Painted, a face is its slot in a frame of the worker's colour, with
	// his number on a badge of that colour.
	const faces = ( body, picked ) => {
		const { lane, hud } = opened( body );
		if ( picked ) hud.activate( "empire-roster:" + picked, lane.state() );
		const drawn = paint( hud, lane.state() ), colors = new Map();
		for ( const control of drawn.controls.filter( row => row.id.startsWith( "empire-roster:" ) ) ) {
			const worker = lane.state().workers.find( row => "empire-roster:" + row.id === control.id );
			const [x, y, , height] = control.rect;
			const frameRect = drawn.rects.find( row =>
				row.rect[2] === 34 && row.rect[3] === 34 && row.rect[0] > x && row.rect[0] < x + 12 &&
				row.rect[1] >= y && row.rect[1] + 34 <= y + height
			);
			const badge = drawn.places.find( ( [value, , rect] ) =>
				value === String( worker.number ) && rect[0] >= frameRect.rect[0] &&
				rect[0] + rect[2] <= frameRect.rect[0] + 34 && rect[1] >= frameRect.rect[1] &&
				rect[1] + rect[3] <= frameRect.rect[1] + 34
			);
			assert.ok( badge, "worker " + worker.number + " has his number on his face" );
			colors.set( worker.number, frameRect.color );
		}
		return colors;
	};
	const eight = Array.from( { length: 8 }, ( _, index ) => ({ ...idle, id: 40 + index, number: index + 1 }) );
	const before = faces( { ...trading, workers: eight } );
	assert.equal(
		new Set( [ ...before.values() ].map( color => color.join() ) ).size,
		8,
		"eight workers, eight colours"
	);
	// Another order, other ids, another transport, another town and state, another choice: the same faces.
	const after = faces( {
		...trading,
		workers: eight.map( ( row, index ) => ({
			...row,
			id: 900 - index,
			state: "walking",
			town: "Hotan",
			transport: { ...row.transport, name: "Camel", icon: "ITEM_COS_T_CAMEL" },
			job: busy.job
		}) ).reverse()
	}, 895 );
	for ( const [number, color] of before ) assert.deepEqual( after.get( number ), color, "worker " + number );
});

test("an account without a worker has the plate that hires the first one, or one line", () => {
	const { lane, hud } = opened( { ...trading, workers: [], hire: { number: 1, cost: 1000000 } } );
	const drawn = paint( hud, lane.state() );
	assert.deepEqual( plates( drawn ), [ {
		id: "empire-hire",
		selected: false,
		words: [ "+ Hire worker 1: 1,000,000 gold" ]
	} ] );
	assert.ok( drawn.texts.includes( "You have no worker yet." ) );
	assert.ok( drawn.texts.join( " " ).includes( "One more worker is one more caravan on the road." ) );
	assert.deepEqual( hud.activate( "empire-hire", lane.state() ).command, { kind: "empire", operation: 5 } );
	const bare = opened( { ...opening, workers: [], hire: null } );
	const empty = paint( bare.hud, bare.lane.state() );
	assert.deepEqual( plates( empty ), [] );
	assert.ok( empty.texts.includes( "You have no worker yet." ) );
});

test("no two things of the fullest Workers tab share a pixel, whoever is chosen and whatever the font", () => {
	const lane = createEmpire();
	lane.receive( frame( crowd() ), 0 );
	const state = lane.state();
	for ( const pen of PENS ) {
		const heights = new Set();
		for ( const row of state.workers ) {
			const what = "worker " + row.number + " at line " + pen.line;
			const tab = empireWorkersTab( pen, state, {
				body: [ 18, 80, BODY_WIDTH ],
				room: 2000,
				picked: row.id,
				scroll: 0
			} );
			assert.equal( tab.shown, row.id, what );
			assert.equal( tab.scrollMost, 0, what );
			disjoint( tab.items, what );
			within( tab.items, [ 18, 80, BODY_WIDTH, tab.height ], what );
			heights.add( tab.height );
			// Every worker has his plate, exactly one is the chosen one, and the hire plate ends the list.
			const list = tab.items.filter( item => item.kind === "choice" );
			assert.deepEqual( list.map( item => item.id ), [
				...state.workers.map( worker => "empire-roster:" + worker.id ),
				"empire-hire"
			], what );
			assert.deepEqual( list.filter( item => item.selected ).map( item => item.id ), [
				"empire-roster:" + row.id
			], what );
			// The list stands left of the card and no plate lies on another.
			const card = tab.items.find( item => item.kind === "panel" && item.ground === "card" && item.rect[0] > 18 );
			for ( const plate of list ) {
				assert.ok( plate.rect[0] + plate.rect[2] <= card.rect[0], what + ": " + plate.id );
			}
			// The Fields card is whole, over both.
			const sell = tab.items.find( item => item.kind === "button" && item.id === "empire-field-sell" );
			assert.ok( sell && sell.rect[1] + sell.rect[3] <= list[0].rect[1], what + ": the Fields card" );
			// No text is shortened, and a button holds its caption.
			for ( const item of tab.items ) {
				if ( item.kind === "text" ) {
					assert.ok( item.rect[2] >= pen.measure( item.value ), what + ": " + item.value );
				}
				if ( item.kind === "button" ) {
					assert.ok( item.rect[2] >= pen.measure( item.value ) + 8, what + ": " + item.value );
				}
			}
			// The card is the chosen worker's alone: every improve button names him.
			for (
				const item of tab.items.filter( item =>
					item.kind === "button" && item.id.startsWith( "empire-improve:" )
				)
			) {
				assert.ok( item.id.startsWith( "empire-improve:" + row.id + ":" ), what + ": " + item.id );
			}
			assert.ok( !tab.items.some( item => item.kind === "text" && PAGER_WORDS.test( item.value ) ), what );
		}
		assert.equal( heights.size, 1, "the tab is as tall whoever is chosen, at line " + pen.line );
	}
});

test("a list too long for its room shows whole plates only and moves with the wheel", () => {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( crowd() ), 0 );
	hud.reconcile( lane.state(), 0 );
	const state = lane.state();
	for ( const pen of PENS ) {
		for ( const room of [ 0, 300, 520 ] ) {
			let scroll = 0, most = 0;
			const seen = new Set();
			do {
				const what = "scroll " + scroll + " in " + room + " at line " + pen.line;
				const tab = empireWorkersTab( pen, state, { body: [ 18, 80, BODY_WIDTH ], room, picked: 3, scroll } );
				most = tab.scrollMost;
				disjoint( tab.items, what );
				within( tab.items, [ 18, 80, BODY_WIDTH, tab.height ], what );
				const list = tab.items.filter( item => item.kind === "choice" );
				assert.ok( list.length >= 1, what );
				for ( const plate of list ) seen.add( plate.id );
				// The card is the chosen worker's even while his plate is scrolled away.
				assert.equal( tab.shown, 3, what );
				assert.equal(
					tab.items.some( item => item.kind === "text" && EMPIRE_ROSTER_MORE_LINE.startsWith( item.value ) ),
					most > 0,
					what + ": the line that names the wheel"
				);
			} while ( ++scroll <= most );
			assert.equal( seen.size, 9, "every plate is reached, in " + room + " at line " + pen.line );
		}
	}
	// The wheel over the window moves the list and is taken; beside the window it is not.
	const names = drawn => plates( drawn ).map( plate => plate.id );
	const first = paint( hud, state, 480, 1024 );
	const [x, y] = first.windows[0].rect;
	assert.equal( names( first )[0], "empire-roster:1" );
	assert.ok( names( first ).length < 9 && first.texts.join( " " ).includes( "mouse wheel" ) );
	assert.equal( hud.wheel( x + 10, y + 100, 120 ), true );
	assert.equal( names( paint( hud, state, 480, 1024 ) )[0], "empire-roster:2" );
	assert.equal( hud.wheel( x - 10, y + 100, 120 ), false );
	for ( let turn = 0; turn < 20; turn++ ) hud.wheel( x + 10, y + 100, 120 );
	assert.equal( names( paint( hud, state, 480, 1024 ) ).at( -1 ), "empire-hire" );
	for ( let turn = 0; turn < 20; turn++ ) hud.wheel( x + 10, y + 100, -120 );
	assert.equal( names( paint( hud, state, 480, 1024 ) )[0], "empire-roster:1" );
	// A shut window takes no wheel.
	hud.escape( state );
	assert.equal( hud.wheel( x + 10, y + 100, 120 ), false );
});

test("the fullest live Workers tab fits both screens whole, with every plate and the Fields card, and nothing is paged", () => {
	for ( const body of [ trading, busyBoard() ] ) {
		const { lane, hud } = opened( body );
		const state = lane.state();
		const sizes = new Set();
		for ( const row of state.workers ) {
			hud.activate( "empire-roster:" + row.id, state );
			for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
				const what = "worker " + row.number + " at " + screenWidth + "x" + screenHeight;
				const drawn = paint( hud, state, screenHeight, screenWidth );
				const [x, y, width, height] = drawn.windows[0].rect;
				assert.ok(
					x >= 0 && y >= 0 && x + width <= screenWidth && y + height <= screenHeight,
					what + ": the window, " + height + " high"
				);
				sizes.add( screenHeight + ":" + height );
				// Every worker has his plate at once, and the card is the chosen one's.
				assert.deepEqual(
					plates( drawn ).map( plate => plate.id ),
					[
						...state.workers.map( worker => "empire-roster:" + worker.id ),
						...(state.hire ? [ "empire-hire" ] : [])
					],
					what
				);
				assert.deepEqual( shownWorker( drawn ), [ "Worker " + row.number ], what );
				assert.ok( !drawn.texts.some( value => PAGER_WORDS.test( value ) ), what + ": no pager's words" );
				assert.ok(
					drawn.texts.some( value => value.startsWith( "Field workers" ) ),
					what + ": the Fields card"
				);
				assert.ok( drawn.button( "empire-field-sell" ), what + ": the Fields card's button" );
				// Left out: a slot's one letter and a face's number, drawn in
				// their slots.
				const solid = [
					...drawn.places.filter( entry => entry[0].length > 1 ).map( entry => ({
						kind: "text",
						value: entry[0],
						rect: entry[2]
					}) ),
					...drawn.buttons.map( button => ({ kind: "button", value: button.value, rect: button.rect }) )
				];
				disjoint( solid, what );
				within( solid, [ x, y, width, height ], what );
				// No text is given a box narrower than its words.
				for ( const [value, , rect] of drawn.places ) {
					assert.ok( rect[2] >= value.length * 6, what + ": " + value );
				}
			}
		}
		assert.equal( sizes.size, 2, "the window keeps its size whoever is chosen: " + [ ...sizes ] );
	}
});
