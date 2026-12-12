/*
===========================================================================

sr-titles.test.mjs - SR-Classic titles: roster, catalogue, request, nameplate, chat, name bar

Port-only, not native (server
SRO_SR_CLASSIC_ACHIEVEMENTS). The server tells the worn titles of the online
characters (0x3FF2, with a chat flag per title) and the player's catalogue
of achievements and titles (0x3FF3 version 3, with the Server Firsts of
part 2); the client draws a worn
title in its colour before the name on the nameplate and in the character
window's name bar, and in chat only where the title allows it. The name
bar opens the achievements window, whose Wear and Remove ask the server
(0x7FF3). With the setting off no frame arrives: no title, no clickable
bar, no window, exactly the original.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { CLIENT_PUBLIC_ROOT } from "../../../../scripts/lib/generatedRoot.mjs";
import {
	BLUE,
	BLUE_RGBA,
	catalogue,
	CYAN_RGBA,
	DEC_10,
	DEC_9,
	frame,
	itemReference,
	PURPLE,
	PURPLE_RGBA,
	rosterFrame,
	windowFrame,
	withServerFirsts
} from "../helpers/achievements-fixture.mjs";

const {
	createTitles,
	decodeAchievementsWindow,
	decodeTitleRoster,
	OP_TITLE_REQUEST,
	OP_TITLE_ROSTER,
	OP_TITLE_WINDOW,
	parseTitleColor
} = await import( "../../src/engine/runtime/simulation/worker/session/world/gameplay/titles/titles.ts" );
const { overheadLayout, titledLead, TITLE_NAME_GAP, withoutBoardPass } = await import(
	"../../src/engine/foundation/ui/overhead-layout.ts"
);
const { chatLayout, chatTitleTag, CONTRIBUTOR_TAG } = await import( "../../src/engine/foundation/ui/chat-layout.ts" );
const { decodeAuthoredLayout } = await import( "../../src/engine/foundation/ui/authored-layout.ts" );
const { chatLineColor } = await import( "../../src/engine/foundation/ui/chat-presentation.ts" );
const { defaultGameOptions } = await import( "../../src/engine/foundation/gameplay/game-options.ts" );
const { emptySocial } = await import( "../../src/engine/foundation/gameplay/social.ts" );
const { TITLES_BUTTON_ID, TITLES_NAME_ID, titlesButtonRect, titlesNameBarRect, titlesNameFit } = await import(
	"../../src/engine/foundation/ui/titles-layout.ts"
);
const { uiFixture } = await import( "../helpers/ui-fixture.mjs" );

/*
================
defined

The value, asserted present.
================
*/
function defined( value ) {
	assert.ok( value );
	return value;
}

test("the roster replaces with a full frame, merges a change and an empty title takes it off", () => {
	const titles = createTitles();
	assert.equal( titles.state(), null, "nothing before the first frame" );
	assert.equal( titles.receive( { opcode: 0x3015, payload: new Uint8Array() }, itemReference ), false );
	assert.equal( titles.state(), null );
	assert.equal(
		titles.receive(
			rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: PURPLE, chat: 1 } ] ),
			itemReference
		),
		true
	);
	const first = defined( titles.state() );
	assert.deepEqual( [ ...first.roster ], [ [ "Hero", { text: "Monster Hunter", color: PURPLE_RGBA, chat: true } ] ] );
	assert.equal( first.window, null, "the catalogue waits for its own frame" );
	// A change merges: a new wearer joins, an old one keeps his. A title
	// without the chat flag stands only above the head.
	titles.receive( rosterFrame( false, [ { n: "Sage", t: "Pest Controller", c: BLUE } ] ), itemReference );
	const merged = defined( titles.state() ).roster;
	assert.notEqual( merged, first.roster, "a changed roster is a new object" );
	assert.deepEqual( [ ...merged.keys() ], [ "Hero", "Sage" ] );
	assert.deepEqual( merged.get( "Sage" ), { text: "Pest Controller", color: BLUE_RGBA, chat: false } );
	titles.receive( rosterFrame( false, [ { n: "Sage", t: "Pest Controller", c: BLUE, chat: 0 } ] ), itemReference );
	assert.equal( defined( titles.state() ).roster.get( "Sage" )?.chat, false );
	// An empty title takes it off; the colour of a removal is not read.
	titles.receive( rosterFrame( false, [ { n: "Hero", t: "" } ] ), itemReference );
	assert.deepEqual( [ ...defined( titles.state() ).roster.keys() ], [ "Sage" ] );
	// A catalogue frame leaves the roster the same object.
	const roster = defined( titles.state() ).roster;
	titles.receive( windowFrame(), itemReference );
	assert.equal( defined( titles.state() ).roster, roster );
	// A full frame replaces wholesale, even with nobody in it.
	titles.receive( rosterFrame( true, [] ), itemReference );
	assert.equal( defined( titles.state() ).roster.size, 0 );
	assert.ok( titles.state(), "an empty roster still says the shard has titles" );
	titles.clear();
	assert.equal( titles.state(), null, "the world reset clears everything" );
});

