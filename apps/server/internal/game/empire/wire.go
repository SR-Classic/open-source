/*
===========================================================================

wire.go - the Empire window's frames

Port-only, not native. The board's window is the server's: it says what
the reader's account owns, what may be chosen and what each choice costs
and pays, and the client only draws that and names a choice back. Two
figures the client works out itself from what it is sent, so the window
answers a changed choice at once; the server works both out again when
the choice is made:

	travel time  = length / worker speed + ferry seconds
	payout       = goods + profit * (100 + worker profit bonus) / 100

	S->C 0x3FEE  JSON, version 2:
	  { version, open, town, message, tone,
	    recoverySeconds, recoveryDelay,
	    workers: [{ id, number, state, town, here, speed, profit, hp,
	      recovery, maxStars,
	      transport: { tier, name, icon },
	      nextTransport: { name, icon, cost, coins, speed, hp, maxStars,
	        resets } | null,
	      upgrades: [{ track, level, max, percent, nextCost, nextCoins,
	        nextPercent }],
	      job: { to, stars, minutes, payout } | null }],
	    hire: { number, cost } | null,
	    routes: [{ id, name, options: [{ variant, name, length,
	      ferrySeconds, path: [regionId, x, z, ...], ferries: [n, ...],
	      quotes: [{ stars, goods, fee, profit, value, sell }] }] }],
	    history: [{ from, to, stars, state, paid, minutesAgo }],
	    market: { buy, stock, history: [n, ...],
	      sells: [{ id, name, factor }] } | null,
	    wanted: [{ name, gold }],
	    field: { workers, max, hireCost, stored, capacity, perHour,
	      room, pay, goods, sells, gold } | null,
	    coins: { balance, today, perDay, stacks, perCoin, bountyMin } | null,
	    suit: { item, slot, goldLine, stats: [{ key, name, level, max, amount, unit,
	      nextCost, nextCoins, failPercent, goods, units }],
	      wheel: { slots, add: { cost, coins }, refresh: { cost, coins },
	        reroll: { cost, coins }, now: [{ id, name, label, unit, value }],
	        pool: [{ id, name, label, unit, min, max, chance }] } | null }
	  label is what a player reads for a wheel bonus and unit "" or "%".
	      | null }
	  coins is the account's purse of Empire coins: what it holds, how
	  many it earned today and how many a day can bring. A next transport
	  and a next upgrade level may cost coins beside gold.
	  field are the reader's field workers in this town: how many of how
	  many, the next one's price (0: none to hire), the pieces in their
	  stores of how many they hold, what they grow an hour, how many
	  pieces the town's market takes now, and the gold a piece is paid.
	  With the towns' markets on, goods is what the load costs at this
	  town now, value its normal price, and sell what the destination
	  pays for it now, in tenths of a percent; the payout is then
	  (value + profit with bonus) * sell / 1000, an estimate until the
	  caravan arrives. market describes this town: its buying factor, its
	  stock in percent of normal, the buying factor of the last hours,
	  and what every other town pays for this town's goods now. wanted
	  are the highest bounties on thieves.
	  open true opens the window; false only refreshes one that is open
	  already, and then every path is left out: the client keeps the
	  ones it has.
	C->S 0x7FEE  u8 operation:
	  1 send a caravan (u8 town, u8 stars, u8 route, u32 worker)
	  2 refresh   3 the window was closed   4 open at a board (u32 gid)
	  5 hire the next worker
	  6 improve a worker (u32 worker, u8 what: 0 its transport, 1 speed,
	    2 profit, 3 armour, 4 recovery)
	  7 hire the next field worker of this town   8 deliver the harvest
	S->C 0x3FEF  JSON { version: 1, caravans: [{ id, worker, to, state,
	             regionId, x, z, minutes }] }: where the reader's own
	             caravans are, for his map. state is walking, queued or
	             ferry.

===========================================================================
*/

package empire

import (
	"encoding/binary"
	"encoding/json"
)

