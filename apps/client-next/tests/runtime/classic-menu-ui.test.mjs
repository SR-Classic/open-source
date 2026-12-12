/*
===========================================================================

classic-menu-ui.test.mjs - the shard's own menu in the HUD (port-only, not native)

Without a published menu nothing of it exists and the help key is the
original's. With one, a button opens the list, the help key opens the Game
Guide and the list together and closes whatever of the two is open, and a
click on an entry asks the server and shows its page.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const { uiFixture } = await import( "../helpers/ui-fixture.mjs" );
const { classicMenuTabs } = await import( "../../src/engine/foundation/ui/classic-menu-layout.ts" );

const WINTER = { id: 1, title: "Winter Event", icon: "icon/etc/wintereventguide_1.ddj", kind: "page" };
const RULES = { id: 2, title: "Server Rules", icon: "icon/etc/eventguide_1.ddj", kind: "page" };
const PAGE = {
	entry: 1,
	title: "Winter Event",
	lines: [ { style: "head", text: "Snow" }, { style: "text", text: "Hunt Snow Slaves." } ],
	sequence: 1
};

/*
================
menuFixture

A world HUD, its recorded gameplay commands and a stepper that returns
the ids of the controls last presented.
================
*/
function menuFixture( classicMenu ) {
	const sent = [];
	const f = uiFixture( command => {
		if ( command.kind === "gameplay" && command.command.kind === "classic-menu" ) sent.push( command.command );
	} );
	if ( classicMenu ) f.state.gameplay.classicMenu = classicMenu;
	let now = 0;
	const ids = () => {
		for ( let i = 0; i < 6; i++ ) f.ui.step( f.state, now += 100 );
		return f.presented().controls.map( control => control.id );
	};
	return { f, sent, ids };
}

test("without a published menu there is no button and the help key opens only the Game Guide", () => {
	const { f, sent, ids } = menuFixture( null );
	try {
		assert.ok( !ids().some( id => id.startsWith( "classic-menu" ) ) );
		f.ui.event( { kind: "key", code: "KeyH" } );
		const open = ids();
		assert.ok( open.includes( "guide-drag" ), "the help key opens the Game Guide" );
		assert.ok( !open.some( id => id.startsWith( "classic-menu" ) ) );
		f.ui.event( { kind: "key", code: "KeyH" } );
		assert.ok( !ids().includes( "guide-drag" ), "the help key closes the Game Guide again" );
		assert.deepEqual( sent, [] );
	} finally {
		f.dispose();
	}
});

test("the button opens the list, asks the server for it and closes it again", () => {
	const { f, sent, ids } = menuFixture( { entries: [ WINTER, RULES ], page: null } );
	try {
		const closed = ids();
		assert.ok( closed.includes( "classic-menu-button" ) );
		assert.ok( !closed.includes( "classic-menu-entry:1" ) );
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		const open = ids();
		assert.ok( open.includes( "classic-menu-entry:1" ) && open.includes( "classic-menu-entry:2" ) );
		assert.ok( !open.includes( "guide-drag" ), "the button opens the menu alone" );
		assert.ok( f.hasText( "Winter Event" ) && f.hasText( "Server Rules" ) );
		assert.deepEqual( sent, [ { kind: "classic-menu", operation: 0, entry: 0 } ] );
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		assert.ok( !ids().includes( "classic-menu-entry:1" ) );
	} finally {
		f.dispose();
	}
});

test("the help key opens the Game Guide and the menu, and closes whatever is open", () => {
	const { f, ids } = menuFixture( { entries: [ WINTER ], page: null } );
	try {
		// A key counts only once the HUD has seen the world.
		let now = ids();
		f.ui.event( { kind: "key", code: "KeyH" } );
		now = ids();
		assert.ok( now.includes( "guide-drag" ) && now.includes( "classic-menu-entry:1" ), "both open" );
		f.ui.event( { kind: "key", code: "KeyH" } );
		now = ids();
		assert.ok( !now.includes( "guide-drag" ) && !now.includes( "classic-menu-entry:1" ), "both closed" );
		// Only the menu open: the key closes it and leaves the Game Guide shut.
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		assert.ok( ids().includes( "classic-menu-entry:1" ) );
		f.ui.event( { kind: "key", code: "KeyH" } );
		now = ids();
		assert.ok( !now.includes( "guide-drag" ) && !now.includes( "classic-menu-entry:1" ), "menu closed alone" );
		// Only the Game Guide open (the menu closed by its own button): the key closes it.
		f.ui.event( { kind: "key", code: "KeyH" } );
		f.ui.event( { kind: "activate", id: "classic-menu-close" } );
		now = ids();
		assert.ok( now.includes( "guide-drag" ) && !now.includes( "classic-menu-entry:1" ) );
		f.ui.event( { kind: "key", code: "KeyH" } );
		now = ids();
		assert.ok( !now.includes( "guide-drag" ) && !now.includes( "classic-menu-entry:1" ), "guide closed alone" );
	} finally {
		f.dispose();
	}
});

