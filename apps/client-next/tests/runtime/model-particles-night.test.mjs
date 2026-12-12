/*
===========================================================================

model-particles-night.test.mjs - an ambient particle may carry the night flag

A map lantern's .bsr (res/artifact/china/jangan/cj_pal_lamp.bsr) hangs its
light on the ambient set with the night flag. Used as an NPC's model it
must load, or the whole NPC manifest is refused.

===========================================================================
*/
import assert from "node:assert/strict";
import { test } from "node:test";
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";

const { ambientModelParticles } = await import(
	sourceFileUrl( "src/engine/foundation/animation/model-particles.ts" ).href
);

/*
================
lantern

The lantern's ambient set as the NPC manifest carries it, with byte 1 of
its flags as given.
================
*/
function lantern( nightByte ) {
	return [ {
		kind: 2,
		stateId: -1,
		animationSetName: "ambient",
		entries: [ {
			field00: 1,
			effectPath: "map/cj_pal_lamp_orange.efp",
			boneName: "",
			vector3c: [ -0.236, 17.26, 0.083 ],
			field4c: 0,
			flags50: [ 14, nightByte, 0 ],
			flag53: 0,
			vector54: null
		} ]
	} ];
}

test("an ambient particle with the night flag is read, and says so", () => {
	const [light] = ambientModelParticles( lantern( 1 ) );
	assert.equal( light.effectPath, "map/cj_pal_lamp_orange.efp" );
	assert.equal( light.nightOnly, true );
	assert.equal( ambientModelParticles( lantern( 0 ) )[0].nightOnly, false );
});

test("any other bit in that byte is still refused", () => {
	assert.throws( () => ambientModelParticles( lantern( 2 ) ), /Unsupported model particle trigger or override/ );
});
