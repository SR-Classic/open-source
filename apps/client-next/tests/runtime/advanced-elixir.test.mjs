/*
===========================================================================

advanced-elixir.test.mjs - the Advanced Elixir on the client (port-only)

The reinforcement page takes the elixir in the normal elixir's place, the
server's own answers name their reason, and an item's tooltip says which
bonus is in effect.

===========================================================================
*/
import { test } from "node:test";
import assert from "node:assert/strict";
import "../helpers/native-source-loader.mjs";

const { ADVANCED_ELIXIR_TYPE, advancedElixirBonus, advancedElixirCopy, isAdvancedElixir, itemHasBlueOptions } =
	await import(
		"../../src/engine/foundation/gameplay/advanced-elixir.ts"
	);
const { alchemyNotice } = await import( "../../src/engine/foundation/gameplay/alchemy-notices.ts" );
const { alchemySelection } = await import( "../../src/engine/foundation/ui/alchemy-selection.ts" );
const { itemTooltipMagic } = await import( "../../src/engine/foundation/ui/item-tooltip-magic.ts" );

const WEAPON_TYPE = 0x132c, ELIXIR_TYPE = 0x0d6c, ADVANCED_OPTION_ID = 700;
const ADVANCED_REFERENCE = {
	paramId: ADVANCED_OPTION_ID,
	optionName: "MATTR_ADVANCED_REINFORCE",
	paramName: "+",
	degree: 1
};

/*
================
encoded

An option as the item body carries it: the magnitude over the param id.
================
*/
function encoded( id, amount ) {
	return String( BigInt( amount ) << 32n | BigInt( id ) );
}

test("the Advanced Elixir is item type 3/3/10/4", () => {
	assert.equal( isAdvancedElixir( ADVANCED_ELIXIR_TYPE ), true );
	assert.equal( isAdvancedElixir( ELIXIR_TYPE ), false );
});

test("the reinforcement page stages the Advanced Elixir like an elixir", () => {
	// Partial items: the selection reads the slot and the type alone.
	/** @type {any} */ const weapon = { slot: 13, typeFlags: WEAPON_TYPE };
	/** @type {any} */ const advanced = { slot: 20, typeFlags: ADVANCED_ELIXIR_TYPE };
	assert.deepEqual( alchemySelection( "reinforce", [ 13 ], advanced, weapon ), {
		mode: "reinforce",
		slots: [ 13, 20 ]
	} );
});

test("an Advanced Elixir replaces the staged elixir instead of joining it", () => {
	// Partial items: the selection reads the slot and the type alone.
	/** @type {any} */ const weapon = { slot: 13, typeFlags: WEAPON_TYPE };
	/** @type {any} */ const advanced = { slot: 20, typeFlags: ADVANCED_ELIXIR_TYPE };
	assert.deepEqual( alchemySelection( "reinforce", [ 13, 14 ], advanced, weapon ), {
		mode: "reinforce",
		slots: [ 13, 20 ]
	} );
});

test("the server's own alchemy answers name their reason", () => {
	assert.equal( alchemyNotice( 0xb373, Uint8Array.of( 2, 0x70 ) )?.key, "UIIT_MSG_REINFORCERR_ALREADY_DONE" );
	assert.equal(
		alchemyNotice( 0xb373, Uint8Array.of( 2, 0x71 ) )?.key,
		"UIIT_MSG_REINFORCERR_RECIPE_LEVEL_MISMATCH"
	);
	assert.equal(
		alchemyNotice( 0xb373, Uint8Array.of( 2, 0x72 ) )?.key,
		"UIIT_MSG_SRC_ADVANCED_ELIXIR_NOT_APPLIED"
	);
	// A stone answer with the same byte stays the stone lane's own.
	assert.equal( alchemyNotice( 0xb651, Uint8Array.of( 2, 0x70 ) ), null );
});

test("the wording falls back to the later client's lines without a table row", () => {
	assert.equal(
		advancedElixirCopy( "UIIT_STT_SPECIAL_ENCHANT_WARNING", undefined ),
		"Do you want to use advanced elixir?"
	);
	assert.equal( advancedElixirCopy( "UIIT_STT_SPECIAL_ENCHANT_WARNING", "From the table" ), "From the table" );
	assert.equal( advancedElixirCopy( "UIIT_MSG_REINFORCERR_SUCCESS", undefined ), undefined );
});

test("an item's bonus is the magnitude of its advanced option", () => {
	const item = { magic: [ encoded( ADVANCED_OPTION_ID, 2 ) ], magicReferences: [ ADVANCED_REFERENCE ] };
	assert.equal( advancedElixirBonus( item ), 2 );
	assert.equal( advancedElixirBonus( { magic: [], magicReferences: [] } ), 0 );
});

test("the tooltip says which bonus is in effect, whatever the item's degree", () => {
	/** @type {any} */ const item = {
		typeFlags: WEAPON_TYPE,
		magic: [ encoded( ADVANCED_OPTION_ID, 2 ) ],
		magicReferences: [ ADVANCED_REFERENCE ],
		// Class 13 is degree 5: the option's one row is degree 1.
		tooltip: { fields: { itemClass: 13 } }
	};
	const rows = itemTooltipMagic( item, () => "" );
	assert.deepEqual( rows.map( row => row.value ), [ "Advanced elixir is in effect  [+2]" ] );
});

test("the bonus alone is no blue: the item keeps its plain name colour", () => {
	const bonusOnly = { magic: [ encoded( ADVANCED_OPTION_ID, 1 ) ], magicReferences: [ ADVANCED_REFERENCE ] };
	assert.equal( itemHasBlueOptions( bonusOnly ), false );
	const withBlue = {
		magic: [ encoded( 11, 5 ), encoded( ADVANCED_OPTION_ID, 1 ) ],
		magicReferences: [ ADVANCED_REFERENCE, { paramId: 11, optionName: "MATTR_STR", paramName: "+", degree: 1 } ]
	};
	assert.equal( itemHasBlueOptions( withBlue ), true );
	assert.equal( itemHasBlueOptions( { magic: [], magicReferences: [] } ), false );
	assert.equal( itemHasBlueOptions( { magic: [ encoded( 11, 5 ) ] } ), true );
});
