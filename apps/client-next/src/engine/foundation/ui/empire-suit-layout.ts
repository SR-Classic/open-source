/*
===========================================================================

empire-suit-layout.ts - the Empire's Suit tab: its words and where they stand

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE_SUIT). At an Empire
board a player raises levels on the job suit that lies in his inventory
and turns the wheel for random bonuses on it. This module is the Suit tab
as pure words and as a pure layout (empire-layout-kit.ts says what a
layout is):

	head    the suit as the game draws an item, with the game's own item
	        tooltip, and its name; or, while no job suit lies in the
	        inventory, the sentence that says where to put one
	line    under the title, the server's gold line: up to which level a
	        level costs gold only (empireSuitGoldLine); not where the
	        Empire has no coins
	table   a row per stat: its name, its level, the whole bonus the
	        levels give, the next level's price, how often an attempt at
	        it fails, and the button that tries it; "Max" at the last
	        level
	Wheel   how many bonuses the suit carries of those it has room for,
	        the bonuses themselves, the sentence that the levels stay,
	        and the wheel's three turns (contracts/empire.ts
	        EmpireWheelTurn), a button each with its price: Add, Refresh
	        and Reroll; under them everything the wheel can bring, a
	        line per bonus with the range of its value, in as many
	        columns as hold every line whole. A bonus's chance is not
	        shown, as they are all alike

The server alone decides what a level costs and whether an attempt
succeeds. The window greys a button it knows the server would refuse: no
suit in the inventory, fewer Empire coins in the purse than the step
costs, less gold carried than it costs, and of the wheel's turns Add on a
suit that carries every bonus it has room for, Refresh and Reroll on one
that carries none (empireWheelOffer). What the player carries is not
in the window's state; the display hands it in (EmpireSuitShown), with the
suit's name. The wheel's bonuses, carried and possible, are written in the
words the server sends for each (its label and unit), never by the
codename of the magic option behind it.

A row is a hover item, and the game's tooltip says what one level gives,
which trade goods it uses and what a failed attempt costs
(empireSuitTooltip). A turn's button has its tooltip too: what the turn
does, or why it is greyed.

Every text is written out in full: a name or a price too long for its
column wraps and makes its row taller, and a price that has no room beside
the other columns stands under its row.

===========================================================================
*/
import {
	EMPIRE_WHEEL_TURNS,
	type EmpireCoins,
	type EmpireSuit,
	type EmpireSuitBonus,
	type EmpireSuitRoll,
	type EmpireSuitStat,
	type EmpireSuitWheel,
	type EmpireWheelTurn,
	empireWheelTurnOpen
} from "@/engine/contracts/empire";
import type { InventoryItem } from "@/engine/contracts/gameplay";
import { suitLevelBonus } from "@/engine/foundation/gameplay/suit-levels";
import {
	empireAffordable,
	empireCoinsDue,
	empireGold,
	empireNote,
	empirePrice,
	empireShortOfCoins,
	empireTip
} from "@/engine/foundation/ui/empire-layout";
import {
	EMPIRE_BUTTON_HEIGHT as BUTTON_HEIGHT,
	EMPIRE_CAPTION_PAD as CAPTION_PAD,
	EMPIRE_CELL_GAP as CELL_GAP,
	type EmpireBlock,
	type EmpireItem,
	type EmpirePen,
	prose,
	title,
	widest,
	word,
	wrap
} from "@/engine/foundation/ui/empire-layout-kit";
import type { TooltipRow } from "@/engine/foundation/ui/tooltip-rows";

// The button that tries a stat's next level and the row it lies on: each
// prefix is followed by the stat's place in the window's list.
export const EMPIRE_SUIT_LEVEL_PREFIX = "empire-suit-level:";
export const EMPIRE_SUIT_TIP_PREFIX = "empire-suit-tip:";
// The button of one of the wheel's turns: the prefix is followed by the
// turn, "add", "refresh" or "reroll".
export const EMPIRE_WHEEL_PREFIX = "empire-suit-wheel:";
// The suit in the tab's head: the prefix is followed by its inventory
// slot, and the game's item tooltip answers it (tooltip-target.ts).
export const EMPIRE_SUIT_ITEM_PREFIX = "empire-suit-item:";

export const EMPIRE_NO_SUIT_LINE =
	"Put your job suit into your inventory to work on it. A suit you wear cannot be worked on.";
