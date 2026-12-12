/*
===========================================================================

live_test.go - the menu's request budget and the placeholders of a page

===========================================================================
*/

package classicmenu

import (
	"strings"
	"testing"
	"time"
)

func TestLimiterHoldsACharacterToItsBudget(t *testing.T) {
	var limiter Limiter
	now := time.Unix(1000, 0)
	for i := range RequestBurst {
		if !limiter.Allow("Spammer", now) {
			t.Fatalf("request %d of the burst was dropped", i+1)
		}
	}
	// 2000 more in the same instant: none passes, and nobody else pays.
	for range 2000 {
		if limiter.Allow("Spammer", now) {
			t.Fatal("a request past the burst passed")
		}
	}
	if !limiter.Allow("Reader", now) {
		t.Error("another character was dropped for the spammer's requests")
	}
	// The budget comes back one request per interval, up to the burst.
	if limiter.Allow("Spammer", now.Add(RequestInterval/2)) {
		t.Error("half an interval gave a request back")
	}
	if !limiter.Allow("Spammer", now.Add(RequestInterval)) {
		t.Error("a full interval gave no request back")
	}
	later := now.Add(time.Hour)
	passed := 0
	for range RequestBurst * 3 {
		if limiter.Allow("Spammer", later) {
			passed++
		}
	}
	if passed != RequestBurst {
		t.Errorf("after a long rest %d requests passed, the burst is %d", passed, RequestBurst)
	}
	// A clock that steps back takes nothing away and gives nothing.
	if limiter.Allow("Spammer", now) {
		t.Error("a clock stepping back refilled the budget")
	}
}

func TestLimiterForgetsIdleCharacters(t *testing.T) {
	var limiter Limiter
	now := time.Unix(1000, 0)
	for i := range 100 {
		limiter.Allow("Visitor"+strings.Repeat("x", i), now)
	}
	later := now.Add(2 * limiterIdle)
	for range limiterSweep {
		limiter.Allow("Reader", later)
	}
	if got := len(limiter.buckets); got != 1 {
		t.Errorf("the limiter still remembers %d characters, only the reader asked lately", got)
	}
}

func TestCompileRefusesAnUnknownPlaceholder(t *testing.T) {
	entries := rows("1|10|1|A|icon/a.ddj|PAGE|1|ALWAYS")
	if _, err := Compile(entries, rows("1|1|1|TEXT|Snow: {CHRISTMAS_SNOW} until {CHRISTMAS_END}")); err != nil {
		t.Errorf("known placeholders were refused: %v", err)
	}
	if _, err := Compile(entries, rows("1|1|1|TEXT|Snow: {CHRISTMAS_SNOWW}")); err == nil {
		t.Error("a misspelt placeholder was accepted")
	}
	// Braces that are not a placeholder name are plain text.
	if _, err := Compile(entries, rows("1|1|1|TEXT|Use {this} or { } freely")); err != nil {
		t.Errorf("plain braces were refused: %v", err)
	}
}

func TestFillReplacesPlaceholdersOncePerPage(t *testing.T) {
	asked := map[string]int{}
	value := func(name string) string {
		asked[name]++
		return map[string]string{PlaceholderChristmasSnow: "snowing", PlaceholderChristmasEnd: "Jan 3\x01"}[name]
	}
	lines := []Line{
		{StyleHead, "Snow"},
		{StyleText, "{CHRISTMAS_SNOW} and again {CHRISTMAS_SNOW}"},
		{StyleText, "Ends {CHRISTMAS_END}, {this} stays"},
		{StyleText, ""},
	}
	got := Fill(lines, value)
	want := []Line{
		{StyleHead, "Snow"},
		{StyleText, "snowing and again snowing"},
		{StyleText, "Ends Jan 3 , {this} stays"},
		{StyleText, ""},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if asked[PlaceholderChristmasSnow] != 1 || asked[PlaceholderChristmasEnd] != 1 {
		t.Errorf("values were asked %v times, once each is enough", asked)
	}
	if lines[1].Text != "{CHRISTMAS_SNOW} and again {CHRISTMAS_SNOW}" {
		t.Error("Fill changed the table's own lines")
	}
	long := Fill([]Line{{StyleText, "{CHRISTMAS_SNOW}"}}, func(string) string { return strings.Repeat("x", 1000) })
	if len([]rune(long[0].Text)) != MaxFilledRunes {
		t.Errorf("a filled line has %d characters, the bound is %d", len([]rune(long[0].Text)), MaxFilledRunes)
	}
}
