/*
===========================================================================

kill-feed-hud.ts - the Battleground match's feed on the screen

Port-only, not native (server SRO_SR_CLASSIC_KILL_FEED). Owns what the
pure model (foundation/ui/kill-feed.ts) cannot: which lines were already
called out by the announcer, and the drawing. The lines stand at the
screen's left edge without a box, plain text over a light shadow, the
newest on top.

Nothing here runs while no line is alive: ui.ts asks alive() and
redraws only then.

===========================================================================
*/
import type { ClassicMenuFeedLine } from "@/engine/contracts/classic-menu";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import type { ClassicMenuKit } from "@/engine/foundation/ui/classic-menu-layout";
import {
	KILL_FEED_IN_MS,
	KILL_FEED_LEFT,
	KILL_FEED_LINES,
	KILL_FEED_OUT_MS,
	KILL_FEED_PITCH,
	KILL_FEED_SHOW_MS,
	KILL_FEED_TOP,
	type KillAnnouncement,
	type KillFeedPart,
	killFeedAlpha,
	killFeedAnnouncement,
	killFeedParts
} from "@/engine/foundation/ui/kill-feed";

// A call is made for a line that just arrived, not for one found waiting
// (a world entered into a running match).
const ANNOUNCE_FRESH_MS = 2000;
const LINE_LIFE_MS = KILL_FEED_IN_MS + KILL_FEED_SHOW_MS + KILL_FEED_OUT_MS;
const SHADOW_ALPHA = 0.75;
const LINE_HEIGHT = 16;

/*
================
lookColor

A part's colour at an alpha: the two teams' colours as the board uses
them, the reader's own name in gold, and near-white for the plain words.
================
*/
function lookColor( look: KillFeedPart["look"], alpha: number ): UiQuad["color"] {
	if ( look === "red" ) return [ 1, 0.42, 0.38, alpha ];
	if ( look === "blue" ) return [ 0.45, 0.68, 1, alpha ];
	if ( look === "own" ) return [ 1, 0.86, 0.35, alpha ];
	return [ 0.93, 0.93, 0.93, alpha ];
}

/*
================
createKillFeedHud
================
*/
export function createKillFeedHud() {
	// The newest line whose announcer call was decided.
	let called = 0;

	return {
		/*
		================
		calls

		The announcer's calls of the lines that came since the last look, in
		order. A line found old is passed over, and so is every line while
		the player wants no calls; either way it is not called later.
		================
		*/
		calls( feed: readonly ClassicMenuFeedLine[] | undefined, now: number, wanted: boolean ): KillAnnouncement[] {
			const out: KillAnnouncement[] = [];
			for ( const line of feed ?? [] ) {
				if ( line.sequence <= called ) continue;
				called = line.sequence;
				const call = wanted && now - line.at < ANNOUNCE_FRESH_MS ? killFeedAnnouncement( line ) : null;
				if ( call ) out.push( call );
			}
			return out;
		},
		/*
		================
		alive

		Whether a line is still on the screen: the owner redraws while one is.
		================
		*/
		alive( feed: readonly ClassicMenuFeedLine[] | undefined, now: number ): boolean {
			return !!feed?.some( line => now - line.at < LINE_LIFE_MS );
		},
		/*
		================
		paint

		The lines that are alive, the newest on top. own is the reader's name.
		================
		*/
		paint( kit: ClassicMenuKit, feed: readonly ClassicMenuFeedLine[], own: string ) {
			let row = 0;
			for ( let index = feed.length - 1; index >= 0 && row < KILL_FEED_LINES; index-- ) {
				const line = feed[index]!, alpha = killFeedAlpha( kit.now - line.at );
				if ( alpha <= 0 ) continue;
				const y = KILL_FEED_TOP + row * KILL_FEED_PITCH;
				let x = KILL_FEED_LEFT;
				for ( const part of killFeedParts( line, own ) ) {
					const width = kit.measure( part.text ), rect: UiRect = [ x, y, width + 2, LINE_HEIGHT ];
					// A light shadow keeps the words readable on any ground.
					kit.quads.push(
						...kit.textQuads(
							part.text,
							[ x + 1, y + 1, width + 2, LINE_HEIGHT ],
							kit.full,
							[ 0, 0, 0, alpha * SHADOW_ALPHA ],
							{ vAlign: 1 }
						),
						...kit.textQuads( part.text, rect, kit.full, lookColor( part.look, alpha ), { vAlign: 1 } )
					);
					x += width;
				}
				row++;
			}
		}
	};
}
