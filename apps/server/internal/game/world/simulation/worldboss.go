/*
===========================================================================

worldboss.go - what the shard's world bosses ask of the monster population

Port-only, not native (action/worldboss.go). A world
boss is an ordinary unique of the open world that the event places itself
instead of a nest: it is created through the GM spawn path (gmmonster.go)
with a guard's tactics, so it notices and attacks players by itself and
goes back to its place when it is pulled away. This file holds the few
questions and steps the event needs beside that path: which divisions run,
the open world's population, and taking a boss away without the game's
"killed by" notice.

===========================================================================
*/
package simulation

import (
	"sort"
	"time"

	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/monster"
)

// The guard's tactics, in the units of the tactics table (RefTactics): the
// values the shard's own unique spawns use (customtacticsdata.txt), with a
// longer leash.
const (
	guardSightRange     = 300
	guardMaxStamina     = 500
	guardStaminaSpread  = 50
	guardChangeTarget   = 2
	guardHelp           = 2
	guardDiversionBasis = 5
	guardDiversionData  = 30
	guardDiversionKeep  = 4
	guardTraceBoundary  = 1
	guardTraceDistance  = 600
	guardAggressHoming  = 2
)

/*
================
guardControls

The tactics of a guard spawn of ref.
================
*/
func guardControls(ref monster.MonsterRef) monster.TacticsControls {
	controls := monster.TacticsControls{
		ObjectID: ref.RefObjID, MaxStamina: guardMaxStamina, StaminaVariance: guardStaminaSpread, SightRange: guardSightRange,
		ChangeTarget: guardChangeTarget, HelpRequest: guardHelp, HelpResponse: guardHelp,
		DiversionBasis: guardDiversionBasis, DiversionKeepBasis: guardDiversionKeep,
		TraceBoundary: guardTraceBoundary, TraceData: guardTraceDistance, AggressOnHoming: guardAggressHoming,
	}
	controls.DiversionBasisData[5] = guardDiversionData
	return controls
}

/*
================
applyGuard

Makes a freshly built GM spawn a guard: aggressive, with the guard's
tactics in place of whatever row its reference has.
================
*/
func applyGuard(actor *monster.Instance) {
	controls := guardControls(actor.Ref)
	actor.Nest.Controls, actor.Nest.HasControls = controls, true
	// A guard summons no helpers, whatever its reference's row would.
	clear(actor.Nest.ConditionalSkills[:])
	actor.Nest.Aggressive = true
	actor.Nest.SightRange = float64(controls.SightRange)
	actor.Nest.TargetPolicy = controls.ChangeTarget
	actor.Nest.NativeTacticsFlags = controls.Flags
}

/*
================
StartedDivisions

The divisions whose open world runs, sorted.
================
*/
func (s *MonsterState) StartedDivisions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	divisions := make([]string, 0, len(s.divs))
	for division := range s.divs {
		divisions = append(divisions, division)
	}
	sort.Strings(divisions)
	return divisions
}

/*
================
OpenWorldLease

The population of a division's open world; false while the division does
not run.
================
*/
func (s *MonsterState) OpenWorldLease(division string) (instance.Lease, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.divs[division]
	if state == nil {
		return instance.Lease{}, false
	}
	return state.lease, true
}

/*
================
Withdraw

Takes a living monster out of the world without a kill: no reward and, for
a unique, none of the game's "killed by" notice that Defeat sends for a
unique nobody is credited with. False when the monster is not there.
================
*/
func (s *MonsterState) Withdraw(division string, gid uint32, at time.Time) bool {
	s.mu.Lock()
	state := s.populationForObject(division, gid)
	if _, exists := state.instances.lookup(gid); !exists {
		s.mu.Unlock()
		return false
	}
	if state.uniqueDeaths == nil {
		state.uniqueDeaths = map[uint32]bool{}
	}
	// Defeat announces a unique whose death is not yet recorded.
	state.uniqueDeaths[gid] = true
	s.mu.Unlock()
	return s.Defeat(division, gid, at)
}