// OpWindow carries the window's whole content to one client (0x3FEE).
const OpWindow uint16 = 0x3FEE

// OpRequest is the client's choice at the window (0x7FEE).
const OpRequest uint16 = 0x7FEE

// OpMarks tells an owner where his caravans are (0x3FEF).
const OpMarks uint16 = 0x3FEF

// WindowVersion is the version of the 0x3FEE body.
const WindowVersion = 2

// MarksVersion is the version of the 0x3FEF body.
const MarksVersion = 1

// MarkFerry is the state of a caravan that is crossing water.
const MarkFerry = "ferry"

// The operations of a request.
const (
	RequestSend    uint8 = 1
	RequestRefresh uint8 = 2
	RequestClose   uint8 = 3
	RequestOpen    uint8 = 4
	RequestHire    uint8 = 5
	RequestImprove uint8 = 6
	// The field workers of the window's town: hire the next one, deliver
	// the harvest.
	RequestHireField uint8 = 7
	RequestHarvest   uint8 = 8
	// The job suit in the reader's bag (suit.go): raise one stat by a
	// level.
	RequestSuitLevel uint8 = 9
	// The wheel's three turns on that suit: one more bonus, new values
	// for the bonuses it carries, or as many new bonuses in their place.
	RequestWheelAdd     uint8 = 10
	RequestWheelRefresh uint8 = 11
	RequestWheelReroll  uint8 = 12
)

// ImproveTransport is the "what" of an improve request that names the
// worker's transport; 1 and up name Tracks[what-1].
const ImproveTransport = 0

// The tones of the window's message line.
const (
	ToneGood = "good"
	ToneBad  = "bad"
)

// The states a worker and a caravan are shown in. Being paid reads as
// arrived.
const (
	shownIdle    = "idle"
	shownQueued  = "queued"
	shownWalking = "walking"
	shownArrived = "arrived"
	shownRobbed  = "robbed"
)

// ShownIdle is the state of a worker that leads no caravan.
const ShownIdle = shownIdle

/*
================
Window
================
*/
type Window struct {
	Version int    `json:"version"`
	Open    bool   `json:"open"`
	Town    string `json:"town"`
	Message string `json:"message"`
	Tone    string `json:"tone"`
	// RecoverySeconds is the length of a recovery step and RecoveryDelay
	// the seconds without damage before recovery starts.
	RecoverySeconds int64          `json:"recoverySeconds"`
	RecoveryDelay   int64          `json:"recoveryDelay"`
	Workers         []WindowWorker `json:"workers"`
	Hire            *WindowHire    `json:"hire"`
	Routes          []WindowRoute  `json:"routes"`
	History         []WindowEnded  `json:"history"`
	Market          *WindowMarket  `json:"market"`
	Wanted          []WindowWanted `json:"wanted"`
	Field           *WindowField   `json:"field"`
	Coins           *WindowCoins   `json:"coins"`
	Suit            *WindowSuit    `json:"suit"`
}

/*
================
WindowSuit

The suit levels and the wheel, null while they are off. Item is the job
suit in the reader's bag the board would work on, "" when he carries
none there (a worn suit must be taken off first). Stats are in the
table's order, which is the index a level request names; Amount is what
a level is worth in hundredths, in Unit ("" for points, "%" for the
reinforcement stats). Wheel is null without a wheel.
================
*/
type WindowSuit struct {
	Item  string           `json:"item"`
	Slot  int              `json:"slot"`
	Stats []WindowSuitStat `json:"stats"`
	Wheel *WindowSuitWheel `json:"wheel"`
	// GoldLine is the shard's gold line: levels up to it cost gold only
	// (suit.go, SuitCoinPrice).
	GoldLine int `json:"goldLine"`
}

/*
================
WindowSuitStat
================
*/
type WindowSuitStat struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Level       int    `json:"level"`
	Max         int    `json:"max"`
	Amount      int    `json:"amount"`
	Unit        string `json:"unit"`
	NextCost    int64  `json:"nextCost"`
	NextCoins   int    `json:"nextCoins"`
	FailPercent int    `json:"failPercent"`
	Goods       string `json:"goods"`
	Units       int    `json:"units"`
}

