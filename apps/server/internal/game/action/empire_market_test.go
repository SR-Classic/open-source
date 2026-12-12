/*
===========================================================================

empire_market_test.go - the Empire's economy: market, bounty, stations,
field workers

===========================================================================
*/

package action

import (
	"encoding/json"
	"testing"
	"time"

	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/commerce"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
empireMarketFixture

The Empire's fixture with the towns' markets on: every town has a normal
stock of 1000 units that refills by 100 an hour and may ask up to 50 %
more, and uses up 200 units an hour of another town's goods, paying down
to 40 % less.
================
*/
func empireMarketFixture(t testing.TB, characters ...*enterworld.Character) (*Runtime, *fakeClock, map[string][]wire.Frame) {
	t.Helper()
	rt, clock, pushed := empireFixture(t, characters...)
	rules := map[int]empire.MarketRule{}
	for _, town := range rt.empire.table.Towns {
		rules[town.ID] = empire.MarketRule{Stock: 1000, Refill: 100, BuySwing: 50, Demand: 200, SellSwing: 40}
	}
	market, err := empire.OpenMarket("", rules, clock.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	rt.empire.market = market
	return rt, clock, pushed
}

func TestEmpireMarketPricesACaravanWhenItLeavesAndWhenItArrives(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, _ := empireMarketFixture(t, owner)
	rt.RewardActorPresent = func(string, string) bool { return false }
	// 50 units from a full town: the first load costs a little more than
	// the normal 50,000, because it moves the price it pays.
	empireTestHire(rt, owner, 2, 5)
	first := empireTestCaravans(rt)[0]
	if first.Cost != 50_650 || first.Due != 60_000 || first.Payout >= 60_000 || first.Payout < 57_000 {
		t.Fatalf("the first caravan: cost %d, due %d, estimate %d", first.Cost, first.Due, first.Payout)
	}
	if *owner.Gold != empireTestGold-first.Cost-500 {
		t.Fatalf("gold after the first caravan: %d", *owner.Gold)
	}
	// The town's stock is 50 short now: its price stands higher for the next buyer.
	if factor := rt.empire.market.BuyFactor(1, clock.Now().UnixMilli()); factor != 1025 {
		t.Fatalf("after the load the town asks %d", factor)
	}
	// It arrives: the destination pays for 50 units against a demand of
	// 200 an hour, and the figure is written once.
	empireTestLook(rt, clock, 31)
	arrived := empireTestCaravans(rt)[0]
	if arrived.State != empire.StatePaid || arrived.Due != 0 || arrived.Payout != 57_060 {
		t.Fatalf("the arrival: %s, due %d, paid %d", arrived.State, arrived.Due, arrived.Payout)
	}
	if *owner.Gold != empireTestGold-first.Cost-500+arrived.Payout {
		t.Fatalf("gold after the arrival: %d", *owner.Gold)
	}
	// What was delivered presses the next sale there until it is used up.
	now := clock.Now().UnixMilli()
	if factor := rt.empire.market.SellFactor(2, 1, now); factor >= empire.FactorBase || rt.empire.market.SellFactor(2, 1, now+3_600_000) != empire.FactorBase {
		t.Fatalf("after the delivery the town pays %d", factor)
	}
}

func TestEmpireMarketNeverMakesStolenGoodsWorthMoreThanTheyCost(t *testing.T) {
	// Whatever the stock, a load costs at least 90 % of its normal price
	// (the largest glut share), of which a thief gets three quarters of
	// the whole: robbing one's own caravan loses money.
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, _ := empireMarketFixture(t, owner)
	now := clock.Now().UnixMilli()
	rules := map[int]empire.MarketRule{}
	for _, town := range rt.empire.table.Towns {
		rules[town.ID] = empire.MarketRule{Stock: 1000, Refill: 100, BuySwing: 50, Demand: 200, SellSwing: 40, Glut: empire.MaxGlutPercent}
	}
	rt.empire.market, _ = empire.OpenMarket("", rules, now)
	rt.empire.market.Supply(1, 100000, rt.empire.fieldPayRule(), now)
	for _, units := range []int{1, 50, 400, 100000} {
		if factor := rt.empire.market.BuyQuote(1, units, now); factor < empire.FactorBase-empire.MaxGlutPercent*10 {
			t.Fatalf("%d units from a glutted town cost %d", units, factor)
		}
	}
	empireTestHire(rt, owner, 2, 5)
	caravan := empireTestCaravans(rt)[0]
	if thief := int64(caravan.Units) * empireTestPrice * 3 / 4; thief >= caravan.Cost {
		t.Fatalf("stolen goods fetch %d, the load cost %d", thief, caravan.Cost)
	}
}

func TestEmpireMarketMovesThePlayersTradePrices(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, _, _ := empireMarketFixture(t, owner)
	rt.empire.marketTowns = map[tradeTown]int{townJangan: 1, townDonwhang: 2, townHotan: 3}
	rt.tradeOrigins = map[uint32]tradeTown{7000: townJangan, 7001: townDonwhang, 7002: townHotan}
	goods, _ := rt.deps.ItemReferences().ItemRefByCodename("GOODS_W")
	potion, _ := rt.deps.ItemReferences().ItemRefByCodename("ITEM_ETC_HP_POTION_01")
	jangan, donwhang := simulation.NpcDef{Codename: "NPC_CH_SPECIAL"}, simulation.NpcDef{Codename: "NPC_WC_SPECIAL"}
	offer := commerce.Offer{Ref: goods, Price: empireTestPrice, Currency: commerce.PaymentGold}

	// A full town asks its normal price for one piece and more for a large
	// purchase, which pays for the price it moves. Looking changes nothing.
	if one, many := rt.empireMarketBuyPrice(jangan, offer, 1), rt.empireMarketBuyPrice(jangan, offer, 500); one != 1000 || many != 1116 {
		t.Fatalf("buy prices %d / %d", one, many)
	}
	if again := rt.empireMarketBuyPrice(jangan, offer, 500); again != 1116 {
		t.Fatalf("a look moved the price to %d", again)
	}
	// Other goods, other NPCs and other currencies keep the authored price.
	if price := rt.empireMarketBuyPrice(jangan, commerce.Offer{Ref: potion, Price: 77}, 500); price != 77 {
		t.Fatalf("a potion costs %d", price)
	}
	if price := rt.empireMarketBuyPrice(simulation.NpcDef{Codename: "NPC_CH_SMITH"}, offer, 500); price != empireTestPrice {
		t.Fatalf("another NPC asks %d", price)
	}
	if price := rt.empireMarketBuyPrice(jangan, commerce.Offer{Ref: goods, Price: 5, Currency: commerce.PaymentHonor}, 500); price != 5 {
		t.Fatalf("an honor offer costs %d", price)
	}

	// The deal went through: the stock is taken, and the next buyer pays more.
	rt.empireMarketSettle(jangan, offer, 500, nil)
	if next := rt.empireMarketBuyPrice(jangan, offer, 1); next != 1231 {
		t.Fatalf("after 500 pieces one costs %d", next)
	}

	// Selling 200 of Jangan's goods in Donwhang, which uses up 200 an hour:
	// the credit falls, and the profit with it, below nothing if need be.
	sold := inventory.Item{RefObjID: goods.RefObjID, Codename: goods.Codename, TypeFlags: goods.TypeFlags(), Quantity: 200}
	credit, profit := rt.empireMarketSalePrice(donwhang, sold, 220_000, 20_000)
	if credit != 186_560 || profit != -13_440 {
		t.Fatalf("the sale: credit %d, profit %d", credit, profit)
	}
	// A good's own town and the thief den are no market sales.
	if credit, _ := rt.empireMarketSalePrice(jangan, sold, 220_000, 20_000); credit != 220_000 {
		t.Fatalf("the home town pays %d", credit)
	}
	if credit, _ := rt.empireMarketSalePrice(simulation.NpcDef{Codename: "NPC_WC_SPECIAL", TalkFlags: simulation.NpcTalkFlagThiefBuy}, sold, 150_000, 0); credit != 150_000 {
		t.Fatalf("a thief buyer pays %d", credit)
	}
	rt.empireMarketSettle(donwhang, commerce.Offer{}, 0, []inventory.Item{sold})
	if after, _ := rt.empireMarketSalePrice(donwhang, sold, 220_000, 20_000); after >= credit {
		t.Fatalf("after the delivery the same load fetches %d", after)
	}

	// Off, every figure is the game's own.
	rt.empire.market = nil
	if price := rt.empireMarketBuyPrice(jangan, offer, 500); price != empireTestPrice {
		t.Fatalf("without the markets a piece costs %d", price)
	}
	if credit, profit := rt.empireMarketSalePrice(donwhang, sold, 220_000, 20_000); credit != 220_000 || profit != 20_000 {
		t.Fatalf("without the markets the sale is %d / %d", credit, profit)
	}
}

func TestEmpireBountyIsTheUnpaidShareAndOnlyAStrangeHunterTakesIt(t *testing.T) {
	thief, hunter, alt, trader := instanceWorldTestCharacter(11, "Thief"), instanceWorldTestCharacter(12, "Hunter"),
		instanceWorldTestCharacter(13, "Alt"), instanceWorldTestCharacter(14, "Trader")
	rt, _, pushed := empireFixture(t, thief, hunter, alt, trader)
	dressForJob(rt, thief, 9302, "ITEM_CH_M_TRADE_THIEF_04", 2)
	dressForJob(rt, hunter, 9304, "ITEM_CH_M_TRADE_HUNTER_04", 3)
	dressForJob(rt, alt, 9304, "ITEM_CH_M_TRADE_HUNTER_04", 3)
	dressForJob(rt, trader, 9303, "ITEM_CH_M_TRADE_TRADER_04", 1)
	alt.AccountID = thief.AccountID

	// Off: a sale raises nothing and a kill owes nothing.
	rt.empireBountyRaise(testDivision, thief, 100_000, 75_000)
	if _, owed := rt.empireBountyClaimInDoor(testDivision, hunter, thief); owed || rt.empireBounties() != nil {
		t.Fatal("without the switch there is a bounty")
	}
	bounties, _ := empire.OpenBounties("")
	rt.empire.bounties = bounties
	key := empire.BountyKey(testDivision, thief.ID)

	// Goods worth 100,000 paid 75,000 out: 25,000 go on his head, and he is
	// told. A sale that paid the full price or more raises nothing.
	rt.empireBountyRaise(testDivision, thief, 100_000, 75_000)
	rt.empireBountyRaise(testDivision, thief, 40_000, 30_000)
	rt.empireBountyRaise(testDivision, thief, 10_000, 12_000)
	if bounties.Of(key) != 35_000 {
		t.Fatalf("on his head: %d", bounties.Of(key))
	}
	if lines := worldBossLines(pushed[thief.Name]); len(lines) != 2 || lines[1] != "A bounty of 35,000 gold is on your head now. Hunters will come for it." {
		t.Fatalf("the thief read %q", lines)
	}

	// Who may take it: a hunter in his suit, of another account. Not the
	// thief's own hunter, not a trader, and nobody from a thief who is not
	// in his suit.
	if _, owed := rt.empireBountyClaimInDoor(testDivision, alt, thief); owed {
		t.Fatal("a hunter of the thief's account may take the bounty")
	}
	if _, owed := rt.empireBountyClaimInDoor(testDivision, trader, thief); owed {
		t.Fatal("a trader may take the bounty")
	}
	if _, owed := rt.empireBountyClaimInDoor(testDivision, hunter, trader); owed {
		t.Fatal("a bounty is owed for a victim who is no thief")
	}
	claim, owed := rt.empireBountyClaimInDoor(testDivision, hunter, thief)
	if !owed {
		t.Fatal("a strange hunter's kill of the thief owes nothing")
	}

	// The kill committed: the whole bounty moves to the hunter, once.
	before := *hunter.Gold
	frames := rt.payEmpireBounty(claim)
	if *hunter.Gold != before+35_000 || bounties.Of(key) != 0 || len(frames) != 2 {
		t.Fatalf("after the kill: hunter %+d, on the thief's head %d, %d recipients", *hunter.Gold-before, bounties.Of(key), len(frames))
	}
	if lines := worldBossLines(frames[0].Frames); len(lines) != 1 || lines[0] != "You collected the bounty of 35,000 gold on Thief." {
		t.Fatalf("the hunter read %q", lines)
	}
	if again := rt.payEmpireBounty(claim); again != nil || *hunter.Gold != before+35_000 {
		t.Fatal("the bounty was paid twice")
	}
}

func TestEmpireWorkerStandsWhereItsLastCaravanArrived(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, _ := empireFixture(t, owner)
	rt.RewardActorPresent = func(string, string) bool { return false }
	west, _ := rt.empire.table.Town(1)
	mid, _ := rt.empire.table.Town(2)
	act := func(town empire.Town, request empire.Request) (string, string) {
		unlock := rt.lockDivision(testDivision)
		defer unlock()
		message, tone, _ := rt.empireAct(testDivision, owner, town, request)
		return message, tone
	}
	// Hired at West, it stands in West and leaves only from there.
	act(west, empire.Request{Operation: empire.RequestHire})
	worker := rt.empire.book.Workers(testDivision, owner.AccountID)[0]
	if worker.Town != 1 {
		t.Fatalf("the hired worker stands in town %d", worker.Town)
	}
	if message, tone := act(mid, empire.Request{Operation: empire.RequestSend, Town: 3, Stars: 1, Variant: 1, Worker: worker.ID}); tone != empire.ToneBad ||
		message != "Worker 1 stands in West. Send it from the board there." {
		t.Fatalf("sent from another town: %q", message)
	}
	if _, tone := act(west, empire.Request{Operation: empire.RequestSend, Town: 2, Stars: 1, Variant: 1, Worker: worker.ID}); tone != empire.ToneGood {
		t.Fatal("the worker was not sent from its own town")
	}
	// Arrived at Mid, it stands in Mid: from there on to East, not from West again.
	empireTestLook(rt, clock, 32)
	if stands := rt.empire.book.Workers(testDivision, owner.AccountID)[0].Town; stands != 2 {
		t.Fatalf("after the arrival it stands in town %d", stands)
	}
	if _, tone := act(west, empire.Request{Operation: empire.RequestSend, Town: 2, Stars: 1, Variant: 1, Worker: worker.ID}); tone != empire.ToneBad {
		t.Fatal("the worker left from the town it had left before")
	}
	if _, tone := act(mid, empire.Request{Operation: empire.RequestSend, Town: 3, Stars: 1, Variant: 1, Worker: worker.ID}); tone != empire.ToneGood {
		t.Fatal("the worker was not sent on from where it arrived")
	}
	// The window at West shows it as standing elsewhere.
	var window empire.Window
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, west, false, "", "").Payload, &window); err != nil {
		t.Fatal(err)
	}
	if window.Workers[0].Here || window.Workers[0].Town != "Mid" {
		t.Fatalf("the window at West: %+v", window.Workers[0])
	}
}

