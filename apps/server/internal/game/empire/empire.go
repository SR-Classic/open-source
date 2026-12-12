/*
===========================================================================

empire.go - the Empire: trader caravans a player hires at a town board

Port-only, not native (SRO_SR_CLASSIC_EMPIRE). At the Empire board of a
town a player pays a fee and the price of a load of that town's trade
goods, and a caravan carries the load to another town by itself, also
while its owner is offline. A caravan that arrives pays the goods' price
back with a profit. A caravan thieves kill on the road drops the goods as
ordinary trade loot and pays nothing: the fee and the goods are lost.

Robbing one's own caravan can never pay. A thief sells trade goods for
three quarters of the price they cost (commerce.ThiefGoodsValue), so the
robber gets back less than the owner paid for the goods alone, as with a
player's own transport, and the fee is gone on top.

A caravan is led by a worker. An account hires its workers one by one,
each dearer than the last, and a worker leads one caravan at a time. A
worker has a transport, which says what the caravan looks like, how fast
and strong it is and how large a load it carries, and three upgrades
that make it faster, more profitable, tougher and quicker to recover.
Transport and upgrades are bought with gold. An upgrade belongs to the
animal it was bought for: every transport has its own levels and prices,
and a worker that moves up to the next transport starts them anew.

Every number is the shard's own, read from two text tables:

	empiredata.txt       settings, loads per star, towns, routes, workers,
	                     transports and upgrades
	empireroutedata.txt  the waypoints of the stretches the routes take

Off is native: the tables are never read, no board stands in any town
and nothing is saved.

===========================================================================
*/

package empire

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Env names the setting: "on" runs the Empire.
const Env = "SRO_SR_CLASSIC_EMPIRE"

// TableFile holds the settings, the loads, the towns, the routes, the
// workers, the transports and the upgrades.
const TableFile = "empiredata.txt"

// RouteTableFile holds the waypoints of the stretches.
const RouteTableFile = "empireroutedata.txt"

// The kinds of row of TableFile, named in its second column.
const (
	rowSetting = "SETTING"
	rowStar    = "STAR"
	rowTown    = "TOWN"
	rowRoute   = "ROUTE"
	// The stage 2 rows: the price of an account's nth worker, a transport
	// a worker can lead, and one level of an upgrade.
	rowWorker = "WORKER"
	// rowField is the price of an account's nth field worker in one town.
	rowField     = "FIELD"
	rowTransport = "TRANSPORT"
	rowUpgrade   = "UPGRADE"
)

// The upgrades of a worker, as the tables and the window name them.
const (
	TrackSpeed  = "SPEED"
	TrackProfit = "PROFIT"
	TrackArmour = "ARMOUR"
	// TrackRecovery raises what a caravan recovers out of a fight. Its
	// levels are not percentages: each is the recovery of one step in
	// tenths of a percent of the caravan's hit points, in place of the
	// setting's (15 is 1.5 %).
	TrackRecovery = "RECOVERY"
)

// Tracks are the upgrades in the order the window shows them.
var Tracks = []string{TrackSpeed, TrackProfit, TrackArmour, TrackRecovery}

// permille is the base of a recovery figure.
const permille = 1000

// MaxWorkers bounds the workers of an account; the window's lists are
// sized by it.
const MaxWorkers = 8

// MaxTransports and MaxUpgradeLevels bound a worker's choices.
const (
	MaxTransports    = 8
	MaxUpgradeLevels = 10
)

// MaxVariants bounds the routes between two towns.
const MaxVariants = 4

// MaxStars is the largest load a caravan carries.
const MaxStars = 5

// MaxTowns bounds the towns of the table; the window's route byte and the
// client's list are sized by it.
const MaxTowns = 8

// percent is the base of every percentage of the tables.
const percent = 100

