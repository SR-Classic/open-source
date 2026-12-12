/*
===========================================================================

arrange.go - stacking and sorting a whole bag in one step

Port-only, not native (SRO_SR_CLASSIC_INVENTORY_SORT):
the original moves one item per request. A shard may let a player merge
equal items into full stacks, or sort his bag, with one click.

The condition is that items are only moved: nothing may be made,
lost or changed, whatever the player does around the click. So this file
owns the whole computation, as plain functions on a copy of the rows:

  - Arrange takes the rows the server holds and returns the rows after
    the step. It never reads a request beyond the mode.
  - Only bag rows move. Equipment stays, and so does every row the rules
    pin (a summoning scroll: its creature names its bag slot).
  - A merge follows the native merge's identity (stackIdentityMatches) and
    cap; the row that keeps the items keeps its own record, as the native
    merge leaves the destination's.
  - ArrangeConserves then proves the result against the rows it started
    from, by its own counting and not by trusting the steps above: every
    row is an old row, no row is used twice, nothing sits outside the bag
    or on another row's slot, and the amount of every kind of item is what
    it was. Arrange returns an error instead of rows when the proof fails,
    and its caller then changes nothing.

Its caller (action/inventorysort.go) decides when a player may ask and
commits the rows in one store transaction.

===========================================================================
*/
package inventory

import (
	"errors"
	"fmt"
	"sort"

	"opensro.online/server/internal/game/item/wire"
)

/*
================
ArrangeMode

What a player asked for: full stacks, or a sorted bag.
================
*/
type ArrangeMode uint8

const (
	ArrangeStack ArrangeMode = 1
	ArrangeSort  ArrangeMode = 2
)

/*
================
ArrangeRules

What Arrange asks its caller about a row: the most one slot holds of it
(1 for anything that does not stack), whether it must stay where it is,
and the order of two rows in a sorted bag.
================
*/
type ArrangeRules struct {
	StackCap func(Item) uint16
	Pinned   func(Item) bool
	Less     func(a, b Item) bool
}

/*
================
Placement

One row of the bag after the step: the slot it has now, the slot it had
before, and its amount now.
================
*/
type Placement struct {
	Slot     uint8
	From     uint8
	Quantity uint16
}

// ErrArrangeMode is an unknown mode.
var ErrArrangeMode = errors.New("inventory arrange: unknown mode")

/*
================
Arrange

The rows after a stack or a sort of the bag band [bagStart, bagEnd), what
became of each bag row, and whether anything changed. items is not
modified. An error means the result failed its proof; no rows are
returned then.
================
*/
func Arrange(items []Item, bagStart, bagEnd uint8, mode ArrangeMode, rules ArrangeRules) ([]Item, []Placement, bool, error) {
	if mode != ArrangeStack && mode != ArrangeSort {
		return nil, nil, false, ErrArrangeMode
	}
	inBag := func(item Item) bool { return item.Slot >= bagStart && item.Slot < bagEnd }
	next := make([]Item, 0, len(items))
	from := make([]uint8, 0, len(items))
	// The bag rows that may move, in slot order; everything else is kept as it is.
	var movable []int
	order := make([]int, len(items))
	for n := range items {
		order[n] = n
	}
	sort.SliceStable(order, func(a, b int) bool { return items[order[a]].Slot < items[order[b]].Slot })
	for _, n := range order {
		next = append(next, cloneInventoryRow(items[n]))
		from = append(from, items[n].Slot)
		if inBag(items[n]) && !rules.Pinned(items[n]) {
			movable = append(movable, len(next)-1)
		}
	}
	removed := make(map[int]bool)
	switch mode {
	case ArrangeStack:
		arrangeStacks(next, movable, rules, removed)
	case ArrangeSort:
		arrangeOrder(next, movable, bagStart, bagEnd, rules)
	}
	out := make([]Item, 0, len(next))
	placements := make([]Placement, 0, len(next))
	changed := false
	for n, item := range next {
		if removed[n] {
			changed = true
			continue
		}
		out = append(out, item)
		if !inBag(item) {
			continue
		}
		placements = append(placements, Placement{Slot: item.Slot, From: from[n], Quantity: item.Quantity})
		if item.Slot != from[n] || item.Quantity != items[order[n]].Quantity {
			changed = true
		}
	}
	if err := ArrangeConserves(items, out, bagStart, bagEnd, mode, rules); err != nil {
		return nil, nil, false, err
	}
	return out, placements, changed, nil
}

/*
================
arrangeStacks

Pours the rows of each kind together, front to back: the earliest rows
are filled to the cap and the last ones emptied; an emptied row is marked
removed. A row that does not stack, holds nothing, or holds more than the
cap (a stack from before a cap was lowered) is left alone.
================
*/
func arrangeStacks(rows []Item, movable []int, rules ArrangeRules, removed map[int]bool) {
	grouped := make(map[int]bool)
	for at, first := range movable {
		limit := rules.StackCap(rows[first])
		if grouped[first] || limit <= 1 || rows[first].Quantity == 0 || rows[first].Quantity > limit {
			continue
		}
		group := []int{first}
		total := uint64(rows[first].Quantity)
		for _, other := range movable[at+1:] {
			if grouped[other] || rows[other].Quantity == 0 || rows[other].Quantity > limit {
				continue
			}
			if rules.StackCap(rows[other]) != limit || !stackIdentityMatches(rows[first], rows[other]) {
				continue
			}
			group = append(group, other)
			grouped[other] = true
			total += uint64(rows[other].Quantity)
		}
		for _, member := range group {
			take := min(total, uint64(limit))
			rows[member].Quantity = uint16(take)
			total -= take
			if take == 0 {
				removed[member] = true
			}
		}
	}
}

