/*
===========================================================================

achievements-layout.ts - how the achievements window writes an achievement, a tier and a title's source

Port-only, not native (server SRO_SR_CLASSIC_ACHIEVEMENTS).
The original game has no achievements. This file owns the words and the
numbers the achievements window draws (titles-hud.ts, achievements-view.ts):
a category's name, a tier's roman numeral, a finished goal's date, the
progress toward the next tier, a reward line, the overview's lists, where
a locked title comes from and the Hall of Fame's rows (part 2: every Server
First goal, its title, who won it and when). No
state and no drawing, so every rule can be tested without a screen.

An achievement's name is the same in every tier; the tier follows as a
roman numeral when the achievement has more than one ("Monster hunting
II"), as the server's notices write it. Nothing the window writes is cut
short: a line too long for its place wraps onto the
next (wrapRuns), and the window grows or scrolls.

===========================================================================
*/
import type {
	Achievement,
	AchievementItem,
	AchievementsWindow,
	AchievementTier,
	TitleEntry
} from "@/engine/contracts/titles";
import type { UiQuad } from "@/engine/contracts/ui";
import { groupedDamage } from "@/engine/foundation/gameplay/unique-rank";
import { CLASSIC_MENU_DIM, CLASSIC_MENU_TONES } from "./classic-menu-layout";

// The categories' names, by the table's codename. A codename the client
// does not know yet is shown as it is.
const CATEGORY_NAMES = {
	CHARACTER: "Character",
	MONSTERS: "Monsters",
	UNIQUES: "Uniques",
	ALCHEMY: "Alchemy",
	PVP: "PvP",
	MODES: "Game modes",
	JOB: "Job",
	QUESTS: "Quests",
	EVENTS: "Events",
	SOCIAL: "Social",
	SPECIAL: "Special"
} as const;

const MONTHS = [ "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec" ] as const;
// The roman numerals' values and letters, largest first.
const NUMERALS = [
	[ 1000, "M" ],
	[ 900, "CM" ],
	[ 500, "D" ],
	[ 400, "CD" ],
	[ 100, "C" ],
	[ 90, "XC" ],
	[ 50, "L" ],
	[ 40, "XL" ],
	[ 10, "X" ],
	[ 9, "IX" ],
	[ 5, "V" ],
	[ 4, "IV" ],
	[ 1, "I" ]
] as const;

const CAP_WORDS = "Opens at level cap ";
const COMPLETE_WORDS = "Complete";
const UNKNOWN_ITEM = "Unknown item";
const UNLOCKED_BY = "Unlocked by: ";

/*
================
AchievementProgress

What a bar says: the count toward a tier ("51 / 1,000", fraction of the
bar), that every tier is done, or the level cap the next tier waits for.
================
*/
export interface AchievementProgress {
	readonly kind: "count" | "complete" | "cap";
	readonly text: string;
	readonly fraction: number;
}

/*
================
achievementCategoryName
================
*/
export function achievementCategoryName( category: string ): string {
	return (CATEGORY_NAMES as Readonly<Record<string, string>>)[category] ?? category;
}

/*
================
tierNumeral

A tier as a roman numeral: 1 is I, 4 is IV, 12 is XII.
================
*/
export function tierNumeral( tier: number ): string {
	let rest = Math.max( 0, Math.trunc( tier ) ), numeral = "";
	for ( const [value, letters] of NUMERALS ) {
		while ( rest >= value ) {
			numeral += letters;
			rest -= value;
		}
	}
	return numeral;
}

/*
================
achievementTierName

An achievement's name with the tier's numeral, or the name alone when it
has one tier.
================
*/
export function achievementTierName( achievement: Achievement, tier: AchievementTier ): string {
	return achievement.tiers.length > 1 ? achievement.name + " " + tierNumeral( tier.tier ) : achievement.name;
}

/*
================
achievementDate

The day a goal was finished, in the player's own time zone: "10 Dec".
================
*/
export function achievementDate( unixMs: number ): string {
	const date = new Date( unixMs );
	return date.getDate() + " " + MONTHS[date.getMonth()];
}

/*
================
nextTier

The first tier not finished yet, or null when all are.
================
*/
export function nextTier( achievement: Achievement ): AchievementTier | null {
	return achievement.tiers.find( tier => !tier.done ) ?? null;
}

/*
================
tierProgress

The bar of one tier: the count toward it, or the level cap it waits for.
A finished tier is full.
================
*/
export function tierProgress( achievement: Achievement, tier: AchievementTier ): AchievementProgress {
	if ( tier.done ) return { kind: "complete", text: COMPLETE_WORDS, fraction: 1 };
	if ( tier.cap > 0 ) return { kind: "cap", text: CAP_WORDS + tier.cap, fraction: 0 };
	const have = Math.min( achievement.have, tier.count );
	return {
		kind: "count",
		text: groupedDamage( have ) + " / " + groupedDamage( tier.count ),
		fraction: tier.count > 0 ? Math.max( 0, Math.min( 1, have / tier.count ) ) : 1
	};
}

