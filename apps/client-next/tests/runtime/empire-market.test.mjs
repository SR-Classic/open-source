/*
===========================================================================

empire-market.test.mjs - the Empire's economy in its window

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). What the towns' markets, the
bounties, the field workers and the Empire's coins added to the window:
the lane reads every new field inside its bounds and reads a server without
them as before; a payout is the load's normal price and its profit at what
the destination pays now; a worker that stands in another town cannot be
sent; the two requests of the field workers are one byte each; the Market
tab and the Wanted tab say what the server sent in the game's words (the
Fields card and the purse's own words are empire-field.test.mjs); a step
that costs coins says so and is greyed while the purse is short.

The places come from pure layouts (empire-market-layout.ts,
empire-window-layout.ts, empire-send-layout.ts). The tests read their
rectangles and prove, for short and for the longest names, small and large
fonts and both screen sizes, that no two texts, buttons or pictures share
a pixel, that the chart stays inside its panel, and that the row of tabs
fits the window however many tabs there are.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import {
	away,
	busy,
	coins,
	donwhang,
	field,
	frame,
	horse,
	idle,
	market,
	movingQuote,
	opening,
	pathless,
	sold,
	south,
	speedTrack,
	trading,
	wanted
} from "../helpers/empire-fixtures.mjs";
import { apart, BODY_WIDTH, disjoint, PENS, within } from "../helpers/empire-layout-proofs.mjs";
import { paint } from "../helpers/empire-paint.mjs";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createEmpire, decodeEmpireState, OP_EMPIRE_REQUEST } = await load(
	"runtime/simulation/worker/session/world/gameplay/empire/empire.ts"
);
const {
	empireAffordable,
	empireFactor,
	empirePayout,
	empirePrice,
	empirePurseLine,
	empireQuoteLines,
	empireTransportOffer,
	empireTransportTooltip,
	empireUpgradeRow,
	empireUpgradeTooltip,
	empireWorkerBrief,
	empireWorkerStatus
} = await load( "foundation/ui/empire-layout.ts" );
const {
	empireChart,
	empireFieldCard,
	empireMarketTab,
	empirePriceLine,
	empirePriceState,
	empireSaleRows,
	empireStockLine,
	empireWantedRows,
	empireWantedTab
} = await load( "foundation/ui/empire-market-layout.ts" );
const { empireFoot, empireTabRow, empireWorkerCard } = await load( "foundation/ui/empire-window-layout.ts" );
const { empireWorkersTab } = await load( "foundation/ui/empire-roster-layout.ts" );
const { empireSendColumn } = await load( "foundation/ui/empire-send-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );
const { empireTabs } = await load( "runtime/ui/hud/empire-window.ts" );

const LONG = "Wordwithoutanyspaceatallthatgoesonandonandonandonandonandonandonx";

/*
================
decode

The window of a body, as the lane reads it.
================
*/
function decode( body ) {
	return decodeEmpireState( frame( body ).payload );
}

/*
================
opened

A lane and a window that hold the given body, on the given tab.
================
*/
function opened( body = /** @type {any} */ (trading), tab = "workers" ) {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( body ), 0 );
	hud.reconcile( lane.state(), 0 );
	hud.activate( "empire-tab:" + tab, lane.state() );
	return { lane, hud };
}

/*
================
hardest

The board with the longest names and the fullest lists the wire allows:
eight workers, half of them in a town with a long name, eight towns, a
price history of 24 hours, ten wanted thieves.
================
*/
function hardest() {
	const long = ( prefix, index ) => (prefix + " " + index + " " + LONG).slice( 0, 64 );
	const towns = Array.from( { length: 8 }, ( _, index ) => ({
		...donwhang,
		id: index + 2,
		name: index === 3 ? long( "Town", index ) : "Town " + index
	}) );
	return {
		...trading,
		town: long( "Home", 0 ),
		workers: Array.from( { length: 8 }, ( _, index ) => ({
			...idle,
			id: index + 1,
			number: index + 1,
			here: index % 2 === 0,
			town: index % 4 === 1 ? long( "Far", index ) : "Hotan"
		}) ),
		routes: towns,
		market: {
			buy: 5000,
			stock: -1000000,
			history: Array.from( { length: 24 }, ( _, index ) => index % 5 === 0 ? 0 : 1000 + index * 170 ),
			sells: towns.map( ( town, index ) => ({ id: town.id, name: town.name, factor: 1000 - index * 37 }) )
		},
		wanted: Array.from( { length: 10 }, ( _, index ) => ({
			name: index % 3 ? "Thief " + index : long( "Thief", index ),
			gold: index ? 1e15 - index : 1e15
		}) ),
		field: {
			workers: 7,
			max: 8,
			hireCost: 1e15,
			stored: 1e15,
			capacity: 1e15,
			perHour: 1e15,
			room: 1e15,
			pay: 1e15,
			goods: long( "Goods", 0 ),
			sells: 1e8,
			gold: 1e15
		},
		coins: { balance: 1e9, today: 1e9 - 1, perDay: 1e9, stacks: 10000, perCoin: 10000, bountyMin: 1e15 }
	};
}

