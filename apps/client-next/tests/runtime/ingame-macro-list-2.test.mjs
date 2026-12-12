/*
===========================================================================

ingame-macro-list-2.test.mjs - the Ingame Macro keeps its monster and buffs first

The list of 2026-12-06: a unique inside the range comes first and
is not left; the monster being fought stays the target through a pause in
the fight, a change of the settings and a click of the player's own; and
the missing self buffs are cast before anything is attacked.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	createIngameMacro,
	INGAME_MACRO_THINK_MS: THINK_MS,
	INGAME_MACRO_PRESS_GAP_MS: PRESS_GAP_MS,
	INGAME_MACRO_STUCK_MS: STUCK_MS,
	INGAME_MACRO_STUCK_LONG_MS: STUCK_LONG_MS,
	INGAME_MACRO_HAND_PAUSE_MS: HAND_PAUSE_MS,
	INGAME_MACRO_BUFF_TRIES: BUFF_TRIES
} = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/ingame-macro.ts"
);
const { defaultIngameMacroSettings, ingameMacroSettings, ingameMacroUnique } = await import(
	"../../src/engine/foundation/gameplay/ingame-macro.ts"
);
const { createIngameMacroHud } = await import( "../../src/engine/runtime/ui/hud/ingame-macro-hud.ts" );

const REGION = 0x6a68;
const POSE = { regionId: REGION, x: 500, y: 0, z: 500, angle: 0 };
const START = 1000;
// A unique's grade in the rarity word (ingameMacroStrength).
const UNIQUE = 3;
/** @type {any} */
const ATTACK = { kind: "attack" };
/** @returns {any} */
const skill = id => ({ kind: "skill", id });

/** @returns {any} */
function monster( gid, x, more = {} ) {
	return { gid, kind: "monster", regionId: REGION, x, y: 0, z: 500, ...more };
}

/**
 * One look at a calm world; hp gives the monsters' hit points by gid.
 * @returns {any}
 */
function view( now, monsters, selected = 0, more = {} ) {
	const ready = more.ready ?? [], hp = more.hp ?? {};
	return {
		now,
		local: { gid: 1, kind: "local-player", regionId: REGION, x: 500, y: 0, z: 500 },
		monsters,
		selected,
		selecting: false,
		busy: false,
		queued: false,
		moving: false,
		skillReady: id => ready.includes( id ),
		effectOn: id => (more.active ?? []).includes( id ),
		berserkReady: false,
		bag: { hpPotions: 50, mpPotions: 50, returnSlot: 0, reviveSlot: 0, reviveScrolls: 0, hammerSlot: 0 },
		worn: false,
		drop: 0,
		progress: "0|0",
		party: [],
		memberEffectOn: () => false,
		hpOf: gid => hp[gid],
		raised: false,
		...more
	};
}

/**
 * A started macro.
 * @returns {any}
 */
function started( more = {} ) {
	const macro = createIngameMacro();
	macro.start( POSE, START, { ...defaultIngameMacroSettings(), ...more } );
	return macro;
}

test("the setting for uniques is off unless the player turns it on, and a unique is told by its grade", () => {
	assert.equal( defaultIngameMacroSettings().unique, false );
	assert.equal( ingameMacroSettings( { unique: "yes" } ).unique, false );
	assert.equal( ingameMacroSettings( { unique: true } ).unique, true );
	assert.equal( ingameMacroUnique( { rarity: UNIQUE } ), true );
	assert.equal( ingameMacroUnique( { rarity: 1 } ), false );
	assert.equal( ingameMacroUnique( {} ), false );
});

test("with uniques first a unique inside the range is taken before a nearer monster", () => {
	const near = monster( 10, 520 ), boss = monster( 20, 700, { rarity: UNIQUE } );
	assert.deepEqual( started().think( view( START, [ near, boss ] ) ).order, { kind: "select", gid: 10 } );
	assert.deepEqual( started( { unique: true } ).think( view( START, [ near, boss ] ) ).order, {
		kind: "select",
		gid: 20
	} );
	// Whatever the priority says.
	const weak = started( { unique: true, priority: "lowest" } );
	assert.deepEqual( weak.think( view( START, [ { ...near, maxHp: 1 }, { ...boss, maxHp: 9 } ] ) ).order, {
		kind: "select",
		gid: 20
	} );
});

