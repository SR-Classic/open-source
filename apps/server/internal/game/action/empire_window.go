/*
===========================================================================

empire_window.go - what the Empire's board shows

Port-only, not native. Builds the window of a board for one character:
his workers and what each could become, the routes and their prices, the
town's market, the wanted list, his field workers and his coins. The
window is told, never asked: every figure in it is computed again when
the player acts (empire.go).

===========================================================================
*/

package action

import (
	"math"
	"sort"
	"strconv"

	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
Runtime.empireWindow

The window's whole content for one character at one town. The routes'
paths are sent only with an opening window.
================
*/
func (rt *Runtime) empireWindow(division string, c *enterworld.Character, town empire.Town, open bool, message, tone string) wire.Frame {
	state := rt.empire
	now := rt.Now().UnixMilli()
	account := empireAccount(c)
	window := empire.Window{Open: open, Town: town.Name, Message: message, Tone: tone,
		RecoverySeconds: state.table.Settings.RecoveryStepMs / empireSecondMs, RecoveryDelay: state.table.Settings.RecoveryDelayMs / empireSecondMs}
	workers := state.book.Workers(division, account)
	for _, worker := range workers {
		shown := rt.empireWindowWorker(worker, now)
		stands, _ := state.table.Town(worker.Town)
		shown.Town, shown.Here = stands.Name, worker.Town == 0 || worker.Town == town.ID
		window.Workers = append(window.Workers, shown)
	}
	if len(workers) < len(state.table.WorkerCosts) {
		window.Hire = &empire.WindowHire{Number: len(workers) + 1, Cost: state.table.WorkerCosts[len(workers)]}
	}
	for _, other := range state.table.Towns {
		if other.ID == town.ID {
			continue
		}
		shown := empire.WindowRoute{ID: other.ID, Name: other.Name}
		for variant := 1; variant <= state.table.Variants(town.ID, other.ID); variant++ {
			route, _ := state.table.Route(town.ID, other.ID, variant, 1)
			option := empire.WindowOption{Variant: variant, Name: state.table.RouteName(town.ID, other.ID, variant)}
			for _, step := range route.Steps {
				if step.Ferry {
					option.FerrySeconds += (step.EndMs - step.StartMs) / empireSecondMs
				} else {
					// At speed 1 a walked hop's time is its length.
					option.Length += (step.EndMs - step.StartMs) / empireSecondMs
				}
			}
			if open {
				for _, point := range route.Path() {
					option.Path = append(option.Path, int(point.RegionID), int(math.Round(point.X)), int(math.Round(point.Z)))
				}
				for index, step := range route.Steps {
					if step.Ferry {
						option.Ferries = append(option.Ferries, index+1)
					}
				}
			}
			for _, cargo := range state.table.Loads {
				if quote, ok := state.table.Quote(town.ID, other.ID, variant, cargo.Stars, state.prices[town.ID], 0); ok {
					shownQuote := empire.WindowQuote{Stars: quote.Stars, Goods: quote.Goods, Fee: quote.Fee, Profit: quote.Payout - quote.Goods,
						Value: quote.Goods, Sell: empire.FactorBase}
					if state.market != nil {
						shownQuote.Goods = quote.Goods * int64(state.market.BuyQuote(town.ID, quote.Units, now)) / empire.FactorBase
						shownQuote.Sell = state.market.SellQuote(other.ID, town.ID, quote.Units, now)
					}
					option.Quotes = append(option.Quotes, shownQuote)
				}
			}
			shown.Options = append(shown.Options, option)
		}
		window.Routes = append(window.Routes, shown)
	}
	if state.market != nil {
		if view, ruled := state.market.View(town.ID, now); ruled {
			window.Market = &empire.WindowMarket{Buy: view.Buy, Stock: view.StockPercent, History: view.History}
			for _, other := range state.table.Towns {
				if other.ID != town.ID {
					window.Market.Sells = append(window.Market.Sells,
						empire.WindowSell{ID: other.ID, Name: other.Name, Factor: state.market.SellFactor(other.ID, town.ID, now)})
				}
			}
		}
	}
	if state.market != nil && len(state.table.FieldCosts) > 0 {
		rule, settings := state.fieldRule(), state.table.Settings
		fields := state.book.Fields(division, account, town.ID)
		window.Field = &empire.WindowField{Workers: len(fields), Max: len(state.table.FieldCosts),
			Stored:   state.book.Stored(division, account, town.ID, rule, now),
			Capacity: len(fields) * settings.FieldPerHour * settings.FieldStorageHours,
			PerHour:  len(fields) * settings.FieldPerHour}
		window.Field.Goods = town.Name + " trade goods"
		// The market takes the whole store, at the mean pay the store's
		// size makes now (empire.Market.Supply); Room says the same for a
		// client that still reads it.
		factor := state.market.SupplyQuote(town.ID, window.Field.Stored, state.fieldPayRule(), now)
		window.Field.Sells, window.Field.Room = window.Field.Stored, window.Field.Stored
		window.Field.Pay = state.fieldPay(town.ID, factor)
		window.Field.Gold = int64(window.Field.Sells) * window.Field.Pay
		if len(fields) < len(state.table.FieldCosts) {
			window.Field.HireCost = state.table.FieldCosts[len(fields)]
		}
	}
	if state.coins != nil {
		purse := state.coins.Purse(empire.CoinKey(division, account), now)
		window.Coins = &empire.WindowCoins{Balance: purse.Balance, Today: purse.Earned, PerDay: state.table.Settings.CoinsPerDay,
			Stacks: purse.Stacks, PerCoin: state.table.Settings.CoinStacks, BountyMin: state.table.Settings.CoinBountyMin}
	}
	window.Suit = rt.empireWindowSuit(c)
	if state.bounties != nil {
		// An empty list still says the bounties are on; without them the
		// window has no wanted list at all.
		window.Wanted = []empire.WindowWanted{}
		for _, bounty := range state.bounties.Top(division, empireWantedShown) {
			window.Wanted = append(window.Wanted, empire.WindowWanted(bounty))
		}
	}
	ended := state.book.List(func(each empire.Caravan) bool {
		return each.Division == division && each.Account == account && (each.State == empire.StatePaid || each.State == empire.StateRobbed)
	})
	sort.Slice(ended, func(i, j int) bool {
		if ended[i].EndedMs != ended[j].EndedMs {
			return ended[i].EndedMs > ended[j].EndedMs
		}
		return ended[i].ID > ended[j].ID
	})
	if len(ended) > empire.HistoryKeep {
		ended = ended[:empire.HistoryKeep]
	}
	for _, caravan := range ended {
		from, _ := state.table.Town(caravan.From)
		to, _ := state.table.Town(caravan.To)
		line := empire.WindowEnded{From: from.Name, To: to.Name, Stars: caravan.Stars, State: empire.ShownState(caravan.State),
			Paid: caravan.Payout, MinutesAgo: max(now-caravan.EndedMs, 0) / empireMinuteMs}
		if caravan.State == empire.StateRobbed {
			line.Paid = -(caravan.Cost + caravan.Fee)
		}
		window.History = append(window.History, line)
	}
	return wire.Frame{Opcode: empire.OpWindow, Payload: window.Encode()}
}

/*
================
Runtime.empireWindowWorker

One worker as the window shows it: what it leads, what its upgrades give
and cost, and the caravan it leads now.
================
*/
func (rt *Runtime) empireWindowWorker(worker empire.Worker, nowMs int64) empire.WindowWorker {
	state := rt.empire
	stats := state.stats(worker, worker.Transport)
	shown := empire.WindowWorker{ID: worker.ID, Number: worker.Number, State: empire.ShownIdle, Speed: stats.speed, Profit: stats.profit,
		HP: stats.hp, Recovery: stats.recovery, MaxStars: stats.transport.MaxStars,
		Transport: empire.WindowTransport{Tier: stats.transport.Tier, Name: stats.transport.Name, Icon: stats.transport.Icon}}
	if next, sold := state.table.Transport(stats.transport.Tier + 1); sold {
		// The next animal starts without upgrades: its figures are its own.
		with := state.stats(empire.Worker{}, next.Tier)
		shown.NextTransport = &empire.WindowTransport{Tier: next.Tier, Name: next.Name, Icon: next.Icon, Cost: next.Cost, Coins: next.Coins,
			Speed: with.speed, HP: with.hp, MaxStars: next.MaxStars, Resets: true}
	}
	for _, track := range empire.Tracks {
		levels := state.table.Upgrades[stats.transport.Tier][track]
		if len(levels) == 0 {
			continue
		}
		level := min(worker.Level(track), len(levels))
		upgrade := empire.WindowUpgrade{Track: track, Level: level, Max: len(levels),
			Percent: state.table.UpgradePercent(stats.transport.Tier, track, level)}
		if track == empire.TrackRecovery {
			// This track's figures are whole rates, the setting's at level 0.
			upgrade.Percent = state.table.RecoveryPermille(stats.transport.Tier, level)
		}
		if level < len(levels) {
			upgrade.NextCost, upgrade.NextCoins, upgrade.NextPercent = levels[level].Cost, levels[level].Coins, levels[level].Percent
		}
		shown.Upgrades = append(shown.Upgrades, upgrade)
	}
	if caravan, busy := state.book.Busy(worker.ID); busy {
		to, _ := state.table.Town(caravan.To)
		shown.State = empire.ShownState(caravan.State)
		shown.Job = &empire.WindowJob{To: to.Name, Stars: caravan.Stars, Payout: caravan.Payout}
		if caravan.State == empire.StateWalking {
			shown.Job.Minutes = empireMinutes(state.routeOf(caravan).DurationMs() - (nowMs - caravan.StartMs))
		}
	}
	return shown
}

/*
================
empireAmount

An amount of gold as a line shows it: 1,234,567.
================
*/
func empireAmount(gold int64) string {
	digits := strconv.FormatInt(gold, 10)
	sign := ""
	if gold < 0 {
		sign, digits = "-", digits[1:]
	}
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	return sign + digits
}

// empireMinutes rounds a time up to whole minutes, never below zero.
func empireMinutes(ms int64) int64 {
	if ms <= 0 {
		return 0
	}
	return (ms + empireMinuteMs - 1) / empireMinuteMs
}
