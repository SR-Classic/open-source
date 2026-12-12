/*
===========================================================================

pvp-rank.ts - the player's PvP rank (port-only 0x3FE8, not native)

When the operator enables it (SRO_SR_CLASSIC_PVP_RANK), the shard tells a
player his PvP standing when he enters the world and whenever it changes,
and with a payment also the gain: how much, for what, and at which object
to show it. This owner decodes the frame, keeps the latest standing and
the last few gains for the HUD, and numbers the gains itself: the shard's
own numbers restart with the shard, the HUD must show each gain once.
Nothing arrives when the setting is off.

Body: JSON {version, startLevel, unlocked, rank, ranks, name, skill, xp,
into, need, gain: {id, target, xp, kind}}; every field but version,
startLevel and unlocked may be absent.

===========================================================================
*/
import type { WireFrame } from "@/engine/contracts/network";
import type { PvpRankGain, PvpRankGainKind, PvpRankState } from "@/engine/contracts/pvp-rank";

export const OP_PVP_RANK = 0x3fe8;
const VERSION = 1;
// The gains kept for the HUD; an area kill can pay several in one tick.
const MAX_GAINS = 8;
const MAX_RANK = 99;
const MAX_NAME = 32;
const KINDS: readonly PvpRankGainKind[] = [
	"KILL",
	"ASSIST",
	"PARTY",
	"VEHICLE",
	"TRANSPORT",
	"WIN",
	"FLAG",
	"POINT"
];

/*
================
count

A whole number from 0 to max, 0 when absent; anything else is a protocol
error.
================
*/
function count( value: unknown, max: number, what: string ): number {
	if ( value === undefined ) return 0;
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > max ) {
		throw new Error( "Invalid PvP rank " + what );
	}
	return value;
}

/*
================
decodePvpRank

The 0x3FE8 body as a standing without gains, and its gain when it carries
one. A malformed body is a protocol error, never a partial standing.
================
*/
export function decodePvpRank(
	payload: Uint8Array
): { state: Omit<PvpRankState, "gains" | "rankUps">; gain: Omit<PvpRankGain, "sequence"> | null; } {
	let body: Record<string, unknown>;
	try {
		body = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) );
	} catch {
		throw new Error( "Malformed PvP rank state" );
	}
	if ( !body || typeof body !== "object" || body.version !== VERSION || typeof body.unlocked !== "boolean" ) {
		throw new Error( "Invalid PvP rank state" );
	}
	const name = body.name ?? "";
	if ( typeof name !== "string" || [ ...name ].length > MAX_NAME ) throw new Error( "Invalid PvP rank name" );
	const state = {
		startLevel: count( body.startLevel, 255, "start level" ),
		unlocked: body.unlocked,
		rank: count( body.rank, MAX_RANK, "rank" ),
		ranks: count( body.ranks, MAX_RANK, "rank count" ),
		name,
		skill: count( body.skill, 0x7fffffff, "skill" ),
		xp: count( body.xp, Number.MAX_SAFE_INTEGER, "xp" ),
		into: count( body.into, Number.MAX_SAFE_INTEGER, "progress" ),
		need: count( body.need, Number.MAX_SAFE_INTEGER, "step" )
	};
	if ( body.gain === undefined ) return { state, gain: null };
	const raw = body.gain as Record<string, unknown> | null;
	if ( !raw || typeof raw !== "object" || !KINDS.includes( raw.kind as PvpRankGainKind ) ) {
		throw new Error( "Invalid PvP rank gain" );
	}
	return {
		state,
		gain: {
			target: count( raw.target, 0xffffffff, "gain target" ),
			xp: count( raw.xp, Number.MAX_SAFE_INTEGER, "gain" ),
			kind: raw.kind as PvpRankGainKind
		}
	};
}

/*
================
createPvpRank
================
*/
export function createPvpRank() {
	let standing: PvpRankState | null = null;
	// Never reset: the HUD shows a gain when its number rises, so a sequence
	// restarting after a new login would hide every later gain.
	let sequence = 0;
	// Never reset either, for the same reason.
	let rankUps = 0;
	return {
		/*
		================
		receive

		Consumes a PvP rank frame; null for any other opcode. rankUp says that
		this frame's gain lifted the player onto a higher rank: only a gain
		does, so the standing told at entry or at the start level never counts.
		================
		*/
		receive( frame: WireFrame ): { rankUp: boolean; } | null {
			if ( frame.opcode !== OP_PVP_RANK ) return null;
			const { state, gain } = decodePvpRank( frame.payload );
			const gains = gain ?
				[ ...(standing?.gains ?? []), { ...gain, sequence: ++sequence } ].slice( -MAX_GAINS ) :
				standing?.gains ?? [];
			const rankUp = !!gain && !!standing?.unlocked && state.unlocked && state.rank > standing.rank;
			if ( rankUp ) rankUps++;
			standing = { ...state, gains, rankUps };
			return { rankUp };
		},
		state: () => standing,
		/*
		================
		clear

		Drops the standing with the session but keeps the sequence (see above).
		================
		*/
		clear() {
			standing = null;
		}
	};
}
