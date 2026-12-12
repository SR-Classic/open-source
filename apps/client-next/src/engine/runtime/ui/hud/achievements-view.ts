/*
===========================================================================

achievements-view.ts - the Achievements tab of the achievements window (port-only, not native)

Port-only, not native (server SRO_SR_CLASSIC_ACHIEVEMENTS).
The tab: a column of categories at the left (the
Overview first, then the Hall of Fame while the server has Server Firsts,
then every category that has goals, each with its finished and all
goals), and at the right either the overview (the totals, the latest
finished goals, the goals closest to being finished), the Hall of Fame or
the category's achievements as cards. A card shows the achievement's
name, its tiers as numerals (a title's tier in the title's colour, a
finished tier underlined; many numerals, as the PvP rank's twenty, stand
in rows under the name), a bar toward the next tier, the next tier's
reward and at which tier its next title comes; a click opens it to every tier
with its text, reward, its Server First when it has one (the title in
its colour and who won it) and either the day it was finished or the
count toward it. The Hall of Fame (part 2) lists every
Server First goal in a box: the title it gives in its colour, the goal's
name and text, and who won it with the day, or that nobody has yet.

Nothing is cut short: every line wraps onto as many
lines as it needs and a card grows with it. The right side scrolls by
pixels, one line per notch of the wheel, never past its last line, and
its bar shows how much of it is in view. A card is laid out by one
function in two passes: the first only measures (a pen without a clip),
the second draws, so its height and its drawing never disagree.

This file paints and nothing else: what is chosen, opened and scrolled
belongs to the window's owner (titles-hud.ts), which hands it in. The
words and numbers come from achievements-layout.ts.

===========================================================================
*/
import type { Achievement, AchievementsWindow, AchievementTier, TitleEntry } from "@/engine/contracts/titles";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_RULE as RULE,
	CLASSIC_MENU_TONES as TONES,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	achievementCategoryName,
	achievementDate,
	achievementProgress,
	type AchievementProgress,
	categoryCounts,
	hallOfFame,
	hallOfFameCounts,
	type HallOfFameRow,
	markRows,
	nearestGoals,
	nextTier,
	recentGoals,
	rewardText,
	serverFirstHolders,
	type TextRun,
	tierMarkColor,
	tierNumeral,
	tierProgress,
	titleById,
	upcomingTitle,
	wrapRuns
} from "@/engine/foundation/ui/achievements-layout";
import { groupedDamage } from "@/engine/foundation/gameplay/unique-rank";

export const ACHIEVEMENTS_OVERVIEW_ID = "sr-titles-overview";
export const ACHIEVEMENTS_HALL_ID = "sr-titles-hall";
export const ACHIEVEMENTS_CATEGORY_PREFIX = "sr-titles-category:";
export const ACHIEVEMENTS_CARD_PREFIX = "sr-titles-card:";

// The column of categories; the Titles tab has the same one.
export const CATEGORY_WIDTH = 150;
const CATEGORY_ROW = 24;
const CATEGORY_PAD = 8;
export const COLUMN_GAP = 12;
// One line of a card or of the overview; the wheel moves the right side
// by one line per notch.
const LINE = 18;
export const ACHIEVEMENTS_WHEEL_STEP = LINE;
// A card: its padding, the gap to the next card, the gap between two tier
// marks and the indent of a tier's text after its numeral.
const CARD_PAD = 6;
const CARD_GAP = 6;
const MARK_GAP = 6;
const TIER_INDENT = 34;
// The tier numerals share the name's line while they take at most this
// share of the card; more (the PvP rank's twenty) go on their own rows
// under the name, so the name is never squeezed to a glyph per line.
const MARKS_SHARE = 0.5;
const RULE_GAP = 4;
// A finished tier's numeral is underlined: this far under the line's top,
// this thick.
const DONE_MARK_TOP = 16;
const DONE_MARK_HEIGHT = 2;
// A bar, and the gap between it and its words at the right.
const BAR_HEIGHT = 6;
const COUNT_GAP = 8;
// The right side's scroll bar; its column is always kept free, so the
// cards' width never depends on whether they scroll.
const SCROLL_WIDTH = 4;
const SCROLL_GAP = 4;
const SCROLL_LEAST = 12;
// The overview's lists.
const RECENT_ROWS = 5;
const NEAREST_ROWS = 5;

