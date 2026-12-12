/*
===========================================================================

auto-alchemy.test.mjs - Auto Alchemy's frames, its goals and its window

What the worker reads and sends, which percentages can be chosen for an
item, what a click in the window asks for, and how a fuse of the list is
seen and heard as one by hand. The window's drawing is looked at in the
game.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

/** @type {any} */
const worker = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/auto-alchemy/auto-alchemy.ts"
);
const { createAutoAlchemy, OP_AUTO_ALCHEMY_REQUEST, OP_AUTO_ALCHEMY_STATE } = worker;
/** @type {any} */
const goals = await import( "../../src/engine/foundation/gameplay/auto-alchemy.ts" );
const { autoAlchemyFollow, autoAlchemySight, autoAlchemyStats } = goals;
/** @type {any} */
const window = await import( "../../src/engine/runtime/ui/hud/auto-alchemy-hud.ts" );
const { createAutoAlchemyHud } = window;
const { createParamJobs } = await import( "../../src/engine/foundation/gameplay/param-job.ts" );
/** @type {any} */
const bag = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/inventory/alchemy/alchemy.ts"
);
const { createAlchemy } = bag;
/** @type {any} */
const tips = await import( "../../src/engine/foundation/ui/tooltip-target.ts" );
const { tooltipItems } = tips;

const WEAPON = 0x132c;
const MINUTES_30 = 1800000;

const frame = body => ({ opcode: OP_AUTO_ALCHEMY_STATE, payload: new TextEncoder().encode( JSON.stringify( body ) ) });
const state = more =>
	frame( {
		v: 1,
		k: "state",
		left: MINUTES_30,
		running: false,
		at: 0,
		hold: 2000,
		cancel: 1000,
		charging: false,
		elapsed: 0,
		stopping: false,
		slots: null,
		tries: 0,
		status: [],
		...more
	} );

/*
================
weapon

A sword whose physical attack (place 4) reads every stone's value as it
is and whose critical (place 6) runs from 3 to 16.
================
*/
function weapon( { slot = 20, plus = 0, attack = 0, critical = 0 } = {} ) {
	const fields = new Proxy( {
		itemClass: 1,
		varianceIntMin240: 0,
		varianceIntMax244: 310,
		varianceIntMin248: 0,
		varianceIntMax24c: 310,
		varianceIntMin294: 3,
		varianceIntMax298: 16
	}, { get: ( known, key ) => known[key] ?? 0 } );
	return {
		name: "Sword",
		slot,
		refObjId: 4000,
		typeFlags: WEAPON,
		quantity: 1,
		plus,
		durability: 50,
		variance: String( BigInt( attack ) << 20n | BigInt( critical ) << 30n ),
		magic: [],
		tooltip: { fields }
	};
}

const OPTIONS = {
	slot: 20,
	refObjId: 4000,
	ok: true,
	plus: 10,
	helps: [ "luck", "steady", "astral", "immortal" ],
	stats: [ 1, 2, 4, 6 ],
	blues: [ { id: 21, name: "MATTR_STR", now: 1, values: [ 1, 2, 3 ] } ]
};

const shard = more => ({
	endsAt: MINUTES_30,
	running: false,
	at: 0,
	tries: 0,
	status: [],
	holdMs: 2000,
	turnAt: 0,
	charging: false,
	cancelMs: 1000,
	stopping: false,
	options: null,
	asks: 0,
	...more
});

/*
================
dropped

A window with the weapon in it and its options known.
================
*/
function dropped( item = weapon() ) {
	const hud = createAutoAlchemyHud();
	hud.sync( "me", shard(), [ item ], 0 );
	hud.toggle();
	assert.deepEqual( hud.drop( "auto-alchemy:item", item ), {
		handled: true,
		command: { kind: "auto-alchemy", operation: "options", slot: 20 }
	} );
	hud.sync( "me", shard( { options: OPTIONS } ), [ item ], 0 );
	return hud;
}

