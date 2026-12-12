/*
===========================================================================

empire-wheel-turns.test.mjs - the three turns of the Empire's wheel

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE_SUIT). The wheel of
the Suit tab has three turns in place of one spin (contracts/empire.ts
EmpireWheelTurn): Add puts one more random bonus on the job suit, as many
as it has room for at most; Refresh keeps the bonuses and rolls only their
values anew; Reroll puts as many new bonuses in their place. These tests
hold the client's side of them to what the server sends:

	the wire      what each turn costs, read strictly, and the old shape
	              with one price refused; the three requests' bytes
	the buttons   Add, Refresh and Reroll with their prices, which of them
	              are greyed in every state of the suit and the purse,
	              what their tooltips say, and that a greyed one sends
	              nothing
	the layout    the headline over the bonuses, the order of the three
	              buttons, and that nothing lies on another thing with the
	              longest prices and twelve possible bonuses, in every
	              font and on both screens

The Suit tab's other tests are in empire-suit.test.mjs, the list of what
the wheel can bring in empire-wheel-pool.test.mjs.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";
import { frame, pathless, suit, suited, trading, wheel } from "../helpers/empire-fixtures.mjs";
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
const { EMPIRE_WHEEL_OPERATIONS, EMPIRE_WHEEL_TURNS, empireWheelTurnOpen } = await load( "contracts/empire.ts" );
const { createEmpire, decodeEmpireState } = await load(
	"runtime/simulation/worker/session/world/gameplay/empire/empire.ts"
);
const {
	EMPIRE_NO_BONUSES_LINE,
	EMPIRE_NO_SUIT_LINE,
	EMPIRE_WHEEL_EMPTY_LINE,
	EMPIRE_WHEEL_KEEP_LINE,
	empireSuitShown,
	empireSuitTab,
	empireWheelClosedLine,
	empireWheelHeadline,
	empireWheelOffer,
	empireWheelTurnLine
} = await load( "foundation/ui/empire-suit-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );

const TURNS = [ "add", "refresh", "reroll" ];
const ADD_LINE =
	"Puts one more random bonus on the suit, up to 3. The first one takes the Str or Int the suit came with off it.";
const REFRESH_LINE = "Keeps your bonuses and rolls only their values anew.";
const REROLL_LINE = "Replaces all your bonuses by as many new random ones.";
const FULL_LINE = "Your suit carries all 3 bonuses. Refresh or reroll them.";
// The largest price a turn can have, in gold and in coins.
const GOLD_MOST = 1e15, COINS_MOST = 1e9;
// A third bonus beside the fixture's two: the suit then carries all three.
const THIRD = { id: 706, name: "MATTR_SR_CLASSIC_WHEEL_MS", label: "Movement speed", unit: "%", value: 2 };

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
turned

The fixture's board with a changed wheel.
================
*/
function turned( change ) {
	return { ...suited, suit: { ...suit, wheel: { ...wheel, ...change } } };
}

/*
================
carrying

The fixture's board whose suit carries the first count of three bonuses.
================
*/
function carrying( count ) {
	return turned( { now: [ ...wheel.now, THIRD ].slice( 0, count ) } );
}

/*
================
shown

A lane and a window that hold a body on the Suit tab, painted for a player
who carries the suit and the given gold: the wheel's three buttons by
their turn, what the window answers the pointer over each, and what a
press on each asks.
================
*/
function shown( body, gold = "100000000" ) {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( body ), 0 );
	hud.reconcile( lane.state(), 0 );
	hud.activate( "empire-tab:suit", lane.state() );
	const item = /** @type {any} */ ({ slot: 20, refObjId: 1, typeFlags: 0x2c, name: "Trader suit", magic: [] });
	const drawn = paint( hud, lane.state(), 900, 1600, { items: [ item ], gold } );
	const state = lane.state();
	return {
		lane,
		drawn,
		greyed: Object.fromEntries( TURNS.map( turn => [
			turn,
			defined( drawn.button( "empire-suit-wheel:" + turn ), turn ).disabled
		] ) ),
		tip: turn => defined( hud.tooltip( "empire-suit-wheel:" + turn, state ), turn ).map( row => row.value ),
		asked: turn => hud.activate( "empire-suit-wheel:" + turn, state ).command
	};
}

