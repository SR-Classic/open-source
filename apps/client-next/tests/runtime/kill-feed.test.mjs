/*
===========================================================================

kill-feed.test.mjs - the Battleground match's feed: the frame the worker
reads, what a line says, how it fades, and which lines the announcer calls

===========================================================================
*/
import assert from "node:assert/strict";
import { test } from "node:test";
import "../helpers/native-source-loader.mjs";

const { createClassicMenu, decodeClassicMenuFeed, OP_CLASSIC_MENU, OP_CLASSIC_MENU_FEED } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/classic-menu/classic-menu.ts"
);
const {
	KILL_FEED_IN_MS,
	KILL_FEED_OUT_MS,
	KILL_FEED_SHOW_MS,
	killFeedAlpha,
	killFeedAnnouncement,
	killFeedParts
} = await import( "../../src/engine/foundation/ui/kill-feed.ts" );
const { createKillFeedHud } = await import( "../../src/engine/runtime/ui/hud/kill-feed-hud.ts" );

const encode = value => new TextEncoder().encode( JSON.stringify( value ) );
const feedFrame = events => ({ opcode: OP_CLASSIC_MENU_FEED, payload: encode( { version: 1, events } ) });

/**
 * A feed line with every field, so the pure functions can be asked directly.
 * @param {Partial<import("../../src/engine/contracts/classic-menu.ts").ClassicMenuFeedLine>} more
 * @returns {import("../../src/engine/contracts/classic-menu.ts").ClassicMenuFeedLine}
 */
function line( more ) {
	return {
		sequence: 1,
		at: 0,
		kind: "kill",
		actor: "Ara",
		actorTeam: 0,
		target: "Bor",
		targetTeam: 1,
		place: "",
		step: 0,
		streak: 0,
		first: false,
		...more
	};
}

test("the worker reads a feed frame, stamps its lines and keeps the newest eight", () => {
	const menu = createClassicMenu();
	// Without a menu there is nothing to show a feed in.
	assert.equal(
		menu.receive( feedFrame( [ { kind: "kill", actor: "Ara", actorTeam: 0, target: "Bor", targetTeam: 1 } ] ), 50 ),
		true
	);
	assert.equal( menu.state(), null );
	menu.receive( { opcode: OP_CLASSIC_MENU, payload: encode( { version: 1, entries: [] } ) }, 60 );
	menu.receive(
		feedFrame( [
			{ kind: "kill", actor: "Ara", actorTeam: 0, target: "Bor", targetTeam: 1, first: true },
			{ kind: "point", actor: "Bor", actorTeam: 1, place: "Gate" }
		] ),
		100
	);
	const feed = menu.state()?.feed ?? [];
	assert.deepEqual( feed.map( row => [ row.sequence, row.at, row.kind, row.actor, row.first, row.place ] ), [
		[ 2, 100, "kill", "Ara", true, "" ],
		[ 3, 100, "point", "Bor", false, "Gate" ]
	] );
	for ( let n = 0; n < 9; n++ ) {
		menu.receive( feedFrame( [ { kind: "flagPickup", actor: "P" + n, actorTeam: 0 } ] ), 200 + n );
	}
	const kept = menu.state()?.feed ?? [];
	assert.equal( kept.length, 8 );
	assert.equal( kept[kept.length - 1].actor, "P8" );
	assert.equal( kept[0].actor, "P1" );
});

test("a feed frame of the wrong shape is refused whole", () => {
	assert.throws( () =>
		decodeClassicMenuFeed( encode( { version: 1, events: [ { kind: "dance", actor: "A", actorTeam: 0 } ] } ) )
	);
	assert.throws( () =>
		decodeClassicMenuFeed( encode( { version: 1, events: [ { kind: "kill", actor: "A", actorTeam: 2 } ] } ) )
	);
	assert.throws( () => decodeClassicMenuFeed( encode( { version: 2, events: [] } ) ) );
	assert.throws( () =>
		decodeClassicMenuFeed(
			encode( {
				version: 1,
				events: Array.from( { length: 17 }, () => ({ kind: "flagDrop", actor: "A", actorTeam: 0 }) )
			} )
		)
	);
});

