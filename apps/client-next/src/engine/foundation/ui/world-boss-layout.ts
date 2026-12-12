/*
===========================================================================

world-boss-layout.ts - the world bosses' display: its control ids and what is to be shown

Port-only, not native (server game/worldboss, SRO_SR_CLASSIC_WORLD_BOSS).
The ids the reward window's controls carry, shared by the window's
painter, the tooltip's item lookup and ui.ts, and the pure questions the
display asks of the published state.

===========================================================================
*/
import type { WorldBossMark, WorldBossResult, WorldBossState } from "@/engine/contracts/world-boss";

// The reward window's close button.
export const WORLD_BOSS_RESULT_CLOSE_ID = "world-boss-result-close";
// The cells of the reward's items: the prefix is followed by the item's
// place among WorldBossResult.rewards.
export const WORLD_BOSS_REWARD_ITEM_PREFIX = "world-boss-reward-item:";

// The sign of a boss's place on the world map: the game's own unique sign
// (the world map's unique nests wear it too, unique-nests.ts).
export const WORLD_BOSS_SIGN = "/assets/images/Media_extracted/interface/minimap/mm_sign_unique.png";

/*
================
worldBossResultOpen

The reward whose window is to be shown at now, or null: the server sent
one, its time is not over and the player has not closed that one.
closedId is the id of the last result he closed.
================
*/
export function worldBossResultOpen(
	state: WorldBossState | undefined,
	closedId: number,
	now: number
): WorldBossResult | null {
	const result = state?.result;
	return result && result.id !== closedId && now < result.closesAt ? result : null;
}

/*
================
worldBossMarks

The bosses' places the world map marks; none without the events.
================
*/
export function worldBossMarks( state: WorldBossState | undefined ): readonly WorldBossMark[] {
	return state?.marks ?? [];
}
