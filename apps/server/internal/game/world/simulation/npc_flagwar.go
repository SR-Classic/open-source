/*
===========================================================================

npc_flagwar.go - the flag war's objects, for the build that publishes models

The flag and the poles of Capture the Flag are NPC references that stand
only inside a match (action/flagwar_arena.go, action/flagrun.go); no
authored position names them, so the NPC roster does not either. The
asset build takes its NPC models from the roster (cmd/tools/sro-evidence,
spawnable-npcs): this list names the references it must publish besides.
Without their models the client draws nothing where they stand, which is
why the original arena's poles were never seen.

===========================================================================
*/

package simulation

/*
================
FlagWarObjectCodenames

The references of the objects a flag match puts into its world: the three
poles, plain and with a flag flying, and the flag itself.
================
*/
func FlagWarObjectCodenames() []string {
	return []string{
		"NPC_EVENT_FLAGWAR_FLAGPOLE_WHITE", "NPC_EVENT_FLAGWAR_FLAP_FLAGPOLE_WHITE",
		"NPC_EVENT_FLAGWAR_FLAGPOLE_RED", "NPC_EVENT_FLAGWAR_FLAP_FLAGPOLE_RED",
		"NPC_EVENT_FLAGWAR_FLAGPOLE_BLUE", "NPC_EVENT_FLAGWAR_FLAP_FLAGPOLE_BLUE",
		"NPC_EVENT_FLAGWAR_FLAG",
	}
}
