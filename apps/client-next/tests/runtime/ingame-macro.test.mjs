/*
===========================================================================

ingame-macro.test.mjs - the shard's Ingame Macro: its modes, sequence and pace

The macro's owner alone: which monster it takes, how it works through its
sequence, its imbue and its buffs, its three modes, how it waits, how it
walks back to its point, and what it does when its player dies; and the
settings' check. The worker hooks (the menu entry that offers it, the
start and the stop) are driven through createGameplay in
ingame-macro-gameplay.test.mjs.

===========================================================================
*/
import assert from "node:assert/strict";
import { test } from "node:test";
import "../helpers/native-source-loader.mjs";

const {
	createIngameMacro,
	ingameMacroAnchor,
	ingameMacroTarget,
	INGAME_MACRO_HAND_PAUSE_MS,
	INGAME_MACRO_STUCK_MS,
	INGAME_MACRO_THINK_MS,
	INGAME_MACRO_SELECT_RETRY_MS,
	INGAME_MACRO_ATTACK_REPEAT_MS,
	INGAME_MACRO_PRESS_GAP_MS,
	INGAME_MACRO_RETURN_REPEAT_MS,
	INGAME_MACRO_BERSERK_REPEAT_MS,
	INGAME_MACRO_REPAIR_REPEAT_MS,
	INGAME_MACRO_PICKUP_REPEAT_MS,
	INGAME_MACRO_PICKUP_TRIES,
	INGAME_MACRO_REVIVE_DELAY_MS,
	INGAME_MACRO_REVIVE_REPEAT_MS
} = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/ingame-macro.ts"
);
const {
	defaultIngameMacroSettings,
	ingameMacroFollowRanks,
	ingameMacroSettings,
	ingameMacroOffered,
	ingameMacroAttackSkill,
	ingameMacroUpkeepSkill,
	ingameMacroEffectOn,
	ingameMacroRadius,
	ingameMacroBerserks,
	ingameMacroBag,
	ingameMacroStrength,
	ingameMacroRing,
	ingameMacroRingPixels,
	INGAME_MACRO_RING_DOTS_MAX,
	INGAME_MACRO_RING_DOTS_MIN,
	ingameMacroRadiusStep,
	INGAME_MACRO_LURE_MAX,
	INGAME_MACRO_LURE_MIN,
	INGAME_MACRO_POINT_REACH,
	INGAME_MACRO_RADII,
	INGAME_MACRO_RADIUS_DEFAULT,
	INGAME_MACRO_SEQUENCE_SLOTS,
	INGAME_MACRO_UNITS_PER_METRE,
	INGAME_MACRO_UPKEEP_SLOTS
} = await import( "../../src/engine/foundation/gameplay/ingame-macro.ts" );

const REGION = 0x6a68;
const POSE = { regionId: REGION, x: 500, y: 0, z: 500, angle: 0 };
const ANCHOR = { regionId: REGION, x: 500, y: 0, z: 500 };
const DEAD = [ 2 ];
// A bag with potions of both kinds, a return scroll in slot 20 and a hammer in slot 21.
const BAG = { hpPotions: 50, mpPotions: 50, returnSlot: 20, reviveSlot: 22, reviveScrolls: 2, hammerSlot: 21 };
const RADIUS = INGAME_MACRO_RADIUS_DEFAULT * INGAME_MACRO_UNITS_PER_METRE;
/** @type {import("../../src/engine/contracts/ingame-macro").IngameMacroStep} */
const ATTACK = { kind: "attack" };
/** @returns {import("../../src/engine/contracts/ingame-macro").IngameMacroStep} */
const skill = id => ({ kind: "skill", id });

/**
 * Settings with the given fields over the defaults.
 * @returns {import("../../src/engine/contracts/ingame-macro").IngameMacroSettings}
 */
function settings( more = {} ) {
	return { ...defaultIngameMacroSettings(), ...more };
}

/** @returns {any} */
function entity( gid, x, z, appearanceState ) {
	return { gid, kind: "monster", regionId: REGION, x, y: 0, z, ...(appearanceState ? { appearanceState } : {}) };
}

/**
 * One look. ready names the skills off their cooldown and active the
 * skills whose effect the player holds; the rest of the world is calm
 * unless a field says otherwise.
 * @returns {any}
 */
function view( now, monsters, selected = 0, more = {} ) {
	const ready = more.ready ?? [];
	return {
		now,
		local: entity( 1, 500, 500 ),
		monsters,
		selected,
		selecting: false,
		busy: false,
		queued: false,
		moving: false,
		skillReady: id => ready.includes( id ),
		effectOn: id => (more.active ?? []).includes( id ),
		berserkReady: false,
		bag: BAG,
		worn: false,
		drop: 0,
		progress: "0|0",
		party: [],
		memberEffectOn: () => false,
		// The monsters' hit points move with every look unless a test says otherwise.
		hpOf: () => now,
		raised: false,
		...more
	};
}

/** A macro that has its monster 10 selected; the next look is at the returned time. */
function fighting( more = {} ) {
	const macro = createIngameMacro(), monsters = [ entity( 10, 540, 500 ) ];
	macro.start( POSE, 1000, settings( more ) );
	assert.deepEqual( macro.think( view( 1000, monsters ) ).order, { kind: "select", gid: 10 } );
	return { macro, monsters, now: 1000 + INGAME_MACRO_THINK_MS };
}

test("the target is the nearest living monster inside the radius around the anchor", () => {
	const local = entity( 1, 500, 500 );
	const near = entity( 10, 540, 500 ), far = entity( 11, 600, 500 );
	assert.equal( ingameMacroTarget( [ far, near ], ANCHOR, local, RADIUS ), near );
	assert.equal( ingameMacroTarget( [ entity( 12, 500 + RADIUS + 1, 500 ) ], ANCHOR, local, RADIUS ), undefined );
	assert.equal( ingameMacroTarget( [ entity( 13, 510, 500, DEAD ) ], ANCHOR, local, RADIUS ), undefined );
	// A monster the lure mode has passed is left out.
	assert.equal( ingameMacroTarget( [ far, near ], ANCHOR, local, RADIUS, new Set( [ 10 ] ) ), far );
});

test("the radius is measured from the anchor, not from the player", () => {
	// The player stands at the rim; a monster just past the rim is near him
	// but outside the macro's place.
	const local = entity( 1, 500 + RADIUS, 500 );
	const past = entity( 10, 500 + RADIUS + 20, 500 ), inside = entity( 11, 500 + RADIUS - 100, 500 );
	assert.equal( ingameMacroTarget( [ past, inside ], ANCHOR, local, RADIUS ), inside );
});

