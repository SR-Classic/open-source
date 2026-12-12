/*
===========================================================================

ingame-macro-hud.test.mjs - the Ingame Macro's window: its clicks and its memory

What a click asks of the worker, how the settings change and where they
are kept. The window's drawing is looked at in the game.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const { createIngameMacroHud, INGAME_MACRO_KEY_CODE } = await import(
	"../../src/engine/runtime/ui/hud/ingame-macro-hud.ts"
);
const { defaultIngameMacroSettings, INGAME_MACRO_OPEN_ID, INGAME_MACRO_LURE_MAX, INGAME_MACRO_SEQUENCE_SLOTS } =
	await import( "../../src/engine/foundation/gameplay/ingame-macro.ts" );

const HERE = { regionId: 100, x: 10, y: 0, z: 20 };

/** A browser storage that remembers. */
function memory() {
	const kept = new Map();
	return { kept, getItem: key => kept.get( key ) ?? null, setItem: ( key, value ) => void kept.set( key, value ) };
}

test("the macro's line in the menu and the window's key open the window; Escape closes it", () => {
	const hud = createIngameMacroHud( null );
	assert.equal( INGAME_MACRO_KEY_CODE, "KeyO" );
	assert.equal( hud.isOpen(), false );
	assert.deepEqual( hud.activate( INGAME_MACRO_OPEN_ID, false ), { handled: true, command: null } );
	assert.equal( hud.isOpen(), true );
	assert.equal( hud.escape(), true );
	assert.equal( hud.escape(), false );
	hud.key();
	assert.equal( hud.isOpen(), true );
	hud.key();
	assert.equal( hud.isOpen(), false );
});

test("a control of another owner is not the window's", () => {
	const hud = createIngameMacroHud( null );
	assert.deepEqual( hud.activate( "classic-menu-entry:1", false ), { handled: false, command: null } );
});

test("the one button starts the macro with the settings, and stops a running one", () => {
	const hud = createIngameMacroHud( null );
	assert.deepEqual( hud.activate( "ingame-macro:toggle", false ).command, {
		kind: "ingame-macro",
		operation: "start",
		settings: defaultIngameMacroSettings()
	} );
	assert.deepEqual( hud.activate( "ingame-macro:toggle", true ).command, {
		kind: "ingame-macro",
		operation: "stop"
	} );
});

test("a change is told to a running macro at once, and to no other", () => {
	const hud = createIngameMacroHud( null );
	assert.equal( hud.activate( "ingame-macro:radius:50", false ).command, null );
	assert.equal( hud.settings().radius, 50 );
	const told = hud.activate( "ingame-macro:radius:25", true ).command;
	assert.deepEqual( told, { kind: "ingame-macro", operation: "settings", settings: hud.settings() } );
	assert.equal( hud.settings().radius, 25 );
	// A click that changes nothing tells a running macro nothing.
	assert.equal( hud.activate( "ingame-macro:radius:25", true ).command, null );
	// A value that is no stop of the list lands on the nearest one.
	hud.activate( "ingame-macro:radius:9999", false );
	assert.equal( hud.settings().radius, 200 );
});

test("a settings row opens its list, a second click or a choice closes it, and one list is open at a time", () => {
	const hud = createIngameMacroHud( null );
	assert.equal( hud.shown().dropped, "" );
	hud.activate( "ingame-macro:drop:mode", false );
	assert.equal( hud.shown().dropped, "mode" );
	hud.activate( "ingame-macro:drop:death", false );
	assert.equal( hud.shown().dropped, "death" );
	hud.activate( "ingame-macro:drop:death", false );
	assert.equal( hud.shown().dropped, "" );
	hud.activate( "ingame-macro:drop:death", false );
	hud.activate( "ingame-macro:death:town", false );
	assert.deepEqual( [ hud.shown().dropped, hud.settings().death ], [ "", "town" ] );
});

test("the point is set where the player stands and cleared again", () => {
	const hud = createIngameMacroHud( null );
	// Without a place to stand on there is nothing to set.
	hud.activate( "ingame-macro:point-set", false, null );
	assert.equal( hud.settings().point, null );
	hud.activate( "ingame-macro:point-set", false, HERE );
	assert.deepEqual( hud.settings().point, HERE );
	hud.activate( "ingame-macro:point-clear", false, HERE );
	assert.equal( hud.settings().point, null );
});

