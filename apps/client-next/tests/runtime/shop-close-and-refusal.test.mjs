/*
===========================================================================

shop-close-and-refusal.test.mjs - closing an NPC shop, and the refused quick sell's cursor

Two interface defaults a shard may set for its players, each off = native
(server enterworld/clientcomforts.go, told at world entry):

  - shopCloseKeepsInventory: Escape, or the shop window's own close
    control, closes the NPC shop and ends the talk, and leaves the
    inventory; a second Escape closes that. Natively one Escape closes
    both (CGInterface_CloseWindowByClass, 53D480).
  - refusalCursor: a quick sell the client refuses asks the platform to
    turn the cursor red for a moment. Natively nothing happens at the
    cursor.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { uiFixture } from "../helpers/ui-fixture.mjs";

const MERCHANT = 17;
const PLAIN_SLOT = 13;
const RARE_SLOT = 14;

/*
================
shopFixture

A UI with the NPC shop open beside the inventory, on a shard with the
given switches. sent collects the gameplay commands, flashes counts the
cursor requests, and draw advances one step.
================
*/
function shopFixture( switches = {} ) {
	const sent = [];
	let flashes = 0;
	const f = uiFixture(
		command => sent.push( command.command ),
		undefined,
		undefined,
		undefined,
		undefined,
		undefined,
		undefined,
		{ flashCursorRefused: () => flashes++ }
	);
	const game = f.state.gameplay;
	Object.assign( game, switches, {
		target: MERCHANT,
		targetCapabilities: 1,
		inventorySlotCount: 45,
		equipmentSlotCount: 13,
		progression: { gold: "100000", masteries: [] },
		inventory: [
			{ slot: PLAIN_SLOT, refObjId: 900, name: "Staff", quantity: 1, typeFlags: 0x0c },
			{
				slot: RARE_SLOT,
				refObjId: 901,
				name: "Rare Staff",
				quantity: 1,
				typeFlags: 0x0c,
				tooltip: { fields: { rarity: 2 } }
			}
		]
	} );
	f.state.entities.push( { ...f.state.entities[0], gid: MERCHANT, kind: "npc", name: "Merchant" } );
	let now = 0;
	const draw = () => f.ui.step( f.state, now += 100 );
	draw();
	f.ui.event( { kind: "activate", id: "shop-open" } );
	draw();
	game.shop = {
		npc: MERCHANT,
		name: "Merchant",
		offers: [ { tab: 0, slot: 0, refObjId: 900, name: "Staff", price: "100", maxStack: 1, purchaseLimit: 5 } ],
		saleQuotes: [
			{ slot: PLAIN_SLOT, refObjId: 900, quantity: 1, price: "20" },
			{ slot: RARE_SLOT, refObjId: 901, quantity: 1, price: "20" }
		]
	};
	game.shopCompletionRevision = 1;
	draw();
	sent.length = 0;
	/*
	================
	shown

	Which of the two windows the last presented frame holds.
	================
	*/
	function shown() {
		const ids = f.presented().controls.map( control => control.id );
		return { shop: ids.includes( "shop-offer:0" ), bag: ids.includes( "slot:" + PLAIN_SLOT ) };
	}
	/*
	================
	released

	The server's answer to npc-close: the talk is over and the target free.
	================
	*/
	function released() {
		game.target = 0;
		game.shop = undefined;
		draw();
	}
	/*
	================
	closedAll

	Whether the last window closed with nothing left open. The fixture
	presents no frame for an empty world HUD, so the close sound setPanel
	plays for an empty panel is the sign.
	================
	*/
	function closedAll() {
		return f.sounds.at( -1 ) === "close";
	}
	return { f, sent, draw, shown, closedAll, released, flashes: () => flashes };
}

test("native: one Escape ends the NPC talk and closes the shop and the inventory together", () => {
	const s = shopFixture();
	try {
		assert.deepEqual( s.shown(), { shop: true, bag: true } );
		s.f.ui.event( { kind: "key", code: "Escape" } );
		s.draw();
		assert.deepEqual( s.sent, [ { kind: "npc-close" } ] );
		assert.equal( s.closedAll(), true );
	} finally {
		s.f.dispose();
	}
});

test("the shard's switch: Escape closes the shop and ends the talk, a second Escape closes the inventory", () => {
	const s = shopFixture( { shopCloseKeepsInventory: true } );
	try {
		s.f.ui.event( { kind: "key", code: "Escape" } );
		s.draw();
		assert.deepEqual(
			s.sent,
			[ { kind: "npc-close" } ],
			"the talk ends on the first Escape, so the player can walk"
		);
		assert.deepEqual( s.shown(), { shop: false, bag: true } );
		assert.equal( s.closedAll(), false );
		s.released();
		assert.deepEqual( s.shown(), { shop: false, bag: true }, "the inventory stays when the server lets go" );
		s.f.ui.event( { kind: "key", code: "Escape" } );
		s.draw();
		assert.equal( s.closedAll(), true );
		assert.deepEqual( s.sent, [ { kind: "npc-close" } ], "the second Escape sends nothing" );
	} finally {
		s.f.dispose();
	}
});

test("the shard's switch: the inventory's own close control still closes both", () => {
	const s = shopFixture( { shopCloseKeepsInventory: true } );
	try {
		s.f.ui.event( { kind: "activate", id: "companion-close" } );
		s.draw();
		assert.deepEqual( s.sent, [ { kind: "npc-close" } ] );
		assert.equal( s.closedAll(), true );
	} finally {
		s.f.dispose();
	}
});

test("a refused quick sell asks for the red cursor only on a shard that says so", () => {
	for ( const refusalCursor of [ false, true ] ) {
		const s = shopFixture( refusalCursor ? { refusalCursor } : {} );
		try {
			s.f.ui.event( { kind: "activate", id: "slot:" + RARE_SLOT, ctrl: true } );
			s.draw();
			assert.equal( s.sent.length, 0, "the rare item is not sold" );
			assert.equal( s.flashes(), refusalCursor ? 1 : 0 );
			// A sale that goes through never asks for it.
			s.f.ui.event( { kind: "activate", id: "slot:" + PLAIN_SLOT, ctrl: true } );
			s.draw();
			assert.deepEqual( s.sent.pop(), { kind: "shop-sell", slot: PLAIN_SLOT, quantity: 1 } );
			assert.equal( s.flashes(), refusalCursor ? 1 : 0 );
		} finally {
			s.f.dispose();
		}
	}
});