test("an entry asks the server, waits for its page and shows it; another list takes it away", () => {
	const { f, sent, ids } = menuFixture( { entries: [ WINTER, RULES ], page: null } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		ids();
		f.ui.event( { kind: "activate", id: "classic-menu-entry:1" } );
		assert.ok( ids().includes( "classic-menu-page-close" ) );
		assert.ok( f.hasText( "Loading..." ) );
		assert.deepEqual( sent.at( -1 ), { kind: "classic-menu", operation: 1, entry: 1 } );
		f.state.gameplay.classicMenu = { entries: [ WINTER, RULES ], page: PAGE };
		ids();
		assert.ok( f.hasText( "Hunt Snow Slaves." ) && f.hasText( "Snow" ) && !f.hasText( "Loading..." ) );
		// Another entry never shows the page of the first under its own title.
		f.ui.event( { kind: "activate", id: "classic-menu-entry:2" } );
		ids();
		assert.ok( f.hasText( "Loading..." ) && !f.hasText( "Hunt Snow Slaves." ) );
		// The event ended: the server lists the menu without the winter entry.
		f.ui.event( { kind: "activate", id: "classic-menu-entry:1" } );
		f.state.gameplay.classicMenu = { entries: [ RULES ], page: null };
		const after = ids();
		assert.ok( !after.includes( "classic-menu-page-close" ) && !after.includes( "classic-menu-entry:1" ) );
		assert.ok( after.includes( "classic-menu-entry:2" ) );
	} finally {
		f.dispose();
	}
});

test("Escape closes the page, then the list; a shard that stops publishing closes everything", () => {
	const { f, ids } = menuFixture( { entries: [ WINTER ], page: PAGE } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:1" } );
		assert.ok( ids().includes( "classic-menu-page-close" ) );
		f.ui.event( { kind: "key", code: "Escape" } );
		let now = ids();
		assert.ok( !now.includes( "classic-menu-page-close" ) && now.includes( "classic-menu-entry:1" ) );
		f.ui.event( { kind: "key", code: "Escape" } );
		assert.ok( !ids().includes( "classic-menu-entry:1" ) );
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		assert.ok( ids().includes( "classic-menu-entry:1" ) );
		delete f.state.gameplay.classicMenu;
		now = ids();
		assert.ok( !now.some( id => id.startsWith( "classic-menu" ) ) );
	} finally {
		f.dispose();
	}
});

test("a long page scrolls with its buttons and with the wheel over it, a short one has neither", () => {
	const lines = Array.from( { length: 50 }, ( _, i ) => ({ style: "text", text: "Row number " + (i + 1) + "." }) );
	const { f, ids } = menuFixture( { entries: [ WINTER ], page: { ...PAGE, lines } } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:1" } );
		assert.ok( ids().includes( "classic-menu-page-down" ) );
		assert.ok( f.hasText( "Row number 1." ) && !f.hasText( "Row number 50." ) );
		// The page's close button sits in its top right corner.
		const corner = f.presented().controls.find( control => control.id === "classic-menu-page-close" ).rect;
		const page = [ corner[0] - 300, corner[1] ];
		// The wheel away from the page leaves it alone; over it, it scrolls.
		f.ui.event( { kind: "scroll", x: 5, y: 5, delta: 1 } );
		ids();
		assert.ok( f.hasText( "Row number 1." ) );
		f.ui.event( { kind: "scroll", x: page[0] + 20, y: page[1] + 60, delta: 1 } );
		ids();
		assert.ok( !f.hasText( "Row number 1." ) && f.hasText( "Row number 4." ) );
		for ( let i = 0; i < 8; i++ ) f.ui.event( { kind: "activate", id: "classic-menu-page-down" } );
		ids();
		assert.ok( f.hasText( "Row number 50." ) );
		f.state.gameplay.classicMenu = { entries: [ WINTER ], page: PAGE };
		assert.ok( !ids().includes( "classic-menu-page-down" ) );
	} finally {
		f.dispose();
	}
});

