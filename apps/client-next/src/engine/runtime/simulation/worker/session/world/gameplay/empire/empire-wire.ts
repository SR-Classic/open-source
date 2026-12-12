/*
===========================================================================

empire-wire.ts - the Empire's frames: what is in them and how a body is read

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). Two frames, server
to client, JSON, and one request:

	0x3FEE  { version: 2, open, town, message, tone,
	          recoverySeconds, recoveryDelay,
	          workers: [ { id, number, state, town, here, speed, profit, hp,
	            recovery, maxStars,
	            transport: { tier, name, icon },
	            nextTransport: { tier, name, icon, cost, coins, speed, hp,
	              maxStars, resets } | null,
	            upgrades: [ { track, level, max, percent, nextCost,
	              nextCoins, nextPercent } ],
	            job: { to, stars, minutes, payout } | null } ],
	          hire: { number, cost } | null,
	          routes: [ { id, name, options: [ { variant, name, length,
	            ferrySeconds, path: [ regionId, x, z, ... ],
	            quotes: [ { stars, goods, fee, profit, value, sell } ] } ] } ],
	          history: [ { from, to, stars, state, paid, minutesAgo } ],
	          market: { buy, stock, history: [ n, ... ],
	            sells: [ { id, name, factor } ] } | null,
	          wanted: [ { name, gold } ],
	          field: { workers, max, hireCost, stored, capacity, perHour,
	            room, pay, goods, sells, gold } | null,
	          coins: { balance, today, perDay, stacks, perCoin,
	            bountyMin } | null,
	          suit: { item, slot, goldLine, stats: [ { key, name, level, max, amount,
	            nextCost, nextCoins, failPercent, goods, units } ],
	            wheel: { slots, add: { cost, coins },
	              refresh: { cost, coins }, reroll: { cost, coins },
	              now: [ { id, name, label, unit, value } ],
	              pool: [ { id, name, label, unit, min, max, chance } ] }
	              | null }
	            | null }
	0x3FEF  { version: 1,
	          caravans: [ { id, worker, to, state, regionId, x, z, minutes } ] }
	0x7FEE  u8 operation: 1 sends a caravan (then u8 town, u8 stars, u8
	        route variant, u32 worker), 2 asks for the lists again, 3 says
	        the window was closed, 4 opens the window of a board (then u32
	        the board's gid), 5 hires the next worker, 6 improves a worker
	        (then u32 worker, u8 what: 0 his transport, 1 speed, 2 profit,
	        3 armour, 4 recovery), 7 hires the town's next field worker,
	        8 sells the fields' store to the market, 9 tries the next level of a stat of the
	        job suit (then u8 the stat's place in the list), and the wheel's
	        three turns: 10 adds a bonus, 11 rolls the values of the
	        bonuses anew, 12 puts new bonuses in their place

Everything the towns' markets added is optional, so a server without them
is read as before (contracts/empire.ts): a worker's town is "" and here
true, a quote's value its goods and its sell 1000, market and field null,
wanted null. The lists inside a market may be null for empty. So are the
Empire's coins: without them the purse is null and every price gold alone.
And so are the suit levels: without them suit is null. A suit's lists may
be null for empty, and its wheel null for none. A wheel always says what
it can bring: its pool is a list, empty at most, and a wheel without one
is malformed. So is one that does not price each of its three turns: add,
refresh and reroll are an object each, with its gold and its coins. Every bonus of the wheel, carried or possible, says what a
player reads for it: a label of 1 to 40 characters and a unit, "" or "%".
One without either is malformed.

recoverySeconds and recoveryDelay say how every caravan recovers when it
is left alone, and a worker's recovery how much (contracts/empire.ts
EmpireRecovery). A server that knows no recovery leaves all three out;
each is then 0. An upgrade of the RECOVERY track names its two figures in
the unit of a worker's recovery, not in percent of a bonus.

An upgrade belongs to the animal. A next transport with resets set starts
the worker's tracks at level 0 again, and its speed and hp are the
animal's own, without an upgrade; resets left out is false.

This module reads a body into what the lane publishes, inside its bounds,
and owns nothing else: the lane (empire.ts) holds the open window, keeps
the paths and pictures a body leaves out, and builds the requests.

A malformed body of either frame is a protocol error.

===========================================================================
*/
import {
	EMPIRE_FACTOR_BASE,
	type EmpireBounty,
	type EmpireCoins,
	type EmpireEnded,
	type EmpireEnding,
	type EmpireField,
	type EmpireHire,
	type EmpireJob,
	type EmpireMark,
	type EmpireMarket,
	type EmpireMarkStage,
	type EmpireNextTransport,
	type EmpireOption,
	type EmpireQuote,
	type EmpireRoute,
	type EmpireState,
	type EmpireSuit,
	type EmpireSuitRoll,
	type EmpireSuitStat,
	type EmpireSuitWheel,
	type EmpireWheelPrice,
	type EmpireTone,
	type EmpireTrack,
	type EmpireTransport,
	type EmpireUpgrade,
	type EmpireWorker,
	type EmpireWorkerStage
} from "@/engine/contracts/empire";

