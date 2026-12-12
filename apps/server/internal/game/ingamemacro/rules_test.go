/*
===========================================================================

rules_test.go - the Ingame Macro's rule table and its conversation

===========================================================================
*/

package ingamemacro

import (
	"strings"
	"testing"
)

// region is the number of the region in column x and row y.
func region(x, y int) uint16 {
	return uint16(y*256 + x)
}

/*
================
TestRulesForbidEverythingButTheAllowedGround

Nothing is allowed without an ALLOW box, a DENY box closes a spot inside
an allowed one and always wins, and a dungeon region is in no box.
================
*/
func TestRulesForbidEverythingButTheAllowedGround(t *testing.T) {
	empty, err := CompileRules(nil)
	if err != nil {
		t.Fatalf("CompileRules: %v", err)
	}
	if empty.Allows(region(100, 100)) {
		t.Fatal("a table without an ALLOW row allows a region")
	}
	var none *Rules
	if none.Allows(region(100, 100)) {
		t.Fatal("no rules allow a region")
	}
	rules, err := CompileRules([][]string{
		{"// service", "rule", "x from", "x to", "y from", "y to"},
		{"1", "allow", "90", "130", "60", "100"},
		{"1", "DENY", "102", "119", "67", "79"},
		{"0", "ALLOW", "0", "255", "0", "127"},
	})
	if err != nil {
		t.Fatalf("CompileRules: %v", err)
	}
	for _, tc := range []struct {
		x, y int
		want bool
	}{
		{95, 65, true}, {90, 60, true}, {130, 100, true},
		{89, 65, false}, {131, 65, false}, {95, 59, false}, {95, 101, false},
		{102, 67, false}, {119, 79, false}, {110, 70, false},
		{101, 67, true}, {120, 79, true},
	} {
		if got := rules.Allows(region(tc.x, tc.y)); got != tc.want {
			t.Errorf("region x %d y %d: allowed %v, want %v", tc.x, tc.y, got, tc.want)
		}
	}
	if rules.Allows(0x8001) {
		t.Fatal("a dungeon region is allowed")
	}
}

/*
================
TestCompileRulesNamesTheBadRow
================
*/
func TestCompileRulesNamesTheBadRow(t *testing.T) {
	for name, row := range map[string][]string{
		"a short row":           {"1", "ALLOW", "1", "2", "3"},
		"an unknown rule":       {"1", "MAYBE", "1", "2", "3", "4"},
		"a number off the grid": {"1", "ALLOW", "1", "256", "3", "4"},
		"a word for a number":   {"1", "ALLOW", "one", "2", "3", "4"},
		"a box turned around":   {"1", "ALLOW", "9", "2", "3", "4"},
	} {
		if _, err := CompileRules([][]string{row}); err == nil || !strings.Contains(err.Error(), RuleTableFile) {
			t.Errorf("%s was accepted or its error does not name the table: %v", name, err)
		}
	}
}

/*
================
TestRequestAndState

The client's two words and nothing else are read; the shard's answer says
whether the macro runs and why not.
================
*/
func TestRequestAndState(t *testing.T) {
	if word, ok := DecodeRequest([]byte{RequestStart}); !ok || word != RequestStart {
		t.Fatalf("start reads %d, %v", word, ok)
	}
	if word, ok := DecodeRequest([]byte{RequestStop}); !ok || word != RequestStop {
		t.Fatalf("stop reads %d, %v", word, ok)
	}
	for _, bad := range [][]byte{nil, {2}, {1, 0}} {
		if _, ok := DecodeRequest(bad); ok {
			t.Fatalf("%v was read as a request", bad)
		}
	}
	if got := string(EncodeState(true, "")); got != `{"version":1,"running":true,"reason":""}` {
		t.Fatalf("a yes encodes as %s", got)
	}
	if got := string(EncodeState(false, "Not here.")); got != `{"version":1,"running":false,"reason":"Not here."}` {
		t.Fatalf("a no encodes as %s", got)
	}
}
