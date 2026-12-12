/*
===========================================================================

balanced-skills.ts - the tooltip skill catalogue of a shard with a balance

Port-only, not native. A shard's skill balance (skill-balance.ts) writes
words into skill rows; the tooltips must read the same rows. This owner
keeps the amended twin of the HUD's catalogue, built once per catalogue
and balance, so every tooltip of a session reads the same view objects.
Without a balance it hands the HUD's own catalogue back.

===========================================================================
*/

import type { SkillBalance } from "@/engine/foundation/gameplay/skill-balance";
import { balancedTooltipSkills } from "@/engine/foundation/ui/skill-tooltip-catalog";
import type { TooltipSkillCatalog } from "@/engine/foundation/ui/skill-tooltip-data";

/*
================
createBalancedSkills
================
*/
export function createBalancedSkills() {
	let base: TooltipSkillCatalog | undefined, key: string | undefined, built: TooltipSkillCatalog | undefined;

	return {
		/*
		================
		catalog

		The catalogue the tooltips read for this balance.
		================
		*/
		catalog( source: TooltipSkillCatalog, balance: SkillBalance | undefined ): TooltipSkillCatalog {
			if ( !balance || balance.rows.length === 0 ) {
				return source;
			}
			if ( built && base === source && key === balance.key ) {
				return built;
			}
			base = source;
			key = balance.key;
			built = balancedTooltipSkills( source, balance.rows );
			return built;
		}
	};
}