/*
================
achievementProgress

The card's bar: toward the next tier, or "Complete" when none is left.
================
*/
export function achievementProgress( achievement: Achievement ): AchievementProgress {
	const next = nextTier( achievement );
	return next ? tierProgress( achievement, next ) : { kind: "complete", text: COMPLETE_WORDS, fraction: 1 };
}

/*
================
rewardText

A tier's items: "Elixir x5, Weapon Stone"; a count of one is not written.
"" when it pays none. An item whose reference has not arrived is named
as unknown.
================
*/
export function rewardText( items: readonly AchievementItem[] ): string {
	return items.map( item => (item.name || UNKNOWN_ITEM) + (item.count > 1 ? " x" + groupedDamage( item.count ) : "") )
		.join( ", " );
}

/*
================
titleById
================
*/
export function titleById( page: AchievementsWindow, id: number ): TitleEntry | null {
	return id ? page.titles.find( title => title.id === id ) ?? null : null;
}

/*
================
upcomingTitle

The next title an achievement still grants and the tier that grants it:
the first open tier with a title, or null when none is left. A card names
it under the next reward when a later tier than the next one grants it;
an achievement with a title on every tier (the PvP rank) already names it
in the next reward.
================
*/
export function upcomingTitle(
	page: AchievementsWindow,
	achievement: Achievement
): { tier: AchievementTier; title: TitleEntry; } | null {
	for ( const tier of achievement.tiers ) {
		if ( tier.done ) continue;
		const title = titleById( page, tier.title );
		if ( title ) return { tier, title };
	}
	return null;
}

/*
================
markRows

An achievement's tier numerals split into rows no wider than width, gap
apart, in tier order: the PvP rank's twenty numerals take two rows of a
card instead of crossing its edge. Always one row at least.
================
*/
export function markRows(
	achievement: Achievement,
	width: number,
	gap: number,
	measure: ( value: string ) => number
): AchievementTier[][] {
	const rows: AchievementTier[][] = [ [] ];
	let x = 0;
	for ( const tier of achievement.tiers ) {
		const advance = measure( tierNumeral( tier.tier ) );
		if ( x > 0 && x + advance > width ) {
			rows.push( [] );
			x = 0;
		}
		rows[rows.length - 1]!.push( tier );
		x += advance + gap;
	}
	return rows;
}

/*
================
categoryCounts

The finished and all goals of one category.
================
*/
export function categoryCounts( page: AchievementsWindow, category: string ): { done: number; total: number; } {
	let done = 0, total = 0;
	for ( const achievement of page.achievements ) {
		if ( achievement.category !== category ) continue;
		total += achievement.tiers.length;
		done += achievement.tiers.filter( tier => tier.done ).length;
	}
	return { done, total };
}

/*
================
recentGoals

The latest finished goals, newest first: name with numeral and the date.
================
*/
export function recentGoals(
	page: AchievementsWindow,
	limit: number
): { name: string; date: string; done: number; }[] {
	const rows: { name: string; date: string; done: number; }[] = [];
	for ( const achievement of page.achievements ) {
		for ( const tier of achievement.tiers ) {
			if ( !tier.done ) continue;
			rows.push( {
				name: achievementTierName( achievement, tier ),
				date: achievementDate( tier.done ),
				done: tier.done
			} );
		}
	}
	return rows.sort( ( a, b ) => b.done - a.done ).slice( 0, limit );
}

/*
================
nearestGoals

The goals closest to being finished: the next tier of each achievement
that counts now (not waiting for a cap), most done first.
================
*/
export function nearestGoals(
	page: AchievementsWindow,
	limit: number
): { name: string; progress: AchievementProgress; }[] {
	const rows: { name: string; progress: AchievementProgress; }[] = [];
	for ( const achievement of page.achievements ) {
		const next = nextTier( achievement );
		if ( !next || next.cap > 0 || next.count <= 0 ) continue;
		rows.push( { name: achievementTierName( achievement, next ), progress: tierProgress( achievement, next ) } );
	}
	return rows.sort( ( a, b ) => b.progress.fraction - a.progress.fraction ).slice( 0, limit );
}

/*
================
titleSource

Where a locked title comes from: "Unlocked by: Monster hunting V", the
tier's text and its bar. null when no active goal grants it.
================
*/
export function titleSource(
	page: AchievementsWindow,
	title: TitleEntry
): { by: string; text: string; progress: AchievementProgress; } | null {
	if ( !title.from ) return null;
	const { group, tier: number } = title.from;
	const achievement = page.achievements.find( row => row.group === group );
	const tier = achievement?.tiers.find( row => row.tier === number );
	if ( !achievement || !tier ) return null;
	return {
		by: UNLOCKED_BY + achievementTierName( achievement, tier ),
		text: tier.text,
		progress: tierProgress( achievement, tier )
	};
}

