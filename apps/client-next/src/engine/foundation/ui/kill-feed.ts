/*
===========================================================================

kill-feed.ts - the wording, colours and timing of a Battleground match's feed

Port-only, not native (server SRO_SR_CLASSIC_KILL_FEED).
A team match of the Battleground lobby tells its players what happens in
it (contracts/classic-menu.ts, ClassicMenuFeedLine). This file is the pure
part of showing that: what a line reads, which of its words carry a team's
colour or mark the reader himself, how visible a line is at an age, and
which announcer call a line gives. The HUD owner
(runtime/ui/hud/kill-feed-hud.ts) keeps what was already called out and
draws the lines.

A line fades in, stays five seconds and fades out. The newest stands on
top and the older ones move down, a handful at most.

===========================================================================
*/
import type { ClassicMenuFeedLine } from "@/engine/contracts/classic-menu";

// A line's life: the fade in, the full show, and the fade out behind it.
export const KILL_FEED_IN_MS = 200;
export const KILL_FEED_SHOW_MS = 5000;
export const KILL_FEED_OUT_MS = 600;
// The lines shown at once.
export const KILL_FEED_LINES = 6;
// The feed's place and line pitch: the screen's left edge, under the
// player's own bars and buffs, above the chat.
export const KILL_FEED_LEFT = 14;
export const KILL_FEED_TOP = 210;
export const KILL_FEED_PITCH = 18;

// The announcer's calls, by the name of their sound file.
export const KILL_ANNOUNCEMENTS = [
	"firstblood",
	"doublekill",
	"triplekill",
	"multikill",
	"ultrakill",
	"godlike"
] as const;
export type KillAnnouncement = typeof KILL_ANNOUNCEMENTS[number];

// A multi-kill's word by its step (2 double ... 6 and more godlike).
const STEP_WORDS = [ "", "", "double kill", "triple kill", "multi kill", "ultra kill", "godlike" ] as const;
const GODLIKE_STEP = 6;

/*
================
KillFeedPart

A stretch of a line with one look: plain words, a name in its team's
colour (0 red, 1 blue), or the reader's own name.
================
*/
export interface KillFeedPart {
	readonly text: string;
	readonly look: "plain" | "red" | "blue" | "own";
}

/*
================
stepWord
================
*/
function stepWord( step: number ): string {
	return STEP_WORDS[Math.min( step, GODLIKE_STEP )] ?? "";
}

/*
================
killFeedParts

What a line reads, in parts. own is the reader's character name: his name
stands out wherever it appears.
================
*/
export function killFeedParts( line: ClassicMenuFeedLine, own: string ): KillFeedPart[] {
	const named = ( name: string, team: 0 | 1 ): KillFeedPart => ({
		text: name,
		look: name === own ? "own" : team === 0 ? "red" : "blue"
	});
	const plain = ( text: string ): KillFeedPart => ({ text, look: "plain" });
	const actor = named( line.actor, line.actorTeam );
	switch ( line.kind ) {
		case "kill": {
			const notes = [ line.first ? "first blood" : "", line.step >= 2 ? stepWord( line.step ) : "" ].filter(
				Boolean
			);
			return [
				actor,
				plain( " killed " ),
				named( line.target, line.targetTeam ),
				...(notes.length ? [ plain( " (" + notes.join( ", " ) + ")" ) ] : [])
			];
		}
		case "streak":
			return [ actor, plain( " is on a " + line.streak + " kill streak" ) ];
		case "flagPickup":
			return [ actor, plain( " picked up the flag" ) ];
		case "flagDrop":
			return [ actor, plain( " dropped the flag" ) ];
		case "flagCapture":
			return [ actor, plain( " captured the flag" ) ];
		case "point":
			return [ actor, plain( " conquered " + line.place ) ];
	}
}

/*
================
killFeedAlpha

How visible a line of this age is, 0 to 1: rising over the fade in, full
for the show, falling over the fade out, and 0 before and after.
================
*/
export function killFeedAlpha( ageMs: number ): number {
	if ( ageMs < 0 || ageMs >= KILL_FEED_IN_MS + KILL_FEED_SHOW_MS + KILL_FEED_OUT_MS ) return 0;
	if ( ageMs < KILL_FEED_IN_MS ) return ageMs / KILL_FEED_IN_MS;
	if ( ageMs < KILL_FEED_IN_MS + KILL_FEED_SHOW_MS ) return 1;
	return 1 - (ageMs - KILL_FEED_IN_MS - KILL_FEED_SHOW_MS) / KILL_FEED_OUT_MS;
}

/*
================
killFeedAnnouncement

The announcer's call for a line, or null: a multi-kill's step, else the
match's first kill.
================
*/
export function killFeedAnnouncement( line: ClassicMenuFeedLine ): KillAnnouncement | null {
	if ( line.kind !== "kill" ) return null;
	if ( line.step >= 2 ) return KILL_ANNOUNCEMENTS[Math.min( line.step, GODLIKE_STEP ) - 1] ?? null;
	return line.first ? "firstblood" : null;
}