test("a malformed roster is a protocol error and keeps the last one", () => {
	const titles = createTitles();
	titles.receive( rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: PURPLE } ] ), itemReference );
	const kept = defined( titles.state() );
	const bad = [
		frame( OP_TITLE_ROSTER, { v: 2, full: true, titles: [] } ),
		frame( OP_TITLE_ROSTER, { full: true, titles: [] } ),
		frame( OP_TITLE_ROSTER, { v: 1, titles: [] } ),
		frame( OP_TITLE_ROSTER, { v: 1, full: true } ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: "b98cff" } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: "#b98cf" } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: "#b98cffaa" } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: "#gg8cff" } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter" } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: PURPLE, chat: 2 } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Monster Hunter", c: PURPLE, chat: true } ] ),
		rosterFrame( true, [ { n: "", t: "Monster Hunter", c: PURPLE } ] ),
		rosterFrame( true, [ { n: "Hero", t: "x".repeat( 33 ), c: PURPLE } ] ),
		rosterFrame( true, [ { n: "Hero", t: "Line\nbreak", c: PURPLE } ] ),
		rosterFrame( true, [ "Hero" ] ),
		{ opcode: OP_TITLE_ROSTER, payload: new TextEncoder().encode( "{" ) },
		{ opcode: OP_TITLE_ROSTER, payload: Uint8Array.of( 0xff, 0xfe ) }
	];
	for ( const payload of bad ) {
		assert.throws( () => titles.receive( payload, itemReference ), /title roster|title colour/ );
	}
	assert.equal( titles.state(), kept );
	assert.deepEqual( parseTitleColor( "#00FF7f" ), [ 0, 1, 0x7f / 255, 1 ] );
	assert.equal( decodeTitleRoster( rosterFrame( false, [] ).payload ).full, false );
});

test("the catalogue decodes version 3: totals, categories, titles with their source, achievements with tiers", () => {
	const page = decodeAchievementsWindow( windowFrame().payload );
	assert.deepEqual(
		[ page.worn, page.points, page.done, page.total, page.categories ],
		[ 4, 15, 4, 8, [ "MONSTERS", "ALCHEMY" ] ]
	);
	assert.deepEqual( page.titles[0], {
		id: 4,
		name: "Monster Hunter",
		color: PURPLE_RGBA,
		chat: true,
		owned: true,
		from: { group: "MONSTER_HUNTER", tier: 3 }
	} );
	assert.equal( page.titles[1]?.chat, false );
	assert.equal( page.titles[2]?.from, null, "an owned title no goal grants any more" );
	const pest = defined( page.achievements[1] );
	assert.deepEqual( [ pest.group, pest.name, pest.category, pest.have ], [
		"PEST_CONTROL",
		"Mangyang hunting",
		"MONSTERS",
		51
	] );
	assert.deepEqual( pest.tiers[1], {
		id: 22,
		tier: 2,
		text: "Defeat 1,000 Mangyang",
		count: 1000,
		done: 0,
		cap: 0,
		points: 5,
		title: 6,
		items: [ { id: 3675, count: 1, name: "" }, { id: 3676, count: 2, name: "" } ],
		first: 0,
		firstBy: [],
		firstAt: 0
	} );
	assert.equal( page.achievements[3]?.tiers[1]?.cap, 90 );
	assert.deepEqual( page.firsts, [] );
	const base = catalogue();
	const bad = [
		{ ...base, v: 1 },
		{ ...base, v: 2 },
		{ ...base, worn: -1 },
		{ ...base, categories: [ "monsters" ] },
		{ ...base, titles: [ { ...base.titles[0], color: "#12345" } ] },
		{ ...base, titles: [ { ...base.titles[0], chat: 3 } ] },
		{ ...base, titles: [ { ...base.titles[0], from: { group: "MONSTER HUNTER", tier: 3 } } ] },
		{ ...base, achievements: [ { ...base.achievements[0], tiers: [] } ] },
		{ ...base, achievements: [ { ...base.achievements[0], tiers: [ ...base.achievements[0].tiers ].reverse() } ] },
		{ ...base, achievements: [ { ...base.achievements[0], name: "" } ] },
		{
			...base,
			achievements: [ {
				...base.achievements[0],
				tiers: [ { ...base.achievements[0].tiers[0], items: [ { id: 61, n: 0 } ] } ]
			} ]
		}
	];
	for ( const body of bad ) assert.throws( () => decodeAchievementsWindow( windowFrame( body ).payload ), /Invalid/ );
	assert.equal( OP_TITLE_WINDOW, 0x3ff3 );
});