/** A kit that draws nothing and keeps the controls and the texts. */
function kit() {
	const controls = [], texts = [], demanded = [];
	return {
		w: 1280,
		h: 720,
		now: 0,
		masteryIcon: () => "",
		full: [ 0, 0, 1280, 720 ],
		white: [ 1, 1, 1, 1 ],
		lineHeight: 12,
		quads: [],
		controls,
		texts,
		demanded,
		blocks: [],
		measure: value => value.length * 6,
		textQuads: value => {
			texts.push( value );
			return [];
		},
		rect: () => {},
		image: () => {},
		sprite: () => {},
		demand: path => void demanded.push( path ),
		hasImage: () => true,
		windowOrigin: ( _name, initial ) => initial,
		beginWindow: () => [ 0, 0, 0, 0 ],
		endWindow: () => {},
		windowBox: () => {},
		closeButton: ( x, y, id ) => void controls.push( { id, rect: [ x, y, 16, 16 ] } ),
		button: ( id, label, x, y, width, disabled = false ) =>
			void controls.push( { id, label, rect: [ x, y, width, 25 ], disabled } ),
		comboBox: () => {},
		editBox: () => {}
	};
}

test("a goal offers the percentages this item's own tooltip can show after a stone", () => {
	const stats = autoAlchemyStats( weapon( { attack: 12, critical: 12 } ), [ 0, 1, 4, 6 ] );
	assert.deepEqual(
		stats.map( row => row.key ),
		[ "PARAM_PA", "PARAM_CRITICAL" ],
		"no durability, no stat it lacks"
	);
	const [attack, critical] = stats;
	assert.deepEqual( attack.choices.map( row => row.percent ), [ 22, 41, 61, 80, 100 ] );
	assert.deepEqual( critical.choices.map( row => row.percent ), [ 23, 38, 61, 76, 100 ] );
	// Dropped with 12 of 31, the attack reads 38 % and is below 41 %; the
	// critical reads the same 38 % a stone's 13 would, so it is there.
	assert.equal( attack.now, 38 );
	assert.equal( attack.choices[1].value, 13 );
	assert.equal( critical.now, 38 );
	assert.ok( critical.choices[1].value <= 12 );
	for ( const row of stats ) {
		for ( const choice of row.choices ) {
			const shown = autoAlchemyStats(
				weapon( row.key === "PARAM_PA" ? { attack: choice.value } : { critical: choice.value } ),
				[ row.index ]
			);
			assert.equal( shown[0].now, choice.percent, row.key + " " + choice.percent );
		}
	}
});

test("an entry follows its item through the bag and through a fuse", () => {
	const seen = autoAlchemySight( weapon( { plus: 3 } ) );
	assert.equal( autoAlchemyFollow( seen, [ weapon( { plus: 3 } ) ], new Set() ), seen );
	assert.equal( autoAlchemyFollow( seen, [ weapon( { plus: 3, slot: 33 } ) ], new Set() ).slot, 33 );
	assert.equal(
		autoAlchemyFollow( seen, [ weapon( { plus: 4 } ) ], new Set() ).look,
		autoAlchemySight( weapon( { plus: 4 } ) ).look
	);
	// Swapped with another of its kind, the unchanged one is it.
	const swapped = [ weapon( { plus: 7 } ), weapon( { plus: 3, slot: 33 } ) ];
	assert.equal( autoAlchemyFollow( seen, swapped, new Set() ).slot, 33 );
	assert.equal( autoAlchemyFollow( seen, [ weapon( { plus: 3 } ) ], new Set( [ 20 ] ) ), null );
	assert.equal( autoAlchemyFollow( seen, [], new Set() ), null );
	// While its list runs it cannot have moved: a change on its slot is a fuse.
	assert.equal( autoAlchemyFollow( seen, swapped, new Set(), true ).slot, 20 );
	assert.equal( autoAlchemyFollow( seen, [ weapon( { plus: 3, slot: 33 } ) ], new Set(), true ), null );
});

