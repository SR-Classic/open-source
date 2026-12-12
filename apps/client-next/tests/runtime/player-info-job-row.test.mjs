/*
===========================================================================

player-info-job-row.test.mjs - the drawn job row of the character window

Every grade title of the three jobs, in both country forms, drawn with the
real font: no letter stands under the job icon and none reaches the grade
(Experimental "Fit window labels", the client's default). The rule itself
is in player-info-job-title.test.mjs.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { uiFixture, fontAtlas } from "../helpers/ui-fixture.mjs";

// The pane's authored places (ifplayerinfo and ifplayerinfo_trijob2): the
// Str plus button anchors the pane, the job row holds icon, title and grade.
const PLUS = [ 62, 109 ];
const ROW_TOP = 293;
const ROW_BOTTOM = 312;
const ICON_RIGHT = 146 + 16;
const GRADE_LEFT = 277;

/*
================
titleSpan

The left and right edge of the title's glyphs in pane coordinates, for one
job, grade and country; null when the row shows no title.
================
*/
function titleSpan( type, grade, country ) {
	const f = uiFixture();
	try {
		Object.assign( f.state.gameplay, {
			inventorySlotCount: 45,
			equipmentSlotCount: 13,
			job: { type, grade, exp: 10, alias: "Alias", contribution: 0 },
			progression: {
				level: 10,
				statPoints: 0,
				skillPoints: 0,
				stats: { strength: 30, intellect: 30 },
				masteries: []
			}
		} );
		f.state.entities[0].countryByte9c = country;
		let now = 0;
		const draw = () => f.ui.step( f.state, now += 400 );
		draw();
		f.ui.event( { kind: "activate", id: "open-window:Character" } );
		draw();
		draw();
		const plus = f.presented().controls.find( control => control.id === "stat-str" ).rect,
			ox = plus[0] - PLUS[0],
			oy = plus[1] - PLUS[1];
		const glyphs = f.scenes.at( -1 ).quads.filter( quad =>
			quad.texture === fontAtlas.image && quad.rect[1] >= oy + ROW_TOP && quad.rect[1] <= oy + ROW_BOTTOM &&
			quad.rect[0] >= ox + 120 && quad.rect[0] < ox + GRADE_LEFT - 1
		);
		if ( !glyphs.length ) return null;
		return [
			Math.min( ...glyphs.map( quad => quad.rect[0] - ox ) ),
			Math.max( ...glyphs.map( quad => quad.rect[0] + quad.rect[2] - ox ) )
		];
	} finally {
		f.dispose();
	}
}

test("no grade title of any job stands under the job icon or reaches the grade", () => {
	for ( const type of [ 1, 2, 3 ] ) {
		for ( let grade = 1; grade <= 7; grade++ ) {
			for ( const country of [ 0, 1 ] ) {
				const span = titleSpan( type, grade, country ), where = `job ${type} grade ${grade} country ${country}`;
				assert.ok( span, where + ": the title is drawn" );
				assert.ok(
					span[0] >= ICON_RIGHT,
					where + ": starts at " + span[0] + ", the icon ends at " + ICON_RIGHT
				);
				assert.ok(
					span[1] <= GRADE_LEFT,
					where + ": ends at " + span[1] + ", the grade starts at " + GRADE_LEFT
				);
			}
		}
	}
});

test("without a job the row shows the original's placeholder in its authored box", () => {
	const span = titleSpan( 0, 0, 0 );
	assert.ok( span, "the placeholder is drawn" );
	assert.ok( span[0] >= 179 && span[1] <= 258, "inside the authored title box: " + span );
});
