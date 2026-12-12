/*
===========================================================================

market.go - the towns' markets: stock, saturation and the prices they make

Port-only, not native (SRO_SR_CLASSIC_EMPIRE_MARKET). Every town keeps two
kinds of figure for trade goods:

  - the stock of its own goods. Buying takes from it, the town's field
    workers add to it, and time pulls it back to its normal level from
    either side. Below that level the town sells dearer, the emptier the
    dearer; above it a little cheaper, by at most the glut share (never
    more than maxGlutPercent), which draws traders to a full town.
  - what the town pays its field workers' owners for a piece: a share of
    the normal price while the stock is at its normal level or below,
    sliding down to a floor at twice that level. A town always takes a
    harvest; a full town only pays less for it.
  - for every other town, how much of that town's goods was delivered here
    lately. The town uses the goods up at its demand, a fixed number an
    hour, so the figure falls by itself. The more is waiting to be used
    up, the less the town pays for another load.

Both prices move softly: each is the normal price times a factor that
leaves 100 % slowly and never passes its swing, so nobody meets a wall and
nobody can drive a price into the absurd. A town's demand is what bounds
the gold its market can create in an hour, however many traders come; a
field's harvest is bounded by what the fields grow, and paid at the floor
once the town is full.

The market only keeps numbers and answers factors, in tenths of a percent
of the normal price. Who is charged or paid what stays with the caller.

===========================================================================
*/

package empire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// EnvMarket names the setting: "on" lets the towns' markets move the
// trade prices. It needs the Empire itself to be on.
const EnvMarket = "SRO_SR_CLASSIC_EMPIRE_MARKET"

/*
================
MarketEnabledFromEnv

"" and "off" keep the game's own trade prices (false); "on" lets the
towns' markets move them.
================
*/
func MarketEnabledFromEnv() (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvMarket))) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvMarket, os.Getenv(EnvMarket))
}

// MarketFile is the markets' file in the Empire's state directory.
const MarketFile = "empire-market.json"

// marketVersion is the version of the file's layout.
const marketVersion = 1

// rowMarket is a town's market rule in TableFile.
const rowMarket = "MARKET"

// FactorBase is a price factor of 100 %: factors are tenths of a percent.
const FactorBase = 1000

// hourMs is the clock's hour.
const hourMs = 60 * 60 * 1000

// HistoryPoints is how many hourly prices a town keeps for its board.
const HistoryPoints = 24

/*
================
MarketRule

A town's market. Stock is the normal stock of its own goods, in units,
and Refill what time gives back of it in an hour while it is below that
level. BuySwing is how far the buying price may leave the normal one, in
percent. Demand is how many units of one other town's goods the town uses
up in an hour, and SellSwing how far a glut may press the price it pays,
in percent.
================
*/
type MarketRule struct {
	Stock     int
	Refill    int
	BuySwing  int
	Demand    int
	SellSwing int
	// Glut is how much cheaper than normal the town sells its own goods
	// at twice its normal stock and above, in percent (the table's
	// market_glut_percent, the same for every town).
	Glut int
}

/*
================
Table.compileMarket

1 MARKET town stock refill buy-swing demand sell-swing. One row per
town; the town itself is checked once every row is read.
================
*/
func (t *Table) compileMarket(cols []string) error {
	if len(cols) < 8 {
		return fmt.Errorf("a market needs a town, a stock, a refill, a buying swing, a demand and a selling swing")
	}
	key := strings.ToUpper(cols[2])
	if _, twice := t.marketRows[key]; twice {
		return fmt.Errorf("the market of %s has a row already", key)
	}
	var figures [5]int
	limits := [5][2]int{{1, maxMarketUnits}, {0, maxMarketUnits}, {0, maxSwingPercent}, {1, maxMarketUnits}, {0, maxSwingPercent}}
	names := [5]string{"stock", "refill", "buying swing", "demand", "selling swing"}
	for i := range figures {
		value, err := strconv.Atoi(cols[3+i])
		if err != nil || value < limits[i][0] || value > limits[i][1] {
			return fmt.Errorf("%q is not a %s from %d to %d", cols[3+i], names[i], limits[i][0], limits[i][1])
		}
		figures[i] = value
	}
	if t.marketRows == nil {
		t.marketRows = map[string]MarketRule{}
	}
	t.marketRows[key] = MarketRule{Stock: figures[0], Refill: figures[1], BuySwing: figures[2], Demand: figures[3], SellSwing: figures[4]}
	return nil
}

