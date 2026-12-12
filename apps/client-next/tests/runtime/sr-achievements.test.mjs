/*
===========================================================================

sr-achievements.test.mjs - the achievements window: categories, overview, cards, titles tab

Port-only, not native (server SRO_SR_CLASSIC_ACHIEVEMENTS).
The window as it stands: the Achievements tab
with the categories (the Overview first, each with its finished and all
goals) and the category's achievements as cards (name, tier marks, a bar
toward the next tier, the next reward and the title's tier; a click opens
every tier with its date or count), and the Titles tab whose locked
titles say which achievement and tier unlock them. Part 2: the Hall of Fame
entry with every Server First, the Server
First line of an opened card's tier, a Server First title's foot, the
Titles tab's groups and a card with many tiers (the PvP rank's twenty).

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import assert from "node:assert/strict";
import test from "node:test";
import {
	BLUE,
	BLUE_RGBA,
	catalogue,
	CYAN_RGBA,
	DEC_10,
	itemReference,
	PURPLE_RGBA,
	recordingKit,
	windowFrame,
	withServerFirsts
} from "../helpers/achievements-fixture.mjs";

const { decodeAchievementsWindow, namedAchievements } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/titles/titles.ts"
);
const {
	achievementDate,
	achievementProgress,
	achievementTierName,
	categoryCounts,
	hallOfFame,
	hallOfFameCounts,
	nearestGoals,
	recentGoals,
	rewardText,
	tierNumeral,
	titleServerFirst,
	titleSource,
	wrapRuns
} = await import( "../../src/engine/foundation/ui/achievements-layout.ts" );
const { titleAction, titleGroups, TITLES_NAME_ID } = await import(
	"../../src/engine/foundation/ui/titles-layout.ts"
);
const { createTitlesHud } = await import( "../../src/engine/runtime/ui/hud/titles-hud.ts" );

const GOOD = [ 0.47, 0.9, 0.47, 1 ];
const GREY = [ 0.5, 0.5, 0.5, 1 ];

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

/*
================
page

The fixture's catalogue as the worker publishes it, its items named.
================
*/
/** @param {any} [body] */
function page( body = catalogue() ) {
	return namedAchievements( decodeAchievementsWindow( windowFrame( body ).payload ), itemReference );
}

/*
================
openHud

A window opened by the name bar over the catalogue, on the given tab.
================
*/
/**
 * @param {string} [tab]
 * @param {any} [body]
 */
function openHud( tab = "titles", body = catalogue() ) {
	const hud = createTitlesHud(), titles = { roster: new Map(), window: page( body ) };
	hud.activate( TITLES_NAME_ID, titles );
	if ( tab === "achievements" ) hud.activate( "sr-titles-tab:achievements", titles );
	return { hud, titles };
}

/*
================
painted

One paint of the open window, recorded.
================
*/
function painted( hud, titles ) {
	const kit = recordingKit();
	hud.paint( kit.kit, titles );
	return kit;
}

test("a tier is a roman numeral after the name, and only when the achievement has several", () => {
	assert.deepEqual( [ 1, 2, 3, 4, 5, 9, 12, 40 ].map( tierNumeral ), [
		"I",
		"II",
		"III",
		"IV",
		"V",
		"IX",
		"XII",
		"XL"
	] );
	const catalog = page();
	const [hunting, , giants] = catalog.achievements;
	assert.equal( achievementTierName( hunting, hunting.tiers[1] ), "Monster hunting II" );
	assert.equal( achievementTierName( giants, giants.tiers[0] ), "Giant slayer", "one tier: the name alone" );
	assert.equal( achievementDate( DEC_10 ), "10 Dec" );
});

test("a card's bar runs toward the next tier, says Complete when none is left and names a waiting cap", () => {
	const catalog = page();
	const [hunting, pests, , alchemy] = catalog.achievements;
	assert.deepEqual( achievementProgress( hunting ), { kind: "count", text: "600 / 2,500", fraction: 600 / 2500 } );
	assert.deepEqual( achievementProgress( pests ), { kind: "count", text: "51 / 1,000", fraction: 51 / 1000 } );
	assert.deepEqual( achievementProgress( alchemy ), { kind: "cap", text: "Opens at level cap 90", fraction: 0 } );
	const done = { ...hunting, tiers: hunting.tiers.map( tier => ({ ...tier, done: DEC_10 }) ) };
	assert.deepEqual( achievementProgress( done ), { kind: "complete", text: "Complete", fraction: 1 } );
	// The rewards: names from the references, a count of one not written,
	// an item whose reference has not arrived named as unknown.
	assert.equal( rewardText( pests.tiers[1].items ), "Blue Elixir, Unknown item x2" );
	assert.equal( rewardText( hunting.tiers[1].items ), "Elixir x5" );
	assert.equal( rewardText( [] ), "" );
});

