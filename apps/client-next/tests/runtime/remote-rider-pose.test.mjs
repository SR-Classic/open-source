/*
===========================================================================

remote-rider-pose.test.mjs - another rider stands where its ride ended

A player rode up to another player and stepped down; on the watcher's
screen the rider appeared back where it had mounted and slid from there on
its next walk. A horse killed or dismissed under its rider did the same.
While a remote row rides, its movement moves the mount's row (85E000
resolves the ridden actor) and its own row keeps the pose it mounted at;
the ride's end now puts the rider's row where the mount stands, as native's
one mover leaves it.

The ride state does not read the rider's kind, so the fixture's rider is a
second spawned row: no peer appearance is needed to show the pose.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
const { createEntities } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/entities/entities.ts"
);
const REGION = 257;
const RIDER_GID = 55;
const MOUNT_GID = 123;
const NPC_REF = 1;
const START = { regionId: REGION, x: 100, y: 0, z: 100, angle: 0 };
const END = { regionId: REGION, x: 300, y: 0, z: 140, angle: 0 };
// Long enough for the ride from START to END at the fixture's run speed.
const RIDE_MS = 10000;
const STEP_MS = 100;

/*
================
flush
================
*/
function flush( owner, now ) {
	owner.step( now );
	const batch = owner.take();
	if ( batch ) owner.ack( batch.sequence );
	return batch?.events ?? [];
}

/*
================
spawn

A 0x30D7 spawn of a walking row at START.
================
*/
function spawn( gid ) {
	const p = Buffer.alloc( 49 );
	p.writeUInt32LE( NPC_REF, 0 );
	p.writeUInt32LE( gid, 4 );
	p.writeUInt16LE( REGION, 8 );
	p.writeFloatLE( START.x, 10 );
	p.writeFloatLE( START.y, 14 );
	p.writeFloatLE( START.z, 18 );
	p[25] = 3;
	p.writeFloatLE( 20, 32 );
	p.writeFloatLE( 50, 36 );
	p.writeFloatLE( 100, 40 );
	p[45] = 1;
	return { opcode: 0x30d7, payload: p };
}

/*
================
ride

The 0xB4B5 ride result: [1][u32 rider][u8 state][u32 mount].
================
*/
function ride( mounted ) {
	const p = Buffer.alloc( 10 );
	p[0] = 1;
	p.writeUInt32LE( RIDER_GID, 1 );
	p[5] = mounted ? 1 : 0;
	p.writeUInt32LE( MOUNT_GID, 6 );
	return { opcode: 0xb4b5, payload: p };
}

/*
================
walkTo

A source-less 0xB738 destination naming the rider:
[u32 gid][1][u16 region][i16 x][i16 y][i16 z][0].
================
*/
function walkTo( pose ) {
	const p = Buffer.alloc( 14 );
	p.writeUInt32LE( RIDER_GID, 0 );
	p[4] = 1;
	p.writeUInt16LE( pose.regionId, 5 );
	p.writeInt16LE( pose.x, 7 );
	p.writeInt16LE( pose.y, 9 );
	p.writeInt16LE( pose.z, 11 );
	return { opcode: 0xb738, payload: p };
}

/*
================
lastState

The last published row of gid in a batch's events.
================
*/
function lastState( events, gid ) {
	return events.filter( e => e.kind === "state" && e.entity.gid === gid ).at( -1 )?.entity;
}

/*
================
riddenToEnd

An entity owner in which a remote rider mounted at START and rode to END,
with open ground everywhere. Returns the owner (as core) and the time the
ride has reached.
================
*/
function riddenToEnd() {
	const core = createEntities( undefined, undefined, undefined, ( _from, to ) => to );
	core.bootstrap( {
		protocolVersion: 2,
		nativeResult: 1,
		refObjSnapshot: [ { refObjId: NPC_REF, kind: "npc" } ],
		localPlayerEntry: { modelRef: 1933, startProfile: { ...START, x: 1, z: 3 } }
	} );
	flush( core, 0 );
	core.receive( spawn( MOUNT_GID ), 0 );
	core.receive( spawn( RIDER_GID ), 0 );
	core.receive( ride( true ), 10 );
	core.receive( walkTo( END ), 20 );
	let mount;
	for ( let now = 20; now <= RIDE_MS; now += STEP_MS ) mount = lastState( flush( core, now ), MOUNT_GID ) ?? mount;
	assert.ok(
		mount && Math.abs( mount.x - END.x ) < 1 && Math.abs( mount.z - END.z ) < 1,
		`the fixture's ride ends at ${mount?.x},${mount?.z}, not at END`
	);
	return { core, now: RIDE_MS };
}

/*
================
assertAtEnd
================
*/
function assertAtEnd( rider ) {
	assert.ok( rider, "the ride's end publishes the rider's row" );
	assert.equal( rider.mountedOn, undefined );
	assert.equal( rider.regionId, END.regionId );
	assert.ok(
		Math.abs( rider.x - END.x ) < 1 && Math.abs( rider.z - END.z ) < 1,
		`the rider stands at ${rider.x},${rider.z}; the ride ended at ${END.x},${END.z}`
	);
	assert.equal( rider.movementPath, undefined );
}

test("a remote rider that steps down stands where its mount stopped", () => {
	const { core, now } = riddenToEnd();
	core.receive( ride( false ), now + 100 );
	assertAtEnd( lastState( flush( core, now + 100 ), RIDER_GID ) );
	core.dispose();
});

test("a remote rider whose mount goes away stands where the mount was", () => {
	const { core, now } = riddenToEnd();
	const gone = Buffer.alloc( 4 );
	gone.writeUInt32LE( MOUNT_GID, 0 );
	core.receive( { opcode: 0x36ab, payload: gone }, now + 100 );
	assertAtEnd( lastState( flush( core, now + 100 ), RIDER_GID ) );
	core.dispose();
});

test("a remote rider's next walk starts where the ride ended", () => {
	const { core, now } = riddenToEnd();
	core.receive( ride( false ), now + 100 );
	flush( core, now + 100 );
	core.receive( walkTo( { ...END, x: END.x + 50 } ), now + 200 );
	const rider = lastState( flush( core, now + 200 ), RIDER_GID );
	assert.ok( rider?.movementPath, "the walk publishes a path" );
	assert.ok(
		Math.abs( rider.movementPath.from.x - END.x ) < 1 && Math.abs( rider.movementPath.from.z - END.z ) < 1,
		`the walk starts at ${rider.movementPath.from.x},${rider.movementPath.from.z}`
	);
	core.dispose();
});
