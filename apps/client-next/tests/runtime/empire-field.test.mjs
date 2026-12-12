/*
===========================================================================

empire-field.test.mjs - the Fields card and the purse say what their numbers are

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). A player who sells what his
field workers produced must see the chain from workers to goods to market
to gold, and one who looks at his Empire coins how the next one is earned:

	the wire      a field names its goods, what the market buys of the
	              store now and the gold it pays; a purse names the stacks
	              a coin takes, those counted and the least bounty. Each
	              is required and bounded
	Fields card   its sentences in the four situations of store and
	              market, the button that names the server's gold and is
	              greyed when the market buys nothing, its tooltips
	purse         its line while the day has coins left and when it has
	              none, its tooltip with the server's numbers
	places        no two texts or buttons share a pixel, with the longest
	              numbers and a goods name of 64 characters, at every font
	              and both screen sizes

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { coins, field, frame, pathless, trading } from "../helpers/empire-fixtures.mjs";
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
const { empirePurseLine, empirePurseTooltip } = await load( "foundation/ui/empire-layout.ts" );
const { empireFieldCard, empireFieldMarket, empireFieldStoreTooltip, empireFieldWords } = await load(
	"foundation/ui/empire-market-layout.ts"
);
const { empireFoot } = await load( "foundation/ui/empire-window-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );

// Two field workers of three, as they were seen in play: 900 of 1,600 pieces in
// store, all of which the market buys at 2,192 gold each.
const fields = {
	...field,
	workers: 2,
	stored: 900,
	capacity: 1600,
	perHour: 200,
	room: 1000,
	sells: 900,
	gold: 1972800
};
const FIELD_TIP = [
	"Field workers",
	"Field workers grow this town's trade goods by themselves, also while you are offline.",
	"You sell what is in store to the town's market; the market's stock grows and its price for traders falls."
];
// A goods name as long as the wire allows, in words and in one word.
const LONG_GOODS = "Constantinople North Harbour District ceremonial trade goods set";
const LONG_WORD = "G".repeat( 64 );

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

A lane and a window that hold the given body, on the Workers tab.
================
*/
function opened( body ) {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( body ), 0 );
	hud.reconcile( lane.state(), 0 );
	return { lane, hud };
}

/*
================
values
================
*/
function values( rows ) {
	return rows.map( row => row.value );
}

test("the lane reads what a field produces and sells and how a coin is earned, inside their bounds", () => {
	const read = decode( trading );
	assert.deepEqual( read.field, field );
	assert.deepEqual( [ read.field.goods, read.field.sells, read.field.gold ], [ "Jangan trade goods", 240, 526080 ] );
	assert.deepEqual( read.coins, coins );
	assert.deepEqual( [ read.coins.stacks, read.coins.perCoin, read.coins.bountyMin ], [ 3, 5, 500000 ] );
	// The bounds are taken, at both ends.
	const high = decode( {
		...trading,
		field: { ...field, goods: LONG_WORD, sells: 1e8, gold: 1e15 },
		coins: { ...coins, stacks: 10000, perCoin: 10000, bountyMin: 1e15 }
	} );
	assert.deepEqual( [ high.field.goods, high.field.sells, high.field.gold ], [ LONG_WORD, 1e8, 1e15 ] );
	assert.deepEqual( [ high.coins.stacks, high.coins.perCoin, high.coins.bountyMin ], [ 10000, 10000, 1e15 ] );
	const low = decode( {
		...trading,
		field: { ...field, goods: "x", sells: 0, gold: 0 },
		coins: { ...coins, stacks: 0, perCoin: 1, bountyMin: 0 }
	} );
	assert.deepEqual( [ low.field.goods, low.field.sells, low.field.gold ], [ "x", 0, 0 ] );
	assert.deepEqual( [ low.coins.stacks, low.coins.perCoin, low.coins.bountyMin ], [ 0, 1, 0 ] );
	// The server's gold is taken as sent: the lane works out no sum of its own.
	assert.equal( decode( { ...trading, field: { ...field, sells: 240, gold: 7 } } ).field.gold, 7 );
});