test("the lane reads what each of the wheel's three turns costs, inside its bounds", () => {
	const read = defined( defined( decode( suited ).suit ).wheel );
	assert.deepEqual( read.add, { cost: 5000000, coins: 1 } );
	assert.deepEqual( read.refresh, { cost: 2000000, coins: 0 } );
	assert.deepEqual( read.reroll, { cost: 8000000, coins: 2 } );
	// The bounds themselves are read: nothing, and the most of both.
	const edges = {
		add: { cost: 0, coins: 0 },
		refresh: { cost: GOLD_MOST, coins: COINS_MOST },
		reroll: { cost: 1, coins: COINS_MOST }
	};
	const edge = defined( defined( decode( turned( edges ) ).suit ).wheel );
	for ( const turn of TURNS ) assert.deepEqual( edge[turn], edges[turn], turn );
	// The one price of the old wheel is no longer read: beside the three it
	// changes nothing, whatever it holds, and the wheel has no such fields.
	const stale = defined( defined( decode( turned( { cost: -5, coins: "many" } ) ).suit ).wheel );
	assert.deepEqual( stale, wheel );
	assert.equal( "cost" in stale || "coins" in stale, false );
});

test("a wheel that does not price each of its three turns is a protocol error, the old shape among them", () => {
	const { add: _add, refresh: _refresh, reroll: _reroll, ...unpriced } = wheel;
	const bodies = {
		"the old shape, one price for a spin": {
			...suited,
			suit: { ...suit, wheel: { ...unpriced, cost: 5000000, coins: 1 } }
		},
		"a wheel without any price": { ...suited, suit: { ...suit, wheel: unpriced } }
	};
	for ( const turn of TURNS ) {
		const { [turn]: _left, ...rest } = wheel;
		const price = change => turned( { [turn]: { ...wheel[turn], ...change } } );
		Object.assign( bodies, {
			[turn + " left out"]: { ...suited, suit: { ...suit, wheel: rest } },
			[turn + " that is null"]: turned( { [turn]: null } ),
			[turn + " that is a number"]: turned( { [turn]: 5000000 } ),
			[turn + " that is a list"]: turned( { [turn]: [ 5000000, 1 ] } ),
			[turn + " without its gold"]: price( { cost: undefined } ),
			[turn + " without its coins"]: price( { coins: undefined } ),
			[turn + " whose gold is null"]: price( { cost: null } ),
			[turn + " whose coins are null"]: price( { coins: null } ),
			[turn + " past the gold bound"]: price( { cost: GOLD_MOST + 2 } ),
			[turn + " for negative gold"]: price( { cost: -1 } ),
			[turn + " whose gold is a text"]: price( { cost: "5000000" } ),
			[turn + " whose coins are past their bound"]: price( { coins: COINS_MOST + 1 } ),
			[turn + " for negative coins"]: price( { coins: -1 } ),
			[turn + " whose coins are not whole"]: price( { coins: 0.5 } ),
			[turn + " whose coins are a text"]: price( { coins: "1" } )
		} );
	}
	assert.equal( Object.keys( bodies ).length, 2 + 3 * 15 );
	for ( const [what, body] of Object.entries( bodies ) ) {
		assert.throws( () => decode( body ), /Invalid empire state/, what );
		// And the lane refuses the frame without opening a window.
		const lane = createEmpire();
		assert.throws( () => lane.receive( frame( body ), 0 ), /Invalid empire state/, what );
		assert.equal( lane.state(), null, what );
	}
});

