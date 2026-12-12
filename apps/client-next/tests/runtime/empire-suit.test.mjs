/*
===========================================================================

empire-suit.test.mjs - the Empire window's Suit tab: suit levels and the wheel

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE_SUIT). At an Empire
board a player raises levels on the job suit in his inventory and turns
the wheel for random bonuses on it. These tests hold the client's side of
it to what the server sends (the wheel's three turns, their prices,
buttons and tooltips: empire-wheel-turns.test.mjs):

	the wire      the window's suit field inside its bounds, a server
	              without it as before, and the level request's bytes
	the item      the frame that tells of the changed suit (0x3FF1)
	              replaces the inventory's item at its slot
	the wheel     its bonuses in the server's own words for them, a label
	              and a unit, never by the option's codename (the item
	              tooltip's own lines: suit-level-tooltip.test.mjs)
	the tab       what it says, which buttons are greyed and what they ask,
	              the tooltip of a row, and that nothing in it lies on
	              another thing, whatever the names, the font and the
	              screen

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";
import { frame, opening, pathless, suit, suited, suitStats, trading, wheel } from "../helpers/empire-fixtures.mjs";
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
const { EMPIRE_SUIT_LEVEL, OP_EMPIRE_ITEM } = await load( "contracts/empire.ts" );
const { createEmpire, decodeEmpireState, OP_EMPIRE_REQUEST } = await load(
	"runtime/simulation/worker/session/world/gameplay/empire/empire.ts"
);
const { createInventory } = await load(
	"runtime/simulation/worker/session/world/gameplay/inventory/inventory.ts"
);
const { tooltipItems } = await load( "foundation/ui/tooltip-target.ts" );
const {
	EMPIRE_NO_BONUSES_LINE,
	EMPIRE_NO_SUIT_LINE,
	EMPIRE_SUIT_FAIL_LINE,
	empireSuitBonusLine,
	empireSuitGoldLine,
	empireSuitGoodsLine,
	empireSuitRow,
	empireSuitShown,
	empireSuitTab,
	empireSuitTooltip
} = await load( "foundation/ui/empire-suit-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );
const { empireTabs } = await load( "runtime/ui/hud/empire-window.ts" );

const LONG = "Wordwithoutanyspaceatallthatgoesonandonandonandonandonandonandonx";
// The job suit's item reference in these tests, and an equipment type.
const SUIT_REF = 1, EQUIPMENT_TYPE = 0x2c;
// The rows of the options the fixture's suit carries, as the server sends
// them with the item references.
const STR_REFERENCE = { paramId: 5, optionName: "MATTR_STR", paramName: "+", degree: 1 };
const HP_REFERENCE = { paramId: 11, optionName: "MATTR_HP", paramName: "+", degree: 1 };
const PD_REFERENCE = {
	paramId: 701,
	optionName: "MATTR_SR_CLASSIC_SUIT_PD",
	paramName: "+",
	degree: 1,
	rangeWords: [ 50, 0, 0 ]
};
// A label as long as the wire allows one.
const LABEL_MOST = 40;

/*
================
encoded

An option as the item body carries it: the magnitude over the param id.
================
*/
function encoded( id, magnitude ) {
	return String( BigInt( magnitude ) << 32n | BigInt( id ) );
}

/*
================
suitBody

A job suit's item body with the given options: the reference, no plus, no
variance, a durability, and the options.
================
*/
function suitBody( options = [] ) {
	const body = Buffer.alloc( 18 + 8 * options.length );
	body.writeUInt32LE( SUIT_REF );
	body.writeUInt32LE( 10, 13 );
	body[17] = options.length;
	options.forEach( ( option, index ) => body.writeBigUInt64LE( BigInt( option ), 18 + 8 * index ) );
	return [ ...body ];
}

/*
================
carriedSuit

The suit as the inventory presents it in slot 20: its name, and the rows
of the options it carries.
================
*/
function carriedSuit( options = [ encoded( 5, 3 ), encoded( 11, 120 ) ] ) {
	return /** @type {any} */ ({
		slot: 20,
		refObjId: SUIT_REF,
		typeFlags: EQUIPMENT_TYPE,
		name: "Trader suit",
		magic: options,
		magicReferences: [ STR_REFERENCE, HP_REFERENCE, PD_REFERENCE ]
	});
}

/*
================
bagOf

What the Suit tab reads of the player's own: his inventory with the suit
and the gold he carries.
================
*/
function bagOf( gold = "100000000", items = [ carriedSuit() ] ) {
	return { items, gold };
}

/*
================
longLabel

A wheel bonus's label of the longest kind, told apart by a number.
================
*/
function longLabel( index ) {
	return ("Resistance to frostbite and to more " + index).padEnd( LABEL_MOST, "x" );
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
opened

A lane and a window that hold the given body, on the given tab.
================
*/
function opened( body = /** @type {any} */ (suited), tab = "suit" ) {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( body ), 0 );
	hud.reconcile( lane.state(), 0 );
	hud.activate( "empire-tab:" + tab, lane.state() );
	return { lane, hud };
}

