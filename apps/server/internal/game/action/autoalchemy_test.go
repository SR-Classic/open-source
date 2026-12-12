/*
===========================================================================

autoalchemy_test.go - Auto Alchemy: what a run does, and what nobody gets
out of it

===========================================================================
*/
package action

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/autoalchemy"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

const (
	autoTestWeapon = 20
	autoTestElixir = 21
	autoTestStone  = 22
	autoTestHalf   = 1000
)

/*
================
autoAlchemyFixture

A player in the world with a running scroll, a weapon, elixirs and stones
of one white stat, and the frames the tick pushed to him. roll is what
every draw of the alchemy gives.
================
*/
type autoAlchemyFixture struct {
	rt     *Runtime
	c      *enterworld.Character
	clock  *fakeClock
	roll   uint32
	pushed []wire.Frame
}

func newAutoAlchemyFixture(t *testing.T, elixirs, stones int64) *autoAlchemyFixture {
	t.Helper()
	rt, clock, c, _ := newPvpZonePair(t, false)
	f := &autoAlchemyFixture{rt: rt, c: c, clock: clock}
	weapon := testCharacter().MissionInventory[0]
	elixir := enterworld.InventoryRow{Slot: autoTestElixir, RefObjID: 2, Codename: "elixir", TypeFlags: wire.PackTypeFlags(3, 3, 10, 1), StackCount: elixirs}
	stone := enterworld.InventoryRow{Slot: autoTestStone, RefObjID: 3, Codename: "stone", TypeFlags: wire.PackTypeFlags(3, 3, 11, 2), StackCount: stones}
	weapon.VarianceBits = "0"
	c.MissionInventory = []enterworld.InventoryRow{weapon}
	if elixirs > 0 {
		c.MissionInventory = append(c.MissionInventory, elixir)
	}
	if stones > 0 {
		c.MissionInventory = append(c.MissionInventory, stone)
	}
	rt.Alchemy = &alchemy.Catalog{Items: map[string]alchemy.Reference{
		weapon.Codename: {ID: weapon.RefObjID, Name: weapon.Codename, Flags: weapon.TypeFlags, Class: 1, MaxMagic: 9},
		"elixir":        {ID: 2, Name: "elixir", Flags: elixir.TypeFlags, Params: [5]uint32{6 << 24, 420744970, 168430090, 168101125}},
		"other elixir":  {ID: 4, Name: "other elixir", Flags: elixir.TypeFlags, Params: [5]uint32{6 << 24, 420744970, 168430090, 168101125}},
		"stone":         {ID: 3, Name: "stone", Flags: stone.TypeFlags, Params: [5]uint32{1, 0, 0, 50}, Descriptions: [5]string{"NATTR_PA", "", "", "weapon"}},
	}, Magic: map[uint16]alchemy.Magic{}, NoAssimilation: true, MaxPlus: 10}
	rt.AlchemyRoll = func() (uint32, error) { return f.roll, nil }
	rt.autoAlchemy = true
	c.ParamJobs = []domain.ParamJob{{ItemRefObjID: 9, Codename: "scroll", Param: autoalchemy.ScrollParam, Value: 1,
		EndUnixMs: clock.Now().UnixMilli() + 30*60*1000}}
	if err := rt.AdmitCharacterSession(testDivision, c.Name, 1); err != nil {
		t.Fatal(err)
	}
	rt.PushCharacterFrames = func(_, name string, frames []wire.Frame) {
		if name == c.Name {
			f.pushed = append(f.pushed, frames...)
		}
	}
	return f
}

/*
================
autoAlchemyFixture.start

Asks for a plus and a value of the stone's stat on the weapon.
================
*/
func (f *autoAlchemyFixture) start(plus, stat uint8) []wire.Frame {
	w := wire.NewWriter(32).U8(autoalchemy.RequestStart).U8(0).U8(1).
		U8(autoTestWeapon).U32(11459).U8(plus).U8(0xFF).U8(0xFF).U8(0xFF).U8(0xFF).U8(0xFF)
	if stat > 0 {
		w.U8(1).U8(4).U8(stat)
	} else {
		w.U8(0)
	}
	return f.rt.HandleAutoAlchemy(testDivision, f.c, w.U8(0).Payload()).Frames
}

/*
================
autoAlchemyFixture.advance / fuse / row / count / running / said

fuse lets the pause after a fuse pass and the next fuse's wait.
================
*/
func (f *autoAlchemyFixture) advance(ms int64) {
	f.clock.Advance(time.Duration(ms) * time.Millisecond)
	f.rt.advanceAutoAlchemy(f.clock.Now().UnixMilli())
}