test("the lane reads the markets, the bounties, the field workers and the coins, and a server without them as before", () => {
	const full = decode( trading );
	assert.deepEqual( full.market, market );
	assert.deepEqual( full.wanted, wanted );
	assert.deepEqual( full.field, field );
	assert.deepEqual( full.coins, coins );
	assert.deepEqual( full.workers.map( worker => [ worker.number, worker.town, worker.here ] ), [
		[ 1, "Jangan", true ],
		[ 2, "Jangan", true ],
		[ 3, "Hotan", false ]
	] );
	assert.deepEqual( full.routes[0].options[0].quotes, [ movingQuote ] );
	// Every new field is optional: an older server's body reads as it did.
	const old = decode( opening );
	assert.deepEqual( [ old.market, old.wanted, old.field, old.coins ], [ null, null, null, null ] );
	assert.deepEqual( old.workers.map( worker => [ worker.town, worker.here ] ), [ [ "", true ], [ "", true ] ] );
	assert.deepEqual( old.routes[0].options[0].quotes[0], sold( south.quotes[0] ), "worth its goods, sold at par" );
	assert.deepEqual( [ old.workers[0].nextTransport.coins, old.workers[0].upgrades[0].nextCoins ], [ 0, 0 ] );
	// Null stands for nothing as a missing field does, and a market's lists may be null for empty.
	const nulls = decode( {
		...opening,
		market: { buy: 1000, stock: 100, history: null, sells: null },
		wanted: null,
		field: null,
		coins: null
	} );
	assert.deepEqual( nulls.market, { buy: 1000, stock: 100, history: [], sells: [] } );
	assert.deepEqual( [ nulls.wanted, nulls.field, nulls.coins ], [ null, null, null ] );
	assert.deepEqual( decode( { ...opening, wanted: [] } ).wanted, [], "nobody is wanted: the list is there" );
	// A field worker's price may be left out: there is none to hire.
	const { hireCost, ...staffed } = field;
	assert.equal( decode( { ...opening, field: staffed } ).field.hireCost, 0 );
	// The bounds are taken.
	const edge = decode( {
		...opening,
		market: {
			buy: 5000,
			stock: -250,
			history: Array.from( { length: 24 }, ( _, index ) => index ? 5000 : 0 ),
			sells: Array.from( { length: 8 }, ( _, id ) => ({ id, name: "x".repeat( 64 ), factor: id ? 1000 : 0 }) )
		},
		wanted: Array.from( { length: 10 }, () => ({ name: "x".repeat( 64 ), gold: 1e15 }) ),
		field: {
			...field,
			workers: 8,
			max: 8,
			hireCost: 0,
			stored: 1e15,
			capacity: 1e15,
			perHour: 0,
			room: 0,
			pay: 1e15
		},
		coins: { ...coins, balance: 0, today: 0, perDay: 0 },
		routes: [ { ...donwhang, options: [ { ...south, quotes: [ { ...movingQuote, value: 1e15, sell: 2000 } ] } ] } ]
	} );
	assert.deepEqual( [ edge.market.history.length, edge.market.sells.length, edge.market.stock ], [ 24, 8, -250 ] );
	assert.deepEqual( [ edge.wanted.length, edge.field.workers, edge.field.pay ], [ 10, 8, 1e15 ] );
	assert.deepEqual( edge.routes[0].options[0].quotes[0], { ...movingQuote, value: 1e15, sell: 2000 } );
	// A refresh carries them like an opening.
	const lane = createEmpire();
	lane.receive( frame( trading ), 0 );
	lane.receive( frame( pathless( { ...trading, market: { ...market, buy: 1300 }, wanted: [] } ) ), 1000 );
	assert.deepEqual( [ lane.state().market.buy, lane.state().wanted, lane.state().field ], [ 1300, [], field ] );
});