test("the mode, the lure steps and the choice on death are set from their lists", () => {
	const hud = createIngameMacroHud( null );
	hud.activate( "ingame-macro:mode:lure", false );
	hud.activate( "ingame-macro:death:wait", false );
	hud.activate( "ingame-macro:lure:3", false );
	assert.deepEqual( [ hud.settings().mode, hud.settings().death, hud.settings().lureSteps ], [ "lure", "wait", 3 ] );
	// A number past the list's end is brought back inside it.
	hud.activate( "ingame-macro:lure:99", false );
	assert.equal( hud.settings().lureSteps, INGAME_MACRO_LURE_MAX );
	hud.activate( "ingame-macro:mode:buff", false );
	hud.activate( "ingame-macro:death:town", false );
	assert.deepEqual( [ hud.settings().mode, hud.settings().death ], [ "buff", "town" ] );
	// A word that is no choice falls back to the default.
	hud.activate( "ingame-macro:mode:dance", false );
	assert.equal( hud.settings().mode, "hunt" );
});

test("the monster priority and the berserk rule are set from their lists", () => {
	const hud = createIngameMacroHud( null );
	assert.deepEqual( [ hud.settings().priority, hud.settings().berserk ], [ "closest", "never" ] );
	hud.activate( "ingame-macro:priority:highest", false );
	const told = hud.activate( "ingame-macro:berserk:giant", true ).command;
	assert.deepEqual( [ hud.settings().priority, hud.settings().berserk ], [ "highest", "giant" ] );
	assert.deepEqual( told, { kind: "ingame-macro", operation: "settings", settings: hud.settings() } );
	// A word that is no choice falls back to the default.
	hud.activate( "ingame-macro:priority:tallest", false );
	hud.activate( "ingame-macro:berserk:always", false );
	assert.deepEqual( [ hud.settings().priority, hud.settings().berserk ], [ "closest", "never" ] );
});

test("pickup, repair and the two return rules are set from their lists", () => {
	const hud = createIngameMacroHud( null );
	hud.activate( "ingame-macro:pickup:on", false );
	hud.activate( "ingame-macro:repair:on", false );
	hud.activate( "ingame-macro:return-potions:on", false );
	hud.activate( "ingame-macro:return-idle:5", false );
	const set = hud.settings();
	assert.deepEqual( [ set.pickup, set.repair, set.returnPotions, set.returnIdle ], [ true, true, true, 5 ] );
	hud.activate( "ingame-macro:pickup:off", false );
	hud.activate( "ingame-macro:repair:off", false );
	hud.activate( "ingame-macro:return-potions:off", false );
	hud.activate( "ingame-macro:return-idle:0", false );
	assert.deepEqual( hud.settings(), defaultIngameMacroSettings() );
	// A number of minutes that is no choice is off.
	hud.activate( "ingame-macro:return-idle:3", false );
	assert.equal( hud.settings().returnIdle, 0 );
});

test("steps are added on the next free place, never twice and never past the last place", () => {
	const hud = createIngameMacroHud( null );
	// The default sequence holds the Auto Attack already.
	hud.activate( "ingame-macro:add-attack", false );
	hud.activate( "ingame-macro:add-skill:7", false );
	hud.activate( "ingame-macro:add-skill:7", false );
	hud.activate( "ingame-macro:add-skill:8", false );
	hud.activate( "ingame-macro:add-skill:not-a-number", false );
	assert.deepEqual( hud.settings().sequence, [ { kind: "attack" }, { kind: "skill", id: 7 }, {
		kind: "skill",
		id: 8
	} ] );
	for ( let id = 100; id < 120; id++ ) hud.activate( "ingame-macro:add-skill:" + id, false );
	assert.equal( hud.settings().sequence.length, INGAME_MACRO_SEQUENCE_SLOTS );
	// A click on a place empties it; the rest moves up.
	hud.activate( "ingame-macro:step:0", false );
	assert.deepEqual( hud.settings().sequence.slice( 0, 2 ), [ { kind: "skill", id: 7 }, { kind: "skill", id: 8 } ] );
	hud.activate( "ingame-macro:step:50", false );
	assert.equal( hud.settings().sequence.length, INGAME_MACRO_SEQUENCE_SLOTS - 1 );
});

test("the buffs have their own list and the imbue its own box", () => {
	const hud = createIngameMacroHud( null );
	hud.activate( "ingame-macro:add-upkeep:20", false );
	hud.activate( "ingame-macro:add-upkeep:20", false );
	const told = hud.activate( "ingame-macro:add-upkeep:21", true ).command;
	assert.deepEqual( hud.settings().upkeep, [ 20, 21 ] );
	assert.deepEqual( told, { kind: "ingame-macro", operation: "settings", settings: hud.settings() } );
	hud.activate( "ingame-macro:upkeep:0", false );
	assert.deepEqual( hud.settings().upkeep, [ 21 ] );
	// The imbue: one skill, replaced by the next choice, emptied by a click on its box.
	hud.activate( "ingame-macro:set-imbue:30", false );
	hud.activate( "ingame-macro:set-imbue:31", false );
	assert.equal( hud.settings().imbue, 31 );
	hud.activate( "ingame-macro:imbue-clear", false );
	assert.equal( hud.settings().imbue, 0 );
	// The attack sequence is untouched by all of it.
	assert.deepEqual( hud.settings().sequence, defaultIngameMacroSettings().sequence );
});

