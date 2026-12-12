/*
===========================================================================

empire.ts - the Empire window as the worker publishes it

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). At an Empire NPC the
server opens a window (0x3FEE) in which the player sees the workers of his
account, hires and improves them, and sends one with a trader caravan to
another town on a route he picks; the worker publishes what the server
said and the UI draws the window from it and nothing else (empire-hud.ts).
Absent on a shard without the Empire and whenever the window is shut.

The board that opens the window and the caravans on the road are told
from every other NPC and monster by their reference's codename, here and
nowhere else (empireRole). To a player with caravans of his own the
server also sends where they are (0x3FEF); the worker publishes that as
EmpireMarks for the world map and the status list.

===========================================================================
*/

// What the window asks the server (0x7FEE): the byte each request starts with.
export const EMPIRE_SEND = 1;
export const EMPIRE_REFRESH = 2;
export const EMPIRE_CLOSE = 3;
// The worker's own request, sent when the player activates a board: open
// the window of that board (then the board's gid).
export const EMPIRE_OPEN = 4;
export const EMPIRE_HIRE = 5;
export const EMPIRE_IMPROVE = 6;
// The field workers of the window's town: hire the next one, sell what is
// in their store to the town's market.
export const EMPIRE_HIRE_FIELD = 7;
export const EMPIRE_HARVEST = 8;
// The job suit in the player's inventory: one attempt at the next level of
// a stat (then the stat's place in the window's list).
export const EMPIRE_SUIT_LEVEL = 9;
// The wheel's three turns on that suit, in the order the window offers
// them. add puts one more random bonus on the suit, as many as it has room
// for at most, and the first one takes the Str or Int the suit came with
// off it; refresh keeps which bonuses the suit carries and rolls only their
// values anew; reroll puts as many new random bonuses in the place of those
// it carries.
export const EMPIRE_WHEEL_TURNS = [ "add", "refresh", "reroll" ] as const;
export type EmpireWheelTurn = typeof EMPIRE_WHEEL_TURNS[number];
// The byte each turn's request is.
export const EMPIRE_WHEEL_OPERATIONS = { add: 10, refresh: 11, reroll: 12 } as const;
export type EmpireWheelOperation = typeof EMPIRE_WHEEL_OPERATIONS[EmpireWheelTurn];

// S->C: one inventory item changed at the board. u8 the inventory slot,
// then the item's body as an alchemy result carries it. The inventory's
// lane replaces the item at that slot (inventory.ts).
export const OP_EMPIRE_ITEM = 0x3ff1;

// What an improve request names: the worker's transport, or one of its
// four tracks by its place in the order of EmpireTrack plus one.
export const EMPIRE_IMPROVE_TRANSPORT = 0;
export type EmpireImprovement = 0 | 1 | 2 | 3 | 4;

// A board's reference codename starts with the first, the body of every
// caravan transport (donkey, horse, camel, ox ...) with the second; the
// server refuses a transport row without it (openEmpire). A body is named
// for its owner (the server's empireBodyName).
export const EMPIRE_BOARD_PREFIX = "NPC_SR_CLASSIC_EMPIRE_";
export const EMPIRE_CARAVAN_PREFIX = "MOB_SR_CLASSIC_EMPIRE_";
export const EMPIRE_CARAVAN_NAME = "Caravan by ";

// What an entity is to the Empire (EntityState.empire).
export type EmpireRole = "board" | "caravan";

/*
================
empireRole

What a reference row is to the Empire, by its kind and codename: the
board NPC of a town, a caravan's body, or nothing.
================
*/
export function empireRole( kind: string, codename: string | undefined ): EmpireRole | undefined {
	if ( kind === "npc" && codename?.startsWith( EMPIRE_BOARD_PREFIX ) ) return "board";
	if ( kind === "monster" && codename?.startsWith( EMPIRE_CARAVAN_PREFIX ) ) return "caravan";
	return undefined;
}

