/*
===========================================================================

suit.go - the rules of suit levels and of the wheel

Port-only, not native (SRO_SR_CLASSIC_EMPIRE_SUIT). At an Empire board a
player raises levels on his job suit and spins the wheel for random
bonuses on it. This file owns the rules the tables give: what a level
costs in gold, what it costs in Empire coins, from which level it can
fail and how often, and what the wheel can roll. The item itself and the
payment belong to the adapter (action/empire_suit.go); what a level is
worth in a fight belongs to combat (combat/suitlevels.go).

Coins: a level up to the shard's gold line
(SETTING suit_gold_line) costs gold alone; a level above it costs the
coins of its SUITCOINS step too (1 to 25 one coin, 26 to 50 two, and so
on). The shard starts with a low line and raises it in steps, so a late
player catches up on gold alone, while a level beyond the line, where
the most active players stand, always costs coins an account earns only
a few of a day. A stat's own top as the line makes every level gold
only.

A level's price grows by a fixed share per level, so one row describes
hundreds of levels. A failed attempt costs its price and leaves the level
where it was: nothing a player has built is ever taken away.

===========================================================================
*/

package empire

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// EnvSuit names the setting: "on" lets the boards raise suit levels and
// spin the wheel.
const EnvSuit = "SRO_SR_CLASSIC_EMPIRE_SUIT"

// The rows of the suit rules.
const (
	rowSuit      = "SUIT"
	rowSuitCoins = "SUITCOINS"
	rowWheel     = "WHEEL"
	rowWheelSpin = "WHEELSPIN"
)

// The bounds of the suit rows.
const (
	maxSuitLevel     = 100_000
	maxSuitGrowth    = 1000
	maxWheelSlots    = 6
	maxWheelValue    = 1_000_000
	maxWheelWeight   = 1_000_000
	suitGrowthBase   = 1000
	suitPercentWhole = 100
)

/*
================
SuitEnabledFromEnv

"" and "off" keep the game without suit levels (false); "on" runs them.
================
*/
func SuitEnabledFromEnv() (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvSuit))) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvSuit, os.Getenv(EnvSuit))
}

/*
================
SuitStat

One value a suit can be levelled in. Option is the magicoption.txt row
that stores the level on the item. A level's gold price starts at Cost
and grows by Growth tenths of a percent with every level held; its
Empire coins are the table's (Table.SuitCoinPrice). From level FailFrom
on an attempt fails FailPercent times in a hundred. Town and
Units name trade goods the level uses up: with the town markets on they
are bought from that town's market at its price, and its stock falls.
================
*/
type SuitStat struct {
	Key         string
	Name        string
	Option      string
	Max         int
	Cost        int64
	Growth      int
	FailFrom    int
	FailPercent int
	Town        int
	Units       int
	// townKey is Town as the row wrote it, until the towns are known.
	townKey string
}

/*
================
SuitStat.Unit

What the stat is counted in: "%" for the two reinforcement stats, "" for
points.
================
*/
func (s SuitStat) Unit() string {
	if strings.HasSuffix(s.Key, "_REINFORCE") {
		return "%"
	}
	return ""
}

// suitStatNames are the keys a SUIT row may use and what the window
// calls them.
var suitStatNames = map[string]string{
	"PHY_DEF":       "Phy. defence power",
	"MAG_DEF":       "Mag. defence power",
	"PARRY":         "Parry ratio",
	"PHY_REINFORCE": "Phy. reinforce",
	"MAG_REINFORCE": "Mag. reinforce",
}

/*
================
SuitStat.Price

The gold a level costs for a suit that holds that many: Cost grown by
Growth tenths of a percent per level held, never past the largest price.
================
*/
func (s SuitStat) Price(held int) int64 {
	price := s.Cost
	for range held {
		price += price * int64(s.Growth) / suitGrowthBase
		if price >= maxGold {
			return maxGold
		}
	}
	return price
}

