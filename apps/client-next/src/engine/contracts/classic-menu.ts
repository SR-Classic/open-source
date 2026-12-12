/*
===========================================================================

classic-menu.ts - the shard's own in-game menu as the worker publishes it

Port-only, not native (server SRO_SR_CLASSIC_MENU). The worker decodes the
port-only 0x3FE0 and 0x3FE1 frames into this shape
(runtime/.../classic-menu/classic-menu.ts); the gameplay snapshot carries
the latest one and the menu's HUD draws it. It lives apart from
gameplay.ts because nothing else in the gameplay plane reads it: one
optional feature, one contract.

The server decides what is listed. An entry the player may not see never
arrives, so nothing here names a condition.

===========================================================================
*/

/*
================
ClassicMenuEntry

One line of the menu: its number on the server, its title, the picture
(a path under the interface art, as the table names it) and what a click
opens. "page" is a text page the server sends on request; "link" is a web
address the browser opens in a new tab, always https (the server and the
worker both refuse anything else); "table" is a list the server builds
when the entry is opened (the uniques, the events, the rankings); "lobby"
is the Battleground, a tab per category and a card per game mode; "macro"
is the shard's Ingame Macro, which a click starts or stops in the worker
and the server lists only when it offers one.
================
*/
export interface ClassicMenuEntry {
	readonly id: number;
	readonly title: string;
	readonly icon: string;
	readonly kind: "page" | "link" | "table" | "lobby" | "macro";
	readonly url?: string;
}

/*
================
ClassicMenuLine

One line of a text page: a heading or a paragraph. An empty paragraph is
a blank line.
================
*/
export interface ClassicMenuLine {
	readonly style: "head" | "text";
	readonly text: string;
}

/*
================
ClassicMenuPage

The text page the server last answered with. sequence grows with every
answer, so the same page opened twice is still a new answer.
================
*/
export interface ClassicMenuPage {
	readonly entry: number;
	readonly title: string;
	readonly lines: readonly ClassicMenuLine[];
	readonly sequence: number;
}

/*
================
ClassicMenuCell

One cell of a list. The tone is a colour class the server chose: "good"
(alive, open), "bad" (dead, closed), "warn" (soon), "self" (the reader's
own row on a ranking).
================
*/
export interface ClassicMenuCell {
	readonly text: string;
	readonly tone?: "good" | "bad" | "warn" | "self";
}

/*
================
ClassicMenuColumn

One column of a list: its heading, its width in interface pixels and
where its cells sit in that width.
================
*/
export interface ClassicMenuColumn {
	readonly title: string;
	readonly width: number;
	readonly align: "left" | "center" | "right";
}

/*
================
ClassicMenuTable

The list the server last answered with: finished text, a snapshot of the
moment it was asked for. Every row has one cell per column. A list with
several views (the boards of a ranking) names them in tabs, and tab is
the view this answer holds; a list with one view has no tabs. sequence
grows with every answer, as a page's does.
================
*/
export interface ClassicMenuTable {
	readonly entry: number;
	readonly title: string;
	readonly tabs: readonly { readonly id: number; readonly title: string; }[];
	readonly tab: number;
	readonly columns: readonly ClassicMenuColumn[];
	readonly rows: readonly (readonly ClassicMenuCell[])[];
	readonly note: string;
	readonly sequence: number;
}

/*
================
ClassicMenuCard

One game mode of the lobby's open tab, finished by the server: what it
is (title, picture, subtitle), what it does now (status word with a tone,
one line), how full it is (have of its max places; need is how many it
takes to start, and need 0 has no bar)
and its button (action is the label; an empty one has no button).
================
*/
export interface ClassicMenuCard {
	readonly id: number;
	readonly title: string;
	readonly icon: string;
	readonly subtitle: string;
	readonly status: string;
	readonly tone?: "good" | "bad" | "warn" | "self";
	readonly have: number;
	readonly need: number;
	readonly max: number;
	readonly line: string;
	readonly action: string;
	readonly enabled: boolean;
}

/*
================
ClassicMenuLobby

The lobby the server last answered with: the categories as tabs, the open
one and its cards. sequence grows with every answer.
================
*/
export interface ClassicMenuLobby {
	readonly entry: number;
	readonly title: string;
	readonly tabs: readonly { readonly id: number; readonly title: string; }[];
	readonly tab: number;
	readonly cards: readonly ClassicMenuCard[];
	readonly note: string;
	readonly sequence: number;
}

/*
================
ClassicMenuMatchRow

One player on the board of a running team match. masteries are the ids of
his two most trained masteries (0 for none); left marks a player who is
no longer inside.
================
*/
export interface ClassicMenuMatchRow {
	readonly name: string;
	readonly race: "CH" | "EU";
	readonly masteries: readonly [number, number];
	readonly guild: string;
	readonly team: 0 | 1;
	readonly kills: number;
	readonly deaths: number;
	readonly assists: number;
	// Capture points of a Conquest he helped to take; 0 in a deathmatch.
	readonly captures: number;
	readonly left: boolean;
}