export const EMPIRE_NO_BONUSES_LINE = "No wheel bonuses yet.";
export const EMPIRE_SUIT_FAIL_LINE = "A failed attempt costs its price. The level stays where it was.";
export const EMPIRE_SUIT_MAX = "Max";
export const EMPIRE_POOL_LINE = "Possible bonuses:";
export const EMPIRE_WHEEL_KEEP_LINE = "Your levels always stay.";
export const EMPIRE_WHEEL_EMPTY_LINE = "Add a bonus first.";

const SUIT_NOTE = "Job suit in your inventory";
const SUIT_UNNAMED = "Job suit";
const UPGRADE_CAPTION = "Upgrade";
const WHEEL_CAPTIONS = { add: "Add", refresh: "Refresh", reroll: "Reroll" } as const;

// The head: the suit's slot and the room beside it.
const ICON = 32;
const ICON_GAP = 8;
const BLOCK_GAP = 10;
// The table: the rule under its head, the room under a row, the most a
// stat's name takes before it wraps, the least a price keeps beside the
// other columns, and the least a button is wide.
const HEAD_RULE = 2;
const HEAD_GAP = 6;
const ROW_GAP = 4;
const NAME_MOST = 160;
const PRICE_LEAST = 150;
const LEVEL_BUTTON = 96;
// The least a turn's button is wide, and the room between it and a price
// under it.
const WHEEL_BUTTON = 96;
const PRICE_GAP = 2;
// The wheel's bonuses stand in two columns while each fits one.
const BONUS_COLUMNS = 2;
const COLUMN_GAP = 24;
// What the wheel can bring stands in this many columns at most.
const POOL_COLUMNS = 3;

// A tooltip's rows are white, as the window's other tooltips are
// (empire-layout.ts empireTip).
const TIP_COLOR = 0xffffffff;

/*
================
EmpireSuitShown

What the display adds to the window's state for the Suit tab: the suit's
name as the inventory names it, "" when the client holds no such item; the
wheel's bonuses, each in the server's words for it; what the wheel can
bring, a line per bonus worded the same way with the range of its value
("Str +1 - 3"); and the gold the player carries, null when the display
does not know it, and then no button is greyed for gold.
================
*/
export interface EmpireSuitShown {
	readonly name: string;
	readonly bonuses: readonly string[];
	readonly pool: readonly string[];
	readonly gold: number | null;
}

/*
================
EmpireBag

What the Suit tab reads of the player's own: his inventory's items and the
gold he carries as the progression says it.
================
*/
export interface EmpireBag {
	readonly items: readonly InventoryItem[];
	readonly gold?: string | undefined;
}

/*
================
empireSuitItem

The job suit the board works on, as it lies in the player's inventory;
undefined while he carries none there or the client holds no item at the
slot the server names.
================
*/
export function empireSuitItem(
	suit: Pick<EmpireSuit, "item" | "slot">,
	bag: Pick<EmpireBag, "items"> | null | undefined
): InventoryItem | undefined {
	return suit.item ? bag?.items.find( row => row.slot === suit.slot ) : undefined;
}

/*
================
empireSuitBonusLine

One bonus of the wheel as the suit carries it, in the server's own words
for it: "Str +3", "Movement speed +3%", "HP +1,200". The option's
codename is never shown.
================
*/
export function empireSuitBonusLine( bonus: Pick<EmpireSuitBonus, "label" | "unit" | "value"> ): string {
	return bonus.label + " +" + empireGold( bonus.value ) + bonus.unit;
}

/*
================
empireSuitRollLine

One bonus the wheel can bring, in the server's own words for it, with the
range of its value: "Str +1 - 10", "Movement speed +1 - 5%", "HP +50 -
500". A bonus of one magnitude only is worded as a carried one: "Str +3".
The option's codename is never shown.
================
*/
export function empireSuitRollLine( roll: Pick<EmpireSuitRoll, "label" | "unit" | "min" | "max"> ): string {
	return roll.label + " +" + empireGold( roll.min ) + (roll.max > roll.min ? " - " + empireGold( roll.max ) : "") +
		roll.unit;
}