/*
================
SuitCoinStep

From level From on, up to the next step, a suit level above the gold
line costs Coins Empire coins.
================
*/
type SuitCoinStep struct {
	From  int
	Coins int
}

/*
================
Table.SuitCoinPrice

The Empire coins the level after held costs: none up to the gold line,
above it the coins of the last step that starts at or below the level.
================
*/
func (t *Table) SuitCoinPrice(held int) int {
	level := held + 1
	if level <= t.Settings.SuitGoldLine {
		return 0
	}
	coins := 0
	for _, step := range t.SuitCoins {
		if step.From > level {
			break
		}
		coins = step.Coins
	}
	return coins
}

/*
================
SuitStat.FailChance

How many attempts in a hundred fail for the level after held.
================
*/
func (s SuitStat) FailChance(held int) int {
	if s.FailPercent == 0 || held+1 < s.FailFrom {
		return 0
	}
	return s.FailPercent
}

/*
================
SuitStat.Fails

Whether an attempt at the level after held fails on that roll.
================
*/
func (s SuitStat) Fails(held int, roll uint32) bool {
	return int(roll%suitPercentWhole) < s.FailChance(held)
}

/*
================
WheelOption

One bonus the wheel can roll: a magicoption.txt row, the range its value
is rolled in, and its weight among the others.
================
*/
type WheelOption struct {
	Option string
	Min    int
	Max    int
	Weight int
	// Label is what a player reads for the bonus ("Movement speed") and
	// Unit what its value is counted in: "" for points, "%" for percent.
	Label string
	Unit  string
}

/*
================
WheelPrice

What one turn of the wheel costs.
================
*/
type WheelPrice struct {
	Cost  int64
	Coins int
}

/*
================
WheelRule

The wheel: how many bonuses a suit can carry, and the price of each of
its three turns. Add puts one more bonus on the suit, Refresh rolls the
values of the bonuses it carries anew and keeps what they are, Reroll
replaces them all by as many new ones.
================
*/
type WheelRule struct {
	Slots   int
	Add     WheelPrice
	Refresh WheelPrice
	Reroll  WheelPrice
}

/*
================
WheelRoll

One rolled bonus.
================
*/
type WheelRoll struct {
	Option string
	Value  int
}

/*
================
Table.compileSuit

1 SUIT stat option max cost growth fail-from fail-percent town units.
town is a town's key, or - for a level that uses up no goods.
================
*/
func (t *Table) compileSuit(cols []string) error {
	if len(cols) < 11 {
		return fmt.Errorf("a suit stat needs a key, an option, a top level, a price, a growth, " +
			"a fail chance from a level, a town and its units")
	}
	key := strings.ToUpper(cols[2])
	name, known := suitStatNames[key]
	if !known {
		return fmt.Errorf("%q is no suit stat (PHY_DEF, MAG_DEF, PARRY, PHY_REINFORCE, MAG_REINFORCE)", cols[2])
	}
	for _, stat := range t.Suit {
		if stat.Key == key {
			return fmt.Errorf("the suit stat %s has a row already", key)
		}
	}
	if cols[3] == "" {
		return fmt.Errorf("the suit stat %s names no option", key)
	}
	var figures [6]int64
	limits := [6][2]int64{{1, maxSuitLevel}, {0, maxGold}, {0, maxSuitGrowth}, {0, maxSuitLevel}, {0, suitPercentWhole},
		{0, maxMarketUnits}}
	names := [6]string{"top level", "price", "growth", "level for failing", "fail chance", "number of units"}
	at := [6]int{4, 5, 6, 7, 8, 10}
	for i := range figures {
		value, err := strconv.ParseInt(cols[at[i]], 10, 64)
		if err != nil || value < limits[i][0] || value > limits[i][1] {
			return fmt.Errorf("%q is not a %s from %d to %d", cols[at[i]], names[i], limits[i][0], limits[i][1])
		}
		figures[i] = value
	}
	stat := SuitStat{Key: key, Name: name, Option: cols[3], Max: int(figures[0]), Cost: figures[1], Growth: int(figures[2]),
		FailFrom: int(figures[3]), FailPercent: int(figures[4]), Units: int(figures[5])}
	if cols[9] != "-" && cols[9] != "" {
		stat.townKey = strings.ToUpper(cols[9])
	}
	if (stat.townKey == "") != (stat.Units == 0) {
		return fmt.Errorf("the suit stat %s names a town without units or units without a town", key)
	}
	t.Suit = append(t.Suit, stat)
	return nil
}