export const OP_EMPIRE_STATE = 0x3fee;
export const OP_EMPIRE_MARKS = 0x3fef;
export const OP_EMPIRE_REQUEST = 0x7fee;

const STATE_VERSION = 2;
const MARKS_VERSION = 1;
const MAX_BODY_BYTES = 65536;
const MAX_WORKERS = 8;
const MAX_UPGRADES = 4;
const MAX_ROUTES = 8;
const MAX_OPTIONS = 4;
const MAX_QUOTES = 5;
const MAX_HISTORY = 15;
// A path is triples of region id, x and z: 300 places at most.
const PATH_STRIDE = 3;
const MAX_PATH_NUMBERS = 900;
const MAX_FERRIES = 32;
// A place's x and z are whole and lie inside or just beside its region.
const MAX_PATH_OFFSET = 65535;
const MAX_CARAVANS = 32;
const MAX_NAME_CHARS = 64;
// The server's line is a sentence, not a name.
const MAX_MESSAGE_CHARS = 160;
// A town, a size and a route travel back in one byte each, a worker in a
// dword.
const MAX_BYTE = 255;
const MAX_STARS = 5;
const MAX_WORKER_ID = 0xffffffff;
const MAX_WORKER_NUMBER = 255;
const MAX_LEVEL = 100;
// A recovery step's length and the delay before the first one, in
// seconds, and a recovery rate in tenths of a percent.
const MAX_RECOVERY_SECONDS = 3600;
const MAX_RECOVERY_RATE = 1000;
const MAX_AMOUNT = Number.MAX_SAFE_INTEGER;
// The markets' bounds: a gold figure and a count of pieces, a selling and
// a buying factor in tenths of a percent, a stock in percent, the hours of
// a price history, the bounties listed and a town's field workers.
const MAX_GOLD = 1e15;
const MAX_SELL_FACTOR = 2000;
// A town that holds more of its own goods than normal sells them below the
// normal price (the server's market_glut_percent), so EMPIRE_FACTOR_BASE is
// no floor here: a factor refused ends the session.
const MIN_BUY_FACTOR = 1;
const MAX_BUY_FACTOR = 5000;
const MAX_STOCK_PERCENT = 1000000;
const MAX_PRICE_HOURS = 24;
const MAX_WANTED = 10;
const MAX_FIELD_WORKERS = 8;
// The pieces of a field's store the market buys at once.
const MAX_FIELD_SELLS = 1e8;
const MAX_COINS = 1e9;
// The full stacks a coin takes, and those counted towards the next one.
const MAX_COIN_STACKS = 10000;
// The suit's bounds: its stats, a level, what a level gives in hundredths,
// a count of trade goods, a percentage, the wheel bonuses a suit has room
// for, the bonuses a suit carries, an option's id and its magnitude.
const MAX_SUIT_STATS = 8;
const MAX_SUIT_LEVEL = 100000;
const MAX_SUIT_AMOUNT = 1e6;
const MAX_SUIT_UNITS = 1e6;
const MAX_PERCENT = 100;
const MAX_WHEEL_SLOTS = 6;
const MAX_WHEEL_BONUSES = 12;
// What the wheel can bring: its bonuses, the largest magnitude of one, and
// a chance in tenths of a percent.
const MAX_WHEEL_POOL = 32;
const MAX_ROLL_VALUE = 1e6;
const MAX_CHANCE = 1000;
const MAX_OPTION_ID = 0xffff;
const MAX_OPTION_VALUE = 0xffffffff;
// What a player reads for a bonus of the wheel is this long at most.
const MAX_WHEEL_LABEL_CHARS = 40;
// The marks' bounds: the minutes a way may take, a region id's word and a
// gid's dword.
const MAX_MARK_MINUTES = 100000;
const MAX_REGION_ID = 0xffff;
export const MAX_GID = 0xffffffff;

