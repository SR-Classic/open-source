/*
===========================================================================

capstagedrops_test.go - an item reference as a progressive cap stage sees it

===========================================================================
*/
package action

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/capstage"
)

/*
================
TestCapStageDropReadsDegreeTierAndSeal

Equipment class 19..21 is degree 7, tiers A, B, C; rarity 2 makes the same
classes Star, Moon, Sun. The class of an alchemy stone is its degree. A
potion has no degree whatever its class says.
================
*/
func TestCapStageDropReadsDegreeTierAndSeal(t *testing.T) {
	ref := func(typeIDs [4]int64, class, rarity float64) *enterworld.ItemRef {
		fields := map[string]float64{"itemClass": class, "rarity": rarity}
		return &enterworld.ItemRef{TypeIDs: typeIDs, NativeFields: enterworld.NewNativeFields(fields)}
	}
	sword, stone, potion := [4]int64{3, 1, 6, 2}, [4]int64{3, 3, 11, 1}, [4]int64{3, 3, 1, 1}
	for name, tc := range map[string]struct {
		ref  *enterworld.ItemRef
		want capstage.Drop
	}{
		"degree 7 A":    {ref(sword, 19, 0), capstage.Drop{Degree: 7, Equipment: true}},
		"degree 7 C":    {ref(sword, 21, 0), capstage.Drop{Degree: 7, Equipment: true, Tier: 2}},
		"degree 7 Moon": {ref(sword, 20, 2), capstage.Drop{Degree: 7, Equipment: true, Sealed: true, Tier: 1}},
		"degree 8 Sun":  {ref(sword, 24, 2), capstage.Drop{Degree: 8, Equipment: true, Sealed: true, Tier: 2}},
		"stone":         {ref(stone, 8, 0), capstage.Drop{Degree: 8}},
		"potion":        {ref(potion, 11, 0), capstage.Drop{}},
		"nothing":       {nil, capstage.Drop{}},
	} {
		if got := capStageDrop(tc.ref); got != tc.want {
			t.Fatalf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
	stage := capstage.Stage{Level: 60, DropDegree: 7}
	if !stage.ExcludesDrop(capStageDrop(ref(sword, 21, 0))) || stage.ExcludesDrop(capStageDrop(ref(sword, 20, 2))) {
		t.Fatal("stage 60 kept tier C or refused the Seal of Moon of its degree")
	}
}