test("the anchor is the set point when it is in reach, else the place the player stands on", () => {
	assert.deepEqual( ingameMacroAnchor( POSE, null ), ANCHOR );
	const near = { regionId: REGION, x: 900, y: 0, z: 500 };
	assert.deepEqual( ingameMacroAnchor( POSE, near ), near );
	const far = {
		regionId: REGION,
		x: 500 + (INGAME_MACRO_POINT_REACH + 1) * INGAME_MACRO_UNITS_PER_METRE,
		y: 0,
		z: 500
	};
	assert.deepEqual( ingameMacroAnchor( POSE, far ), ANCHOR );
});

test("a macro started with a set point hunts around that point", () => {
	const point = { regionId: REGION, x: 900, y: 0, z: 500 };
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { point, radius: 10 } ) );
	// A monster beside the player is outside the point's radius; one beside the point is inside.
	assert.deepEqual(
		macro.think( view( 1000, [ entity( 10, 520, 500 ), entity( 11, 950, 500 ) ] ) ).order,
		{ kind: "select", gid: 11 }
	);
});

test("the radius the player set decides which monsters count", () => {
	const monsters = [ entity( 10, 500 + 80, 500 ) ];
	const small = createIngameMacro(), large = createIngameMacro();
	small.start( POSE, 1000, settings( { radius: 5 } ) );
	large.start( POSE, 1000, settings( { radius: 10 } ) );
	assert.equal( small.think( view( 1000, monsters ) ).order, null );
	assert.deepEqual( large.think( view( 1000, monsters ) ).order, { kind: "select", gid: 10 } );
});

test("a macro that was not started gives no order", () => {
	const macro = createIngameMacro();
	assert.equal( macro.running(), false );
	assert.equal( macro.due( 1000 ), false );
	assert.deepEqual( macro.think( view( 1000, [ entity( 10, 510, 500 ) ] ) ), { order: null, stopped: false } );
});

test("the Auto Attack is pressed once the server granted the selection, and then left to the server", () => {
	const { macro, monsters, now } = fighting();
	// Not granted yet: it waits instead of clicking again.
	assert.equal( macro.think( view( now, monsters, 0, { selecting: true } ) ).order, null );
	assert.deepEqual( macro.think( view( now + INGAME_MACRO_THINK_MS, monsters, 10 ) ).order, {
		kind: "attack",
		gid: 10
	} );
	assert.equal( macro.think( view( now + 2 * INGAME_MACRO_THINK_MS, monsters, 10 ) ).order, null );
});

test("the macro looks only at its own pace", () => {
	const { macro, monsters, now } = fighting();
	assert.equal( macro.due( now - 1 ), false );
	assert.equal( macro.think( view( now - 1, monsters, 10 ) ).order, null );
	assert.equal( macro.due( now ), true );
});

test("a selection the server never granted is asked for again after the retry time", () => {
	const { macro, monsters, now } = fighting();
	assert.equal( macro.think( view( now, monsters ) ).order, null );
	assert.deepEqual(
		macro.think( view( 1000 + INGAME_MACRO_SELECT_RETRY_MS, monsters ) ).order,
		{ kind: "select", gid: 10 }
	);
});

test("the Auto Attack on a monster that still lives is repeated only after the pause", () => {
	const { macro, monsters, now } = fighting();
	assert.equal( macro.think( view( now, monsters, 10 ) ).order?.kind, "attack" );
	assert.equal( macro.think( view( now + INGAME_MACRO_ATTACK_REPEAT_MS - 1, monsters, 10 ) ).order, null );
	assert.deepEqual(
		macro.think( view( now + INGAME_MACRO_ATTACK_REPEAT_MS + INGAME_MACRO_THINK_MS, monsters, 10 ) ).order,
		{ kind: "attack", gid: 10 }
	);
});

test("the sequence is worked through in order and starts over", () => {
	const { macro, monsters, now } = fighting( { sequence: [ skill( 7 ), skill( 8 ) ] } );
	const ready = [ 7, 8 ], gap = INGAME_MACRO_PRESS_GAP_MS;
	assert.deepEqual( macro.think( view( now, monsters, 10, { ready } ) ).order, {
		kind: "skill",
		skillId: 7,
		gid: 10
	} );
	assert.deepEqual(
		macro.think( view( now + gap, monsters, 10, { ready } ) ).order,
		{ kind: "skill", skillId: 8, gid: 10 }
	);
	assert.deepEqual(
		macro.think( view( now + 2 * gap, monsters, 10, { ready } ) ).order,
		{ kind: "skill", skillId: 7, gid: 10 }
	);
});

test("a skill still cooling down is passed over, and with no step ready the macro waits", () => {
	const { macro, monsters, now } = fighting( { sequence: [ skill( 7 ), skill( 8 ) ] } );
	assert.deepEqual(
		macro.think( view( now, monsters, 10, { ready: [ 8 ] } ) ).order,
		{ kind: "skill", skillId: 8, gid: 10 }
	);
	assert.equal( macro.think( view( now + INGAME_MACRO_PRESS_GAP_MS, monsters, 10, { ready: [] } ) ).order, null );
});

test("a sequence without the Auto Attack never attacks by itself", () => {
	const { macro, monsters, now } = fighting( { sequence: [ skill( 7 ) ] } );
	for ( let look = 0; look < 20; look++ ) {
		assert.equal( macro.think( view( now + look * INGAME_MACRO_THINK_MS, monsters, 10 ) ).order, null );
	}
});

test("two skills are never pressed closer together than the press gap", () => {
	const { macro, monsters, now } = fighting( { sequence: [ skill( 7 ), skill( 8 ) ] } );
	const ready = [ 7, 8 ];
	assert.equal( macro.think( view( now, monsters, 10, { ready } ) ).order?.kind, "skill" );
	assert.equal( macro.think( view( now + INGAME_MACRO_THINK_MS, monsters, 10, { ready } ) ).order, null );
});

test("inside a skill's action the macro presses nothing once an action waits behind it", () => {
	const { macro, monsters, now } = fighting( { sequence: [ skill( 7 ), ATTACK ], upkeep: [ 20 ], imbue: 30 } );
	assert.equal(
		macro.think( view( now, monsters, 10, { ready: [ 7, 20, 30 ], busy: true, queued: true } ) ).order,
		null
	);
});