/*
================
ClassicMenuMatchPoint

One capture point of a Conquest (server action/conquest.go): where it is
in the world and how far it reaches, who owns it and who is taking it (-1
is nobody), how much of the time it needs has been stood, whether both
teams stand in it, and whether the player himself stands in it.
progressMs is the count at the board; while the count runs, runningSince
is the worker's clock at that board, so the count of this moment is
progressMs plus the time since. It is 0 while the count waits.
================
*/
export interface ClassicMenuMatchPoint {
	readonly name: string;
	readonly regionId: number;
	readonly x: number;
	readonly y: number;
	readonly z: number;
	readonly radius: number;
	readonly owner: -1 | 0 | 1;
	readonly taker: -1 | 0 | 1;
	readonly progressMs: number;
	readonly needMs: number;
	readonly runningSince: number;
	readonly contested: boolean;
	readonly inside: boolean;
	// What a team's count in the point is called ("" = capturing), the
	// line a player reads who stands in his own team's point while nothing
	// counts ("" = the Conquest's), and whether this is the circle of a
	// lying flag (server action/flagrun.go).
	readonly verb: string;
	readonly idle: string;
	readonly flag: boolean;
}

/*
================
ClassicMenuMatchCarrier

Who carries the flag of a Capture the Flag: his name, his object id in
the world, his team, and whether the player himself is he.
================
*/
export interface ClassicMenuMatchCarrier {
	readonly name: string;
	readonly gid: number;
	readonly team: 0 | 1;
	readonly self: boolean;
}

/*
================
ClassicMenuMatch

The board of the team match the player is inside (0x3FE4, Team
Deathmatch): his own team, the two teams' scores and one row per player.
endsAt is when the match's clock runs out and expiresAt when the board is
no longer shown, both on the worker's clock (the snapshot's
simulationTimeMs). result is empty while the match runs; CANCELLED is a
match that ended early because a team was empty. sequence grows with
every board.
================
*/
export interface ClassicMenuMatch {
	readonly title: string;
	readonly team: 0 | 1;
	readonly score: readonly [number, number];
	readonly endsAt: number;
	readonly expiresAt: number;
	// When the dead player is revived at his camp, on the same clock; 0
	// while he lives.
	readonly respawnAt: number;
	readonly result: "" | "WIN" | "LOSE" | "DRAW" | "CANCELLED";
	readonly rows: readonly ClassicMenuMatchRow[];
	// The score that ends the match at once, 0 for a match only its clock
	// ends, and the capture points of a Conquest (none in a deathmatch).
	readonly goal: number;
	readonly points: readonly ClassicMenuMatchPoint[];
	// The carrier of the flag, null while nobody carries one.
	readonly carrier: ClassicMenuMatchCarrier | null;
	// A match of rounds (Tag Team, server action/tagteam.go): the round
	// that runs or comes next of how many (rounds 0 = no rounds), when the
	// pause before it ends on the worker's clock (0 while a round runs),
	// and down for a player who lies dead with no way back into the round.
	readonly round: number;
	readonly rounds: number;
	readonly pauseEndsAt: number;
	readonly down: boolean;
	// A line the match shows in the middle of the screen while it holds
	// (who took the round that was just decided); "" for none.
	readonly notice: string;
	readonly sequence: number;
}

/*
================
ClassicMenuState

The menu as the server last listed it, and the last page and the last
list it sent. Absent
from the snapshot until a menu frame arrives: a shard without the menu
never sends one, and the client then shows no menu at all.
================
*/
export interface ClassicMenuState {
	readonly entries: readonly ClassicMenuEntry[];
	readonly page: ClassicMenuPage | null;
	readonly table: ClassicMenuTable | null;
	readonly lobby: ClassicMenuLobby | null;
	readonly match: ClassicMenuMatch | null;
	// Port-only (server SRO_SR_CLASSIC_KILL_FEED): the last lines of the
	// running match's feed, oldest first. Absent until a feed frame comes.
	readonly feed?: readonly ClassicMenuFeedLine[];
}

/*
================
ClassicMenuFeedLine

One line of a Battleground match's feed (0x3FEA), as the server told it:
actor did it, on side actorTeam (0 red, 1 blue). A kill names its target
and his side, the step of the killer's multi-kill (2 double ... 6 and more
godlike; 0 none) and whether it was the match's first. A streak carries its
count, a conquered point its place. at is the worker's clock at arrival,
which the line's fade is counted from; sequence rises with every line.
================
*/
export type ClassicMenuFeedKind = "kill" | "streak" | "flagPickup" | "flagDrop" | "flagCapture" | "point";

export interface ClassicMenuFeedLine {
	readonly sequence: number;
	readonly at: number;
	readonly kind: ClassicMenuFeedKind;
	readonly actor: string;
	readonly actorTeam: 0 | 1;
	readonly target: string;
	readonly targetTeam: 0 | 1;
	readonly place: string;
	readonly step: number;
	readonly streak: number;
	readonly first: boolean;
}