/*
================
Table.compileSuitCoins

1 SUITCOINS from coins: from level from on a level above the gold line
costs that many Empire coins. The steps stand in rising level order.
================
*/
func (t *Table) compileSuitCoins(cols []string) error {
	if len(cols) < 4 {
		return fmt.Errorf("a coin step needs a level and a price in coins")
	}
	from, err := strconv.Atoi(cols[2])
	if err != nil || from < 1 || from > maxSuitLevel {
		return fmt.Errorf("%q is not a level from 1 to %d", cols[2], maxSuitLevel)
	}
	coins, err := strconv.Atoi(cols[3])
	if err != nil || coins < 0 || coins > maxCoins {
		return fmt.Errorf("%q is not a price in coins from 0 to %d", cols[3], maxCoins)
	}
	if n := len(t.SuitCoins); n > 0 && t.SuitCoins[n-1].From >= from {
		return fmt.Errorf("the coin step from level %d does not come after the one from level %d", from, t.SuitCoins[n-1].From)
	}
	t.SuitCoins = append(t.SuitCoins, SuitCoinStep{From: from, Coins: coins})
	return nil
}

/*
================
Table.compileWheel

1 WHEEL option min max weight label unit. unit is % or - .
================
*/
func (t *Table) compileWheel(cols []string) error {
	if len(cols) < 8 || cols[2] == "" || cols[6] == "" {
		return fmt.Errorf("a wheel bonus needs an option, a smallest and a largest value, a weight, a label and a unit")
	}
	unit := ""
	switch cols[7] {
	case "%":
		unit = "%"
	case "-", "":
	default:
		return fmt.Errorf("%q is no unit of a wheel bonus (%% or -)", cols[7])
	}
	for _, option := range t.Wheel {
		if option.Option == cols[2] {
			return fmt.Errorf("the wheel bonus %s has a row already", cols[2])
		}
	}
	low, err := strconv.Atoi(cols[3])
	if err != nil || low < 1 || low > maxWheelValue {
		return fmt.Errorf("%q is not a smallest value", cols[3])
	}
	high, err := strconv.Atoi(cols[4])
	if err != nil || high < low || high > maxWheelValue {
		return fmt.Errorf("%q is not a largest value from %d on", cols[4], low)
	}
	weight, err := strconv.Atoi(cols[5])
	if err != nil || weight < 1 || weight > maxWheelWeight {
		return fmt.Errorf("%q is not a weight", cols[5])
	}
	t.Wheel = append(t.Wheel, WheelOption{Option: cols[2], Min: low, Max: high, Weight: weight, Label: cols[6], Unit: unit})
	return nil
}

