/*
===========================================================================

pvp-rank.ts - how the PvP rank is drawn: the gain, the new rank, the hit marker, the character window's row

Port-only, not native (the shard's PvP rank, SRO_SR_CLASSIC_PVP_RANK). The
original game has neither. This file owns the
numbers and words of both drawings and nothing else: it holds no state and
draws nothing itself, so every rule here can be tested without a screen.

The gain is the "+100 XP" a kill pays. Its model is the kill
feedback of a modern shooter, fitted to this game: the line snaps in from
just below its place, bright for a moment, rests where the eye already
is, then lifts and fades. It stands beside the fallen opponent, between
his head and his belly, while he is on the screen, and near the middle of
the screen when he is not. Several gains at one opponent stand under each
other. A gain waits for the blow that earned it: the shard pays the moment
the kill is decided, the screen shows the blow land a little later.

A match bonus (a win, a flag, a point) belongs to no opponent and is always
shown near the middle. A new rank is told there too, larger and longer.

The hit marker is four short strokes around the place a struck player is
hit, as a shooter marks a hit: small and white for a hit, larger and red
for the kill. It is drawn only on a shard that runs the PvP rank.

The row in the character window is the rank's number and name over a bar
that fills toward the next rank; below the start level it says which
level unlocks the rank.

===========================================================================
*/
import type { PvpRankGain, PvpRankGainKind, PvpRankState } from "@/engine/contracts/pvp-rank";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";

// How long a gain is shown, and the three parts of that time.
export const PVP_RANK_GAIN_MS = 1700;
const GAIN_IN_MS = 140;
const GAIN_OUT_MS = 500;
// The gain starts this far below its place and leaves this far above it.
const GAIN_IN_DROP = 10;
const GAIN_OUT_LIFT = 18;

// A gain waits this long at most for its opponent to be shown falling.
export const PVP_RANK_GAIN_WAIT_MS = 1500;

// The UI's large and title faces (native_ui_font_atlas.py: 20 and 16
// pixels), in the atlas's bold style.
const FONT_LARGE = 4;
const FONT_TITLE = 2;
const FONT_BOLD = 2;

// A gain's box: wide enough for its longest line.
const GAIN_WIDTH = 320;
const GAIN_ROW = 24;
// Beside the opponent: the box starts this far right of his name's middle
// and this far under it (beside the character, between
// head and belly, not over the head). On a screen that does not show him
// it is centred at this share of the height.
const GAIN_BESIDE = 38;
const GAIN_UNDER_NAME = 26;
const GAIN_SCREEN_SHARE = 0.34;

const GOLD = [ 1, 0.84, 0.35, 1 ] as const;
const PALE = [ 0.82, 0.9, 1, 1 ] as const;
const SHADOW_ALPHA = 0.8;
// The dark rim of a line: the same text one pixel to each side.
const RIM = [ [ -1, 0 ], [ 1, 0 ], [ 0, -1 ], [ 0, 1 ] ] as const;

const KIND_WORDS = {
	KILL: "",
	ASSIST: " Assist",
	PARTY: " Assist Party",
	VEHICLE: " Vehicle",
	TRANSPORT: " Transport",
	WIN: " Victory",
	FLAG: " Flag",
	POINT: " Capture"
} as const;

// A new rank's show: longer than a gain, a little above where gains stand.
export const PVP_RANK_UP_MS = 2800;
const RANK_UP_SCREEN_SHARE = 0.24;
const RANK_UP_ROW = 28;
const RANK_UP_WORDS = "RANK UP";

// A hit marker's show, and how long a hit waits at most for its blow to be
// shown.
export const PVP_RANK_HIT_MS = 240;
export const PVP_RANK_KILL_MARK_MS = 520;
export const PVP_RANK_HIT_WAIT_MS = 900;
// The marker's middle under the opponent's name anchor: about his chest.
const HIT_UNDER_NAME = 64;
// A stroke starts this far from the middle, is this long and this thick;
// the marker opens by HIT_SPREAD while it fades.
const HIT_GAP = 5;
const HIT_LENGTH = 7;
const HIT_THICK = 2;
const KILL_GAP = 7;
const KILL_LENGTH = 11;
const KILL_THICK = 3;
const HIT_SPREAD = 4;
const HIT_WHITE = [ 1, 1, 1 ] as const;
const HIT_RED = [ 1, 0.22, 0.16 ] as const;