test("a link entry is a button with its address and asks the server nothing", () => {
	const link = {
		id: 5,
		title: "Discord",
		icon: "icon/etc/eventguide_1.ddj",
		kind: "link",
		url: "https://discord.gg/example"
	};
	const { f, sent, ids } = menuFixture( { entries: [ link, WINTER ], page: null } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		assert.ok( ids().includes( "classic-menu-link:5" ) );
		const controls = f.presented().controls;
		assert.equal(
			controls.find( control => control.id === "classic-menu-link:5" ).href,
			"https://discord.gg/example"
		);
		// Only link entries carry an address: no other control opens a tab.
		assert.deepEqual( controls.filter( control => control.href ).map( control => control.id ), [
			"classic-menu-link:5"
		] );
		const before = sent.length;
		f.ui.event( { kind: "activate", id: "classic-menu-link:5" } );
		const after = ids();
		assert.equal( sent.length, before );
		assert.ok( !after.includes( "classic-menu-page-close" ), "a link opens no page window" );
		assert.ok( after.includes( "classic-menu-link:5" ), "the list stays open" );
	} finally {
		f.dispose();
	}
});

test("a table entry asks the server and shows its list with headings, rows and note", () => {
	const uniques = { id: 30, title: "Uniques", icon: "icon/etc/eventguide_1.ddj", kind: "table" };
	const table = {
		entry: 30,
		title: "Uniques",
		columns: [
			{ title: "Unique", width: 190, align: "left" },
			{ title: "Lv", width: 36, align: "right" },
			{ title: "Status", width: 70, align: "center" },
			{ title: "", width: 200, align: "left" }
		],
		rows: [
			[ { text: "Tiger Girl" }, { text: "20" }, { text: "ALIVE", tone: "good" }, { text: "for 12 min" } ],
			[ { text: "Uruchi" }, { text: "40" }, { text: "DEAD", tone: "bad" }, { text: "died 3 h 5 min ago" } ]
		],
		note: "Open this entry again for a fresh list.",
		tabs: [],
		tab: 0,
		sequence: 1
	};
	const { f, sent, ids } = menuFixture( { entries: [ uniques, WINTER ], page: PAGE, table: null } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:30" } );
		assert.ok( ids().includes( "classic-menu-page-close" ) );
		assert.deepEqual( sent.at( -1 ), { kind: "classic-menu", operation: 1, entry: 30 } );
		// The winter page that is still published is never shown under the list's title.
		assert.ok( f.hasText( "Loading..." ) && !f.hasText( "Hunt Snow Slaves." ) );
		f.state.gameplay.classicMenu = { entries: [ uniques, WINTER ], page: PAGE, table };
		const shown = ids();
		assert.ok( !f.hasText( "Loading..." ) );
		for (
			const text of [ "Status", "Tiger Girl", "ALIVE", "for 12 min", "Uruchi", "DEAD", "died 3 h 5 min ago" ]
		) {
			assert.ok( f.hasText( text ), text );
		}
		assert.ok( f.hasText( "Open this entry again for a fresh list." ) );
		assert.ok( !shown.includes( "classic-menu-page-down" ), "two rows need no scrolling" );
		// A long list scrolls like a page.
		const many = Array.from( { length: 60 }, ( _, i ) => [
			{ text: "Unique " + (i + 1) },
			{ text: "60" },
			{ text: "DEAD", tone: "bad" },
			{ text: "" }
		] );
		f.state.gameplay.classicMenu = { entries: [ uniques, WINTER ], page: PAGE, table: { ...table, rows: many } };
		assert.ok( ids().includes( "classic-menu-page-down" ) );
		assert.ok( f.hasText( "Unique 1" ) && !f.hasText( "Unique 60" ) );
		for ( let i = 0; i < 10; i++ ) f.ui.event( { kind: "activate", id: "classic-menu-page-down" } );
		ids();
		assert.ok( f.hasText( "Unique 60" ) );
	} finally {
		f.dispose();
	}
});