/*
================
fullest

The fullest Suit tab the wire allows a live board: five stats with the
largest prices in gold and coins, each with a risk and trade goods, and
six bonuses of a wheel whose three turns cost the most a turn can.
================
*/
function fullest( names = suitStats.map( stat => stat.name ) ) {
	return {
		...suited,
		message: "The attempt failed. Parry ratio stays at level 99999.",
		tone: "bad",
		coins: { ...trading.coins, balance: 1e9, today: 1e9, perDay: 1e9 },
		suit: {
			...suit,
			stats: suitStats.map( ( stat, index ) => ({
				...stat,
				name: names[index],
				level: 99999,
				max: 100000,
				amount: 999950,
				nextCost: 1e15,
				nextCoins: 1e9,
				failPercent: 100,
				goods: "Constantinople",
				units: 1000000
			}) ),
			wheel: {
				slots: 6,
				add: { cost: 1e15, coins: 1e9 },
				refresh: { cost: 1e15, coins: 1e9 },
				reroll: { cost: 1e15, coins: 1e9 },
				now: Array.from( { length: 6 }, ( _, index ) => ({
					id: index + 1,
					name: "MATTR_RESIST_FROSTBITE_" + index,
					label: longLabel( index ),
					unit: "%",
					value: 4000000000 + index
				}) ),
				// Twelve bonuses the wheel can bring, each as long as a label
				// and a range get.
				pool: Array.from( { length: 12 }, ( _, index ) => ({
					id: index + 1,
					name: "MATTR_RESIST_FROSTBITE_" + index,
					label: longLabel( index ),
					unit: "%",
					min: 1,
					max: 1000000,
					chance: 999 - index
				}) )
			}
		}
	};
}

test("the lane reads the suit levels and the wheel, and a server without them as before", () => {
	const state = decode( suited );
	assert.deepEqual( state.suit, suit );
	// A server without suit levels says nothing of them, or null.
	assert.equal( decode( trading ).suit, null );
	assert.equal( decode( { ...trading, suit: null } ).suit, null );
	// No suit in the inventory, no wheel, and lists that are null for empty.
	assert.deepEqual( decode( { ...suited, suit: { item: "", slot: 0, stats: null, wheel: null } } ).suit, {
		item: "",
		slot: 0,
		goldLine: 0,
		stats: [],
		wheel: null
	} );
	assert.deepEqual(
		defined( decode( { ...suited, suit: { ...suit, wheel: { ...wheel, now: null } } } ).suit ).wheel,
		{
			...wheel,
			now: []
		}
	);
	// What the next level costs and uses may be left out at the last level.
	const last = { key: "PHY_REINFORCE", name: "Phy. reinforce", level: 100, max: 100, amount: 5, unit: "%" };
	assert.deepEqual( defined( decode( { ...suited, suit: { ...suit, stats: [ last ] } } ).suit ).stats[0], {
		...last,
		nextCost: 0,
		nextCoins: 0,
		failPercent: 0,
		goods: "",
		units: 0
	} );
	// The bounds themselves are read.
	const edge = {
		...suitStats[1],
		level: 100000,
		max: 100000,
		amount: 1000000,
		nextCost: 1e15,
		nextCoins: 1e9,
		failPercent: 100
	};
	const widest = {
		slots: 6,
		add: { cost: 1e15, coins: 1e9 },
		refresh: { cost: 0, coins: 0 },
		reroll: { cost: 1e15, coins: 0 },
		now: Array.from( { length: 12 }, ( _, index ) => ({
			id: index + 1,
			name: "MATTR_" + index,
			label: index ? "x".repeat( LABEL_MOST ) : "x",
			unit: index % 2 ? "%" : "",
			value: index
		}) ),
		pool: []
	};
	const read = defined( decode( { ...suited, suit: { ...suit, slot: 255, stats: [ edge ], wheel: widest } } ).suit );
	assert.deepEqual( read.stats, [ edge ] );
	assert.deepEqual( read.wheel, widest );
	assert.equal( read.slot, 255 );
});

