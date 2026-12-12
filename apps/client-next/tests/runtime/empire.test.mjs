/*
===========================================================================

empire.test.mjs - the Empire's lane

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). The lane opens a window only on
the server's word, refreshes an open one, refuses a malformed body, keeps
a route's path through the refreshes that leave it out, and builds the
requests: send, hire, improve, refresh, close. The window outlives a
teleport. Its painting has its own test (empire-window.test.mjs).

A transport's picture follows the item references: a reference frame that
names the transport's item, before or after the window's state, gives the
window its picture, and a picture once known is kept.

A board is known by its reference's codename and its activation sends the
Empire's own request in place of the game's NPC select; a caravan is a
monster only a player in a thief suit may attack; the player's caravans
under way (0x3FEF) are decoded inside their bounds, kept through a
teleport, and written out for the world map and the status list.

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
	donkey,
	donwhang,
	frame,
	horse,
	hotan,
	idle,
	north,
	northPath,
	opening,
	pathless,
	profitTrack,
	recoveryTrack,
	refreshing,
	robbed,
	sold,
	south,
	southPath,
	speedTrack
} from "../helpers/empire-fixtures.mjs";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createEmpire, decodeEmpireMarks, decodeEmpireState, empireOpenFrame, OP_EMPIRE_MARKS, OP_EMPIRE_REQUEST } =
	await load( "runtime/simulation/worker/session/world/gameplay/empire/empire.ts" );
const { empireRole } = await load( "contracts/empire.ts" );
const { empireMapMarks, empireStatusLines } = await load( "foundation/ui/empire-layout.ts" );
const { canAttackCaravan, caravanSpared, hoverAttack, skillTargetAdmission } = await load(
	"foundation/gameplay/player-attack.ts"
);
const { worldCursor } = await load( "foundation/ui/world-cursor.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );

/*
================
publishedWorker, publishedRoute

A worker and a route as the lane publishes them: every transport with its
picture, every option with its path and ferries.
================
*/
function publishedWorker( worker, picture = "" ) {
	return {
		town: "",
		here: true,
		...worker,
		transport: { ...worker.transport, picture },
		nextTransport: worker.nextTransport && { resets: false, coins: 0, ...worker.nextTransport, picture },
		upgrades: worker.upgrades.map( upgrade => ({ nextCoins: 0, ...upgrade }) )
	};
}
function publishedRoute( route ) {
	return {
		...route,
		options: route.options.map( option => ({ ...option, ferries: [], quotes: option.quotes.map( sold ) }) )
	};
}

test("the window opens on the server's word only, and an open one is refreshed", () => {
	const lane = createEmpire();
	assert.equal( lane.state(), null );
	assert.equal( lane.receive( { opcode: 0x3fe5, payload: new Uint8Array() }, 0 ), false );
	assert.equal( lane.receive( frame( refreshing ), 0 ), true, "the frame is the lane's" );
	assert.equal( lane.state(), null, "a state that does not open opens nothing" );
	lane.receive( frame( opening ), 1000 );
	const first = lane.state();
	assert.deepEqual( [ first.town, first.opened, first.message, first.tone ], [ "Jangan", 1, "", "" ] );
	assert.deepEqual( first.workers, [ publishedWorker( idle ), publishedWorker( busy ) ] );
	// How the caravans recover: the step, the delay, each worker's rate and its track.
	assert.deepEqual( [ first.recoverySeconds, first.recoveryDelay, first.workers[0].recovery ], [ 5, 10, 10 ] );
	assert.deepEqual( first.workers[0].upgrades[3], { ...recoveryTrack, nextCoins: 0 } );
	assert.deepEqual( first.hire, { number: 3, cost: 5000000 } );
	assert.deepEqual( first.routes, [ publishedRoute( donwhang ), publishedRoute( hotan ) ] );
	assert.deepEqual( first.history, [ robbed, arrived ] );
	lane.receive(
		frame( { ...refreshing, history: [], hire: null, message: "The caravan arrived.", tone: "good" } ),
		2000
	);
	const second = lane.state();
	assert.deepEqual( [ second.history.length, second.hire, second.message, second.tone ], [
		0,
		null,
		"The caravan arrived.",
		"good"
	] );
	assert.equal( second.opened, first.opened, "a refresh is the same visit" );
	assert.ok( second.sequence > first.sequence );
	lane.receive( frame( opening ), 3000 );
	assert.equal( lane.state().opened, first.opened, "the server keeping it open is the same visit too" );
	// The player's close shuts it here; an answer on the way does not bring it back.
	assert.deepEqual( [ ...lane.close().payload ], [ 3 ] );
	assert.equal( lane.state(), null );
	assert.equal( lane.close(), null, "a shut window is not closed again" );
	lane.receive( frame( refreshing ), 4000 );
	assert.equal( lane.state(), null );
	lane.receive( frame( opening ), 5000 );
	assert.equal( lane.state().opened, first.opened + 1, "the next visit is a new one" );
	lane.clear();
	assert.equal( lane.state(), null );
});