test("an entry's window opens beside the list, whatever its width, and never over it", () => {
	const narrow = { id: 30, title: "Uniques", icon: "icon/etc/eventguide_1.ddj", kind: "table" };
	const wide = { id: 31, title: "Events", icon: "icon/etc/eventguide_1.ddj", kind: "table" };
	const table = ( entry, widths ) => ({
		entry,
		title: "List",
		columns: widths.map( width => ({ title: "Column", width, align: "left" }) ),
		rows: [ widths.map( () => ({ text: "cell" }) ) ],
		tabs: [],
		tab: 0,
		note: "",
		sequence: entry
	});
	const { f, ids } = menuFixture( { entries: [ narrow, wide ], page: null, table: null } );
	try {
		const rects = id => {
			f.ui.event( { kind: "activate", id: "classic-menu-entry:" + id } );
			f.state.gameplay.classicMenu = {
				entries: [ narrow, wide ],
				page: null,
				table: table( id, id === 30 ? [ 190, 60 ] : [ 200, 150, 250, 180 ] )
			};
			ids();
			const controls = f.presented().controls;
			return {
				close: controls.find( control => control.id === "classic-menu-page-close" ).rect,
				list: controls.find( control => control.id === "window-drag:ClassicMenu" ).rect
			};
		};
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		ids();
		// The narrow list first, then the wide one: the wide window still ends left of the list.
		for ( const id of [ 30, 31, 30 ] ) {
			const { close, list } = rects( id );
			assert.ok( close[0] + close[2] <= list[0], "entry " + id + " ends left of the list" );
			assert.ok( close[0] > 0 && close[0] < f.state.width, "entry " + id + " is inside the screen" );
		}
	} finally {
		f.dispose();
	}
});

test("a list with tabs shows them, marks the one asked for and asks the server for a clicked one", () => {
	const ranking = { id: 40, title: "Ranking", icon: "icon/etc/eventguide_1.ddj", kind: "table" };
	const board = ( tab, name ) => ({
		entry: 40,
		title: "Ranking",
		tabs: [ { id: 0, title: "Level" }, { id: 1, title: "Gear" }, { id: 2, title: "Guilds" } ],
		tab,
		columns: [ { title: "#", width: 34, align: "right" }, { title: "Name", width: 150, align: "left" } ],
		rows: [ [ { text: "1" }, { text: name } ] ],
		note: "Your place: 120 of 150.",
		sequence: tab + 1
	});
	const { f, sent, ids } = menuFixture( { entries: [ ranking ], page: null, table: null } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:40" } );
		f.state.gameplay.classicMenu = { entries: [ ranking ], page: null, table: board( 0, "LevelKing" ) };
		let now = ids();
		assert.ok( now.includes( "classic-menu-tab:0" ) && now.includes( "classic-menu-tab:2" ) );
		assert.ok( f.hasText( "LevelKing" ) && f.hasText( "Your place: 120 of 150." ) );
		const selected = () =>
			f.presented().controls.filter( control => control.id.startsWith( "classic-menu-tab:" ) && control.selected )
				.map(
					control => control.id
				);
		assert.deepEqual( selected(), [ "classic-menu-tab:0" ] );
		f.ui.event( { kind: "activate", id: "classic-menu-tab:1" } );
		assert.deepEqual( sent.at( -1 ), { kind: "classic-menu", operation: 2, entry: 40, view: 1 } );
		ids();
		assert.deepEqual( selected(), [ "classic-menu-tab:1" ], "the asked tab is marked before its answer" );
		f.state.gameplay.classicMenu = { entries: [ ranking ], page: null, table: board( 1, "GearKing" ) };
		ids();
		assert.ok( f.hasText( "GearKing" ) && !f.hasText( "LevelKing" ) );
		// Opening the entry again asks for it without a view; the marked tab is then the answer's own.
		f.ui.event( { kind: "activate", id: "classic-menu-entry:40" } );
		assert.deepEqual( sent.at( -1 ), { kind: "classic-menu", operation: 1, entry: 40 } );
		f.state.gameplay.classicMenu = { entries: [ ranking ], page: null, table: board( 0, "LevelKing" ) };
		ids();
		assert.deepEqual( selected(), [ "classic-menu-tab:0" ] );
	} finally {
		f.dispose();
	}
});

