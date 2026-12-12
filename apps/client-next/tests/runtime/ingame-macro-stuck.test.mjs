/*
===========================================================================

ingame-macro-stuck.test.mjs - the Ingame Macro gives up a monster it cannot get at

The macro's owner alone: a monster whose hit points do not move although
the macro stands and attacks it is left alone for half a minute and the
next one is taken; the player is told once for a group of them; a monster
the player is still walking to, and one whose hit points fall, are kept.

===========================================================================
*/
import assert from "node:assert/strict";
import { test } from "node:test";
import "../helpers/native-source-loader.mjs";

const {
	createIngameMacro,
	INGAME_MACRO_THINK_MS,
	INGAME_MACRO_STUCK_MS,
	INGAME_MACRO_STUCK_LONG_MS,
	INGAME_MACRO_IGNORE_MS
} = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/ingame-macro.ts"
);
const { defaultIngameMacroSettings, INGAME_MACRO_IGNORE_SECONDS, INGAME_MACRO_IGNORED_TEXT } = await import(
	"../../src/engine/foundation/gameplay/ingame-macro.ts"
);

const REGION = 0x6a68;
const POSE = { regionId: REGION, x: 500, y: 0, z: 500, angle: 0 };
const BAG = { hpPotions: 50, mpPotions: 50, returnSlot: 20, reviveSlot: 22, reviveScrolls: 2, hammerSlot: 21 };
const START = 1000;

/** @returns {any} */
function entity( gid, x, z ) {
	return { gid, kind: "monster", regionId: REGION, x, y: 0, z };
}

/**
 * One look at a calm world; hp gives each monster's hit points.
 * @returns {any}
 */
function view( now, monsters, selected, hp, more = {} ) {
	return {
		now,
		local: entity( 1, 500, 500 ),
		monsters,
		selected,
		selecting: false,
		busy: false,
		queued: false,
		moving: false,
		skillReady: () => false,
		effectOn: () => false,
		berserkReady: false,
		bag: BAG,
		worn: false,
		drop: 0,
		progress: "0|0",
		party: [],
		memberEffectOn: () => false,
		raised: false,
		hpOf: hp,
		...more
	};
}

/**
 * Looks from one time to another at the macro's own pace, the server
 * holding whatever the macro last selected, and returns every look that
 * gave an order or said something.
 */
function run( macro, from, until, monsters, hp, more = {} ) {
	const told = [];
	let selected = more.selected ?? 0;
	for ( let now = from; now <= until; now += INGAME_MACRO_THINK_MS ) {
		const look = macro.think( view( now, monsters, selected, hp, more.view ) );
		if ( look.order?.kind === "select" && !more.ungranted ) selected = look.order.gid;
		if ( look.order || look.ignored ) told.push( { now, ...look } );
	}
	return { told, selected };
}

test("the line the player reads names the time the monster is left alone", () => {
	assert.equal( INGAME_MACRO_IGNORE_MS, INGAME_MACRO_IGNORE_SECONDS * 1000 );
	assert.ok( INGAME_MACRO_IGNORED_TEXT.includes( INGAME_MACRO_IGNORE_SECONDS + " seconds" ) );
});

test("a monster whose hit points do not move under the attack is given up, said once, and the next is taken", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 520, 500 ), entity( 11, 560, 500 ) ];
	macro.start( POSE, START, defaultIngameMacroSettings() );
	// The first press goes out one look after the selection.
	const struck = START + INGAME_MACRO_THINK_MS, gaveUp = struck + INGAME_MACRO_STUCK_MS;
	const first = run( macro, START, gaveUp, monsters, () => 100 );
	assert.deepEqual( first.told[0], { now: START, order: { kind: "select", gid: 10 }, stopped: false } );
	assert.deepEqual( first.told[1], { now: struck, order: { kind: "attack", gid: 10 }, stopped: false } );
	// Not before its time, then once, with the word for the player.
	assert.deepEqual( first.told.filter( look => look.ignored ), [
		{ now: gaveUp, order: null, stopped: false, ignored: true }
	] );
	assert.equal( macro.running(), true );

	// The next look takes the other monster, not the one it gave up.
	const next = run( macro, gaveUp + INGAME_MACRO_THINK_MS, gaveUp + INGAME_MACRO_THINK_MS, monsters, () => 100, {
		selected: 10
	} );
	assert.deepEqual( next.told[0].order, { kind: "select", gid: 11 } );
});