func (f *autoAlchemyFixture) fuse() {
	f.advance(autoAlchemyGapMs)
	f.advance(autoAlchemyHoldMs)
}

func (f *autoAlchemyFixture) stop() []wire.Frame {
	return f.rt.HandleAutoAlchemy(testDivision, f.c, []byte{autoalchemy.RequestStop}).Frames
}

func (f *autoAlchemyFixture) row(slot int64) *enterworld.InventoryRow {
	for i := range f.c.MissionInventory {
		if f.c.MissionInventory[i].Slot == slot {
			return &f.c.MissionInventory[i]
		}
	}
	return nil
}

func (f *autoAlchemyFixture) count(slot int64) int64 {
	if row := f.row(slot); row != nil {
		return row.StackCount
	}
	return 0
}

func (f *autoAlchemyFixture) running() bool { return f.rt.autoAlchemyRunning(testDivision, f.c) }

func autoAlchemySaid(frames []wire.Frame, line string) bool {
	want := wire.NotificationFrame(line)
	for _, frame := range frames {
		if frame.Opcode == want.Opcode && string(frame.Payload) == string(want.Payload) {
			return true
		}
	}
	return false
}

/*
================
autoAlchemyState

The last state told among frames.
================
*/
func lastAutoAlchemyState(t *testing.T, frames []wire.Frame) autoalchemy.State {
	t.Helper()
	var state autoalchemy.State
	found := false
	for _, frame := range frames {
		if frame.Opcode == autoalchemy.OpState {
			if err := json.Unmarshal(frame.Payload, &state); err != nil {
				t.Fatal(err)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("no state among %d frames", len(frames))
	}
	return state
}

/*
================
TestAutoAlchemyFusesAsByHand

A fuse is spent only when its wait is over, one elixir a try, and the list
ends at its goal.
================
*/
func TestAutoAlchemyFusesAsByHand(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	frames := f.start(3, 0)
	if !f.running() || !autoAlchemySaid(frames, autoAlchemyStartLine) || !lastAutoAlchemyState(t, frames).Running {
		t.Fatalf("did not start: %+v", frames)
	}
	f.advance(autoAlchemyHoldMs - 1)
	if f.count(autoTestElixir) != 9 || f.row(autoTestWeapon).Plus != 0 {
		t.Fatal("a fuse was rolled before its wait was over")
	}
	f.advance(1)
	if f.count(autoTestElixir) != 8 || f.row(autoTestWeapon).Plus != 1 {
		t.Fatalf("one fuse: %d elixirs, +%d", f.count(autoTestElixir), f.row(autoTestWeapon).Plus)
	}
	if state := lastAutoAlchemyState(t, f.pushed); state.Charging || !state.Running {
		t.Fatalf("after a fuse the run pauses: %+v", state)
	}
	f.advance(autoAlchemyGapMs - 1)
	if state := lastAutoAlchemyState(t, f.pushed); state.Charging {
		t.Fatal("the next fuse began in the pause")
	}
	f.advance(1)
	if state := lastAutoAlchemyState(t, f.pushed); !state.Charging || state.Elapsed != 0 || state.Cancel != autoAlchemyHoldMs/2 ||
		len(state.Slots) != 2 || state.Slots[0] != autoTestWeapon || state.Slots[1] != autoTestElixir {
		t.Fatalf("the next fuse: %+v", state)
	}
	f.advance(autoAlchemyHoldMs)
	f.fuse()
	if f.count(autoTestElixir) != 6 || f.row(autoTestWeapon).Plus != 3 {
		t.Fatalf("the goal: %d elixirs, +%d", f.count(autoTestElixir), f.row(autoTestWeapon).Plus)
	}
	f.advance(autoAlchemyGapMs)
	if f.running() {
		t.Fatal("the list did not end at its goal")
	}
	state := lastAutoAlchemyState(t, f.pushed)
	if !autoAlchemySaid(f.pushed, autoAlchemyFinishedLine) || state.Running || state.Tries != 3 ||
		len(state.Status) != 1 || state.Status[0] != int(autoalchemy.StatusDone) {
		t.Fatalf("the end: %+v", state)
	}
	f.advance(10 * autoAlchemyHoldMs)
	if f.count(autoTestElixir) != 6 {
		t.Fatal("an ended list went on")
	}
}

/*
================
TestAutoAlchemyGoesOnWithTheStones

The elixirs run out below the goal: the player reads it and the stones are
used; when those run out the list stops.
================
*/
func TestAutoAlchemyGoesOnWithTheStones(t *testing.T) {
	f := newAutoAlchemyFixture(t, 1, 2)
	f.roll = 99 // every elixir and every stone fails
	f.start(5, 13)
	f.advance(autoAlchemyHoldMs)
	f.advance(autoAlchemyGapMs)
	if !autoAlchemySaid(f.pushed, fmt.Sprintf(autoAlchemyStonesLine, 5)) || !f.running() || f.count(autoTestStone) != 2 {
		t.Fatalf("after the last elixir: running %t, %d stones", f.running(), f.count(autoTestStone))
	}
	f.advance(autoAlchemyHoldMs)
	f.fuse()
	f.advance(autoAlchemyGapMs)
	if f.running() || f.count(autoTestStone) != 0 || !autoAlchemySaid(f.pushed, fmt.Sprintf(autoAlchemyMissingLine, "stone")) {
		t.Fatalf("after the last stone: running %t, %d stones", f.running(), f.count(autoTestStone))
	}
}

/*
================
TestAutoAlchemyNeedsTheScroll

No scroll, no start; a scroll that runs out during a wait ends the run
with nothing spent.
================
*/
func TestAutoAlchemyNeedsTheScroll(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	jobs := f.c.ParamJobs
	f.c.ParamJobs = nil
	if frames := f.start(3, 0); f.running() || !autoAlchemySaid(frames, autoAlchemyNeedLine) {
		t.Fatalf("started without a scroll: %+v", frames)
	}
	f.c.ParamJobs = jobs
	f.c.ParamJobs[0].EndUnixMs = f.clock.Now().UnixMilli() + autoAlchemyHoldMs - 1
	f.start(3, 0)
	f.advance(autoAlchemyHoldMs)
	if f.running() || f.count(autoTestElixir) != 9 || f.row(autoTestWeapon).Plus != 0 || !autoAlchemySaid(f.pushed, autoAlchemyOverLine) {
		t.Fatalf("the scroll ran out: running %t, %d elixirs", f.running(), f.count(autoTestElixir))
	}
	f.rt.autoAlchemy = false
	if result := f.rt.HandleAutoAlchemy(testDivision, f.c, []byte{autoalchemy.RequestStop}); len(result.Frames) != 0 {
		t.Fatalf("the switch is off, answered %+v", result.Frames)
	}
}

/*
================
TestAutoAlchemyCannotBeCheated

Whatever a player does to the bag while a fuse waits, the fuse is not
rolled: the weapon keeps what it has, and the run ends. The roll would
succeed every time, so a fuse that did run would show.
================
*/
func TestAutoAlchemyCannotBeCheated(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(*autoAlchemyFixture)
		line string
	}{
		{"the elixirs are put away", func(f *autoAlchemyFixture) { f.row(autoTestElixir).Slot = 40 }, autoAlchemyMovedLine},
		{"the elixirs are gone", func(f *autoAlchemyFixture) { f.c.MissionInventory = f.c.MissionInventory[:1] }, autoAlchemyMovedLine},
		{"another elixir lies there", func(f *autoAlchemyFixture) {
			f.row(autoTestElixir).Codename, f.row(autoTestElixir).RefObjID = "other elixir", 4
		}, autoAlchemyMovedLine},
		{"a potion lies there", func(f *autoAlchemyFixture) {
			*f.row(autoTestElixir) = enterworld.InventoryRow{Slot: autoTestElixir, RefObjID: 3630, Codename: "ITEM_ETC_HP_POTION_01", TypeFlags: wire.PackTypeFlags(3, 3, 1, 1), StackCount: 9}
		}, autoAlchemyMovedLine},
		{"the weapon is put away", func(f *autoAlchemyFixture) { f.row(autoTestWeapon).Slot = 40 }, autoAlchemyMovedLine},
		{"the weapon is put on", func(f *autoAlchemyFixture) { f.row(autoTestWeapon).Slot = 6 }, autoAlchemyMovedLine},
		{"a better weapon of the kind lies there", func(f *autoAlchemyFixture) { f.row(autoTestWeapon).Plus = 7 }, autoAlchemyMovedLine},
		{"a weapon with other stats lies there", func(f *autoAlchemyFixture) { f.row(autoTestWeapon).VarianceBits = "31" }, autoAlchemyMovedLine},
		{"a weapon with a blue option lies there", func(f *autoAlchemyFixture) { f.row(autoTestWeapon).MagicOptions = []uint64{1 << 32} }, autoAlchemyMovedLine},
		{"he opens a stall", func(f *autoAlchemyFixture) { _ = f.rt.Stalls.Open(testDivision, f.c.Name, "stall", 0) }, autoAlchemyTradeLine},
		{"he dies", func(f *autoAlchemyFixture) { f.c.CurrentHP = testInt64(0) }, autoAlchemyDeadLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAutoAlchemyFixture(t, 9, 0)
			if f.start(3, 0); !f.running() {
				t.Fatal("did not start")
			}
			f.advance(autoTestHalf)
			tc.do(f)
			before := fmt.Sprintf("%+v", f.c.MissionInventory)
			f.advance(autoTestHalf)
			if after := fmt.Sprintf("%+v", f.c.MissionInventory); after != before {
				t.Fatalf("the bag changed:\n%s\n%s", before, after)
			}
			if f.running() || !autoAlchemySaid(f.pushed, tc.line) {
				t.Fatalf("running %t, want %q", f.running(), tc.line)
			}
		})
	}
}