const ROW_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 0.85 ];
const ROW_CHOSEN: UiQuad["color"] = [ 1, 0.84, 0.5, 0.18 ];
const CARD_EDGE: UiQuad["color"] = [ 0.38, 0.34, 0.25, 1 ];
const CARD_FILL: UiQuad["color"] = [ 0.05, 0.055, 0.05, 0.9 ];
const BAR_BACK: UiQuad["color"] = [ 0.16, 0.15, 0.12, 1 ];
const BAR_FILL: UiQuad["color"] = [ 0.72, 0.6, 0.32, 1 ];
const BAR_DONE: UiQuad["color"] = [ 0.47, 0.9, 0.47, 1 ];

const OVERVIEW_WORDS = "Overview";
const LOADING_WORDS = "Loading...";
const EMPTY_WORDS = "No achievements here.";
const COMPLETED_WORDS = "Completed";
const POINTS_WORDS = "Points";
const RECENT_WORDS = "Recently completed";
const NEAREST_WORDS = "Closest to completion";
const NONE_YET_WORDS = "Nothing yet.";
const NEXT_WORDS = "Next reward: ";
const REWARD_WORDS = "Reward: ";
const NO_REWARD_WORDS = "none";
const ALL_EARNED_WORDS = "All rewards earned.";
const TITLE_AT_WORDS = "Title at ";
const HALL_WORDS = "Hall of Fame";
const HALL_EMPTY_WORDS = "No Server Firsts here.";
// A Server First's own words: in an opened card "Server First: <title>,
// won by <names>", in the Hall of Fame "Won by <names>" or that nobody
// has won it yet, in the Titles tab's foot "Server First: <goal>".
const SERVER_FIRST_WORDS = "Server First";
const FIRST_WON_BY_WORDS = ", won by ";
const WON_BY_WORDS = "Won by ";
const WON_ON_WORDS = " on ";
const NOT_CLAIMED_WORDS = "Not claimed yet";

/*
================
AchievementsView

What the owner has chosen: the category ("" is the Overview), whether
the Hall of Fame shows instead (then category is ""), the card opened
("" none) and how many pixels the right side is scrolled.
================
*/
export interface AchievementsView {
	readonly category: string;
	readonly hall: boolean;
	readonly expanded: string;
	readonly scroll: number;
}

/*
================
Pen

The kit, and where drawing may land: a null clip only measures.
================
*/
export interface Pen {
	readonly kit: ClassicMenuKit;
	readonly clip: UiRect | null;
}

/*
================
clipRect

The part of r inside clip, or null when nothing is.
================
*/
function clipRect( r: UiRect, clip: UiRect ): UiRect | null {
	const left = Math.max( r[0], clip[0] ), top = Math.max( r[1], clip[1] );
	const right = Math.min( r[0] + r[2], clip[0] + clip[2] ), bottom = Math.min( r[1] + r[3], clip[1] + clip[3] );
	return right > left && bottom > top ? [ left, top, right - left, bottom - top ] : null;
}

/*
================
fill

A plain box, cut to the pen's clip.
================
*/
function fill( pen: Pen, r: UiRect, color: UiQuad["color"] ) {
	const shown = pen.clip && clipRect( r, pen.clip );
	if ( shown ) pen.kit.rect( shown, color );
}

/*
================
word

One text from x on a line, cut only by the pen's clip (the window's
edge while scrolling), never by its own place.
================
*/
function word( pen: Pen, value: string, x: number, y: number, color: UiQuad["color"] ) {
	if ( !pen.clip || !value ) return;
	const r: UiRect = [ x, y, pen.kit.measure( value ) + 2, LINE ];
	const shown = clipRect( r, pen.clip );
	if ( shown ) pen.kit.quads.push( ...pen.kit.textQuads( value, r, shown, color, { vAlign: 1 } ) );
}

/*
================
right

One text against the right edge at x + width. Returns its width.
================
*/
function right( pen: Pen, value: string, x: number, y: number, width: number, color: UiQuad["color"] ): number {
	const advance = pen.kit.measure( value );
	word( pen, value, x + width - advance, y, color );
	return advance;
}

