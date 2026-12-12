/*
===========================================================================

ingame-macro-weapons.test.mjs - the Ingame Macro's weapon change

Which of the player's two weapon sets a skill asks for, which quick slot
press leads to it, how often the set may change, what happens when a
piece does not arrive, how the macro's rotation uses it, and what the
Weapons tab of the window keeps. Off, or with no quick slot named, the
macro never touches the weapon.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	defaultIngameMacroWeapons,
	ingameMacroWeapons,
	ingameMacroWeaponSlotName,
	ingameMacroWeaponSlots,
	ingameMacroWeaponMissingText,
	INGAME_MACRO_WEAPON_FAILED_TEXT,
	INGAME_MACRO_WEAPON_FAIL_WAIT_MS,
	INGAME_MACRO_WEAPON_PRESS_RETRY_MS,
	INGAME_MACRO_WEAPON_STRICT_GAP_MS,
	INGAME_MACRO_WEAPON_SWITCH_GAP_MS
} = await import( "../../src/engine/foundation/gameplay/ingame-macro-weapons.ts" );
const { createIngameMacroWeapons } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/weapons.ts"
);
const { createIngameMacro, INGAME_MACRO_THINK_MS } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/ingame-macro.ts"
);
const {
	defaultIngameMacroSettings,
	ingameMacroSettings,
	ingameMacroChargesSpent,
	ingameMacroLinkedCurse,
	INGAME_MACRO_LINKED_CURSES,
	linkedCurseRefused
} = await import( "../../src/engine/foundation/gameplay/ingame-macro.ts" );
const { createIngameMacroHud } = await import( "../../src/engine/runtime/ui/hud/ingame-macro-hud.ts" );

// Item kinds as a skill row names them (the weapon's fourth type number).
const STAFF = 11, SWORD = 7;
const ANY = 0xff;
// The type words of a weapon of a kind and of a shield (item-activation.ts).
const weaponFlags = kind => 0x0c | 0x20 | (6 << 7) | (kind << 11);
const SHIELD_FLAGS = 0x0c | 0x20 | (4 << 7) | (1 << 11);
// F4 1, F4 3 and F4 4, the example sets.
const F4_1 = 31, F4_3 = 33, F4_4 = 34;
const SETS = { mode: "smooth", main: F4_1, mainShield: 0, second: F4_3, secondShield: F4_4 };
/**
 * What a skill row says about its weapon: the kind it takes.
 * @returns {any}
 */
function takes( kind ) {
	return { weaponKinds: [ kind, ANY ] };
}
const staffSkill = takes( STAFF ), swordSkill = takes( SWORD ), anySkill = takes( ANY );

/** A quick slot on an item of the bag (slot 13 and up) or a worn one. */
function bound( slot, itemSlot ) {
	return itemSlot < 13 ? { slot, kind: 0x47, payload: itemSlot } : { slot, kind: 0x46, payload: itemSlot - 13 };
}

/** An item row. */
function item( slot, typeFlags ) {
	return { slot, typeFlags, durability: 50 };
}

/**
 * What a question sees: the staff worn, the sword in bag slot 20 and the shield in 21,
 * unless a test moves them.
 * @returns {any}
 */
function armory( now, places = {} ) {
	const at = { staff: 6, sword: 20, shield: 21, ...places };
	return {
		now,
		quickSlots: [ bound( F4_1, at.staff ), bound( F4_3, at.sword ), bound( F4_4, at.shield ) ],
		inventory: [
			item( at.staff, weaponFlags( STAFF ) ),
			item( at.sword, weaponFlags( SWORD ) ),
			item( at.shield, SHIELD_FLAGS )
		],
		pending: false
	};
}

/**
 * The weapon change with the example sets, or others.
 * @param {any} [sets]
 */
function changing( sets = SETS ) {
	const weapons = createIngameMacroWeapons();
	weapons.set( ingameMacroWeapons( sets ) );
	return weapons;
}