/*
================
WindowSuitWheel

How many bonuses a suit can carry, what each of the wheel's three turns
costs, and the bonuses the suit carries now.
================
*/
type WindowSuitWheel struct {
	Slots   int               `json:"slots"`
	Add     WindowWheelPrice  `json:"add"`
	Refresh WindowWheelPrice  `json:"refresh"`
	Reroll  WindowWheelPrice  `json:"reroll"`
	Now     []WindowSuitBonus `json:"now"`
	// Pool is everything the wheel can roll: each bonus with the range
	// of its value and its chance per pick in tenths of a percent.
	Pool []WindowSuitRoll `json:"pool"`
}

/*
================
WindowWheelPrice
================
*/
type WindowWheelPrice struct {
	Cost  int64 `json:"cost"`
	Coins int   `json:"coins"`
}

/*
================
WindowSuitRoll
================
*/
type WindowSuitRoll struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Unit   string `json:"unit"`
	Min    int    `json:"min"`
	Max    int    `json:"max"`
	Chance int    `json:"chance"`
}

/*
================
WindowSuitBonus
================
*/
type WindowSuitBonus struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
	Value int    `json:"value"`
}

/*
================
WindowCoins

The account's Empire coins.
================
*/
type WindowCoins struct {
	Balance int `json:"balance"`
	Today   int `json:"today"`
	PerDay  int `json:"perDay"`
	// Stacks of PerCoin full stacks are counted towards the next coin;
	// BountyMin is the least bounty that earns a hunter one.
	Stacks    int   `json:"stacks"`
	PerCoin   int   `json:"perCoin"`
	BountyMin int64 `json:"bountyMin"`
}

/*
================
WindowField

The reader's field workers in the window's town.
================
*/
type WindowField struct {
	Workers  int   `json:"workers"`
	Max      int   `json:"max"`
	HireCost int64 `json:"hireCost"`
	Stored   int   `json:"stored"`
	Capacity int   `json:"capacity"`
	PerHour  int   `json:"perHour"`
	Room     int   `json:"room"`
	Pay      int64 `json:"pay"`
	// Goods names what the fields grow (the town's trade goods), Sells
	// is how many of the stored pieces the market takes now (all of
	// them: a town always takes a harvest, Room says the same) and Gold
	// what it pays for them: Sells times Pay, the mean pay the store's
	// size makes at the town's stock now.
	Goods string `json:"goods"`
	Sells int    `json:"sells"`
	Gold  int64  `json:"gold"`
}

/*
================
WindowMarket

The market of the window's town. Buy and the History points are factors
in tenths of a percent of the normal price, Stock is in percent of the
normal stock, and Sells are what the other towns pay for this town's
goods now.
================
*/
type WindowMarket struct {
	Buy     int          `json:"buy"`
	Stock   int          `json:"stock"`
	History []int        `json:"history"`
	Sells   []WindowSell `json:"sells"`
}

/*
================
WindowSell
================
*/
type WindowSell struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Factor int    `json:"factor"`
}

/*
================
WindowWanted

A thief and the bounty on his head.
================
*/
type WindowWanted struct {
	Name string `json:"name"`
	Gold int64  `json:"gold"`
}

