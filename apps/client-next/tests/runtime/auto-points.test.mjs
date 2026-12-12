/*
===========================================================================

auto-points.test.mjs - the point ticks: Auto Str/Int, Max Mastery, Max Skills

Port-only, not native (runtime/ui/hud/auto-points.ts). The owner alone,
without a drawn interface: which request a set tick sends, that one request
is in flight at a time with a pause after its answer, that a refused
request clears its tick quietly, and that the ticks are memory only: a
changed session clears them and a shard that does not offer a kind never
keeps its tick.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	createAutoPoints,
	autoPointsNextSkill,
	AUTO_POINTS_PAUSE_MS,
	AUTO_POINTS_REFUSAL_GRACE_MS,
	AUTO_POINTS_ANSWER_TIMEOUT_MS
} = await import( sourceFileUrl( "src/engine/runtime/ui/hud/auto-points.ts" ).href );
const { createSkillTrainingContext } = await import(
	sourceFileUrl( "src/engine/foundation/gameplay/skill-catalog.ts" ).href
);

const MASTERY = 257;
const COSTS = { 1: 10, 2: 20, 3: 30, 4: 40 };

/*
================
skillRow

One trainable rank of a skill group, gated by a level of MASTERY.
================
*/
function skillRow( id, group, level, masteryLevel, spCost ) {
	return {
		id,
		group,
		level,
		name: "skill " + id,
		spCost,
		trainable: true,
		targetRequired: false,
		cooldownMs: 0,
		cooldownGroup: 0,
		masteries: [ { ID: MASTERY, Level: masteryLevel } ],
		prerequisites: []
	};
}

const CATALOG = [
	skillRow( 11, 1, 1, 1, 5 ),
	skillRow( 12, 1, 2, 3, 5 ),
	skillRow( 21, 2, 1, 2, 5 ),
	skillRow( 31, 3, 1, 1, 9 )
];

/*
================
world

A character the tests change as the server would, and the step input over
it. learnable is the board's offer: the next rank of every group.
================
*/
function world( fields = {} ) {
	const state = {
		progression: {
			level: 5,
			statPoints: 0,
			skillPoints: 0,
			stats: { strength: 20, intellect: 20 },
			masteries: [ { id: MASTERY, level: 0 } ]
		},
		learned: /** @type {number[]} */ ([]),
		trainingPending: false,
		offered: { stat: true, mastery: true, skills: true },
		...fields
	};
	return {
		state,
		input() {
			const training = createSkillTrainingContext( state.learned, CATALOG );
			return {
				offered: state.offered,
				progression: state.progression,
				masteryCosts: COSTS,
				trainingPending: state.trainingPending,
				training,
				learned: state.learned,
				learnable: mastery =>
					mastery !== MASTERY ? [] : CATALOG.filter( row =>
						!state.learned.includes( row.id ) &&
						row.level === 1 + Math.max(
									0,
									...CATALOG.filter( other =>
										other.group === row.group && state.learned.includes( other.id )
									).map( other => other.level )
								)
					)
			};
		}
	};
}

test("Auto Str/Int: one tick at most, every free point goes to it, one request at a time", () => {
	const auto = createAutoPoints(), w = world();
	assert.equal( auto.active(), false );
	auto.toggleStat( "str" );
	auto.toggleStat( "int" );
	assert.equal( auto.stat(), "int", "ticking Int moves the tick" );
	auto.toggleStat( "int" );
	assert.equal( auto.stat(), null, "ticking the set value clears it" );
	auto.toggleStat( "str" );

	assert.equal( auto.step( w.input(), 0 ), null, "no free point, nothing sent" );
	w.state.progression = { ...w.state.progression, statPoints: 3 };
	assert.deepEqual( auto.step( w.input(), 100 ), { kind: "stat-increase", stat: "str" } );
	assert.equal( auto.step( w.input(), 150 ), null, "one request in flight" );
	assert.equal( auto.step( w.input(), 2000 ), null, "still waiting for the answer" );
	// The answer: the point is spent.
	w.state.progression = { ...w.state.progression, statPoints: 2, stats: { strength: 21, intellect: 20 } };
	assert.equal( auto.step( w.input(), 2100 ), null, "the pause after an answer" );
	assert.equal( auto.step( w.input(), 2100 + AUTO_POINTS_PAUSE_MS - 1 ), null );
	assert.deepEqual( auto.step( w.input(), 2100 + AUTO_POINTS_PAUSE_MS ), { kind: "stat-increase", stat: "str" } );
	assert.equal( auto.stat(), "str", "the tick stays for the points of the next level" );
});

