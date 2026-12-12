package action

import (
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/siege"
	"opensro.online/server/internal/game/world/fortress"
)

/*
================
TestClassicMenuListsTheFortressWarOnTop

The fortress war's three rows open the event list: the war, the guilds'
registration and the tax period, with the status of the period the server
is really in and the schedule's window. Without a schedule there is none.
================
*/
func TestClassicMenuListsTheFortressWarOnTop(t *testing.T) {
	rt, _ := newTestRuntime(rebirthTestCharacter(80, 0), testItems())
	rt.Fortresses = fortress.New([]fortress.Catalog{{ID: 1}})
	// Wednesday 2026-12-09 19:00 UTC: an hour before the war, the tax day.
	now := time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)
	if rows := rt.classicMenuFortressRows(testDivision, now); len(rows) != 0 {
		t.Fatalf("rows without a schedule: %+v", rows)
	}
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }
	rt.FortressPeriods = func(int64) []siege.Window {
		return []siege.Window{
			{Name: "SiegeProgressing", Start: day(9, 20, 0), End: day(9, 22, 0)},
			{Name: "AllowSiegeRequest", Start: day(13, 0, 0), End: day(15, 23, 59)},
			{Name: "AllowSiegeTaxJob", Start: day(9, 0, 0), End: day(9, 23, 59), Running: true},
			{Name: "SomethingElse", Start: day(9, 0, 0), End: day(9, 1, 0)},
		}
	}
	// Port-only: a shard with every fortress switched off lists none.
	served := rt.Fortresses
	rt.Fortresses = fortress.New(nil)
	if rows := rt.classicMenuFortressRows(testDivision, now); len(rows) != 0 {
		t.Fatalf("rows without a fortress: %+v", rows)
	}
	rt.Fortresses = served
	rt.Fortresses.SetPeriod(testDivision, fortress.PeriodTax, true)
	rows := rt.classicMenuFortressRows(testDivision, now)
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	want := [][4]string{
		{"Fortress War", classicMenuEventUpcoming, "starts in 1 h 0 min", "Wed 20:00 - Wed 22:00"},
		{"Fortress War registration", classicMenuEventUpcoming, "opens in 3 days", "Sun 00:00 - Tue 23:59"},
		{"Fortress tax change", classicMenuEventActive, "4 h 59 min left to change the tax", "Wed 00:00 - Wed 23:59"},
	}
	for i, row := range rows {
		got := [4]string{row[0].Text, row[1].Text, row[2].Text, row[4].Text}
		if got != want[i] {
			t.Errorf("row %d = %q, want %q", i, got, want[i])
		}
	}
	if rows[2][1].Tone != classicmenu.ToneGood {
		t.Errorf("the running tax period's tone = %v", rows[2][1].Tone)
	}
	// A war an operator started outside its window still reads as running.
	rt.Fortresses.SetPeriod(testDivision, fortress.PeriodWar, true)
	if row := rt.classicMenuFortressRows(testDivision, now)[0]; row[1].Text != classicMenuEventPlaying || row[2].Text != classicMenuFortressByHand {
		t.Errorf("a war started by hand = %q / %q", row[1].Text, row[2].Text)
	}
	// The built list opens with the fortress section: its heading, the
	// three periods, one row per fortress; the other events follow under a
	// heading of their own after a gap.
	rt.Fortresses = fortress.New([]fortress.Catalog{{ID: 1, CodeName: fortress.CodeJangan}, {ID: 4, CodeName: fortress.CodeConstantinople}})
	rt.Fortresses.Occupy(testDivision, 4, 77)
	table := rt.buildClassicMenuEvents(testDivision, now)
	var first []string
	for _, row := range table.Rows {
		first = append(first, row[0].Text+"/"+row[1].Text)
	}
	wantList := []string{"- FORTRESS WAR/", "Fortress War/UPCOMING", "Fortress War registration/UPCOMING", "Fortress tax change/UPCOMING",
		"Jangan Fortress/FREE", "Constantinople Fortress/HELD", "/", "- GENERAL EVENTS/", "Capture the Flag/UPCOMING"}
	if strings.Join(first, ";") != strings.Join(wantList, ";") {
		t.Errorf("the event list reads %q, want %q", first, wantList)
	}
}
