/*
===========================================================================

pvp-rank.test.mjs - the PvP rank (port-only 0x3FE8)

The worker decodes the standing whole or not at all and numbers the gains
itself, the HUD shows each gain once and stacks the gains of one opponent,
a gain snaps in, rests and fades, and the character window's row says the
rank, the progress, or the level that unlocks it.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";
import { defined } from "../helpers/defined.mjs";
const { createPvpRank, decodePvpRank, OP_PVP_RANK } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/pvp-rank/pvp-rank.ts"
);
const { createPvpRankHud } = await import( "../../src/engine/runtime/ui/hud/pvp-rank-hud.ts" );
const {
	PVP_RANK_GAIN_MS,
	PVP_RANK_HIT_MS,
	PVP_RANK_HIT_WAIT_MS,
	PVP_RANK_KILL_MARK_MS,
	PVP_RANK_UP_MS,
	pvpRankHitMarker,
	pvpRankUpTexts,
	PVP_RANK_GAIN_WAIT_MS,
	PVP_RANK_JOB_AREA_PIECES,
	pvpRankGainLabel,
	pvpRankGainMotion,
	pvpRankGainTexts,
	pvpRankLiftJobRow,
	pvpRankRow
} = await import(
	"../../src/engine/foundation/ui/pvp-rank.ts"
);
const { experimentalOptions } = await import( "../../src/engine/foundation/ui/experimental-options.ts" );

/*
================
frame

A 0x3FE8 frame with the given body.
================
*/
function frame( body ) {
	return { opcode: OP_PVP_RANK, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}

// The player's rows as the HUD is told them, with the world on the screen.
const ON = { gains: true, hitMarker: true, visible: true };
const OFF = { gains: false, hitMarker: true, visible: true };

/*
================
gainOf

A gain as the worker publishes it.

@param {number} sequence
@param {number} target
@param {number} xp
@param {import("../../src/engine/contracts/pvp-rank").PvpRankGainKind} kind
@returns {import("../../src/engine/contracts/pvp-rank").PvpRankGain}
================
*/
function gainOf( sequence, target, xp, kind ) {
	return { sequence, target, xp, kind };
}

const STANDING = {
	rankUps: 0,
	startLevel: 60,
	unlocked: true,
	rank: 2,
	ranks: 20,
	name: "Fighter",
	skill: 8000302,
	xp: 600,
	into: 100,
	need: 700
};
const BODY = { version: 1, ...STANDING };

test("the worker keeps the standing and numbers the gains itself", () => {
	const lane = createPvpRank();
	assert.equal( lane.state(), null );
	assert.equal( lane.receive( { opcode: 0x3fe7, payload: new Uint8Array() } ), null );
	assert.deepEqual( lane.receive( frame( BODY ) ), { rankUp: false } );
	assert.deepEqual( lane.state(), { ...STANDING, gains: [], rankUps: 0 } );
	// The shard numbers its gains anew after a restart; the client never does.
	lane.receive( frame( { ...BODY, gain: { id: 7, target: 44, xp: 100, kind: "KILL" } } ) );
	lane.receive( frame( { ...BODY, gain: { id: 1, target: 44, xp: 25, kind: "PARTY" } } ) );
	assert.deepEqual( defined( lane.state() ).gains, [
		gainOf( 1, 44, 100, "KILL" ),
		gainOf( 2, 44, 25, "PARTY" )
	] );
	// A standing without a gain keeps the gains already published.
	lane.receive( frame( BODY ) );
	assert.equal( defined( lane.state() ).gains.length, 2 );
	for ( let i = 0; i < 20; i++ ) {
		lane.receive( frame( { ...BODY, gain: { id: i, target: 1, xp: 1, kind: "ASSIST" } } ) );
	}
	assert.equal( defined( lane.state() ).gains.length, 8 );
	assert.equal( defined( defined( lane.state() ).gains.at( -1 ) ).sequence, 22 );
	lane.clear();
	assert.equal( lane.state(), null );
	lane.receive( frame( { ...BODY, gain: { id: 1, target: 1, xp: 1, kind: "KILL" } } ) );
	assert.equal( defined( lane.state() ).gains[0].sequence, 23, "a new session never reuses a number" );
});

test("below the start level the standing holds only the level", () => {
	const { state, gain } = decodePvpRank( frame( { version: 1, startLevel: 60, unlocked: false } ).payload );
	assert.deepEqual( state, {
		startLevel: 60,
		unlocked: false,
		rank: 0,
		ranks: 0,
		name: "",
		skill: 0,
		xp: 0,
		into: 0,
		need: 0
	} );
	assert.equal( gain, null );
	assert.deepEqual( pvpRankRow( { ...state, gains: [], rankUps: 0 } ), {
		label: "PvP Rank",
		text: "unlock with level 60",
		fraction: 0
	} );
});

test("a malformed standing is a protocol error, never a partial one", () => {
	for (
		const body of [
			{ ...BODY, version: 2 },
			{ ...BODY, unlocked: "yes" },
			{ ...BODY, rank: -1 },
			{ ...BODY, xp: 1.5 },
			{ ...BODY, name: "x".repeat( 33 ) },
			{ ...BODY, gain: { id: 1, target: 1, xp: 1, kind: "DERANK" } },
			{ ...BODY, gain: null },
			null
		]
	) {
		assert.throws( () => decodePvpRank( frame( body ).payload ), /PvP rank/ );
	}
	assert.throws( () => decodePvpRank( new Uint8Array( [ 0x7b ] ) ), /Malformed PvP rank/ );
});

test("the window's row names the rank and fills its gauge", () => {
	const state = { ...STANDING, gains: [] };
	assert.deepEqual( pvpRankRow( state ), {
		label: "PvP Rank 2",
		text: "Fighter  100 / 700",
		fraction: 100 / 700
	} );
	assert.deepEqual( pvpRankRow( { ...state, rank: 20, name: "Legend", xp: 800000, into: 0, need: 0 } ), {
		label: "PvP Rank 20",
		text: "Legend  800000",
		fraction: 1
	} );
});

test("with the rank shown the job rows move up and nothing else moves", () => {
	/** @type {(id: number, name: string, y: number) => { id: number, name: string, rect: [number, number, number, number] }} */
	const node = ( id, name, y ) => ({ id, name, rect: [ 20, y, 99, 15 ] });
	assert.equal( pvpRankLiftJobRow( node( 60, "GDR_PI_JOB_ALIAS_STA", 273 ) ).rect[1], 267 );
	assert.equal( pvpRankLiftJobRow( node( 71, "GDR_PI_JOB_ICON", 295 ) ).rect[1], 282 );
	assert.equal( pvpRankLiftJobRow( node( 72, "GDR_PI_JOB_TITLE", 296 ) ).rect[1], 283 );
	// The job EXP row moves by exactly the height of its strip: the rank's
	// row takes the place it leaves.
	assert.equal( pvpRankLiftJobRow( node( 74, "GDR_PI_JOB_EXP_GAUGE", 322 ) ).rect[1], 303 );
	assert.equal( pvpRankLiftJobRow( node( 75, "GDR_PI_JOB_EXP", 323 ) ).rect[1], 304 );
	// The job box itself and every other control stay where the game put them.
	const box = node( 102, "GDR_PI_DECO_JOB_AREA", 260 ), stat = node( 30, "GDR_PI_TEXT_HIT_DAT", 322 );
	assert.equal( pvpRankLiftJobRow( box ), box );
	assert.equal( pvpRankLiftJobRow( stat ), stat );
});

test("the job box is drawn whole, in order, with its gauge strip twice", () => {
	let row = 0;
	for ( const [, to, rows] of PVP_RANK_JOB_AREA_PIECES ) {
		assert.equal( to, row, "no gap and no overlap" );
		row += rows;
	}
	assert.equal( row, 96 );
	const strips = PVP_RANK_JOB_AREA_PIECES.filter( ( [from] ) => from === 58 );
	assert.deepEqual( strips.map( ( [, to, rows] ) => [ to, rows ] ), [ [ 39, 19 ], [ 58, 19 ] ] );
});

test("a gain names what it was paid for", () => {
	assert.equal( pvpRankGainLabel( { xp: 100, kind: "KILL" } ), "+100 XP" );
	assert.equal( pvpRankGainLabel( { xp: 25, kind: "ASSIST" } ), "+25 XP Assist" );
	assert.equal( pvpRankGainLabel( { xp: 25, kind: "PARTY" } ), "+25 XP Assist Party" );
	assert.equal( pvpRankGainLabel( { xp: 10, kind: "VEHICLE" } ), "+10 XP Vehicle" );
	assert.equal( pvpRankGainLabel( { xp: 20, kind: "TRANSPORT" } ), "+20 XP Transport" );
});

test("a gain snaps in from below, rests, then lifts and fades", () => {
	const start = defined( pvpRankGainMotion( 0 ) ),
		rest = pvpRankGainMotion( 600 ),
		late = defined( pvpRankGainMotion( PVP_RANK_GAIN_MS - 100 ) );
	assert.ok( start.lift < 0 && start.alpha === 0 && start.flash === 1 );
	assert.deepEqual( rest, { lift: 0, alpha: 1, flash: 0 } );
	assert.ok( late.lift > 0 && late.alpha > 0 && late.alpha < 0.3 );
	assert.equal( pvpRankGainMotion( PVP_RANK_GAIN_MS ), null );
	assert.equal( pvpRankGainMotion( -1 ), null );
	// It never dims on the way in.
	let alpha = -1;
	for ( let age = 0; age <= 140; age += 10 ) {
		const motion = defined( pvpRankGainMotion( age ) );
		assert.ok( motion.alpha >= alpha );
		alpha = motion.alpha;
	}
});

test("a gain stands beside the opponent, or mid-screen when he is not drawn", () => {
	const gain = gainOf( 1, 44, 100, "KILL" );
	const beside = pvpRankGainTexts( gain, 600, 0, true, 1600, 900 );
	// Four rim texts under the line itself.
	assert.equal( beside.length, 5 );
	const line = defined( beside.at( -1 ) );
	assert.equal( line.value, "+100 XP" );
	assert.equal( line.anchor, 44 );
	assert.ok( line.rect[0] > 0 && line.rect[1] > 0, "right of the name's middle and under it" );
	assert.equal( line.hAlign, 0 );
	assert.equal( line.fontStyle, 2, "bold" );
	assert.equal( beside[0].color[0], 0, "the rim is dark" );
	const second = defined( pvpRankGainTexts( gainOf( 1, 44, 25, "ASSIST" ), 600, 1, true, 1600, 900 ).at( -1 ) );
	assert.ok( second.rect[1] > line.rect[1], "a second gain stands under the first" );
	assert.ok( second.fontIndex !== line.fontIndex, "the kill is the larger line" );
	const loose = defined( pvpRankGainTexts( gain, 600, 0, false, 1600, 900 ).at( -1 ) );
	assert.equal( loose.anchor, undefined );
	assert.equal( loose.hAlign, 1 );
	assert.equal( loose.rect[0] + loose.rect[2] / 2, 800, "centred on the screen" );
	assert.deepEqual( pvpRankGainTexts( gain, PVP_RANK_GAIN_MS, 0, true, 1600, 900 ), [] );
});

test("a gain waits until its opponent is shown fallen", () => {
	const hud = createPvpRankHud();
	const gains = [ gainOf( 1, 44, 100, "KILL" ) ];
	/** @type {(deathState: boolean) => any} */
	const game = deathState => ({ pvpRank: { ...STANDING, gains }, vitals: [ { gid: 44, deathState } ] });
	// The shard has paid, the blow is still on its way: nothing shows yet.
	assert.equal( hud.reconcile( game( false ), ON, 1000 ), false );
	assert.equal( hud.state().length, 0 );
	assert.equal( hud.waiting(), 1 );
	assert.equal( hud.reconcile( game( false ), ON, 1300 ), false );
	// The fatal impact lands: the gain starts now, not when it arrived.
	assert.equal( hud.reconcile( game( true ), ON, 1400 ), true );
	assert.deepEqual( hud.state().map( entry => entry.started ), [ 1400 ] );
	assert.equal( hud.waiting(), 0 );
	// An opponent who never falls on this screen: the gain starts on its own.
	const late = createPvpRankHud();
	late.reconcile( game( false ), ON, 0 );
	assert.equal( late.reconcile( game( false ), ON, PVP_RANK_GAIN_WAIT_MS - 1 ), false );
	assert.equal( late.reconcile( game( false ), ON, PVP_RANK_GAIN_WAIT_MS ), true );
	// An opponent who is not among the published objects is not waited for.
	const gone = createPvpRankHud();
	assert.equal( gone.reconcile( { pvpRank: { ...STANDING, gains }, vitals: [] }, ON, 0 ), true );
});

test("the HUD shows each gain once and stacks one opponent's gains", () => {
	const hud = createPvpRankHud();
	const gains = [ gainOf( 1, 44, 100, "KILL" ), gainOf( 2, 44, 25, "ASSIST" ), gainOf( 3, 45, 100, "KILL" ) ];
	const game = { pvpRank: { ...STANDING, gains }, vitals: [] };
	assert.equal( hud.reconcile( null, ON, 0 ), false );
	assert.equal( hud.reconcile( game, ON, 1000 ), true );
	assert.deepEqual( hud.state().map( entry => [ entry.gain.sequence, entry.row, entry.started ] ), [
		[ 1, 0, 1000 ],
		[ 2, 1, 1000 ],
		[ 3, 0, 1000 ]
	] );
	assert.equal( hud.alive( 1500 ), true );
	// The same publication again (a teleport, any later frame) plays nothing.
	assert.equal( hud.reconcile( game, ON, 1500 ), false );
	assert.equal( hud.state().length, 3 );
	assert.equal( hud.alive( 1000 + PVP_RANK_GAIN_MS ), false );
	assert.equal( hud.reconcile( game, ON, 1000 + PVP_RANK_GAIN_MS ), false );
	assert.equal( hud.state().length, 0, "a finished gain leaves" );
	// With the row off a gain is marked seen and never played later.
	const next = { pvpRank: { ...STANDING, gains: [ ...gains, gainOf( 4, 44, 100, "KILL" ) ] }, vitals: [] };
	assert.equal( hud.reconcile( next, OFF, 9000 ), false );
	assert.equal( hud.reconcile( next, ON, 9100 ), false );
	assert.equal( hud.state().length, 0 );
	hud.reconcile( { pvpRank: { ...STANDING, gains: [ gainOf( 5, 1, 1, "KILL" ) ] }, vitals: [] }, ON, 9200 );
	assert.equal( hud.state().length, 1 );
	hud.reset();
	assert.equal( hud.state().length, 0 );
});

test("Show PvP XP on kill is on unless the player turns it off", () => {
	for ( const value of [ undefined, null, {}, { pvpXpOnKill: 1 } ] ) {
		assert.equal( experimentalOptions( value ).pvpXpOnKill, true );
	}
	assert.equal( experimentalOptions( { pvpXpOnKill: false } ).pvpXpOnKill, false );
});

test("a match bonus is named, stands mid-screen and waits for the world", () => {
	assert.equal( pvpRankGainLabel( { xp: 150, kind: "WIN" } ), "+150 XP Victory" );
	assert.equal( pvpRankGainLabel( { xp: 75, kind: "FLAG" } ), "+75 XP Flag" );
	assert.equal( pvpRankGainLabel( { xp: 40, kind: "POINT" } ), "+40 XP Capture" );
	// No opponent: never anchored, even when asked to.
	const line = defined( pvpRankGainTexts( gainOf( 1, 0, 150, "WIN" ), 600, 0, true, 1600, 900 ).at( -1 ) );
	assert.equal( line.anchor, undefined );
	assert.equal( line.hAlign, 1 );
	const hud = createPvpRankHud();
	const game = { pvpRank: { ...STANDING, gains: [ gainOf( 1, 0, 150, "WIN" ) ], rankUps: 0 }, vitals: [] };
	// On the way home the world is not on the screen: the bonus waits, past
	// any opponent's wait.
	assert.equal( hud.reconcile( game, { ...ON, visible: false }, 0 ), false );
	assert.equal( hud.reconcile( game, { ...ON, visible: false }, 60000 ), false );
	assert.equal( hud.waiting(), 1 );
	assert.equal( hud.reconcile( game, ON, 60100 ), true );
	assert.deepEqual( hud.state().map( entry => entry.started ), [ 60100 ] );
});

test("a gain that lifts the rank counts one rank-up, and the HUD tells it once", () => {
	const lane = createPvpRank();
	/** @type {(body: object) => { opcode: number, payload: Uint8Array }} */
	const frame = body => ({ opcode: OP_PVP_RANK, payload: new TextEncoder().encode( JSON.stringify( body ) ) });
	// The standing at entry is no rank-up, whatever rank it names.
	assert.deepEqual( lane.receive( frame( BODY ) ), { rankUp: false } );
	const gain = { id: 1, target: 44, xp: 100, kind: "KILL" };
	assert.deepEqual( lane.receive( frame( { ...BODY, gain } ) ), { rankUp: false } );
	assert.deepEqual( lane.receive( frame( { ...BODY, rank: BODY.rank + 1, name: "Veteran", gain } ) ), {
		rankUp: true
	} );
	assert.equal( defined( lane.state() ).rankUps, 1 );
	assert.equal( lane.receive( { opcode: 0x1234, payload: new Uint8Array() } ), null );

	const hud = createPvpRankHud();
	/** @type {(rankUps: number) => any} */
	const at = rankUps => ({ pvpRank: { ...STANDING, rank: 3, name: "Veteran", gains: [], rankUps }, vitals: [] });
	// The first standing sets the count: an old rank-up is not played.
	assert.equal( hud.reconcile( at( 4 ), ON, 0 ), false );
	assert.equal( hud.rankUp(), null );
	assert.equal( hud.reconcile( at( 5 ), ON, 100 ), true );
	assert.deepEqual( hud.rankUp(), { rank: 3, name: "Veteran", started: 100 } );
	assert.equal( hud.alive( 200 ), true );
	assert.equal( hud.reconcile( at( 5 ), ON, 200 ), false, "told once" );
	const texts = pvpRankUpTexts( { rank: 3, name: "Veteran" }, 600, 1600, 900 );
	assert.deepEqual( [ ...new Set( texts.map( text => text.value ) ) ], [ "RANK UP", "Rank 3  Veteran" ] );
	assert.deepEqual( pvpRankUpTexts( { rank: 3, name: "Veteran" }, PVP_RANK_UP_MS, 1600, 900 ), [] );
	hud.reconcile( at( 5 ), ON, 100 + PVP_RANK_UP_MS );
	assert.equal( hud.rankUp(), null );
});

test("a hit marker shows when the blow lands on a player, and only with the rank", () => {
	const player = [ { gid: 44, kind: "player" }, { gid: 50, kind: "monster" } ];
	/** @type {(hp: number, impacts: any[], deathState?: boolean) => any} */
	const game = ( hp, impacts, deathState = false ) => ({
		localGid: 7,
		pvpRank: { ...STANDING, gains: [], rankUps: 0 },
		vitals: [ { gid: 44, hp, deathState }, { gid: 50, hp: 900 } ],
		casts: [
			{
				token: 1,
				caster: 7,
				results: [ { target: 44, impacts }, {
					target: 50,
					impacts: [ { stage: 0, damage: 30, fatal: false } ]
				} ]
			},
			{ token: 2, caster: 9, results: [ { target: 44, impacts: [ { stage: 0, damage: 99, fatal: false } ] } ] }
		]
	});
	const hit = { stage: 0, damage: 120, fatal: false }, second = { stage: 1, damage: 80, fatal: false };
	const hud = createPvpRankHud();
	// The result arrived, the bar has not moved: nothing yet. The monster
	// (50) and the other caster's blow never mark.
	assert.equal( hud.reconcileHits( game( 1000, [ hit, second ] ), player, true, 0 ), 0 );
	assert.equal( hud.alive( 10 ), true, "the UI keeps looking while a hit waits" );
	// The bar falls once: one marker, the second hit waits for the next fall.
	assert.equal( hud.reconcileHits( game( 880, [ hit, second ] ), player, true, 100 ), 1 );
	assert.deepEqual( hud.marks(), [ { target: 44, kill: false, started: 100 } ] );
	assert.equal( hud.reconcileHits( game( 880, [ hit, second ] ), player, true, 150 ), 0 );
	assert.equal( hud.reconcileHits( game( 800, [ hit, second ] ), player, true, 200 ), 1 );
	// A fatal impact waits for the fall, then marks the kill.
	const fatal = { stage: 2, damage: 800, fatal: true };
	assert.equal( hud.reconcileHits( game( 0, [ hit, second, fatal ] ), player, true, 1000 ), 0 );
	assert.equal( hud.reconcileHits( game( 0, [ hit, second, fatal ], true ), player, true, 1100 ), 1 );
	assert.deepEqual( hud.marks(), [ { target: 44, kill: true, started: 1100 } ] );
	// A blow the screen never shows marks on its own after the wait.
	const late = createPvpRankHud();
	late.reconcileHits( game( 1000, [ hit ] ), player, true, 0 );
	assert.equal( late.reconcileHits( game( 1000, [ hit ] ), player, true, PVP_RANK_HIT_WAIT_MS - 1 ), 0 );
	assert.equal( late.reconcileHits( game( 1000, [ hit ] ), player, true, PVP_RANK_HIT_WAIT_MS ), 1 );
	// Off, or on a shard without the rank: nothing, and nothing later either.
	const off = createPvpRankHud();
	assert.equal( off.reconcileHits( game( 1000, [ hit ] ), player, false, 0 ), 0 );
	assert.equal( off.reconcileHits( game( 500, [ hit ] ), player, true, 100 ), 0 );
	const plain = createPvpRankHud();
	const { pvpRank: _, ...native } = game( 1000, [ hit ] );
	plain.reconcileHits( native, player, true, 0 );
	assert.equal( plain.reconcileHits( { ...native, vitals: [ { gid: 44, hp: 500 } ] }, player, true, 100 ), 0 );
});

test("the hit marker is four strokes that open and fade, larger and red for the kill", () => {
	const fresh = pvpRankHitMarker( 0, false ), old = pvpRankHitMarker( PVP_RANK_HIT_MS - 10, false );
	assert.equal( fresh.length, 4 );
	assert.equal( fresh[0].color[3], 1 );
	assert.ok( old[0].color[3] < 0.2 );
	assert.ok( old[1].rect[0] > fresh[1].rect[0], "it opens" );
	assert.deepEqual( pvpRankHitMarker( PVP_RANK_HIT_MS, false ), [] );
	const kill = pvpRankHitMarker( 0, true );
	assert.ok( kill[1].rect[2] > fresh[1].rect[2] && kill[0].color[1] < 0.5 );
	assert.equal( pvpRankHitMarker( PVP_RANK_HIT_MS, true ).length, 4, "the kill's marker stays longer" );
	assert.deepEqual( pvpRankHitMarker( PVP_RANK_KILL_MARK_MS, true ), [] );
});
