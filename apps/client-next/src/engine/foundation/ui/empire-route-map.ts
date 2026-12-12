/*
===========================================================================

empire-route-map.ts - the Empire window's rough map of the routes to a town

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The pure geometry of
the map beside the Send tab: every prepared route to the chosen town
(contracts/empire.ts EmpireOption.path) fitted into one panel, north up,
at one scale, each as a line of small squares, the chosen one last so it
lies on top. A stretch a ferry crosses is dashed. The Empire HUD
(empire-hud.ts) paints what this returns and lays the world map's
overview picture under it (world-map.ts worldMapOverviewTiles), which
uses the same map units.

A path's places are an entity's coordinates: a region id of
(regionY << 8) | regionX, and x and z inside the region, 1920 units wide.
The map counts in the world map's units, 192 to a region.

===========================================================================
*/
import type { EmpireOption } from "@/engine/contracts/empire";
import type { UiRect } from "@/engine/contracts/ui";

// A path is triples of region id, x and z.
const PATH_STRIDE = 3;
// The world map's units: 192 to a region, a tenth of the world's.
const MAP_REGION_UNITS = 192;
const WORLD_UNITS_PER_MAP_UNIT = 10;
// The panel's rim the routes keep clear of, for the towns' names.
const MAP_MARGIN = 26;
// A route never fills the panel past this many pixels per map unit: two
// towns side by side are not blown up to a whole panel.
const MAX_SCALE = 0.25;
// A line is squares this wide, set this many pixels apart; the chosen
// route's are larger and closer.
const CHOSEN_DOT = 3;
const OTHER_DOT = 2;
const CHOSEN_STEP = 2;
const OTHER_STEP = 3;
// A ferry's stretch: this many squares drawn, then this many left out.
const DASH_ON = 2;
const DASH_OFF = 3;
// The squares one route may take; a longer line sets them farther apart.
const MAX_DOTS = 700;

/*
================
EmpireMapBox

A rectangle of the world in map units: left to right eastwards, bottom to
top northwards.
================
*/
export interface EmpireMapBox {
	readonly left: number;
	readonly right: number;
	readonly bottom: number;
	readonly top: number;
}

/*
================
EmpireMapLine

One route on the map: the squares of its line.
================
*/
export interface EmpireMapLine {
	readonly variant: number;
	readonly chosen: boolean;
	readonly dots: readonly UiRect[];
}

/*
================
EmpireRouteMap

The routes of one town fitted into a panel: the part of the world the
panel shows, the pixels per map unit, the lines in painting order, and
where the routes start and end on the screen.
================
*/
export interface EmpireRouteMap {
	readonly box: EmpireMapBox;
	readonly scale: number;
	readonly lines: readonly EmpireMapLine[];
	readonly start: readonly [number, number];
	readonly end: readonly [number, number];
}

/*
================
pathPlaces

A path's places in map units, east and north.
================
*/
function pathPlaces( path: readonly number[] ): [number, number][] {
	const places: [number, number][] = [];
	for ( let at = 0; at + PATH_STRIDE <= path.length; at += PATH_STRIDE ) {
		const regionId = path[at]!;
		places.push( [
			(regionId & 255) * MAP_REGION_UNITS + path[at + 1]! / WORLD_UNITS_PER_MAP_UNIT,
			(regionId >>> 8) * MAP_REGION_UNITS + path[at + 2]! / WORLD_UNITS_PER_MAP_UNIT
		] );
	}
	return places;
}