/*
================
empireSuitShown

What the display adds for a suit, from the player's inventory. Without an
inventory nothing of his is known: the suit has no name and no gold is
counted. The wheel's bonuses need no inventory: their words are the
server's. A bonus's chance is in the state and in none of the words.
================
*/
export function empireSuitShown( suit: EmpireSuit, bag: EmpireBag | null | undefined ): EmpireSuitShown {
	const item = empireSuitItem( suit, bag ), carried = bag?.gold === undefined ? null : Number( bag.gold );
	return {
		name: item?.name ?? "",
		bonuses: (suit.wheel?.now ?? []).map( empireSuitBonusLine ),
		pool: (suit.wheel?.pool ?? []).map( empireSuitRollLine ),
		gold: carried !== null && Number.isFinite( carried ) ? carried : null
	};
}

/*
================
shortOfGold

The warning of a step the carried gold does not pay for: "Needs 3,000,000
gold. You carry 1,200,000.". Undefined when it does, and when the display
does not know what the player carries.
================
*/
function shortOfGold( gold: number | null, cost: number ): string | undefined {
	if ( gold === null || gold >= cost ) return undefined;
	return "Needs " + empireGold( cost ) + " gold. You carry " + empireGold( gold ) + ".";
}

/*
================
empireSuitPayable

Whether the player can pay a step as far as the window knows: the purse
holds its Empire coins, and the gold he carries, when known, covers it.
================
*/
export function empireSuitPayable(
	purse: EmpireCoins | null | undefined,
	gold: number | null,
	cost: number,
	coins: number
): boolean {
	return empireAffordable( purse, coins ) && (gold === null || gold >= cost);
}

/*
================
EmpireSuitRow

One stat as its row says it: its name, "Lv 12 / 100", the whole bonus of
its levels ("+6.0", "+1.65 %"), the next level's price ("1,000,000 gold + 2 coins")
and how often an attempt at it fails ("fails 20%", "" for never). open is
false at the last level: the row then has no price and no button. payable
is false when the window knows the player cannot pay the level.
================
*/
export interface EmpireSuitRow {
	readonly name: string;
	readonly level: string;
	readonly bonus: string;
	readonly price: string;
	readonly risk: string;
	readonly open: boolean;
	readonly payable: boolean;
}

/*
================
empireSuitRow
================
*/
export function empireSuitRow(
	stat: EmpireSuitStat,
	purse: EmpireCoins | null | undefined,
	gold: number | null
): EmpireSuitRow {
	const open = stat.level < stat.max;
	return {
		name: stat.name,
		level: "Lv " + empireGold( stat.level ) + " / " + empireGold( stat.max ),
		bonus: suitLevelBonus( stat.level, stat.amount, stat.unit ),
		price: open ? empirePrice( stat.nextCost, empireCoinsDue( purse, stat.nextCoins ) ) : "",
		risk: open && stat.failPercent > 0 ? "fails " + stat.failPercent + "%" : "",
		open,
		payable: !open || empireSuitPayable( purse, gold, stat.nextCost, stat.nextCoins )
	};
}

/*
================
empireSuitGoodsLine

"Uses 10 trade goods from Hotan, bought at the town's market price;
included in the price."
================
*/
export function empireSuitGoodsLine( stat: Pick<EmpireSuitStat, "goods" | "units"> ): string {
	return "Uses " + empireGold( stat.units ) + (stat.units === 1 ? " trade good" : " trade goods") + " from " +
		stat.goods + ", bought at the town's market price; included in the price.";
}

/*
================
empireSuitTooltip

The tooltip of a stat's row and of its button: the stat and the level an
attempt would reach, what one level gives, the trade goods the level
uses, what a failed attempt costs, what the player is short of, and the
price: "Phy. def. pwr., level 13 of 100", "One level gives +0.5 Phy.
def. pwr.", "Price 1,000,000 gold"; a stat counted in percent says "One
level gives +0.05 % Phy. reinforce.". At the last level it says so and
names no price.
================
*/
export function empireSuitTooltip(
	stat: EmpireSuitStat,
	purse: EmpireCoins | null | undefined,
	gold: number | null = null
): TooltipRow[] {
	// A name that ends in a full stop, as "Phy. def. pwr." does, ends the sentence.
	const gives = "One level gives " + suitLevelBonus( 1, stat.amount, stat.unit ) + " " + stat.name +
		(stat.name.endsWith( "." ) ? "" : ".");
	if ( stat.level >= stat.max ) {
		// A last level has no price: the title and two lines.
		return [
			{ value: stat.name + ", level " + empireGold( stat.level ), color: TIP_COLOR, heading: true },
			{ value: gives, color: TIP_COLOR },
			{ value: "This is the highest level.", color: TIP_COLOR }
		];
	}
	return empireTip(
		stat.name + ", level " + empireGold( stat.level + 1 ) + " of " + empireGold( stat.max ),
		[ gives, ...(stat.goods && stat.units > 0 ? [ empireSuitGoodsLine( stat ) ] : []) ],
		empirePrice( stat.nextCost, empireCoinsDue( purse, stat.nextCoins ) ),
		[
			stat.failPercent > 0 ? EMPIRE_SUIT_FAIL_LINE : undefined,
			empireShortOfCoins( purse, stat.nextCoins ),
			shortOfGold( gold, stat.nextCost )
		]
	);
}

