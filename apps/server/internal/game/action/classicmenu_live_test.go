/*
===========================================================================

classicmenu_live_test.go - the menu's request budget and live page values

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
TestClassicMenuDropsRequestsPastTheBudget

A character that asks faster than a reader gets no answer past its
burst, and reads again once the budget is back.
================
*/
func TestClassicMenuDropsRequestsPastTheBudget(t *testing.T) {
	rt, c := classicMenuFixture(t, true, false)
	clock := rt.Now()
	rt.Now = func() time.Time { return clock }
	request := []byte{classicmenu.RequestOpen, 10, 0}
	answered := 0
	for range 2000 {
		if len(rt.HandleClassicMenu(testDivision, c, request).Frames) != 0 {
			answered++
		}
	}
	if answered != classicmenu.RequestBurst {
		t.Fatalf("2000 requests in one instant got %d answers, the burst is %d", answered, classicmenu.RequestBurst)
	}
	clock = clock.Add(classicmenu.RequestInterval)
	if len(rt.HandleClassicMenu(testDivision, c, request).Frames) != 1 {
		t.Error("after one interval the character still gets no answer")
	}
}

/*
================
TestClassicMenuMoment
================
*/
func TestClassicMenuMoment(t *testing.T) {
	now := time.Date(2026, 11, 24, 21, 48, 30, 0, time.UTC)
	for left, want := range map[time.Duration]string{
		-time.Minute:                  "Nov 24 21:47 UTC",
		30 * time.Second:              "Nov 24 21:49 UTC (in under a minute)",
		12 * time.Minute:              "Nov 24 22:00 UTC (in 12 min)",
		3*time.Hour + 5*time.Minute:   "Nov 25 00:53 UTC (in 3 h 5 min)",
		40*24*time.Hour + 2*time.Hour: "Jan 3 23:48 UTC (in 40 days)",
	} {
		if got := classicMenuMoment(now.Add(left), now); got != want {
			t.Errorf("a moment %v away reads %q, want %q", left, got, want)
		}
	}
}

/*
================
TestClassicMenuFillsLiveValues

A page line with placeholders is answered with the values of the moment:
during the event the snow line names a time, and no brace reaches the
client.
================
*/
func TestClassicMenuFillsLiveValues(t *testing.T) {
	rt, c := classicMenuFixture(t, false, true)
	table := func(text string) [][]string {
		var rows [][]string
		for _, line := range strings.Split(text, "\n") {
			rows = append(rows, strings.Split(line, "\t"))
		}
		return rows
	}
	menu, err := classicmenu.Compile(
		table("1\t20\t10\tWinter Event\ticon/etc/winter.ddj\tPAGE\t2\tEVENT_CHRISTMAS"),
		table("1\t2\t1\tTEXT\tEnds {CHRISTMAS_END}\n1\t2\t2\tTEXT\t{CHRISTMAS_SNOW}\n1\t2\t3\tTEXT\tKnights: {CHRISTMAS_KNIGHTS} Princess: {CHRISTMAS_PRINCESS}"),
	)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	rt.ClassicMenu = menu
	frames := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestOpen, 20, 0}).Frames
	if len(frames) != 1 || frames[0].Opcode != classicmenu.OpPage {
		t.Fatalf("opening the winter page answers %+v", frames)
	}
	page := string(frames[0].Payload)
	if strings.ContainsAny(page, "{}") && strings.Contains(page, "{CHRISTMAS") {
		t.Errorf("a placeholder reached the client: %s", page)
	}
	if !strings.Contains(page, "Ends Jan 3 00:00 UTC") {
		t.Errorf("the end of the event is missing: %s", page)
	}
	if !strings.Contains(page, "snow") {
		t.Errorf("the snow line is missing: %s", page)
	}
	// This fixture places no monsters, so no wave is promised.
	if !strings.Contains(page, "Knights: "+classicMenuNothingPlanned) {
		t.Errorf("a wave was promised on a shard without its fields: %s", page)
	}
}