// maxMarketUnits bounds a market's stock, refill and demand; maxSwingPercent
// keeps a price above nothing and below twice its normal level.
const (
	maxMarketUnits  = 100_000_000
	maxSwingPercent = 90
)

// MaxGlutPercent bounds the glut share: a town never sells its own goods
// below 90 % of their normal price. Stolen goods are worth 75 % of the
// normal price to a thief (and to the hunter who catches him), so goods
// bought for less than that could be robbed from oneself at a gain.
const MaxGlutPercent = 10

/*
================
Table.MarketRule

The market rule of a town, and false for a town without one: its prices
never move.
================
*/
func (t *Table) MarketRule(town int) (MarketRule, bool) {
	rule, ruled := t.Markets[town]
	return rule, ruled
}

/*
================
townMarket

One town's figures. Stock is what is left of its own goods at StockAtMs;
Delivered[origin] is what waits to be used up of that town's goods at
DeliveredAtMs. History holds the buying factor at the start of the last
hours, the oldest first, and HistoryHour the hour of its last point.
================
*/
type townMarket struct {
	Stock         float64         `json:"stock"`
	StockAtMs     int64           `json:"stockAtMs"`
	Delivered     map[int]float64 `json:"delivered,omitempty"`
	DeliveredAtMs int64           `json:"deliveredAtMs"`
	History       []int           `json:"history,omitempty"`
	HistoryHour   int64           `json:"historyHour,omitempty"`
}

/*
================
marketFile
================
*/
type marketFile struct {
	Version int                 `json:"version"`
	Towns   map[int]*townMarket `json:"towns"`
}

/*
================
Market

The markets of the shard's towns. Every figure is brought up to the time
it is asked at before it is read or changed, so nothing depends on how
often anybody looks.
================
*/
type Market struct {
	mu    sync.Mutex
	dir   string
	rules map[int]MarketRule
	towns map[int]*townMarket
	dirty bool
}

/*
================
OpenMarket

Reads the markets of that directory, or starts every town at its normal
stock with nothing delivered. "" keeps them in memory only. A file that
cannot be read is an error.
================
*/
func OpenMarket(dir string, rules map[int]MarketRule, nowMs int64) (*Market, error) {
	market := &Market{dir: dir, rules: rules, towns: map[int]*townMarket{}}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("empire: state directory: %w", err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, MarketFile))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("empire: read %s: %w", MarketFile, err)
		default:
			var file marketFile
			if err := json.Unmarshal(raw, &file); err != nil || file.Version != marketVersion {
				return nil, fmt.Errorf("empire: %s is not a market file of version %d (%v)", MarketFile, marketVersion, err)
			}
			for town, saved := range file.Towns {
				if _, ruled := rules[town]; ruled && saved != nil && !math.IsNaN(saved.Stock) && !math.IsInf(saved.Stock, 0) {
					market.towns[town] = saved
				}
			}
		}
	}
	for town, rule := range rules {
		if market.towns[town] == nil {
			market.towns[town] = &townMarket{Stock: float64(rule.Stock), StockAtMs: nowMs, DeliveredAtMs: nowMs}
		}
	}
	return market, nil
}

/*
================
Market.settleLocked

Brings a town's figures up to nowMs: the stock refills towards its normal
level (never past it by time alone), what was delivered is used up, and
the history gets a point for every hour that began since.
================
*/
func (m *Market) settleLocked(town int, nowMs int64) (*townMarket, MarketRule, bool) {
	state, rule := m.towns[town], m.rules[town]
	if state == nil {
		return nil, MarketRule{}, false
	}
	// HistoryHour counts from 1, so that 0 says "no point yet": then only
	// the current hour gets one, not every hour since the clock's start.
	current := nowMs/hourMs + 1
	if state.HistoryHour == 0 {
		state.HistoryHour = current - 1
	}
	for hour := state.HistoryHour + 1; hour <= current; hour++ {
		state.History = append(state.History, buyFactor(rule, stockAt(state, rule, (hour-1)*hourMs)))
		state.HistoryHour = hour
		m.dirty = true
	}
	if extra := len(state.History) - HistoryPoints; extra > 0 {
		state.History = append([]int(nil), state.History[extra:]...)
	}
	if nowMs > state.StockAtMs {
		state.Stock, state.StockAtMs = stockAt(state, rule, nowMs), nowMs
	}
	if passed := nowMs - state.DeliveredAtMs; passed > 0 {
		used := float64(rule.Demand) * float64(passed) / hourMs
		for origin, waiting := range state.Delivered {
			if waiting -= used; waiting <= 0 {
				delete(state.Delivered, origin)
			} else {
				state.Delivered[origin] = waiting
			}
		}
		state.DeliveredAtMs = nowMs
	}
	return state, rule, true
}

