/*
===========================================================================

itemrefs_cure_test.go - shipped cure items load their parameters

===========================================================================
*/

package enterworld

import "testing"

// The shipped rows pin the cure params (labels \uC0C1\uD0DC\uCE58\uB8CC\uAC00\uB2A5\uD0C0\uC785 / \uCE58\uB8CC\uAC00\uB2A5\uB808\uBCA8 /
// \uCE58\uB8CC\uD655\uB960 and the six \uCE58\uB8CC\uD3EC\uC778\uD2B8 columns): Param1..6 are columns 118..128.
func TestShippedCureItemsLoadTheirParams(t *testing.T) {
	items := sharedShippedItems(t)
	pill, ok := items.ItemRefByCodename("ITEM_ETC_CURE_RANDOM_01")
	if !ok {
		t.Fatal("universal pill row missing")
	}
	if pill.CureMask != 25145280 || pill.CureGradeSub != 3 || pill.CureChance != 100 {
		t.Fatalf("pill mask %d grade %d chance %d", pill.CureMask, pill.CureGradeSub, pill.CureChance)
	}
	all, ok := items.ItemRefByCodename("ITEM_ETC_CURE_ALL_01")
	if !ok {
		t.Fatal("level cure row missing")
	}
	if all.CureLevels != [6]int64{36, 36, 36, 36, 36, 36} {
		t.Fatalf("level cure points %v", all.CureLevels)
	}
}
