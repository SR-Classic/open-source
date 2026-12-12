/*
===========================================================================

empire-fixtures.mjs - one Empire window's body for the Empire's tests

A 0x3FEE body as the server sends it when a board is opened in Jangan: two
workers (one idle with a donkey, one on the road with the best transport),
how their caravans recover, the next worker to hire, two towns with their
routes and paths, and two ended caravans; and the same body as a refresh
sends it. The lane's test (empire.test.mjs) and the window's
(empire-window.test.mjs) share it. It is a body of a server without the
towns' markets: it says nothing of them.

trading is the same board on a server with the markets, the bounties, the
field workers and the Empire's coins (empire-market.test.mjs): Jangan's
market with its price history, what Donwhang and Hotan pay, two wanted
thieves, the reader's one field worker of three with what his store sells
for now, his purse with how its next coin is earned, a worker that
stands in Hotan, and a quote with its normal price and selling factor.

suited is that board on a server with the suit levels and the wheel
(empire-suit.test.mjs): a job suit in inventory slot 20 with five stats,
one of them at its last level, one that costs coins, uses trade goods and
can fail, and two bonuses of a wheel with room for three, whose three
turns each have a price of their own and which can bring three bonuses:
two with a range and one of one magnitude.

===========================================================================
*/
// The opcode of the window's state (empire.ts OP_EMPIRE_STATE).
const OP_EMPIRE_STATE = 0x3fee;

/*
================
frame

A 0x3FEE frame of the given body.
================
*/
export function frame( body ) {
	return { opcode: OP_EMPIRE_STATE, payload: new TextEncoder().encode( JSON.stringify( body ) ) };
}
export const donkey = { tier: 1, name: "Donkey", icon: "ITEM_COS_T_DONKEY" };
export const horse = {
	tier: 2,
	name: "Horse",
	icon: "ITEM_COS_T_HORSE1",
	cost: 3000000,
	speed: 50,
	hp: 26000,
	maxStars: 3
};
export const speedTrack = { track: "SPEED", level: 0, max: 5, percent: 0, nextCost: 1000000, nextPercent: 10 };
export const profitTrack = { track: "PROFIT", level: 2, max: 5, percent: 20, nextCost: 2500000, nextPercent: 30 };
export const armourTrack = { track: "ARMOUR", level: 5, max: 5, percent: 50, nextCost: 0, nextPercent: 50 };
// The recovery's figures are rates in tenths of a percent of the HP per
// step: 1.0 % now, 1.5 % at the next level.
export const recoveryTrack = { track: "RECOVERY", level: 0, max: 5, percent: 10, nextCost: 800000, nextPercent: 15 };
// Worker 1 is idle and leads a donkey that carries two stars; worker 2 is
// on the road with the best transport.
export const idle = {
	id: 12,
	number: 1,
	state: "idle",
	speed: 40,
	profit: 20,
	hp: 20000,
	recovery: 10,
	maxStars: 2,
	transport: donkey,
	nextTransport: horse,
	upgrades: [ speedTrack, profitTrack, armourTrack, recoveryTrack ],
	job: null
};
export const busy = {
	id: 0x12345678,
	number: 2,
	state: "walking",
	speed: 50,
	profit: 0,
	hp: 26000,
	recovery: 10,
	maxStars: 3,
	transport: { tier: 3, name: "Camel", icon: "ITEM_COS_T_CAMEL" },
	nextTransport: null,
	upgrades: [],
	job: { to: "Hotan", stars: 3, minutes: 9, payout: 900000 }
};
// Region 25000 is region x 168, y 97; a region is 1920 units wide.
export const southPath = [ 25000, 100, 200, 25000, 1900, 200, 24999, 400, 300, 24999, 400, 1500 ];
export const northPath = [ 25000, 100, 200, 25256, 100, 200, 24999, 400, 1500 ];
export const south = {
	variant: 1,
	name: "South ferry",
	length: 37162,
	ferrySeconds: 10,
	path: southPath,
	quotes: [
		{ stars: 1, goods: 584640, fee: 50000, profit: 58464 },
		{ stars: 3, goods: 1753920, fee: 150000, profit: 175392 }
	]
};
export const north = {
	variant: 2,
	name: "North road",
	length: 48000,
	ferrySeconds: 0,
	path: northPath,
	quotes: [ { stars: 1, goods: 600000, fee: 50000, profit: 70000 } ]
};
export const donwhang = { id: 2, name: "Donwhang", options: [ south, north ] };
export const hotan = {
	id: 3,
	name: "Hotan",
	options: [ {
		variant: 1,
		name: "Silk road",
		length: 96000,
		ferrySeconds: 0,
		path: [ 25000, 100, 200, 24990, 0, 0 ],
		quotes: [ { stars: 2, goods: 1200000, fee: 90000, profit: 150000 } ]
	} ]
};
export const arrived = { from: "Jangan", to: "Hotan", stars: 3, state: "arrived", paid: 900000, minutesAgo: 12 };
export const robbed = { from: "Jangan", to: "Donwhang", stars: 1, state: "robbed", paid: -634640, minutesAgo: 0 };
export const opening = {
	version: 2,
	open: true,
	town: "Jangan",
	message: "",
	tone: "",
	recoverySeconds: 5,
	recoveryDelay: 10,
	workers: [ idle, busy ],
	hire: { number: 3, cost: 5000000 },
	routes: [ donwhang, hotan ],
	history: [ robbed, arrived ]
};

