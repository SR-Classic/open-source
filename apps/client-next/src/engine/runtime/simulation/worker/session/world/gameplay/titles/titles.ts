/*
===========================================================================

titles.ts - SR-Classic titles and achievements: the roster of worn titles and the player's catalogue

Port-only, not native (server SRO_SR_CLASSIC_ACHIEVEMENTS).
The original game has no such titles. Two frames, server to client, JSON
UTF-8, and one request:

	0x3FF2  { v: 1, full, titles: [ { n, t, c, chat } ] }
	        full replaces the whole roster (sent once at game ready); a
	        change merges into it and an empty t takes that name's title
	        off. n is the character's stored name, t the title, c its
	        colour "#rrggbb", chat 1 when the title also stands in chat.
	0x3FF3  { v: 3, worn, points, done, total, categories: [ code ],
	        titles: [ { id, name, color, chat, owned, from: { group, tier } } ],
	        achievements: [ { group, name, category, have,
	        tiers: [ { id, tier, text, count, done, cap, points, title,
	        items: [ { id, n } ], first, firstBy: [ name ], firstAt } ] } ],
	        firsts: [ { goal, group, tier, title, by: [ name ], at } ] }
	        the player's whole catalogue, sent on request, after a wear or a
	        removal and after a finished goal. Version 3 (part 2) adds the
	        Server Firsts: per tier the title the first to
	        finish it wins (first, 0 for none) and, once claimed, who won it
	        and when; firsts is every active Server First goal in the
	        table's order for the Hall of Fame, by empty and at 0 while
	        unclaimed. Server and client ship together, so version 2 is
	        refused like version 1.
	0x7FF3  u8 op, u32 id (little-endian): 1 asks for 0x3FF3, 2 wears the
	        owned title id, 3 takes the worn title off.

This owner decodes both frames, keeps the roster and the catalogue, names
the reward items from the item references the client holds (the server
sends a reference ahead of a frame that needs it; one that arrives later
names its item then), and builds the request. Nothing is published before
the first frame, so with the setting off the snapshot has no titles at
all. A malformed body is a protocol error, never a partial roster or
catalogue.

===========================================================================
*/
import type { WireFrame } from "@/engine/contracts/network";
import type {
	Achievement,
	AchievementItem,
	AchievementsWindow,
	AchievementTier,
	ServerFirst,
	TitleBadge,
	TitleColor,
	TitleEntry,
	TitlesCommand,
	TitlesState,
	TitleSource
} from "@/engine/contracts/titles";

export const OP_TITLE_ROSTER = 0x3ff2;
export const OP_TITLE_WINDOW = 0x3ff3;
export const OP_TITLE_REQUEST = 0x7ff3;
export const TITLE_REQUEST_OPEN = 1;
export const TITLE_REQUEST_WEAR = 2;
export const TITLE_REQUEST_REMOVE = 3;
const TITLE_REQUEST_BYTES = 5;

const ROSTER_VERSION = 1;
const WINDOW_VERSION = 3;
// The server's own bounds (achievementtitledata.txt: a title 1..24
// characters, ids 1..65535; achievementdata.txt: a name 1..40, a text
// 1..80, up to 8 items, points 0..1000; a party of at most 8 wins a
// world boss's Server First), with room to spare, so a longer table never
// costs a session.
const MAX_BODY_BYTES = 1048576;
const MAX_ROSTER_ENTRIES = 4096;
const MAX_WINDOW_TITLES = 1024;
const MAX_ACHIEVEMENTS = 4096;
const MAX_FIRSTS = 4096;
const MAX_FIRST_HOLDERS = 32;
const MAX_TIERS = 64;
const MAX_ITEMS = 16;
const MAX_CATEGORIES = 32;
const MAX_NAME = 64;
const MAX_TITLE = 32;
const MAX_TEXT = 128;
const MAX_ID = 65535;
const MAX_TIER = 255;
const MAX_CAP = 255;
const MAX_POINTS = 100000;
const MAX_ITEM_REF = 0xffffffff;
const MAX_ITEM_COUNT = 1000000;
const COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;
// A group and a category are table codenames.
const GROUP_PATTERN = /^[A-Za-z0-9_]{1,64}$/;
const CATEGORY_PATTERN = /^[A-Z_]{1,32}$/;
// A text the screen draws on one line never carries a control character.
const CONTROL_PATTERN = /[\u0000-\u001f\u007f]/;

/*
================
ItemReference

The item references' lookup (inventory.ts reference): a name once the
reference arrived.
================
*/
export type ItemReference = ( refObjId: number ) => { readonly name?: string | undefined; };