test("tabs that do not fit one row with every label whole wrap onto more rows", () => {
	const measure = value => value.length * 6;
	// Nine short boards keep their one row; three of the lobby fill it at the widest a tab is drawn.
	const nine = [ "Level", "Gear", "Guilds", "Uniques", "Trader", "Hunter", "Thief", "Tower", "PvP" ];
	assert.deepEqual( classicMenuTabs( nine, 492, measure ), { each: 51, perRow: 9, rows: 1 } );
	assert.deepEqual( classicMenuTabs( [ "Solo PvE", "Battleground", "Ranked" ], 564, measure ), {
		each: 96,
		perRow: 3,
		rows: 1
	} );
	// The tenth board: two even rows, every tab wide enough for "Achievements".
	const ten = classicMenuTabs( [ ...nine, "Achievements" ], 492, measure );
	assert.deepEqual( ten, { each: 95, perRow: 5, rows: 2 } );
	assert.ok( ten.each >= measure( "Achievements" ) + 4 );
	// A narrower window takes more rows rather than cutting a label.
	const narrow = classicMenuTabs( [ ...nine, "Achievements" ], 344, measure );
	assert.equal( narrow.rows, 3 );
	assert.ok( narrow.each >= measure( "Achievements" ) + 4 && narrow.perRow * narrow.each <= 344 );
});

test("the ranking's Achievements board shows its tab whole beside the other nine", () => {
	const ranking = { id: 40, title: "Ranking", icon: "icon/etc/eventguide_1.ddj", kind: "table" };
	const titles = [
		"Level",
		"Gear",
		"Guilds",
		"Uniques",
		"Trader",
		"Hunter",
		"Thief",
		"Tower",
		"PvP",
		"Achievements"
	];
	const board = {
		entry: 40,
		title: "Ranking",
		tabs: titles.map( ( title, id ) => ({ id, title }) ),
		tab: 9,
		columns: [
			{ title: "#", width: 34, align: "right" },
			{ title: "Name", width: 190, align: "left" },
			{ title: "Points", width: 90, align: "right" }
		],
		rows: [ [ { text: "1" }, { text: "PointsKing" }, { text: "1,250" } ] ],
		note: "Your place: 3 of 40.",
		sequence: 1
	};
	const { f, ids } = menuFixture( { entries: [ ranking ], page: null, table: null } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:40" } );
		f.state.gameplay.classicMenu = { entries: [ ranking ], page: null, table: board };
		ids();
		const tabs = f.presented().controls.filter( control => control.id.startsWith( "classic-menu-tab:" ) );
		assert.equal( tabs.length, 10 );
		assert.deepEqual( tabs.filter( tab => tab.selected ).map( tab => tab.label ), [ "Achievements" ] );
		// Every label is drawn whole: a label cut by its button would lose glyphs.
		for ( const title of titles ) assert.ok( f.hasText( title ), title );
		for ( const value of [ "Points", "PointsKing", "1,250" ] ) assert.ok( f.hasText( value ), value );
		// No two tabs overlap, and they stand in more than one row.
		for ( const [index, tab] of tabs.entries() ) {
			for ( const other of tabs.slice( index + 1 ) ) {
				const apart = tab.rect[0] + tab.rect[2] <= other.rect[0] ||
					other.rect[0] + other.rect[2] <= tab.rect[0] ||
					tab.rect[1] + tab.rect[3] <= other.rect[1] || other.rect[1] + other.rect[3] <= tab.rect[1];
				assert.ok( apart, tab.label + " and " + other.label );
			}
		}
		assert.ok( new Set( tabs.map( tab => tab.rect[1] ) ).size > 1 );
	} finally {
		f.dispose();
	}
});

