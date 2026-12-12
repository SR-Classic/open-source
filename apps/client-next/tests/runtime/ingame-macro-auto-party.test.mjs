/*
===========================================================================

ingame-macro-auto-party.test.mjs - Auto Party: its settings, its looks and its tab

What the settings check lets through, which party command a look gives in
which situation (and that it gives none it should not), the wait between
two invitations of the same player, and what the tab of the window keeps,
hands to the worker and draws.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const {
	defaultIngameMacroAutoParty,
	ingameMacroAutoParty,
	ingameMacroAutoPartyOptions,
	ingameMacroAutoPartyWaitText,
	INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MS,
	INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MAX_MS,
	INGAME_MACRO_AUTO_PARTY_LISTING_WAIT_MS,
	INGAME_MACRO_AUTO_PARTY_LOOK_MS,
	INGAME_MACRO_AUTO_PARTY_NAMES
} = await import( "../../src/engine/foundation/gameplay/ingame-macro-auto-party.ts" );
const { createIngameMacroAutoParty } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/auto-party.ts"
);
const { createIngameMacroHud } = await import( "../../src/engine/runtime/ui/hud/ingame-macro-hud.ts" );

const NO_JOB = 4;

/**
 * The entry a look puts up.
 * @param {any} order
 */
function entry( order ) {
	return order.registration;
}

/**
 * The settings a word to the worker hands over.
 * @param {any} command
 */
function handed( command ) {
	return command.autoParty;
}

/**
 * The settings, on, with what a test changes.
 * @param {Record<string, unknown>} [changes]
 */
function settings( changes = {} ) {
	return ingameMacroAutoParty( { ...defaultIngameMacroAutoParty(), on: true, ...changes } );
}

/**
 * What a look sees: a player without a party, alone, with what a test changes.
 * @param {Record<string, unknown>} [changes]
 * @returns {any}
 */
function view( changes = {} ) {
	return {
		now: 0,
		name: "Me",
		level: 60,
		job: NO_JOB,
		inParty: false,
		leading: false,
		leaderName: "",
		members: [],
		options: 0,
		full: false,
		near: [],
		inviter: null,
		request: null,
		listed: false,
		listingBusy: false,
		levelCap: 60,
		...changes
	};
}

/**
 * Auto Party with these settings.
 * @param {Record<string, unknown>} [changes]
 */
function running( changes = {} ) {
	const auto = createIngameMacroAutoParty();
	auto.set( settings( changes ) );
	return auto;
}

test("the settings check keeps seven different names and the game's own limits of an entry", () => {
	const checked = ingameMacroAutoParty( {
		on: true,
		names: [ " Anna ", "anna", "B o b", "", 7, "C", "D", "E", "F", "G", "H" ],
		title: "x".repeat( 80 ),
		purpose: 9,
		min: 70,
		max: 20,
		requests: "everyone",
		accept: "list",
		leader: "  Boss "
	} );
	assert.deepEqual( checked.names, [ "Anna", "Bob", "C", "D", "E", "F", "G" ] );
	assert.equal( checked.names.length, INGAME_MACRO_AUTO_PARTY_NAMES );
	assert.equal( checked.title.length, 50 );
	assert.equal( checked.purpose, 0 );
	assert.deepEqual( [ checked.min, checked.max ], [ 20, 70 ] );
	assert.equal( checked.requests, "none" );
	assert.equal( checked.accept, "list" );
	assert.equal( checked.leader, "Boss" );
	assert.deepEqual( ingameMacroAutoParty( null ), defaultIngameMacroAutoParty() );
	assert.equal( defaultIngameMacroAutoParty().on, false );
});

test("the party an invitation forms follows the three choices", () => {
	assert.equal( ingameMacroAutoPartyOptions( settings( { expShare: false, itemShare: false } ) ), 0 );
	assert.equal( ingameMacroAutoPartyOptions( settings( { expShare: true, itemShare: false } ) ), 1 );
	assert.equal(
		ingameMacroAutoPartyOptions( settings( { expShare: true, itemShare: true, memberInvite: true } ) ),
		7
	);
});

