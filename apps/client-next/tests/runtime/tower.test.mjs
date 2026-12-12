/*
===========================================================================

tower.test.mjs - the Tower of Death's lane, its health rule and its plate

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). The lane turns the server's
state into moments on the worker's clock and refuses a malformed body,
and sends the player's choice only while his climb rests;
the health of a floor's monsters is scaled by the floor's strength and by
nothing outside a climb; the plate writes the floor, the kills of the
climb, the clock and what is secured.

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
const { createTower, decodeTowerState, presentTower, OP_TOWER_CHOICE, OP_TOWER_STATE } = await load(
	"runtime/simulation/worker/session/world/gameplay/tower/tower.ts"
);
const { towerChoiceOf, towerLive, towerHpPercent, towerMaxHp, towerResting, TOWER_CONTINUE_ID, TOWER_LEAVE_ID } =
	await load( "foundation/ui/tower-layout.ts" );
const { quickStatus } = await load( "foundation/ui/quick-status.ts" );
const { defaultGameOptions } = await load( "foundation/gameplay/game-options.ts" );
const { createTowerHud, paintTowerHud, paintTowerResult } = await load( "runtime/ui/hud/tower-hud.ts" );
const { towerResultOpen, TOWER_RESULT_CLOSE_ID } = await load( "foundation/ui/tower-layout.ts" );
const { classicMenuPlate } = await load( "foundation/ui/classic-menu-layout.ts" );
const { tooltipItems } = await load( "foundation/ui/tooltip-target.ts" );

/*
================
frame

A 0x3FE5 frame of the given body.
================
*/
function frame( body ) {
	return { opcode: OP_TOWER_STATE, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}
const running = {
	version: 1,
	floor: 27,
	passed: 26,
	kills: 1840,
	secured: 25,
	remainingMs: 134000,
	hpPercent: 400
};

test("the lane turns the server's times into moments on the worker's clock", () => {
	const lane = createTower();
	assert.equal( lane.state(), null );
	assert.equal( lane.receive( { opcode: 0x3fe4, payload: new Uint8Array() }, 0 ), false );
	assert.equal( lane.receive( frame( { ...running, countdownMs: 3000 } ), 10000 ), true );
	const state = lane.state();
	assert.equal( state.floor, 27 );
	assert.equal( state.kills, 1840 );
	assert.equal( state.secured, 25 );
	assert.equal( state.fightAt, 13000 );
	assert.equal( state.endsAt, 147000 );
	assert.equal( state.result, "" );
	assert.ok( towerLive( state, 14000 ), "a fresh state is shown" );
	assert.equal( towerLive( state, state.expiresAt ), null, "a state the server stopped repeating is not" );
	lane.receive( frame( running ), 20000 );
	assert.equal( lane.state().fightAt, 20000 );
	assert.ok( lane.state().sequence > state.sequence );
	lane.clear();
	assert.equal( lane.state(), null );
});

test("a malformed state is a protocol error", () => {
	for (
		const body of [
			{ ...running, version: 2 },
			{ ...running, floor: 0 },
			{ ...running, kills: -1 },
			{ ...running, hpPercent: 0 },
			{ ...running, remainingMs: 1.5 },
			{ ...running, result: "WON" },
			{ ...running, breakMs: -5 },
			{ ...running, boss: 1 },
			{ ...running, reward: 7 },
			{ ...running, rewards: [ { name: "Blade", count: 1, where: "FLOOR" } ] },
			{ ...running, rewards: [ { name: "Blade", count: -1 } ] },
			{ ...running, id: 1.5 }
		]
	) {
		assert.throws( () => decodeTowerState( frame( body ).payload ), /tower state/i );
	}
	assert.throws( () => decodeTowerState( new Uint8Array( 300000 ) ), /limit/ );
});

test("a floor's strength scales a monster's health only inside a climb", () => {
	const lane = createTower();
	lane.receive( frame( running ), 0 );
	const climb = lane.state();
	assert.equal( towerHpPercent( undefined ), 100 );
	assert.equal( towerMaxHp( 1000, undefined ), 1000 );
	assert.equal( towerHpPercent( climb ), 400 );
	assert.equal( towerMaxHp( 1000, climb ), 4000 );
	lane.receive( frame( { ...running, result: "DEATH" } ), 0 );
	assert.equal( towerMaxHp( 1000, lane.state() ), 1000, "a finished climb's monsters are gone" );
	// The gauge over the selected monster: half of the floor's health reads half.
	const monster = {
		gid: 9,
		kind: "monster",
		name: "Mob",
		heading: 0,
		regionId: 1,
		x: 0,
		y: 0,
		z: 0,
		maxHp: 1000,
		rarity: 0
	};
	const game = { localGid: 1, target: 9, vitals: [ { gid: 9, hp: 2000 } ] };
	const options = { ...defaultGameOptions(), monsterStatus: true };
	assert.deepEqual(
		quickStatus( monster, undefined, game, options ),
		{ hp: 1 },
		"outside a climb the table's health rules"
	);
	assert.deepEqual( quickStatus( monster, undefined, { ...game, tower: climb }, options ), { hp: 0.5 } );
});

/*
================
plateTexts

Every text the plate writes for a state at now.
================
*/
function plateTexts( state, now, controls = [] ) {
	const texts = [];
	const kit = {
		w: 1600,
		h: 900,
		now,
		white: [ 1, 1, 1, 1 ],
		quads: [],
		controls,
		blocks: [],
		rect() {},
		textQuads( value ) {
			texts.push( value );
			return [];
		}
	};
	paintTowerHud( kit, state );
	assert.equal( kit.blocks.length, 1, "the plate takes its place on the screen" );
	return texts;
}

test("the plate writes the floor, the climb's kills, the clock and what is secured", () => {
	const lane = createTower();
	lane.receive( frame( { ...running, countdownMs: 3000 } ), 0 );
	const waiting = plateTexts( lane.state(), 500 );
	assert.ok( waiting.includes( "FLOOR 27" ) );
	assert.ok( waiting.includes( "1840" ) );
	assert.ok( waiting.includes( "02:14" ), "the clock stands at the whole floor time before the first wave" );
	assert.ok( waiting.includes( "Floor 27 starts in 3" ) );
	const fighting = plateTexts( lane.state(), 63000 );
	assert.ok( fighting.includes( "01:14" ) );
	assert.ok( fighting.includes( "Secured reward: Floor 25" ) );
	lane.receive( frame( { ...running, secured: 0, passed: 3, floor: 4 } ), 0 );
	assert.ok( plateTexts( lane.state(), 1000 ).includes( "No reward secured yet" ) );
	lane.receive( frame( { ...running, result: "TIME" } ), 0 );
	assert.ok( plateTexts( lane.state(), 1000 ).includes( "Time ran out - floors cleared: 26" ) );
});

test("a rest shows its clock and two buttons, and only a resting climb sends a choice", () => {
	const lane = createTower();
	lane.receive( frame( running ), 0 );
	assert.equal( lane.choice( 1 ), null, "a climb that fights takes no choice" );
	assert.equal( towerResting( lane.state(), 1000 ), false );
	const fighting = [];
	plateTexts( lane.state(), 1000, fighting );
	assert.equal( fighting.length, 0, "no button outside a rest" );
	lane.receive( frame( { ...running, floor: 25, passed: 25, breakMs: 299000 } ), 1000 );
	const rest = lane.state();
	assert.equal( rest.restEndsAt, 300000 );
	assert.ok( towerResting( rest, 2000 ) );
	const controls = [];
	const texts = plateTexts( rest, 2000, controls );
	assert.ok( texts.includes( "REST" ) && texts.includes( "04:58" ), "the clock counts the rest down" );
	assert.ok( texts.includes( "Floor 25 cleared. Go on or leave?" ) );
	lane.receive(
		frame( { ...running, floor: 25, passed: 25, breakMs: 299000, reward: "5-13 items (+3 to +7)" } ),
		1000
	);
	assert.ok(
		plateTexts( lane.state(), 2000 ).includes( "Leave now: 5-13 items (+3 to +7)" ),
		"the rest names what leaving pays"
	);
	lane.receive( frame( { ...running, floor: 25, passed: 25, breakMs: 299000 } ), 1000 );
	assert.deepEqual( controls.map( control => control.id ), [ TOWER_CONTINUE_ID, TOWER_LEAVE_ID ] );
	assert.deepEqual( [ towerChoiceOf( TOWER_CONTINUE_ID ), towerChoiceOf( TOWER_LEAVE_ID ), towerChoiceOf( "x" ) ], [
		1,
		2,
		null
	] );
	const sent = lane.choice( 2 );
	assert.equal( sent.opcode, OP_TOWER_CHOICE );
	assert.deepEqual( [ ...sent.payload ], [ 2 ] );
	lane.receive( frame( { ...running, result: "LEFT" } ), 3000 );
	assert.equal( lane.choice( 1 ), null, "a finished climb takes no choice" );
});

test("the plate names the boss and his health follows his own strength", () => {
	const lane = createTower();
	lane.receive( frame( { ...running, floor: 25, boss: true, hpPercent: 2 } ), 0 );
	assert.equal( lane.state().boss, true );
	assert.ok( plateTexts( lane.state(), 1000 ).includes( "Defeat the boss of floor 25!" ) );
	assert.equal( towerMaxHp( 100000, lane.state() ), 2000 );
});

test("a finished climb opens a result window that lists what it paid until it is closed", () => {
	const lane = createTower();
	const result = {
		...running,
		result: "DEATH",
		id: 4711,
		closeMs: 20000,
		rewards: [
			{ name: "Blade", count: 1, plus: 3 },
			{ name: "HP Recovery Potion (Large)", count: 50, where: "STORAGE" },
			{ name: "Ring", count: 1, where: "LOST" }
		]
	};
	lane.receive( frame( result ), 1000 );
	const state = lane.state();
	assert.deepEqual( [ state.id, state.closesAt, state.expiresAt, state.rewards.length ], [ 4711, 21000, 6000, 3 ] );
	assert.deepEqual( state.rewards[0], { name: "Blade", count: 1, plus: 3, where: "" } );
	assert.ok( towerResultOpen( state, 0 ), "a named result opens its window" );
	assert.equal( towerResultOpen( state, 4711 ), false, "the result the player closed stays closed" );
	assert.equal( towerResultOpen( lane.state(), 4712 ), true, "another climb's result opens again" );
	const texts = [], controls = [];
	const kit = {
		w: 1600,
		h: 900,
		now: 3500,
		white: [ 1, 1, 1, 1 ],
		quads: [],
		controls,
		blocks: [],
		rect() {},
		textQuads( value ) {
			texts.push( value );
			return [];
		}
	};
	paintTowerResult( kit, state );
	for (
		const want of [
			"TOWER OF DEATH",
			"You fell on floor 27",
			"Floors cleared: 26     Kills: 1840",
			"Reward of floor 25",
			"Blade (+3)",
			"x 50",
			"to storage",
			"lost: no room",
			"Close (18)"
		]
	) {
		assert.ok( texts.includes( want ), "the window writes: " + want );
	}
	assert.deepEqual( controls.map( control => control.id ), [ TOWER_RESULT_CLOSE_ID ] );
	// With the items sent whole, the window shows pictures instead of names.
	const preview = row => ({ refObjId: row.refObjId, name: row.name, quantity: 1, body: row.body.length });
	const whole = {
		...result,
		rewards: result.rewards.map( ( line, index ) => ({
			...line,
			refObjId: 100 + index,
			typeFlags: 7,
			body: [ 1, 2, 3 ]
		}) )
	};
	lane.receive( frame( whole ), 1000, preview );
	assert.deepEqual( lane.state().rewards[1].item, {
		refObjId: 101,
		name: "HP Recovery Potion (Large)",
		quantity: 1,
		body: 3
	} );
	const shownAs = presentTower( lane.state(), item => ({ ...item, icon: "icon/" + item.refObjId + ".ddj" }) );
	assert.equal( shownAs.rewards[2].item.icon, "icon/102.ddj", "the snapshot gives every item its picture" );
	assert.equal( presentTower( state, item => item ), state, "a result without items is not copied" );
	const painted = [];
	texts.length = 0;
	controls.length = 0;
	paintTowerResult( kit, shownAs, ( id, item, r ) => painted.push( [ id, item.refObjId, r[2] ] ) );
	assert.deepEqual( painted, [
		[ "tower-reward-item:0", 100, 32 ],
		[ "tower-reward-item:1", 101, 32 ],
		[ "tower-reward-item:2", 102, 32 ]
	] );
	assert.ok( !texts.includes( "Blade (+3)" ), "pictures replace the list of names" );
	assert.ok( texts.includes( "1 item went to your storage. 1 item was lost: no room." ) );
	assert.throws(
		() =>
			decodeTowerState(
				frame( { ...whole, rewards: [ { name: "x", count: 1, refObjId: 0, body: [ 1 ] } ] } ).payload,
				preview
			),
		/tower state/i
	);
	lane.receive( frame( result ), 1000 );
	// The server's last sending carries little time: the state then ends with it.
	lane.receive( frame( { ...result, closeMs: 1000 } ), 20000 );
	assert.equal( lane.state().expiresAt, 21000 );
	// The character's best floor ever stands beside the climb's numbers.
	lane.receive( frame( { ...result, best: 31 } ), 1000 );
	texts.length = 0;
	paintTowerResult( kit, lane.state() );
	assert.ok( texts.includes( "Floors cleared: 26     Kills: 1840     Best: 31" ) );
	// A climb that secured nothing says so.
	lane.receive( frame( { ...running, floor: 3, passed: 2, secured: 0, result: "TIME", id: 5, closeMs: 20000 } ), 0 );
	texts.length = 0;
	paintTowerResult( kit, lane.state() );
	assert.ok( texts.includes( "No reward: clear floor 5 to secure one" ) );
});

test("a rest shows the items leaving pays, and a hover finds each of them", () => {
	const lane = createTower();
	const preview = row => ({ refObjId: row.refObjId, name: row.name, quantity: 1 });
	const rest = {
		...running,
		floor: 5,
		passed: 5,
		secured: 5,
		breakMs: 300000,
		reward: "1-3 items (+0 to +3), supplies",
		rewards: [
			{ name: "Blade", count: 1, plus: 2, refObjId: 100, typeFlags: 7, body: [ 1 ] },
			{ name: "HP Recovery Potion (Large)", count: 50, refObjId: 101, typeFlags: 9, body: [ 2 ] }
		]
	};
	lane.receive( frame( rest ), 0, preview );
	const state = lane.state();
	const painted = [], controls = [];
	const texts = [];
	const kit = {
		w: 1600,
		h: 900,
		now: 1000,
		white: [ 1, 1, 1, 1 ],
		quads: [],
		controls,
		blocks: [],
		rect() {},
		textQuads( value ) {
			texts.push( value );
			return [];
		}
	};
	paintTowerHud( kit, state, ( id, item ) => painted.push( [ id, item.refObjId ] ) );
	assert.deepEqual( painted, [ [ "tower-reward-item:0", 100 ], [ "tower-reward-item:1", 101 ] ] );
	assert.ok( texts.includes( "Floor 5 cleared. Leave with this reward or go on?" ) );
	assert.equal( controls.length, 2, "the two buttons stay under the items" );
	assert.ok( kit.blocks[0][3] > 84 + 40, "the plate grew by the items' rows" );
	// The hover over a cell resolves to that reward's item, in the rest and in the result.
	const game = { tower: state, inventory: [] };
	assert.deepEqual( tooltipItems( "tower-reward-item:1", game, 0 ), [ state.rewards[1].item ] );
	assert.deepEqual( tooltipItems( "tower-reward-item:9", game, 0 ), [] );
	assert.deepEqual( tooltipItems( "tower-reward-item:0", { inventory: [] }, 0 ), [] );
	// Items the lane could not make whole leave the tier's summary.
	lane.receive( frame( rest ), 0 );
	texts.length = 0;
	paintTowerHud( { ...kit, blocks: [] }, lane.state() );
	assert.ok( texts.includes( "Leave now: 1-3 items (+0 to +3), supplies" ) );
});

/*
================
one place on every screen

The mode plates stand right of the target's window at every width, never
over the player's own health at the left edge; narrower screens get a
narrower plate that still holds its buttons and items.
================
*/
test("a mode's plate stands at the same place on every screen and holds its buttons", () => {
	const TARGET_HALF = 130, MINIMAP_ROOM = 230;
	for ( const w of [ 3840, 2560, 1920, 1720, 1600, 1536, 1440, 1366, 1280, 1200 ] ) {
		for ( const least of [ 240, 254 ] ) {
			const plate = classicMenuPlate( w, 500, least );
			if ( w - MINIMAP_ROOM - (w / 2 + TARGET_HALF) < least ) continue;
			assert.deepEqual( [ plate.left, plate.top ], [ w / 2 + TARGET_HALF, 4 ], "width " + w );
			assert.ok( plate.width >= least && plate.left + plate.width <= w - MINIMAP_ROOM, "width " + w );
		}
	}
	// Too narrow for that place: under the target's window, whole on the screen.
	const low = classicMenuPlate( 1024, 440, 240 );
	assert.ok( low.top > 4 && low.left >= 0 && low.left + low.width <= 1024 );
	const lane = createTower(), preview = row => ({ refObjId: row.refObjId, name: row.name, quantity: 1 });
	const items = Array.from(
		{ length: 9 },
		( _, i ) => ({ name: "Blade", count: 1, plus: 2, refObjId: 100 + i, typeFlags: 7, body: [ 1 ] })
	);
	lane.receive(
		frame( { ...running, floor: 5, passed: 5, secured: 5, breakMs: 60000, rewards: items } ),
		0,
		preview
	);
	for ( const w of [ 1920, 1366, 1280, 1024 ] ) {
		const cells = [], controls = [], blocks = [], texts = [];
		const kit = {
			w,
			h: 720,
			now: 1000,
			white: [ 1, 1, 1, 1 ],
			quads: [],
			controls,
			blocks,
			rect() {},
			textQuads( value ) {
				texts.push( value );
				return [];
			}
		};
		paintTowerHud( kit, lane.state(), ( id, item, r ) => cells.push( r ) );
		const [x, y, width, height] = blocks[0];
		assert.equal( cells.length, items.length );
		assert.equal( controls.length, 2 );
		for ( const r of [ ...cells, ...controls.map( control => control.rect ) ] ) {
			assert.ok( r[0] >= x && r[0] + r[2] <= x + width && r[1] >= y && r[1] + r[3] <= y + height, "width " + w );
		}
		assert.ok( controls[0].rect[0] + controls[0].rect[2] <= controls[1].rect[0], "the buttons stand apart" );
		assert.ok(
			texts.includes(
				w === 1280 || w === 1366 ?
					"Leave with this or go on?" :
					"Floor 5 cleared. Leave with this reward or go on?"
			)
		);
	}
});

test("the secured reward stays to be unfolded during the fight", () => {
	const lane = createTower();
	const preview = row => ({ refObjId: row.refObjId, name: row.name, quantity: 1 });
	const items = [ { name: "Blade", count: 1, plus: 2, refObjId: 100, typeFlags: 7, body: [ 1 ] } ];
	lane.receive( frame( { ...running, floor: 5, passed: 5, secured: 5, breakMs: 1000, rewards: items } ), 0, preview );
	// The next floor's states come without the items: the lane keeps them.
	lane.receive( frame( { ...running, floor: 6, passed: 5, secured: 5 } ), 2000, preview );
	assert.equal( lane.state().rewards.length, 1, "the secured floor's items are kept" );
	const hud = createTowerHud();
	assert.equal( hud.securedOpen(), false, "folded until the player unfolds it" );
	const paint = open => {
		const painted = [], controls = [], blocks = [];
		const kit = {
			w: 1600,
			h: 900,
			now: 3000,
			white: [ 1, 1, 1, 1 ],
			quads: [],
			controls,
			blocks,
			rect() {},
			textQuads: () => []
		};
		paintTowerHud( kit, lane.state(), id => painted.push( id ), open );
		return { painted, ids: controls.map( control => control.id ), height: blocks[0][3] };
	};
	const folded = paint( hud.securedOpen() );
	assert.deepEqual( [ folded.painted, folded.ids ], [ [], [ "tower-secured-toggle" ] ] );
	hud.toggleSecured();
	const open = paint( hud.securedOpen() );
	assert.deepEqual( open.painted, [ "tower-reward-item:0" ] );
	assert.ok( open.height > folded.height, "the plate grows by the items" );
	hud.toggleSecured();
	assert.equal( hud.securedOpen(), false );
	// Another secured floor without its items yet shows none of the old ones.
	lane.receive( frame( { ...running, floor: 11, passed: 10, secured: 10 } ), 4000, preview );
	assert.equal( lane.state().rewards.length, 0 );
	assert.deepEqual( paint( true ).ids, [], "nothing to unfold without items" );
});
