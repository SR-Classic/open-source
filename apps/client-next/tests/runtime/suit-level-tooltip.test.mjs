/*
===========================================================================

suit-level-tooltip.test.mjs - a job suit's levels in the item tooltip

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE_SUIT). A job suit
carries its levels as the magic options 701 to 705, in the stats a chest
piece has. These tests hold the item tooltip to these rules:

	the stats   which option is which stat, its unit, and what the client
	            knows of it with and without the option's row
	the line    the value before the level, with a percent sign for the
	            two reinforce stats and as many decimals as one level's
	            amount needs
	the place   the lines stand where an armour piece has its stats, under
	            the game's own labels and in their order: before the
	            requirements and the blue options, never among the blue
	the wheel   the wheel's own options, 706 to 710 (suit-wheel.ts), are
	            the opposite: blue lines among the blue ones, in words of
	            their own, and never a codename
	the grade   no blue line of a job suit has its grade in brackets
	            ("Str 6 Increase", not "Str 6 Increase (+250%)"): the wheel
	            rolls outside the range the grade compares with. Every
	            other item keeps it

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { itemHasBlueOptions } = await load( "foundation/gameplay/advanced-elixir.ts" );
const { suitLevelBonus, suitLevelLine, suitLevelsCarried, suitLevelStat } = await load(
	"foundation/gameplay/suit-levels.ts"
);
const { suitWheelLine, suitWheelOption } = await load( "foundation/gameplay/suit-wheel.ts" );
const { itemTooltipMagic } = await load( "foundation/ui/item-tooltip-magic.ts" );
const { itemTooltip } = await load( "foundation/ui/item-tooltip.ts" );

// A job suit's type: equipment of the family the tooltip knows a suit by.
const JOB_SUIT_TYPE = 0x2c | 7 << 7;
const SUIT_CODENAMES = [ "PD", "MD", "PR", "PE", "ME" ].map( tail => "MATTR_SR_CLASSIC_SUIT_" + tail );
// The wheel's own options, ids 706 to 710, in the order of their ids.
const WHEEL_CODENAMES = [ "MS", "PA", "MA", "PD", "MD" ].map( tail => "MATTR_SR_CLASSIC_WHEEL_" + tail );
// The rows of the blue options the suit carries from the wheel.
const STR_REFERENCE = { paramId: 5, optionName: "MATTR_STR", paramName: "+", degree: 1 };
const HP_REFERENCE = { paramId: 11, optionName: "MATTR_HP", paramName: "+", degree: 1 };
// The game's labels of a chest piece's stat lines, as the English client has them.
const STAT_LABELS = {
	PARAM_PD: "Phy. defence power",
	PARAM_MD: "Mag. defence power",
	PARAM_ER: "Parry ratio",
	PARAM_PHYSICAL_SPECIALIZE: "Phy.  reinforce",
	PARAM_MAGICAL_SPECIALIZE: "Mag. reinforce"
};
const TEXTS = {
	...STAT_LABELS,
	PARAM_STR: "Str",
	PARAM_HP: "HP",
	PARAM_INCREASE: "Increase",
	PARAM_REQ_LV: "Required level",
	UIO_NEWCHAR_CTL_MALE: "Male",
	UIO_NEWCHAR_CTL_CHINESE: "Chinese",
	UIIT_STT_AVATAR_MAGICOPTION_MAXCOUNT: "Maximum no. of magic options",
	UIIT_STT_UNIT: "Unit"
};

/*
================
text

The game's text of a symbol, as far as these tests need one.
================
*/
function text( symbol ) {
	return TEXTS[symbol] ?? "";
}

/*
================
encoded

An option as the item body carries it: the magnitude over the param id.
================
*/
function encoded( id, magnitude ) {
	return String( BigInt( magnitude ) << 32n | BigInt( id ) );
}

/*
================
carriedSuit

The suit as the inventory presents it in slot 20, with the given options.
================
*/
function carriedSuit( options ) {
	return /** @type {any} */ ({ slot: 20, refObjId: 1, name: "Trader suit", magic: options });
}

/*
================
levelReference

The option row of the suit level with the given id, as the server sends
it: range word 0 is what a level gives, in hundredths.
================
*/
function levelReference( id, amount ) {
	return {
		paramId: id,
		optionName: SUIT_CODENAMES[id - 701],
		paramName: "+",
		degree: 1,
		rangeWords: [ amount, 0, 0 ]
	};
}

