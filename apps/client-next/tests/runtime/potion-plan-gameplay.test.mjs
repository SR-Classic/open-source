/*
===========================================================================

potion-plan-gameplay.test.mjs - the potion plan inside the game worker

The findings of 2026-12-06 in the local game, played through the
real worker: the plan drinks again and again while the bar is under its
share, as fast as the potion's own cooldown allows; it starts again after
the bar was full once; and nothing is sent while the potion cools down or
a use still waits for its answer.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const { createGameplay } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts"
);
const { defaultPotionPlan } = await import( "../../src/engine/foundation/gameplay/potion-plan.ts" );
const { OP_CLASSIC_MENU } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/classic-menu/classic-menu.ts"
);

const OP_ITEM_USE = 0x75bd, OP_ITEM_USE_RESULT = 0xb5bd, OP_VITALS = 0x33a6;
// An HP potion's type word (type ids 3/3/1/1) and its bag place.
const HP_POTION = 0x8ec, SLOT = 13;
// The frame time of the test's steps, and a server that answers this late.
const FRAME_MS = 50, ANSWER_MS = 100;
const macro = { id: 9, title: "Ingame Macro", icon: "icon/srclassicmenu/macro.ddj", kind: "macro" };
const local = /** @type {any} */ ({
	gid: 1,
	countryByte9c: 0,
	regionId: 257,
	x: 0,
	y: 0,
	z: 0,
	heading: 0,
	appearanceState: [ 1, 0, 0 ]
});

/** The server's word for the player's hit points. */
function vitals( hp ) {
	const payload = new Uint8Array( 11 ), view = new DataView( payload.buffer );
	view.setUint32( 0, 1, true );
	payload[6] = 1;
	view.setUint32( 7, hp, true );
	return { opcode: OP_VITALS, payload };
}

/**
 * A player at 40 of 100 hit points with potions in the bag, on a shard
 * that offers the macro, his plan handed over: HP at the given share.
 * @returns {any}
 */
function world( percent = 50, potions = 200 ) {
	/** @type {any[]} */
	const sent = [];
	const game = createGameplay( frame => void sent.push( frame ) );
	game.bootstrap( {
		character: { hp: 40, mp: 100, maxHp: 100, maxMp: 100 },
		refItemSnapshot: [ { refObjId: 1, typeFlags: HP_POTION, nativeFields: {} } ],
		equipItems: [ { slot: SLOT, refObjId: 1, body: [ 1, 0, 0, 0, potions & 255, potions >>> 8 ] } ]
	} );
	game.worldReady();
	game.seed( local );
	game.receive(
		{
			opcode: OP_CLASSIC_MENU,
			payload: new TextEncoder().encode( JSON.stringify( { version: 1, entries: [ macro ] } ) )
		},
		0
	);
	const plan = defaultPotionPlan();
	game.command(
		/** @type {any} */ ({
			kind: "ingame-macro",
			operation: "potions",
			potions: { ...plan, rows: { ...plan.rows, hp: { on: true, percent, item: 0 } } },
			maxima: []
		}),
		0,
		undefined,
		local
	);
	game.receive( vitals( 40 ), 0 );
	sent.length = 0;
	return { game, sent };
}

/**
 * Runs the world from one time to another in frames. Every item use is
 * answered a moment later with success; hp says what the server reports
 * as the player's hit points at a time (undefined: nothing new). The
 * times at which a use went out.
 * @param {any} world
 * @param {number} from
 * @param {number} to
 * @param {( now: number ) => number | undefined} [hp]
 * @param {number} [potions]
 * @returns {number[]}
 */
function run( { game, sent }, from, to, hp = () => undefined, potions = 200 ) {
	const uses = [];
	let answerAt = Infinity, left = potions, seen = sent.length;
	for ( let now = from; now <= to; now += FRAME_MS ) {
		if ( now >= answerAt ) {
			left--;
			game.receive(
				{
					opcode: OP_ITEM_USE_RESULT,
					payload: Uint8Array.of( 1, SLOT, left & 255, left >>> 8, HP_POTION & 255, HP_POTION >>> 8 )
				},
				now
			);
			answerAt = Infinity;
		}
		const reported = hp( now );
		if ( reported !== undefined ) game.receive( vitals( reported ), now );
		game.step( now, local );
		for ( ; seen < sent.length; seen++ ) {
			if ( sent[seen].opcode !== OP_ITEM_USE ) continue;
			assert.equal( answerAt, Infinity, "a second use went out before the first was answered" );
			uses.push( now );
			answerAt = now + ANSWER_MS;
		}
	}
	return uses;
}