/*
================
paintLines

Pieces of different colours wrapped into width from x, y; returns the
height they take (one line at least).
================
*/
export function paintLines( pen: Pen, runs: readonly TextRun[], x: number, y: number, width: number ): number {
	const lines = wrapRuns( runs, width, pen.kit.measure );
	lines.forEach( ( line, index ) => {
		for ( const piece of line ) word( pen, piece.text, x + piece.x, y + index * LINE, piece.color );
	} );
	return lines.length * LINE;
}

/*
================
paintProgress

A bar with its words at the right: the count, "Complete" in green or the
cap the tier waits for (no bar then). The bar takes what the words leave.
The Titles tab draws a locked title's bar with it too. One line tall.
================
*/
export function paintProgress( pen: Pen, progress: AchievementProgress, x: number, y: number, width: number ): number {
	const color = progress.kind === "complete" ? BAR_DONE : progress.kind === "cap" ? TONES.warn : pen.kit.white;
	const words = right( pen, progress.text, x, y, width, color );
	if ( progress.kind === "cap" ) return LINE;
	const bar = width - words - COUNT_GAP, top = y + ((LINE - BAR_HEIGHT) >> 1);
	if ( bar <= 0 ) return LINE;
	fill( pen, [ x, top, bar, BAR_HEIGHT ], BAR_BACK );
	const filled = Math.round( bar * progress.fraction );
	if ( filled > 0 ) fill( pen, [ x, top, filled, BAR_HEIGHT ], progress.kind === "complete" ? BAR_DONE : BAR_FILL );
	return LINE;
}

/*
================
rewardRuns

A tier's reward as pieces: its items, then its title in the title's
colour. Empty when it pays nothing.
================
*/
function rewardRuns( kit: ClassicMenuKit, tier: AchievementTier, title: TitleEntry | null ): TextRun[] {
	const items = rewardText( tier.items ), parts: TextRun[] = [];
	if ( items ) parts.push( { text: items, color: kit.white } );
	if ( title ) parts.push( { text: (items ? ", " : "") + title.name, color: title.color } );
	return parts;
}

/*
================
firstRuns

A tier's Server First as pieces: "Server First: <title>" in the title's
colour and, once won, ", won by <names>". A title the catalogue does not
list leaves the words alone, in gold.
================
*/
function firstRuns( kit: ClassicMenuKit, page: AchievementsWindow, tier: AchievementTier ): TextRun[] {
	const title = titleById( page, tier.first );
	const parts: TextRun[] = [
		title ?
			{ text: SERVER_FIRST_WORDS + ": " + title.name, color: title.color } :
			{ text: SERVER_FIRST_WORDS, color: GOLD }
	];
	if ( tier.firstBy.length ) {
		parts.push(
			{ text: FIRST_WON_BY_WORDS, color: DIM },
			{ text: serverFirstHolders( tier.firstBy ), color: kit.white }
		);
	}
	return parts;
}

/*
================
paintMark

One tier's numeral at x in its colour (tierMarkColor), underlined in
green once the tier is done. Returns its width.
================
*/
function paintMark( pen: Pen, page: AchievementsWindow, tier: AchievementTier, x: number, y: number ): number {
	const numeral = tierNumeral( tier.tier ), width = pen.kit.measure( numeral );
	word( pen, numeral, x, y, tierMarkColor( page, tier ) );
	if ( tier.done ) fill( pen, [ x, y + DONE_MARK_TOP, width, DONE_MARK_HEIGHT ], TONES.good );
	return width;
}

/*
================
marksWidth

How wide a row of numerals is.
================
*/
function marksWidth( kit: ClassicMenuKit, tiers: readonly AchievementTier[] ): number {
	return tiers.reduce( ( sum, tier ) => sum + kit.measure( tierNumeral( tier.tier ) ), 0 ) +
		Math.max( 0, tiers.length - 1 ) * MARK_GAP;
}

/*
================
paintMarks

A row of numerals from x, y.
================
*/
function paintMarks( pen: Pen, page: AchievementsWindow, tiers: readonly AchievementTier[], x: number, y: number ) {
	for ( const tier of tiers ) x += paintMark( pen, page, tier, x, y ) + MARK_GAP;
}