/*
================
Settings

The shard's numbers. Fee is paid per caravan and never returned. OnRoad
is how many caravans walk at once, the rest wait their turn. Sight is
how near a player must be, in world units, for a caravan to stand in the
world.
================
*/
type Settings struct {
	Fee      int64
	MinLevel int
	OnRoad   int
	Sight    float64
	// Recovery: a caravan that took no damage for RecoveryDelayMs gets
	// RecoveryPermille tenths of a percent of its hit points back every
	// RecoveryStepMs, walking or not, seen or not.
	RecoveryPermille int
	RecoveryStepMs   int64
	RecoveryDelayMs  int64
	// Field workers (field.go): what one grows in an hour, in pieces of
	// its town's goods; for how many hours its store takes the harvest
	// before it stands idle; and the share of the goods' normal price the
	// town pays its owner for what its market takes, in percent.
	FieldPerHour      int
	FieldStorageHours int
	// FieldIntervalMs is how often a field's grown goods reach its store.
	FieldIntervalMs int64
	FieldPayPercent int
	// FieldPayFloorPercent is what the town pays for a piece once its
	// stock stands at twice its normal level or above (market.go,
	// FieldPay): the pay slides there from FieldPayPercent.
	FieldPayFloorPercent int
	// MarketGlutPercent is how much cheaper a town sells its own goods at
	// twice its normal stock (market.go, MarketRule.Glut).
	MarketGlutPercent int
	// CoinsPerDay is how many Empire coins (coins.go) an account can earn
	// in a day; 0 runs the Empire without coins.
	CoinsPerDay int
	// CoinStacks is how many full stacks of trade goods a coin takes:
	// sold at a profit by a trader, sold as stolen goods by a thief, or
	// sold by the trader a hunter escorts. CoinBountyMin is the least
	// bounty whose collection earns a hunter a coin.
	CoinStacks    int
	CoinBountyMin int64
	// SuitGoldLine is the shard's gold line (suit.go, SuitCoinPrice): a
	// suit level up to it costs gold alone, a level above it Empire coins
	// too. The shard raises it in steps; at a stat's top every level is
	// gold only.
	SuitGoldLine int
}

/*
================
Transport

What a worker leads. Actor is the monster row the caravan stands as: its
hit points and run speed are the caravan's, before the worker's
upgrades. Icon is the item whose picture the window shows. Cost in gold
and Coins in Empire coins are paid to move a worker up to this
transport; MaxStars is the largest load it carries.
================
*/
type Transport struct {
	Tier     int
	Name     string
	Actor    string
	Icon     string
	Cost     int64
	Coins    int
	MaxStars int
}

/*
================
Upgrade

One level of an upgrade: what reaching it costs in gold and in Empire
coins, and the percentage it gives in all (not on top of the level
before).
================
*/
type Upgrade struct {
	Level   int
	Cost    int64
	Coins   int
	Percent int
}

/*
================
Cargo

What a caravan of that many stars carries: Units of the town's trade good,
and the profit a route of weight 100 pays, as a percentage of the goods'
price.
================
*/
type Cargo struct {
	Stars         int
	Units         int
	ProfitPercent int
}

/*
================
Town

A town with a board. Board is the board NPC's codename, Goods the trade
good its caravans carry.
================
*/
type Town struct {
	ID    int
	Key   string
	Name  string
	Board string
	Goods string
}

/*
================
Table

The compiled tables. Towns are in road order.
================
*/
type Table struct {
	Settings Settings
	Loads    []Cargo
	Towns    []Town
	// WorkerCosts[n] is the price of an account's worker number n+1.
	WorkerCosts []int64
	// FieldCosts[n] is the price of an account's field worker number n+1
	// in one town; empty when the shard sells no field workers.
	FieldCosts []int64
	// Transports are in tier order; a new worker leads the first.
	Transports []Transport
	// Upgrades holds, for every transport tier, the levels of its tracks
	// in level order: an upgrade belongs to the animal it was bought for.
	Upgrades map[int]map[string][]Upgrade
	// roads are the routes between two towns, by their numbers in table
	// order: at least one for every pair.
	roads map[[2]int][]road
	// Suit are the stats a job suit can be levelled in, Wheel the bonuses
	// the wheel rolls and WheelSpin what a spin does (suit.go). A table
	// without them has no suit levels or no wheel.
	Suit      []SuitStat
	Wheel     []WheelOption
	WheelSpin WheelRule
	// SuitCoins are the coin steps of suit levels above the gold line, in
	// level order (suit.go); none makes every level gold only.
	SuitCoins []SuitCoinStep
	// Markets are the towns' market rules (market.go), by town number;
	// marketRows holds them by town key until the towns are known.
	Markets    map[int]MarketRule
	marketRows map[string]MarketRule
}

