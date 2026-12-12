/*
===========================================================================

inventorysort.go - the inventory's stack and sort buttons, on the server

Port-only, not native (SRO_SR_CLASSIC_INVENTORY_SORT).
A player asks with one byte (stack or sort); everything else is the
server's: it takes the bag it holds, rearranges it in one step
(item/inventory/arrange.go, which proves that every item is still there
and only moved), commits the rows in one store transaction and tells the
client the bag that came of it.

The condition is that nothing can be gained or lost by it,
whatever a player tries around the click. What stands against that:

  - The request names no slot, no item and no amount, so there is nothing
    in it to forge. A client that holds an item on its cursor, or drags
    one while the answer is on its way, holds a picture only: its next
    move is judged against the server's bag like every move.
  - It runs under the division lock every item operation takes
    (HandleItemMove, the exchange, the stall, alchemy), so no move, drop,
    pickup or trade runs between its read and its write.
  - It is refused while anything else holds a bag slot by number: an open
    exchange, a stall kept or visited, an open shop, warehouse or NPC
    talk, an alchemy batch, a held fuse or Auto Alchemy, a job suit being
    put on, a cast or a teleport in flight; and while the character is dead.
  - A summoning scroll stays on its slot: its creature names that slot.
  - A pickup on its way is cancelled, as any item operation cancels it.
  - One request per character every few seconds.

With the switch off the request is refused and nothing is read.

===========================================================================
*/
package action

import (
	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/inventorysort"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// inventorySortCooldownMs is the shortest time between two requests of
// one character that were let through to the bag.
const inventorySortCooldownMs = 2000

/*
================
Runtime.inventorySortBusy

Whether something else holds the character's bag, or a slot of it by
number, right now.
================
*/
func (rt *Runtime) inventorySortBusy(division string, c *enterworld.Character) bool {
	name := c.Name
	if rt.stallBusy(division, name) || rt.jobDressPending(division, name) || rt.hasOpenSkillCast(division, name) {
		return true
	}
	if _, open := rt.storageSession(division, name); open {
		return true
	}
	if gid, selected := rt.Selected.Get(division, name); selected && rt.Selected.FunctionOpen(division, name, gid) {
		return true
	}
	if _, talking := rt.NpcDialogs.Get(division, name); talking {
		return true
	}
	if _, batch := rt.compoundJob(compoundKey{division, name}); batch {
		return true
	}
	rt.fuseHolds.mu.Lock()
	_, fusing := rt.fuseHolds.jobs[fuseKey{division, name}]
	rt.fuseHolds.mu.Unlock()
	return fusing || rt.autoAlchemyRunning(division, c) || c.NativeTeleportMode != 0
}

/*
================
Runtime.inventorySortRules

What the arrangement asks about a row: the cap the native merge uses, the
rows that stay (a summoning scroll), and the sorted order.
================
*/
func (rt *Runtime) inventorySortRules() inventory.ArrangeRules {
	refs := rt.deps.ItemReferences()
	key := func(item inventory.Item) inventorysort.Key {
		if refs == nil {
			return inventorysort.KeyOf(item, nil)
		}
		ref, _ := refs.ItemRefByCodename(item.Codename)
		return inventorysort.KeyOf(item, ref)
	}
	return inventory.ArrangeRules{
		StackCap: func(item inventory.Item) uint16 { return rt.maxStackFor(item.TypeFlags, item.Codename) },
		Pinned:   func(item inventory.Item) bool { return item.Summon != nil || wire.IsCosSummoner(item.TypeFlags) },
		Less:     func(a, b inventory.Item) bool { return inventorysort.Less(a, b, key(a), key(b)) },
	}
}

/*
================
Runtime.HandleInventorySort

0x7FE9: stack or sort the character's bag. Answers 0x3FE9 with the bag
that came of it, or with the reason nothing was done.
================
*/
func (rt *Runtime) HandleInventorySort(division string, c *enterworld.Character, payload []byte) OpResult {
	if c == nil || !rt.InventorySort {
		return OpResult{DiagnosticRefusal: "inventory sort: the buttons are off"}
	}
	mode, ok := inventorysort.DecodeRequest(payload)
	if !ok {
		return OpResult{DiagnosticRefusal: "inventory sort: malformed request"}
	}
	refused := func(reason uint8) OpResult {
		return OpResult{Frames: []wire.Frame{{Opcode: inventorysort.OpResult, Payload: inventorysort.EncodeRefused(mode, reason)}}}
	}

	unlock := rt.lockDivision(division)
	defer unlock()

	snapshot := rt.characterSnapshot(division, c)
	if snapshot == nil || snapshot.DeletePending {
		return OpResult{DiagnosticRefusal: "inventory sort: no such character"}
	}
	if !enterworld.CharacterAlive(c) {
		return refused(inventorysort.ReasonDead)
	}
	if rt.inventorySortBusy(division, c) {
		return refused(inventorysort.ReasonBusy)
	}
	worldKey := simulation.WorldKey(division, c.Name)
	now := rt.Now().UnixMilli()
	if last, asked := rt.inventorySorts.Load(worldKey); asked && now-last.(int64) < inventorySortCooldownMs {
		return refused(inventorysort.ReasonTooSoon)
	}
	rt.inventorySorts.Store(worldKey, now)
	// Any item operation supersedes a pickup approach in flight (itemmove.go).
	rt.Pending.Clear(grounditem.PendingKey(division, c.Name))

	result := refused(inventorysort.ReasonFailed)
	rules := rt.inventorySortRules()
	rt.deps.Update(c, "inv-sort", func() bool {
		if c.DeletePending {
			return false
		}
		before := invItemsFromBag(c)
		// A row the bag band does not hold (none should exist) would be
		// dropped by writing the band back: then nothing is touched.
		if len(before) != len(c.MissionInventory) {
			log.Warnf("action: inventory sort for %s refused - %d of %d rows lie inside the bag band", c.Name, len(before), len(c.MissionInventory))
			return false
		}
		after, placements, changed, err := inventory.Arrange(before, inventory.EquipmentSlotEnd, inventory.BagEnd(c), mode, rules)
		if err != nil {
			// The proof failed: nothing is written, and the fault is ours to read.
			log.Warnf("action: inventory sort (mode %d) for %s refused by its proof - %v", mode, c.Name, err)
			return false
		}
		result = OpResult{Frames: []wire.Frame{{Opcode: inventorysort.OpResult, Payload: inventorysort.EncodeDone(mode, placements)}}}
		if !changed {
			return false
		}
		c.MissionInventory = rowsFromInvItems(after)
		return true
	})
	return result
}