/*
================
empireWheelHeadline

How many bonuses the suit carries of those it has room for: "Bonuses  1 /
3".
================
*/
export function empireWheelHeadline( wheel: Pick<EmpireSuitWheel, "slots" | "now"> ): string {
	return "Bonuses  " + wheel.now.length + " / " + wheel.slots;
}

/*
================
empireWheelTurnLine

What a turn of the wheel does, as its button's tooltip says it. Add names
the bonuses a suit has room for.
================
*/
export function empireWheelTurnLine( turn: EmpireWheelTurn, slots: number ): string {
	if ( turn === "add" ) {
		return "Puts one more random bonus on the suit, up to " + slots +
			". The first one takes the Str or Int the suit came with off it.";
	}
	if ( turn === "refresh" ) return "Keeps your bonuses and rolls only their values anew.";
	return "Replaces all your bonuses by as many new random ones.";
}

/*
================
empireWheelClosedLine

Why the wheel does not offer a turn on the suit as it is: "Your suit
carries all 3 bonuses. Refresh or reroll them." for one more bonus on a
full suit, "Add a bonus first." for the two turns that need one.
================
*/
export function empireWheelClosedLine( turn: EmpireWheelTurn, slots: number ): string {
	if ( turn !== "add" ) return EMPIRE_WHEEL_EMPTY_LINE;
	return slots === 1 ?
		"Your suit carries its 1 bonus. Refresh or reroll it." :
		"Your suit carries all " + slots + " bonuses. Refresh or reroll them.";
}

/*
================
EmpireWheelOffer

One turn of the wheel as its button says it: its caption, its price
("5,000,000 gold + 1 coin"), whether it is greyed, and its tooltip.
================
*/
export interface EmpireWheelOffer {
	readonly caption: string;
	readonly price: string;
	readonly disabled: boolean;
	readonly tooltip: readonly TooltipRow[];
}

/*
================
empireWheelOffer

A turn of the wheel on a suit, or null on a server without a wheel. It is
greyed without a suit in the inventory, when the wheel does not offer it
on the suit as it is (empireWheelTurnOpen), and while the purse or the
gold carried, when known, does not pay it. The tooltip says what the turn
does, what the player is short of and the price; for a turn the wheel does
not offer on the suit it says only why. Without a suit the sentence of the
tab's head is its warning.
================
*/
export function empireWheelOffer(
	suit: Pick<EmpireSuit, "item" | "wheel">,
	turn: EmpireWheelTurn,
	purse: EmpireCoins | null | undefined,
	gold: number | null
): EmpireWheelOffer | null {
	const wheel = suit.wheel;
	if ( !wheel ) return null;
	const { cost, coins } = wheel[turn], caption = WHEEL_CAPTIONS[turn];
	const price = empirePrice( cost, empireCoinsDue( purse, coins ) );
	const closed = !!suit.item && !empireWheelTurnOpen( wheel, turn );
	return {
		caption,
		price,
		disabled: !suit.item || closed || !empireSuitPayable( purse, gold, cost, coins ),
		tooltip: closed ?
			empireNote( caption, [ empireWheelClosedLine( turn, wheel.slots ) ] ) :
			empireTip( caption, [ empireWheelTurnLine( turn, wheel.slots ) ], price, [
				suit.item ? undefined : EMPIRE_NO_SUIT_LINE,
				empireShortOfCoins( purse, coins ),
				shortOfGold( gold, cost )
			] )
	};
}

// ============================================================================

