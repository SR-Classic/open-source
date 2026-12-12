/*
===========================================================================

levelraised_test.go - the grant's report of a new highest level

Port-only, not native (Runtime.LevelRaised, the achievements' level goals
behind SRO_SR_CLASSIC_ACHIEVEMENTS).

===========================================================================
*/

package progression

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
TestLevelRaisedReportsOnlyANewHighest

A grant that walks level 1 to 3 reports the rise once, from 1 to 3; a
grant that only regains levels below the MaxLevel watermark reports
nothing; without a listener the grant is unchanged.
================
*/
func TestLevelRaisedReportsOnlyANewHighest(t *testing.T) {
	type rise struct{ from, to int64 }
	var rises []rise
	listen := func(rt *Runtime) {
		rt.LevelRaised = func(_ *enterworld.Character, from, to int64) {
			rises = append(rises, rise{from, to})
		}
	}

	character := levelupTestCharacter()
	character.Experience = int64Ptr(50)
	rt := newTestRuntime(character)
	listen(rt)
	rt.GrantExperience(character, 550, 0, 0)
	if *character.Level != 3 || len(rises) != 1 || rises[0] != (rise{1, 3}) {
		t.Fatalf("level %d, rises %v, want one rise 1 to 3", *character.Level, rises)
	}

	rises = nil
	regained := levelupTestCharacter()
	regained.Experience = int64Ptr(50)
	regained.MaxLevel = int64Ptr(5)
	rt = newTestRuntime(regained)
	listen(rt)
	rt.GrantExperience(regained, 550, 0, 0)
	if *regained.Level != 3 || len(rises) != 0 {
		t.Fatalf("a regain below the watermark reported %v", rises)
	}

	quiet := levelupTestCharacter()
	quiet.Experience = int64Ptr(50)
	newTestRuntime(quiet).GrantExperience(quiet, 550, 0, 0)
	if *quiet.Level != 3 {
		t.Fatalf("without a listener the grant reached level %d", *quiet.Level)
	}
}
