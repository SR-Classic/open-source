/*
===========================================================================

permission.ts - the Ingame Macro asks the shard before it starts

Port-only, not native (server game/ingamemacro/wire.go,
SRO_SR_CLASSIC_INGAME_MACRO). Two frames of the shard's own:

	0x7FE7 C->S  u8 word: 1 the player asks to start his macro,
	             0 his macro ended
	0x3FE7 S->C  JSON { version: 1, running, reason }

The shard decides where a macro may run. A start is only asked for here;
the macro starts when the shard answers with running true, and not at all
when the answer is a no or does not come. While a macro runs the shard may
send running false on its own (the player left the allowed ground, put on
a job suit): the macro then ends. The reason of a no is kept as a notice
for the macro's window until the player asks again.

A malformed body is a protocol error.

===========================================================================
*/
import type { WireFrame } from "@/engine/contracts/network";
import type { IngameMacroSettings } from "@/engine/contracts/ingame-macro";

export const OP_INGAME_MACRO_REQUEST = 0x7fe7;
export const OP_INGAME_MACRO_STATE = 0x3fe7;

const REQUEST_STOP = 0;
const REQUEST_START = 1;
const STATE_VERSION = 1;
// The shard's reasons are a sentence; this is far more than one.
const MAX_BODY_BYTES = 1024;
const MAX_REASON_CHARS = 200;
// An answer that does not come within this time is no answer: a start
// asked for then is forgotten, so a late yes starts nothing.
export const INGAME_MACRO_ANSWER_MS = 5000;

/*
================
IngameMacroVerdict

What a 0x3FE7 frame means for the macro: start it with the settings the
player asked with, stop the running one, or nothing (a late or unasked
yes).
================
*/
export type IngameMacroVerdict =
	| { readonly kind: "start"; readonly settings: IngameMacroSettings; }
	| { readonly kind: "stop"; }
	| { readonly kind: "none"; };

/*
================
createIngameMacroPermission
================
*/
export function createIngameMacroPermission() {
	// asked: the settings of a start that waits for its answer, and when it
	// was asked for; null while none waits.
	let asked: { readonly settings: IngameMacroSettings; readonly at: number; } | null = null;
	// notice: why the shard said no last ("" none).
	let notice = "";

	return {
		/*
		================
		ask

		The request for a start with these settings. The last no is
		forgotten: the player is trying again.
		================
		*/
		ask( settings: IngameMacroSettings, now: number ): WireFrame {
			asked = { settings, at: now };
			notice = "";
			return { opcode: OP_INGAME_MACRO_REQUEST, payload: Uint8Array.of( REQUEST_START ) };
		},
		/*
		================
		ended

		The word that the macro ended, so the shard stops looking at its
		player. A start that still waits is forgotten.
		================
		*/
		ended(): WireFrame {
			asked = null;
			return { opcode: OP_INGAME_MACRO_REQUEST, payload: Uint8Array.of( REQUEST_STOP ) };
		},
		/*
		================
		receive

		The shard's 0x3FE7, or null for any other frame.
		================
		*/
		receive( frame: WireFrame, now: number ): IngameMacroVerdict | null {
			if ( frame.opcode !== OP_INGAME_MACRO_STATE ) return null;
			if ( frame.payload.byteLength > MAX_BODY_BYTES ) throw new Error( "Invalid ingame macro state" );
			let body: unknown;
			try {
				body = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( frame.payload ) );
			} catch {
				throw new Error( "Invalid ingame macro state" );
			}
			if ( !body || typeof body !== "object" || Array.isArray( body ) ) {
				throw new Error( "Invalid ingame macro state" );
			}
			const { version, running, reason } = body as Record<string, unknown>;
			if (
				version !== STATE_VERSION || typeof running !== "boolean" || typeof reason !== "string" ||
				reason.length > MAX_REASON_CHARS
			) throw new Error( "Invalid ingame macro state" );
			const waiting = asked;
			asked = null;
			if ( !running ) {
				notice = reason;
				return { kind: "stop" };
			}
			if ( !waiting || now - waiting.at > INGAME_MACRO_ANSWER_MS ) return { kind: "none" };
			return { kind: "start", settings: waiting.settings };
		},
		notice: () => notice,
		/*
		================
		clear

		Forgets everything: the session ended.
		================
		*/
		clear() {
			asked = null;
			notice = "";
		}
	};
}