test("a malformed market, bounty, field, purse or place of a worker is a protocol error", () => {
	const long = "x".repeat( 65 );
	const trade = change => ({ ...trading, market: { ...market, ...change } });
	const grown = change => ({ ...trading, field: { ...field, ...change } });
	const purse = change => ({ ...trading, coins: { ...coins, ...change } });
	const worker = change => ({ ...trading, workers: [ { ...idle, ...change } ] });
	const quote = change => ({
		...trading,
		routes: [ { ...donwhang, options: [ { ...south, quotes: [ { ...movingQuote, ...change } ] } ] } ]
	});
	for (
		const body of [
			worker( { here: 1 } ),
			worker( { here: "true" } ),
			worker( { town: 7 } ),
			worker( { town: long } ),
			worker( { nextTransport: { ...horse, coins: -1 } } ),
			worker( { nextTransport: { ...horse, coins: 1.5 } } ),
			worker( { upgrades: [ { ...speedTrack, nextCoins: -1 } ] } ),
			worker( { upgrades: [ { ...speedTrack, nextCoins: "2" } ] } ),
			quote( { value: -1 } ),
			quote( { value: 1e15 + 2 } ),
			quote( { value: "2923200" } ),
			quote( { sell: 0 } ),
			quote( { sell: 2001 } ),
			quote( { sell: 930.5 } ),
			{ ...trading, market: [] },
			{ ...trading, market: 1120 },
			trade( { buy: 0 } ),
			trade( { buy: 5001 } ),
			trade( { buy: undefined } ),
			trade( { stock: 64.5 } ),
			trade( { stock: "64" } ),
			trade( { history: Array.from( { length: 25 }, () => 1000 ) } ),
			trade( { history: [ 1000, -1 ] } ),
			trade( { history: [ 5001 ] } ),
			trade( { history: [ 1000.5 ] } ),
			trade( { history: "1000" } ),
			trade( { sells: Array.from( { length: 9 }, ( _, id ) => ({ id, name: "Town", factor: 1000 }) ) } ),
			trade( { sells: [ market.sells[0], market.sells[0] ] } ),
			trade( { sells: [ { ...market.sells[0], factor: 1001 } ] } ),
			trade( { sells: [ { ...market.sells[0], factor: -1 } ] } ),
			trade( { sells: [ { ...market.sells[0], name: long } ] } ),
			trade( { sells: [ { ...market.sells[0], id: 256 } ] } ),
			trade( { sells: [ null ] } ),
			{ ...trading, wanted: Array.from( { length: 11 }, () => wanted[0] ) },
			{ ...trading, wanted: [ { name: long, gold: 1 } ] },
			{ ...trading, wanted: [ { name: "Thief", gold: -1 } ] },
			{ ...trading, wanted: [ { name: "Thief", gold: 1e15 + 2 } ] },
			{ ...trading, wanted: [ { name: "Thief" } ] },
			{ ...trading, wanted: [ "Thief" ] },
			{ ...trading, wanted: {} },
			{ ...trading, field: [] },
			grown( { workers: 4 } ),
			grown( { max: 9 } ),
			grown( { workers: -1 } ),
			grown( { workers: 1.5 } ),
			grown( { hireCost: -1 } ),
			grown( { stored: -1 } ),
			grown( { stored: Infinity } ),
			grown( { capacity: "2400" } ),
			grown( { perHour: -300 } ),
			grown( { room: undefined } ),
			grown( { pay: 1e300 } ),
			{ ...trading, coins: 12 },
			purse( { balance: -1 } ),
			purse( { balance: 1.5 } ),
			purse( { today: "2" } ),
			purse( { perDay: undefined } )
		]
	) {
		assert.throws( () => decode( body ), /empire state/i, JSON.stringify( body ).slice( 0, 400 ) );
	}
});

test("a payout is the load's normal price and its profit with the bonus, at what the destination pays now", () => {
	// floor( (value + floor( profit * (100 + worker profit) / 100 )) * sell / 1000 ).
	assert.equal( empirePayout( movingQuote, { profit: 10 } ), 3256853 );
	assert.equal( Math.floor( (2923200 + 578793) * 930 / 1000 ), 3256853 );
	assert.equal( empirePayout( movingQuote, { profit: 0 } ), Math.floor( (2923200 + 526176) * 930 / 1000 ) );
	assert.equal( empirePayout( { value: 1001, profit: 0, sell: 999 }, { profit: 0 } ), 999, "rounded down" );
	assert.equal( empirePayout( { value: 1000, profit: 0, sell: 1 }, { profit: 0 } ), 1 );
	assert.equal( empirePayout( { value: 999, profit: 0, sell: 1 }, { profit: 0 } ), 0 );
	assert.equal( empirePayout( { value: 1000, profit: 100, sell: 2000 }, { profit: 50 } ), 2300 );
	// The largest amounts stay exact: 1e15 at 199.9% is no whole a double holds when multiplied first.
	assert.equal( empirePayout( { value: 1e15 - 1, profit: 0, sell: 1999 }, { profit: 0 } ), 1998999999999998 );
	// What the goods cost is no part of it.
	assert.equal( empirePayout( { ...movingQuote, goods: 1 }, { profit: 10 } ), 3256853 );
	// Where the prices move the payout is an expected one, and a sentence says when it is fixed.
	assert.deepEqual( empireQuoteLines( south, movingQuote, { ...idle, profit: 10 }, true ), [
		"Goods: 3,273,984 gold",
		"Fee: 50,000 gold",
		"Travel time: about 16 min",
		"Expected payout: 3,256,853 gold",
		"Prices move: the payout is fixed when the caravan arrives.",
		"If thieves rob the caravan, the goods and the fee are lost."
	] );
	assert.ok( empireQuoteLines( south, movingQuote, idle ).includes( "Payout on arrival: 3,305,788 gold" ) );
	assert.deepEqual( [ 1120, 930, 935, 1000, 0, 2000 ].map( empireFactor ), [
		"112%",
		"93%",
		"93.5%",
		"100%",
		"0%",
		"200%"
	] );
	// The Send tab writes it so with a market and as it always did without one.
	const { lane, hud } = opened( trading, "send" );
	const moving = paint( hud, lane.state() ).texts;
	assert.ok( moving.includes( "Expected payout: 3,305,788 gold" ), "worker 1 has a bonus of 20%" );
	assert.ok( moving.includes( "Prices move: the payout is fixed when the caravan arrives." ) );
	assert.ok( !moving.some( value => value.startsWith( "Payout on arrival" ) ) );
	const still = opened( opening, "send" );
	const plain = paint( still.hud, still.lane.state() ).texts;
	assert.ok( plain.includes( "Payout on arrival: 654,796 gold" ) );
	assert.ok( !plain.some( value => value.startsWith( "Expected payout" ) || value.startsWith( "Prices move" ) ) );
});

