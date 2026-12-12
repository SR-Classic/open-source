/*
===========================================================================

skills_test.go - the table of the Ingame Macro's skill lists

What the table's rows become, which rows are refused, and what a client
is sent.

===========================================================================
*/

package ingamemacro

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

/*
================
TestCompileSkills

One row per skill group; two lists share a row; none means never offered;
rows out of service and comments are passed over.
================
*/
func TestCompileSkills(t *testing.T) {
	lists, err := CompileSkills([][]string{
		{"1", "174", "SKILL_CH_SWORD_SMASH_A", "attack", "-", "Strike n' smash"},
		{"1", "296", "SKILL_CH_WATER_HEAL_A", "selfbuff,party", "-", "Heal"},
		{"1", "237", "SKILL_CH_COLD_GIGONGTA_A", " Imbue ", "-", "Ice river force"},
		{"1", "261", "SKILL_CH_LIGHTNING_GYEONGGONG_B", "none", "-", "Ghost walk"},
		{"0", "999", "SKILL_OFF", "attack", "-", "out of service"},
		{},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := SkillLists{174: ListAttack, 296: ListSelfBuff | ListParty, 237: ListImbue, 261: 0}
	if len(lists) != len(want) {
		t.Fatalf("lists = %v, want %v", lists, want)
	}
	for group, set := range want {
		if got, named := lists[group]; !named || got != set {
			t.Fatalf("group %d = %d (named %v), want %d", group, got, named, set)
		}
	}
}

/*
================
TestCompileSkillsNamesTheBadRow
================
*/
func TestCompileSkillsNamesTheBadRow(t *testing.T) {
	for name, rows := range map[string][][]string{
		"too few columns":    {{"1", "174", "CODE"}},
		"no group":           {{"1", "abc", "CODE", "attack"}},
		"group zero":         {{"1", "0", "CODE", "attack"}},
		"unknown list":       {{"1", "174", "CODE", "buff"}},
		"none beside a list": {{"1", "174", "CODE", "none,attack"}},
		"a group twice":      {{"1", "174", "CODE", "attack"}, {"1", "174", "CODE", "party"}},
	} {
		if _, err := CompileSkills(rows); err == nil || !strings.Contains(err.Error(), SkillTableFile) {
			t.Fatalf("%s: err = %v, want an error naming %s", name, err, SkillTableFile)
		}
	}
}

/*
================
TestLoadSkillsWithoutTheFile

A shard without the table has none, and that is no error: the client then
sorts the skills by its own rule.
================
*/
func TestLoadSkillsWithoutTheFile(t *testing.T) {
	read := func(string) [][]string { t.Fatal("a missing table was read"); return nil }
	lists, err := LoadSkills(t.TempDir(), read)
	if err != nil || lists != nil {
		t.Fatalf("lists = %v, err = %v, want neither", lists, err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, SkillTableFile), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	lists, err = LoadSkills(dir, func(string) [][]string { return [][]string{{"1", "174", "CODE", "attack"}} })
	if err != nil || lists[174] != ListAttack {
		t.Fatalf("lists = %v, err = %v", lists, err)
	}
}

/*
================
TestEncodeSkills
================
*/
func TestEncodeSkills(t *testing.T) {
	got := string(EncodeSkills(SkillLists{296: ListSelfBuff | ListParty, 174: ListAttack, 261: 0}))
	want := `{"version":1,"skills":[[174,1],[261,0],[296,10]]}`
	if got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}