test("a malformed suit is a protocol error", () => {
	const stat = change => ({ ...suited, suit: { ...suit, stats: [ { ...suitStats[1], ...change } ] } });
	const spin = change => ({ ...suited, suit: { ...suit, wheel: { ...wheel, ...change } } });
	const bonus = change => spin( { now: [ { ...wheel.now[0], ...change } ] } );
	const bodies = {
		"a suit that is a list": { ...suited, suit: [] },
		"a suit that is a number": { ...suited, suit: 1 },
		"an item that is no text": { ...suited, suit: { ...suit, item: 7 } },
		"a slot past a byte": { ...suited, suit: { ...suit, slot: 256 } },
		"a negative slot": { ...suited, suit: { ...suit, slot: -1 } },
		"stats that are no list": { ...suited, suit: { ...suit, stats: {} } },
		"too many stats": {
			...suited,
			suit: {
				...suit,
				stats: Array.from( { length: 9 }, ( _, index ) => ({ ...suitStats[0], key: "K" + index }) )
			}
		},
		"a stat listed twice": { ...suited, suit: { ...suit, stats: [ suitStats[0], suitStats[0] ] } },
		"a level past its bound": stat( { level: 100001 } ),
		"a negative level": stat( { level: -1 } ),
		"a level that is not whole": stat( { level: 1.5 } ),
		"a last level past its bound": stat( { max: 100001 } ),
		"an amount past its bound": stat( { amount: 1000001 } ),
		"an amount that is no number": stat( { amount: "50" } ),
		"a unit the client does not know": stat( { unit: "pt" } ),
		"a unit that is no text": stat( { unit: 0 } ),
		"a unit that is null": stat( { unit: null } ),
		"a stat without a unit": { ...suited, suit: { ...suit, stats: [ { ...suitStats[1], unit: undefined } ] } },
		"a price past the gold bound": stat( { nextCost: 1e15 + 2 } ),
		"a negative price": stat( { nextCost: -1 } ),
		"coins past their bound": stat( { nextCoins: 1e9 + 1 } ),
		"a percentage past 100": stat( { failPercent: 101 } ),
		"a negative percentage": stat( { failPercent: -1 } ),
		"goods that are no text": stat( { goods: 3 } ),
		"units past their bound": stat( { units: 1000001 } ),
		"a name too long": stat( { name: "x".repeat( 65 ) } ),
		"a key that is no text": stat( { key: null } ),
		"a wheel that is a list": { ...suited, suit: { ...suit, wheel: [] } },
		"a wheel without a slot": spin( { slots: 0 } ),
		"a wheel of seven slots": spin( { slots: 7 } ),
		"too many bonuses": spin( {
			now: Array.from( { length: 13 }, ( _, index ) => ({ ...wheel.now[0], id: index + 1 }) )
		} ),
		"a bonus listed twice": spin( { now: [ wheel.now[0], wheel.now[0] ] } ),
		"a bonus without an id": bonus( { id: 0 } ),
		"a bonus whose id is past a word": bonus( { id: 65536 } ),
		"a bonus whose name is no text": bonus( { name: 5 } ),
		"a bonus without a label": bonus( { label: undefined } ),
		"a bonus whose label is empty": bonus( { label: "" } ),
		"a bonus whose label is no text": bonus( { label: 5 } ),
		"a bonus whose label is null": bonus( { label: null } ),
		"a bonus whose label is too long": bonus( { label: "x".repeat( LABEL_MOST + 1 ) } ),
		"a bonus without a unit": bonus( { unit: undefined } ),
		"a bonus whose unit is null": bonus( { unit: null } ),
		"a bonus whose unit the client does not know": bonus( { unit: "pt" } ),
		"a bonus whose unit is no text": bonus( { unit: 0 } ),
		"a negative bonus": bonus( { value: -1 } ),
		"a bonus that is not whole": bonus( { value: 0.5 } )
	};
	for ( const [what, body] of Object.entries( bodies ) ) {
		assert.throws( () => decode( body ), /Invalid empire state/, what );
		// And the lane refuses the frame without opening a window.
		const lane = createEmpire();
		assert.throws( () => lane.receive( frame( body ), 0 ), /Invalid empire state/, what );
		assert.equal( lane.state(), null, what );
	}
});

test("the level request is a byte and the stat, and asked only for what the window offers", () => {
	const { lane } = opened();
	const level = stat => lane.request( { kind: "empire", operation: EMPIRE_SUIT_LEVEL, stat }, 0 );
	assert.equal( EMPIRE_SUIT_LEVEL, 9 );
	assert.deepEqual( level( 1 ), { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( 9, 1 ) } );
	assert.deepEqual( level( 0 ), { opcode: 0x7fee, payload: Uint8Array.of( 9, 0 ) } );
	// Phy. reinforce is at its last level, and the window lists five stats.
	assert.equal( level( 3 ), null );
	assert.equal( level( 5 ), null );
	assert.equal( level( -1 ), null );
	assert.equal( level( 0.5 ), null );
	// Without a suit in the inventory nothing is asked.
	lane.receive( frame( pathless( { ...suited, suit: { ...suit, item: "" } } ) ), 0 );
	assert.equal( level( 0 ), null );
	// A server without a wheel still levels, one without suit levels does not.
	lane.receive( frame( pathless( { ...suited, suit: { ...suit, wheel: null } } ) ), 0 );
	assert.deepEqual( defined( level( 0 ) ).payload, Uint8Array.of( 9, 0 ) );
	lane.receive( frame( pathless( trading ) ), 0 );
	assert.equal( level( 0 ), null );
	// And a shut window asks nothing.
	const shut = createEmpire();
	assert.equal( shut.request( { kind: "empire", operation: EMPIRE_SUIT_LEVEL, stat: 0 }, 0 ), null );
});

