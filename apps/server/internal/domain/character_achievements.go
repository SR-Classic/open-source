/*
===========================================================================

character_achievements.go - a character's achievements record

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
The persisted half of the shard's achievements and titles: what a
character has counted, which goals it finished and which titles it owns
and wears. game/achievements owns the rules that read and write it; the
action runtime bumps it inside the doors that already write the
character (a kill's settlement, an elixir, a level gained), so it rides
writes that happen anyway.

Progress belongs to the character, never to the account. The record is
one pointer field (Character.SrAchievements, JSON srAchievements, schema
48), named so it never clashes with a later upstream title or
achievement field.

===========================================================================
*/

package domain

/*
================
SrAchievements

Worn is the title the character wears (0 = none). Titles maps an owned
title's id to when it was granted, Done a finished goal's id to when it
was finished (both Unix milliseconds), and Counters a counter key of
game/achievements ("MONSTER:ANY", "ALCHEMY_PLUS" ...) to its count.
Goals carried over from another server (the later EuroRoad import) will
need their own mark, and with it their own store step. Maps are deep-cloned by
cloneCharacterFilteredFrom (cloneSrAchievements), so a bump inside a door
is seen by the change check.
================
*/
type SrAchievements struct {
	Worn     uint32           `json:"worn"`
	Titles   map[uint32]int64 `json:"titles,omitempty"`
	Counters map[string]int64 `json:"counters,omitempty"`
	Done     map[uint32]int64 `json:"done,omitempty"`
}

/*
================
cloneSrAchievements

The record with its three maps detached; nil stays nil.
================
*/
func cloneSrAchievements(source *SrAchievements) *SrAchievements {
	clone := clonePointer(source)
	if clone != nil {
		clone.Titles = cloneMapValue(source.Titles)
		clone.Counters = cloneMapValue(source.Counters)
		clone.Done = cloneMapValue(source.Done)
	}
	return clone
}