test("each of the five suit levels is a stat of a chest piece, with the amount when the option's row is known", () => {
	const fallbacks = [ "Phy. defence power", "Mag. defence power", "Parry ratio", "Phy. reinforce", "Mag. reinforce" ];
	Object.keys( STAT_LABELS ).forEach( ( symbol, index ) => {
		const id = 701 + index, unit = index < 3 ? "" : "%";
		const stat = { optionName: SUIT_CODENAMES[index], symbol, name: fallbacks[index], unit };
		assert.deepEqual( suitLevelStat( id ), stat );
		assert.equal(
			suitLevelStat( 900 + index, SUIT_CODENAMES[index] ),
			suitLevelStat( id ),
			"known by its codename"
		);
		// Without the option's row the level alone is known, and nothing throws.
		/** @type {any} */ const bare = { typeFlags: JOB_SUIT_TYPE, magic: [ encoded( id, 12 ) ] };
		const unknown = [ { stat, level: 12, amount: undefined } ];
		assert.deepEqual( suitLevelsCarried( bare ), unknown );
		assert.deepEqual( suitLevelsCarried( { ...bare, magicReferences: [] } ), unknown );
		// With it, range word 0 is what a level gives.
		const known = { ...bare, magicReferences: [ levelReference( id, 50 ) ] };
		assert.deepEqual( suitLevelsCarried( known ), [ { stat, level: 12, amount: 50 } ] );
		// A row without range words is as good as none.
		const wordless = {
			...bare,
			magicReferences: [ { paramId: id, optionName: SUIT_CODENAMES[index], paramName: "+", degree: 1 } ]
		};
		assert.deepEqual( suitLevelsCarried( wordless ), unknown );
		// A stat at level 0 is not carried, and a level is never a blue option.
		assert.deepEqual( suitLevelsCarried( { ...known, magic: [ encoded( id, 0 ) ] } ), [] );
		assert.deepEqual( itemTooltipMagic( known, text ), [] );
		assert.deepEqual( itemTooltipMagic( bare, text ), [] );
	} );
	assert.equal( suitLevelStat( 700 ), undefined );
	assert.equal( suitLevelStat( 706 ), undefined );
	// A shard whose row 701 is another option shows that option, not a suit level.
	assert.equal( suitLevelStat( 701, "MATTR_STR" ), undefined );
	assert.deepEqual(
		suitLevelsCarried( { magic: [ encoded( 701, 3 ) ], magicReferences: [ { ...STR_REFERENCE, paramId: 701 } ] } ),
		[]
	);
	// The line: the value, then the level; the level alone when the amount is unknown.
	assert.equal( suitLevelLine( "Parry ratio", 3, undefined ), "Parry ratio (Lv 3)" );
	assert.equal( suitLevelLine( "Parry ratio", 3, 30 ), "Parry ratio +0.9 (Lv 3)" );
	assert.equal( suitLevelLine( "Phy. defence power", 33, 50 ), "Phy. defence power +16.5 (Lv 33)" );
	assert.equal( suitLevelLine( "Phy.  reinforce", 33, 5, "%" ), "Phy.  reinforce +1.65 % (Lv 33)" );
	assert.equal( suitLevelLine( "Phy.  reinforce", 33, undefined, "%" ), "Phy.  reinforce (Lv 33)" );
	// The bonus has the decimal places one level's amount needs, whatever the level.
	assert.equal( suitLevelBonus( 12, 50 ), "+6.0" );
	assert.equal( suitLevelBonus( 13, 50 ), "+6.5" );
	assert.equal( suitLevelBonus( 0, 50 ), "+0.0" );
	assert.equal( suitLevelBonus( 12, 1500 ), "+180" );
	assert.equal( suitLevelBonus( 1000, 1500 ), "+15,000" );
	assert.equal( suitLevelBonus( 3, 25 ), "+0.75" );
	assert.equal( suitLevelBonus( 33, 5, "%" ), "+1.65 %" );
	assert.equal( suitLevelBonus( 20, 5, "%" ), "+1.00 %" );
	assert.equal( suitLevelBonus( 2, 100, "%" ), "+2 %" );
});

