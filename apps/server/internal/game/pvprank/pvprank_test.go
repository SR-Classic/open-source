/*
===========================================================================

pvprank_test.go - the PvP rank's tables, arithmetic, ledger and records

===========================================================================
*/

package pvprank

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

/*
================
testRules

The rule rows of 2026-12-02, with one cell replaced when
name is given.
================
*/
func testRules(name, value string) [][]string {
	rows := [][]string{
		{"1", "start_level", "60"}, {"1", "kill_xp", "100"}, {"1", "kill_xp_min", "30"},
		{"1", "higher_rank_percent", "25"}, {"1", "lower_rank_percent", "5"},
		{"1", "assist_xp", "25"}, {"1", "assist_seconds", "10"}, {"1", "party_assist_metres", "150"},
		{"1", "brake_kills", "3"}, {"1", "brake_minutes", "10"},
		{"1", "vehicle_xp", "10"}, {"1", "transport_xp", "20"},
		{"1", "win_xp", "150"}, {"1", "flag_xp", "75"}, {"1", "point_xp", "40"},
		{"1", "first_rank_xp", "500"}, {"1", "rank_growth_percent", "40"},
	}
	for index := range rows {
		if rows[index][1] == name {
			rows[index][2] = value
		}
	}
	return rows
}

/*
================
testRanks

count rank rows numbered from 1.
================
*/
func testRanks(count int) [][]string {
	var rows [][]string
	for number := 1; number <= count; number++ {
		rows = append(rows, []string{"1", fmt.Sprint(number), fmt.Sprintf("Rank %d", number), fmt.Sprint(8000300 + number)})
	}
	return rows
}

/*
================
TestCompileReadsTheOwnersRules
================
*/
func TestCompileReadsTheOwnersRules(t *testing.T) {
	table, err := Compile(testRules("", ""), testRanks(20))
	if err != nil {
		t.Fatal(err)
	}
	rules := table.Rules
	if rules.StartLevel != 60 || rules.AssistMs != 10_000 || rules.PartyUnits != 1500 || rules.BrakeMs != 600_000 || rules.BrakeKills != 3 {
		t.Fatalf("rules read as %+v", rules)
	}
	// 500 for the first step, 40 % more for each further one.
	if table.Ranks[0].XP != 0 || table.Ranks[1].XP != 500 || table.Ranks[2].XP != 1200 || table.Ranks[3].XP != 2180 {
		t.Fatalf("rank totals %d %d %d %d", table.Ranks[0].XP, table.Ranks[1].XP, table.Ranks[2].XP, table.Ranks[3].XP)
	}
	if top := table.Ranks[19].XP; top < 700_000 || top > 800_000 {
		t.Fatalf("rank 20 needs %d XP, the curve is about 746,000", top)
	}
	if len(table.Skills()) != 20 {
		t.Fatalf("%d icon skills", len(table.Skills()))
	}
}

/*
================
TestCompileRefusesABadTable
================
*/
func TestCompileRefusesABadTable(t *testing.T) {
	gap := testRanks(3)
	gap[2][1] = "5"
	for name, input := range map[string]struct {
		rules, ranks [][]string
		want         string
	}{
		"value out of range": {testRules("start_level", "0"), testRanks(2), "start_level"},
		"not a number":       {testRules("kill_xp", "many"), testRanks(2), "kill_xp"},
		"missing rule":       {testRules("", "")[1:], testRanks(2), "start_level"},
		"unknown rule":       {append(testRules("", ""), []string{"1", "derank", "1"}), testRanks(2), "derank"},
		"rule twice":         {append(testRules("", ""), []string{"1", "kill_xp", "1"}), testRanks(2), "twice"},
		"no rank":            {testRules("", ""), nil, "no active rank"},
		"rank gap":           {testRules("", ""), gap, "without a gap"},
		"rank without name":  {testRules("", ""), [][]string{{"1", "1", " ", "0"}}, "name"},
	} {
		if _, err := Compile(input.rules, input.ranks); err == nil || !strings.Contains(err.Error(), input.want) {
			t.Errorf("%s: error %v, want one naming %q", name, err, input.want)
		}
	}
	// A row switched off is not read at all.
	off := append(testRules("", ""), []string{"0", "derank", "1"}, []string{"// comment"})
	if _, err := Compile(off, testRanks(1)); err != nil {
		t.Fatalf("a switched-off row was read: %v", err)
	}
}

/*
================
TestKillXPFollowsTheRankDifference

100 for equals, 25 % more per rank the victim is above, 5 % less per rank
below, never under 30.
================
*/
func TestKillXPFollowsTheRankDifference(t *testing.T) {
	table, err := Compile(testRules("", ""), testRanks(20))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		killer, victim int
		want           int64
	}{{5, 5, 100}, {5, 6, 125}, {1, 5, 200}, {6, 5, 95}, {10, 1, 55}, {20, 1, 30}, {1, 20, 575}} {
		if got := table.Rules.KillXP(c.killer, c.victim); got != c.want {
			t.Errorf("rank %d kills rank %d: %d XP, want %d", c.killer, c.victim, got, c.want)
		}
	}
}