/*
================
TestAutoAlchemyKeepsItsItemsInPlace

While a list runs, a move of what it works on is refused, and so are a
fuse by hand and a second list. Other items move as ever.
================
*/
func TestAutoAlchemyKeepsItsItemsInPlace(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	f.c.MissionInventory = append(f.c.MissionInventory, enterworld.InventoryRow{Slot: 30, RefObjID: 3630, Codename: "ITEM_ETC_HP_POTION_01", TypeFlags: wire.PackTypeFlags(3, 3, 1, 1), StackCount: 5})
	f.start(3, 0)
	move := func(source, dest uint8) bool {
		return f.rt.autoAlchemyBarsMove(testDivision, f.c, wire.ItemMoveRequest{MovementType: wire.MoveTypeInventory, SourceSlot: source, DestSlot: dest})
	}
	if !move(autoTestWeapon, 40) || !move(autoTestElixir, 40) || !move(30, autoTestElixir) || !move(30, autoTestWeapon) {
		t.Fatal("a move of what the run works on is allowed")
	}
	if move(30, 41) {
		t.Fatal("a potion may not move")
	}
	for _, kind := range []uint8{wire.MoveTypeGroundDrop, wire.MoveTypeShopSell, wire.MoveTypeStorageDeposit, wire.MoveTypeGuildStorageDeposit, wire.MoveTypePlayerToCos} {
		if !f.rt.autoAlchemyBarsMove(testDivision, f.c, wire.ItemMoveRequest{MovementType: kind, SourceSlot: autoTestWeapon}) {
			t.Errorf("movement %#x takes the weapon away", kind)
		}
	}
	for _, frames := range [][]wire.Frame{
		f.rt.HandleAlchemyReinforce(testDivision, f.c, []byte{2, autoTestWeapon, autoTestElixir}),
		f.rt.HandleAlchemyStone(testDivision, f.c, []byte{2, 2, autoTestWeapon, autoTestElixir}),
		f.start(5, 0),
	} {
		if !autoAlchemySaid(frames, autoAlchemyBusyLine) {
			t.Errorf("not refused: %+v", frames)
		}
	}
	if f.count(autoTestElixir) != 9 {
		t.Fatal("a fuse by hand spent an elixir")
	}
	if f.rt.HandleAutoAlchemy(testDivision, f.c, []byte{autoalchemy.RequestStop}); f.running() || move(autoTestWeapon, 40) {
		t.Fatal("the stop did not free the items")
	}
}

