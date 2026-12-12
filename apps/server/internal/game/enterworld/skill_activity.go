/*
===========================================================================

skill_activity.go - what a skill row's activity column decides

===========================================================================
*/
package enterworld

// skillActivityQueued is the activity (column 8) of an ordinary cast;
// the server's cast start compares ref +0x65 with 2.
const skillActivityQueued uint8 = 2

/*
==================
HaltsWalk

Whether a cast of this row stops its caster's walk: the server's cast
start calls StopMove for activity 2. Instant
activities (imbues, speed skills) run beside the walk.
==================
*/
func (r SkillRow) HaltsWalk() bool {
	return r.QueuedActivity()
}

/*
==================
QueuedActivity

Whether the row is an ordinary queued cast (activity 2).
==================
*/
func (r SkillRow) QueuedActivity() bool {
	return r.ActionKind == skillActivityQueued
}