/*
================
TestProgressAndState
================
*/
func TestProgressAndState(t *testing.T) {
	table, err := Compile(testRules("", ""), testRanks(3))
	if err != nil {
		t.Fatal(err)
	}
	if rank, into, need := table.Progress(499); rank.Number != 1 || into != 499 || need != 500 {
		t.Fatalf("499 XP: rank %d, %d of %d", rank.Number, into, need)
	}
	if rank, into, need := table.Progress(600); rank.Number != 2 || into != 100 || need != 700 {
		t.Fatalf("600 XP: rank %d, %d of %d", rank.Number, into, need)
	}
	if rank, into, need := table.Progress(999_999); rank.Number != 3 || into != 0 || need != 0 {
		t.Fatalf("the last rank: rank %d, %d of %d", rank.Number, into, need)
	}
	if state := table.State(59, 600); state.Unlocked || state.Rank != 0 || state.StartLevel != 60 {
		t.Fatalf("below the start level: %+v", state)
	}
	if state := table.State(60, 600); !state.Unlocked || state.Rank != 2 || state.Name != "Rank 2" || state.Skill != 8000302 || state.Ranks != 3 {
		t.Fatalf("at the start level: %+v", state)
	}
}

/*
================
TestLedgerAssistants

Hits on the victim and help for the killer inside the window, each player
once, without the two themselves; a full list forgets its oldest mark.
================
*/
func TestLedgerAssistants(t *testing.T) {
	key := func(gid uint32) Key { return Key{Division: "d", GID: gid} }
	ledger := NewLedger()
	killer, victim := key(1), key(2)
	ledger.NoteHit(victim, killer, 1000)
	ledger.NoteHit(victim, key(3), 1000)
	ledger.NoteHit(victim, key(4), 100)
	ledger.NoteHelp(killer, key(3), 2000)
	ledger.NoteHelp(killer, key(5), 9000)
	ledger.NoteHelp(killer, victim, 9000)
	got := ledger.Assistants(victim, killer, 10_500, 10_000)
	if len(got) != 2 || got[0] != key(3) || got[1] != key(5) {
		t.Fatalf("assistants %+v, want players 3 and 5", got)
	}
	if again := ledger.Assistants(victim, key(9), 10_500, 10_000); len(again) != 0 {
		t.Fatalf("the dead victim's hits were kept: %+v", again)
	}
	for gid := uint32(100); gid < 100+maxMarks+4; gid++ {
		ledger.NoteHit(victim, key(gid), int64(gid))
	}
	if got := ledger.Assistants(victim, key(9), 200, 10_000); len(got) != maxMarks || got[0] == key(100) {
		t.Fatalf("a full list holds %d marks, first %+v", len(got), got[0])
	}
}

/*
================
TestLedgerBrake

Three kills of the same victim are paid within the window of the first;
the window then starts anew. A vehicle counts apart from its owner.
================
*/
func TestLedgerBrake(t *testing.T) {
	ledger := NewLedger()
	killer, victim := Key{GID: 1}, Key{GID: 2}
	window := int64(600_000)
	for kill, want := range []bool{true, true, true, false} {
		if got := ledger.Pays(killer, victim, false, int64(kill)*1000, window, 3); got != want {
			t.Fatalf("kill %d paid %v, want %v", kill+1, got, want)
		}
	}
	if !ledger.Pays(killer, victim, true, 5000, window, 3) || !ledger.Pays(killer, Key{GID: 3}, false, 5000, window, 3) {
		t.Fatal("the brake of one victim held another back")
	}
	if !ledger.Pays(killer, victim, false, window, window, 3) {
		t.Fatal("the window did not start anew")
	}
	ledger.Prune(window*3, 10_000, window)
	if len(ledger.brakes) != 0 {
		t.Fatalf("%d brakes outlived their window", len(ledger.brakes))
	}
	if !NewLedger().Pays(killer, victim, false, 0, 0, 1) || !NewLedger().Pays(killer, victim, false, 1, 0, 1) {
		t.Fatal("a window of 0 braked")
	}
}

/*
================
TestRecordsSurviveARestart

A gain is written by Flush, not at once, and read again by the next start.
================
*/
func TestRecordsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	records, err := OpenRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	if before, after := records.Add("d:7", "Hero", 125); before != 0 || after != 125 {
		t.Fatalf("first gain %d -> %d", before, after)
	}
	records.Add("d:7", "Hero", 25)
	if err := records.Flush(10_000, false); err != nil {
		t.Fatal(err)
	}
	records.Add("d:7", "Hero", 50)
	// Too soon after the last write: this gain waits for the forced flush.
	if err := records.Flush(10_100, false); err != nil {
		t.Fatal(err)
	}
	again, err := OpenRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	if xp := again.XP("d:7"); xp != 150 {
		t.Fatalf("the file holds %d XP before the forced flush, want 150", xp)
	}
	if err := records.Flush(10_200, true); err != nil {
		t.Fatal(err)
	}
	if again, err = OpenRecords(dir); err != nil || again.XP("d:7") != 200 {
		t.Fatalf("after the forced flush: %d XP (%v)", again.XP("d:7"), err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".pvp-rank-*"))
	if len(matches) != 0 {
		t.Fatalf("staged files left behind: %v", matches)
	}
	var none *Records
	if before, after := none.Add("k", "n", 5); before != 0 || after != 0 || none.Flush(0, true) != nil {
		t.Fatal("a nil records remembered something")
	}
}
