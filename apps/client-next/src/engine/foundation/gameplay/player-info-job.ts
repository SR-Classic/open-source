/*
===========================================================================

player-info-job.ts - the character window's job block (CIFPlayerInfo 59FFA0)

The character window (ifplayerinfo_trijob2) carries a job block: the alias
(control 70), the job icon (71), the grade title (72), the grade (73), the
experience gauge (74) and its text (75). CIFPlayerInfo_vf2C (59FFA0) fills
them from the local player's job: the alias whenever one is set, and the
rest from the joined job, its grade and its experience against the
CLevelData threshold of that grade (7E0F20 payload +0x1C trader, +0x20 thief,
+0x24 hunter; leveldata.txt columns 7-9).

===========================================================================
*/
import type { LocalJob } from "./job-guild";
import { NARROW_FONT_INDEX } from "@/engine/foundation/rendering/ui-glyphs";

// 59FFA0: grade 7 and above draws a full gauge and "100%".
const JOB_GRADE_FULL = 7;
// 59FFA0 adds 2^32 to a negative threshold: the column is read unsigned.
const U32_RANGE = 0x100000000;

/*
================
JobExpThresholds

Each grade's experience threshold, as [trader, thief, hunter].
================
*/
export type JobExpThresholds = Readonly<Record<number, readonly [number, number, number]>>;

/*
================
PlayerInfoJob

The values 59FFA0 publishes, keyed by the layout's control names. icon is
the com_job_* image name, or null when the window clears it.
================
*/
export interface PlayerInfoJob {
	readonly alias: string;
	readonly icon: string | null;
	readonly title: string;
	readonly grade: string;
	readonly exp: string;
	readonly fraction: number;
}

/*
================
jobExpThresholds

Reads levelData.json's job columns. A row without all three is left out,
so its grade reads as a zero threshold.
================
*/
export function jobExpThresholds( raw: unknown ): JobExpThresholds {
	const result: Record<number, readonly [number, number, number]> = {};
	if ( !raw || typeof raw !== "object" ) return result;
	for ( const [grade, row] of Object.entries( raw as Record<string, Record<string, unknown>> ) ) {
		const columns = [ row?.jobExpTrader, row?.jobExpThief, row?.jobExpHunter ];
		if ( columns.every( v => Number.isSafeInteger( v ) ) ) {
			result[Number( grade )] = columns as [number, number, number];
		}
	}
	return result;
}

/*
================
playerInfoJob

59FFA0's job block. The grade title follows the character's country byte
(record +0x9C): 0 reads UIIT_STT_CLASS_<JOB>_<grade>, 1 the EU_ form. Any
other country leaves the native format buffer unwritten; the port shows
nothing there.
================
*/
export function playerInfoJob(
	job: LocalJob,
	country: number | undefined,
	thresholds: JobExpThresholds,
	copy: ( key: string ) => string
): PlayerInfoJob {
	const none = "<" + copy( "UIIT_STT_NONE" ) + ">";
	const alias = job.alias ? job.alias : none;
	const name = [ "", "MERCHANT", "THIEF", "HUNTER" ][job.type];
	if ( !name ) {
		return { alias, icon: null, title: none, grade: "", exp: "0%", fraction: 0 };
	}
	const title = country === 0 ?
		copy( "UIIT_STT_CLASS_" + name + "_" + job.grade ) :
		country === 1 ?
		copy( "UIIT_STT_CLASS_EU_" + name + "_" + job.grade ) :
		"";
	const icon = "com_job_" + name.toLowerCase();
	const grade = job.grade + " " + copy( "UIIT_STT_GRADE" );
	if ( job.grade >= JOB_GRADE_FULL ) {
		return { alias, icon, title, grade, exp: "100%", fraction: 1 };
	}
	let need = thresholds[job.grade]?.[job.type - 1] ?? 0;
	if ( need < 0 ) need += U32_RANGE;
	// A zero threshold divides to infinity, which 59FFA0's ftol turns into
	// INT_MIN; leveldata has no such row, so the port shows an empty bar.
	if ( need === 0 ) return { alias, icon, title, grade, exp: "0% (" + job.exp + ")", fraction: 0 };
	// The gauge keeps a float32 ratio; the text truncates ratio * 100 (CRT_ftol2).
	const fraction = Math.fround( job.exp / need );
	return { alias, icon, title, grade, exp: Math.trunc( fraction * 100 ) + "% (" + job.exp + ")", fraction };
}

// The space kept between the job icon and a title that starts beside it,
// and between that title and the grade to its right.
const JOB_TITLE_ICON_GAP = 4;
const JOB_TITLE_GRADE_GAP = 4;
// hAlign 0: a title that starts beside the icon reads from the left.
const JOB_TITLE_ALIGN_LEFT = 0;

type JobRowBox = {
	readonly rect: readonly [number, number, number, number];
	readonly fontIndex: number;
	readonly hAlign: number;
};

/*
================
playerInfoJobTitle

The box the grade title is drawn in. 59FFA0 only sets the icon's picture
(0x5A096D..0x5A098C, the static at +0x3C8) and the title's text
(0x5A0B5E..0x5A0B6D, the static at +0x3CC): neither is measured or moved,
so the title stays in its authored, right-aligned 78-pixel box and the
icon at its authored place 17 pixels left of it. A title that fits is
drawn exactly so. The English titles of the higher grades are wider than
the box ("Apprentice Merchant", "Hunter Commander") and, right-aligned,
run out of it to the left, under the icon.

Port-only, not native (Experimental "Fit window labels", fit; off is the
authored box whatever the title's width): a title wider than its box
starts beside the icon and reads to the right, up to the grade; one still
wider than that room takes the narrow face, as narrowFace chooses it.
measured is the title's width in its own face and in the narrow one.
================
*/
export function playerInfoJobTitle<Box extends JobRowBox>(
	boxes: { readonly title: Box; readonly icon: JobRowBox; readonly grade: JobRowBox; },
	fit: boolean,
	measured: { readonly width: number; readonly narrowWidth: number; }
): Box {
	const node = boxes.title;
	if ( !fit || measured.width <= node.rect[2] ) return node;
	const left = boxes.icon.rect[0] + boxes.icon.rect[2] + JOB_TITLE_ICON_GAP,
		room = boxes.grade.rect[0] - JOB_TITLE_GRADE_GAP - left,
		narrow = node.fontIndex === 0 && measured.width > room && measured.narrowWidth < measured.width;
	return {
		...node,
		rect: [ left, node.rect[1], room, node.rect[3] ],
		hAlign: JOB_TITLE_ALIGN_LEFT,
		fontIndex: narrow ? NARROW_FONT_INDEX : node.fontIndex
	};
}
