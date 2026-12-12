/*
===========================================================================

ingame-macro-comfort.test.mjs - presets, reordering and tooltips of the Ingame Macro's window

The two skill presets (what each keeps, what a switch does, how they are
stored and looked after), the reordering of a list by dragging a place,
which skill a control stands for (its tooltip and the picture a drag
carries), and the window that is raised over one painted after it.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	defaultIngameMacroSettings,
	ingameMacroSettings,
	ingameMacroPreset,
	ingameMacroMoved,
	ingameMacroFollowRanks
} = await import( "../../src/engine/foundation/gameplay/ingame-macro.ts" );
const { ingameMacroSortSettings, INGAME_MACRO_LIST_ATTACK, INGAME_MACRO_LIST_SELF_BUFF, INGAME_MACRO_LIST_IMBUE } =
	await import( "../../src/engine/foundation/gameplay/ingame-macro-skills.ts" );
const { createIngameMacroHud } = await import( "../../src/engine/runtime/ui/hud/ingame-macro-hud.ts" );

const skill = id => ({ kind: "skill", id });
const ATTACK = { kind: "attack" };

/**
 * Settings with the given fields over the defaults.
 * @returns {any}
 */
function settings( more = {} ) {
	return { ...defaultIngameMacroSettings(), ...more };
}

/** A browser storage that remembers. */
function memory() {
	const kept = new Map();
	return { kept, getItem: key => kept.get( key ) ?? null, setItem: ( key, value ) => void kept.set( key, value ) };
}

/**
 * A kit that draws nothing and keeps the controls, as the platform receives them.
 * @returns {any}
 */
