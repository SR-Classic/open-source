/*
===========================================================================

empire_test.go - the Empire's tables, routes and book

===========================================================================
*/

package empire

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opensro.online/server/internal/game/world"
)

// The fixture's road: three towns in one region. West to Mid is 100 units
// of walking, a ferry of 10 seconds and 100 more units; Mid to East is 400
// units. The walker's speed is 10 units a second.
const (
	testRegion = 0x62aa
	testSpeed  = 10
	testPrice  = 1000
)

var testRows = []string{
	"1|SETTING|fee|500",
	"1|SETTING|min_level|20",
	"1|SETTING|caravans_on_road|3",
	"1|SETTING|sight|1500",
	"1|SETTING|recovery_permille|10",
	"1|SETTING|recovery_step_seconds|5",
	"1|SETTING|recovery_delay_seconds|10",
	"1|SETTING|field_units_per_hour|100",
	"1|SETTING|field_storage_hours|4",
	"1|SETTING|field_interval_minutes|60",
	"1|SETTING|field_pay_percent|30",
	"1|SETTING|field_pay_floor_percent|10",
	"1|SETTING|market_glut_percent|10",
	"1|SETTING|coins_per_day|2",
	"1|SETTING|coin_stacks|2",
	"1|SETTING|coin_bounty_min|1000",
	"1|SETTING|suit_gold_line|1",
	"1|FIELD|1|700",
	"1|FIELD|2|2100",
	"1|STAR|1|10|10",
	"1|STAR|5|50|20",
	"0|STAR|3|30|15",
	"1|TOWN|WEST|West|NPC_BOARD_W|GOODS_W",
	"1|TOWN|MID|Mid|NPC_BOARD_M|GOODS_M",
	"1|TOWN|EAST|East|NPC_BOARD_E|GOODS_E",
	"1|ROUTE|WEST|MID|1|Ferry road|100|W-M-FERRY",
	"1|ROUTE|WEST|MID|2|Long road|120|W-M-LONG",
	"1|ROUTE|MID|EAST|1|Hill road|150|M-E",
	"1|ROUTE|WEST|EAST|1|Main road|250|W-M-FERRY, M-E",
	"1|ROUTE|WEST|EAST|2|Long way|270|w-m-long,M-E",
	"1|WORKER|1|0",
	"1|WORKER|2|9000",
	"1|TRANSPORT|1|Donkey|MOB_TEST_DONKEY|ITEM_ICON_DONKEY|0|0|1",
	"1|TRANSPORT|2|Camel|MOB_TEST_CAMEL|ITEM_ICON_CAMEL|4000|0|5",
	"1|UPGRADE|1|SPEED|1|1000|25",
	"1|UPGRADE|1|SPEED|2|3000|50",
	"1|UPGRADE|1|PROFIT|1|2000|10",
	"1|UPGRADE|1|ARMOUR|1|1500|20",
	"1|UPGRADE|1|RECOVERY|1|2500|25",
	"1|UPGRADE|2|SPEED|1|7000|5",
}

var testRouteRows = []string{
	"1|W-M-FERRY|10|WALK|25258|0|0|0|0",
	"1|W-M-FERRY|20|WALK|25258|100|0|0|0",
	"1|W-M-FERRY|30|FERRY|25258|200|0|0|10",
	"1|W-M-FERRY|40|WALK|25258|300|0|0|0",
	"1|M-E|10|WALK|25258|300|0|0|0",
	"1|M-E|20|WALK|25258|300|8|400|0",
	// The long road from West to Mid: 300 units up, 300 across, 300 down.
	"1|W-M-LONG|10|WALK|25258|0|0|0|0",
	"1|W-M-LONG|20|WALK|25258|0|0|300|0",
	"1|W-M-LONG|30|WALK|25258|300|0|300|0",
	"1|W-M-LONG|40|WALK|25258|300|0|0|0",
}

func split(rows []string) [][]string {
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, strings.Split(row, "|"))
	}
	return out
}

func testTable(t *testing.T) *Table {
	t.Helper()
	table, err := Compile(split(testRows), split(testRouteRows))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestParseEnabled(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, "on": true, " ON ": true, "1": true} {
		if got, err := ParseEnabled(text); err != nil || got != want {
			t.Errorf("%q: %v, %v", text, got, err)
		}
	}
	if _, err := ParseEnabled("yes please"); err == nil {
		t.Error("a malformed value was accepted")
	}
}

