/*
===========================================================================

empire_suit_test.go - suit levels and the wheel at the board

===========================================================================
*/

package action

import (
	"testing"

	"opensro.online/server/internal/game/combat"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// empireTestSuitFlags is the packed type word of a trader's job suit
// (3/1/7/1), and empireTestSuitSlot the bag slot it lies in.
const (
	empireTestSuitFlags uint16 = 3<<2 | 1<<5 | 7<<7 | 1<<11
	empireTestSuitSlot         = int64(inventory.EquipmentSlotEnd) + 2
)

// The fixture's suit rules: physical defence costs 1000 gold and a tenth
// more per level held, and fails 40 times in a hundred from level 3 on;
// with the gold line at 0 a level costs 2 coins from level 3 on (the
// one coin step); a suit carries two of the wheel's three bonuses: adding
// one costs 20,000 gold, refreshing 5,000, rerolling 9,000.
var empireTestSuitRows = []string{
	"1|SUIT|PHY_DEF|MATTR_TEST_PD|4|1000|100|3|40|-|0",
	"1|SUIT|PHY_REINFORCE|MATTR_TEST_PE|100|500|0|0|0|-|0",
	"1|SUITCOINS|3|2",
	"1|WHEEL|MATTR_STR|1|3|10|Str|-",
	"1|WHEEL|MATTR_INT|1|3|10|Int|-",
	"1|WHEEL|MATTR_HP|50|150|30|HP|-",
	"1|WHEELSPIN|2|20000|0|5000|0|9000|0",
}

func tagOf(code string) uint32 {
	var tag uint32
	for i := range len(code) {
		tag = tag<<8 | uint32(code[i])
	}
	return tag
}

/*
================
empireSuitFixture

The Empire's fixture with suit levels on and a trader's suit in the
owner's bag. rolls are the dice, in the order they are thrown.
================
*/
func empireSuitFixture(t *testing.T, owner *enterworld.Character, rolls ...uint32) *Runtime {
	t.Helper()
	owner.MissionInventory = append(owner.MissionInventory, enterworld.InventoryRow{Slot: empireTestSuitSlot, RefObjID: 9001,
		Codename: "ITEM_TEST_TRADER_SUIT", TypeFlags: empireTestSuitFlags, StackCount: 1})
	rt, _, _ := empireFixture(t, owner)
	t.Setenv(empire.EnvSuit, "on")
	rt.Alchemy = &alchemy.Catalog{Magic: map[uint16]alchemy.Magic{
		5:   {ID: 5, Name: "MATTR_INT", Tag: tagOf("int")},
		11:  {ID: 11, Name: "MATTR_STR", Tag: tagOf("str")},
		140: {ID: 140, Name: "MATTR_HP", Tag: tagOf("hp")},
		701: {ID: 701, Name: "MATTR_TEST_PD", Tag: tagOf(combat.SuitLevelPhysicalDefense), Params: [3]uint32{250}},
		704: {ID: 704, Name: "MATTR_TEST_PE", Tag: tagOf(combat.SuitLevelPhysicalReinforce), Params: [3]uint32{1000}},
	}}
	table, err := empire.Compile(empireTestSplit(append(append([]string{}, empireTestRows...), empireTestSuitRows...)), empireTestSplit(empireTestRoutes))
	if err != nil {
		t.Fatal(err)
	}
	rt.empire.table = table
	if rt.empire.suit, err = rt.openEmpireSuit(table); err != nil || rt.empire.suit == nil {
		t.Fatal("the suit rules were not bound:", err)
	}
	next := 0
	rt.AlchemyRoll = func() (uint32, error) {
		if next >= len(rolls) {
			t.Fatal("more dice were thrown than the test laid out")
		}
		next++
		return rolls[next-1], nil
	}
	return rt
}

func empireTestSuit(t *testing.T, c *enterworld.Character) inventory.Item {
	t.Helper()
	suit, carried := empireSuitInBag(c)
	if !carried {
		t.Fatal("the suit left the bag")
	}
	return suit
}

func TestEmpireSuitLevelsCostMoreEachTimeAndCanFailFromTheirLevel(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	// Levels 1 and 2 throw no dice. Level 3 throws them before anything
	// is taken, so the attempt without coins uses one up; then it fails on
	// 39 and holds on 40.
	rt := empireSuitFixture(t, owner, 0, 39, 40)
	level := func() (string, string, []wire.Frame) {
		unlock := rt.lockDivision(testDivision)
		defer unlock()
		town, _ := rt.empire.table.Town(1)
		return rt.empireAct(testDivision, owner, town, empire.Request{Operation: empire.RequestSuitLevel, What: 0})
	}
	for want := 1; want <= 2; want++ {
		message, tone, frames := level()
		if tone != empire.ToneGood || len(frames) != 2 || frames[0].Opcode != OpEmpireItem || frames[0].Payload[0] != uint8(empireTestSuitSlot) {
			t.Fatalf("level %d: %q, %d frames", want, message, len(frames))
		}
		if held, _ := empireOptionValue(empireTestSuit(t, owner), 701); held != want {
			t.Fatalf("the suit holds level %d, want %d", held, want)
		}
	}
	if spent := empireTestGold - *owner.Gold; spent != 1000+1100 {
		t.Fatalf("two levels cost %d", spent)
	}
	// Level 3 costs 2 Empire coins as well: without them nothing is taken.
	if message, tone, _ := level(); tone != empire.ToneBad || message != "You need 2 Empire coins for this. You have 0." || empireTestGold-*owner.Gold != 2100 {
		t.Fatalf("level 3 without coins: %q", message)
	}
	key := empire.CoinKey(testDivision, owner.AccountID)
	rt.empire.coins.Refund(key, 4, rt.Now().UnixMilli())
	// The first attempt fails: gold and coins are gone, the level stays.
	if message, tone, frames := level(); tone != empire.ToneBad || message != "The attempt failed. Phy. defence power stays at level 2." || len(frames) != 1 {
		t.Fatalf("the failed attempt: %q, %d frames", message, len(frames))
	}
	if held, _ := empireOptionValue(empireTestSuit(t, owner), 701); held != 2 || empireTestGold-*owner.Gold != 2100+1210 {
		t.Fatalf("after the failure: level %d, spent %d", held, empireTestGold-*owner.Gold)
	}
	if message, tone, _ := level(); tone != empire.ToneGood || message != "Phy. defence power is now level 3." {
		t.Fatalf("the second attempt: %q", message)
	}
	if purse := rt.empire.coins.Purse(key, rt.Now().UnixMilli()); purse.Balance != 0 {
		t.Fatalf("two attempts left %d coins", purse.Balance)
	}
	window := rt.empireWindowSuit(owner)
	if window.Item != "ITEM_TEST_TRADER_SUIT" || window.Stats[0].Level != 3 || window.Stats[0].NextCost != 1331 || window.Stats[0].NextCoins != 2 ||
		window.Stats[0].FailPercent != 40 || window.Stats[0].Amount != 250 || window.Stats[1].Level != 0 || window.Stats[1].NextCost != 500 {
		t.Fatalf("the window: %+v", window.Stats)
	}
}

func TestEmpireSuitNeedsTheSuitInTheBagAndStopsAtTheTop(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt := empireSuitFixture(t, owner)
	act := func(request empire.Request) (string, string) { return empireTestAct(rt, owner, request) }
	// HP has 100 levels at a flat 500: two are bought, then the row is
	// cut to those two.
	act(empire.Request{Operation: empire.RequestSuitLevel, What: 1})
	act(empire.Request{Operation: empire.RequestSuitLevel, What: 1})
	rt.empire.table.Suit[1].Max = 2
	if message, tone := act(empire.Request{Operation: empire.RequestSuitLevel, What: 1}); tone != empire.ToneBad || message != "Phy. reinforce is at its highest level." {
		t.Fatalf("a level past the top: %q", message)
	}
	before := *owner.Gold
	// The suit is put on: the board finds none to work on.
	for at := range owner.MissionInventory {
		if owner.MissionInventory[at].Slot == empireTestSuitSlot {
			owner.MissionInventory[at].Slot = enterworld.JobSuitSlot
		}
	}
	for _, request := range []empire.Request{{Operation: empire.RequestSuitLevel, What: 0}, {Operation: empire.RequestWheelAdd}} {
		if message, tone := act(request); tone != empire.ToneBad || message != empireSuitNone || *owner.Gold != before {
			t.Fatalf("a worn suit: %q", message)
		}
	}
	if window := rt.empireWindowSuit(owner); window.Item != "" {
		t.Fatalf("the window names %q", window.Item)
	}
}

func TestEmpireWheelAddsRefreshesAndRerollsAndKeepsTheLevels(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	// Add: INT 3. Add: of STR and HP, 39 of 40 is HP, 150. Refresh: INT
	// 1, HP 60. Reroll: STR 1 and INT 2.
	rt := empireSuitFixture(t, owner, 10, 2, 39, 100, 0, 10, 0, 0, 0, 1)
	rt.Alchemy.Magic[224] = alchemy.Magic{ID: 224, Name: "MATTR_STR_3JOB", Tag: tagOf("strj")}
	// The suit comes with the strength it is authored with.
	for at := range owner.MissionInventory {
		if owner.MissionInventory[at].Slot == empireTestSuitSlot {
			owner.MissionInventory[at].MagicOptions = []uint64{1<<32 | 224}
		}
	}
	turn := func(operation uint8) (string, string) {
		return empireTestAct(rt, owner, empire.Request{Operation: operation})
	}
	want := func(pairs ...[2]int) {
		t.Helper()
		suit := empireTestSuit(t, owner)
		if len(suit.MagicOptions) != len(pairs) {
			t.Fatalf("the suit carries %d options: %v", len(suit.MagicOptions), suit.MagicOptions)
		}
		for _, pair := range pairs {
			if value, at := empireOptionValue(suit, uint16(pair[0])); at < 0 || value != pair[1] {
				t.Fatalf("option %d is %d, want %d", pair[0], value, pair[1])
			}
		}
	}
	empireTestAct(rt, owner, empire.Request{Operation: empire.RequestSuitLevel, What: 1})
	want([2]int{224, 1}, [2]int{704, 1})
	// Without a bonus there is nothing to refresh or reroll.
	before := *owner.Gold
	for _, operation := range []uint8{empire.RequestWheelRefresh, empire.RequestWheelReroll} {
		if message, tone := turn(operation); tone != empire.ToneBad || message != empireWheelEmpty || *owner.Gold != before {
			t.Fatalf("a turn on a suit without a bonus: %q", message)
		}
	}
	// The first bonus takes the authored strength off the suit.
	if message, tone := turn(empire.RequestWheelAdd); tone != empire.ToneGood || message != empireWheelAdded {
		t.Fatalf("the first bonus: %q", message)
	}
	want([2]int{704, 1}, [2]int{5, 3})
	turn(empire.RequestWheelAdd)
	want([2]int{704, 1}, [2]int{5, 3}, [2]int{140, 150})
	// The suit carries its two: a third is refused and costs nothing.
	before = *owner.Gold
	if message, tone := turn(empire.RequestWheelAdd); tone != empire.ToneBad || message != "Your suit carries all 2 bonuses. Refresh or reroll them." || *owner.Gold != before {
		t.Fatalf("a third bonus: %q", message)
	}
	// Refresh keeps what the bonuses are and rolls their values.
	if message, tone := turn(empire.RequestWheelRefresh); tone != empire.ToneGood || message != empireWheelRefreshed {
		t.Fatalf("the refresh: %q", message)
	}
	want([2]int{704, 1}, [2]int{5, 1}, [2]int{140, 60})
	// Reroll replaces both by two new ones.
	if message, tone := turn(empire.RequestWheelReroll); tone != empire.ToneGood || message != empireWheelRerolled {
		t.Fatalf("the reroll: %q", message)
	}
	want([2]int{704, 1}, [2]int{11, 1}, [2]int{5, 2})
	if spent := empireTestGold - *owner.Gold; spent != 500+2*20000+5000+9000 {
		t.Fatalf("a level, two bonuses, a refresh and a reroll cost %d", spent)
	}
	wheel := rt.empireWindowSuit(owner).Wheel
	if len(wheel.Now) != 2 || wheel.Now[0].Label != "Str" || wheel.Now[0].Value != 1 || wheel.Now[1].ID != 5 ||
		wheel.Add.Cost != 20000 || wheel.Refresh.Cost != 5000 || wheel.Reroll.Cost != 9000 {
		t.Fatalf("the window's wheel: %+v", wheel)
	}
}

func TestEmpireSuitIsOffWithoutItsSwitch(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, _, _ := empireFixture(t, owner)
	if rt.empire.suit != nil || rt.empireWindowSuit(owner) != nil {
		t.Fatal("the suit levels run without their switch")
	}
	before := *owner.Gold
	if message, _ := empireTestAct(rt, owner, empire.Request{Operation: empire.RequestSuitLevel, What: 0}); message != "" || *owner.Gold != before {
		t.Fatalf("a level without the switch: %q", message)
	}
}

func TestEmpireCoinsTakeFullStacksAndCountForTheEscortingHunter(t *testing.T) {
	trader := instanceWorldTestCharacter(11, "Trader")
	hunter := instanceWorldTestCharacter(12, "Hunter")
	guest := instanceWorldTestCharacter(13, "Guest")
	rt, _, pushed := empireFixture(t, trader, hunter, guest)
	hunter.MissionInventory = append(hunter.MissionInventory, enterworld.InventoryRow{Slot: enterworld.JobSuitSlot,
		TypeFlags: 3<<2 | 1<<5 | 7<<7 | 3<<11})
	balance := func(c *enterworld.Character) empire.Purse {
		return rt.empire.coins.Purse(empire.CoinKey(testDivision, c.AccountID), rt.Now().UnixMilli())
	}
	// The fixture's goods stack to 40 and a coin takes 2 full stacks. The
	// sale paid the trader, a hunter and a party member without a suit.
	stack := func(pieces uint16) inventory.Item {
		return inventory.Item{Codename: "GOODS_W", TypeFlags: 3<<2 | 3<<5 | 8<<7 | 1<<11, Quantity: pieces}
	}
	deal := empireDeal{payouts: []tradePayout{{character: trader}, {character: hunter}, {character: guest}}}
	// One full stack and a split one: one stack counted, no coin yet.
	deal.sold = []inventory.Item{stack(40), stack(39), stack(1)}
	rt.empireDealDone(testDivision, trader, simulation.NpcDef{}, deal, true)
	if got := balance(trader); got.Balance != 0 || got.Stacks != 1 {
		t.Fatalf("after one full stack: %+v", got)
	}
	// Three more: the trader and the hunter have 4 stacks, two coins each;
	// the day of two is full. The guest wears no hunter suit.
	deal.sold = []inventory.Item{stack(40), stack(40), stack(40)}
	rt.empireDealDone(testDivision, trader, simulation.NpcDef{}, deal, true)
	if got := balance(trader); got.Balance != 2 || got.Earned != 2 {
		t.Fatalf("the trader: %+v", got)
	}
	if got := balance(hunter); got.Balance != 2 {
		t.Fatalf("the escorting hunter: %+v", got)
	}
	if got := balance(guest); got.Balance != 0 || got.Stacks != 0 {
		t.Fatalf("the party member without a hunter suit: %+v", got)
	}
	if lines := worldBossLines(pushed[trader.Name]); len(lines) != 1 || lines[0] != "You earned an Empire coin (2 of 2 today). You have 2." {
		t.Fatalf("the trader was told %q", lines)
	}
	// A sale without profit counts nothing.
	other := instanceWorldTestCharacter(14, "Other")
	other.AccountID = "account-Other"
	rt.empireDealDone(testDivision, other, simulation.NpcDef{}, empireDeal{sold: []inventory.Item{stack(40), stack(40)}}, false)
	if got := balance(other); got.Stacks != 0 {
		t.Fatalf("a sale without profit: %+v", got)
	}
}

func TestEmpireCoinScrollGivesItsCoinsOnceAndIsSpent(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	owner.MissionInventory = append(owner.MissionInventory, enterworld.InventoryRow{Slot: empireTestSuitSlot, RefObjID: 9100,
		Codename: empire.CoinScrollItem, StackCount: 2})
	rt, _, _ := empireFixture(t, owner)
	ref := &enterworld.ItemRef{RefObjID: 9100, Codename: empire.CoinScrollItem}
	if admittedItemUseFamily(ref) != itemUseEmpireCoins {
		t.Fatal("the coin scroll is not admitted as itself")
	}
	row := len(owner.MissionInventory) - 1
	use := skillItemUse{division: testDivision, ref: ref, row: row, nowMs: rt.Now().UnixMilli()}
	var result OpResult
	// A request with a tail is no use of this scroll.
	if rt.useEmpireCoinScroll(use, owner, []byte{1}, &result) {
		t.Fatal("a malformed use was served")
	}
	if !rt.useEmpireCoinScroll(use, owner, nil, &result) {
		t.Fatalf("the scroll was refused: %+v", result)
	}
	key := empire.CoinKey(testDivision, owner.AccountID)
	purse := rt.empire.coins.Purse(key, rt.Now().UnixMilli())
	// Given, not earned: the day is as open as before.
	if purse.Balance != empire.CoinScrollCoins || purse.Earned != 0 {
		t.Fatalf("after one scroll: %+v", purse)
	}
	if left := owner.MissionInventory[row].StackCount; left != 1 {
		t.Fatalf("%d scrolls are left of 2", left)
	}
	// Without coins on the shard the scroll does nothing and stays.
	rt.empire.coins = nil
	if rt.useEmpireCoinScroll(use, owner, nil, &result) || owner.MissionInventory[row].StackCount != 1 {
		t.Fatal("the scroll was spent on a shard without coins")
	}
}

func TestEmpireWantedListNamesAThiefByHisAlias(t *testing.T) {
	thief := instanceWorldTestCharacter(21, "RealName")
	thief.Job.Alias = "Shadow"
	if empireWantedName(thief) != "Shadow" {
		t.Fatal("the wanted list gives the character's own name away")
	}
}

func TestEmpireWheelWindowListsWhatASpinCanBring(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt := empireSuitFixture(t, owner)
	pool := rt.empireWindowSuit(owner).Wheel.Pool
	// Weights 10, 10 and 30 of 50: chances in tenths of a percent.
	if len(pool) != 3 || pool[0] != (empire.WindowSuitRoll{ID: 11, Name: "MATTR_STR", Label: "Str", Min: 1, Max: 3, Chance: 200}) ||
		pool[2] != (empire.WindowSuitRoll{ID: 140, Name: "MATTR_HP", Label: "HP", Min: 50, Max: 150, Chance: 600}) {
		t.Fatalf("the pool: %+v", pool)
	}
}

func TestEmpireWorkerOnTheRoadCannotBeImproved(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, _, _ := empireFixture(t, owner)
	worker := empireTestWorker(rt, owner)
	if _, tone := empireTestHire(rt, owner, 2, 1); tone != empire.ToneGood {
		t.Fatal("the caravan did not leave")
	}
	before := *owner.Gold
	for _, what := range []int{empire.ImproveTransport, 1} {
		message, tone := empireTestAct(rt, owner, empire.Request{Operation: empire.RequestImprove, Worker: worker.ID, What: what})
		if tone != empire.ToneBad || message != "Worker 1 is on the road. It can be improved once its caravan has arrived." || *owner.Gold != before {
			t.Fatalf("an upgrade on the road: %q", message)
		}
	}
}