/*
================
ParseEnabled

"" and "off" keep the native game (false); "on" runs the Empire. A
malformed value is an error so a typo never ships the other rule silently.
================
*/
func ParseEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", Env, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(Env))
}

/*
================
FromEnv

The shard's Empire: nil while the setting is off. read decodes one text
table.
================
*/
func FromEnv(dir string, read func(path string) [][]string) (*Table, error) {
	on, err := EnabledFromEnv()
	if err != nil || !on {
		return nil, err
	}
	return Load(dir, read)
}

/*
================
Load

Reads both tables. The Empire without them has nothing to offer, so a
missing file is an error.
================
*/
func Load(dir string, read func(path string) [][]string) (*Table, error) {
	for _, file := range []string{TableFile, RouteTableFile} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			return nil, fmt.Errorf("empire: %s is on but %s is missing: %w", Env, file, err)
		}
	}
	return Compile(read(filepath.Join(dir, TableFile)), read(filepath.Join(dir, RouteTableFile)))
}

/*
================
Compile

The rows in service of both tables. A row that cannot be read, a town or
load named twice, two towns without a route or a route whose stretches
have no waypoints is an error that names the row or the gap.
================
*/
func Compile(rows, routeRows [][]string) (*Table, error) {
	table := &Table{Upgrades: map[int]map[string][]Upgrade{}, roads: map[[2]int][]road{}}
	settings := map[string]string{}
	defs := map[[2]string][]roadDef{}
	for _, cols := range rows {
		if len(cols) < 2 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		row := strings.Join(cols, " ")
		var err error
		switch strings.ToUpper(cols[1]) {
		case rowSetting:
			err = compileSetting(settings, cols)
		case rowStar:
			err = table.compileLoad(cols)
		case rowTown:
			err = table.compileTown(cols)
		case rowRoute:
			err = compileRoadDef(defs, cols)
		case rowWorker:
			err = table.compileWorker(cols)
		case rowField:
			err = table.compileField(cols)
		case rowTransport:
			err = table.compileTransport(cols)
		case rowUpgrade:
			err = table.compileUpgrade(cols)
		case rowMarket:
			err = table.compileMarket(cols)
		case rowSuit:
			err = table.compileSuit(cols)
		case rowWheel:
			err = table.compileWheel(cols)
		case rowWheelSpin:
			err = table.compileWheelSpin(cols)
		case rowSuitCoins:
			err = table.compileSuitCoins(cols)
		default:
			err = fmt.Errorf("%q is no kind of row (%s, %s, %s, %s, %s, %s, %s)", cols[1], rowSetting, rowStar, rowTown, rowRoute,
				rowWorker, rowTransport, rowUpgrade+", "+rowMarket)
		}
		if err != nil {
			return nil, fmt.Errorf("empire: %s row %q: %w", TableFile, row, err)
		}
	}
	if err := table.Settings.compile(settings); err != nil {
		return nil, fmt.Errorf("empire: %s: %w", TableFile, err)
	}
	if len(table.Loads) == 0 {
		return nil, fmt.Errorf("empire: %s names no %s row", TableFile, rowStar)
	}
	if len(table.Towns) < 2 {
		return nil, fmt.Errorf("empire: %s names fewer than two towns", TableFile)
	}
	if len(table.WorkerCosts) == 0 {
		return nil, fmt.Errorf("empire: %s names no %s row", TableFile, rowWorker)
	}
	table.Markets = map[int]MarketRule{}
	for _, town := range table.Towns {
		if rule, ruled := table.marketRows[town.Key]; ruled {
			rule.Glut = table.Settings.MarketGlutPercent
			table.Markets[town.ID] = rule
			delete(table.marketRows, town.Key)
		}
	}
	for key := range table.marketRows {
		return nil, fmt.Errorf("empire: %s has a %s row for %s, which is no town", TableFile, rowMarket, key)
	}
	if err := table.checkSuit(); err != nil {
		return nil, fmt.Errorf("empire: %s: %w", TableFile, err)
	}
	if len(table.Transports) == 0 {
		return nil, fmt.Errorf("empire: %s names no %s row", TableFile, rowTransport)
	}
	for tier := range table.Upgrades {
		if _, known := table.Transport(tier); !known {
			return nil, fmt.Errorf("empire: %s has %s rows for tier %d, which is no transport", TableFile, rowUpgrade, tier)
		}
	}
	chains, err := compileStretches(routeRows)
	if err != nil {
		return nil, err
	}
	for i, from := range table.Towns {
		for _, to := range table.Towns[i+1:] {
			routes := defs[[2]string{from.Key, to.Key}]
			if len(routes) == 0 {
				return nil, fmt.Errorf("empire: %s has no %s row from %s to %s", TableFile, rowRoute, from.Key, to.Key)
			}
			for number, def := range routes {
				built, err := newRoad(def, chains)
				if err != nil {
					return nil, fmt.Errorf("empire: route %d from %s to %s: %w", number+1, from.Key, to.Key, err)
				}
				table.roads[[2]int{from.ID, to.ID}] = append(table.roads[[2]int{from.ID, to.ID}], built)
			}
			delete(defs, [2]string{from.Key, to.Key})
		}
	}
	for key := range defs {
		return nil, fmt.Errorf("empire: %s has a %s row from %s to %s, which are not two towns in road order", TableFile, rowRoute, key[0], key[1])
	}
	return table, nil
}

