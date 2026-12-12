/*
===========================================================================

empire-wheel-pool.test.mjs - what the Empire's wheel can bring

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). The wheel of the Suit tab says
everything the wheel can put on the job suit (contracts/empire.ts
EmpireSuitRoll): the lane reads the list strictly, with the words the
server sends for every bonus (a label and a unit) and its chance; the
window writes each in those words with the range of its value, never by
the codename of the option behind it and without its chance (the chances
are all alike), and lays the list out in columns under
the wheel so that nothing lies on another thing. The Suit tab's other
tests are in empire-suit.test.mjs, the wheel's three turns in
empire-wheel-turns.test.mjs.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";
import { frame, pool, suit, suited, wheel } from "../helpers/empire-fixtures.mjs";
import { BODY_WIDTH, disjoint, PENS, within } from "../helpers/empire-layout-proofs.mjs";
import { paint } from "../helpers/empire-paint.mjs";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createEmpire, decodeEmpireState } = await load(
	"runtime/simulation/worker/session/world/gameplay/empire/empire.ts"
);
const { EMPIRE_POOL_LINE, empireSuitRollLine, empireSuitShown, empireSuitTab } = await load(
	"foundation/ui/empire-suit-layout.ts"
);
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );

// A label as long as the wire allows one.
const LABEL_MOST = 40;
// What the Suit tab reads of the player's own in these tests.
const GOLD = "100000000";

/*
================
carriedSuit

The suit as the inventory presents it in slot 20.
================
*/
function carriedSuit() {
	return /** @type {any} */ ({
		slot: 20,
		refObjId: 1,
		typeFlags: 0x2c,
		name: "Trader suit",
		magic: [],
		magicReferences: []
	});
}

/*
================
decode

The window of a body, as the lane reads it.
================
*/
function decode( body ) {
	return decodeEmpireState( frame( body ).payload );
}

/*
================
spun

The fixture's board with a changed wheel.
================
*/
function spun( change ) {
	return { ...suited, suit: { ...suit, wheel: { ...wheel, ...change } } };
}

/*
================
chanceTexts

The texts that name a chance: a bare number and a percent sign and
nothing else, as "20%" and "12.5%" are. A bonus counted in percent is no
such text: its sign follows its label and its value ("Movement speed
+2%"), and a suit stat's whole bonus has its plus and a space ("+5.00 %").
================
*/
function chanceTexts( texts ) {
	return texts.filter( value => /^\d+(\.\d+)?%$/.test( value ) );
}

/*
================
twelve

Twelve bonuses the wheel can bring, with the given labels; every other
one is counted in percent.
================
*/
function twelve( label = index => "Bonus " + index ) {
	return Array.from( { length: 12 }, ( _, index ) => ({
		id: 100 + index,
		name: "MATTR_OPT_" + index,
		label: label( index ),
		unit: index % 2 ? "%" : "",
		min: 1 + index,
		max: 1000000 - index,
		chance: index % 2 ? 1000 : 5 + index
	}) );
}

test("the lane reads what the wheel can bring, inside its bounds", () => {
	assert.deepEqual( defined( defined( decode( suited ).suit ).wheel ).pool, pool );
	// A wheel that brings nothing says so with an empty list; one of 32 bonuses is the longest.
	assert.deepEqual( defined( defined( decode( spun( { pool: [] } ) ).suit ).wheel ).pool, [] );
	const edges = Array.from( { length: 32 }, ( _, index ) => ({
		id: index ? 65535 : 1,
		name: index ? "x".repeat( 64 ) : "x",
		label: index ? "x".repeat( LABEL_MOST ) : "x",
		unit: index % 2 ? "%" : "",
		min: index ? 1000000 : 1,
		max: 1000000,
		chance: index ? 1000 : 0
	}) );
	assert.deepEqual( defined( defined( decode( spun( { pool: edges } ) ).suit ).wheel ).pool, edges );
	// A server without a wheel names no pool either.
	assert.equal( defined( decode( { ...suited, suit: { ...suit, wheel: null } } ).suit ).wheel, null );
});