/*
================
cardHead

A card's first lines: the name (wrapped) with the tier numerals at the
right while they take at most MARKS_SHARE of the card, else the name on
its own and the numerals in rows under it. Returns the height.
================
*/
function cardHead( pen: Pen, page: AchievementsWindow, achievement: Achievement, x: number, y: number, width: number ) {
	const marks = marksWidth( pen.kit, achievement.tiers ), name = [ { text: achievement.name, color: GOLD } ];
	if ( marks <= width * MARKS_SHARE ) {
		paintMarks( pen, page, achievement.tiers, x + width - marks, y );
		return paintLines( pen, name, x, y, width - marks - MARK_GAP );
	}
	const top = y;
	y += paintLines( pen, name, x, y, width );
	for ( const row of markRows( achievement, width, MARK_GAP, pen.kit.measure ) ) {
		paintMarks( pen, page, row, x, y );
		y += LINE;
	}
	return y - top;
}

/*
================
tierIndent

Where an opened card's tier text starts: after the widest numeral of the
achievement (XVIII is wider than the usual indent).
================
*/
function tierIndent( kit: ClassicMenuKit, achievement: Achievement ): number {
	const widest = achievement.tiers.reduce(
		( most, tier ) => Math.max( most, kit.measure( tierNumeral( tier.tier ) ) ),
		0
	);
	return Math.max( TIER_INDENT, widest + MARK_GAP );
}

/*
================
cardBody

A card's lines from x, y in width: the name with the tier marks
(cardHead), the bar toward the next tier, the next reward, the next title
when a later tier than the next grants it, and while open every tier: its
numeral, its text (wrapped) with the date or the count at the right, its
reward and its Server First. Returns the height; draws only with a clip.
================
*/
function cardBody(
	pen: Pen,
	page: AchievementsWindow,
	achievement: Achievement,
	open: boolean,
	x: number,
	y: number,
	width: number
): number {
	const kit = pen.kit, top = y;
	y += cardHead( pen, page, achievement, x, y, width );
	y += paintProgress( pen, achievementProgress( achievement ), x, y, width );
	const next = nextTier( achievement ), granted = upcomingTitle( page, achievement );
	if ( next ) {
		const reward = rewardRuns( kit, next, titleById( page, next.title ) );
		y += paintLines(
			pen,
			[
				{ text: NEXT_WORDS, color: DIM },
				...(reward.length ? reward : [ { text: NO_REWARD_WORDS, color: DIM } ])
			],
			x,
			y,
			width
		);
	} else {
		y += paintLines( pen, [ { text: ALL_EARNED_WORDS, color: DIM } ], x, y, width );
	}
	if ( granted && granted.tier !== next ) {
		y += paintLines(
			pen,
			[
				{ text: TITLE_AT_WORDS + tierNumeral( granted.tier.tier ) + ": ", color: DIM },
				{ text: granted.title.name, color: granted.title.color }
			],
			x,
			y,
			width
		);
	}
	if ( !open ) return y - top;
	fill( pen, [ x, y + (RULE_GAP >> 1), width, 1 ], RULE );
	y += RULE_GAP;
	const indent = tierIndent( kit, achievement ), textX = x + indent, textWidth = width - indent;
	for ( const tier of achievement.tiers ) {
		paintMark( pen, page, tier, x, y );
		const status = tier.done ?
			{ text: achievementDate( tier.done ), color: TONES.good } :
			{ text: tierProgress( achievement, tier ).text, color: tier.cap > 0 ? TONES.warn : kit.white };
		const statusWidth = right( pen, status.text, textX, y, textWidth, status.color );
		y += paintLines(
			pen,
			[ { text: tier.text, color: kit.white } ],
			textX,
			y,
			textWidth - statusWidth - COUNT_GAP
		);
		const reward = rewardRuns( kit, tier, titleById( page, tier.title ) );
		if ( reward.length ) {
			y += paintLines( pen, [ { text: REWARD_WORDS, color: DIM }, ...reward ], textX, y, textWidth );
		}
		if ( tier.first ) y += paintLines( pen, firstRuns( kit, page, tier ), textX, y, textWidth );
	}
	return y - top;
}

/*
================
cardHeight
================
*/
function cardHeight(
	kit: ClassicMenuKit,
	page: AchievementsWindow,
	achievement: Achievement,
	open: boolean,
	width: number
): number {
	return 2 * CARD_PAD +
		cardBody( { kit, clip: null }, page, achievement, open, 0, 0, width - 2 * CARD_PAD );
}

