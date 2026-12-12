/*
===========================================================================

world-boss.test.mjs - the world bosses' lane and the reward window's state

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). The lane keeps the bosses'
places, replaces them with every frame, keeps a kill's reward while frames
without one pass, and refuses a malformed body; the window opens for a
reward until its time is over or the player closed that one; a reward's
item is found for its tooltip.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createWorldBoss, decodeWorldBossState, presentWorldBoss, OP_WORLD_BOSS_STATE } = await load(
	"runtime/simulation/worker/session/world/gameplay/world-boss/world-boss.ts"
);
const { worldBossMarks, worldBossResultOpen, WORLD_BOSS_REWARD_ITEM_PREFIX } = await load(
	"foundation/ui/world-boss-layout.ts"
);
const { createWorldBossHud, worldBossWindow } = await load( "runtime/ui/hud/world-boss-hud.ts" );
const { tooltipItems } = await load( "foundation/ui/tooltip-target.ts" );

/*
================
frame

A 0x3FE6 frame of the given body.
================
*/
function frame( body ) {
	return { opcode: OP_WORLD_BOSS_STATE, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}
const marks = [
	{ event: "WEEKLY", region: 25225, x: 80, z: 1385, label: "World Boss" },
	{ event: "DAILY", region: 25223, x: 230, z: 120, label: "Daily Boss", alive: true }
];
const result = {
	id: 77,
	title: "Daily Boss",
	closeMs: 20000,
	exp: 3000000,
	sp: 3000,
	rewards: [
		{ name: "Elixir", count: 2 },
		{ name: "Blade", count: 1, plus: 5, where: "STORAGE", refObjId: 9, typeFlags: 3, body: [ 1, 2 ] }
	]
};
// The inventory's way from a preview row to an item, as the lane is handed it.
const preview = row => ({ refObjId: row.refObjId, typeFlags: row.typeFlags, name: row.name, slot: 0 });

test("the lane keeps the bosses' places and replaces them with every frame", () => {
	const lane = createWorldBoss();
	assert.equal( lane.receive( { opcode: 0x3fe5, payload: new Uint8Array() }, 0 ), false );
	assert.equal( lane.state(), null );
	assert.equal( lane.receive( frame( { version: 1, marks } ), 1000 ), true );
	assert.deepEqual( lane.state().marks, [
		{ event: "WEEKLY", regionId: 25225, x: 80, z: 1385, label: "World Boss", alive: false },
		{ event: "DAILY", regionId: 25223, x: 230, z: 120, label: "Daily Boss", alive: true }
	] );
	assert.equal( lane.state().result, undefined );
	lane.receive( frame( { version: 1, marks: [ marks[0] ] } ), 2000 );
	assert.equal( lane.state().marks.length, 1 );
	assert.deepEqual( worldBossMarks( lane.state() ), lane.state().marks );
	assert.deepEqual( worldBossMarks( undefined ), [] );
	lane.clear();
	assert.equal( lane.state(), null );
});

test("a kill's reward is kept while frames without one pass, on the worker's clock", () => {
	const lane = createWorldBoss();
	lane.receive( frame( { version: 1, marks, result } ), 5000, preview );
	const paid = lane.state().result;
	assert.equal( paid.closesAt, 25000 );
	assert.equal( paid.exp, 3000000 );
	assert.equal( paid.rewards.length, 2 );
	assert.equal( paid.rewards[0].item, undefined );
	assert.equal( paid.rewards[1].item.refObjId, 9 );
	assert.equal( paid.rewards[1].where, "STORAGE" );
	// The boss's mark changes for everyone a moment later: the reward stays.
	lane.receive( frame( { version: 1, marks: [] } ), 6000, preview );
	assert.equal( lane.state().result.id, 77 );
	assert.deepEqual( lane.state().marks, [] );
	const shown = presentWorldBoss( lane.state(), item => ({ ...item, name: "Shown " + item.name }) );
	assert.equal( shown.result.rewards[1].item.name, "Shown Blade" );
	assert.equal( shown.result.rewards[0].item, undefined );
});

test("a malformed body is a protocol error", () => {
	const bodies = [
		{ version: 2, marks },
		{ version: 1 },
		{ version: 1, marks: [ { ...marks[0], event: "MONTHLY" } ] },
		{ version: 1, marks: [ { ...marks[0], x: 4000 } ] },
		{ version: 1, marks: [ { ...marks[0], region: 0 } ] },
		{ version: 1, marks, result: { ...result, id: 0 } },
		{ version: 1, marks, result: { ...result, rewards: [ { name: "Blade", count: 1, where: "FLOOR" } ] } }
	];
	for ( const body of bodies ) {
		assert.throws( () => decodeWorldBossState( frame( body ).payload ), JSON.stringify( body ) );
	}
});

test("the reward window opens until its time is over or the player closed it", () => {
	const lane = createWorldBoss(), hud = createWorldBossHud();
	assert.equal( hud.open( undefined, 0 ), null );
	lane.receive( frame( { version: 1, marks, result } ), 5000, preview );
	const state = lane.state();
	assert.equal( hud.open( state, 6000 ).id, 77 );
	assert.equal( worldBossResultOpen( state, 0, 25000 ), null );
	hud.close( state );
	assert.equal( hud.open( state, 6000 ), null );
	// The next kill's reward opens again.
	lane.receive( frame( { version: 1, marks, result: { ...result, id: 78 } } ), 9000, preview );
	assert.equal( hud.open( lane.state(), 9500 ).id, 78 );
});

test("the window says what was paid", () => {
	const lane = createWorldBoss();
	lane.receive( frame( { version: 1, marks, result } ), 5000, preview );
	const model = worldBossWindow( lane.state().result );
	assert.equal( model.title, "DAILY BOSS" );
	assert.equal( model.lines[1].text, "EXP +3,000,000     SP +3,000" );
	assert.equal( model.heading.text, "Items" );
	assert.equal( model.itemPrefix, WORLD_BOSS_REWARD_ITEM_PREFIX );
	lane.receive( frame( { version: 1, marks, result: { id: 79, title: "World Boss", closeMs: 1 } } ), 5000 );
	const empty = worldBossWindow( lane.state().result );
	assert.equal( empty.lines[1].text, "No experience this time" );
	assert.equal( empty.heading.text, "No items this time" );
});

test("a reward's item is found for its tooltip", () => {
	const lane = createWorldBoss();
	lane.receive( frame( { version: 1, marks, result } ), 5000, preview );
	const game = { inventory: [], worldBoss: lane.state() };
	assert.equal( tooltipItems( WORLD_BOSS_REWARD_ITEM_PREFIX + 1, game, 0 )[0].refObjId, 9 );
	assert.deepEqual( tooltipItems( WORLD_BOSS_REWARD_ITEM_PREFIX + 0, game, 0 ), [] );
	assert.deepEqual( tooltipItems( WORLD_BOSS_REWARD_ITEM_PREFIX + 1, { inventory: [] }, 0 ), [] );
});
