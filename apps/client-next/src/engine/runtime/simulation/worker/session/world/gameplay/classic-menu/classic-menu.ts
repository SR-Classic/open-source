/*
===========================================================================

classic-menu.ts - the shard's own in-game menu (port-only 0x3FE0/0x3FE1/0x7FE0, not native)

Under SRO_SR_CLASSIC_MENU the server lists the entries of its menu the
player may see (0x3FE0, at world entry and on request) and answers an
opened entry with its text page (0x3FE1). Nothing arrives with the flag
off, so the client then has no menu. The server alone checks who sees
what; this module only keeps the last answers.

Bodies are JSON (server game/classicmenu/wire.go):

	0x3FE0  { version: 1, entries: [ { id, title, icon, kind, url } ] }
	        (url only on a "link" entry)
	0x3FE1  { version: 1, entry, title, lines: [ { style, text } ] }
	0x3FE2  { version: 1, entry, title, tabs: [ { id, title } ], tab,
	          columns: [ { title, width, align } ],
	          rows: [ [ { text, tone } ] ], note }
	0x3FE3  { version: 1, entry, title, tabs: [ { id, title } ], tab,
	          cards: [ { id, title, icon, subtitle, status, tone, have, need,
	          max, line, action, enabled } ], note }
	0x7FE0  u8 operation (0 list, 1 open, 2 view), u16 entry (little-endian),
	        and for a view one more byte: which view (tab) of the entry;
	        operation 3 (the button of a lobby card) carries a u16 mode instead

A malformed body is a protocol error. An entry of a kind this client
does not know is left out instead: a newer shard may list kinds an older
tab cannot open, and the rest of its menu still works.

===========================================================================
*/
import type {
	ClassicMenuCard,
	ClassicMenuCell,
	ClassicMenuColumn,
	ClassicMenuEntry,
	ClassicMenuFeedLine,
	ClassicMenuLine,
	ClassicMenuLobby,
	ClassicMenuMatch,
	ClassicMenuMatchCarrier,
	ClassicMenuMatchPoint,
	ClassicMenuMatchRow,
	ClassicMenuPage,
	ClassicMenuState,
	ClassicMenuTable
} from "@/engine/contracts/classic-menu";
import type { WireFrame } from "@/engine/contracts/network";

export const OP_CLASSIC_MENU = 0x3fe0;
export const OP_CLASSIC_MENU_PAGE = 0x3fe1;
export const OP_CLASSIC_MENU_TABLE = 0x3fe2;
export const OP_CLASSIC_MENU_LOBBY = 0x3fe3;
export const OP_CLASSIC_MENU_MATCH = 0x3fe4;
// Port-only (server SRO_SR_CLASSIC_KILL_FEED): a match's feed events.
export const OP_CLASSIC_MENU_FEED = 0x3fea;
export const OP_CLASSIC_MENU_REQUEST = 0x7fe0;

export const CLASSIC_MENU_LIST = 0;
export const CLASSIC_MENU_OPEN = 1;
export const CLASSIC_MENU_VIEW = 2;
export const CLASSIC_MENU_ACT = 3;

// The server's own bounds (classicmenu.go), with room to spare: a body
// past them is not this menu's.
const PROJECTION_VERSION = 1;
const MAX_BODY_BYTES = 262144;
const MAX_ENTRIES = 64;
const MAX_ENTRY_ID = 9999;
const MAX_TITLE_CHARS = 80;
const MAX_ICON_CHARS = 128;
const MAX_LINK_CHARS = 400;
const MAX_COLUMNS = 8;
const MAX_COLUMN_WIDTH = 600;
const MAX_ROWS = 200;
const MAX_CELL_CHARS = 160;
const MAX_TABS = 12;
const MAX_CARDS = 24;
const MAX_PLAYERS = 10000;
const MAX_VIEW = 255;
const MAX_LINES = 120;
const MAX_LINE_CHARS = 600;
const MAX_MATCH_ROWS = 64;
// The events of one feed frame, and the lines the state keeps of a feed.
const MAX_FEED_EVENTS = 16;
const MAX_FEED_LINES = 8;
const MAX_FEED_COUNT = 9999;
const FEED_KINDS = [ "kill", "streak", "flagPickup", "flagDrop", "flagCapture", "point" ] as const;
const MAX_MATCH_COUNT = 100000;
const MAX_MATCH_MS = 24 * 60 * 60 * 1000;
// A board is shown this long past its clock without a fresh one, and a
// result this long: then the player is back in town or gone.
const MATCH_STALE_MS = 30000;
// The bounds of a board's capture points.
const MAX_MATCH_POINTS = 16;
// The bound of a match's rounds.
const MAX_MATCH_ROUNDS = 99;
const MAX_POINT_NAME_CHARS = 12;
const MAX_POINT_RADIUS = 1000;
const MAX_POINT_HEIGHT = 20000;
const REGION_SPAN = 1920;
const MATCH_RESULT_MS = 15000;
// The same request is not sent again within this time.
const REPEAT_MS = 1000;