// The rank in the character window, in the pane's own pixels
// (ifplayerinfo_trijob2). The job's box is one picture, 364 x 96 at 0,260
// (chr_job_window.ddj), with the job EXP row's framed strip and its dark
// gauge well painted into it at rows 58 to 76; below that strip the pane
// has no room. With the PvP rank the picture is drawn in pieces instead
// (move the job rows up and give the rank a bar like
// the job's): its top, shortened, then the strip twice, then its bottom
// edge. The job's rows move up with the first strip, and the rank's row
// stands in the second, which is exactly where the job EXP row was, so it
// is drawn with that row's own controls and looks like it.
const JOB_ROW_PREFIX = "GDR_PI_JOB_";
const JOB_ICON_ID = 71;
const JOB_GAUGE_ID = 74;
// A job row whose top is at or below the first number moves up by the second.
const JOB_ROW_LIFTS = [ [ 318, 19 ], [ 290, 13 ], [ 265, 6 ] ] as const;
export const PVP_RANK_JOB_AREA_ID = 102;
export const PVP_RANK_JOB_AREA_SIZE = [ 364, 96 ] as const;
// The pieces of the box: the picture's first row, the row of the box it
// is drawn at, and how many rows.
export const PVP_RANK_JOB_AREA_PIECES = [ [ 0, 0, 39 ], [ 58, 39, 19 ], [ 58, 58, 19 ], [ 77, 77, 19 ] ] as const;
// The rank's picture, between the row's name and its gauge.
export const PVP_RANK_ROW_ICON = [ 118, 322, 14, 14 ] as const;
const ROW_NAME = "PvP Rank";

/*
================
pvpRankGainLabel

"+100 XP" for a kill; the other kinds say what they were paid for.
================
*/
export function pvpRankGainLabel( gain: Pick<PvpRankGain, "xp" | "kind"> ): string {
	return "+" + gain.xp + " XP" + KIND_WORDS[gain.kind];
}

/*
================
pvpRankGainMotion

Where a line of ageMs stands in a show of totalMs: lift is how far above
its place (negative while it snaps in from below), alpha its strength and
flash how much of its first brightness is left. Null once it is over.
================
*/
export function pvpRankGainMotion(
	ageMs: number,
	totalMs: number = PVP_RANK_GAIN_MS
): { lift: number; alpha: number; flash: number; } | null {
	if ( !(ageMs >= 0) || ageMs >= totalMs ) return null;
	if ( ageMs < GAIN_IN_MS ) {
		// Ease out: fast at first, settling into place.
		const t = ageMs / GAIN_IN_MS, eased = 1 - (1 - t) * (1 - t);
		return { lift: -GAIN_IN_DROP * (1 - eased), alpha: eased, flash: 1 - t };
	}
	const leaving = ageMs - (totalMs - GAIN_OUT_MS);
	if ( leaving <= 0 ) return { lift: 0, alpha: 1, flash: 0 };
	// Ease in: it lingers, then goes.
	const t = leaving / GAIN_OUT_MS;
	return { lift: GAIN_OUT_LIFT * t * t, alpha: 1 - t, flash: 0 };
}

/*
================
PvpRankGainText

One text of a gain for the UI to draw: the words, their box, colour and
face, and the object the box is measured from (the opponent's name
anchor); without an anchor the box is in screen pixels.
================
*/
export interface PvpRankGainText {
	readonly value: string;
	readonly rect: UiRect;
	readonly color: UiQuad["color"];
	readonly fontIndex: number;
	readonly fontStyle: number;
	// 0 starts the words at the box's left edge, 1 centres them.
	readonly hAlign: number;
	readonly anchor?: number;
}

/*
================
pvpRankGainTexts

The texts of one gain at ageMs, its dark rim first: row is its place among
the gains at the same opponent (0 on top), onScreen whether the opponent
is drawn, and w and h the screen's size. Empty once the gain is over.
================
*/
export function pvpRankGainTexts(
	gain: PvpRankGain,
	ageMs: number,
	row: number,
	onScreen: boolean,
	w: number,
	h: number
): PvpRankGainText[] {
	const motion = pvpRankGainMotion( ageMs );
	if ( !motion ) return [];
	const kill = gain.kind === "KILL", base = kill ? GOLD : PALE;
	// The first brightness: toward white, then the line's own colour.
	const mix = ( channel: number ) => channel + (1 - channel) * motion.flash;
	const color: UiQuad["color"] = [ mix( base[0] ), mix( base[1] ), mix( base[2] ), motion.alpha ];
	const top = row * GAIN_ROW - motion.lift;
	// A gain without an opponent (a match bonus) is never anchored.
	onScreen = onScreen && gain.target !== 0;
	const rect: UiRect = onScreen ?
		[ GAIN_BESIDE, GAIN_UNDER_NAME + top, GAIN_WIDTH, GAIN_ROW ] :
		[ Math.floor( (w - GAIN_WIDTH) / 2 ), Math.floor( h * GAIN_SCREEN_SHARE + top ), GAIN_WIDTH, GAIN_ROW ];
	const value = pvpRankGainLabel( gain ), fontIndex = kill ? FONT_LARGE : FONT_TITLE;
	const anchor = onScreen ? { anchor: gain.target } : {};
	const face = { fontIndex, fontStyle: FONT_BOLD, hAlign: onScreen ? 0 : 1 };
	return [
		...RIM.map( ( [dx, dy] ): PvpRankGainText => ({
			value,
			rect: [ rect[0] + dx, rect[1] + dy, rect[2], rect[3] ],
			color: [ 0, 0, 0, motion.alpha * SHADOW_ALPHA ],
			...face,
			...anchor
		}) ),
		{ value, rect, color, ...face, ...anchor }
	];
}

