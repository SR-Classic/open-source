/*
===========================================================================

durability-warning.ts - the column of worn-out equipment beside the HUD

Paints CIFDurabilityErr (foundation/ui/durability-warning.ts owns which
items it lists): one authored static per listed item, the item's icon
under the broken sheet or the blinking warning sheet, and a hover region
whose help is the static's native text. The blink shares the inventory
slots' phase, so the column asks the same ItemSlotContext for it.

===========================================================================
*/
import type { UiFrame } from "./frame-contract";
import type { ItemSlotContext } from "./item-slot";
import { authoredRect, type AuthoredControl } from "@/engine/foundation/ui/authored-layout";
import { durabilityWarnings } from "@/engine/foundation/ui/durability-warning";
import { equipmentWarningUv } from "@/engine/foundation/ui/item-equipment-overlay";
import { image } from "./draw";

const ICON_ROOT = "/assets/images/Media_extracted/icon/";
const BROKEN_SHEET = ICON_ROOT + "icon_item_broken.png";
const WARNING_SHEET = ICON_ROOT + "icon_item_warning.png";
// Where the column sits: this far from the right screen edge, and this
// far down. Port-only, not native: the
// interface layout puts the window at width - 42, 224, where it covers the
// 40 pixel guide symbols the port draws at width - 46 (event guide 179,
// academy 249, SR-Classic Menu 319). The column is moved two of its own
// 35 pixel steps to the left and starts under the lowest of those symbols
// (319 + 40 + 5), so it is clear of them however many items it lists.
export const DURABILITY_WARNING_RIGHT = 112;
export const DURABILITY_WARNING_TOP = 364;
// The layout's statics, top to bottom (ids 0..7, 35 pixels apart).
export const DURABILITY_WARNING_CELLS = [
	"GDR_EQUIP_ERR_0",
	"GDR_EQUIP_ERR_1",
	"GDR_EQUIP_ERR_2",
	"GDR_EQUIP_ERR_3",
	"GDR_EQUIP_ERR_4",
	"GDR_EQUIP_ERR_5",
	"GDR_EQUIP_ERR_6",
	"GDR_EQUIP_ERR_7"
] as const;

/*
================
durabilityWarningColumn

cells are the layout's statics in id order (GDR_EQUIP_ERR_0 first); ox
and oy are the window's origin. caption is the PARAM_DUR text.
================
*/
export function durabilityWarningColumn(
	frame: UiFrame,
	slots: ItemSlotContext,
	{ cells, ox, oy, caption }: {
		cells: readonly (AuthoredControl | undefined)[];
		ox: number;
		oy: number;
		caption: string;
	}
) {
	const warnings = durabilityWarnings( slots.gameplay?.inventory ?? [] );
	for ( let index = 0; index < warnings.length; index++ ) {
		const cell = cells[index], warning = warnings[index]!;
		if ( !cell ) return;
		const r = authoredRect( cell, ox, oy ), icon = slots.iconPath( warning.item.icon );
		if ( icon ) image( frame, { r, path: icon } );
		if ( warning.broken ) image( frame, { r, path: BROKEN_SHEET } );
		else {
			// 0x6F2D80: only a warned static follows the blink phase.
			slots.warningShown();
			image( frame, { r, path: WARNING_SHEET, uv: equipmentWarningUv( slots.warningPhase ) } );
		}
		// 0x6F34A9: the static's text is "%s : %d" of PARAM_DUR and the
		// durability. Inference: a 32 pixel static cannot hold that line, so
		// it is offered as the hover help the other HUD icons use.
		const help = caption + " : " + warning.durability;
		frame.controls.push( {
			id: "durability-warning:" + index,
			kind: "region",
			label: help,
			helpText: help,
			rect: r
		} );
	}
}
