/*
===========================================================================

durability-warning.test.mjs - which worn items the warning column lists

Loads the TypeScript source through the shared native loader
(tests/helpers/native-source-loader.mjs), so the test exercises the
module the client ships.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const { durabilityWarnings, DURABILITY_WARNING_MAX } = await import(
	sourceFileUrl( "src/engine/foundation/ui/durability-warning.ts" ).href
);

// An equipment type word: type id 1 = 3, type id 2 = 1, then group and sub.
const EQUIPMENT = 0x2c | (6 << 7) | (2 << 11);
// Ammunition: type id 1 = 3, type id 2 = 3.
const AMMUNITION = 0xc | 0x60 | (4 << 7);

/*
================
worn

One worn item with a maximum durability of 50.
================
*/
function worn( slot, durability, extra = {} ) {
	return {
		slot,
		typeFlags: EQUIPMENT,
		durability,
		icon: "icon" + slot,
		tooltip: { fields: { maxDurability: 50 } },
		...extra
	};
}

test("the column lists worn items at or under the warning durability, in slot order", () => {
	const listed = durabilityWarnings( [
		worn( 6, 0 ),
		worn( 1, DURABILITY_WARNING_MAX ),
		worn( 0, DURABILITY_WARNING_MAX + 1 ),
		worn( 4, 3 )
	] );
	assert.deepEqual( listed.map( row => [ row.item.slot, row.broken, row.durability ] ), [
		[ 1, false, DURABILITY_WARNING_MAX ],
		[ 4, false, 3 ],
		[ 6, true, 0 ]
	] );
});

test("accessories and bag items are never listed", () => {
	assert.deepEqual(
		durabilityWarnings( [ worn( 8, 0 ), worn( 9, 0 ), worn( 12, 0 ), worn( 13, 0 ), worn( 40, 2 ) ] ),
		[]
	);
});

test("items that cannot wear out are passed over", () => {
	assert.deepEqual(
		durabilityWarnings( [
			worn( 7, 0, { typeFlags: AMMUNITION } ),
			worn( 2, 0, { tooltip: { fields: { maxDurability: 0 } } } ),
			worn( 3, 0, { tooltip: undefined } ),
			worn( 5, undefined )
		] ),
		[]
	);
});

test("an empty inventory lists nothing", () => {
	assert.deepEqual( durabilityWarnings( [] ), [] );
});