/*
================
WindowWorker

Speed is the caravan's in world units a second, Profit its bonus on a
load's profit in percent and HP its hit points, all with the worker's
upgrades counted in. Recovery is what it gets back per recovery step out
of a fight, in tenths of a percent of its hit points; an upgrade row of
the RECOVERY track names its figures in the same unit.
================
*/
type WindowWorker struct {
	ID     uint64 `json:"id"`
	Number int    `json:"number"`
	State  string `json:"state"`
	// Town is where the worker stands with its transport (the name, ""
	// for nowhere yet) and Here whether that is the window's town: only
	// from there it can be sent.
	Town          string           `json:"town"`
	Here          bool             `json:"here"`
	Speed         float64          `json:"speed"`
	Profit        int              `json:"profit"`
	HP            uint32           `json:"hp"`
	Recovery      int              `json:"recovery"`
	MaxStars      int              `json:"maxStars"`
	Transport     WindowTransport  `json:"transport"`
	NextTransport *WindowTransport `json:"nextTransport"`
	Upgrades      []WindowUpgrade  `json:"upgrades"`
	Job           *WindowJob       `json:"job"`
}

/*
================
WindowTransport

The transport a worker leads, or the next one it can move up to: then
Cost is its price and Speed, HP and MaxStars are what the worker would
have with it.
================
*/
type WindowTransport struct {
	Tier     int     `json:"tier"`
	Name     string  `json:"name"`
	Icon     string  `json:"icon"`
	Cost     int64   `json:"cost,omitempty"`
	Coins    int     `json:"coins,omitempty"`
	Speed    float64 `json:"speed,omitempty"`
	HP       uint32  `json:"hp,omitempty"`
	MaxStars int     `json:"maxStars,omitempty"`
	// Resets says that moving up to this transport sets the worker's
	// upgrades back to nothing; Speed and HP are then the animal's own.
	Resets bool `json:"resets,omitempty"`
}

/*
================
WindowUpgrade

One track of a worker. NextCost is zero at the last level.
================
*/
type WindowUpgrade struct {
	Track       string `json:"track"`
	Level       int    `json:"level"`
	Max         int    `json:"max"`
	Percent     int    `json:"percent"`
	NextCost    int64  `json:"nextCost"`
	NextCoins   int    `json:"nextCoins"`
	NextPercent int    `json:"nextPercent"`
}

/*
================
WindowJob

The caravan a worker leads now.
================
*/
type WindowJob struct {
	To      string `json:"to"`
	Stars   int    `json:"stars"`
	Minutes int64  `json:"minutes"`
	Payout  int64  `json:"payout"`
}

/*
================
WindowHire

The account's next worker and its price.
================
*/
type WindowHire struct {
	Number int   `json:"number"`
	Cost   int64 `json:"cost"`
}

/*
================
WindowRoute

A destination town and the routes that lead there.
================
*/
type WindowRoute struct {
	ID      int            `json:"id"`
	Name    string         `json:"name"`
	Options []WindowOption `json:"options"`
}

/*
================
WindowOption

One route to a destination. Length is what is walked, in world units;
Path is the route's places as triples of region, x and z.
================
*/
type WindowOption struct {
	Variant      int    `json:"variant"`
	Name         string `json:"name"`
	Length       int64  `json:"length"`
	FerrySeconds int64  `json:"ferrySeconds"`
	Path         []int  `json:"path,omitempty"`
	// Ferries are the places of Path a ferry lands at, by their number in
	// it from zero, so a drawing can leave the water open.
	Ferries []int         `json:"ferries,omitempty"`
	Quotes  []WindowQuote `json:"quotes"`
}

/*
================
WindowQuote

Profit is what the load pays over its goods' price before the worker's
bonus.
================
*/
type WindowQuote struct {
	Stars  int   `json:"stars"`
	Goods  int64 `json:"goods"`
	Fee    int64 `json:"fee"`
	Profit int64 `json:"profit"`
	// Value is the load's normal price and Sell the factor the
	// destination pays now; without the markets Value is Goods and Sell
	// is 1000.
	Value int64 `json:"value"`
	Sell  int   `json:"sell"`
}

/*
================
WindowEnded

An ended caravan of the account. Paid is what an arrival paid; a robbed
one names what was lost with it as a negative amount.
================
*/
type WindowEnded struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Stars      int    `json:"stars"`
	State      string `json:"state"`
	Paid       int64  `json:"paid"`
	MinutesAgo int64  `json:"minutesAgo"`
}

