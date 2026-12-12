/*
===========================================================================

tower.ts - the Tower of Death's lane: the state of the player's climb, his word at a rest

Port-only, not native (server game/tower/wire.go, SRO_SR_CLASSIC_TOWER).
One frame, server to client, JSON, and one request:

	0x3FE5  { version: 1, floor, passed, kills, secured, remainingMs,
	          countdownMs, breakMs, boss, hpPercent, reward, best, result,
	          id, closeMs, rewards: [ { name, count, plus, where,
	          refObjId, typeFlags, body } ] }
	0x7FE5  u8 choice: 1 goes on from a rest, 2 leaves at it

The server sends it on every change of the climb and once a second. The
times are what is left on the server's clock; this lane turns them into
moments on the worker's clock, so the display counts down between two
frames without asking. A state with a result is the last of its climb: the
server sends it again every second while its window stays, because the
teleport home clears this lane, and it is kept only that long.

The items a secured floor pays come with the state of a rest and of the
floor after it, not with every state: this lane keeps them while the
secured floor stays the same. A climb is entered from the lobby's
card; on this lane the client sends only the player's choice at a rest,
and only while the published climb rests.

A malformed body is a protocol error.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { WireFrame } from "@/engine/contracts/network";
import { decodeRewardLines, type RewardItemPreview } from "@/engine/foundation/gameplay/reward-lines";
import type { TowerChoice, TowerResult, TowerState } from "@/engine/contracts/tower";

export const OP_TOWER_STATE = 0x3fe5;
export const OP_TOWER_CHOICE = 0x7fe5;

const STATE_VERSION = 1;
// The server's own bounds (game/tower/tower.go), with room to spare.
const MAX_BODY_BYTES = 262144;
const MAX_TEXT = 96;
const MAX_ID = Number.MAX_SAFE_INTEGER;
const MAX_FLOOR = 100000;
const MAX_KILLS = 100000000;
const MAX_PERCENT = 100000000;
const MAX_MS = 86400000;
// A running state the server did not repeat for this long is gone.
const STALE_MS = 5000;
// How long the last state of a climb stays to be read when the server
// does not say (closeMs).
const RESULT_MS = 8000;

const RESULTS: readonly TowerResult[] = [ "", "DEATH", "TIME", "TOP", "LEFT" ];

/*
================
text

One text of the body inside its bound; absent is "".
================
*/
function text( value: unknown ): string {
	if ( value === undefined ) return "";
	if ( typeof value !== "string" || new TextEncoder().encode( value ).length > MAX_TEXT ) {
		throw new Error( "Invalid tower state" );
	}
	return value;
}

/*
================
count

One whole number of the body inside its bound.
================
*/
function count( value: unknown, limit: number ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > limit ) {
		throw new Error( "Invalid tower state" );
	}
	return value;
}

/*
================
decodeTowerState

The state of a 0x3FE5 body. The times are still the server's numbers here;
the caller turns them into moments on the worker's clock. preview turns a
paid item's row into the item the inventory draws; without it a result
carries the names only.
================
*/
export function decodeTowerState(
	payload: Uint8Array,
	preview?: RewardItemPreview
): Omit<TowerState, "sequence" | "fightAt" | "endsAt" | "restEndsAt" | "closesAt" | "expiresAt"> & {
	readonly remainingMs: number;
	readonly countdownMs: number;
	readonly breakMs: number;
	readonly closeMs: number;
	readonly rewardsSent: boolean;
} {
	if ( payload.length > MAX_BODY_BYTES ) throw new Error( "Tower state exceeds its limit" );
	const body: unknown = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) );
	if ( !body || typeof body !== "object" ) throw new Error( "Invalid tower state" );
	const cells = body as Record<string, unknown>, result = (cells.result ?? "") as TowerResult;
	if ( cells.version !== STATE_VERSION || !RESULTS.includes( result ) ) throw new Error( "Invalid tower state" );
	const floor = count( cells.floor, MAX_FLOOR ), hpPercent = count( cells.hpPercent, MAX_PERCENT );
	if ( floor < 1 || hpPercent < 1 ) throw new Error( "Invalid tower state" );
	if ( cells.boss !== undefined && typeof cells.boss !== "boolean" ) throw new Error( "Invalid tower state" );
	return {
		floor,
		passed: count( cells.passed, MAX_FLOOR ),
		kills: count( cells.kills, MAX_KILLS ),
		secured: count( cells.secured, MAX_FLOOR ),
		hpPercent,
		remainingMs: count( cells.remainingMs, MAX_MS ),
		countdownMs: count( cells.countdownMs ?? 0, MAX_MS ),
		breakMs: count( cells.breakMs ?? 0, MAX_MS ),
		boss: cells.boss === true,
		reward: text( cells.reward ),
		best: count( cells.best ?? 0, MAX_FLOOR ),
		id: count( cells.id ?? 0, MAX_ID ),
		closeMs: count( cells.closeMs ?? 0, MAX_MS ),
		rewards: decodeRewardLines( cells.rewards, preview, "tower state" ),
		rewardsSent: cells.rewards !== undefined,
		result
	};
}

/*
================
presentTower

The climb as the snapshot carries it: every paid item with its name,
picture and tooltip from the references the inventory knows now, which may
have arrived after the result did. A state without items is returned as it
is.
================
*/
export function presentTower( state: TowerState, present: ( item: InventoryItem ) => InventoryItem ): TowerState {
	if ( !state.rewards.some( line => line.item ) ) return state;
	return {
		...state,
		rewards: state.rewards.map( line => line.item ? { ...line, item: present( line.item ) } : line )
	};
}

/*
================
createTower
================
*/
export function createTower() {
	let state: TowerState | null = null;
	let sequence = 0;
	return {
		/*
		================
		receive

		Consumes a climb's state; false for any other opcode. now is the
		worker's clock, which the floor's clock is counted from; preview is
		the inventory's way from a preview row to an item.
		================
		*/
		receive( frame: WireFrame, now: number, preview?: RewardItemPreview ): boolean {
			if ( frame.opcode !== OP_TOWER_STATE ) return false;
			const { remainingMs, countdownMs, breakMs, closeMs, rewardsSent, ...climb } = decodeTowerState(
				frame.payload,
				preview
			);
			// A running state without items keeps those of the secured floor.
			const kept = !rewardsSent && !climb.result && state && !state.result && state.secured === climb.secured ?
				state.rewards :
				climb.rewards;
			// A result the server sends again lives until its next sending is
			// overdue or its window's time is over, whichever is first.
			const resultMs = closeMs > 0 ? Math.min( STALE_MS, closeMs ) : RESULT_MS;
			state = {
				...climb,
				rewards: kept,
				fightAt: now + countdownMs,
				endsAt: now + countdownMs + remainingMs,
				restEndsAt: breakMs > 0 ? now + breakMs : 0,
				closesAt: now + closeMs,
				expiresAt: now + (climb.result ? resultMs : STALE_MS),
				sequence: ++sequence
			};
			return true;
		},
		state: () => state,
		/*
		================
		choice

		The frame of the player's word at a rest, or null when the published
		climb does not rest: the server would drop it.
		================
		*/
		choice( choice: TowerChoice ): WireFrame | null {
			if ( !state || state.result || !state.restEndsAt ) return null;
			return { opcode: OP_TOWER_CHOICE, payload: Uint8Array.of( choice ) };
		},
		/*
		================
		clear
		================
		*/
		clear() {
			state = null;
		}
	};
}