test("the overview counts goals per category, lists the latest finished and the closest open goals", () => {
	const catalog = page();
	assert.deepEqual( categoryCounts( catalog, "MONSTERS" ), { done: 3, total: 6 } );
	assert.deepEqual( categoryCounts( catalog, "ALCHEMY" ), { done: 1, total: 2 } );
	assert.deepEqual( recentGoals( catalog, 5 ).map( row => row.name + " " + row.date ), [
		"Mangyang hunting I 10 Dec",
		"Monster hunting II 9 Dec",
		"Monster hunting I 8 Dec",
		"Alchemy I 7 Dec"
	] );
	assert.equal( recentGoals( catalog, 2 ).length, 2 );
	// The next tier of each achievement, most done first; Alchemy II waits for its cap.
	assert.deepEqual( nearestGoals( catalog, 5 ).map( row => row.name + " " + row.progress.text ), [
		"Giant slayer 3 / 10",
		"Monster hunting III 600 / 2,500",
		"Mangyang hunting II 51 / 1,000"
	] );
});

test("a locked title says which achievement and tier unlock it", () => {
	const catalog = page();
	const [hunter, pests, sage, warlord] = catalog.titles;
	assert.deepEqual( titleSource( catalog, pests ), {
		by: "Unlocked by: Mangyang hunting II",
		text: "Defeat 1,000 Mangyang",
		progress: { kind: "count", text: "51 / 1,000", fraction: 51 / 1000 }
	} );
	assert.equal( titleSource( catalog, warlord )?.progress.text, "Opens at level cap 90" );
	assert.equal( titleSource( catalog, sage ), null, "no goal grants it" );
	assert.deepEqual( catalog.titles.map( title => titleAction( title, catalog.worn ) ), [
		"remove",
		"locked",
		"wear",
		"locked"
	] );
	assert.equal( titleSource( catalog, hunter )?.by, "Unlocked by: Monster hunting III" );
});

test("the name bar opens the window on its Titles tab and asks for the catalogue; Escape closes it", () => {
	const hud = createTitlesHud(), titles = { roster: new Map(), window: null };
	// Closed: nothing is painted.
	assert.equal( painted( hud, titles ).texts.length, 0 );
	assert.deepEqual( hud.activate( TITLES_NAME_ID, titles ), { handled: true, command: { kind: "titles-open" } } );
	assert.equal( hud.tab(), "titles" );
	assert.ok( painted( hud, titles ).text( "Loading..." ) );
	// On the other tab the bar brings the Titles tab back without asking again.
	hud.activate( "sr-titles-tab:achievements", titles );
	assert.deepEqual( hud.activate( TITLES_NAME_ID, titles ), { handled: true, command: null } );
	assert.equal( hud.tab(), "titles" );
	// On the Titles tab it closes the window.
	hud.activate( TITLES_NAME_ID, titles );
	assert.equal( hud.visible(), false );
	hud.activate( TITLES_NAME_ID, titles );
	assert.equal( hud.escape(), true );
	assert.equal( hud.escape(), false );
	// Without titles (the setting off) the bar opens nothing.
	assert.deepEqual( hud.activate( TITLES_NAME_ID, null ), { handled: true, command: null } );
	assert.equal( hud.visible(), false );
	assert.equal( hud.activate( "classic-menu-button", titles ).handled, false );
});

test("the Titles tab greys locked titles and tells where the chosen one comes from", () => {
	const { hud, titles } = openHud();
	// It opens on the owned titles.
	const list = painted( hud, titles );
	assert.deepEqual( list.text( "Monster Hunter" )?.color, PURPLE_RGBA, "an owned title in its colour" );
	assert.ok( list.text( "Sage" ) );
	assert.ok( !list.text( "Pest Controller" ), "a locked title is not among the owned" );
	assert.ok( list.text( "Worn" ) );
	assert.deepEqual( list.buttons.map( button => button.id ), [
		"sr-titles-tab:achievements",
		"sr-titles-tab:titles",
		"sr-titles-remove",
		"sr-titles-wear:7"
	] );
	assert.deepEqual( hud.activate( "sr-titles-wear:7", titles ).command, { kind: "titles-wear", id: 7 } );
	assert.deepEqual( hud.activate( "sr-titles-remove", titles ).command, { kind: "titles-remove" } );
	hud.activate( "sr-titles-group:MONSTERS", titles );
	const monsters = painted( hud, titles );
	assert.deepEqual( monsters.text( "Pest Controller" )?.color, GREY, "a locked one greyed" );
	assert.deepEqual( monsters.text( "Monster Hunter" )?.color, PURPLE_RGBA );
	assert.ok( !monsters.text( "Sage" ), "no goal grants it: not a Monsters title" );
	hud.activate( "sr-titles-row:6", titles );
	const chosen = painted( hud, titles );
	for ( const value of [ "Unlocked by: Mangyang hunting II", "Defeat 1,000 Mangyang", "51 / 1,000" ] ) {
		assert.ok( chosen.text( value ), value );
	}
	assert.deepEqual( chosen.texts.filter( text => text.value === "Pest Controller" ).at( -1 )?.color, BLUE_RGBA );
	hud.activate( "sr-titles-row:8", titles );
	const capped = painted( hud, titles );
	assert.ok( capped.text( "Opens at level cap 90" ) );
	assert.ok( !capped.texts.some( text => text.value.includes( " / " ) ) );
	// A chosen title the server no longer lists is let go.
	assert.equal( hud.reconcile( { roster: titles.roster, window: { ...titles.window, titles: [] } } ), true );
	assert.equal( hud.chosen(), 0 );
});