test("inside a skill's action the next skill of the rotation is sent after it, and only a skill", () => {
	const { macro, monsters, now } = fighting( {
		sequence: [ ATTACK, skill( 7 ), skill( 8 ) ],
		upkeep: [ 20 ],
		imbue: 30
	} );
	// The buff is held: one that is owed lets no attack skill go ahead of it
	// (ingame-macro-list-2.test.mjs).
	const ready = [ 7, 8, 20, 30 ], active = [ 20 ];
	// Neither the imbue nor the Auto Attack goes behind a running skill.
	assert.deepEqual( macro.think( view( now, monsters, 10, { ready, active, busy: true } ) ).order, {
		kind: "skill",
		skillId: 7,
		gid: 10
	} );
	// The server's word that the place is taken has not come: no second press yet.
	assert.equal( macro.think( view( now + 100, monsters, 10, { ready, active, busy: true } ) ).order, null );
	// It came: nothing more is sent while one waits.
	assert.equal(
		macro.think( view( now + INGAME_MACRO_THINK_MS, monsters, 10, { ready, active, busy: true, queued: true } ) )
			.order,
		null
	);
	// The waiting skill has started and nothing waits: the one after it follows.
	assert.deepEqual(
		macro.think( view( now + 2 * INGAME_MACRO_THINK_MS, monsters, 10, { ready, active, busy: true } ) ).order,
		{ kind: "skill", skillId: 8, gid: 10 }
	);
});

test("after a skill the Auto Attack is pressed again as soon as its turn comes", () => {
	const { macro, monsters, now } = fighting( { sequence: [ ATTACK, skill( 7 ) ] } );
	assert.equal( macro.think( view( now, monsters, 10, { ready: [ 7 ] } ) ).order?.kind, "attack" );
	assert.equal(
		macro.think( view( now + INGAME_MACRO_THINK_MS, monsters, 10, { ready: [ 7 ] } ) ).order?.kind,
		"skill"
	);
	// The skill ended the server's swinging: no waiting for the repeat pause.
	assert.deepEqual(
		macro.think( view( now + 2 * INGAME_MACRO_THINK_MS, monsters, 10 ) ).order,
		{ kind: "attack", gid: 10 }
	);
});

test("the imbue is pressed before an attack whenever it is not active, and is no step of the sequence", () => {
	const { macro, monsters, now } = fighting( { imbue: 30 } );
	const gap = INGAME_MACRO_PRESS_GAP_MS;
	assert.deepEqual( macro.think( view( now, monsters, 10, { ready: [ 30 ] } ) ).order, {
		kind: "skill",
		skillId: 30
	} );
	// Active now: the attack follows, and the imbue is not pressed again.
	assert.deepEqual( macro.think( view( now + gap, monsters, 10, { ready: [ 30 ], active: [ 30 ] } ) ).order, {
		kind: "attack",
		gid: 10
	} );
	// It ran out: it comes again before the next step.
	assert.deepEqual(
		macro.think( view( now + 2 * gap, monsters, 10, { ready: [ 30 ] } ) ).order,
		{ kind: "skill", skillId: 30 }
	);
});

test("an imbue that is cooling down does not hold up the attack", () => {
	const { macro, monsters, now } = fighting( { imbue: 30 } );
	assert.deepEqual( macro.think( view( now, monsters, 10 ) ).order, { kind: "attack", gid: 10 } );
});

test("a buff is pressed whenever its effect is gone, before everything else and also without a monster", () => {
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { upkeep: [ 20, 21 ] } ) );
	const gap = INGAME_MACRO_PRESS_GAP_MS;
	// No monster anywhere: the first missing buff first, without a target of its own.
	assert.deepEqual( macro.think( view( 1000, [], 0, { ready: [ 20, 21 ] } ) ).order, { kind: "skill", skillId: 20 } );
	assert.deepEqual(
		macro.think( view( 1000 + gap, [], 0, { ready: [ 21 ], active: [ 20 ] } ) ).order,
		{ kind: "skill", skillId: 21 }
	);
	// Both held: the hunt goes on.
	assert.deepEqual(
		macro.think( view( 1000 + 2 * gap, [ entity( 10, 540, 500 ) ], 0, { active: [ 20, 21 ] } ) ).order,
		{ kind: "select", gid: 10 }
	);
});

test("a buff that is cooling down does not hold up the fight", () => {
	const { macro, monsters, now } = fighting( { upkeep: [ 20 ] } );
	assert.deepEqual( macro.think( view( now, monsters, 10 ) ).order, { kind: "attack", gid: 10 } );
});

test("when its monster dies or leaves, the macro takes the next one", () => {
	const { macro, now } = fighting();
	const second = entity( 11, 600, 500 );
	assert.deepEqual(
		macro.think( view( now, [ entity( 10, 540, 500, DEAD ), second ], 10 ) ).order,
		{ kind: "select", gid: 11 }
	);
	assert.equal( macro.running(), true );
});

test("with nothing to fight the macro walks its player back to its point, and not again at once", () => {
	const macro = createIngameMacro(), away = entity( 1, 700, 500 );
	macro.start( POSE, 1000, settings() );
	assert.deepEqual( macro.think( view( 1000, [], 0, { local: away } ) ).order, { kind: "move", destination: POSE } );
	assert.equal( macro.think( view( 1000 + INGAME_MACRO_THINK_MS, [], 0, { local: away } ) ).order, null );
	assert.equal(
		macro.think( view( 1000 + INGAME_MACRO_RETURN_REPEAT_MS, [], 0, { local: away } ) ).order?.kind,
		"move"
	);
});

test("at its point, walking or inside an action the macro orders no walk", () => {
	for (
		const more of [ {}, { local: entity( 1, 700, 500 ), moving: true }, {
			local: entity( 1, 700, 500 ),
			busy: true
		} ]
	) {
		const macro = createIngameMacro();
		macro.start( POSE, 1000, settings() );
		assert.equal( macro.think( view( 1000, [], 0, more ) ).order, null );
	}
});

