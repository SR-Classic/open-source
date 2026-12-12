/*
===========================================================================

avatar-magic-option.test.mjs - the smith's avatar magic option grant

Expectations follow the grant window (6EB570 drop, 6EBB10 confirm,
703710 request, 770140 answer), the menu row (5D9100 row 0x2F) and the
avatar line formatter (553980); they are worked from those, not read back.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	avatarMagicOptionParts,
	avatarMagicOptionRows,
	avatarMagicOptionRequest,
	avatarMagicOptionText,
	grantableAvatarPart
} = await import( "../../src/engine/foundation/gameplay/avatar-magic-option.ts" );
const { createMagicOptionGrant } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/inventory/magic-option/magic-option.ts"
);
const { itemTooltipMagic } = await import( "../../src/engine/foundation/ui/item-tooltip-magic.ts" );

const u32 = n => [ n & 255, n >>> 8 & 255, n >>> 16 & 255, n >>> 24 & 255 ];
const flags = ( tid1, tid2, tid3, tid4 ) => tid1 << 2 | tid2 << 5 | tid3 << 7 | tid4 << 11;
const HAT = flags( 3, 1, 13, 1 );
/** @type {Map<number, any>} */
const references = new Map( [
	[ 246, { paramId: 246, optionName: "MATTR_AVATAR_STR", paramName: "+", degree: 1, rangeWords: [ 1, 1, 1 ] } ],
	[ 250, { paramId: 250, optionName: "MATTR_AVATAR_HP", paramName: "+", degree: 1, rangeWords: [ 1, 150, 150 ] } ]
] );
const parts = [ { part: 1, options: [ "MATTR_AVATAR_STR" ] }, { part: 2, options: [ "MATTR_AVATAR_HP" ] } ];
const text = symbol => symbol;

/*
================
hat
================
*/
/** @returns {any} */
const hat = ( slot, magic = [] ) => ({
	slot,
	refObjId: 9001,
	typeFlags: HAT,
	quantity: 1,
	plus: 0,
	durability: 0,
	variance: "0",
	magic,
	magicReferences: [ ...references.values() ],
	tooltip: { fields: { maxMagicOptions51c: 2 } }
});

test("the window takes avatar hats, dresses and attachments, not flags", () => {
	assert.equal( grantableAvatarPart( HAT ), 1 );
	assert.equal( grantableAvatarPart( flags( 3, 1, 13, 3 ) ), 3 );
	assert.equal( grantableAvatarPart( flags( 3, 1, 13, 4 ) ), null );
	assert.equal( grantableAvatarPart( flags( 3, 1, 1, 1 ) ), null );
	assert.equal( grantableAvatarPart( HAT | 2 ), null );
});

test("the assignment rows resolve through the option definitions", () => {
	assert.deepEqual( avatarMagicOptionParts( parts, references ), [
		{ part: 1, options: [ { codename: "MATTR_AVATAR_STR", paramId: 246, value: 1 } ] },
		{ part: 2, options: [ { codename: "MATTR_AVATAR_HP", paramId: 250, value: 150 } ] }
	] );
	assert.throws( () => avatarMagicOptionParts( [ { part: 1, options: [ "MATTR_AVATAR_ER" ] } ], references ) );
});

test("the request carries the inventory slot and the codename", () => {
	assert.deepEqual( avatarMagicOptionRequest( 14, "MATTR_AVATAR_STR" ), {
		opcode: 0x361a,
		payload: Uint8Array.of( 14, 16, 0, ...Array.from( "MATTR_AVATAR_STR", c => c.charCodeAt( 0 ) ) )
	} );
});