test("a malformed state is a protocol error", () => {
	const long = "x".repeat( 65 );
	const worker = change => ({ ...opening, workers: [ { ...idle, ...change } ] });
	const upgrade = change => worker( { upgrades: [ { ...speedTrack, ...change } ] } );
	const option = change => ({ ...opening, routes: [ { ...donwhang, options: [ { ...south, ...change } ] } ] });
	const quote = change => option( { quotes: [ { ...south.quotes[0], ...change } ] } );
	const ended = change => ({ ...opening, history: [ { ...arrived, ...change } ] });
	for (
		const body of [
			{ ...opening, version: 1 },
			{ ...opening, open: 1 },
			{ ...opening, town: long },
			{ ...opening, town: 7 },
			{ ...opening, message: "x".repeat( 161 ) },
			{ ...opening, tone: "warn" },
			{ ...opening, workers: undefined },
			{ ...opening, workers: Array.from( { length: 9 }, ( _, index ) => ({ ...idle, id: index + 1 }) ) },
			{ ...opening, workers: [ idle, idle ] },
			{ ...opening, workers: [ null ] },
			worker( { id: 0 } ),
			worker( { id: 0x100000000 } ),
			worker( { number: 1.5 } ),
			worker( { state: "arrived" } ),
			worker( { speed: -1 } ),
			worker( { speed: "40" } ),
			worker( { profit: "20" } ),
			worker( { hp: -1 } ),
			worker( { maxStars: 6 } ),
			worker( { transport: null } ),
			worker( { transport: { ...donkey, name: long } } ),
			worker( { transport: { ...donkey, icon: 7 } } ),
			worker( { nextTransport: { ...horse, cost: -1 } } ),
			worker( { nextTransport: { ...horse, maxStars: 9 } } ),
			worker( { nextTransport: { ...horse, resets: "true" } } ),
			worker( { nextTransport: { ...horse, resets: 1 } } ),
			worker( { upgrades: [ speedTrack, profitTrack, armourTrack, recoveryTrack, speedTrack ] } ),
			worker( { recovery: 1001 } ),
			worker( { recovery: 1.5 } ),
			worker( { recovery: "10" } ),
			{ ...opening, recoverySeconds: 3601 },
			{ ...opening, recoverySeconds: 2.5 },
			{ ...opening, recoveryDelay: -1 },
			{ ...opening, recoveryDelay: "10" },
			upgrade( { ...recoveryTrack, percent: 1001 } ),
			upgrade( { ...recoveryTrack, nextPercent: 1.5 } ),
			worker( { upgrades: [ speedTrack, speedTrack ] } ),
			upgrade( { track: "LUCK" } ),
			upgrade( { level: 6 } ),
			upgrade( { nextCost: -1 } ),
			upgrade( { percent: 1e300 } ),
			worker( { job: { ...busy.job, stars: 0 } } ),
			worker( { job: { ...busy.job, to: long } } ),
			worker( { job: { ...busy.job, payout: -1 } } ),
			{ ...opening, hire: { number: 0, cost: 1 } },
			{ ...opening, hire: { number: 2, cost: -1 } },
			{ ...opening, routes: undefined },
			{ ...opening, routes: Array.from( { length: 9 }, ( _, id ) => ({ ...hotan, id }) ) },
			{ ...opening, routes: [ donwhang, donwhang ] },
			{ ...opening, routes: [ { ...hotan, id: 256 } ] },
			{ ...opening, routes: [ { ...hotan, id: 1.5 } ] },
			{ ...opening, routes: [ { ...hotan, name: long } ] },
			{ ...opening, routes: [ { ...donwhang, options: [ south, south ] } ] },
			{
				...opening,
				routes: [ {
					...donwhang,
					options: Array.from( { length: 5 }, ( _, variant ) => ({ ...south, variant }) )
				} ]
			},
			option( { variant: 256 } ),
			option( { name: long } ),
			option( { length: -1 } ),
			option( { ferrySeconds: "10" } ),
			option( { path: [ 25000, 100 ] } ),
			option( { path: [ 65536, 100, 200 ] } ),
			option( { path: [ 25000, 100.5, 200 ] } ),
			option( { path: Array.from( { length: 903 }, () => 0 ) } ),
			option( { path: "25000,100,200" } ),
			option( { ferries: [ 0 ] } ),
			option( { ferries: [ 4 ] } ),
			option( { quotes: Array.from( { length: 6 }, ( _, index ) => ({ ...south.quotes[0], stars: index }) ) } ),
			option( { quotes: [ south.quotes[0], south.quotes[0] ] } ),
			quote( { stars: 6 } ),
			quote( { goods: -5 } ),
			quote( { fee: "50000" } ),
			quote( { profit: 1e300 } ),
			{ ...opening, history: Array.from( { length: 16 }, () => arrived ) },
			ended( { state: "walking" } ),
			ended( { from: long } ),
			ended( { stars: 0 } ),
			ended( { paid: "900000" } ),
			ended( { paid: 1e300 } ),
			ended( { minutesAgo: -1 } ),
			{ ...opening, history: [ null ] },
			[ opening ]
		]
	) {
		assert.throws( () => decodeEmpireState( frame( body ).payload ), /empire state/i, JSON.stringify( body ) );
	}
	assert.throws( () => decodeEmpireState( new TextEncoder().encode( "{" ) ) );
	assert.throws( () => decodeEmpireState( new Uint8Array( 70000 ) ), /limit/ );
	// The largest lists are taken; the line, the hire and a worker's next
	// transport and job may be left out.
	const { message, tone, hire, ...bare } = opening;
	const { nextTransport, job, ...plain } = idle;
	const full = decodeEmpireState(
		frame( {
			...bare,
			workers: Array.from( { length: 8 }, ( _, index ) => ({ ...plain, id: index + 1 }) ),
			history: Array.from( { length: 15 }, () => robbed ),
			routes: [ { ...donwhang, options: [ { ...south, path: Array.from( { length: 900 }, () => 0 ) } ] } ]
		} ).payload
	);
	assert.deepEqual( [ full.open, full.workers.length, full.history.length, full.message, full.tone, full.hire ], [
		true,
		8,
		15,
		"",
		"",
		null
	] );
	assert.deepEqual( [ full.workers[0].nextTransport, full.workers[0].job ], [ null, null ] );
	// A worker has four tracks at most, and the bounds of the recovery are taken.
	assert.equal( full.workers[0].upgrades.length, 4 );
	const edge = decodeEmpireState(
		frame( {
			...opening,
			recoverySeconds: 3600,
			recoveryDelay: 0,
			workers: [ {
				...idle,
				recovery: 1000,
				upgrades: [ { ...recoveryTrack, percent: 1000, nextPercent: 1000 } ]
			} ]
		} ).payload
	);
	assert.deepEqual( [ edge.recoverySeconds, edge.recoveryDelay, edge.workers[0].recovery ], [ 3600, 0, 1000 ] );
	// An older server says nothing of recovery: every figure of it is 0.
	const { recoverySeconds, recoveryDelay, ...old } = opening;
	const { recovery, ...unrecovering } = idle;
	const before = decodeEmpireState(
		frame( { ...old, workers: [ { ...unrecovering, upgrades: [ speedTrack, profitTrack, armourTrack ] } ] } )
			.payload
	);
	assert.deepEqual( [ before.recoverySeconds, before.recoveryDelay, before.workers[0].recovery ], [ 0, 0, 0 ] );
	assert.equal( before.workers[0].upgrades.length, 3 );
	assert.equal( full.history[0].paid, -634640, "what a robbery took is a negative amount" );
	// The server leaves a next transport's zero figures out.
	const cheap = decodeEmpireState( frame( { ...opening, workers: [ { ...idle, nextTransport: donkey } ] } ).payload );
	assert.deepEqual( cheap.workers[0].nextTransport, {
		...donkey,
		picture: "",
		cost: 0,
		coins: 0,
		speed: 0,
		hp: 0,
		maxStars: 0,
		resets: false
	} );
	// An upgrade belongs to the animal: a next transport may say that the
	// worker's tracks start again with it. Left out, they stay.
	const next = change =>
		decodeEmpireState(
			frame( { ...opening, workers: [ { ...idle, nextTransport: { ...horse, ...change } } ] } ).payload
		)
			.workers[0].nextTransport;
	assert.equal( next( {} ).resets, false );
	assert.equal( next( { resets: false } ).resets, false );
	// The figures of an animal that resets are its own and may be lower than the worker's.
	assert.deepEqual( next( { resets: true, speed: 34, hp: 15000 } ), {
		...horse,
		picture: "",
		coins: 0,
		speed: 34,
		hp: 15000,
		resets: true
	} );
	// A track of the last animal has up to ten levels.
	const ten = decodeEmpireState(
		frame( { ...opening, workers: [ { ...idle, upgrades: [ { ...speedTrack, level: 7, max: 10 } ] } ] } ).payload
	);
	assert.deepEqual( [ ten.workers[0].upgrades[0].level, ten.workers[0].upgrades[0].max ], [ 7, 10 ] );
});