test("the lure mode presses its steps at a monster, walks back, and takes one it has not lured", () => {
	const first = entity( 10, 540, 500 ), second = entity( 11, 600, 500 ), monsters = [ first, second ];
	const macro = createIngameMacro(), think = INGAME_MACRO_THINK_MS;
	macro.start( POSE, 1000, settings( { mode: "lure", lureSteps: 1 } ) );
	assert.deepEqual( macro.think( view( 1000, monsters ) ).order, { kind: "select", gid: 10 } );
	assert.deepEqual( macro.think( view( 1000 + think, monsters, 10 ) ).order, { kind: "attack", gid: 10 } );
	// One step was enough: back to the point, from where the player now stands.
	const away = entity( 1, 540, 500 );
	assert.deepEqual(
		macro.think( view( 1000 + 2 * think, monsters, 10, { local: away } ) ).order,
		{ kind: "move", destination: POSE }
	);
	// Still on his way: nothing.
	assert.equal( macro.think( view( 1000 + 3 * think, monsters, 10, { local: away, moving: true } ) ).order, null );
	// Arrived: the monster already lured is passed over.
	assert.deepEqual( macro.think( view( 1000 + 4 * think, monsters, 10 ) ).order, { kind: "select", gid: 11 } );
});

test("the lure mode presses as many steps as the player set", () => {
	const { macro, monsters, now } = fighting( { mode: "lure", lureSteps: 2, sequence: [ skill( 7 ), skill( 8 ) ] } );
	const ready = [ 7, 8 ], gap = INGAME_MACRO_PRESS_GAP_MS;
	assert.equal( macro.think( view( now, monsters, 10, { ready } ) ).order?.kind, "skill" );
	assert.equal( macro.think( view( now + gap, monsters, 10, { ready } ) ).order?.kind, "skill" );
	// Two were pressed: no third. The player stands at his point, so there is no walk either.
	assert.equal( macro.think( view( now + 2 * gap, monsters, 10, { ready } ) ).order, null );
});

test("with every monster lured the lure mode waits at its point, and a lured monster that died is forgotten", () => {
	const { macro, monsters, now } = fighting( { mode: "lure", lureSteps: 1 } );
	const think = INGAME_MACRO_THINK_MS;
	macro.think( view( now, monsters, 10 ) );
	macro.think( view( now + think, monsters, 10 ) );
	assert.equal( macro.think( view( now + 2 * think, monsters, 10 ) ).order, null );
	// It died and another came with the same look: that one is taken.
	assert.deepEqual(
		macro.think( view( now + 3 * think, [ entity( 10, 540, 500, DEAD ), entity( 12, 560, 500 ) ], 10 ) ).order,
		{ kind: "select", gid: 12 }
	);
});

test("the buff mode selects and attacks nothing, keeps the buffs active and stays at its point", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 540, 500 ) ];
	macro.start( POSE, 1000, settings( { mode: "buff", upkeep: [ 20 ], imbue: 30 } ) );
	assert.deepEqual( macro.think( view( 1000, monsters, 0, { ready: [ 20, 30 ] } ) ).order, {
		kind: "skill",
		skillId: 20
	} );
	const later = 1000 + INGAME_MACRO_PRESS_GAP_MS;
	assert.equal( macro.think( view( later, monsters, 0, { ready: [ 30 ], active: [ 20 ] } ) ).order, null );
	assert.deepEqual(
		macro.think(
			view( later + INGAME_MACRO_THINK_MS, monsters, 0, { active: [ 20 ], local: entity( 1, 700, 500 ) } )
		).order,
		{ kind: "move", destination: POSE }
	);
});

test("new settings reach a running macro", () => {
	const { macro, monsters, now } = fighting( { sequence: [ skill( 7 ) ] } );
	macro.retune( settings( { mode: "buff" } ) );
	assert.equal( macro.think( view( now, monsters, 10, { ready: [ 7 ] } ) ).order, null );
	assert.equal( macro.running(), true );
});

test("on death the macro ends, sends its player to town and ends, or waits and goes on", () => {
	const dead = { local: entity( 1, 500, 500, DEAD ) }, monsters = [ entity( 10, 540, 500 ) ];
	const stopping = createIngameMacro();
	stopping.start( POSE, 1000, settings( { death: "stop" } ) );
	assert.deepEqual( stopping.think( view( 1000, monsters, 0, dead ) ), { order: null, stopped: true } );
	assert.equal( stopping.running(), false );

	const town = createIngameMacro();
	town.start( POSE, 1000, settings( { death: "town" } ) );
	assert.deepEqual( town.think( view( 1000, monsters, 0, dead ) ), {
		order: { kind: "rebirth", choice: 1 },
		stopped: true
	} );
	assert.equal( town.running(), false );

	const waiting = createIngameMacro();
	waiting.start( POSE, 1000, settings( { death: "wait" } ) );
	assert.deepEqual( waiting.think( view( 1000, monsters, 0, dead ) ), { order: null, stopped: false } );
	assert.equal( waiting.running(), true );
	// Revived: it takes a monster again.
	assert.deepEqual(
		waiting.think( view( 1000 + INGAME_MACRO_THINK_MS, monsters ) ).order,
		{ kind: "select", gid: 10 }
	);
});

test("stop ends a running macro and says whether one ran", () => {
	const macro = createIngameMacro();
	assert.equal( macro.stop(), false );
	macro.start( POSE, 1000, settings() );
	assert.equal( macro.stop(), true );
	assert.equal( macro.running(), false );
});

test("a click of the player's own makes the macro look away, then it attacks again at once", () => {
	const { macro, monsters, now } = fighting();
	assert.equal( macro.think( view( now, monsters, 10 ) ).order?.kind, "attack" );
	assert.equal( macro.pause( now + 100 ), true );
	const back = now + 100 + INGAME_MACRO_HAND_PAUSE_MS;
	assert.equal( macro.due( back - 1 ), false );
	assert.equal( macro.think( view( back - 1, monsters, 10 ) ).order, null );
	assert.equal( macro.running(), true );
	// His walk ended the server's swinging: the Auto Attack is not held back by its repeat time.
	assert.deepEqual( macro.think( view( back, monsters, 10 ) ).order, { kind: "attack", gid: 10 } );
	assert.equal( createIngameMacro().pause( 0 ), false );
});

test("a pause is not counted as a monster that cannot be reached", () => {
	const { macro, monsters, now } = fighting();
	const frozen = { hpOf: () => 100 };
	assert.equal( macro.think( view( now, monsters, 10, frozen ) ).order?.kind, "attack" );
	const late = now + INGAME_MACRO_STUCK_MS - 500;
	macro.pause( late );
	const look = macro.think( view( late + INGAME_MACRO_HAND_PAUSE_MS, monsters, 10, frozen ) );
	assert.equal( look.ignored, undefined );
	assert.deepEqual( look.order, { kind: "attack", gid: 10 } );
});