test("a line names its players in their team's colour, the reader in his own, and its multi-kill", () => {
	assert.deepEqual( killFeedParts( line( { step: 2 } ), "Nobody" ), [
		{ text: "Ara", look: "red" },
		{ text: " killed ", look: "plain" },
		{ text: "Bor", look: "blue" },
		{ text: " (double kill)", look: "plain" }
	] );
	assert.deepEqual( killFeedParts( line( { first: true } ), "Bor" ).map( part => part.look ), [
		"red",
		"plain",
		"own",
		"plain"
	] );
	assert.equal( killFeedParts( line( { first: true } ), "" ).at( -1 )?.text, " (first blood)" );
	const words = more => killFeedParts( line( more ), "" ).map( part => part.text ).join( "" );
	assert.equal( words( { step: 3 } ), "Ara killed Bor (triple kill)" );
	assert.equal( words( { step: 4 } ), "Ara killed Bor (multi kill)" );
	assert.equal( words( { step: 5 } ), "Ara killed Bor (ultra kill)" );
	assert.equal( words( { step: 9 } ), "Ara killed Bor (godlike)" );
	assert.equal( words( {} ), "Ara killed Bor" );
	assert.equal( words( { kind: "streak", streak: 10 } ), "Ara is on a 10 kill streak" );
	assert.equal( words( { kind: "flagPickup" } ), "Ara picked up the flag" );
	assert.equal( words( { kind: "flagDrop" } ), "Ara dropped the flag" );
	assert.equal( words( { kind: "flagCapture" } ), "Ara captured the flag" );
	assert.equal( words( { kind: "point", place: "Gate" } ), "Ara conquered Gate" );
});

test("a line fades in, stays five seconds and fades out", () => {
	assert.equal( killFeedAlpha( -1 ), 0 );
	assert.equal( killFeedAlpha( KILL_FEED_IN_MS / 2 ), 0.5 );
	assert.equal( killFeedAlpha( KILL_FEED_IN_MS ), 1 );
	assert.equal( killFeedAlpha( KILL_FEED_IN_MS + KILL_FEED_SHOW_MS - 1 ), 1 );
	assert.equal( killFeedAlpha( KILL_FEED_IN_MS + KILL_FEED_SHOW_MS + KILL_FEED_OUT_MS / 2 ), 0.5 );
	assert.equal( killFeedAlpha( KILL_FEED_IN_MS + KILL_FEED_SHOW_MS + KILL_FEED_OUT_MS ), 0 );
	assert.equal( KILL_FEED_SHOW_MS, 5000 );
});

test("the announcer calls first blood and each multi-kill step, once, and only fresh lines", () => {
	assert.equal( killFeedAnnouncement( line( {} ) ), null );
	assert.equal( killFeedAnnouncement( line( { first: true } ) ), "firstblood" );
	assert.equal( killFeedAnnouncement( line( { step: 2 } ) ), "doublekill" );
	assert.equal( killFeedAnnouncement( line( { step: 3 } ) ), "triplekill" );
	assert.equal( killFeedAnnouncement( line( { step: 4 } ) ), "multikill" );
	assert.equal( killFeedAnnouncement( line( { step: 5 } ) ), "ultrakill" );
	assert.equal( killFeedAnnouncement( line( { step: 6 } ) ), "godlike" );
	assert.equal( killFeedAnnouncement( line( { step: 11 } ) ), "godlike" );
	assert.equal( killFeedAnnouncement( line( { kind: "streak", streak: 5 } ) ), null );

	const hud = createKillFeedHud();
	const feed = [ line( { sequence: 1, at: 1000, first: true } ), line( { sequence: 2, at: 1000, step: 2 } ) ];
	assert.deepEqual( hud.calls( feed, 1100, true ), [ "firstblood", "doublekill" ] );
	assert.deepEqual( hud.calls( feed, 1200, true ), [], "a line is called once" );
	// A line found old (a world entered into a running match) is passed over.
	assert.deepEqual( hud.calls( [ ...feed, line( { sequence: 3, at: 1000, step: 3 } ) ], 9000, true ), [] );
	// With the announcer off a line is passed over for good.
	const later = [ line( { sequence: 4, at: 9000, step: 2 } ) ];
	assert.deepEqual( hud.calls( later, 9100, false ), [] );
	assert.deepEqual( hud.calls( later, 9200, true ), [] );
	assert.equal( hud.alive( later, 9100 ), true );
	assert.equal( hud.alive( later, 9000 + KILL_FEED_IN_MS + KILL_FEED_SHOW_MS + KILL_FEED_OUT_MS ), false );
	assert.equal( hud.alive( undefined, 0 ), false );
});