test("the window has three tabs, and the skill picker a list per kind, each from its first page", () => {
	const hud = createIngameMacroHud( null );
	assert.deepEqual( hud.shown(), { tab: "general", list: "attack", page: 0, dropped: "", member: "" } );
	hud.activate( "ingame-macro:tab-party", false );
	assert.equal( hud.shown().tab, "party" );
	hud.activate( "ingame-macro:tab-skills", false );
	hud.activate( "ingame-macro:list:imbue", false );
	assert.deepEqual( hud.shown(), { tab: "skills", list: "imbue", page: 0, dropped: "", member: "" } );
	hud.activate( "ingame-macro:list:dance", false );
	assert.equal( hud.shown().list, "imbue" );
	// Before a paint knows of more pages there is only the first.
	hud.activate( "ingame-macro:page-next", false );
	hud.activate( "ingame-macro:page-previous", false );
	assert.equal( hud.shown().page, 0 );
	hud.activate( "ingame-macro:tab-general", false );
	assert.equal( hud.shown().tab, "general" );
	assert.deepEqual( hud.settings(), defaultIngameMacroSettings() );
});

test("emptying a place turns the skill list to the part it belongs to", () => {
	const hud = createIngameMacroHud( null );
	hud.activate( "ingame-macro:add-upkeep:20", false );
	hud.activate( "ingame-macro:set-imbue:30", false );
	assert.equal( hud.shown().list, "attack" );
	hud.activate( "ingame-macro:upkeep:0", false );
	assert.equal( hud.shown().list, "upkeep" );
	hud.activate( "ingame-macro:imbue-clear", false );
	assert.equal( hud.shown().list, "imbue" );
	hud.activate( "ingame-macro:step:0", false );
	assert.equal( hud.shown().list, "attack" );
});

test("a part's heading and its empty places turn the skill list to the part", () => {
	const hud = createIngameMacroHud( null );
	hud.activate( "ingame-macro:part:imbue", false );
	assert.equal( hud.shown().list, "imbue" );
	hud.activate( "ingame-macro:place:upkeep:upkeep:3", false );
	assert.equal( hud.shown().list, "upkeep" );
	hud.activate( "ingame-macro:place:attack:step:5", false );
	assert.equal( hud.shown().list, "attack" );
	// None of it changes a setting.
	assert.deepEqual( hud.settings(), defaultIngameMacroSettings() );
});

test("the Auto Potion button asks for the game's own window and changes nothing", () => {
	const hud = createIngameMacroHud( null );
	assert.deepEqual( hud.activate( "ingame-macro:potions", true ), {
		handled: true,
		command: null,
		openPotions: true
	} );
	assert.deepEqual( hud.settings(), defaultIngameMacroSettings() );
});

test("the settings are kept per character and read back checked", () => {
	const storage = memory(), hud = createIngameMacroHud( storage );
	hud.sync( "server|Alpha" );
	hud.activate( "ingame-macro:radius:50", false );
	hud.activate( "ingame-macro:add-skill:7", false );
	hud.activate( "ingame-macro:point-set", false, HERE );
	const alpha = hud.settings();
	// Another character starts from the defaults.
	hud.sync( "server|Beta" );
	assert.deepEqual( hud.settings(), defaultIngameMacroSettings() );
	// The first character's settings are there again, also in a new window.
	const again = createIngameMacroHud( storage );
	again.sync( "server|Alpha" );
	assert.deepEqual( again.settings(), alpha );
	// What the browser kept is not trusted.
	for ( const key of storage.kept.keys() ) storage.kept.set( key, "{ not json" );
	const broken = createIngameMacroHud( storage );
	broken.sync( "server|Alpha" );
	assert.deepEqual( broken.settings(), defaultIngameMacroSettings() );
});

test("outside a world nothing is written", () => {
	const storage = memory(), hud = createIngameMacroHud( storage );
	hud.activate( "ingame-macro:radius:50", false );
	assert.equal( hud.settings().radius, 50 );
	assert.equal( storage.kept.size, 0 );
});

test("the window closes on a shard that offers no macro", () => {
	const hud = createIngameMacroHud( null );
	hud.key();
	assert.equal( hud.reconcile( true ), false );
	assert.equal( hud.reconcile( false ), true );
	assert.equal( hud.isOpen(), false );
});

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

