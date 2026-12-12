/*
===========================================================================

ingame-macro-auto-party.ts - Auto Party's settings: their limits and their check

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). Auto Party is
the part of the Ingame Macro that looks after the player's party. Its
settings come from the browser's storage and from the window, so every
value is checked here before the window keeps it and again before the
worker acts on it (contracts/ingame-macro.ts says what each one means).

The limits of the party matching entry are the game's own: the title box
of its record form holds 50 characters (party-matching.ts).

===========================================================================
*/
import type { IngameMacroAutoParty, IngameMacroAutoPartyAccept } from "@/engine/contracts/ingame-macro";
import { NATIVE_LEVEL_CAP } from "./level-cap";
import { PARTY_TITLE_MAX_LENGTH } from "./party-matching";

// The list holds as many names as a full party has other members.
export const INGAME_MACRO_AUTO_PARTY_NAMES = 7;
// The longest name the list takes.
export const INGAME_MACRO_AUTO_PARTY_NAME_MAX = 16;
export const INGAME_MACRO_AUTO_PARTY_ACCEPTS = [ "none", "list", "all" ] as const;
// The purposes of a party matching entry, in the game's order.
export const INGAME_MACRO_AUTO_PARTY_PURPOSES = 4;
// How often Auto Party looks at the party, and the shortest time between
// two invitations of the same player and between two entries put up.
export const INGAME_MACRO_AUTO_PARTY_LOOK_MS = 5000;
export const INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MS = 15000;
export const INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MAX_MS = 60000;
export const INGAME_MACRO_AUTO_PARTY_LISTING_WAIT_MS = 30000;
// How far (world units) a player of the list may stand to be invited: the
// server's own reach for a party proposal is 600 (its hit-range check), so
// an invitation from inside this one is never refused as too far.
export const INGAME_MACRO_AUTO_PARTY_REACH = 500;
// The party options an invitation carries (SPartyData's option word).
export const PARTY_OPTION_EXP_SHARE = 1;
export const PARTY_OPTION_ITEM_SHARE = 2;
export const PARTY_OPTION_MEMBER_INVITE = 4;
const DEFAULT_TITLE = "Party";

/*
================
defaultIngameMacroAutoParty

Off, an empty list, and nothing done for anyone until the player says so.
================
*/
export function defaultIngameMacroAutoParty(): IngameMacroAutoParty {
	return {
		on: false,
		names: [],
		invite: false,
		expShare: true,
		itemShare: true,
		memberInvite: false,
		listing: false,
		title: DEFAULT_TITLE,
		purpose: 0,
		min: 1,
		max: NATIVE_LEVEL_CAP,
		requests: "none",
		accept: "none",
		leader: ""
	};
}

/*
================
ingameMacroAutoPartyName

A character name as the list keeps it: trimmed, without blanks inside,
at most the longest name; "" when nothing is left.
================
*/
export function ingameMacroAutoPartyName( value: unknown ): string {
	if ( typeof value !== "string" ) return "";
	return value.replace( /\s+/g, "" ).slice( 0, INGAME_MACRO_AUTO_PARTY_NAME_MAX );
}

/*
================
ingameMacroAutoPartySameName

Two names of one character: the game tells names apart by their letters,
not by their case.
================
*/
export function ingameMacroAutoPartySameName( a: string, b: string ): boolean {
	return a.toLowerCase() === b.toLowerCase();
}

/*
================
ingameMacroAutoPartyListed

Whether a name is on the list.
================
*/
export function ingameMacroAutoPartyListed( names: readonly string[], name: string ): boolean {
	return !!name && names.some( listed => ingameMacroAutoPartySameName( listed, name ) );
}

/*
================
level

A level of the entry: a whole number from 1 to 255, else the fallback.
The worker bounds it by the shard's cap when it puts the entry up.
================
*/
function level( value: unknown, fallback: number ): number {
	return typeof value === "number" && Number.isInteger( value ) && value >= 1 && value <= 255 ? value : fallback;
}

/*
================
accept
================
*/
function accept( value: unknown ): IngameMacroAutoPartyAccept {
	return INGAME_MACRO_AUTO_PARTY_ACCEPTS.find( word => word === value ) ?? "none";
}

/*
================
ingameMacroAutoParty

The settings as they may be used, from anything: what is missing or wrong
takes its default, a name is listed once, and the list ends at its last
place.
================
*/
export function ingameMacroAutoParty( value: unknown ): IngameMacroAutoParty {
	const base = defaultIngameMacroAutoParty();
	if ( !value || typeof value !== "object" ) return base;
	const raw = value as Record<string, unknown>;
	const names: string[] = [];
	for ( const entry of Array.isArray( raw.names ) ? raw.names : [] ) {
		const name = ingameMacroAutoPartyName( entry );
		if ( !name || ingameMacroAutoPartyListed( names, name ) ) continue;
		if ( names.length >= INGAME_MACRO_AUTO_PARTY_NAMES ) break;
		names.push( name );
	}
	const flag = ( key: string, fallback: boolean ) => typeof raw[key] === "boolean" ? raw[key] as boolean : fallback;
	const min = level( raw.min, base.min ), max = level( raw.max, base.max );
	const purpose = typeof raw.purpose === "number" && Number.isInteger( raw.purpose ) && raw.purpose >= 0 &&
			raw.purpose < INGAME_MACRO_AUTO_PARTY_PURPOSES ?
		raw.purpose :
		base.purpose;
	return {
		on: flag( "on", base.on ),
		names,
		invite: flag( "invite", base.invite ),
		expShare: flag( "expShare", base.expShare ),
		itemShare: flag( "itemShare", base.itemShare ),
		memberInvite: flag( "memberInvite", base.memberInvite ),
		listing: flag( "listing", base.listing ),
		title: typeof raw.title === "string" ? raw.title.slice( 0, PARTY_TITLE_MAX_LENGTH ) : base.title,
		purpose,
		min: Math.min( min, max ),
		max: Math.max( min, max ),
		requests: accept( raw.requests ),
		accept: accept( raw.accept ),
		leader: ingameMacroAutoPartyName( raw.leader )
	};
}

/*
================
ingameMacroAutoPartyOptions

The party an invitation of these settings forms, as the option word.
================
*/
export function ingameMacroAutoPartyOptions( settings: IngameMacroAutoParty ): number {
	return (settings.expShare ? PARTY_OPTION_EXP_SHARE : 0) | (settings.itemShare ? PARTY_OPTION_ITEM_SHARE : 0) |
		(settings.memberInvite ? PARTY_OPTION_MEMBER_INVITE : 0);
}

/*
================
ingameMacroAutoPartyWaitText

The line an inviter reads when he invites the same player again too soon.
================
*/
export function ingameMacroAutoPartyWaitText( name: string, seconds: number ): string {
	return "You can invite " + name + " again in " + seconds + (seconds === 1 ? " second." : " seconds.");
}