// While the window is open its lists are asked for again this often.
export const EMPIRE_REFRESH_MS = 5000;

// The colour of the server's line: "" is plain.
export type EmpireTone = "" | "good" | "bad";

// What a worker does: nothing, waiting at the board for a free place on
// the road, or leading a caravan.
export type EmpireWorkerStage = "idle" | "queued" | "walking";

/*
================
empireWorkerOnRoad

Whether a worker has a running caravan: he waits with it for a place on
the road or leads it. The server improves no such worker (his transport
and his four tracks) until the caravan has ended, so the lane asks for no
improvement of one and the window greys the buttons that would.
================
*/
export function empireWorkerOnRoad( worker: { readonly state: EmpireWorkerStage; } ): boolean {
	return worker.state !== "idle";
}

// The four things a worker can be trained in. An improve request names
// a track by its place in this list plus one.
export type EmpireTrack = "SPEED" | "PROFIT" | "ARMOUR" | "RECOVERY";

// How an ended caravan ended.
export type EmpireEnding = "arrived" | "robbed";

/*
================
EmpireTransport

The animal a worker leads. icon is the codename of the item whose picture
stands for it; picture is that item's icon as the item references name it,
or "" when the client knows no such item.
================
*/
export interface EmpireTransport {
	readonly tier: number;
	readonly name: string;
	readonly icon: string;
	readonly picture: string;
}

/*
================
EmpireNextTransport

The animal a worker can move up to: its price, and the speed, hit points
and largest load the worker would have with it.

An upgrade belongs to the animal: resets says that the worker's tracks
start at level 0 again with this one. speed and hp are then the animal's
own, without an upgrade, and may be lower than the worker's figures now.

coins is what it costs in Empire coins beside the gold, 0 for gold alone.
================
*/
export interface EmpireNextTransport extends EmpireTransport {
	readonly cost: number;
	readonly coins: number;
	readonly speed: number;
	readonly hp: number;
	readonly maxStars: number;
	readonly resets: boolean;
}

/*
================
EmpireUpgrade

One track of a worker: its level, what it gives now in percent, and the
price and gain of the next level. nextCost is zero at the last level;
nextCoins is what that level costs in Empire coins beside the gold, 0 for
gold alone.

The RECOVERY track's two figures are no percentages of a bonus: each is
the whole rate at that level in a worker's own unit (EmpireWorker
recovery), tenths of a percent of the caravan's HP per recovery step.
================
*/
export interface EmpireUpgrade {
	readonly track: EmpireTrack;
	readonly level: number;
	readonly max: number;
	readonly percent: number;
	readonly nextCost: number;
	readonly nextCoins: number;
	readonly nextPercent: number;
}

/*
================
EmpireJob

The caravan a worker leads now: where to, its size, the minutes left and
what it pays.
================
*/
export interface EmpireJob {
	readonly to: string;
	readonly stars: number;
	readonly minutes: number;
	readonly payout: number;
}

/*
================
EmpireWorker

One worker of the account. speed is his caravan's in world units a second,
profit his bonus on a load's profit in percent, hp his caravan's hit
points and maxStars the largest load his transport carries, all with his
upgrades counted in. recovery is what his caravan gets back per recovery
step when it is left alone, in tenths of a percent of its hit points: 10
is 1.0 %.

town names where he stands with his transport, "" for nowhere yet, and
here says whether that is the window's town: only from there can he be
sent. A server that says neither leaves him sendable from every board.
================
*/
export interface EmpireWorker {
	readonly id: number;
	readonly number: number;
	readonly state: EmpireWorkerStage;
	readonly town: string;
	readonly here: boolean;
	readonly speed: number;
	readonly profit: number;
	readonly hp: number;
	readonly recovery: number;
	readonly maxStars: number;
	readonly transport: EmpireTransport;
	readonly nextTransport: EmpireNextTransport | null;
	readonly upgrades: readonly EmpireUpgrade[];
	readonly job: EmpireJob | null;
}