test("the three requests are a byte each, 10, 11 and 12, and asked only for a turn the wheel offers", () => {
	assert.deepEqual( EMPIRE_WHEEL_TURNS, TURNS );
	assert.deepEqual( EMPIRE_WHEEL_OPERATIONS, { add: 10, refresh: 11, reroll: 12 } );
	const lane = createEmpire();
	const ask = turn => lane.request( { kind: "empire", operation: EMPIRE_WHEEL_OPERATIONS[turn] }, 0 );
	const bytes = () =>
		TURNS.map( turn => {
			const sent = ask( turn );
			return sent && [ sent.opcode, ...sent.payload ];
		} );
	// A shut window asks nothing.
	assert.deepEqual( bytes(), [ null, null, null ] );
	// Two of three bonuses: every turn, one byte each on 0x7FEE.
	lane.receive( frame( suited ), 0 );
	assert.deepEqual( bytes(), [ [ 0x7fee, 10 ], [ 0x7fee, 11 ], [ 0x7fee, 12 ] ] );
	lane.receive( frame( pathless( carrying( 1 ) ) ), 0 );
	assert.deepEqual( bytes(), [ [ 0x7fee, 10 ], [ 0x7fee, 11 ], [ 0x7fee, 12 ] ] );
	// A suit without a wheel bonus: only one more can be asked for.
	lane.receive( frame( pathless( carrying( 0 ) ) ), 0 );
	assert.deepEqual( bytes(), [ [ 0x7fee, 10 ], null, null ] );
	// A suit that carries all three: no more, but new values or new bonuses.
	lane.receive( frame( pathless( carrying( 3 ) ) ), 0 );
	assert.deepEqual( bytes(), [ null, [ 0x7fee, 11 ], [ 0x7fee, 12 ] ] );
	// No suit in the inventory, a server without a wheel, one without suit levels: nothing.
	for (
		const body of [
			{ ...suited, suit: { ...suit, item: "" } },
			{ ...suited, suit: { ...suit, wheel: null } },
			trading
		]
	) {
		lane.receive( frame( pathless( body ) ), 0 );
		assert.deepEqual( bytes(), [ null, null, null ] );
	}
	// What the wheel offers is one rule for the lane and the window.
	const open = ( count, slots = 3 ) =>
		TURNS.map( turn => empireWheelTurnOpen( { slots, now: Array.from( { length: count } ) }, turn ) );
	assert.deepEqual( open( 0 ), [ true, false, false ] );
	assert.deepEqual( open( 1 ), [ true, true, true ] );
	assert.deepEqual( open( 2 ), [ true, true, true ] );
	assert.deepEqual( open( 3 ), [ false, true, true ] );
	assert.deepEqual( open( 4 ), [ false, true, true ], "more than its room, as a suit of an older wheel may carry" );
	assert.deepEqual( open( 1, 1 ), [ false, true, true ] );
});

test("the headline counts the bonuses the suit carries against its room, over the bonuses or the line that says none", () => {
	assert.equal( empireWheelHeadline( { slots: 3, now: [ wheel.now[0] ] } ), "Bonuses  1 / 3" );
	assert.equal( empireWheelHeadline( { slots: 6, now: [] } ), "Bonuses  0 / 6" );
	const place = ( drawn, value ) => defined( drawn.places.find( row => row[0] === value ), value )[2];
	for ( const count of [ 0, 1, 2, 3 ] ) {
		const { drawn } = shown( carrying( count ) );
		const headline = place( drawn, "Bonuses  " + count + " / 3" );
		assert.ok( headline[1] > place( drawn, "Wheel" )[1], count + ": under the block's title" );
		const first = count ? "Str +3" : EMPIRE_NO_BONUSES_LINE;
		assert.ok( place( drawn, first )[1] >= headline[1] + headline[3], count + ": over " + first );
		assert.equal( drawn.texts.includes( EMPIRE_NO_BONUSES_LINE ), count === 0, String( count ) );
		// The third bonus is also one the wheel can bring: once in that list, twice when carried.
		assert.equal(
			drawn.texts.filter( value => value === "Movement speed +2%" ).length,
			count === 3 ? 2 : 1,
			String( count )
		);
		// The sentence of the old spin is gone; the levels' one stands under the bonuses.
		assert.ok( place( drawn, EMPIRE_WHEEL_KEEP_LINE )[1] > place( drawn, first )[1], String( count ) );
		assert.deepEqual( drawn.texts.filter( value => value.toLowerCase().includes( "spin" ) ), [], String( count ) );
	}
	assert.equal( EMPIRE_WHEEL_KEEP_LINE, "Your levels always stay." );
	assert.equal( EMPIRE_NO_BONUSES_LINE, "No wheel bonuses yet." );
});