test("the settings check keeps quick slots of the four bars and nothing else", () => {
	assert.deepEqual( ingameMacroWeapons( null ), defaultIngameMacroWeapons() );
	assert.deepEqual( ingameMacroWeapons( { mode: "fast", main: 31, mainShield: 41, second: -2, secondShield: 3.5 } ), {
		mode: "off",
		main: 31,
		mainShield: 0,
		second: 0,
		secondShield: 0
	} );
	assert.deepEqual( ingameMacroSettings( {} ).weapons, defaultIngameMacroWeapons() );
	assert.deepEqual( ingameMacroSettings( { weapons: SETS } ).weapons, SETS );
});

test("a quick slot is named by its bar and its key", () => {
	assert.equal( ingameMacroWeaponSlotName( 1 ), "F1 1" );
	assert.equal( ingameMacroWeaponSlotName( 10 ), "F1 0" );
	assert.equal( ingameMacroWeaponSlotName( F4_1 ), "F4 1" );
	assert.equal( ingameMacroWeaponSlotName( 40 ), "F4 0" );
	assert.equal( ingameMacroWeaponMissingText( F4_3, false ), "Ingame Macro: quick slot F4 3 holds no weapon." );
});

test("the window is offered the quick slots that hold a weapon, and those that hold a shield", () => {
	const seen = armory( 0 );
	assert.deepEqual( ingameMacroWeaponSlots( seen.quickSlots, seen.inventory, 6 ), [ F4_1, F4_3 ] );
	assert.deepEqual( ingameMacroWeaponSlots( seen.quickSlots, seen.inventory, 7 ), [ F4_4 ] );
});

test("off, without quick slots, or for a skill without weapon data, the weapon is never touched", () => {
	assert.equal( changing( { ...SETS, mode: "off" } ).fit( armory( 0 ), swordSkill ), 0 );
	assert.equal( changing( { mode: "smooth" } ).fit( armory( 0 ), swordSkill ), 0 );
	assert.equal( changing().fit( armory( 0 ), undefined ), 0 );
});

test("a skill of the worn weapon, and one that takes any weapon, ask for nothing", () => {
	const weapons = changing();
	assert.equal( weapons.fit( armory( 0 ), staffSkill ), 0 );
	assert.equal( weapons.fit( armory( 0 ), anySkill ), 0 );
});

test("a skill of the other set asks for that set; one that neither serves is passed over", () => {
	const weapons = changing();
	assert.equal( weapons.fit( armory( 0 ), swordSkill ), 2 );
	assert.equal( weapons.fit( armory( 0, { staff: 22, sword: 6, shield: 7 } ), staffSkill ), 1 );
	assert.equal( weapons.fit( armory( 0 ), takes( 6 ) ), -1 );
});

test("the change presses the weapon's quick slot, then the shield's, and then nothing more", () => {
	const weapons = changing();
	assert.deepEqual( weapons.step( armory( 1000 ), 2 ), {
		kind: "inventory-move",
		source: 20,
		destination: 6,
		quantity: 0
	} );
	// The answer is not in yet: no second press at once.
	assert.equal( weapons.step( armory( 1500 ), 2 ), null );
	// The sword is worn, the staff took its place in the bag; the quick slots followed.
	const half = armory( 1600, { staff: 20, sword: 6 } );
	// The sword alone already serves the skill, the set's shield still follows.
	assert.equal( weapons.fit( half, swordSkill ), 2 );
	assert.deepEqual( weapons.step( half, 2 ), { kind: "inventory-move", source: 21, destination: 7, quantity: 0 } );
	const done = armory( 2200, { staff: 20, sword: 6, shield: 7 } );
	assert.equal( weapons.fit( done, swordSkill ), 0 );
	assert.equal( weapons.step( done, 2 ), null );
});

test("the set changes back after two and a half seconds at the earliest", () => {
	const weapons = changing();
	weapons.step( armory( 1000 ), 2 );
	const worn = { staff: 20, sword: 6, shield: 7 };
	assert.equal( weapons.fit( armory( 2000, worn ), staffSkill ), 1 );
	assert.equal( weapons.step( armory( 2000, worn ), 1 ), null );
	assert.equal( weapons.step( armory( 1000 + INGAME_MACRO_WEAPON_SWITCH_GAP_MS - 1, worn ), 1 ), null );
	assert.deepEqual( weapons.step( armory( 1000 + INGAME_MACRO_WEAPON_SWITCH_GAP_MS, worn ), 1 ), {
		kind: "inventory-move",
		source: 20,
		destination: 6,
		quantity: 0
	} );
});

