/*
===========================================================================

timebomb_hostility_test.go - a time bomb going off turns its bearer on the
player who armed it

===========================================================================
*/

package action

import (
	"testing"

	"opensro.online/server/internal/game/abnormal"
	"opensro.online/server/internal/game/enterworld"
)

/*
================
TestTimeBombDetonationTurnsTheMonsterOnItsSource

A monster carries a time bomb armed by a player it never fought. The bomb
goes off at its natural end: the detonation is published (0xB3C6 type 4),
the monster loses the bomb's damage, and the player is now its opponent.
================
*/
func TestTimeBombDetonationTurnsTheMonsterOnItsSource(t *testing.T) {
	rt, clock, c, target := newCombatTestRuntime(t, 100000)
	source := enterworld.ObjectIDForCharacter(c)
	before, _ := rt.Monsters.Get(testDivision, target.Gid)
	if before.Opponents[0].GID == source || before.Opponents[1].GID == source {
		t.Fatal("the fixture's monster already fights the player")
	}
	const bombMs, bombDamage = 5000, 50
	seedMonsterAbnormal(t, rt, target.Gid, abnormal.Record{Status: abnormal.TimeBomb, Level: 1, DurationMs: bombMs,
		Damage1C: bombDamage, SourceGID: source, SourceName: c.Name}, source)

	detonated := false
	for _, batch := range rt.advanceMonsterAbnormals(clock.NowMs() + bombMs + 1) {
		for _, frame := range batch.Frames {
			if frame.Opcode == 0xB3C6 && len(frame.Payload) > 0 && frame.Payload[0] == 4 {
				detonated = true
			}
		}
	}
	if !detonated {
		t.Fatal("the bomb's natural end published no detonation")
	}
	after, _ := rt.Monsters.Get(testDivision, target.Gid)
	if after.CurrentHP != before.CurrentHP-bombDamage {
		t.Fatalf("monster HP %d, want %d less than %d", after.CurrentHP, bombDamage, before.CurrentHP)
	}
	if after.Opponents[0].GID != source && after.Opponents[1].GID != source {
		t.Fatalf("the monster does not fight the player who armed the bomb: %+v", after.Opponents)
	}
}