// A picture path as the table writes it: lower-case names, forward
// slashes, one extension. Nothing else is ever turned into a URL.
const ICON_PATH = /^[a-z0-9_]+(\/[a-z0-9_]+)*\.[a-z0-9]+$/;

/*
================
parseBody

The JSON object of a menu frame, or a protocol error.
================
*/
function parseBody( payload: Uint8Array, what: string ): Record<string, unknown> {
	if ( payload.length > MAX_BODY_BYTES ) throw new Error( `Classic menu ${what} exceeds its limit` );
	const body: unknown = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) );
	if ( !body || typeof body !== "object" || (body as { version?: unknown; }).version !== PROJECTION_VERSION ) {
		throw new Error( `Invalid classic menu ${what}` );
	}
	return body as Record<string, unknown>;
}

/*
================
entryId
================
*/
function entryId( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 1 || value > MAX_ENTRY_ID ) {
		throw new Error( "Invalid classic menu entry" );
	}
	return value;
}

/*
================
boundedText
================
*/
function boundedText( value: unknown, limit: number, what: string ): string {
	if ( typeof value !== "string" || value.length > limit ) throw new Error( `Invalid classic menu ${what}` );
	return value;
}

/*
================
linkAddress

The address of a link entry: https, with a host, without credentials,
inside its length. The server accepts nothing else either; the check is
repeated here because this value ends in a browser tab.
================
*/
function linkAddress( value: unknown ): string {
	const text = boundedText( value, MAX_LINK_CHARS, "link" );
	let parsed: URL;
	try {
		parsed = new URL( text );
	} catch {
		throw new Error( "Invalid classic menu link" );
	}
	if ( parsed.protocol !== "https:" || !parsed.hostname || parsed.username || parsed.password ) {
		throw new Error( "Invalid classic menu link" );
	}
	return parsed.href;
}

/*
================
decodeClassicMenu

The entries of a 0x3FE0 body, in the server's order.
================
*/
export function decodeClassicMenu( payload: Uint8Array ): ClassicMenuEntry[] {
	const rows = parseBody( payload, "list" ).entries;
	if ( !Array.isArray( rows ) || rows.length > MAX_ENTRIES ) throw new Error( "Invalid classic menu list" );
	const entries: ClassicMenuEntry[] = [], seen = new Set<number>();
	for ( const row of rows as unknown[] ) {
		if ( !row || typeof row !== "object" ) throw new Error( "Invalid classic menu entry" );
		const cells = row as Record<string, unknown>;
		const id = entryId( cells.id );
		const title = boundedText( cells.title, MAX_TITLE_CHARS, "title" );
		const icon = boundedText( cells.icon, MAX_ICON_CHARS, "icon" );
		if ( !title || !ICON_PATH.test( icon ) || typeof cells.kind !== "string" || seen.has( id ) ) {
			throw new Error( "Invalid classic menu entry" );
		}
		seen.add( id );
		if ( cells.kind === "page" ) entries.push( { id, title, icon, kind: "page" } );
		else if ( cells.kind === "link" ) {
			entries.push( { id, title, icon, kind: "link", url: linkAddress( cells.url ) } );
		} else if ( cells.kind === "table" ) entries.push( { id, title, icon, kind: "table" } );
		else if ( cells.kind === "lobby" ) entries.push( { id, title, icon, kind: "lobby" } );
		else if ( cells.kind === "macro" ) entries.push( { id, title, icon, kind: "macro" } );
	}
	return entries;
}