/**
 * A monster's hit on the player (0xB245 [1][0]): one impact of damage, not
 * fatal. The server sends no word of his hit points with it.
 */
function monsterHit( token, damage ) {
	const payload = new Uint8Array( 34 ), view = new DataView( payload.buffer );
	payload[0] = 1;
	view.setUint32( 2, 7, true );
	view.setUint32( 6, 5, true );
	view.setUint32( 10, token, true );
	view.setUint32( 14, 1, true );
	payload[18] = 1;
	payload[19] = 1;
	payload[20] = 1;
	view.setUint32( 21, 1, true );
	view.setUint32( 26, damage << 8, true );
	return { opcode: 0xb245, payload };
}

// The HP potion's own cooldown, and the longest time from its end to the
// next use: one look of the plan and one frame.
const COOLDOWN_MS = 1000, SLACK_MS = 150;

/** Every use follows the one before as soon as the cooldown allows, and never inside it. */
function steady( uses ) {
	for ( let index = 1; index < uses.length; index++ ) {
		const gap = uses[index] - uses[index - 1];
		assert.ok( gap >= COOLDOWN_MS, "a use went out inside the cooldown: " + uses.join( " " ) );
		assert.ok( gap <= ANSWER_MS + COOLDOWN_MS + SLACK_MS, "a pause between two uses: " + uses.join( " " ) );
	}
}

test("under its share the plan drinks again and again, as fast as the potion's cooldown allows", () => {
	const w = world();
	const uses = run( w, 0, 10000 );
	assert.ok( uses.length >= 9, "only " + uses.length + " uses in ten seconds: " + uses.join( " " ) );
	assert.ok( uses[0] <= SLACK_MS );
	steady( uses );
	w.game.dispose();
});

test("a monster's hits start the drinking although the server sends no word of the hit points", () => {
	const w = world();
	w.game.receive( vitals( 100 ), 0 );
	assert.deepEqual( run( w, 0, 2000 ), [], "a full bar at 50 percent drinks nothing" );
	// The first finding: hit down to 30 of 100, with no vitals word at all.
	w.game.receive( monsterHit( 9, 70 ), 2050 );
	const uses = run( w, 2100, 8000 );
	assert.ok( uses.length >= 5, "the hit started no steady drinking: " + uses.join( " " ) );
	assert.ok( uses[0] <= 2100 + SLACK_MS );
	steady( uses );
	w.game.dispose();
});

test("after the bar was full once the next hit starts the drinking again", () => {
	const w = world();
	const first = run( w, 0, 3000 );
	assert.ok( first.length >= 3 );
	// The potions healed him: the server says full, and the drinking stops.
	w.game.receive( vitals( 100 ), 3050 );
	assert.deepEqual( run( w, 4200, 7000 ), [] );
	// The second finding: hit again, and nothing came any more.
	w.game.receive( monsterHit( 10, 80 ), 7050 );
	const again = run( w, 7100, 12000 );
	assert.ok( again.length >= 4, "nothing after the bar was full once: " + again.join( " " ) );
	assert.ok( again[0] <= 7100 + SLACK_MS );
	steady( again );
	w.game.dispose();
});

test("at 100 percent it drinks on a full bar too; at 99 percent a full bar is left alone", () => {
	const always = world( 100 );
	always.game.receive( vitals( 100 ), 0 );
	const uses = run( always, 0, 5000 );
	assert.ok( uses.length >= 4 );
	steady( uses );
	always.game.dispose();
	const nearly = world( 99 );
	nearly.game.receive( vitals( 100 ), 0 );
	assert.deepEqual( run( nearly, 0, 3000 ), [] );
	nearly.game.receive( monsterHit( 9, 1 ), 3050 );
	assert.ok( run( nearly, 3100, 5000 ).length >= 1, "99 of 100 at 99 percent drinks" );
	nearly.game.dispose();
});

test("with the last potion gone nothing more is asked of the server", () => {
	const w = world( 50, 2 );
	const uses = run( w, 0, 6000, undefined, 2 );
	assert.equal( uses.length, 2 );
	w.game.dispose();
});

// ============================================================================
// The transport row (at 75 % the macro pots very often
// although the pet already has 100 %). The server sends a companion's HP
// as an absolute word with every hit and potion; the record the plan reads
// must follow it, not keep the value of the summon or the world entry.

// A transport (band 2: type ids 1/2/3/2) and its HP potion (3/3/1/4).
const TRANSPORT = 9001, TRANSPORT_REF = 6107, TRANSPORT_TID = 0x11c6;
const RIDE_POTION = 0x20ec, RIDE_SLOT = 14;

