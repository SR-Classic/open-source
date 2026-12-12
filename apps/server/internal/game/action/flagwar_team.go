/*
===========================================================================

flagwar_team.go - the event team a flag war participant wears

The team byte in a player's entry blob and spawn row is what makes the
two sides of a match enemies on the client: red names, attack without
the hostile key. It is written with the transfer into the arena and
taken off by whatever placement moves the character out of the arena
region again. Capture the Flag and Team Deathmatch (teammatch.go) both
enter the arena through flagWarTransfer.

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
flagWarTransfer

One participant's move into the arena, to his team's start. The team is written inside the
relocation's own character update, so the re-entry blob and the spawn row
the peers get already carry it; a refused transfer takes it back.
================
*/
func (rt *Runtime) flagWarTransfer(division string, c *enterworld.Character, lease instance.Lease, team int, start simulation.Spawn) instance.Status {
	unlock := rt.lockDivision(division)
	defer unlock()
	status := rt.transferCharacterToInstanceAdmitted(division, c, lease, start, func() bool {
		c.EventMembership = &domain.EventMembership{ID: flagWarEventID, Team: uint8(team)}
		return true
	})
	if status != instance.Success {
		rt.deps.Update(c, "flagwar-team-clear", func() bool {
			if c.EventMembership == nil || c.EventMembership.ID != flagWarEventID {
				return false
			}
			c.EventMembership = nil
			return true
		})
	}
	return status
}

/*
================
flagWarStampTeam

Called inside the character update of every placement (stampEventTeam):
a flag war team lasts exactly as long as its holder stands in the arena
region, or in a region of a lobby mode's field while he is inside a world
layer (teamFieldRegions: a field lies on the open map, where the same
region is also the ordinary world). Leaving by any road - the closing
world, a town rebirth, a scroll - takes the team off in the same commit
that moves the character.
================
*/
func (rt *Runtime) flagWarStampTeam(c *enterworld.Character) {
	if c == nil || c.EventMembership == nil || c.EventMembership.ID != flagWarEventID {
		return
	}
	if c.World != nil && c.World.Spawn != nil && c.World.Spawn.RegionID != nil {
		region := uint16(*c.World.Spawn.RegionID)
		if region == flagWarArenaRegionID {
			return
		}
		if rt.teamFieldRegions[region] && domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
			return
		}
	}
	c.EventMembership = nil
}

/*
================
stampEventTeam

The event team of the place c has just been put at; called inside the
character update that placed it. Each event owner settles only the
membership it wrote itself.
================
*/
func (rt *Runtime) stampEventTeam(division string, c *enterworld.Character) {
	rt.flagWarStampTeam(c)
	rt.stampPvpZoneTeam(division, c)
}
