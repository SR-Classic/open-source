/*
===========================================================================

ride-scroll-tooltip.test.mjs - the server's SRO_SR_CLASSIC_RIDE_SCROLL_VALUES

Port-only, not native. With the server's table a
riding or transport scroll's tooltip names the moving speed and the
inventory slots of the creature it summons at the reader's level; without
the table, and for every other item, the tooltip gains nothing. The table
reaches the gameplay snapshot and clears on a native reentry.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { decodeRideScrollValues, rideScrollStepFor, rideScrollTooltip } = await import(
	sourceFileUrl( "src/engine/foundation/ui/ride-scroll-tooltip.ts" ).href
);
const { createGameplay } = await import(
	sourceFileUrl( "src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts" ).href
);

const HORSE = 2129, TRANSPORT = 3900;
const TABLE = [
	{ item: HORSE, steps: [ { level: 0, speed: 90, slots: 0 } ] },
	{
		item: TRANSPORT,
		steps: [ { level: 1, speed: 40, slots: 30 }, { level: 20, speed: 45, slots: 60 }, {
			level: 40,
			speed: 50,
			slots: 140
		} ]
	}
];
const LABELS = { speed: "Moving speed", inventory: "Inventory", slots: "Slots" };
const values = rows => rows.map( row => row.value ).filter( value => value.trim() );

test("a riding scroll names its speed, a transport scroll also its slots", () => {
	const table = decodeRideScrollValues( TABLE );
	assert.deepEqual( values( rideScrollTooltip( HORSE, table, 33, LABELS ) ), [ "Moving speed: 9.0" ] );
	assert.deepEqual( values( rideScrollTooltip( TRANSPORT, table, 33, LABELS ) ), [
		"Moving speed: 4.5",
		"Inventory: 60 Slots"
	] );
});

test("a scroll whose creature grows shows the creature of the reader's level", () => {
	const steps = decodeRideScrollValues( TABLE )[1].steps;
	assert.equal( rideScrollStepFor( steps, 1 ).slots, 30 );
	assert.equal( rideScrollStepFor( steps, 19 ).slots, 30 );
	assert.equal( rideScrollStepFor( steps, 20 ).slots, 60 );
	assert.equal( rideScrollStepFor( steps, 39 ).speed, 45 );
	assert.equal( rideScrollStepFor( steps, 40 ).speed, 50 );
	assert.equal( rideScrollStepFor( steps, 90 ).slots, 140 );
	// Below the first step the first creature is what the scroll will give.
	assert.equal( rideScrollStepFor( steps, 0 ).slots, 30 );
});

test("off is native: no table, or another item, adds nothing", () => {
	assert.deepEqual( rideScrollTooltip( HORSE, undefined, 33, LABELS ), [] );
	assert.deepEqual( rideScrollTooltip( HORSE, decodeRideScrollValues( undefined ), 33, LABELS ), [] );
	assert.deepEqual( rideScrollTooltip( 77, decodeRideScrollValues( TABLE ), 33, LABELS ), [] );
	assert.deepEqual( rideScrollTooltip( undefined, decodeRideScrollValues( TABLE ), 33, LABELS ), [] );
});

test("a malformed table is refused", () => {
	assert.throws( () => decodeRideScrollValues( {} ) );
	assert.throws( () => decodeRideScrollValues( [ { item: 0, steps: [ { level: 0, speed: 1, slots: 0 } ] } ] ) );
	assert.throws( () => decodeRideScrollValues( [ { item: 5, steps: [] } ] ) );
	assert.throws( () => decodeRideScrollValues( [ TABLE[0], TABLE[0] ] ) );
	assert.throws( () =>
		decodeRideScrollValues( [ {
			item: 5,
			steps: [ { level: 20, speed: 1, slots: 0 }, { level: 20, speed: 1, slots: 0 } ]
		} ] )
	);
	assert.throws( () => decodeRideScrollValues( [ { item: 5, steps: [ { level: 0, speed: 1.5, slots: 0 } ] } ] ) );
});

test("the table and the two shard switches reach the snapshot and clear on a native reentry", () => {
	const game = createGameplay( () => {} );
	const pose = {
		gid: 7,
		refObjId: 1907,
		kind: "player",
		name: "Tester",
		regionId: 0x6b4f,
		x: 60,
		y: 10,
		z: 100,
		heading: 0
	};
	game.bootstrap( {
		simulationProtocolVersion: 1,
		rideScrollValues: TABLE,
		euTeamSuit: true,
		avatarOptionsOnce: true
	} );
	game.seed( pose );
	const on = game.take();
	assert.deepEqual( on?.rideScrollValues, TABLE );
	assert.equal( on?.euTeamSuit, true );
	assert.equal( on?.avatarOptionsOnce, true );
	game.bootstrap( { simulationProtocolVersion: 1 } );
	game.seed( pose );
	const off = game.take();
	assert.equal( off?.rideScrollValues, undefined );
	assert.equal( off?.euTeamSuit, undefined );
	assert.equal( off?.avatarOptionsOnce, undefined );
	game.dispose();
});