test("among items of one kind, a fused one stays the entry's and the window shows it", () => {
	// Two shields of one kind, both +8 and both listed. The
	// first became +9, and the window took the other, untouched +8 one for it.
	const low = weapon( { plus: 8 } ), high = weapon( { plus: 8, slot: 30 } );
	const hud = dropped( low );
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.sync( "me", shard(), [ low, high ], 0 );
	hud.drop( "auto-alchemy:item", high );
	hud.sync( "me", shard( { options: { ...OPTIONS, slot: 30 } } ), [ low, high ], 0 );
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.activate( "auto-alchemy:toggle" );
	const fused = weapon( { plus: 9 } );
	hud.sync( "me", shard( { running: true, charging: true, status: [ 1, 0 ], turnAt: 10 } ), [ fused, high ], 0 );
	assert.deepEqual( hud.shown().entries.map( entry => entry.sight.slot ), [ 20, 30 ] );
	assert.equal( hud.shown().sight.slot, 20, "the window shows the item the server works on" );
	// The same without a run (a fuse by hand): the untouched one keeps its entry.
	const idle = dropped( low );
	idle.activate( "auto-alchemy:step:plus:1" );
	idle.activate( "auto-alchemy:add" );
	idle.sync( "me", shard(), [ low, high ], 0 );
	idle.drop( "auto-alchemy:item", high );
	idle.sync( "me", shard( { options: { ...OPTIONS, slot: 30 } } ), [ low, high ], 0 );
	idle.activate( "auto-alchemy:step:plus:1" );
	idle.activate( "auto-alchemy:add" );
	idle.sync( "me", shard(), [ fused, high ], 0 );
	assert.deepEqual( idle.shown().entries.map( entry => entry.sight.slot ), [ 20, 30 ] );
	assert.ok( idle.shown().entries.every( entry => !entry.gone ) );
});

test("the worker tells nothing and asks nothing before the shard said it has Auto Alchemy", () => {
	const alchemy = createAutoAlchemy();
	assert.equal( alchemy.state(), null );
	assert.equal( alchemy.request( { kind: "auto-alchemy", operation: "stop" } ), null );
	assert.equal( alchemy.receive( { opcode: 0x3fe7, payload: new Uint8Array() }, 0 ), false );
	assert.equal( alchemy.receive( state(), 500 ), true );
	assert.equal( alchemy.state().endsAt, 500 + MINUTES_30 );
	alchemy.clear();
	assert.equal( alchemy.state(), null );
});

test("a start names every item, its helps and its goals as the server reads them", () => {
	const alchemy = createAutoAlchemy();
	alchemy.receive( state(), 0 );
	const request = alchemy.request( {
		kind: "auto-alchemy",
		operation: "start",
		confirmed: true,
		tasks: [ {
			slot: 20,
			refObjId: 0x01020304,
			plus: 8,
			helps: { powder: 0, immortal: 5 },
			stats: [ { index: 4, value: 13 } ],
			blues: [ { id: 0x0115, value: 3 } ]
		} ]
	} );
	assert.equal( request.opcode, OP_AUTO_ALCHEMY_REQUEST );
	assert.deepEqual( [ ...request.payload ], [
		2,
		1,
		1,
		20,
		4,
		3,
		2,
		1,
		8,
		0,
		255,
		255,
		255,
		5,
		1,
		4,
		13,
		1,
		0x15,
		1,
		3,
		0
	] );
	assert.equal( alchemy.request( { kind: "auto-alchemy", operation: "start", confirmed: false, tasks: [] } ), null );
	assert.deepEqual( [ ...alchemy.request( { kind: "auto-alchemy", operation: "options", slot: 20 } ).payload ], [
		1,
		20
	] );
	assert.deepEqual( [ ...alchemy.request( { kind: "auto-alchemy", operation: "stop" } ).payload ], [ 3 ] );
});

