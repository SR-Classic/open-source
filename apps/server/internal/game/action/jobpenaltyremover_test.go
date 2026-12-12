/*
===========================================================================

jobpenaltyremover_test.go - the Job Penalty Remover (port-only, not native)

===========================================================================
*/

package action

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

const (
	// The scroll's bag slot in these tests.
	jobRemoverTestSlot = 26
	// A former hunter's wait: three days and two hours left.
	jobRemoverTestWaitMs = (3*24 + 2) * 60 * 60 * 1000
)

/*
================
jobRemoverRef

The scroll's row as the shard's item table carries it, with no level
requirement (the fixture character is level 1 until a join needs 20).
================
*/
func jobRemoverRef() *enterworld.ItemRef {
	return &enterworld.ItemRef{RefObjID: 7000523, Codename: JobPenaltyRemoverItem, TypeIDs: [4]int64{3, 3, 13, 13}, Country: 3,
		ReqQuadTypes: [4]int64{1, -1, -1, -1}, ReqQuadValues: [4]int64{1, 0, 0, 0},
		NativeFields: enterworld.NewNativeFields(map[string]float64{"canUse": 1})}
}

/*
================
jobRemoverFixture

A level 20 character without a job beside the trader guild, waiting out a
former hunter's penalty, with two scrolls in the bag and the switch on.
================
*/
func jobRemoverFixture(t *testing.T) (*Runtime, *fakeClock, *enterworld.Character) {
	t.Helper()
	c := testCharacter()
	level := int64(20)
	c.Level = &level
	items := testItems()
	ref := jobRemoverRef()
	items[ref.Codename] = ref
	c.MissionInventory = append(c.MissionInventory, enterworld.InventoryRow{Slot: jobRemoverTestSlot,
		RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), StackCount: 2})
	rt, clock := newTestRuntime(c, items)
	rt.NpcRoster = []simulation.NpcDef{{ObjectID: jobTestNpc, RefObjID: 3011, Codename: "NPC_CH_DOCTOR", TalkFlags: 1,
		Services:      simulation.NpcServicesForCodename("NPC_CH_DOCTOR"),
		AuthoredSpawn: true, Spawn: simulation.SeedWorldState(c).Spawn}}
	rt.NpcSpawn.Enabled = true
	rt.Selected.Set(testDivision, c.Name, jobTestNpc)
	rt.JobPenaltyRemover = true
	c.Job = domain.CharacterJob{RejoinAtMs: clock.Now().UnixMilli() + jobRemoverTestWaitMs}
	return rt, clock, c
}

/*
================
useJobRemover

One 0x75BD for the fixture's scroll slot.
================
*/
func useJobRemover(rt *Runtime, c *enterworld.Character) OpResult {
	payload := []byte{jobRemoverTestSlot, 0, 0}
	binary.LittleEndian.PutUint16(payload[1:], jobRemoverRef().TypeFlags())
	return rt.HandleItemUse(testDivision, c, payload)
}

/*
================
jobRemoverCount
================
*/
func jobRemoverCount(c *enterworld.Character) int64 {
	total := int64(0)
	for _, row := range c.MissionInventory {
		if row.Codename == JobPenaltyRemoverItem {
			total += row.StackCount
		}
	}
	return total
}

/*
================
joinTraders
================
*/
func joinTraders(rt *Runtime, c *enterworld.Character) OpResult {
	return rt.HandleJobJoin(testDivision, c, wire.NewWriter(5).U32(jobTestNpc).U8(domain.JobTrader).Payload())
}