/** The companion's record as 0x3158 brings it at a summon or a world entry. */
function transportRecord( hp ) {
	const payload = new Uint8Array( 21 ), view = new DataView( payload.buffer );
	view.setUint32( 0, TRANSPORT, true );
	view.setUint32( 4, TRANSPORT_REF, true );
	view.setUint32( 8, hp, true );
	return { opcode: 0x3158, payload };
}

/** The server's word for the transport's hit points (publishCOSHit, a potion). */
function transportVitals( hp ) {
	const payload = new Uint8Array( 11 ), view = new DataView( payload.buffer );
	view.setUint32( 0, TRANSPORT, true );
	payload[6] = 1;
	view.setUint32( 7, hp, true );
	return { opcode: OP_VITALS, payload };
}

/**
 * A player at full health with transport potions in the bag and his
 * transport out at hp of 100, the plan's transport row at percent.
 * @returns {any}
 */
function transportWorld( hp, percent = 75 ) {
	/** @type {any[]} */
	const sent = [];
	const game = createGameplay( frame => void sent.push( frame ) );
	game.bootstrap( {
		character: { hp: 100, mp: 100, maxHp: 100, maxMp: 100 },
		refObjSnapshot: [ { kind: "cos", refObjId: TRANSPORT_REF, tidWord: TRANSPORT_TID } ],
		refItemSnapshot: [ { refObjId: 2, typeFlags: RIDE_POTION, nativeFields: {} } ],
		equipItems: [ { slot: RIDE_SLOT, refObjId: 2, body: [ 2, 0, 0, 0, 200, 0 ] } ]
	} );
	game.worldReady();
	game.seed( local );
	game.receive(
		{
			opcode: OP_CLASSIC_MENU,
			payload: new TextEncoder().encode( JSON.stringify( { version: 1, entries: [ macro ] } ) )
		},
		0
	);
	game.receive( transportRecord( hp ), 0 );
	const plan = defaultPotionPlan();
	game.command(
		/** @type {any} */ ({
			kind: "ingame-macro",
			operation: "potions",
			potions: { ...plan, rows: { ...plan.rows, rideHp: { on: true, percent, item: 0 } } },
			maxima: [ { gid: TRANSPORT, maxHp: 100 } ]
		}),
		0,
		undefined,
		local
	);
	game.receive( vitals( 100 ), 0 );
	sent.length = 0;
	return { game, sent };
}

/**
 * Steps the world in frames and answers every use with success; the times
 * at which a transport potion went out.
 * @param {any} world
 * @param {number} from
 * @param {number} to
 * @returns {number[]}
 */
function rideUses( { game, sent }, from, to ) {
	const uses = [];
	let answerAt = Infinity, seen = sent.length;
	for ( let now = from; now <= to; now += FRAME_MS ) {
		if ( now >= answerAt ) {
			game.receive(
				{
					opcode: OP_ITEM_USE_RESULT,
					payload: Uint8Array.of( 1, RIDE_SLOT, 150, 0, RIDE_POTION & 255, RIDE_POTION >>> 8 )
				},
				now
			);
			answerAt = Infinity;
		}
		game.step( now, local );
		for ( ; seen < sent.length; seen++ ) {
			if ( sent[seen].opcode !== OP_ITEM_USE ) continue;
			uses.push( now );
			answerAt = now + ANSWER_MS;
		}
	}
	return uses;
}

test("a transport healed to full stops drinking although its record came in hurt", () => {
	const w = transportWorld( 50 );
	const first = rideUses( w, 0, 600 );
	assert.equal( first.length, 1, "a transport at 50 of 100 at 75 percent drinks: " + first.join( " " ) );
	// The potion healed it: the server's absolute word says full.
	w.game.receive( transportVitals( 100 ), 650 );
	assert.deepEqual( rideUses( w, 700, 8000 ), [], "a full transport drank on" );
	w.game.dispose();
});

test("a transport summoned at full starts drinking once a hit takes it under its share", () => {
	const w = transportWorld( 100 );
	assert.deepEqual( rideUses( w, 0, 3000 ), [], "a full transport drank" );
	w.game.receive( transportVitals( 40 ), 3050 );
	const uses = rideUses( w, 3100, 4000 );
	assert.ok( uses.length >= 1, "a transport struck to 40 of 100 drank nothing" );
	assert.ok( uses[0] <= 3100 + SLACK_MS );
	w.game.dispose();
});