test("Add, Refresh and Reroll stand in that order, each with its price", () => {
	const { drawn } = shown( suited );
	const buttons = TURNS.map( turn => defined( drawn.button( "empire-suit-wheel:" + turn ), turn ) );
	assert.deepEqual( buttons.map( button => button.value ), [ "Add", "Refresh", "Reroll" ] );
	assert.equal( new Set( buttons.map( button => button.rect[1] ) ).size, 1, "one row" );
	assert.ok( buttons[0].rect[0] < buttons[1].rect[0] && buttons[1].rect[0] < buttons[2].rect[0] );
	// A price is gold alone, or gold and coins, and stands with its button:
	// right of it and left of the next one.
	const prices = [ "5,000,000 gold + 1 coin", "2,000,000 gold", "8,000,000 gold + 2 coins" ];
	prices.forEach( ( price, index ) => {
		const rect = defined( drawn.places.find( row => row[0] === price ), price )[2], button = buttons[index];
		assert.ok( rect[0] >= button.rect[0] + button.rect[2], price + ": right of " + button.value );
		assert.ok( index === 2 || rect[0] + rect[2] <= buttons[index + 1].rect[0], price + ": left of the next" );
		assert.ok( rect[1] >= button.rect[1] && rect[1] + rect[3] <= button.rect[1] + 24, price + ": in its row" );
	} );
	// Where the Empire has no coins nothing is said of them.
	const coinless = shown( { ...suited, coins: null } ).drawn.texts;
	for ( const price of [ "5,000,000 gold", "2,000,000 gold", "8,000,000 gold" ] ) {
		assert.ok( coinless.includes( price ), price );
	}
	assert.deepEqual( coinless.filter( value => value.includes( "coin" ) ), [] );
});