test("the Party tab keeps skills for everyone and for the member chosen from the list", () => {
	const hud = createIngameMacroHud( null );
	const skill = id => ({ step: { kind: "skill", id }, name: "Skill " + id, image: "" });
	/** @type {any} */
	const offers = {
		attack: [],
		upkeep: [],
		friend: [ 40, 41 ].map( skill ),
		revive: [ 60, 61 ].map( skill ),
		members: [ "Twanski", "YouCifer" ]
	};
	hud.key();
	hud.activate( "ingame-macro:tab-party", false );
	hud.paint( kit(), false, offers, HERE );
	// Everyone is chosen first.
	hud.activate( "ingame-macro:add-party:40", false );
	hud.activate( "ingame-macro:add-party:40", false );
	assert.deepEqual( hud.settings().party, { revive: 0, everyone: [ 40 ], members: [] } );
	// The second row of the list is the first member of the party.
	hud.activate( "ingame-macro:party-member:1", false );
	assert.equal( hud.shown().member, "Twanski" );
	hud.activate( "ingame-macro:add-party:41", false );
	hud.activate( "ingame-macro:party-revive:61", false );
	assert.deepEqual( hud.settings().party, {
		revive: 61,
		everyone: [ 40 ],
		members: [ { name: "Twanski", skills: [ 41 ] } ]
	} );
	// A member who left the party stays listed while he holds skills, and can still be chosen.
	const alone = { ...offers, members: [ "YouCifer" ] };
	hud.paint( kit(), false, alone, HERE );
	assert.equal( hud.shown().member, "Twanski" );
	// His last skill removed, his row is gone and everyone is chosen again.
	hud.activate( "ingame-macro:party-skill:0", false );
	assert.deepEqual( hud.settings().party.members, [] );
	hud.paint( kit(), false, alone, HERE );
	assert.equal( hud.shown().member, "" );
	// A row the list does not have chooses nobody.
	hud.activate( "ingame-macro:party-member:7", false );
	assert.equal( hud.shown().member, "" );
	// A running macro is told of a change.
	assert.deepEqual( hud.activate( "ingame-macro:party-skill:0", true ).command, {
		kind: "ingame-macro",
		operation: "settings",
		settings: hud.settings()
	} );
	assert.deepEqual( hud.settings().party.everyone, [] );
});

test("every control the window draws has an id of its own, on both tabs and with every list open", () => {
	const hud = createIngameMacroHud( null );
	const skill = id => ({ step: { kind: "skill", id }, name: "Skill " + id, image: "" });
	/** @type {any} */
	const offers = {
		attack: [ { step: { kind: "attack" }, name: "Auto Attack", image: "" }, ...[ 7, 8, 9 ].map( skill ) ],
		upkeep: [ 20, 21, 30 ].map( skill ),
		friend: [ 40, 41 ].map( skill ),
		revive: [ 60, 61 ].map( skill ),
		members: [ "Twanski", "YouCifer" ]
	};
	hud.key();
	hud.activate( "ingame-macro:mode:lure", false );
	hud.activate( "ingame-macro:add-skill:7", false );
	hud.activate( "ingame-macro:add-upkeep:20", false );
	hud.activate( "ingame-macro:set-imbue:30", false );
	hud.activate( "ingame-macro:add-party:40", false );
	const views = [
		[ "ingame-macro:tab-party" ],
		[ "ingame-macro:tab-party", "ingame-macro:drop:party-revive" ],
		[ "ingame-macro:tab-party", "ingame-macro:party-member:1", "ingame-macro:add-party:41" ],
		[ "ingame-macro:tab-general" ],
		...[
			"radius",
			"priority",
			"berserk",
			"mode",
			"lure",
			"death",
			"pickup",
			"repair",
			"return-potions",
			"return-idle"
		].map(
			row => [ "ingame-macro:tab-general", "ingame-macro:drop:" + row ]
		),
		...[ "attack", "upkeep", "imbue" ].map( list => [ "ingame-macro:tab-skills", "ingame-macro:list:" + list ] )
	];
	for ( const clicks of views ) {
		for ( const id of clicks ) hud.activate( id, false );
		const drawn = kit();
		hud.paint( drawn, false, offers, HERE );
		const ids = drawn.controls.map( control => control.id );
		assert.ok( ids.length > 5, clicks.join( " " ) + " drew " + ids.length + " controls" );
		const twice = ids.filter( ( id, index ) => ids.indexOf( id ) !== index );
		assert.deepEqual( twice, [], clicks.join( " " ) + " drew an id twice" );
		// Every control is one the window answers.
		for ( const id of ids ) assert.equal( hud.activate( id, false ).handled, true, id );
		// The clicks above may have closed the window or changed the view; open it again.
		if ( !hud.isOpen() ) hud.key();
	}
});