test("a field or a purse that leaves a new figure out or names one out of its range is a protocol error", () => {
	const grown = change => ({ ...trading, field: { ...field, ...change } });
	const purse = change => ({ ...trading, coins: { ...coins, ...change } });
	for (
		const body of [
			grown( { goods: undefined } ),
			grown( { goods: null } ),
			grown( { goods: "" } ),
			grown( { goods: "x".repeat( 65 ) } ),
			grown( { goods: 7 } ),
			grown( { sells: undefined } ),
			grown( { sells: -1 } ),
			grown( { sells: 1.5 } ),
			grown( { sells: 1e8 + 1 } ),
			grown( { sells: "240" } ),
			grown( { gold: undefined } ),
			grown( { gold: -1 } ),
			grown( { gold: 0.5 } ),
			grown( { gold: 1e15 + 1 } ),
			grown( { gold: "526080" } ),
			purse( { stacks: undefined } ),
			purse( { stacks: -1 } ),
			purse( { stacks: 1.5 } ),
			purse( { stacks: 10001 } ),
			purse( { perCoin: undefined } ),
			purse( { perCoin: 0 } ),
			purse( { perCoin: 10001 } ),
			purse( { perCoin: "5" } ),
			purse( { bountyMin: undefined } ),
			purse( { bountyMin: -1 } ),
			purse( { bountyMin: 1e15 + 1 } ),
			purse( { bountyMin: "0" } )
		]
	) {
		assert.throws( () => decode( body ), /empire state/i, JSON.stringify( [ body.field, body.coins ] ) );
	}
});

test("the Fields card says the chain from workers to goods to market to gold, in every situation of store and market", () => {
	// The market buys all that is in store.
	assert.deepEqual( empireFieldWords( fields ), {
		title: "Field workers  2 / 3",
		produce: "They produce Jangan trade goods: 200 per hour.",
		store: "In store: 900 of 1,600",
		filled: 0.5625,
		market: "The market buys 900 now at 2,192 gold each.",
		sell: "Sell to market  +1,972,800 gold",
		sellable: true,
		full: null,
		hire: "Hire field worker 3: 8,000,000 gold"
	} );
	// The market buys a part of it.
	const part = empireFieldWords( { ...fields, room: 300, sells: 300, gold: 657600 } );
	assert.equal(
		part.market,
		"The market buys 300 of them now at 2,192 gold each; it takes more once traders have bought."
	);
	assert.deepEqual( [ part.sell, part.sellable ], [ "Sell to market  +657,600 gold", true ] );
	// The market is full: nothing to sell, and the button names no gold.
	const glut = empireFieldWords( { ...fields, room: 0, sells: 0, gold: 0 } );
	assert.equal( glut.market, "The market is full. It takes more once traders have bought." );
	assert.deepEqual( [ glut.sell, glut.sellable ], [ "Sell to market", false ] );
	// Nothing in store.
	const empty = empireFieldWords( { ...fields, stored: 0, sells: 0, gold: 0 } );
	assert.deepEqual( [ empty.store, empty.market, empty.sell, empty.sellable, empty.filled ], [
		"In store: 0 of 1,600",
		"Nothing in store yet.",
		"Sell to market",
		false,
		0
	] );
	assert.equal( empireFieldMarket( { ...fields, stored: 0, sells: 0, gold: 0 } ), "Nothing in store yet." );
	// The gold on the button is the server's, whatever the pieces and the price would make.
	assert.equal( empireFieldWords( { ...fields, gold: 1234567 } ).sell, "Sell to market  +1,234,567 gold" );
	assert.equal(
		empireFieldWords( { ...fields, stored: 1, capacity: 1600, sells: 1, gold: 2192 } ).market,
		"The market buys 1 now at 2,192 gold each."
	);
	// A full store warns; no field worker yet says so; none left to hire has no hire button.
	const brim = empireFieldWords( { ...fields, stored: 1600, sells: 1000, gold: 2192000 } );
	assert.deepEqual( [ brim.filled, brim.full ], [
		1,
		"The store is full. Nothing more is produced until you sell."
	] );
	const none = empireFieldWords( { ...fields, workers: 0, stored: 0, perHour: 0, sells: 0, gold: 0 } );
	assert.deepEqual( [ none.title, none.produce ], [
		"Field workers  0 / 3",
		"You have no field worker here yet. Field workers produce Jangan trade goods."
	] );
	assert.equal( none.hire, "Hire field worker 1: 8,000,000 gold" );
	assert.equal( empireFieldWords( { ...fields, hireCost: 0 } ).hire, null );
	assert.equal( empireFieldWords( { ...fields, workers: 3 } ).hire, null );
	assert.equal( empireFieldWords( { ...fields, capacity: 0, stored: 0, sells: 0, gold: 0 } ).filled, 0 );
});