test("the Achievements tab lists the categories and opens on the overview", () => {
	const { hud, titles } = openHud( "achievements" );
	const overview = painted( hud, titles );
	const ids = overview.controls.map( control => control.id );
	assert.ok( ids.includes( "sr-titles-overview" ) );
	assert.ok( ids.includes( "sr-titles-category:MONSTERS" ) && ids.includes( "sr-titles-category:ALCHEMY" ) );
	for ( const value of [ "Overview", "Monsters", "Alchemy", "4/8", "3/6", "1/2", "4 / 8", "15", "10 Dec" ] ) {
		assert.ok( overview.text( value ), value );
	}
	assert.ok( overview.text( "Mangyang hunting I" ) && overview.text( "Giant slayer" ) );
	assert.ok( overview.text( "3 / 10" ) );
});

test("a category shows its achievements as cards that open to every tier", () => {
	const { hud, titles } = openHud( "achievements" );
	hud.activate( "sr-titles-category:MONSTERS", titles );
	assert.equal( hud.category(), "MONSTERS" );
	const cards = painted( hud, titles );
	const ids = cards.controls.map( control => control.id );
	assert.deepEqual( ids.filter( id => id.startsWith( "sr-titles-card:" ) ), [
		"sr-titles-card:MONSTER_HUNTER",
		"sr-titles-card:PEST_CONTROL",
		"sr-titles-card:GIANT_SLAYER"
	] );
	// Monster hunting: I and II done (green), III grants the title and is
	// drawn in the title's colour; the bar toward III; III pays a stone and
	// the title, so no separate title line.
	const marks = cards.texts.filter( text => [ "I", "II", "III" ].includes( text.value ) ).slice( 0, 3 );
	assert.deepEqual( marks.map( mark => mark.value ), [ "I", "II", "III" ] );
	assert.deepEqual( marks.map( mark => mark.color ), [ GOOD, GOOD, PURPLE_RGBA ] );
	assert.ok( cards.text( "600 / 2,500" ) );
	assert.ok( cards.text( "Weapon Stone" ) );
	assert.deepEqual( cards.texts.find( text => text.value === ", Monster Hunter" )?.color, PURPLE_RGBA );
	// Mangyang hunting's next tier pays two items and its title.
	assert.ok( cards.text( "Blue Elixir, Unknown item x2" ) );
	// Nothing open yet: no tier's text is written.
	assert.ok( !cards.text( "Defeat 100 monsters" ) );
	hud.activate( "sr-titles-card:MONSTER_HUNTER", titles );
	assert.equal( hud.expanded(), "MONSTER_HUNTER" );
	const open = painted( hud, titles );
	for (
		const value of [
			"Defeat 100 monsters",
			"Defeat 500 monsters",
			"Defeat 2,500 monsters",
			"8 Dec",
			"9 Dec",
			"Elixir x5"
		]
	) {
		assert.ok( open.text( value ), value );
	}
	assert.equal( open.texts.filter( text => text.value === "600 / 2,500" ).length, 2, "the bar and the open tier" );
	hud.activate( "sr-titles-card:MONSTER_HUNTER", titles );
	assert.equal( hud.expanded(), "", "a second click closes it" );
	// Alchemy: the next tier waits for the cap; the title's tier is named.
	hud.activate( "sr-titles-category:ALCHEMY", titles );
	const alchemy = painted( hud, titles );
	assert.ok( alchemy.text( "Opens at level cap 90" ) );
	assert.ok( alchemy.text( "Warlord" ) );
	// The overview again.
	hud.activate( "sr-titles-overview", titles );
	assert.equal( hud.category(), "" );
});

// The window's body as the fixture kit places it: the window is centred
// in 1280 x 720 (560 x 430), the body starts under the title bar and the
// tabs, the right side after the 150-pixel categories and a 12-pixel gap.
const BODY_TOP = 145 + 44 + 32;
const BODY_BOTTOM = 145 + 430 - 14;
const CONTENT_LEFT = 360 + 18 + 150 + 12;
// The cards keep the scroll bar's 8 pixels free; their lines sit inside
// a 6-pixel padding.
const CARD_RIGHT = CONTENT_LEFT + 362 - 8;
const MEASURE = 6;

