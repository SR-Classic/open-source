/*
===========================================================================

auraking.ts - AuraKing: chosen buffs of other players, read from what the
client already holds

Port-only, not native (server SRO_SR_CLASSIC_AURAKING). The server tells
every client the effects on the characters around it anyway: the list a
character appears with and every effect put on or ended afterwards (the
target window's row is drawn from the same rows). AuraKing picks the
effects the player chose from those rows and hands them to the name
boards. Nothing is asked of the server and nothing is sent to it.

The shard's table says which skills can be chosen at all; it arrives once
at world entry (0x3FEC). A shard that sends no table has no AuraKing and
no target marker: both stay hidden.

A remaining time is known only for an effect put on while the character
was in sight (the client then counts the skill's own duration). An effect
the character already wore when it appeared carries none, and its icon
shows without a number.

===========================================================================
*/
import type { WireFrame } from "@/engine/contracts/network";
import type { AttachedEffect } from "./attached-effects";

export const OP_AURAKING_SKILLS = 0x3fec;
const SKILLS_VERSION = 1;
// A table names at most this many skills: far above what a game has.
const SKILLS_MAX = 20000;
// The kinds of a released skill.
export const AURAKING_KIND_BUFF = 0;
export const AURAKING_KIND_DEBUFF = 1;
// The most icons one character carries.
export const AURAKING_MAX_ICONS = 6;
// The icon's edge in pixels: the slider's ends, its step and its start.
export const AURAKING_SIZE_MIN = 16;
export const AURAKING_SIZE_MAX = 40;
export const AURAKING_SIZE_STEP = 2;
export const AURAKING_SIZE_DEFAULT = 24;
// The width of a character's status word: a status is one of its bits.
const STATUS_BITS = 32;
// The most skills a saved choice holds.
const CHOICE_MAX = 512;

/*
================
AuraKingSkills

The kind of every skill the shard releases, by the skill's group (the
number all its levels share).
================
*/
export type AuraKingSkills = ReadonlyMap<number, number>;

/*
================
AuraKingTable

What the shard releases: the skills, and the bad statuses (stun, dull,
division ...) by their bit in the status word of a character.
================
*/
export interface AuraKingTable {
	readonly skills: AuraKingSkills;
	readonly statuses: readonly number[];
}

/*
================
AuraKingSettings

groups: the chosen skills. statuses: the chosen bad statuses, by bit.
scope: every player in sight, or only the selected target. side: whose
icons show.
================
*/
export interface AuraKingSettings {
	readonly groups: readonly number[];
	readonly statuses: readonly number[];
	readonly size: number;
	readonly scope: "all" | "target";
	readonly side: "everyone" | "enemies" | "friends";
}

/*
================
AuraKingIcon

One effect on a character's board: a skill's, or a bad status (status is
then its bit and skill is 0; a status never carries a time, the client is
told none for another character). endsAtMs is on the worker's clock,
absent when the client was never told a duration.
================
*/
export interface AuraKingIcon {
	readonly skill: number;
	readonly status?: number;
	readonly kind: number;
	readonly endsAtMs?: number;
}

/*
================
auraKingSkillsPacket

The table of a 0x3FEC frame, or null for any other frame. A body the
client cannot read is a protocol error.
================
*/
export function auraKingSkillsPacket( frame: WireFrame ): AuraKingTable | null {
	if ( frame.opcode !== OP_AURAKING_SKILLS ) return null;
	let body: unknown;
	try {
		body = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( frame.payload ) );
	} catch {
		throw Error( "Invalid AuraKing skill table" );
	}
	const value = body as { version?: unknown; skills?: unknown; statuses?: unknown; };
	if (
		!value || value.version !== SKILLS_VERSION || !Array.isArray( value.skills ) || value.skills.length > SKILLS_MAX
	) throw Error( "Invalid AuraKing skill table" );
	const skills = new Map<number, number>();
	for ( const row of value.skills ) {
		const [group, kind] = Array.isArray( row ) && row.length === 2 ? row as unknown[] : [];
		if (
			typeof group !== "number" || !Number.isInteger( group ) || group < 1 || skills.has( group ) ||
			(kind !== AURAKING_KIND_BUFF && kind !== AURAKING_KIND_DEBUFF)
		) throw Error( "Invalid AuraKing skill row" );
		skills.set( group, kind );
	}
	const statuses = value.statuses;
	if (
		!Array.isArray( statuses ) || statuses.length > STATUS_BITS ||
		statuses.some( ( bit, at ) =>
			!Number.isInteger( bit ) || bit < 0 || bit >= STATUS_BITS || statuses.indexOf( bit ) !== at
		)
	) throw Error( "Invalid AuraKing status list" );
	return { skills, statuses: statuses as number[] };
}

/*
================
defaultAuraKingSettings

Nothing chosen: AuraKing draws nothing until the player ticks a skill.
================
*/
export function defaultAuraKingSettings(): AuraKingSettings {
	return { groups: [], statuses: [], size: AURAKING_SIZE_DEFAULT, scope: "all", side: "everyone" };
}