test("a route's path is kept through the refreshes that leave it out", () => {
	const lane = createEmpire();
	lane.receive( frame( opening ), 0 );
	assert.deepEqual( lane.state().routes[0].options[0].path, southPath );
	lane.receive( frame( refreshing ), 1000 );
	const kept = lane.state().routes;
	assert.deepEqual( kept[0].options.map( option => option.path ), [ southPath, northPath ] );
	assert.deepEqual( kept[1].options[0].path, hotan.options[0].path );
	// A route the lane was never sent a path of has none; a later opening brings it.
	const samarkand = { id: 4, name: "Samarkand", options: [ { ...north, variant: 1 } ] };
	lane.receive( frame( pathless( { ...opening, routes: [ donwhang, samarkand ] } ) ), 2000 );
	assert.deepEqual( lane.state().routes[1].options[0].path, [] );
	lane.receive( frame( { ...opening, routes: [ donwhang, samarkand ] } ), 3000 );
	assert.deepEqual( lane.state().routes[1].options[0].path, northPath );
	// The same route from another town is another path.
	lane.receive( frame( pathless( { ...opening, town: "Hotan" } ) ), 4000 );
	assert.deepEqual( lane.state().routes[0].options[0].path, [] );
	// A path may name the places a ferry lands at; they are kept with it.
	lane.receive(
		frame( { ...opening, routes: [ { ...donwhang, options: [ { ...south, ferries: [ 2 ] } ] } ] } ),
		5000
	);
	lane.receive( frame( refreshing ), 6000 );
	assert.deepEqual( lane.state().routes[0].options[0].ferries, [ 2 ] );
	// The session's end forgets them.
	lane.clear();
	lane.receive( frame( opening ), 7000 );
	lane.receive( frame( pathless( { ...opening, routes: [ donwhang, samarkand ] } ) ), 8000 );
	assert.deepEqual( lane.state().routes[1].options[0].path, [] );
});