test("the painted card stands first on the Workers tab with its sentences, its two buttons and its tooltips", () => {
	const { lane, hud } = opened( { ...trading, field: fields } );
	const show = change => {
		lane.receive( frame( pathless( { ...trading, field: change && { ...fields, ...change } } ) ), 0 );
		return paint( hud, lane.state() );
	};
	const drawn = paint( hud, lane.state() );
	for (
		const want of [
			"Field workers  2 / 3",
			"They produce Jangan trade goods: 200 per hour.",
			"In store: 900 of 1,600",
			"The market buys 900 now at 2,192 gold each."
		]
	) {
		assert.ok( drawn.texts.includes( want ), "the card writes: " + want );
	}
	assert.ok( drawn.texts.indexOf( "Field workers  2 / 3" ) < drawn.texts.indexOf( "Worker 1" ) );
	assert.deepEqual(
		[ "empire-field-sell", "empire-field-hire" ].map(
			id => [ drawn.button( id ).value, drawn.button( id ).disabled ]
		),
		[ [ "Sell to market  +1,972,800 gold", false ], [ "Hire field worker 3: 8,000,000 gold", false ] ]
	);
	// The card is a place of the pointer, and its tooltip and the sale's say what field workers are.
	assert.ok( drawn.controls.some( control => control.id === "empire-field-tip" && control.kind === "region" ) );
	assert.deepEqual( values( empireFieldStoreTooltip() ), FIELD_TIP );
	assert.deepEqual( values( hud.tooltip( "empire-field-tip", lane.state() ) ), FIELD_TIP );
	assert.deepEqual( values( hud.tooltip( "empire-field-sell", lane.state() ) ), FIELD_TIP );
	assert.equal( hud.tooltip( "empire-field-tip", lane.state() )[0].heading, true );
	assert.deepEqual( values( hud.tooltip( "empire-field-hire", lane.state() ) ), [
		"Field worker 3",
		"Grows the goods of Jangan into your store.",
		"Never leaves the town and leads no caravan.",
		"You sell what is in store at this board.",
		"The market pays for every piece it buys.",
		" ",
		"Price 8,000,000 gold"
	] );
	// The sale asks for what it always did, and only while the market buys.
	assert.deepEqual( hud.activate( "empire-field-sell", lane.state() ), {
		handled: true,
		command: { kind: "empire", operation: 8 }
	} );
	assert.deepEqual( hud.activate( "empire-field-tip", lane.state() ), { handled: true, command: null } );
	// A market that buys a part says so; a full one greys the sale and says why; so does an empty store.
	const part = show( { room: 300, sells: 300, gold: 657600 } );
	assert.ok(
		part.texts.join( " " ).includes(
			"The market buys 300 of them now at 2,192 gold each; it takes more once traders have bought."
		)
	);
	assert.deepEqual( [ part.button( "empire-field-sell" ).value, part.button( "empire-field-sell" ).disabled ], [
		"Sell to market  +657,600 gold",
		false
	] );
	const glut = show( { room: 0, sells: 0, gold: 0, hireCost: 0 } );
	assert.ok( glut.texts.includes( "The market is full. It takes more once traders have bought." ) );
	assert.deepEqual( [ glut.button( "empire-field-sell" ).value, glut.button( "empire-field-sell" ).disabled ], [
		"Sell to market",
		true
	] );
	assert.deepEqual( hud.activate( "empire-field-sell", lane.state() ), { handled: true, command: null } );
	assert.equal( glut.button( "empire-field-hire" ), undefined );
	assert.equal( hud.tooltip( "empire-field-hire", lane.state() ), null );
	const empty = show( { stored: 0, sells: 0, gold: 0 } );
	assert.ok( empty.texts.includes( "Nothing in store yet." ) );
	assert.equal( empty.button( "empire-field-sell" ).disabled, true );
	const brim = show( { stored: 1600, sells: 1000, gold: 2192000 } );
	assert.ok( brim.texts.includes( "The store is full. Nothing more is produced until you sell." ) );
	// Nothing the card shows or says speaks of a harvest.
	for ( const shown of [ drawn, part, glut, empty, brim ] ) {
		const said = [ ...shown.texts, ...shown.buttons.map( button => button.value ), ...FIELD_TIP ];
		assert.ok( !said.some( value => /harvest|deliver/i.test( value ) ) );
	}
	// Without fields there is no card and no tooltip of one.
	const off = show( null );
	assert.ok( !off.texts.some( value => value.startsWith( "Field workers" ) ) );
	assert.equal( off.button( "empire-field-sell" ), undefined );
	assert.equal( hud.tooltip( "empire-field-tip", lane.state() ), null );
});

