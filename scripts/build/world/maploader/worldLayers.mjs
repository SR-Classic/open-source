/*
===========================================================================

worldLayers.mjs - which placements belong to a seasonal world layer

The later client's seasonal decoration (Halloween towns and the other
event layers) is imported into the game root's own .o2 files by
scripts/world_layer_import.py, which also writes Map_extracted/
layerobject.json: the layers it imported and the (region, uid, layer)
of every member placement. A game root without the file has no layers.

The region bundle tags each member placement with its layer so the
client draws it only while that layer's event group is active.

A fortress structure site is a member of a layer of its own, one per
event zone (STRUCTURE_SITE_LAYER_BASE + the zone's eventzonedata id):
Map_extracted/ObjectString.ifo names the placements a gate, tower,
barricade or fort stone stands on, and the structure itself is drawn as a
world object (CICATStruct) with its own stages. Drawn from the map as
well, a destroyed gate kept a whole gate standing behind its ruin and an
unbuilt barricade site showed spikes nobody could touch. The client draws
a site's layer only while that zone's structure stands and its object is
out of view, so a fortress still shows its gates and towers from afar
(world-layers.ts structureSiteLayers). The camp and defensive sites'
ground plates are scenery and stay drawn. A site whose zone the table
does not name joins STRUCTURE_SITE_LAYER, which nobody draws.
INFERENCE, not read from a binary: the .o2 record flags these placements
(isStruct) and the client loads the same ObjectString.ifo
(SWorld_LoadMapInfo), so the original tells them apart from scenery; how
it shares their drawing with the structure is inferred from what a player
sees there.

===========================================================================
*/
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { mergeObjectStringRows, PORT_ONLY_OBJECT_STRING } from "../../server/structureZones.mjs";

export const WORLD_LAYER_TABLE = "layerobject.json";
export const WORLD_LAYER_FORMAT = "opensro-world-layers-v1";
const UID_MASK = 0xffff;
// A fortress structure site's layer is STRUCTURE_SITE_LAYER_BASE plus its
// event zone id: above every event group id, so no event switches one on.
// STRUCTURE_SITE_LAYER holds the sites whose zone the table does not name;
// the client never draws it.
export const STRUCTURE_SITE_LAYER_BASE = 0x10000;
export const STRUCTURE_SITE_LAYER = 0xffff;
export const EVENT_ZONE_TABLE = "Media_extracted/server_dep/silkroad/textdata/eventzonedata.txt";
export const STRUCTURE_SITE_TABLE = "ObjectString.ifo";
// The sites whose map placement is the standing structure's own model (a
// gate, a guard tower, the fort stone, a barricade). A camp site and an
// unbuilt defensive site place their _00 ground plate instead, which no
// structure object draws, so those stay scenery.
const STRUCTURE_BARRICADE_NAME = /^STRUCTURE_POS_[A-Z0-9]+_BARRICADE_/;
const STRUCTURE_SITE_NAME = /^STRUCTURE_POS_[A-Z0-9]+_(?:GATE|GUARD_TOWER|FORT_STONE|BARRICADE)_/;

const tables = new Map();

/*
================
parseWorldLayerTable

{ layers, members } from the table's JSON text: members maps
"region:uid" (uid as its 16 bits) to the layer id.
================
*/
export function parseWorldLayerTable( text, sourcePath = WORLD_LAYER_TABLE ) {
	const table = JSON.parse( text );
	if (
		table?.format !== WORLD_LAYER_FORMAT || !Array.isArray( table.layers ) || !Array.isArray( table.placements )
	) {
		throw new Error( `${sourcePath}: not a ${WORLD_LAYER_FORMAT} table` );
	}
	const layers = new Set( table.layers.map( layer => layer.id ) );
	const members = new Map();
	for ( const row of table.placements ) {
		const [region, uid, layer] = row;
		if ( !Number.isInteger( region ) || !Number.isInteger( uid ) || !layers.has( layer ) ) {
			throw new Error( `${sourcePath}: invalid placement row ${JSON.stringify( row )}` );
		}
		members.set( `${region}:${uid & UID_MASK}`, layer );
	}
	return { layers: table.layers, members };
}

