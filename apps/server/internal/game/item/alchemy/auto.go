/*
===========================================================================

auto.go - the next fuse toward a goal a player set for one item

Port-only, not native (SRO_SR_CLASSIC_AUTO_ALCHEMY; the
run itself is action/autoalchemy.go). A goal names what one item shall
become: a plus, white stats and blue options. AutoNext looks at the bag as
it is and names the one fuse a hand would do next, or why there is none.
It rolls nothing, changes nothing and remembers nothing, so a goal is
judged anew before every fuse: a finished stat that another stone's
assimilation spoiled is simply unfinished again.

The order is a hand's: first the plus, then the white stats, then the
blue options. Before an elixir the helps the player ticked are put on the
item, each from the plus he chose on. A stat or an option at its goal or
above it is never touched again.

White stats are told as the stored five-bit value, never as a percentage:
a stone can only give six of the 32 (variancePercents, stones.go), and what a tooltip
shows for one of them depends on the item's own range.

===========================================================================
*/

package alchemy

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// AutoNever as a help's plus says the player did not tick it.
const AutoNever uint8 = 0xff

// AutoStatMax is the highest stored value of a white stat.
const AutoStatMax = 31

// durabilityStat is the place of NATTR_DUR, the stat no stone changes.
const durabilityStat = "NATTR_DUR"

// The codenames of the options that help a reinforcement (magicoption.txt).
const (
	autoLuckOption     = "MATTR_LUCK"
	autoSteadyOption   = "MATTR_SOLID"
	autoAstralOption   = "MATTR_ASTRAL"
	autoImmortalOption = "MATTR_ATHANASIA"
)

/*
================
AutoStat

One white stat's goal: its place in the item's variance word and the
least stored value that will do.
================
*/
type AutoStat struct {
	Index int
	Value uint64
}

/*
================
AutoBlue

One blue option's goal: the option (a magicoption.txt id of the item's
degree) and the least value that will do.
================
*/
type AutoBlue struct {
	Option uint16
	Value  uint32
}

/*
================
AutoGoal

What one item shall become. Plus 0 leaves the plus alone. The helps name
the plus from which each is used, AutoNever when it is not.
================
*/
type AutoGoal struct {
	Plus     uint8
	Powder   uint8
	Luck     uint8
	Steady   uint8
	Astral   uint8
	Immortal uint8
	Stats    []AutoStat
	Blues    []AutoBlue
}

/*
================
AutoStep

What AutoNext found: the fuse to do (Slots, the target first), the goal
reached, the elixirs gone, a material missing (Missing is the codename of
one that would do), or no room on the item for a new option.
================
*/
type AutoStep struct {
	Kind      AutoKind
	Reinforce bool
	Magic     bool
	Slots     []uint8
	Missing   string
}

// AutoKind says what an AutoStep is.
type AutoKind uint8

const (
	AutoDone AutoKind = iota
	AutoFuse
	AutoNoElixir
	AutoMissing
	AutoNoRoom
)

/*
================
AutoOptions

What can be set for one item: the highest plus, the helps it can take,
the white stats a stone exists for, and the blue options with the values
their stones can give.
================
*/
type AutoOptions struct {
	MaxPlus                        uint8
	Luck, Steady, Astral, Immortal bool
	Stats                          []int
	Blues                          []AutoBlueOption
}

/*
================
AutoBlueOption
================
*/
type AutoBlueOption struct {
	Option uint16
	Name   string
	Now    uint32
	Values []uint32
}

/*
================
autoHelp

One help of a goal: the option its stone puts on the item, the plus from
which it is wanted.
================
*/
type autoHelp struct {
	option string
	tag    uint32
	from   uint8
}

/*
================
AutoGoal.helps

The helps in the order they go onto the item: the immortal charge before
the astral one, which the recipe refuses without it. An astral help wants
the immortal one from the same plus on, ticked or not.
================
*/
func (g AutoGoal) helps() []autoHelp {
	return []autoHelp{
		{autoImmortalOption, MagicTagImmortal, min(g.Immortal, g.Astral)},
		{autoAstralOption, MagicTagAstral, g.Astral},
		{autoSteadyOption, MagicTagSteady, g.Steady},
		{autoLuckOption, MagicTagLuck, g.Luck},
	}
}

/*
================
Catalog.AutoPlusCap

The highest plus normal elixirs can bring this item to: the shard's cap
counts the normal plus alone, the plus a player sees adds the advanced
bonus.
================
*/
func (c *Catalog) AutoPlusCap(item inventory.Item) uint8 {
	if c.MaxPlus == 0 {
		return nativeReinforceCeiling
	}
	return uint8(min(int(c.MaxPlus)+int(c.AdvancedBonus(item)), nativeReinforceCeiling))
}