test("a stat request that is never answered clears the tick instead of repeating", () => {
	const auto = createAutoPoints(), w = world();
	auto.toggleStat( "int" );
	w.state.progression = { ...w.state.progression, statPoints: 1 };
	assert.deepEqual( auto.step( w.input(), 0 ), { kind: "stat-increase", stat: "int" } );
	assert.equal( auto.step( w.input(), AUTO_POINTS_ANSWER_TIMEOUT_MS - 1 ), null );
	assert.equal( auto.stat(), "int" );
	assert.equal( auto.step( w.input(), AUTO_POINTS_ANSWER_TIMEOUT_MS ), null );
	assert.equal( auto.stat(), null );
	assert.equal( auto.step( w.input(), AUTO_POINTS_ANSWER_TIMEOUT_MS + 10_000 ), null, "nothing is sent again" );
});

test("Max Mastery raises the mastery while level and skill points allow, then waits", () => {
	const auto = createAutoPoints(), w = world();
	w.state.progression = { ...w.state.progression, level: 3, skillPoints: 35 };
	auto.toggleMastery( MASTERY );
	assert.equal( auto.maxMastery( MASTERY ), true );
	let now = 0;
	const levels = [];
	for ( let guard = 0; guard < 20; guard++ ) {
		const command = auto.step( w.input(), now );
		now += AUTO_POINTS_PAUSE_MS;
		if ( !command ) continue;
		assert.deepEqual( command, { kind: "mastery-train", id: MASTERY } );
		// The server's answer: level 0 is free, every further one costs its row.
		const level = w.state.progression.masteries[0].level;
		w.state.progression = {
			...w.state.progression,
			skillPoints: w.state.progression.skillPoints - (COSTS[level] ?? 0),
			masteries: [ { id: MASTERY, level: level + 1 } ]
		};
		levels.push( level + 1 );
	}
	assert.deepEqual( levels, [ 1, 2, 3 ], "0 -> 3: the character's level stops it, 5 skill points are left" );
	assert.equal( w.state.progression.skillPoints, 5 );
	assert.equal( auto.maxMastery( MASTERY ), true, "the tick stays set for the next level" );
});

test("a training request the server refuses clears its tick after the grace, quietly", () => {
	const auto = createAutoPoints(), w = world();
	w.state.progression = { ...w.state.progression, skillPoints: 100 };
	auto.toggleMastery( MASTERY );
	auto.toggleStat( "str" );
	assert.deepEqual( auto.step( w.input(), 0 ), { kind: "mastery-train", id: MASTERY } );
	w.state.trainingPending = true;
	assert.equal( auto.step( w.input(), 50 ), null );
	// The server lets go and nothing changed: a refusal (the mastery total, a cap).
	w.state.trainingPending = false;
	assert.equal( auto.step( w.input(), 100 ), null );
	assert.equal( auto.step( w.input(), 100 + AUTO_POINTS_REFUSAL_GRACE_MS - 1 ), null );
	assert.equal( auto.maxMastery( MASTERY ), true );
	assert.equal( auto.step( w.input(), 100 + AUTO_POINTS_REFUSAL_GRACE_MS ), null );
	assert.equal( auto.maxMastery( MASTERY ), false, "the refused tick is cleared" );
	assert.equal( auto.stat(), "str", "the other tick stays" );
	assert.equal( auto.step( w.input(), 60_000 ), null, "and the refused request is never repeated" );
});

