/*
===========================================================================

suit_test.go - the rules of suit levels and of the wheel

===========================================================================
*/

package empire

import (
	"strings"
	"testing"
)

// The fixture's suit rows: physical defence costs 1000 gold and a tenth
// more with every level, a 40 % risk from level 4, and uses up 5 units of
// West's goods; HP has no extras. Above the gold line (level 1, testRows)
// a level costs one coin, from level 3 on two.
var suitTestRows = []string{
	"1|SUIT|PHY_DEF|MATTR_TEST_PD|5|1000|100|4|40|WEST|5",
	"1|SUIT|PHY_REINFORCE|MATTR_TEST_PE|100|500|0|0|0|-|0",
	"1|WHEEL|MATTR_STR|1|3|10|Str|-",
	"1|WHEEL|MATTR_INT|1|3|10|Int|-",
	"1|WHEEL|MATTR_HP|50|150|30|HP|-",
	"1|WHEELSPIN|2|20000|1|5000|0|9000|2",
	"1|SUITCOINS|1|1",
	"1|SUITCOINS|3|2",
}

func suitTestTable(t *testing.T) *Table {
	t.Helper()
	table, err := Compile(split(append(append([]string{}, testRows...), suitTestRows...)), split(testRouteRows))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestSuitLevelPricesGrowAndRiskStartsAtItsLevel(t *testing.T) {
	table := suitTestTable(t)
	stat, known := table.SuitStat(0)
	if !known || stat.Key != "PHY_DEF" || stat.Name != "Phy. defence power" || stat.Town != 1 || stat.Units != 5 {
		t.Fatalf("the first stat: %+v", stat)
	}
	for held, want := range []int64{1000, 1100, 1210, 1331} {
		if got := stat.Price(held); got != want {
			t.Errorf("level %d costs %d, want %d", held+1, got, want)
		}
	}
	// Level 3 is the last without risk.
	if stat.FailChance(2) != 0 || stat.FailChance(3) != 40 {
		t.Fatalf("risk %d/%d", stat.FailChance(2), stat.FailChance(3))
	}
	if stat.Fails(2, 0) || !stat.Fails(3, 39) || stat.Fails(3, 40) || !stat.Fails(3, 139) {
		t.Fatal("the fail roll is read wrongly")
	}
	plain, _ := table.SuitStat(1)
	if plain.Price(50) != 500 || plain.Fails(99, 0) || plain.Town != 0 {
		t.Fatalf("the plain stat: %+v", plain)
	}
	if _, known := table.SuitStat(2); known {
		t.Fatal("a stat beyond the table")
	}
}

func TestSuitCoinsStartAboveTheGoldLineAndFollowTheirSteps(t *testing.T) {
	table := suitTestTable(t)
	// The line stands at 1: level 1 is gold only, 2 one coin, 3 to 5 two.
	for held, want := range []int{0, 1, 2, 2, 2} {
		if got := table.SuitCoinPrice(held); got != want {
			t.Errorf("level %d costs %d coins, want %d", held+1, got, want)
		}
	}
	// Raised to 3, levels 1 to 3 are gold only; at the top all are.
	table.Settings.SuitGoldLine = 3
	for held, want := range []int{0, 0, 0, 2, 2} {
		if got := table.SuitCoinPrice(held); got != want {
			t.Errorf("line 3: level %d costs %d coins, want %d", held+1, got, want)
		}
	}
	table.Settings.SuitGoldLine = 5
	if table.SuitCoinPrice(4) != 0 {
		t.Fatal("the top as the line still asks for coins")
	}
	// Without steps no level costs coins.
	table.SuitCoins, table.Settings.SuitGoldLine = nil, 0
	if table.SuitCoinPrice(0) != 0 || table.SuitCoinPrice(99) != 0 {
		t.Fatal("coins without a step")
	}
}

func TestWheelRollsDifferentBonusesTheSuitDoesNotCarryAndValuesInTheirRanges(t *testing.T) {
	table := suitTestTable(t)
	if rule := table.WheelSpin; rule.Slots != 2 || rule.Add != (WheelPrice{Cost: 20000, Coins: 1}) ||
		rule.Refresh != (WheelPrice{Cost: 5000}) || rule.Reroll != (WheelPrice{Cost: 9000, Coins: 2}) {
		t.Fatalf("the wheel's prices: %+v", rule)
	}
	dice := func(rolls ...uint32) func() uint32 {
		next := 0
		return func() uint32 { next++; return rolls[next-1] }
	}
	// Two of all three: pick 10 of 50 is INT (weights 10, 10, 30), value
	// roll 2 gives 1+2; then of 40 left, 39 picks HP, value roll 100 gives
	// 50+100.
	got := table.Roll(2, nil, dice(10, 2, 39, 100))
	if len(got) != 2 || got[0] != (WheelRoll{Option: "MATTR_INT", Value: 3}) || got[1] != (WheelRoll{Option: "MATTR_HP", Value: 150}) {
		t.Fatalf("two of three: %+v", got)
	}
	// One more for a suit that carries INT and HP: only STR is left.
	if one := table.Roll(1, map[string]bool{"MATTR_INT": true, "MATTR_HP": true}, dice(7, 1)); len(one) != 1 || one[0] != (WheelRoll{Option: "MATTR_STR", Value: 2}) {
		t.Fatalf("the one left: %+v", one)
	}
	if none := table.Roll(1, map[string]bool{"MATTR_INT": true, "MATTR_HP": true, "MATTR_STR": true}, dice()); len(none) != 0 {
		t.Fatalf("a bonus for a suit that has them all: %+v", none)
	}
	// A new value for a carried bonus stays in its range.
	if value, known := table.RollValue("MATTR_HP", dice(100)); !known || value != 150 {
		t.Fatalf("a new HP value: %d %v", value, known)
	}
	if _, known := table.RollValue("MATTR_LUCK", dice()); known {
		t.Fatal("a value for a bonus the wheel does not know")
	}
	for seed := range uint32(200) {
		state := seed
		spin := table.Roll(2, nil, func() uint32 { state = state*1664525 + 1013904223; return state >> 8 })
		if len(spin) != 2 || spin[0].Option == spin[1].Option {
			t.Fatalf("seed %d: %+v", seed, spin)
		}
		for _, bonus := range spin {
			for _, option := range table.Wheel {
				if option.Option == bonus.Option && (bonus.Value < option.Min || bonus.Value > option.Max) {
					t.Fatalf("seed %d: %s rolled %d", seed, bonus.Option, bonus.Value)
				}
			}
		}
	}
}

func TestSuitRowsAreRefusedWhenTheyCannotWork(t *testing.T) {
	with := func(rows ...string) [][]string {
		return split(append(append([]string{}, testRows...), rows...))
	}
	cases := map[string][][]string{
		"is no suit stat":            with("1|SUIT|LUCK|MATTR_X|5|1000|100|0|0|-|0"),
		"has a row already":          with(suitTestRows[0], suitTestRows[0]),
		"which is no town":           with("1|SUIT|PHY_REINFORCE|MATTR_X|5|1000|100|0|0|NORTH|5"),
		"a town without units":       with("1|SUIT|PHY_REINFORCE|MATTR_X|5|1000|100|0|0|WEST|0"),
		"is not a fail chance":       with("1|SUIT|PHY_REINFORCE|MATTR_X|5|1000|100|1|101|-|0"),
		"does not come after":        with("1|SUITCOINS|5|1", "1|SUITCOINS|5|2"),
		"is not a level from 1":      with("1|SUITCOINS|0|1"),
		"is not a price in coins":    with("1|SUITCOINS|1|-1"),
		"needs both":                 with(suitTestRows[2]),
		"the wheel has only 1":       with(suitTestRows[2], suitTestRows[5]),
		"is not a largest value":     with("1|WHEEL|MATTR_STR|5|4|10|Str|-"),
		"is not a number of bonuses": with(suitTestRows[2], "1|WHEELSPIN|0|1|0|1|0|1|0"),
	}
	for want, rows := range cases {
		if _, err := Compile(rows, split(testRouteRows)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error with %q, got %v", want, err)
		}
	}
}

func TestSuitRequestsAreDecoded(t *testing.T) {
	if request, ok := DecodeRequest([]byte{RequestSuitLevel, 3}); !ok || request.What != 3 {
		t.Fatalf("a level request: %+v %v", request, ok)
	}
	for _, turn := range []uint8{RequestWheelAdd, RequestWheelRefresh, RequestWheelReroll} {
		if request, ok := DecodeRequest([]byte{turn}); !ok || request.Operation != turn {
			t.Fatalf("the wheel's turn %d", turn)
		}
	}
	if _, ok := DecodeRequest([]byte{RequestSuitLevel}); ok {
		t.Fatal("a level request without its stat")
	}
}