test("the wheel scrolls a long category by one line of pixels and stops at its last line", () => {
	const base = catalogue();
	const many = Array.from( { length: 12 }, ( _, index ) => ({
		...base.achievements[2],
		group: "GIANT_" + index,
		name: "Giants " + index
	}) );
	const { hud, titles } = openHud( "achievements", { ...base, achievements: many } );
	hud.activate( "sr-titles-category:MONSTERS", titles );
	const first = painted( hud, titles );
	assert.ok( first.text( "Giants 0" ) && !first.text( "Giants 11" ) );
	assert.equal( hud.wheel( 5, 5, 1 ), false, "outside the window" );
	assert.equal( hud.wheel( 640, 360, 1 ), true );
	assert.equal( hud.cardScroll(), 18, "one line per notch" );
	for ( let i = 0; i < 100; i++ ) hud.wheel( 640, 360, 1 );
	const stop = hud.cardScroll();
	hud.wheel( 640, 360, 1 );
	assert.equal( hud.cardScroll(), stop, "never past the last line" );
	const last = painted( hud, titles );
	const giants = defined( last.text( "Giants 11" ) );
	assert.ok( giants.rect[1] < BODY_BOTTOM && !last.text( "Giants 0" ) );
	// The last card's last line (its next reward) ends at the bottom, inside
	// the card's padding: not a pixel further.
	const rewards = last.texts.filter( text => text.value === "Next reward: none" );
	assert.equal( defined( rewards.at( -1 ) ).rect[1] + 18, BODY_BOTTOM - 6 );
	// The scroll bar's thumb is as tall as the share in view.
	const thumbs = last.rects.filter( row => row.rect[2] === 4 && row.rect[0] === CONTENT_LEFT + 362 - 4 );
	assert.equal( thumbs.length, 2, "the track and the thumb" );
	assert.ok( thumbs[1].rect[3] < thumbs[0].rect[3] );
	assert.equal( thumbs[1].rect[1] + thumbs[1].rect[3], thumbs[0].rect[1] + thumbs[0].rect[3], "at the end" );
	hud.wheel( 640, 360, -1 );
	assert.equal( hud.cardScroll(), stop - 18 );
	// The server stops listing the category: the overview shows instead.
	assert.equal(
		hud.reconcile( { roster: titles.roster, window: { ...titles.window, categories: [ "ALCHEMY" ] } } ),
		true
	);
	assert.equal( hud.category(), "" );
	assert.equal( hud.reconcile( null ), true );
	assert.equal( hud.visible(), false );
	assert.equal( hud.reconcile( null ), false );
});

test("an open card with many tiers scrolls to its last tier line and stops there", () => {
	const base = catalogue();
	const tiers = Array.from( { length: 14 }, ( _, index ) => ({
		id: 100 + index,
		tier: index + 1,
		text: "Defeat " + (index + 1) * 1000 + " monsters in the deserts of the Taklamakan",
		count: (index + 1) * 1000,
		done: 0,
		cap: 0,
		points: 5,
		title: 0,
		items: [ { id: 61, n: index + 1 } ]
	}) );
	const long = { group: "MARATHON", name: "Marathon hunting", category: "MONSTERS", have: 10, tiers };
	const { hud, titles } = openHud( "achievements", { ...base, achievements: [ long ] } );
	hud.activate( "sr-titles-category:MONSTERS", titles );
	hud.activate( "sr-titles-card:MARATHON", titles );
	const top = painted( hud, titles );
	assert.ok( top.text( "XIV" ), "the marks" );
	assert.ok( !top.text( "Elixir x14" ), "the last tier is below the view" );
	// Before the fix the wheel over an open card showed nothing: it moved
	// whole cards and passed the only one.
	for ( let i = 0; i < 200; i++ ) hud.wheel( 640, 360, 1 );
	const bottom = painted( hud, titles );
	const last = defined( bottom.text( "Elixir x14" ) );
	assert.equal( last.rect[1] + 18, BODY_BOTTOM - 6, "the last line just in view, nothing scrolled past it" );
	assert.ok( bottom.texts.some( text => text.rect[0] >= CONTENT_LEFT && text.rect[1] >= BODY_TOP ), "content shows" );
	const stop = hud.cardScroll();
	hud.wheel( 640, 360, 1 );
	assert.equal( hud.cardScroll(), stop );
});