/*
================
auraKingSettings

Settings from the browser's storage, or from a click, checked: anything
that is not a valid value falls back to its default.
================
*/
export function auraKingSettings( raw: unknown ): AuraKingSettings {
	const value = typeof raw === "object" && raw !== null ? raw as Record<string, unknown> : {};
	const groups = Array.isArray( value.groups ) ?
		[ ...new Set( value.groups.filter( ( id ): id is number => Number.isInteger( id ) && id > 0 ) ) ]
			.sort( ( a, b ) => a - b ).slice( 0, CHOICE_MAX ) :
		[];
	const statuses = Array.isArray( value.statuses ) ?
		[
			...new Set(
				value.statuses.filter( ( bit ): bit is number =>
					Number.isInteger( bit ) && bit >= 0 && bit < STATUS_BITS
				)
			)
		].sort( ( a, b ) => a - b ) :
		[];
	const size = typeof value.size === "number" && Number.isFinite( value.size ) ?
		Math.max(
			AURAKING_SIZE_MIN,
			Math.min( AURAKING_SIZE_MAX, Math.round( value.size / AURAKING_SIZE_STEP ) * AURAKING_SIZE_STEP )
		) :
		AURAKING_SIZE_DEFAULT;
	return {
		groups,
		statuses,
		size,
		scope: value.scope === "target" ? "target" : "all",
		side: value.side === "enemies" || value.side === "friends" ? value.side : "everyone"
	};
}

/*
================
AuraKingInput

players: the other players in sight, each with whether the local player
may attack it without Alt (an enemy) and its status word. index is the
skill catalogue by id, read for a skill's group.
================
*/
export interface AuraKingInput {
	readonly effects: readonly AttachedEffect[];
	readonly players: readonly { readonly gid: number; readonly enemy: boolean; readonly abnormal?: number; }[];
	readonly target: number;
	readonly settings: AuraKingSettings;
	readonly released: AuraKingSkills;
	readonly statuses?: readonly number[];
	readonly index: ReadonlyMap<number, { readonly group: number; }>;
}

/*
================
auraKingRows

The icons of every player who shows any, by the player's gid. A chosen
skill or status counts only while the shard still releases it. A
character's bad statuses stand first, in the order of their bits, then its
skills. A skill shows once per character (the row told last wins), and a
character carries at most AURAKING_MAX_ICONS, the first ones. A landed
one-shot (a heal: no instance) is never an icon.
================
*/
export function auraKingRows( input: AuraKingInput ): ReadonlyMap<number, readonly AuraKingIcon[]> {
	const rows = new Map<number, AuraKingIcon[]>();
	const chosen = new Set( input.settings.groups.filter( group => input.released.has( group ) ) );
	const released = input.statuses ?? [];
	const statuses = input.settings.statuses.filter( bit => released.includes( bit ) );
	if ( !chosen.size && !statuses.length ) return rows;
	const { scope, side } = input.settings;
	const shown = new Set<number>();
	// The group of each icon, beside the rows: one skill shows once. A
	// status holds its place with group 0, which no skill has.
	const groups = new Map<number, number[]>();
	for ( const player of input.players ) {
		if ( scope === "target" && player.gid !== input.target ) continue;
		if ( side === "enemies" && !player.enemy || side === "friends" && player.enemy ) continue;
		shown.add( player.gid );
		const word = player.abnormal ?? 0;
		if ( !word || !statuses.length ) continue;
		const marks = statuses.filter( bit => (word & 2 ** bit) !== 0 ).slice( 0, AURAKING_MAX_ICONS );
		if ( !marks.length ) continue;
		rows.set(
			player.gid,
			marks.map( ( bit ): AuraKingIcon => ({ skill: 0, status: bit, kind: AURAKING_KIND_DEBUFF }) )
		);
		groups.set( player.gid, marks.map( () => 0 ) );
	}
	if ( !shown.size || !chosen.size ) return rows;
	for ( const effect of input.effects ) {
		if ( !shown.has( effect.gid ) || !effect.token && !effect.restored ) continue;
		const group = input.index.get( effect.skill )?.group ?? 0;
		if ( !chosen.has( group ) ) continue;
		const icon: AuraKingIcon = {
			skill: effect.skill,
			kind: input.released.get( group )!,
			...(effect.remainingMs !== undefined && effect.receivedAtMs !== undefined ?
				{ endsAtMs: effect.receivedAtMs + effect.remainingMs } :
				{})
		};
		let row = rows.get( effect.gid ), held = groups.get( effect.gid );
		if ( !row || !held ) {
			row = [];
			held = [];
			rows.set( effect.gid, row );
			groups.set( effect.gid, held );
		}
		const again = held.indexOf( group );
		if ( again >= 0 ) row[again] = icon;
		else if ( row.length < AURAKING_MAX_ICONS ) {
			row.push( icon );
			held.push( group );
		}
	}
	return rows;
}

/*
================
auraKingTimeText

The number on an icon: seconds below a hundred, whole minutes above, ""
when no time is known or it has run out (only the server ends an effect,
so the icon stays without a number).
================
*/
export function auraKingTimeText( icon: AuraKingIcon, nowMs: number ): string {
	if ( icon.endsAtMs === undefined ) return "";
	const seconds = Math.ceil( (icon.endsAtMs - nowMs) / 1000 );
	if ( seconds <= 0 ) return "";
	return seconds < 100 ? String( seconds ) : Math.floor( seconds / 60 ) + "m";
}