/*
================
paintCard

One card at x, y in width, height known, cut to clip: its frame, its
control (the part in view) and its lines.
================
*/
function paintCard(
	kit: ClassicMenuKit,
	page: AchievementsWindow,
	achievement: Achievement,
	open: boolean,
	r: UiRect,
	clip: UiRect
) {
	const pen: Pen = { kit, clip };
	fill( pen, r, CARD_EDGE );
	fill( pen, [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], open ? ROW_CHOSEN : CARD_FILL );
	const shown = clipRect( r, clip );
	if ( shown ) {
		kit.controls.push( {
			id: ACHIEVEMENTS_CARD_PREFIX + achievement.group,
			label: achievement.name,
			kind: "button",
			rect: shown,
			selected: open
		} );
	}
	cardBody( pen, page, achievement, open, r[0] + CARD_PAD, r[1] + CARD_PAD, r[2] - 2 * CARD_PAD );
}

/*
================
winnerRuns

Who won a Server First with the day, or that nobody has yet.
================
*/
function winnerRuns( kit: ClassicMenuKit, row: HallOfFameRow ): TextRun[] {
	if ( !row.holders ) return [ { text: NOT_CLAIMED_WORDS, color: DIM } ];
	return [
		{ text: WON_BY_WORDS, color: DIM },
		{ text: row.holders, color: kit.white },
		{ text: WON_ON_WORDS + row.date, color: DIM }
	];
}

/*
================
hallRowBody

One Server First from x, y in width, every line wrapped: the title it
gives in its colour, the goal's name and text, then who won it and the
day, or that nobody has yet. Returns the height; draws only with a clip.
================
*/
function hallRowBody( pen: Pen, row: HallOfFameRow, x: number, y: number, width: number ): number {
	const top = y;
	const title = row.title ?
		{ text: row.title.name, color: row.title.color } :
		{ text: SERVER_FIRST_WORDS, color: GOLD };
	y += paintLines( pen, [ title ], x, y, width );
	y += paintLines( pen, [ { text: row.name, color: GOLD } ], x, y, width );
	y += paintLines( pen, [ { text: row.text, color: pen.kit.white } ], x, y, width );
	y += paintLines( pen, winnerRuns( pen.kit, row ), x, y, width );
	return y - top;
}

/*
================
paintHallRow

One Server First's box at r, cut to clip. It opens nothing, so it has no
control.
================
*/
function paintHallRow( kit: ClassicMenuKit, row: HallOfFameRow, r: UiRect, clip: UiRect ) {
	const pen: Pen = { kit, clip };
	fill( pen, r, CARD_EDGE );
	fill( pen, [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], CARD_FILL );
	hallRowBody( pen, row, r[0] + CARD_PAD, r[1] + CARD_PAD, r[2] - 2 * CARD_PAD );
}

/*
================
paintServerFirstSource

Where a locked Server First title comes from, for the Titles tab's foot:
"Server First: <goal>", the goal's text and who won it, or that nobody
has yet. Returns the height; draws only with a clip.
================
*/
export function paintServerFirstSource( pen: Pen, row: HallOfFameRow, x: number, y: number, width: number ): number {
	const top = y;
	y += paintLines( pen, [ { text: SERVER_FIRST_WORDS + ": " + row.name, color: GOLD } ], x, y, width );
	y += paintLines( pen, [ { text: row.text, color: pen.kit.white } ], x, y, width );
	y += paintLines( pen, winnerRuns( pen.kit, row ), x, y, width );
	return y - top;
}

/*
================
BoxStack

The right side's boxes as stackBoxes places them: each box's place (null
when none of it is in view), the scroll held inside what the boxes allow
and how far the side may scroll.
================
*/
interface BoxStack {
	readonly places: readonly (UiRect | null)[];
	readonly scroll: number;
	readonly scrollMax: number;
}

