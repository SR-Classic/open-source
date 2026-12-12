/*
===========================================================================

market_test.go - the towns' markets

===========================================================================
*/

package empire

import (
	"os"
	"path/filepath"
	"testing"
)

// The fixture's rule: a normal stock of 1000 units that refills by 100 an
// hour and moves the buying price by at most 50 %; a demand of 200 units
// an hour and a selling swing of 40 %.
var marketTestRule = MarketRule{Stock: 1000, Refill: 100, BuySwing: 50, Demand: 200, SellSwing: 40}

// The fixture's field pay: 30 % of the normal price, 10 % at twice the
// normal stock.
var marketTestPay = FieldPay{Full: 300, Floor: 100}

func marketFixture(t *testing.T, dir string) *Market {
	t.Helper()
	market, err := OpenMarket(dir, map[int]MarketRule{1: marketTestRule, 2: marketTestRule}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return market
}

func TestMarketBuyingRaisesThePriceAndTimeBringsItBack(t *testing.T) {
	market := marketFixture(t, "")
	if factor := market.BuyFactor(1, 0); factor != FactorBase {
		t.Fatalf("a full town asks %d", factor)
	}
	// Half the stock gone: tanh(0.5) of the swing dearer afterwards, and
	// the buyer pays the mean of before and after.
	paid := market.Buy(1, 500, 0)
	after := market.BuyFactor(1, 0)
	if after != 1231 || paid != 1116 {
		t.Fatalf("after 500 of 1000: asks %d, the buyer paid %d", after, paid)
	}
	// Splitting the same purchase gains nothing worth doing.
	split := marketFixture(t, "")
	total := 0
	for range 10 {
		total += split.Buy(1, 50, 0)
	}
	if mean := total / 10; mean < paid-8 || mean > paid+8 {
		t.Fatalf("ten small purchases paid %d on average, one large %d", mean, paid)
	}
	// An emptied and oversold town creeps towards its swing and never passes it.
	market.Buy(1, 100000, 0)
	if factor := market.BuyFactor(1, 0); factor <= 1490 || factor > 1500 {
		t.Fatalf("an oversold town asks %d", factor)
	}
	// The other town is untouched; time refills, by 100 an hour, to the normal level and no further.
	if factor := market.BuyFactor(2, 0); factor != FactorBase {
		t.Fatalf("the other town asks %d", factor)
	}
	fresh := marketFixture(t, "")
	fresh.Buy(1, 500, 0)
	if factor := fresh.BuyFactor(1, 2*hourMs); factor != 1146 {
		t.Fatalf("two hours later it asks %d", factor)
	}
	if factor := fresh.BuyFactor(1, 100*hourMs); factor != FactorBase {
		t.Fatalf("long after it asks %d", factor)
	}
	// Producers' goods fill a town above its normal stock. Without a glut
	// share it sells at its normal price; the surplus is what can be
	// bought before the price starts to rise.
	if factor := fresh.Supply(1, 1000, marketTestPay, 100*hourMs); factor != 200 {
		t.Fatalf("1000 pieces into a full town were paid at %d", factor)
	}
	if factor := fresh.BuyFactor(1, 100*hourMs); factor != FactorBase {
		t.Fatalf("a glutted town asks %d", factor)
	}
	if paid := fresh.Buy(1, 1000, 100*hourMs); paid != FactorBase || fresh.BuyQuote(1, 500, 100*hourMs) != 1116 {
		t.Fatalf("the surplus cost %d, the next 500 would cost %d", paid, fresh.BuyQuote(1, 500, 100*hourMs))
	}
	// A purchase that was not completed is put back.
	fresh.Buy(1, 300, 100*hourMs)
	fresh.Return(1, 300, 100*hourMs)
	if factor := fresh.BuyFactor(1, 100*hourMs); factor != FactorBase {
		t.Fatalf("after the return it asks %d", factor)
	}
}

func TestMarketTakesEveryHarvestAndPaysLessTheFullerItIs(t *testing.T) {
	glutted := marketTestRule
	glutted.Glut = MaxGlutPercent
	market, err := OpenMarket("", map[int]MarketRule{1: glutted}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// At its normal stock the next piece fetches the full share.
	if factor := market.SupplyQuote(1, 0, marketTestPay, 0); factor != 300 {
		t.Fatalf("the first piece fetches %d", factor)
	}
	// 1000 pieces fill it to twice its normal stock: the mean of the slide.
	if factor := market.Supply(1, 1000, marketTestPay, 0); factor != 200 {
		t.Fatalf("filling the town paid %d", factor)
	}
	// Full: the next piece fetches the floor, and the town sells at the glut price.
	if market.SupplyQuote(1, 0, marketTestPay, 0) != 100 || market.BuyFactor(1, 0) != FactorBase-MaxGlutPercent*10 {
		t.Fatalf("a full town pays %d and asks %d", market.SupplyQuote(1, 0, marketTestPay, 0), market.BuyFactor(1, 0))
	}
	// However much more comes, all of it is taken at the floor, and the
	// town never sells cheaper than the glut price.
	if factor := market.Supply(1, 1_000_000, marketTestPay, 0); factor != 100 || market.BuyFactor(1, 0) != 900 {
		t.Fatalf("a flood was paid at %d; the town asks %d", factor, market.BuyFactor(1, 0))
	}
	// Splitting a harvest gains nothing.
	split, _ := OpenMarket("", map[int]MarketRule{1: glutted}, 0)
	if first, second := split.Supply(1, 500, marketTestPay, 0), split.Supply(1, 500, marketTestPay, 0); first+second != 2*200 {
		t.Fatalf("two halves were paid %d and %d", first, second)
	}
	// Time uses a surplus up at the refill rate, down to the normal stock.
	used, _ := OpenMarket("", map[int]MarketRule{1: glutted}, 0)
	used.Supply(1, 500, marketTestPay, 0)
	if used.BuyFactor(1, 0) != 950 || used.BuyFactor(1, 3*hourMs) != 980 || used.BuyFactor(1, 10*hourMs) != FactorBase {
		t.Fatalf("the surplus over time: %d, %d, %d", used.BuyFactor(1, 0), used.BuyFactor(1, 3*hourMs), used.BuyFactor(1, 10*hourMs))
	}
	if view, _ := used.View(1, 10*hourMs); view.StockPercent != 100 {
		t.Fatalf("ten hours later the stock is at %d %%", view.StockPercent)
	}
}

func TestMarketDeliveriesPressThePriceAndDemandUsesThemUp(t *testing.T) {
	market := marketFixture(t, "")
	if factor := market.SellFactor(2, 1, 0); factor != FactorBase {
		t.Fatalf("an unfed town pays %d", factor)
	}
	// One hour's demand at once: the seller gets the mean, the next one less.
	paid := market.Deliver(2, 1, 200, 0)
	after := market.SellFactor(2, 1, 0)
	if after != 695 || paid != 848 {
		t.Fatalf("after 200 of a demand of 200: pays %d, the seller got %d", after, paid)
	}
	// Goods of another origin are another figure.
	if factor := market.SellFactor(2, 3, 0); factor != FactorBase {
		t.Fatalf("goods of a third town fetch %d", factor)
	}
	// Half an hour uses half of it up, an hour all of it.
	if factor := market.SellFactor(2, 1, hourMs/2); factor != 815 {
		t.Fatalf("half an hour later it pays %d", factor)
	}
	if factor := market.SellFactor(2, 1, hourMs); factor != FactorBase {
		t.Fatalf("an hour later it pays %d", factor)
	}
	// However much is thrown at a town, its price never falls below its swing.
	market.Deliver(2, 1, 1000000, hourMs)
	if factor := market.SellFactor(2, 1, hourMs); factor != 600 {
		t.Fatalf("a flooded town pays %d", factor)
	}
}

func TestMarketKeepsItsFiguresAndItsHistory(t *testing.T) {
	dir := t.TempDir()
	market := marketFixture(t, dir)
	market.Buy(1, 500, 10)
	market.Deliver(2, 1, 100, 10)
	if err := market.Save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenMarket(dir, map[int]MarketRule{1: marketTestRule, 2: marketTestRule, 3: marketTestRule}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.BuyFactor(1, 20) != 1231 || reopened.SellFactor(2, 1, 20) == FactorBase || reopened.BuyFactor(3, 20) != FactorBase {
		t.Fatalf("after the restart: %d / %d / %d", reopened.BuyFactor(1, 20), reopened.SellFactor(2, 1, 20), reopened.BuyFactor(3, 20))
	}
	// A point per hour that began, the newest HistoryPoints of them.
	view, _ := reopened.View(1, 3*hourMs+5)
	if len(view.History) != 4 || view.History[0] != FactorBase || view.History[1] <= view.History[3] || view.StockPercent != 80 {
		t.Fatalf("three hours on: %+v", view)
	}
	view, _ = reopened.View(1, 100*hourMs)
	if len(view.History) != HistoryPoints || view.History[HistoryPoints-1] != FactorBase {
		t.Fatalf("a hundred hours on: %d points, last %d", len(view.History), view.History[len(view.History)-1])
	}
	if _, ruled := reopened.View(9, 0); ruled {
		t.Fatal("a town without a market has a view")
	}
	if err := os.WriteFile(filepath.Join(dir, MarketFile), []byte("no json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenMarket(dir, map[int]MarketRule{1: marketTestRule}, 0); err == nil {
		t.Fatal("a broken market file was read as an empty one")
	}
}

func TestBountiesGrowAreTakenWholeAndSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	bounties, err := OpenBounties(dir)
	if err != nil {
		t.Fatal(err)
	}
	key, other := BountyKey("d", 7), BountyKey("d", 8)
	if total, _ := bounties.Add(key, "Thief", 2500); total != 2500 {
		t.Fatalf("the first sale put %d on his head", total)
	}
	if total, _ := bounties.Add(key, "Thief", 500); total != 3000 || bounties.Of(key) != 3000 {
		t.Fatalf("the second sale made it %d", total)
	}
	bounties.Add(other, "Small", 100)
	bounties.Add(BountyKey("e", 1), "Elsewhere", 999999)
	if total, _ := bounties.Add(key, "Thief", -5); total != 3000 {
		t.Fatalf("a sale that paid everything changed the bounty to %d", total)
	}
	// The division's list, the highest first.
	if top := bounties.Top("d", 5); len(top) != 2 || top[0] != (Bounty{Name: "Thief", Gold: 3000}) || top[1].Name != "Small" {
		t.Fatalf("the list: %+v", top)
	}
	// A restart keeps them; a hunter takes the whole of one, once.
	reopened, err := OpenBounties(dir)
	if err != nil {
		t.Fatal(err)
	}
	if taken, _ := reopened.Take(key); taken.Gold != 3000 || taken.Name != "Thief" {
		t.Fatalf("the hunter took %+v", taken)
	}
	if again, _ := reopened.Take(key); again.Gold != 0 || reopened.Of(key) != 0 || reopened.Of(other) != 100 {
		t.Fatalf("a second take got %d", again.Gold)
	}
	if err := os.WriteFile(filepath.Join(dir, BountyFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenBounties(dir); err == nil {
		t.Fatal("a broken bounty file was read as an empty one")
	}
}

func TestFieldsGrowIntoTheirStoresAndKeepWhatTheMarketDoesNotTake(t *testing.T) {
	book, _ := OpenBook("")
	rule := FieldRule{PerHour: 100, StorageHours: 4}
	first, err := book.HireField("d", "a", 1, 2, 0)
	if err != nil || first.Number != 1 {
		t.Fatalf("the first field worker: %+v %v", first, err)
	}
	book.HireField("d", "a", 1, 2, hourMs)
	if _, err := book.HireField("d", "a", 1, 2, hourMs); err == nil {
		t.Fatal("a third field worker where the town offers two")
	}
	if other, _ := book.HireField("d", "a", 2, 2, 0); other.Number != 1 {
		t.Fatalf("the first field worker of another town has number %d", other.Number)
	}
	// Two hours in: 200 from the first, 100 from the second; ten hours in
	// both stores are full at four hours' harvest.
	if stored := book.Stored("d", "a", 1, rule, 2*hourMs); stored != 300 {
		t.Fatalf("after two hours: %d", stored)
	}
	if stored := book.Stored("d", "a", 1, rule, 10*hourMs); stored != 800 {
		t.Fatalf("full stores hold %d", stored)
	}
	// The market takes 500 of the 800: the stores keep 300 and go on from
	// there, full again after the time 500 pieces take.
	taken, err := book.Harvest("d", "a", 1, rule, 10*hourMs, func(pieces int) int {
		if pieces != 800 {
			t.Fatalf("offered %d", pieces)
		}
		return 500
	})
	if err != nil || taken != 500 || book.Stored("d", "a", 1, rule, 10*hourMs) != 300 {
		t.Fatalf("took %d, left %d (%v)", taken, book.Stored("d", "a", 1, rule, 10*hourMs), err)
	}
	if stored := book.Stored("d", "a", 1, rule, 11*hourMs); stored != 500 {
		t.Fatalf("an hour later: %d", stored)
	}
	// A market without room takes nothing and changes nothing; the other
	// town's field is its own.
	if taken, _ := book.Harvest("d", "a", 1, rule, 11*hourMs, func(int) int { return 0 }); taken != 0 || book.Stored("d", "a", 1, rule, 11*hourMs) != 500 {
		t.Fatalf("a full market took %d", taken)
	}
	if stored := book.Stored("d", "a", 2, rule, 3*hourMs); stored != 300 || book.Stored("d", "b", 1, rule, 3*hourMs) != 0 {
		t.Fatalf("the other town's field holds %d", stored)
	}
}

func TestFieldGoodsReachTheStoreInBatchesAndSellingOftenGainsNothing(t *testing.T) {
	book, _ := OpenBook("")
	// 100 pieces an hour, brought in every half hour.
	rule := FieldRule{PerHour: 100, StorageHours: 4, IntervalMs: hourMs / 2}
	book.HireField("d", "a", 1, 2, 0)
	sell := func(nowMs int64) int {
		taken, err := book.Harvest("d", "a", 1, rule, nowMs, func(pieces int) int { return pieces })
		if err != nil {
			t.Fatal(err)
		}
		return taken
	}
	if stored := book.Stored("d", "a", 1, rule, hourMs/2-1); stored != 0 || sell(hourMs/2-1) != 0 {
		t.Fatalf("before the first batch: %d", stored)
	}
	// 50 minutes in: one batch of 50 is in; the 20 minutes towards the
	// next are not sold and not lost.
	if stored := book.Stored("d", "a", 1, rule, hourMs*5/6); stored != 50 {
		t.Fatalf("after one batch: %d", stored)
	}
	if taken := sell(hourMs * 5 / 6); taken != 50 {
		t.Fatalf("the first sale took %d", taken)
	}
	// Selling again and again until the next batch brings nothing.
	for now := int64(hourMs*5/6 + 1000); now < hourMs; now += 1000 {
		if taken := sell(now); taken != 0 {
			t.Fatalf("a sale between two batches took %d", taken)
		}
	}
	// The next batch comes when its half hour is over, counted from the
	// 20 minutes that were kept: 10 minutes after the sale.
	if taken := sell(hourMs); taken != 50 {
		t.Fatalf("the second batch: %d", taken)
	}
}
