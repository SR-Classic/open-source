/*
===========================================================================

worldLayers.test.mjs - placements answer to their seasonal layer

The layer table world_layer_import.py writes is read once per game root,
an absent table is no layers, and a placement's signed uid finds the
row its 16 bits name. The resource closure follows a compound's branches.

===========================================================================
*/
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
	parseWorldLayerTable,
	placementLayer,
	readWorldLayerTable,
	parseEventZoneIds,
	STRUCTURE_SITE_LAYER,
	STRUCTURE_SITE_LAYER_BASE,
	STRUCTURE_SITE_TABLE,
	structureSiteMembers,
	WORLD_LAYER_FORMAT,
	WORLD_LAYER_TABLE
} from "../../build/world/maploader/worldLayers.mjs";
import { CPD_SIGNATURE } from "../../build/world/objects/compound.mjs";

const JANGAN = 0x61a8;

/*
================
table
================
*/
function table( placements ) {
	return JSON.stringify( {
		format: WORLD_LAYER_FORMAT,
		layers: [ { id: 5, name: "Halloween (DECO)", kind: 1, nativeEnabled: false } ],
		placements
	} );
}

test("a placement finds its layer by region and the uid's 16 bits", () => {
	const layers = parseWorldLayerTable( table( [ [ JANGAN, 7, 5 ], [ JANGAN, 0xfffe, 5 ] ] ) );
	assert.equal( placementLayer( layers, { regionId: "0x61a8", uid: 7 } ), 5 );
	assert.equal( placementLayer( layers, { regionId: "0x61a8", uid: -2 } ), 5, "a negative uid is its 16 bits" );
	assert.equal( placementLayer( layers, { regionId: "0x61a8", uid: 8 } ), undefined );
	assert.equal( placementLayer( layers, { regionId: "0x61a9", uid: 7 } ), undefined );
});

test("a row naming a layer the table lacks is refused", () => {
	assert.throws( () => parseWorldLayerTable( table( [ [ JANGAN, 7, 9 ] ] ) ), /invalid placement row/ );
	assert.throws( () => parseWorldLayerTable( '{"format":"other"}' ), /not a/ );
});

test("a game root without the table has no layers", async () => {
	const root = await mkdtemp( path.join( tmpdir(), "world-layers-" ) );
	try {
		const empty = await readWorldLayerTable( root );
		assert.equal( empty.members.size, 0 );
		const other = path.join( root, "with" );
		await mkdir( path.join( other, "Map_extracted" ), { recursive: true } );
		await writeFile( path.join( other, "Map_extracted", WORLD_LAYER_TABLE ), table( [ [ JANGAN, 7, 5 ] ] ) );
		assert.equal( (await readWorldLayerTable( other )).members.size, 1 );
	} finally {
		await rm( root, { recursive: true, force: true } );
	}
});

test("the resource closure follows a compound's branches", () => {
	const name = "x_mas_boxset01";
	const branches = [ "res/etc/x_mas/x_mas_boxset01_01.bsr", "res/etc/x_mas/x_mas_boxset01_02.bsr" ];
	const text = value => Buffer.concat( [ uint32( value.length ), Buffer.from( value, "ascii" ) ] );
	const uint32 = value => {
		const buffer = Buffer.alloc( 4 );
		buffer.writeUInt32LE( value );
		return buffer;
	};
	// JMXVCPD 0101, name and branch offsets (compound.mjs), then the name
	// and the counted branch paths.
	const header = Buffer.alloc( 40 );
	header.write( CPD_SIGNATURE, 0, "ascii" );
	const nameBlock = text( name );
	header.writeUInt32LE( 40, 12 );
	header.writeUInt32LE( 40 + nameBlock.length, 16 );
	const cpd = Buffer.concat( [ header, nameBlock, uint32( branches.length ), ...branches.map( text ) ] );
	const script = fileURLToPath( new URL( "../../analysis/cap110_asset_dependencies.mjs", import.meta.url ) );
	const run = spawnSync( process.execPath, [ script ], {
		input: JSON.stringify( [ {
			path: "compound/struct/etc/x_mas/x_mas_boxset01.cpd",
			bytes: cpd.toString( "base64" )
		} ] ),
		encoding: "utf8"
	} );
	assert.equal( run.status, 0, run.stderr );
	assert.deepEqual( JSON.parse( run.stdout ), [ branches ] );
});