test("the worker reads the options, the running list and the question", () => {
	const alchemy = createAutoAlchemy();
	alchemy.receive( state(), 0 );
	alchemy.receive(
		frame( {
			v: 1,
			k: "item",
			slot: 20,
			ref: 4000,
			ok: true,
			plus: 10,
			helps: OPTIONS.helps,
			stats: OPTIONS.stats,
			blues: OPTIONS.blues
		} ),
		0
	);
	assert.deepEqual( alchemy.state().options, OPTIONS );
	alchemy.receive( frame( { v: 1, k: "ask" } ), 0 );
	assert.equal( alchemy.state().asks, 1 );
	alchemy.receive( state( { running: true, at: 1, tries: 7, status: [ 2, 1 ] } ), 900 );
	const now = alchemy.state();
	assert.deepEqual( [ now.running, now.at, now.tries, now.status, now.turnAt ], [ true, 1, 7, [ 2, 1 ], 900 ] );
	assert.deepEqual( now.options, OPTIONS, "a state keeps the options" );
	assert.equal( alchemy.takeFuse(), null, "no fuse began" );
	alchemy.receive( state( { running: true, charging: true, elapsed: 400, slots: [ 20, 13 ] } ), 1000 );
	assert.deepEqual( [ alchemy.state().charging, alchemy.state().turnAt ], [ true, 600 ] );
	assert.deepEqual( alchemy.takeFuse(), { slots: [ 20, 13 ] }, "the fuse began" );
	assert.equal( alchemy.takeFuse(), null, "once" );
	alchemy.receive(
		state( { running: true, charging: true, elapsed: 900, stopping: true, slots: [ 20, 13 ] } ),
		1500
	);
	assert.equal( alchemy.takeFuse(), null, "the same fuse, stopped late" );
	alchemy.receive( state( { running: true, tries: 1 } ), 2600 );
	assert.deepEqual( alchemy.takeFuse(), { slots: [] }, "the fuse is over" );
	for (
		const body of [
			{ v: 2, k: "state" },
			{ v: 1, k: "other" },
			{ v: 1, k: "state", left: -1, running: true, at: 0, hold: 1, tries: 0, status: [] },
			{
				v: 1,
				k: "state",
				left: 1,
				running: true,
				charging: true,
				stopping: false,
				elapsed: 0,
				cancel: 1000,
				at: 0,
				hold: 2000,
				tries: 0,
				status: [],
				slots: []
			},
			{ v: 1, k: "item", slot: 20, ref: 4000, ok: true, plus: 10, helps: [ "magic" ], stats: [], blues: [] },
			{
				v: 1,
				k: "item",
				slot: 20,
				ref: 4000,
				ok: true,
				plus: 10,
				helps: [],
				stats: [],
				blues: [ { id: 1, name: "x y", now: 0, values: [] } ]
			}
		]
	) assert.throws( () => alchemy.receive( frame( body ), 0 ) );
});

test("an item dropped on the window is set up, listed and started", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	for ( let i = 0; i < 7; i++ ) hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:tick:powder" );
	hud.activate( "auto-alchemy:tick:immortal" );
	hud.activate( "auto-alchemy:step:from-immortal:-1" );
	hud.activate( "auto-alchemy:step:stat-4:1" );
	hud.activate( "auto-alchemy:step:stat-4:1" );
	hud.activate( "auto-alchemy:step:blue-21:1" );
	hud.activate( "auto-alchemy:step:blue-21:1" );
	hud.activate( "auto-alchemy:step:blue-21:1" );
	hud.activate( "auto-alchemy:step:blue-21:1" );
	assert.equal( hud.activate( "auto-alchemy:toggle" ).command, null, "an empty list starts nothing" );
	hud.activate( "auto-alchemy:add" );
	assert.equal( hud.shown().entries.length, 1 );
	assert.equal( hud.shown().sight, null, "the place is free for the next item" );
	const { command } = hud.activate( "auto-alchemy:toggle" );
	assert.deepEqual( command, {
		kind: "auto-alchemy",
		operation: "start",
		confirmed: false,
		tasks: [ {
			slot: 20,
			refObjId: 4000,
			plus: 8,
			helps: { powder: 0, immortal: 4 },
			stats: [ { index: 4, value: 13 } ],
			blues: [ { id: 21, value: 3 } ]
		} ]
	} );
});

test("the steps stay between nothing and what the item can reach", () => {
	const hud = dropped( weapon( { plus: 7 } ) );
	hud.activate( "auto-alchemy:step:plus:-1" );
	assert.equal( hud.shown().goal.plus, 0 );
	hud.activate( "auto-alchemy:step:plus:1" );
	assert.equal( hud.shown().goal.plus, 8, "one above what it has" );
	for ( let i = 0; i < 9; i++ ) hud.activate( "auto-alchemy:step:plus:1" );
	assert.equal( hud.shown().goal.plus, 10, "the shard's cap" );
	for ( let i = 0; i < 9; i++ ) hud.activate( "auto-alchemy:step:plus:-1" );
	assert.equal( hud.shown().goal.plus, 0 );
	for ( let i = 0; i < 9; i++ ) hud.activate( "auto-alchemy:step:stat-4:1" );
	assert.equal( hud.shown().goal.stats.get( 4 ), 31 );
	for ( let i = 0; i < 9; i++ ) hud.activate( "auto-alchemy:step:stat-4:-1" );
	assert.equal( hud.shown().goal.stats.size, 0 );
	hud.activate( "auto-alchemy:step:stat-9:1" );
	hud.activate( "auto-alchemy:step:blue-99:1" );
	assert.equal( hud.shown().goal.stats.size + hud.shown().goal.blues.size, 0, "nothing that was not offered" );
});