test("Max Skills takes the rank with the lowest mastery requirement the character can pay", () => {
	const w = world();
	w.state.progression = { ...w.state.progression, skillPoints: 9, masteries: [ { id: MASTERY, level: 3 } ] };
	// Requirement 1: skills 11 (5 SP) and 31 (9 SP); the cheaper one first.
	assert.equal( autoPointsNextSkill( MASTERY, w.input() )?.id, 11 );
	w.state.learned = [ 11 ];
	w.state.progression = { ...w.state.progression, skillPoints: 9 };
	assert.equal( autoPointsNextSkill( MASTERY, w.input() )?.id, 31, "requirement 1 before 2 and 3" );
	w.state.learned = [ 11, 31 ];
	assert.equal( autoPointsNextSkill( MASTERY, w.input() )?.id, 21 );
	w.state.learned = [ 11, 31, 21 ];
	assert.equal( autoPointsNextSkill( MASTERY, w.input() )?.id, 12 );
	// Not enough skill points, or the mastery too low: nothing.
	w.state.progression = { ...w.state.progression, skillPoints: 4 };
	assert.equal( autoPointsNextSkill( MASTERY, w.input() ), undefined );
	w.state.learned = [];
	w.state.progression = { ...w.state.progression, skillPoints: 99, masteries: [ { id: MASTERY, level: 0 } ] };
	assert.equal( autoPointsNextSkill( MASTERY, w.input() ), undefined );
	assert.equal( autoPointsNextSkill( 999, w.input() ), undefined, "another mastery has no skills here" );
});

test("a mastery ticked for both is raised before its skills, and a pending manual request is waited for", () => {
	const auto = createAutoPoints(), w = world();
	w.state.progression = { ...w.state.progression, level: 1, skillPoints: 50 };
	auto.toggleSkills( MASTERY );
	auto.toggleMastery( MASTERY );
	w.state.trainingPending = true;
	assert.equal( auto.step( w.input(), 0 ), null, "the player's own request is in flight" );
	w.state.trainingPending = false;
	assert.deepEqual( auto.step( w.input(), 10 ), { kind: "mastery-train", id: MASTERY } );
	w.state.progression = { ...w.state.progression, masteries: [ { id: MASTERY, level: 1 } ] };
	assert.equal( auto.step( w.input(), 20 ), null );
	assert.deepEqual( auto.step( w.input(), 20 + AUTO_POINTS_PAUSE_MS ), { kind: "skill-train", id: 11 } );
});

test("ticks are memory only: a changed session clears them, and so does a shard that offers none", () => {
	const auto = createAutoPoints(), w = world();
	auto.sync( "Alice" );
	auto.toggleStat( "str" );
	auto.toggleMastery( MASTERY );
	auto.toggleSkills( MASTERY );
	auto.sync( "Alice" );
	assert.equal( auto.active(), true, "the same stay in the world keeps them" );
	auto.sync( "" );
	assert.equal( auto.active(), false, "leaving the world clears every tick" );
	auto.sync( "Alice" );
	assert.equal( auto.stat(), null, "and the next login starts with none" );

	auto.toggleStat( "str" );
	auto.sync( "Bob" );
	assert.equal( auto.stat(), null, "another character starts with none" );

	auto.toggleStat( "int" );
	auto.toggleMastery( MASTERY );
	auto.toggleSkills( MASTERY );
	w.state.offered = { stat: false, mastery: false, skills: false };
	w.state.progression = { ...w.state.progression, statPoints: 5, skillPoints: 500 };
	assert.equal( auto.step( w.input(), 0 ), null, "a shard that offers no tick sends nothing" );
	assert.equal( auto.active(), false );
});
