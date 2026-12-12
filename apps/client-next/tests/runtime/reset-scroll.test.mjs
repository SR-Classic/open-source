/*
===========================================================================

reset-scroll.test.mjs - what the client does with a committed reset scroll

Port-only, not native (foundation/gameplay/reset-scroll.ts). The word the
server sends after a reset: the client shows the server's lists, empties
the quick slots of forgotten skills, takes the skills out of the Ingame
Macro's lists, and acts once per reset so the point ticks are cleared
before the returned points could be spent again.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { OP_RESET_SCROLL_DONE, resetScrollPacket, resetScrollBindings, resetScrollMasteries } = await import(
	sourceFileUrl( "src/engine/foundation/gameplay/reset-scroll.ts" ).href
);
const { createResetScrollWatch } = await import(
	sourceFileUrl( "src/engine/runtime/ui/hud/reset-scroll-watch.ts" ).href
);
const { createAutoPoints } = await import( sourceFileUrl( "src/engine/runtime/ui/hud/auto-points.ts" ).href );
const { defaultIngameMacroSettings, ingameMacroForgetSkills } = await import(
	sourceFileUrl( "src/engine/foundation/gameplay/ingame-macro.ts" ).href
);

/*
================
word

A 0x3FED frame with this body.
================
*/
function word( body ) {
	return { opcode: OP_RESET_SCROLL_DONE, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}

test("another frame is not a reset, and a reset's body is read whole", () => {
	assert.equal( resetScrollPacket( { opcode: 0x3feb, payload: new Uint8Array() } ), null );
	assert.deepEqual( resetScrollPacket( word( { version: 1, kind: "stat" } ) ), {
		kind: "stat",
		skills: [],
		masteries: []
	} );
	assert.deepEqual(
		resetScrollPacket(
			word( { version: 1, kind: "skill", skills: [ 1, 70 ], masteries: [ [ 257, 0 ], [ 258, 0 ] ] } )
		),
		{ kind: "skill", skills: [ 1, 70 ], masteries: [ { id: 257, level: 0 }, { id: 258, level: 0 } ] }
	);
});

test("a body the client cannot read is a protocol error", () => {
	for (
		const body of [
			{ version: 2, kind: "stat" },
			{ version: 1, kind: "all" },
			{ version: 1, kind: "stat", skills: [ 1 ] },
			{ version: 1, kind: "skill", skills: [ 1, 1 ] },
			{ version: 1, kind: "skill", skills: [ 0 ] },
			{ version: 1, kind: "skill", skills: [ 1.5 ] },
			{ version: 1, kind: "skill", skills: "1" },
			{ version: 1, kind: "skill", masteries: [ [ 257 ] ] },
			{ version: 1, kind: "skill", masteries: [ [ 257, -1 ] ] },
			{ version: 1, kind: "skill", masteries: [ [ 257, 0 ], [ 257, 0 ] ] }
		]
	) {
		assert.throws( () => resetScrollPacket( word( body ) ), /Invalid reset scroll/, JSON.stringify( body ) );
	}
	assert.throws(
		() => resetScrollPacket( { opcode: OP_RESET_SCROLL_DONE, payload: new Uint8Array( [ 0x7b ] ) } ),
		/Invalid reset scroll word/
	);
});

test("a skill reset leaves the server's skills and empties only the forgotten skills' slots", () => {
	const done = resetScrollPacket( word( { version: 1, kind: "skill", skills: [ 1 ], masteries: [ [ 257, 0 ] ] } ) );
	const next = resetScrollBindings( {
		skills: [ 1, 103, 205 ],
		quickSlots: [
			{ slot: 0, kind: 0x49, payload: 103 },
			{ slot: 1, kind: 0x49, payload: 1 },
			{ slot: 2, kind: 0x46, payload: 103 },
			{ slot: 41, kind: 0x49, payload: 205 }
		]
	}, done );
	assert.deepEqual( next.skills, [ 1 ] );
	assert.deepEqual( next.quickSlots, [
		{ slot: 0, kind: 0, payload: 0 },
		{ slot: 1, kind: 0x49, payload: 1 },
		{ slot: 2, kind: 0x46, payload: 103 },
		{ slot: 41, kind: 0, payload: 0 }
	] );
	assert.deepEqual(
		resetScrollMasteries( [ { id: 257, level: 60 }, { id: 258, level: 12 } ], done ),
		[ { id: 257, level: 0 }, { id: 258, level: 12 } ]
	);
});

test("the macro's lists forget every skill and keep what is not a skill", () => {
	const settings = {
		...defaultIngameMacroSettings(),
		imbue: 300,
		sequence: [ { kind: "skill", id: 103 }, { kind: "attack" }, { kind: "skill", id: 205 } ],
		upkeep: [ 400, 401 ],
		party: { revive: 500, everyone: [ 600 ], members: [ { name: "Friend", skills: [ 601 ] } ] }
	};
	const next = ingameMacroForgetSkills( settings );
	assert.equal( next.imbue, 0 );
	assert.deepEqual( next.sequence, [ { kind: "attack" } ] );
	assert.deepEqual( next.upkeep, [] );
	assert.deepEqual( next.party, { revive: 0, everyone: [], members: [] } );
	assert.equal( next.radius, settings.radius );
	// Lists without a skill come back as the same object: nothing to store.
	assert.equal( ingameMacroForgetSkills( next ), next );
});

test("every reset is acted on once, and a new world counts anew", () => {
	const watch = createResetScrollWatch();
	assert.equal( watch.take( undefined ), null );
	assert.equal( watch.take( { sequence: 1, kind: "stat" } ), "stat" );
	assert.equal( watch.take( { sequence: 1, kind: "stat" } ), null );
	assert.equal( watch.take( { sequence: 2, kind: "skill" } ), "skill" );
	assert.equal( watch.take( { sequence: 2, kind: "skill" } ), null );
	// Leaving the world forgets the sequence; the next world's first reset counts.
	assert.equal( watch.take( undefined ), null );
	assert.equal( watch.take( { sequence: 1, kind: "skill" } ), "skill" );
});

test("a reset clears every point tick before the returned points are stepped", () => {
	const ticks = createAutoPoints(), watch = createResetScrollWatch();
	ticks.sync( "Tester" );
	ticks.toggleStat( "str" );
	ticks.toggleMastery( 257 );
	ticks.toggleSkills( 257 );
	// The frame that brings the reset: the watch is asked ahead of the step.
	if ( watch.take( { sequence: 1, kind: "stat" } ) ) ticks.reset();
	const command = ticks.step( {
		offered: { stat: true, mastery: true, skills: true },
		progression: { masteries: [ { id: 257, level: 0 } ], statPoints: 177, skillPoints: 2000000 },
		masteryCosts: { 1: 1 },
		trainingPending: false,
		training: { reason: () => "" },
		learned: [],
		learnable: () => []
	}, 1000 );
	assert.equal( command, null );
	assert.equal( ticks.stat(), null );
	assert.equal( ticks.maxMastery( 257 ), false );
	assert.equal( ticks.maxSkills( 257 ), false );
	assert.equal( ticks.active(), false );
});