test("553980 formats stat options plain and rate options with a percent", () => {
	assert.equal( avatarMagicOptionText( "MATTR_AVATAR_HP", 150, text ), "PARAM_HP 150 PARAM_INCREASE" );
	assert.equal( avatarMagicOptionText( "MATTR_AVATAR_HR", 5, text ), "PARAM_HR 5% PARAM_INCREASE" );
	assert.equal(
		avatarMagicOptionText( "MATTR_AVATAR_MDIA", 1, text ),
		"PARAM_AVATAR_MDIA 1% UIIT_STT_PROBABILITY"
	);
	for ( const suffix of [ "_2", "_3", "_4" ] ) {
		assert.equal(
			avatarMagicOptionText( `MATTR_AVATAR_MDIA${suffix}`, 1, text ),
			"PARAM_AVATAR_MDIA 1% UIIT_STT_PROBABILITY"
		);
	}
	for ( const suffix of [ "", "_2", "_3", "_4" ] ) {
		assert.equal(
			avatarMagicOptionText( `MATTR_AVATAR_LUCK${suffix}`, 1, text ),
			"PARAM_LUCK 1% PARAM_INCREASE"
		);
	}
	assert.deepEqual( itemTooltipMagic( hat( 14, [ String( 1n << 32n | 246n ) ] ), text ), [
		// 55C4D4: the avatar formatter's result also uses style 3 (bold).
		{ value: "PARAM_STR 1 PARAM_INCREASE", color: 0xff00eaff, strong: true }
	] );
});

test("the grant window opens on its lock, takes a hat and sends one option", () => {
	const grant = createMagicOptionGrant();
	grant.bootstrap( parts, references );
	assert.deepEqual( grant.open( 300 ), {
		opcode: 0x7338,
		payload: Uint8Array.of( ...u32( 300 ), ...u32( 0x80000000 ) )
	} );
	assert.equal( grant.opened( Uint8Array.of( 1, ...u32( 0x4000 ) ) ), false );
	assert.equal( grant.opened( Uint8Array.of( 1, ...u32( 0x80000000 ) ) ), true );
	assert.equal( grant.state().visible, true );
	const flag = { ...hat( 15 ), typeFlags: flags( 3, 1, 13, 4 ) };
	assert.equal( grant.take( flag ), "UIIT_STT_AVATAR_MAGICOPTION_ONLY_AVATAR" );
	assert.equal( grant.take( hat( 14 ) ), null );
	assert.equal( grant.state().item, 14 );
	assert.throws( () => grant.grant( "MATTR_AVATAR_HP", hat( 14 ) ) );
	assert.equal( grant.grant( "MATTR_AVATAR_STR", hat( 14 ) ).frame?.opcode, 0x361a );
	assert.equal( grant.state().phase, "waiting" );
	assert.equal( grant.result( Uint8Array.of( 2, 0x0a ) ), null );
	assert.equal( grant.state().error, 0x0a );
	assert.equal( grant.result( Uint8Array.of( 1, 1, 14, 0 ) ), 14 );
	assert.equal( grant.state().phase, "idle" );
});

test("a hat with no free option slot is refused before any request", () => {
	const grant = createMagicOptionGrant();
	grant.bootstrap( parts, references );
	grant.open( 300 );
	grant.opened( Uint8Array.of( 1, ...u32( 0x80000000 ) ) );
	const full = hat( 14, [ String( 1n << 32n | 246n ), String( 150n << 32n | 250n ) ] );
	grant.take( full );
	assert.deepEqual( grant.grant( "MATTR_AVATAR_STR", full ), { notice: "UIIT_MSG_AVATAR_MAGICOPTION_ADD_ERORR" } );
	assert.equal( grant.state().phase, "idle" );
});

/*
================
inventoryWithDress

The inventory owner as the enter payload seeds it: one avatar dress in
bag slot 19, its reference carrying the option capacity (itemdata column
158), the dress row of magicoptionassign and that option's definition.
================
*/
async function inventoryWithDress( sent ) {
	const { createInventory } = await import(
		"../../src/engine/runtime/simulation/worker/session/world/gameplay/inventory/inventory.ts"
	);
	const DRESS = 23295;
	const owner = createInventory( frame => sent.push( frame ) );
	owner.bootstrap( {
		inventorySlotCount: 45,
		equipmentSlotCount: 13,
		refItemSnapshot: [ {
			refObjId: DRESS,
			typeFlags: flags( 3, 1, 13, 2 ),
			nativeFields: { maxMagicOptions51c: 4 }
		} ],
		magicOptionSnapshot: [ ...references.values() ],
		avatarMagicOptions: parts,
		// u32 id, u8 plus, u64 variance, u32 durability, u8 option count.
		equipItems: [ {
			slot: 19,
			refObjId: DRESS,
			body: [ ...u32( DRESS ), 0, ...Array( 8 ).fill( 0 ), ...u32( 0 ), 0 ]
		} ]
	} );
	return owner;
}

