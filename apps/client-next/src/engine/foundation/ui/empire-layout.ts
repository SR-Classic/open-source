/*
===========================================================================

empire-layout.ts - the words and figures of the Empire's displays

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The pure questions
the display asks of what the worker publishes (contracts/empire.ts): the
two figures the window works out itself, how an amount, a time and a
worker's status are written, what a worker's figures, an upgrade's row, the
next transport's offer and a caravan's quote say, the tooltip of a worker's
next step (the next level of a track, the next transport), and, of the
player's caravans under way (EmpireMarks), which the world map marks under
what words and the lines of the status list. The Empire HUD (empire-hud.ts)
and the world map (world-map.ts) draw from these and nothing else.

The words are the game's own: a caravan's life is its HP, and a movement
speed is written in tenths with the unit ms, so the wire's 34 reads
"3.4 ms". What a caravan recovers is written as a percentage of its HP
with one decimal place and the length of a recovery step, so the wire's
10 with a step of five seconds reads "1.0% every 5 s".

The two figures are the server's own rules (apps/server, empire/wire.go);
it works both out again when the choice is made:

	travel seconds = length / worker speed + ferry seconds
	payout         = floor( (value + floor( profit * (100 + worker profit)
	                 / 100 )) * sell / 1000 )

value is a load's normal price and sell what the destination pays for it
now, in tenths of a percent. Where the towns' markets are off, value is
what the goods cost and sell 1000, and the payout is the goods' price and
the profit with the worker's bonus, as it always was. Where they are on
the payout is an estimate until the caravan arrives, and the window says
so.

Every text is written out in full.

===========================================================================
*/
import {
	EMPIRE_FACTOR_BASE,
	type EmpireCoins,
	type EmpireEnded,
	type EmpireMark,
	type EmpireMarks,
	type EmpireOption,
	type EmpireQuote,
	type EmpireRecovery,
	type EmpireTrack,
	type EmpireUpgrade,
	type EmpireWorker
} from "@/engine/contracts/empire";
import type { TooltipRow } from "@/engine/foundation/ui/tooltip-rows";

// The sign of a caravan on the world map: the game's own sign of an animal
// on the minimap, which a transport wears there.
export const EMPIRE_CARAVAN_SIGN = "/assets/images/Media_extracted/interface/minimap/mm_sign_animal.png";

// The status list's place and line pitch: the screen's left edge, right
// under the Battleground feed's six lines (kill-feed.ts: left 14, top 210,
// pitch 18), above the chat.
export const EMPIRE_STATUS_LEFT = 14;
export const EMPIRE_STATUS_TOP = 326;
export const EMPIRE_STATUS_PITCH = 18;
// The caravans listed before the rest is summed up in one line.
export const EMPIRE_STATUS_LINES = 5;

export const EMPIRE_ROBBERY_LINE = "If thieves rob the caravan, the goods and the fee are lost.";
// Said under a quote where the towns' markets move the prices.
export const EMPIRE_MOVING_LINE = "Prices move: the payout is fixed when the caravan arrives.";

const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;
const MINUTES_PER_DAY = 1440;
// An ended caravan's age is written in minutes up to two hours and in
// hours up to two days.
const HISTORY_MINUTES_LIMIT = 120;
const HISTORY_HOURS_LIMIT = 2880;
// The wire's speed is in tenths of what the game writes.
const SPEED_UNIT = 10;
// The wire's recovery rate is in tenths of a percent, so in thousandths
// of the HP.
const RECOVERY_UNIT = 10;
const RECOVERY_WHOLE = 1000;
// A tooltip's rows are white, and an empty row stands before the price, as
// in an item's tooltip at a shop (commerce-tooltip.ts).
const TIP_COLOR = 0xffffffff;
const TIP_GAP = { value: " ", color: 0 } as const;
// A tooltip's warning is amber, as the window's own warnings are.
const TIP_WARN_COLOR = 0xffffb43c;

// An upgrade belongs to the animal: what the next transport's tooltip and,
// in few words, its panel say when the worker's tracks start again with it.
export const EMPIRE_RESET_LINE = "Upgrades start again at level 0 with a new animal.";
export const EMPIRE_RESET_BRIEF = "Upgrades start anew";