test("while an item move waits for its answer nothing is pressed", () => {
	assert.equal( changing().step( { ...armory( 1000 ), pending: true }, 2 ), null );
});

test("a piece that does not arrive is pressed twice, then left alone, and the player is told once", () => {
	const weapons = changing();
	let now = 1000;
	assert.ok( weapons.step( armory( now ), 2 ) );
	now += INGAME_MACRO_WEAPON_PRESS_RETRY_MS;
	assert.ok( weapons.step( armory( now ), 2 ) );
	now += INGAME_MACRO_WEAPON_PRESS_RETRY_MS;
	// The server said no both times (a stun on the weapon, no room for the shield).
	assert.equal( weapons.step( armory( now ), 2 ), null );
	assert.deepEqual( weapons.takeNotices(), [ INGAME_MACRO_WEAPON_FAILED_TEXT ] );
	assert.deepEqual( weapons.takeNotices(), [] );
	// Meanwhile the skills of that set are passed over instead of asked for.
	assert.equal( weapons.fit( armory( now + 1000 ), swordSkill ), -1 );
	assert.equal( weapons.step( armory( now + 1000 ), 2 ), null );
	// After the wait it is tried again; a second failure soon after says nothing more.
	now += INGAME_MACRO_WEAPON_FAIL_WAIT_MS;
	assert.equal( weapons.fit( armory( now ), swordSkill ), 2 );
	assert.ok( weapons.step( armory( now ), 2 ) );
	assert.ok( weapons.step( armory( now + INGAME_MACRO_WEAPON_PRESS_RETRY_MS ), 2 ) );
	assert.equal( weapons.step( armory( now + 2 * INGAME_MACRO_WEAPON_PRESS_RETRY_MS ), 2 ), null );
	assert.deepEqual( weapons.takeNotices(), [] );
});

test("a named quick slot that holds no weapon is said once and its set is not used", () => {
	const weapons = changing();
	const seen = armory( 1000 );
	// The sword's quick slot was emptied.
	const emptied = { ...seen, quickSlots: seen.quickSlots.filter( row => row.slot !== F4_3 ) };
	assert.equal( weapons.fit( emptied, swordSkill ), -1 );
	assert.equal( weapons.fit( emptied, swordSkill ), -1 );
	assert.deepEqual( weapons.takeNotices(), [ ingameMacroWeaponMissingText( F4_3, false ) ] );
	// A potion on the shield's quick slot is no shield.
	const potion = {
		...seen,
		inventory: seen.inventory.map( row => row.slot === 21 ? { ...row, typeFlags: 0x0c | 0x60 } : row )
	};
	assert.equal( weapons.fit( potion, swordSkill ), 2 );
	assert.deepEqual( weapons.takeNotices(), [ ingameMacroWeaponMissingText( F4_4, true ) ] );
});

// ============================================================================

const REGION = 0x6a68;
const POSE = { regionId: REGION, x: 500, y: 0, z: 500, angle: 0 };
const BAG = { hpPotions: 50, mpPotions: 50, returnSlot: 0, reviveSlot: 0, reviveScrolls: 0, hammerSlot: 0 };
const MOVE = { kind: "inventory-move", source: 20, destination: 6, quantity: 0 };

/**
 * One look of the macro at its monster 10. needs names the set each skill asks for.
 * @returns {any}
 */
function look( now, ready, needs, more = {} ) {
	return {
		now,
		local: { gid: 1, kind: "local-player", regionId: REGION, x: 500, y: 0, z: 500 },
		monsters: [ { gid: 10, kind: "monster", regionId: REGION, x: 540, y: 0, z: 500 } ],
		selected: 10,
		selecting: false,
		busy: false,
		queued: false,
		moving: false,
		skillReady: id => ready.includes( id ),
		effectOn: () => false,
		berserkReady: false,
		bag: BAG,
		worn: false,
		drop: 0,
		progress: "0|0",
		party: [],
		memberEffectOn: () => false,
		hpOf: () => now,
		raised: false,
		weaponFor: id => needs[id] ?? 0,
		weaponSwitch: () => MOVE,
		...more
	};
}