test("the suit's levels stand in the tooltip's stat block, before the requirements and the blue options", () => {
	const levels = [ [ 705, 5 ], [ 701, 33 ], [ 703, 11 ], [ 702, 7 ], [ 704, 28 ] ];
	const references = [ 50, 80, 30, 5, 5 ].map( ( amount, index ) => levelReference( 701 + index, amount ) );
	const fields = {
		maxMagicOptions51c: 2,
		reqLevelType1: 1,
		requiredLevel: 20,
		reqGender: 1,
		country: 0
	};
	const tailored = options => ({
		...carriedSuit( options ),
		typeFlags: JOB_SUIT_TYPE,
		variance: "0",
		quantity: 1,
		magicReferences: [ STR_REFERENCE, HP_REFERENCE, ...references ],
		tooltip: { fields }
	});
	/** @type {any} */ const progression = { level: 20, masteries: [] };
	const shown = options => itemTooltip( tailored( options ), progression, text, { sex: 1, country: 0 } );
	// The wheel's bonus is listed first on the item; it stays at the bottom.
	const rows = shown( [ encoded( 5, 1 ), ...levels.map( ( [id, level] ) => encoded( id, level ) ) ] );
	assert.deepEqual( rows.map( row => row.value ), [
		"Trader suit",
		" ",
		"Maximum no. of magic options: 2Unit",
		" ",
		"Phy. defence power +16.5 (Lv 33)",
		"Mag. defence power +5.6 (Lv 7)",
		"Parry ratio +3.3 (Lv 11)",
		"Phy.  reinforce +1.40 % (Lv 28)",
		"Mag. reinforce +0.25 % (Lv 5)",
		" ",
		"Required level 20",
		"Male",
		"Chinese",
		" ",
		"Str 1 Increase"
	] );
	// A level line is written as a met requirement and a real armour's stat
	// line are, in white and not bold; the blue option keeps its own colour.
	const colorOf = value => defined( rows.find( row => row.value === value ) );
	for ( const row of rows.slice( 4, 9 ) ) {
		assert.equal( row.color, colorOf( "Required level 20" ).color, row.value );
		assert.notEqual( row.strong, true, row.value );
	}
	assert.notEqual( colorOf( "Str 1 Increase" ).color, colorOf( "Parry ratio +3.3 (Lv 11)" ).color );
	// A suit with levels alone has no blue block and keeps its plain name
	// colour; a stat without a level has no line.
	const plain = shown( [ encoded( 703, 11 ), encoded( 701, 0 ) ] );
	assert.deepEqual( plain.map( row => row.value ).slice( 3 ), [
		" ",
		"Parry ratio +3.3 (Lv 11)",
		" ",
		"Required level 20",
		"Male",
		"Chinese"
	] );
	assert.equal( plain[0].color, shown( [] )[0].color );
	assert.notEqual( rows[0].color, plain[0].color );
	// Where the game's texts lack a label the stat keeps a name, and without
	// the option's row the level alone is written.
	const unlabelled = itemTooltip(
		{ ...tailored( [ encoded( 704, 28 ), encoded( 702, 7 ) ] ), magicReferences: [] },
		progression,
		symbol => STAT_LABELS[symbol] ? "" : text( symbol ),
		{ sex: 1, country: 0 }
	);
	assert.deepEqual( unlabelled.map( row => row.value ).slice( 4, 6 ), [
		"Mag. defence power (Lv 7)",
		"Phy. reinforce (Lv 28)"
	] );
	// A suit without levels is as the game shows it: its empty stat block
	// leaves the two blank lines around it.
	assert.deepEqual( shown( [ encoded( 5, 1 ) ] ).map( row => row.value ).slice( 3 ), [
		" ",
		" ",
		"Required level 20",
		"Male",
		"Chinese",
		" ",
		"Str 1 Increase"
	] );
	assert.equal( itemHasBlueOptions( tailored( [ encoded( 701, 12 ), encoded( 5, 3 ) ] ) ), true );
	assert.equal( itemHasBlueOptions( tailored( [ encoded( 701, 12 ), encoded( 705, 1 ) ] ) ), false );
	assert.equal( itemHasBlueOptions( tailored( [] ) ), false );
});