test("the frame of a changed item replaces the inventory's item at its slot (0x3FF1)", () => {
	const owner = createInventory( () => {}, () => {} );
	owner.bootstrap( {
		refItemSnapshot: [ { refObjId: SUIT_REF, typeFlags: EQUIPMENT_TYPE } ],
		equipItems: [ { slot: 20, refObjId: SUIT_REF, body: suitBody() }, {
			slot: 21,
			refObjId: SUIT_REF,
			body: suitBody()
		} ]
	} );
	const at = slot => defined( owner.state().inventory.find( row => row.slot === slot ) );
	assert.equal( OP_EMPIRE_ITEM, 0x3ff1 );
	assert.deepEqual( at( 20 ).magic, [] );
	// A level and two bonuses of the wheel: the body's options are the item's.
	const options = [ encoded( 701, 13 ), encoded( 5, 3 ), encoded( 11, 120 ) ];
	const payload = Uint8Array.of( 20, ...suitBody( options ) ), before = owner.state();
	// A frame cut short anywhere is refused and changes nothing.
	for ( let length = 0; length < payload.length; length++ ) {
		assert.throws( () => owner.receive( OP_EMPIRE_ITEM, payload.subarray( 0, length ) ), "cut at " + length );
		assert.deepEqual( owner.state(), before );
	}
	assert.equal( owner.receive( OP_EMPIRE_ITEM, payload ), true );
	assert.deepEqual( at( 20 ).magic, options );
	assert.equal( at( 20 ).slot, 20 );
	assert.equal( at( 20 ).refObjId, SUIT_REF );
	// The other items are as they were.
	assert.deepEqual( at( 21 ), before.inventory.find( row => row.slot === 21 ) );
	// A later frame replaces the item again: the wheel took the bonuses off.
	owner.receive( OP_EMPIRE_ITEM, Uint8Array.of( 20, ...suitBody( [ encoded( 701, 13 ) ] ) ) );
	assert.deepEqual( at( 20 ).magic, [ encoded( 701, 13 ) ] );
	// The board works on what lies in the inventory, never on a worn slot;
	// a body with bytes after it, an empty body and an unknown item are malformed.
	assert.throws(
		() => owner.receive( OP_EMPIRE_ITEM, Uint8Array.of( 12, ...suitBody() ) ),
		/Invalid empire item slot/
	);
	assert.throws( () => owner.receive( OP_EMPIRE_ITEM, Uint8Array.of( 20, ...suitBody(), 0 ) ) );
	assert.throws( () => owner.receive( OP_EMPIRE_ITEM, Uint8Array.of( 20, 0, 0, 0, 0 ) ), /Invalid empire item body/ );
	assert.throws( () => owner.receive( OP_EMPIRE_ITEM, Uint8Array.of( 20, 9, 0, 0, 0, ...suitBody().slice( 4 ) ) ) );
	assert.deepEqual( at( 20 ).magic, [ encoded( 701, 13 ) ] );
});

test("the wheel's bonuses are written in the server's words for them, never by codename", () => {
	const item = carriedSuit();
	assert.equal( empireSuitBonusLine( wheel.now[0] ), "Str +3" );
	assert.equal( empireSuitBonusLine( wheel.now[1] ), "HP +120" );
	// A bonus counted in percent has its sign after the value, and a large one its separators.
	assert.equal( empireSuitBonusLine( { label: "Movement speed", unit: "%", value: 3 } ), "Movement speed +3%" );
	assert.equal( empireSuitBonusLine( { label: "HP", unit: "", value: 1234567 } ), "HP +1,234,567" );
	const state = defined( decode( suited ).suit );
	const words = {
		bonuses: [ "Str +3", "HP +120" ],
		pool: [ "Str +1 - 3", "HP +50 - 150", "Movement speed +2%" ]
	};
	assert.deepEqual( empireSuitShown( state, bagOf( "2500000" ) ), { name: "Trader suit", ...words, gold: 2500000 } );
	// Without the inventory nothing of the player's own is known; the bonuses are worded all the same.
	assert.deepEqual( empireSuitShown( state, null ), { name: "", ...words, gold: null } );
	// An item whose option rows the client was never sent changes no word.
	assert.deepEqual(
		empireSuitShown( state, bagOf( "1", [ { ...item, magicReferences: undefined } ] ) ),
		{ name: "Trader suit", ...words, gold: 1 }
	);
	// The item at another slot is not the suit.
	assert.equal( empireSuitShown( state, bagOf( "1", [ { ...carriedSuit(), slot: 21 } ] ) ).name, "" );
	// The game's item tooltip answers the suit in the tab's head by its slot.
	/** @type {any} */ const game = { inventory: [ item, { ...item, slot: 21, name: "Other" } ] };
	assert.deepEqual( tooltipItems( "empire-suit-item:20", game, 0 ), [ item ] );
	assert.deepEqual( tooltipItems( "empire-suit-item:22", game, 0 ), [] );
});