/*
================
suitHead

The tab's head at a place, in a width: the suit in a slot, as the game
draws an item, and beside it its name over what it is; or the sentence
that says where to put a suit, while none lies in the inventory. Returns
the bottom.
================
*/
function suitHead(
	pen: EmpirePen,
	items: EmpireItem[],
	suit: EmpireSuit,
	shown: EmpireSuitShown,
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at;
	if ( !suit.item ) return prose( pen, items, EMPIRE_NO_SUIT_LINE, at, "warn" );
	const beside = x + ICON + ICON_GAP, room = width - ICON - ICON_GAP;
	items.push( {
		kind: "item",
		rect: [ x, y, ICON, ICON ],
		id: EMPIRE_SUIT_ITEM_PREFIX + suit.slot,
		slot: suit.slot
	} );
	const under = prose( pen, items, shown.name || SUIT_UNNAMED, [ beside, y, room ], "white" );
	return Math.max( y + ICON, prose( pen, items, SUIT_NOTE, [ beside, under, room ], "dim" ) );
}

/*
================
cell

A cell of the table at a place, in a width and an ink: one line stands
centred in the button's height, more stand from the row's top. Returns how
tall it is.
================
*/
function cell(
	pen: EmpirePen,
	items: EmpireItem[],
	value: string,
	at: readonly [number, number, number],
	ink: "white" | "dim" | "gold" | "warn"
): number {
	const lines = wrap( pen, value, at[2] );
	if ( lines.length === 1 ) {
		items.push( word( pen, lines[0]!, at[0], at[1], ink, BUTTON_HEIGHT ) );
		return BUTTON_HEIGHT;
	}
	return prose( pen, items, value, at, ink ) - at[1];
}

/*
================
statsTable

The stats at a place, in a width, a row per stat in six columns: its name,
its level, its whole bonus, the next level's price, how often an attempt
fails, and the button that tries it. The level, the bonus and the risk are
as wide as their widest cell; the name wraps past NAME_MOST; the price
takes what is left and wraps inside it. A price that would be left less
than PRICE_LEAST stands under its row instead, with the risk under it. A
row is a hover item as wide as the table. Returns the bottom.
================
*/
function statsTable(
	pen: EmpirePen,
	items: EmpireItem[],
	view: { readonly suit: EmpireSuit; readonly purse: EmpireCoins | null; readonly gold: number | null; },
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, right = x + width, { suit } = view;
	const rows = suit.stats.map( stat => empireSuitRow( stat, view.purse, view.gold ) );
	const nameWidth = Math.min( NAME_MOST, widest( pen, [ "Stat", ...rows.map( row => row.name ) ] ) );
	const levelX = x + nameWidth + CELL_GAP;
	const bonusX = levelX + widest( pen, [ "Level", ...rows.map( row => row.level ) ] ) + CELL_GAP;
	const priceX = bonusX + widest( pen, [ "Bonus", ...rows.map( row => row.bonus ) ] ) + CELL_GAP;
	const buttonWidth = Math.max( LEVEL_BUTTON, widest( pen, [ UPGRADE_CAPTION, EMPIRE_SUIT_MAX ] ) + CAPTION_PAD );
	const buttonX = right - buttonWidth;
	const riskWidth = widest( pen, rows.map( row => row.risk ).filter( Boolean ) );
	const riskX = buttonX - CELL_GAP - riskWidth;
	const priceWidth = (riskWidth ? riskX - CELL_GAP : buttonX - CELL_GAP) - priceX;
	const aside = priceWidth >= PRICE_LEAST;
	items.push(
		word( pen, "Stat", x, y, "dim" ),
		word( pen, "Level", levelX, y, "dim" ),
		word( pen, "Bonus", bonusX, y, "dim" ),
		...(aside ? [ word( pen, "Next level", priceX, y, "dim" ) ] : []),
		{ kind: "rule", rect: [ x, y + pen.line + HEAD_RULE, width, 1 ] }
	);
	let top = y + pen.line + HEAD_GAP;
	rows.forEach( ( row, index ) => {
		const hover = items.length;
		let tall = Math.max(
			BUTTON_HEIGHT,
			cell( pen, items, row.name, [ x, top, nameWidth ], "white" )
		);
		items.push(
			word( pen, row.level, levelX, top, "dim", BUTTON_HEIGHT ),
			word( pen, row.bonus, bonusX, top, "gold", BUTTON_HEIGHT )
		);
		if ( row.open ) {
			items.push( {
				kind: "button",
				rect: [ buttonX, top, buttonWidth, BUTTON_HEIGHT ],
				id: EMPIRE_SUIT_LEVEL_PREFIX + index,
				value: UPGRADE_CAPTION,
				disabled: !suit.item || !row.payable,
				selected: false
			} );
		} else {
			items.push( word( pen, EMPIRE_SUIT_MAX, buttonX, top, "dim", BUTTON_HEIGHT ) );
		}
		if ( row.open && aside ) {
			tall = Math.max( tall, cell( pen, items, row.price, [ priceX, top, priceWidth ], "white" ) );
			if ( row.risk ) items.push( word( pen, row.risk, riskX, top, "warn", BUTTON_HEIGHT ) );
		} else if ( row.open ) {
			// No room beside the columns: the price and the risk stand under
			// the row, from the level's column on.
			let under = prose( pen, items, row.price, [ levelX, top + tall, right - levelX ], "white" );
			if ( row.risk ) under = prose( pen, items, row.risk, [ levelX, under, right - levelX ], "warn" );
			tall = under - top;
		}
		// The hover lies under the row's words and its button.
		items.splice( hover, 0, {
			kind: "hover",
			rect: [ x, top, width, tall ],
			id: EMPIRE_SUIT_TIP_PREFIX + index,
			value: row.name
		} );
		top += tall + ROW_GAP;
	} );
	return top;
}