test("the lobby shows its categories as tabs and its game modes as cards", () => {
	const battleground = { id: 60, title: "Battleground", icon: "icon/etc/eventguide_1.ddj", kind: "lobby" };
	const card = ( id, title, extra ) => ({
		id,
		title,
		icon: "icon/etc/eventguide_1.ddj",
		subtitle: "4 to 16 players, level 20+",
		status: "UPCOMING",
		have: 1,
		need: 4,
		max: 16,
		line: "sign-up opens in 3 h 5 min",
		action: "",
		enabled: false,
		...extra
	});
	const lobby = ( tab, cards ) => ({
		entry: 60,
		title: "Battleground",
		tabs: [ { id: 1, title: "Solo PvE" }, { id: 2, title: "Battleground" }, { id: 3, title: "Ranked" } ],
		tab,
		cards,
		note: "The lobby is being built.",
		sequence: tab
	});
	const { f, sent, ids } = menuFixture( { entries: [ battleground ], page: null, table: null, lobby: null } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:60" } );
		assert.ok( ids().includes( "classic-menu-page-close" ) );
		assert.ok( f.hasText( "Loading..." ) );
		f.state.gameplay.classicMenu = {
			entries: [ battleground ],
			page: null,
			table: null,
			lobby: lobby( 1, [
				card( 11, "Survival Arena", { status: "OPEN", tone: "good", need: 0, line: "Enter at Event So-Ok." } )
			] )
		};
		let now = ids();
		assert.ok( now.includes( "classic-menu-tab:1" ) && now.includes( "classic-menu-tab:3" ) );
		assert.ok( f.hasText( "Survival Arena" ) && f.hasText( "OPEN" ) && f.hasText( "Enter at Event So-Ok." ) );
		assert.ok( !f.hasText( "1 / 16" ), "a mode that needs nobody has no bar" );
		assert.ok( !now.some( id => id.startsWith( "classic-menu-card:" ) ), "a card without an action has no button" );
		const marked = () =>
			f.presented().controls.filter( control => control.id.startsWith( "classic-menu-tab:" ) && control.selected )
				.map(
					control => control.id
				);
		assert.deepEqual( marked(), [ "classic-menu-tab:1" ], "the answer's own tab is marked before any click" );
		f.ui.event( { kind: "activate", id: "classic-menu-tab:2" } );
		assert.deepEqual( sent.at( -1 ), { kind: "classic-menu", operation: 2, entry: 60, view: 2 } );
		f.state.gameplay.classicMenu = {
			entries: [ battleground ],
			page: null,
			table: null,
			lobby: lobby( 2, [
				card( 10, "Capture the Flag", {} ),
				card( 12, "Team Deathmatch", { action: "Join", enabled: true } )
			] )
		};
		now = ids();
		assert.deepEqual( marked(), [ "classic-menu-tab:2" ] );
		assert.ok(
			f.hasText( "Capture the Flag" ) && f.hasText( "1 / 16" ) && !f.hasText( "1 / 4" ) &&
				f.hasText( "sign-up opens in 3 h 5 min" )
		);
		assert.ok( !f.hasText( "Survival Arena" ) );
		assert.ok( now.includes( "classic-menu-card:12" ) && !now.includes( "classic-menu-card:10" ) );
		// The card's button tells the server which mode was pressed; the server decides the rest.
		f.ui.event( { kind: "activate", id: "classic-menu-card:12" } );
		assert.deepEqual( sent.at( -1 ), { kind: "classic-menu", operation: 3, entry: 60, mode: 12 } );
	} finally {
		f.dispose();
	}
});

test("a card writes its line out in full, also beside its button", () => {
	const battleground = { id: 60, title: "Battleground", icon: "icon/etc/eventguide_1.ddj", kind: "lobby" };
	const line = "Entries today: 1 of 3. Resets in 22 h 58 min.";
	const lobby = {
		entry: 60,
		title: "Battleground",
		tabs: [ { id: 1, title: "Solo PvE" } ],
		tab: 1,
		cards: [ {
			id: 1,
			title: "Survival Arena",
			icon: "icon/etc/eventguide_1.ddj",
			subtitle: "Solo, level 20+",
			status: "OPEN",
			tone: "good",
			have: 0,
			need: 0,
			max: 1,
			line,
			action: "Enter",
			enabled: true
		} ],
		note: "",
		sequence: 1
	};
	const { f, ids } = menuFixture( { entries: [ battleground ], page: null, table: null, lobby } );
	try {
		f.ui.event( { kind: "activate", id: "classic-menu-button" } );
		f.ui.event( { kind: "activate", id: "classic-menu-entry:60" } );
		assert.ok( ids().includes( "classic-menu-card:1" ) );
		// Every word of the line is on the card: nothing ends in dots.
		for ( const word of [ "Entries today: 1 of 3.", "Resets in", "22 h 58 min." ] ) {
			assert.ok( f.hasText( word ), word );
		}
	} finally {
		f.dispose();
	}
});

