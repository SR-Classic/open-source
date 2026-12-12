/*
===========================================================================

titles.ts - SR-Classic achievements and titles as the worker publishes them

Port-only, not native, off by default (server
SRO_SR_CLASSIC_ACHIEVEMENTS). Goals are grouped into achievements of one
or more tiers; a tier may pay items and a title, and may carry a Server
First: a title that exists only once, won by the first
character on the server to finish that goal. A character wears one of
his titles in front of his name, on the nameplate, in the character
window's name bar and, where the title allows it, in chat, each title in
its own colour. The worker decodes two port-only frames
(runtime/.../titles/titles.ts): the roster of the online characters that
wear a title (0x3FF2) and the player's own catalogue of achievements and
titles (0x3FF3). The gameplay snapshot carries both under `titles` once
either arrived; without the server setting no frame arrives and the
snapshot has no such field: the original game, no title, no window.

===========================================================================
*/

/*
================
TitleColor

A title's colour as the UI draws it: red, green, blue and alpha from 0 to
1, alpha always 1. The wire carries "#rrggbb"; the worker turns it into
this once.
================
*/
export type TitleColor = readonly [number, number, number, number];

/*
================
TitleBadge

The title a character wears: its text, its colour, and whether it also
stands before his name in chat (the table decides per title; the
nameplate shows every worn title).
================
*/
export interface TitleBadge {
	readonly text: string;
	readonly color: TitleColor;
	readonly chat: boolean;
}

/*
================
TitleSource

The first goal that grants a title: its achievement's group and the tier.
================
*/
export interface TitleSource {
	readonly group: string;
	readonly tier: number;
}

/*
================
TitleEntry

One title of the player's catalogue, in the table's order. from is null
for an owned title no active goal grants any more.
================
*/
export interface TitleEntry {
	readonly id: number;
	readonly name: string;
	readonly color: TitleColor;
	readonly chat: boolean;
	readonly owned: boolean;
	readonly from: TitleSource | null;
}

/*
================
AchievementItem

An item a tier pays: its reference id, how many, and its name from the
item references the client holds ("" until that reference arrived).
================
*/
export interface AchievementItem {
	readonly id: number;
	readonly count: number;
	readonly name: string;
}

/*
================
AchievementTier

One goal of an achievement: its tier (1..), what to do, the count to
reach, when it was finished (unix ms, 0 while open), the level cap it
waits for (0 for none), its points, the title it grants (0 for none), the
items it pays, and its Server First: the title the first to finish it
wins (0 for none), who won it (several for a party) and when (unix ms; no
names and 0 while unclaimed).
================
*/
export interface AchievementTier {
	readonly id: number;
	readonly tier: number;
	readonly text: string;
	readonly count: number;
	readonly done: number;
	readonly cap: number;
	readonly points: number;
	readonly title: number;
	readonly items: readonly AchievementItem[];
	readonly first: number;
	readonly firstBy: readonly string[];
	readonly firstAt: number;
}

/*
================
ServerFirst

One Server First goal of the Hall of Fame (port-only, not native): the goal,
its achievement's group and tier, the title it
gives, the character(s) that won it (a world boss's whole party wins
together) and when (unix ms). by is empty and at 0 while unclaimed.
================
*/
export interface ServerFirst {
	readonly goal: number;
	readonly group: string;
	readonly tier: number;
	readonly title: number;
	readonly by: readonly string[];
	readonly at: number;
}

/*
================
Achievement

One achievement (a group of tiers): its name, its category, the player's
count toward it (kills, successes, fails, his level or his best plus) and
its tiers in ascending order.
================
*/
export interface Achievement {
	readonly group: string;
	readonly name: string;
	readonly category: string;
	readonly have: number;
	readonly tiers: readonly AchievementTier[];
}

/*
================
AchievementsWindow

The player's own catalogue as the server last told it: the worn title's
id (0 for none), his points, the finished and active goals, the
categories that have goals (in the table's fixed order), every title,
every achievement and every Server First goal in the table's order (the
Hall of Fame).
================
*/
export interface AchievementsWindow {
	readonly worn: number;
	readonly points: number;
	readonly done: number;
	readonly total: number;
	readonly categories: readonly string[];
	readonly titles: readonly TitleEntry[];
	readonly achievements: readonly Achievement[];
	readonly firsts: readonly ServerFirst[];
}

/*
================
TitlesState

The roster maps a character's stored name to the title he wears; it is
the same object until it changes, so a layout keyed on it does nothing
for an unchanged roster. window is null until the server first answered
a request for it.
================
*/
export interface TitlesState {
	readonly roster: ReadonlyMap<string, TitleBadge>;
	readonly window: AchievementsWindow | null;
}

/*
================
TitlesCommand

What the window asks the worker to send: the catalogue, to wear an
owned title, or to take the worn one off.
================
*/
export type TitlesCommand =
	| { readonly kind: "titles-open"; }
	| { readonly kind: "titles-wear"; readonly id: number; }
	| { readonly kind: "titles-remove"; };