test("the requests are built only for what the open window offers", () => {
	const lane = createEmpire();
	assert.equal( lane.send( 2, 1, 1, 12 ), null );
	assert.equal( lane.hire(), null );
	assert.equal( lane.improve( 12, 1 ), null );
	assert.equal( lane.refresh( 0 ), null );
	assert.equal( lane.request( { kind: "empire", operation: 3 }, 0 ), null );
	lane.receive( frame( opening ), 10000 );
	// u8 1, the town, the stars, the route, then the worker, little endian.
	const send = lane.request( { kind: "empire", operation: 1, town: 2, stars: 1, variant: 1, worker: 12 }, 10000 );
	assert.equal( send.opcode, OP_EMPIRE_REQUEST );
	assert.deepEqual( [ ...send.payload ], [ 1, 2, 1, 1, 12, 0, 0, 0 ] );
	assert.equal( lane.send( 2, 2, 1, 12 ), null, "a size the route does not quote is not asked for" );
	assert.equal( lane.send( 2, 3, 1, 12 ), null, "nor one the worker's transport does not carry" );
	assert.equal( lane.send( 9, 1, 1, 12 ), null, "nor a town the window does not list" );
	assert.equal( lane.send( 2, 1, 7, 12 ), null, "nor a route the town does not have" );
	assert.equal( lane.send( 2, 1, 1, busy.id ), null, "nor a worker that is on the road" );
	assert.equal( lane.send( 2, 1, 1, 99 ), null, "nor a worker the account does not have" );
	// u8 5 alone hires the next worker.
	assert.deepEqual( [ ...lane.request( { kind: "empire", operation: 5 }, 10000 ).payload ], [ 5 ] );
	// u8 6, the worker, little endian, then what: 0 the transport, 1 speed, 2 profit, 3 armour, 4 recovery.
	const improve = ( worker, what ) => lane.request( { kind: "empire", operation: 6, worker, what }, 10000 );
	assert.deepEqual( [ ...improve( 12, 0 ).payload ], [ 6, 12, 0, 0, 0, 0 ] );
	assert.deepEqual( [ ...improve( 12, 1 ).payload ], [ 6, 12, 0, 0, 0, 1 ] );
	assert.deepEqual( [ ...improve( 12, 2 ).payload ], [ 6, 12, 0, 0, 0, 2 ] );
	assert.equal( improve( 12, 3 ), null, "a track at its last level is not asked for" );
	assert.deepEqual( [ ...improve( 12, 4 ).payload ], [ 6, 12, 0, 0, 0, 4 ] );
	assert.equal( improve( 12, 5 ), null, "nor a track there is none of" );
	assert.equal( improve( busy.id, 4 ), null );
	assert.equal( improve( busy.id, 0 ), null, "nor a better transport than the best" );
	assert.equal( improve( busy.id, 1 ), null, "nor a track the worker does not have" );
	assert.equal( improve( 99, 1 ), null );
	// A worker with a running caravan is not improved: the server refuses
	// it until the caravan has ended. The same worker, free again, is; his
	// id travels as a dword, little endian.
	const stepped = { ...busy, upgrades: [ armourTrack, speedTrack ], nextTransport: horse };
	for ( const state of [ "walking", "queued" ] ) {
		lane.receive( frame( { ...refreshing, workers: [ { ...stepped, state } ] } ), 10000 );
		assert.equal( improve( busy.id, 1 ), null, state + ": no track" );
		assert.equal( improve( busy.id, 0 ), null, state + ": no transport" );
	}
	lane.receive( frame( { ...refreshing, workers: [ { ...stepped, state: "idle", job: null } ] } ), 10000 );
	assert.deepEqual( [ ...improve( busy.id, 1 ).payload ], [ 6, 0x78, 0x56, 0x34, 0x12, 1 ] );
	assert.deepEqual( [ ...improve( busy.id, 0 ).payload ], [ 6, 0x78, 0x56, 0x34, 0x12, 0 ] );
	lane.receive( frame( { ...refreshing, hire: null } ), 10000 );
	assert.equal( lane.hire(), null, "an account with every worker hires none" );
	assert.equal( lane.refresh( 14999 ), null, "the lists are not asked for within five seconds of the opening" );
	assert.deepEqual( [ ...lane.refresh( 15000 ).payload ], [ 2 ] );
	assert.equal( lane.request( { kind: "empire", operation: 2 }, 19999 ), null );
	assert.deepEqual( [ ...lane.request( { kind: "empire", operation: 2 }, 20000 ).payload ], [ 2 ] );
	assert.throws( () => lane.request( { kind: "empire", operation: 4 }, 0 ), /empire request/i );
	assert.deepEqual( [ ...lane.request( { kind: "empire", operation: 3 }, 0 ).payload ], [ 3 ] );
	assert.equal( lane.state(), null );
});

