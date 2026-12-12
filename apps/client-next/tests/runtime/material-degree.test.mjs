/*
===========================================================================

material-degree.test.mjs - tests for material-degree.ts and its painter

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs), so the tests exercise the same
modules the client ships, not a per-test bundle.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { materialDegree, materialDegreeRect, romanNumeral, MATERIAL_DEGREE_MAX } = await import(
	sourceFileUrl( "src/engine/foundation/ui/material-degree.ts" ).href
);
const { itemCount } = await import( sourceFileUrl( "src/engine/runtime/ui/frame/item-slot.ts" ).href );

const MAGIC_STONE = 0x0dec, TABLET = 0x1dec, ELEMENT = 0x2dec, LUCKY_POWDER = 0x156c, REPAIR_STONE = 0x3dec;
const ELIXIR = 0x0d6c, MONSTER_MATERIAL = 0x25ec, POTION = 0x09ec;

/** An item of a type word whose row names a class. */
function item( typeFlags, itemClass ) {
	return { typeFlags, quantity: 5, tooltip: { fields: { itemClass } } };
}

/** A frame that records the text it is asked to draw. */
function recordingFrame() {
	const drawn = [];
	return {
		drawn,
		frame: {
			full: [ 0, 0, 1600, 900 ],
			quads: [],
			paths: [],
			resources: { has: () => false },
			text: {
				quads( value, rect, clip, color ) {
					drawn.push( { value, rect, color } );
					return [ { rect, clip, color, texture: "glyphs", uv: [ 0, 0, 1, 1 ] } ];
				}
			}
		}
	};
}

test("degrees are written as Roman numerals", () => {
	const want = [ "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII", "XIII", "XIV" ];
	want.forEach( ( numeral, index ) => assert.equal( romanNumeral( index + 1 ), numeral ) );
	assert.equal( romanNumeral( MATERIAL_DEGREE_MAX ), "XX" );
	for ( const bad of [ 0, -1, 1.5, MATERIAL_DEGREE_MAX + 1, NaN ] ) assert.equal( romanNumeral( bad ), "" );
});

test("stones, tablets, elements and lucky powder carry their degree; everything else has none", () => {
	for ( const type of [ MAGIC_STONE, 0x15ec, TABLET, ELEMENT, LUCKY_POWDER, REPAIR_STONE ] ) {
		assert.equal( materialDegree( item( type, 7 ) ), 7 );
		// Bit 0 of the type word is no part of the kind.
		assert.equal( materialDegree( item( type | 1, 7 ) ), 7 );
	}
	// An elixir's class is its A/B grade and a monster material's is always 1: no degree.
	for ( const type of [ ELIXIR, MONSTER_MATERIAL, POTION, 0x186c ] ) {
		assert.equal( materialDegree( item( type, 7 ) ), 0 );
	}
	assert.equal( materialDegree( { typeFlags: MAGIC_STONE } ), 0 );
	assert.equal( materialDegree( item( MAGIC_STONE, 0 ) ), 0 );
	assert.equal( materialDegree( item( MAGIC_STONE, 99 ) ), 0 );
	assert.equal( materialDegree( undefined ), 0 );
});

test("the numeral stands at the bottom left of the slot", () => {
	assert.deepEqual( materialDegreeRect( [ 100, 200, 32, 32 ] ), [ 101, 219, 31, 12 ] );
});

test("with the switch on a seventh-degree stone is marked VII, edge first, over the bottom left", () => {
	const { frame, drawn } = recordingFrame();
	itemCount( frame, { gameplay: { materialDegree: true } }, {
		item: item( MAGIC_STONE, 7 ),
		r: [ 100, 200, 32, 32 ]
	} );
	assert.equal( drawn.length, 5 );
	assert.ok( drawn.every( text => text.value === "VII" ) );
	assert.deepEqual( drawn.at( -1 ).rect, [ 101, 219, 31, 12 ] );
	assert.deepEqual( drawn.slice( 0, 4 ).map( text => text.color ), Array( 4 ).fill( [ 0, 0, 0, 1 ] ) );
	assert.notDeepEqual( drawn.at( -1 ).color, [ 0, 0, 0, 1 ] );
});

test("with the switch off, and on an item without a degree, nothing is written", () => {
	for (
		const [gameplay, marked] of [
			[ {}, item( MAGIC_STONE, 7 ) ],
			[ null, item( MAGIC_STONE, 7 ) ],
			[ { materialDegree: true }, item( ELIXIR, 2 ) ],
			[ { materialDegree: true }, { typeFlags: 0x0dac, quantity: 1, tooltip: { fields: { itemClass: 22 } } } ]
		]
	) {
		const { frame, drawn } = recordingFrame();
		itemCount( frame, { gameplay }, { item: marked, r: [ 100, 200, 32, 32 ] } );
		assert.deepEqual( drawn, [] );
	}
});

test("a shop offer and a buyback row are marked by the item they hold", () => {
	const stone = { ...item( MAGIC_STONE, 7 ), refObjId: 4321 };
	const rows = [
		{
			refObjId: 4321,
			name: "stone",
			price: "1",
			tab: 0,
			slot: 0,
			maxStack: 50,
			items: [ item( ELIXIR, 2 ), stone ]
		},
		{ index: 0, refObjId: 4321, item: stone }
	];
	for ( const offered of rows ) {
		const { frame, drawn } = recordingFrame();
		itemCount( frame, { gameplay: { materialDegree: true } }, { item: offered, r: [ 100, 200, 32, 32 ] } );
		assert.equal( drawn.at( -1 )?.value, "VII" );
	}
	const { frame, drawn } = recordingFrame();
	itemCount( frame, { gameplay: { materialDegree: true } }, {
		item: { refObjId: 4321, items: [] },
		r: [ 0, 0, 32, 32 ]
	} );
	assert.deepEqual( drawn, [] );
});
