/*
===========================================================================

eu-team-suit.test.mjs - the server's SRO_SR_CLASSIC_EU_TEAM_SUIT

Port-only, not native. The original attaches the
fortress resource to a player body only when it is a Chinese one
(8E8F30..8E8F42), after 8E8830 has taken every body's armour: a European
player stands in a team match without clothes. With the server's rule a
European player wears the resource of the own race and sex; off is native.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { assembleEquipmentAppearance } = await import(
	sourceFileUrl( "src/engine/foundation/animation/equipment-appearance.ts" ).href
);

const BODIES = [
	[ "CHAR_CH_MAN_ADVENTURER", "CH_M" ],
	[ "CHAR_CH_WOMAN_ADVENTURER", "CH_W" ],
	[ "CHAR_EU_MAN_NOBLE", "EU_M" ],
	[ "CHAR_EU_WOMAN_NOBLE", "EU_W" ]
];
// 8E8EF0's material sets: 3 and 4 are the two teams.
const TEAMS = [ 3, 4 ];

/*
================
dress

The fortress clothing as buildDefaultWear.mjs publishes it: one entry per
race, sex and material set.
================
*/
function dress() {
	/** @type {Record<string, any>} */
	const fortressWear = {};
	for ( const [, prefix] of BODIES ) {
		for ( const set of [ 0, ...TEAMS ] ) {
			fortressWear[prefix + "_" + set] = {
				glb: "/assets/char/equipment/fortress_" + prefix.toLowerCase() + "_" + set + ".glb",
				parts: [ "FORT" ],
				covers: {}
			};
		}
	}
	return { equipment: {}, defaultWear: {}, fortressWear };
}

/*
================
teamClothes

The fortress models one player body draws in a team's clothes.
================
*/
function teamClothes( codename, fortressIndex, euTeamSuit ) {
	return assembleEquipmentAppearance( {
		resource: { codename, cover: {} },
		dress: dress(),
		equipment: [],
		avatars: [],
		hwanHair: false,
		mounted: false,
		weaponHidden: false,
		attachmentsHidden: false,
		fortressIndex,
		player: true,
		ownerless: false,
		committedWear: [],
		freezeWear: true,
		euTeamSuit
	} ).parts.map( part => part.model ).filter( model => model.includes( "fortress" ) );
}

test("off is native: only Chinese players wear the team clothes", () => {
	for ( const [codename, prefix] of BODIES ) {
		for ( const team of TEAMS ) {
			const want = prefix.startsWith( "CH" ) ?
				[ "/assets/char/equipment/fortress_" + prefix.toLowerCase() + "_" + team + ".glb" ] :
				[];
			assert.deepEqual( teamClothes( codename, team, undefined ), want, prefix + " team " + team );
			assert.deepEqual( teamClothes( codename, team, false ), want, prefix + " team " + team );
		}
	}
});

test("with the rule every body wears the clothes of its race, sex and team", () => {
	for ( const [codename, prefix] of BODIES ) {
		for ( const team of TEAMS ) {
			assert.deepEqual(
				teamClothes( codename, team, true ),
				[ "/assets/char/equipment/fortress_" + prefix.toLowerCase() + "_" + team + ".glb" ],
				prefix + " team " + team
			);
		}
		// Outside a team match nobody wears them, rule or not.
		assert.deepEqual( teamClothes( codename, -1, true ), [] );
	}
});