/*
================
Catalog.autoStone

The codename of the stone that puts name on an item of this degree, or ""
when the tables have none. magic picks the family.
================
*/
func (c *Catalog) autoStone(name string, degree int, magic bool) string {
	found := ""
	for codename, ref := range c.Items {
		if isAutoStone(ref, name, degree, magic) && (found == "" || codename < found) {
			found = codename
		}
	}
	return found
}

/*
================
isAutoStone
================
*/
func isAutoStone(ref Reference, name string, degree int, magic bool) bool {
	if ref.Descriptions[0] != name || int(ref.Params[0]) != degree {
		return false
	}
	if magic {
		return ref.Flags == wire.PackTypeFlags(3, 3, 11, 1) || ref.Flags == wire.PackTypeFlags(3, 3, 11, 7)
	}
	return ref.Flags == wire.PackTypeFlags(3, 3, 11, 2)
}

/*
================
Catalog.autoItem

The reference of an item Auto Alchemy may work on: equipment of the bag
that the alchemy itself would take.
================
*/
func (c *Catalog) autoItem(item inventory.Item) (Reference, bool) {
	ref, ok := c.Items[item.Codename]
	if !ok || ref.ID != item.RefObjID || ref.Flags != item.TypeFlags || item.Quantity == 0 ||
		category(ref.Flags) == "" || ref.Degree() < 1 ||
		item.Slot < inventory.EquipmentSlotEnd || item.Slot >= inventory.MaxBagEnd {
		return Reference{}, false
	}
	return ref, true
}

/*
================
Catalog.AutoOptionsFor

What a player can set for this item; false for an item alchemy does not
take.
================
*/
func (c *Catalog) AutoOptionsFor(item inventory.Item) (AutoOptions, bool) {
	ref, ok := c.autoItem(item)
	if !ok {
		return AutoOptions{}, false
	}
	degree := ref.Degree()
	// One pass over the item table: the stones of this degree.
	stats, magics := map[string]bool{}, map[string]bool{}
	for _, stone := range c.Items {
		if int(stone.Params[0]) != degree {
			continue
		}
		switch name := stone.Descriptions[0]; {
		case isAutoStone(stone, name, degree, false):
			stats[name] = true
		case isAutoStone(stone, name, degree, true):
			magics[name] = true
		}
	}
	takes := func(name string) (Magic, bool) {
		m, known := c.Option(name, degree)
		return m, known && magics[name] && m.Allows(item.TypeFlags)
	}
	options := AutoOptions{MaxPlus: c.AutoPlusCap(item)}
	_, options.Luck = takes(autoLuckOption)
	_, options.Steady = takes(autoSteadyOption)
	_, options.Astral = takes(autoAstralOption)
	_, options.Immortal = takes(autoImmortalOption)
	for i, name := range attributes(item.TypeFlags) {
		if name != durabilityStat && stats[name] {
			options.Stats = append(options.Stats, i)
		}
	}
	for name := range magics {
		m, ok := takes(name)
		if !ok || autoCounted(m.Tag) {
			continue
		}
		_, now := c.findMagic(item, m.Tag)
		options.Blues = append(options.Blues, AutoBlueOption{Option: m.ID, Name: name, Now: now, Values: magicValues(m)})
	}
	sort.Slice(options.Blues, func(i, j int) bool { return options.Blues[i].Option < options.Blues[j].Option })
	return options, true
}

/*
================
autoCounted

Whether an option counts charges or repairs rather than giving a value: a
help is set by the plus it is used from, the others are no goal at all.
================
*/
func autoCounted(tag uint32) bool {
	switch tag {
	case MagicTagImmortal, MagicTagLuck, MagicTagSteady, MagicTagAstral, 0x617065, 0x726570:
		return true
	}
	return false
}

/*
================
magicValues

The values a stone of this option can give, each once, lowest first.
================
*/
func magicValues(m Magic) []uint32 {
	var values []uint32
	for _, p := range m.Params {
		for _, v := range []uint32{p >> 16, p & 65535} {
			if v > 0 && !slices.Contains(values, v) {
				values = append(values, v)
			}
		}
	}
	slices.Sort(values)
	return values
}

