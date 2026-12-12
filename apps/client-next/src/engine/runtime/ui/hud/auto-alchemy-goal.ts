/*
===========================================================================

auto-alchemy-goal.ts - what an entry of the Auto Alchemy list asks for

Port-only, not native (server SRO_SR_CLASSIC_AUTO_ALCHEMY). The goal the
window sets for an item, the list's entries and notes, and how the window
words them and tells them to the server. Plain data and functions; the
window (auto-alchemy-hud.ts) owns the state.

===========================================================================
*/
import {
	AUTO_ALCHEMY_STATUS,
	type AutoAlchemyHelp,
	type AutoAlchemyOptions,
	type AutoAlchemyTask
} from "@/engine/contracts/auto-alchemy";
import type { InventoryItem } from "@/engine/contracts/gameplay";
import {
	autoAlchemyFollow,
	autoAlchemySight,
	type AutoAlchemySight,
	type AutoAlchemyStat
} from "@/engine/foundation/gameplay/auto-alchemy";
import { alchemyOptionLabel } from "@/engine/foundation/ui/alchemy-result";

// The helps, in the order the window shows them; from is the plus a help
// starts with when the player ticks it first (the usual choice).
export const HELPS: readonly { readonly help: AutoAlchemyHelp; readonly name: string; readonly from: number; }[] = [
	{ help: "powder", name: "Lucky Powder", from: 0 },
	{ help: "luck", name: "Lucky Stone", from: 4 },
	{ help: "steady", name: "Steady Stone", from: 5 },
	{ help: "astral", name: "Astral Stone", from: 4 },
	{ help: "immortal", name: "Immortal Stone", from: 5 }
];

/*
================
Goal

What is being set for the item in the window: the plus (0 none), the plus
each ticked help is used from, and per stat and option the chosen value.
================
*/
export interface Goal {
	readonly plus: number;
	readonly helps: Readonly<Partial<Record<AutoAlchemyHelp, number>>>;
	readonly stats: ReadonlyMap<number, number>;
	readonly blues: ReadonlyMap<number, number>;
}

export const NO_GOAL: Goal = { plus: 0, helps: {}, stats: new Map(), blues: new Map() };

/*
================
Entry

One line of the list: the item, its name, its goal and what could be set
for it, with the white stats it had then (their percentages name the goal).
id stays the entry's through every change of the list. gone says the bag
no longer holds it.
================
*/
export interface Entry {
	readonly id: number;
	readonly sight: AutoAlchemySight;
	readonly name: string;
	readonly goal: Goal;
	readonly options: AutoAlchemyOptions;
	readonly stats: readonly AutoAlchemyStat[];
	readonly gone: boolean;
}

/*
================
Note

An entry the list is done with: it reached its goal, ran out of elixirs
for the plus, or was destroyed (an AUTO_ALCHEMY_STATUS word).
================
*/
export interface Note {
	readonly entry: Entry;
	readonly status: number;
}

/*
================
goalTask

An entry as the server is told it.
================
*/
export function goalTask( sight: AutoAlchemySight, goal: Goal ): AutoAlchemyTask {
	return {
		slot: sight.slot,
		refObjId: sight.refObjId,
		plus: goal.plus,
		helps: goal.plus ? goal.helps : {},
		stats: [ ...goal.stats ].map( ( [index, value] ) => ({ index, value }) ),
		blues: [ ...goal.blues ].map( ( [id, value] ) => ({ id, value }) )
	};
}

/*
================
goalWords

An entry's goal in a few words.
================
*/
export function goalWords( goal: Goal ): string {
	const count = ( n: number, one: string, many: string ) => n ? [ n === 1 ? "1 " + one : n + " " + many ] : [];
	return [
		...(goal.plus ? [ "+" + goal.plus ] : []),
		...count( goal.stats.size, "stat", "stats" ),
		...count( goal.blues.size, "blue stat", "blue stats" )
	].join( ", " );
}

