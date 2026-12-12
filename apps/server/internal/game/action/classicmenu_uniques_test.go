/*
===========================================================================

classicmenu_uniques_test.go - the menu's unique list on request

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
TestClassicMenuSpan
================
*/
func TestClassicMenuSpan(t *testing.T) {
	for span, want := range map[time.Duration]string{
		0:                             "under a minute",
		59 * time.Second:              "under a minute",
		12*time.Minute + time.Second:  "12 min",
		3*time.Hour + 5*time.Minute:   "3 h 5 min",
		47 * time.Hour:                "47 h 0 min",
		72*time.Hour + 30*time.Minute: "3 days",
	} {
		if got := classicMenuSpan(span); got != want {
			t.Errorf("a span of %v reads %q, want %q", span, got, want)
		}
	}
}

/*
================
TestClassicMenuUniquesEntryAnswersATable

Opening a UNIQUES entry answers the list, not a page; on a shard without
placed monsters the list says so instead of failing.
================
*/
func TestClassicMenuUniquesEntryAnswersATable(t *testing.T) {
	rt, c := classicMenuFixture(t, false, false)
	menu, err := classicmenu.Compile([][]string{strings.Split("1\t30\t1\tUniques\ticon/etc/unique.ddj\tUNIQUES\t0\tALWAYS", "\t")}, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	rt.ClassicMenu = menu
	frames := rt.HandleClassicMenu(testDivision, c, []byte{classicmenu.RequestOpen, 30, 0}).Frames
	if len(frames) != 1 || frames[0].Opcode != classicmenu.OpTable {
		t.Fatalf("opening the unique list answers %+v", frames)
	}
	body := string(frames[0].Payload)
	if !strings.Contains(body, `"title":"Uniques"`) || !strings.Contains(body, `"title":"Status"`) {
		t.Errorf("the list lacks its title or columns: %s", body)
	}
	if !strings.Contains(body, classicMenuUniquesNoneYet) {
		t.Errorf("a shard without monsters does not say so: %s", body)
	}
}