const WORKER_STAGES: readonly EmpireWorkerStage[] = [ "idle", "queued", "walking" ];
const ENDINGS: readonly EmpireEnding[] = [ "arrived", "robbed" ];
const MARK_STAGES: readonly EmpireMarkStage[] = [ "walking", "queued", "ferry" ];
const TONES: readonly EmpireTone[] = [ "", "good", "bad" ];
// An improve request names a track by its place here plus one.
export const TRACKS: readonly EmpireTrack[] = [ "SPEED", "PROFIT", "ARMOUR", "RECOVERY" ];

/*
================
DecodedOption, DecodedState

A 0x3FEE body before the lane completed it: an option's path and ferries
are absent when the body left them out, and no transport has its picture.
================
*/
type DecodedOption = Omit<EmpireOption, "path" | "ferries"> & {
	readonly path?: readonly number[];
	readonly ferries?: readonly number[];
};
type DecodedRoute = Omit<EmpireRoute, "options"> & { readonly options: readonly DecodedOption[]; };
export type DecodedState = Omit<EmpireState, "opened" | "sequence" | "routes"> & {
	readonly open: boolean;
	readonly routes: readonly DecodedRoute[];
};

/*
================
fail
================
*/
function fail(): never {
	throw new Error( "Invalid empire state" );
}

/*
================
cells

One object of the body.
================
*/
function cells( value: unknown ): Record<string, unknown> {
	if ( !value || typeof value !== "object" || Array.isArray( value ) ) fail();
	return value as Record<string, unknown>;
}

/*
================
rows

One list of the body inside its bound.
================
*/
function rows( value: unknown, limit: number ): unknown[] {
	if ( !Array.isArray( value ) || value.length > limit ) fail();
	return value;
}

/*
================
text

One text of the body inside its bound.
================
*/
function text( value: unknown, limit = MAX_NAME_CHARS ): string {
	if ( typeof value !== "string" || value.length > limit ) fail();
	return value;
}

/*
================
amount

One number of the body: finite, not negative, inside its bound. Gold and
minutes are shown whole.
================
*/
function amount( value: unknown, limit = MAX_AMOUNT ): number {
	if ( typeof value !== "number" || !Number.isFinite( value ) || value < 0 || value > limit ) fail();
	return Math.round( value );
}

/*
================
measure

One number of the body that keeps its fraction: finite and not negative.
A speed is one.
================
*/
function measure( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isFinite( value ) || value < 0 || value > MAX_AMOUNT ) fail();
	return value;
}

/*
================
whole

One whole number of the body between its bounds: an id, a size, a count.
================
*/
function whole( value: unknown, low: number, high: number ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < low || value > high ) fail();
	return value;
}

/*
================
distinct

Refuses a list that names one key twice.
================
*/
function distinct( keys: readonly (number | string)[] ) {
	if ( new Set( keys ).size !== keys.length ) fail();
}

/*
================
decodeTransport

The animal a worker leads. Its picture is the lane's to fill in.
================
*/
function decodeTransport( value: unknown ): EmpireTransport {
	const transport = cells( value );
	return {
		tier: whole( transport.tier, 0, MAX_BYTE ),
		name: text( transport.name ),
		icon: text( transport.icon ),
		picture: ""
	};
}

/*
================
decodeNextTransport

The animal a worker can move up to, or null when he leads the best one.
The server leaves a figure that is zero out, and resets when the worker's
upgrades stay with him: it is false then. Anything but a boolean there is
malformed.
================
*/
function decodeNextTransport( value: unknown ): EmpireNextTransport | null {
	if ( value === null || value === undefined ) return null;
	const next = cells( value ), resets = next.resets ?? false;
	if ( typeof resets !== "boolean" ) fail();
	return {
		...decodeTransport( value ),
		cost: amount( next.cost ?? 0 ),
		coins: whole( next.coins ?? 0, 0, MAX_COINS ),
		speed: measure( next.speed ?? 0 ),
		hp: amount( next.hp ?? 0 ),
		maxStars: whole( next.maxStars ?? 0, 0, MAX_STARS ),
		resets
	};
}