/*
================
compileSetting

1 SETTING name value: kept as text until every row is read.
================
*/
func compileSetting(settings map[string]string, cols []string) error {
	if len(cols) < 4 {
		return fmt.Errorf("a setting needs a name and a value")
	}
	name := strings.ToLower(cols[2])
	if _, twice := settings[name]; twice {
		return fmt.Errorf("setting %q has a row already", name)
	}
	settings[name] = cols[3]
	return nil
}

/*
================
Settings.compile

Every setting must be named: a forgotten one must not run as zero.
================
*/
func (s *Settings) compile(settings map[string]string) error {
	whole := func(name string, least, most int64) (int64, error) {
		text, named := settings[name]
		if !named {
			return 0, fmt.Errorf("setting %q is missing", name)
		}
		value, err := strconv.ParseInt(text, 10, 64)
		if err != nil || value < least || value > most {
			return 0, fmt.Errorf("setting %q: %q is not a whole number from %d to %d", name, text, least, most)
		}
		delete(settings, name)
		return value, nil
	}
	var err error
	var value int64
	if s.Fee, err = whole("fee", 0, maxGold); err != nil {
		return err
	}
	if value, err = whole("min_level", 1, 255); err != nil {
		return err
	}
	s.MinLevel = int(value)
	if value, err = whole("caravans_on_road", 1, 500); err != nil {
		return err
	}
	s.OnRoad = int(value)
	if value, err = whole("sight", 200, 5000); err != nil {
		return err
	}
	s.Sight = float64(value)
	if value, err = whole("recovery_permille", 0, permille); err != nil {
		return err
	}
	s.RecoveryPermille = int(value)
	if value, err = whole("recovery_step_seconds", 1, 3600); err != nil {
		return err
	}
	s.RecoveryStepMs = value * millisecond
	if value, err = whole("recovery_delay_seconds", 0, 3600); err != nil {
		return err
	}
	s.RecoveryDelayMs = value * millisecond
	if value, err = whole("field_units_per_hour", 1, maxUnits); err != nil {
		return err
	}
	s.FieldPerHour = int(value)
	if value, err = whole("field_storage_hours", 1, 720); err != nil {
		return err
	}
	s.FieldStorageHours = int(value)
	if value, err = whole("field_interval_minutes", 1, 1440); err != nil {
		return err
	}
	s.FieldIntervalMs = value * 60 * millisecond
	// Below the full price by a clear margin: a town buys its harvest for
	// less than it sells it for, or a field would print gold.
	if value, err = whole("field_pay_percent", 0, maxFieldPayPercent); err != nil {
		return err
	}
	s.FieldPayPercent = int(value)
	if value, err = whole("field_pay_floor_percent", 0, int64(s.FieldPayPercent)); err != nil {
		return err
	}
	s.FieldPayFloorPercent = int(value)
	if value, err = whole("market_glut_percent", 0, MaxGlutPercent); err != nil {
		return err
	}
	s.MarketGlutPercent = int(value)
	if value, err = whole("coins_per_day", 0, 1000); err != nil {
		return err
	}
	s.CoinsPerDay = int(value)
	if value, err = whole("coin_stacks", 1, 10000); err != nil {
		return err
	}
	s.CoinStacks = int(value)
	if value, err = whole("coin_bounty_min", 0, maxGold); err != nil {
		return err
	}
	s.CoinBountyMin = value
	if value, err = whole("suit_gold_line", 0, maxSuitLevel); err != nil {
		return err
	}
	s.SuitGoldLine = int(value)
	for name := range settings {
		return fmt.Errorf("%q is no setting", name)
	}
	return nil
}

