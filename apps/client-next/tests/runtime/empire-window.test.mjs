/*
===========================================================================

empire-window.test.mjs - the Empire window

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). The window works out a caravan's
travel time and payout as the server does, offers a worker only the loads
his transport carries, draws a transport's picture from its item's icon,
writes its three tabs out in full, shows the card of the chosen worker,
draws the routes to a town on a rough map, asks for the caravan that is shown, and
asks for its lists again every few seconds while it is open. The lane has
its own test (empire.test.mjs), and so have the words of a worker's
figures and the tooltip of his next step (empire-tooltip.test.mjs), and
the Workers tab's list, its choice and its faces (empire-roster.test.mjs).

The window's places come from pure layouts (empire-window-layout.ts).
The tests read its rectangles and prove, for short and for the longest
names, small and large fonts and both screen sizes, that no two texts,
buttons or pictures of a tab share a pixel and that nothing leaves its
card or the window. The proofs are shared (helpers/empire-layout-proofs.mjs)
with the test of the upgrades that belong to the animal
(empire-upgrade-reset.test.mjs).

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import {
	armourTrack,
	arrived,
	busy,
	donwhang,
	frame,
	horse,
	hotan,
	idle,
	north,
	opening,
	refreshing,
	sold,
	south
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
	empireAge,
	empireGold,
	empireHistoryRow,
	empireMinutes,
	empirePayout,
	empireQuoteLines,
	empireTransportOffer,
	empireTravelSeconds,
	empireTravelTime,
	empireUpgradeRow,
	empireWorkerStatus
} = await load( "foundation/ui/empire-layout.ts" );
const { empireMapRect, empireRouteMap } = await load( "foundation/ui/empire-route-map.ts" );
const { worldMapOverviewTiles } = await load( "foundation/ui/world-map.ts" );
const { empireHistoryTable, empireWorkerCard } = await load( "foundation/ui/empire-window-layout.ts" );
const { empireSendColumn } = await load( "foundation/ui/empire-send-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );
const { empireQuoteAllowed, EMPIRE_CLOSE_ID, EMPIRE_HIRE_ID, EMPIRE_SEND_ID } = await load(
	"runtime/ui/hud/empire-window.ts"
);

/*
================
opened

A lane and a window that hold the given body, on the given tab.
================
*/
function opened( body = opening, tab = "workers", picture = /** @type {any} */ (undefined) ) {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( body ), 0, picture );
	hud.reconcile( lane.state(), 0 );
	hud.activate( "empire-tab:" + tab, lane.state() );
	return { lane, hud };
}

test("the window works out a caravan's travel time and payout as the server does", () => {
	// length / worker speed + ferry seconds.
	assert.equal( empireTravelSeconds( south, idle ), 37162 / 40 + 10 );
	assert.equal( empireTravelSeconds( south, busy ), 37162 / 50 + 10 );
	assert.equal( empireTravelSeconds( north, idle ), 1200 );
	assert.equal( empireTravelSeconds( south, { speed: 0 } ), 10, "a worker without a speed walks nowhere" );
	assert.equal( empireTravelTime( south, idle ), "about 16 min" );
	assert.equal( empireTravelTime( north, idle ), "about 20 min" );
	assert.equal( empireTravelTime( { length: 2000, ferrySeconds: 0 }, idle ), "less than 1 min" );
	assert.equal( empireMinutes( 0 ), "less than 1 min" );
	// Without markets a load is worth its goods and sells at the normal
	// price: goods + floor( profit * (100 + worker profit) / 100 ).
	assert.equal( empirePayout( sold( south.quotes[0] ), idle ), 584640 + 70156 );
	assert.equal( empirePayout( sold( south.quotes[0] ), busy ), 584640 + 58464 );
	assert.equal(
		empirePayout( sold( { goods: 100, profit: 33 } ), { profit: 10 } ),
		136,
		"the bonus is rounded down"
	);
	assert.deepEqual( empireQuoteLines( south, sold( south.quotes[0] ), idle ), [
		"Goods: 584,640 gold",
		"Fee: 50,000 gold",
		"Travel time: about 16 min",
		"Payout on arrival: 654,796 gold",
		"If thieves rob the caravan, the goods and the fee are lost."
	] );
	assert.equal( empireGold( 1234567 ), "1,234,567" );
	// Only loads of the worker's largest size or less may be chosen for him.
	assert.equal( empireQuoteAllowed( south.quotes[0], idle ), true );
	assert.equal( empireQuoteAllowed( south.quotes[1], idle ), false );
	assert.equal( empireQuoteAllowed( south.quotes[1], busy ), true );
});

