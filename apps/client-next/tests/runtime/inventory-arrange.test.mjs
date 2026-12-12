/*
===========================================================================

inventory-arrange.test.mjs - tests for inventory-arrange.ts and its buttons

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs), so the tests exercise the same
modules the client ships, not a per-test bundle.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	applyInventoryArrangement,
	decodeInventoryArrangeResult,
	inventoryArrangeRefusal,
	inventoryArrangeRequest,
	OP_INVENTORY_ARRANGE_REQUEST,
	OP_INVENTORY_ARRANGE_RESULT
} = await import( sourceFileUrl( "src/engine/foundation/gameplay/inventory-arrange.ts" ).href );
const { inventoryArrangeButtons, inventoryArrangeMode, INVENTORY_SORT_ID, INVENTORY_STACK_ID } = await import(
	sourceFileUrl( "src/engine/foundation/ui/inventory-arrange-buttons.ts" ).href
);
const { reconcileQuickslotInventory } = await import(
	sourceFileUrl( "src/engine/foundation/gameplay/quickslot-inventory.ts" ).href
);

const POTION = 3630, SWORD = 11459, SLOT_COUNT = 45;

/** A bag row. */
function row( slot, refObjId, quantity = 1 ) {
	return { slot, refObjId, quantity, typeFlags: refObjId === POTION ? 0x09ec : 0x0b2c, name: "item " + refObjId };
}

/** The rows by slot. */
function bag( ...rows ) {
	return new Map( rows.map( item => [ item.slot, item ] ) );
}

/** A done answer for the placements [slot, from, amount]. */
function done( mode, ...placements ) {
	const bytes = [ mode, 1, placements.length ];
	for ( const [slot, from, amount] of placements ) bytes.push( slot, from, amount & 0xff, amount >>> 8 );
	return Uint8Array.from( bytes );
}

test("the request is the mode alone, and the opcodes are the shard's pair", () => {
	assert.equal( OP_INVENTORY_ARRANGE_REQUEST, 0x7fe9 );
	assert.equal( OP_INVENTORY_ARRANGE_RESULT, 0x3fe9 );
	assert.deepEqual( [ ...inventoryArrangeRequest( 1 ) ], [ 1 ] );
	assert.deepEqual( [ ...inventoryArrangeRequest( 2 ) ], [ 2 ] );
});

test("a done answer lists the bag row by row, a refusal carries its line", () => {
	assert.deepEqual( decodeInventoryArrangeResult( done( 2, [ 13, 20, 300 ], [ 14, 13, 1 ] ) ), {
		mode: 2,
		placements: [ { slot: 13, from: 20, quantity: 300 }, { slot: 14, from: 13, quantity: 1 } ]
	} );
	assert.deepEqual( decodeInventoryArrangeResult( done( 1 ) ), { mode: 1, placements: [] } );
	for ( const reason of [ 1, 2, 3, 4 ] ) {
		const result = decodeInventoryArrangeResult( Uint8Array.of( 1, 2, reason ) );
		assert.equal( result.refusal, inventoryArrangeRefusal( reason ) );
		assert.ok( result.refusal.length > 10 );
	}
	// An unknown reason still reads as a refusal.
	assert.equal( inventoryArrangeRefusal( 99 ), inventoryArrangeRefusal( 4 ) );
	assert.equal( new Set( [ 1, 2, 3, 4 ].map( inventoryArrangeRefusal ) ).size, 4 );
});

test("a frame that is not whole is refused", () => {
	for ( const bytes of [ [], [ 1 ], [ 1, 1 ], [ 1, 1, 1 ], [ 1, 1, 1, 13, 13, 5 ], [ 1, 2, 1, 0 ], [ 1, 7, 0 ] ] ) {
		assert.throws(
			() => decodeInventoryArrangeResult( Uint8Array.from( bytes ) ),
			/Invalid inventory arrange result/
		);
	}
});