test("off, it never looks; on, it looks every five seconds", () => {
	const auto = createIngameMacroAutoParty();
	assert.equal( auto.due( 0 ), false );
	auto.set( settings() );
	assert.equal( auto.due( 0 ), true );
	assert.equal( auto.think( view() ), null );
	assert.equal( auto.due( INGAME_MACRO_AUTO_PARTY_LOOK_MS - 1 ), false );
	assert.equal( auto.due( INGAME_MACRO_AUTO_PARTY_LOOK_MS ), true );
	auto.clear();
	assert.equal( auto.on(), false );
});

test("as the leader or alone it invites a player of the list who stands near, never anyone else", () => {
	const auto = running( { names: [ "Anna", "Bob" ], invite: true, expShare: true, itemShare: false } );
	assert.deepEqual( auto.think( view( { near: [ "Stranger", "anna" ] } ) ), {
		kind: "party-invite-named",
		name: "anna",
		options: 1
	} );
	assert.equal( running( { names: [ "Anna" ], invite: true } ).think( view( { near: [ "Stranger" ] } ) ), null );
	assert.equal( running( { names: [ "Anna" ], invite: false } ).think( view( { near: [ "Anna" ] } ) ), null );
	// A member is not invited again, and a member of another one's party invites nobody.
	const leading = view( {
		inParty: true,
		leading: true,
		leaderName: "Me",
		members: [ "Anna" ],
		near: [ "Anna", "Bob" ]
	} );
	assert.deepEqual( running( { names: [ "Anna", "Bob" ], invite: true } ).think( leading ), {
		kind: "party-invite-named",
		name: "Bob",
		options: 3
	} );
	const following = view( { inParty: true, leaderName: "Other", members: [ "Other" ], near: [ "Anna" ] } );
	assert.equal( running( { names: [ "Anna" ], invite: true } ).think( following ), null );
	assert.equal(
		running( { names: [ "Anna" ], invite: true } ).think( { ...leading, full: true, members: [] } ),
		null
	);
});

test("the same player is invited again after fifteen seconds, then after longer waits, and afresh once he came", () => {
	const auto = running( { names: [ "Anna" ], invite: true } );
	const near = now => view( { now, near: [ "Anna" ] } );
	assert.equal( auto.think( near( 0 ) )?.kind, "party-invite-named" );
	auto.invitedNow( "Anna", 0 );
	assert.equal( auto.think( near( 5000 ) ), null );
	assert.equal( auto.think( near( 10000 ) ), null );
	// A hand's invitation inside the wait is held, with the seconds left.
	assert.equal( auto.inviteWait( "ANNA", 10000 ), 5 );
	assert.equal( auto.inviteWait( "Bob", 10000 ), 0 );
	assert.equal( auto.think( near( INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MS ) )?.kind, "party-invite-named" );
	auto.invitedNow( "Anna", 15000 );
	assert.equal( auto.inviteWait( "Anna", 15000 ), 30 );
	auto.invitedNow( "Anna", 45000 );
	auto.invitedNow( "Anna", 105000 );
	assert.equal( auto.inviteWait( "Anna", 105000 ), INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MAX_MS / 1000 );
	// He came: the next time he is gone the short wait counts again.
	auto.think( view( { now: 110000, inParty: true, leading: true, leaderName: "Me", members: [ "Anna" ] } ) );
	assert.equal( auto.inviteWait( "Anna", 110000 ), 0 );
	auto.invitedNow( "Anna", 120000 );
	assert.equal( auto.inviteWait( "Anna", 120000 ), 15 );
	assert.equal( ingameMacroAutoPartyWaitText( "Anna", 1 ), "You can invite Anna again in 1 second." );
	assert.equal( ingameMacroAutoPartyWaitText( "Anna", 12 ), "You can invite Anna again in 12 seconds." );
});

test("off, a hand's invitation never waits", () => {
	const auto = createIngameMacroAutoParty();
	auto.invitedNow( "Anna", 0 );
	assert.equal( auto.inviteWait( "Anna", 1000 ), 0 );
});

test("an invitation is accepted from nobody, from the list, or from everyone, and never refused", () => {
	const from = ( accept, inviter ) => running( { names: [ "Anna" ], accept } ).think( view( { inviter } ) );
	const yes = { kind: "social-consent", accept: true };
	assert.equal( from( "none", "Anna" ), null );
	assert.deepEqual( from( "list", "anna" ), yes );
	assert.equal( from( "list", "Stranger" ), null );
	// A sender the client does not see is on no list.
	assert.equal( from( "list", "" ), null );
	assert.deepEqual( from( "all", "Stranger" ), yes );
	assert.deepEqual( from( "all", "" ), yes );
	assert.equal( from( "all", null ), null );
});

