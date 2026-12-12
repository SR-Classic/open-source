/*
===========================================================================

sookarena_capstage_test.go - the arena chest under a progressive cap stage

Port-only, not native (SRO_PROGRESSIVE_CAP). A cap stage decides what a
kill may leave; the arena's chest is drawn outside the loot tables, so it
has to ask the stage itself.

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
TestSookGearFollowsTheCapStage

A level-60 character's chest at cap stage 60 (degree 7, no third tier and
no Seal of Sun in it): no reward the stage excludes and no empty slot.
Without the stage the same draws do reach excluded pieces, which is what
makes the fixture a proof.
================
*/
func TestSookGearFollowsTheCapStage(t *testing.T) {
	clientdata.RequireGameData(t)
	stage := capstage.Stage{Level: 60, DropDegree: 7}
	for _, staged := range []bool{false, true} {
		c := instanceWorldTestCharacter(11, "CapSixty")
		rt, _ := sookFixture(t, c)
		rt.enterSookArena(testDivision, c)
		level := int64(60)
		c.Level = &level
		items := enterworld.NewTextdataItems(gamedatatest.TextdataDir(t))
		rt.deps.(*enterworld.Deps).Items = items
		if staged {
			rt.CapStage = stage
		}
		n := uint32(29)
		rt.DropRoll = func() (uint32, error) { n = n*1664525 + 1013904223; return n >> 17, nil }
		excluded, empty := 0, 0
		const draws = 600
		for draw := range draws {
			// Index 0 of each twelve is always a gear slot.
			item, ok := rt.arenaReward(rt.sookRun(testDivision, c), c, 1+draw%5, 12*draw)
			if !ok {
				empty++
				continue
			}
			if ref, found := items.ItemRefByCodename(item.Codename); found && stage.ExcludesDrop(capStageDrop(ref)) {
				excluded++
			}
		}
		if !staged && excluded == 0 {
			t.Fatal("no level-60 draw reached a piece the stage excludes; the fixture proves nothing")
		}
		if staged && (excluded != 0 || empty != 0) {
			t.Fatalf("cap stage 60: %d excluded rewards, %d empty slots of %d", excluded, empty, draws)
		}
	}
}