test("a stat's row says its level, its whole bonus, the next level's price and its risk", () => {
	const purse = trading.coins;
	assert.deepEqual( empireSuitRow( suitStats[0], purse, null ), {
		name: "Phy. defence power",
		level: "Lv 12 / 100",
		bonus: "+6.0",
		price: "1,200,000 gold",
		risk: "",
		open: true,
		payable: true
	} );
	assert.deepEqual( empireSuitRow( suitStats[1], purse, 4000000 ), {
		name: "Mag. defence power",
		level: "Lv 30 / 100",
		bonus: "+15.0",
		price: "4,000,000 gold + 2 coins",
		risk: "fails 20%",
		open: true,
		payable: true
	} );
	// Short of gold or of coins, the level is not payable; unknown gold greys nothing.
	assert.equal( empireSuitRow( suitStats[1], purse, 3999999 ).payable, false );
	assert.equal( empireSuitRow( suitStats[1], { ...purse, balance: 1 }, null ).payable, false );
	assert.equal( empireSuitRow( suitStats[1], { ...purse, balance: 2 }, null ).payable, true );
	// Where the Empire has no coins nothing is said of them.
	assert.equal( empireSuitRow( suitStats[1], null, null ).price, "4,000,000 gold" );
	assert.equal( empireSuitRow( suitStats[1], null, null ).payable, true );
	// The last level has no price, no risk and no button.
	assert.deepEqual( empireSuitRow( suitStats[3], purse, 0 ), {
		name: "Phy. reinforce",
		level: "Lv 100 / 100",
		bonus: "+5.00 %",
		price: "",
		risk: "",
		open: false,
		payable: true
	} );
	assert.equal(
		empireSuitRow( { ...suitStats[0], level: 1234, max: 100000 }, purse, null ).level,
		"Lv 1,234 / 100,000"
	);
	assert.equal(
		empireSuitGoodsLine( suitStats[1] ),
		"Uses 10 trade goods from Hotan, bought at the town's market price; included in the price."
	);
	assert.equal(
		empireSuitGoodsLine( { goods: "Jangan", units: 1 } ).startsWith( "Uses 1 trade good from Jangan," ),
		true
	);
});

test("the tooltip of a stat says what a level gives, the goods it uses, what a failure costs and the price", () => {
	const purse = trading.coins;
	const values = rows => rows.map( row => row.value );
	assert.deepEqual( values( empireSuitTooltip( suitStats[0], purse ) ), [
		"Phy. defence power, level 13 of 100",
		"One level gives +0.5 Phy. defence power.",
		" ",
		"Price 1,200,000 gold"
	] );
	assert.deepEqual( values( empireSuitTooltip( suitStats[1], purse, 4000000 ) ), [
		"Mag. defence power, level 31 of 100",
		"One level gives +0.5 Mag. defence power.",
		"Uses 10 trade goods from Hotan, bought at the town's market price; included in the price.",
		EMPIRE_SUIT_FAIL_LINE,
		" ",
		"Price 4,000,000 gold + 2 coins"
	] );
	assert.equal( EMPIRE_SUIT_FAIL_LINE, "A failed attempt costs its price. The level stays where it was." );
	assert.deepEqual( values( empireSuitTooltip( suitStats[2], purse ) ), [
		"Parry ratio, level 1 of 50",
		"One level gives +0.3 Parry ratio.",
		" ",
		"Price 800,000 gold"
	] );
	// What the player is short of is a warning, as the failure is.
	const short = empireSuitTooltip( suitStats[1], { ...purse, balance: 1 }, 1200000 );
	assert.deepEqual( values( short ).slice( 3, 6 ), [
		EMPIRE_SUIT_FAIL_LINE,
		"Needs 2 Empire coins. You hold 1.",
		"Needs 4,000,000 gold. You carry 1,200,000."
	] );
	for ( const row of short.slice( 3, 6 ) ) assert.equal( row.strong, true, row.value );
	// The last level names no price.
	assert.deepEqual( values( empireSuitTooltip( suitStats[3], purse, 0 ) ), [
		"Phy. reinforce, level 100",
		"One level gives +0.05 % Phy. reinforce.",
		"This is the highest level."
	] );
	// A stat counted in percent says so in the next level's tooltip too.
	assert.equal( empireSuitTooltip( suitStats[4], purse )[1].value, "One level gives +0.05 % Mag. reinforce." );
	assert.equal( empireSuitTooltip( suitStats[0], purse )[0].heading, true );
});