test("the field workers' two requests are one byte each, and asked only for what the window offers", () => {
	const lane = createEmpire();
	const ask = operation => lane.request( { kind: "empire", operation }, 0 );
	assert.deepEqual( [ lane.hireField(), lane.harvest() ], [ null, null ], "no window, no request" );
	lane.receive( frame( trading ), 0 );
	assert.equal( ask( 7 ).opcode, OP_EMPIRE_REQUEST );
	assert.deepEqual( [ ...ask( 7 ).payload ], [ 7 ] );
	assert.deepEqual( [ ...ask( 8 ).payload ], [ 8 ] );
	const with_ = change =>
		lane.receive( frame( pathless( { ...trading, field: change && { ...field, ...change } } ) ), 0 );
	with_( { hireCost: 0 } );
	assert.equal( ask( 7 ), null, "none left to hire" );
	with_( { workers: 3 } );
	assert.equal( ask( 7 ), null, "the town has no more fields" );
	with_( { stored: 0, sells: 0, gold: 0 } );
	assert.equal( ask( 8 ), null, "nothing in store" );
	with_( { room: 0, sells: 0, gold: 0 } );
	assert.equal( ask( 8 ), null, "the market buys nothing" );
	// What the market buys is the server's figure, not the window's sum.
	with_( { room: 0, sells: 1, gold: 2192 } );
	assert.deepEqual( [ ...ask( 8 ).payload ], [ 8 ] );
	with_( null );
	assert.deepEqual( [ ask( 7 ), ask( 8 ) ], [ null, null ], "no fields here" );
	// The window's two buttons ask the same.
	const { lane: board, hud } = opened();
	assert.deepEqual( hud.activate( "empire-field-sell", board.state() ), {
		handled: true,
		command: { kind: "empire", operation: 8 }
	} );
	assert.deepEqual( hud.activate( "empire-field-hire", board.state() ), {
		handled: true,
		command: { kind: "empire", operation: 7 }
	} );
	board.receive(
		frame( pathless( { ...trading, field: { ...field, stored: 0, sells: 0, gold: 0, hireCost: 0 } } ) ),
		0
	);
	assert.deepEqual( hud.activate( "empire-field-sell", board.state() ), { handled: true, command: null } );
	assert.deepEqual( hud.activate( "empire-field-hire", board.state() ), { handled: true, command: null } );
});

test("a worker that stands in another town is shown there and cannot be sent from here", () => {
	const { lane, hud } = opened( trading, "send" );
	const state = lane.state(), third = state.workers[2];
	assert.deepEqual( empireWorkerStatus( third ), {
		text: "Stands in Hotan - send it from the board there",
		tone: "warn"
	} );
	assert.equal(
		empireWorkerStatus( { ...third, town: "" } ).text,
		"Stands in another town - send it from the board there"
	);
	assert.equal( empireWorkerStatus( state.workers[0] ).text, "Idle - ready to be sent" );
	assert.equal(
		empireWorkerStatus( { ...state.workers[1], here: false } ).text.slice( 0, 11 ),
		"On the road",
		"under way"
	);
	assert.equal( empireWorkerBrief( third ), "in Hotan" );
	// The lane builds no request for it, whatever asks.
	assert.equal( lane.send( 2, 1, 1, away.id ), null );
	assert.deepEqual( [ ...lane.send( 2, 1, 1, idle.id ).payload ], [ 1, 2, 1, 1, 12, 0, 0, 0 ] );
	// The Send tab lists it greyed with the reason, and choosing it leaves the leader.
	const drawn = paint( hud, state );
	assert.deepEqual(
		drawn.buttons.filter( button => button.id.startsWith( "empire-worker:" ) ).map( button => [
			button.value,
			button.disabled,
			button.selected
		] ),
		[
			[ "Worker 1: Donkey", false, true ],
			[ "Worker 2: on the road", true, false ],
			[ "Worker 3: in Hotan", true, false ]
		]
	);
	hud.activate( "empire-worker:" + away.id, state );
	assert.equal( hud.choice( state ).leader.id, idle.id );
	assert.equal( hud.activate( "empire-send", state ).command.worker, idle.id );
	// The Workers tab says where it stands; it is improved here all the same.
	hud.activate( "empire-tab:workers", state );
	assert.ok( paint( hud, state ).texts.includes( "Elsewhere: in Hotan" ), "his plate in the list says so in short" );
	hud.activate( "empire-roster:" + away.id, state );
	assert.ok( paint( hud, state ).texts.includes( "Stands in Hotan - send it from the board there" ) );
	lane.receive(
		frame( pathless( { ...trading, workers: [ { ...away, upgrades: [ speedTrack ], nextTransport: horse } ] } ) ),
		0
	);
	assert.deepEqual( [ ...lane.improve( away.id, 1 ).payload ], [ 6, 14, 0, 0, 0, 1 ] );
	assert.deepEqual( [ ...lane.improve( away.id, 0 ).payload ], [ 6, 14, 0, 0, 0, 0 ] );
	// With only such workers free nothing is sent, and the tab says why.
	hud.activate( "empire-tab:send", lane.state() );
	const none = paint( hud, lane.state() );
	assert.equal( hud.choice( lane.state() ).leader, null );
	assert.equal( none.button( "empire-send" ).disabled, true );
	assert.equal( hud.activate( "empire-send", lane.state() ).command, null );
	assert.ok( none.texts.join( " " ).includes( "None of your free workers stands here." ) );
});