/*
================
TestJobPenaltyRemoverEndsTheWaitAndIsSpent

The guild names the time left and the scroll; one use ends the wait and
spends one scroll; the join goes through at once.
================
*/
func TestJobPenaltyRemoverEndsTheWaitAndIsSpent(t *testing.T) {
	rt, _, c := jobRemoverFixture(t)
	out := joinTraders(rt, c)
	want := wire.NotificationFrame(fmt.Sprintf(jobPenaltyWaitLine, "3 days 2 hours"))
	if len(out.Frames) != 2 || !bytes.Equal(out.Frames[0].Payload, []byte{2, jobErrRejoinWait}) ||
		!bytes.Equal(out.Frames[1].Payload, want.Payload) {
		t.Fatalf("the waiting join: %+v", out.Frames)
	}
	result := useJobRemover(rt, c)
	if c.Job.RejoinAtMs != 0 || jobRemoverCount(c) != 1 || result.Frames[0].Opcode != wire.OpItemUseResponse {
		t.Fatalf("wait %d, scrolls %d, frames %+v; want no wait and one scroll left", c.Job.RejoinAtMs, jobRemoverCount(c), result.Frames)
	}
	if out := joinTraders(rt, c); out.Frames[0].Payload[0] != 1 || c.Job.Type != domain.JobTrader {
		t.Fatalf("the join after the scroll: %x, job %+v", out.Frames[0].Payload, c.Job)
	}
}

/*
================
TestJobPenaltyRemoverRefusesAndKeepsTheScroll

In a job the scroll asks to leave it first; without a wait it says there
is none; either way nothing changes and the scroll stays.
================
*/
func TestJobPenaltyRemoverRefusesAndKeepsTheScroll(t *testing.T) {
	rt, clock, c := jobRemoverFixture(t)
	wait := c.Job.RejoinAtMs
	c.Job.Type, c.Job.Grade = domain.JobTrader, 1
	if result := useJobRemover(rt, c); !resetRefused(result, jobPenaltyInJobLine) || jobRemoverCount(c) != 2 || c.Job.RejoinAtMs != wait {
		t.Fatalf("in a job: %+v, scrolls %d", result.Frames, jobRemoverCount(c))
	}
	c.Job = domain.CharacterJob{}
	if result := useJobRemover(rt, c); !resetRefused(result, jobPenaltyNoWaitLine) || jobRemoverCount(c) != 2 {
		t.Fatalf("without a wait: %+v, scrolls %d", result.Frames, jobRemoverCount(c))
	}
	// A wait that ran out by itself is no wait either.
	c.Job.RejoinAtMs = clock.Now().UnixMilli()
	if result := useJobRemover(rt, c); !resetRefused(result, jobPenaltyNoWaitLine) || jobRemoverCount(c) != 2 {
		t.Fatalf("an ended wait: %+v, scrolls %d", result.Frames, jobRemoverCount(c))
	}
}

/*
================
TestJobPenaltyRemoverOffIsNative

With the switch off the scroll serves no family and the guild's refusal
is the native notice alone.
================
*/
func TestJobPenaltyRemoverOffIsNative(t *testing.T) {
	rt, _, c := jobRemoverFixture(t)
	rt.JobPenaltyRemover = false
	wait := c.Job.RejoinAtMs
	useJobRemover(rt, c)
	if c.Job.RejoinAtMs != wait || jobRemoverCount(c) != 2 {
		t.Fatalf("the scroll worked with the switch off: wait %d, scrolls %d", c.Job.RejoinAtMs, jobRemoverCount(c))
	}
	if out := joinTraders(rt, c); len(out.Frames) != 1 || !bytes.Equal(out.Frames[0].Payload, []byte{2, jobErrRejoinWait}) {
		t.Fatalf("the native refusal: %+v", out.Frames)
	}
}

/*
================
TestWaitTextNamesTheTwoLargestUnits
================
*/
func TestWaitTextNamesTheTwoLargestUnits(t *testing.T) {
	const minute, hour, day = 60 * 1000, 60 * 60 * 1000, 24 * 60 * 60 * 1000
	for _, tc := range []struct {
		ms   int64
		want string
	}{
		{7 * day, "7 days"},
		{6*day + 23*hour + 59*minute, "6 days 23 hours"},
		{6*day + 23*hour + 59*minute + 1, "7 days"},
		{6*day + 23*hour, "6 days 23 hours"},
		{day + hour, "1 day 1 hour"},
		{5*hour + 12*minute, "5 hours 12 minutes"},
		{2 * hour, "2 hours"},
		{minute + 1, "2 minutes"},
		{1, "1 minute"},
	} {
		if got := waitText(tc.ms); got != tc.want {
			t.Fatalf("waitText(%d) = %q, want %q", tc.ms, got, tc.want)
		}
	}
}
