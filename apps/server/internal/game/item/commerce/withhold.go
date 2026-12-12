/*
===========================================================================

withhold.go - goods a port-only rule keeps off every NPC shelf

A shard rule that keeps an item out of NPC shops (progression.SunEventOnly)
removes its offers from the loaded catalogue once, before any shop reads
it, so the shop window, the purchase, the trade sale and the website's NPC
goods all agree. The removed offers' slots stay unused: every other offer
keeps the tab and slot the client's own refshopgoods gives it.

A rule that empties whole rows of a shelf (the progressive cap stage, which
takes every piece of the higher degrees) closes the gaps instead
(WithholdGoodsClosingGaps): the window and the purchase both read the slot
this catalogue serves, so the remaining goods move up together.

===========================================================================
*/
package commerce

import (
	"sort"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
Catalog.WithholdGoods

Removes every offer whose item, or any item its package holds, excluded
names; the count is the offers removed.
================
*/
func (c *Catalog) WithholdGoods(excluded func(*enterworld.ItemRef) bool) int {
	removed := 0
	for tab, offers := range c.Tabs {
		kept := offers[:0]
		for _, offer := range offers {
			if offerHolds(offer, excluded) {
				removed++
				continue
			}
			kept = append(kept, offer)
		}
		c.Tabs[tab] = kept
	}
	return removed
}

/*
================
offerHolds
================
*/
func offerHolds(offer Offer, excluded func(*enterworld.ItemRef) bool) bool {
	if offer.Ref != nil && excluded(offer.Ref) {
		return true
	}
	for _, content := range offer.Contents {
		if content.Ref != nil && excluded(content.Ref) {
			return true
		}
	}
	return false
}

/*
================
Catalog.WithholdGoodsClosingGaps

WithholdGoods for a rule that removes many goods of one shelf: every tab
that lost an offer has its remaining offers moved up, in the order of their
native slots, to slots 0, 1, 2 and so on. A tab that lost nothing keeps its
native slots, so a rule that excludes nothing changes no shelf. The order
depends on the native slots alone, never on what was removed, so two
settings of one rule show the goods they share in the same order.
================
*/
func (c *Catalog) WithholdGoodsClosingGaps(excluded func(*enterworld.ItemRef) bool) int {
	removed := 0
	for tab, offers := range c.Tabs {
		kept := offers[:0]
		for _, offer := range offers {
			if !offerHolds(offer, excluded) {
				kept = append(kept, offer)
			}
		}
		c.Tabs[tab] = kept
		if len(kept) == len(offers) {
			continue
		}
		removed += len(offers) - len(kept)
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].Slot < kept[j].Slot })
		for slot := range kept {
			kept[slot].Slot = uint8(slot)
		}
	}
	return removed
}