/*
================
lineDots

The squares of one route's line through its places on the screen. The
squares are set evenly along the whole line; a ferry's stretch keeps only
some of them.
================
*/
function lineDots(
	points: readonly (readonly [number, number])[],
	ferries: readonly number[],
	chosen: boolean
): UiRect[] {
	let length = 0;
	for ( let at = 1; at < points.length; at++ ) {
		length += Math.hypot( points[at]![0] - points[at - 1]![0], points[at]![1] - points[at - 1]![1] );
	}
	const size = chosen ? CHOSEN_DOT : OTHER_DOT;
	const step = Math.max( chosen ? CHOSEN_STEP : OTHER_STEP, length / MAX_DOTS );
	const dots: UiRect[] = [];
	// How far the next square lies past the stretch's start, carried from
	// stretch to stretch so the squares stay evenly apart round a corner.
	let lead = 0;
	for ( let at = 1; at < points.length; at++ ) {
		const [ax, ay] = points[at - 1]!, [bx, by] = points[at]!;
		const reach = Math.hypot( bx - ax, by - ay ), dashed = ferries.includes( at );
		let along = lead, count = 0;
		for ( ; along <= reach; along += step, count++ ) {
			if ( dashed && count % (DASH_ON + DASH_OFF) >= DASH_ON ) continue;
			const share = reach > 0 ? along / reach : 0;
			dots.push( [
				Math.round( ax + (bx - ax) * share - size / 2 ),
				Math.round( ay + (by - ay) * share - size / 2 ),
				size,
				size
			] );
		}
		lead = along - reach;
	}
	return dots;
}

/*
================
empireRouteMap

The routes of one town inside a panel, the one with the chosen variant
drawn last. Null when no route has a path to draw: the client was not
sent one.
================
*/
export function empireRouteMap(
	options: readonly Pick<EmpireOption, "variant" | "path" | "ferries">[],
	chosen: number,
	panel: UiRect
): EmpireRouteMap | null {
	const routes = options.map( option => ({ option, places: pathPlaces( option.path ) }) ).filter( route =>
		route.places.length >= 2
	);
	if ( !routes.length ) return null;
	let left = Infinity, right = -Infinity, bottom = Infinity, top = -Infinity;
	for ( const route of routes ) {
		for ( const [x, y] of route.places ) {
			left = Math.min( left, x );
			right = Math.max( right, x );
			bottom = Math.min( bottom, y );
			top = Math.max( top, y );
		}
	}
	const scale = Math.min(
		MAX_SCALE,
		(panel[2] - 2 * MAP_MARGIN) / Math.max( 1, right - left ),
		(panel[3] - 2 * MAP_MARGIN) / Math.max( 1, top - bottom )
	);
	if ( !(scale > 0) ) return null;
	const middleX = (left + right) / 2, middleY = (bottom + top) / 2;
	const centreX = panel[0] + panel[2] / 2, centreY = panel[1] + panel[3] / 2;
	const project = ( [x, y]: readonly [number, number] ): [number, number] => [
		centreX + (x - middleX) * scale,
		centreY - (y - middleY) * scale
	];
	// The chosen route is painted last; without one, the first leads.
	const lead = routes.find( route => route.option.variant === chosen ) ?? routes[0]!;
	const ordered = [ ...routes.filter( route => route !== lead ), lead ];
	return {
		box: {
			left: middleX - panel[2] / 2 / scale,
			right: middleX + panel[2] / 2 / scale,
			bottom: middleY - panel[3] / 2 / scale,
			top: middleY + panel[3] / 2 / scale
		},
		scale,
		lines: ordered.map( route => ({
			variant: route.option.variant,
			chosen: route === lead,
			dots: lineDots( route.places.map( project ), route.option.ferries, route === lead )
		}) ),
		start: project( lead.places[0]! ),
		end: project( lead.places[lead.places.length - 1]! )
	};
}

/*
================
empireMapRect

Where a square of the world, by its left and top edge and its side in map
units, lies in a panel that shows a map.
================
*/
export function empireMapRect( map: EmpireRouteMap, panel: UiRect, left: number, top: number, side: number ): UiRect {
	return [
		Math.round( panel[0] + (left - map.box.left) * map.scale ),
		Math.round( panel[1] + (map.box.top - top) * map.scale ),
		Math.ceil( side * map.scale ) + 1,
		Math.ceil( side * map.scale ) + 1
	];
}