test("an overfull town's market, which sells its goods below the normal price, opens the window like any other", () => {
	// The server's market_glut_percent is at most 10: 900 at twice the normal stock.
	for ( const buy of [ 900, 936, 999 ] ) {
		const read =
			decode( { ...trading, market: { ...market, buy, stock: 200, history: [ 1000, 957, 900 ] } } ).market;
		assert.deepEqual( [ read.buy, read.stock, read.history ], [ buy, 200, [ 1000, 957, 900 ] ] );
	}
	assert.equal( empirePriceLine( "Hotan", { ...market, buy: 936 } ), "Price of Hotan's goods now: 93.6% of normal" );
	assert.equal( empirePriceState( 900 ).word, "normal" );
	assert.deepEqual( empireChart( { buy: 936, history: [ 1000, 900 ] } ).ticks, [ 1100, 1000, 900 ] );
});

test("the Market tab says the price in percent and in one word, the stock, the last hours and where the goods sell best", () => {
	assert.equal( empirePriceLine( "Jangan", market ), "Price of Jangan's goods now: 112% of normal" );
	assert.equal( empireStockLine( market ), "Stock: 64% of normal" );
	assert.equal( empireStockLine( { stock: -12 } ), "Stock: -12% of normal" );
	assert.deepEqual( [ 1000, 1049, 1050, 1299, 1300, 1900 ].map( buy => empirePriceState( buy ).word ), [
		"normal",
		"normal",
		"dear",
		"dear",
		"very dear",
		"very dear"
	] );
	assert.deepEqual( [ 1000, 1120, 1500 ].map( buy => empirePriceState( buy ).ink ), [ "good", "warn", "bad" ] );
	// Best first; towns that pay the same keep their order, and one is the best.
	assert.deepEqual( empireSaleRows( market ), [
		{ name: "Hotan", pays: "100%", best: true },
		{ name: "Donwhang", pays: "93%", best: false }
	] );
	const even = empireSaleRows( { sells: [ { id: 1, name: "A", factor: 900 }, { id: 2, name: "B", factor: 900 } ] } );
	assert.deepEqual( even.map( row => [ row.name, row.best ] ), [ [ "A", true ], [ "B", false ] ] );
	// The chart: the hours, then now; its axis ends on whole tens of percent.
	assert.deepEqual( empireChart( market ), {
		points: [ 1000, 1000, 1040, 1085, 1150, 1120, 1120 ],
		low: 1000,
		high: 1200,
		ticks: [ 1200, 1100, 1000 ],
		hours: 6
	} );
	assert.deepEqual(
		empireChart( { buy: 1000, history: [] } ).ticks,
		[ 1100, 1050, 1000 ],
		"a flat price has an axis"
	);
	assert.deepEqual( empireChart( { buy: 1000, history: [ 870, 1901 ] } ).ticks, [ 2000, 1400, 800 ] );
	const { lane, hud } = opened( trading, "market" );
	const drawn = paint( hud, lane.state() );
	for (
		const want of [
			"Market of Jangan",
			"Price of Jangan's goods now: 112% of normal",
			"dear",
			"Stock: 64% of normal",
			"Price over the last 6 hours",
			"120%",
			"110%",
			"6 h ago",
			"now",
			"Where Jangan's goods sell now",
			"Hotan",
			"best price now",
			"Donwhang",
			"93%",
			"A town asks more for its goods the more of them are bought, and pays less for goods it was brought much of lately."
		]
	) {
		assert.ok( drawn.texts.includes( want ), "the tab writes: " + want );
	}
	assert.equal( drawn.texts.filter( value => value === "best price now" ).length, 1 );
	assert.ok( drawn.texts.indexOf( "Hotan" ) < drawn.texts.indexOf( "Donwhang" ), "best first" );
	// The Send tab names what every destination pays, and the best of them.
	hud.activate( "empire-tab:send", lane.state() );
	const send = paint( hud, lane.state() );
	assert.deepEqual(
		send.buttons.filter( button => button.id.startsWith( "empire-route:" ) ).map( button => button.value ),
		[
			"Donwhang, pays 93%",
			"Hotan, pays 100%"
		]
	);
	assert.ok( send.texts.includes( "Destination, and what it pays for Jangan's goods now" ) );
	assert.ok( send.texts.includes( "Best price now: Hotan, 100%" ) );
	const still = opened( opening, "send" );
	assert.ok( paint( still.hud, still.lane.state() ).texts.includes( "Destination" ) );
});