/*
================
readWorldLayerTable

The game root's table, read once per extracted root; an absent file is
an empty table.
================
*/
export function readWorldLayerTable( sourceExtractedRoot ) {
	let table = tables.get( sourceExtractedRoot );
	if ( !table ) {
		const tablePath = path.join( sourceExtractedRoot, "Map_extracted", WORLD_LAYER_TABLE );
		const seasonal = readFile( tablePath, "utf8" ).then(
			text => parseWorldLayerTable( text, tablePath ),
			error => {
				if ( error.code === "ENOENT" ) return { layers: [], members: new Map() };
				throw error;
			}
		);
		const zones = readFile( path.join( sourceExtractedRoot, EVENT_ZONE_TABLE ) ).then(
			parseEventZoneIds,
			error => {
				if ( error.code === "ENOENT" ) return new Map();
				throw error;
			}
		);
		const sites = Promise.all( [
			readFile( path.join( sourceExtractedRoot, "Map_extracted", STRUCTURE_SITE_TABLE ), "latin1" ),
			zones,
			readFile( path.join( sourceExtractedRoot, PORT_ONLY_OBJECT_STRING ), "latin1" ).catch( error => {
				if ( error.code === "ENOENT" ) return null;
				throw error;
			} )
		] ).then(
			( [text, zoneIds, portOnly] ) => structureSiteMembers( text, zoneIds, portOnly ),
			error => {
				if ( error.code === "ENOENT" ) return new Map();
				throw error;
			}
		);
		table = Promise.all( [ seasonal, sites ] ).then( ( [layers, siteMembers] ) => ({
			layers: layers.layers,
			members: new Map( [ ...layers.members, ...siteMembers ] )
		}) );
		tables.set( sourceExtractedRoot, table );
	}
	return table;
}

/*
================
worldLayerInputsHash

One hash over the bytes of every table that decides a placement's layer:
the seasonal layer table, the structure site list and the event zone
table. An absent file hashes as empty. The region builder keys its stamp
on it, so a changed table rebuilds the regions.
================
*/
export async function worldLayerInputsHash( sourceExtractedRoot ) {
	const hash = createHash( "sha256" );
	for (
		const file of [
			path.join( "Map_extracted", WORLD_LAYER_TABLE ),
			path.join( "Map_extracted", STRUCTURE_SITE_TABLE ),
			PORT_ONLY_OBJECT_STRING,
			EVENT_ZONE_TABLE
		]
	) {
		const bytes = await readFile( path.join( sourceExtractedRoot, file ) ).catch( error => {
			if ( error.code === "ENOENT" ) return Buffer.alloc( 0 );
			throw error;
		} );
		hash.update( createHash( "sha256" ).update( bytes ).digest() );
	}
	return hash.digest( "hex" );
}

/*
================
parseEventZoneIds

eventzonedata.txt (UTF-16, tab separated): the in-service rows' zone
codename -> id, the id a structure's spawn row carries as its event zone.
================
*/
export function parseEventZoneIds( buffer ) {
	const text = new TextDecoder( "utf-16le" ).decode( buffer ).replace( /^\uFEFF/, "" );
	const ids = new Map();
	for ( const line of text.split( /\r?\n/ ) ) {
		const cols = line.split( "\t" );
		const id = Number( cols[1] );
		if ( cols[0]?.trim() !== "1" || !Number.isInteger( id ) || id <= 0 || !cols[2] ) continue;
		ids.set( cols[2].trim(), id );
	}
	return ids;
}

/*
================
structureSiteMembers

"region:uid" -> the site's layer for every fortress structure site
ObjectString.ifo places with the structure's own model (STRUCTURE_SITE_NAME):
a row's object id packs the region over the placement's 16-bit uid, and
zoneIds gives the zone id its layer is numbered by. portOnlyText is the
port-only placement file of a later fortress, when the root has one.
================
*/
/**
 * @param {string} text
 * @param {Map<string, number>} [zoneIds]
 * @param {string | null} [portOnlyText]
 */
export function structureSiteMembers( text, zoneIds = new Map(), portOnlyText = null ) {
	const members = new Map();
	for ( const row of mergeObjectStringRows( text, portOnlyText ) ) {
		if ( !STRUCTURE_SITE_NAME.test( row.name ) ) continue;
		// A barricade site places one of the barricade models, but the
		// barricade built there is whichever kind its builder chose: the map's
		// copy would stand in for another model, turned another way, until
		// the built one comes into view. Nobody draws it; the object does.
		const zone = STRUCTURE_BARRICADE_NAME.test( row.name ) ? undefined : zoneIds.get( row.name );
		members.set(
			`${row.objectId >>> 16}:${row.objectId & UID_MASK}`,
			zone === undefined ? STRUCTURE_SITE_LAYER : STRUCTURE_SITE_LAYER_BASE + zone
		);
	}
	return members;
}

/*
================
placementLayer

The layer a parsed .o2 placement belongs to, or undefined. The parser
gives regionId as hex text and uid signed.
================
*/
export function placementLayer( table, placement ) {
	return table.members.get( `${Number( placement.regionId )}:${placement.uid & UID_MASK}` );
}