test("a transport's picture is the icon of the item its codename names", () => {
	const icons = new Map( [ [ "ITEM_COS_T_DONKEY", "item\\etc\\cos_t_donkey.ddj" ] ] );
	const { lane, hud } = opened( opening, "workers", codename => icons.get( codename ) );
	const [first, second] = lane.state().workers;
	assert.equal( first.transport.picture, "item\\etc\\cos_t_donkey.ddj" );
	assert.equal( first.nextTransport.picture, "", "an item the client does not know has no picture" );
	assert.equal( second.transport.picture, "" );
	// The window asks for the known icon's image and for nothing it cannot
	// name: the donkey is the first worker's face in the list and on his
	// card, and the animal he leads.
	const drawn = paint( hud, lane.state() );
	assert.deepEqual( [ ...new Set( drawn.pictures.map( picture => picture.path ) ) ], [
		"/assets/images/Media_extracted/icon/item/etc/cos_t_donkey.png"
	] );
	assert.deepEqual( drawn.pictures.map( picture => picture.rect.slice( 2 ) ), [ [ 32, 32 ], [ 40, 40 ], [
		32,
		32
	] ] );
	// A transport whose image is not there shows its first letter in a plain slot.
	for ( const letter of [ "D", "H", "C" ] ) assert.ok( drawn.texts.includes( letter ), letter );
});

test("the Workers tab shows the chosen worker's status, figures and upgrades in full", () => {
	assert.deepEqual( paint( createEmpireHud(), undefined ).windows, [], "nothing is drawn without a window" );
	const { lane, hud } = opened( { ...opening, message: "Not enough gold.", tone: "bad" } );
	const first = paint( hud, lane.state() );
	assert.equal( first.windows[0].title, "Empire - Jangan" );
	assert.deepEqual( first.closes, [ EMPIRE_CLOSE_ID ] );
	assert.deepEqual( first.buttons.map( button => [ button.id, button.value, button.disabled, button.selected ] ), [
		[ "empire-tab:workers", "Workers", false, true ],
		[ "empire-tab:send", "Send caravan", false, false ],
		[ "empire-tab:history", "History", false, false ],
		[ "empire-improve:12:0", "Buy Horse: 3,000,000 gold", false, false ],
		[ "empire-improve:12:1", "Upgrade: 1,000,000 gold", false, false ],
		[ "empire-improve:12:2", "Upgrade: 2,500,000 gold", false, false ],
		[ "empire-improve:12:4", "Upgrade: 800,000 gold", false, false ]
	] );
	for (
		const want of [
			"Worker 1",
			"Idle - ready to be sent",
			"Figures",
			"Speed",
			"4.0 ms",
			"Profit bonus",
			"+20%",
			"HP",
			"20,000",
			"HP recovery",
			"1.0% every 5 s",
			"Capacity",
			"2 stars",
			"Upgrades",
			"0 / 5",
			"+0% -> +10% speed",
			"Profit",
			"2 / 5",
			"+20% -> +30% profit",
			"Armour",
			"5 / 5",
			"+50% HP",
			"Fully upgraded",
			"Recovery",
			"1.0% -> 1.5% HP every 5 s",
			"Transport",
			"Donkey",
			"Current transport",
			"Next: Horse",
			"Worker 2",
			"+ Hire worker 3: 5,000,000 gold",
			"Not enough gold."
		]
	) {
		assert.ok( first.texts.includes( want ), "the window writes: " + want );
	}
	// The card is the chosen worker's alone: the other one's is shown when
	// his plate is pressed.
	const others = [ "Camel", "This worker has nothing to upgrade.", "This is the best transport." ];
	for ( const other of others ) assert.ok( !first.texts.includes( other ), "not on the card: " + other );
	hud.activate( "empire-roster:" + busy.id, lane.state() );
	const second = paint( hud, lane.state() );
	for ( const other of others ) assert.ok( second.texts.includes( other ), "the window writes: " + other );
	assert.ok( !second.texts.includes( "Next: Horse" ) );
	assert.equal( second.buttons.filter( button => button.id.startsWith( "empire-improve:" ) ).length, 0 );
	hud.activate( "empire-roster:" + idle.id, lane.state() );
	// What a next step changes is in its tooltip, not in the card.
	assert.ok( !first.texts.some( value => /hit points|largest load|->.*stars/i.test( value ) ) );
	// A status too long for its column is wrapped, not cut.
	assert.ok( second.texts.join( " " ).includes( "On the road to Hotan, 3 stars, about 9 min, pays 900,000" ) );
	assert.deepEqual( first.colors.get( "Not enough gold." ), [ 0.95, 0.42, 0.38, 1 ], "a bad line is red" );
	assert.deepEqual(
		first.colors.get( "Idle - ready to be sent" ),
		[ 0.47, 0.9, 0.47, 1 ],
		"an idle worker is green"
	);
	// No text is given a box narrower than its words, so none is shortened.
	for ( const [value, , rect] of first.places ) assert.ok( rect[2] >= value.length * 6, value );
	// The words of a status and of a row.
	assert.equal(
		empireWorkerStatus( { state: "queued", job: busy.job } ).text,
		"Waiting for a free place on the road"
	);
	assert.equal( empireWorkerStatus( { state: "walking", job: null } ).text, "On the road" );
	assert.equal( empireUpgradeRow( armourTrack, lane.state() ).button, null );
	assert.equal( empireTransportOffer( busy ), null );
	assert.deepEqual( empireTransportOffer( idle ), {
		title: "Next: Horse",
		button: "Buy Horse: 3,000,000 gold",
		shortButton: "Buy: 3,000,000 gold",
		note: null,
		affordable: true
	} );
	assert.equal(
		empireTransportOffer( { ...idle, nextTransport: { ...horse, resets: true } } ).note,
		"Upgrades start anew"
	);
	// The improve and hire buttons ask for what they say.
	assert.deepEqual( hud.activate( "empire-improve:12:2", lane.state() ).command, {
		kind: "empire",
		operation: 6,
		worker: 12,
		what: 2
	} );
	assert.deepEqual( hud.activate( "empire-improve:12:4", lane.state() ).command, {
		kind: "empire",
		operation: 6,
		worker: 12,
		what: 4
	} );
	assert.equal( hud.activate( "empire-improve:12:5", lane.state() ).command, null );
	assert.equal( hud.activate( "empire-improve:12:9", lane.state() ).command, null );
	assert.deepEqual( hud.activate( EMPIRE_HIRE_ID, lane.state() ).command, { kind: "empire", operation: 5 } );
});