/*
================
decodeUpgrade

One track of a worker. A level never passes the track's last one. The
RECOVERY track's two figures are recovery rates and keep a rate's bound.
================
*/
function decodeUpgrade( value: unknown ): EmpireUpgrade {
	const upgrade = cells( value ), track = TRACKS.find( known => known === upgrade.track );
	if ( !track ) fail();
	const max = whole( upgrade.max, 0, MAX_LEVEL );
	const figure = ( cell: unknown ) => track === "RECOVERY" ? whole( cell, 0, MAX_RECOVERY_RATE ) : amount( cell );
	return {
		track,
		level: whole( upgrade.level, 0, max ),
		max,
		percent: figure( upgrade.percent ),
		nextCost: amount( upgrade.nextCost ),
		nextCoins: whole( upgrade.nextCoins ?? 0, 0, MAX_COINS ),
		nextPercent: figure( upgrade.nextPercent )
	};
}

/*
================
decodeJob

The caravan a worker leads now, or null when he leads none.
================
*/
function decodeJob( value: unknown ): EmpireJob | null {
	if ( value === null || value === undefined ) return null;
	const job = cells( value );
	return {
		to: text( job.to ),
		stars: whole( job.stars, 1, MAX_STARS ),
		minutes: amount( job.minutes ),
		payout: amount( job.payout )
	};
}

/*
================
decodeWorker

One worker of the account. A track is listed once. A server that knows no
recovery leaves the worker's out: it is 0 then. Where he stands may be left
out too: he then stands nowhere and can be sent from here.
================
*/
function decodeWorker( value: unknown ): EmpireWorker {
	const worker = cells( value ), state = WORKER_STAGES.find( stage => stage === worker.state );
	const here = worker.here ?? true;
	if ( !state || typeof here !== "boolean" ) fail();
	const upgrades = rows( worker.upgrades, MAX_UPGRADES ).map( decodeUpgrade );
	distinct( upgrades.map( upgrade => upgrade.track ) );
	return {
		id: whole( worker.id, 1, MAX_WORKER_ID ),
		number: whole( worker.number, 1, MAX_WORKER_NUMBER ),
		state,
		town: text( worker.town ?? "" ),
		here,
		speed: measure( worker.speed ),
		profit: amount( worker.profit ),
		hp: amount( worker.hp ),
		recovery: whole( worker.recovery ?? 0, 0, MAX_RECOVERY_RATE ),
		maxStars: whole( worker.maxStars, 0, MAX_STARS ),
		transport: decodeTransport( worker.transport ),
		nextTransport: decodeNextTransport( worker.nextTransport ),
		upgrades,
		job: decodeJob( worker.job )
	};
}

/*
================
decodeHire

The account's next worker and his price, or null when it has them all.
================
*/
function decodeHire( value: unknown ): EmpireHire | null {
	if ( value === null || value === undefined ) return null;
	const hire = cells( value );
	return { number: whole( hire.number, 1, MAX_WORKER_NUMBER ), cost: amount( hire.cost ) };
}

/*
================
decodePath

A route's places as triples of region id, x and z, or undefined when the
body leaves them out.
================
*/
function decodePath( value: unknown ): number[] | undefined {
	if ( value === undefined || value === null ) return undefined;
	const path = rows( value, MAX_PATH_NUMBERS );
	if ( path.length % PATH_STRIDE !== 0 ) fail();
	return path.map( ( entry, index ) =>
		index % PATH_STRIDE === 0 ?
			whole( entry, 0, MAX_REGION_ID ) :
			whole( entry, -MAX_PATH_OFFSET, MAX_PATH_OFFSET )
	);
}

/*
================
decodeFerries

The places of a path a ferry lands at, by their index: never the first
place, and only with the path they belong to.
================
*/
function decodeFerries( value: unknown, path: readonly number[] | undefined ): number[] | undefined {
	if ( value === undefined || value === null ) return path ? [] : undefined;
	if ( !path ) fail();
	const places = path.length / PATH_STRIDE;
	const ferries = rows( value, MAX_FERRIES ).map( entry => whole( entry, 1, Math.max( 1, places - 1 ) ) );
	if ( ferries.length && places < 2 ) fail();
	return ferries;
}