/*
================
TestAutoAlchemyWaitsForAFuseByHand
================
*/
func TestAutoAlchemyWaitsForAFuseByHand(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	f.rt.FuseTimeMs = fuseHoldTestMs
	f.rt.HandleAlchemyReinforce(testDivision, f.c, []byte{2, autoTestWeapon, autoTestElixir})
	if frames := f.start(3, 0); f.running() || !autoAlchemySaid(frames, autoAlchemyWaitLine) {
		t.Fatalf("started beside a fuse by hand: %+v", frames)
	}
}

/*
================
TestAutoAlchemyRefusesABadList

An item that is not there, another item than the player saw, a goal no
stone can reach, a torn request: nothing starts.
================
*/
func TestAutoAlchemyRefusesABadList(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 1)
	task := func(slot uint8, ref uint32, plus, stat, value uint8) []byte {
		return wire.NewWriter(32).U8(autoalchemy.RequestStart).U8(1).U8(1).U8(slot).U32(ref).U8(plus).
			U8(0xFF).U8(0xFF).U8(0xFF).U8(0xFF).U8(0xFF).U8(1).U8(stat).U8(value).U8(0).Payload()
	}
	for name, payload := range map[string][]byte{
		"an empty slot":    task(50, 11459, 3, 4, 13),
		"a worn slot":      task(6, 11459, 3, 4, 13),
		"another item":     task(autoTestWeapon, 11460, 3, 4, 13),
		"an elixir":        task(autoTestElixir, 2, 3, 4, 13),
		"past the cap":     task(autoTestWeapon, 11459, 11, 4, 13),
		"the durability":   task(autoTestWeapon, 11459, 3, 0, 13),
		"a stat too high":  task(autoTestWeapon, 11459, 3, 4, 32),
		"a stat of no use": task(autoTestWeapon, 11459, 3, 200, 13),
	} {
		if frames := f.rt.HandleAutoAlchemy(testDivision, f.c, payload).Frames; f.running() || !autoAlchemySaid(frames, autoAlchemyListLine) {
			t.Errorf("%s: running %t, %+v", name, f.running(), frames)
		}
	}
	good := task(autoTestWeapon, 11459, 3, 4, 13)
	for cut := range good {
		if result := f.rt.HandleAutoAlchemy(testDivision, f.c, good[:cut]); cut != 1 && (f.running() || result.DiagnosticRefusal == "") {
			t.Fatalf("a request cut at %d was taken", cut)
		}
	}
	if result := f.rt.HandleAutoAlchemy(testDivision, f.c, append(good, 0)); f.running() || result.DiagnosticRefusal == "" {
		t.Fatal("a request with more behind it was taken")
	}
}

