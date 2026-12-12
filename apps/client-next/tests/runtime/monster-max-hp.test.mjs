/*
===========================================================================

monster-max-hp.test.mjs - the server-told maximum of a monster's hit points

Port-only (0x3FF0): a monster one of the shard's own modes made stronger
gets its maximum told, so its gauges move from the first hit. Covers the
entity journal's admission (before and after the spawn, despawn, resets,
the bound, a malformed word) and the readers of the maximum.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import { defined } from "../helpers/defined.mjs";
const { createEntities } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/entities/entities.ts"
);
const { createWorldCore } = await import( "../../src/engine/runtime/simulation/worker/session/world/core.ts" );
const { monsterMaximumHp, targetStatus } = await import( "../../src/engine/foundation/ui/target-status.ts" );
const { quickStatus } = await import( "../../src/engine/foundation/ui/quick-status.ts" );
const { defaultGameOptions } = await import( "../../src/engine/foundation/gameplay/game-options.ts" );
const { ingameMacroTarget } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/target.ts"
);

const OP_MONSTER_MAX_HP = 0x3ff0;
const PENDING_BOUND = 512;
// One Mangyang (reference maximum 54, grade 0) as an object list.
const fixture = JSON.parse(
	fs.readFileSync(
		new URL( "../../../server/internal/game/enterworld/testdata/monster_spawn_fixture.json", import.meta.url ),
		"utf8"
	)
);
const bootstrap = {
	protocolVersion: 2,
	nativeResult: 1,
	refObjSnapshot: fixture.refObjSnapshot,
	localPlayerEntry: { modelRef: 1933, startProfile: { regionId: 25256, x: 1, y: 2, z: 3, angle: 0 } }
};
const list = fixture.packets.map( p => ({ opcode: p.opcode, payload: Buffer.from( p.payloadHex, "hex" ) }) );
const MONSTER_GID = defined( list.find( row => row.opcode === 0x3417 ) ).payload.readUInt32LE( 4 );

/*
================
notice
================
*/
function notice( gid, maximum ) {
	const payload = Buffer.alloc( 8 );
	payload.writeUInt32LE( gid, 0 );
	payload.writeUInt32LE( maximum, 4 );
	return { opcode: OP_MONSTER_MAX_HP, payload };
}

/*
================
despawn
================
*/
function despawn( gid ) {
	const payload = Buffer.alloc( 4 );
	payload.writeUInt32LE( gid );
	return { opcode: 0x36ab, payload };
}

/*
================
entered

An entity journal after its bootstrap, its first batch taken.
================
*/
function entered() {
	const owner = createEntities();
	owner.bootstrap( bootstrap );
	flush( owner );
	return owner;
}

/*
================
flush
================
*/
function flush( owner ) {
	const batch = owner.take();
	if ( batch ) owner.ack( batch.sequence );
	return batch;
}

test("a told maximum reaches a standing monster and its published row", () => {
	const owner = entered();
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined, "a native monster carries none" );
	flush( owner );
	owner.receive( notice( MONSTER_GID, 5400 ) );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, 5400 );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHp, 54, "the reference row's figure stays" );
	const states = defined( flush( owner ) ).events.filter( e => e.kind === "state" );
	assert.deepEqual( states.map( e => e.entity.maxHpTotal ), [ 5400 ] );
	owner.receive( notice( MONSTER_GID, 5400 ) );
	assert.equal( owner.take(), null, "the same word again publishes nothing" );
	assert.deepEqual( owner.takeDegradations(), [] );
	owner.dispose();
});

test("a maximum told ahead of the spawn waits for it", () => {
	const owner = entered();
	owner.receive( notice( MONSTER_GID, 5400 ) );
	assert.equal( owner.read( MONSTER_GID ), undefined );
	for ( const row of list ) owner.receive( row );
	const spawn = defined( flush( owner ) ).events.find( e => e.kind === "spawn" );
	assert.equal( defined( spawn ).entity.maxHpTotal, 5400, "the spawn itself carries it" );
	// The entry was the spawn's: the gid's next life starts without one.
	owner.receive( despawn( MONSTER_GID ) );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined );
	owner.dispose();
});

test("a despawn and every reset drop a waiting maximum", () => {
	const owner = entered();
	owner.receive( notice( MONSTER_GID, 5400 ) );
	owner.receive( despawn( MONSTER_GID ) );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined, "despawn" );
	owner.receive( despawn( MONSTER_GID ) );

	owner.receive( notice( MONSTER_GID, 5400 ) );
	owner.receive( { opcode: 0x3369, payload: Buffer.alloc( 2 ) } );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined, "region reset" );

	owner.receive( despawn( MONSTER_GID ) );
	owner.receive( notice( MONSTER_GID, 5400 ) );
	owner.bootstrap( bootstrap );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined, "world re-entry" );

	owner.receive( despawn( MONSTER_GID ) );
	owner.receive( notice( MONSTER_GID, 5400 ) );
	owner.clear();
	owner.bootstrap( bootstrap );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined, "session reset" );
	owner.dispose();
});