/*
================
withTier

The Server First catalogue with one tier of one achievement changed.
================
*/
function withTier( body, achievement, tier, change ) {
	return {
		...body,
		achievements: body.achievements.map( ( row, index ) =>
			index !== achievement ? row : {
				...row,
				tiers: row.tiers.map( ( cells, at ) => at === tier ? change( cells ) : cells )
			}
		)
	};
}

test("version 3 carries the Server Firsts: per tier who won it and when, and the Hall of Fame's list", () => {
	const body = withServerFirsts();
	const page = decodeAchievementsWindow( windowFrame( body ).payload );
	const [hunting, pests, giants] = page.achievements;
	// Unclaimed: the title, nobody, no time.
	assert.deepEqual( [ hunting?.tiers[2]?.first, hunting?.tiers[2]?.firstBy, hunting?.tiers[2]?.firstAt ], [
		9,
		[],
		0
	] );
	assert.deepEqual( [ pests?.tiers[0]?.first, pests?.tiers[0]?.firstBy, pests?.tiers[0]?.firstAt ], [
		10,
		[ "Hero" ],
		DEC_9
	] );
	assert.deepEqual( giants?.tiers[0]?.firstBy, [ "Hero", "Sage", "Tank" ], "a party wins together" );
	assert.equal( hunting?.tiers[0]?.first, 0, "a tier without a Server First" );
	assert.deepEqual( page.firsts, [
		{ goal: 3, group: "MONSTER_HUNTER", tier: 3, title: 9, by: [], at: 0 },
		{ goal: 21, group: "PEST_CONTROL", tier: 1, title: 10, by: [ "Hero" ], at: DEC_9 },
		{ goal: 41, group: "GIANT_SLAYER", tier: 1, title: 11, by: [ "Hero", "Sage", "Tank" ], at: DEC_10 }
	] );
	assert.deepEqual( page.titles.find( title => title.id === 9 )?.color, CYAN_RGBA );
	// What the server's encoder may leave out or write as null reads as none.
	const lean = decodeAchievementsWindow(
		windowFrame( {
			...withTier( body, 0, 2, ( { first, ...cells } ) => cells ),
			firsts: [ { goal: 3, group: "MONSTER_HUNTER", tier: 3, title: 9, by: null } ]
		} ).payload
	);
	assert.equal( lean.achievements[0]?.tiers[2]?.first, 0 );
	assert.deepEqual( lean.firsts[0]?.by, [] );
	assert.deepEqual( decodeAchievementsWindow( windowFrame( { ...body, firsts: null } ).payload ).firsts, [] );
	const tooMany = Array.from( { length: 33 }, ( _, index ) => "Member" + index );
	const bad = [
		// A tier: names without a time, a time without names, a winner without a title.
		withTier( body, 1, 0, cells => ({ ...cells, firstAt: 0 }) ),
		withTier( body, 1, 0, ( { firstBy, ...cells } ) => cells ),
		withTier( body, 1, 0, cells => ({ ...cells, first: 0 }) ),
		withTier( body, 1, 0, cells => ({ ...cells, first: 65536 }) ),
		withTier( body, 1, 0, cells => ({ ...cells, first: "10" }) ),
		withTier( body, 1, 0, cells => ({ ...cells, firstBy: [ "" ] }) ),
		withTier( body, 1, 0, cells => ({ ...cells, firstBy: [ "Line\nbreak" ] }) ),
		withTier( body, 1, 0, cells => ({ ...cells, firstBy: "Hero" }) ),
		withTier( body, 1, 0, cells => ({ ...cells, firstBy: tooMany }) ),
		withTier( body, 1, 0, cells => ({ ...cells, firstAt: -1 }) ),
		// The Hall of Fame's list.
		{ ...body, firsts: {} },
		{ ...body, firsts: [ { ...body.firsts[0], title: 0 } ] },
		{ ...body, firsts: [ { ...body.firsts[0], goal: 0 } ] },
		{ ...body, firsts: [ { ...body.firsts[0], tier: 0 } ] },
		{ ...body, firsts: [ { ...body.firsts[0], group: "MONSTER HUNTER" } ] },
		{ ...body, firsts: [ { ...body.firsts[0], at: DEC_10 } ] },
		{ ...body, firsts: [ { ...body.firsts[1], at: 0 } ] },
		{ ...body, firsts: [ { ...body.firsts[1], by: [ "x".repeat( 65 ) ] } ] },
		{ ...body, firsts: [ "MONSTER_HUNTER" ] }
	];
	for ( const [index, cells] of bad.entries() ) {
		assert.throws( () => decodeAchievementsWindow( windowFrame( cells ).payload ), /Invalid/, "case " + index );
	}
});

