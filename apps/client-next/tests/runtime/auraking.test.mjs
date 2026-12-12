/*
===========================================================================

auraking.test.mjs - AuraKing: the shard's table, the rows it picks, its
window's memory, and the target marker's shapes

What the client reads from the shard, which effects of which players
become icons, what a click changes and where it is kept, and that a quad
on the ground follows its character. The drawing is looked at in the game.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	auraKingRows,
	auraKingSettings,
	auraKingSkillsPacket,
	auraKingTimeText,
	defaultAuraKingSettings,
	AURAKING_MAX_ICONS,
	OP_AURAKING_SKILLS
} = await import( "../../src/engine/foundation/gameplay/auraking.ts" );
const { auraKingIconRects, targetMarkerArrow, targetMarkerRing, TARGET_RING_LIGHTS, TARGET_MARKER_ENEMY } =
	await import( "../../src/engine/foundation/ui/auraking-layout.ts" );
const { createAuraKingHud } = await import( "../../src/engine/runtime/ui/hud/auraking-hud.ts" );
const { createLabelProjection } = await import( "../../src/engine/foundation/ui/character-labels.ts" );
const { prepareUi } = await import( "../../src/engine/foundation/ui/ui.ts" );

const frame = ( /** @type {unknown} */ body, opcode = OP_AURAKING_SKILLS ) => /** @type {any} */ ({
	opcode,
	payload: new TextEncoder().encode( JSON.stringify( body ) )
});

// Snow Shield (group 759) and a Force debuff (group 307), two levels each.
const RELEASED = new Map( [ [ 759, 0 ], [ 307, 1 ] ] );
const INDEX = new Map( [
	[ 19592, { group: 759 } ],
	[ 19593, { group: 759 } ],
	[ 157, { group: 307 } ],
	[ 5000, { group: 999 } ]
] );
const VITALS = [];
const PLAYERS = [ { gid: 10, enemy: true }, { gid: 11, enemy: false } ];
const chosen = ( /** @type {object} */ more = {} ) => ({ ...defaultAuraKingSettings(), groups: [ 759, 307 ], ...more });
const rows = ( /** @type {any[]} */ effects, settings = chosen(), target = 0 ) =>
	auraKingRows( { effects, players: PLAYERS, target, settings, released: RELEASED, index: INDEX } );

/** A browser storage that remembers. */
function memory() {
	const kept = new Map();
	return { kept, getItem: key => kept.get( key ) ?? null, setItem: ( key, value ) => void kept.set( key, value ) };
}

test("the shard's table is read from its frame, and a broken one ends the session", () => {
	assert.equal( auraKingSkillsPacket( frame( {}, 0x3feb ) ), null );
	const table = auraKingSkillsPacket(
		frame( { version: 1, skills: [ [ 307, 1 ], [ 759, 0 ] ], statuses: [ 8, 14 ] } )
	);
	assert.deepEqual( [ ...(table?.skills ?? []) ], [ [ 307, 1 ], [ 759, 0 ] ] );
	assert.deepEqual( table?.statuses, [ 8, 14 ] );
	for (
		const body of [
			{ version: 2, skills: [], statuses: [] },
			{ version: 1, skills: [ [ 0, 0 ] ], statuses: [] },
			{ version: 1, skills: [ [ 759, 2 ] ], statuses: [] },
			{ version: 1, skills: [ [ 759, 0 ], [ 759, 1 ] ], statuses: [] },
			{ version: 1, skills: [] },
			{ version: 1, skills: [], statuses: [ 32 ] },
			{ version: 1, skills: [], statuses: [ 14, 14 ] }
		]
	) assert.throws( () => auraKingSkillsPacket( frame( body ) ) );
});

test("saved settings are checked: unknown values fall back, the size lands on the slider", () => {
	assert.deepEqual( auraKingSettings( null ), defaultAuraKingSettings() );
	assert.deepEqual(
		auraKingSettings( {
			groups: [ 759, "x", 759, -1, 307 ],
			statuses: [ 14, 40, 8, 14 ],
			size: 999,
			scope: "target",
			side: "foes"
		} ),
		{
			groups: [ 307, 759 ],
			statuses: [ 8, 14 ],
			size: 40,
			scope: "target",
			side: "everyone"
		}
	);
	assert.equal( auraKingSettings( { size: 21 } ).size, 22 );
});