test("the waiting maxima are bounded and shed the oldest", () => {
	const owner = entered();
	owner.receive( notice( MONSTER_GID, 5400 ) );
	for ( let i = 1; i < PENDING_BOUND; i++ ) owner.receive( notice( 0x7000000 + i, 9 ) );
	// Told again, the monster's word is the newest; one more sheds another.
	owner.receive( notice( MONSTER_GID, 6000 ) );
	owner.receive( notice( 0x7000000, 9 ) );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, 6000 );
	owner.receive( despawn( MONSTER_GID ) );

	owner.receive( notice( MONSTER_GID, 5400 ) );
	for ( let i = 0; i < PENDING_BOUND; i++ ) owner.receive( notice( 0x7100000 + i, 9 ) );
	for ( const row of list ) owner.receive( row );
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined, "the oldest word left" );
	owner.dispose();
});

test("a malformed maximum is degraded, not fatal", () => {
	const owner = entered();
	for ( const row of list ) owner.receive( row );
	const bad = [
		{ opcode: OP_MONSTER_MAX_HP, payload: Buffer.alloc( 0 ) },
		{ opcode: OP_MONSTER_MAX_HP, payload: notice( MONSTER_GID, 5400 ).payload.subarray( 0, 7 ) },
		{
			opcode: OP_MONSTER_MAX_HP,
			payload: Buffer.concat( [ notice( MONSTER_GID, 5400 ).payload, Buffer.alloc( 1 ) ] )
		},
		notice( 0, 5400 ),
		notice( MONSTER_GID, 0 )
	];
	for ( const frame of bad ) {
		owner.receive( frame );
		const reports = owner.takeDegradations();
		assert.deepEqual( reports.map( d => d.code ), [ "monster-max-hp-malformed" ] );
		assert.equal( reports[0].frame, frame, "the report carries the frame" );
	}
	assert.equal( defined( owner.read( MONSTER_GID ) ).maxHpTotal, undefined );
	owner.dispose();
});

test("the world dispatcher hands the word to the entity journal", () => {
	const core = createWorldCore( () => {} );
	core.bootstrap( { ...bootstrap, character: { name: "fixture", skills: [] } } );
	for ( const row of list ) core.receive( row, 0 );
	core.receive( notice( MONSTER_GID, 5400 ), 0 );
	core.step( 0, false );
	const batch = defined( core.take() );
	assert.ok(
		batch.events.some( e =>
			(e.kind === "state" || e.kind === "spawn") && e.entity.gid === MONSTER_GID && e.entity.maxHpTotal === 5400
		)
	);
	core.receive( { opcode: OP_MONSTER_MAX_HP, payload: Buffer.alloc( 3 ) }, 0 );
	core.dispose();
});

test("every reader of a monster's maximum prefers the told one", () => {
	const monster = {
		gid: 9,
		kind: "monster",
		name: "Mob",
		level: 10,
		heading: 0,
		regionId: 1,
		x: 0,
		y: 0,
		z: 0,
		refObjId: 1,
		maxHp: 1000,
		rarity: 4,
		rarityAuxIcon: 1
	};
	const told = { ...monster, maxHpTotal: 800000 };
	assert.equal( monsterMaximumHp( monster ), 1000 * 20 * 10, "untold: the row's by grade and party" );
	assert.equal( monsterMaximumHp( told ), 800000 );
	assert.equal( monsterMaximumHp( { ...told, rarity: 2 } ), 800000, "a grade the client cannot size is still told" );

	// The gauge over the head, also inside a climb whose floor would scale the row.
	// Only the fields the gauge reads.
	/** @type {any} */
	const game = { localGid: 1, target: 9, vitals: [ { gid: 9, hp: 400000 } ] };
	const options = { ...defaultGameOptions(), monsterStatus: true };
	assert.deepEqual( quickStatus( monster, undefined, game, options ), { hp: 1 }, "untold: stands still at full" );
	assert.deepEqual( quickStatus( told, undefined, game, options ), { hp: 0.5 } );
	assert.deepEqual(
		quickStatus( told, undefined, { ...game, tower: { hpPercent: 400 } }, options ),
		{ hp: 0.5 },
		"the told maximum is whole: no floor factor on top"
	);

	// The target window's gauge.
	const node = name => ({ name, rect: [ 0, 0, 1, 1 ] });
	/** @type {any} */
	const layouts = {
		iftargetwindow: {
			GDR_TW_COMMONENEMY: node( "frame" ),
			GDR_TW_SPECIALMOBWND: node( "mob" ),
			GDR_TW_CLOSE: node( "x" )
		},
		iftw_specialmob: Object.fromEntries(
			[ "GEM", "TEXT_ID", "LEVEL", "ICON", "TEXT_LEV", "GAUGE_HPGAUGE" ].map(
				n => [ "GDR_TWSM_" + n, node( n ) ]
			)
		)
	};
	const gauge = entity =>
		defined(
			defined( targetStatus( layouts, entity, 10, 400000, k => k, s => s.length, "" ) ).images.find( i =>
				i.fraction !== undefined
			)
		).fraction;
	assert.equal( gauge( monster ), 1 );
	assert.equal( gauge( told ), 0.5 );

	// The Ingame Macro's strongest-first priority.
	const local = { ...monster, gid: 1, kind: "local-player" };
	const strongByRow = { ...monster, gid: 10, maxHp: 3000, x: 5 }, strongByWord = { ...told, x: 9 };
	assert.equal(
		defined( ingameMacroTarget( [ strongByRow, strongByWord ], local, local, 100, undefined, "highest" ) ).gid,
		9
	);
});