/*
================
TestAutoAlchemyAsksAboutAssimilation

Stones that may reroll another stat start nothing before the player said
yes.
================
*/
func TestAutoAlchemyAsksAboutAssimilation(t *testing.T) {
	f := newAutoAlchemyFixture(t, 0, 5)
	f.rt.Alchemy.NoAssimilation = false
	f.row(autoTestStone).Plus = 10
	frames := f.start(0, 13)
	if f.running() || len(frames) != 1 || !strings.Contains(string(frames[0].Payload), `"ask"`) {
		t.Fatalf("not asked: %+v", frames)
	}
	f.row(autoTestStone).Plus = 0
	if f.start(0, 13); !f.running() {
		t.Fatal("asked about stones without assimilation")
	}
}

/*
================
TestAutoAlchemyEndsWithItsPlayer

Another character object under the name, or no one in the world: the run
is forgotten and nothing is spent.
================
*/
func TestAutoAlchemyEndsWithItsPlayer(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	f.start(3, 0)
	f.rt.leavePopulationSession(testDivision, f.c.Name)
	f.advance(autoAlchemyHoldMs)
	if f.running() || f.count(autoTestElixir) != 9 {
		t.Fatalf("running %t, %d elixirs", f.running(), f.count(autoTestElixir))
	}
}

/*
================
TestAutoAlchemyBreaksAnItemOnce

A destroyed item ends its task, not the list, and nothing more is spent on
its slot.
================
*/
func TestAutoAlchemyBreaksAnItemOnce(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	f.row(autoTestWeapon).Plus = alchemy.ReinforceRiskPlus
	rolls := []uint32{99, 0}
	f.rt.AlchemyRoll = func() (uint32, error) { n := rolls[0]; rolls = rolls[1:]; return n, nil }
	f.start(8, 0)
	f.advance(autoAlchemyHoldMs)
	f.advance(autoAlchemyGapMs)
	if f.row(autoTestWeapon) != nil || f.count(autoTestElixir) != 8 || f.running() {
		t.Fatalf("broken: %+v", f.c.MissionInventory)
	}
	if state := lastAutoAlchemyState(t, f.pushed); state.Status[0] != int(autoalchemy.StatusBroken) {
		t.Fatalf("state %+v", state)
	}
}

