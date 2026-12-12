/*
===========================================================================

advanced_test.go - the Advanced Elixir's rules, with the setting on and off

===========================================================================
*/

package alchemy

import (
	"errors"
	"reflect"
	"testing"

	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// The fixture's bag slots and the id of its advanced option row.
const (
	advancedTargetSlot   = 13
	advancedElixirSlot   = 14
	advancedMaterialSlot = 16
	advancedOptionID     = 700
)

/*
================
advancedFixture

The reinforce fixture plus one advanced material in its own slot: the
named elixir row, switched on unless a test turns it off.
================
*/
func advancedFixture(material string) (*Catalog, []inventory.Item) {
	c, items := fixture()
	flags := wire.PackTypeFlags(3, 3, 10, 4)
	c.Items["advanced-a"] = Reference{ID: 10, Name: "advanced-a", Flags: flags, Class: 1, Rarity: 1, Params: [5]uint32{6 << 24}, Advanced: 1}
	c.Items["advanced-b"] = Reference{ID: 11, Name: "advanced-b", Flags: flags, Class: 1, Rarity: 1, Params: [5]uint32{6 << 24}, Advanced: 2}
	c.Items["advanced-b-degree2"] = Reference{ID: 12, Name: "advanced-b-degree2", Flags: flags, Class: 2, Rarity: 1, Params: [5]uint32{6 << 24}, Advanced: 2}
	c.Items["advanced-b-shield"] = Reference{ID: 13, Name: "advanced-b-shield", Flags: flags, Class: 1, Rarity: 1, Params: [5]uint32{4 << 24}, Advanced: 2}
	c.Items["advanced-b-sealed"] = Reference{ID: 14, Name: "advanced-b-sealed", Flags: flags, Class: 1, Rarity: 2, Params: [5]uint32{6 << 24}, Advanced: 2}
	c.Items["remover"] = Reference{ID: 15, Name: "remover", Flags: flags}
	c.Magic[advancedOptionID] = Magic{ID: advancedOptionID, Name: AdvancedOptionName, Degree: 1, Tag: MagicTagAdvanced}
	c.AdvancedElixir = true
	r := c.Items[material]
	items = append(items, inventory.Item{Slot: advancedMaterialSlot, RefObjID: r.ID, Codename: material, TypeFlags: r.Flags, Quantity: 2})
	return c, items
}

/*
================
advancedTarget

The fixture's target row in a plan's result.
================
*/
func advancedTarget(t *testing.T, result Outcome) inventory.Item {
	t.Helper()
	for _, item := range result.Items {
		if item.Slot == advancedTargetSlot {
			return item
		}
	}
	t.Fatal("target missing from the result")
	return inventory.Item{}
}

/*
================
advancedOptionValue
================
*/
func advancedOptionValue(bonus uint64) uint64 {
	return bonus<<32 | advancedOptionID
}

/*
================
TestAdvancedElixirAddsItsClassWithoutARoll

Rule 1: class A adds +1 and class B +2, always, on top of the plus the
item has; the elixir is consumed and nothing is rolled.
================
*/
func TestAdvancedElixirAddsItsClassWithoutARoll(t *testing.T) {
	for _, tc := range []struct {
		material string
		plus     uint8
		want     uint8
		bonus    uint64
	}{
		{"advanced-a", 0, 1, 1},
		{"advanced-b", 0, 2, 2},
		{"advanced-b", 9, 11, 2},
	} {
		c, items := advancedFixture(tc.material)
		items[0].Plus = tc.plus
		before := clone(items)
		result, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedMaterialSlot}, 0, sequence(t))
		if err != nil {
			t.Fatalf("%s on +%d: %v", tc.material, tc.plus, err)
		}
		if !reflect.DeepEqual(items, before) {
			t.Fatal("planner mutated caller inventory")
		}
		target := advancedTarget(t, result)
		if !result.Success || !result.Advanced || result.Destroyed || target.Plus != tc.want {
			t.Fatalf("%s on +%d: outcome %+v, target +%d", tc.material, tc.plus, result, target.Plus)
		}
		if !reflect.DeepEqual(target.MagicOptions, []uint64{advancedOptionValue(tc.bonus)}) {
			t.Fatalf("%s: options %v", tc.material, target.MagicOptions)
		}
		if c.AdvancedBonus(target) != uint8(tc.bonus) {
			t.Fatalf("%s: bonus %d", tc.material, c.AdvancedBonus(target))
		}
		for _, item := range result.Items {
			if item.Slot == advancedMaterialSlot && item.Quantity != 1 {
				t.Fatal("elixir not consumed exactly once")
			}
		}
	}
}