test("the window survives a teleport: the world is entered again, the server opens it only at the NPC", async () => {
	const { createGameplay } = await load( "runtime/simulation/worker/session/world/gameplay/gameplay.ts" );
	const game = createGameplay( () => {} );
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 1, x: 0, y: 0, z: 0, heading: 0 }) );
	game.receive( frame( refreshing ), 0 );
	assert.equal( game.take()?.empire, undefined, "a state that does not open publishes no window" );
	game.receive( frame( opening ), 0 );
	assert.equal( game.take()?.empire?.town, "Jangan" );
	// A return scroll, a teleporter, an arena: each one bootstraps the world again.
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 2, x: 0, y: 0, z: 0, heading: 0 }) );
	assert.equal( game.take()?.empire?.town, "Jangan", "the window is still there after the second world entry" );
});

test("a transport's picture follows the item references, whenever they arrive", async () => {
	const icons = new Map();
	const picture = codename => icons.get( codename );
	const lane = createEmpire();
	assert.equal( lane.repicture( picture ), false, "no window, nothing to picture" );
	lane.receive( frame( opening ), 0, picture );
	const bare = lane.state();
	assert.deepEqual( bare.workers.map( worker => worker.transport.picture ), [ "", "" ] );
	assert.equal( lane.repicture( picture ), false, "nothing new is no new state" );
	assert.equal( lane.state(), bare );
	// The reference arrives after the window: the open window is pictured.
	icons.set( "ITEM_COS_T_DONKEY", "item\etc\cos_t_donkey.ddj" );
	icons.set( "ITEM_COS_T_HORSE1", "item\etc\cos_t_horse.ddj" );
	assert.equal( lane.repicture( picture ), true );
	const pictured = lane.state();
	assert.equal( pictured.workers[0].transport.picture, "item\etc\cos_t_donkey.ddj" );
	assert.equal( pictured.workers[0].nextTransport.picture, "item\etc\cos_t_horse.ddj" );
	assert.equal( pictured.workers[1].transport.picture, "", "the camel's item is still unknown" );
	assert.ok( pictured.sequence > bare.sequence, "a new state, so the window is drawn anew" );
	assert.equal( pictured.opened, bare.opened, "of the same visit" );
	// A bootstrap that forgets the reference does not blank the picture.
	icons.clear();
	assert.equal( lane.repicture( picture ), false );
	lane.receive( frame( refreshing ), 1000, picture );
	assert.equal( lane.state().workers[0].transport.picture, "item\etc\cos_t_donkey.ddj" );
	// The session's end forgets it.
	lane.clear();
	lane.receive( frame( opening ), 2000, picture );
	assert.equal( lane.state().workers[0].transport.picture, "" );
	// End to end: the game's ordinary item reference frame, with the row's
	// codename, before the window's state and after it.
	const { createGameplay } = await load( "runtime/simulation/worker/session/world/gameplay/gameplay.ts" );
	const { commerceReferences } = await load( "foundation/gameplay/commerce.ts" );
	const reference = ( refObjId, codename, icon ) =>
		commerceReferences(
			new TextEncoder().encode(
				JSON.stringify( { version: 1, items: [ { refObjId, typeFlags: 0, name: codename, codename, icon } ] } )
			)
		);
	const game = createGameplay( () => {} );
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 1, x: 0, y: 0, z: 0, heading: 0 }) );
	game.references( reference( 7002201, "ITEM_COS_T_DONKEY", "item\etc\cos_t_donkey.ddj" ) );
	game.receive( frame( opening ), 0 );
	const before = game.take()?.empire;
	assert.equal( before.workers[0].transport.picture, "item\etc\cos_t_donkey.ddj", "sent before the window" );
	assert.equal( before.workers[0].nextTransport.picture, "" );
	game.references( reference( 7002202, "ITEM_COS_T_HORSE1", "item\etc\cos_t_horse.ddj" ) );
	const after = game.take()?.empire;
	assert.equal( after?.workers[0].nextTransport.picture, "item\etc\cos_t_horse.ddj", "sent after the window" );
	assert.ok( after.sequence > before.sequence );
	// A reference row without a codename names no item to the window.
	game.references( [ { refObjId: 7002203, typeFlags: 0, name: "Camel", icon: "item\etc\cos_t_camel.ddj" } ] );
	assert.equal( (game.take()?.empire ?? after).workers[1].transport.picture, "" );
	// The window and its pictures outlive a teleport's bootstrap.
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 2, x: 0, y: 0, z: 0, heading: 0 }) );
	assert.equal( game.take()?.empire?.workers[0].transport.picture, "item\etc\cos_t_donkey.ddj" );
});