test("BR-261012-1909: a dropped dress, a chosen option and Confirm send the grant", async () => {
	const sent = [];
	const owner = await inventoryWithDress( sent );
	owner.process( { kind: "magic-option-open", gid: 300 }, 0 );
	assert.equal( owner.receive( 0xb338, Uint8Array.of( 1, ...u32( 0x80000000 ) ) ), true );
	assert.equal( owner.magicOptionItem( { kind: "magic-option-take", slot: 19 } ), null );
	assert.equal( owner.magicOptionItem( { kind: "magic-option-grant", codename: "MATTR_AVATAR_HP" } ), null );
	const grant = sent.at( -1 );
	assert.equal( grant.opcode, 0x361a );
	assert.deepEqual( [ ...grant.payload.subarray( 0, 3 ) ], [ 19, 15, 0 ] );
});

test("6EB940: a granted row leaves the list until an item is dropped again", () => {
	const both = [ { part: 1, options: [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] } ];
	const grant = createMagicOptionGrant();
	grant.bootstrap( both, references );
	grant.open( 300 );
	grant.opened( Uint8Array.of( 1, ...u32( 0x80000000 ) ) );
	grant.take( hat( 14 ) );
	const rows = () => avatarMagicOptionRows( grant.state(), [ hat( 14 ) ], false ).map( o => o.codename );
	assert.deepEqual( rows(), [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] );
	// A refusal leaves every row.
	grant.grant( "MATTR_AVATAR_STR", hat( 14 ) );
	grant.result( Uint8Array.of( 2, 0x0a ) );
	assert.deepEqual( rows(), [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] );
	// A grant for another slot than the window's item removes nothing.
	grant.grant( "MATTR_AVATAR_STR", hat( 14 ) );
	grant.result( Uint8Array.of( 1, 1, 15, 0 ) );
	assert.deepEqual( rows(), [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] );
	grant.grant( "MATTR_AVATAR_STR", hat( 14 ) );
	grant.result( Uint8Array.of( 1, 1, 14, 0 ) );
	assert.deepEqual( rows(), [ "MATTR_AVATAR_HP" ] );
	// The row that left cannot be asked for again.
	assert.throws( () => grant.grant( "MATTR_AVATAR_STR", hat( 14 ) ) );
	// 6EB570 refills the rows on every drop, natively also the granted one.
	grant.take( hat( 14 ) );
	assert.deepEqual( rows(), [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] );
});

test("SRO_SR_CLASSIC_AVATAR_OPTIONS_ONCE: an option the item carries is not listed", () => {
	const both = [ { part: 1, options: [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] } ];
	const grant = createMagicOptionGrant();
	grant.bootstrap( both, references );
	grant.open( 300 );
	grant.opened( Uint8Array.of( 1, ...u32( 0x80000000 ) ) );
	const carrying = hat( 14, [ String( 150n << 32n | 250n ) ] );
	grant.take( carrying );
	const rows = once => avatarMagicOptionRows( grant.state(), [ carrying ], once ).map( o => o.codename );
	// Off is native: every option of the part is listed.
	assert.deepEqual( rows( false ), [ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ] );
	assert.deepEqual( rows( true ), [ "MATTR_AVATAR_STR" ] );
	// An option carried below the value the grant gives stays offered.
	const weaker = hat( 14, [ String( 100n << 32n | 250n ) ] );
	assert.deepEqual(
		avatarMagicOptionRows( grant.state(), [ weaker ], true ).map( o => o.codename ),
		[ "MATTR_AVATAR_STR", "MATTR_AVATAR_HP" ]
	);
	// No item in the window, no rows.
	assert.deepEqual( avatarMagicOptionRows( grant.state(), [], true ), [] );
});