test("the astral stone brings the immortal one along", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:tick:astral" );
	assert.deepEqual( hud.shown().goal.helps, { astral: 4, immortal: 4 } );
	hud.activate( "auto-alchemy:tick:immortal" );
	assert.deepEqual( hud.shown().goal.helps, {} );
});

test("an entry of the list can be changed and removed", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	assert.equal( hud.activate( "auto-alchemy:row:0" ).command.operation, "options" );
	hud.sync( "me", shard( { options: OPTIONS } ), [ weapon() ], 0 );
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	assert.deepEqual( hud.shown().entries.map( entry => entry.goal.plus ), [ 2 ], "changed, not added" );
	hud.activate( "auto-alchemy:row:0" );
	hud.activate( "auto-alchemy:remove" );
	assert.equal( hud.shown().entries.length, 0 );
});

test("the server's question waits for a yes", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:step:stat-4:1" );
	hud.activate( "auto-alchemy:add" );
	hud.activate( "auto-alchemy:toggle" );
	hud.sync( "me", shard( { asks: 1 } ), [ weapon() ], 0 );
	assert.equal( hud.shown().asked, true );
	assert.equal( hud.activate( "auto-alchemy:ask-no" ).command, null );
	assert.equal( hud.shown().asked, false );
	assert.equal( hud.activate( "auto-alchemy:ask-yes" ).command, null, "no question, no yes" );
	hud.sync( "me", shard( { asks: 2 } ), [ weapon() ], 0 );
	assert.equal( hud.activate( "auto-alchemy:ask-yes" ).command.confirmed, true );
});

test("a running list can only be stopped, and without a scroll nothing works", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.sync( "me", shard( { running: true, status: [ 1 ] } ), [ weapon() ], 0 );
	hud.activate( "auto-alchemy:remove-all" );
	assert.equal( hud.shown().entries.length, 1 );
	assert.deepEqual( hud.activate( "auto-alchemy:toggle" ).command, { kind: "auto-alchemy", operation: "stop" } );
	hud.sync( "me", shard(), [ weapon() ], MINUTES_30 );
	assert.equal( hud.available(), false );
	assert.equal( hud.activate( "auto-alchemy:toggle" ).command, null );
	assert.equal( hud.isOpen(), true, "an open window stays, grey" );
	hud.activate( "auto-alchemy:window-close" );
	hud.toggle();
	assert.equal( hud.isOpen(), false, "and does not open again" );
	hud.sync( "me", undefined, [], 0 );
	assert.equal( hud.shown().entries.length, 1, "the list outlives a teleport" );
	hud.sync( "other", shard( { asks: 3 } ), [], 0 );
	assert.equal( hud.shown().entries.length, 0, "another character has his own" );
	assert.equal( hud.shown().asked, false );
});

test("the server's words stay with the entries they are about when an item is gone", () => {
	const other = { ...weapon( { slot: 30 } ), refObjId: 4001, name: "Other" };
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.sync( "me", shard(), [ weapon(), other ], 0 );
	hud.drop( "auto-alchemy:item", other );
	hud.sync( "me", shard( { options: { ...OPTIONS, slot: 30, refObjId: 4001 } } ), [ weapon(), other ], 0 );
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	assert.equal( hud.activate( "auto-alchemy:toggle" ).command.tasks.length, 2 );
	hud.sync( "me", shard( { running: true, charging: true, at: 1, status: [ 4, 1 ], turnAt: 500 } ), [ other ], 0 );
	const drawn = kit();
	hud.paint( drawn, new Map(), key => key );
	assert.ok( drawn.texts.includes( "Destroyed" ) && drawn.texts.includes( "Working" ) );
	assert.ok( drawn.texts.some( text => text.startsWith( "Other" ) && text.includes( "attempt" ) ) );
	assert.equal( hud.shown().sight.refObjId, 4001, "the window shows the entry it works on" );
	assert.deepEqual( hud.shown().entries.map( entry => entry.name ), [ "Other" ], "the destroyed one left the list" );
});

