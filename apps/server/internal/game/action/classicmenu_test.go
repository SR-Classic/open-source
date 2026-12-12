/*
===========================================================================

classicmenu_test.go - the shard's menu at world entry and on request

===========================================================================
*/
package action

import (
	"strings"
	"testing"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
)

// The winter entry (20) is seen only while the Christmas event runs; the
// rules entry (10) always.
const (
	classicMenuTestEntries = "1\t10\t20\tServer Rules\ticon/etc/rules.ddj\tPAGE\t1\tALWAYS\n" +
		"1\t20\t10\tWinter Event\ticon/etc/winter.ddj\tPAGE\t2\tEVENT_CHRISTMAS"
	classicMenuTestPages = "1\t1\t1\tTEXT\tBe kind.\n1\t2\t1\tTEXT\tSnow slaves carry socks."
)

/*
================
classicMenuFixture

A runtime with the menu loaded (or not) and the Christmas event running
(or not) at the fixture clock.
================
*/
func classicMenuFixture(t *testing.T, menu, christmas bool) (*Runtime, *enterworld.Character) {
	t.Helper()
	c := instanceWorldTestCharacter(11, "MenuReader")
	rt, _ := newTestRuntime(c, nil)
	setting := "off"
	if christmas {
		setting = "on"
	}
	t.Setenv(progression.EnvChristmasEvent, setting)
	t.Setenv(progression.EnvChristmasEventWindow, halloweenTestWindow)
	rt.Christmas = progression.ChristmasEventFromEnv()
	if menu {
		table := func(text string) [][]string {
			var rows [][]string
			for _, line := range strings.Split(text, "\n") {
				rows = append(rows, strings.Split(line, "\t"))
			}
			return rows
		}
		compiled, err := classicmenu.Compile(table(classicMenuTestEntries), table(classicMenuTestPages))
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		rt.ClassicMenu = compiled
	}
	return rt, c
}

/*
================
classicMenuEntryPayloads

The menu frames among a character's entry packets.
================
*/
func classicMenuEntryPayloads(rt *Runtime, c *enterworld.Character) []string {
	var payloads []string
	for _, packet := range rt.EntryEventFrames(testDivision, c) {
		if packet.NativeOpcode == classicmenu.OpMenu {
			payloads = append(payloads, string(packet.Payload))
		}
	}
	return payloads
}

/*
================
TestClassicMenuOffSendsAndAnswersNothing

The native game: no frame at entry, no answer to a request.
================
*/
func TestClassicMenuOffSendsAndAnswersNothing(t *testing.T) {
	rt, c := classicMenuFixture(t, false, true)
	if got := classicMenuEntryPayloads(rt, c); len(got) != 0 {
		t.Errorf("without the menu the entry sends %v", got)
	}
	for _, payload := range [][]byte{{classicmenu.RequestList, 0, 0}, {classicmenu.RequestOpen, 10, 0}} {
		if result := rt.HandleClassicMenu(testDivision, c, payload); len(result.Frames) != 0 {
			t.Errorf("without the menu the request % x is answered with %+v", payload, result.Frames)
		}
	}
}

/*
================
TestClassicMenuEntryFollowsTheEvent

The entry frame lists the winter entry only while the event runs, and a
list request answers the same menu.
================
*/
func TestClassicMenuEntryFollowsTheEvent(t *testing.T) {
	for _, christmas := range []bool{false, true} {
		rt, c := classicMenuFixture(t, true, christmas)
		got := classicMenuEntryPayloads(rt, c)
		if len(got) != 1 || strings.Contains(got[0], "Winter Event") != christmas || !strings.Contains(got[0], "Server Rules") {
			t.Errorf("event %v: the entry sends %v", christmas, got)
			continue
		}
		listed := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestList, 0, 0}).Frames
		if len(listed) != 1 || listed[0].Opcode != classicmenu.OpMenu || string(listed[0].Payload) != got[0] {
			t.Errorf("event %v: a list request answers %+v", christmas, listed)
		}
	}
}

/*
================
TestClassicMenuOpenChecksTheCondition

A visible entry answers its page; the winter entry outside the event,
an unknown entry and a malformed body never answer a page.
================
*/
func TestClassicMenuOpenChecksTheCondition(t *testing.T) {
	rt, c := classicMenuFixture(t, true, false)
	page := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestOpen, 10, 0}).Frames
	if len(page) != 1 || page[0].Opcode != classicmenu.OpPage || !strings.Contains(string(page[0].Payload), "Be kind.") {
		t.Fatalf("opening the rules answers %+v", page)
	}
	for _, id := range []byte{20, 99} {
		stale := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestOpen, id, 0}).Frames
		if len(stale) != 1 || stale[0].Opcode != classicmenu.OpMenu || strings.Contains(string(stale[0].Payload), "Winter Event") {
			t.Errorf("opening entry %d outside the event answers %+v", id, stale)
		}
	}
	if result := rt.HandleClassicMenu(testDivision, c, []byte{7}); len(result.Frames) != 0 {
		t.Errorf("a malformed request is answered with %+v", result.Frames)
	}
	rt, c = classicMenuFixture(t, true, true)
	winter := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestOpen, 20, 0}).Frames
	if len(winter) != 1 || winter[0].Opcode != classicmenu.OpPage || !strings.Contains(string(winter[0].Payload), "Snow slaves") {
		t.Errorf("opening the winter page during the event answers %+v", winter)
	}
}