test("the Suit tab is there only with suit levels, shows the suit, its stats and the wheel, and asks what its buttons say", () => {
	const ids = body => empireTabs( decode( body ) ).map( row => row.id );
	assert.deepEqual( ids( trading ), [ "workers", "send", "market", "history", "wanted" ] );
	assert.deepEqual( ids( suited ), [ "workers", "send", "market", "history", "wanted", "suit" ] );
	assert.deepEqual( ids( { ...opening, suit } ), [ "workers", "send", "history", "suit" ] );
	// A window without suit levels cannot open the tab.
	assert.equal( opened( trading ).hud.tab(), "workers" );
	const { lane, hud } = opened();
	assert.equal( hud.tab(), "suit" );
	const drawn = paint( hud, lane.state(), 900, 1600, bagOf() );
	assert.equal( defined( drawn.button( "empire-tab:suit" ) ).selected, true );
	// The head: the suit as the game draws an item, under an id of its slot, and its name.
	assert.equal( drawn.items.length, 1 );
	assert.equal( drawn.items[0].id, "empire-suit-item:20" );
	assert.equal( drawn.items[0].item.name, "Trader suit" );
	assert.deepEqual( drawn.items[0].rect.slice( 2 ), [ 32, 32 ] );
	for (
		const line of [
			"Trader suit",
			"Suit levels",
			"Phy. defence power",
			"Lv 12 / 100",
			"+6.0",
			"1,200,000 gold",
			"Mag. defence power",
			"+15.0",
			"4,000,000 gold + 2 coins",
			"fails 20%",
			"Parry ratio",
			"Lv 0 / 50",
			"+0.0",
			"Phy. reinforce",
			"Lv 100 / 100",
			"+5.00 %",
			"Mag. reinforce",
			"+0.15 %",
			"Max",
			"Wheel",
			"Bonuses  2 / 3",
			"Str +3",
			"HP +120",
			"Your levels always stay.",
			"5,000,000 gold + 1 coin",
			"2,000,000 gold",
			"8,000,000 gold + 2 coins"
		]
	) assert.ok( drawn.texts.includes( line ), line );
	assert.equal( drawn.texts.includes( EMPIRE_NO_SUIT_LINE ), false );
	// The risk is written in the warning's colour, not in the price's.
	assert.notDeepEqual( drawn.colors.get( "fails 20%" ), drawn.colors.get( "4,000,000 gold + 2 coins" ) );
	// An Upgrade button per stat with a level left, none at the last level, and the wheel's three.
	const upgrades = drawn.buttons.filter( button => button.id.startsWith( "empire-suit-level:" ) );
	assert.deepEqual( upgrades.map( button => button.id.slice( -1 ) ), [ "0", "1", "2", "4" ] );
	for ( const button of upgrades ) {
		assert.equal( button.value, "Upgrade" );
		assert.equal( button.disabled, false, button.id );
	}
	assert.deepEqual(
		drawn.buttons.filter( button => button.id.startsWith( "empire-suit-wheel:" ) ).map( button => button.value ),
		[ "Add", "Refresh", "Reroll" ]
	);
	assert.equal( drawn.button( "empire-suit-spin" ), undefined, "the one spin is gone" );
	// A row is a region of the pointer, and takes no click.
	const regions = drawn.controls.filter( control => control.id.startsWith( "empire-suit-tip:" ) );
	assert.equal( regions.length, 5 );
	assert.ok( regions.every( control => control.kind === "region" ) );
	// What the buttons ask.
	const state = lane.state();
	assert.deepEqual( hud.activate( "empire-suit-level:1", state ), {
		handled: true,
		command: { kind: "empire", operation: 9, stat: 1 }
	} );
	assert.deepEqual( hud.activate( "empire-suit-wheel:refresh", state ), {
		handled: true,
		command: { kind: "empire", operation: 11 }
	} );
	assert.deepEqual(
		defined( lane.request( defined( hud.activate( "empire-suit-level:4", state ).command ), 0 ) ).payload,
		Uint8Array.of( 9, 4 )
	);
	// The last level, a stat the window has not, a row and the suit itself ask nothing.
	for (
		const id of [
			"empire-suit-level:3",
			"empire-suit-level:5",
			"empire-suit-level:x",
			"empire-suit-tip:1",
			"empire-suit-item:20",
			"empire-suit-spin",
			"empire-suit-wheel:spin"
		]
	) {
		assert.deepEqual( hud.activate( id, state ), { handled: true, command: null }, id );
	}
	assert.equal( hud.tab(), "suit" );
	// The window answers the pointer over a row and over its button with the stat's tooltip.
	const tip = defined( hud.tooltip( "empire-suit-tip:1", state ) );
	assert.equal( tip[0].value, "Mag. defence power, level 31 of 100" );
	assert.deepEqual( hud.tooltip( "empire-suit-level:1", state ), tip );
	assert.equal( defined( hud.tooltip( "empire-suit-tip:3", state ) )[2].value, "This is the highest level." );
	assert.equal( hud.tooltip( "empire-suit-tip:5", state ), null );
	assert.equal( hud.tooltip( "empire-suit-spin", state ), null );
	assert.equal( hud.tooltip( "empire-suit-wheel:spin", state ), null );
	assert.equal( hud.tooltip( "empire-suit-item:20", state ), null, "the game's item tooltip answers the suit" );
});

