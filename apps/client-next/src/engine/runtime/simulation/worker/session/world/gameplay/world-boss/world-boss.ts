/*
===========================================================================

world-boss.ts - the world bosses' lane: their places on the map, the reward of a kill

Port-only, not native (server game/worldboss/wire.go,
SRO_SR_CLASSIC_WORLD_BOSS). One frame, server to client, JSON:

	0x3FE6  { version: 1, marks: [ { event, region, x, z, label, alive } ],
	          result: { id, title, closeMs, exp, sp, rewards: [ { name,
	          count, plus, where, refObjId, typeFlags, body } ] } }

The marks come at login and whenever a boss comes or goes; every frame
carries all of them and replaces the ones before. They are NOT cleared
when the player changes worlds: the server sends them at login only, as it
does the shard's menu. A result comes once, to the player who earned a
kill, and is kept until its window's time is over; a frame without one
leaves a kept result alone.

A malformed body is a protocol error.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { WireFrame } from "@/engine/contracts/network";
import type { WorldBossEvent, WorldBossMark, WorldBossResult, WorldBossState } from "@/engine/contracts/world-boss";
import { decodeRewardLines, type RewardItemPreview } from "@/engine/foundation/gameplay/reward-lines";

export const OP_WORLD_BOSS_STATE = 0x3fe6;

const STATE_VERSION = 1;
const MAX_BODY_BYTES = 262144;
const MAX_MARKS = 64;
const MAX_TEXT = 96;
const MAX_REGION = 0x7fff;
const REGION_UNITS = 1920;
const MAX_POINTS = 2000000000;
const MAX_MS = 86400000;
const EVENTS: readonly WorldBossEvent[] = [ "DAILY", "WEEKLY" ];

/*
================
record

A JSON object of the body.
================
*/
function record( value: unknown ): Record<string, unknown> {
	if ( !value || typeof value !== "object" || Array.isArray( value ) ) throw new Error( "Invalid world boss state" );
	return value as Record<string, unknown>;
}

/*
================
text

One text of the body inside its bound.
================
*/
function text( value: unknown ): string {
	if ( typeof value !== "string" || new TextEncoder().encode( value ).length > MAX_TEXT ) {
		throw new Error( "Invalid world boss state" );
	}
	return value;
}

/*
================
whole

One whole number of the body inside its bound; absent is 0.
================
*/
function whole( value: unknown, limit: number ): number {
	if ( value === undefined ) return 0;
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > limit ) {
		throw new Error( "Invalid world boss state" );
	}
	return value;
}

/*
================
place

One coordinate inside a region.
================
*/
function place( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isFinite( value ) || value < 0 || value > REGION_UNITS ) {
		throw new Error( "Invalid world boss state" );
	}
	return value;
}

/*
================
decodeWorldBossState

The marks and, when the frame carries one, the result of a 0x3FE6 body.
The result's time is still the server's number here. preview turns a paid
item's row into the item the inventory draws.
================
*/
export function decodeWorldBossState(
	payload: Uint8Array,
	preview?: RewardItemPreview
): { marks: WorldBossMark[]; result?: Omit<WorldBossResult, "closesAt"> & { readonly closeMs: number; }; } {
	if ( payload.length > MAX_BODY_BYTES ) throw new Error( "World boss state exceeds its limit" );
	const body = record( JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( payload ) ) );
	if ( body.version !== STATE_VERSION || !Array.isArray( body.marks ) || body.marks.length > MAX_MARKS ) {
		throw new Error( "Invalid world boss state" );
	}
	const marks = body.marks.map( ( entry: unknown ): WorldBossMark => {
		const cells = record( entry ), event = cells.event as WorldBossEvent;
		if ( !EVENTS.includes( event ) || (cells.alive !== undefined && typeof cells.alive !== "boolean") ) {
			throw new Error( "Invalid world boss state" );
		}
		const regionId = whole( cells.region, MAX_REGION );
		if ( regionId < 1 ) throw new Error( "Invalid world boss state" );
		return {
			event,
			regionId,
			x: place( cells.x ),
			z: place( cells.z ),
			label: text( cells.label ),
			alive: cells.alive === true
		};
	} );
	if ( body.result === undefined ) return { marks };
	const cells = record( body.result ), id = whole( cells.id, Number.MAX_SAFE_INTEGER );
	if ( id < 1 ) throw new Error( "Invalid world boss state" );
	return {
		marks,
		result: {
			id,
			title: text( cells.title ),
			exp: whole( cells.exp, MAX_POINTS ),
			sp: whole( cells.sp, MAX_POINTS ),
			closeMs: whole( cells.closeMs, MAX_MS ),
			rewards: decodeRewardLines( cells.rewards, preview, "world boss state" )
		}
	};
}

/*
================
presentWorldBoss

The state as the snapshot carries it: every paid item with its name,
picture and tooltip from the references the inventory knows now. A result
stays in the state after its window's time; the display asks the time
(world-boss-layout.ts, worldBossResultOpen).
================
*/
export function presentWorldBoss(
	state: WorldBossState,
	present: ( item: InventoryItem ) => InventoryItem
): WorldBossState {
	const result = state.result;
	if ( !result?.rewards.some( line => line.item ) ) return state;
	return {
		marks: state.marks,
		result: {
			...result,
			rewards: result.rewards.map( line => line.item ? { ...line, item: present( line.item ) } : line )
		}
	};
}

/*
================
createWorldBoss
================
*/
export function createWorldBoss() {
	let state: WorldBossState | null = null;
	return {
		/*
		================
		receive

		Consumes the bosses' state; false for any other opcode. now is the
		worker's clock, which the result's window is counted from.
		================
		*/
		receive( frame: WireFrame, now: number, preview?: RewardItemPreview ): boolean {
			if ( frame.opcode !== OP_WORLD_BOSS_STATE ) return false;
			const { marks, result } = decodeWorldBossState( frame.payload, preview );
			const { closeMs, ...paid } = result ?? { closeMs: 0 };
			const kept = result ?
				{ ...(paid as Omit<WorldBossResult, "closesAt">), closesAt: now + closeMs } :
				state?.result;
			state = kept ? { marks, result: kept } : { marks };
			return true;
		},
		state: () => state,
		/*
		================
		clear

		The session is over.
		================
		*/
		clear() {
			state = null;
		}
	};
}