test("the painted window has a region of the pointer for every next step, which takes no click", () => {
	const { lane, hud } = opened();
	const drawn = paint( hud, lane.state() );
	assert.deepEqual(
		drawn.controls.filter( control => control.kind === "region" ).map( control => [ control.id, control.label ] ),
		[
			[ "empire-tip:12:0", "Next: Horse" ],
			[ "empire-tip:12:1", "Speed" ],
			[ "empire-tip:12:2", "Profit" ],
			[ "empire-tip:12:4", "Recovery" ]
		]
	);
	assert.deepEqual( hud.activate( "empire-tip:12:1", lane.state() ), { handled: true, command: null } );
});

// The longest name the lane lets through, with and without spaces.
const LONG_WORDS = "Hidden path through the northern mountain pass of the old silk roads";
const LONG_WORD = "Supercalifragilisticexpialidocious_and_then_some_more_of_the_same";
/*
================
hardWorkers

Workers whose cards are hard to lay out: the fixture's two, one on the
road to a town with the longest name, one whose transports have the
longest names and whose figures and prices are as large as the lane
takes (a recovery rate's bound is its own), and one with ten-level tracks.
Each of the last two has all four tracks and a next transport that starts
the upgrades again.
================
*/
function hardWorkers() {
	const huge = Number.MAX_SAFE_INTEGER;
	const lane = createEmpire();
	lane.receive(
		frame( {
			...opening,
			workers: [
				idle,
				busy,
				{
					...busy,
					id: 3,
					number: 3,
					job: { to: LONG_WORDS.slice( 0, 64 ), stars: 5, minutes: 99999, payout: huge }
				},
				{
					...idle,
					id: 4,
					number: 255,
					speed: 123456.7,
					profit: 1000000,
					hp: huge,
					recovery: 1000,
					maxStars: 5,
					transport: { ...idle.transport, name: LONG_WORD.slice( 0, 64 ) },
					nextTransport: {
						...idle.nextTransport,
						name: LONG_WORDS.slice( 0, 64 ),
						cost: huge,
						hp: huge,
						speed: 123456.7,
						maxStars: 5,
						resets: true
					},
					upgrades: idle.upgrades.map( upgrade => ({
						...upgrade,
						level: 3,
						max: 100,
						percent: upgrade.track === "RECOVERY" ? 1000 : huge,
						nextCost: huge,
						nextPercent: upgrade.track === "RECOVERY" ? 1000 : huge
					}) )
				},
				{
					...idle,
					id: 5,
					number: 5,
					state: "queued",
					nextTransport: { ...horse, resets: true },
					upgrades: idle.upgrades.map( row => ({ ...row, max: 10 }) )
				}
			]
		} ),
		0
	);
	return lane.state();
}

