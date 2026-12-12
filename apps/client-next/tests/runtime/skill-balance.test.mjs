/*
===========================================================================

skill-balance.test.mjs - a shard's skill balance in the client

The world-entry facts are validated (skill-balance.ts), and the tooltip of
a balanced skill shows the words the server wrote into its row, while the
original catalogue keeps the original tooltip (balancedTooltipSkills).

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs).

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { readFileSync } from "node:fs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { CLIENT_PUBLIC_ROOT } from "../../../../scripts/lib/generatedRoot.mjs";
/*
================
load
================
*/
async function load( file ) {
	return import( sourceFileUrl( file ).href );
}
const { skillBalanceFromBootstrap, stageLevelCapFromBootstrap, isOwnSkill } = await load(
	"src/engine/foundation/gameplay/skill-balance.ts"
);
const { decodeTooltipSkills, balancedTooltipSkills } = await load(
	"src/engine/foundation/ui/skill-tooltip-catalog.ts"
);
const { skillTooltip } = await load( "src/engine/foundation/ui/skill-tooltip.ts" );
const source = JSON.parse( readFileSync( CLIENT_PUBLIC_ROOT + "/assets/data/skillData.json", "utf8" ) );
const strings = {
	...JSON.parse( readFileSync( CLIENT_PUBLIC_ROOT + "/assets/text/textuisystem.en.json", "utf8" ) ).entries,
	...JSON.parse( readFileSync( CLIENT_PUBLIC_ROOT + "/assets/text/textdataname.en.json", "utf8" ) ).entries
};
const text = symbol => strings[symbol] ?? "";

// Crosswise Smash rank 1 (skill 5): att {5 values}, getv MAAT - eight tail
// words, so the server writes behind them, at tail index 8.
const CROSSWISE_SMASH = 5, TAIL_END = 8;
const BLEED = [ 0x626c, 30000, 30, 6, 108, 20 ], STUN = [ 0x7374, 5000, 25, 6 ];

/*
================
lines

The tooltip's text rows for one skill of a catalogue.
================
*/
function lines( catalog, id, levelCap ) {
	return skillTooltip(
		{ id, catalog, learned: [ id ], progression: { masteries: [ { id: 257, level: 60 } ] }, levelCap },
		text,
		() => "Bicheon"
	).map( row => row.value ?? "" );
}

test("world entry: an absent balance and cap are the original game", () => {
	assert.equal( skillBalanceFromBootstrap( {} ), undefined );
	assert.equal( stageLevelCapFromBootstrap( {} ), undefined );
	assert.equal( stageLevelCapFromBootstrap( { stageLevelCap: 60 } ), 60 );
	assert.deepEqual( skillBalanceFromBootstrap( { skillBalance: { rows: null } } ), { key: "", rows: [] } );
	const balance = skillBalanceFromBootstrap( { skillBalance: { rows: [ { id: 5, at: 8, words: BLEED } ] } } );
	assert.deepEqual( balance.rows, [ { id: 5, at: 8, words: BLEED } ] );
	const other = skillBalanceFromBootstrap( { skillBalance: { rows: [ { id: 5, at: 8, words: STUN } ] } } );
	assert.notEqual( balance.key, other.key, "the key follows the rows" );
	assert.equal( isOwnSkill( 8001000 ), true );
	assert.equal( isOwnSkill( 8000212 ), false );
});

test("world entry: a malformed balance or cap is refused", () => {
	for (
		const rows of [
			"x",
			[ { id: 0, at: 8, words: BLEED } ],
			[ { id: 5, at: 48, words: BLEED } ],
			[ { id: 5, at: 8, words: [] } ],
			[ { id: 5, at: 8, words: [ -1 ] } ],
			[ { id: 5, at: 8, words: BLEED }, { id: 5, at: 14, words: STUN } ]
		]
	) {
		assert.throws( () => skillBalanceFromBootstrap( { skillBalance: { rows } } ) );
	}
	for ( const cap of [ 0, 60.5, "60", 500 ] ) {
		assert.throws( () => stageLevelCapFromBootstrap( { stageLevelCap: cap } ) );
	}
});

test("a balanced skill's tooltip shows the effect the server wrote; the original catalogue does not", () => {
	const original = decodeTooltipSkills( source );
	const balanced = balancedTooltipSkills( original, [ { id: CROSSWISE_SMASH, at: TAIL_END, words: BLEED } ] );
	const bleed = text( "PARAM_BLOOD" );
	assert.ok( bleed, "the text table names bleeding" );
	const before = lines( original, CROSSWISE_SMASH ), after = lines( balanced, CROSSWISE_SMASH );
	assert.equal( before.some( line => line.includes( bleed ) ), false, "the original skill does not bleed" );
	const line = after.find( candidate => candidate.includes( bleed ) );
	assert.ok( line, "the balanced skill names bleeding" );
	assert.match( line, /6/ );
	assert.match( line, /30%/ );
	// Every other row of the tooltip is the original one.
	assert.deepEqual( after.filter( candidate => !candidate.includes( bleed ) ), before );
	// A skill the balance does not name reads the same in both catalogues.
	assert.deepEqual( lines( balanced, 3 ), lines( original, 3 ) );
	assert.throws( () => balancedTooltipSkills( balanced, [] ), "a twin is not balanced again" );
	assert.throws( () => balancedTooltipSkills( original, [ { id: 5, at: 46, words: BLEED } ] ) );
});

test("stage cap: the tooltip does not list a next rank the cap puts out of reach", () => {
	const catalog = decodeTooltipSkills( source );
	// Crosswise Smash rank 6 (skill 311) needs mastery 59, rank 7 needs 61.
	const heading = text( "PARAM_CONDITION_OF_NEXT_LEVEL" );
	assert.ok( heading );
	assert.equal( lines( catalog, 311 ).some( line => line.includes( heading ) ), true, "native: rank 7 is listed" );
	assert.equal( lines( catalog, 311, 60 ).some( line => line.includes( heading ) ), false );
	assert.equal( lines( catalog, 310, 60 ).some( line => line.includes( heading ) ), true, "rank 6 is in reach" );
});