// maxFieldPayPercent bounds what a town pays for a harvest: a town sells
// at its normal price or above, so everything it pays for goods stays
// below what the goods are sold for.
const maxFieldPayPercent = 60

// maxGold bounds every amount of the tables, far below an int64's end, so
// no sum of a quote can overflow.
const maxGold = 1_000_000_000_000

/*
================
Table.compileLoad

1 STAR stars units profit-percent.
================
*/
func (t *Table) compileLoad(cols []string) error {
	if len(cols) < 5 {
		return fmt.Errorf("a load needs stars, units and a profit percentage")
	}
	stars, err := strconv.Atoi(cols[2])
	if err != nil || stars < 1 || stars > MaxStars {
		return fmt.Errorf("%q is not a star count from 1 to %d", cols[2], MaxStars)
	}
	for _, load := range t.Loads {
		if load.Stars == stars {
			return fmt.Errorf("%d star(s) have a row already", stars)
		}
	}
	units, err := strconv.Atoi(cols[3])
	if err != nil || units < 1 || units > maxUnits {
		return fmt.Errorf("%q is not a number of goods from 1 to %d", cols[3], maxUnits)
	}
	profit, err := strconv.Atoi(cols[4])
	if err != nil || profit < 0 || profit > maxProfitPercent {
		return fmt.Errorf("%q is not a profit percentage from 0 to %d", cols[4], maxProfitPercent)
	}
	t.Loads = append(t.Loads, Cargo{Stars: stars, Units: units, ProfitPercent: profit})
	return nil
}

// maxUnits bounds a load: every unit can end as loot on the ground.
const maxUnits = 4000

// maxProfitPercent bounds a load's profit and a route's weight.
const maxProfitPercent = 1000

/*
================
Table.compileTown

1 TOWN key name board-npc goods-item. Towns are numbered in file order
from 1, which is their order along the road.
================
*/
func (t *Table) compileTown(cols []string) error {
	if len(cols) < 6 {
		return fmt.Errorf("a town needs a key, a name, its board NPC and its trade good")
	}
	if len(t.Towns) == MaxTowns {
		return fmt.Errorf("more than %d towns", MaxTowns)
	}
	key := strings.ToUpper(cols[2])
	for _, town := range t.Towns {
		if town.Key == key {
			return fmt.Errorf("town %s has a row already", key)
		}
	}
	if key == "" || cols[3] == "" || cols[4] == "" || cols[5] == "" {
		return fmt.Errorf("an empty cell")
	}
	t.Towns = append(t.Towns, Town{ID: len(t.Towns) + 1, Key: key, Name: cols[3], Board: cols[4], Goods: cols[5]})
	return nil
}