/*
================
decodeBody

The JSON object of a frame, its version checked.
================
*/
function decodeBody( payload: Uint8Array, version: number, what: string ): Record<string, unknown> {
	if ( payload.length > MAX_BODY_BYTES ) throw new Error( what + " exceeds its limit" );
	let body: unknown;
	try {
		body = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) );
	} catch {
		throw new Error( "Malformed " + what );
	}
	if ( !body || typeof body !== "object" || Array.isArray( body ) ) throw new Error( "Invalid " + what );
	const cells = body as Record<string, unknown>;
	if ( cells.v !== version ) throw new Error( "Invalid " + what + " version" );
	return cells;
}

/*
================
text

A text of min to max characters without control characters.
================
*/
function text( value: unknown, min: number, max: number, what: string ): string {
	if ( typeof value !== "string" || CONTROL_PATTERN.test( value ) ) throw new Error( "Invalid " + what );
	const length = [ ...value ].length;
	if ( length < min || length > max ) throw new Error( "Invalid " + what );
	return value;
}

/*
================
code

A table codename (a group or a category).
================
*/
function code( value: unknown, pattern: RegExp, what: string ): string {
	if ( typeof value !== "string" || !pattern.test( value ) ) throw new Error( "Invalid " + what );
	return value;
}

/*
================
whole

A whole number from min to max.
================
*/
function whole( value: unknown, min: number, max: number, what: string ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < min || value > max ) {
		throw new Error( "Invalid " + what );
	}
	return value;
}

/*
================
flag

1 or 0; absent is 0.
================
*/
function flag( value: unknown, what: string ): boolean {
	if ( value === undefined || value === 0 ) return false;
	if ( value === 1 ) return true;
	throw new Error( "Invalid " + what );
}

/*
================
list

An array of min to max members.
================
*/
function list( value: unknown, min: number, max: number, what: string ): readonly unknown[] {
	if ( !Array.isArray( value ) || value.length < min || value.length > max ) throw new Error( "Invalid " + what );
	return value;
}

/*
================
record

A member that must be a JSON object.
================
*/
function record( value: unknown, what: string ): Record<string, unknown> {
	if ( !value || typeof value !== "object" || Array.isArray( value ) ) throw new Error( "Invalid " + what );
	return value as Record<string, unknown>;
}

/*
================
parseTitleColor

"#rrggbb" and nothing else, as the colour the UI draws with.
================
*/
export function parseTitleColor( value: unknown ): TitleColor {
	if ( typeof value !== "string" || !COLOR_PATTERN.test( value ) ) throw new Error( "Invalid title colour" );
	const rgb = Number.parseInt( value.slice( 1 ), 16 );
	return [ ((rgb >> 16) & 0xff) / 255, ((rgb >> 8) & 0xff) / 255, (rgb & 0xff) / 255, 1 ];
}

/*
================
decodeTitleRoster

The 0x3FF2 body: whether it replaces the roster, and each name with the
title it now wears, or null where an empty title takes it off.
================
*/
export function decodeTitleRoster(
	payload: Uint8Array
): { full: boolean; entries: { name: string; badge: TitleBadge | null; }[]; } {
	const body = decodeBody( payload, ROSTER_VERSION, "title roster" );
	if ( typeof body.full !== "boolean" ) throw new Error( "Invalid title roster" );
	const entries = list( body.titles, 0, MAX_ROSTER_ENTRIES, "title roster" ).map( raw => {
		const cells = record( raw, "title roster entry" );
		const name = text( cells.n, 1, MAX_NAME, "title roster name" );
		const title = text( cells.t, 0, MAX_TITLE, "title roster title" );
		// The colour and the chat flag of a removal are not read: the server
		// may leave them out.
		if ( !title ) return { name, badge: null };
		return {
			name,
			badge: { text: title, color: parseTitleColor( cells.c ), chat: flag( cells.chat, "title roster chat" ) }
		};
	} );
	return { full: body.full, entries };
}

/*
================
decodeTitle

One title of the catalogue.
================
*/
function decodeTitle( raw: unknown ): TitleEntry {
	const cells = record( raw, "title" );
	if ( typeof cells.owned !== "boolean" ) throw new Error( "Invalid title" );
	let from: TitleSource | null = null;
	if ( cells.from !== undefined && cells.from !== null ) {
		const source = record( cells.from, "title source" );
		from = {
			group: code( source.group, GROUP_PATTERN, "title source group" ),
			tier: whole( source.tier, 1, MAX_TIER, "title source tier" )
		};
	}
	return {
		id: whole( cells.id, 1, MAX_ID, "title id" ),
		name: text( cells.name, 1, MAX_TITLE, "title name" ),
		color: parseTitleColor( cells.color ),
		chat: flag( cells.chat, "title chat" ),
		owned: cells.owned,
		from
	};
}

