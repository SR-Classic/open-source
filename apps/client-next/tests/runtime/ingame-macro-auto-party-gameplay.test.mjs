/*
===========================================================================

ingame-macro-auto-party-gameplay.test.mjs - Auto Party's hooks in the worker

Port-only (SRO_SR_CLASSIC_INGAME_MACRO). On a shard whose menu lists no
macro Auto Party never looks, whatever a client hands over: that is the
native game. With the entry listed, the settings the window hands over
are published back, a look gives the game's own party commands, and a
hand's second invitation of the same player waits.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";

const { createGameplay } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts"
);
const { defaultIngameMacroAutoParty } = await import(
	"../../src/engine/foundation/gameplay/ingame-macro-auto-party.ts"
);
const { OP_CLASSIC_MENU } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/classic-menu/classic-menu.ts"
);

const { defaultPotionPlan } = await import( "../../src/engine/foundation/gameplay/potion-plan.ts" );

const OP_PARTY_MATCH_REGISTER = 0x76ff;
const rules = { id: 2, title: "Server Rules", icon: "icon/srclassicmenu/rules.ddj", kind: "page" };
const macro = { id: 9, title: "Ingame Macro", icon: "icon/srclassicmenu/macro.ddj", kind: "macro" };
const local = /** @type {any} */ ({ gid: 1, kind: "local-player", regionId: 1, x: 0, y: 0, z: 0, heading: 0 });

/**
 * The window's word with Auto Party on and what a test changes.
 * @param {Record<string, unknown>} [changes]
 * @returns {any}
 */
function word( changes = {} ) {
	return {
		kind: "ingame-macro",
		operation: "auto-party",
		autoParty: { ...defaultIngameMacroAutoParty(), on: true, ...changes }
	};
}

/** A world entered by one player whose menu lists the given entries, and the frames he sent. */
function entered( entries ) {
	/** @type {any[]} */
	const sent = [];
	const game = createGameplay( frame => void sent.push( frame ) );
	game.bootstrap( { academyMember: false } );
	game.seed( local );
	game.receive(
		{ opcode: OP_CLASSIC_MENU, payload: new TextEncoder().encode( JSON.stringify( { version: 1, entries } ) ) },
		0
	);
	return { game, sent };
}

test("without a macro entry in the menu Auto Party never looks: the native game", () => {
	const { game, sent } = entered( [ rules ] );
	game.command( word( { listing: true } ), 1000, undefined, local );
	assert.equal( game.autoPartyDue( 10000 ), false );
	assert.deepEqual( sent, [] );
});

test("the settings handed over are published back, and turning it off ends the looks", () => {
	const { game } = entered( [ rules, macro ] );
	assert.equal( game.autoPartyDue( 1000 ), false );
	game.command( word(), 1000, undefined, local );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: false, autoParty: true } );
	assert.equal( game.autoPartyDue( 1000 ), true );
	// Alone, with nothing asked of it, a look gives no command.
	assert.equal( game.autoPartyOrder( 1000, [], local ), null );
	assert.equal( game.autoPartyDue( 2000 ), false );
	assert.equal( game.autoPartyDue( 6000 ), true );
	game.command( word( { on: false } ), 7000, undefined, local );
	assert.equal( defined( game.take(), "the view" ).ingameMacro, undefined );
	assert.equal( game.autoPartyDue( 20000 ), false );
});

test("a character below the level the game's party matching asks for puts up no entry", () => {
	const { game, sent } = entered( [ rules, macro ] );
	game.command( word( { listing: true, title: "Cave" } ), 1000, undefined, local );
	assert.equal( game.autoPartyOrder( 1000, [], local ), null );
	assert.deepEqual( sent.filter( frame => frame.opcode === OP_PARTY_MATCH_REGISTER ), [] );
});

test("with Auto Party on, a hand's second invitation of the same player waits fifteen seconds", () => {
	const { game } = entered( [ rules, macro ] );
	// Off, nothing waits.
	game.autoPartyInvited( "Anna", 0 );
	assert.equal( game.autoPartyHolds( "Anna", 1000 ), false );
	game.command( word(), 1000, undefined, local );
	assert.equal( game.autoPartyHolds( "Anna", 1000 ), false );
	game.autoPartyInvited( "Anna", 1000 );
	assert.equal( game.autoPartyHolds( "Anna", 5000 ), true );
	assert.equal( game.autoPartyHolds( "Bob", 5000 ), false );
	assert.equal( game.autoPartyHolds( "Anna", 16000 ), false );
});

test("the potion plan is held only on a shard that offers the macro, and published back", () => {
	const plan = /** @type {any} */ ({
		kind: "ingame-macro",
		operation: "potions",
		potions: defaultPotionPlan(),
		maxima: [ { gid: 5, maxHp: 100 }, { gid: 6, maxHp: -1 } ]
	});
	const native = entered( [ rules ] );
	native.game.command( plan, 1000, undefined, local );
	assert.equal( defined( native.game.take(), "the view" ).ingameMacro, undefined );
	const { game, sent } = entered( [ rules, macro ] );
	game.command( plan, 1000, undefined, local );
	assert.deepEqual( defined( game.take(), "the view" ).ingameMacro, { running: false, potions: true } );
	// Handing it over uses nothing by itself.
	assert.deepEqual( sent, [] );
});