test("long rewards and texts wrap inside the card, nothing is cut", () => {
	const base = catalogue();
	const items = [ 3675, 3676, 3677, 3678, 3679, 3680, 3681, 3682 ].map( id => ({ id, n: 3 }) );
	const names = new Map( [
		[ 3675, "Elixir(weapon)" ],
		[ 3676, "Elixir(Shield)" ],
		[ 3677, "Elixir(protector)" ],
		[ 3678, "Elixir(accessory)" ],
		[ 3679, "Lucky powder 11 degree" ],
		[ 3680, "Steady stone (Lv.11)" ],
		[ 3681, "Courage stone (Lv.11)" ],
		[ 3682, "Philosophy stone (Lv.11)" ]
	] );
	const tier = {
		id: 51,
		tier: 1,
		text: "Defeat every unique of the Roc mountain, of Jangan and of Donwhang at least once",
		count: 30,
		done: 0,
		cap: 0,
		points: 5,
		title: 4,
		items
	};
	const body = {
		...base,
		achievements: [ { group: "UNIQUES", name: "Unique hunting", category: "MONSTERS", have: 3, tiers: [ tier ] } ]
	};
	const hud = createTitlesHud();
	const titles = {
		roster: new Map(),
		window: namedAchievements(
			decodeAchievementsWindow( windowFrame( body ).payload ),
			id => ({ name: names.get( id ) })
		)
	};
	hud.activate( TITLES_NAME_ID, titles );
	hud.activate( "sr-titles-tab:achievements", titles );
	hud.activate( "sr-titles-category:MONSTERS", titles );
	hud.activate( "sr-titles-card:UNIQUES", titles );
	const open = painted( hud, titles );
	const right = open.texts.filter( text => text.rect[0] >= CONTENT_LEFT );
	for ( const text of right ) {
		assert.ok(
			text.rect[0] + text.value.trimEnd().length * MEASURE <= CARD_RIGHT - 6,
			"inside the card: " + text.value
		);
	}
	// Every name is written whole: the next reward and the open tier's reward
	// both list all eight, and the tier's text is there word for word.
	const written = right.map( text => text.value ).join( " " ).replace( /\s+/g, " " );
	for ( const name of names.values() ) {
		assert.equal( written.split( name + " x3" ).length - 1, 2, name );
	}
	assert.ok( written.includes( "Defeat every unique of the Roc mountain, of Jangan and of Donwhang at least once" ) );
	assert.ok( written.includes( "Monster Hunter" ) );
});

test("a tier that grants a title is drawn in the title's colour, a finished one underlined", () => {
	const base = catalogue();
	const done = {
		...base.achievements[0],
		have: 2500,
		tiers: base.achievements[0].tiers.map( row => ({ ...row, done: DEC_10 }) )
	};
	const { hud, titles } = openHud( "achievements", { ...base, achievements: [ done, base.achievements[1] ] } );
	hud.activate( "sr-titles-category:MONSTERS", titles );
	const cards = painted( hud, titles );
	const marks = cards.texts.filter( text => [ "I", "II", "III" ].includes( text.value ) );
	// Monster hunting: all done, III in the title's colour; Mangyang
	// hunting: I done, II grants Pest Controller and is open.
	assert.deepEqual( marks.map( mark => mark.color ), [ GOOD, GOOD, PURPLE_RGBA, GOOD, BLUE_RGBA ] );
	const underlined = marks.filter( mark =>
		cards.rects.some( row =>
			String( row.color ) === String( GOOD ) && row.rect[0] === mark.rect[0] && row.rect[3] === 2 &&
			row.rect[2] === mark.value.length * MEASURE
		)
	);
	assert.deepEqual(
		underlined.map( mark => mark.value ),
		[ "I", "II", "III", "I" ],
		"every done tier, the open II not"
	);
	assert.ok( cards.text( "Complete" ) );
});

test("pieces of different colours wrap as one text, never wider than their place", () => {
	/** @type {readonly [number, number, number, number]} */
	const white = [ 1, 1, 1, 1 ];
	/** @type {readonly [number, number, number, number]} */
	const gold = [ 1, 0.84, 0.5, 1 ];
	const measure = value => value.length * MEASURE;
	const lines = wrapRuns(
		[ { text: "Reward: ", color: gold }, {
			text: "Elixir(weapon) x3, Elixir(Shield) x3, Elixir(protector) x3",
			color: white
		} ],
		120,
		measure
	);
	assert.ok( lines.length > 1 );
	for ( const line of lines ) {
		for ( const piece of line ) assert.ok( piece.x + measure( piece.text.trimEnd() ) <= 120, piece.text );
	}
	assert.deepEqual( lines[0]?.[0], { text: "Reward: ", color: gold, x: 0 } );
	assert.equal(
		lines.map( line => line.map( piece => piece.text ).join( "" ).trimEnd() ).join( " " ),
		"Reward: Elixir(weapon) x3, Elixir(Shield) x3, Elixir(protector) x3"
	);
	// A word wider than the whole place breaks at the glyph that does not fit.
	const long = wrapRuns( [ { text: "Philosophystone", color: white } ], 36, measure );
	assert.deepEqual( long.map( line => line[0]?.text ), [ "Philos", "ophyst", "one" ] );
	assert.equal( wrapRuns( [], 100, measure ).length, 1, "one line at least" );
});