// A worker with a running caravan is not improved (contracts/empire.ts
// empireWorkerOnRoad): the tooltip of a greyed improve button, and the
// line over his upgrades.
export const EMPIRE_ON_ROAD_TIP = "On the road. This worker can be improved once its caravan has arrived.";
export const EMPIRE_UPGRADES_WAIT_LINE = "Upgrades wait until the caravan has arrived.";

/*
================
trackWords

A track's name and what its percent is a percent of.
================
*/
function trackWords( track: EmpireTrack ): { readonly name: string; readonly gain: string; } {
	if ( track === "SPEED" ) return { name: "Speed", gain: "speed" };
	if ( track === "PROFIT" ) return { name: "Profit", gain: "profit" };
	if ( track === "RECOVERY" ) return { name: "Recovery", gain: "HP" };
	return { name: "Armour", gain: "HP" };
}

/*
================
empireGold

An amount with thousands separators: 1,234,567.
================
*/
export function empireGold( value: number ): string {
	return value.toLocaleString( "en-US" );
}

/*
================
empireCoinsDue

What a step costs in Empire coins: the server's figure where the Empire
has coins, and nothing where it has none, so that nothing is said of
coins there.
================
*/
export function empireCoinsDue( purse: EmpireCoins | null | undefined, coins: number ): number {
	return purse ? coins : 0;
}

/*
================
empireAffordable

Whether the purse holds the coins a step costs. The gold is the server's
to check: the window does not know what the player carries.
================
*/
export function empireAffordable( purse: EmpireCoins | null | undefined, coins: number ): boolean {
	return empireCoinsDue( purse, coins ) <= (purse?.balance ?? 0);
}

/*
================
empirePrice

A price as it is written: "3,000,000 gold", and with coins beside the
gold "3,000,000 gold + 2 coins".
================
*/
export function empirePrice( gold: number, coins = 0 ): string {
	return empireGold( gold ) + " gold" +
		(coins > 0 ? " + " + empireGold( coins ) + (coins === 1 ? " coin" : " coins") : "");
}

/*
================
empireNote

A tooltip that explains and offers nothing: its title and its sentences,
one row each.
================
*/
export function empireNote( heading: string, lines: readonly string[] ): TooltipRow[] {
	return [
		{ value: heading, color: TIP_COLOR, heading: true },
		...lines.map( value => ({ value, color: TIP_COLOR }) )
	];
}

/*
================
empirePurseLine

The purse in one line: what it holds, how many coins the day brought and
how far the next one is: "Empire coins: 12   (2 of 5 earned today, next
coin: 3 / 5 stacks)". On a day that brought all its coins nothing counts
towards a next one: "Empire coins: 12   (5 of 5 earned today)".
================
*/
export function empirePurseLine( purse: EmpireCoins ): string {
	const earned = empireGold( purse.today ) + " of " + empireGold( purse.perDay ) + " earned today";
	const next = purse.today >= purse.perDay ?
		"" :
		", next coin: " + empireGold( purse.stacks ) + " / " + empireGold( purse.perCoin ) +
		(purse.perCoin === 1 ? " stack" : " stacks");
	return "Empire coins: " + empireGold( purse.balance ) + "   (" + earned + next + ")";
}

/*
================
empirePurseTooltip

The tooltip of the purse: how Empire coins are earned, with the server's
numbers: the coins of a day, the full stacks a coin takes and the least
bounty that earns one. Each sentence is one row; the game's tooltip wraps
it.
================
*/
export function empirePurseTooltip( purse: EmpireCoins ): TooltipRow[] {
	const every = purse.perCoin === 1 ? "every full stack" : "every " + empireGold( purse.perCoin ) + " full stacks";
	const bounty = purse.bountyMin > 0 ?
		"a collected bounty of at least " + empireGold( purse.bountyMin ) + " gold." :
		"every collected bounty.";
	return empireNote( "Empire coins", [
		"Earned by your own job play, up to " + empireGold( purse.perDay ) + " a day:",
		"- Trader: 1 coin for " + every + " of trade goods you sell at a profit.",
		"- Thief: 1 coin for " + every + " of stolen goods you sell.",
		"- Hunter: the stacks of a trader you escort count for you too, and 1 coin for " + bounty,
		"A stack sold in parts does not count. Coins cannot be traded."
	] );
}