test("no two texts, buttons or pictures of a worker's card share a pixel, whatever the names and the font", () => {
	const state = hardWorkers();
	for ( const pen of PENS ) {
		for ( const row of state.workers ) {
			const what = "worker " + row.number + " at line " + pen.line;
			const card = empireWorkerCard( pen, { row, recovery: state }, [ 18, 80, BODY_WIDTH ] );
			disjoint( card.items, what );
			// Every track of the worker has its row.
			assert.equal( card.items.filter( item => item.kind === "pip" ).length > 0, row.upgrades.length > 0, what );
			for ( const name of row.upgrades.length ? [ "Speed", "Profit", "Armour", "Recovery" ] : [] ) {
				assert.ok( card.items.some( item => item.kind === "text" && item.value === name ), what + ": " + name );
			}
			// The card is the first item, as tall as the block says, and holds the rest.
			assert.deepEqual( card.items[0], {
				kind: "panel",
				rect: [ 18, 80, BODY_WIDTH, card.height ],
				ground: "card"
			} );
			within( card.items, card.items[0].rect, what );
			// No text is shortened: its box is as wide as its words, and a button holds its caption.
			for ( const item of card.items ) {
				if ( item.kind === "text" ) {
					assert.ok( item.rect[2] >= pen.measure( item.value ), what + ": " + item.value );
				}
				if ( item.kind === "button" ) {
					assert.ok( item.rect[2] >= pen.measure( item.value ) + 8, what + ": " + item.value );
				}
			}
			// The places the pointer rests on for a tooltip share no pixel with
			// one another, and each holds the button of its step.
			const hovers = card.items.filter( item => item.kind === "hover" );
			hovers.forEach( ( hover, index ) => {
				const button = card.items.find( item =>
					item.kind === "button" && item.id === hover.id.replace( "empire-tip:", "empire-improve:" )
				);
				within( [ button ], hover.rect, what + ": the button of " + hover.id );
				for ( const other of hovers.slice( index + 1 ) ) {
					assert.ok(
						hover.rect[1] + hover.rect[3] <= other.rect[1] ||
							other.rect[1] + other.rect[3] <= hover.rect[1],
						what + ": " + hover.id + " lies on " + other.id
					);
				}
			} );
			// The upgrades start under the figures and the transport, whichever
			// is taller. The next transport's panel and its hover are grounds:
			// what stands on them is held to the same rule.
			const top = value => card.items.find( item => item.kind === "text" && item.value === value ).rect[1];
			const columns = card.items.filter( item =>
				item.rect[1] > top( "Figures" ) && item.rect[1] < top( "Upgrades" ) && item.kind !== "panel"
			);
			assert.ok( top( "Transport" ) < top( "Upgrades" ), what + ": the transport stands over the upgrades" );
			for ( const item of columns ) {
				assert.ok( item.rect[1] + item.rect[3] <= top( "Upgrades" ), what + ": " + item.kind );
			}
		}
	}
	// The whole text of every card is there: wrapped, never dropped.
	const words = empireWorkerCard( PENS[0], { row: state.workers[3], recovery: state }, [ 0, 0, BODY_WIDTH ] ).items
		.filter( item => item.kind === "text" ).map( item => item.value ).join( "" ).replaceAll( " ", "" );
	for ( const want of [ LONG_WORD.slice( 0, 64 ), "Next:" + LONG_WORDS.slice( 0, 64 ).replaceAll( " ", "" ) ] ) {
		assert.ok( words.includes( want ), want );
	}
});