test("the wheel's own options are blue lines in words of their own, with or without their rows", () => {
	const lines = [
		"Movement speed 3% Increase",
		"Phy. damage 3% Increase",
		"Mag. damage 3% Increase",
		"Phy. defence 3% Increase",
		"Mag. defence 3% Increase"
	];
	const wheelReference = index => ({
		paramId: 706 + index,
		optionName: WHEEL_CODENAMES[index],
		paramName: "+",
		degree: 1
	});
	/** @type {any} */ const base = { ...carriedSuit( [] ), typeFlags: JOB_SUIT_TYPE };
	// The colour and the weight of a native blue option's line.
	const native = defined(
		itemTooltipMagic( { ...base, magic: [ encoded( 5, 1 ) ], magicReferences: [ STR_REFERENCE ] }, text )[0]
	);
	assert.equal( native.value, "Str 1 Increase" );
	lines.forEach( ( line, index ) => {
		const id = 706 + index, option = { optionName: WHEEL_CODENAMES[index], name: line.slice( 0, -12 ) };
		assert.deepEqual( suitWheelOption( id ), option );
		assert.equal(
			suitWheelOption( 900 + index, WHEEL_CODENAMES[index] ),
			suitWheelOption( id ),
			"by its codename"
		);
		assert.equal( suitWheelLine( option, 3, "Increase" ), line );
		const blue = { value: line, color: native.color, strong: native.strong };
		const magic = [ encoded( id, 3 ) ];
		// With the option's row, without any row, and without the list of rows.
		for ( const magicReferences of [ [ wheelReference( index ) ], [], undefined ] ) {
			const item = { ...base, magic, magicReferences };
			assert.deepEqual( itemTooltipMagic( item, text ), [ blue ], line );
			assert.equal( itemHasBlueOptions( item ), true, line + ": counts as a blue option" );
			assert.deepEqual( suitLevelsCarried( item ), [], line + ": is no suit level" );
		}
		// The row at another id, as another shard might number it, is known by its codename.
		const moved = {
			...base,
			magic: [ encoded( 950, 7 ) ],
			magicReferences: [ { ...wheelReference( index ), paramId: 950 } ]
		};
		assert.deepEqual( itemTooltipMagic( moved, text ).map( row => row.value ), [ line.replace( "3%", "7%" ) ] );
		// A table without the game's word for it leaves the built-in one.
		assert.deepEqual( itemTooltipMagic( { ...base, magic }, () => "" ).map( row => row.value ), [ line ] );
	} );
	assert.equal( suitWheelOption( 705 ), undefined );
	assert.equal( suitWheelOption( 711 ), undefined );
	assert.equal( suitWheelOption( 706.5 ), undefined );
	// A shard whose row 706 is another option shows that option, not the wheel's.
	assert.equal( suitWheelOption( 706, "MATTR_STR" ), undefined );
	assert.deepEqual(
		itemTooltipMagic(
			{ ...base, magic: [ encoded( 706, 2 ) ], magicReferences: [ { ...STR_REFERENCE, paramId: 706 } ] },
			text
		).map( row => row.value ),
		[ "Str 2 Increase" ]
	);
	// An option the tooltip has no words for has no line: never its codename, and nothing throws.
	const unknown = { paramId: 950, optionName: "MATTR_SR_CLASSIC_SOMETHING_NEW", paramName: "+", degree: 1 };
	assert.deepEqual(
		itemTooltipMagic( { ...base, magic: [ encoded( 950, 4 ) ], magicReferences: [ unknown ] }, text ),
		[]
	);
	assert.deepEqual( itemTooltipMagic( { ...base, magic: [ encoded( 950, 4 ) ] }, text ), [] );
	// On a suit the five stand among the blue options, in the order of their
	// ids, under the levels' lines, which keep their place and are no blue.
	const references = [
		STR_REFERENCE,
		levelReference( 701, 50 ),
		levelReference( 705, 5 ),
		...lines.map( ( _, index ) => wheelReference( index ) )
	];
	/** @type {any} */ const suit = {
		...base,
		variance: "0",
		quantity: 1,
		magic: [ encoded( 710, 5 ), encoded( 705, 5 ), encoded( 706, 1 ), encoded( 5, 2 ), encoded( 701, 33 ) ],
		magicReferences: references,
		tooltip: { fields: {} }
	};
	/** @type {any} */ const progression = { level: 20, masteries: [] };
	const rows = itemTooltip( suit, progression, text, {} );
	assert.deepEqual( rows.map( row => row.value ), [
		"Trader suit",
		" ",
		" ",
		"Phy. defence power +16.5 (Lv 33)",
		"Mag. reinforce +0.25 % (Lv 5)",
		" ",
		"Str 2 Increase",
		"Movement speed 1% Increase",
		"Mag. defence 5% Increase"
	] );
	const [str, speed, defence] = rows.slice( 6 );
	for ( const row of [ speed, defence ] ) {
		assert.equal( row.color, str.color, row.value );
		assert.equal( row.strong, str.strong, row.value );
	}
	assert.notEqual( rows[3].color, str.color );
	assert.deepEqual( rows.filter( row => row.value.includes( "MATTR_" ) ), [] );
	// A suit with a wheel option alone has the name colour of an item with blue options; levels alone do not.
	const named = magic => itemTooltip( { ...suit, magic }, progression, text, {} )[0].color;
	assert.equal( named( [ encoded( 708, 2 ) ] ), named( [ encoded( 5, 2 ) ] ) );
	assert.notEqual( named( [ encoded( 708, 2 ) ] ), named( [ encoded( 701, 33 ) ] ) );
	assert.equal( named( [ encoded( 701, 33 ) ] ), named( [] ) );
});