/*
================
EmpireHire

The account's next worker and his price.
================
*/
export interface EmpireHire {
	readonly number: number;
	readonly cost: number;
}

/*
================
EmpireQuote

What a load of one size costs and pays on a route: what its goods cost
here now, the trader's fee, and what it pays over the goods' normal price
before the worker's bonus. value is that normal price and sell what the
destination pays for the goods now, in tenths of a percent of it. A server
without markets says neither: value is then goods and sell 1000.
================
*/
export interface EmpireQuote {
	readonly stars: number;
	readonly goods: number;
	readonly fee: number;
	readonly profit: number;
	readonly value: number;
	readonly sell: number;
}

/*
================
EmpireOption

One prepared route to a town. length is what is walked, in world units,
ferrySeconds the time its ferries take. path is the route's places as
triples of region id, x and z (an entity's coordinates), empty while the
client was not sent them; ferries names the places a ferry lands at, by
their index in the path.
================
*/
export interface EmpireOption {
	readonly variant: number;
	readonly name: string;
	readonly length: number;
	readonly ferrySeconds: number;
	readonly path: readonly number[];
	readonly ferries: readonly number[];
	readonly quotes: readonly EmpireQuote[];
}

/*
================
EmpireRoute

One town a caravan can be sent to from here and the routes that lead
there.
================
*/
export interface EmpireRoute {
	readonly id: number;
	readonly name: string;
	readonly options: readonly EmpireOption[];
}

/*
================
EmpireEnded

An ended caravan of the account. paid is what an arrival paid; a robbed
one names what was lost with it as a negative amount.
================
*/
export interface EmpireEnded {
	readonly from: string;
	readonly to: string;
	readonly stars: number;
	readonly state: EmpireEnding;
	readonly paid: number;
	readonly minutesAgo: number;
}

/*
================
EmpireRecovery

How every caravan recovers: recoverySeconds is the length of one recovery
step, recoveryDelay the seconds a caravan must go without damage before
the steps start. Both are 0 from a server that knows no recovery.
================
*/
export interface EmpireRecovery {
	readonly recoverySeconds: number;
	readonly recoveryDelay: number;
}

// A price factor's whole: the wire names a factor in tenths of a percent
// of the normal price.
export const EMPIRE_FACTOR_BASE = 1000;

/*
================
EmpireSale

What another town pays for this town's goods now: the town as a route
names it, and the factor in tenths of a percent of the normal price.
================
*/
export interface EmpireSale {
	readonly id: number;
	readonly name: string;
	readonly factor: number;
}

/*
================
EmpireMarket

The market of the window's town. buy is what it asks for its own goods
now, in tenths of a percent of the normal price, and stock what it holds
of them in percent of the normal stock (it may pass 100 and fall below
0). history is the buying factor at the start of each of the last hours,
oldest first, and sells what every other town pays for this town's goods
now.
================
*/
export interface EmpireMarket {
	readonly buy: number;
	readonly stock: number;
	readonly history: readonly number[];
	readonly sells: readonly EmpireSale[];
}

/*
================
EmpireBounty

A thief and the gold on his head.
================
*/
export interface EmpireBounty {
	readonly name: string;
	readonly gold: number;
}

/*
================
EmpireField

The reader's field workers in the window's town. They never leave it:
they produce its goods into their store, perHour pieces an hour up to
capacity, and the owner sells what is in store to the town's market at the
board. The market has room for room pieces now and pays pay gold for each.
hireCost is the next field worker's price, 0 when there is none to hire.

goods names what the fields produce ("Jangan trade goods"). sells is how
many of the stored pieces the market buys right now and gold what it pays
for them; both are the server's figures and the window works out neither.
================
*/
export interface EmpireField {
	readonly workers: number;
	readonly max: number;
	readonly hireCost: number;
	readonly stored: number;
	readonly capacity: number;
	readonly perHour: number;
	readonly room: number;
	readonly pay: number;
	readonly goods: string;
	readonly sells: number;
	readonly gold: number;
}