func TestCompileReadsTheRowsInService(t *testing.T) {
	table := testTable(t)
	if table.Settings != (Settings{Fee: 500, MinLevel: 20, OnRoad: 3, Sight: 1500, RecoveryPermille: 10, RecoveryStepMs: 5000, RecoveryDelayMs: 10000,
		FieldPerHour: 100, FieldStorageHours: 4, FieldIntervalMs: 3600000, FieldPayPercent: 30,
		FieldPayFloorPercent: 10, MarketGlutPercent: 10, CoinsPerDay: 2, CoinStacks: 2, CoinBountyMin: 1000, SuitGoldLine: 1}) || len(table.FieldCosts) != 2 || table.FieldCosts[1] != 2100 {
		t.Fatalf("settings %+v", table.Settings)
	}
	if len(table.WorkerCosts) != 2 || table.WorkerCosts[1] != 9000 || len(table.Transports) != 2 ||
		table.Transports[1] != (Transport{Tier: 2, Name: "Camel", Actor: "MOB_TEST_CAMEL", Icon: "ITEM_ICON_CAMEL", Cost: 4000, MaxStars: 5}) {
		t.Fatalf("workers %v transports %+v", table.WorkerCosts, table.Transports)
	}
	if table.UpgradePercent(1, TrackSpeed, 2) != 50 || table.UpgradePercent(1, TrackSpeed, 0) != 0 || table.UpgradePercent(1, TrackArmour, 9) != 20 ||
		table.UpgradePercent(2, TrackSpeed, 1) != 5 || table.UpgradePercent(2, TrackProfit, 1) != 0 {
		t.Fatalf("upgrades %+v", table.Upgrades)
	}
	if table.Variants(1, 2) != 2 || table.Variants(2, 3) != 1 || table.Variants(3, 1) != 2 || table.RouteName(1, 3, 2) != "Long way" ||
		table.RouteName(3, 1, 1) != "Main road" {
		t.Fatalf("routes: %d %d %q", table.Variants(1, 2), table.Variants(2, 3), table.RouteName(1, 3, 2))
	}
	if len(table.Loads) != 2 || len(table.Towns) != 3 || table.Towns[1].ID != 2 {
		t.Fatalf("loads %+v towns %+v", table.Loads, table.Towns)
	}
	if town, found := table.TownOfBoard("NPC_BOARD_E"); !found || town.Key != "EAST" {
		t.Fatalf("board lookup: %+v %v", town, found)
	}
	if _, found := table.LoadOf(3); found {
		t.Fatal("a row out of service was read")
	}
}

func TestCompileNamesWhatIsWrong(t *testing.T) {
	replace := func(rows []string, from, to string) []string {
		out := append([]string{}, rows...)
		for i := range out {
			if out[i] == from {
				out[i] = to
			}
		}
		return out
	}
	cases := map[string][2][]string{
		"setting \"fee\" is missing":          {replace(testRows, "1|SETTING|fee|500", "0|SETTING|fee|500"), testRouteRows},
		"is no setting":                       {append(append([]string{}, testRows...), "1|SETTING|bonus|1"), testRouteRows},
		"\"field_pay_floor_percent\": \"31\"": {replace(testRows, "1|SETTING|field_pay_floor_percent|10", "1|SETTING|field_pay_floor_percent|31"), testRouteRows},
		"\"market_glut_percent\": \"11\"":     {replace(testRows, "1|SETTING|market_glut_percent|10", "1|SETTING|market_glut_percent|11"), testRouteRows},
		"no ROUTE row from MID":               {replace(testRows, "1|ROUTE|MID|EAST|1|Hill road|150|M-E", "0"), testRouteRows},
		"has no waypoints":                    {replace(testRows, "1|ROUTE|MID|EAST|1|Hill road|150|M-E", "1|ROUTE|MID|EAST|1|Hill road|150|M-X"), testRouteRows},
		"units from where":                    {replace(testRows, "1|ROUTE|WEST|EAST|1|Main road|250|W-M-FERRY, M-E", "1|ROUTE|WEST|EAST|1|Main road|250|M-E, W-M-FERRY"), testRouteRows},
		"not two towns in road":               {append(append([]string{}, testRows...), "1|ROUTE|EAST|WEST|1|Back|100|M-E"), testRouteRows},
		"next worker number":                  {replace(testRows, "1|WORKER|2|9000", "1|WORKER|3|9000"), testRouteRows},
		"is not a price in coins":             {replace(testRows, "1|TRANSPORT|2|Camel|MOB_TEST_CAMEL|ITEM_ICON_CAMEL|4000|0|5", "1|TRANSPORT|2|Camel|MOB_TEST_CAMEL|ITEM_ICON_CAMEL|4000|many|5"), testRouteRows},
		"which is no transport":               {append(append([]string{}, testRows...), "1|UPGRADE|3|SPEED|1|1|1"), testRouteRows},
		"track's next level":                  {replace(testRows, "1|UPGRADE|1|SPEED|2|3000|50", "1|UPGRADE|1|SPEED|3|3000|50"), testRouteRows},
		"W-M-LONG has no waypoints":           {testRows, testRouteRows[:6]},
		"have a row already":                  {append(append([]string{}, testRows...), "1|STAR|5|60|20"), testRouteRows},
		"fewer than two waypoints":            {testRows, append(append([]string{}, testRouteRows...), "1|LONE|10|WALK|25258|0|0|0|0")},
		"is not WALK or FERRY":                {testRows, replace(testRouteRows, "1|W-M-FERRY|20|WALK|25258|100|0|0|0", "1|W-M-FERRY|20|SWIM|25258|100|0|0|0")},
		"starts with a ferry":                 {testRows, replace(testRouteRows, "1|W-M-FERRY|10|WALK|25258|0|0|0|0", "1|W-M-FERRY|10|FERRY|25258|0|0|0|5")},
	}
	for want, tables := range cases {
		if _, err := Compile(split(tables[0]), split(tables[1])); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error with %q, got %v", want, err)
		}
	}
}