test("a worker's card is a head with his face, his figures beside his transport, and the table of his upgrades", () => {
	const lane = createEmpire();
	lane.receive( frame( opening ), 0 );
	const [first, second] = lane.state().workers, pen = PENS[0];
	const card = empireWorkerCard( pen, { row: first, recovery: lane.state() }, [ 0, 0, BODY_WIDTH ] );
	// A word that stands twice is the later one: "Speed" is a figure first and a track then.
	const text = value => card.items.findLast( item => item.kind === "text" && item.value === value ).rect;
	// The head: the worker's face, told by his number, and beside it his name over his status.
	const face = card.items.find( item => item.kind === "portrait" );
	assert.deepEqual( [ face.number, face.transport.name, face.rect.slice( 2 ) ], [ 1, "Donkey", [ 40, 40 ] ] );
	assert.ok(
		text( "Worker 1" )[0] >= face.rect[0] + 40 && text( "Worker 1" )[1] < text( "Idle - ready to be sent" )[1]
	);
	within( [ { rect: text( "Worker 1" ) }, { rect: text( "Idle - ready to be sent" ) } ], [
		0,
		face.rect[1],
		BODY_WIDTH,
		40
	], "the head's words stand beside the face" );
	// The figures are a table: the names in one column, the values in the next.
	const label = value => card.items.find( item => item.kind === "text" && item.value === value ).rect;
	assert.deepEqual(
		[ "Speed", "Profit bonus", "HP", "HP recovery", "Capacity" ].map( value => label( value )[0] ),
		[ 12, 12, 12, 12, 12 ]
	);
	const values = [ "4.0 ms", "+20%", "20,000", "1.0% every 5 s", "2 stars" ].map( value => text( value )[0] );
	assert.equal( new Set( values ).size, 1 );
	assert.ok( values[0] >= 12 + pen.measure( "Profit bonus" ) + 2 );
	// The upgrades are a table too: every column starts at one place.
	const column = wanted => new Set( wanted.map( value => text( value )[0] ) ).size;
	assert.equal( card.items.filter( item => item.kind === "text" && item.value === "0 / 5" ).length, 2 );
	assert.equal( column( [ "0 / 5", "2 / 5", "5 / 5" ] ), 1 );
	assert.equal(
		column( [ "+0% -> +10% speed", "+20% -> +30% profit", "+50% HP", "1.0% -> 1.5% HP every 5 s" ] ),
		1
	);
	// The four rows stand one under the other in the tracks' order, each on one line.
	const rowTops = [ "Speed", "Profit", "Armour", "Recovery" ].map( value => text( value )[1] );
	assert.deepEqual( rowTops.map( top => top - rowTops[0] ), [ 0, 28, 56, 84 ] );
	const buys = card.items.filter( item => item.kind === "button" );
	assert.deepEqual( buys.map( item => item.id ), [
		"empire-improve:12:0",
		"empire-improve:12:1",
		"empire-improve:12:2",
		"empire-improve:12:4"
	] );
	assert.equal( new Set( buys.slice( 1 ).map( item => item.rect[0] ) ).size, 1 );
	assert.equal( buys[3].rect[1], text( "Recovery" )[1], "the recovery's button stands in its row" );
	assert.equal( text( "Fully upgraded" )[0], buys[1].rect[0] );
	// The upgrades stand under the figures and the transport, as wide as the card.
	assert.ok( text( "Upgrades" )[1] >= text( "Capacity" )[1] + pen.line );
	assert.equal( text( "Upgrades" )[0], 12 );
	assert.equal( buys[1].rect[0] + buys[1].rect[2], BODY_WIDTH - 12 );
	// Both transports have their picture; the next one stands apart in a panel with its button.
	const pictures = card.items.filter( item => item.kind === "picture" );
	assert.deepEqual( pictures.map( item => item.transport.name ), [ "Donkey", "Horse" ] );
	const inset = card.items.find( item => item.kind === "panel" && item.ground === "inset" );
	within(
		[ pictures[1], buys[0], { kind: "text", rect: text( "Next: Horse" ) } ],
		inset.rect,
		"the next transport"
	);
	// The panel is compact: its picture and the room around it, no line more.
	assert.equal( inset.rect[3], 32 + 12 );
	// Every next step is a place the pointer rests on for its tooltip: the
	// row of a track with a level left, and the next transport's panel.
	// Each lies before its button in the list, so the button lies over it.
	const hovers = card.items.filter( item => item.kind === "hover" );
	assert.deepEqual( hovers.map( item => [ item.id, item.value ] ), [
		[ "empire-tip:12:0", "Next: Horse" ],
		[ "empire-tip:12:1", "Speed" ],
		[ "empire-tip:12:2", "Profit" ],
		[ "empire-tip:12:4", "Recovery" ]
	] );
	hovers.forEach( ( hover, index ) => {
		within( [ buys[index] ], hover.rect, "the button of " + hover.id );
		assert.ok( card.items.indexOf( hover ) < card.items.indexOf( buys[index] ), hover.id );
	} );
	assert.deepEqual( hovers[0].rect, inset.rect );
	// The hovers of two rows share no pixel, so each row has its own tooltip.
	assert.ok( hovers[1].rect[1] + hovers[1].rect[3] <= hovers[2].rect[1] );
	assert.ok( hovers[2].rect[1] + hovers[2].rect[3] <= hovers[3].rect[1] );
	assert.ok( pictures[0].rect[1] + 32 <= inset.rect[1], "the animal he leads stands over the next one's panel" );
	assert.ok( pictures[0].rect[0] > label( "Speed" )[0] + 230, "the transport stands beside the figures" );
	// A worker without upgrades and with the best transport has a shorter card
	// and no next step to rest the pointer on.
	const plain = empireWorkerCard( pen, { row: second, recovery: lane.state() }, [ 0, 0, BODY_WIDTH ] );
	assert.ok( plain.height < card.height );
	assert.equal( plain.items.filter( item => item.kind === "hover" ).length, 0 );
});