/*
================
goalAims

What an entry's goal sets, in the window's words: "+7", "Phy. atk. pwr.
41%", "Str +5". plus false leaves the plus out.
================
*/
export function goalAims( entry: Entry, plus: boolean, copy: ( key: string ) => string ): string[] {
	const goal = entry.goal;
	return [
		...(plus && goal.plus ? [ "+" + goal.plus ] : []),
		...[ ...goal.stats ].flatMap( ( [index, value] ) => {
			const stat = entry.stats.find( row => row.index === index ),
				choice = stat?.choices.find( row => row.value === value );
			return stat && choice ? [ copy( stat.key ) + " " + choice.percent + "%" ] : [];
		} ),
		...[ ...goal.blues ].flatMap( ( [id, value] ) => {
			const blue = entry.options.blues.find( row => row.id === id );
			return blue ? [ alchemyOptionLabel( blue.name, copy ) + " +" + value ] : [];
		} )
	];
}

/*
================
noteWords

A note's line and its tone: what the entry reached, that the elixirs ran
out before its plus, or that the item was destroyed.
================
*/
export function noteWords(
	note: Note,
	copy: ( key: string ) => string
): { text: string; tone: "good" | "warn" | "bad"; } {
	if ( note.status === AUTO_ALCHEMY_STATUS.broken ) return { text: "Destroyed", tone: "bad" };
	if ( note.status === AUTO_ALCHEMY_STATUS.short ) {
		const rest = goalAims( note.entry, false, copy );
		return {
			text: (rest.length ? "Reached " + rest.join( ", " ) + "; n" : "N") + "o elixirs left for +" +
				note.entry.goal.plus,
			tone: "warn"
		};
	}
	return { text: "Reached " + goalAims( note.entry, true, copy ).join( ", " ), tone: "good" };
}

/*
================
hasGoal
================
*/
export function hasGoal( goal: Goal ): boolean {
	return goal.plus > 0 || goal.stats.size > 0 || goal.blues.size > 0;
}

/*
================
stepped

The choice one step up or down from the chosen one; below the first there
is none (undefined).
================
*/
export function stepped( choices: readonly number[], chosen: number | undefined, up: boolean ): number | undefined {
	const at = chosen === undefined ? -1 : choices.indexOf( chosen );
	return choices[Math.min( choices.length - 1, at + (up ? 1 : -1) )];
}

/*
================
followEntries

Which item of the bag each entry means now (autoAlchemyFollow); the same
list when nothing changed. An entry whose item lies unchanged on its slot
keeps it first, so another whose item a fuse changed cannot take it for
its own (several items of one kind). running says the
list runs: nothing of it can move then.
================
*/
export function followEntries(
	entries: readonly Entry[],
	bag: readonly InventoryItem[],
	running: boolean
): readonly Entry[] {
	const kept = new Set(
		entries.flatMap( entry => {
			const here = entry.gone ? undefined : bag.find( item => item.slot === entry.sight.slot );
			return here && here.refObjId === entry.sight.refObjId &&
					autoAlchemySight( here ).look === entry.sight.look ?
				[ entry.sight.slot ] :
				[];
		} )
	);
	const taken = new Set<number>();
	let changed = false;
	const followed = entries.map( entry => {
		const own = !entry.gone && kept.has( entry.sight.slot ) && !taken.has( entry.sight.slot ),
			blocked = new Set( [ ...taken, ...[ ...kept ].filter( slot => slot !== entry.sight.slot || !own ) ] );
		const seen = autoAlchemyFollow( entry.sight, bag, blocked, running );
		if ( seen ) taken.add( seen.slot );
		if ( seen === entry.sight && !entry.gone ) return entry;
		changed ||= !!seen || !entry.gone;
		return { ...entry, sight: seen ?? entry.sight, gone: !seen };
	} );
	return changed ? followed : entries;
}
