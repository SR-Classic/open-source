/*
===========================================================================

ingame-macro-gameplay.test.mjs - the Ingame Macro's hooks in the worker

Port-only (SRO_SR_CLASSIC_INGAME_MACRO). With the setting off the server's
menu lists no macro entry, and the worker then asks for no macro whatever
a client wants: that is the native game. With the entry listed, the
player's word asks the shard, the shard's yes starts the macro and its no
does not; the shard may stop a running one, and the macro ends with the
world it was started in.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";

const { createGameplay } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts"
);
const { defaultIngameMacroSettings } = await import( "../../src/engine/foundation/gameplay/ingame-macro.ts" );
const { OP_CLASSIC_MENU } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/classic-menu/classic-menu.ts"
);
const { createIngameMacroPermission, INGAME_MACRO_ANSWER_MS, OP_INGAME_MACRO_REQUEST, OP_INGAME_MACRO_STATE } =
	await import(
		"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/permission.ts"
	);

const SETTINGS = defaultIngameMacroSettings();
const START = /** @type {const} */ ({ kind: "ingame-macro", operation: "start", settings: SETTINGS });
const STOP = /** @type {const} */ ({ kind: "ingame-macro", operation: "stop" });
const rules = { id: 2, title: "Server Rules", icon: "icon/srclassicmenu/rules.ddj", kind: "page" };
const macro = { id: 9, title: "Ingame Macro", icon: "icon/srclassicmenu/macro.ddj", kind: "macro" };
const local = /** @type {any} */ ({ gid: 1, kind: "local-player", regionId: 1, x: 0, y: 0, z: 0, heading: 0 });
const NO_AREA = "The Ingame Macro is not allowed in this area.";

/** @returns {any} */
function json( opcode, value ) {
	return { opcode, payload: new TextEncoder().encode( JSON.stringify( value ) ) };
}

/** The shard's 0x3FE7. */
function state( running, reason = "" ) {
	return json( OP_INGAME_MACRO_STATE, { version: 1, running, reason } );
}

/** A world entered by one player whose menu lists the given entries, and the frames he sent. */
function entered( entries ) {
	/** @type {any[]} */
	const sent = [];
	const game = createGameplay( frame => void sent.push( frame ) );
	game.bootstrap( { academyMember: false } );
	game.seed( local );
	game.receive( json( OP_CLASSIC_MENU, { version: 1, entries } ), 0 );
	return { game, sent };
}

/** The words the player sent to the shard about his macro. */
function words( sent ) {
	return sent.filter( frame => frame.opcode === OP_INGAME_MACRO_REQUEST ).map( frame => frame.payload[0] );
}

test("without a macro entry in the menu nothing is asked and no macro starts: the native game", () => {
	const { game, sent } = entered( [ rules ] );
	game.command( START, 1000, undefined, local );
	assert.deepEqual( words( sent ), [] );
	assert.equal( defined( game.take(), "the view" ).ingameMacro, undefined );
	assert.equal( game.ingameMacroDue( 2000 ), false );
});

test("the player's word asks the shard, and the macro starts only with its yes", () => {
	const { game, sent } = entered( [ rules, macro ] );
	game.command( START, 1000, undefined, local );
	assert.deepEqual( words( sent ), [ 1 ] );
	// Asked, not answered: nothing runs yet.
	assert.equal( game.ingameMacroDue( 1000 ), false );
	assert.equal( defined( game.take(), "the view" ).ingameMacro, undefined );
	game.receive( state( true ), 1100 );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: true } );
	assert.equal( game.ingameMacroDue( 1100 ), true );
	// His stop ends it and tells the shard.
	game.command( STOP, 2000, undefined, local );
	assert.deepEqual( words( sent ), [ 1, 0 ] );
	assert.equal( defined( game.take(), "the view" ).ingameMacro, undefined );
	assert.equal( game.ingameMacroDue( 3000 ), false );
});