/*
================
decodeClassicMenuPage

The page of a 0x3FE1 body, without its sequence.
================
*/
export function decodeClassicMenuPage( payload: Uint8Array ): Omit<ClassicMenuPage, "sequence"> {
	const body = parseBody( payload, "page" );
	if ( !Array.isArray( body.lines ) || body.lines.length > MAX_LINES ) throw new Error( "Invalid classic menu page" );
	const lines: ClassicMenuLine[] = [];
	for ( const row of body.lines as unknown[] ) {
		if ( !row || typeof row !== "object" ) throw new Error( "Invalid classic menu line" );
		const cells = row as Record<string, unknown>;
		if ( cells.style !== "head" && cells.style !== "text" ) throw new Error( "Invalid classic menu line" );
		lines.push( { style: cells.style, text: boundedText( cells.text, MAX_LINE_CHARS, "line" ) } );
	}
	return { entry: entryId( body.entry ), title: boundedText( body.title, MAX_TITLE_CHARS, "title" ), lines };
}

/*
================
decodeClassicMenuTable

The list of a 0x3FE2 body, without its sequence. Every row must hold one
cell per column: a list that does not line up is not drawn at all.
================
*/
export function decodeClassicMenuTable( payload: Uint8Array ): Omit<ClassicMenuTable, "sequence"> {
	const body = parseBody( payload, "table" );
	if (
		!Array.isArray( body.columns ) || body.columns.length > MAX_COLUMNS || !Array.isArray( body.rows ) ||
		body.rows.length > MAX_ROWS
	) throw new Error( "Invalid classic menu table" );
	const columns: ClassicMenuColumn[] = [];
	for ( const column of body.columns as unknown[] ) {
		if ( !column || typeof column !== "object" ) throw new Error( "Invalid classic menu column" );
		const cells = column as Record<string, unknown>;
		const width = cells.width, align = cells.align;
		if (
			typeof width !== "number" || !Number.isInteger( width ) || width < 10 || width > MAX_COLUMN_WIDTH ||
			align !== "left" && align !== "center" && align !== "right"
		) throw new Error( "Invalid classic menu column" );
		columns.push( { title: boundedText( cells.title, MAX_TITLE_CHARS, "column" ), width, align } );
	}
	const rows: ClassicMenuCell[][] = [];
	for ( const row of body.rows as unknown[] ) {
		if ( !Array.isArray( row ) || row.length !== columns.length ) throw new Error( "Invalid classic menu row" );
		const line: ClassicMenuCell[] = [];
		for ( const cell of row as unknown[] ) {
			if ( !cell || typeof cell !== "object" ) throw new Error( "Invalid classic menu cell" );
			const cells = cell as Record<string, unknown>, tone = cells.tone;
			if ( tone !== undefined && tone !== "good" && tone !== "bad" && tone !== "warn" && tone !== "self" ) {
				throw new Error( "Invalid classic menu cell" );
			}
			const text = boundedText( cells.text, MAX_CELL_CHARS, "cell" );
			line.push( tone === undefined ? { text } : { text, tone } );
		}
		rows.push( line );
	}
	return {
		entry: entryId( body.entry ),
		title: boundedText( body.title, MAX_TITLE_CHARS, "title" ),
		tabs: decodeTabs( body.tabs ),
		tab: viewNumber( body.tab ),
		columns,
		rows,
		note: boundedText( body.note, MAX_LINE_CHARS, "note" )
	};
}

/*
================
decodeTabs

The tabs of a list or of the lobby.
================
*/
function decodeTabs( value: unknown ): { id: number; title: string; }[] {
	if ( !Array.isArray( value ) || value.length > MAX_TABS ) throw new Error( "Invalid classic menu tabs" );
	const tabs: { id: number; title: string; }[] = [];
	for ( const tab of value as unknown[] ) {
		if ( !tab || typeof tab !== "object" ) throw new Error( "Invalid classic menu tab" );
		const cells = tab as Record<string, unknown>;
		tabs.push( { id: viewNumber( cells.id ), title: boundedText( cells.title, MAX_TITLE_CHARS, "tab" ) } );
	}
	return tabs;
}

/*
================
playerCount
================
*/
function playerCount( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > MAX_PLAYERS ) {
		throw new Error( "Invalid classic menu card" );
	}
	return value;
}