test("the reward items are named from the item references, and a reference that comes later names its item then", () => {
	const titles = createTitles();
	titles.receive( windowFrame(), itemReference );
	const page = defined( defined( titles.state() ).window );
	assert.deepEqual( page.achievements[1]?.tiers[1]?.items, [
		{ id: 3675, count: 1, name: "Blue Elixir" },
		{ id: 3676, count: 2, name: "" }
	] );
	// Nothing new: the same catalogue, nothing published again.
	assert.equal( titles.rename( itemReference ), false );
	assert.equal( defined( titles.state() ).window, page );
	// The reference arrives.
	const later = refObjId => refObjId === 3676 ? { name: "Red Elixir" } : itemReference( refObjId );
	assert.equal( titles.rename( later ), true );
	const renamed = defined( defined( titles.state() ).window );
	assert.equal( renamed.achievements[1]?.tiers[1]?.items[1]?.name, "Red Elixir" );
	assert.equal(
		renamed.achievements[0],
		page.achievements[0],
		"an achievement without a new name stays the same object"
	);
	assert.equal( createTitles().rename( later ), false, "no catalogue, nothing to name" );
});

test("the request is u8 op and u32 id, little-endian, and only what the server would take", () => {
	const titles = createTitles();
	// The setting off: no frame, nothing is ever sent.
	assert.equal( titles.request( { kind: "titles-open" } ), null );
	assert.equal( titles.request( { kind: "titles-remove" } ), null );
	assert.equal( titles.request( { kind: "titles-wear", id: 4 } ), null );
	titles.receive( rosterFrame( true, [] ), itemReference );
	assert.deepEqual( titles.request( { kind: "titles-open" } ), {
		opcode: OP_TITLE_REQUEST,
		payload: Uint8Array.of( 1, 0, 0, 0, 0 )
	} );
	assert.equal( OP_TITLE_REQUEST, 0x7ff3 );
	// No catalogue yet: nothing to wear or take off.
	assert.equal( titles.request( { kind: "titles-wear", id: 7 } ), null );
	const base = catalogue();
	titles.receive(
		windowFrame( { ...base, worn: 0, titles: [ ...base.titles, { ...base.titles[2], id: 300 } ] } ),
		itemReference
	);
	assert.deepEqual( titles.request( { kind: "titles-wear", id: 300 } )?.payload, Uint8Array.of( 2, 0x2c, 1, 0, 0 ) );
	assert.equal( titles.request( { kind: "titles-wear", id: 6 } ), null, "a locked title is not worn" );
	assert.equal( titles.request( { kind: "titles-remove" } ), null, "nothing worn" );
	titles.receive( windowFrame(), itemReference );
	assert.equal( titles.request( { kind: "titles-wear", id: 4 } ), null, "already worn" );
	assert.deepEqual( titles.request( { kind: "titles-remove" } )?.payload, Uint8Array.of( 3, 0, 0, 0, 0 ) );
	for ( const id of [ 0, -1, 1.5, 65536 ] ) {
		assert.throws( () => titles.request( { kind: "titles-wear", id } ), /Invalid title/ );
	}
});