test("a wheel without its pool, or with a bonus out of its bounds, is a protocol error", () => {
	const roll = change => spun( { pool: [ { ...pool[0], ...change } ] } );
	const { pool: _pool, ...poolless } = wheel;
	const bodies = {
		"a wheel without a pool": { ...suited, suit: { ...suit, wheel: poolless } },
		"a pool that is null": spun( { pool: null } ),
		"a pool that is no list": spun( { pool: {} } ),
		"a pool of 33 bonuses": spun( {
			pool: Array.from( { length: 33 }, ( _, index ) => ({ ...pool[0], id: index + 1 }) )
		} ),
		"a bonus that is no object": spun( { pool: [ 5 ] } ),
		"a bonus without an id": roll( { id: 0 } ),
		"a bonus whose id is past a word": roll( { id: 65536 } ),
		"a bonus whose id is not whole": roll( { id: 1.5 } ),
		"a bonus without a name": roll( { name: "" } ),
		"a bonus whose name is too long": roll( { name: "x".repeat( 65 ) } ),
		"a bonus whose name is no text": roll( { name: 5 } ),
		"a bonus whose name is left out": roll( { name: undefined } ),
		"a bonus whose label is left out": roll( { label: undefined } ),
		"a bonus whose label is empty": roll( { label: "" } ),
		"a bonus whose label is null": roll( { label: null } ),
		"a bonus whose label is no text": roll( { label: 5 } ),
		"a bonus whose label is too long": roll( { label: "x".repeat( LABEL_MOST + 1 ) } ),
		"a bonus whose unit is left out": roll( { unit: undefined } ),
		"a bonus whose unit is null": roll( { unit: null } ),
		"a bonus whose unit the client does not know": roll( { unit: "pt" } ),
		"a bonus whose unit is a spaced percent sign": roll( { unit: " %" } ),
		"a bonus whose unit is no text": roll( { unit: 1 } ),
		"a smallest value of zero": roll( { min: 0 } ),
		"a smallest value over the largest": roll( { min: 4, max: 3 } ),
		"a largest value past its bound": roll( { max: 1000001 } ),
		"a value that is not whole": roll( { min: 1.5 } ),
		"a value that is left out": roll( { max: undefined } ),
		"a negative chance": roll( { chance: -1 } ),
		"a chance past a whole": roll( { chance: 1001 } ),
		"a chance that is not whole": roll( { chance: 12.5 } ),
		"a chance that is left out": roll( { chance: undefined } )
	};
	for ( const [what, body] of Object.entries( bodies ) ) {
		assert.throws( () => decode( body ), /Invalid empire state/, what );
		// And the lane refuses the frame without opening a window.
		const lane = createEmpire();
		assert.throws( () => lane.receive( frame( body ), 0 ), /Invalid empire state/, what );
		assert.equal( lane.state(), null, what );
	}
});

test("a bonus the wheel can bring is written in the server's words, with the range of its value", () => {
	const line = roll => empireSuitRollLine( roll );
	assert.equal( line( pool[0] ), "Str +1 - 3" );
	assert.equal( line( pool[1] ), "HP +50 - 150" );
	assert.equal( line( { label: "Str", unit: "", min: 1, max: 10 } ), "Str +1 - 10" );
	assert.equal( line( { label: "HP", unit: "", min: 50, max: 500 } ), "HP +50 - 500" );
	// A bonus counted in percent has its sign once, after the range.
	assert.equal( line( { label: "Movement speed", unit: "%", min: 1, max: 5 } ), "Movement speed +1 - 5%" );
	assert.equal( line( { label: "Phy. damage", unit: "%", min: 2, max: 12 } ), "Phy. damage +2 - 12%" );
	// A bonus of one magnitude only is worded as a carried one.
	assert.equal( line( { label: "Str", unit: "", min: 3, max: 3 } ), "Str +3" );
	assert.equal( line( pool[2] ), "Movement speed +2%" );
	// Large values have their separators.
	assert.equal( line( { label: "HP", unit: "", min: 1000, max: 1000000 } ), "HP +1,000 - 1,000,000" );
	// The codename the entry also carries is in no line.
	for ( const roll of pool ) assert.ok( !line( roll ).includes( roll.name ), roll.name );
	// The display words the whole pool, in the server's order, with or
	// without the player's inventory, and says no chance: the lane read
	// them (200, 125 and 675), and no word has them.
	const state = defined( decode( suited ).suit );
	const worded = [ "Str +1 - 3", "HP +50 - 150", "Movement speed +2%" ];
	assert.deepEqual( defined( state.wheel ).pool.map( roll => roll.chance ), [ 200, 125, 675 ] );
	assert.deepEqual( chanceTexts( [ "20%", "12.5%", "67.5%", "100%", ...worded ] ), [
		"20%",
		"12.5%",
		"67.5%",
		"100%"
	] );
	assert.deepEqual( chanceTexts( empireSuitShown( state, null ).pool ), [] );
	assert.deepEqual( empireSuitShown( state, { items: [ carriedSuit() ], gold: "1" } ).pool, worded );
	assert.deepEqual( empireSuitShown( state, null ).pool, worded );
	assert.deepEqual( empireSuitShown( { ...state, wheel: null }, null ).pool, [] );
});