/*
================
pathless

A body as a refresh sends it: not opening, every path left out.
================
*/
export function pathless( body ) {
	return {
		...body,
		open: false,
		routes: body.routes.map( route => ({
			...route,
			options: route.options.map( ( { path, ...option } ) => option )
		}) )
	};
}
export const refreshing = pathless( opening );

/*
================
sold

A quote as the lane publishes one of a server without markets: worth its
goods, sold at the normal price.
================
*/
export function sold( quote ) {
	return { value: quote.goods, sell: 1000, ...quote };
}
// Jangan asks 112% for its goods; Hotan pays 104% for them, Donwhang 93%.
export const market = {
	buy: 1120,
	stock: 64,
	history: [ 1000, 1000, 1040, 1085, 1150, 1120 ],
	sells: [ { id: 2, name: "Donwhang", factor: 930 }, { id: 3, name: "Hotan", factor: 1000 } ]
};
export const wanted = [ { name: "Thief", gold: 35000 }, { name: "Cutpurse", gold: 1200 } ];
// One field worker of three produces Jangan trade goods: 240 of 2,400
// pieces in store. The market has room for 1,000 at 2,192 gold a piece, so
// it buys all 240 now for 526,080 gold.
export const field = {
	workers: 1,
	max: 3,
	hireCost: 8000000,
	stored: 240,
	capacity: 2400,
	perHour: 300,
	room: 1000,
	pay: 2192,
	goods: "Jangan trade goods",
	sells: 240,
	gold: 526080
};
// Two of the day's five coins are earned; three of the five full stacks the
// next one takes are counted, and a bounty earns one from 500,000 gold.
export const coins = { balance: 12, today: 2, perDay: 5, stacks: 3, perCoin: 5, bountyMin: 500000 };
// A load that costs 3,273,984 here, is worth 2,923,200 normally and sells
// at 93% in Donwhang.
export const movingQuote = { stars: 1, goods: 3273984, fee: 50000, profit: 526176, value: 2923200, sell: 930 };
// Worker 3 is idle but stands with its horse in Hotan.
export const away = {
	...idle,
	id: 14,
	number: 3,
	town: "Hotan",
	here: false,
	nextTransport: null,
	upgrades: []
};
// Phy. defence power is at level 12 of 100 and gives 0.5 a level; Mag. def.
// pwr. costs coins, uses Hotan's goods and fails one attempt in five; Phy.
// reinforce, counted in percent, is at its last level.
export const suitStats = [
	{
		key: "PHY_DEF",
		name: "Phy. defence power",
		level: 12,
		max: 100,
		amount: 50,
		unit: "",
		nextCost: 1200000,
		nextCoins: 0,
		failPercent: 0,
		goods: "",
		units: 0
	},
	{
		key: "MAG_DEF",
		name: "Mag. defence power",
		level: 30,
		max: 100,
		amount: 50,
		unit: "",
		nextCost: 4000000,
		nextCoins: 2,
		failPercent: 20,
		goods: "Hotan",
		units: 10
	},
	{
		key: "PARRY",
		name: "Parry ratio",
		level: 0,
		max: 50,
		amount: 30,
		unit: "",
		nextCost: 800000,
		nextCoins: 0,
		failPercent: 0,
		goods: "",
		units: 0
	},
	{
		key: "PHY_REINFORCE",
		name: "Phy. reinforce",
		level: 100,
		max: 100,
		amount: 5,
		unit: "%",
		nextCost: 0,
		nextCoins: 0,
		failPercent: 0,
		goods: "",
		units: 0
	},
	{
		key: "MAG_REINFORCE",
		name: "Mag. reinforce",
		level: 3,
		max: 100,
		amount: 5,
		unit: "%",
		nextCost: 900000,
		nextCoins: 0,
		failPercent: 0,
		goods: "",
		units: 0
	}
];
// A suit has room for three bonuses of the wheel and carries two, Str 3
// and HP 120. One more costs 5,000,000 gold and a coin, new values for
// those it carries 2,000,000 gold, and new bonuses in their place
// 8,000,000 gold and two coins. The wheel can bring Str 1 to 3 at 20% a
// pick, HP 50 to 150 at 12.5%, and a movement speed of 2 percent, one of
// the wheel's own options, at 67.5%. Every bonus comes with the words a
// player reads for it: its label and its unit.
export const pool = [
	{ id: 5, name: "MATTR_STR", label: "Str", unit: "", min: 1, max: 3, chance: 200 },
	{ id: 11, name: "MATTR_HP", label: "HP", unit: "", min: 50, max: 150, chance: 125 },
	{ id: 706, name: "MATTR_SR_CLASSIC_WHEEL_MS", label: "Movement speed", unit: "%", min: 2, max: 2, chance: 675 }
];
export const wheel = {
	slots: 3,
	add: { cost: 5000000, coins: 1 },
	refresh: { cost: 2000000, coins: 0 },
	reroll: { cost: 8000000, coins: 2 },
	now: [
		{ id: 5, name: "MATTR_STR", label: "Str", unit: "", value: 3 },
		{ id: 11, name: "MATTR_HP", label: "HP", unit: "", value: 120 }
	],
	pool
};
export const suit = { item: "ITEM_CH_M_TRADE_TRADER_01", slot: 20, goldLine: 10, stats: suitStats, wheel };
export const trading = {
	...opening,
	workers: [ { ...idle, town: "Jangan", here: true }, { ...busy, town: "Jangan", here: true }, away ],
	routes: [ { ...donwhang, options: [ { ...south, quotes: [ movingQuote ] }, north ] }, hotan ],
	market,
	wanted,
	field,
	coins
};
export const suited = { ...trading, suit };