test("the Titles tab writes a locked title's long source in full", () => {
	const base = catalogue();
	const text = "Defeat one thousand Mangyang in the fields west of Jangan, by day or by night, alone or with a party";
	const pests = {
		...base.achievements[1],
		tiers: [ base.achievements[1].tiers[0], { ...base.achievements[1].tiers[1], text } ]
	};
	const { hud, titles } = openHud( "titles", { ...base, achievements: [ base.achievements[0], pests ] } );
	hud.activate( "sr-titles-row:6", titles );
	const foot = painted( hud, titles );
	const written = foot.texts.map( row => row.value ).join( " " ).replace( /\s+/g, " " );
	assert.ok( written.includes( text ) );
	for ( const row of foot.texts ) {
		assert.ok( row.rect[0] + row.value.trimEnd().length * MEASURE <= 360 + 18 + 524, row.value );
	}
	assert.ok( foot.text( "51 / 1,000" ) );
});

// ============================================================================
// Part 2: the Server Firsts.

test("the Hall of Fame lists every Server First with its title, the goal and who won it when", () => {
	const catalog = page( withServerFirsts() );
	assert.deepEqual(
		hallOfFame( catalog ).map( row => [ row.title?.name, row.name, row.text, row.holders, row.date ] ),
		[
			[ "First Monster Hunter", "Monster hunting III", "Defeat 2,500 monsters", "", "" ],
			[ "Pest Pioneer", "Mangyang hunting I", "Defeat 40 Mangyang", "Hero", "9 Dec" ],
			[ "Giant Pioneer", "Giant slayer", "Defeat 10 giant monsters", "Hero, Sage, Tank", "10 Dec" ]
		]
	);
	assert.deepEqual( hallOfFame( catalog )[0]?.title?.color, CYAN_RGBA );
	assert.deepEqual( hallOfFameCounts( catalog ), { done: 2, total: 3 } );
	const [hunterFirst, pestFirst] = catalog.titles.filter( title => title.id === 9 || title.id === 10 );
	assert.equal( titleServerFirst( catalog, defined( pestFirst ) )?.holders, "Hero" );
	assert.equal( titleServerFirst( catalog, defined( hunterFirst ) )?.holders, "" );
	assert.equal( titleServerFirst( catalog, catalog.titles[0] ), null, "an ordinary title" );
	// A goal the catalogue does not list cannot be named and is left out.
	const stray = { ...catalog, firsts: [ ...catalog.firsts, { ...catalog.firsts[0], group: "GONE" } ] };
	assert.equal( hallOfFame( stray ).length, 3 );
	assert.deepEqual( hallOfFameCounts( page() ), { done: 0, total: 0 } );
});

test("the Hall of Fame is an entry after the Overview and shows each Server First in its box", () => {
	const plain = openHud( "achievements" );
	assert.ok(
		!painted( plain.hud, plain.titles ).controls.some( control => control.id === "sr-titles-hall" ),
		"without Server Firsts there is no Hall of Fame"
	);
	const { hud, titles } = openHud( "achievements", withServerFirsts() );
	const overview = painted( hud, titles );
	const column = overview.controls.map( control => control.id ).filter( id =>
		id === "sr-titles-overview" || id === "sr-titles-hall" || id.startsWith( "sr-titles-category:" )
	);
	assert.deepEqual( column, [
		"sr-titles-overview",
		"sr-titles-hall",
		"sr-titles-category:MONSTERS",
		"sr-titles-category:ALCHEMY"
	] );
	assert.ok( overview.text( "Hall of Fame" ) && overview.text( "2/3" ) );
	hud.activate( "sr-titles-hall", titles );
	assert.equal( hud.hall(), true );
	assert.equal( hud.category(), "" );
	const hall = painted( hud, titles );
	assert.deepEqual( defined( hall.text( "First Monster Hunter" ) ).color, CYAN_RGBA, "the title in its colour" );
	assert.deepEqual( defined( hall.text( "Pest Pioneer" ) ).color, CYAN_RGBA );
	for (
		const value of [
			"Monster hunting III",
			"Defeat 2,500 monsters",
			"Not claimed yet",
			"Mangyang hunting I",
			"Defeat 40 Mangyang",
			"Won by ",
			"Hero",
			" on 9 Dec",
			"Hero, Sage, Tank",
			" on 10 Dec"
		]
	) {
		assert.ok( hall.text( value ), value );
	}
	assert.ok( !hall.controls.some( control => control.id.startsWith( "sr-titles-card:" ) ), "the boxes open nothing" );
	assert.ok( hall.controls.find( control => control.id === "sr-titles-hall" )?.selected );
	assert.ok( !hall.controls.find( control => control.id === "sr-titles-overview" )?.selected );
	// A category or the Overview leaves the Hall of Fame.
	hud.activate( "sr-titles-category:MONSTERS", titles );
	assert.equal( hud.hall(), false );
	hud.activate( "sr-titles-hall", titles );
	hud.activate( "sr-titles-overview", titles );
	assert.equal( hud.hall(), false );
	// The server stops listing Server Firsts: the Hall of Fame is let go.
	hud.activate( "sr-titles-hall", titles );
	assert.equal( hud.reconcile( { roster: titles.roster, window: { ...titles.window, firsts: [] } } ), true );
	assert.equal( hud.hall(), false );
	assert.equal( hud.reconcile( titles ), false );
});

