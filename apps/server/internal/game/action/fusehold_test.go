/*
===========================================================================

fusehold_test.go - a held fuse rolls only when its time has passed

===========================================================================
*/

package action

import (
	"testing"
	"time"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/wire"
)

const fuseHoldTestMs = 2000

/*
================
fuseHoldFixture

The alchemy fixture with three elixirs, a clock the test moves, and the
frames the tick pushed to the character.
================
*/
type fuseHoldFixture struct {
	rt        *Runtime
	character *enterworld.Character
	now       time.Time
	pushed    []wire.Frame
	rolls     int
}

func newFuseHoldFixture(holdMs int64) *fuseHoldFixture {
	f := &fuseHoldFixture{now: time.UnixMilli(1_000_000)}
	f.rt, f.character = alchemyRuntime()
	f.character.MissionInventory[1].StackCount = 3
	f.rt.FuseTimeMs = holdMs
	f.rt.Now = func() time.Time { return f.now }
	f.rt.AlchemyRoll = func() (uint32, error) {
		f.rolls++
		return 0, nil
	}
	f.rt.PushCharacterFrames = func(_, _ string, frames []wire.Frame) { f.pushed = append(f.pushed, frames...) }
	return f
}

/*
================
fuseHoldFixture.fuse / elixirs / advance
================
*/
func (f *fuseHoldFixture) fuse() []wire.Frame {
	return f.rt.HandleAlchemyReinforce(testDivision, f.character, []byte{2, 20, 21})
}

func (f *fuseHoldFixture) elixirs() int64 {
	for _, row := range f.character.MissionInventory {
		if row.Slot == 21 {
			return row.StackCount
		}
	}
	return 0
}

func (f *fuseHoldFixture) advance(ms int64) {
	f.now = f.now.Add(time.Duration(ms) * time.Millisecond)
	f.rt.advanceFuseJobs(f.now.UnixMilli())
}

/*
================
TestFuseHoldOffAnswersAtOnce

Native: the request is rolled and answered when it arrives.
================
*/
func TestFuseHoldOffAnswersAtOnce(t *testing.T) {
	f := newFuseHoldFixture(0)
	frames := f.fuse()
	if len(frames) == 0 || frames[len(frames)-1].Payload[0] != 1 || f.elixirs() != 2 || f.rolls == 0 {
		t.Fatalf("native fuse: %+v, %d elixirs, %d rolls", frames, f.elixirs(), f.rolls)
	}
}

/*
================
TestFuseHoldRollsOnlyWhenItsTimeHasPassed

The request is announced as charging and nothing is drawn or spent until
the hold is over; then the ordinary answer is pushed.
================
*/
func TestFuseHoldRollsOnlyWhenItsTimeHasPassed(t *testing.T) {
	f := newFuseHoldFixture(fuseHoldTestMs)
	frames := f.fuse()
	want := []byte{fuseCharging, 0xD0, 0x07, 0xE8, 0x03}
	if len(frames) != 1 || frames[0].Opcode != alchemy.OpReinforceResult || string(frames[0].Payload) != string(want) {
		t.Fatalf("announcement: %+v", frames)
	}
	f.advance(fuseHoldTestMs - 1)
	if f.rolls != 0 || f.elixirs() != 3 || len(f.pushed) != 0 {
		t.Fatalf("a held fuse acted early: %d rolls, %d elixirs, %+v", f.rolls, f.elixirs(), f.pushed)
	}
	f.advance(1)
	if f.rolls == 0 || f.elixirs() != 2 || len(f.pushed) == 0 || f.pushed[len(f.pushed)-1].Opcode != alchemy.OpReinforceResult {
		t.Fatalf("a due fuse did not run: %d rolls, %d elixirs, %+v", f.rolls, f.elixirs(), f.pushed)
	}
}

