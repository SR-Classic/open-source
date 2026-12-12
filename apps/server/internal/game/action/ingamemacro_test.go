/*
===========================================================================

ingamemacro_test.go - where the shard lets a client run its Ingame Macro

===========================================================================
*/

package action

import (
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/ingamemacro"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// The regions of the fixture: one inside the allowed box, one inside the
// DENY box cut out of it, one outside every box.
const (
	ingameMacroAllowedRegion uint16 = 65*256 + 95
	ingameMacroDeniedRegion  uint16 = 70*256 + 110
	ingameMacroOutsideRegion uint16 = 10*256 + 10
)

/*
================
newIngameMacroPlayer

A player standing on allowed ground of a shard that offers the macro, and
the frames the shard pushed to him.
================
*/
func newIngameMacroPlayer(t *testing.T) (*Runtime, *fakeClock, *enterworld.Character, *[]wire.Frame) {
	t.Helper()
	rt, clock, c, _ := newPvpZonePair(t, false)
	rules, err := ingamemacro.CompileRules([][]string{
		{"1", "ALLOW", "90", "130", "60", "100"},
		{"1", "DENY", "102", "119", "67", "79"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rt.ingameMacro, rt.ingameMacroRules = true, rules
	// He is in the world: the shard looks only at players it has admitted.
	if err := rt.AdmitCharacterSession(testDivision, c.Name, 1); err != nil {
		t.Fatal(err)
	}
	placePvpZoneActor(rt, c, ingameMacroAllowedRegion)
	pushed := &[]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, frames []wire.Frame) {
		if name == c.Name {
			*pushed = append(*pushed, frames...)
		}
	}
	return rt, clock, c, pushed
}

// ingameMacroAnswer is the 0x3FE7 body of the one frame a request got.
func ingameMacroAnswer(t *testing.T, result OpResult) string {
	t.Helper()
	if len(result.Frames) != 1 || result.Frames[0].Opcode != ingamemacro.OpState {
		t.Fatalf("the request was answered with %+v", result.Frames)
	}
	return string(result.Frames[0].Payload)
}

/*
================
TestIngameMacroOffAnswersNothing

Without the setting the request is dropped without a word: the native game.
================
*/
func TestIngameMacroOffAnswersNothing(t *testing.T) {
	rt, _, c, _ := newIngameMacroPlayer(t)
	rt.ingameMacro = false
	result := rt.HandleIngameMacro(testDivision, c, []byte{ingamemacro.RequestStart})
	if len(result.Frames) != 0 || result.DiagnosticRefusal == "" {
		t.Fatalf("a shard without the macro answered %+v", result)
	}
}

/*
================
TestIngameMacroStartsOnlyOnAllowedGround
================
*/
func TestIngameMacroStartsOnlyOnAllowedGround(t *testing.T) {
	rt, _, c, _ := newIngameMacroPlayer(t)
	start := []byte{ingamemacro.RequestStart}
	if got := ingameMacroAnswer(t, rt.HandleIngameMacro(testDivision, c, start)); !strings.Contains(got, `"running":true`) {
		t.Fatalf("on allowed ground the answer is %s", got)
	}
	for _, region := range []uint16{ingameMacroDeniedRegion, ingameMacroOutsideRegion} {
		placePvpZoneActor(rt, c, region)
		got := ingameMacroAnswer(t, rt.HandleIngameMacro(testDivision, c, start))
		if !strings.Contains(got, `"running":false`) || !strings.Contains(got, ingameMacroNoArea) {
			t.Fatalf("in region %d the answer is %s", region, got)
		}
	}
	if result := rt.HandleIngameMacro(testDivision, c, []byte{9}); len(result.Frames) != 0 {
		t.Fatalf("a malformed request was answered with %+v", result.Frames)
	}
}

/*
================
TestIngameMacroIsStoppedWhenItsPlayerLeavesTheAllowedGround

The shard looks at a running macro's player once a second and tells him to
stop, once, when he may no longer run one. A player whose macro ended is
not looked at any more.
================
*/
func TestIngameMacroIsStoppedWhenItsPlayerLeavesTheAllowedGround(t *testing.T) {
	rt, clock, c, pushed := newIngameMacroPlayer(t)
	rt.HandleIngameMacro(testDivision, c, []byte{ingamemacro.RequestStart})
	rt.advanceIngameMacro(clock.Now().UnixMilli() + 2*ingameMacroCheckMs)
	if len(*pushed) != 0 {
		t.Fatalf("a player on allowed ground was told %s", (*pushed)[0].Payload)
	}
	placePvpZoneActor(rt, c, ingameMacroDeniedRegion)
	rt.advanceIngameMacro(clock.Now().UnixMilli() + 4*ingameMacroCheckMs)
	if len(*pushed) != 1 || !strings.Contains(string((*pushed)[0].Payload), ingameMacroNoArea) {
		t.Fatalf("a player who left the allowed ground was told %+v", *pushed)
	}
	// Told once: the next looks have nobody to look at.
	rt.advanceIngameMacro(clock.Now().UnixMilli() + 6*ingameMacroCheckMs)
	if len(*pushed) != 1 {
		t.Fatalf("the stop was sent %d times", len(*pushed))
	}

	// A macro its player ended himself is forgotten at once.
	placePvpZoneActor(rt, c, ingameMacroAllowedRegion)
	rt.HandleIngameMacro(testDivision, c, []byte{ingamemacro.RequestStart})
	if result := rt.HandleIngameMacro(testDivision, c, []byte{ingamemacro.RequestStop}); len(result.Frames) != 0 {
		t.Fatalf("the end of a macro was answered with %+v", result.Frames)
	}
	if _, running := rt.ingameMacroRuns.Load(simulation.WorldKey(testDivision, c.Name)); running {
		t.Fatal("an ended macro is still kept")
	}
}
