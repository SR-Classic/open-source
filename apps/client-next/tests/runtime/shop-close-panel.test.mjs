/*
===========================================================================

shop-close-panel.test.mjs - which panel stands after the player closes one

The rule alone, without a drawn interface: natively nothing stands, and on
a shard that sets shopCloseKeepsInventory the inventory stays after the NPC
shop is closed (foundation/ui/panels.ts panelAfterPlayerClose, port-only).
The drawn flow is in shop-close-and-refusal.test.mjs.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { panelAfterPlayerClose } = await import( sourceFileUrl( "src/engine/foundation/ui/panels.ts" ).href );

test("the panel after a player's close: native closes all, the shard's switch leaves the bag", () => {
	const on = { shopCloseKeepsInventory: true, shop: {} };
	assert.equal( panelAfterPlayerClose( "Shop", false, on ), "Inventory" );
	// Native, and every value that is not a real true.
	for ( const game of [ undefined, null, {}, { shopCloseKeepsInventory: false }, { shopCloseKeepsInventory: 1 } ] ) {
		assert.equal( panelAfterPlayerClose( "Shop", false, game ), "" );
	}
	// The inventory's own close control closes both, as before.
	assert.equal( panelAfterPlayerClose( "Shop", true, on ), "" );
	// A shop that sells into a transport shows the transport's bag, not the inventory.
	assert.equal( panelAfterPlayerClose( "Shop", false, { shopCloseKeepsInventory: true, shop: { cosGid: 9 } } ), "" );
	// Every other window behaves as before.
	for ( const panel of [ "Storage", "Alchemy", "Inventory", "COS inventory", "Character", "" ] ) {
		assert.equal( panelAfterPlayerClose( panel, false, on ), "", panel );
	}
});