test("the radius moves along the window's stops", () => {
	assert.deepEqual( [ ...INGAME_MACRO_RADII ], [ 5, 10, 25, 50, 75, 100, 150, 200 ] );
	assert.equal( ingameMacroRadius( 27 ), 25 );
	assert.equal( ingameMacroRadius( 1000 ), 200 );
	assert.equal( ingameMacroRadius( -3 ), 5 );
	assert.equal( ingameMacroRadius( "wide" ), INGAME_MACRO_RADIUS_DEFAULT );
	assert.equal( ingameMacroRadiusStep( 25, 1 ), 50 );
	assert.equal( ingameMacroRadiusStep( 25, -1 ), 10 );
	assert.equal( ingameMacroRadiusStep( 200, 1 ), 200 );
	assert.equal( ingameMacroRadiusStep( 5, -1 ), 5 );
});

test("settings from an untrusted value are brought inside their bounds", () => {
	assert.deepEqual( ingameMacroSettings( null ), defaultIngameMacroSettings() );
	assert.deepEqual( ingameMacroSettings( "x" ), defaultIngameMacroSettings() );
	// A step twice and a malformed step are dropped.
	const mixed = [
		ATTACK,
		ATTACK,
		skill( 7 ),
		skill( 7 ),
		{ kind: "skill", id: -1 },
		{ kind: "dance" },
		3,
		skill( 8 )
	];
	assert.deepEqual( ingameMacroSettings( { sequence: mixed } ).sequence, [ ATTACK, skill( 7 ), skill( 8 ) ] );
	// Entries past the last place are dropped.
	const long = Array.from( { length: 20 }, ( _, index ) => skill( index + 1 ) );
	assert.equal( ingameMacroSettings( { sequence: long } ).sequence.length, INGAME_MACRO_SEQUENCE_SLOTS );
	assert.equal(
		ingameMacroSettings( { upkeep: Array.from( { length: 20 }, ( _, index ) => index + 1 ) } ).upkeep.length,
		INGAME_MACRO_UPKEEP_SLOTS
	);
	// An empty sequence is a choice, not a mistake.
	assert.deepEqual( ingameMacroSettings( { sequence: [] } ).sequence, [] );
	assert.deepEqual( ingameMacroSettings( { upkeep: [ 4, 4, -1, "x", 5 ] } ).upkeep, [ 4, 5 ] );
	// Unknown words fall back, numbers are clamped.
	const odd = ingameMacroSettings( {
		mode: "dance",
		death: "fly",
		lureSteps: 99,
		imbue: -4,
		point: { regionId: 0 }
	} );
	assert.deepEqual(
		[ odd.mode, odd.death, odd.lureSteps, odd.imbue, odd.point ],
		[ "hunt", "stop", INGAME_MACRO_LURE_MAX, 0, null ]
	);
	assert.equal( ingameMacroSettings( { lureSteps: -2 } ).lureSteps, INGAME_MACRO_LURE_MIN );
	// A well formed value is kept as it is.
	const good = settings( {
		point: ANCHOR,
		radius: 150,
		mode: "lure",
		lureSteps: 3,
		death: "wait",
		imbue: 30,
		sequence: [ skill( 7 ), ATTACK ],
		upkeep: [ 20 ],
		party: { revive: 60, everyone: [ 40 ], members: [ { name: "Twanski", skills: [ 41, 42 ] } ] }
	} );
	assert.deepEqual( ingameMacroSettings( JSON.parse( JSON.stringify( good ) ) ), good );
	// Settings kept by the first window (a radius and a sequence only) read with the rest at its default.
	assert.deepEqual(
		ingameMacroSettings( { radius: 25, sequence: [ ATTACK ] } ),
		defaultIngameMacroSettings()
	);
});

test("the window offers each learned skill once, on the list it fits", () => {
	const row = ( id, more ) => ({ id, name: "Skill " + id, targetRequired: true, cooldownMs: 0, ...more });
	const index = /** @type {any} */ (new Map( [
		[ 1, row( 1 ) ],
		// A buff and an imbue: pressed without a target.
		[ 2, row( 2, { targetRequired: false, cooldownMs: 5000 } ) ],
		[ 6, row( 6, { targetRequired: false, actionMs: 800 } ) ],
		// A passive: neither an action time nor a cooldown.
		[ 7, row( 7, { targetRequired: false } ) ],
		[ 3, row( 3, { groundTarget: true } ) ],
		[ 4, row( 4, { basicAttack: true } ) ],
		[ 5, row( 5 ) ]
	] ));
	const learned = [ 5, 1, 2, 3, 4, 1, 6, 7, 99 ];
	assert.deepEqual( ingameMacroOffered( learned, index, ingameMacroAttackSkill ).map( skill => skill.id ), [ 5, 1 ] );
	assert.deepEqual( ingameMacroOffered( learned, index, ingameMacroUpkeepSkill ).map( skill => skill.id ), [ 2, 6 ] );
	assert.deepEqual( ingameMacroOffered( [ 1 ], undefined, ingameMacroAttackSkill ), [] );
});

test("a buff counts as held under its own id or another rank of its group", () => {
	const buff = { id: 30, group: 3 };
	assert.equal( ingameMacroEffectOn( buff, [ { id: 30, group: 3 } ] ), true );
	assert.equal( ingameMacroEffectOn( buff, [ { id: 31, group: 3 } ] ), true );
	assert.equal( ingameMacroEffectOn( buff, [ { id: 40, group: 4 } ] ), false );
	assert.equal( ingameMacroEffectOn( { id: 30, group: 0 }, [ { id: 99, group: 0 } ] ), false );
	assert.equal( ingameMacroEffectOn( buff, [] ), false );
});

test("the radius ring on the minimap is a circle of dots around the point, in the minimap's scale", () => {
	// One region is 192 m and zoom pixels wide: 96 m are half the zoom.
	assert.equal( ingameMacroRingPixels( 96, 200 ), 100 );
	const dots = ingameMacroRing( [ 10, -5 ], 20, 47 );
	assert.ok( dots.length >= INGAME_MACRO_RING_DOTS_MIN && dots.length <= INGAME_MACRO_RING_DOTS_MAX );
	for ( const [x, y] of dots ) assert.ok( Math.abs( Math.hypot( x - 10, y + 5 ) - 20 ) < 1e-9 );
});

