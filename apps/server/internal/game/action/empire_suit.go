/*
===========================================================================

empire_suit.go - suit levels and the wheel at the Empire's board

Port-only, not native (SRO_SR_CLASSIC_EMPIRE_SUIT; the rules are
game/empire/suit.go, what a level is worth in a fight is
combat/suitlevels.go). At a board a player raises levels on his job suit
and spins the wheel for random bonuses on it.

The suit must lie in the bag, like an item under alchemy: the board
works on the first job suit it finds there, and a worn suit is taken off
first. Levels and bonuses are magic options on the item, so the suit
keeps them through every move. With the suit levels on, every job suit is
bound to its account (jobsuitbound.go): it never passes to another
player, so no account can spend its Empire coins on another one's suit.
A level above the shard's gold line costs Empire coins beside the gold
(empire/suit.go, SuitCoinPrice).

Gold safety, in this order: the dice are thrown before anything is
taken; Empire coins are taken first and given back when the rest
refuses; gold and the item change in one step behind the character's
door, or neither does. A failed attempt keeps its price and leaves the
level where it was. With the town markets on, the goods a level uses up
are priced at their town's market and leave its stock once the level is
paid.

===========================================================================
*/

package action

import (
	"fmt"
	"slices"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/combat"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// OpEmpireItem is the S->C frame that replaces one bag item's body: a u8
// slot and the item body, as an alchemy result carries it. The board
// sends it after a level or a spin changed the suit.
const OpEmpireItem uint16 = 0x3FF1

// The doors of the suit's gold.
const (
	empireDoorSuitLevel    = "empire suit level"
	empireDoorWheelAdd     = "empire wheel add"
	empireDoorWheelRefresh = "empire wheel refresh"
	empireDoorWheelReroll  = "empire wheel reroll"
)

// The packed tags of the options a job suit is authored with.
const (
	empireTagStrj uint32 = 's'<<24 | 't'<<16 | 'r'<<8 | 'j'
	empireTagIntj uint32 = 'i'<<24 | 'n'<<16 | 't'<<8 | 'j'
)

// The lines of the suit.
const (
	empireSuitNone       = "Put your job suit into your inventory first. A suit you wear cannot be worked on."
	empireSuitTop        = "%s is at its highest level."
	empireSuitUp         = "%s is now level %d."
	empireSuitFailed     = "The attempt failed. %s stays at level %d."
	empireSuitNoRoom     = "This suit cannot carry any more bonuses."
	empireWheelAdded     = "The wheel has turned. Your suit carries a new bonus."
	empireWheelRefreshed = "The wheel has turned. Your suit's bonuses have new values."
	empireWheelRerolled  = "The wheel has turned. Your suit carries new bonuses."
	empireWheelFull      = "Your suit carries all %d bonuses. Refresh or reroll them."
	empireWheelEmpty     = "Add a bonus first."
	empireSuitNoChance   = "The dice could not be thrown. Nothing was taken."
)

/*
================
empireSuit

The suit rules bound to the shard's option rows: the option that stores
each stat's level, and the wheel's bonuses with theirs.
================
*/
type empireSuit struct {
	stats []alchemy.Magic
	// wheel holds every degree's row of each bonus, lowest id first: the
	// client words an option by the row of the item's own degree.
	wheel map[string][]alchemy.Magic
}

/*
================
Runtime.openEmpireSuit

Binds the table's suit rows to magicoption.txt. A stat whose option is
missing or is no suit-level option, and a wheel bonus without a row,
refuse the start: a level that cannot be stored must not be sold.
================
*/
func (rt *Runtime) openEmpireSuit(table *empire.Table) (*empireSuit, error) {
	on, err := empire.SuitEnabledFromEnv()
	if err != nil || !on {
		return nil, err
	}
	if len(table.Suit) == 0 {
		return nil, fmt.Errorf("empire: %s is on but %s has no SUIT row", empire.EnvSuit, empire.TableFile)
	}
	if rt.Alchemy == nil {
		return nil, fmt.Errorf("empire: %s is on but the magic options are not loaded", empire.EnvSuit)
	}
	suit := &empireSuit{wheel: map[string][]alchemy.Magic{}}
	for _, stat := range table.Suit {
		option, found := empireMagicByName(rt.Alchemy, stat.Option)
		if !found || !combat.IsSuitLevelTag(option.Tag) || option.Params[0] == 0 {
			return nil, fmt.Errorf("empire: suit stat %s needs a suit-level row %s in magicoption.txt that says what a level gives",
				stat.Key, stat.Option)
		}
		suit.stats = append(suit.stats, option)
	}
	for _, bonus := range table.Wheel {
		var rows []alchemy.Magic
		for _, option := range rt.Alchemy.Magic {
			if option.Name == bonus.Option && !combat.IsSuitLevelTag(option.Tag) {
				rows = append(rows, option)
			}
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("empire: wheel bonus %s is no row of magicoption.txt the wheel can roll", bonus.Option)
		}
		slices.SortFunc(rows, func(a, b alchemy.Magic) int { return int(a.ID) - int(b.ID) })
		suit.wheel[bonus.Option] = rows
	}
	return suit, nil
}

/*
================
empireSuit.bonusRow

The row of a wheel bonus for an item of that degree: its own degree's
row, or the lowest when the bonus has none for it.
================
*/
func (suit *empireSuit) bonusRow(name string, degree int) alchemy.Magic {
	rows := suit.wheel[name]
	for _, row := range rows {
		if row.Degree == degree {
			return row
		}
	}
	return rows[0]
}

/*
================
empireSuit.bonusOn

The wheel bonus of that name the item carries, whatever degree's row
stores it: its row and magnitude, or false.
================
*/
func (suit *empireSuit) bonusOn(item inventory.Item, name string) (alchemy.Magic, int, bool) {
	for _, row := range suit.wheel[name] {
		if value, at := empireOptionValue(item, row.ID); at >= 0 {
			return row, value, true
		}
	}
	return alchemy.Magic{}, 0, false
}

/*
================
empireMagicByName

The option row of that name; the lowest id when several degrees share
it, so the choice is stable.
================
*/
func empireMagicByName(catalog *alchemy.Catalog, name string) (alchemy.Magic, bool) {
	var found alchemy.Magic
	ok := false
	for _, option := range catalog.Magic {
		if option.Name == name && (!ok || option.ID < found.ID) {
			found, ok = option, true
		}
	}
	return found, ok
}

/*
================
empireSuitInBag

The job suit the board works on: the one in the lowest bag slot.
================
*/
func empireSuitInBag(c *enterworld.Character) (inventory.Item, bool) {
	var found inventory.Item
	ok := false
	for _, item := range invItemsFromBag(c) {
		if item.Slot < inventory.EquipmentSlotEnd || enterworld.JobSuitJob(item.TypeFlags) == 0 {
			// The bag's rows include what is worn.
			continue
		}
		if !ok || item.Slot < found.Slot {
			found, ok = item, true
		}
	}
	return found, ok
}

/*
================
empireOptionValue

The magnitude of that option on the item and its position, or 0 and -1.
================
*/
func empireOptionValue(item inventory.Item, id uint16) (int, int) {
	for at, encoded := range item.MagicOptions {
		if uint16(encoded) == id {
			return int(encoded >> 32), at
		}
	}
	return 0, -1
}

/*
================
Runtime.empireSuitGoods

What the goods of a level cost now and the town they come from: 0 gold
without a market, where a level uses up nothing.
================
*/
func (rt *Runtime) empireSuitGoods(stat empire.SuitStat) int64 {
	state := rt.empire
	if state.market == nil || stat.Units == 0 {
		return 0
	}
	factor := state.market.BuyQuote(stat.Town, stat.Units, rt.Now().UnixMilli())
	return int64(marketScaled(uint64(state.prices[stat.Town])*uint64(stat.Units), factor))
}

/*
================
Runtime.empireWindowSuit

The suit part of a board's window, nil while the suit levels are off.
================
*/
func (rt *Runtime) empireWindowSuit(c *enterworld.Character) *empire.WindowSuit {
	state := rt.empire
	if state.suit == nil {
		return nil
	}
	suit, carried := empireSuitInBag(c)
	shown := &empire.WindowSuit{Stats: []empire.WindowSuitStat{}, GoldLine: state.table.Settings.SuitGoldLine}
	if carried {
		shown.Item, shown.Slot = suit.Codename, int(suit.Slot)
	}
	for index, stat := range state.table.Suit {
		option := state.suit.stats[index]
		level, _ := empireOptionValue(suit, option.ID)
		row := empire.WindowSuitStat{Key: stat.Key, Name: stat.Name, Level: level, Max: stat.Max, Amount: int(option.Params[0]), Unit: stat.Unit()}
		if level < stat.Max {
			row.NextCost = stat.Price(level) + rt.empireSuitGoods(stat)
			row.NextCoins, row.FailPercent = state.table.SuitCoinPrice(level), stat.FailChance(level)
			if state.market != nil && stat.Units > 0 {
				if town, known := state.table.Town(stat.Town); known {
					row.Goods, row.Units = town.Name, stat.Units
				}
			}
		}
		shown.Stats = append(shown.Stats, row)
	}
	if rule := state.table.WheelSpin; rule.Slots > 0 {
		wheel := &empire.WindowSuitWheel{Slots: rule.Slots, Add: empire.WindowWheelPrice(rule.Add),
			Refresh: empire.WindowWheelPrice(rule.Refresh), Reroll: empire.WindowWheelPrice(rule.Reroll), Now: []empire.WindowSuitBonus{},
			Pool: []empire.WindowSuitRoll{}}
		weights, degree := 0, 0
		for _, bonus := range state.table.Wheel {
			weights += bonus.Weight
		}
		if carried && rt.Alchemy != nil {
			degree = rt.Alchemy.Items[suit.Codename].Degree()
		}
		for _, bonus := range state.table.Wheel {
			row := state.suit.bonusRow(bonus.Option, degree)
			wheel.Pool = append(wheel.Pool, empire.WindowSuitRoll{ID: int(row.ID), Name: row.Name, Label: bonus.Label, Unit: bonus.Unit, Min: bonus.Min, Max: bonus.Max,
				Chance: bonus.Weight * 1000 / weights})
			if option, value, carried := state.suit.bonusOn(suit, bonus.Option); carried {
				wheel.Now = append(wheel.Now, empire.WindowSuitBonus{ID: int(option.ID), Name: option.Name, Label: bonus.Label, Unit: bonus.Unit, Value: value})
			}
		}
		shown.Wheel = wheel
	}
	return shown
}

/*
================
Runtime.empireSuitChange

Pays gold and changes the suit in one step behind the character's door.
change gets the suit as it lies in the bag at that moment and answers
whether it still is what the price was quoted for; a false answer, a
missing suit or too little gold leave everything as it was. Answers the
changed suit.
================
*/
func (rt *Runtime) empireSuitChange(c *enterworld.Character, door string, slot uint8, cost int64, change func(*inventory.Item) bool) (inventory.Item, bool) {
	var changed inventory.Item
	done := rt.deps.Update(c, door, func() bool {
		if c.DeletePending || c.Gold == nil || *c.Gold < cost {
			return false
		}
		before := invItemsFromBag(c)
		after := slices.Clone(before)
		for at := range after {
			if after[at].Slot != slot || enterworld.JobSuitJob(after[at].TypeFlags) == 0 {
				continue
			}
			after[at].MagicOptions = slices.Clone(after[at].MagicOptions)
			if !change(&after[at]) {
				return false
			}
			gold := *c.Gold - cost
			c.Gold = &gold
			c.MissionInventory = alchemyRows(c.MissionInventory, before, after)
			changed = after[at]
			return true
		}
		return false
	})
	return changed, done
}

/*
================
empireItemFrame

Tells the client the new body of a bag item.
================
*/
func empireItemFrame(item inventory.Item) wire.Frame {
	payload := append([]byte{item.Slot}, item.Body().Encode()...)
	return wire.Frame{Opcode: OpEmpireItem, Payload: payload}
}

/*
================
Runtime.empireSuitLevel

One attempt at the next level of one stat. Answers the line, whether it
is good news, and the frames that tell the client of the changed suit.
================
*/
func (rt *Runtime) empireSuitLevel(division string, c *enterworld.Character, request empire.Request) (string, bool, []wire.Frame) {
	state := rt.empire
	if state.suit == nil {
		return "", false, nil
	}
	stat, known := state.table.SuitStat(request.What)
	if !known {
		return "", false, nil
	}
	suit, carried := empireSuitInBag(c)
	if !carried {
		return empireSuitNone, false, nil
	}
	option := state.suit.stats[request.What]
	held, at := empireOptionValue(suit, option.ID)
	if held >= stat.Max {
		return fmt.Sprintf(empireSuitTop, stat.Name), false, nil
	}
	if at < 0 && len(suit.MagicOptions) >= wire.MaxMagicOptionsPerItem {
		return empireSuitNoRoom, false, nil
	}
	failed := false
	if stat.FailChance(held) > 0 {
		roll, err := rt.AlchemyRoll()
		if err != nil {
			return empireSuitNoChance, false, nil
		}
		failed = stat.Fails(held, roll)
	}
	account, coins := empireAccount(c), state.table.SuitCoinPrice(held)
	cost := stat.Price(held) + rt.empireSuitGoods(stat)
	if refusal := rt.empireCoinsSpend(division, account, coins); refusal != "" {
		return refusal, false, nil
	}
	changed, paid := rt.empireSuitChange(c, empireDoorSuitLevel, suit.Slot, cost, func(item *inventory.Item) bool {
		// The price was quoted for this level: a suit that changed in
		// between is not charged for another one.
		now, where := empireOptionValue(*item, option.ID)
		if now != held {
			return false
		}
		if failed {
			return true
		}
		encoded := uint64(held+1)<<32 | uint64(option.ID)
		if where < 0 {
			item.MagicOptions = append(item.MagicOptions, encoded)
		} else {
			item.MagicOptions[where] = encoded
		}
		return true
	})
	if !paid {
		rt.empireCoinsRefund(division, account, coins)
		return fmt.Sprintf(empireNeedsGold, empireAmount(cost)), false, nil
	}
	if state.market != nil && stat.Units > 0 {
		state.market.Buy(stat.Town, stat.Units, rt.Now().UnixMilli())
	}
	log.WithFields(log.Fields{"character": c.Name, "stat": stat.Key, "from": held, "failed": failed, "gold": cost, "coins": coins}).
		Info("empire: a suit level was tried")
	if failed {
		return fmt.Sprintf(empireSuitFailed, stat.Name, held), false, nil
	}
	return fmt.Sprintf(empireSuitUp, stat.Name, held+1), true, []wire.Frame{empireItemFrame(changed)}
}

/*
================
empireSuit.carried

The wheel bonuses an item carries, in the table's order: each with the
position of its option on the item.
================
*/
func (suit *empireSuit) carried(table *empire.Table, item inventory.Item) (names []string, at []int) {
	for _, bonus := range table.Wheel {
		for _, row := range suit.wheel[bonus.Option] {
			if _, where := empireOptionValue(item, row.ID); where >= 0 {
				names, at = append(names, bonus.Option), append(at, where)
				break
			}
		}
	}
	return names, at
}

/*
================
Runtime.empireWheelTurn

One turn of the wheel on the suit in the bag. Add puts one more bonus on
it, up to the table's number. Refresh keeps what the bonuses are and
rolls their values anew. Reroll replaces them all by as many new ones.
Refresh and Reroll need a bonus to work on. The levels always stay.

The first turn takes the strength or intellect the suit is authored with
off it: from then on the suit's bonuses are the wheel's alone.
================
*/
func (rt *Runtime) empireWheelTurn(division string, c *enterworld.Character, turn uint8) (string, bool, []wire.Frame) {
	state := rt.empire
	rule := state.table.WheelSpin
	if state.suit == nil || rule.Slots == 0 {
		return "", false, nil
	}
	suit, inBag := empireSuitInBag(c)
	if !inBag {
		return empireSuitNone, false, nil
	}
	names, _ := state.suit.carried(state.table, suit)
	price, door, line := rule.Add, empireDoorWheelAdd, empireWheelAdded
	switch turn {
	case empire.RequestWheelAdd:
		if len(names) >= rule.Slots {
			return fmt.Sprintf(empireWheelFull, rule.Slots), false, nil
		}
		if len(suit.MagicOptions) >= wire.MaxMagicOptionsPerItem {
			return empireSuitNoRoom, false, nil
		}
	case empire.RequestWheelRefresh:
		price, door, line = rule.Refresh, empireDoorWheelRefresh, empireWheelRefreshed
	case empire.RequestWheelReroll:
		price, door, line = rule.Reroll, empireDoorWheelReroll, empireWheelRerolled
	}
	if turn != empire.RequestWheelAdd && len(names) == 0 {
		return empireWheelEmpty, false, nil
	}
	// The dice are thrown before anything is taken.
	var rollErr error
	roll := func() uint32 {
		value, err := rt.AlchemyRoll()
		if err != nil {
			rollErr = err
		}
		return value
	}
	taken := map[string]bool{}
	for _, name := range names {
		taken[name] = true
	}
	var fresh []empire.WheelRoll
	var values []int
	switch turn {
	case empire.RequestWheelAdd:
		fresh = state.table.Roll(1, taken, roll)
	case empire.RequestWheelReroll:
		fresh = state.table.Roll(len(names), nil, roll)
	default:
		for _, name := range names {
			value, _ := state.table.RollValue(name, roll)
			values = append(values, value)
		}
	}
	if rollErr != nil {
		return empireSuitNoChance, false, nil
	}
	if turn != empire.RequestWheelRefresh && len(fresh) == 0 {
		return fmt.Sprintf(empireWheelFull, rule.Slots), false, nil
	}
	wheelIDs := map[uint16]bool{}
	for _, rows := range state.suit.wheel {
		for _, option := range rows {
			wheelIDs[option.ID] = true
		}
	}
	degree := rt.Alchemy.Items[suit.Codename].Degree()
	account := empireAccount(c)
	if refusal := rt.empireCoinsSpend(division, account, price.Coins); refusal != "" {
		return refusal, false, nil
	}
	changed, paid := rt.empireSuitChange(c, door, suit.Slot, price.Cost, func(item *inventory.Item) bool {
		// The turn was rolled for these bonuses: a suit that changed in
		// between is not charged for another one.
		now, at := state.suit.carried(state.table, *item)
		if !slices.Equal(now, names) {
			return false
		}
		if turn == empire.RequestWheelRefresh {
			for i, where := range at {
				item.MagicOptions[where] = uint64(values[i])<<32 | item.MagicOptions[where]&0xffffffff
			}
		}
		item.MagicOptions = slices.DeleteFunc(item.MagicOptions, func(encoded uint64) bool {
			return turn == empire.RequestWheelReroll && wheelIDs[uint16(encoded)] || rt.empireSuitAuthored(uint16(encoded))
		})
		if len(item.MagicOptions)+len(fresh) > wire.MaxMagicOptionsPerItem {
			return false
		}
		for _, bonus := range fresh {
			item.MagicOptions = append(item.MagicOptions, uint64(bonus.Value)<<32|uint64(state.suit.bonusRow(bonus.Option, degree).ID))
		}
		return true
	})
	if !paid {
		rt.empireCoinsRefund(division, account, price.Coins)
		return fmt.Sprintf(empireNeedsGold, empireAmount(price.Cost)), false, nil
	}
	log.WithFields(log.Fields{"character": c.Name, "turn": turn, "gold": price.Cost, "coins": price.Coins}).Info("empire: the wheel was turned")
	return line, true, []wire.Frame{empireItemFrame(changed)}
}

/*
================
Runtime.empireSuitAuthored

Whether an option id is the strength or the intellect a job suit is
authored with (strj, intj).
================
*/
func (rt *Runtime) empireSuitAuthored(id uint16) bool {
	option, known := rt.Alchemy.Magic[id]
	return known && (option.Tag == empireTagStrj || option.Tag == empireTagIntj)
}

/*
================
Runtime.empireSuitSpeedFactor

The movement factor of the wheel's speed bonus on the worn job suit: its
percent on top, 1 without one. Read off the item, so it follows the suit
on and off like the suit's stats.
================
*/
func (rt *Runtime) empireSuitSpeedFactor(c *enterworld.Character) float32 {
	for _, row := range c.MissionInventory {
		if row.Slot == enterworld.JobSuitSlot {
			return 1 + float32(combat.SuitMoveSpeedPercent(row, rt.deps.MagicOptionDefinitions()))/100
		}
	}
	return 1
}
