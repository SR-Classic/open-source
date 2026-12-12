/*
===========================================================================

ingame-macro-ranks.ts - the macro's lists follow a skill to its next rank

Port-only, not native (the Ingame Macro is SR:Classic's own). A list of
the macro names a skill by the row of the rank that was picked. Learning
the next rank takes that row out of the learned skills, so the entry
pointed at nothing and the player had to build his rotation again. This
owner watches the learned skills and, when they change, hands the window
the settings with every such entry moved to the rank now held
(ingameMacroFollowRanks), the way the game rewrites a quick slot.

The same owner sorts the lists by the shard's table of the macro's skill
lists (ingame-macro-skills.ts) when that table arrives: a skill that was
put on a list before the table existed moves to a list the table gives it.

The learned list and the table are compared by identity, so the lists are
walked once per change of either and never per frame.

===========================================================================
*/
import type { IngameMacroSettings } from "@/engine/contracts/ingame-macro";
import { ingameMacroFollowRanks } from "@/engine/foundation/gameplay/ingame-macro";
import { type IngameMacroLists, ingameMacroSortSettings } from "@/engine/foundation/gameplay/ingame-macro-skills";
import type { SkillMetadata } from "@/engine/foundation/gameplay/skill-catalog";

/*
================
createIngameMacroRanks
================
*/
export function createIngameMacroRanks() {
	// The character and the learned skills the lists were last matched against.
	let scope = "", seen: readonly number[] | null = null;
	// The table the lists were last sorted by.
	let sorted: IngameMacroLists | undefined;

	return {
		/*
		================
		step

		The settings to adopt, or null when the lists already hold the ranks
		the player has and stand where the shard's table puts them (or the
		skill catalogue is not here yet).
		================
		*/
		step(
			character: string,
			settings: IngameMacroSettings,
			learned: readonly number[],
			index: ReadonlyMap<number, Pick<SkillMetadata, "group">> | undefined,
			lists?: IngameMacroLists
		): IngameMacroSettings | null {
			if ( !character || !index || character === scope && learned === seen && lists === sorted ) return null;
			scope = character;
			seen = learned;
			sorted = lists;
			const followed = ingameMacroFollowRanks( settings, learned, index );
			const next = lists ?
				ingameMacroSortSettings( followed, lists, index ) :
				followed;
			return next === settings ? null : next;
		}
	};
}