/*
================
decodeClassicMenuLobby

The lobby of a 0x3FE3 body, without its sequence. A card's picture is
checked like an entry's: it becomes a URL.
================
*/
export function decodeClassicMenuLobby( payload: Uint8Array ): Omit<ClassicMenuLobby, "sequence"> {
	const body = parseBody( payload, "lobby" );
	if ( !Array.isArray( body.cards ) || body.cards.length > MAX_CARDS ) {
		throw new Error( "Invalid classic menu lobby" );
	}
	const cards: ClassicMenuCard[] = [];
	for ( const card of body.cards as unknown[] ) {
		if ( !card || typeof card !== "object" ) throw new Error( "Invalid classic menu card" );
		const cells = card as Record<string, unknown>, tone = cells.tone;
		const icon = boundedText( cells.icon, MAX_ICON_CHARS, "icon" );
		if (
			!ICON_PATH.test( icon ) || typeof cells.enabled !== "boolean" ||
			tone !== undefined && tone !== "good" && tone !== "bad" && tone !== "warn" && tone !== "self"
		) throw new Error( "Invalid classic menu card" );
		cards.push( {
			id: entryId( cells.id ),
			title: boundedText( cells.title, MAX_TITLE_CHARS, "card" ),
			icon,
			subtitle: boundedText( cells.subtitle, MAX_CELL_CHARS, "card" ),
			status: boundedText( cells.status, MAX_TITLE_CHARS, "card" ),
			...(tone === undefined ? {} : { tone }),
			have: playerCount( cells.have ),
			need: playerCount( cells.need ),
			max: playerCount( cells.max ),
			line: boundedText( cells.line, MAX_CELL_CHARS, "card" ),
			action: boundedText( cells.action, MAX_TITLE_CHARS, "card" ),
			enabled: cells.enabled
		} );
	}
	return {
		entry: entryId( body.entry ),
		title: boundedText( body.title, MAX_TITLE_CHARS, "title" ),
		tabs: decodeTabs( body.tabs ),
		tab: viewNumber( body.tab ),
		cards,
		note: boundedText( body.note, MAX_LINE_CHARS, "note" )
	};
}

/*
================
matchCount

A whole number of a board: a score, a kill count, a mastery id.
================
*/
function matchCount( value: unknown, limit = MAX_MATCH_COUNT ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > limit ) {
		throw new Error( "Invalid classic menu match" );
	}
	return value;
}

/*
================
matchTeam
================
*/
function matchTeam( value: unknown ): 0 | 1 {
	if ( value !== 0 && value !== 1 ) throw new Error( "Invalid classic menu match" );
	return value;
}

/*
================
matchFlag

An optional yes or no of a board; left out is no.
================
*/
function matchFlag( value: unknown ): boolean {
	if ( value === undefined ) return false;
	if ( typeof value !== "boolean" ) throw new Error( "Invalid classic menu match" );
	return value;
}

/*
================
matchOwner

A capture point's owner or taker: a team, or -1 for nobody.
================
*/
function matchOwner( value: unknown ): -1 | 0 | 1 {
	if ( value !== -1 && value !== 0 && value !== 1 ) throw new Error( "Invalid classic menu match" );
	return value;
}

/*
================
matchNumber

One finite number of a capture point inside its bounds.
================
*/
function matchNumber( value: unknown, low: number, high: number ): number {
	if ( typeof value !== "number" || !Number.isFinite( value ) || value < low || value > high ) {
		throw new Error( "Invalid classic menu match" );
	}
	return value;
}

