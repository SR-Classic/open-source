/*
===========================================================================

empire.go - the Empire at a town's board

Port-only, not native (SRO_SR_CLASSIC_EMPIRE; rules and tables in
game/empire). This file is the board's side of what the rules need from
the world: the tables checked against the shard, the window and its
requests, and the gold that is taken for a worker, an upgrade or a
caravan. empire_road.go has the caravans on the road.

Gold is always taken through the character's door before what it buys
is written into the book, and given back when the book refuses, so a
doubled or refused request can cost nothing and buy nothing twice.

===========================================================================
*/

package action

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sync"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

// empireStateDir is the Empire's directory inside the shard's authority
// directory: it holds the book of caravans (game/empire/book.go).
const empireStateDir = "empire"

// empireTickMs is how often the caravans are looked at.
const empireTickMs = 1000

// empireArriveUnits is how near its waypoint a body must stand for the
// hop to count as walked.
const empireArriveUnits = 6

// empireStallMs is how long a body may stand without getting nearer to its
// waypoint before the caravan goes on without it from the waypoint.
const empireStallMs = 20000

// empireWantedShown is how many bounties the window lists.
const empireWantedShown = 10

// empireWindowCaravans is how many caravans the window lists at most.
const empireWindowCaravans = 32

// empireMarksMs is how often an owner is told where his caravans are.
const empireMarksMs = 5000

// empireMinuteMs rounds the window's times up to whole minutes;
// empireSecondMs converts a route's clock to seconds.
const (
	empireMinuteMs = 60000
	empireSecondMs = 1000
)

// The Empire's doors on a character's record.
const (
	empireDoorSend    = "empire-send"
	empireDoorHire    = "empire-hire"
	empireDoorImprove = "empire-improve"
	empireDoorRefund  = "empire-refund"
	empireDoorPayout  = "empire-payout"
)

// The lines of the Empire.
const (
	empireBodyName   = "Caravan by %s"
	empireSent       = "Worker %d is on the way to %s."
	empireWaits      = "Worker %d waits for a free place on the road to %s."
	empireNeedsLevel = "You need level %d to use the Empire board."
	empireOnTheRoad  = "Worker %d is on the road. It can be improved once its caravan has arrived."
	empireNeedsGold  = "You need %s gold for this."
	empireNoChoice   = "This caravan cannot be sent from here."
	empireWorkerBusy = "This worker is not free."
	// empireWorkerElsewhere names where a worker stands when it is asked
	// to leave from another town.
	empireWorkerElsewhere = "Worker %d stands in %s. Send it from the board there."
	empireLoadTooLarge    = "This worker's transport carries at most %d stars."
	empireNotWritten      = "This could not be entered. Your gold was returned."
	empireHired           = "Worker %d is hired."
	empireNoMoreWorker    = "You have every worker the Empire offers."
	empireNewTransport    = "Worker %d now leads a %s. Its upgrades start anew."
	empireUpgraded        = "Worker %d: %s is now level %d."
	empireNoUpgrade       = "There is nothing more to buy here."
	empireArrivedLine     = "Your caravan to %s has arrived. You receive %s gold."
	empireRobbedLine      = "Thieves robbed your caravan to %s. Its goods are lost."
)

// empireTrackNames are the upgrade tracks as a line names them.
var empireTrackNames = map[string]string{
	empire.TrackSpeed:    "Speed",
	empire.TrackProfit:   "Profit",
	empire.TrackArmour:   "Armour",
	empire.TrackRecovery: "Recovery",
}

/*
================
empireBody

The body of a caravan in the world: its actor, the hop of its route it
walks, and since when it has not come nearer to that hop's end.
================
*/
type empireBody struct {
	gid       uint32
	step      int
	bestLeft  float64
	stalledAt int64
	// lastHP is what the body had at the last look: one that is being
	// struck is not stalled, however little way it makes.
	lastHP uint32
	// account is the caravan's owner's account: none of its characters
	// may strike the body (empireTargetRefused).
	account string
}

/*
================
empireKill

A body's death noted inside the damage transaction.
================
*/
type empireKill struct {
	division string
	gid      uint32
	at       simulation.Spawn
}