test("the Send tab and the History tab wrap the longest names and never lay one thing on another", () => {
	const long = ( prefix, index ) => (prefix + " " + index + " " + LONG_WORDS).slice( 0, 64 );
	const option = index => ({
		...south,
		variant: index,
		name: index % 2 ? long( "Path", index ) : LONG_WORD.slice( 0, 64 )
	});
	const towns = Array.from( { length: 8 }, ( _, index ) => ({
		id: index,
		name: index === 3 ? long( "Town", index ) : "Town " + index,
		options: [ 1, 2, 3, 4 ].map( option )
	}) );
	const body = {
		...opening,
		town: long( "Home", 0 ),
		workers: [
			{ ...idle, transport: { ...idle.transport, name: long( "Beast", 1 ) } },
			...Array.from( { length: 7 }, ( _, index ) => ({ ...busy, id: 50 + index, number: 2 + index }) )
		],
		routes: towns,
		history: Array.from( { length: 15 }, ( _, index ) => ({
			...arrived,
			from: long( "From", index ),
			to: index % 2 ? "Hotan" : long( "To", index ),
			paid: index % 3 ? Number.MAX_SAFE_INTEGER : -Number.MAX_SAFE_INTEGER,
			state: index % 3 ? "arrived" : "robbed",
			minutesAgo: index * 500
		}) )
	};
	const { lane, hud } = opened( body, "send" );
	hud.activate( "empire-route:3", lane.state() );
	for ( const state of [ lane.state(), { ...lane.state(), workers: lane.state().workers.slice( 1 ) } ] ) {
		for ( const pen of PENS ) {
			const what = "send at line " + pen.line;
			const send = empireSendColumn( pen, state, hud.choice( state ), [ 18, 80 ] );
			disjoint( send.items, what );
			within( send.items, [ 18, 80, 420, send.height ], what );
			// Every route's whole name is there, as a button's caption or wrapped on a plate.
			const written = send.items.filter( item => item.kind !== "choice" ).map( item => item.value ?? "" )
				.join( "" ).replaceAll( " ", "" );
			for ( const row of hud.choice( state ).route.options ) {
				assert.ok( written.includes( row.name.replaceAll( " ", "" ) ), what + ": " + row.name );
			}
			for ( const item of send.items ) {
				if ( item.kind === "button" ) {
					assert.ok( item.rect[2] >= pen.measure( item.value ) + 8, what + ": " + item.value );
				}
			}
			const history = empireHistoryTable( pen, state, [ 18, 80, BODY_WIDTH ] );
			disjoint( history.items, "history at line " + pen.line );
			within( history.items, [ 18, 80, BODY_WIDTH, history.height ], "history at line " + pen.line );
		}
	}
	// Short names are buttons side by side; a name too long for a button is a plate pressed like one.
	const short = opened( opening, "send" );
	const plain = empireSendColumn( PENS[0], short.lane.state(), short.hud.choice( short.lane.state() ), [ 0, 0 ] );
	assert.equal( plain.items.filter( item => item.kind === "choice" ).length, 0 );
	const plates = empireSendColumn( PENS[1], lane.state(), hud.choice( lane.state() ), [ 0, 0 ] ).items
		.filter( item => item.kind === "choice" );
	assert.deepEqual( plates.filter( item => item.id.startsWith( "empire-option:" ) ).map( item => item.selected ), [
		true,
		false,
		false,
		false
	] );
	// The painted window keeps every text inside itself, on every tab and at both screen sizes.
	for ( const tab of [ "send", "history", "workers" ] ) {
		hud.activate( "empire-tab:" + tab, lane.state() );
		for ( const [width, height] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
			const drawn = paint( hud, lane.state(), height, width );
			const [x, , wide] = drawn.windows[0].rect;
			for ( const [value, , rect] of drawn.places ) {
				assert.ok( rect[0] >= x && rect[0] + rect[2] <= x + wide, tab + ": " + value );
			}
		}
	}
	hud.activate( "empire-tab:send", lane.state() );
	const pressed = paint( hud, lane.state() );
	assert.ok( pressed.controls.some( control => control.id === "empire-option:2" && control.kind === "button" ) );
	hud.activate( "empire-option:2", lane.state() );
	assert.equal( hud.choice( lane.state() ).option.variant, 2 );
});

test("the Send tab offers the idle workers, the towns, the routes and the loads the transport carries", () => {
	const { lane, hud } = opened( opening, "send" );
	const first = paint( hud, lane.state() );
	assert.deepEqual(
		first.buttons.slice( 3 ).map( button => [ button.id, button.value, button.disabled, button.selected ] ),
		[
			[ "empire-worker:12", "Worker 1: Donkey", false, true ],
			[ "empire-worker:" + busy.id, "Worker 2: on the road", true, false ],
			[ "empire-route:2", "Donwhang", false, true ],
			[ "empire-route:3", "Hotan", false, false ],
			[ "empire-option:1", "South ferry, about 16 min", false, true ],
			[ "empire-option:2", "North road, about 20 min", false, false ],
			[ "empire-stars:1", "1 star", false, true ],
			[ "empire-stars:3", "3 stars", true, false ],
			[ EMPIRE_SEND_ID, "Send caravan", false, false ]
		]
	);
	for (
		const want of [
			"Load (Donkey carries up to 2 stars)",
			"Goods: 584,640 gold",
			"Fee: 50,000 gold",
			"Travel time: about 16 min",
			"Payout on arrival: 654,796 gold",
			"If thieves rob the caravan, the goods and the fee are lost.",
			"Routes from Jangan to Donwhang",
			"Jangan",
			"Donwhang"
		]
	) {
		assert.ok( first.texts.includes( want ), "the window writes: " + want );
	}
	// The Send button asks for the caravan that is shown.
	assert.deepEqual( hud.activate( EMPIRE_SEND_ID, lane.state() ).command, {
		kind: "empire",
		operation: 1,
		town: 2,
		stars: 1,
		variant: 1,
		worker: 12
	} );
	// A load the transport does not carry cannot be chosen: the choice stays.
	hud.activate( "empire-stars:3", lane.state() );
	assert.equal( hud.choice( lane.state() ).quote.stars, 1 );
	// Another route shows its own time and payout.
	hud.activate( "empire-option:2", lane.state() );
	const second = paint( hud, lane.state() );
	assert.ok( second.texts.includes( "Travel time: about 20 min" ) );
	assert.ok( second.texts.includes( "Payout on arrival: 684,000 gold" ) );
	const send = hud.activate( EMPIRE_SEND_ID, lane.state() ).command;
	assert.deepEqual( send, { kind: "empire", operation: 1, town: 2, stars: 1, variant: 2, worker: 12 } );
	assert.deepEqual( [ ...lane.request( send, 0 ).payload ], [ 1, 2, 1, 2, 12, 0, 0, 0 ] );
	// Another town starts with its first route and the first load the transport carries.
	hud.activate( "empire-route:3", lane.state() );
	const third = paint( hud, lane.state() );
	assert.deepEqual( third.buttons.filter( button => button.selected ).map( button => button.id ), [
		"empire-tab:send",
		"empire-worker:12",
		"empire-route:3",
		"empire-option:1",
		"empire-stars:2"
	] );
	assert.ok( third.texts.includes( "Routes from Jangan to Hotan" ) );
	// A worker whose transport carries none of the route's loads cannot be sent on it.
	lane.receive( frame( { ...refreshing, workers: [ { ...idle, maxStars: 1 } ] } ), 0 );
	const none = paint( hud, lane.state() );
	assert.equal( none.button( EMPIRE_SEND_ID ).disabled, true );
	assert.ok( none.texts.join( " " ).includes( "transport carries none of the loads of this route" ) );
	assert.equal( hud.activate( EMPIRE_SEND_ID, lane.state() ).command, null );
	// With every worker on the road the figures stay, the Send button does not.
	lane.receive( frame( { ...refreshing, workers: [ busy ] } ), 0 );
	hud.activate( "empire-route:2", lane.state() );
	const waiting = paint( hud, lane.state() );
	assert.equal( waiting.button( EMPIRE_SEND_ID ).disabled, true );
	assert.equal( waiting.button( "empire-stars:3" ).disabled, false, "the camel carries three stars" );
	assert.ok( waiting.texts.includes( "Travel time: about 13 min" ) );
	assert.equal( hud.activate( EMPIRE_SEND_ID, lane.state() ).command, null );
	// Without a worker or a town the tab says so.
	lane.receive( frame( { ...refreshing, workers: [], routes: [] } ), 0 );
	const empty = paint( hud, lane.state() );
	assert.ok( empty.texts.includes( "Hire a worker on the Workers tab first." ) );
	assert.ok( empty.texts.includes( "No caravan can be sent from here right now." ) );
	assert.ok( empty.texts.includes( "No map of the routes to this town is at hand." ) );
	assert.equal( empty.button( EMPIRE_SEND_ID ), undefined );
});

