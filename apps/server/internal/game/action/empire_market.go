/*
===========================================================================

empire_market.go - the towns' markets in the job trade

Port-only, not native (SRO_SR_CLASSIC_EMPIRE_MARKET; the model is
game/empire/market.go). With the markets on, a specialty trader's own
trade goods cost what its town's market asks at that moment, and a
foreign town pays for them what its market pays for goods of that origin.
Players' transports and the Empire's caravans deal on the same markets.

Both prices are worked out where the game works out its own
(offerUnitPrice's callers, tradeSaleValue), for the shop's display and for
the deal alike, from a quote that changes nothing; the market's figures
move only after a deal has gone through (empireMarketSettle). A shop
window shows the price of the moment it was opened; the deal is priced
when it is made.

Off, every function here answers the game's own number.

===========================================================================
*/

package action

import (
	"fmt"
	"math"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/commerce"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/world/simulation"
)

// empireMarketSaveMs is how often the markets' figures are written.
const empireMarketSaveMs = 60000

/*
================
Runtime.empireMarket

The markets, and nil while they are off.
================
*/
func (rt *Runtime) empireMarket() *empire.Market {
	if rt.empire == nil {
		return nil
	}
	return rt.empire.market
}

/*
================
Runtime.empireMarketTown

The Empire's town a specialty trader stands in, and zero for any other
NPC or a town without a market.
================
*/
func (rt *Runtime) empireMarketTown(npc simulation.NpcDef) int {
	if rt.empireMarket() == nil {
		return 0
	}
	return rt.empire.marketTowns[tradeTownOf(npc.Codename)]
}

/*
================
offerTradeUnits

How many trade goods one piece of an offer holds: nothing for an offer
that is no trade good.
================
*/
func offerTradeUnits(o commerce.Offer) int {
	if o.Ref != nil && inventory.IsTradeGoods(o.Ref.TypeFlags()) {
		return 1
	}
	units := 0
	for _, content := range o.Contents {
		if content.Ref != nil && inventory.IsTradeGoods(content.Ref.TypeFlags()) {
			units += max(int(content.Stack), 1)
		}
	}
	return units
}

/*
================
Runtime.empireMarketBuyPrice

An offer's price before tax when that many pieces of it are bought: the
authored price, or for a town's own trade goods the price its market asks
for the whole purchase. Gold offers only.
================
*/
func (rt *Runtime) empireMarketBuyPrice(npc simulation.NpcDef, o commerce.Offer, pieces int) uint64 {
	town := rt.empireMarketTown(npc)
	units := offerTradeUnits(o)
	if town == 0 || units == 0 || o.Currency != 0 && o.Currency != commerce.PaymentGold {
		return o.Price
	}
	factor := rt.empireMarket().BuyQuote(town, units*pieces, rt.Now().UnixMilli())
	return marketScaled(o.Price, factor)
}

// marketScaled is a price at a market factor, never below one gold.
func marketScaled(price uint64, factor int) uint64 {
	if price > math.MaxUint64/uint64(2*empire.FactorBase) {
		return price
	}
	return max(price*uint64(factor)/empire.FactorBase, 1)
}

/*
================
Runtime.empireMarketSalePrice

A trader's credit and profit for foreign goods at what the town's market
pays for their origin now. Goods without a home town, a town without a
market, the thief den and a good's own town keep the game's figures.
================
*/
func (rt *Runtime) empireMarketSalePrice(npc simulation.NpcDef, item inventory.Item, credit, profit int64) (int64, int64) {
	town := rt.empireMarketTown(npc)
	origin := 0
	if rt.empire != nil {
		origin = rt.empire.marketTowns[rt.tradeOrigins[item.RefObjID]]
	}
	if town == 0 || origin == 0 || origin == town || npc.TalkFlags&simulation.NpcTalkFlagThiefBuy != 0 || credit <= 0 {
		return credit, profit
	}
	factor := rt.empireMarket().SellQuote(town, origin, int(item.Quantity), rt.Now().UnixMilli())
	paid := credit * int64(factor) / empire.FactorBase
	// The profit moves with the credit: what the goods cost stays.
	return paid, profit - (credit - paid)
}

/*
================
Runtime.empireMarketSettle

A deal has gone through: the bought goods leave the town's stock, the
sold ones wait there to be used up.
================
*/
func (rt *Runtime) empireMarketSettle(npc simulation.NpcDef, bought commerce.Offer, pieces int, sold []inventory.Item) {
	town := rt.empireMarketTown(npc)
	if town == 0 {
		return
	}
	now := rt.Now().UnixMilli()
	if units := offerTradeUnits(bought) * pieces; units > 0 {
		rt.empireMarket().Buy(town, units, now)
	}
	if npc.TalkFlags&simulation.NpcTalkFlagThiefBuy != 0 {
		return
	}
	for _, item := range sold {
		if origin := rt.empire.marketTowns[rt.tradeOrigins[item.RefObjID]]; origin != 0 && origin != town {
			rt.empireMarket().Deliver(town, origin, int(item.Quantity), now)
		}
	}
}

/*
================
Runtime.saveEmpireMarket

Writes the markets' figures when they changed, at most once a minute.
================
*/
func (rt *Runtime) saveEmpireMarket(nowMs int64) {
	state := rt.empire
	if state == nil || state.market == nil || nowMs < state.nextMarketSave {
		return
	}
	state.nextMarketSave = nowMs + empireMarketSaveMs
	if err := state.market.Save(); err != nil {
		log.WithError(err).Error("empire: the markets are not written")
	}
}

/*
================
empireDeal

What one trade at a shop was to the Empire: the pieces bought of the
town's goods, the goods sold to it, and for a thief's sale the stolen
goods' full price and what the sale paid out in all.
================
*/
type empireDeal struct {
	bought      int
	offer       commerce.Offer
	sold        []inventory.Item
	stolenValue int64
	stolenPaid  int64
	// payouts are who the sale paid: the seller and the party that
	// travelled with him (tradereward.go).
	payouts []tradePayout
}

/*
================
Runtime.empireDealDone

A trade has gone through: the market takes and gets its goods, a thief's
sale raises his bounty, and the full stacks of a trade run sold at a
profit or of stolen goods sold count towards Empire coins
(empire_coins.go).
================
*/
func (rt *Runtime) empireDealDone(division string, c *enterworld.Character, npc simulation.NpcDef, deal empireDeal, profit bool) {
	rt.empireMarketSettle(npc, deal.offer, deal.bought, deal.sold)
	rt.empireBountyRaise(division, c, deal.stolenValue, deal.stolenPaid)
	if profit || deal.stolenValue > 0 {
		rt.empireCoinStacks(division, c, deal)
	}
}

/*
================
Runtime.BindEmpireMarket

Ties each town's market to the town's specialty trader, by the good both
deal in. The shops say which good is whose, so this runs once both the
Empire and the shops are loaded, whichever comes last; without the
Empire or its market it does nothing. A town without a MARKET row or
whose good no specialty trader sells is an error: its market would never
move.
================
*/
func (rt *Runtime) BindEmpireMarket() error {
	state := rt.empire
	if state == nil || state.market == nil {
		return nil
	}
	for _, town := range state.table.Towns {
		home, traded := rt.tradeOrigins[state.goods[town.ID].RefObjID]
		if _, ruled := state.table.MarketRule(town.ID); !ruled || !traded || home == townNone {
			return fmt.Errorf("empire: %s is on but town %s has no MARKET row or its good %s is sold by no specialty trader",
				empire.EnvMarket, town.Key, town.Goods)
		}
		state.marketTowns[home] = town.ID
	}
	return nil
}