/*
================
decodeHolders

Who won a Server First and when: the names and the time agree, both
there once it is claimed and both absent (or empty and 0) before. A
claimed goal without a title is no Server First at all.
================
*/
function decodeHolders(
	names: unknown,
	when: unknown,
	title: number,
	what: string
): { by: readonly string[]; at: number; } {
	const by = list( names ?? [], 0, MAX_FIRST_HOLDERS, what ).map( name => text( name, 1, MAX_NAME, what ) );
	const at = whole( when ?? 0, 0, Number.MAX_SAFE_INTEGER, what );
	if ( (by.length > 0) !== (at > 0) || (by.length > 0 && !title) ) throw new Error( "Invalid " + what );
	return { by, at };
}

/*
================
decodeTier

One goal of an achievement; its items are unnamed until named().
================
*/
function decodeTier( raw: unknown ): AchievementTier {
	const cells = record( raw, "achievement tier" );
	const items = list( cells.items ?? [], 0, MAX_ITEMS, "achievement items" ).map( ( item ): AchievementItem => {
		const row = record( item, "achievement item" );
		return {
			id: whole( row.id, 1, MAX_ITEM_REF, "achievement item" ),
			count: whole( row.n, 1, MAX_ITEM_COUNT, "achievement item count" ),
			name: ""
		};
	} );
	const first = whole( cells.first ?? 0, 0, MAX_ID, "achievement first" );
	const won = decodeHolders( cells.firstBy, cells.firstAt, first, "achievement first holders" );
	return {
		id: whole( cells.id, 1, MAX_ID, "achievement goal" ),
		tier: whole( cells.tier, 1, MAX_TIER, "achievement tier" ),
		text: text( cells.text, 0, MAX_TEXT, "achievement text" ),
		count: whole( cells.count, 0, Number.MAX_SAFE_INTEGER, "achievement count" ),
		done: whole( cells.done ?? 0, 0, Number.MAX_SAFE_INTEGER, "achievement done" ),
		cap: whole( cells.cap ?? 0, 0, MAX_CAP, "achievement cap" ),
		points: whole( cells.points ?? 0, 0, MAX_POINTS, "achievement points" ),
		title: whole( cells.title ?? 0, 0, MAX_ID, "achievement title" ),
		items,
		first,
		firstBy: won.by,
		firstAt: won.at
	};
}

/*
================
decodeServerFirst

One goal of the Hall of Fame: a Server First always names its title.
================
*/
function decodeServerFirst( raw: unknown ): ServerFirst {
	const cells = record( raw, "server first" );
	const title = whole( cells.title, 1, MAX_ID, "server first title" );
	const won = decodeHolders( cells.by, cells.at, title, "server first holders" );
	return {
		goal: whole( cells.goal, 1, MAX_ID, "server first goal" ),
		group: code( cells.group, GROUP_PATTERN, "server first group" ),
		tier: whole( cells.tier, 1, MAX_TIER, "server first tier" ),
		title,
		by: won.by,
		at: won.at
	};
}

/*
================
decodeAchievement

One achievement with its tiers, which must ascend.
================
*/
function decodeAchievement( raw: unknown ): Achievement {
	const cells = record( raw, "achievement" );
	const tiers = list( cells.tiers, 1, MAX_TIERS, "achievement tiers" ).map( decodeTier );
	if ( tiers.some( ( tier, index ) => index > 0 && tier.tier <= tiers[index - 1]!.tier ) ) {
		throw new Error( "Invalid achievement tiers" );
	}
	return {
		group: code( cells.group, GROUP_PATTERN, "achievement group" ),
		name: text( cells.name, 1, MAX_NAME, "achievement name" ),
		category: code( cells.category, CATEGORY_PATTERN, "achievement category" ),
		have: whole( cells.have ?? 0, 0, Number.MAX_SAFE_INTEGER, "achievement progress" ),
		tiers
	};
}

