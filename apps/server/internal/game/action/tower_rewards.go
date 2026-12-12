/*
===========================================================================

tower_rewards.go - what a climb pays when it ends, and the result the player reads

Port-only, not native (the Tower of Death, tower.go).
A climb pays once, at its end, for the last fifth floor it passed, whether
the player left, fell or ran out of time. The table says what (game/tower
reward.go); this file turns a rolled reward into items and hands them
over: each into the bag, else into the account's storage, else it is lost
and the result says so.

The reward is rolled the moment its fifth floor is passed, not at the end
(the rest shows the items themselves, as the Survival
Arena's checkpoint does). So what the rest shows is exactly what leaving
pays, and what a death on a later floor pays too; passing the next fifth
floor rolls a new reward from that tier's rows, which replaces it.

A piece of equipment is drawn among everything the game drops at the
player's level and prepared as a unique's drop is, so it carries its
rolled stats and the row's plus: the Survival Arena's own way to a chest
piece (arenaGear, sookarena_rewards.go), followed here so the shard's cap
stage and drop rules hold for the tower too.

The result (how the climb ended, what it paid and where each thing went)
is the climb's last state. The client drops everything of a world it
leaves, and the way home is a teleport, so the result is sent again every
second for as long as its window stays (towerResultMs). Each item travels
as a shop preview does (shopInventoryRows, with its references ahead of
it), so the window shows its picture and its tooltip like any item.

===========================================================================
*/
package action

import (
	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/tower"
	"opensro.online/server/internal/game/world/simulation"
)

// towerResultMs is how long a finished climb's result is sent again: the
// time its window stays on the player's screen (twenty
// seconds or until closed).
const towerResultMs = 20000

// towerRewardLevelCap is the highest level equipment is drawn for: the
// game's own top (sookarena_rewards.go draws the same way).
const towerRewardLevelCap = 90

// towerStarTier is arenaGear's tier of a Seal of Star piece.
const towerStarTier = 1

// towerRewardRaces is how many races equipment is drawn among: Chinese
// and European.
const towerRewardRaces = 2

/*
================
towerFinished

A finished climb's last state, sent again until its time is over.
================
*/
type towerFinished struct {
	division, name string
	state          tower.State
	// references are the item references the result's pictures need, sent
	// ahead of every sending of the state.
	references    []wire.Frame
	until, nextAt int64
}

/*
================
Runtime.towerReward

The reward run pays if it ended now. It is rolled once per secured floor:
asked again for the same floor it answers the same items. With it the
items are prepared as the player's display draws them (run.preview, with
run.references ahead).
================
*/
func (rt *Runtime) towerReward(run *towerRun, c *enterworld.Character) []inventory.Item {
	secured := run.program.Secured()
	if secured == run.rewardFor {
		return run.reward
	}
	run.rewardFor, run.reward, run.preview, run.references = secured, rt.rollTowerReward(run, c), nil, nil
	for index := range run.reward {
		// The slot only numbers the items of the display's projection.
		run.reward[index].Slot = uint8(index)
		item := run.reward[index]
		run.preview = append(run.preview, tower.RewardLine{Name: rt.itemDisplayName(item.Codename), Count: int(item.Quantity), Plus: int(item.Plus)})
	}
	if len(run.reward) == 0 {
		return nil
	}
	// A projection that fails leaves the names: the reward itself stands.
	if rows, err := rt.shopInventoryRows(run.reward, nil); err == nil && len(rows) == len(run.preview) {
		for index, row := range rows {
			run.preview[index].Ref, run.preview[index].Type, run.preview[index].Body = row.Ref, row.Type, row.Body
		}
		run.references = []wire.Frame{rt.commerceReferences(run.reward, nil)}
	}
	return run.reward
}

/*
================
Runtime.rollTowerReward

The items of one reward for what run has secured. A pick that cannot be
prepared is left out: the table is checked at startup, so that is a
refusal of the moment (a drop rule, a missing reference), not a wrong row.
================
*/
func (rt *Runtime) rollTowerReward(run *towerRun, c *enterworld.Character) []inventory.Item {
	refs := rt.deps.ItemReferences()
	if refs == nil || rt.tower.rewards == nil {
		return nil
	}
	var items []inventory.Item
	for _, pick := range rt.tower.rewards.Roll(run.program.Secured(), rt.arenaDraw) {
		if pick.Equipment {
			if item, ok := rt.towerRewardPiece(run, c, refs, pick); ok {
				items = append(items, item)
			}
			continue
		}
		ref, found := refs.ItemRefByCodename(pick.Codename)
		if !found || ref == nil {
			continue
		}
		// A stack is handed over in pieces the item's own cap allows.
		most := max(int(rt.maxStackFor(ref.TypeFlags(), ref.Codename)), 1)
		for left := pick.Count; left > 0; left -= most {
			items = append(items, inventory.Item{RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(),
				Quantity: uint16(min(left, most))})
		}
	}
	return items
}

/*
================
Runtime.towerRewardPiece

One piece of equipment fitting the player's level, of either race, plain
or Seal of Star, at the pick's plus.
================
*/
func (rt *Runtime) towerRewardPiece(run *towerRun, c *enterworld.Character, refs enterworld.ItemRefSource, pick tower.RewardPick) (inventory.Item, bool) {
	level := uint8(min(int64(towerRewardLevelCap), max(int64(1), rewardLevel(c))))
	tier := 0
	if pick.Star {
		tier = towerStarTier
	}
	_, codename, ok := rt.arenaGear(refs, uint8(rt.arenaDraw(towerRewardRaces)), level, tier)
	if !ok {
		return inventory.Item{}, false
	}
	drop, ok := rt.prepareSelectedDrop(loot.DropItem{Codename: codename, Count: 1, Plus: uint8(pick.Plus), FromUnique: true},
		run.center, c.Name, rt.Now())
	if !ok {
		return inventory.Item{}, false
	}
	return groundInventoryItem(drop, 1), true
}