/*
================
EmpireCoins

The account's purse of Empire coins: what it holds, how many it earned
today and how many a day can bring. Coins are earned by the player's own
job play and pay, beside gold, for the high steps of a worker.

A coin takes perCoin full stacks of goods sold, and stacks of them are
already counted towards the next one. bountyMin is the least bounty that
earns a hunter a coin, 0 when every collected bounty does.
================
*/
export interface EmpireCoins {
	readonly balance: number;
	readonly today: number;
	readonly perDay: number;
	readonly stacks: number;
	readonly perCoin: number;
	readonly bountyMin: number;
}

/*
================
EmpireSuitStat

One value the job suit can be levelled in. name is what the window calls
it; amount is what one level gives, in hundredths (50 is 0.5), and unit
what that is counted in: "" for points, "%" for percent. The next
level costs nextCost gold, which already holds the price of the goods it
uses, and nextCoins Empire coins, 0 for gold alone; an attempt at it fails
failPercent times in a hundred, 0 for never. goods names the town whose
trade goods the level uses and units how many, "" and 0 for none. All four
are 0 and "" at the last level.
================
*/
export interface EmpireSuitStat {
	readonly key: string;
	readonly name: string;
	readonly level: number;
	readonly max: number;
	readonly amount: number;
	readonly unit: "" | "%";
	readonly nextCost: number;
	readonly nextCoins: number;
	readonly failPercent: number;
	readonly goods: string;
	readonly units: number;
}

/*
================
EmpireSuitBonus

A bonus the suit carries from the wheel: the magic
option's id, its codename and its magnitude. label is what a player reads
for it ("Str", "Movement speed"), the server's words, and unit what its
magnitude is counted in: "" for points, "%" for percent. The window shows
the label and never the codename.
================
*/
export interface EmpireSuitBonus {
	readonly id: number;
	readonly name: string;
	readonly label: string;
	readonly unit: "" | "%";
	readonly value: number;
}

/*
================
EmpireSuitRoll

A bonus the wheel can put on the suit: the magic option's id, its
codename, the smallest and the largest magnitude the wheel gives it, and
its chance at each pick in tenths of a percent: 200 is 20.0 %. label and
unit are a carried bonus's (EmpireSuitBonus).
================
*/
export interface EmpireSuitRoll {
	readonly id: number;
	readonly name: string;
	readonly label: string;
	readonly unit: "" | "%";
	readonly min: number;
	readonly max: number;
	readonly chance: number;
}

/*
================
EmpireWheelPrice

What one turn of the wheel costs: cost gold and coins Empire coins, 0 for
gold alone.
================
*/
export interface EmpireWheelPrice {
	readonly cost: number;
	readonly coins: number;
}

/*
================
EmpireSuitWheel

The wheel: a suit carries slots bonuses of it at most, and add, refresh
and reroll are what each of its three turns costs (EmpireWheelTurn). now
are the bonuses the suit carries, and pool is everything the wheel can
bring.
================
*/
export interface EmpireSuitWheel extends Readonly<Record<EmpireWheelTurn, EmpireWheelPrice>> {
	readonly slots: number;
	readonly now: readonly EmpireSuitBonus[];
	readonly pool: readonly EmpireSuitRoll[];
}

/*
================
empireWheelTurnOpen

Whether the wheel offers a turn on the suit as it is: one more bonus while
a slot is free, new values or new bonuses once it carries one. The server
refuses the others, so the lane asks for none and the window greys them.
================
*/
export function empireWheelTurnOpen( wheel: Pick<EmpireSuitWheel, "slots" | "now">, turn: EmpireWheelTurn ): boolean {
	return turn === "add" ? wheel.now.length < wheel.slots : wheel.now.length > 0;
}

