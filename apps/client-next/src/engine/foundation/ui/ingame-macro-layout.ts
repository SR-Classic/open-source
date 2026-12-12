/*
===========================================================================

ingame-macro-layout.ts - the measures the Ingame Macro's window is built on

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The window
(runtime/ui/hud/ingame-macro-hud.ts) and its Party tab
(runtime/ui/hud/ingame-macro-party.ts) are drawn on the same grid: a row
of eight skill places sets the window's width, and both use the same
heights for a line of text, a button and a row of a list.

===========================================================================
*/

// A skill place and the gap between two.
export const INGAME_MACRO_SLOT = 40;
export const INGAME_MACRO_SLOT_GAP = 8;
// The lists are one row of eight places (INGAME_MACRO_SEQUENCE_SLOTS) and
// seven gaps; the window is as wide as that row.
export const INGAME_MACRO_INNER = 376;
// The gap between two parts, and the heights of a line of text, a button,
// a settings row and a row of an open list.
export const INGAME_MACRO_GAP = 14;
export const INGAME_MACRO_LABEL = 20;
export const INGAME_MACRO_BUTTON_HEIGHT = 25;
export const INGAME_MACRO_ROW = 28;
export const INGAME_MACRO_OPTION_HEIGHT = 18;
export const INGAME_MACRO_PAGE_BUTTON_WIDTH = 80;
// The band behind what is being worked on, and the fill of a skill place.
export const INGAME_MACRO_ACTIVE_BAND = [ 1, 0.84, 0.5, 0.18 ] as const;
export const INGAME_MACRO_SLOT_FILL = [ 0.02, 0.02, 0.02, 0.9 ] as const;

/*
================
IngameMacroSettingsRow

One settings row with a combo box: its key (the open list is named by
it), its name, the id prefix of its choices, the choices as [value,
caption], the chosen value, and what the row shows when that is not a
choice's caption.
================
*/
export interface IngameMacroSettingsRow {
	readonly key: string;
	readonly name: string;
	readonly prefix: string;
	readonly options: readonly (readonly [string, string, ...string[]])[];
	readonly chosen: string;
	readonly value?: string;
}
