/*
===========================================================================

worldMapInfoBeyondNative.test.mjs - when a build publishes its map pages

The M window's page table is published only by a build that goes beyond the
native one, so a native build's output stays what it was.

===========================================================================
*/
import assert from "node:assert/strict";
import test from "node:test";

import { worldMapInfoBeyondNative } from "../../build/shared/textResources.mjs";

/*
================
row

A 19-cell table row: id, kind and the region box, the rest filler.
================
*/
function row( id, kind, box ) {
	const cells = Array.from( { length: 19 }, () => "0" );
	cells[0] = String( id );
	cells[1] = String( kind );
	box.forEach( ( cell, i ) => {
		cells[10 + i] = String( cell );
	} );
	return cells;
}

const NATIVE = [
	row( 0, 0, [ 66, 113, 177, 82 ] ),
	row( 1, 1, [ 166, 99, 170, 96 ] ),
	row( 1001, 1, [ 69, 71, 74, 67 ] )
];

test("the native table is not published", () => {
	assert.equal( worldMapInfoBeyondNative( NATIVE ), false );
	assert.equal( worldMapInfoBeyondNative( [] ), false );
});

test("a page of the build's own or a wider overview is published", () => {
	assert.equal( worldMapInfoBeyondNative( [ ...NATIVE, row( 18, 1, [ 101, 80, 120, 66 ] ) ] ), true );
	assert.equal( worldMapInfoBeyondNative( [ row( 0, 0, [ 46, 113, 177, 70 ] ), ...NATIVE.slice( 1 ) ] ), true );
});
