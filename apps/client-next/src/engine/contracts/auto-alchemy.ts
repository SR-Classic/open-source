/*
===========================================================================

auto-alchemy.ts - what the Auto Alchemy window and the worker tell each other

Port-only, not native (server SRO_SR_CLASSIC_AUTO_ALCHEMY). While an Auto
Alchemy Scroll runs, the server fuses a list of the player's items toward
the goals he set for each, with the materials of his bag. Everything is
the server's to judge; the client names items and goals and shows what it
is told.

===========================================================================
*/

/*
================
AutoAlchemyHelp

What can be used beside an elixir, each from a plus the player chooses.
================
*/
export type AutoAlchemyHelp = "powder" | "luck" | "steady" | "astral" | "immortal";

/*
================
AutoAlchemyTask

What the player asks of the item on one bag slot. plus 0 leaves the plus
alone; a help that is missing is not used. A stat's value is the least
stored value (1 to 31) that will do, a blue option's the least amount.
================
*/
export interface AutoAlchemyTask {
	readonly slot: number;
	readonly refObjId: number;
	readonly plus: number;
	readonly helps: Readonly<Partial<Record<AutoAlchemyHelp, number>>>;
	readonly stats: readonly { readonly index: number; readonly value: number; }[];
	readonly blues: readonly { readonly id: number; readonly value: number; }[];
}

/*
================
AutoAlchemyOptions

What the server says can be set for the item on a slot: the highest plus,
the helps it takes, the white stats a stone exists for (by their place in
the variance word), and the blue options with the values their stones
give. ok is false for an item alchemy does not take.
================
*/
export interface AutoAlchemyOptions {
	readonly slot: number;
	readonly refObjId: number;
	readonly ok: boolean;
	readonly plus: number;
	readonly helps: readonly AutoAlchemyHelp[];
	readonly stats: readonly number[];
	readonly blues: readonly {
		readonly id: number;
		readonly name: string;
		readonly now: number;
		readonly values: readonly number[];
	}[];
}

/*
================
AutoAlchemyState

The snapshot's part, present only on a shard with Auto Alchemy. endsAt is
when the scroll runs out and turnAt when the present fuse began its wait
of holdMs (or, between two fuses, when the pause began), both on the
worker's clock. charging says a fuse waits; for its first cancelMs it may
be called off, and stopping says the run ends after it. at and status
belong to the list that runs, or ran last: one AUTO_ALCHEMY_STATUS word
per task. asks counts the times the server asked whether stones with
assimilation may be used.
================
*/
export interface AutoAlchemyState {
	readonly endsAt: number;
	readonly running: boolean;
	readonly at: number;
	readonly tries: number;
	readonly status: readonly number[];
	readonly holdMs: number;
	readonly turnAt: number;
	readonly charging: boolean;
	readonly cancelMs: number;
	readonly stopping: boolean;
	readonly options: AutoAlchemyOptions | null;
	readonly asks: number;
}

// The status words of a task.
export const AUTO_ALCHEMY_STATUS = { waiting: 0, working: 1, done: 2, short: 3, broken: 4 } as const;

/*
================
AutoAlchemyCommand

The player's word: what can be set for the item on this slot, start this
list (confirmed: also with stones that have assimilation), stop.
================
*/
export type AutoAlchemyCommand =
	| { readonly kind: "auto-alchemy"; readonly operation: "options"; readonly slot: number; }
	| {
		readonly kind: "auto-alchemy";
		readonly operation: "start";
		readonly confirmed: boolean;
		readonly tasks: readonly AutoAlchemyTask[];
	}
	| { readonly kind: "auto-alchemy"; readonly operation: "stop"; };
