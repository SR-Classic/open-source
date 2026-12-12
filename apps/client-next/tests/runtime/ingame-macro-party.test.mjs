/*
===========================================================================

ingame-macro-party.test.mjs - the Ingame Macro looks after the party

The macro's owner alone: which skills count as ones for another player,
how the party settings are checked, and how a running macro selects a
member, gives him the skill he lacks and raises a dead one. The window's
Party tab is in ingame-macro-hud.test.mjs.

===========================================================================
*/
import assert from "node:assert/strict";
import { test } from "node:test";
import "../helpers/native-source-loader.mjs";

const {
	createIngameMacro,
	INGAME_MACRO_THINK_MS,
	INGAME_MACRO_PRESS_GAP_MS,
	INGAME_MACRO_PARTY_REPEAT_MS,
	INGAME_MACRO_PARTY_REVIVE_REPEAT_MS
} = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/ingame-macro.ts"
);
const {
	defaultIngameMacroSettings,
	ingameMacroFriendSkill,
	ingameMacroParty,
	ingameMacroReviveSkill,
	INGAME_MACRO_RADIUS_DEFAULT,
	INGAME_MACRO_UNITS_PER_METRE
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

test("the party settings are checked: no empty member, no name twice, lists cut to their places", () => {
	assert.deepEqual( ingameMacroParty( null ), { revive: 0, everyone: [], members: [] } );
	const odd = ingameMacroParty( {
		revive: "yes",
		everyone: [ 40, 40, -1, "x", 41, 42, 43, 44, 45, 46, 47, 48 ],
		members: [
			{ name: "Twanski", skills: [ 41 ] },
			{ name: "Twanski", skills: [ 42 ] },
			{ name: "Empty", skills: [] },
			{ name: "", skills: [ 41 ] },
			{ name: 7, skills: [ 41 ] },
			{ name: "x".repeat( 99 ), skills: [ 41 ] },
			"nobody"
		]
	} );
	assert.deepEqual( odd, {
		revive: 0,
		everyone: [ 40, 41, 42, 43, 44, 45, 46, 47 ],
		members: [ { name: "Twanski", skills: [ 41 ] } ]
	} );
	const many = Array.from( { length: 12 }, ( _, index ) => ({ name: "Player" + index, skills: [ 41 ] }) );
	assert.equal( ingameMacroParty( { members: many } ).members.length, 7 );
});

test("a skill for another player is one aimed at one's own side; the resurrection is the one for the dead", () => {
	const row = ( targets, more ) => ({ id: 1, name: "Skill", targetRequired: true, cooldownMs: 0, targets, ...more });
	// Self 1, monster 4, ally 16, party 32, dead body 128.
	assert.equal( ingameMacroFriendSkill( /** @type {any} */ (row( 1 | 16 | 32 )) ), true );
	assert.equal( ingameMacroFriendSkill( /** @type {any} */ (row( 32 )) ), true );
	assert.equal( ingameMacroFriendSkill( /** @type {any} */ (row( 4 )) ), false );
	assert.equal( ingameMacroFriendSkill( /** @type {any} */ (row( 32 | 128 )) ), false );
	assert.equal( ingameMacroFriendSkill( /** @type {any} */ (row( 32, { targetRequired: false } )) ), false );
	assert.equal( ingameMacroFriendSkill( /** @type {any} */ (row( undefined )) ), false );
	assert.equal( ingameMacroReviveSkill( /** @type {any} */ (row( 32 | 128 )) ), true );
	assert.equal( ingameMacroReviveSkill( /** @type {any} */ (row( 128 )) ), false );
	assert.equal( ingameMacroReviveSkill( /** @type {any} */ (row( 16 | 32 )) ), false );
});

/** A party member in sight at a place. */
function member( gid, name, x, z, dead = false ) {
	return { gid, name, regionId: REGION, x, z, dead };
}

test("a party member inside the range is selected and given the skill he lacks, then the hunt goes on", () => {
	const friend = member( 50, "Twanski", 520, 500 ), monsters = [ entity( 10, 540, 500 ) ];
	const party = { revive: 0, everyone: [ 40 ], members: [ { name: "Twanski", skills: [ 41 ] } ] };
	const seen = { party: [ friend ], ready: [ 40, 41 ] };
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { party } ) );
	// The member comes before the monster: he is clicked first.
	assert.deepEqual( macro.think( view( 1000, monsters, 0, seen ) ).order, { kind: "select", gid: 50 } );
	// The selection is waited for.
	let now = 1000 + INGAME_MACRO_THINK_MS;
	assert.equal( macro.think( view( now, monsters, 0, seen ) ).order, null );
	// Selected: everyone's skill first.
	now += INGAME_MACRO_THINK_MS;
	assert.deepEqual( macro.think( view( now, monsters, 50, seen ) ).order, { kind: "skill", skillId: 40, gid: 50 } );
	// He holds it now; his own skill follows after the gap between two presses.
	const holds = { ...seen, memberEffectOn: ( gid, id ) => gid === 50 && id === 40 };
	now += INGAME_MACRO_THINK_MS;
	assert.equal( macro.think( view( now, monsters, 50, holds ) ).order, null );
	now += INGAME_MACRO_PRESS_GAP_MS;
	assert.deepEqual( macro.think( view( now, monsters, 50, holds ) ).order, { kind: "skill", skillId: 41, gid: 50 } );
	// He holds both: the monster is taken.
	now += INGAME_MACRO_THINK_MS;
	assert.deepEqual(
		macro.think( view( now, monsters, 50, { ...seen, memberEffectOn: () => true } ) ).order,
		{ kind: "select", gid: 10 }
	);
});