/*
================
Catalog.CheckAutoGoal

Whether a goal can be worked toward on this item: everything it names is
something a player can set for it, and it names at least one thing.
================
*/
func (c *Catalog) CheckAutoGoal(item inventory.Item, goal AutoGoal) error {
	options, ok := c.AutoOptionsFor(item)
	if !ok {
		return fmt.Errorf("alchemy: auto: not an item alchemy takes")
	}
	if goal.Plus > options.MaxPlus {
		return fmt.Errorf("alchemy: auto: plus %d above %d", goal.Plus, options.MaxPlus)
	}
	if goal.Plus == 0 && len(goal.Stats) == 0 && len(goal.Blues) == 0 {
		return fmt.Errorf("alchemy: auto: an empty goal")
	}
	for _, help := range []struct {
		from    uint8
		allowed bool
	}{{goal.Luck, options.Luck}, {goal.Steady, options.Steady}, {goal.Astral, options.Astral}, {goal.Immortal, options.Immortal}} {
		if help.from != AutoNever && !help.allowed {
			return fmt.Errorf("alchemy: auto: a help this item does not take")
		}
	}
	seenStat := map[int]bool{}
	for _, stat := range goal.Stats {
		if !slices.Contains(options.Stats, stat.Index) || seenStat[stat.Index] || stat.Value < 1 || stat.Value > AutoStatMax {
			return fmt.Errorf("alchemy: auto: stat %d value %d", stat.Index, stat.Value)
		}
		seenStat[stat.Index] = true
	}
	seenBlue := map[uint16]bool{}
	for _, blue := range goal.Blues {
		i := slices.IndexFunc(options.Blues, func(o AutoBlueOption) bool { return o.Option == blue.Option })
		if i < 0 || seenBlue[blue.Option] || !slices.Contains(options.Blues[i].Values, blue.Value) {
			return fmt.Errorf("alchemy: auto: option %d value %d", blue.Option, blue.Value)
		}
		seenBlue[blue.Option] = true
	}
	return nil
}

/*
================
Catalog.autoMaterial

The bag slot of the material that fits, or false. better says whether the
first of two fitting rows is to be used before the second; ties go to the
lower slot.
================
*/
func (c *Catalog) autoMaterial(items []inventory.Item, fits func(Reference) bool, better func(a, b inventory.Item) bool) (uint8, bool) {
	best, found := inventory.Item{}, false
	for _, row := range items {
		if row.Slot < inventory.EquipmentSlotEnd || row.Slot >= inventory.MaxBagEnd || row.Quantity == 0 {
			continue
		}
		ref, ok := c.Items[row.Codename]
		if !ok || ref.ID != row.RefObjID || ref.Flags != row.TypeFlags || !fits(ref) {
			continue
		}
		if !found || better(row, best) || !better(best, row) && row.Slot < best.Slot {
			best, found = row, true
		}
	}
	return best.Slot, found
}

/*
================
lessAssimilation

The stone that risks less: assimilation may reroll another stat.
================
*/
func lessAssimilation(a, b inventory.Item) bool { return a.Plus < b.Plus }

/*
================
Catalog.autoStoneStep

The fuse of one stone onto the item, or the word that it is missing.
================
*/
func (c *Catalog) autoStoneStep(items []inventory.Item, item inventory.Item, name string, magic bool) AutoStep {
	degree := c.Items[item.Codename].Degree()
	fits := func(ref Reference) bool {
		return isAutoStone(ref, name, degree, magic) &&
			(magic || slices.Contains(strings.Split(ref.Descriptions[3], ","), category(item.TypeFlags)))
	}
	slot, ok := c.autoMaterial(items, fits, lessAssimilation)
	if !ok {
		return AutoStep{Kind: AutoMissing, Missing: c.autoStone(name, degree, magic)}
	}
	return AutoStep{Kind: AutoFuse, Magic: magic, Slots: []uint8{item.Slot, slot}}
}

/*
================
Catalog.autoOptionStep

A magic stone's fuse, which needs a free place on the item when the option
is new to it.
================
*/
func (c *Catalog) autoOptionStep(items []inventory.Item, item inventory.Item, option Magic) AutoStep {
	if at, _ := c.findMagic(item, option.Tag); at < 0 && len(item.MagicOptions) >= c.magicLimit(item) {
		return AutoStep{Kind: AutoNoRoom}
	}
	return c.autoStoneStep(items, item, option.Name, true)
}

