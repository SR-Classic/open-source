/*
===========================================================================

sookarena_noescape_test.go - the Survival Arena's scroll ban and its switch

===========================================================================
*/
package action

import "testing"

/*
================
TestSookArenaNoScrollsSwitch
================
*/
func TestSookArenaNoScrollsSwitch(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "1": true, "true": true} {
		got, err := ParseSookArenaNoScrolls(text)
		if err != nil || got != want {
			t.Errorf("ParseSookArenaNoScrolls(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	if _, err := ParseSookArenaNoScrolls("yes"); err == nil {
		t.Error("a value that is neither on nor off was accepted")
	}
}

/*
================
TestSookArenaBarsScrollsOnlyInsideARun

Off, the arena is as it was. On, a character inside a run is refused by
the one question every scroll door asks; outside a run nothing changes.
================
*/
func TestSookArenaBarsScrollsOnlyInsideARun(t *testing.T) {
	c := instanceWorldTestCharacter(11, "Runner")
	rt, _ := sookFixture(t, c)
	c.SookArenaActive = true
	if rt.pvpZoneBarsScrolls(testDivision, c) {
		t.Fatal("with the switch off a scroll out of a run is refused")
	}
	rt.SookArenaNoScrolls = true
	if !rt.pvpZoneBarsScrolls(testDivision, c) {
		t.Error("with the switch on a scroll out of a run is allowed")
	}
	c.SookArenaActive = false
	if rt.pvpZoneBarsScrolls(testDivision, c) {
		t.Error("a character outside every run is refused his scroll")
	}
	if rt.sookArenaBarsScrolls(nil) {
		t.Error("nobody is inside a run")
	}
}