/*
================
Table.compileWheelSpin

1 WHEELSPIN slots add-price add-coins refresh-price refresh-coins
reroll-price reroll-coins.
================
*/
func (t *Table) compileWheelSpin(cols []string) error {
	if len(cols) < 9 {
		return fmt.Errorf("the wheel needs a number of bonuses and a price in gold and in coins for adding, refreshing and rerolling")
	}
	if t.WheelSpin.Slots != 0 {
		return fmt.Errorf("the wheel has a row already")
	}
	slots, err := strconv.Atoi(cols[2])
	if err != nil || slots < 1 || slots > maxWheelSlots {
		return fmt.Errorf("%q is not a number of bonuses from 1 to %d", cols[2], maxWheelSlots)
	}
	var prices [3]WheelPrice
	for i := range prices {
		cost, err := strconv.ParseInt(cols[3+2*i], 10, 64)
		if err != nil || cost < 0 || cost > maxGold {
			return fmt.Errorf("%q is not a price", cols[3+2*i])
		}
		coins, err := strconv.Atoi(cols[4+2*i])
		if err != nil || coins < 0 || coins > maxCoins {
			return fmt.Errorf("%q is not a price in coins", cols[4+2*i])
		}
		prices[i] = WheelPrice{Cost: cost, Coins: coins}
	}
	t.WheelSpin = WheelRule{Slots: slots, Add: prices[0], Refresh: prices[1], Reroll: prices[2]}
	return nil
}

/*
================
Table.checkSuit

Once every row is read: a suit stat's town must be a town, and a wheel
needs both its bonuses and its spin, with enough bonuses to fill a spin.
================
*/
func (t *Table) checkSuit() error {
	for i := range t.Suit {
		stat := &t.Suit[i]
		if stat.townKey == "" {
			continue
		}
		town, known := t.townByKey(stat.townKey)
		if !known {
			return fmt.Errorf("the suit stat %s uses goods of %s, which is no town", stat.Key, stat.townKey)
		}
		stat.Town = town.ID
	}
	if (len(t.Wheel) == 0) != (t.WheelSpin.Slots == 0) {
		return fmt.Errorf("the wheel needs both %s rows and one %s row", rowWheel, rowWheelSpin)
	}
	if len(t.Wheel) < t.WheelSpin.Slots {
		return fmt.Errorf("a suit carries %d bonuses but the wheel has only %d", t.WheelSpin.Slots, len(t.Wheel))
	}
	return nil
}

/*
================
Table.SuitStat

The suit stat of that position in the table, as a request names it.
================
*/
func (t *Table) SuitStat(index int) (SuitStat, bool) {
	if index < 0 || index >= len(t.Suit) {
		return SuitStat{}, false
	}
	return t.Suit[index], true
}

/*
================
Table.Roll

Rolls that many different bonuses the suit does not carry yet: each
picked by its weight among those left, each with a value from its range.
taken names the bonuses already on the suit. roll gives the random
numbers.
================
*/
func (t *Table) Roll(count int, taken map[string]bool, roll func() uint32) []WheelRoll {
	var left []WheelOption
	for _, option := range t.Wheel {
		if !taken[option.Option] {
			left = append(left, option)
		}
	}
	rolls := make([]WheelRoll, 0, count)
	for len(rolls) < count && len(left) > 0 {
		total := 0
		for _, option := range left {
			total += option.Weight
		}
		pick, at := int(roll()%uint32(total)), 0
		for pick >= left[at].Weight {
			pick -= left[at].Weight
			at++
		}
		option := left[at]
		left = append(left[:at], left[at+1:]...)
		rolls = append(rolls, WheelRoll{Option: option.Option, Value: option.value(roll)})
	}
	return rolls
}

/*
================
Table.RollValue

A new value for a bonus the suit carries, from its range; false for a
bonus the wheel does not know.
================
*/
func (t *Table) RollValue(name string, roll func() uint32) (int, bool) {
	for _, option := range t.Wheel {
		if option.Option == name {
			return option.value(roll), true
		}
	}
	return 0, false
}

// value draws a value evenly from the option's range.
func (o WheelOption) value(roll func() uint32) int {
	return o.Min + int(roll()%uint32(o.Max-o.Min+1))
}

/*
================
Table.townByKey
================
*/
func (t *Table) townByKey(key string) (Town, bool) {
	for _, town := range t.Towns {
		if town.Key == key {
			return town, true
		}
	}
	return Town{}, false
}
