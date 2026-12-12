/*
===========================================================================

wiring_levelcap.go - the optional level cap on the progression runtime

wiring_gameplay.go is at the source-size limit, so the SRO_LEVEL_CAP lookup
lives here, with the beta growth bands that go with it. The native cap is
progression.LevelCap; the 110 cap is port-only, not native and off by
default (the cap-110 expansion names it when it ships,
#1751). A malformed SRO_BETA_GROWTH_BANDS refuses the boot. A progressive
cap stage (world/capstage; port-only, not native) stops characters below
the native cap.

===========================================================================
*/
package main

import (
	log "github.com/sirupsen/logrus"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/world/capstage"
)

/*
================
applyLevelCap

Sets the runtime's level limit from the environment and says so when it
differs from the native cap; refuses a malformed growth band list rather
than running the all-pace fallback silently. The zero stage is native. A
stage's mastery ceilings go onto the runtime too, and world entry asks the
runtime what to show each character (progression/stagemastery.go).
================
*/
func applyLevelCap(deps *enterworld.Deps, stats *progression.Runtime, stage capstage.Stage) error {
	limit, err := progression.LevelCapFromEnv()
	if err != nil {
		return err
	}
	if _, err := progression.GrowthBandsFromEnv(); err != nil {
		return err
	}
	stats.LevelLimit = limit
	stats.StageLevelLimit = stage.Level
	stats.StageMasteryChina, stats.StageMasteryEurope = stage.MasteryChina, stage.MasteryEurope
	deps.MasteryTotalFor = stats.PublishedMasteryTotal
	deps.StageLevelCap = stage.Level
	if limit != progression.LevelCap {
		log.Infof("progression: level cap %d with the installed v1.150 curve (%s)", limit, progression.EnvLevelCap)
	}
	return nil
}

/*
================
publishedLevelCap

The cap the world-entry blob publishes: the configured cap itself when
it is the expansion's, and nothing (0) otherwise, so the native blob
stays byte-identical (#1749).
================
*/
func publishedLevelCap(limit int64) int64 {
	if limit == progression.ExpansionLevelCap {
		return limit
	}
	return 0
}