/*
================
Runtime.payTowerReward

Hands the climb's reward to c, who is back in the open world: each item
into the bag, else into the account's storage, else it is lost. The lines
of the result, one per item, each saying where it went. Called with the
division's lock held.
================
*/
func (rt *Runtime) payTowerReward(run *towerRun, c *enterworld.Character) []tower.RewardLine {
	reward := rt.towerReward(run, c)
	if len(reward) == 0 {
		return nil
	}
	lines := append([]tower.RewardLine{}, run.preview...)
	var frames []wire.Frame
	var kept []inventory.Item
	for index, item := range reward {
		switch granted, ok := rt.towerRewardIntoBag(c, item); {
		case ok:
			frames = append(frames, granted...)
			kept = append(kept, item)
		case rt.storeInAccountStorage(c, item):
			lines[index].Where = tower.RewardStored
			kept = append(kept, item)
		default:
			lines[index].Where = tower.RewardLost
			log.WithFields(log.Fields{"character": c.Name, "item": item.Codename}).Info("tower: a reward found no room in bag or storage and is lost")
		}
	}
	if len(frames) > 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(run.division, run.name, frames)
	}
	// Port-only, not native (achievements_deeds.go): the reward's sealed
	// pieces are finds.
	rt.noteAchievementDeeds(run.division, c.Name, achievements.Deeds{Finds: rt.achievementFinds(kept)})
	log.WithFields(log.Fields{"character": c.Name, "secured": run.program.Secured(), "items": len(lines)}).Info("tower: reward paid")
	// Paid once: a climb that is ended twice hands nothing over again.
	run.reward = nil
	return lines
}

/*
================
Runtime.towerRewardIntoBag

One item into c's bag, committed on its own so a full bag stops only this
item. The frames that show it to the player.
================
*/
func (rt *Runtime) towerRewardIntoBag(c *enterworld.Character, item inventory.Item) ([]wire.Frame, bool) {
	rows, frames, err := rt.planBagChange(c, func(inv *inventory.Inventory) error {
		grant, fault := inv.GrantStack(item, rt.maxStackFor(item.TypeFlags, item.Codename))
		if fault != nil {
			return fault
		}
		if grant.GroundRemainder != 0 {
			return errTowerBagFull
		}
		return nil
	})
	if err != nil {
		return nil, false
	}
	if !rt.deps.Update(c, "tower-reward", func() bool {
		c.MissionInventory = rows
		return true
	}) {
		return nil, false
	}
	return frames, true
}

// errTowerBagFull is a bag that takes only part of a stack: the stack then
// goes to the storage whole.
var errTowerBagFull = towerError("tower: the bag is full")

// towerError is a constant error of this file.
type towerError string

func (e towerError) Error() string { return string(e) }

/*
================
Runtime.keepTowerResult

Keeps a finished climb's last state to be sent again (advanceTowerResults)
and answers the frames of its first sending: the item references, then the
state.
================
*/
func (rt *Runtime) keepTowerResult(run *towerRun, state tower.State, references []wire.Frame, now int64) []wire.Frame {
	state.ID, state.CloseMs = now, towerResultMs
	rt.tower.results.Store(simulation.WorldKey(run.division, run.name), &towerFinished{division: run.division, name: run.name,
		state: state, references: references, until: now + towerResultMs, nextAt: now + towerStateMs})
	return append(append([]wire.Frame{}, references...), wire.Frame{Opcode: tower.OpState, Payload: tower.EncodeState(state)})
}

/*
================
Runtime.advanceTowerResults

Sends every kept result again once a second, with the time its window has
left, and drops it when that time is over.
================
*/
func (rt *Runtime) advanceTowerResults(now int64) {
	rt.tower.results.Range(func(key, value any) bool {
		result := value.(*towerFinished)
		if now >= result.until {
			rt.tower.results.Delete(key)
			return true
		}
		if now < result.nextAt || rt.PushCharacterFrames == nil {
			return true
		}
		result.nextAt = now + towerStateMs
		state := result.state
		state.CloseMs = result.until - now
		rt.PushCharacterFrames(result.division, result.name,
			append(append([]wire.Frame{}, result.references...), wire.Frame{Opcode: tower.OpState, Payload: tower.EncodeState(state)}))
		return true
	})
}

/*
================
Runtime.storeInAccountStorage

One item into the account's storage of c, merged onto a stack that has
room or into a free slot. False when the storage is full or cannot be
reached. Called with the division's lock held.
================
*/
func (rt *Runtime) storeInAccountStorage(c *enterworld.Character, item inventory.Item) bool {
	if rt.storageAuthority == nil || c == nil {
		return false
	}
	_, err := rt.storageAuthority.TransactStorage(c, func(_ *domain.Character, storage *domain.AccountStorage) error {
		room, fault := inventory.NewStorageRoom(invItemsFromRowsWithin(storage.Rows, storage.Capacity), uint8(storage.Capacity))
		if fault != nil {
			return fault
		}
		if _, fault := room.GrantStack(item, rt.maxStackFor(item.TypeFlags, item.Codename)); fault != nil {
			return fault
		}
		storage.Rows = rowsFromInvItems(room.Items())
		return nil
	})
	return err == nil
}
