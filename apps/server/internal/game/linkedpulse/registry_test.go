/*
===========================================================================

registry_test.go - linked attack admission and native frame boundaries

Drive logical time directly. These cases distinguish per-target lks2 limits
from ordinary outgoing links and preserve pulse-before-expiry ordering.

===========================================================================
*/

package linkedpulse

import "testing"

/*
================
testEffect
================
*/
func testEffect(skill, target, token uint32) Effect {
	return Effect{Division: "test", SourceName: "caster", SourceSession: 1,
		SourceGID: 10, TargetGID: target, SourceToken: token, TargetToken: token + 1,
		SkillID: skill, LinkGroup: 9, MaxPerTarget: 2, StartedMs: 1000, DurationMs: 12000, PeriodMs: 2000}
}

/*
================
TestPerTargetAdmission
================
*/
func TestPerTargetAdmission(t *testing.T) {
	var registry Registry
	for _, effect := range []Effect{testEffect(100, 20, 1), testEffect(200, 20, 3), testEffect(100, 30, 5)} {
		if code := registry.Install(effect); code != 0 {
			t.Fatalf("install %+v refused %04x", effect, code)
		}
	}
	if got := registry.Refusal(testEffect(100, 20, 7)); got != ErrDuplicate {
		t.Fatalf("duplicate refusal = %04x", got)
	}
	if got := registry.Refusal(testEffect(300, 20, 7)); got != ErrCapacity {
		t.Fatalf("third skill refusal = %04x", got)
	}
	if _, ok := registry.Remove("other", 1); ok {
		t.Fatal("removed another division's pair")
	}
	if _, ok := registry.Remove("test", 1); !ok {
		t.Fatal("pair was not removed")
	}
	if code := registry.Install(testEffect(300, 20, 7)); code != 0 {
		t.Fatalf("retired pair still consumes capacity: %04x", code)
	}
}

/*
================
TestTargetCountAdmission

Port-only: a skill that names MaxTargets holds on that many targets of one
source. A third target is refused until a pair ends or is asked to stop;
another skill and another source keep their own count, and without the
word nothing is counted.
================
*/
func TestTargetCountAdmission(t *testing.T) {
	var registry Registry
	charged := func(skill, target, token uint32) Effect {
		effect := testEffect(skill, target, token)
		effect.MaxTargets = 2
		return effect
	}
	for _, effect := range []Effect{charged(100, 20, 1), charged(100, 30, 3)} {
		if code := registry.Install(effect); code != 0 {
			t.Fatalf("install %+v refused %04x", effect, code)
		}
	}
	if got := registry.Targets("test", 10, 100); got != 2 {
		t.Fatalf("targets = %d, want 2", got)
	}
	if got := registry.Refusal(charged(100, 40, 5)); got != ErrCapacity {
		t.Fatalf("third target refusal = %04x", got)
	}
	if got := registry.Refusal(charged(200, 40, 5)); got != 0 {
		t.Fatalf("another skill refused %04x", got)
	}
	other := charged(100, 40, 5)
	other.SourceGID = 11
	if got := registry.Refusal(other); got != 0 {
		t.Fatalf("another source refused %04x", got)
	}
	if got := registry.Refusal(testEffect(100, 40, 5)); got != 0 {
		t.Fatalf("uncounted effect refused %04x", got)
	}
	if _, ok := registry.Remove("test", 1); !ok {
		t.Fatal("pair was not removed")
	}
	if code := registry.Install(charged(100, 40, 5)); code != 0 {
		t.Fatalf("freed place still refused: %04x", code)
	}
	registry.StopSource("test", "")
	if got := registry.Targets("test", 10, 100); got != 2 {
		t.Fatalf("targets after an unrelated stop = %d, want 2", got)
	}
}

/*
================
TestPulseClockAndExpiryOrder
================
*/
func TestPulseClockAndExpiryOrder(t *testing.T) {
	var registry Registry
	if code := registry.Install(testEffect(100, 20, 1)); code != 0 {
		t.Fatal(code)
	}
	for _, tc := range []struct {
		now           int64
		pulse, expire bool
	}{
		{1000, false, false}, {2999, false, false}, {3000, true, false},
		{3000, false, false}, {10000, true, false}, {11999, false, false},
		{13000, true, false}, {13001, false, true}, {16000, true, true},
	} {
		steps := registry.Frame(tc.now)
		if len(steps) != 1 || steps[0].Pulse != tc.pulse || steps[0].Expire != tc.expire {
			t.Fatalf("frame %d: %+v", tc.now, steps)
		}
	}
}

/*
================
TestPulseAtStartStrikesWithTheActivation

An effect that asks for its first pulse at the start pulses on the first
frame, then keeps the period's rhythm from the activation.
================
*/
func TestPulseAtStartStrikesWithTheActivation(t *testing.T) {
	var registry Registry
	effect := testEffect(100, 20, 1)
	effect.PulseAtStart = true
	if code := registry.Install(effect); code != 0 {
		t.Fatal(code)
	}
	for _, tc := range []struct {
		now   int64
		pulse bool
	}{
		{1000, true}, {1000, false}, {2999, false}, {3000, true}, {4999, false}, {5000, true},
	} {
		steps := registry.Frame(tc.now)
		if len(steps) != 1 || steps[0].Pulse != tc.pulse {
			t.Fatalf("frame %d: %+v", tc.now, steps)
		}
	}
}

/*
================
TestDurationPercentage
================
*/
func TestDurationPercentage(t *testing.T) {
	for _, tc := range []struct{ base, percent, want uint32 }{
		{12000, 0, 12000}, {12000, 25, 15000}, {12000, 100, 24000}, {1001, 33, 1331},
	} {
		if got := Duration(tc.base, tc.percent); got != tc.want {
			t.Fatalf("duration %d + %d%% = %d; want %d", tc.base, tc.percent, got, tc.want)
		}
	}
}

/*
================
TestStopActorEndsBothEnds

A game mode's end stops every pair its leaver is one end of; a pair
between two others runs on.
================
*/
func TestStopActorEndsBothEnds(t *testing.T) {
	var registry Registry
	held := testEffect(100, 20, 1)
	suffered := testEffect(101, 10, 3)
	suffered.SourceGID, suffered.SourceName = 30, "other"
	apart := testEffect(102, 40, 5)
	apart.SourceGID, apart.SourceName = 30, "other"
	for _, effect := range []Effect{held, suffered, apart} {
		if code := registry.Install(effect); code != 0 {
			t.Fatalf("install %+v refused %04x", effect, code)
		}
	}
	registry.StopActor("other-division", 10)
	if !registry.Active("test", 1) {
		t.Fatal("another division's leaver stopped a pair")
	}
	registry.StopActor("test", 10)
	if registry.Active("test", 1) || registry.Active("test", 3) {
		t.Fatal("a pair of the leaver still runs")
	}
	if !registry.Active("test", 5) {
		t.Fatal("a pair between two others was stopped")
	}
	for _, step := range registry.Frame(1000 + 2000) {
		if step.Effect.SourceToken != 5 && (step.Pulse || !step.Expire) {
			t.Fatalf("stopped pair %+v pulses or does not expire", step)
		}
	}
}