/*
================
TestAutoAlchemySpendsOneElixirATry

Every try costs its elixir and no elixir is spent without its try, whatever
else happens at the same time: a player who hammers starts, stops, fuses
and moves while the tick runs gets nothing for free.
================
*/
func TestAutoAlchemySpendsOneElixirATry(t *testing.T) {
	const elixirs = 60
	f := newAutoAlchemyFixture(t, elixirs, 0)
	f.rt.PushCharacterFrames = nil
	// The clock stands still; the tick below is told the time, so the
	// hammering side reads no moving clock.
	var mu sync.Mutex
	rolled := int64(0)
	f.rt.AlchemyRoll = func() (uint32, error) {
		mu.Lock()
		defer mu.Unlock()
		rolled++
		return 99, nil // below +5 a failure only resets the plus: one draw a try
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	hammer := func(do func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
					do()
				}
			}
		}()
	}
	start := wire.NewWriter(32).U8(autoalchemy.RequestStart).U8(1).U8(1).U8(autoTestWeapon).U32(11459).U8(4).
		U8(0xFF).U8(0xFF).U8(0xFF).U8(0xFF).U8(0xFF).U8(0).U8(0).Payload()
	hammer(func() { f.rt.HandleAutoAlchemy(testDivision, f.c, start) })
	hammer(func() { f.rt.HandleAutoAlchemy(testDivision, f.c, []byte{autoalchemy.RequestStop}) })
	hammer(func() { f.rt.HandleAlchemyReinforce(testDivision, f.c, []byte{2, autoTestWeapon, autoTestElixir}) })
	hammer(func() {
		f.rt.HandleItemMove(testDivision, f.c, []byte{wire.MoveTypeInventory, autoTestElixir, 40, 1, 0})
		f.rt.HandleItemMove(testDivision, f.c, []byte{wire.MoveTypeInventory, 40, autoTestElixir, 1, 0})
	})
	now := f.clock.Now().UnixMilli()
	for i := range 4000 {
		f.rt.advanceAutoAlchemy(now + int64(i)*autoTestHalf/100)
	}
	close(done)
	wg.Wait()
	// After the storm one list runs undisturbed to its first rolls, so the
	// count below cannot pass with nothing fused: a stop in the first half
	// of a fuse's wait calls it off, and the hammered stops can catch every
	// fuse of the storm.
	end := now + 4000*autoTestHalf/100
	f.rt.HandleAutoAlchemy(testDivision, f.c, []byte{autoalchemy.RequestStop})
	f.rt.HandleAutoAlchemy(testDivision, f.c, start)
	for i := range 100 {
		f.rt.advanceAutoAlchemy(end + int64(i)*autoTestHalf/10)
	}
	left := int64(0)
	for _, row := range f.c.MissionInventory {
		if row.Codename == "elixir" {
			left += row.StackCount
		}
	}
	if rolled+left != elixirs {
		t.Fatalf("%d tries and %d elixirs left of %d", rolled, left, elixirs)
	}
	if rolled == 0 {
		t.Fatal("nothing was fused at all")
	}
}

/*
================
TestAutoAlchemySpreadsManyPlayers

Runs that fall due together are rolled over several ticks, none twice and
none left out. The player's run, rolled last, then pauses.
================
*/
func TestAutoAlchemySpreadsManyPlayers(t *testing.T) {
	f := newAutoAlchemyFixture(t, 1, 0)
	for i := range 3*autoAlchemyPerTick - 1 {
		f.rt.autoRuns.put(fuseKey{testDivision, fmt.Sprint("gone", i)}, &autoAlchemyRun{})
	}
	f.start(1, 0)
	f.clock.Advance(autoAlchemyHoldMs * time.Millisecond)
	now := f.clock.Now().UnixMilli()
	for want := 2 * autoAlchemyPerTick; want >= 0; want -= autoAlchemyPerTick {
		f.rt.advanceAutoAlchemy(now)
		if left := len(f.rt.autoRuns.keys()); left != max(want, 1) {
			t.Fatalf("%d runs left, want %d", left, max(want, 1))
		}
	}
	if f.row(autoTestWeapon).Plus != 1 {
		t.Fatal("the player in the world was left out")
	}
	f.rt.advanceAutoAlchemy(now + autoAlchemyGapMs)
	if f.running() {
		t.Fatal("the player's run did not end at its goal")
	}
}

