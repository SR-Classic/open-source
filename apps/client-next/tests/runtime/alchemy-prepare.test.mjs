/*
===========================================================================

alchemy-prepare.test.mjs - the window while the server holds a fuse

The charge effect plays its sheet at the success sheet's pace and fades
from cell to cell; the fuse button keeps its plate for the whole wait.

===========================================================================
*/

import assert from "node:assert/strict";
import test from "node:test";
import "../helpers/native-source-loader.mjs";

const { ALCHEMY_EFFECT_FRAME_MS, alchemyFuseFace, alchemyPrepareLayers, createAlchemyPrepare } = await import(
	"../../src/engine/foundation/ui/alchemy-result.ts"
);

const FIRST_CELL = [ 0, 0, 0.25, 0.25 ];
const SECOND_CELL = [ 0.25, 0, 0.25, 0.25 ];
const LAST_CELL = [ 0.75, 0.75, 0.25, 0.25 ];

/*
================
brightest

The cell that shows most at a moment of a charge.
================
*/
function brightest( elapsedMs, chargeMs ) {
	return alchemyPrepareLayers( elapsedMs, chargeMs ).reduce( ( a, b ) => b.alpha > a.alpha ? b : a ).cell.join();
}

test("the prepare sheet starts on its first cell and rests on its last one until the answer", () => {
	assert.deepEqual( alchemyPrepareLayers( 0, 2000 ), [ { cell: FIRST_CELL, alpha: 1 } ] );
	assert.deepEqual( alchemyPrepareLayers( 2000, 2000 ), [ { cell: LAST_CELL, alpha: 1 } ] );
	assert.deepEqual( alchemyPrepareLayers( 2300, 2000 ), [ { cell: LAST_CELL, alpha: 1 } ] );
	assert.deepEqual( alchemyPrepareLayers( -1, 2000 ), [] );
	assert.deepEqual( alchemyPrepareLayers( 10, 0 ), [] );
});

test("no prepare cell stays longer than a cell of the success sheet, whatever the charge lasts", () => {
	for ( const chargeMs of [ 300, 800, 801, 2000, 5000 ] ) {
		let since = 0, shown = brightest( 0, chargeMs );
		// The last cell may rest, so the run ends where it comes up.
		for ( let ms = 1; ms < chargeMs - ALCHEMY_EFFECT_FRAME_MS; ms++ ) {
			const cell = brightest( ms, chargeMs );
			if ( cell === shown ) {
				assert.ok( ms - since <= ALCHEMY_EFFECT_FRAME_MS, `${chargeMs} ms charge rests at ${ms}` );
				continue;
			}
			since = ms;
			shown = cell;
		}
	}
});

test("two neighbouring cells fade into each other and together add the light of one", () => {
	const [going, coming] = alchemyPrepareLayers( 2000 / 48 / 4, 2000 );
	assert.deepEqual( going.cell, FIRST_CELL );
	assert.deepEqual( coming.cell, SECOND_CELL );
	assert.ok( Math.abs( going.alpha - 0.75 ) < 1e-9 );
	for ( let ms = 0; ms <= 2100; ms += 7 ) {
		const layers = alchemyPrepareLayers( ms, 2000 );
		assert.ok( layers.length <= 2 );
		assert.ok( Math.abs( layers.reduce( ( sum, layer ) => sum + layer.alpha, 0 ) - 1 ) < 1e-9 );
	}
	// A pass that ends runs into the next one: the last cell fades to the first.
	const [last, first] = alchemyPrepareLayers( 2000 * 15.5 / 48, 2000 );
	assert.deepEqual( last.cell, LAST_CELL );
	assert.deepEqual( first.cell, FIRST_CELL );
});

test("the charge starts on the presenter's clock when a held fuse is published and ends with it", () => {
	const prepare = createAlchemyPrepare();
	assert.equal( prepare.observe( null, 50 ), false );
	assert.deepEqual( prepare.layers( 50 ), [] );
	assert.equal( prepare.observe( 2000, 1000 ), true );
	assert.equal( prepare.observe( 2000, 1500 ), true );
	assert.deepEqual( prepare.layers( 1500 ), alchemyPrepareLayers( 500, 2000 ) );
	// The frame that ends the charge is drawn once more, without the effect.
	assert.equal( prepare.observe( null, 1600 ), true );
	assert.deepEqual( prepare.layers( 1600 ), [] );
	assert.equal( prepare.observe( null, 1700 ), false );
});

test("on a shard that holds fuses the button keeps its plate for the whole wait", () => {
	const prepare = createAlchemyPrepare();
	assert.equal( prepare.holdsFuses(), false );
	prepare.observe( 2000, 0 );
	prepare.observe( null, 2000 );
	assert.equal( prepare.holdsFuses(), true );
	assert.equal( alchemyFuseFace( undefined, true ), "fuse" );
	assert.equal( alchemyFuseFace( { pending: false }, true ), "fuse" );
	assert.equal( alchemyFuseFace( { pending: true }, true ), "bare" );
	assert.equal( alchemyFuseFace( { pending: true, cancellable: true }, true ), "cancel" );
	assert.equal( alchemyFuseFace( { pending: true, cancellable: false }, true ), "bare" );
	// Native: a shard that answers at once never sees the plate alone.
	assert.equal( alchemyFuseFace( { pending: true }, false ), "fuse" );
});
