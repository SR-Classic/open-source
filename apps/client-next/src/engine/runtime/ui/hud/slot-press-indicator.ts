/*
===========================================================================

slot-press-indicator.ts - the gold frame a pressed digit key leaves on its
shortcut slot

Native (v1.150 client): the quick slot bar's key entry 572990 takes the
digit keys 1..0 of the page shown. Before it uses the slot it calls
572350, which moves the bar's one indicator window (child 200 of
ifunderbar, GDR_QS_INIDCTION, interface\underbar\ub_slot_arrow.ddj, a 40x40
gold frame) to the slot less (4, 3), shows it and fades it from alpha 255
to 0 over 4.0 seconds (53cf90 with the float at 0xbd9000). The frame comes
even for an empty slot. A key above 10 (Space and a digit: the extended
bar) uses its slot without it. There is one indicator, so the next press
moves it and starts the fade again; at the end it stays, invisible.

This module owns which bar position was pressed last and when, on the
clock the quick slots' cooldowns use; ui.ts draws the frame. It is not
the queued skill's pulsing outline (skill-press-feedback.ts), which lies
inside the icon and is an addition of the port.

===========================================================================
*/

// The fade's length (0xbd9000: 4.0 seconds).
export const SLOT_PRESS_FADE_MS = 4000;
// The frame's place against the slot's icon (572350: x - 4, y - 3) and its
// size (GDR_QS_INIDCTION's rect).
export const SLOT_PRESS_OFFSET_X = -4;
export const SLOT_PRESS_OFFSET_Y = -3;
export const SLOT_PRESS_SIZE = 40;
// The bar positions a digit key reaches: 1..9, and 10 for the key 0.
const FIRST_KEY = 1;
const LAST_KEY = 10;

/*
================
SlotPressFrame

The frame to draw: over the slot of digit key key, at alpha (1 at the
press, 0 when the fade ends).
================
*/
export interface SlotPressFrame {
	readonly key: number;
	readonly alpha: number;
}

/*
================
createSlotPressIndicator
================
*/
export function createSlotPressIndicator() {
	let pressed: { key: number; atMs: number; } | null = null;

	/*
	================
	frame

	The frame at nowMs, or null once it has faded out.
	================
	*/
	function frame( nowMs: number ): SlotPressFrame | null {
		if ( !pressed ) return null;
		const t = nowMs - pressed.atMs;
		if ( t < 0 || t >= SLOT_PRESS_FADE_MS ) return null;
		return { key: pressed.key, alpha: 1 - t / SLOT_PRESS_FADE_MS };
	}

	return {
		/*
		================
		press

		A digit key of the page shown (1..10) pressed at nowMs. Any other
		number leaves the frame as it is.
		================
		*/
		press( key: number, nowMs: number ) {
			if ( !Number.isInteger( key ) || key < FIRST_KEY || key > LAST_KEY ) return;
			pressed = { key, atMs: nowMs };
		},
		frame,
		/*
		================
		active

		Whether the frame still fades, so the bar repaints.
		================
		*/
		active( nowMs: number ) {
			return frame( nowMs ) !== null;
		}
	};
}