func TestEmpireFieldWorkersFeedTheTownsMarketAndArePaidForIt(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, _ := empireFixture(t, owner)
	west, _ := rt.empire.table.Town(1)
	act := func(operation uint8) (string, string) {
		return empireTestAct(rt, owner, empire.Request{Operation: operation})
	}
	// Without the markets a town has no fields.
	if message, tone := act(empire.RequestHireField); tone != empire.ToneBad || message != empireFieldOff || *owner.Gold != empireTestGold {
		t.Fatalf("a field without a market: %q", message)
	}
	rules := map[int]empire.MarketRule{}
	for _, town := range rt.empire.table.Towns {
		rules[town.ID] = empire.MarketRule{Stock: 1000, Refill: 0, BuySwing: 50, Demand: 200, SellSwing: 40, Glut: 10}
	}
	rt.empire.market, _ = empire.OpenMarket("", rules, clock.Now().UnixMilli())

	if message, tone := act(empire.RequestHireField); tone != empire.ToneGood || message != "Field worker 1 is hired in West." || *owner.Gold != empireTestGold-700 {
		t.Fatalf("the first field worker: %q, gold %d", message, *owner.Gold)
	}
	if message, tone := act(empire.RequestHarvest); tone != empire.ToneBad || message != empireFieldEmpty {
		t.Fatalf("a harvest of nothing: %q", message)
	}
	// Three hours grow 300 pieces. The town's stock is at its normal level:
	// the pay starts at 30 % of the normal price of 1000 and slides by a
	// tenth of the way to the floor of 10 % per 100 pieces, so 300 pieces
	// fetch 27 % each on the mean.
	clock.Advance(3 * time.Hour)
	var window empire.Window
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, west, false, "", "").Payload, &window); err != nil {
		t.Fatal(err)
	}
	if window.Field == nil || *window.Field != (empire.WindowField{Workers: 1, Max: 2, HireCost: 2100, Stored: 300, Capacity: 400, PerHour: 100, Room: 300, Pay: 270,
		Goods: "West trade goods", Sells: 300, Gold: 81_000}) {
		t.Fatalf("the window's fields: %+v", window.Field)
	}
	before := *owner.Gold
	if message, tone := act(empire.RequestHarvest); tone != empire.ToneGood || message != "The market bought 300 West trade goods at 270 gold each. You receive 81,000 gold." || *owner.Gold != before+81_000 {
		t.Fatalf("the harvest: %q, gold %+d", message, *owner.Gold-before)
	}
	// What a field earns is always less than a buyer pays for the same goods.
	if cost := int64(300) * empireTestPrice * int64(rt.empire.market.BuyQuote(1, 300, clock.Now().UnixMilli())) / empire.FactorBase; cost <= 81_000 {
		t.Fatalf("300 pieces are bought back for %d", cost)
	}
	// A full market still takes the whole store, at the floor's price: 100
	// pieces slide from 12 % to 10 %, the other 300 fetch 10 %.
	rt.empire.market.Supply(1, 600, rt.empire.fieldPayRule(), clock.Now().UnixMilli())
	clock.Advance(4 * time.Hour)
	before = *owner.Gold
	if message, tone := act(empire.RequestHarvest); tone != empire.ToneGood ||
		message != "The market bought 400 West trade goods at 103 gold each. You receive 41,200 gold." || *owner.Gold != before+41_200 {
		t.Fatalf("a harvest into a full market: %q, gold %+d", message, *owner.Gold-before)
	}
	if message, tone := act(empire.RequestHarvest); tone != empire.ToneBad || message != empireFieldEmpty || *owner.Gold != before+41_200 {
		t.Fatalf("a harvest of an emptied store: %q", message)
	}
	// The window tells the glut's price, below FactorBase. The client's
	// decoder must take it (empire-wire.ts, MIN_BUY_FACTOR): it refused one
	// until 2026-12-11, and every player who opened the board of an
	// overfull town lost the session.
	window = empire.Window{}
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, west, true, "", "").Payload, &window); err != nil {
		t.Fatal(err)
	}
	if window.Market == nil || window.Market.Buy != 900 {
		t.Fatalf("an overfull town's market: %+v", window.Market)
	}
}