func TestRecoveryStartsAfterTheDelayAndLosesNoStep(t *testing.T) {
	table := testTable(t)
	if table.RecoveryPermille(1, 0) != 10 || table.RecoveryPermille(1, 1) != 25 || table.RecoveryPermille(2, 1) != 10 {
		t.Fatalf("rates %d / %d", table.RecoveryPermille(1, 0), table.RecoveryPermille(1, 1))
	}
	// 1 % of 10,000 every 5 s, starting 10 s after the hit at 100 s.
	const max, hit = 10000, 100000
	at := func(now int64) (uint32, int64) { return Recovered(4000, max, 10, 5000, 10000, hit, hit, now) }
	if hp, held := at(hit + 14999); hp != 4000 || held != hit {
		t.Fatalf("before the first step: %d at %d", hp, held)
	}
	if hp, held := at(hit + 15000); hp != 4100 || held != hit+15000 {
		t.Fatalf("the first step: %d at %d", hp, held)
	}
	// Two and a half steps later two steps are counted; the half one is
	// kept for the next look, which starts from the time answered.
	hp, held := at(hit + 27500)
	if hp != 4300 || held != hit+25000 {
		t.Fatalf("after 27.5 s: %d at %d", hp, held)
	}
	if next, _ := Recovered(hp, max, 10, 5000, 10000, held, hit, hit+30000); next != 4400 {
		t.Fatalf("the kept half step: %d", next)
	}
	// Long enough and it is unhurt again, which is told as zero; an
	// unhurt caravan and a rate of nothing stay as they are.
	if hp, _ := at(hit + 3600000); hp != 0 {
		t.Fatalf("after an hour: %d", hp)
	}
	if hp, _ := Recovered(0, max, 10, 5000, 10000, hit, hit, hit+60000); hp != 0 {
		t.Fatalf("an unhurt caravan: %d", hp)
	}
	if hp, _ := Recovered(4000, max, 0, 5000, 10000, hit, hit, hit+60000); hp != 4000 {
		t.Fatalf("without a rate: %d", hp)
	}
}