/*
================
empireShortOfCoins

The warning of a step the purse does not pay for: "Needs 2 Empire coins.
You hold 1.". Undefined when it does.
================
*/
export function empireShortOfCoins( purse: EmpireCoins | null | undefined, coins: number ): string | undefined {
	if ( empireAffordable( purse, coins ) ) return undefined;
	return "Needs " + empireGold( coins ) + (coins === 1 ? " Empire coin" : " Empire coins") + ". You hold " +
		empireGold( purse?.balance ?? 0 ) + ".";
}

/*
================
empireSpeed

A movement speed as the game writes it: the wire's value in tenths, always
with one decimal place and the unit: 34 is "3.4 ms", 40 is "4.0 ms".
================
*/
export function empireSpeed( value: number ): string {
	return (Math.round( value ) / SPEED_UNIT).toLocaleString( "en-US", {
		minimumFractionDigits: 1,
		maximumFractionDigits: 1
	} ) + " ms";
}

/*
================
empireRecoveryRate

A recovery rate as a percentage of the HP: the wire's value in tenths,
always with one decimal place: 10 is "1.0%", 15 is "1.5%".
================
*/
export function empireRecoveryRate( value: number ): string {
	return (Math.round( value ) / RECOVERY_UNIT).toLocaleString( "en-US", {
		minimumFractionDigits: 1,
		maximumFractionDigits: 1
	} ) + "%";
}

/*
================
everyStep

How often a recovery step comes, as the words after a rate: " every 5 s".
Empty when the server did not say.
================
*/
function everyStep( recovery: EmpireRecovery ): string {
	return recovery.recoverySeconds > 0 ? " every " + recovery.recoverySeconds + " s" : "";
}

/*
================
empireStars
================
*/
export function empireStars( stars: number ): string {
	return stars + (stars === 1 ? " star" : " stars");
}

/*
================
empireMinutes

A time in minutes as it is written: "about 9 min", "less than 1 min".
================
*/
export function empireMinutes( minutes: number ): string {
	return minutes < 1 ? "less than 1 min" : "about " + Math.round( minutes ) + " min";
}

/*
================
empireTravelSeconds

How long a worker's caravan is under way on a route: the walked length at
his speed, and the ferries' time. A worker without a speed walks nowhere;
only the ferries count then.
================
*/
export function empireTravelSeconds(
	option: Pick<EmpireOption, "length" | "ferrySeconds">,
	worker: Pick<EmpireWorker, "speed">
): number {
	return (worker.speed > 0 ? option.length / worker.speed : 0) + option.ferrySeconds;
}

/*
================
empireTravelTime

That time as it is written.
================
*/
export function empireTravelTime(
	option: Pick<EmpireOption, "length" | "ferrySeconds">,
	worker: Pick<EmpireWorker, "speed">
): string {
	return empireMinutes( empireTravelSeconds( option, worker ) / SECONDS_PER_MINUTE );
}

/*
================
empireFactor

A price factor as a percentage: the wire's tenths of a percent, with a
decimal place only when it has one: 1120 is "112%", 935 is "93.5%".
================
*/
export function empireFactor( factor: number ): string {
	return (factor / 10).toLocaleString( "en-US", { maximumFractionDigits: 1 } ) + "%";
}

/*
================
empirePayout

What a load pays when a worker brings it in: its normal price and its
profit with the worker's bonus, at what the destination pays now. Worked
out in two parts, the whole thousands and the rest, so that the largest
amounts stay exact.
================
*/
export function empirePayout(
	quote: Pick<EmpireQuote, "value" | "profit" | "sell">,
	worker: Pick<EmpireWorker, "profit">
): number {
	const full = quote.value + Math.floor( quote.profit * (100 + worker.profit) / 100 );
	const rest = full % EMPIRE_FACTOR_BASE;
	return (full - rest) / EMPIRE_FACTOR_BASE * quote.sell + Math.floor( rest * quote.sell / EMPIRE_FACTOR_BASE );
}