test("a skill that leaves no effect is not pressed at a member without end", () => {
	const friend = member( 50, "Twanski", 520, 500 );
	const seen = { party: [ friend ], ready: [ 40 ] };
	const macro = createIngameMacro();
	macro.start( POSE, 1000, settings( { mode: "buff", party: { revive: 0, everyone: [ 40 ], members: [] } } ) );
	assert.deepEqual( macro.think( view( 1000, [], 50, seen ) ).order, { kind: "skill", skillId: 40, gid: 50 } );
	// Its effect never shows: nothing more for a while, then once again.
	assert.equal( macro.think( view( 1000 + 2 * INGAME_MACRO_PRESS_GAP_MS, [], 50, seen ) ).order, null );
	assert.deepEqual(
		macro.think( view( 1000 + INGAME_MACRO_PARTY_REPEAT_MS, [], 50, seen ) ).order,
		{ kind: "skill", skillId: 40, gid: 50 }
	);
});

test("members outside the range, skills on cooldown and players without a row are left alone", () => {
	const far = member( 50, "Twanski", 500 + RADIUS + 50, 500 ), stranger = member( 51, "Other", 510, 500 );
	const macro = createIngameMacro();
	const party = { revive: 0, everyone: [], members: [ { name: "Twanski", skills: [ 41 ] } ] };
	macro.start( POSE, 1000, settings( { mode: "buff", party } ) );
	assert.equal( macro.think( view( 1000, [], 0, { party: [ far, stranger ], ready: [ 41 ] } ) ).order, null );
	// In range, but the skill is cooling down.
	const near = member( 50, "Twanski", 520, 500 );
	assert.equal(
		macro.think( view( 1000 + INGAME_MACRO_THINK_MS, [], 0, { party: [ near ], ready: [] } ) ).order,
		null
	);
});

test("a dead member is raised with the resurrection skill the player picked", () => {
	const fallen = member( 50, "Twanski", 520, 500, true );
	const seen = { party: [ fallen ], ready: [ 40, 60, 61 ] };
	const off = createIngameMacro();
	off.start( POSE, 1000, settings( { mode: "buff", party: { revive: 0, everyone: [ 40 ], members: [] } } ) );
	// None picked: the dead get nothing, a buff least of all.
	assert.equal( off.think( view( 1000, [], 0, seen ) ).order, null );

	// The picked one is pressed, not another he has.
	const on = createIngameMacro();
	on.start( POSE, 1000, settings( { mode: "buff", party: { revive: 61, everyone: [ 40 ], members: [] } } ) );
	assert.deepEqual( on.think( view( 1000, [], 0, seen ) ).order, { kind: "select", gid: 50 } );
	assert.deepEqual(
		on.think( view( 1000 + INGAME_MACRO_THINK_MS, [], 50, seen ) ).order,
		{ kind: "skill", skillId: 61, gid: 50 }
	);
	// He has not accepted: he is asked again only after the longer wait.
	const asked = 1000 + INGAME_MACRO_THINK_MS;
	assert.equal( on.think( view( asked + INGAME_MACRO_PARTY_REPEAT_MS, [], 50, seen ) ).order, null );
	assert.deepEqual(
		on.think( view( asked + INGAME_MACRO_PARTY_REVIVE_REPEAT_MS, [], 50, seen ) ).order,
		{ kind: "skill", skillId: 61, gid: 50 }
	);
	// A picked skill that cannot be pressed (cooling down, unlearned) presses nothing.
	const bare = createIngameMacro();
	bare.start( POSE, 1000, settings( { mode: "buff", party: { revive: 61, everyone: [], members: [] } } ) );
	assert.equal( bare.think( view( 1000, [], 0, { ...seen, ready: [ 60 ] } ) ).order, null );
});
