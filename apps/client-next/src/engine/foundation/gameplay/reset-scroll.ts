/*
===========================================================================

reset-scroll.ts - the word a committed reset scroll sends (0x3FED)

Port-only, not native (server SRO_SR_CLASSIC_RESET_SCROLLS). The shard's
Stat Reset Scroll and Skill Reset Scroll are used like any item; the server
decides and does everything. After a reset it sends this word ahead of the
returned points:

	S->C 0x3FED  JSON { version: 1, kind: "stat" | "skill",
	                    skills: [id, ...], masteries: [[id, level], ...] }

kind "skill" carries the skills and masteries the character holds now. The
client shows those lists and works nothing out itself. Both kinds are also
the word to clear what would spend the returned points again at once (the
point ticks, auto-points.ts) and, for skills, what still names a forgotten
skill (the quick slots and the Ingame Macro's lists).

===========================================================================
*/
import type { WireFrame } from "@/engine/contracts/network";
import type { QuickSlot } from "./quickslots";

export const OP_RESET_SCROLL_DONE = 0x3fed;

const DONE_VERSION = 1;
// More rows than any character holds: a body past these is not a reset's.
const SKILLS_MAX = 4096;
const MASTERIES_MAX = 64;
const MAX_ID = 0xffffffff;
const MAX_MASTERY_LEVEL = 255;
// The quick slot kind that names a skill (withdrawal.ts).
const QUICK_SLOT_SKILL = 0x49;

export type ResetScrollKind = "stat" | "skill";

/*
================
ResetScrollDone

A decoded 0x3FED. skills and masteries are empty for kind "stat".
================
*/
export interface ResetScrollDone {
	readonly kind: ResetScrollKind;
	readonly skills: readonly number[];
	readonly masteries: readonly { readonly id: number; readonly level: number; }[];
}

/*
================
ResetScrollMark

What the worker publishes of the last reset: its kind, and a sequence that
moves with every reset so the window owners act once per reset.
================
*/
export interface ResetScrollMark {
	readonly sequence: number;
	readonly kind: ResetScrollKind;
}

/*
================
resetScrollPacket

The reset of a 0x3FED frame, or null for any other frame. A body the
client cannot read is a protocol error.
================
*/
export function resetScrollPacket( frame: WireFrame ): ResetScrollDone | null {
	if ( frame.opcode !== OP_RESET_SCROLL_DONE ) return null;
	let body: unknown;
	try {
		body = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( frame.payload ) );
	} catch {
		throw Error( "Invalid reset scroll word" );
	}
	const value = body as { version?: unknown; kind?: unknown; skills?: unknown; masteries?: unknown; };
	if ( !value || value.version !== DONE_VERSION || value.kind !== "stat" && value.kind !== "skill" ) {
		throw Error( "Invalid reset scroll word" );
	}
	const skills = value.skills ?? [], masteries = value.masteries ?? [];
	if (
		!Array.isArray( skills ) || skills.length > SKILLS_MAX || !Array.isArray( masteries ) ||
		masteries.length > MASTERIES_MAX || value.kind === "stat" && (skills.length > 0 || masteries.length > 0)
	) throw Error( "Invalid reset scroll word" );
	const seen = new Set<number>();
	for ( const id of skills ) {
		if ( typeof id !== "number" || !Number.isInteger( id ) || id < 1 || id > MAX_ID || seen.has( id ) ) {
			throw Error( "Invalid reset scroll skill" );
		}
		seen.add( id );
	}
	const levels: { id: number; level: number; }[] = [];
	for ( const row of masteries ) {
		const [id, level] = Array.isArray( row ) && row.length === 2 ? row as unknown[] : [];
		if (
			typeof id !== "number" || !Number.isInteger( id ) || id < 1 || id > MAX_ID || typeof level !== "number" ||
			!Number.isInteger( level ) || level < 0 || level > MAX_MASTERY_LEVEL || levels.some( other =>
				other.id === id
			)
		) throw Error( "Invalid reset scroll mastery" );
		levels.push( { id, level } );
	}
	return { kind: value.kind, skills: skills as number[], masteries: levels };
}

/*
================
resetScrollBindings

The learned skills and quick slots after a skill reset: the server's list,
and every slot that named a skill no longer on it emptied. The server has
emptied the same slots in the saved character, so nothing is sent.
================
*/
export function resetScrollBindings(
	bindings: { readonly skills: readonly number[]; readonly quickSlots: readonly QuickSlot[]; },
	done: ResetScrollDone
) {
	const held = new Set( done.skills );
	return {
		skills: [ ...done.skills ],
		quickSlots: bindings.quickSlots.map( slot =>
			slot.kind === QUICK_SLOT_SKILL && !held.has( slot.payload ) ? { ...slot, kind: 0, payload: 0 } : slot
		)
	};
}

/*
================
resetScrollMasteries

The mastery rows with the levels the server told. A row it did not name
keeps its level.
================
*/
export function resetScrollMasteries<Row extends { readonly id: number; readonly level: number; }>(
	masteries: readonly Row[],
	done: ResetScrollDone
): Row[] {
	const levels = new Map( done.masteries.map( row => [ row.id, row.level ] ) );
	return masteries.map( row => levels.has( row.id ) ? { ...row, level: levels.get( row.id )! } : row );
}