/*
================
empireQuoteLines

The chosen caravan written out, one fact to a line. Where the towns'
markets move the prices (moving), the payout is an expected one, and a
sentence says that it is fixed on arrival.
================
*/
export function empireQuoteLines(
	option: EmpireOption,
	quote: EmpireQuote,
	worker: EmpireWorker,
	moving = false
): string[] {
	const payout = empireGold( empirePayout( quote, worker ) ) + " gold";
	return [
		"Goods: " + empireGold( quote.goods ) + " gold",
		"Fee: " + empireGold( quote.fee ) + " gold",
		"Travel time: " + empireTravelTime( option, worker ),
		...(moving ? [ "Expected payout: " + payout, EMPIRE_MOVING_LINE ] : [ "Payout on arrival: " + payout ]),
		EMPIRE_ROBBERY_LINE
	];
}

/*
================
empireWorkerAway

Whether an idle worker stands in another town than the window's: he can
be improved here, but only sent from there.
================
*/
export function empireWorkerAway( worker: Pick<EmpireWorker, "state" | "here"> ): boolean {
	return worker.state === "idle" && !worker.here;
}

/*
================
empireWorkerTown

The town a worker stands in, as a sentence names it.
================
*/
function empireWorkerTown( worker: Pick<EmpireWorker, "town"> ): string {
	return worker.town || "another town";
}

/*
================
EmpireStatus

A worker's status in one sentence and the tone it is written in: good
for a worker that can be sent, warn for one that waits, plain on the road.
================
*/
export interface EmpireStatus {
	readonly text: string;
	readonly tone: "" | "good" | "warn";
}

/*
================
empireWorkerStatus

"Idle - ready to be sent", "Waiting for a free place on the road", "On
the road to Hotan, 3 stars, about 9 min, pays 900,000". An idle worker
that stands with his transport in another town is sent from there:
"Stands in Hotan - send it from the board there".
================
*/
export function empireWorkerStatus( worker: Pick<EmpireWorker, "state" | "job" | "here" | "town"> ): EmpireStatus {
	if ( empireWorkerAway( worker ) ) {
		return { text: "Stands in " + empireWorkerTown( worker ) + " - send it from the board there", tone: "warn" };
	}
	if ( worker.state === "idle" ) return { text: "Idle - ready to be sent", tone: "good" };
	if ( worker.state === "queued" ) return { text: "Waiting for a free place on the road", tone: "warn" };
	const job = worker.job;
	if ( !job ) return { text: "On the road", tone: "" };
	return {
		text: "On the road to " + job.to + ", " + empireStars( job.stars ) + ", " + empireMinutes( job.minutes ) +
			", pays " + empireGold( job.payout ),
		tone: ""
	};
}

/*
================
empireWorkerBrief

A worker's transport, or why he cannot be sent, in the few words a button
holds: "Donkey", "in Hotan", "waiting", "on the road". They are kept
short, so two workers' buttons stand side by side whatever the town.
================
*/
export function empireWorkerBrief( worker: Pick<EmpireWorker, "state" | "transport" | "here" | "town"> ): string {
	if ( empireWorkerAway( worker ) ) return "in " + empireWorkerTown( worker );
	if ( worker.state === "idle" ) return worker.transport.name;
	return worker.state === "queued" ? "waiting" : "on the road";
}

/*
================
EmpireFigure

One figure of a worker: what it is called and what it is.
================
*/
export interface EmpireFigure {
	readonly label: string;
	readonly value: string;
}

/*
================
empireWorkerFigures

A worker's figures, each with its name: how fast and how well he trades,
what his caravan withstands, what it gets back when it is left alone
("1.0% every 5 s"), and what it carries. The recovery has no line when
the server knows none.
================
*/
export function empireWorkerFigures( worker: EmpireWorker, recovery: EmpireRecovery ): EmpireFigure[] {
	return [
		{ label: "Speed", value: empireSpeed( worker.speed ) },
		{ label: "Profit bonus", value: "+" + worker.profit + "%" },
		{ label: "HP", value: empireGold( worker.hp ) },
		...(recovery.recoverySeconds > 0 ?
			[ { label: "HP recovery", value: empireRecoveryRate( worker.recovery ) + everyStep( recovery ) } ] :
			[]),
		{ label: "Capacity", value: empireStars( worker.maxStars ) }
	];
}