test("a sort rebuilds the bag from the rows held, keeps equipment and empties unnamed slots", () => {
	const sword = row( 6, SWORD ), before = bag( sword, row( 20, POTION, 30 ), row( 30, SWORD ), row( 44, POTION, 7 ) );
	const applied = applyInventoryArrangement(
		before,
		[ { slot: 13, from: 20, quantity: 30 }, { slot: 14, from: 44, quantity: 7 }, {
			slot: 15,
			from: 30,
			quantity: 1
		} ],
		SLOT_COUNT
	);
	assert.ok( applied );
	assert.deepEqual( [ ...applied.next.keys() ].sort( ( a, b ) => a - b ), [ 6, 13, 14, 15 ] );
	assert.equal( applied.next.get( 6 ), sword );
	assert.deepEqual( applied.next.get( 13 ), { ...row( 20, POTION, 30 ), slot: 13 } );
	assert.deepEqual( applied.next.get( 14 ), { ...row( 44, POTION, 7 ), slot: 14 } );
	assert.equal( applied.next.get( 15 ).refObjId, SWORD );
	// The rows it started from are not written into.
	assert.equal( before.get( 20 ).slot, 20 );
});

test("a stack sets the amounts and drops the rows that were poured away", () => {
	const kept = row( 22, SWORD ),
		before = bag( row( 20, POTION, 30 ), row( 21, POTION, 45 ), kept, row( 30, POTION, 5 ) );
	const applied = applyInventoryArrangement(
		before,
		[ { slot: 20, from: 20, quantity: 50 }, { slot: 21, from: 21, quantity: 30 }, {
			slot: 22,
			from: 22,
			quantity: 1
		} ],
		SLOT_COUNT
	);
	assert.ok( applied );
	assert.equal( applied.next.get( 20 ).quantity, 50 );
	assert.equal( applied.next.get( 21 ).quantity, 30 );
	assert.equal( applied.next.has( 30 ), false );
	// An untouched row stays the very same object, so nothing repaints for it.
	assert.equal( applied.next.get( 22 ), kept );
});

test("an answer that does not fit the rows held cannot be applied", () => {
	const before = bag( row( 6, SWORD ), row( 20, POTION, 30 ), row( 21, POTION, 45 ) );
	const unfit = [
		[ { slot: 13, from: 25, quantity: 1 } ],
		[ { slot: 13, from: 20, quantity: 30 }, { slot: 14, from: 20, quantity: 30 } ],
		[ { slot: 13, from: 20, quantity: 30 }, { slot: 13, from: 21, quantity: 45 } ],
		[ { slot: 13, from: 6, quantity: 1 } ],
		[ { slot: 6, from: 20, quantity: 30 } ],
		[ { slot: 5, from: 20, quantity: 30 } ],
		[ { slot: SLOT_COUNT, from: 20, quantity: 30 } ]
	];
	for ( const placements of unfit ) assert.equal( applyInventoryArrangement( before, placements, SLOT_COUNT ), null );
});

test("hotbar references follow a sort, also through a ring of swaps", () => {
	// 20 -> 13, 13 -> 14, 14 -> 20: every row takes another's slot.
	const before = [ row( 13, 101 ), row( 14, 102 ), row( 20, 103 ) ];
	const applied = applyInventoryArrangement(
		bag( ...before ),
		[ { slot: 13, from: 20, quantity: 1 }, { slot: 14, from: 13, quantity: 1 }, {
			slot: 20,
			from: 14,
			quantity: 1
		} ],
		SLOT_COUNT
	);
	assert.ok( applied );
	const after = [ ...applied.next.values() ];
	const bars = [ { slot: 0, kind: 0x46, payload: 0 }, { slot: 1, kind: 0x46, payload: 1 }, {
		slot: 2,
		kind: 0x46,
		payload: 7
	} ];
	const facts = { inventorySlotCount: SLOT_COUNT, progression: { masteries: [] }, maxHp: 0, maxMp: 0 };
	const next = reconcileQuickslotInventory( bars, before, after, applied.moves, facts );
	// Bar 0 held item 101 (bag slot 13), now on slot 14; bar 1 item 102, now on 20; bar 2 item 103, now on 13.
	assert.deepEqual( next.map( bar => bar.payload + 13 ), [ 14, 20, 13 ] );
	for ( const [index, ref] of [ 101, 102, 103 ].entries() ) {
		assert.equal( after.find( item => item.slot === next[index].payload + 13 ).refObjId, ref );
	}
});