/** A macro fighting monster 10 with these settings; the next look is at the returned time. */
function fighting( more ) {
	const macro = createIngameMacro();
	macro.start( POSE, 1000, { ...defaultIngameMacroSettings(), weapons: { ...SETS }, ...more } );
	macro.think( look( 1000, [], {}, { selected: 0 } ) );
	return { macro, now: 1000 + INGAME_MACRO_THINK_MS };
}

const skill = id => ({ kind: "skill", id });

test("a skill of the worn weapon goes first, so the weapon is not changed with every press", () => {
	const { macro, now } = fighting( { sequence: [ skill( 5 ), skill( 6 ) ] } );
	// 5 needs the second set, 6 the worn one; both are ready.
	assert.deepEqual( macro.think( look( now, [ 5, 6 ], { 5: 2 } ) ).order, { kind: "skill", skillId: 6, gid: 10 } );
});

test("when only a skill of the other set can be pressed, that set's quick slot is pressed first", () => {
	const { macro, now } = fighting( { sequence: [ skill( 5 ), skill( 6 ) ] } );
	assert.deepEqual( macro.think( look( now, [ 5 ], { 5: 2 } ) ).order, MOVE );
	// The Auto Attack takes any weapon and does not hold the change up.
	const other = fighting( { sequence: [ { kind: "attack" }, skill( 5 ) ] } );
	assert.deepEqual( other.macro.think( look( other.now, [ 5 ], { 5: 2 } ) ).order, MOVE );
});

test("while the change may not be pressed yet, the Auto Attack goes on and the skill waits", () => {
	const { macro, now } = fighting( { sequence: [ skill( 5 ), { kind: "attack" } ] } );
	const waiting = look( now, [ 5 ], { 5: 2 }, { weaponSwitch: () => null } );
	assert.deepEqual( macro.think( waiting ).order, { kind: "attack", gid: 10 } );
});

test("a skill no set serves is passed over", () => {
	const { macro, now } = fighting( { sequence: [ skill( 5 ), skill( 6 ) ] } );
	assert.deepEqual( macro.think( look( now, [ 5, 6 ], { 5: -1 } ) ).order, { kind: "skill", skillId: 6, gid: 10 } );
	const alone = fighting( { sequence: [ skill( 5 ) ] } );
	assert.equal( alone.macro.think( look( alone.now, [ 5 ], { 5: -1 } ) ).order, null );
});

test("a buff of the other set gets its weapon first, and nothing else is pressed meanwhile", () => {
	const { macro, now } = fighting( { sequence: [ skill( 6 ) ], upkeep: [ 7 ] } );
	assert.deepEqual( macro.think( look( now, [ 6, 7 ], { 7: 2 } ) ).order, MOVE );
	const held = look( now + INGAME_MACRO_THINK_MS, [ 6, 7 ], { 7: 2 }, { weaponSwitch: () => null } );
	assert.equal( macro.think( held ).order, null );
	// The set is on: the buff is pressed.
	assert.deepEqual( macro.think( look( now + 2 * INGAME_MACRO_THINK_MS, [ 6, 7 ], {} ) ).order, {
		kind: "skill",
		skillId: 7
	} );
});

test("at the border between two weapons no skill is cut short: finish, change, then press", () => {
	// 5 and 6 are skills of the worn weapon, 8 one of the second set.
	const { macro, now } = fighting( { sequence: [ skill( 5 ), skill( 6 ), skill( 8 ) ] } );
	const needs = { 8: 2 };
	let pressed = 0;
	const seen = ( at, ready, more = {} ) =>
		macro.think( look( at, ready, needs, { weaponSwitch: () => (pressed++, MOVE), ...more } ) ).order;
	assert.deepEqual( seen( now, [ 5, 6, 8 ] ), { kind: "skill", skillId: 5, gid: 10 } );
	// 5 runs: 6 of the same weapon is sent ahead behind it, never 8 and never the change.
	assert.deepEqual( seen( now + 500, [ 6, 8 ], { busy: true } ), { kind: "skill", skillId: 6, gid: 10 } );
	// 5 still runs and 6 waits behind it: nothing more is sent.
	assert.equal( seen( now + 1000, [ 8 ], { busy: true, queued: true } ), null );
	// Between the two: 5 is over, 6 has not started yet. Still no change.
	assert.equal( seen( now + 1500, [ 8 ], { queued: true } ), null );
	// 6 runs. Only 8 could follow, and it needs the other weapon: nothing is sent ahead.
	assert.equal( seen( now + 2000, [ 8 ], { busy: true } ), null );
	assert.equal( pressed, 0 );
	// 6 is over: now the weapon is changed, and only then 8 is pressed.
	assert.deepEqual( seen( now + 2500, [ 8 ] ), MOVE );
	assert.equal( pressed, 1 );
	assert.deepEqual( seen( now + 3000, [ 8 ], { weaponFor: () => 0 } ), { kind: "skill", skillId: 8, gid: 10 } );
});