/*
================
empireSeat

A character's open window: the board it was opened at.
================
*/
type empireSeat struct {
	npcGID uint32
	town   int
}

/*
================
Runtime.empireIconReferences

The item reference frame of the transports' icon items: the game's own
rows (commerce_references.go), each with the item's codename added,
because the window names a transport's picture by codename. Nothing of
a row is left out, so a client that knows the item already loses nothing.
================
*/
func (rt *Runtime) empireIconReferences(icons []inventory.Item) (wire.Frame, error) {
	frame := rt.commerceReferences(icons, nil)
	var body struct {
		Version int                          `json:"version"`
		Items   []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(frame.Payload, &body); err != nil {
		return wire.Frame{}, fmt.Errorf("empire: the icons' references: %w", err)
	}
	codenames := map[uint32]string{}
	for _, icon := range icons {
		codenames[icon.RefObjID] = icon.Codename
	}
	for _, row := range body.Items {
		var id uint32
		if err := json.Unmarshal(row["refObjId"], &id); err != nil {
			return wire.Frame{}, fmt.Errorf("empire: the icons' references: %w", err)
		}
		name, err := json.Marshal(codenames[id])
		if err != nil {
			return wire.Frame{}, fmt.Errorf("empire: the icons' references: %w", err)
		}
		row["codename"] = name
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return wire.Frame{}, fmt.Errorf("empire: the icons' references: %w", err)
	}
	return wire.Frame{Opcode: frame.Opcode, Payload: payload}, nil
}

/*
================
empireRouteKey

One route at one speed: what a caravan's clock is read on.
================
*/
type empireRouteKey struct {
	from, to, variant int
	speed             float64
}

/*
================
empireRuntime

The Empire of the shard. mu guards the maps and the list; the division's
lock is always taken first.
================
*/
type empireRuntime struct {
	table *empire.Table
	book  *empire.Book
	// actors are the transports' monster rows, by tier.
	actors map[int]monster.MonsterRef
	prices map[int]int64
	goods  map[int]*enterworld.ItemRef
	// icons is the item reference frame of the transports' icon items, as
	// the client is told of them before a window names them.
	icons wire.Frame
	// market holds the towns' markets (empire_market.go); nil while they
	// are off. marketTowns maps the trade's towns to the Empire's.
	market         *empire.Market
	marketTowns    map[tradeTown]int
	nextMarketSave int64
	// bounties are the bounties on thieves (empire_bounty.go); nil while
	// they are off.
	bounties *empire.Bounties
	// coins are the accounts' Empire coins (empire_coins.go); nil while the
	// table gives none a day.
	coins *empire.Coins
	// suit binds the suit levels and the wheel to the option rows
	// (empire_suit.go); nil while they are off.
	suit *empireSuit

	requests classicmenu.Limiter

	mu       sync.Mutex
	routes   map[empireRouteKey]empire.Route
	bodies   map[uint64]*empireBody
	kills    []empireKill
	seats    map[string]empireSeat
	nextTick int64
	// nextMarks is when the owners are next told where their caravans
	// are; marked holds who was told of any, so the last one's end is told
	// once more with an empty list.
	nextMarks int64
	marked    map[string]bool
}

/*
================
Runtime.ConfigureEmpire

Called once at startup, after monster and item wiring. Off never reads
the tables. On, the tables are checked against the shard: every
transport's monster row and icon, every town's trade good and its price.
stateDir is the shard's authority directory, in which the Empire keeps
its book; "" keeps it in memory only.
================
*/
func (rt *Runtime) ConfigureEmpire(dir, stateDir string) error {
	table, err := empire.FromEnv(dir, enterworld.ReadTextdataFile)
	if err != nil || table == nil {
		return err
	}
	bookDir := ""
	if stateDir != "" {
		bookDir = filepath.Join(stateDir, empireStateDir)
	}
	return rt.openEmpire(table, bookDir)
}

/*
================
Runtime.openEmpire

Checks the compiled tables against the shard and opens the book in
bookDir ("" keeps it in memory).
================
*/
func (rt *Runtime) openEmpire(table *empire.Table, bookDir string) error {
	if rt.Monsters == nil {
		return fmt.Errorf("%s is on but the shard runs no monsters", empire.Env)
	}
	state := &empireRuntime{table: table, actors: map[int]monster.MonsterRef{}, prices: map[int]int64{}, goods: map[int]*enterworld.ItemRef{},
		routes: map[empireRouteKey]empire.Route{}, bodies: map[uint64]*empireBody{}, seats: map[string]empireSeat{}, marked: map[string]bool{}}
	var icons []inventory.Item
	for _, transport := range table.Transports {
		actor, known := rt.Monsters.ReferenceByCodename(transport.Actor)
		if !known || actor.MaxHP == 0 || !(actor.RunSpeed > 0) {
			return fmt.Errorf("empire: %s names the transport %q, which is no monster row with hit points and a run speed", empire.TableFile, transport.Actor)
		}
		icon, found := rt.deps.ItemReferences().ItemRefByCodename(transport.Icon)
		if !found || icon == nil {
			return fmt.Errorf("empire: %s: the icon %s of transport %s is no item", empire.TableFile, transport.Icon, transport.Name)
		}
		icons = append(icons, inventory.Item{RefObjID: icon.RefObjID, Codename: icon.Codename, TypeFlags: icon.TypeFlags(), Quantity: 1})
		state.actors[transport.Tier] = actor
	}
	for _, town := range table.Towns {
		ref, found := rt.deps.ItemReferences().ItemRefByCodename(town.Goods)
		if !found || ref == nil || !isPickupTradeGoods(ref.TypeFlags()) {
			return fmt.Errorf("empire: %s: %s of town %s is no trade good", empire.TableFile, town.Goods, town.Key)
		}
		price, present := ref.NativeFields.Lookup("price")
		if !present || price < 1 || price > math.MaxUint32 || price != math.Trunc(price) {
			return fmt.Errorf("empire: %s: the trade good %s has no price", empire.TableFile, town.Goods)
		}
		state.goods[town.ID], state.prices[town.ID] = ref, int64(price)
		for _, other := range table.Towns {
			if other.ID == town.ID {
				continue
			}
			for variant := 1; variant <= table.Variants(town.ID, other.ID); variant++ {
				if _, routed := table.Route(town.ID, other.ID, variant, 1); !routed {
					return fmt.Errorf("empire: no route %d from %s to %s", variant, town.Key, other.Key)
				}
				for _, cargo := range table.Loads {
					if _, quoted := table.Quote(town.ID, other.ID, variant, cargo.Stars, state.prices[town.ID], 0); !quoted {
						return fmt.Errorf("empire: no quote from %s to %s for %d star(s)", town.Key, other.Key, cargo.Stars)
					}
				}
			}
		}
	}
	var err error
	if state.icons, err = rt.empireIconReferences(icons); err != nil {
		return err
	}
	if state.book, err = empire.OpenBook(bookDir); err != nil {
		return err
	}
	if table.Settings.CoinsPerDay > 0 {
		if state.coins, err = empire.OpenCoins(bookDir); err != nil {
			return err
		}
	}
	if state.suit, err = rt.openEmpireSuit(table); err != nil {
		return err
	}
	bountyOn, err := empire.BountyEnabledFromEnv()
	if err != nil {
		return err
	}
	if bountyOn {
		if state.bounties, err = empire.OpenBounties(bookDir); err != nil {
			return err
		}
	}
	state.marketTowns = map[tradeTown]int{}
	marketOn, err := empire.MarketEnabledFromEnv()
	if err != nil {
		return err
	}
	if marketOn {
		if state.market, err = empire.OpenMarket(bookDir, table.Markets, rt.Now().UnixMilli()); err != nil {
			return err
		}
	}
	for _, stuck := range state.book.List(func(c empire.Caravan) bool { return c.State == empire.StatePaying }) {
		log.WithFields(log.Fields{"caravan": stuck.ID, "owner": stuck.Owner, "payout": stuck.Payout}).
			Error("empire: the shard stopped while this caravan was being paid; it is not paid again by itself, check the owner's gold")
	}
	rt.empire = state
	if rt.Commerce != nil {
		if err := rt.BindEmpireMarket(); err != nil {
			rt.empire = nil
			return err
		}
	}
	first := table.Towns[0]
	log.WithFields(log.Fields{"towns": len(table.Towns), "loads": len(table.Loads), "transports": len(table.Transports),
		"workers": len(table.WorkerCosts), "goods": first.Goods, "price": state.prices[first.ID],
		"caravans": len(state.book.List(func(c empire.Caravan) bool { return c.Open() }))}).
		Info("empire: the tables are read and the book is open")
	return nil
}

/*
================
Runtime.EmpireOn
================
*/
func (rt *Runtime) EmpireOn() bool {
	return rt.empire != nil
}

/*
================
Runtime.empireBoard

The town whose board that NPC is, while the Empire runs.
================
*/
func (rt *Runtime) empireBoard(codename string) (empire.Town, bool) {
	if rt.empire == nil {
		return empire.Town{}, false
	}
	return rt.empire.table.TownOfBoard(codename)
}

/*
================
empireAccount

The name an account's workers are kept under. A character without an
account (a test fixture) counts under its own name.
================
*/
func empireAccount(c *enterworld.Character) string {
	if c.AccountID != "" {
		return c.AccountID
	}
	return "character:" + c.Name
}

/*
================
empireStats

What a worker's transport and upgrades make of its caravan.
================
*/
type empireStats struct {
	transport empire.Transport
	speed     float64
	profit    int
	hp        uint32
	recovery  int
}

/*
================
empireRuntime.stats

The stats of a worker at that transport tier with its upgrade levels. A
tier the table no longer has falls back to its last one.
================
*/
func (state *empireRuntime) stats(worker empire.Worker, tier int) empireStats {
	transport, known := state.table.Transport(tier)
	if !known {
		transport = state.table.Transports[len(state.table.Transports)-1]
	}
	actor := state.actors[transport.Tier]
	const percent = 100
	at := func(track string, level int) int { return state.table.UpgradePercent(transport.Tier, track, level) }
	return empireStats{
		transport: transport,
		speed:     actor.RunSpeed * float64(percent+at(empire.TrackSpeed, worker.Speed)) / percent,
		profit:    at(empire.TrackProfit, worker.Profit),
		hp:        uint32(uint64(actor.MaxHP) * uint64(percent+at(empire.TrackArmour, worker.Armour)) / percent),
		recovery:  state.table.RecoveryPermille(transport.Tier, worker.Recovery),
	}
}

/*
================
empireRuntime.routeOf

The route a caravan walks, on its own speed's clock. A caravan from
before the workers has neither a route number nor a speed: it takes the
first route at the first transport's speed. Built once per route and
speed.
================
*/
func (state *empireRuntime) routeOf(caravan empire.Caravan) empire.Route {
	key := empireRouteKey{from: caravan.From, to: caravan.To, variant: caravan.Variant, speed: caravan.Speed}
	if key.variant == 0 {
		key.variant = 1
	}
	if !(key.speed > 0) {
		key.speed = state.actors[1].RunSpeed
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	route, built := state.routes[key]
	if !built {
		route, _ = state.table.Route(key.from, key.to, key.variant, key.speed)
		state.routes[key] = route
	}
	return route
}

//============================================================================

/*
================
Runtime.empireTalk

A player opens a board: the window opens at that town.
================
*/
func (rt *Runtime) empireTalk(division string, c *enterworld.Character, npc simulation.NpcDef, gid uint32) []wire.Frame {
	town, board := rt.empireBoard(npc.Codename)
	if !board {
		return nil
	}
	state := rt.empire
	state.mu.Lock()
	state.seats[simulation.WorldKey(division, c.Name)] = empireSeat{npcGID: gid, town: town.ID}
	state.mu.Unlock()
	// The window draws the transports by their icon items: the client is
	// given those items' references first, as before any item it is shown.
	return []wire.Frame{state.icons, rt.empireWindow(division, c, town, true, "", "")}
}

/*
================
Runtime.HandleEmpire

0x7FEE: a choice at the board's window. A request the Empire cannot
answer (off, malformed, over its budget, no window open) is dropped
without a word. The board must still be the one the window was opened at
and within reach, as for any NPC function.
================
*/
func (rt *Runtime) HandleEmpire(division string, character *enterworld.Character, payload []byte) OpResult {
	state := rt.empire
	if character == nil || state == nil {
		return OpResult{DiagnosticRefusal: "empire: the Empire is off"}
	}
	if !state.requests.Allow(character.Name, rt.Now()) {
		return OpResult{DiagnosticRefusal: "empire: request budget spent"}
	}
	request, ok := empire.DecodeRequest(payload)
	if !ok {
		return OpResult{DiagnosticRefusal: "empire: malformed request"}
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, character.Name)
	if c == nil {
		return OpResult{DiagnosticRefusal: "empire: unknown character"}
	}
	if request.Operation == empire.RequestOpen {
		// A click on a board: the same checks as its talk, then the window.
		npc, live := rt.npcForCurrentViewer(division, c, request.Board)
		if !live || !rt.npcWithinHitRange(division, c, npc) {
			return OpResult{DiagnosticRefusal: "empire: no board within reach"}
		}
		frames := rt.empireTalk(division, c, npc, request.Board)
		if frames == nil {
			return OpResult{DiagnosticRefusal: "empire: the NPC is no board"}
		}
		return OpResult{Frames: frames}
	}
	key := simulation.WorldKey(division, c.Name)
	state.mu.Lock()
	seat, seated := state.seats[key]
	if request.Operation == empire.RequestClose {
		delete(state.seats, key)
	}
	state.mu.Unlock()
	if !seated || request.Operation == empire.RequestClose {
		return OpResult{}
	}
	town, _ := state.table.Town(seat.town)
	npc, live := rt.npcForCurrentViewer(division, c, seat.npcGID)
	if !live || npc.Codename != town.Board || !rt.npcWithinHitRange(division, c, npc) {
		state.mu.Lock()
		delete(state.seats, key)
		state.mu.Unlock()
		return OpResult{DiagnosticRefusal: "empire: the board is out of reach"}
	}
	if request.Operation == empire.RequestRefresh {
		return OpResult{Frames: []wire.Frame{rt.empireWindow(division, c, town, false, "", "")}}
	}
	message, tone, extra := rt.empireAct(division, c, town, request)
	return OpResult{Frames: append(extra, rt.empireWindow(division, c, town, false, message, tone))}
}

/*
================
Runtime.empireAct

One paid choice at a board: a caravan sent, a worker hired or improved.
Called with the division's lock held; answers the window's line and the
gold frame.
================
*/
func (rt *Runtime) empireAct(division string, c *enterworld.Character, town empire.Town, request empire.Request) (string, string, []wire.Frame) {
	if minimum := rt.empire.table.Settings.MinLevel; rewardLevel(c) < int64(minimum) {
		return fmt.Sprintf(empireNeedsLevel, minimum), empire.ToneBad, nil
	}
	var message string
	var done bool
	var changed []wire.Frame
	switch request.Operation {
	case empire.RequestSend:
		message, done = rt.empireSend(division, c, town, request)
	case empire.RequestHire:
		message, done = rt.empireHireWorker(division, c, town)
	case empire.RequestImprove:
		message, done = rt.empireImprove(division, c, request)
	case empire.RequestHireField:
		message, done = rt.empireHireField(division, c, town)
	case empire.RequestHarvest:
		message, done = rt.empireHarvest(division, c, town)
	case empire.RequestSuitLevel:
		message, done, changed = rt.empireSuitLevel(division, c, request)
	case empire.RequestWheelAdd, empire.RequestWheelRefresh, empire.RequestWheelReroll:
		message, done, changed = rt.empireWheelTurn(division, c, request.Operation)
	default:
		return "", "", nil
	}
	tone := empire.ToneBad
	if done {
		tone = empire.ToneGood
	}
	return message, tone, append(changed, goldFrame(rt.characterSnapshot(division, c)))
}

/*
================
Runtime.empirePaid

Takes cost from c through door and runs enter, which writes what was
bought into the book. A book that refuses gives the gold back. Answers
the line of a refusal, or "".
================
*/
func (rt *Runtime) empirePaid(c *enterworld.Character, door string, cost int64, enter func() error) string {
	if cost > 0 && !rt.empireGold(c, door, -cost) {
		return fmt.Sprintf(empireNeedsGold, empireAmount(cost))
	}
	err := enter()
	if err == nil {
		return ""
	}
	refunded := cost == 0 || rt.empireGold(c, empireDoorRefund, cost)
	if errors.Is(err, empire.ErrNoWorker) {
		return empireWorkerBusy
	}
	log.WithError(err).WithFields(log.Fields{"character": c.Name, "door": door, "gold": cost, "refunded": refunded}).Error("empire: a paid choice was not entered")
	return empireNotWritten
}

/*
================
Runtime.empireSend

Sends one caravan with one of the account's free workers: the worker,
the route and the load are checked, the fee and the goods' price are
taken through the character's door, and only then the caravan is
entered. What the worker's transport and upgrades give is fixed on the
caravan as it leaves.
================
*/
func (rt *Runtime) empireSend(division string, c *enterworld.Character, town empire.Town, request empire.Request) (string, bool) {
	state := rt.empire
	account := empireAccount(c)
	var worker empire.Worker
	for _, each := range state.book.Workers(division, account) {
		if each.ID == request.Worker {
			worker = each
		}
	}
	if worker.ID == 0 {
		return empireWorkerBusy, false
	}
	if _, busy := state.book.Busy(worker.ID); busy {
		return empireWorkerBusy, false
	}
	if worker.Town != 0 && worker.Town != town.ID {
		stands, _ := state.table.Town(worker.Town)
		return fmt.Sprintf(empireWorkerElsewhere, worker.Number, stands.Name), false
	}
	stats := state.stats(worker, worker.Transport)
	to, known := state.table.Town(request.Town)
	quote, quoted := state.table.Quote(town.ID, request.Town, request.Variant, request.Stars, state.prices[town.ID], stats.profit)
	if !known || !quoted {
		return empireNoChoice, false
	}
	if quote.Stars > stats.transport.MaxStars {
		return fmt.Sprintf(empireLoadTooLarge, stats.transport.MaxStars), false
	}
	now := rt.Now().UnixMilli()
	// With the towns' markets on, the goods cost what this town asks for
	// the whole load now, and the arrival pays what the destination pays
	// then: until it arrives the payout is today's estimate.
	due := int64(0)
	if state.market != nil {
		due = quote.Payout
		quote.Goods = quote.Goods * int64(state.market.BuyQuote(town.ID, quote.Units, now)) / empire.FactorBase
		quote.Payout = due * int64(state.market.SellQuote(to.ID, town.ID, quote.Units, now)) / empire.FactorBase
	}
	var caravan empire.Caravan
	if refusal := rt.empirePaid(c, empireDoorSend, quote.Goods+quote.Fee, func() (err error) {
		caravan, err = state.book.Enter(empire.Caravan{
			Division: division, Account: account, Owner: c.Name, From: town.ID, To: to.ID, Stars: quote.Stars,
			Goods: town.Goods, Units: quote.Units, Cost: quote.Goods, Fee: quote.Fee, Payout: quote.Payout, Due: due,
			Worker: worker.ID, Variant: request.Variant, Actor: stats.transport.Actor, Speed: stats.speed, MaxHP: stats.hp,
			Recovery: stats.recovery,
		}, now)
		return err
	}); refusal != "" {
		return refusal, false
	}
	if state.market != nil {
		state.market.Buy(town.ID, quote.Units, now)
	}
	line := empireWaits
	if left, err := state.book.Depart(state.table.Settings.OnRoad, now); err != nil {
		log.WithError(err).Error("empire: the book is not written")
	} else {
		for _, each := range left {
			if each.ID == caravan.ID {
				line = empireSent
			}
		}
	}
	log.WithFields(log.Fields{"caravan": caravan.ID, "character": c.Name, "worker": worker.Number, "from": town.Key, "to": to.Key,
		"route": request.Variant, "stars": quote.Stars, "goods": quote.Goods, "fee": quote.Fee, "payout": quote.Payout}).Info("empire: a caravan was sent")
	return fmt.Sprintf(line, worker.Number, to.Name), true
}

/*
================
Runtime.empireHireWorker

Hires the account's next worker for its price.
================
*/
func (rt *Runtime) empireHireWorker(division string, c *enterworld.Character, town empire.Town) (string, bool) {
	state := rt.empire
	account := empireAccount(c)
	owned := len(state.book.Workers(division, account))
	if owned >= len(state.table.WorkerCosts) {
		return empireNoMoreWorker, false
	}
	var worker empire.Worker
	if refusal := rt.empirePaid(c, empireDoorHire, state.table.WorkerCosts[owned], func() (err error) {
		// The book hires only the worker of the number that was priced.
		if worker, err = state.book.HireWorker(division, account, owned+1, rt.Now().UnixMilli()); err != nil {
			return err
		}
		// It stands in the town whose board hired it.
		worker.Town = town.ID
		return state.book.Station(worker.ID, account, town.ID)
	}); refusal != "" {
		return refusal, false
	}
	log.WithFields(log.Fields{"character": c.Name, "worker": worker.Number, "gold": state.table.WorkerCosts[owned]}).Info("empire: a worker was hired")
	return fmt.Sprintf(empireHired, worker.Number), true
}

/*
================
Runtime.empireImprove

Moves one of the account's workers one step up: to its next transport,
or to the next level of an upgrade. A caravan on the road keeps what it
left with; the step counts from the worker's next caravan.
================
*/
func (rt *Runtime) empireImprove(division string, c *enterworld.Character, request empire.Request) (string, bool) {
	state := rt.empire
	account := empireAccount(c)
	var worker empire.Worker
	for _, each := range state.book.Workers(division, account) {
		if each.ID == request.Worker {
			worker = each
		}
	}
	if worker.ID == 0 {
		return empireWorkerBusy, false
	}
	// A worker is improved at home: while it leads a caravan its animal
	// is on the road, and what the caravan left with stays as it is.
	if _, busy := state.book.Busy(worker.ID); busy {
		return fmt.Sprintf(empireOnTheRoad, worker.Number), false
	}
	track, from, cost, coins, line := "", worker.Transport, int64(0), 0, ""
	if request.What == empire.ImproveTransport {
		next, sold := state.table.Transport(worker.Transport + 1)
		if !sold {
			return empireNoUpgrade, false
		}
		cost, coins, line = next.Cost, next.Coins, fmt.Sprintf(empireNewTransport, worker.Number, next.Name)
	} else {
		track = empire.Tracks[request.What-1]
		levels := state.table.Upgrades[state.stats(worker, worker.Transport).transport.Tier][track]
		from = worker.Level(track)
		if from >= len(levels) {
			return empireNoUpgrade, false
		}
		cost, coins, line = levels[from].Cost, levels[from].Coins, fmt.Sprintf(empireUpgraded, worker.Number, empireTrackNames[track], from+1)
	}
	// Coins first, then gold, then the book: whatever refuses gives back
	// what was taken before it.
	if refusal := rt.empireCoinsSpend(division, account, coins); refusal != "" {
		return refusal, false
	}
	if refusal := rt.empirePaid(c, empireDoorImprove, cost, func() error {
		_, err := state.book.Improve(worker.ID, account, track, from)
		return err
	}); refusal != "" {
		rt.empireCoinsRefund(division, account, coins)
		return refusal, false
	}
	log.WithFields(log.Fields{"character": c.Name, "worker": worker.Number, "track": track, "from": from, "gold": cost}).Info("empire: a worker was improved")
	return line, true
}

/*
================
Runtime.empireGold

Changes a character's gold by amount through its door, online or not.
False changes nothing: a debit past zero, a credit past the end, a
character pending deletion.
================
*/
func (rt *Runtime) empireGold(c *enterworld.Character, door string, amount int64) bool {
	return rt.deps.Update(c, door, func() bool {
		if c.DeletePending {
			return false
		}
		before := int64(0)
		if c.Gold != nil {
			before = *c.Gold
		}
		after := before + amount
		if after < 0 || amount > 0 && after < before {
			return false
		}
		c.Gold = &after
		return true
	})
}