func TestQuoteAddsTheLegsAndNeverPaysTheFeeBack(t *testing.T) {
	table := testTable(t)
	// 50 goods at 1000: 50,000. One leg of weight 100 at 20 %: 10,000 profit.
	if quote, ok := table.Quote(1, 2, 1, 5, testPrice, 0); !ok || quote != (Quote{Stars: 5, Units: 50, Goods: 50000, Fee: 500, Payout: 60000}) {
		t.Fatalf("west to mid: %+v %v", quote, ok)
	}
	// Both legs, weights 100 + 150: 25,000 profit, the same either way.
	there, _ := table.Quote(1, 3, 1, 5, testPrice, 0)
	back, _ := table.Quote(3, 1, 1, 5, testPrice, 0)
	if there.Payout != 75000 || back.Payout != 75000 {
		t.Fatalf("two legs: %+v / %+v", there, back)
	}
	// The long road pays 120 instead of 100 on its leg, and a worker's
	// bonus of 10 percent raises the profit, never the goods' price.
	if long, _ := table.Quote(1, 3, 2, 5, testPrice, 0); long.Payout != 77000 {
		t.Fatalf("the long road: %+v", long)
	}
	if bonus, _ := table.Quote(1, 2, 1, 5, testPrice, 10); bonus.Payout != 61000 || bonus.Goods != 50000 {
		t.Fatalf("with a profit bonus: %+v", bonus)
	}
	for _, bad := range [][4]int{{1, 1, 1, 5}, {1, 4, 1, 5}, {0, 2, 1, 5}, {1, 2, 1, 3}, {1, 2, 3, 5}, {2, 3, 2, 5}, {1, 2, 0, 5}} {
		if _, ok := table.Quote(bad[0], bad[1], bad[2], bad[3], testPrice, 0); ok {
			t.Errorf("a quote for %v", bad)
		}
	}
	// What a thief gets for the load, three quarters of its price, is less
	// than the owner paid for it: robbing one's own caravan loses money.
	if thief := there.Goods * 3 / 4; thief >= there.Goods+there.Fee {
		t.Fatalf("a robbed load pays %d of %d", thief, there.Goods+there.Fee)
	}
}

func TestRouteClockAndPlaces(t *testing.T) {
	table := testTable(t)
	route, ok := table.Route(1, 3, 1, testSpeed)
	if !ok || len(route.Steps) != 4 {
		t.Fatalf("route %+v %v", route, ok)
	}
	// 10 s walk, 10 s ferry, 10 s walk, 40 s walk.
	if route.DurationMs() != 70000 || !route.Steps[1].Ferry || route.Steps[0].Ferry {
		t.Fatalf("clock %d, steps %+v", route.DurationMs(), route.Steps)
	}
	if place, aboard := route.At(5000); aboard || place.X != 50 || place.Z != 0 {
		t.Fatalf("after 5 s: %+v %v", place, aboard)
	}
	if place, aboard := route.At(15000); !aboard || place.X != 100 {
		t.Fatalf("on the ferry: %+v %v", place, aboard)
	}
	if place, _ := route.At(50000); place.X != 300 || place.Z != 200 || place.Y != 4 {
		t.Fatalf("half way up the last hop: %+v", place)
	}
	if index, walking := route.StepAt(70000); walking || index != 4 {
		t.Fatalf("at the end: %d %v", index, walking)
	}
	if place, _ := route.At(99999); place.Z != 400 {
		t.Fatalf("past the end: %+v", place)
	}
	// A body 100 units up the last hop reads 10 of its 40 seconds.
	if elapsed := route.ElapsedAt(3, world.RegionXZ{RegionID: 25258, X: 300, Z: 100}); elapsed != 40000 {
		t.Fatalf("clock by place: %d", elapsed)
	}

	// The way back runs the same hops the other way round.
	back, _ := table.Route(3, 1, 1, testSpeed)
	if back.DurationMs() != 70000 || !back.Steps[2].Ferry || back.Steps[0].From.Z != 400 || back.Steps[3].To.X != 0 {
		t.Fatalf("back %+v", back.Steps)
	}
	if _, ok := table.Route(1, 1, 1, testSpeed); ok {
		t.Fatal("a route from a town to itself")
	}
	// The long road: 900 units to Mid, then the one road on; twice as fast
	// a walker needs half the time. Its drawing has every place once.
	long, _ := table.Route(1, 3, 2, testSpeed)
	fast, _ := table.Route(1, 3, 2, 2*testSpeed)
	if long.DurationMs() != 130000 || fast.DurationMs() != 65000 || len(long.Path()) != 5 || long.Path()[1].Z != 300 {
		t.Fatalf("the long road: %d ms, fast %d ms, path %+v", long.DurationMs(), fast.DurationMs(), long.Path())
	}
}