/*
================
decodeOption

One route to a town. A size is quoted once. A quote without a value is
worth its goods, and one without a selling factor sells at the normal
price.
================
*/
function decodeOption( value: unknown ): DecodedOption {
	const option = cells( value );
	const quotes: EmpireQuote[] = rows( option.quotes, MAX_QUOTES ).map( entry => {
		const quote = cells( entry );
		return {
			stars: whole( quote.stars, 1, MAX_STARS ),
			goods: amount( quote.goods ),
			fee: amount( quote.fee ),
			profit: amount( quote.profit ),
			value: amount( quote.value ?? quote.goods, MAX_GOLD ),
			sell: whole( quote.sell ?? EMPIRE_FACTOR_BASE, 1, MAX_SELL_FACTOR )
		};
	} );
	distinct( quotes.map( quote => quote.stars ) );
	const path = decodePath( option.path ), ferries = decodeFerries( option.ferries, path );
	return {
		variant: whole( option.variant, 0, MAX_BYTE ),
		name: text( option.name ),
		length: amount( option.length ),
		ferrySeconds: amount( option.ferrySeconds ),
		...(path && ferries ? { path, ferries } : {}),
		quotes
	};
}

/*
================
decodeRoute

One town a caravan can be sent to. A route is listed once.
================
*/
function decodeRoute( value: unknown ): DecodedRoute {
	const route = cells( value ), options = rows( route.options, MAX_OPTIONS ).map( decodeOption );
	distinct( options.map( option => option.variant ) );
	return { id: whole( route.id, 0, MAX_BYTE ), name: text( route.name ), options };
}

/*
================
decodeEnded

One ended caravan. What a robbed one lost is a negative amount.
================
*/
function decodeEnded( value: unknown ): EmpireEnded {
	const ended = cells( value ), state = ENDINGS.find( ending => ending === ended.state );
	const paid = ended.paid;
	if ( !state || typeof paid !== "number" || !Number.isFinite( paid ) || Math.abs( paid ) > MAX_AMOUNT ) fail();
	return {
		from: text( ended.from ),
		to: text( ended.to ),
		stars: whole( ended.stars, 1, MAX_STARS ),
		state,
		paid: Math.round( paid ),
		minutesAgo: amount( ended.minutesAgo )
	};
}

/*
================
decodeMarket

The market of the window's town, or null where the markets are off. Its
two lists may be null for empty; a town is listed once.
================
*/
function decodeMarket( value: unknown ): EmpireMarket | null {
	if ( value === null || value === undefined ) return null;
	const market = cells( value );
	const sells = rows( market.sells ?? [], MAX_ROUTES ).map( entry => {
		const sale = cells( entry );
		return {
			id: whole( sale.id, 0, MAX_BYTE ),
			name: text( sale.name ),
			factor: whole( sale.factor, 0, EMPIRE_FACTOR_BASE )
		};
	} );
	distinct( sells.map( sale => sale.id ) );
	return {
		buy: whole( market.buy, MIN_BUY_FACTOR, MAX_BUY_FACTOR ),
		stock: whole( market.stock, -MAX_STOCK_PERCENT, MAX_STOCK_PERCENT ),
		history: rows( market.history ?? [], MAX_PRICE_HOURS ).map( entry => whole( entry, 0, MAX_BUY_FACTOR ) ),
		sells
	};
}

/*
================
decodeWanted

The highest bounties on thieves, or null when the body names none.
================
*/
function decodeWanted( value: unknown ): EmpireBounty[] | null {
	if ( value === null || value === undefined ) return null;
	return rows( value, MAX_WANTED ).map( entry => {
		const bounty = cells( entry );
		return { name: text( bounty.name ), gold: amount( bounty.gold, MAX_GOLD ) };
	} );
}

/*
================
decodeField

The reader's field workers in the window's town, or null where there are
none to have. He never has more than the town allows. What the fields
produce has a name, and what the market buys now and pays for it are the
server's: a body that leaves one of the three out is malformed.
================
*/
function decodeField( value: unknown ): EmpireField | null {
	if ( value === null || value === undefined ) return null;
	const field = cells( value ), max = whole( field.max, 0, MAX_FIELD_WORKERS );
	const goods = text( field.goods );
	if ( !goods ) fail();
	return {
		workers: whole( field.workers, 0, max ),
		max,
		hireCost: amount( field.hireCost ?? 0, MAX_GOLD ),
		stored: amount( field.stored, MAX_GOLD ),
		capacity: amount( field.capacity, MAX_GOLD ),
		perHour: amount( field.perHour, MAX_GOLD ),
		room: amount( field.room, MAX_GOLD ),
		pay: amount( field.pay, MAX_GOLD ),
		goods,
		sells: whole( field.sells, 0, MAX_FIELD_SELLS ),
		gold: whole( field.gold, 0, MAX_GOLD )
	};
}