test("the purse says how far the next coin is, and its tooltip how coins are earned, with the server's numbers", () => {
	assert.equal( empirePurseLine( coins ), "Empire coins: 12   (2 of 5 earned today, next coin: 3 / 5 stacks)" );
	// A day that brought all its coins counts towards no next one.
	assert.equal( empirePurseLine( { ...coins, today: 5 } ), "Empire coins: 12   (5 of 5 earned today)" );
	assert.equal( empirePurseLine( { ...coins, today: 6 } ), "Empire coins: 12   (6 of 5 earned today)" );
	assert.equal(
		empirePurseLine( { ...coins, balance: 1234, stacks: 0, perCoin: 1 } ),
		"Empire coins: 1,234   (2 of 5 earned today, next coin: 0 / 1 stack)"
	);
	assert.deepEqual( values( empirePurseTooltip( coins ) ), [
		"Empire coins",
		"Earned by your own job play, up to 5 a day:",
		"- Trader: 1 coin for every 5 full stacks of trade goods you sell at a profit.",
		"- Thief: 1 coin for every 5 full stacks of stolen goods you sell.",
		"- Hunter: the stacks of a trader you escort count for you too, and 1 coin for a collected bounty of at least " +
		"500,000 gold.",
		"A stack sold in parts does not count. Coins cannot be traded."
	] );
	assert.equal( empirePurseTooltip( coins )[0].heading, true );
	// One stack a coin, one coin a day, and every bounty.
	assert.deepEqual( values( empirePurseTooltip( { ...coins, perDay: 1, perCoin: 1, bountyMin: 0 } ) ), [
		"Empire coins",
		"Earned by your own job play, up to 1 a day:",
		"- Trader: 1 coin for every full stack of trade goods you sell at a profit.",
		"- Thief: 1 coin for every full stack of stolen goods you sell.",
		"- Hunter: the stacks of a trader you escort count for you too, and 1 coin for every collected bounty.",
		"A stack sold in parts does not count. Coins cannot be traded."
	] );
	assert.ok(
		values( empirePurseTooltip( { ...coins, perDay: 1000, perCoin: 2500, bountyMin: 1 } ) ).join( " " ).includes(
			"up to 1,000 a day: - Trader: 1 coin for every 2,500 full stacks"
		)
	);
	// The painted window: the line at the foot, and the tooltip of the state that is shown.
	const { lane, hud } = opened( trading );
	assert.ok( paint( hud, lane.state() ).texts.includes( empirePurseLine( coins ) ) );
	assert.deepEqual( values( hud.tooltip( "empire-coins", lane.state() ) ), values( empirePurseTooltip( coins ) ) );
	const done = { ...coins, today: 5, perCoin: 1, bountyMin: 0 };
	lane.receive( frame( pathless( { ...trading, coins: done } ) ), 0 );
	assert.ok( paint( hud, lane.state() ).texts.includes( "Empire coins: 12   (5 of 5 earned today)" ) );
	assert.deepEqual( values( hud.tooltip( "empire-coins", lane.state() ) ), values( empirePurseTooltip( done ) ) );
});

