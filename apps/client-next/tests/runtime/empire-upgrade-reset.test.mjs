/*
===========================================================================

empire-upgrade-reset.test.mjs - upgrades that belong to the animal

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). An upgrade belongs to the
transport animal: every animal has its own levels, the last one up to ten
to a track, and a worker that moves up to the next animal starts his
tracks at level 0 again. The card of such a worker shows ten pips that
touch nothing and can be counted, with the level in numbers beside them,
and the panel of an animal that starts the upgrades again says so. The
window's other places have their own test (empire-window.test.mjs), and so
have the lane (empire.test.mjs) and the tooltip (empire-tooltip.test.mjs).

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { frame, horse, idle, opening } from "../helpers/empire-fixtures.mjs";
import { apart, BODY_WIDTH, disjoint, PENS, solid, within } from "../helpers/empire-layout-proofs.mjs";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createEmpire } = await load( "runtime/simulation/worker/session/world/gameplay/empire/empire.ts" );
const { empireWorkerCard } = await load( "foundation/ui/empire-window-layout.ts" );

// The levels of the last animal's tracks, and the reset's few words.
const LEVELS = 10;
const RESET_BRIEF = "Upgrades start anew";

/*
================
resetState

A window with two workers: one whose four tracks have ten levels, seven of
the first bought, and whose next animal starts the upgrades again; and one
with a ten-level track over a five-level one, whose next animal keeps them.
================
*/
function resetState() {
	const lane = createEmpire();
	const tracks = idle.upgrades.map( ( row, index ) => ({ ...row, level: index === 0 ? 7 : row.level, max: LEVELS }) );
	lane.receive(
		frame( {
			...opening,
			workers: [ { ...idle, upgrades: tracks, nextTransport: { ...horse, resets: true } }, {
				...idle,
				id: 13,
				number: 2,
				upgrades: [ tracks[0], idle.upgrades[1] ]
			} ]
		} ),
		0
	);
	return lane.state();
}

test("a track of ten levels has ten pips that touch nothing, whatever the font", () => {
	const state = resetState();
	for ( const pen of PENS ) {
		for ( const row of state.workers ) {
			const what = "worker " + row.number + " at line " + pen.line;
			const card = empireWorkerCard( pen, { row, recovery: state }, [ 18, 80, BODY_WIDTH ] );
			disjoint( card.items, what );
			within( card.items, card.items[0].rect, what );
			// Every level has its pip, and the level stays written in numbers.
			const pips = card.items.filter( item => item.kind === "pip" );
			assert.equal( pips.length, row.upgrades.reduce( ( sum, upgrade ) => sum + upgrade.max, 0 ), what );
			assert.ok( card.items.some( item => item.kind === "text" && item.value === "7 / 10" ), what );
			// The first track's seven bought levels are seven lit pips, from the left.
			assert.deepEqual(
				pips.slice( 0, LEVELS ).map( pip => pip.on ),
				Array.from( { length: LEVELS }, ( _, index ) => index < 7 ),
				what
			);
			// No pip lies on another pip, a text, a button or a picture, and
			// two neighbours keep a gap, so the levels can be counted.
			const others = solid( card.items );
			pips.forEach( ( pip, index ) => {
				assert.ok( pip.rect[2] >= 4 && pip.rect[3] >= 4, what + ": a pip is large enough to see" );
				for ( const other of [ ...pips.slice( index + 1 ), ...others ] ) {
					assert.ok( apart( pip, other ), what + ": a pip lies on " + JSON.stringify( other ) );
				}
				const next = pips[index + 1];
				if ( next && next.rect[1] === pip.rect[1] ) {
					assert.ok( next.rect[0] - (pip.rect[0] + pip.rect[2]) >= 2, what + ": two pips touch" );
				}
			} );
			// Every track has a row of pips of its own, and all rows start at one place.
			const middle = pip => pip.rect[1] + pip.rect[3] / 2;
			const rows = [ ...new Set( pips.map( middle ) ) ];
			assert.equal( rows.length, row.upgrades.length, what );
			const starts = rows.map( at =>
				Math.min( ...pips.filter( pip => middle( pip ) === at ).map( pip => pip.rect[0] ) )
			);
			assert.equal( new Set( starts ).size, 1, what );
		}
	}
	// In the game's font ten pips leave every gain its one line beside its button.
	const card = empireWorkerCard( PENS[0], { row: state.workers[0], recovery: state }, [ 0, 0, BODY_WIDTH ] );
	for ( const want of [ "+0% -> +10% speed", "+20% -> +30% profit", "1.0% -> 1.5% HP every 5 s" ] ) {
		assert.ok( card.items.some( item => item.kind === "text" && item.value === want ), want );
	}
});

test("the panel of an animal that starts the upgrades again says so under its name, and stays compact", () => {
	const state = resetState();
	const card = empireWorkerCard( PENS[0], { row: state.workers[0], recovery: state }, [ 0, 0, BODY_WIDTH ] );
	const text = value => card.items.find( item => item.kind === "text" && item.value === value );
	const inset = card.items.find( item => item.kind === "panel" && item.ground === "inset" );
	const button = card.items.find( item => item.kind === "button" && item.id === "empire-improve:12:0" );
	const note = text( RESET_BRIEF ), name = text( "Next: Horse" );
	assert.equal( note.ink, "warn", "the words are written as a warning" );
	assert.ok( note.rect[1] >= name.rect[1] + name.rect[3], "the note stands under the name" );
	assert.ok( apart( note, button ) && apart( name, button ) );
	within( [ note, name, button ], inset.rect, "the next transport" );
	assert.equal( inset.rect[3], 32 + 12, "the panel is no taller than without the note" );
	// A larger font makes the panel as tall as its words; nothing leaves it.
	for ( const pen of PENS ) {
		const large = empireWorkerCard( pen, { row: state.workers[0], recovery: state }, [ 0, 0, BODY_WIDTH ] );
		const ground = large.items.find( item => item.kind === "panel" && item.ground === "inset" );
		const words = large.items.filter( item =>
			item.kind === "text" && (item.value === RESET_BRIEF || item.value === "Next: Horse")
		);
		assert.equal( words.length, 2, "line " + pen.line );
		within( words, ground.rect, "the next transport at line " + pen.line );
	}
	// An animal that keeps the upgrades has no such words.
	const kept = empireWorkerCard( PENS[0], { row: state.workers[1], recovery: state }, [ 0, 0, BODY_WIDTH ] );
	assert.ok( !kept.items.some( item => item.kind === "text" && item.value === RESET_BRIEF ) );
});