test("the buttons are greyed without a suit in the inventory, and while gold or coins are short", () => {
	const disabled = ( body, gold ) => {
		const { lane, hud } = opened( body );
		const drawn = paint( hud, lane.state(), 900, 1600, gold === undefined ? undefined : bagOf( gold ) );
		return {
			hud,
			lane,
			drawn,
			buttons: Object.fromEntries(
				drawn.buttons.filter( button => button.id.startsWith( "empire-suit-" ) ).map( button => [
					button.id.replace( "empire-suit-", "" ),
					button.disabled
				] )
			)
		};
	};
	// Gold for everything.
	assert.deepEqual( disabled( suited, "8000000" ).buttons, {
		"level:0": false,
		"level:1": false,
		"level:2": false,
		"level:4": false,
		"wheel:add": false,
		"wheel:refresh": false,
		"wheel:reroll": false
	} );
	// 1,000,000 gold pays Parry ratio and Mag. reinforce alone.
	const poor = disabled( suited, "1000000" );
	assert.deepEqual( poor.buttons, {
		"level:0": true,
		"level:1": true,
		"level:2": false,
		"level:4": false,
		"wheel:add": true,
		"wheel:refresh": true,
		"wheel:reroll": true
	} );
	// The tooltip then names what is missing.
	const warning = defined( poor.hud.tooltip( "empire-suit-level:0", poor.lane.state() ) ).map( row => row.value );
	assert.ok( warning.includes( "Needs 1,200,000 gold. You carry 1,000,000." ), warning.join( " | " ) );
	// A purse without coins: the level and the turns that cost coins are greyed.
	assert.deepEqual(
		disabled( { ...suited, coins: { ...trading.coins, balance: 0, today: 0 } }, "999999999" ).buttons,
		{
			"level:0": false,
			"level:1": true,
			"level:2": false,
			"level:4": false,
			"wheel:add": true,
			"wheel:refresh": false,
			"wheel:reroll": true
		}
	);
	// The window that is not told what the player carries greys nothing for gold.
	assert.deepEqual( disabled( suited, undefined ).buttons, {
		"level:0": false,
		"level:1": false,
		"level:2": false,
		"level:4": false,
		"wheel:add": false,
		"wheel:refresh": false,
		"wheel:reroll": false
	} );
	// No suit in the inventory: the sentence, no item, and every button greyed.
	const bare = disabled(
		{ ...suited, suit: { ...suit, item: "", slot: 0, wheel: { ...wheel, now: [] } } },
		"999999999"
	);
	assert.ok( Object.values( bare.buttons ).every( Boolean ) );
	assert.equal( Object.keys( bare.buttons ).length, 7 );
	assert.equal( bare.drawn.items.length, 0 );
	assert.equal(
		EMPIRE_NO_SUIT_LINE,
		"Put your job suit into your inventory to work on it. A suit you wear cannot be worked on."
	);
	assert.ok( bare.drawn.texts.includes( EMPIRE_NO_SUIT_LINE ) );
	assert.ok( bare.drawn.texts.includes( EMPIRE_NO_BONUSES_LINE ) );
	assert.equal( EMPIRE_NO_BONUSES_LINE, "No wheel bonuses yet." );
	const state = bare.lane.state();
	assert.equal( bare.hud.activate( "empire-suit-level:0", state ).command, null );
	for ( const turn of [ "add", "refresh", "reroll" ] ) {
		assert.equal( bare.hud.activate( "empire-suit-wheel:" + turn, state ).command, null, turn );
	}
	// A server without a wheel shows no wheel and none of its buttons.
	const wheelless = disabled( { ...suited, suit: { ...suit, wheel: null } }, "999999999" );
	assert.deepEqual( Object.keys( wheelless.buttons ).filter( id => id.startsWith( "wheel:" ) ), [] );
	assert.equal( wheelless.drawn.texts.includes( "Wheel" ), false );
	for ( const turn of [ "add", "refresh", "reroll" ] ) {
		const id = "empire-suit-wheel:" + turn;
		assert.equal( wheelless.hud.activate( id, wheelless.lane.state() ).command, null, turn );
		assert.equal( wheelless.hud.tooltip( id, wheelless.lane.state() ), null, turn );
	}
	// A suit the client holds no item for is drawn as an empty slot under a plain name.
	const unknown = opened();
	const empty = paint( unknown.hud, unknown.lane.state(), 900, 1600, bagOf( "1", [] ) );
	assert.equal( empty.items.length, 0 );
	assert.ok( empty.texts.includes( "Job suit" ) );
	assert.ok( empty.texts.includes( "Str +3" ) );
	assert.ok( empty.texts.includes( "HP +120" ) );
	// With or without the item, no option is ever shown by its codename.
	for ( const drawn of [ empty, paint( unknown.hud, unknown.lane.state(), 900, 1600, bagOf() ) ] ) {
		assert.deepEqual( drawn.texts.filter( value => value.includes( "MATTR_" ) ), [] );
	}
});