/*
================
decodeCoins

The account's purse of Empire coins, or null where there are none. How a
coin is earned is the server's to say: the stacks a coin takes (one at
least), those already counted, and the least bounty that earns one.
================
*/
function decodeCoins( value: unknown ): EmpireCoins | null {
	if ( value === null || value === undefined ) return null;
	const coins = cells( value );
	return {
		balance: whole( coins.balance, 0, MAX_COINS ),
		today: whole( coins.today, 0, MAX_COINS ),
		perDay: whole( coins.perDay, 0, MAX_COINS ),
		stacks: whole( coins.stacks, 0, MAX_COIN_STACKS ),
		perCoin: whole( coins.perCoin, 1, MAX_COIN_STACKS ),
		bountyMin: whole( coins.bountyMin, 0, MAX_GOLD )
	};
}

/*
================
decodeSuitStat

One value the job suit can be levelled in. Its unit is "" or "%" and
nothing else. What the next level costs and uses may be left out at the
last level: each is 0 or "" then.
================
*/
function decodeSuitStat( value: unknown ): EmpireSuitStat {
	const stat = cells( value ), unit = stat.unit;
	if ( unit !== "" && unit !== "%" ) fail();
	return {
		key: text( stat.key ),
		name: text( stat.name ),
		level: whole( stat.level, 0, MAX_SUIT_LEVEL ),
		max: whole( stat.max, 0, MAX_SUIT_LEVEL ),
		amount: whole( stat.amount, 0, MAX_SUIT_AMOUNT ),
		unit,
		nextCost: amount( stat.nextCost ?? 0, MAX_GOLD ),
		nextCoins: whole( stat.nextCoins ?? 0, 0, MAX_COINS ),
		failPercent: whole( stat.failPercent ?? 0, 0, MAX_PERCENT ),
		goods: text( stat.goods ?? "" ),
		units: whole( stat.units ?? 0, 0, MAX_SUIT_UNITS )
	};
}

/*
================
wheelWords

What a player reads for a bonus of the wheel: its label, which is never
empty, and its unit, "" or "%" and nothing else.
================
*/
function wheelWords( bonus: Record<string, unknown> ): { readonly label: string; readonly unit: "" | "%"; } {
	const label = text( bonus.label, MAX_WHEEL_LABEL_CHARS ), unit = bonus.unit;
	if ( !label || unit !== "" && unit !== "%" ) fail();
	return { label, unit };
}

/*
================
decodeSuitRoll

One bonus the wheel can bring. It has a name, its smallest magnitude is
one at least and never above its largest.
================
*/
function decodeSuitRoll( value: unknown ): EmpireSuitRoll {
	const roll = cells( value ), name = text( roll.name );
	if ( !name ) fail();
	const max = whole( roll.max, 1, MAX_ROLL_VALUE );
	return {
		id: whole( roll.id, 1, MAX_OPTION_ID ),
		name,
		...wheelWords( roll ),
		min: whole( roll.min, 1, max ),
		max,
		chance: whole( roll.chance, 0, MAX_CHANCE )
	};
}

/*
================
decodeWheelPrice

What one turn of the wheel costs. Both figures are always said.
================
*/
function decodeWheelPrice( value: unknown ): EmpireWheelPrice {
	const price = cells( value );
	return { cost: amount( price.cost, MAX_GOLD ), coins: whole( price.coins, 0, MAX_COINS ) };
}

/*
================
decodeSuitWheel

The wheel, or null on a server without one. An option is carried once.
What each of its three turns costs and what it can bring is always said:
a wheel without one of the prices or without its pool is malformed.
================
*/
function decodeSuitWheel( value: unknown ): EmpireSuitWheel | null {
	if ( value === null || value === undefined ) return null;
	const wheel = cells( value );
	const now = rows( wheel.now ?? [], MAX_WHEEL_BONUSES ).map( entry => {
		const bonus = cells( entry );
		return {
			id: whole( bonus.id, 1, MAX_OPTION_ID ),
			name: text( bonus.name ),
			...wheelWords( bonus ),
			value: whole( bonus.value, 0, MAX_OPTION_VALUE )
		};
	} );
	distinct( now.map( bonus => bonus.id ) );
	return {
		slots: whole( wheel.slots, 1, MAX_WHEEL_SLOTS ),
		add: decodeWheelPrice( wheel.add ),
		refresh: decodeWheelPrice( wheel.refresh ),
		reroll: decodeWheelPrice( wheel.reroll ),
		now,
		pool: rows( wheel.pool, MAX_WHEEL_POOL ).map( decodeSuitRoll )
	};
}