/*
================
TestAdvancedElixirRefusals

One elixir per item, a matching degree, a matching item family and seal,
and nothing else staged beside it. A refusal consumes nothing (no plan).
================
*/
func TestAdvancedElixirRefusals(t *testing.T) {
	for _, tc := range []struct {
		name     string
		material string
		prepare  func(c *Catalog, items []inventory.Item)
		slots    []uint8
		want     Refusal
	}{
		{"second elixir", "advanced-a", func(_ *Catalog, items []inventory.Item) {
			items[0].Plus = 2
			items[0].MagicOptions = []uint64{advancedOptionValue(2)}
		}, nil, RefusalAdvancedApplied},
		{"wrong degree", "advanced-b-degree2", nil, nil, RefusalAdvancedGrade},
		{"wrong family", "advanced-b-shield", nil, nil, Refusal(9)},
		{"sealed elixir on a plain item", "advanced-b-sealed", nil, nil, Refusal(9)},
		{"plain elixir on a sealed item", "advanced-b", func(c *Catalog, _ []inventory.Item) {
			weapon := c.Items["weapon"]
			weapon.Rarity = 2
			c.Items["weapon"] = weapon
		}, nil, Refusal(9)},
		{"beside a normal elixir", "advanced-b", nil, []uint8{advancedTargetSlot, advancedElixirSlot, advancedMaterialSlot}, Refusal(0x12)},
		{"no room for the option", "advanced-b", func(_ *Catalog, items []inventory.Item) {
			for len(items[0].MagicOptions) < wire.MaxMagicOptionsPerItem {
				items[0].MagicOptions = append(items[0].MagicOptions, 1<<32|2)
			}
		}, nil, RefusalAdvancedNoRoom},
		{"remover without a bonus", "remover", nil, nil, RefusalAdvancedMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, items := advancedFixture(tc.material)
			if tc.prepare != nil {
				tc.prepare(c, items)
			}
			slots := tc.slots
			if slots == nil {
				slots = []uint8{advancedTargetSlot, advancedMaterialSlot}
			}
			_, err := c.Reinforce(items, slots, 0, sequence(t))
			var refusal Refusal
			if !errors.As(err, &refusal) || refusal != tc.want {
				t.Fatalf("got %v, want refusal 0x%02x", err, uint8(tc.want))
			}
		})
	}
}

/*
================
TestSealedAdvancedElixirFitsASealedItem
================
*/
func TestSealedAdvancedElixirFitsASealedItem(t *testing.T) {
	c, items := advancedFixture("advanced-b-sealed")
	weapon := c.Items["weapon"]
	weapon.Rarity = 2
	c.Items["weapon"] = weapon
	result, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedMaterialSlot}, 0, sequence(t))
	if err != nil {
		t.Fatal(err)
	}
	if target := advancedTarget(t, result); target.Plus != 2 {
		t.Fatalf("target +%d", target.Plus)
	}
}

