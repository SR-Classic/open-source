/*
===========================================================================

pvpzonebans.go - what a zone forbids (port-only, not native)

The original game lets a player leave any open field by scroll, be revived
where he fell, send a pet for the loot and go berserk. A zone of the shard
(world/pvpzone, SRO_PVP_ZONES) may forbid each of the four in its row:

  - no scrolls: a return scroll, a Thief Den scroll, a reverse return
    scroll, a guild recall and a fortress return are refused to a player
    standing in the zone, and a reverse return or a guild recall is
    refused from anywhere when it would lead into the zone;
  - no resurrection: a dead player in the zone is not revived where he
    lies, by a skill, by a scroll or by a pet's bond;
  - no pick pet: a grab pet is not summoned in the zone and one that is
    out picks nothing up there;
  - no berserk: the berserk state is refused to a player in the zone.

This file holds the questions the admission doors ask. Unset, rt.PvpZones
is nil and every answer is "allowed".

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/pvpzone"
)

// The lines a refused player reads. The original client has no text for a
// zone's bans, so each refusal carries its own notice.
const (
	pvpZoneScrollLine       = "You cannot leave this place that way."
	pvpZoneDestinationLine  = "That place cannot be reached by a reverse return scroll."
	pvpZoneResurrectionLine = "Nobody can be resurrected here."
	pvpZonePickPetLine      = "Pick pets cannot be used here."
	pvpZoneBerserkLine      = "Berserk cannot be used here."
)

/*
================
pvpZoneRuleAt

The rules of the zone c stands in now; the zero Rule outside every zone.
================
*/
func (rt *Runtime) pvpZoneRuleAt(division string, c *enterworld.Character, now int64) pvpzone.Rule {
	return rt.PvpZones.Rule(rt.pvpZoneAt(division, c, now))
}

/*
================
pvpZoneBarsScrolls

Whether c stands in a zone that forbids leaving by scroll, or is inside
a Survival Arena run that may not be left by one (sookarena_noescape.go),
or inside a Team Deathmatch (teammatch.go):
every door that asks the one question keeps both rules.
================
*/
func (rt *Runtime) pvpZoneBarsScrolls(division string, c *enterworld.Character) bool {
	if rt.sookArenaBarsScrolls(c) || rt.teamMatchHolds(division, c) || rt.towerHolds(division, c) {
		return true
	}
	return rt.PvpZones != nil && rt.pvpZoneRuleAt(division, c, rt.Now().UnixMilli()).NoScrolls
}

/*
================
pvpZoneBarsArrival

Whether a region lies in a zone that a reverse return may not lead into.
================
*/
func (rt *Runtime) pvpZoneBarsArrival(region uint16) bool {
	return rt.PvpZones.Rule(rt.PvpZones.Zone(region)).NoScrolls
}

/*
================
pvpZoneBarsResurrection

Whether c lies in a zone that forbids reviving where one fell.
================
*/
func (rt *Runtime) pvpZoneBarsResurrection(division string, c *enterworld.Character) bool {
	// Port-only (teammatch_bans.go): a mode's row may leave its dead down.
	if rt.teamMatchBarsRevive(division, c) {
		return true
	}
	return rt.PvpZones != nil && rt.pvpZoneRuleAt(division, c, rt.Now().UnixMilli()).NoResurrection
}

/*
================
pvpZoneBarsPickPet

Whether c stands in a zone that forbids grab pets, or plays in a team
match (teammatch_bans.go), which forbids them too.
================
*/
func (rt *Runtime) pvpZoneBarsPickPet(division string, c *enterworld.Character) bool {
	if rt.teamMatchHolds(division, c) {
		return true
	}
	return rt.PvpZones != nil && rt.pvpZoneRuleAt(division, c, rt.Now().UnixMilli()).NoPickPet
}

/*
================
pvpZoneBarsBerserk

Whether c stands in a zone that forbids the berserk state, or plays in
a Team Deathmatch (teammatch.go), which forbids it too.
================
*/
func (rt *Runtime) pvpZoneBarsBerserk(division string, c *enterworld.Character) bool {
	if rt.teamMatchHolds(division, c) {
		return true
	}
	return rt.PvpZones != nil && rt.pvpZoneRuleAt(division, c, rt.Now().UnixMilli()).NoBerserk
}

/*
================
pvpZoneItemRefusal

An item use a zone forbids: the client's "cannot be used" answer and the
line that says why.
================
*/
func pvpZoneItemRefusal(line string) OpResult {
	result := itemUseFailure(errCodeItemCannotBeUsed)
	result.Frames = append(result.Frames, wire.NotificationFrame(line))
	return result
}
