/*
===========================================================================

wiring_achievements.go - the shard's achievements and titles on the gameplay plane

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS, game/achievements,
action/achievements*.go).
wireOwnContent loads the tables; this file hands the experience grant's
level rises to the action runtime, builds the points board of the
division from its stored characters, and gives the rules page its
reading of the setting. Off, none of it does anything. The title roster
goes out at every game-ready through the action runtime's own hook
(ReconcileScene).

===========================================================================
*/
package main

import (
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
)

/*
================
gameplayPlane.wireAchievementLevels

A rise above a character's highest level, reported by the experience
grant whatever paid it, reaches the achievements' LEVEL goals. The points
board (the menu's "Achievements" ranking) is built here, once the stored
characters are in reach. Without the achievements the hook stays nil and
the grant tells nobody.
================
*/
func (game *gameplayPlane) wireAchievementLevels(stats *progression.Runtime) {
	if !game.items.AchievementsOn() {
		return
	}
	division, items := game.divisionID, game.items
	stats.LevelRaised = func(character *enterworld.Character, from, to int64) {
		items.AchievementsLevelRaised(division, character, from, to)
	}
	items.BuildAchievementsBoard(division)
}

/*
================
achievementsSettingOn

The setting as the rules page shows it. A mistyped value reads as off
here; it stops the start in wireOwnContent.
================
*/
func achievementsSettingOn() bool {
	on, _ := achievements.EnabledFromEnv()
	return on
}
