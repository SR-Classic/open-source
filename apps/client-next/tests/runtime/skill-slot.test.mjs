/*
===========================================================================

skill-slot.test.mjs - tests for the client modules it imports

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs), so the tests exercise the same
modules the client ships, not a per-test bundle.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
const load = async entry => {
	return import( sourceFileUrl( entry ).href );
};
const { SkillSlot_Resolve, SKILL_SLOT_PREVIEW_ALPHA } = await load( "src/engine/runtime/ui/hud/skill-slot.ts" );
const { createSkillTrainingContext } = await load( "src/engine/foundation/gameplay/skill-catalog.ts" );

// Mastery 257 at level 10; group 1 (ranks 11/12) is a prerequisite of
// group 2 (rank 21) at level 2.
const none = { ID: 0, Level: 0 };
const meta = ( id, group, level, prerequisite = none, masteryLevel = 1 ) => ({
	id,
	group,
	level,
	name: "S" + id,
	trainable: true,
	targetRequired: false,
	spCost: 0,
	cooldownMs: 0,
	masteries: [ { ID: 257, Level: masteryLevel }, none ],
	prerequisites: [ prerequisite, none, none ]
});
const catalog = [
	meta( 11, 1, 1 ),
	meta( 12, 1, 2 ),
	meta( 21, 2, 1, { ID: 1, Level: 2 } ),
	meta( 31, 3, 1, none, 50 )
];
const cell = ( id, group, level ) => ({
	id,
	group,
	level,
	mastery: 257,
	row: 0,
	column: 0,
	icon: "skill/s" + id + ".ddj",
	name: "S" + id,
	study: ""
});
const groupOne = [ cell( 11, 1, 1 ), cell( 12, 1, 2 ) ],
	groupTwo = [ cell( 21, 2, 1 ) ],
	groupThree = [ cell( 31, 3, 1 ) ];
const progression = {
	masteries: [ { id: 257, level: 10 } ],
	skillPoints: 1000,
	stats: { strength: 100, intellect: 100 }
};
const resolve = ( candidates, learned ) =>
	SkillSlot_Resolve( {
		candidates,
		training: createSkillTrainingContext( learned, catalog ),
		masteries: progression.masteries,
		progression
	} );

test("588AF0: an unlearned skill with an untrained predecessor is dimmed, not drawn active", () => {
	const slot = resolve( groupTwo, [] );
	assert.equal( slot.owned, undefined );
	assert.deepEqual( slot.icon, { kind: "skill", icon: "skill/s21.ddj" } );
	assert.equal( slot.alpha, SKILL_SLOT_PREVIEW_ALPHA );
	assert.equal( slot.button.kind, "none", "prerequisites still gate the button" );
});

test("the same preview stays dimmed once its predecessor is trained, and offers the add button", () => {
	const slot = resolve( groupTwo, [ 11, 12 ] );
	assert.equal( slot.alpha, SKILL_SLOT_PREVIEW_ALPHA );
	assert.equal( slot.button.kind, "learn" );
	assert.equal( slot.button.upgrade, false );
});

test("589050: below the mastery level the preview shows the mastery-disable icon, opaque", () => {
	const slot = resolve( groupThree, [] );
	assert.deepEqual( slot.icon, { kind: "mastery-disable" } );
	assert.equal( slot.alpha, 1 );
});

test("state 0: a learned rank is opaque, offers the next rank, then the max marker", () => {
	const first = resolve( groupOne, [ 11 ] );
	assert.equal( first.owned.id, 11 );
	assert.equal( first.alpha, 1 );
	assert.equal( first.button.kind, "learn" );
	assert.equal( first.button.skill.id, 12 );
	assert.equal( first.button.upgrade, true );
	const last = resolve( groupOne, [ 11, 12 ] );
	assert.equal( last.owned.id, 12 );
	assert.equal( last.button.kind, "max" );
});

test("an empty column binds nothing", () => {
	const slot = resolve( [], [] );
	assert.equal( slot.entry, undefined );
	assert.deepEqual( slot.icon, { kind: "empty" } );
	assert.equal( slot.button.kind, "none" );
});

test("cap 110: a rank past mastery 90 is offered once the mastery reaches it (7F1151 not ported, #1746)", () => {
	const tier = [ meta( 41, 4, 1 ), meta( 42, 4, 2, none, 95 ) ];
	const cells = [ cell( 41, 4, 1 ), cell( 42, 4, 2 ) ];
	const at = level => {
		const masteries = [ { id: 257, level } ];
		return SkillSlot_Resolve( {
			candidates: cells,
			training: createSkillTrainingContext( [ 41 ], tier ),
			masteries,
			progression: { ...progression, masteries }
		} );
	};
	assert.equal( at( 94 ).button.kind, "none", "mastery 94 cannot train a rank needing 95" );
	const met = at( 95 );
	assert.equal( met.button.kind, "learn" );
	assert.equal( met.button.skill.id, 42 );
});

// Port-only, not native: the stage level cap and the shard's own skills.
// Group 5 has ranks at mastery 55 (id 51), 59 (id 52) and 64 (id 53);
// group 6 starts at mastery 71; id 8001000 is one of the shard's own skills.
const staged = [
	meta( 51, 5, 1, none, 55 ),
	meta( 52, 5, 2, none, 59 ),
	meta( 53, 5, 3, none, 64 ),
	meta( 61, 6, 1, none, 71 ),
	meta( 8001000, 7, 1, none, 20 )
];
const stagedGroup = [ cell( 51, 5, 1 ), cell( 52, 5, 2 ), cell( 53, 5, 3 ) ],
	lateGroup = [ cell( 61, 6, 1 ) ],
	ownGroup = [ cell( 8001000, 7, 1 ) ];
const stagedResolve = ( candidates, learned, rules ) => {
	const masteries = [ { id: 257, level: 60 } ];
	return SkillSlot_Resolve( {
		candidates,
		training: createSkillTrainingContext( learned, staged ),
		masteries,
		progression: { ...progression, masteries },
		...rules
	} );
};

test("stage cap: a skill ends at its last rank the cap lets a character learn, drawn MAX", () => {
	const capped = stagedResolve( stagedGroup, [ 51, 52 ], { levelCap: 60 } );
	assert.equal( capped.owned.id, 52 );
	assert.equal( capped.button.kind, "max", "rank 3 needs mastery 64, above cap 60" );
	const below = stagedResolve( stagedGroup, [ 51 ], { levelCap: 60 } );
	assert.equal( below.button.kind, "learn" );
	assert.equal( below.button.skill.id, 52 );
	const raised = stagedResolve( stagedGroup, [ 51, 52 ], { levelCap: 80 } );
	assert.equal( raised.button.kind, "none", "at cap 80 rank 3 exists again and waits for mastery 64" );
	const native = stagedResolve( stagedGroup, [ 51, 52 ], {} );
	assert.equal( native.button.kind, "none", "without a stage the native board shows no MAX here" );
});

test("stage cap: a skill no rank of which can be learned under the cap is an empty cell", () => {
	const hidden = stagedResolve( lateGroup, [], { levelCap: 60 } );
	assert.equal( hidden.entry, undefined );
	assert.deepEqual( hidden.icon, { kind: "empty" } );
	assert.equal( hidden.button.kind, "none" );
	const native = stagedResolve( lateGroup, [], {} );
	assert.deepEqual( native.icon, { kind: "mastery-disable" }, "the native board keeps the disabled icon" );
	const held = stagedResolve( lateGroup, [ 61 ], { levelCap: 60 } );
	assert.equal( held.owned.id, 61, "a rank the character holds is never hidden" );
});

test("the shard's own skills are on the board only while its skill balance is on", () => {
	const off = stagedResolve( ownGroup, [], {} );
	assert.deepEqual( off.icon, { kind: "empty" } );
	const on = stagedResolve( ownGroup, [], { ownSkills: true } );
	assert.deepEqual( on.icon, { kind: "skill", icon: "skill/s8001000.ddj" } );
	assert.equal( on.button.kind, "learn" );
});