test("with a leader named the player leaves every other party, and still accepts any accepted invitation", () => {
	const auto = running( { leader: "Boss", accept: "all", names: [ "Anna" ], invite: true, listing: true } );
	const other = view( { inParty: true, leaderName: "Anna", members: [ "Anna" ] } );
	assert.deepEqual( auto.think( other ), { kind: "party-leave" } );
	assert.equal( auto.think( view( { inParty: true, leaderName: "boss", members: [ "Boss" ] } ) ), null );
	// Without a party he takes the next invitation, whoever sends it.
	assert.deepEqual( auto.think( view( { inviter: "Anna" } ) ), { kind: "social-consent", accept: true } );
	// He leads a party himself (his invitation was accepted before the leader was named): he leaves it too.
	assert.deepEqual(
		auto.think( view( { inParty: true, leading: true, leaderName: "Me", members: [ "Anna" ] } ) ),
		{ kind: "party-leave" }
	);
	// A member with a leader named invites nobody and puts up no entry.
	assert.equal( auto.think( view( { near: [ "Anna" ] } ) ), null );
	// The leader himself names his own name and works as a leader.
	const boss = running( { leader: "Me", names: [ "Anna" ], invite: true } );
	assert.equal( boss.think( view( { near: [ "Anna" ] } ) )?.kind, "party-invite-named" );
});

test("a request to join through party matching is accepted by the same three rules", () => {
	const request = { name: "Anna", a: 11, b: 22 };
	const by = ( requests, name ) =>
		running( { names: [ "Anna" ], requests } ).think( view( { request: { ...request, name } } ) );
	assert.equal( by( "none", "Anna" ), null );
	assert.deepEqual( by( "list", "Anna" ), { kind: "party-match-answer", a: 11, b: 22, answer: 1 } );
	assert.equal( by( "list", "Stranger" ), null );
	assert.deepEqual( by( "all", "Stranger" ), { kind: "party-match-answer", a: 11, b: 22, answer: 1 } );
});

test("the entry in party matching is put up as the player set it, and again when it is gone", () => {
	const auto = running( {
		listing: true,
		title: "Cave",
		purpose: 1,
		min: 30,
		max: 90,
		expShare: true,
		itemShare: true
	} );
	const entry = auto.think( view() );
	assert.deepEqual( entry, {
		kind: "party-match-register",
		registration: { party: 0, type: 3, purpose: 1, min: 30, max: 60, title: "Cave" }
	} );
	// While it stands, or while a word about it is on its way, nothing more is asked.
	assert.equal( auto.think( view( { now: 60000, listed: true } ) ), null );
	assert.equal( auto.think( view( { now: 60000, listingBusy: true } ) ), null );
	// Gone again (the party was full and has room again): put up anew, but not at once.
	const fresh = running( { listing: true } );
	assert.equal( fresh.think( view( { now: 1000 } ) )?.kind, "party-match-register" );
	assert.equal( fresh.think( view( { now: 6000 } ) ), null );
	assert.equal(
		fresh.think( view( { now: 1000 + INGAME_MACRO_AUTO_PARTY_LISTING_WAIT_MS } ) )?.kind,
		"party-match-register"
	);
});

test("the entry follows the party and the job: a standing party's kind, a job's own purpose, no entry too early", () => {
	const led = view( { inParty: true, leading: true, leaderName: "Me", members: [ "Anna" ], options: 5 } );
	assert.equal( entry( running( { listing: true } ).think( led ) ).type, 5 );
	// A trader's suit allows the trade purpose only.
	assert.equal( entry( running( { listing: true, purpose: 0 } ).think( view( { job: 1 } ) ) ).purpose, 2 );
	assert.equal( running( { listing: true } ).think( view( { level: 4 } ) ), null );
	assert.equal( running( { listing: true, title: "" } ).think( view() ), null );
	assert.equal( running( { listing: true } ).think( { ...led, full: true } ), null );
	assert.equal( running( { listing: true } ).think( view( { inParty: true, leaderName: "Other" } ) ), null );
});