test("a buff or a party skill of the other set also waits for the running skill and the one behind it", () => {
	const { macro, now } = fighting( { sequence: [ skill( 6 ) ], upkeep: [ 7 ] } );
	let pressed = 0;
	const held = look( now, [ 7 ], { 7: 2 }, { queued: true, weaponSwitch: () => (pressed++, MOVE) } );
	assert.equal( macro.think( held ).order, null );
	assert.equal( pressed, 0 );
});

test("the settings of the first form, with a tick, are read as the smooth mode", () => {
	assert.equal( ingameMacroWeapons( { auto: true, main: 31 } ).mode, "smooth" );
	assert.equal( ingameMacroWeapons( { auto: false, main: 31 } ).mode, "off" );
	assert.equal( ingameMacroWeapons( { auto: true, mode: "strict" } ).mode, "strict" );
});

test("the strict mode may change the set again after one second", () => {
	const weapons = changing( { ...SETS, mode: "strict" } );
	weapons.step( armory( 1000 ), 2 );
	const worn = { staff: 20, sword: 6, shield: 7 };
	assert.equal( weapons.step( armory( 1000 + INGAME_MACRO_WEAPON_STRICT_GAP_MS - 1, worn ), 1 ), null );
	assert.ok( weapons.step( armory( 1000 + INGAME_MACRO_WEAPON_STRICT_GAP_MS, worn ), 1 ) );
});

test("smooth goes back to the main weapon as soon as one of its skills can be pressed", () => {
	// The second set is worn: 8 is its skill, 5 the main weapon's.
	const { macro, now } = fighting( { sequence: [ skill( 8 ), skill( 5 ) ] } );
	assert.deepEqual( macro.think( look( now, [ 8, 5 ], { 5: 1 } ) ).order, MOVE );
	// The other way round it stays: the main weapon is worn and has a skill to press.
	const other = fighting( { sequence: [ skill( 8 ), skill( 5 ) ] } );
	assert.deepEqual( other.macro.think( look( other.now, [ 8, 5 ], { 8: 2 } ) ).order, {
		kind: "skill",
		skillId: 5,
		gid: 10
	} );
});

test("strict follows the order: the next skill that can be pressed decides", () => {
	const strict = { weapons: { ...SETS, mode: "strict" } };
	// 5 is next and needs the second set, although 6 of the worn weapon is ready too.
	const first = fighting( { ...strict, sequence: [ skill( 5 ), skill( 6 ) ] } );
	assert.deepEqual( first.macro.think( look( first.now, [ 5, 6 ], { 5: 2 } ) ).order, MOVE );
	// 5 is on cooldown: it is passed over, 6 of the worn weapon is next, no change.
	const second = fighting( { ...strict, sequence: [ skill( 5 ), skill( 6 ) ] } );
	assert.deepEqual( second.macro.think( look( second.now, [ 6 ], { 5: 2 } ) ).order, {
		kind: "skill",
		skillId: 6,
		gid: 10
	} );
	// 6 of the worn weapon is next: it is pressed, the change for 5 comes after it.
	const third = fighting( { ...strict, sequence: [ skill( 6 ), skill( 5 ) ] } );
	assert.deepEqual( third.macro.think( look( third.now, [ 5, 6 ], { 5: 2 } ) ).order, {
		kind: "skill",
		skillId: 6,
		gid: 10
	} );
	// While the change may not be pressed yet, the worn weapon's skill is used meanwhile.
	const held = fighting( { ...strict, sequence: [ skill( 5 ), skill( 6 ) ] } );
	assert.deepEqual( held.macro.think( look( held.now, [ 5, 6 ], { 5: 2 }, { weaponSwitch: () => null } ) ).order, {
		kind: "skill",
		skillId: 6,
		gid: 10
	} );
});