test("a long party of winners wraps inside its box and the Hall of Fame scrolls to its last line", () => {
	const base = withServerFirsts();
	const party = [ "Alexandros", "Bartholomew", "Constantine", "Demetrius", "Evangeline", "Fitzgerald", "Gwendolyn" ];
	const firsts = Array.from( { length: 8 }, () => ({ ...base.firsts[2], by: party }) );
	const { hud, titles } = openHud( "achievements", { ...base, firsts } );
	hud.activate( "sr-titles-hall", titles );
	const top = painted( hud, titles );
	const right = top.texts.filter( text => text.rect[0] >= CONTENT_LEFT );
	for ( const text of right ) {
		assert.ok( text.rect[0] + text.value.trimEnd().length * MEASURE <= CARD_RIGHT - 6, "inside: " + text.value );
	}
	const written = right.map( text => text.value ).join( " " ).replace( /\s+/g, " " );
	assert.ok( written.includes( "Won by " + party.join( ", " ) + " on 10 Dec" ), "every name, nothing cut" );
	for ( let i = 0; i < 200; i++ ) hud.wheel( 640, 360, 1 );
	assert.ok( hud.cardScroll() > 0 );
	const bottom = painted( hud, titles );
	const last = defined( bottom.texts.filter( text => text.value === " on 10 Dec" ).at( -1 ) );
	assert.equal( last.rect[1] + 18, BODY_BOTTOM - 6, "the last line just in view, nothing scrolled past it" );
	const stop = hud.cardScroll();
	hud.wheel( 640, 360, 1 );
	assert.equal( hud.cardScroll(), stop );
});

test("an opened card names a tier's Server First in the title's colour and who won it", () => {
	const { hud, titles } = openHud( "achievements", withServerFirsts() );
	hud.activate( "sr-titles-category:MONSTERS", titles );
	const closed = painted( hud, titles );
	assert.ok( !closed.texts.some( text => text.value.startsWith( "Server First" ) ), "only an opened card says it" );
	hud.activate( "sr-titles-card:MONSTER_HUNTER", titles );
	const hunting = painted( hud, titles );
	assert.deepEqual( defined( hunting.text( "Server First: First Monster Hunter" ) ).color, CYAN_RGBA );
	assert.ok( !hunting.text( ", won by " ), "not claimed yet: no winner" );
	assert.equal( hunting.texts.filter( text => text.value.startsWith( "Server First" ) ).length, 1, "tier III only" );
	hud.activate( "sr-titles-card:PEST_CONTROL", titles );
	const pests = painted( hud, titles );
	assert.deepEqual( defined( pests.text( "Server First: Pest Pioneer" ) ).color, CYAN_RGBA );
	assert.ok( pests.text( ", won by " ) && pests.text( "Hero" ) );
	hud.activate( "sr-titles-card:GIANT_SLAYER", titles );
	// A party won together; the names wrap onto the next line where they must.
	const giants = painted( hud, titles ).texts.map( text => text.value ).join( " " ).replace( /\s+/g, " " )
		.replace( / ,/g, "," );
	assert.ok( giants.includes( "Server First: Giant Pioneer, won by Hero, Sage, Tank" ), giants );
});

test("a locked Server First title's foot names its goal and who won it, never a bar", () => {
	const { hud, titles } = openHud( "titles", withServerFirsts() );
	hud.activate( "sr-titles-row:9", titles );
	const open = painted( hud, titles );
	for ( const value of [ "Server First: Monster hunting III", "Defeat 2,500 monsters", "Not claimed yet" ] ) {
		assert.ok( open.text( value ), value );
	}
	assert.ok( !open.texts.some( text => text.value.includes( " / " ) ), "no count toward it" );
	hud.activate( "sr-titles-row:11", titles );
	const won = painted( hud, titles );
	for ( const value of [ "Server First: Giant slayer", "Won by ", "Hero, Sage, Tank", " on 10 Dec" ] ) {
		assert.ok( won.text( value ), value );
	}
});

