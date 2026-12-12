/*
===========================================================================

world-boss.ts - the shard's world bosses as the worker publishes them

Port-only, not native (server game/worldboss, SRO_SR_CLASSIC_WORLD_BOSS).
The server sends the bosses' places for the world map at login and
whenever a boss comes or goes, and to one player the reward of a kill he
earned (0x3FE6). The worker publishes both; the UI draws the map's marks
and the reward's window from it and nothing else. Absent on a shard
without the events.

===========================================================================
*/
import type { TowerRewardLine } from "./tower";

// The two events.
export type WorldBossEvent = "DAILY" | "WEEKLY";

/*
================
WorldBossMark

One boss's place on the world map: the region and the position inside
it, the text under the mark, and whether the boss stands there now.
================
*/
export interface WorldBossMark {
	readonly event: WorldBossEvent;
	readonly regionId: number;
	readonly x: number;
	readonly z: number;
	readonly label: string;
	readonly alive: boolean;
}

/*
================
WorldBossResult

The reward of one kill: id names this one result, title the event, exp
and sp the points, rewards the items with where each went (the tower's
reward line). closesAt is when its window closes by itself, on the
worker's clock (the snapshot's simulationTimeMs).
================
*/
export interface WorldBossResult {
	readonly id: number;
	readonly title: string;
	readonly exp: number;
	readonly sp: number;
	readonly rewards: readonly TowerRewardLine[];
	readonly closesAt: number;
}

/*
================
WorldBossState
================
*/
export interface WorldBossState {
	readonly marks: readonly WorldBossMark[];
	readonly result?: WorldBossResult;
}
