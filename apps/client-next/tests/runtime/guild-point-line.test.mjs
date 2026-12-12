/*
===========================================================================

guild-point-line.test.mjs - tests for guild-point-line.ts

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs), so the tests exercise the same
modules the client ships, not a per-test bundle.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { guildPointLine } = await import( sourceFileUrl( "src/engine/foundation/ui/guild-point-line.ts" ).href );
const NEXT = "Next level: %s GP and %s gold";

test("native: the points and the next level's price, the gauge by their quotient, the per cent on it (5E2DB1)", () => {
	// BE44A4: 5400, 50400, 135000 and 378000 for the levels 1 to 4.
	assert.deepEqual( guildPointLine( 2700, 1 ), { points: "2700 / 5400", fill: 0.5, percent: "50%", help: "" } );
	assert.deepEqual( guildPointLine( 0, 2 ), { points: "0 / 50400", fill: 0, percent: "0%", help: "" } );
	assert.equal( guildPointLine( 135000, 3 ).percent, "100%" );
	assert.equal( guildPointLine( 189000, 4 ).points, "189000 / 378000" );
	assert.equal( guildPointLine( 189000, 4 ).fill, 0.5 );
	// The per cent is cut, not rounded.
	assert.equal( guildPointLine( 5399, 1 ).percent, "99%" );
});

test("native: more than enough reads above 100% and the gauge stays full (CIFGauge 5238A6)", () => {
	const line = guildPointLine( 135888, 1 );
	assert.deepEqual( line, { points: "135888 / 5400", fill: 1, percent: "2516%", help: "" } );
});

test("native: the last level shows no progress, and the number keeps its slash (5E2EB7)", () => {
	assert.deepEqual( guildPointLine( 500000, 5 ), { points: "500000 / 0", fill: 0, percent: "0%", help: "" } );
});

test("the shard's form groups the digits and tells the next level's price on the bar", () => {
	assert.deepEqual( guildPointLine( 135888, 1, true, NEXT ), {
		points: "135,888 / 5,400",
		fill: 1,
		percent: "2,516%",
		help: "Next level: 5,400 GP and 3,000,000 gold"
	} );
	assert.equal( guildPointLine( 1000, 4, true, NEXT ).help, "Next level: 378,000 GP and 21,000,000 gold" );
	assert.equal( guildPointLine( 1000, 4, true, NEXT ).points, "1,000 / 378,000" );
	// Without the wording there is no hover line.
	assert.equal( guildPointLine( 1000, 4, true ).help, "" );
});

test("the shard's form shows a guild of the last level its points alone", () => {
	assert.deepEqual( guildPointLine( 1234567, 5, true, NEXT ), {
		points: "1,234,567",
		fill: 0,
		percent: "",
		help: ""
	} );
});