test("a ring larger than the minimap shows only the arc that crosses it, and none without a radius", () => {
	const reach = 47;
	// The point is the minimap's middle and the ring far wider than the minimap: nothing of it is inside.
	assert.deepEqual( ingameMacroRing( [ 0, 0 ], 200, reach ), [] );
	// The point lies far to the right: only dots inside the minimap's reach come back.
	const arc = ingameMacroRing( [ 220, 0 ], 200, reach );
	assert.ok( arc.length > 0 );
	for ( const [x, y] of arc ) assert.ok( Math.hypot( x, y ) <= reach );
	assert.deepEqual( ingameMacroRing( [ 0, 0 ], 0, reach ), [] );
});

/** A monster with a grade, a base maximum and, when party is set, the party flag. */
function graded( gid, x, rarity, maxHp, party = false ) {
	return { ...entity( gid, x, 500 ), rarity, maxHp, ...(party ? { rarityAuxIcon: 1 } : {}) };
}

test("the priority takes the nearest monster, or the one with the most or the least maximum hit points", () => {
	const local = entity( 1, 500, 500 );
	// A normal monster near, a champion (twice its base) in the middle, a giant (twenty times) far.
	const normal = graded( 10, 520, 0, 1000 ),
		champion = graded( 11, 560, 1, 1000 ),
		giant = graded( 12, 600, 4, 1000 );
	const all = [ champion, giant, normal ];
	assert.equal( ingameMacroTarget( all, ANCHOR, local, RADIUS, undefined, "closest" ), normal );
	assert.equal( ingameMacroTarget( all, ANCHOR, local, RADIUS, undefined, "highest" ), giant );
	assert.equal( ingameMacroTarget( all, ANCHOR, local, RADIUS, undefined, "lowest" ), normal );
	// The maximum counts, never what a monster has left: a party monster is ten times its grade.
	const party = graded( 13, 590, 0, 1000, true );
	assert.equal( ingameMacroTarget( [ champion, party ], ANCHOR, local, RADIUS, undefined, "highest" ), party );
	// Among equals the nearest.
	const twin = graded( 14, 530, 0, 1000 );
	assert.equal( ingameMacroTarget( [ twin, normal ], ANCHOR, local, RADIUS, undefined, "highest" ), normal );
	// A monster outside the radius never counts, whatever its hit points.
	const outside = graded( 15, 500 + RADIUS + 50, 4, 9000 );
	assert.equal( ingameMacroTarget( [ normal, outside ], ANCHOR, local, RADIUS, undefined, "highest" ), normal );
});

test("a running macro takes its monsters by the priority the player set", () => {
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { priority: "highest" } ) );
	const monsters = [ graded( 10, 520, 0, 1000 ), graded( 12, 600, 4, 1000 ) ];
	assert.deepEqual( macro.think( view( 1000, monsters ) ).order, { kind: "select", gid: 12 } );
});

test("the berserk rule names monsters by their grade, or party monsters", () => {
	const normal = { rarity: 0 }, champion = { rarity: 1 }, giant = { rarity: 4 }, elite = { rarity: 6 };
	const unique = { rarity: 3 }, party = { rarity: 0, rarityAuxIcon: 1 };
	assert.deepEqual( [ normal, champion, giant, elite, unique ].map( m => ingameMacroStrength( m.rarity ) ), [
		0,
		1,
		2,
		3,
		4
	] );
	const named = rule => [ normal, champion, giant, elite, unique, party ].map( m => ingameMacroBerserks( rule, m ) );
	assert.deepEqual( named( "never" ), [ false, false, false, false, false, false ] );
	assert.deepEqual( named( "all" ), [ true, true, true, true, true, true ] );
	assert.deepEqual( named( "champion" ), [ false, true, true, true, true, false ] );
	assert.deepEqual( named( "giant" ), [ false, false, true, true, true, false ] );
	assert.deepEqual( named( "elite" ), [ false, false, false, true, true, false ] );
	assert.deepEqual( named( "unique" ), [ false, false, false, false, true, false ] );
	assert.deepEqual( named( "party" ), [ false, false, false, false, false, true ] );
});

test("a full berserk gauge is used on a monster the rule names, once, and never on another", () => {
	const giant = graded( 10, 540, 4, 1000 ), think = INGAME_MACRO_THINK_MS;
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { berserk: "giant" } ) );
	macro.think( view( 1000, [ giant ] ) );
	// The gauge is not full: the fight goes on without it.
	assert.deepEqual( macro.think( view( 1000 + think, [ giant ], 10 ) ).order, { kind: "attack", gid: 10 } );
	// Full: the berserk comes first, and is not asked for again at once.
	assert.deepEqual( macro.think( view( 1000 + 2 * think, [ giant ], 10, { berserkReady: true } ) ).order, {
		kind: "berserk"
	} );
	assert.equal( macro.think( view( 1000 + 3 * think, [ giant ], 10, { berserkReady: true } ) ).order, null );
	assert.deepEqual(
		macro.think( view( 1000 + 2 * think + INGAME_MACRO_BERSERK_REPEAT_MS, [ giant ], 10, { berserkReady: true } ) )
			.order,
		{ kind: "berserk" }
	);

	const weak = graded( 11, 540, 0, 1000 ), other = createIngameMacro();
	other.start( POSE, 1000, settings( { berserk: "giant" } ) );
	other.think( view( 1000, [ weak ] ) );
	assert.deepEqual(
		other.think( view( 1000 + think, [ weak ], 11, { berserkReady: true } ) ).order,
		{ kind: "attack", gid: 11 }
	);
});

test("the buff mode never uses the berserk", () => {
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { mode: "buff", berserk: "all" } ) );
	assert.equal( macro.think( view( 1000, [ graded( 10, 540, 4, 1000 ) ], 10, { berserkReady: true } ) ).order, null );
});

test("an unknown priority or berserk word falls back, and a known one is kept", () => {
	const odd = ingameMacroSettings( { priority: "tallest", berserk: "always" } );
	assert.deepEqual( [ odd.priority, odd.berserk ], [ "closest", "never" ] );
	const good = ingameMacroSettings( { priority: "lowest", berserk: "party" } );
	assert.deepEqual( [ good.priority, good.berserk ], [ "lowest", "party" ] );
});

