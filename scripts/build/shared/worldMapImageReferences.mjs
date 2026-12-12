import path from "node:path";

import { normalizeAssetPath, readText, splitIndexedRowCells, textDataDir } from "./resourceIo.mjs";

const WORLD_MAP_INFO_FILE = "worldmap_mapinfo.txt";
const WORLD_MAP_LOCAL_INFO_FILE = "worldmap_localinfo.txt";
const WORLD_MAP_TILE_REGION_STEP = 4;

// The later client's M window chrome (issue #3210, the v1.188 layout), by
// its path under interface/: the big globe, the follow pin's two mode
// faces, the floor selector, the window's foot, corner and map edges, the
// guide tabs and the reverse return point's three faces (#3391). The
// v1.150 archives ship none of it but the four edges. The later-client
// import (laterClientImports.mjs) publishes it from the pinned archive.
export const LATER_WORLD_MAP_CHROME = [
	"worldmap/wmap_big_button_world",
	"worldmap/wmap_button_automatic",
	"worldmap/wmap_button_passivity",
	"worldmap/wmap_up_button",
	"worldmap/wmap_up_button_disable",
	"worldmap/wmap_down_button",
	"worldmap/wmap_down_button_disable",
	"worldmap/wmap_floor_box",
	"worldmap/wmap_floor_choice_box",
	"worldmap/wmap_floor_big_box",
	"worldmap/wmap_wnd_bottom_frame",
	"worldmap/wmap_wnd_corner_02",
	"worldmap/wmap_window_edge_1",
	"worldmap/wmap_window_edge_2",
	"worldmap/wmap_window_edge_3",
	"worldmap/wmap_window_edge_4",
	"guide/gd_area_tab_on",
	"guide/gd_area_tab_off",
	"guide/gd_monster_tab_on",
	"guide/gd_monster_tab_off",
	"guide/gd_long_index_open",
	"guide/gd_long_contents_event",
	"worldmap/map/xy_returnicon",
	"worldmap/map/xy_returnicon_focus",
	"worldmap/map/xy_returnicon_press"
];

/**
 * The same chrome as the DDJ files of a game root that carries it itself:
 * a shard whose own game data holds the later client's pictures gets them
 * published by the interface build, with no later archive at hand. A file
 * the game data lacks is simply not published, which is the v1.150 build.
 */
export function laterWorldMapChromeReferences() {
	return LATER_WORLD_MAP_CHROME.map( ( name ) => `interface/${name}.ddj` );
}

/**
 * Recover the complete native world-map image dependency closure from the two
 * shipped data tables. The world page is tiled, so its DDJ names are derived
 * from the page dimensions and region bounds instead of another allowlist.
 */
export function collectWorldMapImageReferencesFromRows( mapInfoRows, localInfoRows ) {
	const mapRows = parseTableRows( mapInfoRows );
	const localRows = parseTableRows( localInfoRows );
	const references = new Set();

	for ( const columns of mapRows ) {
		const ddjPath = columns[3] ?? "";
		if ( isDdjPath( ddjPath ) ) references.add( normalizeAssetPath( ddjPath ) );
	}
	for ( const columns of localRows ) {
		const kind = Number.parseInt( columns[1] ?? "", 10 );
		const ddjPath = columns[2] ?? "";
		if ( kind === 2 && isDdjPath( ddjPath ) ) references.add( normalizeAssetPath( ddjPath ) );
	}

	const worldRow = mapRows.find(
		( columns ) => Number.parseInt( columns[0] ?? "", 10 ) === 0 && Number.parseInt( columns[1] ?? "", 10 ) === 0
	);
	if ( !worldRow ) throw new Error( `${WORLD_MAP_INFO_FILE} has no world-page row (id=0, kind=0).` );

	const tileReferences = deriveWorldTileReferences( worldRow );
	for ( const ddjPath of tileReferences ) references.add( ddjPath );

	return {
		references: [ ...references ].sort(),
		tileReferences,
		mapPageReferences: uniqueSorted(
			mapRows.map( ( columns ) => columns[3] ?? "" ).filter( isDdjPath ).map( normalizeAssetPath )
		),
		overlayReferences: uniqueSorted(
			localRows
				.filter( ( columns ) => Number.parseInt( columns[1] ?? "", 10 ) === 2 )
				.map( ( columns ) => columns[2] ?? "" )
				.filter( isDdjPath )
				.map( normalizeAssetPath )
		)
	};
}

export async function collectWorldMapImageReferences() {
	const [mapInfoText, localInfoText] = await Promise.all( [
		readText( path.join( textDataDir, WORLD_MAP_INFO_FILE ) ),
		readText( path.join( textDataDir, WORLD_MAP_LOCAL_INFO_FILE ) )
	] );
	return collectWorldMapImageReferencesFromRows(
		mapInfoText.split( /\r?\n/ ),
		localInfoText.split( /\r?\n/ )
	);
}

function deriveWorldTileReferences( columns ) {
	const textureWidth = requirePositiveInteger( columns[4], "world texture width" );
	const textureHeight = requirePositiveInteger( columns[5], "world texture height" );
	const drawWidth = requirePositiveInteger( columns[8], "world draw width" );
	const drawHeight = requirePositiveInteger( columns[9], "world draw height" );
	const regionLeft = requireInteger( columns[10], "world left region" );
	const regionTop = requireInteger( columns[11], "world top region" );
	if ( drawWidth % textureWidth !== 0 || drawHeight % textureHeight !== 0 ) {
		throw new Error(
			`${WORLD_MAP_INFO_FILE} world-page dimensions do not form a whole tile grid: ` +
				`${drawWidth}x${drawHeight} / ${textureWidth}x${textureHeight}.`
		);
	}

	const references = [];
	for ( let column = 0; column < drawWidth / textureWidth; column += 1 ) {
		for ( let row = 0; row < drawHeight / textureHeight; row += 1 ) {
			const tileA = regionLeft + WORLD_MAP_TILE_REGION_STEP * column;
			const tileB = regionTop - WORLD_MAP_TILE_REGION_STEP * row;
			references.push( `interface/worldmap/map/map_world_${tileA}x${tileB}.ddj` );
		}
	}
	return references;
}

function parseTableRows( lines ) {
	return lines
		.map( ( line ) => line.trim() )
		.filter( ( line ) => line.length > 0 && !line.startsWith( "//" ) )
		.map( splitIndexedRowCells )
		.filter( ( columns ) => /^\d+$/.test( columns[0] ?? "" ) );
}

function isDdjPath( value ) {
	return typeof value === "string" && /\.ddj$/i.test( value.trim() );
}

function requirePositiveInteger( value, label ) {
	const parsed = requireInteger( value, label );
	if ( parsed <= 0 ) {
		throw new Error( `${WORLD_MAP_INFO_FILE} ${label} must be positive; got ${JSON.stringify( value )}.` );
	}
	return parsed;
}

function requireInteger( value, label ) {
	const parsed = Number( value );
	if ( !Number.isInteger( parsed ) ) {
		throw new Error( `${WORLD_MAP_INFO_FILE} ${label} must be an integer; got ${JSON.stringify( value )}.` );
	}
	return parsed;
}

function uniqueSorted( values ) {
	return [ ...new Set( values ) ].sort();
}