test("a running team match shows its score plate, and the plate's button opens the statistics", () => {
	const rows = [
		{
			name: "Alpha",
			race: "CH",
			masteries: [ 0, 0 ],
			guild: "Wolves",
			team: 0,
			kills: 3,
			deaths: 1,
			assists: 2,
			left: false
		},
		{
			name: "Bravo",
			race: "EU",
			masteries: [ 0, 0 ],
			guild: "",
			team: 1,
			kills: 1,
			deaths: 3,
			assists: 0,
			left: true
		}
	];
	const match = {
		title: "Team Deathmatch",
		team: 0,
		score: [ 3, 1 ],
		endsAt: 600000,
		expiresAt: 630000,
		respawnAt: 0,
		result: "",
		rows,
		goal: 0,
		points: [],
		carrier: null,
		round: 0,
		rounds: 0,
		pauseEndsAt: 0,
		down: false,
		notice: "",
		sequence: 1
	};
	const board = changes => ({ entries: [ RULES ], page: null, match: { ...match, ...changes } });
	const { f, ids } = menuFixture( board( {} ) );
	// The plate's scores and clock are written in the game's large font, the team names in its title font.
	const LARGE = "4", TITLE = "2";
	try {
		const running = ids();
		assert.ok( running.includes( "classic-menu-match-stats" ), "the plate has its button" );
		assert.ok( !running.includes( "classic-menu-match-close" ), "the statistics are closed until asked for" );
		assert.ok( f.hasText( "Red", TITLE ) && f.hasText( "Blue", TITLE ) );
		assert.ok( f.hasText( "3", LARGE ) && f.hasText( "1", LARGE ) && f.hasText( ":", LARGE ) );
		// A narrower screen keeps the plate's place and leaves the team names out.
		f.state.width = 1280;
		const narrow = ids();
		assert.ok( narrow.includes( "classic-menu-match-stats" ) );
		const button = f.presented().controls.find( control => control.id === "classic-menu-match-stats" ).rect;
		assert.ok( button[0] >= 640 + 130 && button[0] + button[2] <= 1280 - 230, "beside the target's window" );
		f.state.width = 1600;
		assert.ok( !f.hasText( "A team mate can resurrect you before." ), "a living player sees no revive count" );
		// Dead: the count to the camp revive shows until a board says he lives.
		f.state.gameplay.classicMenu = board( { respawnAt: 600000, sequence: 2 } );
		ids();
		assert.ok( f.hasText( "A team mate can resurrect you before." ) );
		f.state.gameplay.classicMenu = board( { sequence: 3 } );
		ids();
		assert.ok( !f.hasText( "A team mate can resurrect you before." ) );
		f.ui.event( { kind: "activate", id: "classic-menu-match-stats" } );
		assert.ok( ids().includes( "classic-menu-match-close" ) );
		assert.ok(
			f.hasText( "Alpha" ) && f.hasText( "Wolves" ) && f.hasText( "Bravo (left)" ) && f.hasText( "Assists" )
		);
		assert.ok( f.hasText( "Team Red  (your team)", TITLE ) && f.hasText( "Team Blue", TITLE ) );
		f.ui.event( { kind: "key", code: "Escape" } );
		assert.ok( !ids().includes( "classic-menu-match-close" ), "Escape closes the statistics" );
		// The decided match opens them by itself, once, and says when they close.
		f.state.gameplay.classicMenu = board( { result: "WIN", sequence: 4 } );
		assert.ok( ids().includes( "classic-menu-match-close" ) );
		assert.ok( f.hasText( "WIN     3  :  1", LARGE ) && f.hasText( "WIN", LARGE ) );
		// A Conquest: a badge per point, what the player's standing in one does, and the goal.
		const point = {
			name: "Mid",
			regionId: 31447,
			x: 1845,
			y: 1199,
			z: 65,
			radius: 150,
			owner: -1,
			taker: -1,
			progressMs: 0,
			needMs: 10000,
			runningSince: 0,
			contested: false,
			inside: false,
			verb: "",
			idle: "",
			flag: false
		};
		const conquest = points => board( { title: "Conquest", goal: 500, points, sequence: 5 + points.length } );
		f.state.gameplay.classicMenu = conquest( [ point, { ...point, name: "Home", owner: 0 } ] );
		ids();
		assert.ok(
			f.hasText( "Mid", TITLE ) && f.hasText( "Free" ) && f.hasText( "Home", TITLE ) &&
				f.hasText( "First to 500" )
		);
		assert.ok( !f.hasText( "Stay inside the circle." ), "a player outside every point reads nothing about one" );
		// The count is frozen at six of ten seconds (runningSince 0): four seconds are left.
		f.state.gameplay.classicMenu = conquest( [ { ...point, taker: 0, progressMs: 6000, inside: true } ] );
		ids();
		assert.ok(
			f.hasText( "Capturing Mid: 4 s", TITLE ) && f.hasText( "Stay inside the circle." ) && f.hasText( "4 s" )
		);
		f.state.gameplay.classicMenu = conquest( [
			{ ...point, taker: 0, progressMs: 6000, inside: true, contested: true },
			point,
			point
		] );
		ids();
		assert.ok( f.hasText( "Mid is contested", TITLE ) && f.hasText( "Contested" ) );
		f.state.gameplay.classicMenu = conquest( [ { ...point, owner: 0, inside: true }, point, point, point ] );
		ids();
		assert.ok( f.hasText( "Mid is yours", TITLE ) );
		// A decided Conquest shows no points any more.
		f.state.gameplay.classicMenu = board( {
			title: "Conquest",
			goal: 500,
			points: [ point ],
			result: "LOSE",
			sequence: 20
		} );
		ids();
		assert.ok( !f.hasText( "First to 500" ) );
		// A Capture the Flag: the lying flag and the bases as badges; the carrier's badge and his own notice.
		const flagPoint = { ...point, name: "Flag", flag: true, verb: "Taking the", radius: 40 };
		const base = {
			...point,
			name: "Red Base",
			owner: 0,
			verb: "Delivering to",
			idle: "Bring the flag here to score.",
			radius: 40
		};
		const ctf = extra =>
			board( { title: "Capture the Flag", goal: 3, sequence: 40 + Object.keys( extra ).length, ...extra } );
		f.state.gameplay.classicMenu = ctf( {
			points: [ { ...flagPoint, taker: 0, progressMs: 2000, needMs: 5000, inside: true }, base ]
		} );
		ids();
		assert.ok(
			f.hasText( "Taking the Flag: 3 s", TITLE ) && f.hasText( "Red Base", TITLE ) && f.hasText( "First to 3" )
		);
		f.state.gameplay.classicMenu = ctf( {
			points: [ base ],
			carrier: { name: "Bravo", gid: 4711, team: 1, self: false },
			x: 1
		} );
		ids();
		assert.ok( f.hasText( "Flag", TITLE ) && f.hasText( "Bravo" ) && !f.hasText( "You carry the flag", TITLE ) );
		f.state.gameplay.classicMenu = ctf( {
			points: [ base ],
			carrier: { name: "Alpha", gid: 4712, team: 0, self: true },
			x: 1,
			y: 2
		} );
		ids();
		assert.ok( f.hasText( "You carry the flag", TITLE ) );
		// In his base the carrier reads the delivery's count in place of the reminder.
		f.state.gameplay.classicMenu = ctf( {
			points: [ { ...base, taker: 0, progressMs: 5000, needMs: 15000, inside: true } ],
			carrier: { name: "Alpha", gid: 4712, team: 0, self: true },
			x: 1,
			y: 2,
			z: 3
		} );
		ids();
		assert.ok( f.hasText( "Delivering to Red Base: 10 s", TITLE ) && !f.hasText( "You carry the flag", TITLE ) );
		// A player in his own base without the flag reads what the base is for.
		f.state.gameplay.classicMenu = ctf( {
			points: [ flagPoint, { ...base, inside: true } ],
			a: 1,
			b: 2,
			c: 3,
			d: 4
		} );
		ids();
		assert.ok( f.hasText( "Bring the flag here to score." ) && f.hasText( "Take it" ) );
		// A match of rounds: the round under the plate, the count to the next one, the dead player's notice.
		f.state.gameplay.classicMenu = board( {
			title: "Tag Team",
			round: 2,
			rounds: 3,
			pauseEndsAt: 10 ** 9,
			sequence: 30
		} );
		ids();
		assert.ok( f.hasText( "Round 2 of 3" ) && f.hasText( "Nobody can be attacked until it begins." ) );
		f.state.gameplay.classicMenu = board( { title: "Tag Team", round: 2, rounds: 3, down: true, sequence: 31 } );
		ids();
		assert.ok( f.hasText( "You are out", TITLE ) && !f.hasText( "Nobody can be attacked until it begins." ) );
		f.state.gameplay.classicMenu = board( { title: "Tag Team", round: 2, rounds: 3, sequence: 32 } );
		ids();
		assert.ok( f.hasText( "Round 2 of 3" ) && !f.hasText( "You are out", TITLE ) );
		// The decided round is said to the dead too, in place of his own notice.
		f.state.gameplay.classicMenu = board( {
			title: "Tag Team",
			round: 2,
			rounds: 3,
			down: true,
			notice: "Team Blue won this round",
			sequence: 33
		} );
		ids();
		assert.ok(
			f.hasText( "Team Blue won this round", TITLE ) && f.hasText( "Round 2 is over." ) &&
				!f.hasText( "You are out", TITLE )
		);
		// Without a match the plate and the statistics are gone.
		f.state.gameplay.classicMenu = { entries: [ RULES ], page: null, match: null };
		assert.ok( !ids().some( id => id.startsWith( "classic-menu-match" ) ) );
	} finally {
		f.dispose();
	}
});