test("with a resurrection scroll chosen the dead player is revived from his bag after a pause, and the macro goes on", () => {
	const dead = { local: entity( 1, 500, 500, DEAD ) }, monsters = [ entity( 10, 540, 500 ) ];
	const spent = { bag: { ...BAG, reviveScrolls: BAG.reviveScrolls - 1 } };
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { death: "scroll" } ) );
	// He lies for a moment first.
	assert.deepEqual( macro.think( view( 1000, monsters, 0, dead ) ), { order: null, stopped: false } );
	assert.equal(
		macro.think( view( 1000 + INGAME_MACRO_REVIVE_DELAY_MS - INGAME_MACRO_THINK_MS, monsters, 0, dead ) ).order,
		null
	);
	const used = 1000 + INGAME_MACRO_REVIVE_DELAY_MS;
	assert.deepEqual( macro.think( view( used, monsters, 0, dead ) ), {
		order: { kind: "item-use", slot: BAG.reviveSlot },
		stopped: false
	} );
	// The answer is waited for: the scroll is not used on every look.
	assert.equal( macro.think( view( used + INGAME_MACRO_THINK_MS, monsters, 0, dead ) ).order, null );
	// Still dead after the wait (the use was lost): once more.
	const again = used + INGAME_MACRO_REVIVE_REPEAT_MS;
	assert.deepEqual( macro.think( view( again, monsters, 0, dead ) ).order, {
		kind: "item-use",
		slot: BAG.reviveSlot
	} );
	// Revived, a scroll gone from the bag: the look says so, once, and the next takes a monster.
	assert.deepEqual( macro.think( view( again + INGAME_MACRO_THINK_MS, monsters, 0, spent ) ), {
		order: null,
		stopped: false,
		revived: true
	} );
	assert.deepEqual( macro.think( view( again + 2 * INGAME_MACRO_THINK_MS, monsters, 0, spent ) ), {
		order: { kind: "select", gid: 10 },
		stopped: false
	} );
	assert.equal( macro.running(), true );

	// Revived by another before the scroll was spent: nothing is said.
	const helped = createIngameMacro();
	helped.start( POSE, 1000, settings( { death: "scroll" } ) );
	helped.think( view( 1000, monsters, 0, dead ) );
	helped.think( view( used, monsters, 0, dead ) );
	assert.deepEqual( helped.think( view( used + INGAME_MACRO_THINK_MS, monsters ) ).order, {
		kind: "select",
		gid: 10
	} );

	// With no scroll in the bag he waits, as the wait choice does.
	const bare = createIngameMacro();
	bare.start( POSE, 1000, settings( { death: "scroll" } ) );
	assert.deepEqual(
		bare.think( view( used, monsters, 0, { ...dead, bag: { ...BAG, reviveSlot: 0, reviveScrolls: 0 } } ) ),
		{ order: null, stopped: false }
	);
	assert.equal( bare.running(), true );
});

test("a dead player who waits accepts another player's resurrection; one who chose the end does not", () => {
	const dead = { local: entity( 1, 500, 500, DEAD ), raised: true };
	for ( const death of [ "wait", "scroll" ] ) {
		const macro = createIngameMacro();
		macro.start( POSE, 1000, settings( { death } ) );
		assert.deepEqual( macro.think( view( 1000, [], 0, dead ) ), {
			order: { kind: "resurrection-consent", accept: true },
			stopped: false
		}, death );
		assert.equal( macro.running(), true );
	}
	const stopping = createIngameMacro();
	stopping.start( POSE, 1000, settings( { death: "stop" } ) );
	assert.deepEqual( stopping.think( view( 1000, [], 0, dead ) ), { order: null, stopped: true } );
});

test("the bag is read by item family: potions are counted, the scroll and the hammer found", () => {
	// A consumable's type word: 0x6c, its family from bit 7 and its kind from bit 11.
	const word = ( family, kind ) => 0x6c | family << 7 | kind << 11;
	const rows = [
		{ slot: 13, typeFlags: word( 1, 1 ), quantity: 30 },
		{ slot: 14, typeFlags: word( 1, 1 ), quantity: 12 },
		{ slot: 15, typeFlags: word( 1, 2 ), quantity: 7 },
		{ slot: 16, typeFlags: word( 3, 1 ), quantity: 3 },
		{ slot: 17, typeFlags: word( 3, 1 ), quantity: 1 },
		{ slot: 18, typeFlags: word( 13, 7 ), quantity: 2 },
		{ slot: 21, typeFlags: word( 13, 6 ), quantity: 4 },
		{ slot: 22, typeFlags: word( 13, 6 ), quantity: 1 },
		// A vigor potion and an equipment row are neither.
		{ slot: 19, typeFlags: word( 1, 3 ), quantity: 9 },
		{ slot: 20, typeFlags: 0x4, quantity: 1 },
		// A worn slot is never the bag.
		{ slot: 6, typeFlags: word( 1, 1 ), quantity: 99 }
	];
	assert.deepEqual( ingameMacroBag( rows ), {
		hpPotions: 42,
		mpPotions: 7,
		returnSlot: 16,
		reviveSlot: 21,
		reviveScrolls: 5,
		hammerSlot: 18
	} );
	assert.deepEqual( ingameMacroBag( [] ), {
		hpPotions: 0,
		mpPotions: 0,
		returnSlot: 0,
		reviveSlot: 0,
		reviveScrolls: 0,
		hammerSlot: 0
	} );
});

test("with its potions used up the macro uses a return scroll and ends, but only when the player set that", () => {
	const empty = { ...BAG, hpPotions: 0 }, think = INGAME_MACRO_THINK_MS;
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { returnPotions: true } ) );
	macro.think( view( 1000, [] ) );
	assert.deepEqual( macro.think( view( 1000 + think, [], 0, { bag: empty } ) ), {
		order: { kind: "item-use", slot: 20 },
		stopped: true
	} );
	assert.equal( macro.running(), false );

	const off = createIngameMacro();
	off.start( POSE, 1000, settings() );
	off.think( view( 1000, [] ) );
	assert.deepEqual( off.think( view( 1000 + think, [], 0, { bag: empty } ) ), { order: null, stopped: false } );
});