/*
================
decodeMatchPoints

The capture points of a board; a board without any is a deathmatch's.
runningSince is the caller's to set: it knows the clock.
================
*/
function decodeMatchPoints( value: unknown ): Omit<ClassicMenuMatchPoint, "runningSince">[] {
	if ( value === undefined ) return [];
	if ( !Array.isArray( value ) || value.length > MAX_MATCH_POINTS ) throw new Error( "Invalid classic menu match" );
	return value.map( ( point: unknown ) => {
		if ( !point || typeof point !== "object" ) throw new Error( "Invalid classic menu match" );
		const cells = point as Record<string, unknown>,
			contested = cells.contested ?? false,
			inside = cells.inside ?? false;
		if ( typeof contested !== "boolean" || typeof inside !== "boolean" ) {
			throw new Error( "Invalid classic menu match" );
		}
		const needMs = matchCount( cells.needMs, MAX_MATCH_MS );
		return {
			name: boundedText( cells.name, MAX_POINT_NAME_CHARS, "match" ),
			regionId: matchCount( cells.region, 0xFFFF ),
			x: matchNumber( cells.x, 0, REGION_SPAN ),
			y: matchNumber( cells.y, -MAX_POINT_HEIGHT, MAX_POINT_HEIGHT ),
			z: matchNumber( cells.z, 0, REGION_SPAN ),
			radius: matchCount( cells.radius, MAX_POINT_RADIUS ),
			owner: matchOwner( cells.owner ),
			taker: matchOwner( cells.taker ),
			progressMs: Math.min( needMs, matchCount( cells.progressMs, MAX_MATCH_MS ) ),
			needMs,
			contested,
			inside,
			verb: cells.verb === undefined ? "" : boundedText( cells.verb, MAX_TITLE_CHARS, "match" ),
			idle: cells.idle === undefined ? "" : boundedText( cells.idle, MAX_TITLE_CHARS, "match" ),
			flag: matchFlag( cells.flag )
		};
	} );
}

/*
================
decodeMatchCarrier

The carrier of a board, null when it names none.
================
*/
function decodeMatchCarrier( value: unknown ): ClassicMenuMatchCarrier | null {
	if ( value === undefined || value === null ) return null;
	if ( typeof value !== "object" ) throw new Error( "Invalid classic menu match" );
	const cells = value as Record<string, unknown>;
	return {
		name: boundedText( cells.name, MAX_TITLE_CHARS, "match" ),
		gid: matchCount( cells.gid, 0xFFFFFFFF ),
		team: matchTeam( cells.team ),
		self: matchFlag( cells.self )
	};
}

/*
================
decodeClassicMenuMatch

The board of a 0x3FE4 body. The time left is still the server's number
here; the caller turns it into a moment on the worker's clock.
================
*/
export function decodeClassicMenuMatch(
	payload: Uint8Array
): Omit<ClassicMenuMatch, "sequence" | "endsAt" | "expiresAt" | "respawnAt" | "points" | "pauseEndsAt"> & {
	readonly remainingMs: number;
	readonly respawnMs: number;
	readonly pauseMs: number;
	readonly points: Omit<ClassicMenuMatchPoint, "runningSince">[];
} {
	const body = parseBody( payload, "match" );
	const score = body.score, result = body.result ?? "";
	if (
		!Array.isArray( body.rows ) || body.rows.length > MAX_MATCH_ROWS || !Array.isArray( score ) ||
		score.length !== 2 ||
		result !== "" && result !== "WIN" && result !== "LOSE" && result !== "DRAW" && result !== "CANCELLED"
	) throw new Error( "Invalid classic menu match" );
	const rows: ClassicMenuMatchRow[] = [];
	for ( const row of body.rows as unknown[] ) {
		if ( !row || typeof row !== "object" ) throw new Error( "Invalid classic menu match" );
		const cells = row as Record<string, unknown>, masteries = cells.masteries, left = cells.left ?? false;
		if (
			cells.race !== "CH" && cells.race !== "EU" || !Array.isArray( masteries ) || masteries.length !== 2 ||
			typeof left !== "boolean"
		) throw new Error( "Invalid classic menu match" );
		rows.push( {
			name: boundedText( cells.name, MAX_TITLE_CHARS, "match" ),
			race: cells.race,
			masteries: [ matchCount( masteries[0] ), matchCount( masteries[1] ) ],
			guild: boundedText( cells.guild, MAX_TITLE_CHARS, "match" ),
			team: matchTeam( cells.team ),
			kills: matchCount( cells.kills ),
			deaths: matchCount( cells.deaths ),
			assists: matchCount( cells.assists ),
			captures: matchCount( cells.captures ?? 0 ),
			left
		} );
	}
	return {
		title: boundedText( body.title, MAX_TITLE_CHARS, "title" ),
		team: matchTeam( body.team ),
		score: [ matchCount( score[0] ), matchCount( score[1] ) ],
		remainingMs: matchCount( body.remainingMs, MAX_MATCH_MS ),
		respawnMs: matchCount( body.respawnMs ?? 0, MAX_MATCH_MS ),
		result,
		rows,
		goal: matchCount( body.goal ?? 0 ),
		points: decodeMatchPoints( body.points ),
		carrier: decodeMatchCarrier( body.carrier ),
		round: matchCount( body.round ?? 0, MAX_MATCH_ROUNDS ),
		rounds: matchCount( body.rounds ?? 0, MAX_MATCH_ROUNDS ),
		pauseMs: matchCount( body.pauseMs ?? 0, MAX_MATCH_MS ),
		down: matchFlag( body.down ),
		notice: body.notice === undefined ? "" : boundedText( body.notice, MAX_TITLE_CHARS, "match" )
	};
}