test("no two texts or buttons of the Fields card and the foot share a pixel, with the longest numbers and names", () => {
	// The longest figures the wire allows, and the longest a live town plausibly has.
	const widest = { ...fields, workers: 7, max: 8, hireCost: 1e15, stored: 1e15, capacity: 1e15, perHour: 1e15 };
	const most = { ...widest, room: 1e15, pay: 1e15, sells: 1e8, gold: 1e15 };
	const live = {
		...fields,
		hireCost: 999999999999,
		stored: 99999999,
		capacity: 99999999,
		perHour: 9999999,
		room: 99999999,
		pay: 99999999,
		sells: 99999998,
		gold: 999999999999999
	};
	const situations = shape => [
		shape,
		{ ...shape, sells: Math.floor( shape.sells / 3 ) },
		{ ...shape, room: 0, sells: 0, gold: 0 },
		{ ...shape, stored: 0, sells: 0, gold: 0 },
		{ ...shape, hireCost: 0 },
		{ ...shape, workers: 0, stored: 0, perHour: 0, sells: 0, gold: 0 }
	];
	for ( const goods of [ field.goods, LONG_GOODS, LONG_WORD ] ) {
		assert.ok( goods.length <= 64 );
		for ( const shape of [ fields, live, most ] ) {
			for ( const change of situations( { ...shape, goods } ) ) {
				for ( const pen of PENS ) {
					for ( const width of [ BODY_WIDTH, 520, 360 ] ) {
						const what = "fields in " + width + " at line " + pen.line + " " + JSON.stringify( change );
						const card = empireFieldCard( pen, change, [ 18, 80, width ] );
						disjoint( card.items, what );
						within( card.items, [ 18, 80, width, card.height ], what );
						const buttons = card.items.filter( item => item.kind === "button" );
						assert.equal( buttons.length, change.hireCost > 0 ? 2 : 1, what );
						for ( const item of buttons ) {
							assert.ok(
								item.rect[2] >= Math.min( width - 20, pen.measure( item.value ) + 8 ),
								item.value
							);
						}
						assert.equal( buttons[0].disabled, change.sells === 0, what );
						// The gauge stands inside the card and on no text.
						const gauge = card.items.filter( item => item.kind === "panel" )[1];
						for ( const text of card.items.filter( item => item.kind === "text" ) ) {
							assert.ok(
								gauge.rect[0] + gauge.rect[2] <= text.rect[0] ||
									text.rect[0] + text.rect[2] <= gauge.rect[0] ||
									gauge.rect[1] + gauge.rect[3] <= text.rect[1] ||
									text.rect[1] + text.rect[3] <= gauge.rect[1],
								what + ": the gauge lies on " + text.value
							);
						}
					}
				}
			}
		}
	}
	// The foot: the longest purse and a long line of the server's.
	const purses = [
		coins,
		{ ...coins, today: 5 },
		{ balance: 99999, today: 99, perDay: 100, stacks: 9999, perCoin: 10000, bountyMin: 1e15 },
		{ balance: 1e9, today: 1e9 - 1, perDay: 1e9, stacks: 10000, perCoin: 10000, bountyMin: 1e15 }
	];
	const long = "Wordwithoutanyspaceatallthatgoesonandonandonandonandonandonandonx";
	for ( const purse of purses ) {
		for ( const pen of PENS ) {
			for ( const message of [ "", "You do not have enough gold for that.", long + " " + long ] ) {
				for ( const width of [ BODY_WIDTH, 520 ] ) {
					const what = "foot in " + width + " at line " + pen.line + " " + empirePurseLine( purse );
					const foot = empireFoot( pen, { message, tone: "bad", coins: purse }, [ 18, 600, width ], 2 );
					disjoint( foot.items, what );
					within( foot.items, [ 18, 600, width, foot.height ], what );
					// The purse is written whole, and the pointer's place covers every line of it.
					const hover = foot.items.find( item => item.kind === "hover" );
					const gold = foot.items.filter( item => item.kind === "text" && item.ink === "gold" );
					assert.equal( gold.map( item => item.value ).join( " " ), empirePurseLine( purse ), what );
					within( gold, hover.rect, what + ": the purse's place" );
				}
			}
		}
	}
	// The purse of a live town stands in one line beside the server's line.
	const beside = empireFoot( PENS[0], { message: "Sold.", tone: "good", coins }, [ 18, 600, BODY_WIDTH ], 2 );
	assert.equal( beside.height, 2 * PENS[0].line );
	assert.equal( new Set( beside.items.map( item => item.rect[1] ) ).size, 1 );
});

test("the painted Workers tab fits both screens with a long goods name and large figures, and nothing lies on another thing", () => {
	const body = {
		...trading,
		message: "You do not have enough gold for that.",
		tone: "bad",
		field: {
			...fields,
			goods: LONG_GOODS,
			hireCost: 999999999999,
			stored: 99999999,
			capacity: 99999999,
			perHour: 9999999,
			room: 9999999,
			pay: 99999999,
			sells: 9999999,
			gold: 999999900000001
		},
		coins: { balance: 99999, today: 99, perDay: 100, stacks: 9999, perCoin: 10000, bountyMin: 1e15 }
	};
	for ( const shown of [ { ...trading, field: fields }, body ] ) {
		const { lane, hud } = opened( shown );
		for ( const [screenWidth, screenHeight] of [ [ 1600, 900 ], [ 1024, 768 ] ] ) {
			const what = shown.field.goods + " at " + screenWidth + "x" + screenHeight;
			const drawn = paint( hud, lane.state(), screenHeight, screenWidth );
			const [x, y, width, height] = drawn.windows[0].rect;
			assert.ok(
				x >= 0 && y >= 0 && x + width <= screenWidth && y + height <= screenHeight,
				what + ": the window"
			);
			// Left out: a slot's one letter, drawn in its picture's slot.
			const solid = [
				...drawn.places.filter( row => row[0].length > 1 ).map( row => ({
					kind: "text",
					value: row[0],
					rect: row[2]
				}) ),
				...drawn.buttons.map( button => ({ kind: "button", value: button.value, rect: button.rect }) )
			];
			disjoint( solid, what );
			within( solid, [ x, y, width, height ], what );
			assert.ok( drawn.button( "empire-field-sell" ), what + ": the card is on the first page" );
			assert.ok( drawn.texts.join( " " ).includes( empirePurseLine( shown.coins ) ), what + ": the purse" );
		}
	}
});