test("only chosen, released skills of other players become icons, each skill once", () => {
	const effects = [
		{ gid: 10, skill: 19592, token: 1, phase: 2, restored: true },
		{ gid: 10, skill: 5000, token: 2, phase: 2 },
		{ gid: 10, skill: 157, token: 3, phase: 2, receivedAtMs: 1000, remainingMs: 30000 },
		// A higher level of the same skill replaces the icon, it adds none.
		{ gid: 10, skill: 19593, token: 4, phase: 2, receivedAtMs: 2000, remainingMs: 5000 },
		// A landed heal has no instance and is never an icon.
		{ gid: 10, skill: 157, token: 0, phase: 2 },
		// The local player is not among the players.
		{ gid: 1, skill: 19592, token: 5, phase: 2 }
	];
	assert.deepEqual( [ ...rows( effects ) ], [ [ 10, [
		{ skill: 19593, kind: 0, endsAtMs: 7000 },
		{ skill: 157, kind: 1, endsAtMs: 31000 }
	] ] ] );
	// Nothing chosen, or a skill the shard no longer releases: nothing shows.
	assert.equal( rows( effects, defaultAuraKingSettings() ).size, 0 );
	assert.equal( rows( effects, chosen( { groups: [ 999 ] } ) ).size, 0 );
});

test("the side and the target choice narrow whose icons show", () => {
	const effects = [
		{ gid: 10, skill: 19592, token: 1, phase: 2 },
		{ gid: 11, skill: 19592, token: 2, phase: 2 }
	];
	assert.deepEqual( [ ...rows( effects ).keys() ], [ 10, 11 ] );
	assert.deepEqual( [ ...rows( effects, chosen( { side: "enemies" } ) ).keys() ], [ 10 ] );
	assert.deepEqual( [ ...rows( effects, chosen( { side: "friends" } ) ).keys() ], [ 11 ] );
	assert.deepEqual( [ ...rows( effects, chosen( { scope: "target" } ), 11 ).keys() ], [ 11 ] );
	assert.equal( rows( effects, chosen( { scope: "target" } ), 0 ).size, 0 );
});

test("chosen bad statuses of a player stand in front of his skills, and count toward the limit", () => {
	const effects = [ { gid: 10, skill: 19592, token: 1, phase: 2 } ];
	// Dull is bit 8, stun bit 14, division bit 20; sleep (bit 6) is not chosen.
	const players = [
		{ gid: 10, enemy: true, abnormal: 2 ** 14 + 2 ** 8 + 2 ** 6 },
		{ gid: 11, enemy: false, abnormal: 2 ** 20 }
	];
	const pick = ( /** @type {object} */ settings, /** @type {number[]} */ statuses ) =>
		auraKingRows( { effects, players, target: 0, settings, released: RELEASED, statuses, index: INDEX } );
	const settings = chosen( { statuses: [ 8, 14, 20 ] } );
	assert.deepEqual( [ ...pick( settings, [ 6, 8, 14, 20 ] ) ], [
		[ 10, [ { skill: 0, status: 8, kind: 1 }, { skill: 0, status: 14, kind: 1 }, { skill: 19592, kind: 0 } ] ],
		[ 11, [ { skill: 0, status: 20, kind: 1 } ] ]
	] );
	// A status the shard does not release is not shown, chosen or not.
	assert.deepEqual( [ ...pick( settings, [ 14 ] ).get( 10 ) ?? [] ].map( icon => icon.status ), [ 14, undefined ] );
	// Statuses alone, with no skill chosen.
	assert.deepEqual(
		[ ...pick( { ...settings, groups: [] }, [ 8, 14, 20 ] ).keys() ],
		[ 10, 11 ]
	);
	// Six statuses fill the board: the skill finds no place.
	const crowded = auraKingRows( {
		effects,
		players: [ { gid: 10, enemy: true, abnormal: 63 } ],
		target: 0,
		settings: chosen( { statuses: [ 0, 1, 2, 3, 4, 5 ] } ),
		released: RELEASED,
		statuses: [ 0, 1, 2, 3, 4, 5 ],
		index: INDEX
	} ).get( 10 );
	assert.deepEqual( crowded?.map( icon => icon.status ), [ 0, 1, 2, 3, 4, 5 ] );
});

