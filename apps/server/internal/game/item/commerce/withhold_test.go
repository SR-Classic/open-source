/*
===========================================================================

withhold_test.go - tests for withhold.go

===========================================================================
*/
package commerce

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
TestWithholdGoodsKeepsTheOtherSlots

An offer is withheld when its item or a packaged item is excluded; every
other offer keeps its tab and slot.
================
*/
func TestWithholdGoodsKeepsTheOtherSlots(t *testing.T) {
	sun, moon := &enterworld.ItemRef{Codename: "SUN"}, &enterworld.ItemRef{Codename: "MOON"}
	c := &Catalog{Tabs: map[int32][]Offer{
		1: {{Slot: 0, Ref: moon}, {Slot: 1, Ref: sun}, {Slot: 2, Ref: moon}},
		2: {{Slot: 0, Contents: []Content{{Ref: sun}}}, {Slot: 1, Contents: []Content{{Ref: moon}}}},
	}}
	if removed := c.WithholdGoods(func(ref *enterworld.ItemRef) bool { return ref == sun }); removed != 2 {
		t.Fatalf("removed %d, want 2", removed)
	}
	if len(c.Tabs[1]) != 2 || c.Tabs[1][0].Slot != 0 || c.Tabs[1][1].Slot != 2 {
		t.Fatalf("tab 1 %+v", c.Tabs[1])
	}
	if len(c.Tabs[2]) != 1 || c.Tabs[2][0].Slot != 1 {
		t.Fatalf("tab 2 %+v", c.Tabs[2])
	}
}

/*
================
TestWithholdGoodsClosingGapsMovesTheRestUp

A tab that loses an offer has the rest moved up in native slot order; a tab
that loses nothing keeps its native slots. Removing more leaves the goods
both settings share in the same order.
================
*/
func TestWithholdGoodsClosingGapsMovesTheRestUp(t *testing.T) {
	names := []string{"D1", "D7", "D2", "D8", "D3"}
	shelves := func(excluded map[string]bool) *Catalog {
		c := &Catalog{Tabs: map[int32][]Offer{2: {{Slot: 4, Ref: &enterworld.ItemRef{Codename: "POTION"}}}}}
		// Stored out of slot order on purpose: slots 9, 7, 5, 3, 1.
		for i, name := range names {
			c.Tabs[1] = append(c.Tabs[1], Offer{Slot: uint8(9 - 2*i), Ref: &enterworld.ItemRef{Codename: name}})
		}
		c.WithholdGoodsClosingGaps(func(ref *enterworld.ItemRef) bool { return excluded[ref.Codename] })
		return c
	}
	order := func(c *Catalog) string {
		line := ""
		for slot, offer := range c.Tabs[1] {
			if int(offer.Slot) != slot {
				t.Fatalf("slot %d holds %s at slot %d", slot, offer.Ref.Codename, offer.Slot)
			}
			line += offer.Ref.Codename + " "
		}
		return line
	}
	native := shelves(nil)
	if native.Tabs[1][0].Slot != 9 || native.Tabs[2][0].Slot != 4 {
		t.Fatal("a rule that excludes nothing moved an offer")
	}
	low := shelves(map[string]bool{"D7": true, "D8": true})
	if got := order(low); got != "D3 D2 D1 " {
		t.Fatalf("after removing two: %q", got)
	}
	if low.Tabs[2][0].Slot != 4 {
		t.Fatal("a tab that lost nothing was renumbered")
	}
	if got := order(shelves(map[string]bool{"D8": true})); got != "D3 D2 D7 D1 " {
		t.Fatalf("after removing one: %q", got)
	}
}