test("a unique that walks into the range is taken at once, between two actions", () => {
	const macro = started( { unique: true, sequence: [ ATTACK ] } );
	const near = monster( 10, 520 ), boss = monster( 20, 700, { rarity: UNIQUE } );
	assert.deepEqual( macro.think( view( START, [ near ] ) ).order, { kind: "select", gid: 10 } );
	// In the middle of a skill nothing is broken off.
	assert.equal(
		macro.think( view( START + THINK_MS, [ near, boss ], 10, { busy: true, queued: true } ) ).order,
		null
	);
	assert.deepEqual( macro.think( view( START + 2 * THINK_MS, [ near, boss ], 10 ) ).order, {
		kind: "select",
		gid: 20
	} );
	// Without the setting the monster being fought stays.
	const plain = started( { sequence: [ ATTACK ] } );
	plain.think( view( START, [ near ] ) );
	assert.deepEqual( plain.think( view( START + THINK_MS, [ near, boss ], 10 ) ).order, { kind: "attack", gid: 10 } );
});

test("the fight with a unique is not left for a second unique, nor by the lure mode's steps", () => {
	const boss = monster( 20, 560, { rarity: UNIQUE } ), other = monster( 21, 510, { rarity: UNIQUE } );
	const lure = { mode: "lure", lureSteps: 1, sequence: [ skill( 7 ) ] }, ready = [ 7 ];
	const press = { kind: "skill", skillId: 7, gid: 20 }, again = START + THINK_MS + PRESS_GAP_MS;
	const macro = started( { ...lure, unique: true } );
	assert.deepEqual( macro.think( view( START, [ boss ], 0, { ready } ) ).order, { kind: "select", gid: 20 } );
	assert.deepEqual( macro.think( view( START + THINK_MS, [ boss, other ], 20, { ready } ) ).order, press );
	// One step was the lure's count: a normal monster would be left now. The
	// unique is fought on, and the nearer second unique does not take over.
	assert.deepEqual( macro.think( view( again, [ boss, other ], 20, { ready, hp: { 20: 90 } } ) ).order, press );
	// Without the setting the lure mode leaves it after its step.
	const plain = started( lure );
	plain.think( view( START, [ boss ], 0, { ready } ) );
	assert.deepEqual( plain.think( view( START + THINK_MS, [ boss ], 20, { ready } ) ).order, press );
	assert.notDeepEqual( plain.think( view( again, [ boss ], 20, { ready } ) ).order, press );
});

test("a monster that was hurt is not given up in a pause of the fight, only after the long wait", () => {
	const macro = started( { sequence: [ ATTACK ] } );
	const first = monster( 10, 520 ), second = monster( 11, 560 );
	const monsters = [ first, second ];
	macro.think( view( START, monsters, 0, { hp: { 10: 100 } } ) );
	assert.deepEqual( macro.think( view( START + THINK_MS, monsters, 10, { hp: { 10: 100 } } ) ).order, {
		kind: "attack",
		gid: 10
	} );
	// Its hit points fell once; then nothing moves (a stun, every skill cooling down).
	let now = START + 2 * THINK_MS;
	for ( ; now < START + THINK_MS + STUCK_LONG_MS - 2 * THINK_MS; now += THINK_MS ) {
		const look = macro.think( view( now, monsters, 10, { hp: { 10: 80 } } ) );
		assert.notEqual( look.order?.kind, "select", "left its monster at " + now );
		assert.equal( look.ignored, undefined );
	}
	// Thirty seconds without any change: now it is given up, and the next one is taken.
	let ignored = false, taken = 0;
	for ( ; now < START + STUCK_LONG_MS + 6 * THINK_MS && !taken; now += THINK_MS ) {
		const look = macro.think( view( now, monsters, 10, { hp: { 10: 80 } } ) );
		ignored ||= look.ignored === true;
		if ( look.order?.kind === "select" ) taken = look.order.gid;
	}
	assert.equal( ignored, true );
	assert.equal( taken, 11 );
});

test("a monster that was never hurt is still given up after the short wait", () => {
	const macro = started( { sequence: [ ATTACK ] } );
	const monsters = [ monster( 10, 520 ), monster( 11, 560 ) ];
	macro.think( view( START, monsters, 0, { hp: { 10: 100 } } ) );
	let ignored = false;
	for ( let now = START + THINK_MS; now <= START + 2 * THINK_MS + STUCK_MS; now += THINK_MS ) {
		ignored ||= macro.think( view( now, monsters, 10, { hp: { 10: 100 } } ) ).ignored === true;
	}
	assert.equal( ignored, true );
});

test("new settings for a running macro keep the monster being fought", () => {
	const macro = started( { priority: "highest", sequence: [ ATTACK ] } );
	const big = monster( 10, 600, { maxHp: 900, rarity: 0 } ), small = monster( 11, 520, { maxHp: 10, rarity: 0 } );
	assert.deepEqual( macro.think( view( START, [ big, small ] ) ).order, { kind: "select", gid: 10 } );
	macro.retune( { ...defaultIngameMacroSettings(), priority: "lowest", sequence: [ ATTACK ] } );
	assert.deepEqual( macro.think( view( START + THINK_MS, [ big, small ], 10 ) ).order, { kind: "attack", gid: 10 } );
});