/*
================
stackBoxes

Boxes of the given heights one under the other in content, width wide,
the side scrolled by scroll pixels; it may scroll so far that its last
line just shows at the bottom.
================
*/
function stackBoxes( heights: readonly number[], content: UiRect, width: number, scroll: number ): BoxStack {
	const height = heights.reduce( ( sum, h ) => sum + h, 0 ) + Math.max( 0, heights.length - 1 ) * CARD_GAP;
	const scrollMax = Math.max( 0, height - content[3] );
	const shown = Math.max( 0, Math.min( scroll, scrollMax ) );
	let y = content[1] - shown;
	const places = heights.map( ( h ): UiRect | null => {
		const place: UiRect | null = y + h > content[1] && y < content[1] + content[3] ?
			[ content[0], y, width, h ] :
			null;
		y += h + CARD_GAP;
		return place;
	} );
	return { places, scroll: shown, scrollMax };
}

/*
================
overviewBody

The totals, the latest finished goals and the goals closest to being
finished, from x, y in width. Returns the height; draws only with a clip.
================
*/
function overviewBody( pen: Pen, page: AchievementsWindow, x: number, y: number, width: number ): number {
	const kit = pen.kit, top = y;
	right( pen, groupedDamage( page.done ) + " / " + groupedDamage( page.total ), x, y, width, kit.white );
	word( pen, COMPLETED_WORDS, x, y, DIM );
	y += LINE;
	right( pen, groupedDamage( page.points ), x, y, width, kit.white );
	word( pen, POINTS_WORDS, x, y, DIM );
	y += 2 * LINE;
	word( pen, RECENT_WORDS, x, y, GOLD );
	y += LINE;
	const recent = recentGoals( page, RECENT_ROWS );
	if ( !recent.length ) y += paintLines( pen, [ { text: NONE_YET_WORDS, color: DIM } ], x, y, width );
	for ( const goal of recent ) {
		const date = right( pen, goal.date, x, y, width, TONES.good );
		y += paintLines( pen, [ { text: goal.name, color: kit.white } ], x, y, width - date - COUNT_GAP );
	}
	y += LINE;
	word( pen, NEAREST_WORDS, x, y, GOLD );
	y += LINE;
	const nearest = nearestGoals( page, NEAREST_ROWS );
	if ( !nearest.length ) y += paintLines( pen, [ { text: NONE_YET_WORDS, color: DIM } ], x, y, width );
	const half = width >> 1;
	for ( const goal of nearest ) {
		paintProgress( pen, goal.progress, x + half, y, width - half );
		y += paintLines( pen, [ { text: goal.name, color: kit.white } ], x, y, half - COUNT_GAP );
	}
	return y - top;
}

/*
================
CategoryRow

One row of a tab's column at the left: its control, its name, whether it
is chosen, and the two numbers at its right ("6/9": finished and all
goals, or owned and all titles).
================
*/
export interface CategoryRow {
	readonly id: string;
	readonly name: string;
	readonly chosen: boolean;
	readonly done: number;
	readonly total: number;
}

/*
================
paintCategoryColumn

The rows of a column at the left, one under the other in r; a row that
would leave r is left out.
================
*/
export function paintCategoryColumn( kit: ClassicMenuKit, rows: readonly CategoryRow[], r: UiRect ) {
	rows.forEach( ( row, index ) => {
		const cell: UiRect = [ r[0], r[1] + index * CATEGORY_ROW, r[2], CATEGORY_ROW - 2 ];
		if ( cell[1] + cell[3] > r[1] + r[3] ) return;
		kit.rect( cell, row.chosen ? ROW_CHOSEN : ROW_FILL );
		kit.controls.push( { id: row.id, label: row.name, kind: "button", rect: cell, selected: row.chosen } );
		const inner: UiRect = [ cell[0] + CATEGORY_PAD, cell[1], cell[2] - 2 * CATEGORY_PAD, cell[3] ];
		kit.quads.push(
			...kit.textQuads( row.done + "/" + row.total, inner, inner, DIM, { hAlign: 2, vAlign: 1 } ),
			...kit.textQuads( row.name, inner, inner, row.chosen ? GOLD : kit.white, { vAlign: 1 } )
		);
	} );
}