test("the Wheel block lists what the wheel can bring under its buttons, a line per bonus and no chance anywhere", () => {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( suited ), 0 );
	hud.reconcile( lane.state(), 0 );
	hud.activate( "empire-tab:suit", lane.state() );
	const drawn = paint( hud, lane.state(), 900, 1600, { items: [ carriedSuit() ], gold: GOLD } );
	const place = value => defined( drawn.places.find( row => row[0] === value ), value )[2];
	const head = place( EMPIRE_POOL_LINE );
	assert.equal( EMPIRE_POOL_LINE, "Possible bonuses:" );
	for ( const turn of [ "add", "refresh", "reroll" ] ) {
		const button = defined( drawn.button( "empire-suit-wheel:" + turn ), turn );
		assert.ok( head[1] >= button.rect[1] + 24, "under the " + button.value + " button" );
	}
	let last = 0;
	for ( const words of [ "Str +1 - 3", "HP +50 - 150", "Movement speed +2%" ] ) {
		const left = place( words );
		assert.equal( left[1], head[1] + head[3], words + ": in the row under the line that says what they are" );
		assert.ok( left[0] > last, "the three stand side by side in the server's order" );
		last = left[0];
	}
	// No text of the window is a chance: neither the fixture's three nor any
	// other bare percentage. A bonus counted in percent keeps its sign.
	assert.deepEqual( chanceTexts( drawn.texts ), [] );
	// (Str's 20% is also how often a level of the fixture fails, "fails 20%".)
	for ( const chance of [ "12.5%", "67.5%" ] ) {
		assert.ok( !drawn.texts.some( value => value.includes( chance ) ), chance );
	}
	assert.ok( drawn.texts.includes( "Movement speed +2%" ) );
	// The bonuses the suit carries stand over them, in the same words.
	assert.ok( place( "Str +3" )[1] < head[1] && place( "HP +120" )[1] < head[1] );
	// Nothing in the window names an option by its codename.
	assert.deepEqual( drawn.texts.filter( value => value.includes( "MATTR_" ) ), [] );
	// A wheel that brings nothing has no such list, and a server without a wheel none either.
	for ( const body of [ spun( { pool: [] } ), { ...suited, suit: { ...suit, wheel: null } } ] ) {
		const other = createEmpire();
		other.receive( frame( body ), 0 );
		const tab = defined( other.state().suit );
		const block = empireSuitTab( PENS[0], tab, empireSuitShown( tab, null ), other.state().coins, [
			0,
			0,
			BODY_WIDTH
		] );
		assert.ok( !block.items.some( item => item.kind === "text" && item.value === EMPIRE_POOL_LINE ) );
	}
});

