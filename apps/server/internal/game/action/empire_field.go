/*
===========================================================================

empire_field.go - field workers at a town's board

Port-only, not native (game/empire/field.go has the rules). Field workers
feed a town's market, so they exist only while the markets are on
(SRO_SR_CLASSIC_EMPIRE_MARKET) and the table sells them (FIELD rows).

A harvest is paid for after the book has written that it left the
stores, so nothing is ever paid twice. A town takes a whole harvest
(a full market must not lock other players out). What
it pays for a piece is a share of its normal price that the table keeps
below what the town sells it for, sliding down to a floor the fuller the
town's stock is: a player sells cheap now or keeps the goods in store and
waits for traders to empty the town.

===========================================================================
*/

package action

import (
	"fmt"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
)

// The field workers' doors on a character's record.
const (
	empireDoorHireField = "empire-hire-field"
	empireDoorHarvest   = "empire-harvest"
)

// The lines of the field workers.
const (
	empireFieldHired  = "Field worker %d is hired in %s."
	empireFieldNoMore = "You have every field worker this town offers."
	empireFieldOff    = "This town has no fields."
	empireFieldEmpty  = "Your fields have nothing to deliver yet."
	empireFieldPaid   = "The market bought %s %s trade goods at %s gold each. You receive %s gold."
)

/*
================
empireRuntime.fieldRule
================
*/
func (state *empireRuntime) fieldRule() empire.FieldRule {
	return empire.FieldRule{PerHour: state.table.Settings.FieldPerHour, StorageHours: state.table.Settings.FieldStorageHours,
		IntervalMs: state.table.Settings.FieldIntervalMs}
}

/*
================
empireRuntime.fieldPayRule

The table's pay shares as the market's factors.
================
*/
func (state *empireRuntime) fieldPayRule() empire.FieldPay {
	settings := state.table.Settings
	return empire.FieldPay{Full: settings.FieldPayPercent * empire.FactorBase / 100,
		Floor: settings.FieldPayFloorPercent * empire.FactorBase / 100}
}

/*
================
empireRuntime.fieldPay

What a town pays for one piece of a harvest at a pay factor: that share
of the goods' normal price.
================
*/
func (state *empireRuntime) fieldPay(town, factor int) int64 {
	return state.prices[town] * int64(factor) / empire.FactorBase
}

/*
================
Runtime.empireHireField

Hires the account's next field worker of this town for its price.
================
*/
func (rt *Runtime) empireHireField(division string, c *enterworld.Character, town empire.Town) (string, bool) {
	state := rt.empire
	if state.market == nil || len(state.table.FieldCosts) == 0 {
		return empireFieldOff, false
	}
	account := empireAccount(c)
	owned := len(state.book.Fields(division, account, town.ID))
	if owned >= len(state.table.FieldCosts) {
		return empireFieldNoMore, false
	}
	var field empire.Field
	if refusal := rt.empirePaid(c, empireDoorHireField, state.table.FieldCosts[owned], func() (err error) {
		// The book hires only the field worker of the number that was priced.
		field, err = state.book.HireField(division, account, town.ID, owned+1, rt.Now().UnixMilli())
		return err
	}); refusal != "" {
		return refusal, false
	}
	log.WithFields(log.Fields{"character": c.Name, "town": town.Key, "field": field.Number, "gold": state.table.FieldCosts[owned]}).
		Info("empire: a field worker was hired")
	return fmt.Sprintf(empireFieldHired, field.Number, town.Name), true
}

/*
================
Runtime.empireHarvest

Delivers the harvest of the account's fields in this town to its market
and pays for what the market took.
================
*/
func (rt *Runtime) empireHarvest(division string, c *enterworld.Character, town empire.Town) (string, bool) {
	state := rt.empire
	if state.market == nil || len(state.table.FieldCosts) == 0 {
		return empireFieldOff, false
	}
	account, now := empireAccount(c), rt.Now().UnixMilli()
	factor := 0
	taken, err := state.book.Harvest(division, account, town.ID, state.fieldRule(), now, func(pieces int) int {
		factor = state.market.Supply(town.ID, pieces, state.fieldPayRule(), now)
		return pieces
	})
	if err != nil {
		log.WithError(err).WithField("character", c.Name).Error("empire: a harvest was not written")
		return empireNotWritten, false
	}
	if taken == 0 {
		return empireFieldEmpty, false
	}
	each := state.fieldPay(town.ID, factor)
	gold := int64(taken) * each
	if gold > 0 && !rt.empireGold(c, empireDoorHarvest, gold) {
		log.WithFields(log.Fields{"character": c.Name, "pieces": taken, "gold": gold}).Error("empire: a delivered harvest could not be paid")
	}
	log.WithFields(log.Fields{"character": c.Name, "town": town.Key, "taken": taken, "factor": factor, "gold": gold}).Info("empire: a harvest was delivered")
	return fmt.Sprintf(empireFieldPaid, empireAmount(int64(taken)), town.Name, empireAmount(each), empireAmount(gold)), true
}
