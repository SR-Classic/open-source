/*
===========================================================================

material-degree.ts - the degree numeral on an alchemy material's icon

Port-only, not native (server SRO_SR_CLASSIC_MATERIAL_DEGREE): the original
tells a stone's or a tablet's degree only in
its tooltip. With the switch on, the degree is drawn as a Roman numeral,
as text, over the bottom left of the icon; the stack amount keeps its
place at the top left and the icon pictures are not touched.

Only material whose item row carries a degree shows one: lucky powder,
magic and attribute stones, tablets, elements and repair stones hold it
in their class column (itemClass 7 = seventh degree). Elixirs (their
class is the A/B grade), monster materials (class always 1) and rondos
have no degree in the data and stay bare, as do weapons, armour and
accessories, whose degree is not asked for here.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { UiRect } from "@/engine/contracts/ui";

// The type words (TID 3/3/x/y packed, bit 0 masked) of the material that
// carries its degree in the class column.
const DEGREE_MATERIAL_TYPES = [
	0x156c, // 3/3/10/2 lucky powder
	0x0dec, // 3/3/11/1 magic stone
	0x15ec, // 3/3/11/2 attribute stone
	0x1dec, // 3/3/11/3 magic and attribute tablet
	0x2dec, // 3/3/11/5 element
	0x3dec // 3/3/11/7 repair stone
] as const;
const TYPE_WORD_MASK = 0xfffe;
// The highest degree written; a class beyond it is no degree.
export const MATERIAL_DEGREE_MAX = 20;
const ROMAN = [ [ 10, "X" ], [ 9, "IX" ], [ 5, "V" ], [ 4, "IV" ], [ 1, "I" ] ] as const;
// The numeral's line inside the slot: one pixel in from the left edge,
// its 12 px line ending one pixel above the bottom edge.
const NUMERAL_LEFT = 1;
const NUMERAL_LINE = 12;
const NUMERAL_BOTTOM = 1;

/*
================
romanNumeral

1..MATERIAL_DEGREE_MAX as a Roman numeral; anything else is "".
================
*/
export function romanNumeral( value: number ): string {
	if ( !Number.isInteger( value ) || value < 1 || value > MATERIAL_DEGREE_MAX ) return "";
	let rest = value, out = "";
	for ( const [amount, letters] of ROMAN ) {
		while ( rest >= amount ) {
			out += letters;
			rest -= amount;
		}
	}
	return out;
}

/*
================
materialDegree

The degree an alchemy material shows on its icon, or 0: the item is no
such material, or its row is not known.
================
*/
export function materialDegree(
	item: Partial<Pick<InventoryItem, "typeFlags" | "tooltip">> | undefined
): number {
	if ( item?.typeFlags === undefined ) return 0;
	const type = item.typeFlags & TYPE_WORD_MASK;
	if ( !DEGREE_MATERIAL_TYPES.some( word => word === type ) ) return 0;
	const degree = item.tooltip?.fields["itemClass"] ?? 0;
	return Number.isInteger( degree ) && degree >= 1 && degree <= MATERIAL_DEGREE_MAX ? degree : 0;
}

/*
================
materialDegreeRect

Where the numeral's line stands in a slot.
================
*/
export function materialDegreeRect( slot: UiRect ): UiRect {
	return [
		slot[0] + NUMERAL_LEFT,
		slot[1] + slot[3] - NUMERAL_LINE - NUMERAL_BOTTOM,
		slot[2] - NUMERAL_LEFT,
		NUMERAL_LINE
	];
}