test("a member of another one's party takes down the entry he put up while he was alone", () => {
	const joined = view( { inParty: true, leaderName: "Other", members: [ "Other" ], listed: true } );
	assert.deepEqual( running( { listing: true } ).think( joined ), { kind: "party-match-delete" } );
	// Also an entry made by hand, and never while a word about it is on its way.
	assert.deepEqual( running().think( joined ), { kind: "party-match-delete" } );
	assert.equal( running( { listing: true } ).think( { ...joined, listingBusy: true } ), null );
	// The leader keeps his.
	const led = view( { inParty: true, leading: true, leaderName: "Me", members: [ "Anna" ], listed: true } );
	assert.equal( running( { listing: true } ).think( led ), null );
});

/** A browser storage that remembers. */
function memory() {
	const kept = new Map();
	return { kept, getItem: key => kept.get( key ) ?? null, setItem: ( key, value ) => void kept.set( key, value ) };
}

/**
 * A kit that draws nothing and keeps the controls, as the platform receives them.
 * @returns {any}
 */
function kit() {
	const controls = [];
	return {
		w: 1280,
		h: 720,
		now: 0,
		masteryIcon: () => "",
		full: [ 0, 0, 1280, 720 ],
		white: [ 1, 1, 1, 1 ],
		lineHeight: 12,
		quads: [],
		controls,
		blocks: [],
		measure: value => value.length * 6,
		textQuads: () => [],
		rect: () => {},
		image: () => {},
		hasImage: () => true,
		windowOrigin: ( _name, initial ) => initial,
		beginWindow: () => [ 0, 0, 0, 0 ],
		endWindow: () => {},
		windowBox: () => {},
		closeButton: ( x, y, id ) => void controls.push( { id, rect: [ x, y, 16, 16 ] } ),
		button: ( id, _value, x, y, width ) => void controls.push( { id, rect: [ x, y, width, 25 ] } ),
		comboBox: ( rect, id ) => void controls.push( { id, rect } ),
		editBox: ( rect, id, _label, value ) => void controls.push( { id, rect, kind: "text", value } )
	};
}

test("the tab keeps the list per character in the browser and hands every change to the worker", () => {
	const storage = memory(), hud = createIngameMacroHud( storage ), auto = hud.autoParty;
	hud.sync( "server|Me" );
	assert.deepEqual( auto.settings(), defaultIngameMacroAutoParty() );
	// A name is typed and added; the box is empty again.
	assert.deepEqual( auto.type( "ingame-macro:auto-name", " An na ", 0 ), { handled: true, command: null } );
	assert.equal( auto.shown().name, "Anna" );
	const added = hud.activate( "ingame-macro:auto-add", false );
	assert.equal( added.handled, true );
	assert.deepEqual( handed( added.command ).names, [ "Anna" ] );
	assert.equal( added.command?.operation, "auto-party" );
	assert.equal( auto.shown().name, "" );
	// The same name again adds nothing; another one is added and the first removed with its button.
	auto.type( "ingame-macro:auto-name", "ANNA", 0 );
	assert.equal( hud.activate( "ingame-macro:auto-add", false ).command, null );
	auto.type( "ingame-macro:auto-name", "Bob", 0 );
	hud.activate( "ingame-macro:auto-add", false );
	assert.deepEqual( handed( hud.activate( "ingame-macro:auto-remove:0", false ).command ).names, [ "Bob" ] );
	assert.equal( handed( hud.activate( "ingame-macro:auto-on", false ).command ).on, true );
	// Another character has its own list; coming back reads the first one's again.
	hud.sync( "server|Other" );
	assert.deepEqual( auto.settings(), defaultIngameMacroAutoParty() );
	hud.sync( "server|Me" );
	assert.deepEqual( auto.settings().names, [ "Bob" ] );
	assert.equal( auto.settings().on, true );
	// A new window (a new login) reads the same.
	const again = createIngameMacroHud( storage );
	again.sync( "server|Me" );
	assert.deepEqual( again.autoParty.settings(), auto.settings() );
});

