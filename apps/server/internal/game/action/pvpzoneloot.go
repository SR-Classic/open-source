/*
===========================================================================

pvpzoneloot.go - what a death in a zone costs and pays (port-only, not native)

The original game rolls one item of the bag onto the ground at a death, by
chance. A zone of the shard (world/pvpzone, SRO_PVP_ZONES) has rules of
its own, and this file applies three of them:

  - Every item of the zone's loot list that the dead player carries in his
    bag falls to the ground, whatever killed him. Nothing he wears falls.
    The items have no owner: whoever reaches them first picks them up.
  - A kill of a player leaves one piece of the zone's kill reward where
    the victim fell, made by the kill and dropped as a monster drops its
    loot: scattered, and the killer's for the usual reservation.
  - The dead come back to life at the zone's return point and nowhere else.

The client shows a death when the killing hit lands, not when the server
settles it, and holds the drops that directly follow a victim's dead frame
until then. So the frames of a zone death's drops are not handed back with
the death's other frames: they wait in rt.pvpZoneDeathFrames, by victim,
and every place that publishes a player's dead frame appends them right
after it (takePvpZoneDeathFrames).

Unset, rt.PvpZones is nil and none of this runs.

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// pvpZoneDropRarity scatters a fallen item like an ordinary monster's drop.
const pvpZoneDropRarity = 0

/*
================
pvpZoneDeathDropsInDoor

Inside the fatal hit's door: the dead player's listed bag items leave the
bag and lie around the corpse. An item goes to the ground first and leaves
the bag only once it lies there, so a full ground registry loses nothing.
The spawn frames wait for the dead frame (holdPvpZoneDeathFrames); the
victim's own bag frames are returned.
================
*/
func (rt *Runtime) pvpZoneDeathDropsInDoor(division string, c *enterworld.Character, now int64) deathCost {
	var cost deathCost
	if rt.PvpZones == nil || c == nil {
		return cost
	}
	at := rt.liveSpawn(simulation.WorldKey(division, c.Name), c, now)
	zone := rt.PvpZones.Zone(at.RegionID)
	if zone == "" {
		return cost
	}
	inv := bagOf(c)
	var listed []inventory.Item
	for _, item := range inv.Items() {
		if !inventory.IsEquipmentSlot(item.Slot) && item.Slot < inventory.BagEnd(c) && rt.PvpZones.Drops(zone, item.Codename) {
			listed = append(listed, item)
		}
	}
	var fallen []grounditem.Item
	for _, item := range listed {
		planned := rt.scatterMonsterDrop(PlanItemDrop(item, item.Quantity, at, c.Name, rt.Now()), at, pvpZoneDropRarity)
		added := rt.addCharacterGround(division, c, planned)
		if added.Gid == 0 {
			continue
		}
		if _, fault := inv.DeathDrop(item.Slot); fault != nil {
			rt.Ground.Remove(division, added.Gid)
			continue
		}
		cost.actor = append(cost.actor, wire.Frame{Opcode: wire.OpItemMoveResponse, Payload: wire.EncodeGroundDropResult(item.Slot)})
		fallen = append(fallen, added)
	}
	if len(fallen) == 0 {
		return cost
	}
	c.MissionInventory = rowsFromInvItems(inv.Items())
	spawns := rt.groundReferences(fallen)
	for _, item := range fallen {
		spawns = append(spawns, wire.DropBroadcastFrames(item.SpawnRow(true))...)
	}
	rt.holdPvpZoneDeathFrames(division, c.Name, spawns)
	cost.actor = append(cost.actor, rt.updateQuestInventory(c)...)
	return cost
}

/*
================
pvpZoneKillRewardInDoor

Inside the fatal hit's door, for the kill of an opponent of a zone: one
piece of the zone's kill reward on the ground where the victim fell, as
a monster's drop lies there. Nothing goes into a bag. Its spawn frames
wait for the victim's dead frame with the victim's own drops.
================
*/
func (rt *Runtime) pvpZoneKillRewardInDoor(division string, killer, victim *enterworld.Character, now int64) {
	if _, hostile := rt.pvpZoneOpponents(division, killer, victim, now); !hostile {
		return
	}
	at := rt.liveSpawn(simulation.WorldKey(division, victim.Name), victim, now)
	reward := rt.PvpZones.Rule(rt.PvpZones.Zone(at.RegionID)).KillReward
	if reward == "" {
		return
	}
	item, ok := rt.prepareSelectedDrop(loot.DropItem{Codename: reward, Count: 1, Assigned: true, OwnTable: true}, at, killer.Name, rt.Now())
	if !ok {
		return
	}
	item.OwnerJID = enterworld.ObjectIDForCharacter(killer)
	added := rt.addCharacterGround(division, victim, rt.scatterMonsterDrop(item, at, pvpZoneDropRarity))
	if added.Gid == 0 {
		return
	}
	rt.holdPvpZoneDeathFrames(division, victim.Name,
		append(rt.groundReferences([]grounditem.Item{added}), wire.DropBroadcastFrames(added.SpawnRow(true))...))
}

/*
================
holdPvpZoneDeathFrames

Keeps the spawn frames of a death's drops until the victim's dead frame
is published. A death settles and is published under one division lock,
so the frames of one death never meet another's.
================
*/
func (rt *Runtime) holdPvpZoneDeathFrames(division, victim string, frames []wire.Frame) {
	if len(frames) == 0 {
		return
	}
	key := simulation.WorldKey(division, victim)
	held, _ := rt.pvpZoneDeathFrames.Load(key)
	waiting, _ := held.([]wire.Frame)
	rt.pvpZoneDeathFrames.Store(key, append(waiting, frames...))
}

/*
================
takePvpZoneDeathFrames

The held spawn frames of victim's death, for the publisher to append
directly after the dead frame. Nil for a death that dropped nothing.
================
*/
func (rt *Runtime) takePvpZoneDeathFrames(division, victim string) []wire.Frame {
	held, ok := rt.pvpZoneDeathFrames.LoadAndDelete(simulation.WorldKey(division, victim))
	if !ok {
		return nil
	}
	frames, _ := held.([]wire.Frame)
	return frames
}

/*
================
pvpZoneRebirth

Where a corpse lying in a zone comes back to life: the zone's return
point in the open field, when the zone names one.
================
*/
func (rt *Runtime) pvpZoneRebirth(corpseRegion uint16) (travelPoint, bool) {
	if rt.PvpZones == nil {
		return travelPoint{}, false
	}
	rule := rt.PvpZones.Rule(rt.PvpZones.Zone(corpseRegion))
	if !rule.HasReturn {
		return travelPoint{}, false
	}
	return travelPoint{
		spawn: simulation.Spawn{RegionID: rule.Return.Region, X: rule.Return.X, Y: rule.Return.Y, Z: rule.Return.Z},
		world: instance.ID(domain.DefaultWorldInstance),
	}, true
}