/*
================
stockAt

A town's stock at a time not before its last figure: time moves it
towards the normal level by the refill an hour, up from below and down
from above (the town uses its surplus up), and never past that level.
================
*/
func stockAt(state *townMarket, rule MarketRule, atMs int64) float64 {
	normal := float64(rule.Stock)
	if state.Stock == normal || atMs <= state.StockAtMs {
		return state.Stock
	}
	moved := float64(rule.Refill) * float64(atMs-state.StockAtMs) / hourMs
	if state.Stock < normal {
		return math.Min(normal, state.Stock+moved)
	}
	return math.Max(normal, state.Stock-moved)
}

/*
================
buyFactor

The buying price for a stock, in tenths of a percent of the normal price:
100 % at the normal stock, dearer below, by at most the swing. The
hyperbolic tangent makes the way there soft: the first goods taken move
the price most, an emptied town only creeps on.

Above the normal stock the town sells cheaper, straight down to the glut
share at twice that level, and no further however full it is (the table
keeps the share at MaxGlutPercent or less). Stock above the normal level
is a buffer: that much can be bought before the price starts to rise.
================
*/
func buyFactor(rule MarketRule, stock float64) int {
	normal := float64(rule.Stock)
	if stock > normal {
		surplus := math.Min((stock-normal)/normal, 1)
		return FactorBase - int(math.Round(float64(rule.Glut)*10*surplus))
	}
	missing := (normal - stock) / normal
	return FactorBase + int(math.Round(float64(rule.BuySwing)*10*math.Tanh(missing)))
}

/*
================
FieldPay

What a town pays its field workers' owners for a piece, in tenths of a
percent of the goods' normal price: Full while its stock is at the normal
level or below, sliding straight down to Floor at twice that level, and
Floor above it.
================
*/
type FieldPay struct {
	Full  int
	Floor int
}

/*
================
fieldPayArea

The pay factor summed over the stock from 0 to stock: the antiderivative
of the curve FieldPay describes, so the mean over a delivery is a
difference of two calls, whatever the delivery's size.
================
*/
func fieldPayArea(rule MarketRule, pay FieldPay, stock float64) float64 {
	normal, full, floor := float64(rule.Stock), float64(pay.Full), float64(pay.Floor)
	switch {
	case stock <= normal:
		return full * stock
	case stock <= 2*normal:
		over := stock - normal
		return full*normal + full*over - (full-floor)*over*over/(2*normal)
	}
	return full*normal + (full+floor)/2*normal + floor*(stock-2*normal)
}

/*
================
supplyFactor

The mean pay factor for units delivered onto a stock: a large harvest
pays for the price it moves, and splitting it gains nothing.
================
*/
func supplyFactor(rule MarketRule, pay FieldPay, stock float64, units int) int {
	if units <= 0 {
		return int(math.Round((fieldPayArea(rule, pay, stock+1) - fieldPayArea(rule, pay, stock))))
	}
	return int(math.Round((fieldPayArea(rule, pay, stock+float64(units)) - fieldPayArea(rule, pay, stock)) / float64(units)))
}

/*
================
sellFactor

The price a town pays for goods of which that many units wait to be used
up: 100 % for none, less with every unit, by at most the swing. One
hour's demand waiting takes about three quarters of the swing.
================
*/
func sellFactor(rule MarketRule, waiting float64) int {
	return FactorBase - int(math.Round(float64(rule.SellSwing)*10*math.Tanh(waiting/float64(rule.Demand))))
}

/*
================
Market.BuyFactor

What a town asks for its own goods now, in tenths of a percent of the
normal price. A town without a market asks the normal price.
================
*/
func (m *Market) BuyFactor(town int, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled {
		return FactorBase
	}
	return buyFactor(rule, state.Stock)
}

/*
================
Market.SellFactor

What a town pays now for goods of another town, in tenths of a percent of
the normal price.
================
*/
func (m *Market) SellFactor(town, origin int, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled {
		return FactorBase
	}
	return sellFactor(rule, state.Delivered[origin])
}

