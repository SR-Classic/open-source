/*
===========================================================================

cursor-viewport.test.mjs - where a custom cursor would leave the viewport

Chrome draws the system arrow instead of a custom cursor whose image
reaches outside the viewport. Along the bottom edge of the page (the skill
bar) the retail glyph turned into the Windows arrow about 30 px from the
edge. These cases pin the rule the cursor adapter uses to draw the glyph
itself there: the default glyph is 32 x 32 with its hotspot at 2, 1.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
const { cursorHotspot, cursorLeavesViewport } = await import(
	"../../src/engine/foundation/ui/cursor-viewport.ts"
);
const { worldCursors } = await import( "../../src/engine/foundation/assets/native-assets.ts" );
/** @type {readonly [number, number]} */
const VIEWPORT = [ 1920, 1080 ];
const DEFAULT = { width: 32, height: 32, hotspot: cursorHotspot( 0x95 ) };

test("the default glyph leaves the viewport in the lowest rows of the page, along the whole edge", () => {
	for ( const x of [ 200, 960, 1700 ] ) {
		assert.equal( cursorLeavesViewport( [ x, 1079 ], VIEWPORT, DEFAULT ), true, `x ${x}, on the edge` );
		assert.equal( cursorLeavesViewport( [ x, 1060 ], VIEWPORT, DEFAULT ), true, `x ${x}, 20 px above` );
		assert.equal(
			cursorLeavesViewport( [ x, 1051 ], VIEWPORT, DEFAULT ),
			true,
			`x ${x}, image bottom on the edge`
		);
		assert.equal( cursorLeavesViewport( [ x, 1040 ], VIEWPORT, DEFAULT ), false, `x ${x}, 40 px above` );
	}
});

test("the default glyph leaves the viewport at the right edge and fits in the middle", () => {
	assert.equal( cursorLeavesViewport( [ 1919, 500 ], VIEWPORT, DEFAULT ), true );
	assert.equal( cursorLeavesViewport( [ 1895, 500 ], VIEWPORT, DEFAULT ), true );
	assert.equal( cursorLeavesViewport( [ 1880, 500 ], VIEWPORT, DEFAULT ), false );
	assert.equal( cursorLeavesViewport( [ 960, 540 ], VIEWPORT, DEFAULT ), false );
});

test("the hotspot decides the top and left edges", () => {
	assert.equal( cursorLeavesViewport( [ 0, 0 ], VIEWPORT, DEFAULT ), true );
	assert.equal( cursorLeavesViewport( [ 5, 5 ], VIEWPORT, DEFAULT ), false );
	// The stall glyph's hotspot is its centre: half of it is above and left.
	const stall = { width: 32, height: 32, hotspot: cursorHotspot( 0xa3 ) };
	assert.equal( cursorLeavesViewport( [ 10, 500 ], VIEWPORT, stall ), true );
	assert.equal( cursorLeavesViewport( [ 500, 10 ], VIEWPORT, stall ), true );
	assert.equal( cursorLeavesViewport( [ 20, 20 ], VIEWPORT, stall ), false );
	// Its lower half reaches 17 px below the point, not 31.
	assert.equal( cursorLeavesViewport( [ 500, 1055 ], VIEWPORT, stall ), false );
	assert.equal( cursorLeavesViewport( [ 500, 1070 ], VIEWPORT, stall ), true );
});

test("a taller glyph leaves the viewport sooner, and an undecoded one never", () => {
	const repair = { width: 34, height: 34, hotspot: cursorHotspot( 0x96 ) };
	assert.equal( cursorLeavesViewport( [ 500, 1057 ], VIEWPORT, repair ), true );
	assert.equal( cursorLeavesViewport( [ 500, 1050 ], VIEWPORT, repair ), false );
	assert.equal( cursorLeavesViewport( [ 500, 1079 ], VIEWPORT, { ...DEFAULT, width: 0, height: 0 } ), false );
});

test("every glyph keeps its extracted hotspot", () => {
	assert.deepEqual(
		worldCursors().map( value => `${value.toString( 16 )}: ${cursorHotspot( value ).join( " " )}` ),
		[
			"95: 2 1",
			"96: 11 10",
			"97: 2 1",
			"98: 2 26",
			"99: 9 6",
			"9a: 9 4",
			"a0: 2 1",
			"a1: 0 0",
			"a3: 15 15",
			"a6: 0 0"
		]
	);
});
