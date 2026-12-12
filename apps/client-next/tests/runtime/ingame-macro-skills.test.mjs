/*
===========================================================================

ingame-macro-skills.test.mjs - the shard's table of the Ingame Macro's skill lists

What the client reads from the shard's frame, which learned skills each
list of the window is offered with and without a table, and how settings
made before the table are sorted onto the lists the table gives.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	OP_INGAME_MACRO_SKILLS,
	INGAME_MACRO_LIST_ATTACK: ATTACK,
	INGAME_MACRO_LIST_SELF_BUFF: SELF_BUFF,
	INGAME_MACRO_LIST_IMBUE: IMBUE,
	INGAME_MACRO_LIST_PARTY: PARTY,
	ingameMacroSkillsPacket,
	ingameMacroOnList,
	ingameMacroListed,
	ingameMacroSortSettings
} = await import( "../../src/engine/foundation/gameplay/ingame-macro-skills.ts" );
const { defaultIngameMacroSettings, INGAME_MACRO_SEQUENCE_SLOTS } = await import(
	"../../src/engine/foundation/gameplay/ingame-macro.ts"
);
const { createIngameMacroRanks } = await import( "../../src/engine/runtime/ui/hud/ingame-macro-ranks.ts" );
const { createGameplay } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts"
);

/** @returns {any} */
function frame( value, opcode = OP_INGAME_MACRO_SKILLS ) {
	return { opcode, payload: new TextEncoder().encode( typeof value === "string" ? value : JSON.stringify( value ) ) };
}

// Skill ids are their group times ten plus the level, so 1741 is group 174 at level 1.
const ALLY = 16, DEAD_BODY = 128;
/**
 * A catalogue row: aimed at a monster, at an ally, at a dead ally, or pressed without a target.
 * @returns {any}
 */
function row( id, aim ) {
	const targeted = aim !== "self";
	return {
		id,
		group: Math.floor( id / 10 ),
		targetRequired: targeted,
		targets: aim === "ally" ? ALLY : aim === "dead" ? ALLY | DEAD_BODY : aim === "monster" ? 4 : 1,
		cooldownMs: 1000,
		actionMs: 500
	};
}
// A sword smash, a shield buff, an imbue, a heal, a blessing, a resurrection, a teleport.
const CATALOG = [
	row( 1741, "monster" ),
	row( 1821, "self" ),
	row( 2371, "self" ),
	row( 2961, "ally" ),
	row( 6731, "ally" ),
	row( 2991, "dead" ),
	row( 2611, "self" )
];
const INDEX = new Map( CATALOG.map( skill => [ skill.id, skill ] ) );
const LEARNED = CATALOG.map( skill => skill.id );
const LISTS = new Map( [
	[ 174, ATTACK ],
	[ 182, SELF_BUFF ],
	[ 237, IMBUE ],
	[ 296, SELF_BUFF | PARTY ],
	[ 673, PARTY ],
	[ 299, PARTY ],
	[ 261, 0 ]
] );
const ids = skills => skills.map( skill => skill.id );

test("the table of a 0x3FEB frame is read by skill group; any other frame is not the table's", () => {
	const lists = ingameMacroSkillsPacket( frame( { version: 1, skills: [ [ 174, 1 ], [ 296, 10 ], [ 261, 0 ] ] } ) );
	assert.deepEqual( [ ...defined( lists ) ], [ [ 174, 1 ], [ 296, 10 ], [ 261, 0 ] ] );
	assert.equal( ingameMacroSkillsPacket( frame( {}, 0x3fe7 ) ), null );
});

test("a table the client cannot read is a protocol error", () => {
	for (
		const body of [
			"not json",
			{ version: 2, skills: [] },
			{ version: 1 },
			{ version: 1, skills: [ [ 174 ] ] },
			{ version: 1, skills: [ [ 0, 1 ] ] },
			{ version: 1, skills: [ [ 174, 16 ] ] },
			{ version: 1, skills: [ [ 174, 1 ], [ 174, 2 ] ] }
		]
	) assert.throws( () => ingameMacroSkillsPacket( frame( body ) ), /Ingame Macro skill/ );
});

test("with the table each list is offered the skills the table puts on it, and no others", () => {
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, LISTS, ATTACK ) ), [ 1741 ] );
	// The heal stands on two lists; the imbue is no self buff any more.
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, LISTS, SELF_BUFF ) ), [ 1821, 2961 ] );
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, LISTS, IMBUE ) ), [ 2371 ] );
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, LISTS, PARTY, false ) ), [ 2961, 6731 ] );
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, LISTS, PARTY, true ) ), [ 2991 ] );
	// The teleport (none) and a skill the table does not name are offered nowhere.
	const unnamed = new Map( [ ...INDEX, [ 9991, row( 9991, "monster" ) ] ] );
	for ( const list of [ ATTACK, SELF_BUFF, IMBUE, PARTY ] ) {
		const offered = ids( ingameMacroListed( [ ...LEARNED, 9991 ], unnamed, LISTS, list ) );
		assert.ok( !offered.includes( 2611 ) && !offered.includes( 9991 ), String( list ) );
	}
});

