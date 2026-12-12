/*
===========================================================================

auraking_test.go - the table of AuraKing's released skills

What the table's rows become, which rows are refused, what the setting
accepts and what a client is sent.

===========================================================================
*/

package auraking

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

/*
================
TestCompile

One row per skill group; rows out of service and empty rows are passed over.
================
*/
func TestCompile(t *testing.T) {
	skills, err := Compile([][]string{
		{"1", "759", "SKILL_CH_COLD_SHIELD_A", "buff", "Snow Shield - Novice"},
		{"1", "307", "SKILL_CH_WATER_CANCEL_A", " Debuff ", "Vital Spot-Muscle"},
		{"0", "999", "SKILL_OFF", "buff", "out of service"},
		{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 2 || skills[759] != KindBuff || skills[307] != KindDebuff {
		t.Fatalf("skills = %v, want 759 buff and 307 debuff", skills)
	}
}

/*
================
TestCompileNamesTheBadRow
================
*/
func TestCompileNamesTheBadRow(t *testing.T) {
	for name, rows := range map[string][][]string{
		"too few columns": {{"1", "759", "CODE"}},
		"no group":        {{"1", "abc", "CODE", "buff"}},
		"group zero":      {{"1", "0", "CODE", "buff"}},
		"unknown kind":    {{"1", "759", "CODE", "aura"}},
		"group twice":     {{"1", "759", "CODE", "buff"}, {"1", "759", "CODE", "debuff"}},
	} {
		if _, err := Compile(rows); err == nil || !strings.Contains(err.Error(), TableFile) {
			t.Fatalf("%s: err = %v, want an error naming %s", name, err, TableFile)
		}
	}
}

/*
================
TestLoadNeedsTheTable
================
*/
func TestLoadNeedsTheTable(t *testing.T) {
	dir := t.TempDir()
	read := func(string) [][]string { return [][]string{{"1", "759", "CODE", "buff"}} }
	if _, err := Load(dir, read); err == nil || !strings.Contains(err.Error(), TableFile) {
		t.Fatalf("missing table: err = %v, want an error naming %s", err, TableFile)
	}
	if err := os.WriteFile(filepath.Join(dir, TableFile), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	skills, err := Load(dir, read)
	if err != nil || skills[759] != KindBuff {
		t.Fatalf("skills = %v, err = %v", skills, err)
	}
}

/*
================
TestParseEnabled

Off is the native default; a typo is refused.
================
*/
func TestParseEnabled(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, " ON ": true, "1": true} {
		if got, err := ParseEnabled(text); err != nil || got != want {
			t.Fatalf("ParseEnabled(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	if _, err := ParseEnabled("yes please"); err == nil {
		t.Fatal("a malformed value was accepted")
	}
}

/*
================
TestEncode

Groups in rising order, each with its kind.
================
*/
func TestEncode(t *testing.T) {
	got := string(Encode(Skills{759: KindBuff, 307: KindDebuff}, []uint32{8, 14}))
	if want := `{"version":1,"skills":[[307,1],[759,0]],"statuses":[8,14]}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

/*
================
TestCompileStatuses

Bits in rising order; a bit outside the status word or named twice is
refused; a shard without the table releases none.
================
*/
func TestCompileStatuses(t *testing.T) {
	bits, err := CompileStatuses([][]string{
		{"1", "14", "STUN", "Stun"},
		{"1", "8", "SLOW", "Dull"},
		{"0", "6", "SLEEP", "Sleep"},
		{},
	})
	if err != nil || len(bits) != 2 || bits[0] != 8 || bits[1] != 14 {
		t.Fatalf("bits = %v, err = %v; want [8 14]", bits, err)
	}
	for name, rows := range map[string][][]string{
		"too few columns": {{"1"}},
		"no bit":          {{"1", "stun"}},
		"bit too high":    {{"1", "32"}},
		"bit twice":       {{"1", "14"}, {"1", "14"}},
	} {
		if _, err := CompileStatuses(rows); err == nil || !strings.Contains(err.Error(), StatusTableFile) {
			t.Fatalf("%s: err = %v, want an error naming %s", name, err, StatusTableFile)
		}
	}
	none, err := LoadStatuses(t.TempDir(), func(string) [][]string { return nil })
	if err != nil || len(none) != 0 {
		t.Fatalf("no table: bits = %v, err = %v", none, err)
	}
}