test("the Warlock's lasting curses are known by their name, and two of them fill a target", () => {
	assert.equal( INGAME_MACRO_LINKED_CURSES, 2 );
	assert.equal( ingameMacroLinkedCurse( "SN_SKILL_EU_WARLOCK_DOTA_BURN_A" ), true );
	assert.equal( ingameMacroLinkedCurse( "SN_SKILL_EU_WARLOCK_RAZEA_PHYSICAL_A" ), false );
	assert.equal( ingameMacroLinkedCurse( undefined ), false );
});

test("with the shard's charges a curse held on two targets is spent for a third", () => {
	const ME = 1, TOXIN = 9152, BLAZE = 9105;
	// The caster's own half of a curse names its target as the subject.
	const mine = ( skillId, target ) => ({ gid: ME, skill: skillId, subject: { gid: target } });
	const held = [ mine( TOXIN, 10 ), mine( TOXIN, 11 ), mine( BLAZE, 10 ) ];
	assert.equal( ingameMacroChargesSpent( held, ME, TOXIN, 12, 2 ), true );
	// A target that carries it already takes no charge, and each curse counts alone.
	assert.equal( ingameMacroChargesSpent( held, ME, TOXIN, 11, 2 ), false );
	assert.equal( ingameMacroChargesSpent( held, ME, BLAZE, 12, 2 ), false );
	// Another caster's curses, and the target's own half, are not this caster's charges.
	const foreign = [ { gid: 2, skill: TOXIN, subject: { gid: 10 } }, { gid: 11, skill: TOXIN }, mine( TOXIN, 10 ) ];
	assert.equal( ingameMacroChargesSpent( foreign, ME, TOXIN, 12, 2 ), false );
	// Natively (no charges told) nothing is counted.
	assert.equal( ingameMacroChargesSpent( held, ME, TOXIN, 12, 0 ), false );
});

test("a curse the server will refuse is known before the press is predicted", () => {
	const ME = 1, TOXIN = 9152, BLAZE = 9105, DECAYED = 9196;
	const mine = ( skillId, target ) => ({ gid: ME, skill: skillId, subject: { gid: target } });
	const hold = ( skillId, target, charges = 0 ) => ({ caster: ME, skill: skillId, target, charges });
	const held = [ mine( TOXIN, 10 ), mine( BLAZE, 10 ), mine( TOXIN, 11 ) ];
	// The same curse again, and a third curse, on a target that carries two.
	assert.equal( linkedCurseRefused( held, hold( TOXIN, 10 ) ), true );
	assert.equal( linkedCurseRefused( held, hold( DECAYED, 10 ) ), true );
	// A second curse on a target with one, and a first on a fresh target.
	assert.equal( linkedCurseRefused( held, hold( BLAZE, 11 ) ), false );
	assert.equal( linkedCurseRefused( held, hold( TOXIN, 12 ) ), false );
	// With the shard's two charges the third target is refused, natively it is not.
	assert.equal( linkedCurseRefused( held, hold( TOXIN, 12, 2 ) ), true );
	assert.equal( linkedCurseRefused( held, hold( DECAYED, 12, 2 ) ), false );
});

test("a skill the monster already carries, or cannot take more of, is passed over", () => {
	const { macro, now } = fighting( { sequence: [ skill( 5 ), skill( 6 ), skill( 7 ) ] } );
	const full = look( now, [ 5, 6, 7 ], {}, { wasted: ( gid, id ) => gid === 10 && id !== 7 } );
	assert.deepEqual( macro.think( full ).order, { kind: "skill", skillId: 7, gid: 10 } );
	// A wasted skill of the other weapon is no reason to change the weapon.
	const other = fighting( { sequence: [ skill( 5 ) ] } );
	let pressed = 0;
	const idle = look( other.now, [ 5 ], { 5: 2 }, { wasted: () => true, weaponSwitch: () => (pressed++, MOVE) } );
	assert.equal( other.macro.think( idle ).order, null );
	assert.equal( pressed, 0 );
});