test("an item that is done leaves the list for a note of what it reached", () => {
	const other = { ...weapon( { slot: 30, plus: 3 } ), refObjId: 4001, name: "Other" };
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:step:stat-4:1" );
	hud.activate( "auto-alchemy:step:blue-21:1" );
	hud.activate( "auto-alchemy:step:blue-21:1" );
	hud.activate( "auto-alchemy:add" );
	hud.sync( "me", shard(), [ weapon(), other ], 0 );
	hud.drop( "auto-alchemy:item", other );
	hud.sync( "me", shard( { options: { ...OPTIONS, slot: 30, refObjId: 4001 } } ), [ weapon(), other ], 0 );
	for ( let i = 0; i < 5; i++ ) hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.activate( "auto-alchemy:toggle" );
	// The words of the run before the start are not this run's.
	hud.sync( "me", shard( { status: [ 2, 2 ] } ), [ weapon(), other ], 0 );
	assert.equal( hud.shown().entries.length, 2 );
	hud.sync( "me", shard( { running: true, at: 1, status: [ 2, 1 ], turnAt: 300 } ), [ weapon(), other ], 0 );
	assert.deepEqual( hud.shown().entries.map( entry => entry.name ), [ "Other" ] );
	hud.sync( "me", shard( { status: [ 2, 3 ], turnAt: 400 } ), [ weapon(), other ], 0 );
	assert.equal( hud.shown().entries.length, 0 );
	const drawn = kit();
	hud.paint( drawn, new Map(), key => key );
	assert.ok( drawn.texts.includes( "No elixirs left for +8" ), drawn.texts.join( "|" ) );
	assert.ok( !drawn.texts.includes( "No items yet." ), "the notes stand where the list was" );
	assert.ok( drawn.texts.includes( "Reached +1, PARAM_PA 22%, PARAM_STR +2" ), drawn.texts.join( "|" ) );
	assert.ok(
		drawn.controls.some( control => control.helpText === "Other: No elixirs left for +8" ),
		"a note's whole line on hover"
	);
	// A list that ran out of elixirs names a plus the item has anyway as reached.
	const fresh = dropped( weapon( { plus: 3 } ) );
	fresh.activate( "auto-alchemy:step:plus:1" );
	fresh.activate( "auto-alchemy:add" );
	fresh.activate( "auto-alchemy:toggle" );
	fresh.sync( "me", shard( { status: [ 3 ], turnAt: 50 } ), [ weapon( { plus: 4 } ) ], 0 );
	const shown = kit();
	fresh.paint( shown, new Map(), key => key );
	assert.ok( shown.texts.includes( "Reached +4" ), shown.texts.join( "|" ) );
	// The next start begins without the notes of the last run.
	hud.drop( "auto-alchemy:item", other );
	hud.sync( "me", shard( { options: { ...OPTIONS, slot: 30, refObjId: 4001 } } ), [ weapon(), other ], 0 );
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.activate( "auto-alchemy:toggle" );
	assert.equal( hud.shown().notes.length, 0 );
});

