/*
===========================================================================

classic-menu.test.mjs - the shard's own menu as the worker keeps it

Port-only (SRO_SR_CLASSIC_MENU): the server lists the entries a player may
see and answers an opened entry with its page; the worker keeps the last
answers. No frame ever arrives with the flag off, so the state stays null
and the client has no menu.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import { defined } from "../helpers/defined.mjs";

const {
	createClassicMenu,
	classicMenuRequest,
	OP_CLASSIC_MENU,
	OP_CLASSIC_MENU_PAGE,
	OP_CLASSIC_MENU_TABLE,
	OP_CLASSIC_MENU_LOBBY,
	OP_CLASSIC_MENU_MATCH,
	OP_CLASSIC_MENU_REQUEST,
	CLASSIC_MENU_LIST,
	CLASSIC_MENU_OPEN
} = await import(
	sourceFileUrl(
		"src/engine/runtime/simulation/worker/session/world/gameplay/classic-menu/classic-menu.ts"
	).href
);

const json = value => new TextEncoder().encode( JSON.stringify( value ) );
const list = entries => ({ opcode: OP_CLASSIC_MENU, payload: json( { version: 1, entries } ) });
const page = ( entry, lines ) => ({
	opcode: OP_CLASSIC_MENU_PAGE,
	payload: json( { version: 1, entry, title: "Winter Event", lines } )
});
const winter = { id: 1, title: "Winter Event", icon: "icon/srclassicmenu/winter.ddj", kind: "page" };
const rules = { id: 2, title: "Server Rules", icon: "icon/srclassicmenu/rules.ddj", kind: "page" };

test("no menu exists until the server lists one", () => {
	const menu = createClassicMenu();
	assert.equal( menu.state(), null );
	assert.equal( menu.receive( { opcode: 0x3fc0, payload: new Uint8Array( 5 ) } ), false );
	assert.equal( menu.state(), null );
	// A page without a listed menu has nothing to belong to.
	assert.equal( menu.receive( page( 1, [] ) ), true );
	assert.equal( menu.state(), null );
});

test("a list publishes its entries in the server's order, and an empty list is a menu too", () => {
	const menu = createClassicMenu();
	assert.equal( menu.receive( list( [ winter, rules ] ) ), true );
	assert.deepEqual( menu.state(), { entries: [ winter, rules ], page: null, table: null, lobby: null, match: null } );
	menu.receive( list( [] ) );
	assert.deepEqual( menu.state(), { entries: [], page: null, table: null, lobby: null, match: null } );
	menu.clear();
	assert.equal( menu.state(), null );
});

test("a page answer is kept with a growing sequence and leaves with its entry", () => {
	const menu = createClassicMenu();
	menu.receive( list( [ winter, rules ] ) );
	const lines = [ { style: "head", text: "Snow" }, { style: "text", text: "" } ];
	menu.receive( page( 1, lines ) );
	assert.deepEqual( menu.state().page, { entry: 1, title: "Winter Event", lines, sequence: 1 } );
	menu.receive( page( 1, lines ) );
	assert.equal( menu.state().page.sequence, 2 );
	// A page of an entry the menu does not hold is not shown.
	menu.receive( page( 7, lines ) );
	assert.equal( menu.state().page.entry, 1 );
	// The same list keeps the open page; a list without the entry drops it.
	menu.receive( list( [ winter, rules ] ) );
	assert.equal( menu.state().page.entry, 1 );
	menu.receive( list( [ rules ] ) );
	assert.equal( menu.state().page, null );
});

test("an entry of an unknown kind is left out; the rest of the menu stays", () => {
	const menu = createClassicMenu();
	menu.receive( list( [ { ...winter, kind: "ranking" }, rules ] ) );
	assert.deepEqual( menu.state().entries, [ rules ] );
});

test("a malformed body is a protocol error", () => {
	const bad = [
		{ opcode: OP_CLASSIC_MENU, payload: json( { version: 2, entries: [] } ) },
		{ opcode: OP_CLASSIC_MENU, payload: json( { version: 1 } ) },
		list( [ { ...winter, id: 0 } ] ),
		list( [ { ...winter, title: "" } ] ),
		list( [ { ...winter, icon: "icon/../secret.ddj" } ] ),
		list( [ { ...winter, icon: "https://example.com/a.png" } ] ),
		list( [ winter, winter ] ),
		list( [ { ...winter, kind: 5 } ] ),
		page( 1, [ { style: "bold", text: "x" } ] ),
		page( 1, [ { style: "text" } ] ),
		page( 0, [] ),
		{ opcode: OP_CLASSIC_MENU_PAGE, payload: new TextEncoder().encode( "{" ) }
	];
	for ( const frame of bad ) {
		const menu = createClassicMenu();
		assert.throws( () => menu.receive( frame ), Error, new TextDecoder().decode( frame.payload ) );
	}
});

test("a request names its operation and entry in three bytes", () => {
	assert.deepEqual( classicMenuRequest( CLASSIC_MENU_LIST, 0 ), {
		opcode: OP_CLASSIC_MENU_REQUEST,
		payload: Uint8Array.of( 0, 0, 0 )
	} );
	assert.deepEqual( classicMenuRequest( CLASSIC_MENU_OPEN, 300 ), {
		opcode: OP_CLASSIC_MENU_REQUEST,
		payload: Uint8Array.of( 1, 0x2c, 0x01 )
	} );
	for ( const [operation, entry] of [ [ 0, 1 ], [ 1, 0 ], [ 1, 10000 ], [ 3, 1 ], [ 1, 1.5 ] ] ) {
		assert.throws( () => classicMenuRequest( operation, entry ) );
	}
});

test("the same request is sent once, not again at once; nothing is asked without a menu", () => {
	const menu = createClassicMenu();
	assert.equal( menu.request( CLASSIC_MENU_LIST, 0, 1000 ), null );
	menu.receive( list( [ winter, rules ] ) );
	assert.ok( menu.request( CLASSIC_MENU_LIST, 0, 1000 ) );
	// The help key hammered: 2000 more asks inside the same second send nothing.
	let sent = 0;
	for ( let i = 0; i < 2000; i++ ) if ( menu.request( CLASSIC_MENU_LIST, 0, 1000 + i / 4 ) ) sent++;
	assert.equal( sent, 0 );
	// Another request is not held back by the first, and time lets the same one through again.
	assert.ok( menu.request( CLASSIC_MENU_OPEN, 1, 1001 ) );
	assert.equal( menu.request( CLASSIC_MENU_OPEN, 1, 1500 ), null );
	assert.ok( menu.request( CLASSIC_MENU_OPEN, 2, 1500 ) );
	assert.ok( menu.request( CLASSIC_MENU_OPEN, 2, 2600 ) );
	menu.clear();
	assert.equal( menu.request( CLASSIC_MENU_LIST, 0, 9000 ), null );
});

test("a link entry keeps its https address; any other address is a protocol error", () => {
	const menu = createClassicMenu();
	const discord = { id: 5, title: "Discord", icon: "icon/srclassicmenu/discord.ddj", kind: "link" };
	menu.receive( list( [ { ...discord, url: "https://discord.gg/example" }, rules ] ) );
	assert.deepEqual( menu.state().entries, [ { ...discord, url: "https://discord.gg/example" }, rules ] );
	for (
		const url of [
			undefined,
			"",
			"http://example.com/",
			"javascript:alert(1)",
			"data:text/html,x",
			"file:///c:/windows",
			"//example.com/",
			"https://user:pw@example.com/",
			"not an address"
		]
	) {
		assert.throws( () => createClassicMenu().receive( list( [ { ...discord, url } ] ) ), Error, String( url ) );
	}
});

test("a table answer is kept for its entry, lines up with its columns and leaves with its entry", () => {
	const uniques = { id: 30, title: "Uniques", icon: "icon/srclassicmenu/uniques.ddj", kind: "table" };
	const columns = [ { title: "Unique", width: 190, align: "left" }, { title: "Status", width: 70, align: "center" } ];
	const table = rows => ({
		opcode: OP_CLASSIC_MENU_TABLE,
		payload: json( { version: 1, entry: 30, title: "Uniques", tabs: [], tab: 0, columns, rows, note: "fresh" } )
	});
	const menu = createClassicMenu();
	menu.receive( list( [ uniques, rules ] ) );
	// Every tone the server knows passes: good, bad, warn and the reader's own row.
	const rows = [
		[ { text: "Tiger Girl" }, { text: "ALIVE", tone: "good" } ],
		[ { text: "Uruchi", tone: "self" }, { text: "DEAD", tone: "bad" } ],
		[ { text: "Isyutaru" }, { text: "SOON", tone: "warn" } ]
	];
	assert.equal( menu.receive( table( rows ) ), true );
	assert.deepEqual( menu.state().table, {
		entry: 30,
		title: "Uniques",
		tabs: [],
		tab: 0,
		columns,
		rows,
		note: "fresh",
		sequence: 1
	} );
	assert.equal( menu.state().page, null );
	// A row that does not line up, an unknown tone or a wild column is a protocol error.
	for (
		const bad of [ [ [ { text: "only one cell" } ] ], [ [ { text: "a" }, { text: "b", tone: "pink" } ] ], [ [
			"text",
			"text"
		] ] ]
	) {
		assert.throws( () => createClassicMenu().receive( table( bad ) ) );
	}
	assert.throws( () =>
		createClassicMenu().receive( {
			opcode: OP_CLASSIC_MENU_TABLE,
			payload: json( {
				version: 1,
				entry: 30,
				title: "x",
				columns: [ { title: "a", width: 5000, align: "left" } ],
				rows: [],
				note: ""
			} )
		} )
	);
	menu.receive( list( [ rules ] ) );
	assert.equal( menu.state().table, null );
});

test("a list with several views keeps its tabs, and a view request names its view in a fourth byte", () => {
	const ranking = { id: 40, title: "Ranking", icon: "icon/srclassicmenu/ranking.ddj", kind: "table" };
	const tabs = [ { id: 0, title: "Level" }, { id: 1, title: "Gear" } ];
	const menu = createClassicMenu();
	menu.receive( list( [ ranking ] ) );
	menu.receive( {
		opcode: OP_CLASSIC_MENU_TABLE,
		payload: json( { version: 1, entry: 40, title: "Ranking", tabs, tab: 1, columns: [], rows: [], note: "" } )
	} );
	assert.deepEqual( menu.state().table.tabs, tabs );
	assert.equal( menu.state().table.tab, 1 );
	assert.deepEqual( classicMenuRequest( 2, 40, 3 ).payload, Uint8Array.of( 2, 40, 0, 3 ) );
	for ( const [operation, entry, view] of [ [ 2, 0, 1 ], [ 2, 40, 256 ], [ 2, 40, -1 ], [ 2, 40, 1.5 ] ] ) {
		assert.throws( () => classicMenuRequest( operation, entry, view ) );
	}
	// Two different tabs in a row both go out; the same tab twice in a second does not.
	assert.ok( menu.request( 2, 40, 5000, 1 ) );
	assert.ok( menu.request( 2, 40, 5001, 2 ) );
	assert.equal( menu.request( 2, 40, 5002, 2 ), null );
	for (
		const bad of [ { tabs: "x", tab: 0 }, { tabs: [ { id: 300, title: "x" } ], tab: 0 }, { tabs: [], tab: -1 }, {
			tab: 0
		} ]
	) {
		assert.throws( () =>
			createClassicMenu().receive( {
				opcode: OP_CLASSIC_MENU_TABLE,
				payload: json( { version: 1, entry: 40, title: "Ranking", columns: [], rows: [], note: "", ...bad } )
			} )
		);
	}
});

test("a lobby answer keeps its tabs and cards, and a card that does not add up is a protocol error", () => {
	const battleground = { id: 60, title: "Battleground", icon: "icon/srclassicmenu/battleground.ddj", kind: "lobby" };
	const card = {
		id: 10,
		title: "Capture the Flag",
		icon: "icon/srclassicmenu/ctf.ddj",
		subtitle: "4 to 16 players, level 20+",
		status: "REGISTER",
		tone: "warn",
		have: 3,
		need: 4,
		max: 16,
		line: "7 min left to sign up",
		action: "",
		enabled: false
	};
	const lobby = cards => ({
		opcode: OP_CLASSIC_MENU_LOBBY,
		payload: json( {
			version: 1,
			entry: 60,
			title: "Battleground",
			tabs: [ { id: 1, title: "Solo PvE" } ],
			tab: 1,
			cards,
			note: "n"
		} )
	});
	const menu = createClassicMenu();
	menu.receive( list( [ battleground ] ) );
	assert.deepEqual( menu.state().entries, [ battleground ] );
	assert.equal( menu.receive( lobby( [ card ] ) ), true );
	assert.deepEqual( menu.state().lobby, {
		entry: 60,
		title: "Battleground",
		tabs: [ { id: 1, title: "Solo PvE" } ],
		tab: 1,
		cards: [ card ],
		note: "n",
		sequence: 1
	} );
	for (
		const bad of [
			{ ...card, icon: "https://example.com/x.png" },
			{ ...card, have: -1 },
			{ ...card, need: 1.5 },
			{ ...card, tone: "pink" },
			{ ...card, enabled: "yes" },
			{ ...card, id: 0 },
			{ ...card, title: 7 }
		]
	) {
		assert.throws( () => {
			const fresh = createClassicMenu();
			fresh.receive( list( [ battleground ] ) );
			fresh.receive( lobby( [ bad ] ) );
		} );
	}
	menu.receive( list( [ rules ] ) );
	assert.equal( menu.state().lobby, null );
});

test("the button of a lobby card names its mode in two more bytes", () => {
	assert.deepEqual( classicMenuRequest( 3, 60, 0, 300 ).payload, Uint8Array.of( 3, 60, 0, 0x2c, 0x01 ) );
	for ( const [entry, mode] of [ [ 0, 11 ], [ 60, 0 ], [ 60, 10000 ], [ 60, 1.5 ] ] ) {
		assert.throws( () => classicMenuRequest( 3, entry, 0, mode ) );
	}
	const menu = createClassicMenu();
	menu.receive( list( [ rules ] ) );
	assert.ok( menu.request( 3, 2, 7000, 0, 11 ) );
	assert.equal( menu.request( 3, 2, 7300, 0, 11 ), null, "a hammered button asks once" );
	assert.ok( menu.request( 3, 2, 7300, 0, 12 ) );
});

test("a match board is kept with its clock on the worker's time, and a bad one is refused", () => {
	const row = {
		name: "Alpha",
		race: "CH",
		masteries: [ 257, 0 ],
		guild: "",
		team: 0,
		kills: 2,
		deaths: 1,
		assists: 0
	};
	const board = { version: 1, title: "Team Deathmatch", team: 1, score: [ 2, 1 ], remainingMs: 60000, rows: [ row ] };
	const frame = body => ({ opcode: OP_CLASSIC_MENU_MATCH, payload: json( body ) });
	const menu = createClassicMenu();
	// Without a listed menu there is nothing to show a board in.
	assert.equal( menu.receive( frame( board ), 1000 ), true );
	assert.equal( menu.state(), null );
	menu.receive( list( [ rules ] ), 1000 );
	menu.receive( frame( board ), 5000 );
	assert.deepEqual( menu.state().match, {
		title: "Team Deathmatch",
		team: 1,
		score: [ 2, 1 ],
		result: "",
		rows: [ { ...row, captures: 0, left: false } ],
		goal: 0,
		points: [],
		carrier: null,
		round: 0,
		rounds: 0,
		down: false,
		notice: "",
		pauseEndsAt: 0,
		endsAt: 65000,
		expiresAt: 95000,
		respawnAt: 0,
		sequence: 1
	} );
	// A new list keeps the board: the menu is listed again while a match runs.
	menu.receive( list( [ rules ] ), 6000 );
	assert.equal( menu.state().match.sequence, 1 );
	menu.receive( frame( { ...board, remainingMs: 0, result: "WIN", rows: [ { ...row, left: true } ] } ), 70000 );
	const done = menu.state().match;
	assert.deepEqual( [ done.result, done.endsAt, done.expiresAt, done.rows[0].left ], [ "WIN", 70000, 85000, true ] );
	// A Conquest's board carries its goal and its capture points; a count that runs is stamped
	// with the worker's clock, one that waits (contested, nobody taking) is not.
	const point = {
		name: "Mid",
		region: 31447,
		x: 1845,
		y: 1199,
		z: 65,
		radius: 150,
		owner: -1,
		taker: 0,
		progressMs: 4000,
		needMs: 10000
	};
	const conquest = { ...board, title: "Conquest", goal: 500 };
	menu.receive(
		frame( {
			...conquest,
			points: [ point, { ...point, name: "Red", owner: 0, taker: 1, contested: true, inside: true } ]
		} ),
		72000
	);
	const held = menu.state().match;
	assert.equal( held.goal, 500 );
	assert.deepEqual( held.points[0], {
		name: "Mid",
		regionId: 31447,
		x: 1845,
		y: 1199,
		z: 65,
		radius: 150,
		owner: -1,
		taker: 0,
		progressMs: 4000,
		needMs: 10000,
		contested: false,
		inside: false,
		verb: "",
		idle: "",
		flag: false,
		runningSince: 72000
	} );
	assert.deepEqual(
		[ held.points[1].contested, held.points[1].inside, held.points[1].runningSince ],
		[ true, true, 0 ]
	);
	for (
		const bad of [
			{ ...point, owner: 2 },
			{ ...point, taker: "0" },
			{ ...point, x: 2000 },
			{ ...point, radius: 1.5 },
			{ ...point, contested: 1 },
			{ ...point, name: "A name that is far too long" }
		]
	) {
		assert.throws( () => menu.receive( frame( { ...conquest, points: [ bad ] } ), 73000 ), /match/ );
	}
	assert.throws(
		() => menu.receive( frame( { ...conquest, points: Array.from( { length: 17 }, () => point ) } ), 73000 ),
		/match/
	);
	// A Capture the Flag: the lying flag's circle is marked, a base names its own count, and the carrier is named.
	menu.receive(
		frame( {
			...conquest,
			goal: 3,
			points: [ { ...point, name: "Flag", flag: true, verb: "Taking the" }, {
				...point,
				name: "Red Base",
				idle: "Bring the flag here."
			} ],
			carrier: { name: "Alpha", gid: 4711, team: 1, self: true }
		} ),
		73500
	);
	const flagMatch = menu.state().match;
	assert.deepEqual( [ flagMatch.points[0].flag, flagMatch.points[0].verb, flagMatch.points[1].idle ], [
		true,
		"Taking the",
		"Bring the flag here."
	] );
	assert.deepEqual( flagMatch.carrier, { name: "Alpha", gid: 4711, team: 1, self: true } );
	assert.throws(
		() => menu.receive( frame( { ...conquest, carrier: { name: "Alpha", gid: -1, team: 0 } } ), 73600 ),
		/match/
	);
	assert.throws( () => menu.receive( frame( { ...conquest, carrier: "Alpha" } ), 73600 ), /match/ );
	// A match of rounds: the pause before a round is a moment on the worker's clock.
	menu.receive( frame( { ...board, title: "Tag Team", round: 2, rounds: 3, pauseMs: 8000, down: true } ), 74000 );
	const rounds = menu.state().match;
	assert.deepEqual( [ rounds.round, rounds.rounds, rounds.pauseEndsAt, rounds.down ], [ 2, 3, 82000, true ] );
	assert.throws( () => menu.receive( frame( { ...board, round: 1.5 } ), 75000 ), /match/ );
	assert.throws( () => menu.receive( frame( { ...board, down: "yes" } ), 75000 ), /match/ );
	menu.receive( frame( { ...board, round: 1, rounds: 3, notice: "Team Red won this round" } ), 76000 );
	assert.equal( menu.state().match.notice, "Team Red won this round" );
	// A dead player's board names the moment of his revive.
	menu.receive( frame( { ...board, respawnMs: 15000 } ), 80000 );
	assert.equal( menu.state().match.respawnAt, 95000 );
	for (
		const bad of [
			{ ...board, team: 2 },
			{ ...board, score: [ 1 ] },
			{ ...board, result: "MAYBE" },
			{ ...board, remainingMs: -1 },
			{ ...board, rows: [ { ...row, race: "XX" } ] },
			{ ...board, rows: [ { ...row, masteries: [ 1 ] } ] },
			{ ...board, rows: [ { ...row, kills: 1.5 } ] },
			{ ...board, rows: Array.from( { length: 65 }, () => row ) }
		]
	) {
		const fresh = createClassicMenu();
		fresh.receive( list( [ rules ] ), 0 );
		assert.throws( () => fresh.receive( frame( bad ), 0 ), Error, JSON.stringify( bad ).slice( 0, 80 ) );
	}
});

test("the menu survives a teleport: the world is entered again, the server lists the menu only at login", async () => {
	const { createGameplay } = await import(
		"../../src/engine/runtime/simulation/worker/session/world/gameplay/gameplay.ts"
	);
	const game = createGameplay( () => {} );
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 1, x: 0, y: 0, z: 0, heading: 0 }) );
	game.receive( list( [ winter, rules ] ), 0 );
	assert.deepEqual( defined( defined( game.take(), "the view" ).classicMenu, "the menu" ).entries, [
		winter,
		rules
	] );
	// A return scroll, a teleporter, an arena: each one bootstraps the world again.
	game.bootstrap( { academyMember: false } );
	game.seed( /** @type {any} */ ({ gid: 1, regionId: 2, x: 0, y: 0, z: 0, heading: 0 }) );
	const after = defined( game.take(), "the view" );
	assert.ok( after.classicMenu, "the menu is still there after the second world entry" );
	assert.deepEqual( after.classicMenu.entries, [ winter, rules ] );
});
