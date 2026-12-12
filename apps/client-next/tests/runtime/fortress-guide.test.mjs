/*
===========================================================================

fortress-guide.test.mjs - the fortress war guide names the right step

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";

const { fortressGuide } = await import( "../../src/engine/foundation/ui/fortress-guide.ts" );

/** @type {any} */
const catalog = {
	pages: [],
	structures: new Map(),
	zones: [
		[ 84, "STRUCTURE_POS_JA_FORT_STONE_01" ],
		[ 85, "STRUCTURE_POS_JA_GUARD_TOWER_01" ],
		[ 86, "STRUCTURE_POS_JA_GUARD_TOWER_02" ],
		[ 88, "STRUCTURE_POS_JA_GATE_01" ],
		[ 109, "STRUCTURE_POS_JA_BARRICADE_01" ]
	].map( ( [id, codeName] ) => ({ id, codeName }) )
};

/**
 * @param {Record<number, number>} [down] zone id -> state word
 * @param {object} [war] extra fields of the war row
 * @returns {any}
 */
function state( /** @type {any} */ down = {}, war = {} ) {
	return {
		worldId: 7,
		worlds: [ { id: 7, code: "FORTRESS_JANGAN" } ],
		fortresses: [ { id: 1, code: "FORTRESS_JANGAN" } ],
		wars: [ { id: 1, name: "Holders", flags: 1, ...war } ],
		registered: [],
		listId: 1,
		zones: [ 84, 85, 86, 88 ].map( zone => ({
			zone,
			ref: 1,
			hp: 1,
			state: down[zone] ?? 0,
			guild: "",
			minutes: 0
		}) )
	};
}

/**
 * The guide, which these cases all expect to exist.
 * @param {any} fortress
 * @param {{ guild: string, allies: string[] }} viewer
 */
function guideOf( fortress, viewer ) {
	const guide = fortressGuide( fortress, catalog, viewer );
	assert.ok( guide );
	return guide;
}

const attacker = { guild: "Raiders", allies: [] }, defender = { guild: "Holders", allies: [] };

test("the guide follows the war from the gate to the stone, for each side", () => {
	assert.match( guideOf( state(), attacker ).step, /^Break a gate/ );
	assert.match( guideOf( state(), defender ).step, /^Hold the gates/ );
	assert.equal( guideOf( state( { 88: 1 } ), attacker ).step, "Destroy the guard towers" );
	const towersDown = { 88: 1, 85: 1, 86: 1 };
	assert.match(
		guideOf( state( towersDown, { stoneWait: 125 } ), attacker ).step,
		/attacked in 2:05$/
	);
	assert.equal( guideOf( state( towersDown ), attacker ).step, "Destroy the fortress heart" );
	assert.equal( guideOf( state( towersDown ), defender ).step, "Defend the fortress heart" );
	assert.match( guideOf( state( {}, { captureWait: 300 } ), attacker ).step, /enter again in 5:00$/ );
	const guide = guideOf( state( { 85: 1 } ), { guild: "Friends", allies: [ "Holders" ] } );
	assert.equal( guide.title, "Fortress war - defending (held by Holders)" );
	assert.equal( guide.tally, "Gates 1/1   Guard towers 1/2   Fortress heart stands" );
});

test("the heart's damage standings show only while the heart can be struck", () => {
	const towersDown = { 88: 1, 85: 1, 86: 1 };
	const heart = { ...state( towersDown ), heartStandings: "Raiders 60%, Friends 40%" };
	assert.equal( guideOf( heart, attacker ).standings, "Heart damage: Raiders 60%, Friends 40%" );
	assert.equal( guideOf( { ...state(), heartStandings: "Raiders 100%" }, attacker ).standings, undefined );
	assert.equal( guideOf( state( towersDown ), attacker ).standings, undefined );
});

test("no guide outside a running war or before the roster", () => {
	assert.equal( fortressGuide( state( {}, { flags: 0 } ), catalog, attacker ), undefined );
	assert.equal( fortressGuide( { ...state(), zones: [] }, catalog, attacker ), undefined );
	assert.equal( fortressGuide( { ...state(), worldId: 0 }, catalog, attacker ), undefined );
	assert.equal( fortressGuide( undefined, catalog, attacker ), undefined );
});
