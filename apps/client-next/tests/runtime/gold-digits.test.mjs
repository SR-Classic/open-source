/*
===========================================================================

gold-digits.test.mjs - the server's SRO_SR_CLASSIC_GROUPED_GOLD

Port-only, not native. With the server's rule every
drawn gold amount groups its digits with commas; off, each place writes
what the original writes there (bare digits). Only drawn text changes.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";

const load = path => import( sourceFileUrl( "src/engine/" + path ).href );
const { goldDigits } = await load( "foundation/ui/gold-digits.ts" );
const { commerceTooltip } = await load( "foundation/ui/commerce-tooltip.ts" );
const { groundItemName } = await load( "foundation/ui/ground-item-label.ts" );
const { cargoBuyTotal } = await load( "foundation/gameplay/cos-trade-info.ts" );
const { noticeText } = await load( "foundation/ui/notice-text.ts" );

const LABELS = {
	price: "Price",
	gold: "Gold",
	honor: "Honor",
	point: "P",
	guildPoint: "Guild point",
	guildPointUnit: "GP",
	nasrunToken: "Token",
	nasrunTokenHeld: "Held"
};

test("off is native: bare digits; on groups every three digits", () => {
	for (
		const [value, grouped] of [
			[ 0, "0" ],
			[ 999, "999" ],
			[ 1000, "1,000" ],
			[ 389000, "389,000" ],
			[ "137445000", "137,445,000" ],
			[ 12345678901234n, "12,345,678,901,234" ],
			[ -1234567, "-1,234,567" ]
		]
	) {
		assert.equal( goldDigits( value, false ), String( value ) );
		assert.equal( goldDigits( value, true ), grouped );
	}
	// A missing amount stays empty, and text that is no whole number is kept.
	assert.equal( goldDigits( "", true ), "" );
	assert.equal( goldDigits( "12.5", true ), "12.5" );
});

test("the shop tooltip's gold price groups its digits, the other currencies keep theirs", () => {
	const shop = { offers: [ { price: "389000" }, { prices: [ { currency: 0, amount: "1500" } ] } ] };
	const price = game =>
		commerceTooltip( "shop-offer:0", game, LABELS ).map( row => row.value ).filter( v => v.trim() );
	assert.deepEqual( price( { shop } ), [ "Price : 389000 Gold" ] );
	assert.deepEqual( price( { shop, groupedGold: true } ), [ "Price : 389,000 Gold" ] );
	assert.deepEqual(
		commerceTooltip( "shop-offer:1", { shop, groupedGold: true }, LABELS ).at( -1 )?.value,
		"Price : 1,500 Gold"
	);
});

test("a gold heap's label and a cargo's total follow the rule", () => {
	// TID 3/3/5/0: the gold heap.
	const heap = { groundItem: { typeFlags: 3 << 2 | 3 << 5 | 5 << 7, goldAmount: 25000 }, name: "x" };
	assert.equal( groundItemName( heap, "Gold" ), "25000 Gold" );
	assert.equal( groundItemName( heap, "Gold", true ), "25,000 Gold" );
	const rows = [ { quantity: 20, price: 1250 }, { quantity: 3, price: 100 } ];
	assert.equal( cargoBuyTotal( rows ), "25300" );
	assert.equal( cargoBuyTotal( rows, true ), "25,300" );
});

test("a grouped amount passes the notice formatter's %d unchanged", () => {
	const copy = key => ({ GAIN: "[%d]gold gained." })[key] ?? "";
	assert.equal( noticeText( copy, { key: "GAIN", value: 1234567 } ), "[1234567]gold gained." );
	assert.equal(
		noticeText( copy, { key: "GAIN", value: 1234567, arguments: [ goldDigits( 1234567, true ) ] } ),
		"[1,234,567]gold gained."
	);
});
