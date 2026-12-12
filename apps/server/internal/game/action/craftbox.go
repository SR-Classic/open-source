/*
===========================================================================

craftbox.go - opening a crafted box from the bag (port-only, not native)

The original game has no item that opens into a rolled reward. With
SRO_UNDERWORLD_CRAFTING on, a box of the shard's box table (item/crafting)
is used like any bag item: the server rolls one row of the box's table,
checks that the reward fits, and then spends the box and grants the reward
in one step. The client only sends the ordinary item use; it never names
or influences the reward. Unset or "off" is native: no table is loaded and
the same item is one no family serves.

Two things ride on the box's own data. Its item row may author a use
cooldown (the COOLTIME pair the client draws on the icon); the client
shows it but still sends a use during it, so the server holds the same
time. And a table row may be flagged for an announcement: rolling it tells
the whole shard who pulled what.

===========================================================================
*/

package action

import (
	"fmt"
	"sync"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/crafting"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// craftBoxFullLine tells the opener why nothing happened; the box stays.
const craftBoxFullLine = "There is not enough space in your inventory to open the box."

// craftBoxDrawBits is one DropRoll's width; two of them make a box draw.
const craftBoxDrawBits = 15

// craftBoxCooldownField is the authored use cooldown of an item row, in
// milliseconds (enterworld's COOLTIME pair, the client's +0x528).
const craftBoxCooldownField = "useCooldownDuration528"

/*
================
craftBoxUses

When each character may open its next box. Kept in memory only: a restart
forgets a cooldown of a few seconds, which costs nothing.
================
*/
type craftBoxUses struct {
	mu      sync.Mutex
	readyAt map[string]int64
}

/*
================
Runtime.loadCraftBoxes

Off never reads the box table. On fails startup when the table is absent
or malformed, or when it names an item a native use family already serves:
the box table may add a use, never replace one.
================
*/
func (rt *Runtime) loadCraftBoxes(dir string) (*crafting.Table, error) {
	enabled, err := crafting.EnabledFromEnv()
	if err != nil || !enabled {
		return nil, err
	}
	table, err := crafting.Load(dir, rt.deps.ItemReferences())
	if err != nil {
		return nil, err
	}
	for box := range table.Boxes() {
		ref, _ := rt.deps.ItemReferences().ItemRefByCodename(box)
		if admittedItemUseFamily(ref) != itemUseUnsupported {
			return nil, fmt.Errorf("crafting: box %q already has a native use", box)
		}
	}
	return table, nil
}

/*
================
Runtime.craftBoxDraw

Two independent 15-bit draws joined into one 30-bit draw, so a row of a
small weight keeps its share of a table that sums to as much as 2^20.
================
*/
func (rt *Runtime) craftBoxDraw() (uint32, error) {
	if rt.DropRoll == nil {
		return 0, fmt.Errorf("no box roll source")
	}
	high, err := rt.DropRoll()
	if err != nil {
		return 0, err
	}
	low, err := rt.DropRoll()
	if err != nil {
		return 0, err
	}
	const mask = 1<<craftBoxDrawBits - 1
	return (high&mask)<<craftBoxDrawBits | low&mask, nil
}

/*
================
craftBoxCooldownMs

The box row's authored cooldown; 0 when the row authors none.
================
*/
func craftBoxCooldownMs(ref *enterworld.ItemRef) int64 {
	duration, authored := ref.NativeFields.Lookup(craftBoxCooldownField)
	if !authored || duration <= 0 {
		return 0
	}
	return int64(duration)
}

/*
================
Runtime.craftBoxCooling

Whether the character opened a box less than a cooldown ago. All boxes
share one clock per character, as they share one cooldown group.
================
*/
func (rt *Runtime) craftBoxCooling(key string, nowMs int64) bool {
	rt.craftBoxes.mu.Lock()
	defer rt.craftBoxes.mu.Unlock()
	return rt.craftBoxes.readyAt[key] > nowMs
}

/*
================
Runtime.craftBoxOpened
================
*/
func (rt *Runtime) craftBoxOpened(key string, readyAtMs int64) {
	rt.craftBoxes.mu.Lock()
	defer rt.craftBoxes.mu.Unlock()
	if rt.craftBoxes.readyAt == nil {
		rt.craftBoxes.readyAt = map[string]int64{}
	}
	rt.craftBoxes.readyAt[key] = readyAtMs
}

/*
================
Runtime.announceCraftBox

"[<player>] pulled <item> from <box>" to the whole shard, on the drop
notice channel and under its own per-minute bucket.
================
*/
func (rt *Runtime) announceCraftBox(division, player string, box *enterworld.ItemRef, item string, nowMs int64) {
	reward, found := rt.deps.ItemReferences().ItemRefByCodename(item)
	if !found || reward == nil {
		return
	}
	name := func(ref *enterworld.ItemRef) string {
		if ref.Name != "" {
			return ref.Name
		}
		return ref.Codename
	}
	text := fmt.Sprintf("[%s] pulled %s from %s", player, name(reward), name(box))
	rt.announce(division, announceCraftBox, text, wire.NoticeLink{Player: player}, reward.RefObjID, nowMs)
}

/*
================
Runtime.useCraftBox

Runs inside the item-use door. The reward is rolled first and must fit the
bag as it stands, the box still in it, so a refusal spends nothing; only
then do the box's removal and the grant land together.
================
*/
func (rt *Runtime) useCraftBox(use persistentSummonUse, result *OpResult) bool {
	c := use.character
	key := use.division + ":" + c.Name
	if rt.craftBoxCooling(key, use.nowMs) {
		*result = itemUseFailure(wire.ErrCodeItemReuseDelay)
		return false
	}
	which, err := rt.craftBoxDraw()
	if err != nil {
		result.DiagnosticRefusal = "item-use: crafted box roll unavailable: " + err.Error()
		return false
	}
	// The crafting table or the lobby's chest table (battleground_chest.go).
	entry, ok := rt.boxTableOf(use.ref.Codename).Pick(use.ref.Codename, which)
	if !ok {
		result.DiagnosticRefusal = "item-use: crafted box " + use.ref.Codename + " has no table"
		return false
	}
	amount, err := rt.craftBoxDraw()
	if err != nil {
		result.DiagnosticRefusal = "item-use: crafted box roll unavailable: " + err.Error()
		return false
	}
	grant := []inventory.ItemAmount{{Codename: entry.Item, Count: entry.Count(amount)}}
	if _, _, planErr := rt.PlanQuestInventory(c, nil, grant); planErr != nil {
		result.Frames = append(result.Frames, exchangeBanner(craftBoxFullLine))
		return false
	}
	held := c.MissionInventory
	remaining := rt.consumeItemUseRow(c, use.row)
	rows, granted, planErr := rt.PlanQuestInventory(c, nil, grant)
	if planErr != nil {
		c.MissionInventory = held
		result.Frames = append(result.Frames, exchangeBanner(craftBoxFullLine))
		return false
	}
	c.MissionInventory = rows
	// Port-only, not native (achievements_deeds.go): a sealed piece out of
	// a box or a Battleground chest is a find.
	rt.countAchievementFindInDoor(use.division, c, entry.Item, use.nowMs)
	if cooldown := craftBoxCooldownMs(use.ref); cooldown > 0 {
		rt.craftBoxOpened(key, use.nowMs+cooldown)
	}
	if entry.Announce {
		rt.announceCraftBox(use.division, c.Name, use.ref, entry.Item, use.nowMs)
	}
	*result = OpResult{Frames: []wire.Frame{{Opcode: wire.OpItemUseResponse, Payload: wire.EncodeItemUseSuccess(use.request.Slot, remaining, use.request.TypeWord)}}}
	result.Frames = append(result.Frames, granted...)
	result.Frames = append(result.Frames, rt.updateQuestInventory(c)...)
	return true
}
