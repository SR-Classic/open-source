/*
===========================================================================

slot-press-indicator.test.mjs - tests for slot-press-indicator.ts: the
gold frame a pressed digit key leaves on its shortcut slot (native 572350)

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
const { createSlotPressIndicator, SLOT_PRESS_FADE_MS } = await import(
	"../../src/engine/runtime/ui/hud/slot-press-indicator.ts"
);

test("a digit key's frame starts fully drawn and fades out linearly over four seconds", () => {
	const indicator = createSlotPressIndicator();
	assert.equal( SLOT_PRESS_FADE_MS, 4000 );
	assert.equal( indicator.frame( 1000 ), null );
	indicator.press( 3, 1000 );
	assert.deepEqual( indicator.frame( 1000 ), { key: 3, alpha: 1 } );
	assert.deepEqual( indicator.frame( 3000 ), { key: 3, alpha: 0.5 } );
	assert.equal( indicator.active( 4999 ), true );
	assert.equal( indicator.frame( 5000 ), null );
	assert.equal( indicator.active( 5000 ), false );
});

test("the next press moves the one frame and starts its fade again", () => {
	const indicator = createSlotPressIndicator();
	indicator.press( 1, 0 );
	indicator.press( 10, 3000 );
	assert.deepEqual( indicator.frame( 3000 ), { key: 10, alpha: 1 } );
	assert.deepEqual( indicator.frame( 6000 ), { key: 10, alpha: 0.25 } );
});

test("only the bar's ten digit positions light up", () => {
	const indicator = createSlotPressIndicator();
	indicator.press( 2, 0 );
	for ( const key of [ 0, 11, 41, -1, 1.5 ] ) {
		indicator.press( key, 500 );
		assert.deepEqual( indicator.frame( 500 ), { key: 2, alpha: 1 - 500 / 4000 }, "key " + key );
	}
});

test("a clock that went back shows no frame", () => {
	const indicator = createSlotPressIndicator();
	indicator.press( 5, 2000 );
	assert.equal( indicator.frame( 1999 ), null );
});