test("a fuse can be stopped in its first second only, and in the pause between two", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	const stop = { kind: "auto-alchemy", operation: "stop" };
	hud.sync( "me", shard( { running: true, charging: true, status: [ 1 ], turnAt: 1000 } ), [ weapon() ], 1999 );
	assert.deepEqual( hud.activate( "auto-alchemy:toggle" ).command, stop );
	hud.sync( "me", shard( { running: true, charging: true, status: [ 1 ], turnAt: 1000 } ), [ weapon() ], 2000 );
	assert.equal( hud.activate( "auto-alchemy:toggle" ).command, null, "the server works on the fuse" );
	const drawn = kit();
	hud.paint( drawn, new Map(), key => key );
	assert.equal( drawn.controls.find( control => control.id === "auto-alchemy:toggle" ).disabled, true );
	hud.sync( "me", shard( { running: true, status: [ 1 ], turnAt: 3000 } ), [ weapon() ], 3200 );
	assert.deepEqual( hud.activate( "auto-alchemy:toggle" ).command, stop, "the pause after the answer" );
	hud.sync( "me", shard( { running: true, charging: true, stopping: true, status: [ 1 ] } ), [ weapon() ], 0 );
	assert.equal( hud.activate( "auto-alchemy:toggle" ).command, null );
	const stopping = kit();
	hud.paint( stopping, new Map(), key => key );
	assert.ok( stopping.texts.includes( "Stops after this fuse." ) );
	// Stopped, the list's last word says nothing more about working.
	hud.sync( "me", shard( { status: [ 1 ], turnAt: 5000 } ), [ weapon() ], 5000 );
	const stopped = kit();
	hud.paint( stopped, new Map(), key => key );
	assert.ok( !stopped.texts.includes( "Working" ), stopped.texts.join( "|" ) );
});

test("a fuse of the list is heard as one by hand, also with the alchemy window closed", () => {
	const alchemy = createAlchemy();
	const detail = { plus: 1, previousPlus: 0, durability: 50, previousDurability: 50 };
	assert.deepEqual( alchemy.autoFuse( 20, "NATTR_PA" ), [ "SND_ELIXIR_USE" ] );
	assert.deepEqual( [ alchemy.state().slot, alchemy.state().designated ], [ 20, "NATTR_PA" ] );
	assert.deepEqual( alchemy.result( 20, 0x10, null, detail ), [ "SND_ELIXIR_SUCCESS" ] );
	assert.equal( alchemy.state().outcome.auto, true );
	assert.deepEqual( alchemy.result( 20, 0x20, null, detail ), [], "a fuse by hand with the window closed" );
	assert.equal( alchemy.state().outcome.auto, undefined );
	alchemy.autoFuse( 20 );
	alchemy.autoFuse( null );
	assert.deepEqual( alchemy.result( 20, 0x20, null, detail ), [], "a fuse called off is over" );
	alchemy.autoFuse( 20 );
	assert.deepEqual( alchemy.result( 20, 0x20, null, detail ), [ "SND_ELIXIR_FAILURE" ] );
});

test("the window's items show the bag's tooltip, and play the fuse's effect", () => {
	const hud = dropped();
	hud.activate( "auto-alchemy:step:plus:1" );
	hud.activate( "auto-alchemy:add" );
	hud.activate( "auto-alchemy:toggle" );
	hud.sync( "me", shard( { running: true, charging: true, status: [ 1 ], turnAt: 10 } ), [ weapon() ], 100 );
	const drawn = kit();
	hud.paint( drawn, new Map(), key => key );
	const ids = drawn.controls.map( control => control.id );
	assert.ok( ids.includes( "auto-alchemy-item:20" ) && ids.includes( "auto-alchemy-item:20:0" ), ids.join( " " ) );
	const game = { inventory: [ weapon( { plus: 1 } ) ] };
	for ( const id of [ "auto-alchemy-item:20", "auto-alchemy-item:20:0" ] ) {
		assert.equal( tooltipItems( id, game, 0 )[0]?.plus, 1, id );
	}
	// The fuse's sheets stay loaded while the window is open: one that loads
	// again would hold the window's controls, Stop among them.
	for ( const sheet of [ "alcm_effect_prepare", "alcm_effect_success", "alcm_effect_fail_1" ] ) {
		assert.ok( drawn.demanded.some( path => path.endsWith( "/" + sheet + ".png" ) ), sheet );
	}
	hud.fused( 0x10, 100 );
	assert.equal( hud.shown().effect.flags, 0x10 );
	hud.sync( "me", shard( { running: true, status: [ 1 ], turnAt: 100 } ), [ weapon() ], 900 );
	assert.equal( hud.shown().effect, null, "the effect plays once" );
	// Idle again, the line and the place are clicked as before.
	hud.sync( "me", shard( { status: [ 1 ], turnAt: 950 } ), [ weapon() ], 1000 );
	assert.equal( hud.activate( "auto-alchemy-item:20:0" ).command.operation, "options" );
	hud.sync( "me", shard( { options: OPTIONS, turnAt: 950 } ), [ weapon() ], 1000 );
	hud.activate( "auto-alchemy-item:20" );
	assert.equal( hud.shown().sight, null, "the place gives its item back" );
});

