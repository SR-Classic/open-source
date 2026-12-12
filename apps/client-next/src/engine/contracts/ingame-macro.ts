/*
===========================================================================

ingame-macro.ts - the shard's Ingame Macro: its settings, state and commands

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The macro runs
in the worker (runtime/.../ingame-macro/ingame-macro.ts) and presses what
the player could press. Its window (runtime/ui/hud/ingame-macro-hud.ts)
owns the settings and keeps them in the browser, per character; the worker
is handed them with the start and with every change made while it runs.
The gameplay snapshot carries the state only while a macro runs.

Auto Party is a part of its own: it looks after the player's party whether
a macro runs or not (runtime/.../ingame-macro/auto-party.ts), so it has its
own settings and its own word to the worker.

===========================================================================
*/

/*
================
IngameMacroStep

One place of the attack sequence: a learned skill, or the game's own Auto
Attack action (the Actions window's sword).
================
*/
export type IngameMacroStep =
	| { readonly kind: "attack"; }
	| { readonly kind: "skill"; readonly id: number; };

/*
================
IngameMacroPoint

A place in the world the player set as the middle of the macro's radius.
================
*/
export interface IngameMacroPoint {
	readonly regionId: number;
	readonly x: number;
	readonly y: number;
	readonly z: number;
}

/*
================
IngameMacroMode

What a running macro does. hunt: it fights every monster in its radius to
the end. lure: it presses a few steps at a monster, walks back to its
point and takes the next one, so the monsters gather there. buff: it
attacks nothing and only keeps its player's buffs active.
================
*/
export type IngameMacroMode = "hunt" | "lure" | "buff";

/*
================
IngameMacroDeath

What the macro does when its player dies. wait: it stays as it is and goes
on from its point once he was revived. scroll: it uses a resurrection
scroll from his bag and goes on; without one it waits as wait does. stop:
it ends, and the player lies where he fell. town: it sends him back to
town and ends.
================
*/
export type IngameMacroDeath = "wait" | "scroll" | "stop" | "town";

/*
================
IngameMacroPriority

Which monster inside the radius the macro takes next. closest: the one
nearest to the player. highest and lowest: the one with the most or the
least maximum hit points, which is how strong a monster is, never the hit
points it has left; among equals the nearest.
================
*/
export type IngameMacroPriority = "closest" | "highest" | "lowest";

/*
================
IngameMacroBerserk

Against which monsters the macro uses a full berserk gauge. never: none.
all: every monster. champion, giant and elite: a monster of that grade or
a stronger one. party: a party monster of any grade. unique: uniques only.
================
*/
export type IngameMacroBerserk = "never" | "all" | "champion" | "giant" | "party" | "elite" | "unique";

/*
================
IngameMacroSettings

point: the middle of the radius; null takes the place the player stands on
when he starts. radius is in metres around it. lureSteps: how many steps
the lure mode presses at one monster. imbue: the skill pressed whenever
its effect is gone, right before an attack (0 none). sequence: the attack
steps, worked through in order and then from the start again. upkeep: the
buffs kept active on the player, pressed again whenever one is gone.
priority and berserk are described at their types. pickup: the macro
picks up the drops it may take itself, for a player without a pickup pet.
repair: it uses a repair hammer from the bag when worn gear is nearly or
fully worn out. returnPotions: it uses a return scroll and ends when the
HP or the MP potions it started with are used up. returnIdle: the same
after that many minutes without experience or skill points (0 never).
party: what it does for the other members of his party. preset and spare
are the player's two skill presets: imbue, sequence and upkeep are those
of the preset in use (0 or 1), spare holds the other one's.
================
*/
export interface IngameMacroSettings {
	readonly point: IngameMacroPoint | null;
	readonly radius: number;
	readonly priority: IngameMacroPriority;
	readonly berserk: IngameMacroBerserk;
	readonly mode: IngameMacroMode;
	readonly lureSteps: number;
	readonly death: IngameMacroDeath;
	readonly pickup: boolean;
	readonly repair: boolean;
	// A unique monster inside the range is fought before every other, at
	// once, and is not left for another monster.
	readonly unique: boolean;
	readonly returnPotions: boolean;
	readonly returnIdle: number;
	readonly imbue: number;
	readonly sequence: readonly IngameMacroStep[];
	readonly upkeep: readonly number[];
	readonly party: IngameMacroParty;
	readonly weapons: IngameMacroWeapons;
	readonly preset: number;
	readonly spare: IngameMacroSkillSet;
}

/*
================
IngameMacroSkillSet

The skill lists one preset holds: the imbue, the attack sequence and the
self buffs. The party's skills belong to no preset.
================
*/
export interface IngameMacroSkillSet {
	readonly imbue: number;
	readonly sequence: readonly IngameMacroStep[];
	readonly upkeep: readonly number[];
}

