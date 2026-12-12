/*
===========================================================================

pvpzonepresence.go - nobody leaves a zone by going offline (port-only, not native)

The original game lets a player log out wherever he stands and find his
character there again. In a zone whose deaths cost the bag, that would be
a way out: go offline with the loot and come back when nobody is looking.
A zone of the shard (world/pvpzone, SRO_PVP_ZONES) may forbid it in its
row ("no logout"), and then three doors are shut:

  - The logout and restart request is refused to a player in the zone.
  - A connection that ends for good while its player stands alive in the
    zone ends as a death on the spot: the zone's loot list falls where he
    stood, for whoever is there. The transport keeps a lost connection
    open for its resume window first, with the character in the world.
  - A player who is dead in the zone when his connection ends, by that
    death or by an earlier one, has chosen the town: his character is put
    at the zone's return point, alive, as the death window's button would
    have put it. He never comes back as a corpse.
  - A player who enters the world again while his character still stands
    in the zone (a reloaded page, a second browser) has left it as well:
    the old connection is dropped at once and the new one shows the
    character only when its client has loaded, so for that time nobody
    could see or strike it. The character dies on the spot like one whose
    connection ended, and the entry finds it at the return point.
  - A character that enters the world inside the zone and that the world
    does not hold has no way to have got there but an ended server (a
    crash, a restart). It wakes at the zone's return point without the
    items of the loot list: nobody is there to drop them for.

Unset, rt.PvpZones is nil and none of this runs.

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
pvpZoneBarsLogout

Whether c stands in a zone that forbids going offline.
================
*/
func (rt *Runtime) pvpZoneBarsLogout(division string, c *enterworld.Character) bool {
	return rt.PvpZones != nil && rt.pvpZoneRuleAt(division, c, rt.Now().UnixMilli()).NoLogout
}

/*
================
pvpZoneFallInDoor

Inside the character's door: c dies where it stands, killed by nobody. The
shared fatal transition settles the death, so the zone's loot list falls
as at any death there. The frames are for every observer.
================
*/
func (rt *Runtime) pvpZoneFallInDoor(division string, c *enterworld.Character, now int64) []wire.Frame {
	dead := int64(0)
	c.CurrentHP = &dead
	public, _ := rt.settlePlayerDeathInDoor(division, c, deathKiller{}, now)
	if owner := rt.clearPlayerAbnormalInDoor(division, c, now); owner != nil {
		owner.fatal = true
		return append(public, rt.playerAbnormalPublication(division, c, owner).public...)
	}
	life := beginFatalLifePublication(enterworld.ObjectIDForCharacter(c))
	baseline, fallen := life.publishDeathBaseline(), life.publishDead()
	public = append(public, wire.Frame{Opcode: baseline.opcode, Payload: baseline.payload},
		wire.Frame{Opcode: fallen.opcode, Payload: fallen.payload})
	return append(public, rt.takePvpZoneDeathFrames(division, c.Name)...)
}

/*
================
pvpZoneDisconnectFallLocked

The session-close half, under the division lock: a player whose connection
ended for good while he stood alive in a zone that forbids going offline
dies there, and those around him see it. Dead, by that death or an earlier
one, he is put at the zone's return point at once.
================
*/
func (rt *Runtime) pvpZoneDisconnectFallLocked(division, name string) {
	if rt.PvpZones == nil {
		return
	}
	c := rt.findCharacter(division, name)
	if c == nil || c.DeletePending || !rt.pvpZoneBarsLogout(division, c) {
		return
	}
	var public []wire.Frame
	rt.deps.Update(c, "pvp-zone-disconnect", func() bool {
		if enterworld.CharacterAlive(c) {
			public = rt.pvpZoneFallInDoor(division, c, rt.Now().UnixMilli())
		}
		rt.pvpZoneSendHomeInDoor(division, c)
		return true
	})
	if len(public) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, c.Name, public)
	}
}

/*
================
pvpZoneLoginReturnLocked

The world-entry half, under the division lock and before the entry is
built: a character that would enter inside a zone that forbids going
offline is put at the zone's return point, without the items of the
zone's loot list.

A session that already holds the character is resuming its socket: its
player never left, and nothing happens. Another session that holds it is
the page before a reload: that entry ends the character's stay as a lost
connection does. A character nobody holds comes from an ended server.
================
*/
func (rt *Runtime) pvpZoneLoginReturnLocked(division, name string, session uint64) {
	if rt.PvpZones == nil {
		return
	}
	if owner, admitted := rt.characterAdmissions.Load(simulation.WorldKey(division, name)); admitted {
		if owner.(populationAdmission).session != session {
			rt.pvpZoneDisconnectFallLocked(division, name)
		}
		return
	}
	c := rt.findCharacter(division, name)
	if c == nil || c.DeletePending || !rt.pvpZoneBarsLogout(division, c) {
		return
	}
	zone := rt.pvpZoneAt(division, c, rt.Now().UnixMilli())
	rt.deps.Update(c, "pvp-zone-login", func() bool {
		forfeitPvpZoneLoot(c, rt.PvpZones, zone)
		rt.pvpZoneSendHomeInDoor(division, c)
		return true
	})
}

/*
================
pvpZoneSendHomeInDoor

Inside the character's door, for a character no session shows: it stands
at the return point of the zone it was in, and a dead one is alive again
with the vitals of a town rebirth. Only the record changes; the next
world entry presents it. A zone that names no return point uses the
character's town.
================
*/
func (rt *Runtime) pvpZoneSendHomeInDoor(division string, c *enterworld.Character) {
	key := simulation.WorldKey(division, c.Name)
	at := rt.liveSpawn(key, c, rt.Now().UnixMilli())
	home, named := rt.pvpZoneRebirth(at.RegionID)
	if !named {
		home = rt.appointedRebirth(division, c)
	}
	revived := !enterworld.CharacterAlive(c)
	state := rt.Worlds.Update(key, func() simulation.WorldState { return simulation.SeedWorldState(c) }, func(w *simulation.WorldState) {
		w.Spawn = home.spawn
		w.MoveSegment = nil
		w.Sitting = false
		w.PostureTransitionUntilMs = 0
		w.SpawnSet = true
		w.MovementSourceSeeded = true
		if revived {
			w.LifeRevision++
		}
	})
	writeBackWorld(c, state)
	c.World.MoveSegment = nil
	setCharacterWorld(c, home.world)
	rt.stampEventTeam(division, c)
	if revived {
		hp, mp, _, _ := rt.playerKeeperVitals(division, c)
		c.CurrentHP, c.CurrentMP = &hp, &mp
		// As the native town teleport clears them.
		c.LastExpLoss, c.DeathKind = 0, 0
	}
}

/*
================
forfeitPvpZoneLoot

Takes every item of the zone's loot list out of c's bag for good. What c
wears and what the list does not name stays.
================
*/
func forfeitPvpZoneLoot(c *enterworld.Character, zones *pvpzone.Table, zone string) {
	inv := bagOf(c)
	var listed []uint8
	for _, item := range inv.Items() {
		if !inventory.IsEquipmentSlot(item.Slot) && item.Slot < inventory.BagEnd(c) && zones.Drops(zone, item.Codename) {
			listed = append(listed, item.Slot)
		}
	}
	if len(listed) == 0 {
		return
	}
	for _, slot := range listed {
		// The slot was read from this bag a moment ago; a refusal would
		// only mean the row is already gone.
		_, _ = inv.DeathDrop(slot)
	}
	c.MissionInventory = rowsFromInvItems(inv.Items())
}
