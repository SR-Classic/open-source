/*
===========================================================================

customdrops.go - a kill of a listed monster rolls the shard's own drops
(port-only, not native)

The original game has no operator drop table. With SRO_CUSTOM_DROPS on,
the kill planner asks the shard's tables (item/customdrops) two things
about the defeated monster: whether it still leaves gold and the game's
own items, and which own rows to roll. Each own row is rolled once per
kill at its own chance, outside the game's drop capacity and the beta
drop cap, and then passes the same level-gap gate as every other drop.
Unset or "off" is native: no table is loaded and the planner is unchanged.

===========================================================================
*/

package action

import (
	"time"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/customdrops"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
Runtime.ConfigureCustomDrops

Off never reads the tables. On fails startup when a table is absent or
malformed, or names a monster or an item that is not installed.
================
*/
func (rt *Runtime) ConfigureCustomDrops(dir string) error {
	enabled, err := customdrops.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	known := map[string]bool{}
	for _, ref := range monster.LoadMonsterRefs(dir) {
		known[ref.Codename] = true
	}
	table, err := customdrops.Load(dir, customdrops.Sources{
		Items:        rt.deps.ItemReferences(),
		KnownMonster: func(codename string) bool { return known[codename] },
	})
	if err != nil {
		return err
	}
	rt.CustomDrops = table
	return nil
}

/*
================
customKill

One kill as the own-drop steps need it.
================
*/
type customKill struct {
	killer *enterworld.Character
	mob    monster.Instance
	at     simulation.Spawn
	now    time.Time
}

/*
================
Runtime.customMonsterDrops

The defeated monster's own rows, each rolled once: a row that hits leaves
one stack of an even count in its range, of the row's item or of one
member of its group. Every item is owned by the killer,
passes the level-gap gate and is scattered like any other drop. Nil when
the monster has no row, and nil when a roll source fails, as the planner's
other rolls do.
================
*/
func (rt *Runtime) customMonsterDrops(kill customKill) []grounditem.Item {
	rows := rt.CustomDrops.Drops(kill.mob.Ref.Codename)
	if len(rows) == 0 || kill.killer == nil || kill.killer.Level == nil || rt.DropRoll == nil {
		return nil
	}
	var prepared []grounditem.Item
	for _, row := range rows {
		draw, ok := rt.rollCombinedMillion()
		if !ok {
			return nil
		}
		if !row.Rolled(draw) {
			continue
		}
		count, err := rt.DropRoll()
		if err != nil {
			return nil
		}
		member, err := rt.DropRoll()
		if err != nil {
			return nil
		}
		chosen := loot.DropItem{Codename: row.Pick(member), Count: row.Count(count), Assigned: true, OwnTable: true}
		if item, ok := rt.prepareSelectedDrop(chosen, kill.at, kill.killer.Name, kill.now); ok {
			prepared = append(prepared, item)
		}
	}
	return rt.admitKillDrops(kill, prepared)
}

/*
================
Runtime.customOnlyKillLoot

The whole reward of a monster whose rule switches the game's own items
off: its gold heaps when the rule keeps gold, at the native heap count,
and its own rows. No equipment, no consumables, no event or unique extras.
================
*/
func (rt *Runtime) customOnlyKillLoot(kill customKill, rule customdrops.Rule) []grounditem.Item {
	var gold []grounditem.Item
	if items := rt.deps.ItemReferences(); rule.Gold && items != nil {
		_, passes, _ := loot.MonsterDropBudget(kill.mob.Rarity(), kill.mob.Ref.Codename)
		for pass := 0; pass < passes; pass++ {
			if heap, ok := rt.prepareGoldHeap(items, kill.mob, kill.at, kill.killer.Name, kill.now); ok {
				gold = append(gold, heap)
			}
		}
	}
	return append(rt.admitKillDrops(kill, gold), rt.customMonsterDrops(kill)...)
}

/*
================
Runtime.admitKillDrops

The publish side of a planned drop, as the planner does it: the level-gap
gate per item, the killer as owner, and the scatter.
================
*/
func (rt *Runtime) admitKillDrops(kill customKill, prepared []grounditem.Item) []grounditem.Item {
	ownerJID := enterworld.ObjectIDForCharacter(kill.killer)
	admitted := make([]grounditem.Item, 0, len(prepared))
	for _, planned := range prepared {
		if !rt.admitMonsterDrop(uint8(*kill.killer.Level), kill.mob) {
			continue
		}
		planned.OwnerJID = ownerJID
		admitted = append(admitted, rt.scatterMonsterDrop(planned, kill.at, kill.mob.Rarity()))
	}
	return admitted
}