/*
================
marksFrame

A 0x3FEF frame of the given body.
================
*/
function marksFrame( body ) {
	return { opcode: OP_EMPIRE_MARKS, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}
const onTheRoad = {
	id: 17,
	worker: 1,
	to: "Donwhang",
	state: "walking",
	regionId: 25000,
	x: 1760.5,
	z: 480.2,
	minutes: 9
};
const waiting = { id: 18, worker: 2, to: "Hotan", state: "queued", regionId: 25000, x: 100, z: 200, minutes: 25 };
const onTheFerry = { id: 19, worker: 0, to: "Jangan", state: "ferry", regionId: 24744, x: 900, z: 1100, minutes: 0 };

test("the player's caravans under way are decoded inside their bounds", () => {
	assert.deepEqual( decodeEmpireMarks( marksFrame( { version: 1, caravans: [ onTheRoad, waiting ] } ).payload ), [
		onTheRoad,
		waiting
	] );
	assert.deepEqual( decodeEmpireMarks( marksFrame( { version: 1, caravans: [] } ).payload ), [] );
	// A caravan whose worker the server does not name has worker 0.
	const { worker, ...unnamed } = onTheRoad;
	assert.equal( decodeEmpireMarks( marksFrame( { version: 1, caravans: [ unnamed ] } ).payload )[0].worker, 0 );
	for (
		const body of [
			{ version: 2, caravans: [] },
			{ version: 1 },
			{ version: 1, caravans: Array.from( { length: 33 }, ( _, index ) => ({ ...onTheRoad, id: index + 1 }) ) },
			{ version: 1, caravans: [ { ...onTheRoad, id: 0 } ] },
			{ version: 1, caravans: [ { ...onTheRoad, id: 1.5 } ] },
			{ version: 1, caravans: [ { ...onTheRoad, worker: -1 } ] },
			{ version: 1, caravans: [ { ...onTheRoad, worker: 1.5 } ] },
			{ version: 1, caravans: [ { ...onTheRoad, to: "x".repeat( 65 ) } ] },
			{ version: 1, caravans: [ { ...onTheRoad, state: "arrived" } ] },
			{ version: 1, caravans: [ { ...onTheRoad, x: "1" } ] },
			{ version: 1, caravans: [ { ...onTheRoad, z: null } ] },
			{ version: 1, caravans: [ { ...onTheRoad, regionId: -1 } ] },
			{ version: 1, caravans: [ { ...onTheRoad, minutes: 100001 } ] },
			{ version: 1, caravans: [ { ...onTheRoad, minutes: -1 } ] }
		]
	) {
		assert.throws( () => decodeEmpireMarks( marksFrame( body ).payload ), /Invalid empire state/ );
	}
	assert.throws( () => decodeEmpireMarks( new TextEncoder().encode( "{" ) ) );
});

test("the lane keeps the caravans' marks until the server sends an empty list or the session ends", () => {
	const lane = createEmpire();
	assert.equal( lane.marks(), null );
	assert.equal( lane.receive( marksFrame( { version: 1, caravans: [ onTheRoad ] } ), 0 ), true );
	assert.deepEqual( lane.marks(), { caravans: [ onTheRoad ], sequence: 1 } );
	lane.receive( marksFrame( { version: 1, caravans: [ onTheRoad, waiting ] } ), 5000 );
	assert.equal( lane.marks().sequence, 2 );
	assert.equal( lane.state(), null, "the marks open no window" );
	lane.receive( marksFrame( { version: 1, caravans: [] } ), 10000 );
	assert.equal( lane.marks(), null );
	lane.receive( marksFrame( { version: 1, caravans: [ waiting ] } ), 15000 );
	lane.clear();
	assert.equal( lane.marks(), null );
});

test("the marks outlive a teleport and are published only while there are any", async () => {
	const { createGameplay } = await load( "runtime/simulation/worker/session/world/gameplay/gameplay.ts" );
	const game = createGameplay( () => {} );
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 1, x: 0, y: 0, z: 0, heading: 0 }) );
	assert.equal( game.take()?.empireMarks, undefined );
	game.receive( marksFrame( { version: 1, caravans: [ onTheRoad ] } ), 0 );
	assert.equal( game.take()?.empireMarks?.caravans[0].to, "Donwhang" );
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 2, x: 0, y: 0, z: 0, heading: 0 }) );
	assert.equal( game.take()?.empireMarks?.caravans.length, 1, "still there after the second world entry" );
	game.receive( marksFrame( { version: 1, caravans: [] } ), 0 );
	assert.equal( game.take()?.empireMarks, undefined );
});