/*
================
TestAutoAlchemyStopsOnlyInTime

A stop in the first half of a fuse's wait calls the fuse off, as by hand.
A later stop cannot: the fuse is rolled at its time and the run ends after
it. In the pause between two fuses a stop ends the run at once.
================
*/
func TestAutoAlchemyStopsOnlyInTime(t *testing.T) {
	f := newAutoAlchemyFixture(t, 9, 0)
	f.start(5, 0)
	f.advance(autoAlchemyHoldMs/2 - 1)
	if frames := f.stop(); f.running() || !autoAlchemySaid(frames, autoAlchemyStopLine) {
		t.Fatalf("an early stop: running %t, %+v", f.running(), frames)
	}
	f.advance(autoAlchemyHoldMs)
	if f.count(autoTestElixir) != 9 || f.row(autoTestWeapon).Plus != 0 {
		t.Fatal("a fuse called off in time was rolled")
	}

	f.start(5, 0)
	f.advance(autoAlchemyHoldMs / 2)
	frames := f.stop()
	if state := lastAutoAlchemyState(t, frames); !f.running() || !state.Stopping || autoAlchemySaid(frames, autoAlchemyStopLine) {
		t.Fatalf("a late stop: running %t, %+v", f.running(), state)
	}
	f.advance(autoAlchemyHoldMs/2 - 1)
	if f.count(autoTestElixir) != 9 {
		t.Fatal("the fuse was rolled before its time")
	}
	f.advance(1)
	if f.count(autoTestElixir) != 8 || f.row(autoTestWeapon).Plus != 1 || f.running() || !autoAlchemySaid(f.pushed, autoAlchemyStopLine) {
		t.Fatalf("after a late stop: %d elixirs, +%d, running %t", f.count(autoTestElixir), f.row(autoTestWeapon).Plus, f.running())
	}

	f.start(5, 0)
	f.advance(autoAlchemyHoldMs)
	if frames := f.stop(); f.running() || !autoAlchemySaid(frames, autoAlchemyStopLine) {
		t.Fatal("a stop in the pause did not end the run")
	}
	f.advance(autoAlchemyGapMs + autoAlchemyHoldMs)
	if f.count(autoTestElixir) != 7 {
		t.Fatalf("%d elixirs after a stop in the pause", f.count(autoTestElixir))
	}
}

/*
================
TestAutoAlchemyScrollHasABound

The scroll's Param2 bounds the time held: a scroll that would pass it is
refused and kept, and the player reads the bound and what is left.
================
*/
func TestAutoAlchemyScrollHasABound(t *testing.T) {
	const slot, minutes30, hour = 33, 1800, 3600
	f := newAutoAlchemyFixture(t, 0, 0)
	f.c.ParamJobs = nil
	ref := &enterworld.ItemRef{RefObjID: 7000524, Codename: autoalchemy.ScrollItem, TypeIDs: [4]int64{3, 3, 13, 13},
		NativeFields: enterworld.NewNativeFields(map[string]float64{"itemParam1_29c": minutes30, "itemParam2_2a0": hour, "canUse": 1, "maxStack": 50}),
		ReqQuadTypes: [4]int64{-1, -1, -1, -1}, Country: 3, RequiredSex: 2}
	f.rt.deps.(*enterworld.Deps).Items.(staticItemSource)[ref.Codename] = ref
	f.c.MissionInventory = append(f.c.MissionInventory, enterworld.InventoryRow{Slot: slot, RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), StackCount: 5})
	use := func() OpResult {
		return f.rt.HandleItemUse(testDivision, f.c, wire.NewWriter(3).U8(slot).U16(ref.TypeFlags()).Payload())
	}
	use()
	use()
	if f.count(slot) != 3 || autoAlchemyLeft(f.c, f.clock.Now().UnixMilli()) != hour*1000 {
		t.Fatalf("two scrolls: %d in the bag, %d ms", f.count(slot), autoAlchemyLeft(f.c, f.clock.Now().UnixMilli()))
	}
	result := use()
	if f.count(slot) != 3 || autoAlchemyLeft(f.c, f.clock.Now().UnixMilli()) != hour*1000 ||
		!autoAlchemySaid(result.Frames, fmt.Sprintf(autoAlchemyCapLine, "1 hour", "1 hour")) {
		t.Fatalf("a third scroll: %d in the bag, %+v", f.count(slot), result)
	}
	f.clock.Advance(30 * time.Minute)
	if use(); f.count(slot) != 2 || autoAlchemyLeft(f.c, f.clock.Now().UnixMilli()) != hour*1000 {
		t.Fatal("a scroll that fits again was refused")
	}
}