/*
================
Market.BuyQuote

The factor Buy would charge for that many units now, without taking
them: what a shop shows, and what a purchase is priced at before it is
known to go through.
================
*/
func (m *Market) BuyQuote(town, units int, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled {
		return FactorBase
	}
	return (buyFactor(rule, state.Stock) + buyFactor(rule, state.Stock-float64(max(units, 0))) + 1) / 2
}

/*
================
Market.SellQuote

The factor Deliver would pay for that many units now, without delivering
them.
================
*/
func (m *Market) SellQuote(town, origin, units int, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled {
		return FactorBase
	}
	waiting := state.Delivered[origin]
	return (sellFactor(rule, waiting) + sellFactor(rule, waiting+float64(max(units, 0))) + 1) / 2
}

/*
================
Market.Buy

Takes units of a town's own goods from its stock and answers the factor
they are charged at: the mean of the factors before and after, so a large
purchase pays for the price it moves and splitting it into small ones
gains nothing.
================
*/
func (m *Market) Buy(town, units int, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled || units <= 0 {
		return FactorBase
	}
	before := buyFactor(rule, state.Stock)
	state.Stock -= float64(units)
	m.dirty = true
	return (before + buyFactor(rule, state.Stock) + 1) / 2
}

/*
================
Market.Return

Puts units back into a town's stock: a purchase that was charged and then
not completed.
================
*/
func (m *Market) Return(town, units int, nowMs int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if state, _, ruled := m.settleLocked(town, nowMs); ruled && units > 0 {
		state.Stock += float64(units)
		m.dirty = true
	}
}

/*
================
Market.Supply

Adds units to a town's stock, what its producers bring, and answers the
pay factor they are paid at: the mean over the stock they fill. A town
takes every piece; the fuller it is, the less it pays, never below the
floor. A town without a market takes nothing (zero).
================
*/
func (m *Market) Supply(town, units int, pay FieldPay, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled || units <= 0 {
		return 0
	}
	factor := supplyFactor(rule, pay, state.Stock, units)
	state.Stock = math.Min(state.Stock+float64(units), maxMarketUnits)
	m.dirty = true
	return factor
}

/*
================
Market.SupplyQuote

The factor Supply would pay for that many units now, without taking
them; for no units, what the next piece fetches.
================
*/
func (m *Market) SupplyQuote(town, units int, pay FieldPay, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled {
		return 0
	}
	return supplyFactor(rule, pay, state.Stock, units)
}

/*
================
Market.Deliver

Sells units of another town's goods to a town and answers the factor
they are paid at: the mean of the factors before and after, as for Buy.
================
*/
func (m *Market) Deliver(town, origin, units int, nowMs int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled || units <= 0 {
		return FactorBase
	}
	if state.Delivered == nil {
		state.Delivered = map[int]float64{}
	}
	before := sellFactor(rule, state.Delivered[origin])
	state.Delivered[origin] += float64(units)
	m.dirty = true
	return (before + sellFactor(rule, state.Delivered[origin]) + 1) / 2
}

/*
================
MarketView

A town's market as a board shows it. Stock is in percent of the normal
stock; History are the buying factors of the last hours, oldest first.
================
*/
type MarketView struct {
	Town         int
	StockPercent int
	Buy          int
	History      []int
}

/*
================
Market.View
================
*/
func (m *Market) View(town int, nowMs int64) (MarketView, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, rule, ruled := m.settleLocked(town, nowMs)
	if !ruled {
		return MarketView{}, false
	}
	return MarketView{Town: town, StockPercent: int(math.Round(state.Stock * percent / float64(rule.Stock))),
		Buy: buyFactor(rule, state.Stock), History: append([]int(nil), state.History...)}, true
}

/*
================
Market.Save

Rewrites the file when a figure changed since the last save (stage, then
rename). The caller paces it.
================
*/
func (m *Market) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dir == "" || !m.dirty {
		return nil
	}
	raw, err := json.Marshal(marketFile{Version: marketVersion, Towns: m.towns})
	if err != nil {
		return fmt.Errorf("empire: encode markets: %w", err)
	}
	staged, err := os.CreateTemp(m.dir, ".empire-market-*")
	if err != nil {
		return fmt.Errorf("empire: stage markets: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("empire: write markets: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: close markets: %w", err)
	}
	if err := os.Rename(name, filepath.Join(m.dir, MarketFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: replace markets: %w", err)
	}
	m.dirty = false
	return nil
}