func TestBookKeepsEveryStepOnce(t *testing.T) {
	dir := t.TempDir()
	book, err := OpenBook(dir)
	if err != nil {
		t.Fatal(err)
	}
	hire := func(account string, most int) Worker {
		worker, err := book.HireWorker("d", account, most, 500)
		if err != nil {
			t.Fatalf("worker of %s: %v", account, err)
		}
		return worker
	}
	enter := func(worker Worker) (Caravan, error) {
		return book.Enter(Caravan{Division: "d", Account: worker.Account, Owner: "Owner", Worker: worker.ID, From: 1, To: 2, Stars: 5, Payout: 60000}, 1000)
	}
	a1, a2, b1, c1 := hire("a", 1), hire("a", 2), hire("b", 1), hire("c", 1)
	if a2.Number != 2 || a2.Transport != 1 {
		t.Fatalf("the second worker: %+v", a2)
	}
	// The account has its two workers: a doubled request for the second
	// hires nobody, and neither does one beyond the shard's offer.
	if _, err := book.HireWorker("d", "a", 2, 500); !errors.Is(err, ErrNoWorker) {
		t.Fatalf("a worker beyond the offer: %v", err)
	}
	first, _ := enter(a1)
	second, _ := enter(a2)
	// A worker leads one caravan at a time, and only its own account's.
	if _, err := enter(a1); !errors.Is(err, ErrNoWorker) {
		t.Fatalf("a second caravan of one worker: %v", err)
	}
	if _, err := book.Enter(Caravan{Division: "d", Account: "b", Worker: a2.ID}, 1000); !errors.Is(err, ErrNoWorker) {
		t.Fatalf("a caravan with another account's worker: %v", err)
	}
	other, _ := enter(b1)
	fourth, _ := enter(c1)

	// The road holds three: the fourth waits until one has ended.
	left, err := book.Depart(3, 2000)
	if err != nil || len(left) != 3 || left[0].ID != first.ID || left[0].StartMs != 2000 {
		t.Fatalf("departures %+v %v", left, err)
	}
	if again, _ := book.Depart(3, 3000); len(again) != 0 {
		t.Fatalf("the full road let %d more on", len(again))
	}
	if _, moved, _ := book.Move(first.ID, StateWalking, StateArrived, 4000); !moved {
		t.Fatal("the arrival was refused")
	}
	if _, moved, _ := book.Move(first.ID, StateWalking, StateArrived, 4000); moved {
		t.Fatal("a caravan arrived twice")
	}
	if _, moved, _ := book.Move(first.ID, StateWalking, StateRobbed, 4000); moved {
		t.Fatal("an arrived caravan was robbed")
	}
	if left, _ := book.Depart(3, 5000); len(left) != 1 || left[0].ID != fourth.ID {
		t.Fatalf("the waiting caravan did not leave: %+v", left)
	}
	book.Move(first.ID, StateArrived, StatePaying, 6000)
	if _, paid, _ := book.Move(first.ID, StatePaying, StatePaid, 6000); !paid {
		t.Fatal("the payment was not marked")
	}
	if _, paid, _ := book.Move(first.ID, StateArrived, StatePaying, 6000); paid {
		t.Fatal("a caravan was marked for payment twice")
	}
	if _, busy := book.Busy(a1.ID); busy || book.OpenOf("a") != 1 {
		t.Fatalf("after its caravan ended the worker is busy: %v, account a has %d open", busy, book.OpenOf("a"))
	}
	book.Delay(second.ID, 500, 9000)
	book.Hurt(second.ID, 123, 9000, 8000)

	// Every step of a worker is bought once: only from the priced step.
	if improved, err := book.Improve(a1.ID, "a", TrackSpeed, 0); err != nil || improved.Speed != 1 {
		t.Fatalf("the first speed level: %+v %v", improved, err)
	}
	if _, err := book.Improve(a1.ID, "a", TrackSpeed, 0); !errors.Is(err, ErrNoWorker) {
		t.Fatalf("the same level bought twice: %v", err)
	}
	// The next transport starts the worker's upgrades anew.
	if moved, err := book.Improve(a1.ID, "a", "", 1); err != nil || moved.Transport != 2 || moved.Speed != 0 {
		t.Fatalf("the next transport: %+v %v", moved, err)
	}
	if _, err := book.Improve(a1.ID, "b", TrackProfit, 0); !errors.Is(err, ErrNoWorker) {
		t.Fatalf("another account improved the worker: %v", err)
	}

	// A restart reads the same book.
	reopened, err := OpenBook(dir)
	if err != nil {
		t.Fatal(err)
	}
	all := reopened.List(func(Caravan) bool { return true })
	if len(all) != 4 || all[0].State != StatePaid || all[0].EndedMs != 6000 || all[2].ID != other.ID {
		t.Fatalf("after the restart: %+v", all)
	}
	workers := reopened.Workers("d", "a")
	if len(workers) != 2 || workers[0].Speed != 0 || workers[0].Transport != 2 || workers[1].Number != 2 {
		t.Fatalf("the workers after the restart: %+v", workers)
	}
	if next := hireIn(t, reopened, "z"); next.ID <= fourth.ID {
		t.Fatalf("the restart reused an id: %d", next.ID)
	}
}