test("the tabs are those the server's state has, and their row fits the window", () => {
	const ids = body => empireTabs( decode( body ) ).map( row => row.id );
	assert.deepEqual( ids( opening ), [ "workers", "send", "history" ] );
	assert.deepEqual( ids( { ...opening, wanted: [] } ), [ "workers", "send", "history", "wanted" ] );
	assert.deepEqual( ids( { ...opening, market } ), [ "workers", "send", "market", "history" ] );
	assert.deepEqual( ids( trading ), [ "workers", "send", "market", "history", "wanted" ] );
	// A tab the state has not cannot be opened, and one that left shows the workers again.
	const { lane, hud } = opened( opening, "market" );
	assert.equal( hud.tab(), "workers" );
	const here = opened( trading, "market" );
	assert.equal( here.hud.tab(), "market" );
	here.lane.receive( frame( pathless( { ...trading, market: null } ) ), 0 );
	const fallen = paint( here.hud, here.lane.state() );
	assert.ok( fallen.texts.includes( "Field workers  1 / 3" ), "the Workers tab is shown" );
	assert.equal( fallen.button( "empire-tab:workers" ).selected, true );
	assert.equal( fallen.button( "empire-tab:market" ), undefined );
	assert.ok( paint( hud, lane.state() ).windows.length );
	// The row: every tab as wide as its word needs, none on another, inside its room; too many go on below.
	const tabs = [ "Workers", "Send caravan", "Market", "History", "Wanted" ].map( ( word, index ) => ({
		id: word,
		word,
		selected: index === 2
	}) );
	for ( const pen of PENS ) {
		for ( const room of [ BODY_WIDTH, 300, 120 ] ) {
			const row = empireTabRow( pen, tabs, [ 18, 44, room ] );
			disjoint( row.items, "tabs in " + room + " at line " + pen.line );
			within( row.items, [ 18, 44, room, row.height ], "tabs in " + room + " at line " + pen.line );
			assert.equal( row.items.length, 5 );
			for ( const item of row.items ) {
				assert.ok( item.rect[2] >= Math.min( room, pen.measure( item.value ) + 8 ), item.value );
			}
			assert.deepEqual( row.items.map( item => item.selected ), [ false, false, true, false, false ] );
		}
	}
	const one = empireTabRow( PENS[0], tabs, [ 18, 44, BODY_WIDTH ] );
	assert.equal( new Set( one.items.map( item => item.rect[1] ) ).size, 1, "five tabs stand in one row" );
	assert.equal( one.height, 36, "and the row is as tall as it always was" );
	assert.ok( new Set( empireTabRow( PENS[0], tabs, [ 18, 44, 300 ] ).items.map( item => item.rect[1] ) ).size > 1 );
});

test("the Wanted tab ranks the bounties and writes the rule out", () => {
	assert.deepEqual( empireWantedRows( wanted ), [
		{ rank: "1.", name: "Thief", gold: "35,000 gold" },
		{ rank: "2.", name: "Cutpurse", gold: "1,200 gold" }
	] );
	const { lane, hud } = opened( trading, "wanted" );
	const drawn = paint( hud, lane.state() );
	const rule = "A thief who sells stolen goods gets a bounty on his head. It never expires. " +
		"A hunter who kills him takes all of it.";
	for ( const want of [ "Wanted thieves", "1.", "Thief", "35,000 gold", "2.", "Cutpurse", "1,200 gold", rule ] ) {
		assert.ok( drawn.texts.includes( want ), "the tab writes: " + want );
	}
	// A row reads rank, thief, gold from left to right on one line.
	const place = value => drawn.places.find( row => row[0] === value )[2];
	assert.ok( place( "2." )[0] < place( "Cutpurse" )[0] && place( "Cutpurse" )[0] < place( "1,200 gold" )[0] );
	assert.deepEqual( [ place( "2." )[1], place( "1,200 gold" )[1] ], [
		place( "Cutpurse" )[1],
		place( "Cutpurse" )[1]
	] );
	assert.ok( place( "35,000 gold" )[1] < place( "1,200 gold" )[1], "highest first" );
	lane.receive( frame( pathless( { ...trading, wanted: [] } ) ), 0 );
	const empty = paint( hud, lane.state() );
	assert.ok( empty.texts.includes( "Nobody has a bounty on his head." ) );
	assert.ok( empty.texts.includes( rule ) );
});