test("the Titles tab sorts the titles into groups: Owned, Server First, the categories, Other", () => {
	const catalog = page( withServerFirsts() );
	assert.deepEqual( titleGroups( catalog ).map( row => [ row.code, row.name, row.owned, row.total ] ), [
		[ "owned", "Owned", 2, 7 ],
		[ "first", "Server First", 0, 3 ],
		[ "MONSTERS", "Monsters", 1, 2 ],
		[ "ALCHEMY", "Alchemy", 0, 1 ],
		[ "other", "Other", 1, 1 ]
	] );
	const { hud, titles } = openHud( "titles", withServerFirsts() );
	assert.equal( hud.group(), "owned" );
	const owned = painted( hud, titles );
	const groups = owned.controls.map( control => control.id ).filter( id => id.startsWith( "sr-titles-group:" ) );
	assert.deepEqual( groups, [
		"sr-titles-group:owned",
		"sr-titles-group:first",
		"sr-titles-group:MONSTERS",
		"sr-titles-group:ALCHEMY",
		"sr-titles-group:other"
	] );
	assert.ok( owned.text( "Owned" ) && owned.text( "2/7" ) && owned.text( "0/3" ) );
	// The list stands right of the column, never under it.
	for ( const value of [ "Monster Hunter", "Sage" ] ) {
		assert.ok( defined( owned.text( value ) ).rect[0] >= CONTENT_LEFT, value );
	}
	hud.activate( "sr-titles-row:4", titles );
	hud.activate( "sr-titles-group:first", titles );
	assert.equal( hud.chosen(), 0, "a new group lets the chosen title go" );
	const firsts = painted( hud, titles );
	const rows = firsts.controls.map( control => control.id ).filter( id => id.startsWith( "sr-titles-row:" ) );
	assert.deepEqual( rows, [ "sr-titles-row:9", "sr-titles-row:10", "sr-titles-row:11" ] );
	// A group the catalogue no longer has goes back to Owned.
	assert.equal( hud.reconcile( { roster: titles.roster, window: page() } ), true );
	assert.equal( hud.group(), "owned" );
	// Closing forgets the group.
	hud.activate( "sr-titles-group:ALCHEMY", titles );
	hud.escape();
	hud.activate( TITLES_NAME_ID, titles );
	assert.equal( hud.group(), "owned" );
});

/*
================
withPvpRank

The catalogue with a PvP rank of twenty tiers, each granting the rank's
title (part 2): rank I held, the next is II.
================
*/
function withPvpRank() {
	const base = catalogue();
	const ranks = Array.from( { length: 20 }, ( _, index ) => index + 1 );
	return {
		...base,
		categories: [ ...base.categories, "PVP" ],
		titles: [
			...base.titles,
			...ranks.map( rank => ({
				id: 100 + rank,
				name: "Rank " + rank,
				color: BLUE,
				owned: rank === 1,
				from: { group: "PVP_RANK", tier: rank }
			}) )
		],
		achievements: [
			...base.achievements,
			{
				group: "PVP_RANK",
				name: "PvP rank",
				category: "PVP",
				have: 1,
				tiers: ranks.map( rank => ({
					id: 200 + rank,
					tier: rank,
					text: "Reach rank " + rank,
					count: rank,
					done: rank === 1 ? DEC_10 : 0,
					cap: 0,
					points: 10,
					title: 100 + rank,
					items: [],
					first: 0
				}) )
			}
		]
	};
}

test("a card with twenty tiers writes its name whole and its numerals in rows under it, inside the card", () => {
	const { hud, titles } = openHud( "achievements", withPvpRank() );
	hud.activate( "sr-titles-category:PVP", titles );
	const card = painted( hud, titles );
	const name = defined( card.text( "PvP rank" ) );
	const numerals = new Set( Array.from( { length: 20 }, ( _, index ) => tierNumeral( index + 1 ) ) );
	const marks = card.texts.filter( text => numerals.has( text.value ) );
	assert.equal( marks.length, 20 );
	for ( const mark of marks ) {
		assert.ok( mark.rect[0] >= name.rect[0], mark.value + " not left of the card" );
		assert.ok( mark.rect[0] + mark.value.length * MEASURE <= CARD_RIGHT - 6, mark.value + " not past its edge" );
		assert.ok( mark.rect[1] > name.rect[1], mark.value + " under the name" );
	}
	assert.ok( new Set( marks.map( mark => mark.rect[1] ) ).size >= 2, "in rows" );
	// Every tier grants a title: the next reward names it, and no extra
	// line names a done tier's title.
	assert.ok( card.text( "Rank 2" ) );
	assert.ok( !card.texts.some( text => text.value.startsWith( "Title at" ) ) );
	// Opened, the tier texts start after the widest numeral, XVIII.
	hud.activate( "sr-titles-card:PVP_RANK", titles );
	const open = painted( hud, titles );
	const first = defined( open.text( "Reach rank 1" ) );
	assert.ok( first.rect[0] - name.rect[0] >= "XVIII".length * MEASURE + 6 );
});
