/*
===========================================================================

potions.ts - the player's potion plan at work

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The window
(runtime/ui/hud/potion-plan-hud.ts) hands the worker the player's plan and
the full health of his companions. While the worker holds a plan it takes
the place of the game's own automatic potions, so nothing is drunk twice.

This owner decides when: it looks ten times a second, asks the rules
(foundation potion-plan.ts) which rows want an item, and hands back one
row at most. The caller sends the game's ordinary item use for it; this
owner holds no item and never changes the inventory.

A row is served again as soon as its item's own cooldown is over: no wait
of ours is added to it, and nothing is sent while the cooldown runs. Only
a use that started no cooldown at all (the server refused it, or the item
has a cooldown the client does not see) is followed by a wait, so it is
not asked for without end.

===========================================================================
*/
import type { PotionPlan, PotionPlanMaximum, PotionPlanRow } from "@/engine/contracts/ingame-macro";
import { itemCooldown, type ItemCooldown } from "@/engine/foundation/gameplay/item-cooldowns";
import {
	type PotionPlanFacts,
	type PotionPlanItem,
	type PotionPlanUse,
	potionPlanWants
} from "@/engine/foundation/gameplay/potion-plan";

// How often the plan is looked at (ms): a look reads what the worker
// already holds and sends nothing by itself.
const LOOK_MS = 100;
// A use that started no cooldown is tried again after this at the
// earliest: the server's item lane of 1100 ms and a margin
// (transport-auto-potion.ts).
const RETRY_MS = 1200;
// The pet is raised and called back two seconds after it is gone, and
// asked for again only after a longer while.
const PET_WAIT_MS = 2000;
const PET_RETRY_MS = 5000;
const WAITS: Partial<Record<PotionPlanRow, number>> = { petRevive: PET_WAIT_MS, petSummon: PET_WAIT_MS };
const RETRIES: Partial<Record<PotionPlanRow, number>> = { petRevive: PET_RETRY_MS, petSummon: PET_RETRY_MS };

/*
================
IngameMacroPotionsView

What one look sees beside the rules' facts: the time and the running
item cooldowns. The companions' full health is this owner's own.
================
*/
export interface IngameMacroPotionsView extends Omit<PotionPlanFacts, "maxima" | "inventory"> {
	readonly now: number;
	readonly inventory: readonly (PotionPlanItem & {
		readonly tooltip?: { readonly fields: Readonly<Record<string, number>>; };
	})[];
	readonly cooldowns: readonly ItemCooldown[];
}

/*
================
createIngameMacroPotions
================
*/
export function createIngameMacroPotions() {
	let plan: PotionPlan | null = null, maxima: readonly PotionPlanMaximum[] = [];
	// lookedAt: the last look. since: when each row first wanted its item
	// without a break. sentAt: when each row was last served.
	let lookedAt = -Infinity;
	let since: Partial<Record<PotionPlanRow, number>> = {};
	let sentAt: Partial<Record<PotionPlanRow, number>> = {};
	// cooled: the row's last use was seen to start its item's cooldown, so
	// the cooldown alone says when the row may be served again.
	let cooled: Partial<Record<PotionPlanRow, boolean>> = {};

	return {
		/*
		================
		set

		The player's plan, already checked, and his companions' full health.
		================
		*/
		set( value: PotionPlan, full: readonly PotionPlanMaximum[] ) {
			plan = value;
			maxima = full;
		},
		/*
		================
		clear

		Another world: the plan is the window's to hand over again.
		================
		*/
		clear() {
			plan = null;
			maxima = [];
			lookedAt = -Infinity;
			since = {};
			sentAt = {};
			cooled = {};
		},
		held: () => plan !== null,
		due: ( now: number ) => plan !== null && now - lookedAt >= LOOK_MS,
		/*
		================
		pick

		One look: the row to serve now, or null. Rows are served in their
		order; one that waits (a pet just gone, an item cooling down, a use
		that started no cooldown) lets the next one through.
		================
		*/
		pick( view: IngameMacroPotionsView ): PotionPlanUse | null {
			if ( !plan ) return null;
			const now = view.now;
			lookedAt = now;
			const seen: Partial<Record<PotionPlanRow, number>> = {};
			let use: PotionPlanUse | null = null;
			for ( const want of potionPlanWants( plan, { ...view, maxima } ) ) {
				const first = since[want.row] ?? now;
				seen[want.row] = first;
				if ( use || now - first < (WAITS[want.row] ?? 0) ) continue;
				const item = view.inventory.find( row => row.slot === want.slot );
				if ( !item ) continue;
				if ( itemCooldown( view.cooldowns, item, now ) ) {
					// The last use was taken: the cooldown is the only wait.
					if ( sentAt[want.row] !== undefined ) cooled[want.row] = true;
					continue;
				}
				const retry = RETRIES[want.row] ?? (cooled[want.row] ? 0 : RETRY_MS);
				if ( now - (sentAt[want.row] ?? -Infinity) < retry ) continue;
				use = want;
			}
			since = seen;
			return use;
		},
		/*
		================
		sent

		The caller sent the item use of this row.
		================
		*/
		sent( row: PotionPlanRow, now: number ) {
			sentAt[row] = now;
			cooled[row] = false;
		}
	};
}
