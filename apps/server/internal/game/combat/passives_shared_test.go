/*
===========================================================================

passives_shared_test.go - the shard's own mastery passives do not add up

===========================================================================
*/

package combat

import (
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/paramkeeper"
	"opensro.online/server/internal/game/skillbalance"
)

/*
================
damagePassive
================
*/
func damagePassive(id uint32, physical, magical uint32) enterworld.SkillRow {
	row := enterworld.SkillRow{ID: id, Group: id, Level: 1}
	row.PassiveParameters.Pinned = true
	row.PassiveParameters.Dru = [2]uint32{physical, magical}
	return row
}

/*
================
damageRateSum
================
*/
func damageRateSum(writes []paramkeeper.Write, parameter uint16) float32 {
	var sum float32
	for _, write := range writes {
		if write.Parameter == parameter {
			sum += write.Value
		}
	}
	return sum
}

/*
================
TestOwnMasteryPassivesDoNotAddUp

Two of the shard's own passives give the stronger one's rate once; an
original passive beside them still adds its own.
================
*/
func TestOwnMasteryPassivesDoNotAddUp(t *testing.T) {
	c := &domain.Character{}
	own := []enterworld.SkillRow{damagePassive(skillbalance.OwnSkillFirst, 5, 5), damagePassive(skillbalance.OwnSkillFirst+1, 8, 3)}
	writes, _, err := learnedPassivesFrom(c, own, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for parameter, want := range map[uint16]float32{0x80: 8, 0x81: 8, 0x82: 5, 0x83: 5} {
		if got := damageRateSum(writes, parameter); got != want {
			t.Errorf("parameter 0x%x: %v, want %v", parameter, got, want)
		}
	}
	writes, _, err = learnedPassivesFrom(c, append(own, damagePassive(142, 1, 0)), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := damageRateSum(writes, 0x80); got != 9 {
		t.Errorf("with an original passive: %v, want 9", got)
	}
	writes, _, _ = learnedPassivesFrom(c, []enterworld.SkillRow{damagePassive(142, 1, 0), damagePassive(143, 2, 0)}, nil, 0)
	if got := damageRateSum(writes, 0x80); got != 3 {
		t.Errorf("original passives: %v, want their sum 3", got)
	}
}