/*
================
EmpireUpgradeRow

One track of a worker as its row says it: the track's name, its level, what
it gives now and after the next level, and the words of the button that
buys that level; button is null at the last level. affordable is false
when the level costs more Empire coins than the purse holds.
================
*/
export interface EmpireUpgradeRow {
	readonly name: string;
	readonly level: string;
	readonly effect: string;
	readonly button: string | null;
	readonly affordable: boolean;
}

/*
================
empireUpgradeOpen

Whether a track has a level left to buy.
================
*/
export function empireUpgradeOpen( upgrade: EmpireUpgrade ): boolean {
	return upgrade.level < upgrade.max && upgrade.nextCost > 0;
}

/*
================
empireUpgradeRow

"Speed", "2 / 5", "+20% -> +30% speed", "Upgrade: 1,000,000 gold". The
recovery's two figures are whole rates, not bonuses: "1.0% -> 1.5% HP
every 5 s". A level that also costs Empire coins says so: "Upgrade:
1,000,000 gold + 2 coins".
================
*/
export function empireUpgradeRow(
	upgrade: EmpireUpgrade,
	recovery: EmpireRecovery,
	purse?: EmpireCoins | null
): EmpireUpgradeRow {
	const coins = empireCoinsDue( purse, upgrade.nextCoins );
	const words = trackWords( upgrade.track ), open = empireUpgradeOpen( upgrade );
	const figure = ( value: number ) => upgrade.track === "RECOVERY" ? empireRecoveryRate( value ) : "+" + value + "%";
	return {
		name: words.name,
		level: upgrade.level + " / " + upgrade.max,
		effect: figure( upgrade.percent ) + (open ? " -> " + figure( upgrade.nextPercent ) : "") + " " + words.gain +
			(upgrade.track === "RECOVERY" ? everyStep( recovery ) : ""),
		button: open ? "Upgrade: " + empirePrice( upgrade.nextCost, coins ) : null,
		affordable: !open || empireAffordable( purse, upgrade.nextCoins )
	};
}

/*
================
EmpireTransportOffer

The animal a worker can move up to as its block says it: its name and the
words of the button that buys it, with and without the animal's name: the
short ones are for a name too long for a button. note is the few words
that say the worker's upgrades start again with it, null when they stay.
affordable is false when the animal costs more Empire coins than the purse
holds. What the animal changes is in its tooltip (empireTransportTooltip).
================
*/
export interface EmpireTransportOffer {
	readonly title: string;
	readonly button: string;
	readonly shortButton: string;
	readonly note: string | null;
	readonly affordable: boolean;
}

/*
================
empireTransportOffer

"Next: Horse", "Buy Horse: 3,000,000 gold", "Buy: 3,000,000 gold" and,
for an animal that starts the upgrades again, "Upgrades start anew". Null
when the worker leads the best transport.
================
*/
export function empireTransportOffer(
	worker: EmpireWorker,
	purse?: EmpireCoins | null
): EmpireTransportOffer | null {
	const next = worker.nextTransport;
	if ( !next ) return null;
	const price = empirePrice( next.cost, empireCoinsDue( purse, next.coins ) );
	return {
		title: "Next: " + next.name,
		button: "Buy " + next.name + ": " + price,
		shortButton: "Buy: " + price,
		note: next.resets ? EMPIRE_RESET_BRIEF : null,
		affordable: empireAffordable( purse, next.coins )
	};
}

/*
================
empireTip

A tooltip's rows: its title, its lines, its warnings and, set apart, a
price as it is written (empirePrice). A warning is amber and strong, so it
is not read over.
================
*/
export function empireTip(
	heading: string,
	lines: readonly string[],
	price: string,
	warnings: readonly (string | undefined)[] = []
): TooltipRow[] {
	return [
		{ value: heading, color: TIP_COLOR, heading: true },
		...lines.map( value => ({ value, color: TIP_COLOR }) ),
		...warnings.flatMap( value => value ? [ { value, color: TIP_WARN_COLOR, strong: true } ] : [] ),
		TIP_GAP,
		{ value: "Price " + price, color: TIP_COLOR }
	];
}

/*
================
empireOnRoadTooltip

The tooltip of a button that would improve a worker with a running
caravan: the one sentence that says why it is greyed.
================
*/
export function empireOnRoadTooltip(): TooltipRow[] {
	return [ { value: EMPIRE_ON_ROAD_TIP, color: TIP_COLOR } ];
}

