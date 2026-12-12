/*
===========================================================================

durability-warning.ts - which worn items the durability warning column shows

The native column is CIFDurabilityErr (ginterface GDR_EQUIP_DUR_ERROR_WND,
id 34, resinfo ifdurabilityerr.txt): eight 32x32 statics stacked 35 pixels
apart. Its refresh walks the equipment slots 0..7 in order (helm, mail,
shoulder, gauntlet, pants, boots, weapon, shield) and gives every worn
item that is nearly or fully worn out the next free static, so the column
is packed from the top and never has a gap. A static shows the item's own
icon under the same broken or blinking warning sheet the inventory slot
draws, and carries "<PARAM_DUR> : <durability>" as its text. The
accessory slots are never walked. This module owns the reading; the
runtime draws it with the authored rects.

Addresses are from SRO_Client.exe (sha256 f6580bf6...d3a2):
the refresh is 0x6F32D0, the blink step 0x6F2D80, called from the main
interface's 80 ms timer at 0x687BE7 with the phase the inventory uses.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";

// 0x6F3526: the refresh loop ends after slot 7, and the layout has eight statics.
export const DURABILITY_WARNING_SLOTS = 8;
// 0x6F33D5: an item above this durability is not listed.
export const DURABILITY_WARNING_MAX = 6;

/*
================
DurabilityWarning

One static of the column: the worn item, and whether it is broken
(durability 0, the still sheet) or only warned (the blinking sheet).
================
*/
export interface DurabilityWarning {
	readonly item: InventoryItem;
	readonly broken: boolean;
	readonly durability: number;
}

/*
================
skippedKind

0x6F33A3..0x6F33B8: an item whose type word has bit 1 clear, type id 1
equal to 3 and type id 2 equal to 3 is passed over. That is ammunition
sitting in the shield slot, which has no durability to lose.
================
*/
function skippedKind( typeFlags: number ) {
	return (typeFlags & 2) === 0 && (typeFlags & 0x1c) === 0xc && (typeFlags & 0x60) === 0x60;
}

/*
================
durabilityWarnings

The column's content, top to bottom. An item without a maximum
durability is not listed (0x6F33C5), nor one whose durability the
client has not been told.
================
*/
export function durabilityWarnings( inventory: readonly InventoryItem[] ): DurabilityWarning[] {
	const warnings: DurabilityWarning[] = [];
	for ( let slot = 0; slot < DURABILITY_WARNING_SLOTS; slot++ ) {
		const item = inventory.find( row => row.slot === slot );
		if ( !item || skippedKind( item.typeFlags ) ) continue;
		if ( (item.tooltip?.fields?.maxDurability ?? 0) <= 0 ) continue;
		const durability = item.durability;
		if ( durability === undefined || durability > DURABILITY_WARNING_MAX ) continue;
		warnings.push( { item, broken: durability === 0, durability } );
	}
	return warnings;
}
