/*
===========================================================================

tower.ts - the Tower of Death as the worker publishes it

Port-only, not native (server game/tower, SRO_SR_CLASSIC_TOWER). While the
player climbs, the server sends the state of his climb (0x3FE5) and the
worker publishes it; the UI draws the display from it and nothing else.
Absent on a shard without the tower and whenever the player is not inside.
At a rest (after every fifth floor) the player answers with a choice.

===========================================================================
*/

// The words a finished climb says ("" while it runs).
export type TowerResult = "" | "DEATH" | "TIME" | "TOP" | "LEFT";

// Where a paid item went: "" is the bag.
export type TowerRewardPlace = "" | "STORAGE" | "LOST";

/*
================
TowerRewardLine

One item a finished climb paid: its name, how many, its plus (0 for
none) and where it went. item is the item itself as the inventory draws
one (picture, tooltip), when the server sent it.
================
*/
export interface TowerRewardLine {
	readonly name: string;
	readonly count: number;
	readonly plus: number;
	readonly where: TowerRewardPlace;
	readonly item?: import("./gameplay").InventoryItem;
}

// The player's word at a rest: 1 goes on, 2 leaves with what is secured.
export type TowerChoice = 1 | 2;

/*
================
TowerState

The climb the player is inside. The moments are on the worker's clock (the
snapshot's simulationTimeMs): fightAt is when the floor's first wave
comes, endsAt when the floor's clock runs out, expiresAt when the state is
too old to show (the server repeats it every second, so a state that old
means the climb is gone). restEndsAt is when a rest is over (0 outside
one): during it floor is the floor just passed and no clock runs. boss
says the floor's boss stands. hpPercent is the strength of the floor's
monsters, or of its boss once he stands: the game's tables hold a
monster's health at 100. reward says in one line what the secured floor
pays ("" for nothing). best is the highest floor the character has ever
passed (0 for none), this climb included.

A finished climb (result set) also carries id, which names this one
result while the server sends it again, closesAt, when its window closes
by itself, and rewards, what the climb paid. At a rest rewards are the
items leaving now pays: the reward is rolled when its floor is passed.
They stay in the state while that floor stays the secured one, so the
display can show them during the fight too.
================
*/
export interface TowerState {
	readonly floor: number;
	readonly passed: number;
	readonly kills: number;
	readonly secured: number;
	readonly hpPercent: number;
	readonly fightAt: number;
	readonly endsAt: number;
	readonly restEndsAt: number;
	readonly boss: boolean;
	readonly expiresAt: number;
	readonly reward: string;
	readonly best: number;
	readonly result: TowerResult;
	readonly id: number;
	readonly closesAt: number;
	readonly rewards: readonly TowerRewardLine[];
	readonly sequence: number;
}
