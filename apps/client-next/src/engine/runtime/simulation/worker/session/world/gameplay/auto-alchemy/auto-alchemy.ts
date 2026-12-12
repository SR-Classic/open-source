/*
===========================================================================

auto-alchemy.ts - Auto Alchemy's two frames and what the client knows of it

Port-only, not native (server game/autoalchemy, SRO_SR_CLASSIC_AUTO_ALCHEMY).

	0x7FF4 C->S  u8 operation
	             1 options: u8 slot
	             2 start:   u8 confirmed, u8 count, then per task u8 slot,
	                        u32 reference id, u8 plus, the plus from which
	                        the powder, the lucky, steady, astral and
	                        immortal stone are used (u8 each, 0xFF never),
	                        u8 n, n x (u8 stat, u8 value), u8 m, m x (u16
	                        option, u16 value)
	             3 stop
	0x3FF4 S->C  JSON { v: 1, k: "state" | "item" | "ask", ... }

The first "state" comes with the world entry and says that the shard has
Auto Alchemy; before it nothing is published and nothing is sent. The
fuses themselves come as the alchemy's own answers (inventory.ts); the
"state" that begins one names its slots (the item, then its materials),
and the one after its answer names none, so the bag sees and hears each
fuse as one by hand. A malformed body is a protocol error.

===========================================================================
*/
import type {
	AutoAlchemyCommand,
	AutoAlchemyHelp,
	AutoAlchemyOptions,
	AutoAlchemyState,
	AutoAlchemyTask
} from "@/engine/contracts/auto-alchemy";
import type { WireFrame } from "@/engine/contracts/network";

export const OP_AUTO_ALCHEMY_REQUEST = 0x7ff4;
export const OP_AUTO_ALCHEMY_STATE = 0x3ff4;

const REQUEST_OPTIONS = 1;
const REQUEST_START = 2;
const REQUEST_STOP = 3;
const VERSION = 1;
const MAX_BODY_BYTES = 8192;
const NEVER = 0xff;
// The order the wire names the helps in.
const HELPS: readonly AutoAlchemyHelp[] = [ "powder", "luck", "steady", "astral", "immortal" ];
// The server's own bounds on a list.
const MAX_TASKS = 10;
const MAX_STATS = 8;
const MAX_BLUES = 16;
// A fuse's item and its materials: an elixir or a stone and four helps.
const MAX_FUSE_SLOTS = 6;
// An item's codename-like option name, and how many values one can have.
const OPTION_NAME = /^MATTR_[A-Z_]{1,40}$/;
const MAX_VALUES = 16;

/*
================
whole

A whole number from 0 to max, or a protocol error.
================
*/
function whole( value: unknown, max: number ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > max ) {
		throw new Error( "Invalid auto alchemy number" );
	}
	return value;
}

/*
================
list

An array of at most max members, or a protocol error.
================
*/
function list( value: unknown, max: number ): readonly unknown[] {
	if ( !Array.isArray( value ) || value.length > max ) throw new Error( "Invalid auto alchemy list" );
	return value;
}

/*
================
record
================
*/
function record( value: unknown ): Record<string, unknown> {
	if ( !value || typeof value !== "object" || Array.isArray( value ) ) throw new Error( "Invalid auto alchemy body" );
	return value as Record<string, unknown>;
}

/*
================
decodeOptions
================
*/
function decodeOptions( body: Record<string, unknown> ): AutoAlchemyOptions {
	if ( typeof body.ok !== "boolean" ) throw new Error( "Invalid auto alchemy options" );
	return {
		slot: whole( body.slot, 0xff ),
		refObjId: whole( body.ref, 0xffffffff ),
		ok: body.ok,
		plus: whole( body.plus, 0xff ),
		helps: list( body.helps, HELPS.length ).map( name => {
			const help = HELPS.find( row => row === name );
			if ( !help ) throw new Error( "Invalid auto alchemy help" );
			return help;
		} ),
		stats: list( body.stats, MAX_STATS ).map( value => whole( value, MAX_STATS ) ),
		blues: list( body.blues, MAX_BLUES ).map( value => {
			const row = record( value );
			if ( typeof row.name !== "string" || !OPTION_NAME.test( row.name ) ) {
				throw new Error( "Invalid auto alchemy option" );
			}
			return {
				id: whole( row.id, 0xffff ),
				name: row.name,
				now: whole( row.now, 0xffffffff ),
				values: list( row.values, MAX_VALUES ).map( amount => whole( amount, 0xffff ) )
			};
		} )
	};
}