/*
================
empireTransportTooltip

The tooltip of the animal a worker can move up to: its name, what it
changes of his figures, each written as now and then, and its price:
"Horse", "Speed 3.4 ms -> 4.4 ms", "HP 10,000 -> 15,000", "Capacity 2 -> 3
stars", "Price 3,000,000 gold". Null when the worker leads the best
transport.

An animal that starts the upgrades again says so in a row of its own. Its
figures are then its own, without an upgrade, beside the worker's figures
now with his upgrades: a figure may go down, "Speed 3.7 ms -> 3.4 ms", and
is written as it is. An animal that costs more Empire coins than the purse
holds says so in a warning.
================
*/
export function empireTransportTooltip( worker: EmpireWorker, purse?: EmpireCoins | null ): TooltipRow[] | null {
	const next = worker.nextTransport;
	if ( !next ) return null;
	return empireTip(
		next.name,
		[
			"Speed " + empireSpeed( worker.speed ) + " -> " + empireSpeed( next.speed ),
			"HP " + empireGold( worker.hp ) + " -> " + empireGold( next.hp ),
			"Capacity " + worker.maxStars + " -> " + empireStars( next.maxStars )
		],
		empirePrice( next.cost, empireCoinsDue( purse, next.coins ) ),
		[ next.resets ? EMPIRE_RESET_LINE : undefined, empireShortOfCoins( purse, next.coins ) ]
	);
}

/*
================
recoveryLines

The lines of the recovery's next level: the rate now and then, the same
in the caravan's own HP when it has any, and when the recovery applies:
"HP recovery 1.0% -> 1.5% every 5 s", "100 HP -> 150 HP every 5 s",
"Starts after 10 s without damage.".

A step gives floor( HP * rate / 1000 ), as the server works it out
(apps/server, empire.go Recovered).
================
*/
function recoveryLines( hp: number, upgrade: EmpireUpgrade, recovery: EmpireRecovery ): string[] {
	const every = everyStep( recovery );
	const step = ( rate: number ) => empireGold( Math.floor( hp * rate / RECOVERY_WHOLE ) ) + " HP";
	return [
		"HP recovery " + empireRecoveryRate( upgrade.percent ) + " -> " + empireRecoveryRate( upgrade.nextPercent ) +
		every,
		...(hp > 0 ? [ step( upgrade.percent ) + " -> " + step( upgrade.nextPercent ) + every ] : []),
		recovery.recoveryDelay > 0 ?
			"Starts after " + recovery.recoveryDelay + " s without damage." :
			"Also recovers while it is being attacked."
	];
}

/*
================
empireUpgradeTooltip

The tooltip of a track's next level: the track and that level, its bonus
now and then, the worker's own figure now and then, and the price:
"Speed, level 1 of 5", "Speed bonus +0% -> +10%", "Speed 3.4 ms -> 3.7 ms",
"Price 1,000,000 gold". Null for a fully upgraded track.

The worker's figures carry his upgrades, so the figure without the track
is figure / (1 + percent / 100), and with the next level that times
(1 + nextPercent / 100). The profit bonus is the worker's figure itself.
The recovery's figures are whole rates and have lines of their own
(recoveryLines).
================
*/
export function empireUpgradeTooltip(
	worker: Pick<EmpireWorker, "speed" | "hp">,
	upgrade: EmpireUpgrade,
	recovery: EmpireRecovery,
	purse?: EmpireCoins | null
): TooltipRow[] | null {
	if ( !empireUpgradeOpen( upgrade ) ) return null;
	const price = empirePrice( upgrade.nextCost, empireCoinsDue( purse, upgrade.nextCoins ) );
	const short = [ empireShortOfCoins( purse, upgrade.nextCoins ) ];
	const words = trackWords( upgrade.track );
	const heading = words.name + ", level " + (upgrade.level + 1) + " of " + upgrade.max;
	if ( upgrade.track === "RECOVERY" ) {
		return empireTip( heading, recoveryLines( worker.hp, upgrade, recovery ), price, short );
	}
	const then = ( figure: number ) => figure / (1 + upgrade.percent / 100) * (1 + upgrade.nextPercent / 100);
	const lines = [
		(upgrade.track === "ARMOUR" ? "HP" : words.name) + " bonus +" + upgrade.percent + "% -> +" +
		upgrade.nextPercent + "%"
	];
	if ( upgrade.track === "SPEED" ) {
		lines.push( "Speed " + empireSpeed( worker.speed ) + " -> " + empireSpeed( then( worker.speed ) ) );
	}
	if ( upgrade.track === "ARMOUR" ) {
		lines.push( "HP " + empireGold( worker.hp ) + " -> " + empireGold( Math.round( then( worker.hp ) ) ) );
	}
	return empireTip( heading, lines, price, short );
}