test("a kind of potion the player never carried is no reason to return, and without a scroll the macro just ends", () => {
	const think = INGAME_MACRO_THINK_MS, noMp = { ...BAG, mpPotions: 0 };
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { returnPotions: true } ) );
	// He starts without MP potions: that is how he plays.
	macro.think( view( 1000, [], 0, { bag: noMp } ) );
	assert.equal( macro.think( view( 1000 + think, [], 0, { bag: noMp } ) ).stopped, false );
	// The HP potions run out and there is no scroll: the macro ends where he stands.
	assert.deepEqual(
		macro.think( view( 1000 + 2 * think, [], 0, { bag: { ...noMp, hpPotions: 0, returnSlot: 0 } } ) ),
		{ order: null, stopped: true }
	);
});

test("after the set minutes without experience or skill points the macro returns to town", () => {
	const macro = createIngameMacro(), minute = 60000;
	macro.start( POSE, 1000, settings( { returnIdle: 2 } ) );
	macro.think( view( 1000, [] ) );
	// A gain before the time is up starts the clock again.
	assert.equal( macro.think( view( 1000 + minute, [], 0, { progress: "10|0" } ) ).stopped, false );
	assert.equal( macro.think( view( 1000 + 2 * minute + 1000, [], 0, { progress: "10|0" } ) ).stopped, false );
	assert.deepEqual( macro.think( view( 1000 + 3 * minute, [], 0, { progress: "10|0" } ) ), {
		order: { kind: "item-use", slot: 20 },
		stopped: true
	} );

	const never = createIngameMacro();
	never.start( POSE, 1000, settings() );
	never.think( view( 1000, [] ) );
	assert.equal( never.think( view( 1000 + 60 * minute, [] ) ).stopped, false );
});

test("worn gear is repaired with the hammer, not again at once, and never without one", () => {
	const { macro, monsters, now } = fighting( { repair: true } );
	assert.deepEqual( macro.think( view( now, monsters, 10, { worn: true } ) ).order, { kind: "item-use", slot: 21 } );
	// Still worn a moment later: the fight goes on instead of a second hammer.
	assert.deepEqual(
		macro.think( view( now + INGAME_MACRO_THINK_MS, monsters, 10, { worn: true } ) ).order,
		{ kind: "attack", gid: 10 }
	);
	assert.deepEqual(
		macro.think( view( now + INGAME_MACRO_REPAIR_REPEAT_MS, monsters, 10, { worn: true } ) ).order,
		{ kind: "item-use", slot: 21 }
	);

	const bare = fighting( { repair: true } );
	assert.deepEqual(
		bare.macro.think( view( bare.now, bare.monsters, 10, { worn: true, bag: { ...BAG, hammerSlot: 0 } } ) ).order,
		{ kind: "attack", gid: 10 }
	);
	const off = fighting();
	assert.deepEqual(
		off.macro.think( view( off.now, off.monsters, 10, { worn: true } ) ).order,
		{ kind: "attack", gid: 10 }
	);
});

test("between two monsters the macro picks up the drops, a few times at most each", () => {
	const macro = createIngameMacro(), monsters = [ entity( 10, 540, 500 ) ];
	const wait = INGAME_MACRO_PICKUP_REPEAT_MS;
	macro.start( POSE, 1000, settings( { pickup: true } ) );
	// A drop lies there: it comes before the next monster.
	assert.deepEqual( macro.think( view( 1000, monsters, 0, { drop: 77 } ) ).order, { kind: "pickup", gid: 77 } );
	// On his way to it, and right after asking: nothing.
	assert.equal(
		macro.think( view( 1000 + INGAME_MACRO_THINK_MS, monsters, 0, { drop: 77, moving: true } ) ).order,
		null
	);
	// It still lies there (a full bag): asked for again, then left alone and the hunt goes on.
	let now = 1000;
	for ( let tries = 1; tries < INGAME_MACRO_PICKUP_TRIES; tries++ ) {
		now += wait;
		assert.deepEqual( macro.think( view( now, monsters, 0, { drop: 77 } ) ).order, { kind: "pickup", gid: 77 } );
	}
	assert.deepEqual( macro.think( view( now + wait, monsters, 0, { drop: 77 } ) ).order, { kind: "select", gid: 10 } );
});

test("a monster being fought is not left for a drop, and without the setting no drop is picked up", () => {
	const { macro, monsters, now } = fighting( { pickup: true } );
	assert.deepEqual( macro.think( view( now, monsters, 10, { drop: 77 } ) ).order, { kind: "attack", gid: 10 } );
	const off = createIngameMacro();
	off.start( POSE, 1000, settings() );
	assert.deepEqual( off.think( view( 1000, monsters, 0, { drop: 77 } ) ).order, { kind: "select", gid: 10 } );
});

test("the care settings read from an untrusted value", () => {
	const odd = ingameMacroSettings( { pickup: "yes", repair: 1, returnPotions: "on", returnIdle: 3 } );
	assert.deepEqual( [ odd.pickup, odd.repair, odd.returnPotions, odd.returnIdle ], [ false, false, false, 0 ] );
	const good = ingameMacroSettings( { pickup: true, repair: true, returnPotions: true, returnIdle: 5 } );
	assert.deepEqual( [ good.pickup, good.repair, good.returnPotions, good.returnIdle ], [ true, true, true, 5 ] );
});

test("a skill in the lists follows the player to the rank he learned next", () => {
	// Skill 7 (group 70, rank 1) was replaced by 9 (rank 2); 8 is still held;
	// 20's skill is not learned at any rank, 30 has no group.
	const index = new Map( [
		[ 7, { group: 70 } ],
		[ 9, { group: 70 } ],
		[ 8, { group: 80 } ],
		[ 20, { group: 200 } ],
		[ 30, { group: 0 } ]
	] );
	const before = settings( {
		imbue: 7,
		sequence: [ ATTACK, skill( 7 ), skill( 8 ) ],
		upkeep: [ 20, 30, 7 ],
		party: { revive: 7, everyone: [ 7 ], members: [ { name: "Friend", skills: [ 8, 7 ] } ] }
	} );
	const after = ingameMacroFollowRanks( before, [ 8, 9 ], index );
	assert.equal( after.imbue, 9 );
	assert.deepEqual( after.sequence, [ ATTACK, skill( 9 ), skill( 8 ) ] );
	assert.deepEqual( after.upkeep, [ 20, 30, 9 ] );
	assert.deepEqual( after.party, {
		revive: 9,
		everyone: [ 9 ],
		members: [ { name: "Friend", skills: [ 8, 9 ] } ]
	} );
	// Nothing to follow: the same settings come back, so nothing is saved or sent.
	assert.equal( ingameMacroFollowRanks( after, [ 8, 9 ], index ), after );
});