/*
================
Window.Encode

The 0x3FEE body. Empty lists are sent as lists, never as null.
================
*/
func (w Window) Encode() []byte {
	w.Version = WindowVersion
	if w.Workers == nil {
		w.Workers = []WindowWorker{}
	}
	if w.Routes == nil {
		w.Routes = []WindowRoute{}
	}
	if w.History == nil {
		w.History = []WindowEnded{}
	}
	if w.Market != nil {
		if w.Market.History == nil {
			w.Market.History = []int{}
		}
		if w.Market.Sells == nil {
			w.Market.Sells = []WindowSell{}
		}
	}
	for i := range w.Workers {
		if w.Workers[i].Upgrades == nil {
			w.Workers[i].Upgrades = []WindowUpgrade{}
		}
	}
	for i := range w.Routes {
		for j := range w.Routes[i].Options {
			if w.Routes[i].Options[j].Quotes == nil {
				w.Routes[i].Options[j].Quotes = []WindowQuote{}
			}
		}
	}
	raw, err := json.Marshal(w)
	if err != nil {
		panic("empire: the window body cannot fail to encode: " + err.Error())
	}
	return raw
}

/*
================
ShownState

The word the window uses for a caravan's state.
================
*/
func ShownState(state State) string {
	switch state {
	case StateQueued:
		return shownQueued
	case StateWalking:
		return shownWalking
	case StateRobbed:
		return shownRobbed
	}
	return shownArrived
}

/*
================
Mark

One of the reader's caravans on his map. Worker is its worker's number.
================
*/
type Mark struct {
	ID       uint64  `json:"id"`
	Worker   int     `json:"worker"`
	To       string  `json:"to"`
	State    string  `json:"state"`
	RegionID uint16  `json:"regionId"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Minutes  int64   `json:"minutes"`
}

/*
================
EncodeMarks

The 0x3FEF body; no caravan is sent as an empty list.
================
*/
func EncodeMarks(marks []Mark) []byte {
	if marks == nil {
		marks = []Mark{}
	}
	raw, err := json.Marshal(struct {
		Version  int    `json:"version"`
		Caravans []Mark `json:"caravans"`
	}{MarksVersion, marks})
	if err != nil {
		panic("empire: the marks body cannot fail to encode: " + err.Error())
	}
	return raw
}

/*
================
Request

A decoded 0x7FEE body. Town, Stars, Variant and Worker belong to a send;
Board to an open; Worker and What to an improve.
================
*/
type Request struct {
	Operation uint8
	Town      int
	Stars     int
	Variant   int
	Worker    uint64
	What      int
	Board     uint32
}

/*
================
DecodeRequest

False for a body that is no request: an unknown operation or a wrong
length.
================
*/
func DecodeRequest(body []byte) (Request, bool) {
	if len(body) == 0 {
		return Request{}, false
	}
	request := Request{Operation: body[0]}
	switch body[0] {
	case RequestSend:
		if len(body) != 8 {
			return Request{}, false
		}
		request.Town, request.Stars, request.Variant = int(body[1]), int(body[2]), int(body[3])
		request.Worker = uint64(binary.LittleEndian.Uint32(body[4:]))
	case RequestOpen:
		if len(body) != 5 {
			return Request{}, false
		}
		request.Board = binary.LittleEndian.Uint32(body[1:])
	case RequestImprove:
		if len(body) != 6 || int(body[5]) > len(Tracks) {
			return Request{}, false
		}
		request.Worker, request.What = uint64(binary.LittleEndian.Uint32(body[1:])), int(body[5])
	case RequestSuitLevel:
		if len(body) != 2 {
			return Request{}, false
		}
		request.What = int(body[1])
	case RequestRefresh, RequestClose, RequestHire, RequestHireField, RequestHarvest, RequestWheelAdd, RequestWheelRefresh,
		RequestWheelReroll:
		if len(body) != 1 {
			return Request{}, false
		}
	default:
		return Request{}, false
	}
	return request, true
}
