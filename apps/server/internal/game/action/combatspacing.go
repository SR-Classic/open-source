/*
===========================================================================

combat_spacing.go - authoritative combat geometry

===========================================================================
*/

package action

import (
	"math"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
playerToMonsterCombatSpacing

Build one immutable snapshot from the player and monster authority records.
Browser mesh bounds and movement goals do not enter this calculation.
================
*/
func (rt *Runtime) playerToMonsterCombatSpacing(
	division string,
	character *enterworld.Character,
	target monster.Instance,
	reach simulation.ActionReach,
	now int64,
) (simulation.CombatSpacing, bool) {
	var spacing simulation.CombatSpacing

	playerRadius, ok := rt.deps.CharacterBodyRadius(character)
	if !ok {
		return spacing, false
	}

	spacing.ActorBodyRadius = simulation.BodyRadius(playerRadius)
	spacing.TargetBodyRadius = simulation.BodyRadius(target.BodyRadius())
	if footing := rt.structureFooting(division, character, target, now); footing > float64(spacing.TargetBodyRadius) {
		spacing.TargetBodyRadius = simulation.BodyRadius(footing)
	}
	spacing.ActionReach = reach

	return spacing, spacing.Valid()
}

/*
================
structureFooting

How far from a fortress structure's centre its own event zone stops this
attacker's straight walk to it, or 0 when nothing of the structure's stops
it. The structure rows carry body radius 0 while a guard tower's footing
keeps a walker 67 to 94 units from its centre, so a melee reach measured
from the centre never arrived; the reach counts from the footing instead.
INFERENCE, not read from a binary: the original must measure a structure
by its collision outline, which this stands in for.
================
*/
func (rt *Runtime) structureFooting(division string, attacker *enterworld.Character, target monster.Instance, now int64) float64 {
	if !target.Ref.Structure || rt.ZoneContact == nil || target.Nest.EventStructID == 0 {
		return 0
	}
	zone := rt.gateZoneName(target.Nest.EventStructID)
	if zone == "" {
		return 0
	}
	from, owner := rt.liveNav(simulation.WorldKey(division, attacker.Name), attacker, now)
	return math.Trunc(rt.ZoneContact(from, owner, rt.monsterSpawn(division, target.Gid, now), zone))
}

/*
================
gateZoneName

The codename of the event zone with this id, or "" when the table has
none. A scan: it runs once per strike at a structure, never on a tick.
================
*/
func (rt *Runtime) gateZoneName(id uint32) string {
	for name, zone := range rt.gateZones {
		if zone.id == id {
			return name
		}
	}
	return ""
}

/*
================
monsterToPlayerCombatSpacing

Build the reverse-directed snapshot for the monster damage commit gate.
Keep actor and target explicit so asymmetric modifiers stay visible here.
================
*/
func (rt *Runtime) monsterToPlayerCombatSpacing(
	attacker monster.Instance,
	character *enterworld.Character,
	reach simulation.ActionReach,
) (simulation.CombatSpacing, bool) {
	var spacing simulation.CombatSpacing

	playerRadius, ok := rt.deps.CharacterBodyRadius(character)
	if !ok {
		return spacing, false
	}

	spacing.ActorBodyRadius = simulation.BodyRadius(attacker.BodyRadius())
	spacing.TargetBodyRadius = simulation.BodyRadius(playerRadius)
	spacing.ActionReach = reach

	return spacing, spacing.Valid()
}

/*
================
playerToPlayerCombatSpacing

Build one geometry snapshot from two characters.
Native combat spacing is both body radii plus the action reach.
================
*/
func (rt *Runtime) playerToPlayerCombatSpacing(
	character, target *enterworld.Character,
	reach simulation.ActionReach,
) (simulation.CombatSpacing, bool) {
	var spacing simulation.CombatSpacing

	playerRadius, ok := rt.deps.CharacterBodyRadius(character)
	if !ok {
		return spacing, false
	}

	targetRadius, ok := rt.deps.CharacterBodyRadius(target)
	if !ok {
		return spacing, false
	}

	spacing.ActorBodyRadius = simulation.BodyRadius(playerRadius)
	spacing.TargetBodyRadius = simulation.BodyRadius(targetRadius)
	spacing.ActionReach = reach

	return spacing, spacing.Valid()
}