function kit() {
	/** @type {any[]} */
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

test("a character that never used presets has two: the lists it had, and a fresh second one", () => {
	const fresh = defaultIngameMacroSettings();
	assert.equal( fresh.preset, 0 );
	assert.deepEqual( fresh.spare, { imbue: 0, sequence: [ ATTACK ], upkeep: [] } );
	// Settings a window without presets kept read the same way.
	const old = ingameMacroSettings( { imbue: 7, sequence: [ skill( 5 ) ], upkeep: [ 9 ] } );
	assert.deepEqual( [ old.preset, old.imbue, old.sequence, old.upkeep ], [ 0, 7, [ skill( 5 ) ], [ 9 ] ] );
	assert.deepEqual( old.spare, fresh.spare );
});

test("the spare preset is checked like the lists in use", () => {
	const checked = ingameMacroSettings( {
		preset: 5,
		spare: { imbue: -3, sequence: [ skill( 5 ), skill( 5 ), { kind: "dance" }, ATTACK ], upkeep: [ 9, 9, "x" ] }
	} );
	assert.equal( checked.preset, 0 );
	assert.deepEqual( checked.spare, { imbue: 0, sequence: [ skill( 5 ), ATTACK ], upkeep: [ 9 ] } );
	assert.equal( ingameMacroSettings( { preset: 1 } ).preset, 1 );
});

test("a switch exchanges all three skill lists and leaves everything else alone", () => {
	const first = settings( {
		radius: 50,
		imbue: 7,
		sequence: [ skill( 5 ), ATTACK ],
		upkeep: [ 9 ],
		party: { revive: 3, everyone: [ 4 ], members: [] },
		spare: { imbue: 8, sequence: [ skill( 6 ) ], upkeep: [ 10, 11 ] }
	} );
	const second = ingameMacroPreset( first, 1 );
	assert.deepEqual( [ second.preset, second.imbue, second.sequence, second.upkeep ], [ 1, 8, [ skill( 6 ) ], [
		10,
		11
	] ] );
	assert.deepEqual( second.spare, { imbue: 7, sequence: [ skill( 5 ), ATTACK ], upkeep: [ 9 ] } );
	assert.deepEqual( [ second.radius, second.party ], [ 50, first.party ] );
	// Back again everything is as it was; the preset already in use changes nothing.
	assert.deepEqual( ingameMacroPreset( second, 0 ), first );
	assert.equal( ingameMacroPreset( first, 0 ), first );
	assert.equal( ingameMacroPreset( first, 2 ), first );
});

test("both presets follow a skill to its next rank and are sorted by the shard's table", () => {
	// Skill ids are their group times ten plus the rank.
	const index = new Map( [ 51, 52, 61, 71, 72 ].map( id => [ id, { group: Math.floor( id / 10 ) } ] ) );
	const before = settings( {
		sequence: [ skill( 51 ) ],
		spare: { imbue: 0, sequence: [ skill( 71 ) ], upkeep: [ 61 ] }
	} );
	const followed = ingameMacroFollowRanks( before, [ 52, 61, 72 ], index );
	assert.deepEqual( followed.sequence, [ skill( 52 ) ] );
	assert.deepEqual( followed.spare.sequence, [ skill( 72 ) ] );
	// Group 6 is an imbue by the table, 5 and 7 attacks: the spare's stray buff becomes its imbue.
	const lists = new Map( [ [ 5, INGAME_MACRO_LIST_ATTACK ], [ 6, INGAME_MACRO_LIST_IMBUE ], [
		7,
		INGAME_MACRO_LIST_ATTACK
	] ] );
	const sorted = ingameMacroSortSettings( followed, lists, index );
	assert.equal( sorted.preset, 0 );
	assert.deepEqual( sorted.spare, { imbue: 61, sequence: [ skill( 72 ) ], upkeep: [] } );
	assert.equal( ingameMacroSortSettings( sorted, lists, index ), sorted );
	assert.equal( INGAME_MACRO_LIST_SELF_BUFF, 2 );
});

test("the window's preset buttons switch, keep both presets per character and tell a running macro", () => {
	const storage = memory(), hud = createIngameMacroHud( storage );
	hud.sync( "server|Me" );
	hud.activate( "ingame-macro:add-skill:5", false );
	hud.activate( "ingame-macro:add-upkeep:9", false );
	// The second preset starts fresh and takes its own skills.
	const told = hud.activate( "ingame-macro:preset:1", true );
	assert.equal( told.command?.operation, "settings" );
	assert.deepEqual( hud.settings().sequence, [ ATTACK ] );
	hud.activate( "ingame-macro:add-skill:6", false );
	hud.activate( "ingame-macro:preset:0", false );
	assert.deepEqual( hud.settings().sequence, [ ATTACK, skill( 5 ) ] );
	assert.deepEqual( hud.settings().upkeep, [ 9 ] );
	assert.deepEqual( hud.settings().spare.sequence, [ ATTACK, skill( 6 ) ] );
	// A new login reads both back.
	const again = createIngameMacroHud( storage );
	again.sync( "server|Me" );
	assert.deepEqual( again.settings(), hud.settings() );
	// The button of the preset in use changes nothing.
	assert.equal( hud.activate( "ingame-macro:preset:0", true ).command, null );
});

test("an entry moves to another place of its list and the others close up", () => {
	const list = [ "a", "b", "c", "d" ];
	assert.deepEqual( ingameMacroMoved( list, 0, 2 ), [ "b", "c", "a", "d" ] );
	assert.deepEqual( ingameMacroMoved( list, 3, 0 ), [ "d", "a", "b", "c" ] );
	// A place past the last entry is the end; a place outside the list moves nothing.
	assert.deepEqual( ingameMacroMoved( list, 1, 7 ), [ "a", "c", "d", "b" ] );
	assert.equal( ingameMacroMoved( list, 1, 1 ), list );
	assert.equal( ingameMacroMoved( list, 9, 0 ), list );
	assert.equal( ingameMacroMoved( list, -1, 0 ), list );
});

test("dragging a place inside the attack sequence or the self buffs changes the order", () => {
	const hud = createIngameMacroHud( null );
	hud.sync( "server|Me" );
	for ( const id of [ 5, 6, 7 ] ) hud.activate( "ingame-macro:add-skill:" + id, false );
	for ( const id of [ 20, 21 ] ) hud.activate( "ingame-macro:add-upkeep:" + id, false );
	// The Auto Attack is place 0; the last skill is dragged to the front.
	const told = hud.drop( "ingame-macro:step:3", "ingame-macro:step:0", true );
	assert.equal( told?.operation, "settings" );
	assert.deepEqual( hud.settings().sequence, [ skill( 7 ), ATTACK, skill( 5 ), skill( 6 ) ] );
	// Onto an empty place of the same list: it goes to the end.
	hud.drop( "ingame-macro:step:0", "ingame-macro:place:attack:step:6", false );
	assert.deepEqual( hud.settings().sequence, [ ATTACK, skill( 5 ), skill( 6 ), skill( 7 ) ] );
	hud.drop( "ingame-macro:upkeep:1", "ingame-macro:upkeep:0", false );
	assert.deepEqual( hud.settings().upkeep, [ 21, 20 ] );
	// Onto another list, onto the same place, or anywhere else: nothing changes.
	const before = hud.settings();
	assert.equal( hud.drop( "ingame-macro:step:1", "ingame-macro:upkeep:0", true ), null );
	assert.equal( hud.drop( "ingame-macro:step:1", "ingame-macro:step:1", true ), null );
	assert.equal( hud.drop( "ingame-macro:step:1", "", true ), null );
	assert.equal( hud.drop( "ingame-macro:step:1", "hotbar:3", true ), null );
	assert.equal( hud.settings(), before );
});

test("every skill control of the window names its skill, for the tooltip and the carried picture", () => {
	const hud = createIngameMacroHud( null );
	hud.sync( "server|Me" );
	hud.activate( "ingame-macro:add-skill:5", false );
	hud.activate( "ingame-macro:add-upkeep:9", false );
	hud.activate( "ingame-macro:set-imbue:7", false );
	hud.activate( "ingame-macro:add-party:40", false );
	assert.equal( hud.skillOf( "ingame-macro:step:1" ), 5 );
	assert.equal( hud.skillOf( "ingame-macro:upkeep:0" ), 9 );
	assert.equal( hud.skillOf( "ingame-macro:imbue-clear" ), 7 );
	assert.equal( hud.skillOf( "ingame-macro:add-skill:11" ), 11 );
	assert.equal( hud.skillOf( "ingame-macro:add-upkeep:12" ), 12 );
	assert.equal( hud.skillOf( "ingame-macro:set-imbue:13" ), 13 );
	assert.equal( hud.skillOf( "ingame-macro:add-party:41" ), 41 );
	assert.equal( hud.skillOf( "ingame-macro:party-skill:0" ), 40 );
	// The Auto Attack, an empty place and every other control name none.
	assert.equal( hud.skillOf( "ingame-macro:step:0" ), 0 );
	assert.equal( hud.skillOf( "ingame-macro:step:5" ), 0 );
	assert.equal( hud.skillOf( "ingame-macro:add-attack" ), 0 );
	assert.equal( hud.skillOf( "ingame-macro:toggle" ), 0 );
});

test("the Skills tab draws the presets and marks what can be dragged; skills carry no bare name tip", () => {
	const hud = createIngameMacroHud( null );
	const offer = id => ({ step: skill( id ), name: "Skill " + id, image: "" });
	/** @type {any} */
	const offers = {
		attack: [ { step: ATTACK, name: "Auto Attack", image: "" }, offer( 5 ) ],
		upkeep: [ offer( 9 ) ],
		imbue: [ offer( 7 ) ],
		friend: [],
		revive: [],
		members: []
	};
	hud.sync( "server|Me" );
	hud.key();
	hud.activate( "ingame-macro:tab-skills", false );
	hud.activate( "ingame-macro:add-skill:5", false );
	hud.activate( "ingame-macro:add-upkeep:9", false );
	hud.activate( "ingame-macro:set-imbue:7", false );
	const drawn = kit();
	hud.paint( drawn, false, offers, null );
	const ids = drawn.controls.map( control => control.id );
	assert.equal( new Set( ids ).size, ids.length, ids.join( " " ) );
	assert.ok( ids.includes( "ingame-macro:preset:0" ) && ids.includes( "ingame-macro:preset:1" ) );
	const control = id => drawn.controls.find( row => row.id === id );
	// The filled places of the two ordered lists can be dragged, the imbue box cannot.
	assert.equal( control( "ingame-macro:step:1" ).draggable, true );
	assert.equal( control( "ingame-macro:upkeep:0" ).draggable, true );
	assert.equal( control( "ingame-macro:imbue-clear" ).draggable, undefined );
	// A skill shows its full tooltip instead of its bare name; the Auto Attack keeps its name.
	assert.equal( control( "ingame-macro:step:1" ).helpText, undefined );
	assert.equal( control( "ingame-macro:add-skill:5" ).helpText, undefined );
	assert.equal( control( "ingame-macro:step:0" ).helpText, "Auto Attack" );
	assert.equal( control( "ingame-macro:add-attack" ).helpText, "Auto Attack" );
});
