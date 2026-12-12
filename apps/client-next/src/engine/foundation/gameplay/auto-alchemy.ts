/*
===========================================================================

auto-alchemy.ts - the goals the Auto Alchemy window lets a player set

Port-only, not native (server SRO_SR_CLASSIC_AUTO_ALCHEMY). No state and
no drawing: what a stone can make of a white stat, as this very item's
tooltip shows it, and which of the bag's items an entry of the list means.

A stone sets a white stat to one of six stored values. What the tooltip
shows for one of them depends on the item's own range: most stats read 22,
41, 61, 80 and 100 %, but a critical of 3 to 16 reads 23, 38, 61, 76 and
100 %, and a narrow parry only 0 and 100 %. So a goal is never a free
percentage: the window offers the percentages this item's tooltip can show
after a stone, and the server is told the least stored value that reads
as the chosen one.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import { itemTooltipStats } from "@/engine/foundation/ui/item-tooltip-stats";

// The Auto Alchemy window's item places: the prefix, the bag slot, and for a
// line of the list ":" and its place. Hovered, they show the bag's item.
export const AUTO_ALCHEMY_ITEM_PREFIX = "auto-alchemy-item:";

// The stored values a stone can set (the server's variance roll).
const STONE_VALUES = [ 0, 7, 13, 19, 25, 31 ] as const;
const VALUE_COUNT = 32;
const VALUE_BITS = 5;
const STAT_FIELDS = 7;

// The tooltip row of each place of the variance word, by equipment kind
// (item-tooltip-stats.ts). Durability has no stone and is left out.
const WEAPON_ROWS = {
	1: "PARAM_PHYSICAL_SPECIALIZE",
	2: "PARAM_MAGICAL_SPECIALIZE",
	3: "PARAM_HR",
	4: "PARAM_PA",
	5: "PARAM_MA",
	6: "PARAM_CRITICAL"
} as const;
const SHIELD_ROWS = {
	1: "PARAM_PHYSICAL_SPECIALIZE",
	2: "PARAM_MAGICAL_SPECIALIZE",
	3: "PARAM_BLOCKING",
	4: "PARAM_PD",
	5: "PARAM_MD"
} as const;
const ARMOR_ROWS = {
	1: "PARAM_PHYSICAL_SPECIALIZE",
	2: "PARAM_MAGICAL_SPECIALIZE",
	3: "PARAM_PD",
	4: "PARAM_MD",
	5: "PARAM_ER"
} as const;
const ACCESSORY_ROWS = { 0: "PARAM_PR", 1: "PARAM_MR" } as const;

/*
================
AutoAlchemyStat

One white stat of an item that can be set: its place in the variance word,
the text key of its name, the percentage it shows now, and what can be
chosen for it, lowest first.
================
*/
export interface AutoAlchemyStat {
	readonly index: number;
	readonly key: string;
	readonly now: number;
	readonly choices: readonly { readonly value: number; readonly percent: number; }[];
}

/*
================
statRows
================
*/
function statRows( typeFlags: number ): Readonly<Record<number, string>> {
	const kind = (typeFlags >>> 7) & 15;
	if ( kind === 6 ) return WEAPON_ROWS;
	if ( kind === 4 ) return SHIELD_ROWS;
	if ( kind === 5 || kind === 12 ) return ACCESSORY_ROWS;
	return ARMOR_ROWS;
}

/*
================
grades

The percentages the tooltip shows for an item whose stats all hold value,
by row.
================
*/
function grades( item: InventoryItem, value: number ): Map<string, number> {
	let variance = 0n;
	for ( let i = 0; i < STAT_FIELDS; i++ ) variance |= BigInt( value ) << BigInt( i * VALUE_BITS );
	const shown = new Map<string, number>();
	for ( const row of itemTooltipStats( { ...item, variance: String( variance ) }, key => key ) ) {
		// The last part of a row with a grade: "... (+41%)".
		const grade = /\(\+(-?\d+)%\)$/.exec( row.value );
		if ( grade ) shown.set( row.value.slice( 0, row.value.indexOf( " " ) ), Number( grade[1] ) );
	}
	return shown;
}

/*
================
autoAlchemyStats

What can be set for the stats at these places of the item. A stat the item
does not have, or that no stone can change, is left out.
================
*/
export function autoAlchemyStats( item: InventoryItem, places: readonly number[] ): AutoAlchemyStat[] {
	const rows = statRows( item.typeFlags ), bits = BigInt( item.variance );
	const shown = Array.from( { length: VALUE_COUNT }, ( _, value ) => grades( item, value ) );
	const stats: AutoAlchemyStat[] = [];
	for ( const index of places ) {
		const key = rows[index];
		if ( !key || !shown[VALUE_COUNT - 1]!.has( key ) ) continue;
		// A row whose stat is nothing at its worst is not drawn at all.
		const at = ( value: number ) => shown[value]!.get( key ) ?? 0;
		const choices: { value: number; percent: number; }[] = [];
		let best = at( 0 );
		for ( const stone of STONE_VALUES ) {
			const percent = at( stone );
			if ( percent <= best ) continue;
			best = percent;
			// The least value that reads the same: an item that dropped with it is done.
			const value = shown.findIndex( ( _, v ) => at( v ) >= percent );
			choices.push( { value, percent } );
		}
		if ( !choices.length ) continue;
		stats.push( {
			index,
			key,
			now: at( Number( bits >> BigInt( index * VALUE_BITS ) & BigInt( VALUE_COUNT - 1 ) ) ),
			choices
		} );
	}
	return stats;
}

/*
================
AutoAlchemySight

How an entry of the list knows its item again: where it was last seen and
everything that tells it from another of its kind.
================
*/
export interface AutoAlchemySight {
	readonly slot: number;
	readonly refObjId: number;
	readonly look: string;
}

/*
================
autoAlchemySight
================
*/
export function autoAlchemySight( item: InventoryItem ): AutoAlchemySight {
	return {
		slot: item.slot,
		refObjId: item.refObjId,
		look: [ item.plus, item.variance, ...item.magic ].join( "|" )
	};
}

/*
================
autoAlchemyFollow

Where an entry's item is now: on its slot unchanged, unchanged on another
slot, or changed on its slot (a fuse changed it). Null when it is gone.
taken are the slots other entries hold. pinned says the item cannot have
left its slot (its list runs, and the server bars moving a listed item):
a change on its slot is then a fuse, though another item of its kind may
look as it did (several shields of one kind).
================
*/
export function autoAlchemyFollow(
	sight: AutoAlchemySight,
	bag: readonly InventoryItem[],
	taken: ReadonlySet<number>,
	pinned = false
): AutoAlchemySight | null {
	const same = bag.filter( item => item.refObjId === sight.refObjId && !taken.has( item.slot ) );
	const here = same.find( item => item.slot === sight.slot );
	if ( here && autoAlchemySight( here ).look === sight.look ) return sight;
	if ( pinned ) return here ? autoAlchemySight( here ) : null;
	const moved = same.find( item => autoAlchemySight( item ).look === sight.look ) ?? here;
	return moved ? autoAlchemySight( moved ) : null;
}