/*
================
paintCategories

The column at the left: the Overview, the Hall of Fame with the Server
Firsts won and all of them (only while the server has any), then each
category with its finished and all goals.
================
*/
function paintCategories( kit: ClassicMenuKit, page: AchievementsWindow, view: AchievementsView, r: UiRect ) {
	const hall = hallOfFameCounts( page );
	const rows: CategoryRow[] = [
		{
			id: ACHIEVEMENTS_OVERVIEW_ID,
			name: OVERVIEW_WORDS,
			chosen: !view.hall && !view.category,
			done: page.done,
			total: page.total
		},
		...(hall.total ? [ { id: ACHIEVEMENTS_HALL_ID, name: HALL_WORDS, chosen: view.hall, ...hall } ] : []),
		...page.categories.map( code => ({
			id: ACHIEVEMENTS_CATEGORY_PREFIX + code,
			name: achievementCategoryName( code ),
			chosen: !view.hall && code === view.category,
			...categoryCounts( page, code )
		}) )
	];
	paintCategoryColumn( kit, rows, r );
}

/*
================
paintScrollBar

The right side's bar: the thumb is as tall as the share in view and
stands where the view stands.
================
*/
function paintScrollBar( kit: ClassicMenuKit, content: UiRect, scroll: number, scrollMax: number ) {
	const track: UiRect = [ content[0] + content[2] - SCROLL_WIDTH, content[1], SCROLL_WIDTH, content[3] ];
	const total = content[3] + scrollMax;
	const thumb = Math.max( SCROLL_LEAST, Math.round( track[3] * content[3] / total ) );
	kit.rect( track, BAR_BACK );
	kit.rect(
		[ track[0], track[1] + Math.round( (track[3] - thumb) * scroll / scrollMax ), SCROLL_WIDTH, thumb ],
		BAR_FILL
	);
}

/*
================
paintAchievements

The tab inside body: until the server's first answer it says so. The
right side (the overview, the Hall of Fame or the category's cards) is
scrolled by view.scroll pixels; returns how far it may scroll, so its
last line just shows at the bottom.
================
*/
export function paintAchievements(
	kit: ClassicMenuKit,
	page: AchievementsWindow | null,
	view: AchievementsView,
	body: UiRect
): number {
	if ( !page ) {
		kit.quads.push( ...kit.textQuads( LOADING_WORDS, body, body, DIM, { hAlign: 1, vAlign: 1 } ) );
		return 0;
	}
	paintCategories( kit, page, view, [ body[0], body[1], CATEGORY_WIDTH, body[3] ] );
	const content: UiRect = [
		body[0] + CATEGORY_WIDTH + COLUMN_GAP,
		body[1],
		body[2] - CATEGORY_WIDTH - COLUMN_GAP,
		body[3]
	];
	const width = content[2] - SCROLL_WIDTH - SCROLL_GAP;
	let stack: BoxStack;
	if ( view.hall ) {
		const rows = hallOfFame( page );
		if ( !rows.length ) {
			kit.quads.push( ...kit.textQuads( HALL_EMPTY_WORDS, content, content, DIM, { hAlign: 1, vAlign: 1 } ) );
			return 0;
		}
		const measure: Pen = { kit, clip: null };
		stack = stackBoxes(
			rows.map( row => 2 * CARD_PAD + hallRowBody( measure, row, 0, 0, width - 2 * CARD_PAD ) ),
			content,
			width,
			view.scroll
		);
		stack.places.forEach( ( place, index ) => {
			if ( place ) paintHallRow( kit, rows[index]!, place, content );
		} );
	} else if ( view.category ) {
		const cards = page.achievements.filter( achievement => achievement.category === view.category );
		if ( !cards.length ) {
			kit.quads.push( ...kit.textQuads( EMPTY_WORDS, content, content, DIM, { hAlign: 1, vAlign: 1 } ) );
			return 0;
		}
		stack = stackBoxes(
			cards.map( achievement =>
				cardHeight( kit, page, achievement, achievement.group === view.expanded, width )
			),
			content,
			width,
			view.scroll
		);
		stack.places.forEach( ( place, index ) => {
			const achievement = cards[index]!;
			if ( place ) paintCard( kit, page, achievement, achievement.group === view.expanded, place, content );
		} );
	} else {
		// The overview is one box without a frame.
		stack = stackBoxes( [ overviewBody( { kit, clip: null }, page, 0, 0, width ) ], content, width, view.scroll );
		const place = stack.places[0];
		if ( place ) overviewBody( { kit, clip: content }, page, place[0], place[1], width );
	}
	if ( stack.scrollMax > 0 ) paintScrollBar( kit, content, stack.scroll, stack.scrollMax );
	return stack.scrollMax;
}