/*
================
compileRoadDef

1 ROUTE from to number name weight stretches: one route between two
towns, named in road order. name is what the window calls it, weight how
much of a load's profit it pays in percent, stretches the names of the
stretches it takes in travel order, separated by commas. The routes of a
pair are numbered from 1 without a gap.
================
*/
func compileRoadDef(defs map[[2]string][]roadDef, cols []string) error {
	if len(cols) < 8 {
		return fmt.Errorf("a route needs two towns, a number, a name, a weight and its stretches")
	}
	key := [2]string{strings.ToUpper(cols[2]), strings.ToUpper(cols[3])}
	number, err := strconv.Atoi(cols[4])
	if err != nil || number != len(defs[key])+1 || number > MaxVariants {
		return fmt.Errorf("%q is not the pair's next route number (%d, at most %d)", cols[4], len(defs[key])+1, MaxVariants)
	}
	if cols[5] == "" {
		return fmt.Errorf("the route has no name")
	}
	weight, err := strconv.Atoi(cols[6])
	if err != nil || weight < 0 || weight > maxProfitPercent {
		return fmt.Errorf("%q is not a weight from 0 to %d", cols[6], maxProfitPercent)
	}
	def := roadDef{name: cols[5], weight: weight}
	for _, name := range strings.Split(cols[7], ",") {
		if name = strings.ToUpper(strings.TrimSpace(name)); name != "" {
			def.stretches = append(def.stretches, name)
		}
	}
	if len(def.stretches) == 0 {
		return fmt.Errorf("the route names no stretch")
	}
	defs[key] = append(defs[key], def)
	return nil
}

/*
================
Table.compileWorker

1 WORKER number price: what an account's worker of that number costs.
Numbered from 1 without a gap.
================
*/
func (t *Table) compileWorker(cols []string) error {
	if len(cols) < 4 {
		return fmt.Errorf("a worker needs a number and a price")
	}
	number, err := strconv.Atoi(cols[2])
	if err != nil || number != len(t.WorkerCosts)+1 || number > MaxWorkers {
		return fmt.Errorf("%q is not the next worker number (%d, at most %d)", cols[2], len(t.WorkerCosts)+1, MaxWorkers)
	}
	cost, err := strconv.ParseInt(cols[3], 10, 64)
	if err != nil || cost < 0 || cost > maxGold {
		return fmt.Errorf("%q is not a price", cols[3])
	}
	t.WorkerCosts = append(t.WorkerCosts, cost)
	return nil
}

/*
================
Table.compileField

1 FIELD number price: what an account's field worker of that number
costs in one town. Numbered from 1 without a gap.
================
*/
func (t *Table) compileField(cols []string) error {
	if len(cols) < 4 {
		return fmt.Errorf("a field worker needs a number and a price")
	}
	number, err := strconv.Atoi(cols[2])
	if err != nil || number != len(t.FieldCosts)+1 || number > MaxWorkers {
		return fmt.Errorf("%q is not the next field worker number (%d, at most %d)", cols[2], len(t.FieldCosts)+1, MaxWorkers)
	}
	cost, err := strconv.ParseInt(cols[3], 10, 64)
	if err != nil || cost < 0 || cost > maxGold {
		return fmt.Errorf("%q is not a price", cols[3])
	}
	t.FieldCosts = append(t.FieldCosts, cost)
	return nil
}