test("each button is greyed when its turn cannot be taken, says why, and sends nothing then", () => {
	const add = { kind: "empire", operation: 10 }, refresh = { kind: "empire", operation: 11 };
	const reroll = { kind: "empire", operation: 12 };
	const normal = {
		add: [ "Add", ADD_LINE, " ", "Price 5,000,000 gold + 1 coin" ],
		refresh: [ "Refresh", REFRESH_LINE, " ", "Price 2,000,000 gold" ],
		reroll: [ "Reroll", REROLL_LINE, " ", "Price 8,000,000 gold + 2 coins" ]
	};
	const empty = { refresh: [ "Refresh", "Add a bonus first." ], reroll: [ "Reroll", "Add a bonus first." ] };
	assert.equal( EMPIRE_WHEEL_EMPTY_LINE, "Add a bonus first." );
	const states = {
		"no bonus yet": {
			view: shown( carrying( 0 ) ),
			greyed: { add: false, refresh: true, reroll: true },
			tips: { add: normal.add, ...empty },
			asked: { add, refresh: null, reroll: null }
		},
		"one bonus": {
			view: shown( carrying( 1 ) ),
			greyed: { add: false, refresh: false, reroll: false },
			tips: normal,
			asked: { add, refresh, reroll }
		},
		"two of three": {
			view: shown( suited ),
			greyed: { add: false, refresh: false, reroll: false },
			tips: normal,
			asked: { add, refresh, reroll }
		},
		"all three": {
			view: shown( carrying( 3 ) ),
			greyed: { add: true, refresh: false, reroll: false },
			tips: { ...normal, add: [ "Add", FULL_LINE ] },
			asked: { add: null, refresh, reroll }
		},
		"short of gold": {
			view: shown( suited, "3000000" ),
			greyed: { add: true, refresh: false, reroll: true },
			tips: {
				add: [ "Add", ADD_LINE, "Needs 5,000,000 gold. You carry 3,000,000.", ...normal.add.slice( 2 ) ],
				refresh: normal.refresh,
				reroll: [
					"Reroll",
					REROLL_LINE,
					"Needs 8,000,000 gold. You carry 3,000,000.",
					...normal.reroll.slice( 2 )
				]
			},
			asked: { add: null, refresh, reroll: null }
		},
		"short of coins": {
			view: shown( { ...suited, coins: { ...trading.coins, balance: 1 } } ),
			greyed: { add: false, refresh: false, reroll: true },
			tips: {
				...normal,
				reroll: [ "Reroll", REROLL_LINE, "Needs 2 Empire coins. You hold 1.", ...normal.reroll.slice( 2 ) ]
			},
			asked: { add, refresh, reroll: null }
		},
		"short of both, on a full suit": {
			view: shown( { ...carrying( 3 ), coins: { ...trading.coins, balance: 0 } }, "0" ),
			greyed: { add: true, refresh: true, reroll: true },
			tips: {
				add: [ "Add", FULL_LINE ],
				refresh: [
					"Refresh",
					REFRESH_LINE,
					"Needs 2,000,000 gold. You carry 0.",
					...normal.refresh.slice( 2 )
				],
				reroll: [
					"Reroll",
					REROLL_LINE,
					"Needs 2 Empire coins. You hold 0.",
					"Needs 8,000,000 gold. You carry 0.",
					...normal.reroll.slice( 2 )
				]
			},
			asked: { add: null, refresh: null, reroll: null }
		}
	};
	for ( const [what, state] of Object.entries( states ) ) {
		assert.deepEqual( state.view.greyed, state.greyed, what );
		for ( const turn of TURNS ) {
			assert.deepEqual( state.view.tip( turn ), state.tips[turn], what + ": " + turn );
			assert.deepEqual( state.view.asked( turn ), state.asked[turn], what + ": " + turn );
			// A greyed button sends nothing, and what an open one asks the lane sends.
			assert.equal( state.view.asked( turn ) === null, state.greyed[turn], what + ": " + turn );
			const command = state.view.asked( turn );
			if ( command ) {
				assert.deepEqual(
					defined( state.view.lane.request( command, 0 ) ).payload,
					Uint8Array.of( command.operation )
				);
			}
		}
	}
	// Without a suit in the inventory all three are greyed, whatever the
	// wheel says the suit carries, and the tooltip says where to put one.
	for ( const count of [ 0, 2, 3 ] ) {
		const body = carrying( count );
		const bare = shown( { ...body, suit: { ...body.suit, item: "", slot: 0 } } );
		assert.deepEqual( bare.greyed, { add: true, refresh: true, reroll: true }, String( count ) );
		assert.ok( bare.drawn.texts.includes( EMPIRE_NO_SUIT_LINE ) );
		for ( const turn of TURNS ) {
			assert.equal( bare.asked( turn ), null, turn );
			assert.deepEqual( bare.tip( turn ), [
				normal[turn][0],
				normal[turn][1],
				EMPIRE_NO_SUIT_LINE,
				...normal[turn].slice( 2 )
			], turn );
		}
	}
	// What a player is short of is a warning; the head is the tooltip's title.
	const short = defined( empireWheelOffer( { ...suit, wheel }, "add", { ...trading.coins, balance: 0 }, 1 ) );
	assert.deepEqual( short.tooltip.map( row => [ !!row.heading, !!row.strong ] ), [
		[ true, false ],
		[ false, false ],
		[ false, true ],
		[ false, true ],
		[ false, false ],
		[ false, false ]
	] );
	assert.deepEqual( [ short.caption, short.price, short.disabled ], [ "Add", "5,000,000 gold + 1 coin", true ] );
	// Gold the window does not know greys nothing, and a server without a wheel offers no turn.
	assert.equal( defined( empireWheelOffer( { ...suit, wheel }, "reroll", trading.coins, null ) ).disabled, false );
	assert.equal( empireWheelOffer( { ...suit, wheel: null }, "add", trading.coins, null ), null );
	// The sentences name the room the suit has.
	assert.equal( empireWheelTurnLine( "add", 3 ), ADD_LINE );
	assert.equal( empireWheelTurnLine( "refresh", 3 ), REFRESH_LINE );
	assert.equal( empireWheelTurnLine( "reroll", 3 ), REROLL_LINE );
	assert.equal( empireWheelClosedLine( "add", 3 ), FULL_LINE );
	assert.equal( empireWheelClosedLine( "add", 6 ), "Your suit carries all 6 bonuses. Refresh or reroll them." );
	assert.equal( empireWheelClosedLine( "add", 1 ), "Your suit carries its 1 bonus. Refresh or reroll it." );
	assert.equal( empireWheelClosedLine( "reroll", 3 ), "Add a bonus first." );
});