test("a monster the player clicked himself becomes the target after the pause", () => {
	const macro = started( { sequence: [ ATTACK ] } );
	const mine = monster( 10, 520 ), his = monster( 11, 600 ), far = monster( 12, 99999 );
	const monsters = [ mine, his, far ];
	macro.think( view( START, monsters ) );
	macro.pause( START + THINK_MS );
	const after = START + THINK_MS + HAND_PAUSE_MS;
	// He selected the other one: the macro fights that one and does not go back.
	assert.deepEqual( macro.think( view( after, monsters, 11 ) ).order, { kind: "attack", gid: 11 } );
	// A click on something outside the range is not followed.
	macro.pause( after + THINK_MS );
	const later = after + THINK_MS + HAND_PAUSE_MS;
	assert.deepEqual( macro.think( view( later, monsters, 12 ) ).order, { kind: "select", gid: 11 } );
});

test("at the start the missing self buffs are cast first, one after the other, then a monster is taken", () => {
	const macro = started( { upkeep: [ 20, 21 ], sequence: [ ATTACK ] } );
	const monsters = [ monster( 10, 520 ) ], ready = [ 20, 21 ];
	assert.deepEqual( macro.think( view( START, monsters, 0, { ready } ) ).order, { kind: "skill", skillId: 20 } );
	// The first buff is being cast, the second is still owed: no monster yet.
	assert.equal( macro.think( view( START + THINK_MS, monsters, 0, { ready, busy: true } ) ).order, null );
	assert.equal(
		macro.think( view( START + 2 * THINK_MS, monsters, 0, { ready, busy: true, active: [ 20 ] } ) ).order,
		null
	);
	const second = START + PRESS_GAP_MS + THINK_MS;
	assert.deepEqual( macro.think( view( second, monsters, 0, { ready, active: [ 20 ] } ) ).order, {
		kind: "skill",
		skillId: 21
	} );
	assert.equal(
		macro.think( view( second + THINK_MS, monsters, 0, { ready, busy: true, active: [ 20 ] } ) ).order,
		null
	);
	// Both are on: now the monster.
	assert.deepEqual( macro.think( view( second + 2 * THINK_MS, monsters, 0, { ready, active: [ 20, 21 ] } ) ).order, {
		kind: "select",
		gid: 10
	} );
});

test("a buff on cooldown does not hold the attack back", () => {
	const macro = started( { upkeep: [ 20 ], sequence: [ ATTACK ] } );
	assert.deepEqual( macro.think( view( START, [ monster( 10, 520 ) ] ) ).order, { kind: "select", gid: 10 } );
});

test("a buff that never shows an effect is pressed a few times and then no longer waited for", () => {
	const macro = started( { upkeep: [ 20 ], sequence: [ ATTACK ] } );
	const monsters = [ monster( 10, 520 ) ], ready = [ 20 ];
	let presses = 0, now = START, order = null;
	for ( ; now < START + 20 * PRESS_GAP_MS; now += THINK_MS ) {
		order = macro.think( view( now, monsters, 0, { ready } ) ).order;
		if ( order?.kind === "select" ) break;
		if ( order?.kind === "skill" ) presses++;
	}
	assert.equal( presses, BUFF_TRIES );
	assert.deepEqual( order, { kind: "select", gid: 10 } );
});

test("in a fight a buff that ran out is not kept waiting behind the next attack skill", () => {
	const macro = started( { upkeep: [ 20 ], sequence: [ skill( 7 ) ] } );
	const monsters = [ monster( 10, 520 ) ], ready = [ 7, 20 ];
	macro.think( view( START, monsters, 0, { ready, active: [ 20 ] } ) );
	assert.deepEqual( macro.think( view( START + THINK_MS, monsters, 10, { ready, active: [ 20 ] } ) ).order, {
		kind: "skill",
		skillId: 7,
		gid: 10
	} );
	// The buff ran out while the skill runs: nothing is sent ahead ...
	assert.equal( macro.think( view( START + 2 * THINK_MS, monsters, 10, { ready, busy: true } ) ).order, null );
	// ... and the buff is the next press once the skill is over.
	assert.deepEqual( macro.think( view( START + THINK_MS + PRESS_GAP_MS, monsters, 10, { ready } ) ).order, {
		kind: "skill",
		skillId: 20
	} );
});

test("the window names the priorities by what they compare and has the row for uniques", () => {
	const hud = createIngameMacroHud( null );
	assert.equal( hud.activate( "ingame-macro:unique:on", false ).handled, true );
	assert.equal( hud.settings().unique, true );
	assert.deepEqual( hud.activate( "ingame-macro:unique:off", true ).command, {
		kind: "ingame-macro",
		operation: "settings",
		settings: hud.settings()
	} );
	assert.equal( hud.settings().unique, false );
});
