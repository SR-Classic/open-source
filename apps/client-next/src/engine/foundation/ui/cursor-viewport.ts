/*
===========================================================================

cursor-viewport.ts - where the browser stops drawing a custom cursor

Retail always draws its own cursor (SetCursor, A15AF0). A browser does not:
Chrome replaces a custom CSS cursor with the system arrow wherever the
cursor image would reach outside the page's viewport, so along the bottom
and right edges - the skill bar's rows - the retail glyph turned into the
Windows arrow, about one image height from the edge. This owner holds the
two facts that decide it: each glyph's hotspot, and whether a glyph drawn
at a point stays inside the viewport. The cursor adapter
(runtime/platform/ui/cursor.ts) draws the glyph itself where it would not.

===========================================================================
*/
import type { WorldCursor } from "@/engine/foundation/ui/world-cursor";

// A pixel of margin for the browser's own rounding of a scaled cursor
// (display scaling and page zoom are not whole numbers).
const VIEWPORT_SLACK_PX = 1;

export type CursorImage = {
	readonly width: number;
	readonly height: number;
	readonly hotspot: readonly [number, number];
};

/*
================
cursorHotspot

The hotspot extracted with each retail cursor resource.
================
*/
export function cursorHotspot( value: WorldCursor ): readonly [number, number] {
	if ( value === 0x96 ) return [ 11, 10 ];
	if ( value === 0x98 ) return [ 2, 26 ];
	if ( value === 0x99 ) return [ 9, 6 ];
	if ( value === 0x9a ) return [ 9, 4 ];
	if ( value === 0xa6 ) return [ 0, 0 ];
	if ( value === 0xa1 ) return [ 0, 0 ];
	if ( value === 0xa3 ) return [ 15, 15 ];
	return [ 2, 1 ];
}

/*
================
cursorLeavesViewport

Whether the cursor image, drawn with its hotspot at point, reaches outside
a viewport of the given size: the places where the browser falls back to
the system arrow. An image that is not decoded yet (no size) leaves
nothing.
================
*/
export function cursorLeavesViewport(
	point: readonly [number, number],
	viewport: readonly [number, number],
	image: CursorImage
): boolean {
	if ( !(image.width > 0) || !(image.height > 0) ) return false;
	const left = point[0] - image.hotspot[0], top = point[1] - image.hotspot[1];
	return left < VIEWPORT_SLACK_PX || top < VIEWPORT_SLACK_PX ||
		left + image.width > viewport[0] - VIEWPORT_SLACK_PX ||
		top + image.height > viewport[1] - VIEWPORT_SLACK_PX;
}