/*
================
IngameMacroWeapons

The player's two weapon sets, by the quick slots their items lie on (1 to
40 on the bars F1 to F4, 0 none): the main weapon and its shield, the
second weapon and its shield. mode says when the macro changes the set,
by pressing its quick slots:

	off     never; the macro does not touch the weapon;
	smooth  as seldom as it can: for a buff that is due, and when no skill
	        of the worn weapon can be pressed; it goes back to the main
	        weapon as soon as one of its skills can be pressed again;
	strict  by the order of the attack sequence: whenever the next skill
	        that can be pressed needs the other set.

With no slot named the macro never touches the weapon either.
================
*/
export type IngameMacroWeaponMode = "off" | "smooth" | "strict";

export interface IngameMacroWeapons {
	readonly mode: IngameMacroWeaponMode;
	readonly main: number;
	readonly mainShield: number;
	readonly second: number;
	readonly secondShield: number;
}

/*
================
IngameMacroParty

What the macro does for the other members of the player's party. revive:
the resurrection skill it raises a dead member with (0 none); the player
picks it, since each of them raises members up to its own level only.
everyone: the skills kept active on every member. members: the skills
kept active on one member more, by his name; a name stays listed while
its player is not in the party.
================
*/
export interface IngameMacroParty {
	readonly revive: number;
	readonly everyone: readonly number[];
	readonly members: readonly IngameMacroPartyMember[];
}

export interface IngameMacroPartyMember {
	readonly name: string;
	readonly skills: readonly number[];
}

/*
================
IngameMacroAutoPartyAccept

Whose invitation, or whose request to join, Auto Party answers with a yes:
nobody's, only that of a player on the list, or everyone's. It never says
no: what it does not accept stays a question for the player.
================
*/
export type IngameMacroAutoPartyAccept = "none" | "list" | "all";

/*
================
IngameMacroAutoParty

What Auto Party does while it is on. names: the player's list, by
character name.

As the party's leader, or without a party: invite invites the players of
the list who stand near; expShare, itemShare and memberInvite are the
party such an invitation forms. listing keeps an entry in the game's party
matching, with title, purpose (0 hunting, 1 quest, 2 trade, 3 thief) and
the levels min to max, as the player would enter them there; requests is
whose request to join through it is accepted.

As a member: accept is whose invitation is accepted. leader names the one
leader the player wants: every other party is left again. With a leader
named, the character invites nobody and puts up no entry.
================
*/
export interface IngameMacroAutoParty {
	readonly on: boolean;
	readonly names: readonly string[];
	readonly invite: boolean;
	readonly expShare: boolean;
	readonly itemShare: boolean;
	readonly memberInvite: boolean;
	readonly listing: boolean;
	readonly title: string;
	readonly purpose: number;
	readonly min: number;
	readonly max: number;
	readonly requests: IngameMacroAutoPartyAccept;
	readonly accept: IngameMacroAutoPartyAccept;
	readonly leader: string;
}

/*
================
IngameMacroState

running: a macro runs. notice: why the shard did not let one start, or
stopped it, in the shard's own words; it stays until the player asks to
start again. autoParty: Auto Party is on in the worker. potions: the
worker holds the player's potion plan. The snapshot carries the state
only while there is one of the four.
================
*/
export interface IngameMacroState {
	readonly running: boolean;
	readonly notice?: string;
	readonly autoParty?: boolean;
	readonly potions?: boolean;
}

/*
================
PotionPlan

The player's own Auto Potion window (foundation potion-plan.ts): one row
per thing used by itself. on: the row's tick. percent: the share of the
bar at or under which the row acts (rows without a bar ignore it). item:
the kind of item the player dragged into the row's place, as its
reference id (0 none). detect: when a row's own item is used up, or none
was given, the row takes the first fitting item of the inventory.
================
*/
export type PotionPlanRow =
	| "hp"
	| "mp"
	| "vigorHp"
	| "vigorMp"
	| "cure"
	| "purify"
	| "petRevive"
	| "petSummon"
	| "petHp"
	| "petCure"
	| "petHunger"
	| "rideHp";
export interface PotionPlanEntry {
	readonly on: boolean;
	readonly percent: number;
	readonly item: number;
}
export interface PotionPlan {
	readonly detect: boolean;
	readonly rows: Readonly<Record<PotionPlanRow, PotionPlanEntry>>;
}

/*
================
PotionPlanMaximum

The full health of one of the player's companions, which only the window's
side can work out (its reference row and its level).
================
*/
export interface PotionPlanMaximum {
	readonly gid: number;
	readonly maxHp: number;
}

/*
================
IngameMacroCommand

The player's word to the macro: start it with these settings, hand a
running one new settings, or stop it; and Auto Party's settings, handed
over whenever they change and when a world is entered; and the potion
plan with the companions' full health, handed over the same way.
================
*/
export type IngameMacroCommand =
	| {
		readonly kind: "ingame-macro";
		readonly operation: "potions";
		readonly potions: PotionPlan;
		readonly maxima: readonly PotionPlanMaximum[];
	}
	| { readonly kind: "ingame-macro"; readonly operation: "auto-party"; readonly autoParty: IngameMacroAutoParty; }
	| { readonly kind: "ingame-macro"; readonly operation: "start"; readonly settings: IngameMacroSettings; }
	| { readonly kind: "ingame-macro"; readonly operation: "settings"; readonly settings: IngameMacroSettings; }
	| { readonly kind: "ingame-macro"; readonly operation: "stop"; };