test("the shard's no starts nothing and its reason is shown until the player asks again", () => {
	const { game } = entered( [ rules, macro ] );
	game.command( START, 1000, undefined, local );
	game.receive( state( false, NO_AREA ), 1100 );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: false, notice: NO_AREA } );
	assert.equal( game.ingameMacroDue( 1200 ), false );
	// Asking again takes the notice away; a yes then starts the macro.
	game.command( START, 2000, undefined, local );
	assert.equal( defined( game.take(), "the view" ).ingameMacro, undefined );
	game.receive( state( true ), 2100 );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: true } );
});

test("the shard stops a running macro and says why", () => {
	const { game } = entered( [ rules, macro ] );
	game.command( START, 1000, undefined, local );
	game.receive( state( true ), 1100 );
	game.take();
	game.receive( state( false, NO_AREA ), 5000 );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: false, notice: NO_AREA } );
	assert.equal( game.ingameMacroDue( 6000 ), false );
});

test("a yes nobody asked for, and one that comes too late, start nothing", () => {
	const { game } = entered( [ rules, macro ] );
	game.receive( state( true ), 1000 );
	assert.equal( game.ingameMacroDue( 1000 ), false );
	game.command( START, 2000, undefined, local );
	game.receive( state( true ), 2000 + INGAME_MACRO_ANSWER_MS + 1 );
	assert.equal( game.ingameMacroDue( 2000 + INGAME_MACRO_ANSWER_MS + 1 ), false );
});

test("the macro ends with the world it was started in", () => {
	const { game } = entered( [ rules, macro ] );
	game.command( START, 1000, undefined, local );
	game.receive( state( true ), 1100 );
	assert.equal( game.ingameMacroDue( 1100 ), true );
	// A teleport enters the world again.
	game.bootstrap( { academyMember: false } );
	game.seed( { ...local, regionId: 2 } );
	assert.equal( game.ingameMacroDue( 2000 ), false );
	assert.equal( defined( game.take(), "the view" ).ingameMacro, undefined );
});

test("a click of the player's own pauses a running macro for three seconds and ends nothing", () => {
	const { game, sent } = entered( [ rules, macro ] );
	assert.equal( game.ingameMacroPause( 500 ), false );
	assert.deepEqual( words( sent ), [] );
	game.command( START, 1000, undefined, local );
	game.receive( state( true ), 1100 );
	assert.equal( game.ingameMacroDue( 1100 ), true );
	assert.equal( game.ingameMacroPause( 1200 ), true );
	// The shard is told nothing: the macro still runs.
	assert.deepEqual( words( sent ), [ 1 ] );
	assert.equal( game.ingameMacroDue( 4199 ), false );
	assert.equal( game.ingameMacroDue( 4200 ), true );
	assert.equal( defined( game.take(), "the view" ).ingameMacro?.running, true );
});

test("settings handed to the worker are checked again, and only a running macro takes new ones", () => {
	const { game, sent } = entered( [ rules, macro ] );
	// New settings ask for nothing and start nothing.
	game.command( { kind: "ingame-macro", operation: "settings", settings: SETTINGS }, 1000, undefined, local );
	assert.deepEqual( words( sent ), [] );
	// Malformed settings still ask, and the yes starts a macro on the checked values.
	game.command(
		/** @type {any} */ ({ kind: "ingame-macro", operation: "start", settings: { radius: "far", sequence: "all" } }),
		2000,
		undefined,
		local
	);
	game.receive( state( true ), 2100 );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: true } );
});

test("a malformed answer of the shard is a protocol error", () => {
	const permission = createIngameMacroPermission();
	const frame = value => json( OP_INGAME_MACRO_STATE, value );
	for (
		const bad of [
			{ version: 2, running: true, reason: "" },
			{ version: 1, running: "yes", reason: "" },
			{ version: 1, running: true },
			{ version: 1, running: false, reason: "x".repeat( 500 ) },
			[ 1 ]
		]
	) assert.throws( () => permission.receive( frame( bad ), 0 ), /ingame macro/ );
	assert.throws(
		() => permission.receive( { opcode: OP_INGAME_MACRO_STATE, payload: Uint8Array.of( 0xff, 0xfe ) }, 0 ),
		/ingame macro/
	);
	// Another opcode is not its frame.
	assert.equal( permission.receive( { opcode: 0x3fe0, payload: new Uint8Array( 0 ) }, 0 ), null );
});