/*
================
decodeSuit

The suit levels and the wheel, or null where they are off. The slot is an
inventory slot's byte; a stat is listed once. A server that names no gold
line has none (0).
================
*/
function decodeSuit( value: unknown ): EmpireSuit | null {
	if ( value === null || value === undefined ) return null;
	const suit = cells( value ), stats = rows( suit.stats ?? [], MAX_SUIT_STATS ).map( decodeSuitStat );
	distinct( stats.map( stat => stat.key ) );
	return {
		item: text( suit.item ?? "" ),
		slot: whole( suit.slot ?? 0, 0, MAX_BYTE ),
		goldLine: whole( suit.goldLine ?? 0, 0, MAX_SUIT_LEVEL ),
		stats,
		wheel: decodeSuitWheel( suit.wheel )
	};
}

/*
================
decodeEmpireState

The window of a 0x3FEE body and whether the server opens it. The message
and its tone may be left out, and so may the two times of the recovery,
which are 0 then; a worker and a town are listed once. The market, the
bounties, the field workers, the coins and the suit are null when the body
leaves them out.
================
*/
export function decodeEmpireState( payload: Uint8Array ): DecodedState {
	if ( payload.length > MAX_BODY_BYTES ) throw new Error( "Empire state exceeds its limit" );
	const body = cells( JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) ) );
	const tone = TONES.find( known => known === (body.tone ?? "") );
	if ( body.version !== STATE_VERSION || typeof body.open !== "boolean" || tone === undefined ) fail();
	const workers = rows( body.workers, MAX_WORKERS ).map( decodeWorker );
	distinct( workers.map( worker => worker.id ) );
	const routes = rows( body.routes, MAX_ROUTES ).map( decodeRoute );
	distinct( routes.map( route => route.id ) );
	return {
		open: body.open,
		town: text( body.town ),
		message: text( body.message ?? "", MAX_MESSAGE_CHARS ),
		tone,
		recoverySeconds: whole( body.recoverySeconds ?? 0, 0, MAX_RECOVERY_SECONDS ),
		recoveryDelay: whole( body.recoveryDelay ?? 0, 0, MAX_RECOVERY_SECONDS ),
		workers,
		hire: decodeHire( body.hire ),
		routes,
		history: rows( body.history, MAX_HISTORY ).map( decodeEnded ),
		market: decodeMarket( body.market ),
		wanted: decodeWanted( body.wanted ),
		field: decodeField( body.field ),
		coins: decodeCoins( body.coins ),
		suit: decodeSuit( body.suit )
	};
}

/*
================
place

One coordinate of a mark: finite, kept as sent.
================
*/
function place( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isFinite( value ) ) fail();
	return value;
}

/*
================
decodeEmpireMarks

The player's caravans under way of a 0x3FEF body. A caravan whose worker
is left out has worker 0: the server did not say.
================
*/
export function decodeEmpireMarks( payload: Uint8Array ): EmpireMark[] {
	if ( payload.length > MAX_BODY_BYTES ) throw new Error( "Empire marks exceed their limit" );
	const body = cells( JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) ) );
	if ( body.version !== MARKS_VERSION ) fail();
	return rows( body.caravans, MAX_CARAVANS ).map( ( value ): EmpireMark => {
		const caravan = cells( value ), state = MARK_STAGES.find( stage => stage === caravan.state );
		if ( !state ) fail();
		return {
			id: whole( caravan.id, 1, MAX_AMOUNT ),
			worker: whole( caravan.worker ?? 0, 0, MAX_WORKER_NUMBER ),
			to: text( caravan.to ),
			state,
			regionId: whole( caravan.regionId, 0, MAX_REGION_ID ),
			x: place( caravan.x ),
			z: place( caravan.z ),
			minutes: amount( caravan.minutes, MAX_MARK_MINUTES )
		};
	} );
}
