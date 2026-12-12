/*
===========================================================================

craftbox_test.go - a crafted box opens only while the box table is loaded

===========================================================================
*/

package action

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/crafting"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

const (
	craftBoxTestItem   = "ITEM_ETC_TEST_CRAFT_BOX"
	craftBoxTestSlot   = 21
	craftBoxTestStack  = 2
	craftBoxTestReward = "ITEM_ETC_HP_POTION_01"
)

/*
================
craftBoxFixture

A character holding two boxes, the item table that knows the box, and the
box's use request. The box is an item no native family serves.
================
*/
func craftBoxFixture() (*enterworld.Character, staticItemSource, []byte) {
	c := testCharacter()
	items := testItems()
	ref := &enterworld.ItemRef{
		RefObjID: 7000300, Codename: craftBoxTestItem, TypeIDs: [4]int64{3, 3, 15, 1},
		ReqQuadTypes: [4]int64{-1, -1, -1, -1},
		NativeFields: enterworld.NewNativeFields(map[string]float64{"maxStack": 1000, "canUse": 1}),
	}
	items[ref.Codename] = ref
	c.MissionInventory = append(c.MissionInventory, enterworld.InventoryRow{
		Slot: craftBoxTestSlot, RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), StackCount: craftBoxTestStack,
	})
	return c, items, wire.NewWriter(3).U8(craftBoxTestSlot).U16(ref.TypeFlags()).Payload()
}