/*
================
EmpireSuit

The suit levels and the wheel (server SRO_SR_CLASSIC_EMPIRE_SUIT). item is
the codename of the job suit in the player's inventory the board works on,
"" when he carries none there, and slot its inventory slot. stats are in
the server's order: a level request names a stat by its place. wheel is
null on a server without a wheel.
================
*/
export interface EmpireSuit {
	readonly item: string;
	readonly slot: number;
	// The server's gold line: levels up to it cost gold only, 0 for none.
	readonly goldLine: number;
	readonly stats: readonly EmpireSuitStat[];
	readonly wheel: EmpireSuitWheel | null;
}

/*
================
EmpireState

The open window. opened counts the times the server opened it, so the UI
tells a new visit from a refresh of the same one; sequence counts every
state. history is newest first.

market is null where the towns' markets are off, and field where the
reader can have no field workers. wanted are the highest bounties on
thieves, highest first; null from a server that knows no bounties, an
empty list while nobody has one on his head. coins is null where the
Empire has no coins: nothing is said of coins then. suit is null where the
suit levels are off: the window has no Suit tab then.
================
*/
export interface EmpireState extends EmpireRecovery {
	readonly town: string;
	readonly message: string;
	readonly tone: EmpireTone;
	readonly workers: readonly EmpireWorker[];
	readonly hire: EmpireHire | null;
	readonly routes: readonly EmpireRoute[];
	readonly history: readonly EmpireEnded[];
	readonly market: EmpireMarket | null;
	readonly wanted: readonly EmpireBounty[] | null;
	readonly field: EmpireField | null;
	readonly coins: EmpireCoins | null;
	readonly suit: EmpireSuit | null;
	readonly opened: number;
	readonly sequence: number;
}

// Where one of the player's own caravans is: on the road, waiting at its
// town's board for a free place on the road, or on a ferry.
export type EmpireMarkStage = "walking" | "queued" | "ferry";

/*
================
EmpireMark

One of the player's own caravans and its place: a region and the position
inside it, as an entity's. A queued caravan stands at its town's board, a
caravan on a ferry at the bank it left. worker is the number of the worker
who leads it, 0 when the server did not say.
================
*/
export interface EmpireMark {
	readonly id: number;
	readonly worker: number;
	readonly to: string;
	readonly state: EmpireMarkStage;
	readonly regionId: number;
	readonly x: number;
	readonly z: number;
	readonly minutes: number;
}

/*
================
EmpireMarks

The player's caravans that are under way; sequence counts every list the
server sent. Absent while he has none.
================
*/
export interface EmpireMarks {
	readonly caravans: readonly EmpireMark[];
	readonly sequence: number;
}

/*
================
EmpireCommand

What the window asks the worker to send: a caravan of a size with a worker
on a route to a town, the next worker, an improvement of a worker, the
town's next field worker, the sale of the fields' store, one attempt at the
next level of a stat of the job suit, one of the wheel's three turns, the
lists again, or the word that the window was closed.
================
*/
export type EmpireCommand =
	| {
		readonly kind: "empire";
		readonly operation: typeof EMPIRE_SEND;
		readonly town: number;
		readonly stars: number;
		readonly variant: number;
		readonly worker: number;
	}
	| {
		readonly kind: "empire";
		readonly operation: typeof EMPIRE_IMPROVE;
		readonly worker: number;
		readonly what: EmpireImprovement;
	}
	| {
		readonly kind: "empire";
		readonly operation: typeof EMPIRE_SUIT_LEVEL;
		readonly stat: number;
	}
	| {
		readonly kind: "empire";
		readonly operation:
			| EmpireWheelOperation
			| typeof EMPIRE_REFRESH
			| typeof EMPIRE_CLOSE
			| typeof EMPIRE_HIRE
			| typeof EMPIRE_HIRE_FIELD
			| typeof EMPIRE_HARVEST;
	};
