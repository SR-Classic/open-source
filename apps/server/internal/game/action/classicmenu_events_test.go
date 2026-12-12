/*
===========================================================================

classicmenu_events_test.go - the menu's event list and its statuses

===========================================================================
*/
package action

import (
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
)

/*
================
classicMenuEventRows

The event list at one moment, as "event|status|tone|now|when" lines (the
reader's reward cell, which only the world bosses fill, is left out), without
the sections' heading and gap rows.
================
*/
func classicMenuEventRows(rt *Runtime, at time.Time) []string {
	var lines []string
	for _, row := range rt.buildClassicMenuEvents(testDivision, at).Rows {
		if row[1].Text == "" {
			continue
		}
		lines = append(lines, strings.Join([]string{row[0].Text, row[1].Text, string(row[1].Tone), row[2].Text, row[len(row)-1].Text}, "|"))
	}
	return lines
}

/*
================
TestClassicMenuEventsFollowTheClocks

The winter event is UPCOMING before its window, ACTIVE inside it and
gone after it or when switched off. Capture the Flag is UPCOMING until
its sign-up opens and REGISTER inside the sign-up window, with the house
against the minimum.
================
*/
func TestClassicMenuEventsFollowTheClocks(t *testing.T) {
	rt, _ := classicMenuFixture(t, false, true)
	day := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)

	before := classicMenuEventRows(rt, day.Add(-90*time.Minute))
	if len(before) != 2 || before[0] != "Winter Event|UPCOMING||starts in 1 h 30 min|Jan 1 - Jan 3" {
		t.Errorf("before the window the list is %q", before)
	}

	inside := classicMenuEventRows(rt, day.Add(12*time.Hour))
	if len(inside) != 2 || !strings.HasPrefix(inside[0], "Winter Event|ACTIVE|good|") || !strings.Contains(inside[0], "snow") ||
		!strings.HasSuffix(inside[0], "|Jan 1 - Jan 3") {
		t.Errorf("inside the window the list is %q", inside)
	}
	if inside[1] != "Capture the Flag|UPCOMING||sign-up opens in 7 h 50 min|daily 20:00 UTC" {
		t.Errorf("at noon Capture the Flag reads %q", inside[1])
	}

	signup := classicMenuEventRows(rt, day.Add(19*time.Hour+53*time.Minute))
	if signup[1] != "Capture the Flag|REGISTER|warn|7 min left to sign up (0 of 4 players)|daily 20:00 UTC" {
		t.Errorf("inside the sign-up window Capture the Flag reads %q", signup[1])
	}
	rt.flagWar.registrants = map[string]FlagWarRegistrant{
		flagWarKey(testDivision, "One"): {}, flagWarKey(testDivision, "Two"): {}, flagWarKey("another-division", "Three"): {},
	}
	if got := classicMenuEventRows(rt, day.Add(19*time.Hour+53*time.Minute))[1]; !strings.Contains(got, "(2 of 4 players)") {
		t.Errorf("with two signed up here Capture the Flag reads %q", got)
	}

	after := classicMenuEventRows(rt, day.Add(72*time.Hour))
	if len(after) != 1 || !strings.HasPrefix(after[0], "Capture the Flag|") {
		t.Errorf("after the window the list is %q", after)
	}

	off, _ := classicMenuFixture(t, false, false)
	if rows := classicMenuEventRows(off, day.Add(12*time.Hour)); len(rows) != 1 {
		t.Errorf("with the winter event off the list is %q", rows)
	}
}

/*
================
TestClassicMenuEventsEntryAnswersATable
================
*/
func TestClassicMenuEventsEntryAnswersATable(t *testing.T) {
	rt, c := classicMenuFixture(t, false, true)
	menu, err := classicmenu.Compile([][]string{strings.Split("1\t25\t1\tEvents\ticon/etc/events.ddj\tEVENTS\t0\tALWAYS", "\t")}, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	rt.ClassicMenu = menu
	frames := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestOpen, 25, 0}).Frames
	if len(frames) != 1 || frames[0].Opcode != classicmenu.OpTable {
		t.Fatalf("opening the event list answers %+v", frames)
	}
	body := string(frames[0].Payload)
	for _, want := range []string{`"title":"Events"`, "Winter Event", "Capture the Flag", `"tone":"good"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the event list lacks %s: %s", want, body)
		}
	}
	if list := string(classicmenu.EncodeMenu(menu.Visible(classicmenu.State{}))); !strings.Contains(list, `"kind":"table"`) {
		t.Errorf("the client is not told the entry is a table: %s", list)
	}
}
