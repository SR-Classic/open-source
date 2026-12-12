/*
===========================================================================

world-boss-hud.ts - the world bosses' reward window: what it says, and which one was closed

Port-only, not native (server game/worldboss, SRO_SR_CLASSIC_WORLD_BOSS).
After a kill the player earned, the server sends what he was paid; the
window that lists it is the Tower of Death's reward window (tower-hud.ts,
paintRewardWindow) with the bosses' words. It stays twenty seconds or
until closed.

This file owns the window's state, which result the player closed, and
turns a published result into the window's model; ui.ts paints it.

===========================================================================
*/
import type { WorldBossResult, WorldBossState } from "@/engine/contracts/world-boss";
import type { RewardWindow, RewardWindowColor } from "@/engine/foundation/ui/tower-layout";
import { CLASSIC_MENU_DIM as DIM, CLASSIC_MENU_TONES as TONES } from "@/engine/foundation/ui/classic-menu-layout";
import {
	WORLD_BOSS_RESULT_CLOSE_ID,
	WORLD_BOSS_REWARD_ITEM_PREFIX,
	worldBossResultOpen
} from "@/engine/foundation/ui/world-boss-layout";

const WHITE: RewardWindowColor = [ 1, 1, 1, 1 ];

/*
================
points

"EXP +3,000,000     SP +3,000", with only the parts that were paid.
================
*/
function points( result: WorldBossResult ): string {
	return [
		result.exp > 0 ? "EXP +" + result.exp.toLocaleString( "en-US" ) : "",
		result.sp > 0 ? "SP +" + result.sp.toLocaleString( "en-US" ) : ""
	].filter( part => part ).join( "     " );
}

/*
================
worldBossWindow

The reward window of one result.
================
*/
export function worldBossWindow( result: WorldBossResult ): RewardWindow {
	const gained = points( result );
	return {
		title: result.title.toUpperCase(),
		lines: [
			{ text: "Defeated! Your reward:", color: WHITE },
			{ text: gained || "No experience this time", color: gained ? TONES.good : DIM }
		],
		heading: result.rewards.length > 0 ?
			{ text: "Items", color: TONES.good } :
			{ text: "No items this time", color: DIM },
		rewards: result.rewards,
		closesAt: result.closesAt,
		closeId: WORLD_BOSS_RESULT_CLOSE_ID,
		itemPrefix: WORLD_BOSS_REWARD_ITEM_PREFIX
	};
}

/*
================
createWorldBossHud

The owner of the window's state: the id of the result the player closed.
================
*/
export function createWorldBossHud() {
	let closedResult = 0;
	return {
		/*
		================
		close

		The player closed the result the state carries.
		================
		*/
		close( state: WorldBossState | undefined ) {
			closedResult = state?.result?.id ?? closedResult;
		},
		/*
		================
		open

		The result whose window is to be shown at now, or null.
		================
		*/
		open: ( state: WorldBossState | undefined, now: number ) => worldBossResultOpen( state, closedResult, now )
	};
}