test("the Empire button over the caravan lines shows and hides them, and there is no button without caravans", () => {
	const hud = createEmpireHud(), marks = { caravans: [ onTheRoad ], sequence: 1 };
	/** @type {{ texts: string[]; buttons: any[]; }} */
	const drawn = { texts: [], buttons: [] };
	const pen = /** @type {any} */ ({
		measure: value => value.length * 6,
		quads: [],
		textQuads: value => {
			drawn.texts.push( value );
			return [];
		},
		full: [ 0, 0, 800, 600 ],
		button: ( id, value, x, y, width, disabled, selected ) => drawn.buttons.push( { id, value, y, selected } )
	});
	const paint = () => {
		drawn.texts.length = drawn.buttons.length = 0;
		hud.paintStatus( pen, marks );
	};
	paint();
	assert.deepEqual( drawn.buttons.map( row => [ row.value, row.selected ] ), [ [ "Empire", true ] ] );
	// Each line is written twice: its shadow, then the words.
	assert.deepEqual( [ ...new Set( drawn.texts ) ], [ "Worker 1: caravan to Donwhang, on the road, about 9 min" ] );
	const id = drawn.buttons[0].id;
	assert.deepEqual( hud.activate( id, null ), { handled: true, command: null } );
	paint();
	assert.deepEqual( drawn.buttons.map( row => row.selected ), [ false ] );
	assert.deepEqual( drawn.texts, [] );
	hud.activate( id, null );
	paint();
	assert.equal( drawn.buttons[0].selected, true );
	assert.ok( drawn.texts.length > 0 );
	drawn.texts.length = drawn.buttons.length = 0;
	hud.paintStatus( pen, undefined );
	assert.deepEqual( drawn, { texts: [], buttons: [] } );
});

test("the map marks the caravans on the road and on a ferry; the status list writes every one out", () => {
	const marks = { caravans: [ onTheRoad, waiting, onTheFerry ], sequence: 1 };
	assert.deepEqual( empireMapMarks( marks ), [
		{ regionId: 25000, x: 1760.5, z: 480.2, label: "Worker 1: your caravan to Donwhang" },
		{ regionId: 24744, x: 900, z: 1100, label: "Your caravan to Jangan" }
	] );
	assert.deepEqual( empireMapMarks( undefined ), [] );
	assert.deepEqual( empireStatusLines( marks ), [
		"Worker 1: caravan to Donwhang, on the road, about 9 min",
		"Worker 2: caravan to Hotan, waits for a free place on the road",
		"Caravan to Jangan: on the ferry, less than 1 min"
	] );
	assert.deepEqual( empireStatusLines( undefined ), [] );
	const many = {
		caravans: Array.from( { length: 7 }, ( _, index ) => ({ ...onTheRoad, id: index + 1 }) ),
		sequence: 2
	};
	assert.equal( empireStatusLines( many ).length, 6 );
	assert.equal( empireStatusLines( many )[5], "and 2 more caravans" );
	// The status list is drawn anew only for a new list.
	const hud = createEmpireHud();
	assert.equal( hud.marksChanged( undefined ), false );
	assert.equal( hud.marksChanged( marks ), true );
	assert.equal( hud.marksChanged( marks ), false );
	assert.equal( hud.marksChanged( null ), true );
});

