/*
===========================================================================

jobsuitbound.go - a job suit stays on its account

Port-only, not native (on with the Empire's suit
levels, SRO_SR_CLASSIC_EMPIRE_SUIT). A job suit carries the levels its
account paid Empire coins for (empire_suit.go), and coins are counted per
account. So that no account can spend its coins on another one's suit,
every job suit - the ones players held before the rule too - is bound to
the account that holds it and never passes to another player.

The doors that would hand a suit over stay shut: the exchange window, the
stall and the market (Tradeable), the ground (a drop from the bag or from
a companion's bag, and the death drop), a companion's bag, and the guild
warehouse. The doors within the account stay open: the account's own
warehouse, which all its characters share, and the way out of the guild
warehouse for a suit that lay there before the rule, which could never
leave otherwise. Selling to an NPC merchant stays open too: the sale
destroys the suit, and the buyback bench is the seller's own.

The rule reads the item's type (enterworld.JobSuitJob), not a mark on the
item, so it binds every suit at once and no saved item changes. With the
suit levels off every suit moves as native.

===========================================================================
*/

package action

import "opensro.online/server/internal/game/enterworld"

/*
================
Runtime.jobSuitBound

Whether an item of these type flags is a job suit bound to its account:
true only while the Empire's suit levels are on.
================
*/
func (rt *Runtime) jobSuitBound(typeFlags uint16) bool {
	return rt.empire != nil && rt.empire.suit != nil && enterworld.JobSuitJob(typeFlags) != 0
}