test("a step that costs Empire coins says so, is greyed while the purse is short, and the purse stands at the window's foot", () => {
	assert.equal( empirePurseLine( coins ), "Empire coins: 12   (2 of 5 earned today, next coin: 3 / 5 stacks)" );
	assert.deepEqual( [ empirePrice( 3000000 ), empirePrice( 3000000, 1 ), empirePrice( 3000000, 20 ) ], [
		"3,000,000 gold",
		"3,000,000 gold + 1 coin",
		"3,000,000 gold + 20 coins"
	] );
	assert.deepEqual(
		[ [ coins, 12 ], [ coins, 13 ], [ coins, 0 ], [ null, 13 ], [ undefined, 0 ] ].map( ( [purse, due] ) =>
			empireAffordable( purse, due )
		),
		[ true, false, true, true, true ]
	);
	const dear = { ...speedTrack, nextCoins: 13 }, cheap = { ...speedTrack, nextCoins: 2 };
	const state = decode( trading );
	assert.deepEqual(
		[ empireUpgradeRow( cheap, state, coins ).button, empireUpgradeRow( cheap, state, coins ).affordable ],
		[ "Upgrade: 1,000,000 gold + 2 coins", true ]
	);
	assert.equal( empireUpgradeRow( dear, state, coins ).affordable, false );
	assert.equal(
		empireUpgradeRow( { ...dear, level: 5, nextCost: 0 }, state, coins ).affordable,
		true,
		"nothing to buy"
	);
	// Where the Empire has no coins nothing is said of them, whatever a price names.
	assert.deepEqual( [
		empireUpgradeRow( dear, state, null ).button,
		empireUpgradeRow( dear, state, null ).affordable
	], [
		"Upgrade: 1,000,000 gold",
		true
	] );
	const leader = { ...idle, nextTransport: { ...horse, coins: 13, resets: true } };
	assert.deepEqual( empireTransportOffer( leader, coins ), {
		title: "Next: Horse",
		button: "Buy Horse: 3,000,000 gold + 13 coins",
		shortButton: "Buy: 3,000,000 gold + 13 coins",
		note: "Upgrades start anew",
		affordable: false
	} );
	assert.equal( empireTransportOffer( leader, null ).button, "Buy Horse: 3,000,000 gold" );
	// The tooltips name the whole price and warn of a short purse.
	const values = rows => rows.map( row => row.value );
	assert.deepEqual( values( empireTransportTooltip( leader, coins ) ).slice( -4 ), [
		"Upgrades start again at level 0 with a new animal.",
		"Needs 13 Empire coins. You hold 12.",
		" ",
		"Price 3,000,000 gold + 13 coins"
	] );
	assert.deepEqual( values( empireUpgradeTooltip( idle, cheap, state, coins ) ).slice( -2 ), [
		" ",
		"Price 1,000,000 gold + 2 coins"
	] );
	assert.ok(
		values( empireUpgradeTooltip( idle, { ...cheap, nextCoins: 1 }, state, { ...coins, balance: 0 } ) )
			.includes( "Needs 1 Empire coin. You hold 0." )
	);
	assert.equal( values( empireTransportTooltip( leader, null ) ).at( -1 ), "Price 3,000,000 gold" );
	// The painted window: the buttons, greyed or not, and the purse on every tab with its tooltip.
	const body = {
		...trading,
		workers: [ {
			...idle,
			nextTransport: { ...horse, coins: 13 },
			upgrades: [ cheap, { ...dear, track: "PROFIT" } ]
		} ]
	};
	const { lane, hud } = opened( body );
	const drawn = paint( hud, lane.state() );
	assert.deepEqual(
		[ "empire-improve:12:1", "empire-improve:12:2", "empire-improve:12:0" ].map( id => [
			drawn.button( id ).value,
			drawn.button( id ).disabled
		] ),
		[
			[ "Upgrade: 1,000,000 gold + 2 coins", false ],
			[ "Upgrade: 1,000,000 gold + 13 coins", true ],
			[ "Buy Horse: 3,000,000 gold + 13 coins", true ]
		]
	);
	assert.ok(
		values( hud.tooltip( "empire-improve:12:2", lane.state() ) ).includes( "Needs 13 Empire coins. You hold 12." )
	);
	for ( const tab of [ "workers", "send", "market", "history", "wanted" ] ) {
		hud.activate( "empire-tab:" + tab, lane.state() );
		const shown = paint( hud, lane.state() );
		assert.equal(
			shown.texts.filter( value => value === empirePurseLine( coins ) ).length,
			1,
			tab
		);
		assert.ok( shown.controls.some( control => control.id === "empire-coins" && control.kind === "region" ), tab );
	}
	assert.equal( values( hud.tooltip( "empire-coins", lane.state() ) )[0], "Empire coins" );
	// Coins off: no purse, no tooltip, no coin in any price, nothing greyed.
	lane.receive( frame( pathless( { ...body, coins: null } ) ), 0 );
	hud.activate( "empire-tab:workers", lane.state() );
	const off = paint( hud, lane.state() );
	assert.ok( !off.texts.some( value => /coin/i.test( value ) ) );
	assert.ok(
		!off.buttons.some( button =>
			/coin/i.test( button.value ) || button.id.startsWith( "empire-improve:" ) && button.disabled
		)
	);
	assert.equal( hud.tooltip( "empire-coins", lane.state() ), null );
	// The foot: the server's line wraps into what the purse leaves, and neither lies on the other.
	for ( const pen of PENS ) {
		const foot = empireFoot( pen, {
			message: LONG + " " + LONG,
			tone: "bad",
			coins: hardest().coins
		}, [
			18,
			600,
			BODY_WIDTH
		], 2 );
		disjoint( foot.items, "foot at line " + pen.line );
		within( foot.items, [ 18, 600, BODY_WIDTH, foot.height ], "foot at line " + pen.line );
		assert.equal(
			empireFoot( pen, { message: "", tone: "", coins: null }, [ 18, 600, BODY_WIDTH ], 2 ).height,
			2 * pen.line
		);
	}
});