/*
================
poolBlock

What the wheel can bring at a place, in a width: the line that says so,
then a line per bonus, without its chance. The bonuses stand in as many
columns, POOL_COLUMNS at most, as hold the widest of them in one line; in
one column a line too long wraps. They are read across: the server's
order runs from left to right, then down. Returns the bottom; nothing is
laid out for a wheel that brings nothing.
================
*/
function poolBlock(
	pen: EmpirePen,
	items: EmpireItem[],
	pool: readonly string[],
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at;
	if ( !pool.length ) return y;
	let top = prose( pen, items, EMPIRE_POOL_LINE, at, "dim" );
	const need = widest( pen, pool );
	let columns = POOL_COLUMNS;
	while ( columns > 1 && (width - (columns - 1) * COLUMN_GAP) / columns < need ) columns--;
	const column = Math.floor( (width - (columns - 1) * COLUMN_GAP) / columns );
	for ( let first = 0; first < pool.length; first += columns ) {
		let under = top;
		for ( let place = 0; place < columns && first + place < pool.length; place++ ) {
			const left = x + place * (column + COLUMN_GAP);
			under = Math.max( under, prose( pen, items, pool[first + place]!, [ left, top, column ], "white" ) );
		}
		top = under;
	}
	return top;
}

/*
================
turnsRow

The wheel's three turns at a place, in a width: a column each, in the
order Add, Refresh, Reroll, with the turn's button and its price. The
prices stand beside their buttons, centred in the button's height, while
every one fits there in one line; else each stands under its button and
wraps inside its column. Returns the bottom.
================
*/
function turnsRow(
	pen: EmpirePen,
	items: EmpireItem[],
	view: { readonly suit: EmpireSuit; readonly purse: EmpireCoins | null; readonly gold: number | null; },
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at;
	const column = Math.floor( (width - (EMPIRE_WHEEL_TURNS.length - 1) * COLUMN_GAP) / EMPIRE_WHEEL_TURNS.length );
	const offers = EMPIRE_WHEEL_TURNS.flatMap( turn => {
		const offer = empireWheelOffer( view.suit, turn, view.purse, view.gold );
		return offer ? [ { turn, offer } ] : [];
	} );
	const buttonWidth = Math.min(
		column,
		Math.max( WHEEL_BUTTON, widest( pen, offers.map( row => row.offer.caption ) ) + CAPTION_PAD )
	);
	const aside = column - buttonWidth - CELL_GAP;
	const beside = widest( pen, offers.map( row => row.offer.price ) ) <= aside;
	let bottom = y + BUTTON_HEIGHT;
	offers.forEach( ( { turn, offer }, place ) => {
		const left = x + place * (column + COLUMN_GAP);
		items.push( {
			kind: "button",
			rect: [ left, y, buttonWidth, BUTTON_HEIGHT ],
			id: EMPIRE_WHEEL_PREFIX + turn,
			value: offer.caption,
			disabled: offer.disabled,
			selected: false
		} );
		if ( beside ) {
			items.push( word( pen, offer.price, left + buttonWidth + CELL_GAP, y, "white", BUTTON_HEIGHT ) );
		} else {
			bottom = Math.max(
				bottom,
				prose( pen, items, offer.price, [ left, y + BUTTON_HEIGHT + PRICE_GAP, column ], "white" )
			);
		}
	} );
	return bottom;
}