/*
================
Table.compileTransport

1 TRANSPORT tier name actor icon price coins max-stars. Tiers are
numbered from 1 without a gap. coins is the price in Empire coins beside
the gold.
================
*/
func (t *Table) compileTransport(cols []string) error {
	if len(cols) < 9 {
		return fmt.Errorf("a transport needs a tier, a name, its monster row, its icon item, a price, a coin price and its largest load")
	}
	coins, err := strconv.Atoi(cols[7])
	if err != nil || coins < 0 || coins > maxCoins {
		return fmt.Errorf("%q is not a price in coins", cols[7])
	}
	tier, err := strconv.Atoi(cols[2])
	if err != nil || tier != len(t.Transports)+1 || tier > MaxTransports {
		return fmt.Errorf("%q is not the next tier (%d, at most %d)", cols[2], len(t.Transports)+1, MaxTransports)
	}
	if cols[3] == "" || cols[4] == "" || cols[5] == "" {
		return fmt.Errorf("an empty cell")
	}
	cost, err := strconv.ParseInt(cols[6], 10, 64)
	if err != nil || cost < 0 || cost > maxGold {
		return fmt.Errorf("%q is not a price", cols[6])
	}
	stars, err := strconv.Atoi(cols[8])
	if err != nil || stars < 1 || stars > MaxStars {
		return fmt.Errorf("%q is not a star count from 1 to %d", cols[8], MaxStars)
	}
	t.Transports = append(t.Transports, Transport{Tier: tier, Name: cols[3], Actor: cols[4], Icon: cols[5], Cost: cost, Coins: coins, MaxStars: stars})
	return nil
}

/*
================
Table.compileUpgrade

1 UPGRADE tier track level price percent [coins]: one level of one track
for the transport of that tier; coins, when written, is its price in
Empire coins beside the gold. The levels of a tier's track are numbered from 1
without a gap. The tier itself is checked once every row is read: its
TRANSPORT row may stand below.
================
*/
func (t *Table) compileUpgrade(cols []string) error {
	if len(cols) < 7 {
		return fmt.Errorf("an upgrade needs a transport tier, a track, a level, a price and a percentage")
	}
	tier, err := strconv.Atoi(cols[2])
	if err != nil || tier < 1 || tier > MaxTransports {
		return fmt.Errorf("%q is not a transport tier from 1 to %d", cols[2], MaxTransports)
	}
	track := strings.ToUpper(cols[3])
	if track != TrackSpeed && track != TrackProfit && track != TrackArmour && track != TrackRecovery {
		return fmt.Errorf("%q is not %s, %s, %s or %s", cols[3], TrackSpeed, TrackProfit, TrackArmour, TrackRecovery)
	}
	if t.Upgrades[tier] == nil {
		t.Upgrades[tier] = map[string][]Upgrade{}
	}
	levels := t.Upgrades[tier][track]
	level, err := strconv.Atoi(cols[4])
	if err != nil || level != len(levels)+1 || level > MaxUpgradeLevels {
		return fmt.Errorf("%q is not the track's next level for this tier (%d, at most %d)", cols[4], len(levels)+1, MaxUpgradeLevels)
	}
	cost, err := strconv.ParseInt(cols[5], 10, 64)
	if err != nil || cost < 0 || cost > maxGold {
		return fmt.Errorf("%q is not a price", cols[5])
	}
	percent, err := strconv.Atoi(cols[6])
	if err != nil || percent < 0 || percent > maxProfitPercent {
		return fmt.Errorf("%q is not a percentage from 0 to %d", cols[6], maxProfitPercent)
	}
	coins := 0
	if len(cols) > 7 && cols[7] != "" {
		if coins, err = strconv.Atoi(cols[7]); err != nil || coins < 0 || coins > maxCoins {
			return fmt.Errorf("%q is not a price in coins", cols[7])
		}
	}
	t.Upgrades[tier][track] = append(levels, Upgrade{Level: level, Cost: cost, Coins: coins, Percent: percent})
	return nil
}

/*
================
Table.Transport

The transport of that tier.
================
*/
func (t *Table) Transport(tier int) (Transport, bool) {
	if tier < 1 || tier > len(t.Transports) {
		return Transport{}, false
	}
	return t.Transports[tier-1], true
}

