/*
===========================================================================

capstagefallback_test.go - what a monster of the cap level leaves under a stage

===========================================================================
*/
package action

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/world/capstage"
	"opensro.online/server/internal/testsupport/clientdata"
)

// The classes of degree 7, counted from 0: tier B and tier C.
const (
	degree7TierB = 19
	degree7TierC = 20
)

/*
================
TestCapStageEquipmentFallsBackOneTier

Port-only, not native: SRO_PROGRESSIVE_CAP. A level 60 monster rolls
degree 7 tier C. Off, the pick is untouched. At the stage of cap 60 a
fallback of 100 turns every such pick into tier B of the same kind, which
the stage's drop rule then admits; a fallback of 0 leaves nothing. A pick
the stage admits is never changed.
================
*/
func TestCapStageEquipmentFallsBackOneTier(t *testing.T) {
	clientdata.RequireGameData(t)
	const monsterLevel = 60
	rt, _, _, _ := newCombatTestRuntime(t, 1)
	items := shippedItems(t)
	rt.deps.(*enterworld.Deps).Items = items
	var seed uint32
	rt.DropRoll = func() (uint32, error) {
		seed = seed*1103515245 + 12345
		return seed >> 8, nil
	}
	stage := capstage.Stage{Level: monsterLevel, DropDegree: 7}
	fellBack := 0
	for range 200 {
		pick, ok := loot.SelectEquipment(0, degree7TierC, false, monsterLevel, rt.DropRoll)
		if !ok {
			continue
		}
		rt.CapStage = capstage.Stage{}
		if same, kept := rt.capStageEquipment(pick, monsterLevel); !kept || same != pick {
			t.Fatalf("the native game changed %s", pick.Codename)
		}
		rt.CapStage = stage
		if pick.Group != degree7TierC {
			// The native required-level step already gave tier B.
			if same, kept := rt.capStageEquipment(pick, monsterLevel); !kept || same != pick {
				t.Fatalf("the stage changed the admitted pick %s", pick.Codename)
			}
			continue
		}
		if _, kept := rt.capStageEquipment(pick, monsterLevel); kept {
			t.Fatalf("fallback 0 kept or replaced %s", pick.Codename)
		}
		rt.CapStage.FallbackPercent = 100
		got, kept := rt.capStageEquipment(pick, monsterLevel)
		if !kept {
			t.Fatalf("fallback 100 left nothing for %s", pick.Codename)
		}
		ref, _ := items.ItemRefByCodename(got.Codename)
		if got.Group != degree7TierB || got.Type != pick.Type || got.Level > monsterLevel || rt.CapStage.ExcludesDrop(capStageDrop(ref)) {
			t.Fatalf("%s fell back to %+v", pick.Codename, got)
		}
		if again, kept := rt.capStageEquipment(got, monsterLevel); !kept || again != got {
			t.Fatalf("an admitted pick %s was changed", got.Codename)
		}
		fellBack++
	}
	if fellBack == 0 {
		t.Fatal("no degree 7 tier C pick was rolled")
	}
}