test("no two texts, buttons or items of the Suit tab share a pixel, whatever the names and the font", () => {
	const long = index => ("Stat " + index + " " + LONG).slice( 0, 64 );
	const bodies = [
		suited,
		{ ...suited, suit: { ...suit, item: "" } },
		{ ...suited, suit: { ...suit, wheel: null } },
		{ ...suited, coins: null },
		fullest(),
		fullest( suitStats.map( ( _, index ) => long( index ) ) )
	];
	for ( const body of bodies ) {
		const state = decode( body ), tab = defined( state.suit );
		for ( const pen of PENS ) {
			const bonuses = [
				empireSuitShown( tab, null ).bonuses,
				tab.wheel?.now.map( ( _, index ) => "Bonus " + index + " " + LONG + " " + LONG ) ?? []
			];
			for ( const lines of bonuses ) {
				for ( const gold of [ null, 0, 1e15 ] ) {
					const what = tab.stats[0].name.slice( 0, 12 ) + " at line " + pen.line;
					const shown = {
						name: body === suited ? "Trader suit" : LONG + " " + LONG,
						bonuses: lines,
						pool: empireSuitShown( tab, null ).pool,
						gold
					};
					const block = empireSuitTab( pen, tab, shown, state.coins, [ 18, 80, BODY_WIDTH ] );
					disjoint( block.items, what );
					within( block.items, [ 18, 80, BODY_WIDTH, block.height ], what );
					// Every caption fits its button, and every stat has its row.
					for ( const item of block.items.filter( item => item.kind === "button" ) ) {
						assert.ok( item.rect[2] >= pen.measure( item.value ) + 8, what + ": " + item.value );
					}
					assert.equal( block.items.filter( item => item.kind === "hover" ).length, tab.stats.length, what );
					// A price is written out whole, on one line or wrapped at a space.
					const words = block.items.filter( item => item.kind === "text" ).map( item => item.value ).join(
						" "
					);
					for ( const stat of tab.stats ) {
						const row = empireSuitRow( stat, state.coins, gold );
						assert.ok( !row.open || words.includes( row.price ), what + ": " + row.price );
						assert.ok( !row.risk || words.includes( row.risk ), what + ": " + row.risk );
					}
				}
			}
		}
	}
});

test("the painted window with the Suit tab fits both screens on every tab, and nothing in it lies on another thing", () => {
	for ( const body of [ suited, fullest(), { ...fullest(), suit: { ...fullest().suit, item: "" } } ] ) {
		const { lane, hud } = opened( body );
		for ( const tab of [ "workers", "send", "market", "history", "wanted", "suit" ] ) {
			hud.activate( "empire-tab:" + tab, lane.state() );
			for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
				const what = tab + " at " + screenWidth + "x" + screenHeight;
				const drawn = paint( hud, lane.state(), screenHeight, screenWidth, bagOf( "1000000" ) );
				const [x, y, width, height] = drawn.windows[0].rect;
				assert.ok(
					x >= 0 && y >= 0 && x + width <= screenWidth && y + height <= screenHeight,
					what + ": the window"
				);
				assert.equal( defined( drawn.button( "empire-tab:" + tab ) ).selected, true, what );
				// The six tabs stand in one row.
				const tabs = drawn.buttons.filter( button => button.id.startsWith( "empire-tab:" ) );
				assert.equal( tabs.length, 6, what );
				assert.equal( new Set( tabs.map( button => button.rect[1] ) ).size, 1, what + ": one row of tabs" );
				for ( const button of tabs ) assert.ok( button.rect[2] >= button.value.length * 6 + 8, button.value );
				// Left out: a slot's one letter, drawn in its picture's slot, and
				// the black shadow under a town's name on the map.
				const shadow = color => color[0] + color[1] + color[2] === 0;
				const solid = [
					...drawn.places.filter( row => row[0].length > 1 && !shadow( row[1] ) ).map( row => ({
						kind: "text",
						value: row[0],
						rect: row[2]
					}) ),
					...drawn.buttons.map( button => ({ kind: "button", value: button.value, rect: button.rect }) ),
					...drawn.items.map( item => ({ kind: "item", value: item.id, rect: item.rect }) )
				];
				disjoint( solid, what );
				within( solid, [ x, y, width, height ], what );
			}
		}
	}
});

test("five tabs keep their width, and six stand in the row five stood in", () => {
	const { lane, hud } = opened( trading, "workers" );
	const five = paint( hud, lane.state() ).buttons.filter( button => button.id.startsWith( "empire-tab:" ) );
	assert.deepEqual( five.map( button => button.rect[2] ), [ 84, 98, 84, 84, 84 ] );
	const six = opened( suited, "workers" );
	const tabs = paint( six.hud, six.lane.state() ).buttons.filter( button => button.id.startsWith( "empire-tab:" ) );
	assert.deepEqual( tabs.map( button => button.value ), [
		"Workers",
		"Send caravan",
		"Market",
		"History",
		"Wanted",
		"Suit"
	] );
	assert.equal( new Set( tabs.map( button => button.rect[1] ) ).size, 1 );
	// The window is as tall with six tabs as with five: the row did not grow.
	assert.equal( tabs[0].rect[1], five[0].rect[1] );
});

test("the Suit tab names the server's gold line, every level gold only past the tops, and no line without one", () => {
	assert.equal(
		empireSuitGoldLine( suit ),
		"Levels up to 10 cost gold only. Higher levels cost Empire coins too."
	);
	const top = Math.max( ...suitStats.map( stat => stat.max ) );
	assert.equal( empireSuitGoldLine( { ...suit, goldLine: top } ), "Every level costs gold only." );
	assert.equal( empireSuitGoldLine( { ...suit, goldLine: 0 } ), "" );
	assert.equal(
		empireSuitGoldLine( { goldLine: 5, stats: [] } ),
		"Levels up to 5 cost gold only. Higher levels cost Empire coins too."
	);
});