test("a hotbar reference to a stack that was poured away goes to the stack that took it", () => {
	const before = [ row( 20, POTION, 30 ), row( 30, POTION, 5 ) ];
	const applied = applyInventoryArrangement( bag( ...before ), [ { slot: 20, from: 20, quantity: 35 } ], SLOT_COUNT );
	assert.ok( applied );
	const facts = { inventorySlotCount: SLOT_COUNT, progression: { masteries: [] }, maxHp: 0, maxMp: 0 };
	const bars = [ { slot: 4, kind: 0x46, payload: 30 - 13 } ];
	const next = reconcileQuickslotInventory( bars, before, [ ...applied.next.values() ], applied.moves, facts );
	assert.deepEqual( next, [ { slot: 4, kind: 0x46, payload: 20 - 13 } ] );
});

test("the two buttons stand at the left of the title bar, apart, with ids of their own", () => {
	const [stack, sort] = inventoryArrangeButtons( 1212, 422 );
	assert.deepEqual( stack.rect, [ 1226, 432, 16, 16 ] );
	assert.deepEqual( sort.rect, [ 1246, 432, 16, 16 ] );
	assert.ok( stack.rect[0] + stack.rect[2] <= sort.rect[0] );
	assert.deepEqual( [ stack.id, sort.id ], [ INVENTORY_STACK_ID, INVENTORY_SORT_ID ] );
	assert.deepEqual( [ stack.mode, sort.mode ], [ 1, 2 ] );
	for ( const button of [ stack, sort ] ) {
		assert.ok( button.base.endsWith( ".png" ) && button.focus.endsWith( "_focus.png" ) );
		assert.ok( button.press.endsWith( "_press.png" ) && button.help.length > 0 );
	}
	assert.equal( inventoryArrangeMode( INVENTORY_STACK_ID ), 1 );
	assert.equal( inventoryArrangeMode( INVENTORY_SORT_ID ), 2 );
	assert.equal( inventoryArrangeMode( "slot:13" ), 0 );
});

const { createInventory } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/inventory/inventory.ts"
);

/** An empty 45-slot bag and the frames its owner sent. */
function owner() {
	const sent = [];
	const inventory = createInventory( frame => void sent.push( frame ) );
	inventory.bootstrap( { inventorySlotCount: 45, equipmentSlotCount: 13, refItemSnapshot: [], equipItems: [] } );
	return { inventory, sent };
}

test("the owner sends the mode alone and holds the bag until the shard answers", () => {
	const { inventory, sent } = owner();
	inventory.arrange( 2, 1000 );
	assert.deepEqual( sent.map( frame => [ frame.opcode, ...frame.payload ] ), [ [ 0x7fe9, 2 ] ] );
	// A second click while the first is open asks nothing.
	assert.equal( inventory.arrange( 1, 1100 ), null );
	assert.equal( sent.length, 1 );
	assert.equal( inventory.arranged( done( 2 ) ), "" );
	inventory.arrange( 1, 1200 );
	assert.deepEqual( sent.map( frame => frame.payload[0] ), [ 2, 1 ] );
});

test("a refusal frees the bag and is handed on as the line the player reads", () => {
	const { inventory, sent } = owner();
	inventory.arrange( 1, 1000 );
	assert.equal( inventory.arranged( Uint8Array.of( 1, 2, 1 ) ), inventoryArrangeRefusal( 1 ) );
	inventory.arrange( 1, 1100 );
	assert.equal( sent.length, 2 );
});

test("an answer that names rows the bag does not hold leaves it waiting for the next world entry", () => {
	const { inventory } = owner();
	inventory.arrange( 2, 1000 );
	assert.equal( inventory.arranged( done( 2, [ 13, 20, 5 ] ) ), "" );
	assert.throws( () => inventory.arrange( 2, 2000 ), /reconnect to resynchronize/ );
});

test("a request the shard never answers frees the bag without declaring it out of step", () => {
	const { inventory, sent } = owner();
	inventory.arrange( 2, 1000 );
	inventory.step( 20000 );
	inventory.arrange( 2, 21000 );
	assert.equal( sent.length, 2 );
});