/*
================
TestFuseHoldTakesOneFuseAtATime

A second request during the hold is neither held nor answered, so no
client can fuse faster than the hold.
================
*/
func TestFuseHoldTakesOneFuseAtATime(t *testing.T) {
	f := newFuseHoldFixture(fuseHoldTestMs)
	f.fuse()
	f.advance(500)
	if frames := f.fuse(); len(frames) != 0 {
		t.Fatalf("a second fuse was answered: %+v", frames)
	}
	f.advance(fuseHoldTestMs)
	if f.elixirs() != 2 {
		t.Fatalf("%d elixirs left, want one fuse spent", f.elixirs())
	}
	f.advance(fuseHoldTestMs)
	if f.elixirs() != 2 {
		t.Fatalf("the ignored fuse ran later: %d elixirs left", f.elixirs())
	}
}

/*
================
TestFuseHoldCancelsOnlyInItsFirstHalf

A cancel in time drops the fuse unrolled and answers the bare failure; a
late one is ignored and the fuse runs.
================
*/
func TestFuseHoldCancelsOnlyInItsFirstHalf(t *testing.T) {
	f := newFuseHoldFixture(fuseHoldTestMs)
	f.fuse()
	f.advance(fuseHoldTestMs/2 - 1)
	frames := f.rt.HandleAlchemyReinforce(testDivision, f.character, []byte{0})
	if len(frames) != 1 || frames[0].Opcode != alchemy.OpReinforceResult || len(frames[0].Payload) != 1 || frames[0].Payload[0] != 0 {
		t.Fatalf("answer to a cancel in time: %+v", frames)
	}
	f.advance(fuseHoldTestMs)
	if f.rolls != 0 || f.elixirs() != 3 || len(f.pushed) != 0 {
		t.Fatalf("a cancelled fuse ran: %d rolls, %d elixirs", f.rolls, f.elixirs())
	}

	f.fuse()
	f.advance(fuseHoldTestMs / 2)
	if frames := f.rt.HandleAlchemyReinforce(testDivision, f.character, []byte{0}); len(frames) != 0 {
		t.Fatalf("a late cancel was answered: %+v", frames)
	}
	f.advance(fuseHoldTestMs / 2)
	if f.elixirs() != 2 {
		t.Fatalf("a fuse past its cancel time did not run: %d elixirs", f.elixirs())
	}
}

/*
================
TestFuseHoldRefusesAHopelessRequestAtOnce

A request that cannot reach its roll is refused when it arrives: no hold,
no announcement.
================
*/
func TestFuseHoldRefusesAHopelessRequestAtOnce(t *testing.T) {
	f := newFuseHoldFixture(fuseHoldTestMs)
	frames := f.rt.HandleAlchemyReinforce(testDivision, f.character, []byte{2, 20, 30})
	if len(frames) != 1 || frames[0].Payload[0] == fuseCharging {
		t.Fatalf("answer to a request with an empty slot: %+v", frames)
	}
	f.advance(fuseHoldTestMs)
	if f.rolls != 0 || len(f.pushed) != 0 {
		t.Fatal("a refused request was held")
	}
}

/*
================
TestFuseHoldDropsTheFuseOfACharacterThatLeft
================
*/
func TestFuseHoldDropsTheFuseOfACharacterThatLeft(t *testing.T) {
	f := newFuseHoldFixture(fuseHoldTestMs)
	f.fuse()
	f.rt.fuseHolds.mu.Lock()
	job := f.rt.fuseHolds.jobs[fuseKey{testDivision, f.character.Name}]
	job.character = &enterworld.Character{Name: f.character.Name}
	f.rt.fuseHolds.jobs[fuseKey{testDivision, f.character.Name}] = job
	f.rt.fuseHolds.mu.Unlock()
	f.advance(fuseHoldTestMs)
	if f.rolls != 0 || f.elixirs() != 3 {
		t.Fatal("the fuse of a replaced character ran")
	}
}

/*
================
TestParseFuseTime
================
*/
func TestParseFuseTime(t *testing.T) {
	for text, want := range map[string]int64{"": 0, "off": 0, " OFF ": 0, "2000": 2000} {
		if got, err := ParseFuseTime(text); err != nil || got != want {
			t.Fatalf("%q: %d, %v", text, got, err)
		}
	}
	for _, text := range []string{"on", "0", "-5", "60001", "1.5"} {
		if _, err := ParseFuseTime(text); err == nil {
			t.Fatalf("%q passed for a setting", text)
		}
	}
}