const options = defaultGameOptions();
const local = { gid: 1, refObjId: 1907, kind: "local-player", name: "Me", heading: 0, regionId: 257, x: 0, y: 0, z: 0 };
const hero = { ...local, gid: 5, kind: "player", name: "Hero", guildName: "Guild" };
const HUNTER_BADGE = { text: "Monster Hunter", color: PURPLE_RGBA, chat: true };
const QUIET_BADGE = { text: "Pest Controller", color: BLUE_RGBA, chat: false };

/*
================
titledGame

A snapshot carrying only what the overhead rows read, with a roster.
================
*/
function titledGame( roster, more = {} ) {
	return /** @type {any} */ ({
		localGid: 1,
		social: emptySocial( "Me" ),
		vitals: [],
		...(roster ? { titles: { roster: new Map( roster ), window: null } } : {}),
		...more
	});
}

test("the nameplate carries every worn title in its colour before the name, with or without the Contributor's", () => {
	const roster = [ [ "Hero", HUNTER_BADGE ] ];
	const layout = overheadLayout( hero, local, titledGame( roster ), options );
	assert.equal( layout.titleText, "Monster Hunter" );
	assert.deepEqual( layout.titleColor, PURPLE_RGBA );
	assert.equal( layout.contributorText, "" );
	// A title kept out of chat still stands above the head.
	assert.equal(
		overheadLayout( hero, local, titledGame( [ [ "Hero", QUIET_BADGE ] ] ), options ).titleText,
		"Pest Controller"
	);
	// It rides the name's own line: no row above the name moves.
	const plain = overheadLayout( hero, local, titledGame( null ), options );
	assert.equal( plain.titleText, "" );
	assert.equal( layout.guildY, plain.guildY );
	assert.equal( layout.speechY, plain.speechY );
	// Both titles: the Contributor's keeps its place, the worn one stands next to the name.
	const both = overheadLayout( hero, local, titledGame( roster, { contributorTitles: [ "Hero" ] } ), options );
	assert.equal( both.contributorText, "Contributor" );
	assert.equal( both.titleText, "Monster Hunter" );
	assert.equal( titledLead( 60, 80 ), 60 + TITLE_NAME_GAP + 80 );
	assert.equal( titledLead( 60, 0 ), 60 );
	assert.equal( titledLead( 0, 80 ), 80 );
	// Only a player; the /id-off pass hides it with the other rows.
	assert.equal( overheadLayout( { ...hero, kind: "monster" }, local, titledGame( roster ), options ).titleText, "" );
	assert.equal( withoutBoardPass( layout ).titleText, "" );
	// The local player's own title shows too.
	const own = overheadLayout( local, local, titledGame( [ [ "Me", QUIET_BADGE ] ] ), options );
	assert.equal( own.titleText, "Pest Controller" );
});

const chatFixtureLayout = decodeAuthoredLayout(
	JSON.parse( readFileSync( CLIENT_PUBLIC_ROOT + "/assets/cif/layouts/ifchatviewer.json", "utf8" ) )
);

/*
================
chatDraws

The chat layout over lines with a recording text service; the drawn runs
come back in order.
================
*/
function chatDraws( lines, titleRoster, contributorTitles ) {
	/** @type {any[]} */
	const draws = [];
	chatLayout( {
		layout: chatFixtureLayout,
		width: 1024,
		height: 768,
		rows: 2,
		tab: 0,
		input: "",
		lines,
		contributorTitles,
		titleRoster,
		welcome: "",
		copy: key => key,
		size: () => [ 16, 16 ],
		text: ( value, rect, clip, color, style ) => {
			draws.push( { value, rect, color, style } );
			return [];
		},
		hover: null,
		pressed: null,
		measure: value => value.length * 7
	} );
	return draws;
}