/*
================
encodeStart

The start request. A list the server would refuse as malformed is never
sent.
================
*/
function encodeStart( tasks: readonly AutoAlchemyTask[], confirmed: boolean ): WireFrame | null {
	if (
		!tasks.length || tasks.length > MAX_TASKS ||
		tasks.some( task => task.stats.length > MAX_STATS || task.blues.length > MAX_BLUES )
	) return null;
	const bytes: number[] = [ REQUEST_START, confirmed ? 1 : 0, tasks.length ];
	const u16 = ( value: number ) => bytes.push( value & 0xff, value >>> 8 & 0xff );
	for ( const task of tasks ) {
		bytes.push( task.slot );
		u16( task.refObjId & 0xffff );
		u16( task.refObjId >>> 16 );
		bytes.push( task.plus, ...HELPS.map( help => task.helps[help] ?? NEVER ) );
		bytes.push( task.stats.length );
		for ( const stat of task.stats ) bytes.push( stat.index, stat.value );
		bytes.push( task.blues.length );
		for ( const blue of task.blues ) {
			u16( blue.id );
			u16( blue.value );
		}
	}
	return { opcode: OP_AUTO_ALCHEMY_REQUEST, payload: Uint8Array.from( bytes ) };
}

/*
================
AutoAlchemyFuse

A fuse of the list began (slots: the item, then its materials) or is over
(no slots).
================
*/
export interface AutoAlchemyFuse {
	readonly slots: readonly number[];
}

/*
================
createAutoAlchemy
================
*/
export function createAutoAlchemy() {
	let state: AutoAlchemyState | null = null;
	// The fuse begun or ended by the last state, until it is taken.
	let fuse: AutoAlchemyFuse | null = null;

	return {
		state: () => state,
		/*
		================
		clear

		World leave: another shard or character tells its own.
		================
		*/
		clear() {
			state = null;
			fuse = null;
		},
		/*
		================
		takeFuse

		The fuse the last state began or ended, once.
		================
		*/
		takeFuse(): AutoAlchemyFuse | null {
			const taken = fuse;
			fuse = null;
			return taken;
		},
		/*
		================
		request

		The frame for a word of the window, or null when the shard has no
		Auto Alchemy or the word is none to send.
		================
		*/
		request( command: AutoAlchemyCommand ): WireFrame | null {
			if ( !state ) return null;
			if ( command.operation === "start" ) return encodeStart( command.tasks, command.confirmed );
			if ( command.operation === "stop" ) {
				return { opcode: OP_AUTO_ALCHEMY_REQUEST, payload: Uint8Array.of( REQUEST_STOP ) };
			}
			return { opcode: OP_AUTO_ALCHEMY_REQUEST, payload: Uint8Array.of( REQUEST_OPTIONS, command.slot & 0xff ) };
		},
		/*
		================
		receive

		True when the frame was the server's 0x3FF4.
		================
		*/
		receive( frame: WireFrame, now: number ): boolean {
			if ( frame.opcode !== OP_AUTO_ALCHEMY_STATE ) return false;
			if ( frame.payload.byteLength > MAX_BODY_BYTES ) throw new Error( "Invalid auto alchemy body" );
			let parsed: unknown;
			try {
				parsed = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( frame.payload ) );
			} catch {
				throw new Error( "Invalid auto alchemy body" );
			}
			const body = record( parsed );
			if ( body.v !== VERSION ) throw new Error( "Invalid auto alchemy version" );
			if ( body.k === "state" ) {
				if (
					typeof body.running !== "boolean" || typeof body.charging !== "boolean" ||
					typeof body.stopping !== "boolean"
				) {
					throw new Error( "Invalid auto alchemy state" );
				}
				const holdMs = whole( body.hold, 0xffff ),
					charging = body.running && body.charging,
					slots = body.slots === null || body.slots === undefined ?
						[] :
						list( body.slots, MAX_FUSE_SLOTS ).map( value => whole( value, 0xff ) );
				if ( charging && !slots.length ) throw new Error( "Invalid auto alchemy fuse" );
				if ( charging && !state?.charging ) fuse = { slots };
				else if ( !charging && state?.charging ) fuse = { slots: [] };
				state = {
					endsAt: now + whole( body.left, Number.MAX_SAFE_INTEGER ),
					running: body.running,
					at: whole( body.at, MAX_TASKS ),
					tries: whole( body.tries, Number.MAX_SAFE_INTEGER ),
					status: list( body.status, MAX_TASKS ).map( value => whole( value, 0xff ) ),
					holdMs,
					turnAt: charging ? now - Math.min( whole( body.elapsed, Number.MAX_SAFE_INTEGER ), holdMs ) : now,
					charging,
					cancelMs: whole( body.cancel, 0xffff ),
					stopping: body.stopping,
					options: state?.options ?? null,
					asks: state?.asks ?? 0
				};
				return true;
			}
			// The other two answer a request, which nothing sends before a state.
			if ( !state ) return true;
			if ( body.k === "item" ) state = { ...state, options: decodeOptions( body ) };
			else if ( body.k === "ask" ) state = { ...state, asks: state.asks + 1 };
			else throw new Error( "Invalid auto alchemy kind" );
			return true;
		}
	};
}