/*
================
HallOfFameRow

One Server First of the Hall of Fame as the window writes it: the title
it gives (null when the catalogue does not list it), the goal's name with
its numeral and its text, who won it ("Hero, Sage, Tank" for a party) and
the day ("" both while unclaimed).
================
*/
export interface HallOfFameRow {
	readonly goal: number;
	readonly title: TitleEntry | null;
	readonly name: string;
	readonly text: string;
	readonly holders: string;
	readonly date: string;
}

/*
================
serverFirstHolders

The winners of a Server First as one text, the way the server's notice
joins a party's names.
================
*/
export function serverFirstHolders( by: readonly string[] ): string {
	return by.join( ", " );
}

/*
================
hallOfFame

Every Server First goal in the table's order. A goal the catalogue does
not list (the server lists both from one table, so this is only a guard)
cannot be named and is left out rather than written as a codename.
================
*/
export function hallOfFame( page: AchievementsWindow ): HallOfFameRow[] {
	const rows: HallOfFameRow[] = [];
	for ( const first of page.firsts ) {
		const achievement = page.achievements.find( row => row.group === first.group );
		const tier = achievement?.tiers.find( row => row.tier === first.tier );
		if ( !achievement || !tier ) continue;
		const claimed = first.by.length > 0;
		rows.push( {
			goal: first.goal,
			title: titleById( page, first.title ),
			name: achievementTierName( achievement, tier ),
			text: tier.text,
			holders: claimed ? serverFirstHolders( first.by ) : "",
			date: claimed ? achievementDate( first.at ) : ""
		} );
	}
	return rows;
}

/*
================
hallOfFameCounts

The Server Firsts already won and all of them, for the Hall of Fame's
row in the column of categories.
================
*/
export function hallOfFameCounts( page: AchievementsWindow ): { done: number; total: number; } {
	const rows = hallOfFame( page );
	return { done: rows.filter( row => row.holders ).length, total: rows.length };
}

/*
================
titleServerFirst

The Hall of Fame's row of the Server First that gives this title, or
null when no Server First gives it.
================
*/
export function titleServerFirst( page: AchievementsWindow, title: TitleEntry ): HallOfFameRow | null {
	return hallOfFame( page ).find( row => row.title?.id === title.id ) ?? null;
}

/*
================
TextRun

One piece of a line in its own colour.
================
*/
export interface TextRun {
	readonly text: string;
	readonly color: UiQuad["color"];
}

/*
================
WrappedPiece

A piece of a wrapped line: its text, its colour, and how far right of the
line's start it stands.
================
*/
export interface WrappedPiece {
	readonly text: string;
	readonly color: UiQuad["color"];
	readonly x: number;
}

/*
================
wrapRuns

Pieces of different colours wrapped as one text into lines no wider than
width: a word that would cross the edge starts the next line, a word
wider than a whole line breaks at the glyph that does not fit (textLines'
rule), and the spaces at a line's start are dropped. Always one line at
least.
================
*/
export function wrapRuns(
	runs: readonly TextRun[],
	width: number,
	measure: ( value: string ) => number
): WrappedPiece[][] {
	const lines: WrappedPiece[][] = [ [] ];
	let x = 0;
	// A glyph or word joins the line's last piece when it has its colour.
	const place = ( text: string, color: UiQuad["color"], advance: number ) => {
		const line = lines[lines.length - 1]!, last = line[line.length - 1];
		if ( last && last.color === color ) line[line.length - 1] = { ...last, text: last.text + text };
		else line.push( { text, color, x } );
		x += advance;
	};
	const breakLine = () => {
		lines.push( [] );
		x = 0;
	};
	for ( const run of runs ) {
		for ( const token of run.text.split( /(\s+)/ ) ) {
			if ( !token ) continue;
			const advance = measure( token );
			if ( !token.trim() ) {
				if ( x > 0 && x + advance <= width ) place( token, run.color, advance );
				else if ( x > 0 ) breakLine();
				continue;
			}
			if ( x > 0 && x + advance > width ) breakLine();
			if ( advance <= width ) {
				place( token, run.color, advance );
				continue;
			}
			for ( const glyph of token ) {
				const step = measure( glyph );
				if ( x > 0 && x + step > width ) breakLine();
				place( glyph, run.color, step );
			}
		}
	}
	return lines;
}

/*
================
tierMarkColor

A tier's numeral: in the colour of the title it grants, so one sees at a
glance where the titles come; else green once done and
dimmed while open. Whether a title tier is done is told by its underline
(achievements-view.ts).
================
*/
export function tierMarkColor( page: AchievementsWindow, tier: AchievementTier ): UiQuad["color"] {
	const title = titleById( page, tier.title );
	if ( title ) return title.color;
	return tier.done ? CLASSIC_MENU_TONES.good : CLASSIC_MENU_DIM;
}