test("with the longest prices and twelve possible bonuses nothing of the Wheel block lies on another thing", () => {
	const dearest = { cost: GOLD_MOST, coins: COINS_MOST };
	const longest = "1,000,000,000,000,000 gold + 1,000,000,000 coins";
	const twelve = Array.from( { length: 12 }, ( _, index ) => ({
		id: 100 + index,
		name: "MATTR_OPT_" + index,
		label: ("Resistance to frostbite and to more " + index).padEnd( 40, "x" ),
		unit: "%",
		min: 1,
		max: 1000000,
		chance: 83
	}) );
	const bodies = {
		"dear turns, long bonuses": turned( { add: dearest, refresh: dearest, reroll: dearest, pool: twelve } ),
		"one dear turn": turned( { reroll: dearest, pool: twelve } ),
		"dear turns, no coins": {
			...turned( { add: dearest, refresh: dearest, reroll: dearest, pool: twelve } ),
			coins: null
		},
		"dear turns, a full suit of six": turned( {
			slots: 6,
			add: dearest,
			refresh: dearest,
			reroll: dearest,
			now: twelve.slice( 0, 6 ).map( ( { min: _min, max: _max, chance: _chance, ...bonus } ) => ({
				...bonus,
				value: 4000000000
			}) ),
			pool: twelve
		} )
	};
	for ( const [name, body] of Object.entries( bodies ) ) {
		const state = decode( body ), tab = defined( state.suit );
		for ( const pen of PENS ) {
			for ( const gold of [ null, 0, GOLD_MOST ] ) {
				const what = name + " at line " + pen.line + " with gold " + gold;
				const words = { ...empireSuitShown( tab, null ), name: "Trader suit", gold };
				const block = empireSuitTab( pen, tab, words, state.coins, [ 18, 80, BODY_WIDTH ] );
				disjoint( block.items, what );
				within( block.items, [ 18, 80, BODY_WIDTH, block.height ], what );
				// The three buttons stand in one row, each as wide as its caption needs.
				const buttons = block.items.filter( item => item.kind === "button" && item.id.includes( "wheel:" ) );
				assert.deepEqual( buttons.map( item => item.value ), [ "Add", "Refresh", "Reroll" ], what );
				assert.equal( new Set( buttons.map( item => item.rect[1] ) ).size, 1, what );
				for ( const item of buttons ) assert.ok( item.rect[2] >= pen.measure( item.value ) + 8, what );
				// Every price is written out whole, on one line or wrapped at a
				// space, in a box no narrower than its words.
				const texts = block.items.filter( item => item.kind === "text" );
				const joined = texts.map( item => item.value ).join( " " );
				for ( const turn of TURNS ) {
					const price = defined( empireWheelOffer( tab, turn, state.coins, gold ) ).price;
					assert.ok( joined.includes( price ), what + ": " + price );
				}
				for ( const item of texts ) {
					assert.ok( item.rect[2] >= pen.measure( item.value ), what + ": " + item.value );
				}
			}
		}
		// The painted window fits both screens, and nothing in it lies on another thing.
		for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
			const what = name + " at " + screenWidth + "x" + screenHeight;
			const lane = createEmpire(), hud = createEmpireHud();
			lane.receive( frame( body ), 0 );
			hud.reconcile( lane.state(), 0 );
			hud.activate( "empire-tab:suit", lane.state() );
			const item =
				/** @type {any} */ ({ slot: 20, refObjId: 1, typeFlags: 0x2c, name: "Trader suit", magic: [] });
			const drawn = paint( hud, lane.state(), screenHeight, screenWidth, { items: [ item ], gold: "1000000" } );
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
				...drawn.items.map( entry => ({ kind: "item", value: entry.id, rect: entry.rect }) )
			];
			disjoint( solid, what );
			within( solid, [ x, y, width, height ], what );
			assert.equal(
				drawn.buttons.filter( button => button.id.startsWith( "empire-suit-wheel:" ) ).length,
				3,
				what
			);
			if ( state.coins && name !== "one dear turn" ) {
				assert.ok( drawn.texts.join( " " ).includes( longest ), what + ": the longest price, whole" );
			}
		}
	}
});
