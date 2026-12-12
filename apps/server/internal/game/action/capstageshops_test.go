/*
===========================================================================

capstageshops_test.go - the shelves a progressive cap stage leaves the NPCs

===========================================================================
*/
package action

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/capstage"
	"opensro.online/server/internal/testsupport/clientdata"
	"opensro.online/server/internal/testsupport/gamedatatest"
)

/*
================
TestCapStageShelvesStopBelowTheStageDegree

Port-only, not native: SRO_PROGRESSIVE_CAP. Off, the shipped shops sell
equipment up to degree 9. At the stage of cap 60 (degree 7) the shelves
hold degree 6 and nothing higher, every piece of the first tier, and the
goods that are not equipment are all still there. The thinned shelves
have closed their gaps.
================
*/
func TestCapStageShelvesStopBelowTheStageDegree(t *testing.T) {
	clientdata.RequireGameData(t)
	nativeSize := map[int32]int{}
	shelves := func(stage capstage.Stage) (top, higherTiers, others int) {
		rt, _, _, _ := newCombatTestRuntime(t, 1)
		rt.deps.(*enterworld.Deps).Items = shippedItems(t)
		rt.CapStage = stage
		if err := rt.ConfigureCommerce(gamedatatest.TextdataDir(t), nil); err != nil {
			t.Fatal(err)
		}
		for tab, offers := range rt.Commerce.Tabs {
			if !stage.Active() {
				nativeSize[tab] = len(offers)
			}
			for slot, offer := range offers {
				// A shelf the stage thinned has no gap left.
				if len(offers) < nativeSize[tab] && int(offer.Slot) != slot {
					t.Fatalf("tab %d: place %d holds slot %d", tab, slot, offer.Slot)
				}
				good := capStageDrop(offer.Ref)
				if !good.Equipment || good.Degree == 0 {
					others++
					continue
				}
				top = max(top, good.Degree)
				if good.Tier != 0 {
					higherTiers++
				}
			}
		}
		return top, higherTiers, others
	}
	nativeTop, _, nativeOthers := shelves(capstage.Stage{})
	if nativeTop != 9 {
		t.Fatalf("the native shops stop at degree %d, want 9", nativeTop)
	}
	top, higherTiers, others := shelves(capstage.Stage{Level: 60, DropDegree: 7})
	if top != 6 || higherTiers != 0 {
		t.Fatalf("stage 60 shelves: top degree %d, %d pieces above the first tier", top, higherTiers)
	}
	if others != nativeOthers {
		t.Fatalf("stage 60 changed the other goods: %d, native %d", others, nativeOthers)
	}
}