test("twelve bonuses stand in columns that hold every line whole, and nothing lies on another thing", () => {
	const LONG = "Wordwithoutanyspaceatallthatgoesonandonandonandonandonandonandonx";
	const pools = [
		twelve(),
		twelve( index => index % 2 ? "Str" : "Resistance to frostbite and more" ),
		twelve( index => (index + " " + LONG).slice( 0, LABEL_MOST ) ),
		twelve( index => ("Bonus " + index + " of the old silk road's longest caravans").slice( 0, LABEL_MOST ) ),
		Array.from( { length: 32 }, ( _, index ) => ({ ...pool[index % 3], id: index + 1 }) ),
		[ pool[0] ]
	];
	const heights = [];
	for ( const list of pools ) {
		const state = decode( spun( { pool: list } ) ), tab = defined( state.suit );
		const shown = empireSuitShown( tab, null );
		for ( const pen of PENS ) {
			const what = list.length + " of " + list[0].label.slice( 0, 12 ) + " at line " + pen.line;
			const block = empireSuitTab( pen, tab, shown, state.coins, [ 18, 80, BODY_WIDTH ] );
			disjoint( block.items, what );
			within( block.items, [ 18, 80, BODY_WIDTH, block.height ], what );
			const texts = block.items.filter( item => item.kind === "text" );
			const head = defined( texts.find( item => item.value === EMPIRE_POOL_LINE ), what );
			const under = texts.filter( item => item.rect[1] >= head.rect[1] + head.rect[3] );
			// Every bonus is written out whole, on one line or wrapped at a
			// space, and no text is given a box narrower than its words.
			const words = under.map( item => item.value ).join( " " );
			assert.ok( !texts.some( item => item.value.includes( "MATTR_" ) ), what + ": a codename" );
			for ( const row of shown.pool ) {
				assert.ok( words.replaceAll( " ", "" ).includes( row.replaceAll( " ", "" ) ), what + ": " + row );
			}
			for ( const item of under ) {
				assert.ok( item.rect[2] >= pen.measure( item.value ), what + ": " + item.value );
			}
			// No bonus has its chance: every text under the head is a
			// bonus's own, in white, and none is a bare percentage.
			assert.deepEqual( under.filter( item => item.ink !== "white" ), [], what );
			assert.deepEqual( chanceTexts( texts.map( item => item.value ) ), [], what );
			const columns = new Set( under.map( item => item.rect[0] ) );
			assert.ok( columns.size >= 1 && columns.size <= 3, what + ": " + columns.size + " columns" );
			if ( pen === PENS[0] ) heights.push( [ list.length, columns.size, block.height ] );
		}
	}
	// Short lines stand in three wide columns, so twelve take four rows; lines too long for a column take fewer.
	assert.equal( heights[0][1], 3, "short lines: " + JSON.stringify( heights ) );
	assert.equal( heights[4][1], 3, "the longest list: " + JSON.stringify( heights ) );
	for ( const long of [ 2, 3 ] ) assert.ok( heights[long][1] < 3, "long lines: " + JSON.stringify( heights ) );
	assert.equal( heights[0][2] - heights[5][2], 3 * PENS[0].line, "twelve short lines are four rows" );
	// The painted window with twelve bonuses and with the longest list fits both screens.
	for ( const list of [ pools[0], pools[1], pools[2], pools[3], pools[4] ] ) {
		const lane = createEmpire(), hud = createEmpireHud();
		lane.receive( frame( spun( { pool: list } ) ), 0 );
		hud.reconcile( lane.state(), 0 );
		hud.activate( "empire-tab:suit", lane.state() );
		for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
			const what = list.length + " bonuses at " + screenWidth + "x" + screenHeight;
			const drawn = paint( hud, lane.state(), screenHeight, screenWidth, {
				items: [ carriedSuit() ],
				gold: GOLD
			} );
			const [x, y, width, height] = drawn.windows[0].rect;
			assert.ok(
				x >= 0 && y >= 0 && x + width <= screenWidth && y + height <= screenHeight,
				what + ": the window"
			);
			const solid = [
				...drawn.places.filter( row => row[0].length > 1 ).map( row => ({
					kind: "text",
					value: row[0],
					rect: row[2]
				}) ),
				...drawn.buttons.map( button => ({ kind: "button", value: button.value, rect: button.rect }) ),
				...drawn.items.map( item => ({ kind: "item", value: item.id, rect: item.rect }) )
			];
			disjoint( solid, what );
			within( solid, [ x, y, width, height ], what );
			assert.ok( drawn.texts.includes( EMPIRE_POOL_LINE ), what );
			assert.deepEqual( chanceTexts( drawn.texts ), [], what );
			assert.deepEqual( drawn.texts.filter( value => value.includes( "MATTR_" ) ), [], what );
		}
	}
});