test("without the weapon change the rotation is what it was", () => {
	const { macro, now } = fighting( { sequence: [ skill( 5 ), skill( 6 ) ] } );
	const plain = look( now, [ 5, 6 ], {} );
	delete plain.weaponFor;
	delete plain.weaponSwitch;
	assert.deepEqual( macro.think( plain ).order, { kind: "skill", skillId: 5, gid: 10 } );
});

// ============================================================================

/**
 * A kit that draws nothing and keeps the controls, as the platform receives them.
 * @returns {any}
 */
function kit() {
	const controls = [];
	return {
		w: 1280,
		h: 720,
		now: 0,
		masteryIcon: () => "",
		full: [ 0, 0, 1280, 720 ],
		white: [ 1, 1, 1, 1 ],
		lineHeight: 12,
		quads: [],
		controls,
		blocks: [],
		measure: value => value.length * 6,
		textQuads: () => [],
		rect: () => {},
		image: () => {},
		hasImage: () => true,
		windowOrigin: ( _name, initial ) => initial,
		beginWindow: () => [ 0, 0, 0, 0 ],
		endWindow: () => {},
		windowBox: () => {},
		closeButton: ( x, y, id ) => void controls.push( { id, rect: [ x, y, 16, 16 ] } ),
		button: ( id, _value, x, y, width ) => void controls.push( { id, rect: [ x, y, width, 25 ] } ),
		comboBox: ( rect, id ) => void controls.push( { id, rect } ),
		editBox: ( rect, id ) => void controls.push( { id, rect } )
	};
}

test("the Weapons tab keeps the mode and the four quick slots, and tells a running macro", () => {
	const hud = createIngameMacroHud( null );
	hud.sync( "server|Me" );
	hud.key();
	hud.activate( "ingame-macro:tab-weapons", false );
	assert.equal( hud.shown().tab, "weapons" );
	hud.activate( "ingame-macro:weapon-mode:smooth", false );
	hud.activate( "ingame-macro:weapon-main:31", false );
	hud.activate( "ingame-macro:weapon-second:33", false );
	const told = hud.activate( "ingame-macro:weapon-secondShield:34", true );
	assert.deepEqual( hud.settings().weapons, SETS );
	assert.equal( told.command?.operation, "settings" );
	// "None" empties a row; the tick turns it off again.
	hud.activate( "ingame-macro:weapon-secondShield:0", false );
	hud.activate( "ingame-macro:weapon-mode:strict", false );
	assert.deepEqual( hud.settings().weapons, { ...SETS, mode: "strict", secondShield: 0 } );
	hud.activate( "ingame-macro:weapon-mode:off", false );
	assert.equal( hud.settings().weapons.mode, "off" );
});

test("the Weapons tab draws controls with ids of their own, with every list open", () => {
	const hud = createIngameMacroHud( null );
	/** @type {any} */
	const offers = {
		attack: [],
		upkeep: [],
		friend: [],
		revive: [],
		members: [],
		weapons: [ { slot: F4_1, name: "Staff" }, { slot: F4_3, name: "Sword" } ],
		shields: [ { slot: F4_4, name: "Shield" } ]
	};
	hud.sync( "server|Me" );
	hud.key();
	hud.activate( "ingame-macro:tab-weapons", false );
	for (
		const dropped of [
			"",
			"weapon-mode",
			"weapon-main",
			"weapon-mainShield",
			"weapon-second",
			"weapon-secondShield"
		]
	) {
		if ( dropped ) hud.activate( "ingame-macro:drop:" + dropped, false );
		const drawn = kit();
		hud.paint( drawn, false, offers, null );
		const ids = drawn.controls.map( control => control.id );
		assert.equal( new Set( ids ).size, ids.length, dropped + ": " + ids.join( " " ) );
		assert.ok( ids.includes( "ingame-macro:drop:weapon-mode" ) );
		if ( dropped === "weapon-second" ) assert.ok( ids.includes( "ingame-macro:weapon-second:33" ) );
		if ( dropped ) hud.activate( "ingame-macro:drop:" + dropped, false );
	}
});