/*
================
decodeAchievementsWindow

The 0x3FF3 body: the worn title, the totals, the categories, every title,
every achievement and every Server First goal, in the server's order.
================
*/
export function decodeAchievementsWindow( payload: Uint8Array ): AchievementsWindow {
	const body = decodeBody( payload, WINDOW_VERSION, "achievements window" );
	return {
		worn: whole( body.worn, 0, MAX_ID, "worn title" ),
		points: whole( body.points ?? 0, 0, Number.MAX_SAFE_INTEGER, "achievement points" ),
		done: whole( body.done ?? 0, 0, Number.MAX_SAFE_INTEGER, "finished goals" ),
		total: whole( body.total ?? 0, 0, Number.MAX_SAFE_INTEGER, "active goals" ),
		categories: list( body.categories ?? [], 0, MAX_CATEGORIES, "achievement categories" ).map( value =>
			code( value, CATEGORY_PATTERN, "achievement category" )
		),
		titles: list( body.titles, 0, MAX_WINDOW_TITLES, "achievements window" ).map( decodeTitle ),
		achievements: list( body.achievements ?? [], 0, MAX_ACHIEVEMENTS, "achievements window" ).map(
			decodeAchievement
		),
		firsts: list( body.firsts ?? [], 0, MAX_FIRSTS, "server firsts" ).map( decodeServerFirst )
	};
}

/*
================
namedAchievements

The catalogue with every reward item the references name now; the same
object when no name changed, so an unchanged catalogue is not published
again.
================
*/
export function namedAchievements( own: AchievementsWindow, reference: ItemReference ): AchievementsWindow {
	let changed = false;
	const achievements = own.achievements.map( achievement => {
		let renamed = false;
		const tiers = achievement.tiers.map( tier => {
			if ( !tier.items.some( item => !item.name && reference( item.id ).name ) ) return tier;
			renamed = true;
			return {
				...tier,
				items: tier.items.map( item => item.name ? item : { ...item, name: reference( item.id ).name ?? "" } )
			};
		} );
		if ( !renamed ) return achievement;
		changed = true;
		return { ...achievement, tiers };
	} );
	return changed ? { ...own, achievements } : own;
}

/*
================
requestFrame

One 0x7FF3 request: u8 op, u32 id, little-endian.
================
*/
export function requestFrame( op: number, id: number ): WireFrame {
	const payload = new Uint8Array( TITLE_REQUEST_BYTES );
	payload[0] = op;
	new DataView( payload.buffer ).setUint32( 1, id, true );
	return { opcode: OP_TITLE_REQUEST, payload };
}

/*
================
createTitles
================
*/
export function createTitles() {
	// A new map on every change and the same one otherwise: the snapshot's
	// delta and the chat layout compare it by identity.
	let roster: ReadonlyMap<string, TitleBadge> = new Map();
	let own: AchievementsWindow | null = null;
	// null until the first frame: nothing is published before it.
	let state: TitlesState | null = null;
	return {
		/*
		================
		receive

		Consumes a roster or catalogue frame; false for any other opcode.
		reference names the catalogue's reward items.
		================
		*/
		receive( frame: WireFrame, reference: ItemReference ): boolean {
			if ( frame.opcode === OP_TITLE_ROSTER ) {
				const { full, entries } = decodeTitleRoster( frame.payload );
				const next = new Map( full ? [] : roster );
				for ( const entry of entries ) {
					if ( entry.badge ) next.set( entry.name, entry.badge );
					else next.delete( entry.name );
				}
				roster = next;
			} else if ( frame.opcode === OP_TITLE_WINDOW ) {
				own = namedAchievements( decodeAchievementsWindow( frame.payload ), reference );
			} else {
				return false;
			}
			state = { roster, window: own };
			return true;
		},
		/*
		================
		rename

		Names the reward items whose references arrived after the catalogue.
		True when a name changed.
		================
		*/
		rename( reference: ItemReference ): boolean {
			if ( !own ) return false;
			const named = namedAchievements( own, reference );
			if ( named === own ) return false;
			own = named;
			state = { roster, window: own };
			return true;
		},
		state: () => state,
		/*
		================
		request

		The frame of a window's request, or null when the server would drop
		it: before any titles frame (the setting is off), a wear of a title
		the catalogue does not list as owned or that is already worn, a
		removal with none worn.
		================
		*/
		request( command: TitlesCommand ): WireFrame | null {
			if ( command.kind === "titles-wear" ) {
				if ( !Number.isInteger( command.id ) || command.id < 1 || command.id > MAX_ID ) {
					throw new Error( "Invalid title" );
				}
				const owned = own?.titles.some( title => title.id === command.id && title.owned );
				return state && owned && own?.worn !== command.id ?
					requestFrame( TITLE_REQUEST_WEAR, command.id ) :
					null;
			}
			if ( command.kind === "titles-remove" ) {
				return state && own?.worn ? requestFrame( TITLE_REQUEST_REMOVE, 0 ) : null;
			}
			if ( command.kind === "titles-open" ) return state ? requestFrame( TITLE_REQUEST_OPEN, 0 ) : null;
			throw new Error( "Invalid titles request" );
		},
		/*
		================
		clear
		================
		*/
		clear() {
			roster = new Map();
			own = null;
			state = null;
		}
	};
}
