/*
===========================================================================

empire_coins.go - earning and spending Empire coins

Port-only, not native (game/empire/coins.go has the purse). A coin is
earned where a player did the job trade himself, and it takes work: the
table's number of full stacks of trade goods, sold at a profit by a
trader or as stolen goods by a thief; the same stacks count for a hunter
who was paid a share of the sale, which is how the game tells that he
escorted it; and a collected bounty of at least the table's amount. Up
to the table's number of coins a day per account. Coins are spent at the board, on
the transports and upgrade levels the table prices in coins beside gold.

The table's coins_per_day of 0 runs the Empire without coins: nothing is
earned, and a price in coins then refuses its purchase, so a table that
asks for coins nobody can have is noticed at the first try.

===========================================================================
*/

package action

import (
	"fmt"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

// The lines of the coins.
const (
	empireCoinEarned = "You earned an Empire coin (%d of %d today). You have %d."
	empireCoinsShort = "You need %d Empire coins for this. You have %d."
	empireCoinScroll = "You receive %d Empire coins. You have %d."
	empireCoinsOff   = "Empire coins are not in use on this server."
)

/*
================
Runtime.empireCoinEarn

The character did something that earns a coin: its account gets one,
unless its day is full, and is told.
================
*/
func (rt *Runtime) empireCoinEarn(division string, c *enterworld.Character) {
	if rt.empire == nil || rt.empire.coins == nil || c == nil {
		return
	}
	perDay := rt.empire.table.Settings.CoinsPerDay
	purse, earned, err := rt.empire.coins.Earn(empire.CoinKey(division, empireAccount(c)), perDay, rt.Now().UnixMilli())
	if err != nil {
		log.WithError(err).WithField("character", c.Name).Error("empire: a coin was not written")
		return
	}
	if earned && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, []wire.Frame{worldBossLine(fmt.Sprintf(empireCoinEarned, purse.Earned, perDay, purse.Balance))})
	}
}

/*
================
Runtime.empireCoinsSpend

Takes a price in coins from an account. Answers the line of a refusal,
or "".
================
*/
func (rt *Runtime) empireCoinsSpend(division, account string, coins int) string {
	if coins <= 0 {
		return ""
	}
	state := rt.empire
	have := 0
	if state.coins != nil {
		key, now := empire.CoinKey(division, account), rt.Now().UnixMilli()
		spent, err := state.coins.Spend(key, coins, now)
		if err != nil {
			log.WithError(err).Error("empire: coins were not written")
			return empireNotWritten
		}
		if spent {
			return ""
		}
		have = state.coins.Purse(key, now).Balance
	}
	return fmt.Sprintf(empireCoinsShort, coins, have)
}

/*
================
Runtime.empireCoinsRefund

Gives a price in coins back: what it was to buy was not entered.
================
*/
func (rt *Runtime) empireCoinsRefund(division, account string, coins int) {
	if coins <= 0 || rt.empire.coins == nil {
		return
	}
	if err := rt.empire.coins.Refund(empire.CoinKey(division, account), coins, rt.Now().UnixMilli()); err != nil {
		log.WithError(err).WithFields(log.Fields{"account": account, "coins": coins}).Error("empire: spent coins could not be given back")
	}
}

/*
================
Runtime.empireCoinStacks

A sale went through: its full stacks count towards the seller's coins
and towards those of every hunter the sale paid a share. A stack that
was sold in parts is no full stack, so splitting a load earns nothing.
================
*/
func (rt *Runtime) empireCoinStacks(division string, seller *enterworld.Character, deal empireDeal) {
	if rt.empire == nil || rt.empire.coins == nil {
		return
	}
	stacks := 0
	for _, part := range deal.sold {
		if part.Quantity > 0 && part.Quantity >= rt.maxStackFor(part.TypeFlags, part.Codename) {
			stacks++
		}
	}
	if stacks == 0 {
		return
	}
	rt.empireCoinCount(division, seller, stacks)
	for _, payout := range deal.payouts {
		if payout.character != nil && payout.character != seller && enterworld.DressedJob(payout.character) == domain.JobHunter {
			rt.empireCoinCount(division, payout.character, stacks)
		}
	}
}

/*
================
Runtime.empireCoinCount

Counts full stacks for one character's account and tells him of every
coin they made.
================
*/
func (rt *Runtime) empireCoinCount(division string, c *enterworld.Character, stacks int) {
	settings := rt.empire.table.Settings
	purse, given, err := rt.empire.coins.Count(empire.CoinKey(division, empireAccount(c)), stacks, settings.CoinStacks, settings.CoinsPerDay, rt.Now().UnixMilli())
	if err != nil {
		log.WithError(err).WithField("character", c.Name).Error("empire: a coin was not written")
		return
	}
	if given > 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, []wire.Frame{worldBossLine(fmt.Sprintf(empireCoinEarned, purse.Earned, settings.CoinsPerDay, purse.Balance))})
	}
}

/*
================
Runtime.useEmpireCoinScroll

The item-use arm of the testers' coin scroll, called inside the item-use
character door. True commits: the account has its coins and the scroll
is spent. The coins are given, not earned: they do not fill the day.
================
*/
func (rt *Runtime) useEmpireCoinScroll(use skillItemUse, c *enterworld.Character, tail []byte, result *OpResult) bool {
	if len(tail) != 0 {
		return false
	}
	if rt.empire == nil || rt.empire.coins == nil {
		*result = itemUseFailure(errCodeItemCannotBeUsed)
		result.Frames = append(result.Frames, wire.NotificationFrame(empireCoinsOff))
		return false
	}
	key := empire.CoinKey(use.division, empireAccount(c))
	if err := rt.empire.coins.Refund(key, empire.CoinScrollCoins, use.nowMs); err != nil {
		log.WithError(err).WithField("character", c.Name).Error("empire: a coin scroll's coins were not written")
		*result = itemUseFailure(errCodeItemCannotBeUsed)
		return false
	}
	balance := rt.empire.coins.Purse(key, use.nowMs).Balance
	remaining := rt.consumeItemUseRow(c, use.row)
	*result = OpResult{Frames: []wire.Frame{
		{Opcode: wire.OpItemUseResponse, Payload: wire.EncodeItemUseSuccess(use.request.Slot, remaining, use.request.TypeWord)},
		worldBossLine(fmt.Sprintf(empireCoinScroll, empire.CoinScrollCoins, balance)),
	}}
	result.Frames = append(result.Frames, rt.updateQuestInventory(c)...)
	log.WithFields(log.Fields{"character": c.Name, "coins": empire.CoinScrollCoins, "balance": balance}).Info("empire: a coin scroll was used")
	return true
}
