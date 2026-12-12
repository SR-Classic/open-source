/*
===========================================================================

player-info-job-title.test.mjs - where the character window draws the job's grade title

59FFA0 sets the job icon's picture and the title's text and moves neither,
so a title that fits its authored box is drawn there. A wider one would run
out of the right-aligned box to the left, under the icon; with the
Experimental "Fit window labels" (port-only) it starts beside the icon
instead (foundation/gameplay/player-info-job.ts playerInfoJobTitle).

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { playerInfoJobTitle } = await import(
	sourceFileUrl( "src/engine/foundation/gameplay/player-info-job.ts" ).href
);

// The row as ifplayerinfo_trijob2 authors it: icon, right-aligned title, grade.
const BOXES = {
	icon: { rect: [ 146, 295, 16, 16 ], fontIndex: 0, hAlign: 0 },
	title: { rect: [ 179, 296, 78, 15 ], fontIndex: 0, hAlign: 2 },
	grade: { rect: [ 277, 296, 72, 15 ], fontIndex: 0, hAlign: 0 }
};

test("a title that fits its box is drawn in the authored box, with or without the fit", () => {
	for ( const fit of [ false, true ] ) {
		assert.equal( playerInfoJobTitle( BOXES, fit, { width: 78, narrowWidth: 70 } ), BOXES.title );
		assert.equal( playerInfoJobTitle( BOXES, fit, { width: 40, narrowWidth: 36 } ), BOXES.title );
	}
});

test("without the fit a wider title keeps the authored box: the original's overlap", () => {
	assert.equal( playerInfoJobTitle( BOXES, false, { width: 111, narrowWidth: 100 } ), BOXES.title );
});

test("with the fit a wider title starts beside the icon and ends before the grade", () => {
	const box = playerInfoJobTitle( BOXES, true, { width: 102, narrowWidth: 92 } );
	assert.deepEqual( box.rect, [ 166, 296, 107, 15 ] );
	assert.equal( box.hAlign, 0, "it reads from the left" );
	assert.equal( box.fontIndex, 0, "it fits the room in its own face" );
	assert.ok( box.rect[0] >= BOXES.icon.rect[0] + BOXES.icon.rect[2] );
	assert.ok( box.rect[0] + box.rect[2] <= BOXES.grade.rect[0] );
	// Wider than the room between icon and grade: the narrow face.
	const narrow = playerInfoJobTitle( BOXES, true, { width: 111, narrowWidth: 100 } );
	assert.deepEqual( narrow.rect, [ 166, 296, 107, 15 ] );
	assert.equal( narrow.fontIndex, 1 );
	// A face that is not the default one is never swapped.
	const other = playerInfoJobTitle( { ...BOXES, title: { ...BOXES.title, fontIndex: 2 } }, true, {
		width: 111,
		narrowWidth: 100
	} );
	assert.equal( other.fontIndex, 2 );
});
