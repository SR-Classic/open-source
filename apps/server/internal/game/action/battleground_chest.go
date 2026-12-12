/*
===========================================================================

battleground_chest.go - the reward chests of the lobby's modes

Port-only, not native. A mode of the lobby may reward
its players with chests (battlegroundmodedata.txt): one every player who
stayed to the end receives, and one more for the winners. Team Deathmatch
gives its Battle Chest to everyone and its Victory Chest to the winners;
a draw has no winner, and a cancelled match rewards nobody.

A chest is an item that opens from the bag into one rolled reward. It
opens exactly like a crafted box (craftbox.go) and keeps that file's
rules: one row per opening, the bag must have room, the cooldown of the
item row, the announcement flag. What it holds is the lobby's own table,
battlegroundchestdata.txt, with the columns of the box table, read only
when SRO_SR_CLASSIC_BATTLEGROUND is on. The two systems share the opening
and nothing else: neither table is read for the other's switch, and an
item may be a box of one table only.

The chest goes into the bag. A full bag sends it to the account's
storage; when that is full too, the chest is lost and the player reads
why.

===========================================================================
*/

package action

import (
	"fmt"

	log "github.com/sirupsen/logrus"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/item/crafting"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// BattlegroundChestTableFile is the lobby's chest table in the text data
// directory.
const BattlegroundChestTableFile = "battlegroundchestdata.txt"

// The lines a rewarded player may read.
const (
	battlegroundChestStored = "Your inventory is full: %s was sent to your storage."
	battlegroundChestLost   = "Your inventory and your storage are full, so %s could not be delivered. Please make some room before your next match."
)

/*
================
Runtime.ConfigureBattlegroundChests

Called after ConfigureBattleground. Off reads nothing. On, every reward a
mode names must be an installed item; the chest table is read when it is
there, and must be there when a mode names a reward that only it can
open. A chest may not be an item a native use family or the crafting
table already serves.
================
*/
func (rt *Runtime) ConfigureBattlegroundChests(dir string) error {
	if !rt.BattlegroundOn {
		return nil
	}
	refs := rt.deps.ItemReferences()
	table, err := crafting.LoadFile(dir, BattlegroundChestTableFile, refs)
	if err != nil {
		return err
	}
	for box := range table.Boxes() {
		ref, _ := refs.ItemRefByCodename(box)
		if admittedItemUseFamily(ref) != itemUseUnsupported {
			return fmt.Errorf("%s: chest %q already has a native use", BattlegroundChestTableFile, box)
		}
		if rt.CraftBoxes.Holds(box) {
			return fmt.Errorf("%s: chest %q is a box of %s already", BattlegroundChestTableFile, box, crafting.BoxTableFile)
		}
	}
	battleground := rt.ClassicMenu.Battleground()
	for _, category := range battleground.Categories() {
		for _, mode := range battleground.Modes(category.ID) {
			for _, reward := range []string{mode.RewardAll, mode.RewardWinner} {
				if reward == "" {
					continue
				}
				if ref, known := refs.ItemRefByCodename(reward); !known || ref == nil {
					return fmt.Errorf("%s mode %d (%s): reward %q is not an installed item", classicmenu.ModeTableFile, mode.ID, mode.Title, reward)
				}
			}
		}
	}
	rt.BattlegroundChests = table
	return nil
}

/*
================
Runtime.boxTableOf

The table that holds a box item: the crafting table or the lobby's chest
table; nil when neither does.
================
*/
func (rt *Runtime) boxTableOf(codename string) *crafting.Table {
	switch {
	case rt.CraftBoxes.Holds(codename):
		return rt.CraftBoxes
	case rt.BattlegroundChests.Holds(codename):
		return rt.BattlegroundChests
	}
	return nil
}

/*
================
battlegroundRewards

The chests a player of a finished match receives: the mode's chest for
everyone, and the winners' chest when his side won.
================
*/
func battlegroundRewards(mode classicmenu.Mode, won bool) []string {
	var rewards []string
	if mode.RewardAll != "" {
		rewards = append(rewards, mode.RewardAll)
	}
	if won && mode.RewardWinner != "" {
		rewards = append(rewards, mode.RewardWinner)
	}
	return rewards
}

/*
================
Runtime.battlegroundReward

Hands one player his chests, each on its own: into the bag, else into
the account's storage, else it is lost and he reads why. Called with no
lane held, after the player is back in town.
================
*/
func (rt *Runtime) battlegroundReward(division, name string, rewards []string) {
	for _, codename := range rewards {
		grant := []inventory.ItemAmount{{Codename: codename, Count: 1}}
		if err := rt.OperatorGrantItems(division, name, grant); err == nil {
			continue
		}
		line := battlegroundChestStored
		if !rt.battlegroundStore(division, name, codename) {
			line = battlegroundChestLost
			log.WithField("character", name).WithField("item", codename).Info("battleground: a reward found no room in bag or storage and is lost")
		}
		if rt.PushCharacterFrames != nil {
			rt.PushCharacterFrames(division, name, []wire.Frame{sookBanner(fmt.Sprintf(line, rt.itemDisplayName(codename)))})
		}
	}
}

/*
================
Runtime.battlegroundStore

One piece of an item into the account's storage, merged onto a stack
that has room or into a free slot. False when the storage is full or
cannot be reached.
================
*/
func (rt *Runtime) battlegroundStore(division, name, codename string) bool {
	if rt.storageAuthority == nil || rt.deps.ItemReferences() == nil {
		return false
	}
	ref, known := rt.deps.ItemReferences().ItemRefByCodename(codename)
	if !known || ref == nil {
		return false
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, name)
	if c == nil {
		return false
	}
	// The storage step itself is shared with the tower's rewards
	// (storeInAccountStorage, tower_rewards.go).
	return rt.storeInAccountStorage(c, inventory.Item{RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), Quantity: 1})
}

/*
================
Runtime.itemDisplayName

An item's name as a line names it: its display name, else its codename.
================
*/
func (rt *Runtime) itemDisplayName(codename string) string {
	if refs := rt.deps.ItemReferences(); refs != nil {
		if ref, known := refs.ItemRefByCodename(codename); known && ref != nil && ref.Name != "" {
			return ref.Name
		}
	}
	return codename
}