test("chat writes a worn title as a coloured tag before the sender only where the title allows it", () => {
	const lines = [
		{ channel: 6, name: "Hero", text: "hello all", outgoing: false },
		{ channel: 1, name: "Sage", text: "quiet title", outgoing: false },
		{ channel: 7, name: "Hero", text: "a notice", outgoing: false }
	];
	const roster = new Map( [ [ "Hero", HUNTER_BADGE ], [ "Sage", QUIET_BADGE ] ] );
	const tag = chatTitleTag( "Monster Hunter" );
	assert.equal( tag, "[Monster Hunter] " );
	const draws = chatDraws( lines, roster, undefined );
	const tags = draws.filter( d => d.value === tag );
	assert.equal( tags.length, 1, "one tag on the sender's line, none on the notice" );
	assert.deepEqual( tags[0].color, PURPLE_RGBA );
	assert.deepEqual( tags[0].style, { fontStyle: 2 } );
	const rest = draws.find( d => d.value.startsWith( "Hero:" ) );
	assert.deepEqual( rest.color, chatLineColor( 6 ) );
	assert.equal( rest.rect[0], tags[0].rect[0] + tag.length * 7 );
	// The title without the chat flag: the line is plain.
	assert.equal( draws.filter( d => d.value === chatTitleTag( "Pest Controller" ) ).length, 0 );
	assert.equal( draws.filter( d => d.value.startsWith( "Sage:" ) ).length, 1 );
	// With the Contributor's tag too: that first, then the title, then the line.
	const both = chatDraws( lines, roster, [ "Hero" ] );
	const contributor = both.find( d => d.value === CONTRIBUTOR_TAG );
	const title = both.find( d => d.value === tag );
	const line = both.find( d => d.value.startsWith( "Hero:" ) );
	assert.equal( title.rect[0], contributor.rect[0] + CONTRIBUTOR_TAG.length * 7 );
	assert.equal( line.rect[0], title.rect[0] + tag.length * 7 );
	// No roster: plain lines.
	const bare = chatDraws( lines, undefined, undefined );
	assert.equal( bare.filter( d => d.value === tag ).length, 0 );
	assert.equal( bare.filter( d => d.value.startsWith( "Hero:" ) ).length, 1 );
});

/*
================
characterFixture

A world HUD with the Character window open, its recorded titles commands
and a stepper that returns the ids of the controls last presented.
================
*/
function characterFixture( titles ) {
	/** @type {any[]} */
	const sent = [];
	const f = uiFixture( command => {
		if ( command.kind === "gameplay" && String( command.command.kind ).startsWith( "titles-" ) ) {
			sent.push( command.command );
		}
	} );
	if ( titles ) f.state.gameplay.titles = titles;
	let now = 0;
	const ids = () => {
		for ( let i = 0; i < 6; i++ ) f.ui.step( f.state, now += 100 );
		return f.presented().controls.map( control => control.id );
	};
	ids();
	f.ui.event( { kind: "key", code: "KeyC" } );
	return { f, sent, ids };
}

test("with the setting off the name bar is the native one and nothing is sent", () => {
	const { f, sent, ids } = characterFixture( null );
	try {
		const shown = ids();
		assert.ok( shown.includes( "stat-str" ), "the character window is open" );
		assert.ok( !shown.some( id => id.startsWith( "sr-titles" ) ) );
		assert.ok( f.hasText( "Player" ), "the name alone" );
		assert.deepEqual( sent, [] );
	} finally {
		f.dispose();
	}
});

