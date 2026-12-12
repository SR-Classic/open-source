/*
===========================================================================

exchange-approve.test.mjs - the exchange confirm button's caption (#2276)

Native CIFExchange_SetConfirmMode (6B21B0) swaps the confirm button's
caption to UIIT_CTL_ACKNOWLEDGMENT ("Approve"). It is called with 1 by
the handler of the lock answer (0xB095 code 1, 0x75B450), so the caption
changes once this side's offer is locked: the first press reads Confirm,
the second Approve. The approve answer (0xB34A, 0x75B4B0) does not touch
the caption.

A locked side is also marked in the window (foundation/ui/exchange-lock.ts):
the lock handlers flag the side's twelve slots (own 6B21B0, partner 6B2120
on 0x37CF). The mark is display only; the slots keep their controls.

===========================================================================
*/
import { test } from "node:test";
import assert from "node:assert/strict";
import { uiFixture } from "../helpers/ui-fixture.mjs";
import { defined } from "../helpers/defined.mjs";

/*
================
exchangeFixture

The exchange open against an empty table, ready to read its controls.
================
*/
function exchangeFixture( t ) {
	const f = uiFixture();
	t.after( () => f.dispose() );
	Object.assign( f.state.gameplay, {
		inventory: [],
		inventorySlotCount: 45,
		equipmentSlotCount: 13,
		inventoryPending: false,
		exchange: {
			open: true,
			partner: 2,
			own: [],
			theirs: [],
			ownGold: 0,
			theirGold: 0,
			ownLocked: false,
			theirLocked: false,
			approved: false,
			requesting: false
		}
	} );
	let now = 1000, last = null;
	/*
	================
	step
	================
	*/
	const step = () => {
		for ( let i = 0; i < 20; i++ ) last = f.ui.step( f.state, now += 50 ) ?? last;
		return defined( last );
	};
	step();
	f.ui.event( { kind: "activate", id: "open-window:Inventory" } );
	step();
	/*
	================
	confirm
	================
	*/
	const confirm = () => defined( step().controls.find( c => c.id === "exchange-confirm" ) );
	return { f, confirm, step };
}

test("the confirm button reads Approve once this side's offer is locked", t => {
	const { f, confirm } = exchangeFixture( t );
	assert.equal( confirm().label, "Confirm" );
	assert.equal( confirm().disabled, false );
	f.state.gameplay.exchange.ownLocked = true;
	assert.equal( confirm().label, "Approve", "the lock swaps the caption" );
	assert.equal( confirm().disabled, true, "and waits for the partner's lock" );
	f.state.gameplay.exchange.theirLocked = true;
	assert.equal( confirm().label, "Approve" );
	assert.equal( confirm().disabled, false, "both locked: this side may approve" );
	f.state.gameplay.exchange.approved = true;
	assert.equal( confirm().label, "Approve" );
	assert.equal( confirm().disabled, true );
});

test("a locked side is marked and keeps its slot controls", t => {
	const { f, step } = exchangeFixture( t );
	/*
	================
	marks

	The untextured quads the exchange lock mark adds: none while no side
	is locked.
	================
	*/
	const marks = () => {
		step();
		return defined( f.scenes.at( -1 ) ).quads.filter( q => q.texture === "" && q.color[3] > 0 && q.color[3] < 1 )
			.length;
	};
	/*
	================
	slots
	================
	*/
	const slots = () => step().controls.filter( c => /^exchange-(my|their):/.test( c.id ) ).length;
	const open = marks(), controls = slots();
	f.state.gameplay.exchange.theirLocked = true;
	const partner = marks();
	assert.ok( partner > open, "the partner's lock draws its mark" );
	f.state.gameplay.exchange.ownLocked = true;
	assert.equal( marks() - partner, partner - open, "the own lock draws the same mark once more" );
	assert.equal( slots(), controls, "the marked slots keep their controls (tooltips still work)" );
});