/*
================
decodeClassicMenuFeed

The 0x3FEA body: the feed events of one tick, in the order they happened.
A frame with more events than the bound, an unknown kind or a field of the
wrong shape is refused whole.
================
*/
export function decodeClassicMenuFeed( payload: Uint8Array ): Omit<ClassicMenuFeedLine, "sequence" | "at">[] {
	const body = parseBody( payload, "feed" );
	if ( !Array.isArray( body.events ) || body.events.length > MAX_FEED_EVENTS ) {
		throw new Error( "Invalid classic menu feed" );
	}
	const lines: Omit<ClassicMenuFeedLine, "sequence" | "at">[] = [];
	for ( const event of body.events as unknown[] ) {
		if ( !event || typeof event !== "object" ) throw new Error( "Invalid classic menu feed" );
		const cells = event as Record<string, unknown>, kind = FEED_KINDS.find( known => known === cells.kind );
		if ( !kind ) throw new Error( "Invalid classic menu feed" );
		lines.push( {
			kind,
			actor: boundedText( cells.actor, MAX_TITLE_CHARS, "feed" ),
			actorTeam: matchTeam( cells.actorTeam ),
			target: cells.target === undefined ? "" : boundedText( cells.target, MAX_TITLE_CHARS, "feed" ),
			targetTeam: matchTeam( cells.targetTeam ?? 0 ),
			place: cells.place === undefined ? "" : boundedText( cells.place, MAX_POINT_NAME_CHARS, "feed" ),
			step: matchCount( cells.step ?? 0, MAX_FEED_COUNT ),
			streak: matchCount( cells.streak ?? 0, MAX_FEED_COUNT ),
			first: matchFlag( cells.first )
		} );
	}
	return lines;
}

/*
================
viewNumber

The number of one view of a list: it travels back in one byte.
================
*/
function viewNumber( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > MAX_VIEW ) {
		throw new Error( "Invalid classic menu view" );
	}
	return value;
}

/*
================
classicMenuRequest

The 0x7FE0 frame: the list again (entry 0), one entry opened, one view
of an entry, or the button of one lobby card (mode).
================
*/
export function classicMenuRequest( operation: number, entry: number, view = 0, mode = 0 ): WireFrame {
	const named = Number.isInteger( entry ) && entry >= 1 && entry <= MAX_ENTRY_ID;
	if ( operation === CLASSIC_MENU_ACT && named && Number.isInteger( mode ) && mode >= 1 && mode <= MAX_ENTRY_ID ) {
		return {
			opcode: OP_CLASSIC_MENU_REQUEST,
			payload: Uint8Array.of( operation, entry & 0xff, entry >> 8, mode & 0xff, mode >> 8 )
		};
	}
	if ( operation === CLASSIC_MENU_VIEW && named && Number.isInteger( view ) && view >= 0 && view <= MAX_VIEW ) {
		return { opcode: OP_CLASSIC_MENU_REQUEST, payload: Uint8Array.of( operation, entry & 0xff, entry >> 8, view ) };
	}
	const list = operation === CLASSIC_MENU_LIST && entry === 0;
	if ( !list && !(operation === CLASSIC_MENU_OPEN && named) ) throw new Error( "Invalid classic menu request" );
	return { opcode: OP_CLASSIC_MENU_REQUEST, payload: Uint8Array.of( operation, entry & 0xff, entry >> 8 ) };
}

