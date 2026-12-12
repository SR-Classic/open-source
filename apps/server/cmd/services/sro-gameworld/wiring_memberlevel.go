/*
===========================================================================

wiring_memberlevel.go - who hears that a character's level changed

The level-changed hook (enterworld.Dependencies.OnCharacterLevelChanged)
runs after the commit. The social lanes that show a member's level to
others take it from here: the training camp and the guild.

===========================================================================
*/

package main

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/social/guild"
	"opensro.online/server/internal/game/social/mentor"
)

/*
================
memberLevelFanout

The hook for one shard: the camp's member update, then the guild's.
================
*/
func memberLevelFanout(
	divisionID string,
	mentors *mentor.InviteRuntime,
	guilds *guild.InviteRuntime,
) func(character *enterworld.Character) {
	return func(character *enterworld.Character) {
		mentors.NotifyMemberLevel(divisionID, character)
		guilds.NotifyMemberLevel(divisionID, character)
	}
}
