/*
===========================================================================

windows-clear-of-messages.test.mjs - the shard's default for the main popup's home

Port-only, not native. The server's SRO_SR_CLASSIC_WINDOWS_CLEAR_OF_MESSAGES
reaches the client in the world-entry blob as "windowsClearOfMessages". It
reaches the gameplay snapshot, clears on a native reentry, and together with
the player's own Experimental row it is the only input that moves the main
popup's home off the system messages.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { createGameplay } = await import(
	sourceFileUrl( "src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts" ).href
);
const { mainPopupStandsClear } = await import( sourceFileUrl( "src/engine/foundation/ui/main-popup.ts" ).href );

const POSE = {
	gid: 7,
	refObjId: 1907,
	kind: "player",
	name: "Tester",
	regionId: 0x6b4f,
	x: 60,
	y: 10,
	z: 100,
	heading: 0
};

/*
================
snapshotAfter

The gameplay snapshot after a world entry with the given blob.
================
*/
function snapshotAfter( game, blob ) {
	game.bootstrap( { simulationProtocolVersion: 1, ...blob } );
	game.seed( POSE );
	return game.take();
}

test("the shard's switch reaches the snapshot and clears on a native reentry", () => {
	const game = createGameplay( () => {} );
	assert.equal( snapshotAfter( game, { windowsClearOfMessages: true } )?.windowsClearOfMessages, true );
	assert.equal( snapshotAfter( game, {} )?.windowsClearOfMessages, undefined );
	// Only a real true turns it on.
	assert.equal( snapshotAfter( game, { windowsClearOfMessages: "true" } )?.windowsClearOfMessages, undefined );
	game.dispose();
});

test("the popup stands clear on a shard that says so, with the player's row off", () => {
	const game = createGameplay( () => {} );
	assert.equal( mainPopupStandsClear( false, snapshotAfter( game, { windowsClearOfMessages: true } ) ), true );
	assert.equal(
		mainPopupStandsClear( false, snapshotAfter( game, {} ) ),
		false,
		"the native shard keeps the native home"
	);
	assert.equal( mainPopupStandsClear( true, snapshotAfter( game, {} ) ), true, "the player's own row still works" );
	game.dispose();
});
