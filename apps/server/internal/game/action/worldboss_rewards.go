/*
===========================================================================

worldboss_rewards.go - what a world boss pays one player, and the result he reads

Port-only, not native (the world bosses, worldboss.go).
A boss drops nothing; every player who earned the kill is paid on his own
from the shard's reward tables (game/worldboss/reward.go). This file turns
one rolled reward into items and points and hands them over: each item
into the bag, else into the account's storage, else it is lost and the
result says so (the same order as the Tower of Death, tower_rewards.go,
whose steps it shares).

A piece of equipment, named in the table or drawn for the player's level,
is prepared as a unique's drop is, so it carries its rolled stats and the
row's plus and the shard's cap stage and drop rules hold. Experience and
skill points go through the game's own gain, so the shard's rates apply.

The result (what was paid and where each thing went) is sent once, with
the item references ahead of it, so its window shows every item's picture
and tooltip like any item. Nothing teleports the player, so unlike the
tower's result it need not be repeated.

===========================================================================
*/
package action

import (
	"time"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/worldboss"
)

// worldBossResultMs is how long the reward's window stays unless it is
// closed (the tower's time, towerResultMs).
const worldBossResultMs = 20000

/*
================
Runtime.rollWorldBossReward

The items of one player's reward, and its experience and skill points. A
pick that cannot be prepared is left out: the tables are checked at
startup, so that is a refusal of the moment (a drop rule of the cap
stage, a missing reference), not a wrong row, and the log names it.
================
*/
func (rt *Runtime) rollWorldBossReward(kill worldBossKill, c *enterworld.Character, event *worldboss.Event) (items []inventory.Item, exp, sp int64) {
	refs := rt.deps.ItemReferences()
	if refs == nil {
		return nil, 0, 0
	}
	piece := func(codename string, plus int) {
		drop, ok := rt.prepareSelectedDrop(loot.DropItem{Codename: codename, Count: 1, Plus: uint8(plus), FromUnique: true}, kill.at, c.Name, rt.Now())
		if !ok {
			log.WithFields(log.Fields{"character": c.Name, "item": codename}).Info("worldboss: a reward piece is refused by the drop rules and left out")
			return
		}
		items = append(items, groundInventoryItem(drop, 1))
	}
	for _, pick := range rt.worldBoss.rewards.Roll(event.Kind, rt.arenaDraw) {
		switch {
		case pick.Kind == worldboss.RewardExp:
			exp += int64(pick.Count)
		case pick.Kind == worldboss.RewardSP:
			sp += int64(pick.Count)
		case pick.Equipment:
			level := uint8(min(int64(towerRewardLevelCap), max(int64(1), rewardLevel(c))))
			tier := 0
			if pick.Star {
				tier = towerStarTier
			}
			if _, codename, ok := rt.arenaGear(refs, uint8(rt.arenaDraw(towerRewardRaces)), level, tier); ok {
				piece(codename, pick.Plus)
			}
		default:
			ref, found := refs.ItemRefByCodename(pick.Codename)
			if !found || ref == nil {
				continue
			}
			if enterworld.IsEquipment(ref) {
				for range pick.Count {
					piece(ref.Codename, pick.Plus)
				}
				continue
			}
			// A stack is handed over in pieces the item's own cap allows.
			most := max(int(rt.maxStackFor(ref.TypeFlags(), ref.Codename)), 1)
			for left := pick.Count; left > 0; left -= most {
				items = append(items, inventory.Item{RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(),
					Quantity: uint16(min(left, most))})
			}
		}
	}
	return items, exp, sp
}

/*
================
Runtime.payWorldBoss

Pays c for the kill and sends him the result, and hands the reward to the
achievements (port-only, achievements_deeds.go). Called with the
division's lock held, after the account's claim was taken.
================
*/
func (rt *Runtime) payWorldBoss(kill worldBossKill, c *enterworld.Character, event *worldboss.Event, now time.Time) {
	items, exp, sp := rt.rollWorldBossReward(kill, c, event)
	lines := make([]worldboss.RewardLine, 0, len(items))
	for index := range items {
		// The slot only numbers the items of the display's projection.
		items[index].Slot = uint8(index)
		lines = append(lines, worldboss.RewardLine{Name: rt.itemDisplayName(items[index].Codename),
			Count: int(items[index].Quantity), Plus: int(items[index].Plus)})
	}
	var frames []wire.Frame
	if len(items) > 0 {
		// A projection that fails leaves the names: the reward itself stands.
		if rows, err := rt.shopInventoryRows(items, nil); err == nil && len(rows) == len(lines) {
			for index, row := range rows {
				lines[index].Ref, lines[index].Type, lines[index].Body = row.Ref, row.Type, row.Body
			}
			frames = append(frames, rt.commerceReferences(items, nil))
		}
	}
	var kept []inventory.Item
	for index, item := range items {
		switch granted, ok := rt.towerRewardIntoBag(c, item); {
		case ok:
			frames = append(frames, granted...)
			kept = append(kept, item)
		case rt.storeInAccountStorage(c, item):
			lines[index].Where = worldboss.RewardStored
			kept = append(kept, item)
		default:
			lines[index].Where = worldboss.RewardLost
			log.WithFields(log.Fields{"character": c.Name, "item": item.Codename}).Info("worldboss: a reward found no room in bag or storage and is lost")
		}
	}
	if (exp > 0 || sp > 0) && rt.UpdateExperience != nil {
		gained, _ := rt.UpdateExperience(c, exp, sp*progression.SkillExpPerSP, 0)
		frames = append(frames, gained...)
	}
	result := worldboss.Result{ID: now.UnixMilli(), Title: event.Title, CloseMs: worldBossResultMs, Exp: exp, SP: sp, Rewards: lines}
	frames = append(frames, rt.worldBossStateFrame(kill.division, &result))
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(kill.division, c.Name, frames)
	}
	rt.noteAchievementBossReward(kill, c, string(event.Kind), kept)
	log.WithFields(log.Fields{"character": c.Name, "event": event.Kind, "items": len(lines), "exp": exp, "sp": sp}).Info("worldboss: reward paid")
}