test("a worker that does not hold the settings is handed them, once a second at most", () => {
	const storage = memory(), hud = createIngameMacroHud( storage ), auto = hud.autoParty;
	hud.sync( "server|Me" );
	// Off in both: nothing to say.
	assert.equal( auto.pending( false, 0 ), null );
	hud.activate( "ingame-macro:auto-on", false, null, 1000 );
	// Just sent with the click; the worker has not published it yet.
	assert.equal( auto.pending( false, 1500 ), null );
	assert.equal( handed( auto.pending( false, 2000 ) ).on, true );
	assert.equal( auto.pending( false, 2500 ), null );
	assert.equal( auto.pending( true, 9000 ), null );
	// A new login: the worker knows nothing, the window tells it at once.
	const again = createIngameMacroHud( storage );
	again.sync( "server|Me" );
	assert.equal( handed( again.autoParty.pending( false, 0 ) ).on, true );
	// Outside a world nothing is sent.
	again.sync( "" );
	assert.equal( again.autoParty.pending( false, 5000 ), null );
});

test("the choices and the boxes of the leader and the member change the settings", () => {
	const hud = createIngameMacroHud( null ), auto = hud.autoParty;
	hud.sync( "server|Me" );
	hud.activate( "ingame-macro:auto-invite:on", false );
	hud.activate( "ingame-macro:auto-exp:off", false );
	hud.activate( "ingame-macro:auto-items:off", false );
	hud.activate( "ingame-macro:auto-member-invite:on", false );
	hud.activate( "ingame-macro:auto-listing:on", false );
	hud.activate( "ingame-macro:auto-requests:all", false );
	hud.activate( "ingame-macro:auto-purpose:1", false );
	hud.activate( "ingame-macro:auto-accept:list", false );
	auto.type( "ingame-macro:auto-title", "Come along", 0 );
	auto.type( "ingame-macro:auto-leader", "Boss", 0 );
	const now = auto.settings();
	assert.deepEqual(
		[
			now.invite,
			now.expShare,
			now.itemShare,
			now.memberInvite,
			now.listing,
			now.requests,
			now.purpose,
			now.accept
		],
		[ true, false, false, true, true, "all", 1, "list" ]
	);
	assert.equal( now.title, "Come along" );
	assert.equal( now.leader, "Boss" );
	// The two levels become settings only once both are levels in order.
	auto.type( "ingame-macro:auto-max", "", 0 );
	assert.equal( auto.settings().max, defaultIngameMacroAutoParty().max );
	auto.type( "ingame-macro:auto-max", "4x0", 0 );
	auto.type( "ingame-macro:auto-min", "20", 0 );
	assert.deepEqual( [ auto.settings().min, auto.settings().max ], [ 20, 40 ] );
	auto.type( "ingame-macro:auto-min", "50", 0 );
	assert.deepEqual( [ auto.settings().min, auto.settings().max, auto.shown().min ], [ 20, 40, "50" ] );
	// A box of another window is not this owner's.
	assert.deepEqual( auto.type( "chat-text", "hello", 0 ), { handled: false, command: null } );
});

test("every part of the tab draws controls with ids of their own", () => {
	const hud = createIngameMacroHud( null );
	/** @type {any} */
	const offers = { attack: [], upkeep: [], friend: [], revive: [], members: [] };
	hud.sync( "server|Me" );
	hud.key();
	hud.activate( "ingame-macro:tab-auto", false );
	hud.autoParty.type( "ingame-macro:auto-name", "Anna", 0 );
	hud.activate( "ingame-macro:auto-add", false );
	for ( const section of [ "list", "leader", "member" ] ) {
		hud.activate( "ingame-macro:auto-section:" + section, false );
		assert.equal( hud.autoParty.shown().section, section );
		for ( const dropped of [ "", "auto-invite", "auto-purpose", "auto-requests", "auto-accept" ] ) {
			if ( dropped ) hud.activate( "ingame-macro:drop:" + dropped, false );
			const drawn = kit();
			hud.paint( drawn, false, offers, null );
			const ids = drawn.controls.map( control => control.id );
			assert.equal( new Set( ids ).size, ids.length, section + " " + dropped + ": " + ids.join( " " ) );
			assert.ok( ids.includes( "ingame-macro:auto-on" ) );
			if ( dropped ) hud.activate( "ingame-macro:drop:" + dropped, false );
		}
	}
	hud.activate( "ingame-macro:auto-section:list", false );
	const drawn = kit();
	hud.paint( drawn, false, offers, null );
	const ids = drawn.controls.map( control => control.id );
	assert.ok( ids.includes( "ingame-macro:auto-remove:0" ) );
	assert.ok( !ids.includes( "ingame-macro:auto-remove:1" ) );
	assert.ok( ids.includes( "ingame-macro:auto-name" ) );
});