test("the route map fits every route of a town into its panel, the chosen one on top", () => {
	const panel = [ 100, 50, 400, 300 ];
	const map = empireRouteMap( [ { ...south, ferries: [ 2 ] }, { ...north, ferries: [] } ], 1, panel );
	assert.deepEqual( map.lines.map( line => [ line.variant, line.chosen ] ), [ [ 2, false ], [ 1, true ] ] );
	for ( const line of map.lines ) {
		assert.ok( line.dots.length > 10 );
		for ( const [x, y, width, height] of line.dots ) {
			assert.ok( x >= panel[0] && y >= panel[1] && x + width <= panel[0] + 400 && y + height <= panel[1] + 300 );
		}
	}
	// Donwhang lies west and north of Jangan: left of it and above it.
	assert.ok( map.end[0] < map.start[0] && map.end[1] < map.start[1] );
	// A ferry's stretch is dashed: fewer squares than the same stretch walked.
	const walked = empireRouteMap( [ { ...south, ferries: [] } ], 1, panel );
	const ferried = empireRouteMap( [ { ...south, ferries: [ 2 ] } ], 1, panel );
	assert.ok( ferried.lines[0].dots.length < walked.lines[0].dots.length );
	// Without a path there is no map.
	assert.equal( empireRouteMap( [ { ...south, path: [], ferries: [] } ], 1, panel ), null );
	assert.equal( empireRouteMap( [], 1, panel ), null );
	// The overview tiles under it are named by the region of their corner
	// and lie where the map puts them.
	const tiles = worldMapOverviewTiles( map.box );
	assert.ok( tiles.length > 0 );
	assert.ok( tiles.every( tile => /map_world_\d+x\d+\.png$/.test( tile.path ) && tile.side === 768 ) );
	const home = tiles.find( tile => tile.path.endsWith( "map_world_166x97.png" ) );
	assert.deepEqual( [ home.left, home.top ], [ 166 * 192, 98 * 192 ] );
	const [x, y, width] = empireMapRect( map, panel, home.left, home.top, home.side );
	assert.ok( x <= map.start[0] && x + width >= map.start[0] && y <= map.start[1], "Jangan lies on its tile" );
	// The window lays those tiles under the routes and draws the chosen line in gold.
	const { lane, hud } = opened( opening, "send" );
	const drawn = paint( hud, lane.state() );
	assert.ok( drawn.pictures.some( picture => picture.path.endsWith( "map_world_166x97.png" ) ) );
	assert.ok( drawn.rects.filter( row => row.color[0] === 1 && row.color[2] === 0.3 ).length > 10 );
});

