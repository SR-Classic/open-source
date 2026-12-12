/*
===========================================================================

exchange-click-shortcuts.test.mjs - Ctrl/right/double-click stages into an exchange

Port-only, not native: with the Experimental
"Exchange click shortcuts" row on (the default), Ctrl+click, right-click
and double-click on a bag item stage it into the open exchange through the
same path as the native drag-and-drop: the item goes on the table at once,
a stack as a whole. Row off, a closed exchange or a locked offer leaves
every gesture's old meaning.

A stack is divided before the exchange, never inside it: no gesture asks how
much of a stack to offer, and Shift+click
opens no divide box while an exchange is open.

===========================================================================
*/
import { test } from "node:test";
import assert from "node:assert/strict";
import { uiFixture } from "../helpers/ui-fixture.mjs";
import { defined } from "../helpers/defined.mjs";

// An etc stack (TypeID 3/3/1/1, so 0x6c in the split mask) and a single.
const STACK = {
	slot: 20,
	refObjId: 421,
	typeFlags: 0x8ec,
	quantity: 10,
	name: "Bolt",
	plus: 0,
	durability: 0,
	variance: "0",
	magic: []
};
const SINGLE = {
	slot: 21,
	refObjId: 422,
	typeFlags: 0x8ec,
	quantity: 1,
	name: "Arrow",
	plus: 0,
	durability: 0,
	variance: "0",
	magic: []
};

/*
================
commands
================
*/
function commands( sent ) {
	return sent.filter( m => m.kind === "gameplay" ).map( m => m.command );
}

/*
================
exchangeFixture

The bag and the exchange open together, as they do in the world: the
exchange forces the Inventory panel (69FBB0).
================
*/
function exchangeFixture( t, { open = true, locked = false, items = [ STACK, SINGLE ] } = {} ) {
	const sent = [];
	const f = uiFixture( m => sent.push( m ) );
	t.after( () => f.dispose() );
	Object.assign( f.state.gameplay, {
		inventory: items,
		inventorySlotCount: 45,
		equipmentSlotCount: 13,
		inventoryPending: false,
		exchange: {
			open,
			partner: 2,
			own: [],
			theirs: [],
			ownGold: 0,
			theirGold: 0,
			ownLocked: locked,
			theirLocked: false,
			approved: false,
			requesting: false
		}
	} );
	let now = 1000, last = null;
	const step = () => {
		for ( let i = 0; i < 20; i++ ) last = f.ui.step( f.state, now += 50 ) ?? last;
		return defined( last );
	};
	step();
	f.ui.event( { kind: "activate", id: "open-window:Inventory" } );
	step();
	return { f, sent, step };
}

test("Ctrl+click stages a single bag item at once", t => {
	const { f, sent, step } = exchangeFixture( t );
	f.ui.event( { kind: "activate", id: "slot:" + SINGLE.slot, ctrl: true } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "exchange-put", slot: SINGLE.slot } ] );
});

test("Ctrl+click stages a stack whole, without asking how much", t => {
	const { f, sent, step } = exchangeFixture( t );
	f.ui.event( { kind: "activate", id: "slot:" + STACK.slot, ctrl: true } );
	const scene = step();
	assert.deepEqual( commands( sent ), [ { kind: "exchange-put", slot: STACK.slot } ] );
	assert.equal( scene.controls.some( c => c.id === "split-amount" ), false, "no count box opened" );
});

test("Shift+click opens no divide box while an exchange is open", t => {
	const { f, sent, step } = exchangeFixture( t );
	f.ui.event( { kind: "activate", id: "slot:" + STACK.slot, shift: true } );
	const scene = step();
	assert.equal( scene.controls.some( c => c.id === "split-amount" ), false );
	assert.deepEqual( commands( sent ), [] );
});

test("Shift+click still divides a stack outside an exchange", t => {
	const { f, sent, step } = exchangeFixture( t, { open: false } );
	f.ui.event( { kind: "activate", id: "slot:" + STACK.slot, shift: true } );
	const scene = step();
	assert.ok( scene.controls.some( c => c.id === "split-amount" ), "the divide box opened" );
	assert.deepEqual( commands( sent ), [] );
});

