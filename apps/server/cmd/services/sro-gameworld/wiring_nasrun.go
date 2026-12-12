/*
===========================================================================

wiring_nasrun.go - the Devil's Spirit on the gameplay plane

Port-only, not native (SRO_NASRUN; off is the native game). Opens the
Spirit's socket and hands the world entry what its client draws: the lent
skills, the socket and the shard's own numbers.

===========================================================================
*/
package main

import (
	"os"

	"opensro.online/server/internal/game/action"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/nasrun"
)

/*
================
wireNasrun
================
*/
func wireNasrun(items *action.Runtime, deps *enterworld.Deps) {
	items.NasrunSocket = nasrun.Enabled(os.Getenv(nasrun.Env))
	items.NasrunTokens = items.NasrunSocket && nasrun.Enabled(os.Getenv(nasrun.UniqueDropsEnv))
	deps.SpiritSkills = items.SpiritSkillsAt
	deps.SpiritSocket = items.NasrunSocket
	deps.SpiritBonuses = func() [][5]uint32 { return items.NasrunRules.Bonuses() }
}