/*
================
empireAge

How long ago a caravan ended: "12 min ago", "3 h ago", "2 days ago".
================
*/
export function empireAge( minutesAgo: number ): string {
	if ( minutesAgo < 1 ) return "less than 1 min ago";
	if ( minutesAgo < HISTORY_MINUTES_LIMIT ) return minutesAgo + " min ago";
	if ( minutesAgo < HISTORY_HOURS_LIMIT ) return Math.floor( minutesAgo / MINUTES_PER_HOUR ) + " h ago";
	return Math.floor( minutesAgo / MINUTES_PER_DAY ) + " days ago";
}

/*
================
EmpireHistoryRow

An ended caravan as the history's columns say it. gold carries its sign:
"+900,000" for an arrival, "-634,640" for what a robbery took.
================
*/
export interface EmpireHistoryRow {
	readonly when: string;
	readonly way: string;
	readonly load: string;
	readonly outcome: string;
	readonly gold: string;
	readonly tone: "good" | "bad";
}

/*
================
empireHistoryRow
================
*/
export function empireHistoryRow( ended: EmpireEnded ): EmpireHistoryRow {
	const robbed = ended.state === "robbed";
	return {
		when: empireAge( ended.minutesAgo ),
		way: ended.from + " to " + ended.to,
		load: empireStars( ended.stars ),
		outcome: ended.state,
		gold: (robbed ? "-" : "+") + empireGold( Math.abs( ended.paid ) ),
		tone: robbed ? "bad" : "good"
	};
}

// ============================================================================

/*
================
EmpireMapMark

One caravan's sign on the world map: its place and the words under it.
================
*/
export interface EmpireMapMark {
	readonly regionId: number;
	readonly x: number;
	readonly z: number;
	readonly label: string;
}

/*
================
empireMapMarks

The caravans the world map marks: those on the road and those on a ferry.
A caravan that waits at its town's board is in the status list only. The
words name the worker who leads it when the server said who.
================
*/
export function empireMapMarks( marks: EmpireMarks | undefined ): EmpireMapMark[] {
	return (marks?.caravans ?? []).filter( caravan => caravan.state !== "queued" ).map( caravan => ({
		regionId: caravan.regionId,
		x: caravan.x,
		z: caravan.z,
		label: caravan.worker > 0 ?
			"Worker " + caravan.worker + ": your caravan to " + caravan.to :
			"Your caravan to " + caravan.to
	}) );
}

/*
================
empireStatusLine

One caravan in one line: "Worker 1: caravan to Donwhang, on the road,
about 9 min"; without a worker's number "Caravan to Donwhang: on the road,
about 9 min".
================
*/
export function empireStatusLine( caravan: EmpireMark ): string {
	const head = caravan.worker > 0 ?
		"Worker " + caravan.worker + ": caravan to " + caravan.to + ", " :
		"Caravan to " + caravan.to + ": ";
	if ( caravan.state === "queued" ) return head + "waits for a free place on the road";
	return head + (caravan.state === "ferry" ? "on the ferry, " : "on the road, ") + empireMinutes( caravan.minutes );
}

/*
================
empireStatusLines

The status list: one line per caravan, and one line for those past
EMPIRE_STATUS_LINES. Empty while the player has no caravan under way.
================
*/
export function empireStatusLines( marks: EmpireMarks | undefined ): string[] {
	const caravans = marks?.caravans ?? [], more = caravans.length - EMPIRE_STATUS_LINES;
	return [
		...caravans.slice( 0, EMPIRE_STATUS_LINES ).map( empireStatusLine ),
		...(more > 0 ? [ "and " + more + (more === 1 ? " more caravan" : " more caravans") ] : [])
	];
}
