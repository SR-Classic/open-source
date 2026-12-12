/*
===========================================================================

betashop.go - the testers' merchant keeps its shelves under a cap stage

Port-only, not native. A progressive cap stage (SRO_PROGRESSIVE_CAP) takes
the stage's own degree off every NPC shelf: that gear is found, never
bought. The testers' merchant (SRO_BETA_SHOP, simulation/npc_betashop.go)
exists to hand out exactly that gear, so while it stands its shelves are
set aside before the stage thins the shops and put back after, with every
good in the slot its tables give it. With the merchant off its shelves are
thinned like any other; nobody reaches them either way.

===========================================================================
*/
package action

import (
	"opensro.online/server/internal/game/item/commerce"
	"opensro.online/server/internal/game/world/simulation"
)

// betaShopTabPrefix starts the authored name of every tab of the testers'
// merchant's shop (refshoptab: STORE_BETA_GROUP<n>_TAB<m>).
const betaShopTabPrefix = "STORE_BETA_"

/*
================
detachBetaShelves

Takes the merchant's tabs out of the catalogue and returns them; nil while
the merchant is off. A malformed setting is an error.
================
*/
func detachBetaShelves(c *commerce.Catalog) (map[int32][]commerce.Offer, error) {
	enabled, err := simulation.BetaShopFromEnv()
	if err != nil || !enabled {
		return nil, err
	}
	shelves := map[int32][]commerce.Offer{}
	for _, tab := range c.TabsWithPrefix(betaShopTabPrefix) {
		shelves[tab] = c.Tabs[tab]
		delete(c.Tabs, tab)
	}
	return shelves, nil
}

/*
================
attachShelves

Puts shelves set aside back into the catalogue.
================
*/
func attachShelves(c *commerce.Catalog, shelves map[int32][]commerce.Offer) {
	for tab, offers := range shelves {
		c.Tabs[tab] = offers
	}
}

/*
================
Runtime.betaShopSells

Whether one of the testers' merchant's shelves sells codename. The caller
knows the merchant stands.
================
*/
func (rt *Runtime) betaShopSells(codename string) bool {
	for _, tab := range rt.Commerce.TabsWithPrefix(betaShopTabPrefix) {
		for _, offer := range rt.Commerce.Tabs[tab] {
			if offer.Ref != nil && offer.Ref.Codename == codename {
				return true
			}
		}
	}
	return false
}

/*
================
Runtime.CheckElixirSource

SRO_ELIXIR_DROPS_OFF (port-only, not native): with elixir drops off a
shop must sell the elixirs, the operator's extra goods or, since
SR:Classic's plain grocer sells no alchemy, the
testers' merchant while it stands. Without one the boot stops, so a shard
never runs with no source of elixirs. Call it after ConfigureCommerce. A
malformed SRO_BETA_SHOP is an error.
================
*/
func (rt *Runtime) CheckElixirSource(extra []commerce.ExtraGood) error {
	merchant, err := simulation.BetaShopFromEnv()
	if err != nil {
		return err
	}
	return rt.ElixirDrops.CheckSource(func(codename string) bool {
		for _, good := range extra {
			if good.Codename == codename {
				return true
			}
		}
		return merchant && rt.Commerce != nil && rt.betaShopSells(codename)
	}, commerce.EnvShopExtraGoods+" (or the testers' merchant, "+simulation.EnvBetaShop+")")
}
