/*
===========================================================================

pvpzonecorpse.go - a zone sends its dead home (port-only, not native)

The original game leaves a dead player lying until he chooses to return;
only a siege war's corpse clock sends one to town by itself
(siege_expiry.go). A zone of the shard (world/pvpzone, SRO_PVP_ZONES) may
set a time in its row: a corpse that has lain in the zone that long is
revived at the zone's return point, as if its player had confirmed the
death window. Zero leaves the corpse to its player.

The clock is the one every death stamps (SiegeDeathAtMs, pkdeath.go), and
the lane is the siege corpse lane's shape: every admitted character once a
tick, each under its division's lock.

===========================================================================
*/

package action

import (
	"sort"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// pvpZoneCorpseSecondMs turns the row's seconds into the clock's unit.
const pvpZoneCorpseSecondMs = 1000

/*
================
advancePvpZoneCorpses

The tick lane: every corpse whose zone's time has run out goes home.
================
*/
func (rt *Runtime) advancePvpZoneCorpses(nowMs int64) []simulation.DivisionFrames {
	if rt.PvpZones == nil {
		return nil
	}
	type corpseKey struct {
		division, name string
	}
	var keys []corpseKey
	rt.characterAdmissions.Range(func(_, value any) bool {
		owner := value.(populationAdmission)
		keys = append(keys, corpseKey{owner.division, owner.name})
		return true
	})
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].division != keys[j].division {
			return keys[i].division < keys[j].division
		}
		return keys[i].name < keys[j].name
	})
	var out []simulation.DivisionFrames
	for _, key := range keys {
		out = append(out, rt.expirePvpZoneCorpseInDivision(key.division, key.name, nowMs)...)
	}
	return out
}

/*
================
expirePvpZoneCorpseInDivision
================
*/
func (rt *Runtime) expirePvpZoneCorpseInDivision(division, name string, nowMs int64) []simulation.DivisionFrames {
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, name)
	if !rt.pvpZoneCorpseDue(division, c, nowMs) {
		return nil
	}
	result := rt.handleRebirthInDoor(division, c, wire.RebirthAtSpecifiedPoint, true)
	var out []simulation.DivisionFrames
	if len(result.Frames) > 0 {
		out = append(out, rt.corpseReentryRow(division, c, result.Frames))
	}
	if len(result.Broadcast) > 0 {
		out = append(out, simulation.DivisionFrames{
			DivisionID: division, SourceGID: enterworld.ObjectIDForCharacter(c),
			ExceptCharacterID: c.ID, Frames: simFrames(result.Broadcast),
		})
	}
	return out
}

/*
================
pvpZoneCorpseDue

Dead, stamped, lying in a zone that sets a time, and that time run out.
================
*/
func (rt *Runtime) pvpZoneCorpseDue(division string, c *enterworld.Character, nowMs int64) bool {
	if c == nil || enterworld.CharacterAlive(c) || c.SiegeDeathAtMs == 0 {
		return false
	}
	seconds := rt.pvpZoneRuleAt(division, c, nowMs).CorpseSeconds
	return seconds != 0 && nowMs-c.SiegeDeathAtMs >= int64(seconds)*pvpZoneCorpseSecondMs
}