/*
================
pvpRankUpTexts

The texts of a new rank at ageMs, dark rims first: "RANK UP" and under it
the rank's number and name, centred in the upper part of a w x h screen.
Empty once the show is over.
================
*/
export function pvpRankUpTexts(
	rank: Pick<PvpRankState, "rank" | "name">,
	ageMs: number,
	w: number,
	h: number
): PvpRankGainText[] {
	const motion = pvpRankGainMotion( ageMs, PVP_RANK_UP_MS );
	if ( !motion ) return [];
	const mix = ( channel: number ) => channel + (1 - channel) * motion.flash;
	const left = Math.floor( (w - GAIN_WIDTH) / 2 ), top = Math.floor( h * RANK_UP_SCREEN_SHARE - motion.lift );
	const lines = [
		{ value: RANK_UP_WORDS, base: GOLD, fontIndex: FONT_LARGE, y: top },
		{ value: "Rank " + rank.rank + "  " + rank.name, base: PALE, fontIndex: FONT_TITLE, y: top + RANK_UP_ROW }
	];
	return lines.flatMap( ( { value, base, fontIndex, y } ) => {
		const face = { fontIndex, fontStyle: FONT_BOLD, hAlign: 1 };
		const rect: UiRect = [ left, y, GAIN_WIDTH, GAIN_ROW ];
		return [
			...RIM.map( ( [dx, dy] ): PvpRankGainText => ({
				value,
				rect: [ rect[0] + dx, rect[1] + dy, rect[2], rect[3] ],
				color: [ 0, 0, 0, motion.alpha * SHADOW_ALPHA ],
				...face
			}) ),
			{ value, rect, color: [ mix( base[0] ), mix( base[1] ), mix( base[2] ), motion.alpha ], ...face }
		];
	} );
}

/*
================
pvpRankHitMarker

The four strokes of a hit marker of ageMs, as boxes measured from the
opponent's name anchor, with their colour: left, right, above and below
its middle. It opens a little and fades; a kill's is larger, red and
stays longer. Empty once it is over.
================
*/
export function pvpRankHitMarker( ageMs: number, kill: boolean ): { rect: UiRect; color: UiQuad["color"]; }[] {
	const total = kill ? PVP_RANK_KILL_MARK_MS : PVP_RANK_HIT_MS;
	if ( !(ageMs >= 0) || ageMs >= total ) return [];
	const t = ageMs / total, base = kill ? HIT_RED : HIT_WHITE;
	const gap = (kill ? KILL_GAP : HIT_GAP) + Math.round( HIT_SPREAD * t );
	const length = kill ? KILL_LENGTH : HIT_LENGTH, thick = kill ? KILL_THICK : HIT_THICK;
	// It holds its full strength for the first half, then goes.
	const color: UiQuad["color"] = [ base[0], base[1], base[2], Math.min( 1, 2 * (1 - t) ) ];
	const half = thick >> 1, y = HIT_UNDER_NAME;
	const rects: UiRect[] = [
		[ -gap - length, y - half, length, thick ],
		[ gap, y - half, length, thick ],
		[ -half, y - gap - length, thick, length ],
		[ -half, y + gap, thick, length ]
	];
	return rects.map( rect => ({ rect, color }) );
}

/*
================
pvpRankLiftJobRow

A control of the character window where it stands with the PvP rank shown:
the job's rows a little higher, everything else in place.
================
*/
export function pvpRankLiftJobRow<Node extends { readonly id: number; readonly name: string; readonly rect: UiRect; }>(
	node: Node
): Node {
	if ( !node.name.startsWith( JOB_ROW_PREFIX ) && node.id !== JOB_ICON_ID && node.id !== JOB_GAUGE_ID ) return node;
	const lift = JOB_ROW_LIFTS.find( ( [top] ) => node.rect[1] >= top )?.[1];
	if ( lift === undefined ) return node;
	return { ...node, rect: [ node.rect[0], node.rect[1] - lift, node.rect[2], node.rect[3] ] };
}

/*
================
pvpRankRow

The character window's row: its name with the rank's number, the words on
the gauge (the rank's title and the XP inside the rank) and how full the
gauge is. Below the start level the gauge is empty and names the level
that unlocks the rank; on the last rank it is full.
================
*/
export function pvpRankRow( state: PvpRankState ): { label: string; text: string; fraction: number; } {
	if ( !state.unlocked ) return { label: ROW_NAME, text: "unlock with level " + state.startLevel, fraction: 0 };
	const label = ROW_NAME + " " + state.rank;
	if ( state.need <= 0 ) return { label, text: state.name + "  " + state.xp, fraction: 1 };
	return {
		label,
		text: state.name + "  " + state.into + " / " + state.need,
		fraction: Math.max( 0, Math.min( 1, state.into / state.need ) )
	};
}