test("right-click and double-click stage like a drop does", t => {
	const { f, sent, step } = exchangeFixture( t );
	f.ui.event( { kind: "right-activate", id: "slot:" + SINGLE.slot } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "exchange-put", slot: SINGLE.slot } ] );
	f.ui.event( { kind: "double-activate", id: "slot:" + SINGLE.slot } );
	step();
	assert.deepEqual( commands( sent ), [
		{ kind: "exchange-put", slot: SINGLE.slot },
		{ kind: "exchange-put", slot: SINGLE.slot }
	] );
	f.ui.event( { kind: "right-activate", id: "slot:" + STACK.slot } );
	step();
	assert.deepEqual( commands( sent ).at( -1 ), { kind: "exchange-put", slot: STACK.slot } );
	assert.equal( commands( sent ).length, 3, "the stack went on the table whole" );
});

test("a drop on the table takes the same path, a stack whole", t => {
	const { f, sent, step } = exchangeFixture( t );
	const target = defined( step().controls.find( c => c.id === "exchange-my:0" ) ),
		x = target.rect[0] + 5,
		y = target.rect[1] + 5;
	f.ui.event( { kind: "drag", id: "slot:" + SINGLE.slot, dx: 5, dy: 5 } );
	f.ui.event( { kind: "drag-end", id: "slot:" + SINGLE.slot, x, y } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "exchange-put", slot: SINGLE.slot } ] );
	f.ui.event( { kind: "drag", id: "slot:" + STACK.slot, dx: 5, dy: 5 } );
	f.ui.event( { kind: "drag-end", id: "slot:" + STACK.slot, x, y } );
	const scene = step();
	assert.deepEqual( commands( sent ).at( -1 ), { kind: "exchange-put", slot: STACK.slot } );
	assert.equal( commands( sent ).length, 2 );
	assert.equal( scene.controls.some( c => c.id === "split-amount" ), false, "no count box opened" );
});

test("with the row off the gestures keep their old meanings", t => {
	const { f, sent, step } = exchangeFixture( t );
	f.ui.event( /** @type {any} */ ({ kind: "experimental-preferences", value: { exchangeClickShortcuts: false } }) );
	step();
	f.ui.event( { kind: "activate", id: "slot:" + SINGLE.slot, ctrl: true } );
	step();
	assert.deepEqual( commands( sent ), [], "Ctrl+click staged with the row off" );
	f.ui.event( { kind: "right-activate", id: "slot:" + SINGLE.slot } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "item-use", slot: SINGLE.slot } ] );
	sent.length = 0;
	f.ui.event( { kind: "double-activate", id: "slot:" + SINGLE.slot } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "item-use", slot: SINGLE.slot } ] );
});

test("outside an exchange the gestures do nothing new", t => {
	const { f, sent, step } = exchangeFixture( t, { open: false } );
	f.ui.event( { kind: "activate", id: "slot:" + SINGLE.slot, ctrl: true } );
	step();
	assert.deepEqual( commands( sent ), [] );
	f.ui.event( { kind: "right-activate", id: "slot:" + SINGLE.slot } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "item-use", slot: SINGLE.slot } ] );
	sent.length = 0;
	f.ui.event( { kind: "double-activate", id: "slot:" + STACK.slot } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "item-use", slot: STACK.slot } ] );
});

test("a locked offer stages nothing and the gestures keep their old meanings", t => {
	const { f, sent, step } = exchangeFixture( t, { locked: true } );
	f.ui.event( { kind: "activate", id: "slot:" + SINGLE.slot, ctrl: true } );
	step();
	assert.deepEqual( commands( sent ), [] );
	f.ui.event( { kind: "right-activate", id: "slot:" + SINGLE.slot } );
	step();
	assert.deepEqual( commands( sent ), [ { kind: "item-use", slot: SINGLE.slot } ] );
});