/*
================
arrangeOrder

Puts the movable rows in the rules' order onto the bag slots no pinned
row holds, from the first slot on, with no gap between them.
================
*/
func arrangeOrder(rows []Item, movable []int, bagStart, bagEnd uint8, rules ArrangeRules) {
	held := make(map[uint8]bool)
	moving := make(map[int]bool, len(movable))
	for _, n := range movable {
		moving[n] = true
	}
	for n, row := range rows {
		if !moving[n] {
			held[row.Slot] = true
		}
	}
	sorted := append([]int(nil), movable...)
	sort.SliceStable(sorted, func(a, b int) bool { return rules.Less(rows[sorted[a]], rows[sorted[b]]) })
	slot := int(bagStart)
	for _, n := range sorted {
		for slot < int(bagEnd) && held[uint8(slot)] {
			slot++
		}
		// There are never more movable rows than free slots: each came from one.
		rows[n].Slot = uint8(slot)
		if rows[n].Summon != nil {
			rows[n].Summon.InventorySlot = uint8(slot)
		}
		slot++
	}
}

/*
================
arrangeBody

A row without its slot and its amount, as a comparable word: two rows
with the same body are the same item for the proof.
================
*/
func arrangeBody(item Item) string {
	// A creature's record is named by what it is, not by where its copy lives.
	summon := ""
	if item.Summon != nil {
		summon = fmt.Sprintf("%d:%d:%s", item.Summon.GID, item.Summon.RefObjID, item.Summon.Codename)
	}
	return fmt.Sprintf("%d|%s|%d|%d|%d|%d|%v|%d|%d|%q|%q|%t", item.RefObjID, item.Codename, item.TypeFlags, item.Plus,
		item.VarianceBits, item.Durability, item.MagicOptions, item.Data, item.RecordID, item.TradeOwner, summon, item.ForgeBound)
}

/*
================
arrangeKind

What a row counts as when amounts are added up: the stack identity the
native merge uses.
================
*/
func arrangeKind(item Item) string {
	plus := uint8(0)
	if wire.EtcCarriesPlusByte(item.TypeFlags) {
		plus = item.Plus
	}
	return fmt.Sprintf("%d|%q|%t|%d", item.RefObjID, item.TradeOwner, item.ForgeBound, plus)
}

/*
================
ArrangeConserves

The proof that after holds exactly the items of before, only moved. It
counts for itself:

  - rows outside the bag band, and pinned rows, are the same rows on the
    same slots with the same amounts;
  - every bag row of after has the body of a bag row of before, and no row
    of before is used twice (a sort uses every one, amount included);
  - no two rows share a slot and none leaves the band;
  - no row holds nothing, and none holds more than its cap unless it held
    that much before;
  - the amount of every kind, added over the bag, is unchanged.

================
*/
func ArrangeConserves(before, after []Item, bagStart, bagEnd uint8, mode ArrangeMode, rules ArrangeRules) error {
	inBag := func(item Item) bool { return item.Slot >= bagStart && item.Slot < bagEnd }
	exact := func(item Item) string { return fmt.Sprintf("%d|%d|%s", item.Slot, item.Quantity, arrangeBody(item)) }
	fixed := func(item Item) bool { return !inBag(item) || rules.Pinned(item) }
	stay := make(map[string]int)
	bodies := make(map[string]int)
	amounts := make(map[string]uint64)
	largest := make(map[string]uint16)
	for _, item := range before {
		if fixed(item) {
			stay[exact(item)]++
			continue
		}
		body := arrangeBody(item)
		if mode == ArrangeSort {
			body = fmt.Sprintf("%d|%s", item.Quantity, body)
		}
		bodies[body]++
		amounts[arrangeKind(item)] += uint64(item.Quantity)
		largest[arrangeBody(item)] = max(largest[arrangeBody(item)], item.Quantity)
	}
	slots := make(map[uint8]bool)
	for _, item := range after {
		if slots[item.Slot] {
			return fmt.Errorf("inventory arrange: two rows on slot %d", item.Slot)
		}
		slots[item.Slot] = true
		if fixed(item) {
			if stay[exact(item)] == 0 {
				return fmt.Errorf("inventory arrange: a fixed row changed or appeared on slot %d", item.Slot)
			}
			stay[exact(item)]--
			continue
		}
		body := arrangeBody(item)
		if item.Quantity == 0 && largest[body] != 0 {
			return fmt.Errorf("inventory arrange: an empty row on slot %d", item.Slot)
		}
		if limit := max(rules.StackCap(item), 1); item.Quantity > limit && item.Quantity > largest[body] {
			return fmt.Errorf("inventory arrange: slot %d holds %d of at most %d", item.Slot, item.Quantity, limit)
		}
		if mode == ArrangeSort {
			body = fmt.Sprintf("%d|%s", item.Quantity, body)
		}
		if bodies[body] == 0 {
			return fmt.Errorf("inventory arrange: the row on slot %d is no row of the bag before", item.Slot)
		}
		bodies[body]--
		kind := arrangeKind(item)
		if amounts[kind] < uint64(item.Quantity) {
			return fmt.Errorf("inventory arrange: more of item %d than before", item.RefObjID)
		}
		amounts[kind] -= uint64(item.Quantity)
	}
	for word, left := range stay {
		if left != 0 {
			return fmt.Errorf("inventory arrange: a fixed row is gone (%s)", word)
		}
	}
	for kind, left := range amounts {
		if left != 0 {
			return fmt.Errorf("inventory arrange: %d of kind %s are gone", left, kind)
		}
	}
	if mode == ArrangeSort {
		for body, left := range bodies {
			if left != 0 {
				return fmt.Errorf("inventory arrange: a row is gone (%s)", body)
			}
		}
	}
	return nil
}
