/*
===========================================================================

suit-levels.ts - the job suit's levels on the client (port-only, not native)

The original has no suit levels. On a shard with them (server
SRO_SR_CLASSIC_EMPIRE_SUIT) a player raises levels on his job suit at an
Empire board, in the stats a chest piece has: physical and magical defence
power, parry ratio, physical and magical reinforce. The server stores each
stat's level on the item as a magic option of its own: ids 701 to 705,
magnitude the level. The client's option texts know none of the five, so
the item tooltip would say nothing of them. This module owns what the
client must know: which options they are, which of an armour piece's stat
lines each stands for, and the tooltip's line for one.

The lines stand where an armour piece has its stats, under the game's own
labels for them (item-tooltip-stats.ts: PARAM_PD, PARAM_MD, PARAM_ER,
PARAM_PHYSICAL_SPECIALIZE, PARAM_MAGICAL_SPECIALIZE, in that order), not
among the blue options.

What a level gives is the option row's first range word, in hundredths
(50 is 0.5; for the two reinforce stats in hundredths of a percent): the
server sends the rows with the item references, and the line names the
whole bonus when the row is there and the level alone when it is not.

The suit only gets such an option on a shard that sells levels, so nothing
here shows on a native shard.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";

// The first and the last magic option row that stores a suit level.
export const SUIT_LEVEL_FIRST_ID = 701;
export const SUIT_LEVEL_LAST_ID = 705;

/*
================
SuitLevelUnit

What a suit stat's bonus is counted in: points, or percent for the two
reinforce stats.
================
*/
export type SuitLevelUnit = "" | "%";

/*
================
SuitLevelStat

One of the five stats: the codename of its option row, the game's text
symbol of the armour stat line it stands for, what it is called where the
game's texts have no such symbol, and its unit.
================
*/
export interface SuitLevelStat {
	readonly optionName: string;
	readonly symbol: string;
	readonly name: string;
	readonly unit: SuitLevelUnit;
}

// The stats in the order of their ids, which is the order an armour
// piece's tooltip lists the same lines in.
const SUIT_LEVEL_STATS = [
	{ optionName: "MATTR_SR_CLASSIC_SUIT_PD", symbol: "PARAM_PD", name: "Phy. defence power", unit: "" },
	{ optionName: "MATTR_SR_CLASSIC_SUIT_MD", symbol: "PARAM_MD", name: "Mag. defence power", unit: "" },
	{ optionName: "MATTR_SR_CLASSIC_SUIT_PR", symbol: "PARAM_ER", name: "Parry ratio", unit: "" },
	{ optionName: "MATTR_SR_CLASSIC_SUIT_PE", symbol: "PARAM_PHYSICAL_SPECIALIZE", name: "Phy. reinforce", unit: "%" },
	{ optionName: "MATTR_SR_CLASSIC_SUIT_ME", symbol: "PARAM_MAGICAL_SPECIALIZE", name: "Mag. reinforce", unit: "%" }
] as const;

// An amount on the wire is in hundredths of what is shown.
const AMOUNT_UNIT = 100;
const AMOUNT_TENTH = 10;
const OPTION_ID_MASK = 65535n;
const OPTION_VALUE_SHIFT = 32n;

/*
================
suitLevelStat

The stat a suit-level option stands for, by its row's codename when the
client was sent the row and by its id when it was not; undefined for any
other option.
================
*/
export function suitLevelStat( paramId: number, optionName?: string ): SuitLevelStat | undefined {
	if ( optionName !== undefined ) return SUIT_LEVEL_STATS.find( row => row.optionName === optionName );
	if ( !Number.isInteger( paramId ) || paramId < SUIT_LEVEL_FIRST_ID || paramId > SUIT_LEVEL_LAST_ID ) {
		return undefined;
	}
	return SUIT_LEVEL_STATS[paramId - SUIT_LEVEL_FIRST_ID];
}

/*
================
suitLevelBonus

The whole bonus of so many levels that give amount hundredths each, as it
is written: "+6.0", "+180", and with a percent unit "+1.65 %", spaced as
the armour's reinforce line writes its percent sign ("3.5 %",
item-tooltip-stats.ts).
It has as many decimal places as one level's amount needs, so a stat's
figures line up from level to level.
================
*/
export function suitLevelBonus( level: number, amount: number, unit: SuitLevelUnit = "" ): string {
	const digits = amount % AMOUNT_UNIT === 0 ? 0 : amount % AMOUNT_TENTH === 0 ? 1 : 2;
	return "+" + (level * amount / AMOUNT_UNIT).toLocaleString( "en-US", {
		minimumFractionDigits: digits,
		maximumFractionDigits: digits
	} ) + (unit ? " " + unit : "");
}

/*
================
suitLevelLine

The tooltip's line of a suit level, the value before the level:
"Phy. defence power +6.0 (Lv 12)" when the client knows what a level
gives, "Phy. defence power (Lv 12)" when it does not.
================
*/
export function suitLevelLine(
	label: string,
	level: number,
	amount: number | undefined,
	unit: SuitLevelUnit = ""
): string {
	return label + (amount ? " " + suitLevelBonus( level, amount, unit ) : "") + " (Lv " + level + ")";
}

/*
================
isSuitLevelOption

Whether an encoded option of an item is one of the suit levels.
================
*/
export function isSuitLevelOption( item: Pick<InventoryItem, "magicReferences">, encoded: string ): boolean {
	const paramId = Number( BigInt( encoded ) & OPTION_ID_MASK );
	const reference = item.magicReferences?.find( row => row.paramId === paramId );
	return suitLevelStat( paramId, reference?.optionName ) !== undefined;
}

/*
================
SuitLevelCarried

A suit level an item carries: its stat, the level, and what one level
gives in hundredths, undefined when the client was not sent the option's
row.
================
*/
export interface SuitLevelCarried {
	readonly stat: SuitLevelStat;
	readonly level: number;
	readonly amount: number | undefined;
}

/*
================
suitLevelsCarried

The suit levels an item carries, in the order an armour piece lists the
same stats. A stat at level 0 is not carried. The tooltip words each with
the game's own label for the stat (item-tooltip.ts), so no text is looked
up here.
================
*/
export function suitLevelsCarried( item: Pick<InventoryItem, "magic" | "magicReferences"> ): SuitLevelCarried[] {
	const carried: SuitLevelCarried[] = [];
	for ( const stat of SUIT_LEVEL_STATS ) {
		for ( const encoded of item.magic ) {
			const bits = BigInt( encoded ), paramId = Number( bits & OPTION_ID_MASK );
			const reference = item.magicReferences?.find( row => row.paramId === paramId );
			const level = Number( bits >> OPTION_VALUE_SHIFT );
			if ( suitLevelStat( paramId, reference?.optionName ) !== stat || level === 0 ) continue;
			carried.push( { stat, level, amount: reference?.rangeWords?.[0] } );
		}
	}
	return carried;
}