test("a second monster behind the same wall is given up without another line, and both come back later", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 520, 500 ), entity( 11, 560, 500 ) ];
	macro.start( POSE, START, defaultIngameMacroSettings() );
	const all = run( macro, START, START + INGAME_MACRO_IGNORE_MS, monsters, () => 100 );
	// Both were tried, the player was told once.
	assert.deepEqual(
		all.told.filter( look => look.order?.kind === "select" ).slice( 0, 2 ).map( look => look.order.gid ),
		[
			10,
			11
		]
	);
	assert.equal( all.told.filter( look => look.ignored ).length, 1 );
	// With both given up nothing is selected until the first one's time is over.
	const selects = all.told.filter( look => look.order?.kind === "select" );
	assert.equal( selects.length, 2 );
	const later = run(
		macro,
		START + INGAME_MACRO_IGNORE_MS + INGAME_MACRO_THINK_MS,
		START + INGAME_MACRO_IGNORE_MS + INGAME_MACRO_STUCK_MS + 4 * INGAME_MACRO_THINK_MS,
		monsters,
		() => 100,
		{ selected: all.selected }
	);
	assert.deepEqual( later.told.find( look => look.order?.kind === "select" )?.order, { kind: "select", gid: 10 } );
});

test("a monster whose hit points fall is fought to the end", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 520, 500 ), entity( 11, 560, 500 ) ];
	macro.start( POSE, START, defaultIngameMacroSettings() );
	let hp = 100000;
	const fight = run( macro, START, START + 3 * INGAME_MACRO_STUCK_LONG_MS, monsters, () => hp-- );
	assert.equal( fight.told.some( look => look.ignored ), false );
	assert.deepEqual( fight.told.filter( look => look.order?.kind === "select" ).map( look => look.order.gid ), [
		10
	] );
});

test("a monster the player is still walking to is not given up early, only after the long wait", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 700, 500 ) ];
	macro.start( POSE, START, defaultIngameMacroSettings() );
	const walking = { view: { moving: true } };
	const early = run(
		macro,
		START,
		START + INGAME_MACRO_STUCK_LONG_MS - INGAME_MACRO_THINK_MS,
		monsters,
		() => 100,
		walking
	);
	assert.equal( early.told.some( look => look.ignored ), false );
	const late = run(
		macro,
		START + INGAME_MACRO_STUCK_LONG_MS,
		START + INGAME_MACRO_STUCK_LONG_MS,
		monsters,
		() => 100,
		{
			...walking,
			selected: 10
		}
	);
	assert.equal( late.told[0]?.ignored, true );
});

test("a monster the server never lets the player select is given up after the long wait", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 520, 500 ) ];
	macro.start( POSE, START, defaultIngameMacroSettings() );
	const looks = run( macro, START, START + INGAME_MACRO_STUCK_LONG_MS, monsters, () => undefined, {
		ungranted: true
	} );
	assert.deepEqual( looks.told.filter( look => look.ignored ).map( look => look.now ), [
		START + INGAME_MACRO_STUCK_LONG_MS
	] );
	// Until then it only asked for the selection, never attacked.
	assert.equal( looks.told.some( look => look.order?.kind === "attack" ), false );
});

test("stopping the macro forgets the monsters it gave up", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 520, 500 ) ];
	macro.start( POSE, START, defaultIngameMacroSettings() );
	const end = START + INGAME_MACRO_THINK_MS + INGAME_MACRO_STUCK_MS;
	assert.equal( run( macro, START, end, monsters, () => 100 ).told.some( look => look.ignored ), true );
	macro.stop();
	macro.start( POSE, end + 1000, defaultIngameMacroSettings() );
	assert.deepEqual( macro.think( view( end + 1000, monsters, 0, () => 100 ) ).order, { kind: "select", gid: 10 } );
});