/*
================
TestNormalFailureKeepsTheAdvancedBonus

Rule 3: a failed normal elixir resets the normal plus only. The risk of
destruction, the Astral floor and the success chance all read the normal
plus, so a +4 item with a +2 bonus (shown +6) is still below the risk.
================
*/
func TestNormalFailureKeepsTheAdvancedBonus(t *testing.T) {
	for _, tc := range []struct {
		name     string
		plus     uint8
		options  []uint64
		draws    []uint32
		wantPlus uint8
		wantOpts []uint64
	}{
		{"reset to the bonus", 5, []uint64{advancedOptionValue(2)}, []uint32{99}, 2, []uint64{advancedOptionValue(2)}},
		{"below the risk at normal +4", 6, []uint64{advancedOptionValue(2)}, []uint32{99}, 2, []uint64{advancedOptionValue(2)}},
		{"astral floor plus the bonus", 7, []uint64{advancedOptionValue(2), 1<<32 | 4, 1<<32 | 3}, []uint32{99, 50}, 6, []uint64{advancedOptionValue(2)}},
		{"success adds one", 5, []uint64{advancedOptionValue(2)}, []uint32{0}, 6, []uint64{advancedOptionValue(2)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, items := advancedFixture("advanced-b")
			items[0].Plus = tc.plus
			items[0].MagicOptions = tc.options
			result, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedElixirSlot}, 0, sequence(t, tc.draws...))
			if err != nil {
				t.Fatal(err)
			}
			target := advancedTarget(t, result)
			if result.Destroyed || target.Plus != tc.wantPlus || !reflect.DeepEqual(target.MagicOptions, tc.wantOpts) {
				t.Fatalf("outcome %+v, target +%d options %v", result, target.Plus, target.MagicOptions)
			}
		})
	}
}

/*
================
TestNormalFailureKeepsTheBonusWithTheSettingOff

An item that already carries a bonus keeps it through a normal failure
whatever the setting says, so switching it off never damages an item.
================
*/
func TestNormalFailureKeepsTheBonusWithTheSettingOff(t *testing.T) {
	c, items := advancedFixture("advanced-b")
	c.AdvancedElixir = false
	items[0].Plus = 5
	items[0].MagicOptions = []uint64{advancedOptionValue(2)}
	result, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedElixirSlot}, 0, sequence(t, 99))
	if err != nil {
		t.Fatal(err)
	}
	if target := advancedTarget(t, result); target.Plus != 2 {
		t.Fatalf("target +%d", target.Plus)
	}
}

/*
================
TestMaxPlusCountsTheNormalPlusOnly

Rule 4: with a cap of +9 a normal elixir is refused at normal +9 and the
Advanced Elixir still goes on top; an item at +9 that owes two of them to
the bonus has room for two more normal elixirs.
================
*/
func TestMaxPlusCountsTheNormalPlusOnly(t *testing.T) {
	c, items := advancedFixture("advanced-b")
	c.MaxPlus = 9
	items[0].Plus = 9
	if _, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedElixirSlot}, 0, sequence(t)); !errors.Is(err, Refusal(0x0f)) {
		t.Fatalf("normal elixir at the cap: %v", err)
	}
	result, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedMaterialSlot}, 0, sequence(t))
	if err != nil {
		t.Fatal(err)
	}
	if target := advancedTarget(t, result); target.Plus != 11 {
		t.Fatalf("advanced elixir at the cap: +%d", target.Plus)
	}
	items[0].Plus = 11
	items[0].MagicOptions = []uint64{advancedOptionValue(2)}
	if _, err = c.Reinforce(items, []uint8{advancedTargetSlot, advancedElixirSlot}, 0, sequence(t)); !errors.Is(err, Refusal(0x0f)) {
		t.Fatalf("normal elixir at normal +9 with a bonus: %v", err)
	}
	items[0].Plus = 9
	result, err = c.Reinforce(items, []uint8{advancedTargetSlot, advancedElixirSlot}, 0, sequence(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	if target := advancedTarget(t, result); target.Plus != 10 {
		t.Fatalf("normal elixir at normal +7 with a bonus: +%d", target.Plus)
	}
}

/*
================
TestAdvancedRemoverTakesTheBonusOff

Rule 5: the remover clears the bonus and its option, keeps the normal
plus, and the item takes an Advanced Elixir again afterwards.
================
*/
func TestAdvancedRemoverTakesTheBonusOff(t *testing.T) {
	c, items := advancedFixture("remover")
	items[0].Plus = 7
	items[0].MagicOptions = []uint64{1<<32 | 5, advancedOptionValue(2)}
	result, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedMaterialSlot}, 0, sequence(t))
	if err != nil {
		t.Fatal(err)
	}
	target := advancedTarget(t, result)
	if target.Plus != 5 || !reflect.DeepEqual(target.MagicOptions, []uint64{1<<32 | 5}) || !result.Advanced {
		t.Fatalf("outcome %+v, target +%d options %v", result, target.Plus, target.MagicOptions)
	}
	again := c.Items["advanced-a"]
	result.Items = append(result.Items, inventory.Item{Slot: 20, RefObjID: again.ID, Codename: "advanced-a", TypeFlags: again.Flags, Quantity: 1})
	result, err = c.Reinforce(result.Items, []uint8{advancedTargetSlot, 20}, 0, sequence(t))
	if err != nil {
		t.Fatal(err)
	}
	if target = advancedTarget(t, result); target.Plus != 6 {
		t.Fatalf("elixir after the remover: +%d", target.Plus)
	}
}

