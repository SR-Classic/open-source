/*
===========================================================================

reset-scroll-watch.ts - act once on every reset scroll the worker reports

Port-only, not native (server SRO_SR_CLASSIC_RESET_SCROLLS). The worker
publishes the last reset the server committed, with a sequence that moves
with every reset (foundation/gameplay/reset-scroll.ts). The window owners
must act on it exactly once and before anything spends the returned
points: the point ticks are cleared (auto-points.ts), and after a skill
reset the Ingame Macro's lists forget their skills.

This owner only remembers which reset was last acted on; ui.ts asks it
every frame, ahead of the point ticks' own step, and does the clearing.

===========================================================================
*/
import type { ResetScrollKind, ResetScrollMark } from "@/engine/foundation/gameplay/reset-scroll";

/*
================
createResetScrollWatch
================
*/
export function createResetScrollWatch() {
	// The sequence of the reset last acted on; 0 outside a world.
	let seen = 0;

	return {
		/*
		================
		take

		The kind of a reset not acted on yet, or null. mark is what the
		worker publishes while in the world and undefined otherwise; leaving
		the world forgets the sequence, since the next world counts anew.
		================
		*/
		take( mark: ResetScrollMark | undefined ): ResetScrollKind | null {
			if ( !mark ) {
				seen = 0;
				return null;
			}
			if ( mark.sequence === seen ) return null;
			seen = mark.sequence;
			return mark.kind;
		}
	};
}