test("the name bar shows the worn title before the name and opens the window on its Titles tab", () => {
	const roster = new Map( [ [ "Player", QUIET_BADGE ] ] );
	const { f, sent, ids } = characterFixture( { roster, window: null } );
	try {
		const shown = ids();
		assert.ok( shown.includes( TITLES_NAME_ID ) );
		assert.ok( !shown.includes( "sr-titles-close" ) );
		assert.ok( f.hasText( "Pest Controller" ) && f.hasText( "Player" ) );
		// The Titles button stands in the name bar, at its left end, and is
		// written on: a player sees there is something to click.
		const controls = f.presented().controls;
		const button = defined( controls.find( control => control.id === TITLES_BUTTON_ID ) );
		const bar = defined( controls.find( control => control.id === TITLES_NAME_ID ) );
		assert.ok( button.rect[0] >= bar.rect[0] && button.rect[1] >= bar.rect[1] );
		assert.ok( button.rect[0] + button.rect[2] < bar.rect[0] + bar.rect[2] / 3, "at the bar's left end" );
		assert.ok( button.rect[1] + button.rect[3] <= bar.rect[1] + bar.rect[3] );
		assert.ok( controls.indexOf( button ) > controls.indexOf( bar ), "over the bar, so a click lands on it" );
		assert.ok( f.hasText( "Titles" ) );
		// The button opens the window on its Titles tab and asks once.
		f.ui.event( { kind: "activate", id: TITLES_BUTTON_ID } );
		assert.ok( ids().includes( "sr-titles-close" ) );
		assert.deepEqual( sent, [ { kind: "titles-open" } ] );
		f.ui.event( { kind: "activate", id: TITLES_BUTTON_ID } );
		assert.ok( !ids().includes( "sr-titles-close" ), "a second click closes it" );
		sent.length = 0;
		// So does the bar itself.
		f.ui.event( { kind: "activate", id: TITLES_NAME_ID } );
		assert.ok( ids().includes( "sr-titles-close" ) );
		assert.deepEqual( sent, [ { kind: "titles-open" } ] );
		assert.ok( f.hasText( "Loading..." ) );
		f.state.gameplay.titles = { roster, window: decodeAchievementsWindow( windowFrame().payload ) };
		const listed = ids();
		for (
			const id of [
				"sr-titles-tab:titles",
				"sr-titles-tab:achievements",
				"sr-titles-row:4",
				"sr-titles-remove",
				"sr-titles-wear:7"
			]
		) {
			assert.ok( listed.includes( id ), id );
		}
		assert.ok( listed.includes( "sr-titles-group:owned" ) && listed.includes( "sr-titles-group:ALCHEMY" ) );
		f.ui.event( { kind: "activate", id: "sr-titles-wear:7" } );
		assert.deepEqual( sent.at( -1 ), { kind: "titles-wear", id: 7 } );
		// A group of titles: the locked ones of Alchemy.
		f.ui.event( { kind: "activate", id: "sr-titles-group:ALCHEMY" } );
		ids();
		assert.ok( f.hasText( "Warlord" ) && f.hasText( "Locked" ) );
		// The other tab: the categories and the overview.
		f.ui.event( { kind: "activate", id: "sr-titles-tab:achievements" } );
		const tab = ids();
		assert.ok( tab.includes( "sr-titles-overview" ) && tab.includes( "sr-titles-category:MONSTERS" ) );
		assert.ok( f.hasText( "Recently completed" ) );
		f.ui.event( { kind: "key", code: "Escape" } );
		const closed = ids();
		assert.ok( !closed.includes( "sr-titles-close" ) );
		assert.ok( closed.includes( TITLES_NAME_ID ), "Escape closed the window first" );
	} finally {
		f.dispose();
	}
});

test("the name line stays centred between the Titles button and the level, and only the title gives way", () => {
	const ox = 100, button = titlesButtonRect( ox, 0 ), bar = titlesNameBarRect( ox, 0 );
	const centre = bar[0] + (bar[2] >> 1), levelWidth = 34, levelLeft = ox + 355 - levelWidth;
	// Room enough: the pair centred as one, the title whole.
	const fit = titlesNameFit( ox, 60, 50, levelWidth );
	assert.equal( fit.titleWidth, 60 );
	assert.equal( fit.nameLeft - fit.titleLeft, 60 + TITLE_NAME_GAP );
	assert.ok( Math.abs( (fit.titleLeft + fit.nameLeft + 50) / 2 - centre ) <= 1 );
	// A long title is cut shorter, never reaching the button or the level.
	const tight = titlesNameFit( ox, 200, 80, levelWidth );
	assert.ok( tight.titleWidth > 0 && tight.titleWidth < 200 );
	assert.ok( tight.titleLeft >= button[0] + button[2] );
	assert.ok( tight.nameLeft + 80 <= levelLeft );
	// Too little room for any of it: the name alone, still centred.
	const none = titlesNameFit( ox, 200, 220, levelWidth );
	assert.equal( none.titleWidth, 0 );
	assert.equal( none.nameLeft, centre - 110 );
	// No title: the name alone in the middle, as the original writes it.
	assert.equal( titlesNameFit( ox, 0, 50, levelWidth ).nameLeft, centre - 25 );
});
