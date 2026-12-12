/*
===========================================================================

unique_states_test.go - a unique's timeline keeps its spawn and its death

===========================================================================
*/
package simulation

import "testing"

/*
================
TestUniqueTimelineKeepsTheDeathTime

A death stamps the time and ends the live count; a later spawn makes the
unique alive again and keeps the old death time for the reader to ignore.
A death of a unique that never spawned here is not recorded.
================
*/
func TestUniqueTimelineKeepsTheDeathTime(t *testing.T) {
	state := &divisionMonsterState{}
	state.markUniqueDeath(7, 500)
	if len(state.uniqueTimes) != 0 {
		t.Fatal("a death without a spawn created a timeline")
	}
	state.markUniqueSpawn(7, 25000, 1000)
	line := state.uniqueTimes[7]
	if line.live != 1 || line.spawnedAtMs != 1000 || line.diedAtMs != 0 {
		t.Fatalf("after the spawn the timeline is %+v", *line)
	}
	state.markUniqueDeath(7, 4000)
	if line.live != 0 || line.diedAtMs != 4000 || line.spawnedAtMs != 1000 {
		t.Fatalf("after the death the timeline is %+v", *line)
	}
	state.markUniqueSpawn(7, 25000, 9000)
	if line.live != 1 || line.spawnedAtMs != 9000 {
		t.Fatalf("after the respawn the timeline is %+v", *line)
	}
}
