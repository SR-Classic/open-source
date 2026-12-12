/*
===========================================================================

tower-layout.ts - the pure rules of the Tower of Death's display

Port-only, not native (server game/tower, SRO_SR_CLASSIC_TOWER). Whether a
published climb is still to be shown, whether it rests and which choice a
button of the rest stands for, and how strong the monsters around
the player are: the client derives a monster's full health from the game's
own tables, so inside a climb it must scale that by the floor's strength
or every health gauge would stay full until the monster is nearly dead. No
state and no drawing: tower-hud.ts draws, the health gauges ask.

===========================================================================
*/
import type { TowerChoice, TowerState } from "@/engine/contracts/tower";

// A monster as the game ships it stands at this percent.
export const TOWER_NATIVE_PERCENT = 100;

// The player's word at a rest, as the server reads it (game/tower/wire.go).
export const TOWER_CONTINUE: TowerChoice = 1;
export const TOWER_LEAVE: TowerChoice = 2;

// The two buttons of a rest and the one that closes a result.
export const TOWER_CONTINUE_ID = "tower-continue";
export const TOWER_LEAVE_ID = "tower-leave";
export const TOWER_RESULT_CLOSE_ID = "tower-result-close";
// Unfolds and folds the secured reward's items during the fight.
export const TOWER_SECURED_TOGGLE_ID = "tower-secured-toggle";
// The cells of the reward's items, in the rest and in the result: the
// prefix is followed by the item's place among TowerState.rewards.
export const TOWER_REWARD_ITEM_PREFIX = "tower-reward-item:";

/*
================
towerResultOpen

Whether the finished climb's result window is to be shown: the server
named the result (id) and the player has not closed that one. closedId is
the id of the last result he closed.
================
*/
export function towerResultOpen( tower: TowerState, closedId: number ): boolean {
	return tower.result !== "" && tower.id > 0 && tower.id !== closedId;
}

/*
================
towerResting

Whether the climb rests at now: the player decides to go on or to leave.
================
*/
export function towerResting( tower: TowerState, now: number ): boolean {
	return !tower.result && tower.restEndsAt > 0 && now < tower.restEndsAt;
}

/*
================
towerChoiceOf

The choice a pressed control stands for, or null for any other control.
================
*/
export function towerChoiceOf( id: string ): TowerChoice | null {
	if ( id === TOWER_CONTINUE_ID ) return TOWER_CONTINUE;
	if ( id === TOWER_LEAVE_ID ) return TOWER_LEAVE;
	return null;
}

/*
================
towerLive

The climb to show at now, or null: none is published, or the published
one is too old (the server repeats a running climb every second).
================
*/
export function towerLive( tower: TowerState | undefined, now: number ): TowerState | null {
	return tower && now < tower.expiresAt ? tower : null;
}

/*
================
towerHpPercent

The strength of the monsters around the player: the floor's while he
climbs, the game's own everywhere else. A finished climb's last state is
kept to be read; its monsters are gone.
================
*/
export function towerHpPercent( tower: TowerState | undefined ): number {
	return tower && !tower.result ? tower.hpPercent : TOWER_NATIVE_PERCENT;
}

/*
================
towerMaxHp

A monster's reference health as it stands around the player: scaled by
the floor's strength inside a climb, untouched everywhere else. The server
rounds down and never below 1 (monster.Instance.EffectiveMaxHP); the grade
multiplies after, on both sides.
================
*/
export function towerMaxHp( maxHp: number, tower: TowerState | undefined ): number {
	const percent = towerHpPercent( tower );
	return percent === TOWER_NATIVE_PERCENT ? maxHp : maxHp * percent / TOWER_NATIVE_PERCENT;
}

// A colour of a reward window's text: red, green, blue, alpha.
export type RewardWindowColor = readonly [number, number, number, number];

/*
================
RewardWindow

What a reward window shows: its title, the lines under it, the heading
over the items, the items, when it closes by itself, and the ids of its
close button and of its item cells. The Tower of Death's result and a
world boss's reward (world-boss-hud.ts) are both one.
================
*/
export interface RewardWindow {
	readonly title: string;
	readonly lines: readonly { readonly text: string; readonly color: RewardWindowColor; }[];
	readonly heading: { readonly text: string; readonly color: RewardWindowColor; };
	readonly rewards: readonly import("@/engine/contracts/tower").TowerRewardLine[];
	readonly closesAt: number;
	readonly closeId: string;
	readonly itemPrefix: string;
}