/*
================
Catalog.autoPlusStep

The next fuse toward the goal's plus: first the helps wanted at the item's
present plus, one at a time, then the elixir, with the powder when it is
wanted.
================
*/
func (c *Catalog) autoPlusStep(items []inventory.Item, item inventory.Item, goal AutoGoal) AutoStep {
	degree := c.Items[item.Codename].Degree()
	normal := item.Plus - c.AdvancedBonus(item)
	fits := func(ref Reference) bool {
		return ref.Flags == wire.PackTypeFlags(3, 3, 10, 1) && slices.Contains(elixirClasses(ref), item.TypeFlags>>7&15)
	}
	// The elixir with the best chance goes first; a shard with its own
	// table gives every elixir the same.
	better := func(a, b inventory.Item) bool {
		return c.Rates == nil && probability(c.Items[a.Codename], normal) > probability(c.Items[b.Codename], normal)
	}
	// Asked for before any help, so no stone is spent on a try that cannot come.
	elixir, ok := c.autoMaterial(items, fits, better)
	if !ok {
		return AutoStep{Kind: AutoNoElixir}
	}
	for _, help := range goal.helps() {
		if help.from == AutoNever || item.Plus < help.from {
			continue
		}
		if _, charges := c.findMagic(item, help.tag); charges > 0 {
			continue
		}
		if option, known := c.Option(help.option, degree); known {
			return c.autoOptionStep(items, item, option)
		}
	}
	slots := []uint8{item.Slot, elixir}
	if goal.Powder != AutoNever && item.Plus >= goal.Powder {
		powderFits := func(ref Reference) bool {
			return ref.Flags == wire.PackTypeFlags(3, 3, 10, 2) && int(ref.Params[0]) == degree
		}
		powder, ok := c.autoMaterial(items, powderFits, func(a, b inventory.Item) bool {
			return probability(c.Items[a.Codename], normal) > probability(c.Items[b.Codename], normal)
		})
		if !ok {
			return AutoStep{Kind: AutoMissing, Missing: c.autoPowder(degree)}
		}
		slots = append(slots, powder)
	}
	return AutoStep{Kind: AutoFuse, Reinforce: true, Slots: slots}
}

/*
================
Catalog.autoPowder

The codename of this degree's lucky powder, or "".
================
*/
func (c *Catalog) autoPowder(degree int) string {
	found := ""
	for codename, ref := range c.Items {
		if ref.Flags == wire.PackTypeFlags(3, 3, 10, 2) && int(ref.Params[0]) == degree && (found == "" || codename < found) {
			found = codename
		}
	}
	return found
}

/*
================
Catalog.AutoNext

The next fuse toward the goal for the item on slot, from the bag as it is.
noElixirs leaves the plus alone: its elixirs ran out before. An item that
is not there, or is none alchemy takes, has nothing left to do.
================
*/
func (c *Catalog) AutoNext(items []inventory.Item, slot uint8, goal AutoGoal, noElixirs bool) AutoStep {
	i := slices.IndexFunc(items, func(row inventory.Item) bool { return row.Slot == slot })
	if i < 0 {
		return AutoStep{Kind: AutoDone}
	}
	item := items[i]
	ref, ok := c.autoItem(item)
	if !ok {
		return AutoStep{Kind: AutoDone}
	}
	if !noElixirs && item.Plus < min(goal.Plus, c.AutoPlusCap(item)) {
		return c.autoPlusStep(items, item, goal)
	}
	names := attributes(item.TypeFlags)
	for _, stat := range goal.Stats {
		if stat.Index < 0 || stat.Index >= len(names) || item.VarianceBits>>uint(stat.Index*5)&AutoStatMax >= stat.Value {
			continue
		}
		return c.autoStoneStep(items, item, names[stat.Index], false)
	}
	for _, blue := range goal.Blues {
		option, known := c.Magic[blue.Option]
		if !known || option.Degree != ref.Degree() {
			continue
		}
		if _, now := c.findMagic(item, option.Tag); now >= blue.Value {
			continue
		}
		return c.autoOptionStep(items, item, option)
	}
	return AutoStep{Kind: AutoDone}
}

/*
================
Catalog.AutoAssimilates

Whether the bag holds a stone this goal would use that may reroll another
stat of the item: the player is asked before it is.
================
*/
func (c *Catalog) AutoAssimilates(items []inventory.Item, item inventory.Item, goal AutoGoal) bool {
	if c.NoAssimilation {
		return false
	}
	ref, ok := c.autoItem(item)
	if !ok {
		return false
	}
	names := attributes(item.TypeFlags)
	wanted := func(stone Reference) bool {
		for _, stat := range goal.Stats {
			if stat.Index >= 0 && stat.Index < len(names) && isAutoStone(stone, names[stat.Index], ref.Degree(), false) {
				return true
			}
		}
		for _, blue := range goal.Blues {
			if option, known := c.Magic[blue.Option]; known && isAutoStone(stone, option.Name, ref.Degree(), true) {
				return true
			}
		}
		return false
	}
	for _, row := range items {
		if row.Plus > 0 && row.Quantity > 0 && wanted(c.Items[row.Codename]) {
			return true
		}
	}
	return false
}