test("without a table the lists are offered by the rough rule, as before", () => {
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, undefined, ATTACK ) ), [ 1741, 2961, 6731, 2991 ] );
	// Self buffs and the imbue shared one pool of skills pressed without a target.
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, undefined, SELF_BUFF ) ), [ 1821, 2371, 2611 ] );
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, undefined, IMBUE ) ), [ 1821, 2371, 2611 ] );
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, undefined, PARTY, false ) ), [ 2961, 6731 ] );
	assert.deepEqual( ids( ingameMacroListed( LEARNED, INDEX, undefined, PARTY, true ) ), [ 2991 ] );
	assert.equal( ingameMacroOnList( undefined, 174, ATTACK, true ), true );
	assert.equal( ingameMacroOnList( LISTS, 174, SELF_BUFF, true ), false );
});

test("settings made before the table are sorted: a skill moves to its list, and only none is dropped", () => {
	/** @type {any} */
	const before = {
		...defaultIngameMacroSettings(),
		// The heal and the teleport stood in the attack sequence, the imbue among the self buffs.
		sequence: [ { kind: "attack" }, { kind: "skill", id: 1741 }, { kind: "skill", id: 2961 }, {
			kind: "skill",
			id: 2611
		} ],
		upkeep: [ 1821, 2371 ],
		imbue: 0,
		party: {
			revive: 2991,
			everyone: [ 6731, 1741 ],
			members: [ { name: "Anna", skills: [ 2961 ] }, { name: "Bob", skills: [ 2611 ] } ]
		}
	};
	const after = ingameMacroSortSettings( before, LISTS, INDEX );
	assert.deepEqual( after.sequence, [ { kind: "attack" }, { kind: "skill", id: 1741 } ] );
	assert.deepEqual( after.upkeep, [ 1821, 2961 ] );
	assert.equal( after.imbue, 2371 );
	assert.deepEqual( after.party, {
		revive: 2991,
		everyone: [ 6731 ],
		members: [ { name: "Anna", skills: [ 2961 ] } ]
	} );
	// Sorted settings come back as they are.
	assert.equal( ingameMacroSortSettings( after, LISTS, INDEX ), after );
});

test("sorting keeps what it cannot judge and never overfills a list", () => {
	// A skill the catalogue does not know stays where it stands.
	const unknown = { ...defaultIngameMacroSettings(), upkeep: [ 4242 ] };
	assert.equal( ingameMacroSortSettings( unknown, LISTS, INDEX ), unknown );
	// A second imbue finds the box taken and is dropped, not put somewhere else.
	const lists = new Map( [ ...LISTS, [ 238, IMBUE ] ] );
	const index = new Map( [ ...INDEX, [ 2381, row( 2381, "self" ) ] ] );
	const two = ingameMacroSortSettings(
		{ ...defaultIngameMacroSettings(), imbue: 2371, upkeep: [ 2381 ] },
		lists,
		index
	);
	assert.equal( two.imbue, 2371 );
	assert.deepEqual( two.upkeep, [] );
	// An attack skill among the self buffs does not push the sequence past its last place.
	const fullLists = new Map( LISTS ), fullIndex = new Map( INDEX );
	/** @type {any[]} */
	const sequence = [];
	for ( let i = 0; i < INGAME_MACRO_SEQUENCE_SLOTS; i++ ) {
		const id = 50001 + i * 10;
		fullLists.set( Math.floor( id / 10 ), ATTACK );
		fullIndex.set( id, row( id, "monster" ) );
		sequence.push( { kind: "skill", id } );
	}
	const full = ingameMacroSortSettings(
		{ ...defaultIngameMacroSettings(), sequence, upkeep: [ 1741 ] },
		fullLists,
		fullIndex
	);
	assert.equal( full.sequence.length, INGAME_MACRO_SEQUENCE_SLOTS );
	assert.deepEqual( full.upkeep, [] );
});

test("the window's settings are sorted once when the table arrives, not with every frame", () => {
	const ranks = createIngameMacroRanks();
	const settings = { ...defaultIngameMacroSettings(), upkeep: [ 1821, 2371 ] };
	// Before the table nothing moves.
	assert.equal( ranks.step( "Me", settings, LEARNED, INDEX, undefined ), null );
	const sorted = ranks.step( "Me", settings, LEARNED, INDEX, LISTS );
	assert.deepEqual( [ sorted?.upkeep, sorted?.imbue ], [ [ 1821 ], 2371 ] );
	// The same table and the same learned skills again: nothing to do.
	assert.equal( ranks.step( "Me", defined( sorted ), LEARNED, INDEX, LISTS ), null );
});

/** @returns {any} */
function defined( value ) {
	assert.ok( value );
	return value;
}

test("the worker publishes the shard's table, and forgets it with the session", () => {
	/** @type {any[]} */
	const sent = [];
	const game = createGameplay( sent_ => void sent.push( sent_ ) );
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, kind: "local-player", regionId: 1, x: 0, y: 0, z: 0, heading: 0 }) );
	assert.equal( defined( game.take() ).ingameMacroLists, undefined );
	assert.equal( game.receive( frame( { version: 1, skills: [ [ 174, 1 ] ] } ), 0 ), true );
	assert.deepEqual( [ ...defined( game.take() ).ingameMacroLists ], [ [ 174, 1 ] ] );
	assert.deepEqual( sent, [] );
});