/*
================
createClassicMenu
================
*/
export function createClassicMenu() {
	let state: ClassicMenuState | null = null;
	let sequence = 0;
	// Feed lines count on their own, so a board never moves a line's number.
	let feedSequence = 0;
	// The last request sent and when, so the same one is not repeated at once.
	let lastRequest = "", lastRequestAt = 0;
	return {
		/*
		================
		receive

		Consumes a menu, page, table, lobby or match frame; false for any
		other opcode. now is the worker's clock, which a match's time left
		is counted from.
		A new menu drops the page and the table of an entry it no longer
		holds, so neither outlives the entry the player was allowed to
		open. An answer that arrives before any menu is dropped: without a
		menu there is nothing to show it in.
		================
		*/
		receive( frame: WireFrame, now: number ): boolean {
			if ( frame.opcode === OP_CLASSIC_MENU_FEED ) {
				// The feed keeps its newest lines only; each is stamped with the
				// clock its fade is counted from.
				const lines = decodeClassicMenuFeed( frame.payload ).map( line => ({
					...line,
					at: now,
					sequence: ++feedSequence
				}) );
				if ( state && lines.length ) {
					state = { ...state, feed: [ ...(state.feed ?? []), ...lines ].slice( -MAX_FEED_LINES ) };
				}
				return true;
			}
			if ( frame.opcode === OP_CLASSIC_MENU_MATCH ) {
				const { remainingMs, respawnMs, pauseMs, points, ...board } = decodeClassicMenuMatch( frame.payload );
				if ( state ) {
					state = {
						...state,
						match: {
							...board,
							// A count runs while one team stands in the point alone.
							points: points.map( point => ({
								...point,
								runningSince: !board.result && point.taker !== -1 && !point.contested ? now : 0
							}) ),
							endsAt: now + remainingMs,
							respawnAt: respawnMs ? now + respawnMs : 0,
							pauseEndsAt: pauseMs ? now + pauseMs : 0,
							expiresAt: now + (board.result ? MATCH_RESULT_MS : remainingMs + MATCH_STALE_MS),
							sequence: ++sequence
						}
					};
				}
				return true;
			}
			if ( frame.opcode === OP_CLASSIC_MENU ) {
				const entries = decodeClassicMenu( frame.payload );
				const page = state?.page ?? null, table = state?.table ?? null, lobby = state?.lobby ?? null;
				state = {
					match: state?.match ?? null,
					...(state?.feed ? { feed: state.feed } : {}),
					entries,
					page: page && entries.some( entry => entry.id === page.entry ) ? page : null,
					table: table && entries.some( entry => entry.id === table.entry ) ? table : null,
					lobby: lobby && entries.some( entry => entry.id === lobby.entry ) ? lobby : null
				};
				return true;
			}
			if ( frame.opcode === OP_CLASSIC_MENU_LOBBY ) {
				const lobby = decodeClassicMenuLobby( frame.payload );
				if ( state?.entries.some( entry => entry.id === lobby.entry ) ) {
					state = { ...state, lobby: { ...lobby, sequence: ++sequence } };
				}
				return true;
			}
			if ( frame.opcode === OP_CLASSIC_MENU_PAGE ) {
				const page = decodeClassicMenuPage( frame.payload );
				if ( state?.entries.some( entry => entry.id === page.entry ) ) {
					state = { ...state, page: { ...page, sequence: ++sequence } };
				}
				return true;
			}
			if ( frame.opcode === OP_CLASSIC_MENU_TABLE ) {
				const table = decodeClassicMenuTable( frame.payload );
				if ( state?.entries.some( entry => entry.id === table.entry ) ) {
					state = { ...state, table: { ...table, sequence: ++sequence } };
				}
				return true;
			}
			return false;
		},
		state: () => state,
		/*
		================
		request

		The frame for a request, or null when the same request went out
		less than REPEAT_MS ago: a held or hammered key asks once. The
		server holds every character to a budget of its own
		(classicmenu/limiter.go); this only keeps an honest client far
		from it. Nothing is sent before the server has listed a menu.
		================
		*/
		request( operation: number, entry: number, now: number, view = 0, mode = 0 ): WireFrame | null {
			if ( !state ) return null;
			const key = operation + ":" + entry + ":" + view + ":" + mode;
			if ( key === lastRequest && now >= lastRequestAt && now - lastRequestAt < REPEAT_MS ) return null;
			lastRequest = key;
			lastRequestAt = now;
			return classicMenuRequest( operation, entry, view, mode );
		},
		/*
		================
		clear
		================
		*/
		clear() {
			state = null;
			lastRequest = "";
			lastRequestAt = 0;
		}
	};
}
