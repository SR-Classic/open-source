/*
===========================================================================

sookarena_tables.go - the Survival Arena's chest from the shard's own tables

Port-only, not native. The arena's own chest draws gear of the character's
level from the level tables (sookarena_rewards.go). With
SRO_ARENA_CHEST_TABLES on, the chest is rolled from the operator's three
tables instead (item/arenachest): how many slots a stage has, which sort a
slot is of, and which item of that sort it holds. Only the chest's content
changes: the stages, the decision to take or to risk, the checkpoint and
the claim are the arena's. Unset or "off" no table is read and the chest
is the arena's own.

The tables name every item, so neither the level tables nor the cap stage
shape this chest: what the operator lists is what a chest can hold.

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/arenachest"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/tunables"
)

/*
================
Runtime.ConfigureArenaChest

Off never reads the tables. On fails startup when a table is absent or
malformed, or names an item that is not installed, so a half-read chest
never reaches a player.
================
*/
func (rt *Runtime) ConfigureArenaChest(dir string) error {
	enabled, err := arenachest.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	chest, err := arenachest.Load(dir, arenachest.Sources{
		Items: rt.deps.ItemReferences(),
		MaxStack: func(ref *enterworld.ItemRef) int {
			return int(rt.maxStackFor(ref.TypeFlags(), ref.Codename))
		},
	}, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rt.ArenaChest = chest
	return nil
}

/*
================
Runtime.rollSookChestFromTables

One stage's chest from the tables, inside the chest's capacity. A piece of
equipment is prepared as a unique's drop is, so it carries its rolled
stats and the row's plus; anything else is the row's stack. A slot whose
item cannot be prepared is left out rather than replaced: the tables are
checked at startup, so that is a refusal of the moment, not a wrong row.
================
*/
func (rt *Runtime) rollSookChestFromTables(run *sookArenaRun, c *enterworld.Character, stage int) []domain.InventoryRow {
	refs := rt.deps.ItemReferences()
	if refs == nil {
		return nil
	}
	room := int(min(tunables.Current().Int(tunables.SookChestCapacity), arenaChestLimit))
	items := []inventory.Item{}
	for _, pick := range rt.ArenaChest.Roll(stage, room, rt.arenaDraw) {
		item, ok := rt.arenaTableItem(run, c, refs, pick)
		if !ok {
			continue
		}
		item.Slot = uint8(len(items))
		items = append(items, item)
	}
	return rowsFromInvItems(items)
}

/*
================
Runtime.arenaTableItem

One rolled slot as an inventory item.
================
*/
func (rt *Runtime) arenaTableItem(run *sookArenaRun, c *enterworld.Character, refs enterworld.ItemRefSource, pick arenachest.Pick) (inventory.Item, bool) {
	if pick.Equipment {
		drop, ok := rt.prepareSelectedDrop(loot.DropItem{Codename: pick.Codename, Count: 1, Plus: uint8(pick.Plus), FromUnique: true},
			run.center, c.Name, rt.Now())
		if !ok {
			return inventory.Item{}, false
		}
		return groundInventoryItem(drop, 1), true
	}
	ref, found := refs.ItemRefByCodename(pick.Codename)
	if !found || ref == nil {
		return inventory.Item{}, false
	}
	return inventory.Item{RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), Quantity: uint16(pick.Count)}, true
}
