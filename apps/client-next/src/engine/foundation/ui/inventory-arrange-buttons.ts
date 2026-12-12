/*
===========================================================================

inventory-arrange-buttons.ts - the inventory's stack and sort buttons

Port-only, not native (server SRO_SR_CLASSIC_INVENTORY_SORT): two small buttons
at the left of the inventory window's
title bar, opposite its close button and at the same height. They are
drawn with art the client already ships (the stat window's plus button
and the equipment view's reset button), so nothing is added to the game
files. What a click does is the shard's
(foundation/gameplay/inventory-arrange.ts).

===========================================================================
*/
import type { UiRect } from "@/engine/contracts/ui";

export const INVENTORY_STACK_ID = "inventory-arrange:stack";
export const INVENTORY_SORT_ID = "inventory-arrange:sort";

const STACK_ART = "/assets/images/Media_extracted/interface/ifcommon/com_plus_button";
const SORT_ART = "/assets/images/Media_extracted/interface/equipment/equip_rotate_reset_button";
// The buttons' place inside the window frame: the close button stands at
// 362,10 from its corner, these mirror it from the left edge.
const BUTTON_SIZE = 16;
const BUTTON_TOP = 10;
const STACK_LEFT = 14;
const SORT_LEFT = 34;
const STACK_HELP = "Stack: merge equal items into full stacks";
const SORT_HELP = "Sort the inventory";

/*
================
InventoryArrangeButton

One button: its control id, the mode it asks for, its help line, where it
stands, and its three pictures.
================
*/
export interface InventoryArrangeButton {
	readonly id: string;
	readonly mode: 1 | 2;
	readonly help: string;
	readonly rect: UiRect;
	readonly base: string;
	readonly focus: string;
	readonly press: string;
}

/*
================
inventoryArrangeButtons

The two buttons for a window frame whose corner is at x, y.
================
*/
export function inventoryArrangeButtons( x: number, y: number ): readonly InventoryArrangeButton[] {
	return [
		{
			id: INVENTORY_STACK_ID,
			mode: 1,
			help: STACK_HELP,
			rect: [ x + STACK_LEFT, y + BUTTON_TOP, BUTTON_SIZE, BUTTON_SIZE ],
			base: STACK_ART + ".png",
			focus: STACK_ART + "_focus.png",
			press: STACK_ART + "_press.png"
		},
		{
			id: INVENTORY_SORT_ID,
			mode: 2,
			help: SORT_HELP,
			rect: [ x + SORT_LEFT, y + BUTTON_TOP, BUTTON_SIZE, BUTTON_SIZE ],
			base: SORT_ART + ".png",
			focus: SORT_ART + "_focus.png",
			press: SORT_ART + "_press.png"
		}
	];
}

/*
================
inventoryArrangeMode

The mode a control id asks for, or 0 for any other id.
================
*/
export function inventoryArrangeMode( id: string ): 0 | 1 | 2 {
	return id === INVENTORY_STACK_ID ? 1 : id === INVENTORY_SORT_ID ? 2 : 0;
}
