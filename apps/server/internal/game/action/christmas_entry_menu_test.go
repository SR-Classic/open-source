/*
===========================================================================

christmas_entry_menu_test.go - the winter event's login notice beside the menu

===========================================================================
*/
package action

import (
	"testing"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
)

/*
================
TestChristmasEntryIsOneLineBesideTheMenu

A shard that runs its own menu shows the event's details there, so the
login gets one notice; without the menu the full notices stay, and the
event off sends nothing either way.
================
*/
func TestChristmasEntryIsOneLineBesideTheMenu(t *testing.T) {
	character := &enterworld.Character{Name: "entrant"}
	rt, _ := christmasWaveRuntime(t, true)
	full := len(rt.ChristmasEntryFrames(testDivision, character))
	if full < 2 {
		t.Fatalf("without the menu: %d notices, want the full list", full)
	}
	rt.ClassicMenu = &classicmenu.Menu{}
	if frames := rt.ChristmasEntryFrames(testDivision, character); len(frames) != 1 {
		t.Fatalf("beside the menu: %d notices, want 1", len(frames))
	}
	off, _ := christmasWaveRuntime(t, false)
	off.ClassicMenu = &classicmenu.Menu{}
	if frames := off.ChristmasEntryFrames(testDivision, character); len(frames) != 0 {
		t.Fatalf("event off beside the menu: %d notices", len(frames))
	}
}