test("a board is known by its codename, and activating it sends the Empire's request, not an NPC select", async () => {
	assert.equal( empireRole( "npc", "NPC_SR_CLASSIC_EMPIRE_JANGAN" ), "board" );
	assert.equal( empireRole( "npc", "NPC_CH_SMITH" ), undefined );
	assert.equal( empireRole( "monster", "NPC_SR_CLASSIC_EMPIRE_JANGAN" ), undefined );
	// Every transport's body is a caravan, not only the camel (a donkey showed
	// every player the red sword).
	for ( const transport of [ "CARAVAN", "DONKEY", "HORSE", "OX" ] ) {
		assert.equal( empireRole( "monster", "MOB_SR_CLASSIC_EMPIRE_" + transport ), "caravan" );
	}
	assert.equal( empireRole( "monster", "MOB_CH_TIGERWOMAN" ), undefined );
	assert.equal( empireRole( "npc", "MOB_SR_CLASSIC_EMPIRE_DONKEY" ), undefined );
	assert.equal( empireRole( "npc", undefined ), undefined );
	// u8 4, then the board's gid, little endian.
	const open = empireOpenFrame( 0x12345678 );
	assert.equal( open.opcode, OP_EMPIRE_REQUEST );
	assert.deepEqual( [ ...open.payload ], [ 4, 0x78, 0x56, 0x34, 0x12 ] );
	assert.throws( () => empireOpenFrame( 0 ) );
	// A click on a board in reach: the one frame sent is the Empire's.
	const { createGameplay } = await load( "runtime/simulation/worker/session/world/gameplay/gameplay.ts" );
	const sent = [];
	const game = createGameplay( wire => sent.push( wire ) );
	game.bootstrap( { academyMember: false } );
	const local =
		/** @type {any} */ ({ gid: 1, kind: "local-player", regionId: 25000, x: 100, y: 0, z: 100, heading: 0 });
	game.seed( local );
	sent.length = 0;
	const board = { gid: 0x2a, kind: "npc", empire: "board", refObjId: 7002000, regionId: 25000, x: 101, y: 0, z: 100 };
	game.command( { kind: "select", gid: board.gid }, 0, /** @type {any} */ (board), local );
	assert.deepEqual( sent.map( wire => [ wire.opcode, ...wire.payload ] ), [ [
		OP_EMPIRE_REQUEST,
		4,
		0x2a,
		0,
		0,
		0
	] ] );
	const state = game.take();
	assert.ok( !state?.targetPending, "no native selection waits for an answer" );
	assert.ok( !state?.target, "nothing is selected" );
});

test("only a player in a thief suit may attack a caravan", () => {
	const caravan = { gid: 50, kind: "monster", empire: "caravan", name: "Caravan by Owner", refObjId: 7002100 };
	const wearing = ( /** @type {number | undefined} */ holdType ) => /** @type {any} */ ({
		local: { gid: 1, kind: "local-player", name: "me", holdType },
		social: { leader: 0, members: [] },
		fortress: { worldId: 0, worlds: [], fortresses: [], wars: [], registered: [], listId: 0 },
		capeTeam: () => undefined
	});
	const none = { entity: () => undefined, rider: () => undefined };
	const thief = wearing( 2 );
	assert.equal( canAttackCaravan( caravan, thief ), true );
	assert.equal( canAttackCaravan( { ...caravan, appearanceState: [ 2 ] }, thief ), false, "a dead one" );
	assert.equal(
		canAttackCaravan( { ...caravan, empire: undefined }, thief ),
		false,
		"another monster is not judged here"
	);
	for (
		const [name, holdType] of /** @type {const} */ ([ [ "no suit", undefined ], [ "trader", 1 ], [ "hunter", 3 ] ])
	) {
		const other = wearing( holdType );
		assert.equal( canAttackCaravan( caravan, other ), false, name );
		assert.equal( hoverAttack( caravan, other, none ), 0, name );
	}
	assert.equal( hoverAttack( caravan, thief, none ), 3 );
	// Nobody robs his own caravan, so its owner in a
	// thief suit gets no red sword on it either.
	const owner = { ...thief, local: { ...thief.local, name: "Owner" } };
	assert.equal( canAttackCaravan( caravan, owner ), false, "its owner" );
	assert.equal( hoverAttack( caravan, owner, none ), 0, "its owner" );
	// The worker's verdict rides the entity: the cursor, the click and a skill read it.
	const refused = { ...caravan, hoverAttack: 0 }, admitted = { ...caravan, hoverAttack: 3 };
	assert.equal( caravanSpared( refused ), true );
	assert.equal( caravanSpared( caravan ), true, "before the first verdict" );
	assert.equal( caravanSpared( admitted ), false );
	assert.equal( caravanSpared( { kind: "monster" } ), false, "an ordinary monster is never spared" );
	assert.equal( caravanSpared( undefined ), false );
	assert.equal( worldCursor( refused, thief.local ), 0x95 );
	assert.equal( worldCursor( admitted, thief.local ), 0x97 );
	assert.equal( worldCursor( { kind: "monster" }, thief.local ), 0x97 );
	assert.deepEqual( skillTargetAdmission( refused, thief, false, true, none ), { kind: "none" } );
	assert.deepEqual( skillTargetAdmission( admitted, thief, false, true, none ), { kind: "cast" } );
	assert.deepEqual( skillTargetAdmission( refused, thief, false, false, none ), { kind: "cast" }, "not offensive" );
});