/*
================
wheelBlock

The wheel at a place, in a width: its title, how many bonuses the suit
carries of those it has room for, the bonuses themselves, in two columns
while each fits one, or the line that says there are none; the sentence
that the levels stay; the three turns with their prices (turnsRow); and
what the wheel can bring (poolBlock). Returns the bottom.
================
*/
function wheelBlock(
	pen: EmpirePen,
	items: EmpireItem[],
	view: {
		readonly suit: EmpireSuit;
		readonly shown: EmpireSuitShown;
		readonly purse: EmpireCoins | null;
	},
	at: readonly [number, number, number]
): number {
	const [x, y, width] = at, { suit, shown } = view, wheel = suit.wheel;
	if ( !wheel ) return y;
	let top = title( pen, items, "Wheel", at );
	top = prose( pen, items, empireWheelHeadline( wheel ), [ x, top, width ], "white" );
	if ( !shown.bonuses.length ) {
		top = prose( pen, items, EMPIRE_NO_BONUSES_LINE, [ x, top, width ], "dim" );
	} else {
		const column = Math.floor( (width - COLUMN_GAP) / BONUS_COLUMNS );
		const columns = widest( pen, shown.bonuses ) <= column ? BONUS_COLUMNS : 1;
		const wide = columns === 1 ? width : column;
		for ( let first = 0; first < shown.bonuses.length; first += columns ) {
			let under = top;
			for ( let place = 0; place < columns && first + place < shown.bonuses.length; place++ ) {
				const left = x + place * (column + COLUMN_GAP);
				under = Math.max(
					under,
					prose( pen, items, shown.bonuses[first + place]!, [ left, top, wide ], "white" )
				);
			}
			top = under;
		}
	}
	top = prose( pen, items, EMPIRE_WHEEL_KEEP_LINE, [ x, top + ROW_GAP, width ], "dim" ) + ROW_GAP;
	top = turnsRow( pen, items, { suit, purse: view.purse, gold: shown.gold }, [ x, top, width ] );
	return shown.pool.length ? poolBlock( pen, items, shown.pool, [ x, top + ROW_GAP, width ] ) : top;
}

/*
================
empireSuitGoldLine

The sentence under the title that names the server's gold line: up to it
a level costs gold only, above it Empire coins too. A line at or past
every stat's top makes every level gold only; without a line nothing is
said.
================
*/
export function empireSuitGoldLine( suit: Pick<EmpireSuit, "goldLine" | "stats"> ): string {
	if ( suit.goldLine <= 0 ) return "";
	if ( suit.stats.length > 0 && suit.stats.every( stat => stat.max <= suit.goldLine ) ) {
		return "Every level costs gold only.";
	}
	return "Levels up to " + suit.goldLine + " cost gold only. Higher levels cost Empire coins too.";
}

/*
================
empireSuitTab

The Suit tab at a place, in a width: the head, the table of the stats and,
where the server has a wheel, the wheel. While no job suit lies in the
inventory the head says where to put one and every button is greyed. The
purse says whether a step that costs Empire coins can be bought; without
one nothing is said of coins.
================
*/
export function empireSuitTab(
	pen: EmpirePen,
	suit: EmpireSuit,
	shown: EmpireSuitShown,
	purse: EmpireCoins | null,
	at: readonly [number, number, number]
): EmpireBlock {
	const [x, y, width] = at, items: EmpireItem[] = [];
	let top = suitHead( pen, items, suit, shown, at ) + BLOCK_GAP;
	top = title( pen, items, "Suit levels", [ x, top, width ] );
	// Where the Empire has no coins the gold line means nothing.
	const goldLine = purse ? empireSuitGoldLine( suit ) : "";
	if ( goldLine ) top = prose( pen, items, goldLine, [ x, top, width ], "dim" ) + CELL_GAP;
	top = statsTable( pen, items, { suit, purse, gold: shown.gold }, [ x, top, width ] );
	if ( suit.wheel ) top = wheelBlock( pen, items, { suit, shown, purse }, [ x, top + BLOCK_GAP, width ] );
	return { items, height: top - y };
}
