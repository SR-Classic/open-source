/*
===========================================================================

climbs.go - how many climbs an account has left today

Port-only, not native (the Tower of Death, tower.go:
three climbs a day per account). The count belongs to the account, so an
alt adds none, and to the UTC day, as the Survival Arena's entries do.
These are the pure rules: what a count from another day is worth, spending
one climb and giving one back when the way in failed. Who keeps the count
is the caller's (action/tower.go).

===========================================================================
*/

package tower

import "time"

// secondsPerDay turns a Unix time into a UTC day number.
const secondsPerDay = 86400

/*
================
Day

The UTC day of now, independent of the host's time zone.
================
*/
func Day(now time.Time) int32 {
	return int32(now.UTC().Unix() / secondsPerDay)
}

/*
================
NextDay

When the day after now begins: when the count starts anew.
================
*/
func NextDay(now time.Time) time.Time {
	return time.Unix(int64(Day(now)+1)*secondsPerDay, 0)
}

/*
================
ClimbsUsed

The climbs spent today; a count from an earlier day has none.
================
*/
func ClimbsUsed(day int32, climbs uint8, now time.Time) uint8 {
	if day != Day(now) {
		return 0
	}
	return climbs
}

/*
================
AdmitClimb

Spends one of the day's climbs against limit. A refusal returns the count
unchanged.
================
*/
func AdmitClimb(day int32, climbs uint8, limit int, now time.Time) (int32, uint8, bool) {
	used := ClimbsUsed(day, climbs, now)
	if int(used) >= limit {
		return day, climbs, false
	}
	return Day(now), used + 1, true
}

/*
================
RefundClimb

Gives back the climb spent on spentDay when the way in failed afterwards.
Another character of the account may have entered in between, so one climb
is taken off the current count; a count of a later day is left alone.
================
*/
func RefundClimb(day int32, climbs uint8, spentDay int32) uint8 {
	if day != spentDay || climbs == 0 {
		return climbs
	}
	return climbs - 1
}