/*
================
Table.UpgradePercent

What a track of that transport tier gives at that level: nothing at
level 0, and the last level's figure beyond it.
================
*/
func (t *Table) UpgradePercent(tier int, track string, level int) int {
	levels := t.Upgrades[tier][track]
	if level < 1 || len(levels) == 0 {
		return 0
	}
	return levels[min(level, len(levels))-1].Percent
}

/*
================
Table.RecoveryPermille

What a worker with that transport tier at that recovery level gets back
per step, in tenths of a percent of its caravan's hit points: the
setting's figure, or the level's in its place.
================
*/
func (t *Table) RecoveryPermille(tier, level int) int {
	if figure := t.UpgradePercent(tier, TrackRecovery, level); figure != 0 {
		return figure
	}
	return t.Settings.RecoveryPermille
}

/*
================
Recovered

A caravan's hit points at nowMs. hp is what it had at atMs (zero: unhurt)
of maxHP, hurtMs when it last took damage. Recovery starts delayMs after
the last damage and gives rate tenths of a percent of maxHP every stepMs.
Answers the hit points (zero once unhurt again) and the time they hold
for: the last whole step, so no part of a step is ever lost or counted
twice.
================
*/
func Recovered(hp, maxHP uint32, rate int, stepMs, delayMs, atMs, hurtMs, nowMs int64) (uint32, int64) {
	if hp == 0 || hp >= maxHP {
		return 0, nowMs
	}
	if rate <= 0 || stepMs <= 0 {
		return hp, atMs
	}
	start := max(atMs, hurtMs+delayMs)
	if nowMs < start+stepMs {
		return hp, atMs
	}
	steps := (nowMs - start) / stepMs
	gained := uint64(steps) * uint64(maxHP) * uint64(rate) / permille
	if gained >= uint64(maxHP-hp) {
		return 0, nowMs
	}
	return hp + uint32(gained), start + steps*stepMs
}

/*
================
Table.Town

The town of that number, as the window and the saved caravans name it.
================
*/
func (t *Table) Town(id int) (Town, bool) {
	if id < 1 || id > len(t.Towns) {
		return Town{}, false
	}
	return t.Towns[id-1], true
}

/*
================
Table.TownOfBoard

The town whose board that NPC is.
================
*/
func (t *Table) TownOfBoard(codename string) (Town, bool) {
	for _, town := range t.Towns {
		if town.Board == codename {
			return town, true
		}
	}
	return Town{}, false
}

/*
================
Table.LoadOf
================
*/
func (t *Table) LoadOf(stars int) (Cargo, bool) {
	for _, load := range t.Loads {
		if load.Stars == stars {
			return load, true
		}
	}
	return Cargo{}, false
}

/*
================
Quote

What one caravan costs and pays. Goods is the price of the load, paid at
the start and paid back on arrival; Fee is never returned; Payout is what
an arrival pays: the goods' price and the profit.
================
*/
type Quote struct {
	Stars  int
	Units  int
	Goods  int64
	Fee    int64
	Payout int64
}

/*
================
Table.Quote

unitPrice is what one of the town's trade goods costs in its shop. The
profit is the load's percentage of the goods' price, times the chosen
route's weight, raised by the worker's profit
bonus in percent. False when the towns, the route or the load are unknown
or the same town is named twice.
================
*/
func (t *Table) Quote(from, to, variant, stars int, unitPrice int64, bonusPercent int) (Quote, bool) {
	load, known := t.LoadOf(stars)
	if !known || from == to || unitPrice <= 0 || unitPrice > maxGold/maxUnits || bonusPercent < 0 || bonusPercent > maxProfitPercent {
		return Quote{}, false
	}
	taken, ok := t.roadOf(from, to, variant)
	if !ok {
		return Quote{}, false
	}
	weight := int64(taken.weight)
	goods := unitPrice * int64(load.Units)
	profit := goods * int64(load.ProfitPercent) / percent * weight / percent
	profit = profit * int64(percent+bonusPercent) / percent
	return Quote{Stars: stars, Units: load.Units, Goods: goods, Fee: t.Settings.Fee, Payout: goods + profit}, true
}