// Two ObjectString.ifo rows in the shipped layout: a Jangan fortress gate
// site (object id 0x4447AC01) and a camp site, whose ground plate stays scenery.
const SITE_LIST = [
	"JMXVOBJI1000",
	"2",
	'0x4447ac01 0x00000000 71 68 0x44706985 0xb7800000 0x44ef8139 0x00000000 "STRUCTURE_POS_JA_GATE_01"',
	'0x4447ac02 0x00000000 71 68 0x44706985 0xb7800000 0x44ef8139 0x00000000 "STRUCTURE_POS_JA_HEADQUARTERS_01"'
].join( "\r\n" );

test("a fortress structure site joins its zone's own layer", async () => {
	const zones = parseEventZoneIds(
		Buffer.from(
			"\uFEFF1\t88\tSTRUCTURE_POS_JA_GATE_01\tGATE\t3\r\n0\t89\tSTRUCTURE_POS_JA_GATE_02\tGATE\t3\r\n",
			"utf16le"
		)
	);
	assert.deepEqual( [ ...zones ], [ [ "STRUCTURE_POS_JA_GATE_01", 88 ] ], "out-of-service rows name no zone" );
	assert.deepEqual( [ ...structureSiteMembers( SITE_LIST, zones ) ], [
		[ `${0x4447}:${0xac01}`, STRUCTURE_SITE_LAYER_BASE + 88 ]
	] );
	// A barricade site is drawn by nobody, whatever the table says: the
	// barricade built there is its builder's choice of model.
	const barricade = SITE_LIST.replace( "STRUCTURE_POS_JA_GATE_01", "STRUCTURE_POS_JA_BARRICADE_01" );
	assert.deepEqual(
		[ ...structureSiteMembers( barricade, new Map( [ [ "STRUCTURE_POS_JA_BARRICADE_01", 109 ] ] ) ) ],
		[ [ `${0x4447}:${0xac01}`, STRUCTURE_SITE_LAYER ] ]
	);
	// A later fortress's sites come from the port-only placement file and
	// join their zones' layers beside the native ones.
	const portOnly = [
		"JMXVOBJI1000",
		"1",
		'0x3c5e4c01 0x00000000 94 60 0x449e866d 0x41d6a68c 0x4424c24c 0x4049482b "STRUCTURE_POS_CT_FORT_STONE_01"'
	].join( "\r\n" );
	assert.deepEqual(
		[
			...structureSiteMembers(
				SITE_LIST,
				new Map( [ ...zones, [ "STRUCTURE_POS_CT_FORT_STONE_01", 371 ] ] ),
				portOnly
			)
		],
		[
			[ `${0x4447}:${0xac01}`, STRUCTURE_SITE_LAYER_BASE + 88 ],
			[ `${0x3c5e}:${0x4c01}`, STRUCTURE_SITE_LAYER_BASE + 371 ]
		]
	);
	// A site whose zone the table does not name is drawn by nobody.
	assert.deepEqual( [ ...structureSiteMembers( SITE_LIST ) ], [ [ `${0x4447}:${0xac01}`, STRUCTURE_SITE_LAYER ] ] );
	const root = await mkdtemp( path.join( tmpdir(), "world-sites-" ) );
	try {
		await mkdir( path.join( root, "Map_extracted" ), { recursive: true } );
		await writeFile( path.join( root, "Map_extracted", STRUCTURE_SITE_TABLE ), SITE_LIST, "latin1" );
		const layers = await readWorldLayerTable( root );
		// The .o2 parser gives the uid signed and the region as hex text.
		assert.equal( placementLayer( layers, { regionId: "0x4447", uid: -21503 } ), STRUCTURE_SITE_LAYER );
		assert.equal( placementLayer( layers, { regionId: "0x4447", uid: -21502 } ), undefined );
	} finally {
		await rm( root, { recursive: true, force: true } );
	}
});
