/*
===========================================================================

target.ts - which monster the Ingame Macro fights next

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The one
question the macro (ingame-macro.ts) asks when it has no monster: of the
living monsters inside its range, which one the player's priority names.
It is asked again for the uniques alone when the player wants those first.
Nothing is kept here; the macro decides when a monster is taken or left.

===========================================================================
*/
import type { EntityState } from "@/engine/contracts/world";
import type { IngameMacroPoint, IngameMacroPriority } from "@/engine/contracts/ingame-macro";
import { monsterMaximumHp } from "@/engine/foundation/ui/target-status";
import { planarDistanceSquared, samePlane } from "@/engine/foundation/world/world-space";

// The first appearance byte of a dead entity.
const APPEARANCE_DEAD = 2;

/*
================
ingameMacroTarget

The living monster inside the radius (world units) around the anchor that
the priority names, or undefined. The radius is measured from the anchor,
so the macro never follows monsters away from its place. closest takes
the monster nearest to the player, so he does not run past one to reach
another; highest and lowest take the one with the most or the least
maximum hit points (its grade and party size counted in, as the target
window shows them), and among equals the nearest. A monster whose maximum
is unknown counts as the weakest. passed are monsters it leaves out (the
lure mode's).
================
*/
export function ingameMacroTarget(
	monsters: readonly EntityState[],
	anchor: IngameMacroPoint,
	local: EntityState,
	radius: number,
	passed?: ReadonlySet<number>,
	priority: IngameMacroPriority = "closest"
): EntityState | undefined {
	let best: EntityState | undefined, bestDistance = Infinity, bestHp = 0;
	for ( const monster of monsters ) {
		if ( monster.appearanceState?.[0] === APPEARANCE_DEAD || passed?.has( monster.gid ) ) continue;
		if ( !samePlane( monster.regionId, anchor.regionId ) ) continue;
		if ( planarDistanceSquared( anchor, monster ) > radius * radius ) continue;
		const distance = planarDistanceSquared( local, monster ), hp = monsterMaximumHp( monster ) ?? 0;
		const better = !best ||
			(priority === "highest" && hp !== bestHp ?
				hp > bestHp :
				priority === "lowest" && hp !== bestHp ?
				hp < bestHp :
				distance < bestDistance);
		if ( !better ) continue;
		best = monster;
		bestDistance = distance;
		bestHp = hp;
	}
	return best;
}