/*
================
craftBoxTable

One box whose only content is three to five potions.
================
*/
func craftBoxTable(t *testing.T, items staticItemSource) *crafting.Table {
	t.Helper()
	table, err := crafting.Compile([][]string{{"1", craftBoxTestItem, craftBoxTestReward, "1", "3", "5"}}, items)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
TestCraftBoxIsNoUsableItemNatively

Without the box table the same item is one no family serves: nothing is
spent and nothing is granted.
================
*/
func TestCraftBoxIsNoUsableItemNatively(t *testing.T) {
	c, items, request := craftBoxFixture()
	rt, _ := newTestRuntime(c, items)
	rt.DropRoll = func() (uint32, error) { return 0, nil }
	result := rt.HandleItemUse(testDivision, c, request)
	if !strings.Contains(result.DiagnosticRefusal, "unsupported reference family") {
		t.Fatalf("native answer: %+v", result)
	}
	if bagCount(c, craftBoxTestItem) != craftBoxTestStack || bagCount(c, craftBoxTestReward) != 0 {
		t.Fatal("a box opened without its table")
	}
}

/*
================
TestCraftBoxSpendsOneBoxAndGrantsItsRoll

The count draw 1 of the range 3..5 is 3 + 1 % 3 = 4 potions.
================
*/
func TestCraftBoxSpendsOneBoxAndGrantsItsRoll(t *testing.T) {
	c, items, request := craftBoxFixture()
	rt, _ := newTestRuntime(c, items)
	rt.CraftBoxes = craftBoxTable(t, items)
	draws := []uint32{0, 0, 0, 1}
	rt.DropRoll = func() (uint32, error) {
		draw := draws[0]
		draws = draws[1:]
		return draw, nil
	}
	result := rt.HandleItemUse(testDivision, c, request)
	if len(result.Frames) == 0 || result.Frames[0].Opcode != wire.OpItemUseResponse {
		t.Fatalf("answer: %+v", result)
	}
	if bagCount(c, craftBoxTestItem) != craftBoxTestStack-1 || bagCount(c, craftBoxTestReward) != 4 {
		t.Fatalf("bag after opening: %+v", c.MissionInventory)
	}
	if len(draws) != 0 {
		t.Fatalf("%d draws left unused", len(draws))
	}
}

/*
================
TestCraftBoxStaysClosedWhenTheRewardDoesNotFit
================
*/
func TestCraftBoxStaysClosedWhenTheRewardDoesNotFit(t *testing.T) {
	c, items, request := craftBoxFixture()
	rt, _ := newTestRuntime(c, items)
	rt.CraftBoxes = craftBoxTable(t, items)
	rt.DropRoll = func() (uint32, error) { return 0, nil }
	sword := c.MissionInventory[0]
	taken := map[int64]bool{}
	for _, row := range c.MissionInventory {
		taken[row.Slot] = true
	}
	for slot := int64(13); slot < int64(inventory.BagEnd(c)); slot++ {
		if !taken[slot] {
			filler := sword
			filler.Slot = slot
			c.MissionInventory = append(c.MissionInventory, filler)
		}
	}
	rows := len(c.MissionInventory)
	result := rt.HandleItemUse(testDivision, c, request)
	// The use is refused and the opener is told why in one line.
	if len(result.Frames) != 2 || !bytes.Equal(result.Frames[0].Payload, itemUseFailure(wire.ErrCodeInvalidRequest).Frames[0].Payload) {
		t.Fatalf("answer to a full bag: %+v", result.Frames)
	}
	if bagCount(c, craftBoxTestItem) != craftBoxTestStack || bagCount(c, craftBoxTestReward) != 0 || len(c.MissionInventory) != rows {
		t.Fatal("a refused opening changed the bag")
	}
}

/*
================
TestLoadCraftBoxesFollowsItsSwitch

Off never reads the directory. On needs a valid table, and refuses one
that names an item a native family already serves.
================
*/
func TestLoadCraftBoxesFollowsItsSwitch(t *testing.T) {
	c, items, _ := craftBoxFixture()
	items[PandoraBoxItem] = &enterworld.ItemRef{RefObjID: 10129, Codename: PandoraBoxItem, TypeIDs: [4]int64{3, 3, 15, 1}}
	rt, _ := newTestRuntime(c, items)
	dir := t.TempDir()

	t.Setenv(crafting.EnvUnderworldCrafting, "off")
	if table, err := rt.loadCraftBoxes(dir); err != nil || table != nil {
		t.Fatalf("off: %v, %v", table, err)
	}
	t.Setenv(crafting.EnvUnderworldCrafting, "on")
	if _, err := rt.loadCraftBoxes(dir); err == nil {
		t.Fatal("on without a table started")
	}
	write := func(box string) {
		row := "1\t" + box + "\t" + craftBoxTestReward + "\t1\t1\t1\r\n"
		if err := os.WriteFile(filepath.Join(dir, crafting.BoxTableFile), []byte(row), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(PandoraBoxItem)
	if _, err := rt.loadCraftBoxes(dir); err == nil {
		t.Fatal("the table took over a native item")
	}
	write(craftBoxTestItem)
	table, err := rt.loadCraftBoxes(dir)
	if err != nil || !table.Holds(craftBoxTestItem) {
		t.Fatalf("on: %v, %v", table, err)
	}
	t.Setenv(crafting.EnvUnderworldCrafting, "maybe")
	if _, err := rt.loadCraftBoxes(dir); err == nil {
		t.Fatal("a typo passed for a setting")
	}
}

/*
================
TestCraftBoxHoldsItsAuthoredCooldown

The client draws the box row's cooldown but still sends a use during it,
so the server refuses the second opening until the time has passed.
================
*/
func TestCraftBoxHoldsItsAuthoredCooldown(t *testing.T) {
	c, items, request := craftBoxFixture()
	items[craftBoxTestItem].NativeFields = enterworld.NewNativeFields(map[string]float64{"maxStack": 1000, "canUse": 1, craftBoxCooldownField: 2000})
	rt, clock := newTestRuntime(c, items)
	rt.CraftBoxes = craftBoxTable(t, items)
	rt.DropRoll = func() (uint32, error) { return 0, nil }
	if result := rt.HandleItemUse(testDivision, c, request); result.Frames[0].Payload[0] != wire.ResultSuccess {
		t.Fatalf("first opening: %+v", result.Frames)
	}
	refused := rt.HandleItemUse(testDivision, c, request)
	if !bytes.Equal(refused.Frames[0].Payload, itemUseFailure(wire.ErrCodeItemReuseDelay).Frames[0].Payload) || bagCount(c, craftBoxTestItem) != craftBoxTestStack-1 {
		t.Fatalf("opening during the cooldown: %+v", refused.Frames)
	}
	clock.now = clock.now.Add(2 * time.Second)
	if result := rt.HandleItemUse(testDivision, c, request); result.Frames[0].Payload[0] != wire.ResultSuccess || bagCount(c, craftBoxTestItem) != 0 {
		t.Fatalf("opening after the cooldown: %+v", result.Frames)
	}
}

/*
================
TestCraftBoxAnnouncesOnlyFlaggedRows
================
*/
func TestCraftBoxAnnouncesOnlyFlaggedRows(t *testing.T) {
	for _, flag := range []string{"0", "1"} {
		c, items, request := craftBoxFixture()
		rt, _ := newTestRuntime(c, items)
		table, err := crafting.Compile([][]string{{"1", craftBoxTestItem, craftBoxTestReward, "1", "1", "1", flag}}, items)
		if err != nil {
			t.Fatal(err)
		}
		rt.CraftBoxes = table
		rt.DropRoll = func() (uint32, error) { return 0, nil }
		if result := rt.HandleItemUse(testDivision, c, request); result.Frames[0].Payload[0] != wire.ResultSuccess {
			t.Fatalf("opening: %+v", result.Frames)
		}
		lines := drainedNoticeLines(t, rt)
		if flag == "0" {
			if len(lines) != 0 {
				t.Fatalf("a quiet row was announced: %+v", lines)
			}
			continue
		}
		if len(lines) != 1 || lines[0].channel != wire.DropPlusNoticeChannel ||
			lines[0].text != "[asd2] pulled "+craftBoxTestReward+" from "+craftBoxTestItem {
			t.Fatalf("announcement: %+v", lines)
		}
	}
}
