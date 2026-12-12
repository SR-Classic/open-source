/*
===========================================================================

auraking-layout.ts - the shapes of the target marker and of AuraKing's icons

Port-only, not native (server SRO_SR_CLASSIC_AURAKING). Pure measures: the
arrow over the selected target, the ring of lights under it, and where a
character's AuraKing icons stand over its name board. Everything is an
offset from the character's anchor, so the interface draws it once and the
renderer carries it along with the character; nothing here moves by itself.

===========================================================================
*/
import type { UiQuad, UiRect } from "@/engine/contracts/ui";

// The control ids of AuraKing's window all start with this.
export const AURAKING_PREFIX = "auraking:";
export const AURAKING_OPEN_ID = "auraking:open";

// The arrow: rows of this height, the top one this wide, each next one
// narrower by twice the step, down to the point.
const ARROW_ROW = 2;
const ARROW_WIDTH = 16;
const ARROW_STEP = 1;
// The shaft over the head of the arrow.
const ARROW_SHAFT_WIDTH = 6;
const ARROW_SHAFT_HEIGHT = 8;
// The dark rim around the marker's shapes, in pixels.
const MARKER_RIM = 1;
// The ring: this many lights of this edge on the footprint's circle.
export const TARGET_RING_LIGHTS = 16;
const RING_LIGHT = 4;
// How far over the board's top row the lowest shape stands.
export const AURAKING_BOARD_GAP = 4;
// Between two icons, and around a debuff's frame.
const ICON_GAP = 2;
const ICON_FRAME = 1;

export const TARGET_MARKER_ENEMY = [ 1, 0.18, 0.14, 1 ] as const;
export const TARGET_MARKER_OTHER = [ 1, 0.84, 0.3, 1 ] as const;
const MARKER_RIM_COLOR = [ 0, 0, 0, 0.75 ] as const;
export const AURAKING_BUFF_FRAME = [ 0, 0, 0, 0.75 ] as const;
export const AURAKING_DEBUFF_FRAME = [ 0.95, 0.2, 0.15, 1 ] as const;

/*
================
MarkerShape

One plain rectangle of a marker, as an offset from its anchor.
================
*/
export interface MarkerShape {
	readonly rect: UiRect;
	readonly color: UiQuad["color"];
}

/*
================
targetMarkerHeight

How tall the arrow is, for whatever stands above it.
================
*/
export function targetMarkerHeight(): number {
	return ARROW_SHAFT_HEIGHT + Math.ceil( ARROW_WIDTH / (2 * ARROW_STEP) / ARROW_ROW ) * ARROW_ROW + 2 * MARKER_RIM;
}

/*
================
targetMarkerArrow

The arrow pointing down at the target, its point at bottom (an offset
from the name board's anchor): a shaft and a head that narrows row by row,
each over a dark rim so it reads against any ground.
================
*/
export function targetMarkerArrow( bottom: number, color: UiQuad["color"] ): MarkerShape[] {
	const rows: UiRect[] = [];
	const head = Math.ceil( ARROW_WIDTH / (2 * ARROW_STEP) / ARROW_ROW );
	const top = bottom - MARKER_RIM - head * ARROW_ROW - ARROW_SHAFT_HEIGHT;
	rows.push( [ -ARROW_SHAFT_WIDTH / 2, top, ARROW_SHAFT_WIDTH, ARROW_SHAFT_HEIGHT ] );
	for ( let row = 0; row < head; row++ ) {
		const width = ARROW_WIDTH - row * 2 * ARROW_STEP * ARROW_ROW;
		rows.push( [ -width / 2, top + ARROW_SHAFT_HEIGHT + row * ARROW_ROW, width, ARROW_ROW ] );
	}
	return [
		...rows.map( ( r ): MarkerShape => ({
			rect: [ r[0] - MARKER_RIM, r[1] - MARKER_RIM, r[2] + 2 * MARKER_RIM, r[3] + 2 * MARKER_RIM ],
			color: MARKER_RIM_COLOR
		}) ),
		...rows.map( ( rect ): MarkerShape => ({ rect, color }) )
	];
}

/*
================
targetMarkerRing

The ring under the target: for every light its place on the footprint's
circle ([x, z] in footprint radii) and its two shapes, rim then colour.
================
*/
export function targetMarkerRing(
	color: UiQuad["color"]
): { readonly at: readonly [number, number]; readonly shapes: readonly MarkerShape[]; }[] {
	const edge = RING_LIGHT + 2 * MARKER_RIM;
	return Array.from( { length: TARGET_RING_LIGHTS }, ( _, index ) => {
		const angle = index / TARGET_RING_LIGHTS * 2 * Math.PI;
		return {
			at: [ Math.sin( angle ), Math.cos( angle ) ] as const,
			shapes: [
				{ rect: [ -edge / 2, -edge / 2, edge, edge ] as const, color: MARKER_RIM_COLOR },
				{ rect: [ -RING_LIGHT / 2, -RING_LIGHT / 2, RING_LIGHT, RING_LIGHT ] as const, color }
			]
		};
	} );
}

/*
================
auraKingIconRects

Where count icons of this edge stand: one row, centred over the anchor,
its lower edge at bottom.
================
*/
export function auraKingIconRects( count: number, size: number, bottom: number ): UiRect[] {
	const width = count * size + (count - 1) * ICON_GAP;
	return Array.from(
		{ length: count },
		( _, index ): UiRect => [ -Math.floor( width / 2 ) + index * (size + ICON_GAP), bottom - size, size, size ]
	);
}

/*
================
auraKingIconFrame

The frame behind an icon.
================
*/
export function auraKingIconFrame( rect: UiRect ): UiRect {
	return [ rect[0] - ICON_FRAME, rect[1] - ICON_FRAME, rect[2] + 2 * ICON_FRAME, rect[3] + 2 * ICON_FRAME ];
}
