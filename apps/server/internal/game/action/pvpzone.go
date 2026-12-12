/*
===========================================================================

pvpzone.go - free-for-all zones on the action plane (port-only, not native)

The original game lets two players fight by capes, jobs, guild wars or the
murderer rules, and refuses every attack in a region its battle-field
table does not list. With SRO_PVP_ZONES on, the shard's zone table
(world/pvpzone) adds one more relation ahead of those: two players standing
in the same zone are opponents, whatever their level, capes or PK record,
unless they share a party. A zone kill is no murder: it settles as an
event-world death, as the flag war's kills do. Unset, rt.PvpZones is nil
and none of this runs.

The file also owns the team number a zone player shows. The client already
decides by its event team byte (CICUser+7E1) who is attackable and whose
name is red, so every team in a zone gets a number of its own: a party
shares one, a player without a party has one alone. Numbers 0 and 1 are
never handed out: they are the two sides of an event match, and the client
dresses those two in the event's clothes. The number travels
with the world entry and the peer spawn row, so it is stamped when a
character is placed, not when it walks across a zone's border. The server
rule never reads the number; it reads the zone and the party.

===========================================================================
*/

package action

import (
	"fmt"
	"sync"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

// pvpZoneEventID marks an event membership this file wrote. Any nonzero id
// is an active event to the entry and spawn encoders; this one spells ZONE
// so the owner of a membership is never in doubt.
const pvpZoneEventID uint32 = 0x5a4f4e45

// The team numbers the zones hand out. The byte's values 0 and 1 are an
// event match's two sides, whose members the client dresses in the event's
// clothes, and 0xFF stands for no event team.
// v1.150 client 868C90: target team 0 or 1 picks the clothes, any other keeps the player's own.
const (
	firstPvpZoneTeamNumber = 2
	pvpZoneTeamNumbers     = 255
	pvpZoneTeamCapacity    = pvpZoneTeamNumbers - firstPvpZoneTeamNumber
)

// noPvpZoneTeam is the team byte of a player outside every event.
const noPvpZoneTeam uint8 = 0xff

/*
================
pvpZoneTeams

The team numbers in use, by the team that holds them. One owner for every
division: a key names its division.
================
*/
type pvpZoneTeams struct {
	mu      sync.Mutex
	byActor map[string]string
	byTeam  map[string]*pvpZoneTeam
}

/*
================
pvpZoneTeam
================
*/
type pvpZoneTeam struct {
	number uint8
	actors int
}

/*
================
Runtime.ConfigurePvpZones

Off never reads the tables. On fails startup when one is absent or
malformed, or names an item that is not installed.
================
*/
func (rt *Runtime) ConfigurePvpZones(dir string) error {
	enabled, err := pvpzone.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	items := rt.deps.ItemReferences()
	table, err := pvpzone.Load(dir, pvpzone.Sources{KnownItem: func(codename string) bool {
		if items == nil {
			return false
		}
		_, known := items.ItemRefByCodename(codename)
		return known
	}})
	if err != nil {
		return err
	}
	if err := checkPvpZoneRunBuffs(table, rt.deps.SkillData()); err != nil {
		return err
	}
	rt.PvpZones = table
	return nil
}

/*
================
pvpZoneAt

The zone c stands in now, or "".
================
*/
func (rt *Runtime) pvpZoneAt(division string, c *enterworld.Character, now int64) string {
	if rt.PvpZones == nil || c == nil {
		return ""
	}
	return rt.PvpZones.Zone(rt.liveSpawn(simulation.WorldKey(division, c.Name), c, now).RegionID)
}

/*
================
pvpZoneOpponents

Whether a and b stand in the same zone now, and whether they are opponents
there: everyone in a zone is, except oneself, one's party and the members
of one's run (pvpzonerun.go).
================
*/
func (rt *Runtime) pvpZoneOpponents(division string, a, b *enterworld.Character, now int64) (together, hostile bool) {
	if rt.PvpZones == nil || a == nil || b == nil {
		return false, false
	}
	zone := rt.PvpZones.Zone(rt.liveSpawn(simulation.WorldKey(division, a.Name), a, now).RegionID)
	if zone == "" || zone != rt.PvpZones.Zone(rt.liveSpawn(simulation.WorldKey(division, b.Name), b, now).RegionID) {
		return false, false
	}
	if a.ID == b.ID {
		return true, false
	}
	// A run decides the side of its members alone: a party that reaches
	// across two runs does not join them.
	if rt.inPvpZoneRun(division, a) || rt.inPvpZoneRun(division, b) {
		return true, !rt.samePvpZoneRun(division, a, b)
	}
	return true, !rt.sharePartyObject(division, a, b)
}

/*
================
stampPvpZoneTeam

Writes the team number of the place c has just been put at, inside the
character update that placed it: a number in a zone, none outside. Called
wherever a re-entry is prepared, so the entry blob and the spawn row carry
it. A membership another event owner wrote is left alone.
================
*/
func (rt *Runtime) stampPvpZoneTeam(division string, c *enterworld.Character) {
	if rt.PvpZones == nil || c == nil {
		return
	}
	actor := simulation.WorldKey(division, c.Name)
	zone := ""
	if c.World != nil && c.World.Spawn != nil && c.World.Spawn.RegionID != nil {
		zone = rt.PvpZones.Zone(uint16(*c.World.Spawn.RegionID))
	}
	rt.pvpZoneRunLeftInDoor(division, c, zone)
	if zone != "" {
		if number, ok := rt.pvpZoneTeams.assign(actor, rt.pvpZoneTeamKey(division, c)); ok {
			c.EventMembership = &domain.EventMembership{ID: pvpZoneEventID, Team: number}
			return
		}
	}
	rt.pvpZoneTeams.release(actor)
	if c.EventMembership != nil && c.EventMembership.ID == pvpZoneEventID {
		c.EventMembership = nil
	}
}

/*
================
pvpZoneTeamKey

The team c fights in: its run, its party, or itself alone.
================
*/
func (rt *Runtime) pvpZoneTeamKey(division string, c *enterworld.Character) string {
	if member, in := rt.pvpZoneRuns.member(simulation.WorldKey(division, c.Name)); in {
		return fmt.Sprintf("%s\x00run\x00%d", division, member.run)
	}
	gid := enterworld.ObjectIDForCharacter(c)
	if party := rt.rewardPartyOf(division, gid); party != nil {
		return fmt.Sprintf("%s\x00party\x00%d", division, party.Order)
	}
	return fmt.Sprintf("%s\x00alone\x00%d", division, gid)
}

/*
================
assign

The number of actor's team, taking the lowest free one for a team that has
none yet. ok is false when every number is taken: the actor then shows no
team, and the zone's rule still holds on the server.
================
*/
func (teams *pvpZoneTeams) assign(actor, team string) (number uint8, ok bool) {
	teams.mu.Lock()
	defer teams.mu.Unlock()
	if teams.byActor == nil {
		teams.byActor, teams.byTeam = map[string]string{}, map[string]*pvpZoneTeam{}
	}
	if teams.byActor[actor] == team {
		return teams.byTeam[team].number, true
	}
	teams.releaseLocked(actor)
	held := teams.byTeam[team]
	if held == nil {
		var taken [pvpZoneTeamNumbers]bool
		for _, other := range teams.byTeam {
			taken[other.number] = true
		}
		free := -1
		for candidate := firstPvpZoneTeamNumber; candidate < pvpZoneTeamNumbers; candidate++ {
			if !taken[candidate] {
				free = candidate
				break
			}
		}
		if free < 0 {
			return noPvpZoneTeam, false
		}
		held = &pvpZoneTeam{number: uint8(free)}
		teams.byTeam[team] = held
	}
	held.actors++
	teams.byActor[actor] = team
	return held.number, true
}

/*
================
release

Gives actor's place in its team back; the team's number is free again once
its last actor has left.
================
*/
func (teams *pvpZoneTeams) release(actor string) {
	teams.mu.Lock()
	defer teams.mu.Unlock()
	teams.releaseLocked(actor)
}

/*
================
releaseLocked
================
*/
func (teams *pvpZoneTeams) releaseLocked(actor string) {
	team, held := teams.byActor[actor]
	if !held {
		return
	}
	delete(teams.byActor, actor)
	if entry := teams.byTeam[team]; entry != nil {
		if entry.actors--; entry.actors <= 0 {
			delete(teams.byTeam, team)
		}
	}
}