test("a character carries at most the limit of icons", () => {
	const released = new Map(), index = new Map(), effects = [], groups = [];
	for ( let n = 1; n <= AURAKING_MAX_ICONS + 3; n++ ) {
		released.set( n, 0 );
		index.set( 100 + n, { group: n } );
		groups.push( n );
		effects.push( { gid: 10, skill: 100 + n, token: n, phase: 2 } );
	}
	const row = auraKingRows( {
		effects,
		players: PLAYERS,
		target: 0,
		settings: chosen( { groups } ),
		released,
		index
	} ).get( 10 );
	assert.equal( AURAKING_MAX_ICONS, 6 );
	assert.equal( row?.length, AURAKING_MAX_ICONS );
});

test("the number on an icon: seconds, then minutes, nothing without a known time", () => {
	assert.equal( auraKingTimeText( { skill: 1, kind: 0 }, 0 ), "" );
	assert.equal( auraKingTimeText( { skill: 1, kind: 0, endsAtMs: 31000 }, 1500 ), "30" );
	assert.equal( auraKingTimeText( { skill: 1, kind: 0, endsAtMs: 601000 }, 1000 ), "10m" );
	assert.equal( auraKingTimeText( { skill: 1, kind: 0, endsAtMs: 1000 }, 5000 ), "" );
});

test("the window keeps its settings per character and is closed by Escape", () => {
	const storage = memory(), hud = createAuraKingHud( storage );
	hud.sync( "api|Server|Anna" );
	assert.equal( hud.activate( "classic-menu-entry:1" ), false );
	assert.equal( hud.activate( "auraking:open" ), true );
	assert.equal( hud.isOpen(), true );
	hud.activate( "auraking:skill:759" );
	hud.activate( "auraking:side:enemies" );
	hud.activate( "auraking:scope:target" );
	hud.resize( 30 );
	hud.activate( "auraking:status:14" );
	assert.deepEqual( hud.settings(), {
		groups: [ 759 ],
		statuses: [ 14 ],
		size: 30,
		scope: "target",
		side: "enemies"
	} );
	hud.activate( "auraking:status:14" );
	assert.deepEqual( JSON.parse( storage.kept.get( "sr-classic:auraking:1:api|Server|Anna" ) ), hud.settings() );
	// A second click takes the skill off again.
	hud.activate( "auraking:skill:759" );
	assert.deepEqual( hud.settings().groups, [] );
	// Another character starts with nothing chosen; the first one's choice comes back.
	hud.activate( "auraking:skill:307" );
	hud.sync( "api|Server|Bert" );
	assert.deepEqual( hud.settings(), defaultAuraKingSettings() );
	hud.sync( "api|Server|Anna" );
	assert.deepEqual( hud.settings().groups, [ 307 ] );
	assert.equal( hud.escape(), true );
	assert.equal( hud.escape(), false );
	// A shard without AuraKing closes an open window.
	hud.activate( "auraking:open" );
	assert.equal( hud.reconcile( false ), true );
	assert.equal( hud.isOpen(), false );
});

test("the rows are worked out only when due, and report only what changed on the boards", () => {
	const hud = createAuraKingHud( null );
	hud.activate( "auraking:skill:759" );
	const effects = [ { gid: 10, skill: 19592, token: 1, phase: 2, receivedAtMs: 0, remainingMs: 10000 } ];
	const input = ( /** @type {number} */ now, /** @type {object} */ more = {} ) => ({
		on: true,
		released: RELEASED,
		statuses: [ 14 ],
		vitals: VITALS,
		effects,
		index: /** @type {any} */ (INDEX),
		target: 0,
		now,
		...more
	});
	assert.equal( hud.due( input( 0 ) ), true );
	assert.equal( hud.step( input( 0 ), PLAYERS ), true );
	assert.equal( hud.rows().get( 10 )?.length, 1 );
	// Nothing changed and no second passed: not due.
	assert.equal( hud.due( input( 400 ) ), false );
	// A second later the number is another one.
	assert.equal( hud.due( input( 1000 ) ), true );
	assert.equal( hud.step( input( 1000 ), PLAYERS ), true );
	// Another target is due at once, and changes nothing on the boards.
	assert.equal( hud.due( input( 1100, { target: 11 } ) ), true );
	assert.equal( hud.step( input( 1100, { target: 11 } ), PLAYERS ), false );
	// The tick off: the rows go, once.
	assert.equal( hud.due( input( 1200, { on: false } ) ), true );
	assert.equal( hud.step( input( 1200, { on: false } ), PLAYERS ), true );
	assert.equal( hud.rows().size, 0 );
	assert.equal( hud.due( input( 1300, { on: false } ) ), false );
	// With a status chosen, a new vitals list is due at once: a stun must not wait for the second.
	assert.equal( hud.step( input( 2000 ), PLAYERS ), true );
	assert.equal( hud.due( input( 2100, { vitals: [] } ) ), false );
	hud.activate( "auraking:status:14" );
	hud.step( input( 2200 ), PLAYERS );
	assert.equal( hud.due( input( 2300, { vitals: [] } ) ), true );
	assert.equal( hud.step( input( 2300, { vitals: [] } ), [ { gid: 10, enemy: true, abnormal: 2 ** 14 } ] ), true );
	assert.deepEqual( hud.rows().get( 10 )?.map( icon => icon.status ), [ 14, undefined ] );
});

