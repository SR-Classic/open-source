/*
===========================================================================

auto_test.go - the next fuse toward a goal a player set

===========================================================================
*/
package alchemy

import (
	"fmt"
	"reflect"
	"testing"

	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

const (
	autoWeaponSlot = 13
	autoStrOption  = 21
	autoIntOption  = 22
)

/*
================
autoFixture

A weapon of the first degree, every help and stone it takes, and a bag
with the weapon alone.
================
*/
func autoFixture() (*Catalog, []inventory.Item) {
	c, items := fixture()
	weapon := c.Items["weapon"]
	weapon.MaxMagic = 9
	c.Items["weapon"] = weapon
	for i, name := range []string{"NATTR_PA", "NATTR_MA", "NATTR_CRITICAL"} {
		c.Items["stone "+name] = Reference{ID: uint32(40 + i), Name: "stone " + name, Flags: wire.PackTypeFlags(3, 3, 11, 2),
			Params: [5]uint32{1, 0, 0, 50}, Descriptions: [5]string{name, "", "", "weapon"}}
	}
	options := []struct {
		id   uint16
		name string
		tag  uint32
		tid4 uint8
	}{
		{2, "MATTR_ATHANASIA", MagicTagImmortal, 7}, {3, "MATTR_SOLID", MagicTagSteady, 7},
		{4, "MATTR_ASTRAL", MagicTagAstral, 7}, {5, "MATTR_LUCK", MagicTagLuck, 7},
		{autoStrOption, "MATTR_STR", 0x737472, 1}, {autoIntOption, "MATTR_INT", 0x696e74, 1},
	}
	for i, option := range options {
		c.Items["stone "+option.name] = Reference{ID: uint32(50 + i), Name: "stone " + option.name, Flags: wire.PackTypeFlags(3, 3, 11, option.tid4),
			Params: [5]uint32{1, 0, 0, 50}, Descriptions: [5]string{option.name}}
		c.Magic[option.id] = Magic{ID: option.id, Name: option.name, Degree: 1, Tag: option.tag,
			Params: [3]uint32{1<<16 | 2, 3 << 16}, Categories: []string{"weapon"}}
	}
	return c, items[:1]
}

/*
================
autoBag

The fixture's bag with one of each named material after the weapon.
================
*/
func autoBag(c *Catalog, weapon inventory.Item, names ...string) []inventory.Item {
	bag := []inventory.Item{weapon}
	for i, name := range names {
		ref := c.Items[name]
		bag = append(bag, inventory.Item{Slot: uint8(autoWeaponSlot + 1 + i), RefObjID: ref.ID, Codename: name, TypeFlags: ref.Flags, Quantity: 1})
	}
	return bag
}

/*
================
autoUnticked

A goal with no help ticked.
================
*/
func autoUnticked(goal AutoGoal) AutoGoal {
	goal.Powder, goal.Luck, goal.Steady, goal.Astral, goal.Immortal = AutoNever, AutoNever, AutoNever, AutoNever, AutoNever
	return goal
}

/*
================
TestAutoNextWorksAsAHandWould

The plus first, with the helps ticked for the present plus before the
elixir; then the white stats, then the blue options; then nothing.
================
*/
func TestAutoNextWorksAsAHandWould(t *testing.T) {
	stat := func(index int, value uint64) uint64 { return value << uint(index*5) }
	for _, tc := range []struct {
		name     string
		plus     uint8
		variance uint64
		magic    []uint64
		bag      []string
		goal     func(*AutoGoal)
		none     bool
		want     AutoStep
	}{
		{"the elixir alone", 0, 0, nil, []string{"powder", "elixir"}, func(g *AutoGoal) { g.Plus = 3 }, false,
			AutoStep{Kind: AutoFuse, Reinforce: true, Slots: []uint8{13, 15}}},
		{"the powder from its plus on", 2, 0, nil, []string{"powder", "elixir"}, func(g *AutoGoal) { g.Plus, g.Powder = 3, 2 }, false,
			AutoStep{Kind: AutoFuse, Reinforce: true, Slots: []uint8{13, 15, 14}}},
		{"not yet the powder", 1, 0, nil, []string{"powder", "elixir"}, func(g *AutoGoal) { g.Plus, g.Powder = 3, 2 }, false,
			AutoStep{Kind: AutoFuse, Reinforce: true, Slots: []uint8{13, 15}}},
		{"no powder left stops", 2, 0, nil, []string{"elixir"}, func(g *AutoGoal) { g.Plus, g.Powder = 3, 0 }, false,
			AutoStep{Kind: AutoMissing, Missing: "powder"}},
		{"the immortal charge first", 5, 0, nil, []string{"elixir", "stone MATTR_ATHANASIA"}, func(g *AutoGoal) { g.Plus, g.Immortal = 8, 5 }, false,
			AutoStep{Kind: AutoFuse, Magic: true, Slots: []uint8{13, 15}}},
		{"a charge is enough", 5, 0, []uint64{1<<32 | 2}, []string{"elixir", "stone MATTR_ATHANASIA"}, func(g *AutoGoal) { g.Plus, g.Immortal = 8, 5 }, false,
			AutoStep{Kind: AutoFuse, Reinforce: true, Slots: []uint8{13, 14}}},
		{"no immortal stone left stops", 5, 0, nil, []string{"elixir"}, func(g *AutoGoal) { g.Plus, g.Immortal = 8, 5 }, false,
			AutoStep{Kind: AutoMissing, Missing: "stone MATTR_ATHANASIA"}},
		{"an astral charge wants an immortal one", 4, 0, nil, []string{"elixir", "stone MATTR_ASTRAL", "stone MATTR_ATHANASIA"}, func(g *AutoGoal) { g.Plus, g.Astral = 8, 4 }, false,
			AutoStep{Kind: AutoFuse, Magic: true, Slots: []uint8{13, 16}}},
		{"no elixir, no help spent", 5, 0, nil, []string{"stone MATTR_ATHANASIA"}, func(g *AutoGoal) { g.Plus, g.Immortal = 8, 5 }, false,
			AutoStep{Kind: AutoNoElixir}},
		{"the stones once the elixirs are gone", 5, 0, nil, []string{"stone NATTR_PA"}, func(g *AutoGoal) { g.Plus, g.Stats = 8, []AutoStat{{4, 13}} }, true,
			AutoStep{Kind: AutoFuse, Slots: []uint8{13, 14}}},
		{"the plus before the stats", 0, 0, nil, []string{"stone NATTR_PA", "elixir"}, func(g *AutoGoal) { g.Plus, g.Stats = 1, []AutoStat{{4, 13}} }, false,
			AutoStep{Kind: AutoFuse, Reinforce: true, Slots: []uint8{13, 15}}},
		{"a stat below its goal", 3, stat(4, 12), nil, []string{"stone NATTR_PA"}, func(g *AutoGoal) { g.Plus, g.Stats = 3, []AutoStat{{4, 13}} }, false,
			AutoStep{Kind: AutoFuse, Slots: []uint8{13, 14}}},
		{"a stat at its goal", 3, stat(4, 13), nil, []string{"stone NATTR_PA"}, func(g *AutoGoal) { g.Stats = []AutoStat{{4, 13}} }, false,
			AutoStep{Kind: AutoDone}},
		{"a stat above its goal", 3, stat(4, 19), nil, []string{"stone NATTR_PA"}, func(g *AutoGoal) { g.Stats = []AutoStat{{4, 13}} }, false,
			AutoStep{Kind: AutoDone}},
		{"a spoiled stat is unfinished again", 3, stat(4, 7) | stat(5, 31), nil, []string{"stone NATTR_PA", "stone NATTR_MA"}, func(g *AutoGoal) { g.Stats = []AutoStat{{5, 13}, {4, 13}} }, false,
			AutoStep{Kind: AutoFuse, Slots: []uint8{13, 14}}},
		{"a stat nobody asked for", 3, stat(5, 0), nil, []string{"stone NATTR_MA"}, func(g *AutoGoal) { g.Plus = 3 }, false,
			AutoStep{Kind: AutoDone}},
		{"no stone of the stat left stops", 3, 0, nil, []string{"stone NATTR_MA"}, func(g *AutoGoal) { g.Stats = []AutoStat{{4, 13}} }, false,
			AutoStep{Kind: AutoMissing, Missing: "stone NATTR_PA"}},
		{"a blue option", 3, 0, []uint64{1<<32 | autoStrOption}, []string{"stone MATTR_STR"}, func(g *AutoGoal) { g.Blues = []AutoBlue{{autoStrOption, 2}} }, false,
			AutoStep{Kind: AutoFuse, Magic: true, Slots: []uint8{13, 14}}},
		{"a blue option at its goal", 3, 0, []uint64{3<<32 | autoStrOption}, []string{"stone MATTR_STR"}, func(g *AutoGoal) { g.Blues = []AutoBlue{{autoStrOption, 2}} }, false,
			AutoStep{Kind: AutoDone}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, items := autoFixture()
			weapon := items[0]
			weapon.Plus, weapon.VarianceBits, weapon.MagicOptions = tc.plus, tc.variance, tc.magic
			goal := autoUnticked(AutoGoal{})
			tc.goal(&goal)
			got := c.AutoNext(autoBag(c, weapon, tc.bag...), autoWeaponSlot, goal, tc.none)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

/*
================
TestAutoNextTakesTheBestMaterial

The elixir with the better chance, the stone that risks less.
================
*/
func TestAutoNextTakesTheBestMaterial(t *testing.T) {
	c, items := autoFixture()
	better := c.Items["elixir"]
	better.ID, better.Name, better.Params[1] = 60, "better", 0x32323232
	c.Items["better"] = better
	goal := autoUnticked(AutoGoal{Plus: 1})
	if step := c.AutoNext(autoBag(c, items[0], "elixir", "better"), autoWeaponSlot, goal, false); !reflect.DeepEqual(step.Slots, []uint8{13, 15}) {
		t.Fatalf("elixir %+v", step)
	}
	bag := autoBag(c, items[0], "stone NATTR_PA", "stone NATTR_PA")
	bag[0].VarianceBits = 0
	bag[1].Plus, bag[2].Plus = 30, 10
	goal = autoUnticked(AutoGoal{Stats: []AutoStat{{4, 13}}})
	if step := c.AutoNext(bag, autoWeaponSlot, goal, false); !reflect.DeepEqual(step.Slots, []uint8{13, 15}) {
		t.Fatalf("stone %+v", step)
	}
	if !c.AutoAssimilates(bag, bag[0], goal) {
		t.Fatal("a stone with assimilation is not told")
	}
	if c.AutoAssimilates(bag, bag[0], autoUnticked(AutoGoal{Plus: 5, Stats: []AutoStat{{5, 13}}})) {
		t.Fatal("a stone the goal does not use is told")
	}
}

/*
================
TestAutoNextStopsWithoutRoom
================
*/
func TestAutoNextStopsWithoutRoom(t *testing.T) {
	c, items := autoFixture()
	weapon := items[0]
	for i := range 9 {
		id := uint16(100 + i)
		c.Magic[id] = Magic{ID: id, Name: fmt.Sprint("other ", i), Tag: uint32(1000 + i)}
		weapon.MagicOptions = append(weapon.MagicOptions, 1<<32|uint64(id))
	}
	goal := autoUnticked(AutoGoal{Blues: []AutoBlue{{autoStrOption, 1}}})
	if step := c.AutoNext(autoBag(c, weapon, "stone MATTR_STR"), autoWeaponSlot, goal, false); step.Kind != AutoNoRoom {
		t.Fatalf("got %+v", step)
	}
}

/*
================
TestAutoGoalNamesOnlyWhatStonesCanReach

What a player is offered for the weapon, and goals past it refused.
================
*/
func TestAutoGoalNamesOnlyWhatStonesCanReach(t *testing.T) {
	c, items := autoFixture()
	c.MaxPlus = 10
	options, ok := c.AutoOptionsFor(items[0])
	if !ok || options.MaxPlus != 10 || !options.Luck || !options.Steady || !options.Astral || !options.Immortal ||
		!reflect.DeepEqual(options.Stats, []int{4, 5, 6}) || len(options.Blues) != 2 ||
		!reflect.DeepEqual(options.Blues[0], AutoBlueOption{Option: autoStrOption, Name: "MATTR_STR", Values: []uint32{1, 2, 3}}) {
		t.Fatalf("options %+v", options)
	}
	if _, ok := c.AutoOptionsFor(autoBag(c, items[0], "elixir")[1]); ok {
		t.Fatal("an elixir is offered as an item")
	}
	worn := items[0]
	worn.Slot = 6
	if _, ok := c.AutoOptionsFor(worn); ok {
		t.Fatal("a worn weapon is offered")
	}
	if err := c.CheckAutoGoal(items[0], autoUnticked(AutoGoal{Plus: 10, Stats: []AutoStat{{4, 31}}, Blues: []AutoBlue{{autoStrOption, 3}}})); err != nil {
		t.Fatal(err)
	}
	for name, goal := range map[string]AutoGoal{
		"nothing":           autoUnticked(AutoGoal{}),
		"past the cap":      autoUnticked(AutoGoal{Plus: 11}),
		"durability":        autoUnticked(AutoGoal{Stats: []AutoStat{{0, 13}}}),
		"no such stat":      autoUnticked(AutoGoal{Stats: []AutoStat{{9, 13}}}),
		"a stat twice":      autoUnticked(AutoGoal{Stats: []AutoStat{{4, 13}, {4, 19}}}),
		"past a stat":       autoUnticked(AutoGoal{Stats: []AutoStat{{4, 32}}}),
		"a value no stone":  autoUnticked(AutoGoal{Blues: []AutoBlue{{autoStrOption, 4}}}),
		"no such option":    autoUnticked(AutoGoal{Blues: []AutoBlue{{77, 1}}}),
		"a charge as goal":  autoUnticked(AutoGoal{Blues: []AutoBlue{{2, 1}}}),
		"an option twice":   autoUnticked(AutoGoal{Blues: []AutoBlue{{autoStrOption, 1}, {autoStrOption, 2}}}),
		"a help only, idle": {Powder: 0, Luck: 0, Steady: 0, Astral: 0, Immortal: 0},
	} {
		if err := c.CheckAutoGoal(items[0], goal); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