test("a job suit's blue options have no grade in brackets; every other item keeps it", () => {
	// The rows as the server sends them, with the native range of each: Str
	// 1 to 3 and HP 5 to 30, which the wheel's 6 and 227 exceed.
	const references = [
		{ ...STR_REFERENCE, rangeWords: [ 1 << 16 | 3, 0, 0 ] },
		{ ...HP_REFERENCE, rangeWords: [ 5 << 16 | 30, 0, 0 ] }
	];
	/** @type {any} */ const carried = {
		...carriedSuit( [ encoded( 5, 6 ), encoded( 11, 227 ) ] ),
		variance: "0",
		quantity: 1,
		magicReferences: references,
		tooltip: { fields: {} }
	};
	const lines = item => itemTooltipMagic( item, text ).map( row => row.value );
	const graded = [ "Str 6 Increase (+250%)", "HP 227 Increase (+888%)" ];
	const plain = [ "Str 6 Increase", "HP 227 Increase" ];
	// A job suit is equipment of the family 3/1/7, whatever its kind bits say.
	for ( const kind of [ 0, 1, 2, 3 ] ) {
		assert.deepEqual( lines( { ...carried, typeFlags: JOB_SUIT_TYPE | kind << 11 } ), plain, "kind " + kind );
	}
	// The same options on equipment of other families, and on an item whose
	// type the client was not told, keep it.
	for ( const family of [ 1, 5, 6, 13 ] ) {
		assert.deepEqual( lines( { ...carried, typeFlags: 0x2c | family << 7 } ), graded, "family " + family );
	}
	assert.deepEqual( lines( carried ), graded );
	// The whole tooltip of the suit has no bracket after a blue line, and the
	// lines keep their colour and weight.
	/** @type {any} */ const progression = { level: 20, masteries: [] };
	const suit = { ...carried, typeFlags: JOB_SUIT_TYPE };
	const rows = itemTooltip( suit, progression, text, {} );
	assert.deepEqual( rows.map( row => row.value ).slice( -2 ), plain );
	assert.deepEqual( rows.filter( row => row.value.includes( "(+" ) ), [] );
	const other = itemTooltipMagic( { ...carried, typeFlags: 0x2c | 1 << 7 }, text );
	assert.deepEqual( other.map( row => row.value ), graded );
	assert.deepEqual(
		rows.slice( -2 ).map( row => [ row.color, row.strong ] ),
		other.slice( -2 ).map( row => [ row.color, row.strong ] )
	);
	// A value inside the native range has no grade on a suit either.
	assert.deepEqual( lines( { ...suit, magic: [ encoded( 5, 2 ) ] } ), [ "Str 2 Increase" ] );
	assert.deepEqual( lines( { ...carried, magic: [ encoded( 5, 2 ) ] } ), [ "Str 2 Increase (+50%)" ] );
});