/*
================
TestAutoAlchemyScrollAddsItsTime

A scroll gives its authored time, the next adds to what is left, and the
switch off leaves it unused.
================
*/
func TestAutoAlchemyScrollAddsItsTime(t *testing.T) {
	const slot, minutes30 = 33, 1800
	f := newAutoAlchemyFixture(t, 0, 0)
	f.c.ParamJobs = nil
	ref := &enterworld.ItemRef{RefObjID: 7000524, Codename: autoalchemy.ScrollItem, TypeIDs: [4]int64{3, 3, 13, 13},
		NativeFields: enterworld.NewNativeFields(map[string]float64{"itemParam1_29c": minutes30, "canUse": 1, "maxStack": 50}),
		ReqQuadTypes: [4]int64{-1, -1, -1, -1}, Country: 3, RequiredSex: 2}
	f.rt.deps.(*enterworld.Deps).Items.(staticItemSource)[ref.Codename] = ref
	f.c.MissionInventory = append(f.c.MissionInventory, enterworld.InventoryRow{Slot: slot, RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), StackCount: 3})
	use := func() OpResult {
		return f.rt.HandleItemUse(testDivision, f.c, wire.NewWriter(3).U8(slot).U16(ref.TypeFlags()).Payload())
	}
	f.rt.autoAlchemy = false
	if use(); f.count(slot) != 3 || len(f.c.ParamJobs) != 0 {
		t.Fatal("the scroll was used with the switch off")
	}
	f.rt.autoAlchemy = true
	result := use()
	now := f.clock.Now().UnixMilli()
	if f.count(slot) != 2 || autoAlchemyLeft(f.c, now) != minutes30*1000 || !autoAlchemySaid(result.Frames, fmt.Sprintf(autoAlchemyTimeLine, "30 minutes")) {
		t.Fatalf("one scroll: %d left in the bag, %d ms, %+v", f.count(slot), autoAlchemyLeft(f.c, now), result)
	}
	f.clock.Advance(10 * time.Minute)
	use()
	now = f.clock.Now().UnixMilli()
	if f.count(slot) != 1 || autoAlchemyLeft(f.c, now) != 50*60*1000 || len(f.c.ParamJobs) != 1 {
		t.Fatalf("a second scroll: %d ms, %+v", autoAlchemyLeft(f.c, now), f.c.ParamJobs)
	}
	f.clock.Advance(time.Hour)
	if autoAlchemyLeft(f.c, f.clock.Now().UnixMilli()) > 0 {
		t.Fatal("the time does not run out")
	}
}

/*
================
TestAutoAlchemyOptions

What the window is told about an item.
================
*/
func TestAutoAlchemyOptions(t *testing.T) {
	f := newAutoAlchemyFixture(t, 1, 1)
	ask := func(slot uint8) string {
		frames := f.rt.HandleAutoAlchemy(testDivision, f.c, []byte{autoalchemy.RequestOptions, slot}).Frames
		if len(frames) != 1 {
			t.Fatalf("%+v", frames)
		}
		return string(frames[0].Payload)
	}
	want := `{"v":1,"k":"item","slot":20,"ref":11459,"ok":true,"plus":10,"helps":[],"stats":[4],"blues":[]}`
	if got := ask(autoTestWeapon); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := ask(autoTestElixir); !strings.Contains(got, `"ok":false`) {
		t.Fatal(got)
	}
	if got := ask(99); !strings.Contains(got, `"ok":false`) {
		t.Fatal(got)
	}
}

/*
================
TestAutoAlchemySeesEveryChange

Whatever a fuse could change, or a swap could hide, is another item.
================
*/
func TestAutoAlchemySeesEveryChange(t *testing.T) {
	item := inventory.Item{Slot: 20, RefObjID: 1, Codename: "a", Plus: 1, VarianceBits: 5, MagicOptions: []uint64{7}}
	if !sameAutoAlchemyItem(item, item) {
		t.Fatal("an item is not itself")
	}
	for i, change := range []func(*inventory.Item){
		func(i *inventory.Item) { i.Slot++ }, func(i *inventory.Item) { i.RefObjID++ }, func(i *inventory.Item) { i.Codename = "b" },
		func(i *inventory.Item) { i.Plus++ }, func(i *inventory.Item) { i.VarianceBits++ }, func(i *inventory.Item) { i.MagicOptions = nil },
		func(i *inventory.Item) { i.MagicOptions = []uint64{8} }, func(i *inventory.Item) { i.RecordID++ },
	} {
		other := item
		change(&other)
		if sameAutoAlchemyItem(item, other) {
			t.Errorf("change %d is not seen", i)
		}
	}
}
