/*
===========================================================================

capstage_test.go - the tomb chain under a progressive cap stage

===========================================================================
*/
package simulation

import (
	"testing"

	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestTombChainAdmittedFollowsItsHighestMonster

Off (an admit that refuses nothing) the chain is installed as always. A
stage that refuses one chain monster refuses the chain; a stage at that
monster's level admits it. Codenames the template lacks are not this
check's business.
================
*/
func TestTombChainAdmittedFollowsItsHighestMonster(t *testing.T) {
	template := monster.TemplateFromParts(map[uint32]monster.MonsterRef{
		1: {RefObjID: 1, Codename: "MOB_TQ_EASTGUARDIAN", Level: 85},
		2: {RefObjID: 2, Codename: "MOB_TQ_SOUTHGUARDIAN", Level: 90},
		3: {RefObjID: 3, Codename: "MOB_FIELD", Level: 100},
	}, nil)
	below := func(cap uint8) func(uint8) bool {
		return func(level uint8) bool { return level <= cap }
	}
	if !TombChainAdmitted(template, func(uint8) bool { return true }) {
		t.Fatal("the native game left the chain out")
	}
	if TombChainAdmitted(template, below(60)) || TombChainAdmitted(template, below(89)) {
		t.Fatal("a stage below a chain monster kept the chain")
	}
	if !TombChainAdmitted(template, below(90)) {
		t.Fatal("a stage at the chain's highest monster left the chain out")
	}
	if !TombChainAdmitted(monster.TemplateFromParts(map[uint32]monster.MonsterRef{}, nil), below(1)) {
		t.Fatal("unknown codenames refused the chain")
	}
}