test("the History tab lists the ended caravans apart, newest first", () => {
	const { lane, hud } = opened( opening, "history" );
	const drawn = paint( hud, lane.state() );
	for (
		const want of [
			"less than 1 min ago",
			"Jangan to Donwhang",
			"1 star",
			"robbed",
			"-634,640",
			"12 min ago",
			"Jangan to Hotan",
			"3 stars",
			"arrived",
			"+900,000"
		]
	) {
		assert.ok( drawn.texts.includes( want ), "the window writes: " + want );
	}
	assert.ok( drawn.texts.indexOf( "robbed" ) < drawn.texts.indexOf( "arrived" ), "the newest stands first" );
	assert.deepEqual( drawn.colors.get( "+900,000" ), [ 0.47, 0.9, 0.47, 1 ], "an arrival's gold is green" );
	assert.deepEqual( drawn.colors.get( "-634,640" ), [ 0.95, 0.42, 0.38, 1 ], "a robbery's loss is red" );
	assert.equal( drawn.buttons.length, 3, "the tab has no button of its own" );
	assert.deepEqual( empireHistoryRow( arrived ), {
		when: "12 min ago",
		way: "Jangan to Hotan",
		load: "3 stars",
		outcome: "arrived",
		gold: "+900,000",
		tone: "good"
	} );
	assert.deepEqual( [ empireAge( 119 ), empireAge( 120 ), empireAge( 2879 ), empireAge( 2880 ) ], [
		"119 min ago",
		"2 h ago",
		"47 h ago",
		"2 days ago"
	] );
	lane.receive( frame( { ...refreshing, history: [], message: "The caravan is on its way.", tone: "good" } ), 0 );
	const empty = paint( hud, lane.state() );
	assert.ok( empty.texts.includes( "None of your caravans has ended yet." ) );
	assert.ok( empty.texts.includes( "The caravan is on its way." ), "the server's line stands under every tab" );
	// The window keeps its size from tab to tab.
	hud.activate( "empire-tab:send", lane.state() );
	assert.deepEqual( paint( hud, lane.state() ).windows[0].rect, empty.windows[0].rect );
});

test("the window remembers the tab and the choice while it is open, and closing tells the server once", () => {
	const { lane, hud } = opened( opening, "send" );
	assert.deepEqual( hud.activate( "tower-leave", lane.state() ), { handled: false, command: null } );
	hud.activate( "empire-route:3", lane.state() );
	// A refresh that lists the towns in another order moves neither the tab nor the choice.
	lane.receive( frame( { ...refreshing, routes: [ hotan, donwhang ] } ), 0 );
	hud.reconcile( lane.state(), 0 );
	assert.equal( hud.tab(), "send" );
	assert.equal( hud.choice( lane.state() ).route.name, "Hotan" );
	// The close button and Escape hide the window at once and send one word.
	assert.equal( hud.escape( undefined ), null );
	assert.deepEqual( hud.activate( EMPIRE_CLOSE_ID, lane.state() ), {
		handled: true,
		command: { kind: "empire", operation: 3 }
	} );
	assert.equal( hud.visible( lane.state() ), false );
	assert.deepEqual( paint( hud, lane.state() ).windows, [] );
	assert.equal( hud.escape( lane.state() ), null, "a closed window is not closed again" );
	assert.equal( hud.activate( EMPIRE_SEND_ID, lane.state() ).command, null, "and sends no caravan" );
	// The worker shuts it; the next visit opens on the Workers tab with the first town again.
	lane.close();
	hud.reconcile( lane.state(), 0 );
	lane.receive( frame( opening ), 0 );
	hud.reconcile( lane.state(), 0 );
	assert.equal( hud.visible( lane.state() ), true );
	assert.equal( hud.tab(), "workers" );
	assert.equal( hud.choice( lane.state() ).route.name, "Donwhang" );
	assert.deepEqual( hud.escape( lane.state() ), { kind: "empire", operation: 3 } );
});

test("an open window asks for its lists again every five seconds", () => {
	const lane = createEmpire(), hud = createEmpireHud();
	assert.deepEqual( hud.reconcile( undefined, 0 ), { changed: false, command: null } );
	lane.receive( frame( opening ), 1000 );
	assert.deepEqual( hud.reconcile( lane.state(), 1000 ), { changed: true, command: null } );
	assert.deepEqual( hud.reconcile( lane.state(), 5999 ), { changed: false, command: null } );
	const ask = hud.reconcile( lane.state(), 6000 );
	assert.deepEqual( ask, { changed: false, command: { kind: "empire", operation: 2 } } );
	assert.deepEqual( [ ...lane.request( ask.command, 6000 ).payload ], [ 2 ] );
	assert.equal( hud.reconcile( lane.state(), 6100 ).command, null );
	lane.receive( frame( refreshing ), 6200 );
	assert.deepEqual( hud.reconcile( lane.state(), 6200 ), { changed: true, command: null } );
	assert.ok( hud.reconcile( lane.state(), 11000 ).command );
	// A window the player closed asks for nothing.
	hud.escape( lane.state() );
	assert.equal( hud.reconcile( lane.state(), 30000 ).command, null );
	assert.deepEqual( hud.reconcile( null, 30000 ), { changed: true, command: null } );
});