/*
================
TestAdvancedElixirOffIsNative

Off, the elixir and the remover are no reinforce material: the same
refusal any stray item gets, and nothing changes.
================
*/
func TestAdvancedElixirOffIsNative(t *testing.T) {
	for _, material := range []string{"advanced-b", "remover"} {
		c, items := advancedFixture(material)
		c.AdvancedElixir = false
		if _, err := c.Reinforce(items, []uint8{advancedTargetSlot, advancedMaterialSlot}, 0, sequence(t)); !errors.Is(err, Refusal(0x10)) {
			t.Fatalf("%s with the setting off: %v", material, err)
		}
	}
}

/*
================
TestAdvancedOptionTakesNoStonePlace
================
*/
func TestAdvancedOptionTakesNoStonePlace(t *testing.T) {
	c, items := advancedFixture("advanced-b")
	plain := c.magicLimit(items[0])
	items[0].MagicOptions = []uint64{advancedOptionValue(2)}
	if got := c.magicLimit(items[0]); got != plain+1 {
		t.Fatalf("limit %d with the bonus, %d without", got, plain)
	}
}

/*
================
TestParseAdvancedElixir
================
*/
func TestParseAdvancedElixir(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "on": true, " ON ": true} {
		if got, err := ParseAdvancedElixir(text); err != nil || got != want {
			t.Fatalf("%q: %v %v", text, got, err)
		}
	}
	if _, err := ParseAdvancedElixir("maybe"); err == nil {
		t.Fatal("a typo must be an error")
	}
}

/*
================
TestEnableAdvancedElixirNeedsItsOptionRow
================
*/
func TestEnableAdvancedElixirNeedsItsOptionRow(t *testing.T) {
	c, _ := fixture()
	if err := c.EnableAdvancedElixir(); err == nil || c.AdvancedElixir {
		t.Fatal("on without the option row must refuse to start")
	}
	c.Magic[advancedOptionID] = Magic{ID: advancedOptionID, Name: AdvancedOptionName, Degree: 1, Tag: MagicTagAdvanced}
	if err := c.EnableAdvancedElixir(); err != nil || !c.AdvancedElixir {
		t.Fatalf("on with the option row: %v", err)
	}
}

/*
================
TestReadAdvancedClass
================
*/
func TestReadAdvancedClass(t *testing.T) {
	row := make([]string, 160)
	row[2] = "ITEM_TEST"
	for text, want := range map[string]uint8{"0": 0, "1": 1, "2": 2} {
		row[advancedParamColumn] = text
		if got, err := readAdvancedClass(row, advancedFlags()); err != nil || got != want {
			t.Fatalf("class %q: %d %v", text, got, err)
		}
	}
	row[advancedParamColumn] = "3"
	if _, err := readAdvancedClass(row, advancedFlags()); err == nil {
		t.Fatal("class 3 must be an error")
	}
	if got, err := readAdvancedClass(row, wire.PackTypeFlags(3, 3, 10, 1)); err != nil || got != 0 {
		t.Fatalf("a normal elixir has no class: %d %v", got, err)
	}
}