test("no two texts, buttons or pictures of the new tabs and blocks share a pixel, whatever the names and the font", () => {
	for (
		const body of [ trading, hardest(), {
			...hardest(),
			market: { ...hardest().market, history: [], sells: [] },
			wanted: []
		} ]
	) {
		const { lane, hud } = opened( body, "send" );
		const state = lane.state();
		for ( const pen of PENS ) {
			const what = state.town.slice( 0, 12 ) + " at line " + pen.line;
			const tab = empireMarketTab( pen, state, state.market, [ 18, 80, BODY_WIDTH ] );
			disjoint( tab.items, "market " + what );
			within( tab.items, [ 18, 80, BODY_WIDTH, tab.height ], "market " + what );
			// The chart's lines stay inside its panel, and its panel is the only one.
			const panels = tab.items.filter( item => item.kind === "panel" );
			assert.equal( panels.length, 1 );
			const steps = tab.items.filter( item => item.kind === "mark" && item.rect[2] !== 8 );
			assert.ok( steps.length >= state.market.history.length + 1, "a step per hour and one for now" );
			within( steps, panels[0].rect, "chart " + what );
			// The axis' names stand beside the plot, not on it.
			for ( const step of steps ) {
				for ( const text of tab.items.filter( item => item.kind === "text" ) ) {
					assert.ok( apart( step, text ), "chart " + what + ": the line crosses " + text.value );
				}
			}
			const list = empireWantedTab( pen, state.wanted, [ 18, 80, BODY_WIDTH ] );
			disjoint( list.items, "wanted " + what );
			within( list.items, [ 18, 80, BODY_WIDTH, list.height ], "wanted " + what );
			for ( const width of [ BODY_WIDTH, 520, 360 ] ) {
				for (
					const change of [ {}, { stored: 0, sells: 0, gold: 0 }, { hireCost: 0 }, {
						stored: state.field.capacity
					} ]
				) {
					const card = empireFieldCard( pen, { ...state.field, ...change }, [ 18, 80, width ] );
					disjoint( card.items, "fields " + width + " " + what );
					within( card.items, [ 18, 80, width, card.height ], "fields " + width + " " + what );
					for ( const item of card.items.filter( item => item.kind === "button" ) ) {
						assert.ok( item.rect[2] >= Math.min( width - 20, pen.measure( item.value ) + 8 ), item.value );
					}
				}
			}
			const send = empireSendColumn( pen, state, hud.choice( state ), [ 18, 80 ] );
			disjoint( send.items, "send " + what );
			within( send.items, [ 18, 80, 420, send.height ], "send " + what );
			// A worker's card with prices of a million millions and thousands of
			// coins: every caption fits its button.
			const worker = {
				...state.workers[1],
				nextTransport: { ...state.workers[1].nextTransport, cost: 999999999999, coins: 9999 },
				upgrades: state.workers[1].upgrades.map( upgrade => ({
					...upgrade,
					level: 0,
					nextCost: 999999999999,
					nextCoins: 9999
				}) )
			};
			const card = empireWorkerCard( pen, { row: worker, recovery: state, purse: state.coins }, [
				18,
				80,
				BODY_WIDTH
			] );
			disjoint( card.items, "card " + what );
			within( card.items, [ 18, 80, BODY_WIDTH, card.height ], "card " + what );
			for ( const item of card.items.filter( item => item.kind === "button" ) ) {
				assert.ok( item.rect[2] >= pen.measure( item.value ) + 8, what + ": " + item.value );
			}
			// The Workers tab with the Fields card first: whoever is chosen and
			// whatever the room, nothing in it lies on another thing or leaves it.
			for ( const room of [ 300, 526, 658, 2000 ] ) {
				for ( const row of state.workers ) {
					const tab = empireWorkersTab( pen, state, {
						body: [ 18, 80, BODY_WIDTH ],
						room,
						picked: row.id,
						scroll: 0
					} );
					assert.equal( tab.shown, row.id );
					disjoint( tab.items, "worker " + row.number + " in " + room + " " + what );
					within( tab.items, [ 18, 80, BODY_WIDTH, tab.height ], "worker " + row.number + " " + what );
				}
			}
		}
	}
});

test("the painted window fits both screens on every tab, and nothing in it lies on another thing", () => {
	// The fullest board a live town has: eight workers, seven other towns, every list at its bound.
	const towns = [
		"Donwhang",
		"Hotan",
		"Samarkand",
		"Constantinople",
		"Alexandria North",
		"Alexandria South",
		"Bandit Den"
	]
		.map( ( name, index ) => ({ ...donwhang, id: index + 2, name }) );
	const fullest = {
		...trading,
		message: "You do not have enough gold for that.",
		tone: "bad",
		workers: Array.from( { length: 8 }, ( _, index ) => ({
			...(index % 3 ? busy : idle),
			id: index + 1,
			number: index + 1,
			here: index % 2 === 0,
			town: "Constantinople"
		}) ),
		routes: towns,
		market: {
			buy: 1900,
			stock: 12,
			history: Array.from( { length: 24 }, ( _, index ) => 1000 + index * 39 ),
			sells: towns.map( ( town, index ) => ({ id: town.id, name: town.name, factor: 1000 - index * 37 }) )
		},
		wanted: Array.from(
			{ length: 10 },
			( _, index ) => ({ name: "Thief number " + index, gold: 900000000 - index })
		)
	};
	for ( const body of [ trading, fullest ] ) {
		const { lane, hud } = opened( body );
		for ( const tab of [ "workers", "send", "market", "history", "wanted" ] ) {
			hud.activate( "empire-tab:" + tab, lane.state() );
			for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
				const what = tab + " at " + screenWidth + "x" + screenHeight;
				const drawn = paint( hud, lane.state(), screenHeight, screenWidth );
				const [x, y, width, height] = drawn.windows[0].rect;
				assert.ok(
					x >= 0 && y >= 0 && x + width <= screenWidth && y + height <= screenHeight,
					what + ": the window"
				);
				assert.equal( drawn.button( "empire-tab:" + tab ).selected, true, what );
				// The five tabs stand in one row.
				const tabs = drawn.buttons.filter( button => button.id.startsWith( "empire-tab:" ) );
				assert.equal( tabs.length, 5, what );
				assert.equal( new Set( tabs.map( button => button.rect[1] ) ).size, 1, what + ": one row of tabs" );
				// Left out: a slot's one letter, drawn in its picture's slot, and
				// the black shadow under a town's name on the map.
				const shadow = color => color[0] + color[1] + color[2] === 0;
				const solid = [
					...drawn.places.filter( row => row[0].length > 1 && !shadow( row[1] ) ).map( row => ({
						kind: "text",
						value: row[0],
						rect: row[2]
					}) ),
					...drawn.buttons.map( button => ({ kind: "button", value: button.value, rect: button.rect }) )
				];
				disjoint( solid, what );
				within( solid, [ x, y, width, height ], what );
			}
		}
	}
});