func hireIn(t *testing.T, book *Book, account string) Worker {
	t.Helper()
	worker, err := book.HireWorker("d", account, 1, 500)
	if err != nil {
		t.Fatal(err)
	}
	return worker
}

func TestBookKeepsTheNewestEndedCaravansOfAnAccount(t *testing.T) {
	book, _ := OpenBook("")
	worker := hireIn(t, book, "a")
	otherWorker := hireIn(t, book, "b")
	for run := range HistoryKeep + 5 {
		for _, each := range []Worker{worker, otherWorker} {
			caravan, err := book.Enter(Caravan{Division: "d", Account: each.Account, Worker: each.ID, Stars: run + 1}, int64(run))
			if err != nil {
				t.Fatal(err)
			}
			book.Depart(10, int64(run))
			book.Move(caravan.ID, StateWalking, StateRobbed, int64(1000+run))
		}
	}
	book.Depart(10, 99999)
	kept := book.List(func(c Caravan) bool { return c.Account == "a" })
	if len(kept) != HistoryKeep || kept[0].Stars != 6 || len(book.List(func(c Caravan) bool { return c.Account == "b" })) != HistoryKeep {
		t.Fatalf("account a keeps %d ended caravans, the oldest with %d stars", len(kept), kept[0].Stars)
	}
}

func TestBookReadsTheLayoutBeforeWorkers(t *testing.T) {
	dir := t.TempDir()
	old := `{"version":1,"nextId":3,"caravans":[{"id":2,"division":"d","account":"a","owner":"O","from":1,"to":2,"stars":1,"state":"walking","startMs":5}]}`
	if err := os.WriteFile(filepath.Join(dir, BookFile), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	book, err := OpenBook(dir)
	if err != nil {
		t.Fatal(err)
	}
	if all := book.List(func(Caravan) bool { return true }); len(all) != 1 || all[0].Worker != 0 || all[0].State != StateWalking {
		t.Fatalf("the old book: %+v", all)
	}
}

func TestBookRefusesABrokenFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, BookFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenBook(dir); err == nil {
		t.Fatal("a broken book was read as an empty one")
	}
}

func TestRequestAndWindow(t *testing.T) {
	if request, ok := DecodeRequest([]byte{RequestSend, 3, 5, 2, 9, 0, 0, 0}); !ok ||
		request != (Request{Operation: RequestSend, Town: 3, Stars: 5, Variant: 2, Worker: 9}) {
		t.Fatalf("send: %+v %v", request, ok)
	}
	if request, ok := DecodeRequest([]byte{RequestImprove, 7, 0, 0, 0, 3}); !ok || request.Worker != 7 || request.What != 3 {
		t.Fatalf("improve: %+v %v", request, ok)
	}
	if _, ok := DecodeRequest([]byte{RequestHire}); !ok {
		t.Fatal("hire was refused")
	}
	if request, ok := DecodeRequest([]byte{RequestOpen, 0x04, 0x03, 0x02, 0x01}); !ok || request.Board != 0x01020304 {
		t.Fatalf("open: %+v %v", request, ok)
	}
	if marks := string(EncodeMarks(nil)); marks != `{"version":1,"caravans":[]}` {
		t.Fatalf("no marks: %s", marks)
	}
	for _, body := range [][]byte{nil, {RequestSend, 3, 5}, {RequestHire, 3}, {RequestRefresh, 0}, {RequestOpen, 1, 2}, {RequestImprove, 7, 0, 0, 0, 5}, {9}} {
		if _, ok := DecodeRequest(body); ok {
			t.Errorf("%v was read as a request", body)
		}
	}
	body := string(Window{Town: "West"}.Encode())
	if !strings.Contains(body, `"routes":[]`) || !strings.Contains(body, `"workers":[]`) || !strings.Contains(body, `"history":[]`) ||
		!strings.Contains(body, `"hire":null`) || !strings.Contains(body, `"version":2`) {
		t.Fatalf("window body %s", body)
	}
	if ShownState(StatePaying) != "arrived" || ShownState(StateQueued) != "queued" {
		t.Fatal("shown states")
	}
}