test("the marker's shapes: an arrow that ends at its point, a full ring, icons centred", () => {
	const arrow = targetMarkerArrow( -20, TARGET_MARKER_ENEMY );
	const coloured = arrow.filter( shape => shape.color === TARGET_MARKER_ENEMY );
	assert.equal( coloured.length * 2, arrow.length );
	assert.ok( arrow.every( shape => shape.rect[1] + shape.rect[3] <= -20 ) );
	// The head narrows toward the point and every row is centred.
	const widths = coloured.slice( 1 ).map( shape => shape.rect[2] );
	assert.deepEqual( widths, [ ...widths ].sort( ( a, b ) => b - a ) );
	assert.ok( coloured.every( shape => shape.rect[0] === -shape.rect[2] / 2 ) );
	const ring = targetMarkerRing( TARGET_MARKER_ENEMY );
	assert.equal( ring.length, TARGET_RING_LIGHTS );
	assert.ok( ring.every( light => Math.abs( Math.hypot( ...light.at ) - 1 ) < 1e-9 ) );
	const rects = auraKingIconRects( 3, 24, -10 );
	assert.deepEqual( rects.map( r => r[1] + r[3] ), [ -10, -10, -10 ] );
	assert.equal( rects[0][0], -(rects[2][0] + rects[2][2]) );
});

test("a quad on the ground follows its character and goes with a character that is not drawn", () => {
	const quad = {
		characterAnchor: 7,
		footprintAnchor: [ 1, 0 ],
		rect: [ -2, -2, 4, 4 ],
		clip: [ 0, 0, 800, 600 ],
		uv: [ 0, 0, 1, 1 ],
		texture: "",
		color: [ 1, 0, 0, 1 ]
	};
	const prepared = prepareUi( /** @type {any} */ ({ revision: 1, width: 800, height: 600, quads: [ quad ] }) );
	assert.deepEqual( [ ...prepared.footprints ], [ 7 ] );
	assert.equal( prepared.anchors.size, 0 );
	// An identity view: clip x is the world x, so the footprint's radius moves the quad right.
	const matrix = new Float32Array( [ 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0.5, 1 ] );
	const projection = createLabelProjection();
	const world = { origin: 0, matrix };
	const at = ( /** @type {number} */ radius ) =>
		projection.project( prepared.scene, new Map(), world, [], new Map( [ [ 7, [ 0, 0, 0, radius ] ] ] ) ).quads[0];
	const near = at( 0.25 ), far = at( 0.5 );
	assert.equal( near.rect[0], 400 + 0.25 * 400 - 2 );
	assert.equal( far.rect[0], 400 + 0.5 * 400 - 2 );
	assert.equal( near.characterAnchor, undefined );
	assert.equal( near.footprintAnchor, undefined );
	// No footprint for the character (hidden, or its model not there yet): nothing is drawn.
	assert.equal( projection.project( prepared.scene, new Map(), world, [], new Map() ).quads.length, 0 );
	// A footprint offset without a character is refused.
	assert.throws( () =>
		prepareUi(
			/** @type {any} */ ({
				revision: 1,
				width: 800,
				height: 600,
				quads: [ { ...quad, characterAnchor: undefined } ]
			})
		)
	);
});
