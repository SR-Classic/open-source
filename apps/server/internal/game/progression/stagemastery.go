/*
===========================================================================

stagemastery.go - a progressive cap stage's total-mastery ceilings

Port-only, not native (SRO_PROGRESSIVE_CAP, world/capstage). A stage names
one ceiling per race. A ceiling only lowers the allowance the race's own
rule gives: China's flat 300 becomes the ceiling, Europe's two per level
stops at it. Nothing is written to a character, so trained masteries stay
when the stage is raised or switched off; a character above a ceiling keeps
what it has and trains no further.

===========================================================================
*/
package progression

import "opensro.online/server/internal/game/enterworld"

/*
================
Runtime.stageMasteryCeiling

The stage's ceiling for this character's race, 0 for none. The selector is
the native country byte, as in totalMasteryCap.
================
*/
func (rt *Runtime) stageMasteryCeiling(character *enterworld.Character) int64 {
	if enterworld.NativeCountryByte9C(character) == 0 {
		return rt.StageMasteryChina
	}
	return rt.StageMasteryEurope
}

/*
================
Runtime.PublishedMasteryTotal

The allowance world entry tells the client to show, 0 when the client's own
race rule already says it: the native blob stays byte-identical. The client
holds one number for the session, so a European ceiling is published once
it binds; from then on it no longer moves with the level.
================
*/
func (rt *Runtime) PublishedMasteryTotal(character *enterworld.Character) int64 {
	allowance := rt.masteryAllowance(character)
	if rt.MasteryTotalOverride == 0 && allowance == totalMasteryCap(character) {
		return 0
	}
	return allowance
}