test("only equipment in the bag is taken", () => {
	const hud = createAutoAlchemyHud();
	hud.sync( "me", shard(), [ weapon() ], 0 );
	assert.deepEqual( hud.drop( "auto-alchemy:item", weapon() ), { handled: false, command: null }, "closed" );
	hud.toggle();
	assert.deepEqual( hud.drop( "slot:20", weapon() ), { handled: false, command: null }, "not on the window" );
	assert.deepEqual( hud.drop( "auto-alchemy:pane", { ...weapon(), typeFlags: 0x2aec } ), {
		handled: true,
		command: null
	} );
	assert.deepEqual( hud.activate( "ingame-macro:toggle" ), { handled: false, command: null } );
});

test("every view draws, names every control once and greys what cannot be used", () => {
	const views = {
		empty: () => {
			const hud = createAutoAlchemyHud();
			hud.sync( "me", shard(), [], 0 );
			hud.toggle();
			return hud;
		},
		set: () => dropped(),
		listed: () => {
			const hud = dropped();
			hud.activate( "auto-alchemy:step:plus:1" );
			hud.activate( "auto-alchemy:add" );
			return hud;
		},
		running: () => {
			const hud = dropped();
			hud.activate( "auto-alchemy:step:plus:1" );
			hud.activate( "auto-alchemy:add" );
			hud.sync( "me", shard( { running: true, charging: true, status: [ 1 ], tries: 4 } ), [ weapon() ], 1000 );
			return hud;
		},
		asked: () => {
			const hud = dropped();
			hud.sync( "me", shard( { asks: 1 } ), [ weapon() ], 0 );
			return hud;
		},
		grey: () => {
			const hud = dropped();
			hud.sync( "me", shard(), [ weapon() ], MINUTES_30 );
			return hud;
		}
	};
	for ( const [name, view] of Object.entries( views ) ) {
		const drawn = kit();
		view().paint( drawn, new Map( [ [ 4000, "sword.png" ] ] ), key => key );
		const ids = drawn.controls.map( control => control.id );
		assert.equal( new Set( ids ).size, ids.length, name + ": " + ids.join( " " ) );
		assert.ok( ids.includes( "auto-alchemy:window-close" ), name );
		if ( name === "grey" ) {
			assert.ok( drawn.texts.includes( "You need an active Auto Alchemy Scroll." ) );
			for ( const control of drawn.controls ) {
				if ( control.disabled !== undefined ) assert.equal( control.disabled, true, control.id );
			}
		}
		if ( name === "set" ) {
			assert.ok( drawn.texts.includes( "PARAM_PA (0%)" ) );
			assert.ok( drawn.texts.includes( "PARAM_STR (1)" ) );
		}
		if ( name === "running" ) assert.ok( drawn.texts.some( text => text.includes( "attempt 5" ) ) );
		if ( name === "asked" ) assert.ok( ids.includes( "auto-alchemy:ask-yes" ) );
	}
});

test("the scroll has its row on the buff board; its type alone gives none", () => {
	const jobs = createParamJobs();
	const row = codename => ({
		refObjId: 7000524,
		typeFlags: 0x6eec,
		nativeFields: { itemParam1_29c: 1800 },
		codename,
		name: "Scroll"
	});
	const start = { opcode: 0x3602, payload: new Uint8Array( 12 ) };
	new DataView( start.payload.buffer ).setUint32( 4, 1800, true );
	new DataView( start.payload.buffer ).setUint32( 8, 7000524, true );
	jobs.reference( row( "ITEM_SR_CLASSIC_JOB_PENALTY_REMOVER" ) );
	jobs.receive( start, 0 );
	assert.deepEqual( jobs.state(), [] );
	jobs.reference( row( "ITEM_SR_CLASSIC_AUTO_ALCHEMY_SCROLL" ) );
	assert.equal( jobs.state()[0].reference.durationSec, 1800 );
});
