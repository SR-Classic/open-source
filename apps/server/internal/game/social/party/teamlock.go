/*
===========================================================================

teamlock.go - the party lane's seams for a team match

Port-only, not native. A Team Deathmatch (action/teammatch.go) deals its
players into two random teams: the party a player holds is left before
the teleport (Dismiss), and inside only players of one team may form a
party (PairLock, asked by membershipLocked for the two names of every
invitation and join). Without a lock installed nothing is refused.

===========================================================================
*/

package party

/*
==================
PairLock

Whether a and b may not come into one party now; a is the one who asks.
The owner of the lock tells the player why. Port-only, not native: a Team
Deathmatch keeps its two sides apart with it (action/teammatch.go), and
without a lock installed nothing is refused.
==================
*/
type PairLock func(divisionID, a, b string) bool

/*
==================
UsePairLock
==================
*/
func (r *Runtime) UsePairLock(fn PairLock) {
	if r != nil {
		r.pairLocked = fn
	}
}

/*
==================
Dismiss

Takes name out of the party he holds, as if he had left it himself.
Reports whether he held one. Port-only, not native: a Team Deathmatch
calls it right before its teleport (action/teammatch.go).
==================
*/
func (r *Runtime) Dismiss(divisionID, name string) bool {
	if r == nil {
		return false
	}
	session, _ := r.sessionByName(divisionID, name)
	return r.dropMember(divisionID, name, PartyLeaveReasonSecede, session)
}
