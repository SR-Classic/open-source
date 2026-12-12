/*
===========================================================================

capstage_test.go - the cap stage table: the setting, the rows, the refusals

===========================================================================
*/

package capstage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testRows are three stages and one row out of service.
var testRows = [][]string{
	{"// service", "cap", "drop degree", "top C", "top Sun", "fallback", "mastery China", "mastery Europe"},
	{"1", "60", "7", "0", "0", "0", "210", "120"},
	{"1", "80", "8", "0", "1", "0", "0", "0"},
	{"1", "90", "9", "1", "1", "0", "300", "0"},
	{"0", "70", "99", "x", "x", "x", "x", "x"},
}

/*
================
readTestRows

A reader for FromEnv that splits a tab-separated test file.
================
*/
func readTestRows(path string) [][]string {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rows [][]string
	for _, line := range strings.Split(string(text), "\n") {
		if line != "" {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	return rows
}

/*
================
TestParseCapIsNativeUnlessALevel
================
*/
func TestParseCapIsNativeUnlessALevel(t *testing.T) {
	for text, want := range map[string]int64{"": 0, "off": 0, " OFF ": 0, "0": 0, "false": 0, "60": 60, " 80 ": 80, "90": 90, "1": 1} {
		if got, err := ParseCap(text); err != nil || got != want {
			t.Fatalf("ParseCap(%q) = %d, %v; want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"on", "91", "110", "-1", "6o", "60.5"} {
		if _, err := ParseCap(text); err == nil {
			t.Fatalf("ParseCap(%q) passed", text)
		}
	}
}

/*
================
TestCompileReadsTheNamedStage
================
*/
func TestCompileReadsTheNamedStage(t *testing.T) {
	stage, err := Compile(testRows, 60)
	if err != nil {
		t.Fatal(err)
	}
	want := Stage{Level: 60, DropDegree: 7, MasteryChina: 210, MasteryEurope: 120}
	if stage != want {
		t.Fatalf("stage 60 = %+v, want %+v", stage, want)
	}
	stage, err = Compile(testRows, 80)
	if err != nil {
		t.Fatal(err)
	}
	want = Stage{Level: 80, DropDegree: 8, TopSun: true}
	if stage != want {
		t.Fatalf("stage 80 = %+v, want %+v", stage, want)
	}
}

/*
================
TestCompileRefusesBrokenTables

A cap without a row, a cap with two rows and a cell outside its bounds
each refuse; a broken row of another stage refuses too, so a typo in the
next stage is found before the day it is chosen.
================
*/
func TestCompileRefusesBrokenTables(t *testing.T) {
	if _, err := Compile(testRows, 70); err == nil {
		t.Fatal("a cap whose row is out of service compiled")
	}
	twice := append(append([][]string{}, testRows...), []string{"1", "60", "7", "1", "1", "0", "0", "0"})
	if _, err := Compile(twice, 60); err == nil {
		t.Fatal("two rows for one cap compiled")
	}
	for name, row := range map[string][]string{
		"short row":       {"1", "80", "8", "0", "0", "0", "0"},
		"cap above 90":    {"1", "91", "8", "0", "0", "0", "0", "0"},
		"degree zero":     {"1", "80", "0", "0", "0", "0", "0", "0"},
		"tier not 0 or 1": {"1", "80", "8", "2", "0", "0", "0", "0"},
		"percent 101":     {"1", "80", "8", "0", "0", "101", "0", "0"},
		"mastery text":    {"1", "80", "8", "0", "0", "0", "many", "0"},
	} {
		rows := [][]string{testRows[1], row}
		if _, err := Compile(rows, 60); err == nil {
			t.Fatalf("%s compiled", name)
		}
	}
}

/*
================
TestFromEnvOffNeverReadsTheTable

Both settings: off is the zero stage and touches no file, on reads the
named row and refuses a missing table.
================
*/
func TestFromEnvOffNeverReadsTheTable(t *testing.T) {
	read := func(string) [][]string {
		t.Fatal("the table was read with the setting off")
		return nil
	}
	t.Setenv(EnvProgressiveCap, "off")
	stage, err := FromEnv(t.TempDir(), read)
	if err != nil || stage.Active() {
		t.Fatalf("off: %+v, %v", stage, err)
	}
	if !stage.AdmitsMonsterLevel(90) {
		t.Fatal("the native game refused a monster")
	}

	t.Setenv(EnvProgressiveCap, "60")
	if _, err := FromEnv(t.TempDir(), readTestRows); err == nil {
		t.Fatal("a missing table passed")
	}
	dir := t.TempDir()
	text := "1\t60\t7\t0\t0\t0\t210\t120\n"
	if err := os.WriteFile(filepath.Join(dir, TableFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	stage, err = FromEnv(dir, readTestRows)
	if err != nil || stage.Level != 60 {
		t.Fatalf("on: %+v, %v", stage, err)
	}
	if !stage.AdmitsMonsterLevel(60) || stage.AdmitsMonsterLevel(61) {
		t.Fatal("the cap itself must stay and the level above it must go")
	}

	t.Setenv(EnvProgressiveCap, "sixty")
	if _, err := FromEnv(dir, readTestRows); err == nil {
		t.Fatal("a malformed setting passed")
	}
}

/*
================
TestExcludesDropByDegreeAndTopTier

Off nothing is excluded. On: above the stage's degree nothing drops, below
it everything does, and in it tier C and the Seal of Sun follow the row.
Items without a degree and the own-degree alchemy goods always pass.
================
*/
func TestExcludesDropByDegreeAndTopTier(t *testing.T) {
	gear := func(degree, tier int, sealed bool) Drop {
		return Drop{Degree: degree, Equipment: true, Sealed: sealed, Tier: tier}
	}
	if (Stage{}).ExcludesDrop(gear(12, 2, true)) {
		t.Fatal("the native game excluded a drop")
	}
	stage := Stage{Level: 60, DropDegree: 7}
	for name, tc := range map[string]struct {
		drop Drop
		want bool
	}{
		"degree 8 A":     {gear(8, 0, false), true},
		"degree 8 stone": {Drop{Degree: 8}, true},
		"degree 7 stone": {Drop{Degree: 7}, false},
		"gold":           {Drop{}, false},
		"degree 7 A":     {gear(7, 0, false), false},
		"degree 7 B":     {gear(7, 1, false), false},
		"degree 7 C":     {gear(7, 2, false), true},
		"degree 7 Star":  {gear(7, 0, true), false},
		"degree 7 Moon":  {gear(7, 1, true), false},
		"degree 7 Sun":   {gear(7, 2, true), true},
		"degree 6 C":     {gear(6, 2, false), false},
		"degree 6 Sun":   {gear(6, 2, true), false},
		"degree 1 C":     {gear(1, 2, false), false},
	} {
		if got := stage.ExcludesDrop(tc.drop); got != tc.want {
			t.Fatalf("%s: excluded %v, want %v", name, got, tc.want)
		}
	}
	open := Stage{Level: 60, DropDegree: 7, TopC: true, TopSun: true}
	if open.ExcludesDrop(gear(7, 2, false)) || open.ExcludesDrop(gear(7, 2, true)) {
		t.Fatal("a row that admits the top tier excluded it")
	}
	if !open.ExcludesDrop(gear(8, 0, false)) {
		t.Fatal("a row that admits the top tier admitted the next degree")
	}
}

/*
================
TestExcludesShopGoodBelowTheStageDegree

Off every shelf is native. On, no NPC sells the stage's degree or a higher
one, and below it only the first tier; goods that are not equipment stay.
================
*/
func TestExcludesShopGoodBelowTheStageDegree(t *testing.T) {
	gear := func(degree, tier int, sealed bool) Drop {
		return Drop{Degree: degree, Equipment: true, Sealed: sealed, Tier: tier}
	}
	if (Stage{}).ExcludesShopGood(gear(9, 2, true)) {
		t.Fatal("the native game withheld a shop good")
	}
	stage := Stage{Level: 60, DropDegree: 7, TopC: true, TopSun: true}
	for name, tc := range map[string]struct {
		good Drop
		want bool
	}{
		"degree 6 A":     {gear(6, 0, false), false},
		"degree 1 A":     {gear(1, 0, false), false},
		"degree 6 B":     {gear(6, 1, false), true},
		"degree 6 Moon":  {gear(6, 1, true), true},
		"degree 7 A":     {gear(7, 0, false), true},
		"degree 8 A":     {gear(8, 0, false), true},
		"degree 8 stone": {Drop{Degree: 8}, false},
		"potion":         {Drop{}, false},
	} {
		if got := stage.ExcludesShopGood(tc.good); got != tc.want {
			t.Fatalf("%s: withheld %v, want %v", name, got, tc.want)
		}
	}
}

/*
================
TestFallbackClassIsTheBestAdmittedPiece

Classes count from 0, three per degree. At the stage of degree 7 tier C
falls to B and the Seal of Sun to Moon, a degree 8 piece to its own tier
of degree 7, and a degree 8 third tier to the second of degree 7. A row
that admits the third tier keeps it.
================
*/
func TestFallbackClassIsTheBestAdmittedPiece(t *testing.T) {
	stage := Stage{Level: 60, DropDegree: 7}
	for name, tc := range map[string]struct {
		drop Drop
		want int
	}{
		"degree 7 C":    {Drop{Degree: 7, Equipment: true, Tier: 2}, 19},
		"degree 7 Sun":  {Drop{Degree: 7, Equipment: true, Sealed: true, Tier: 2}, 19},
		"degree 8 A":    {Drop{Degree: 8, Equipment: true}, 18},
		"degree 8 Moon": {Drop{Degree: 8, Equipment: true, Sealed: true, Tier: 1}, 19},
		"degree 9 C":    {Drop{Degree: 9, Equipment: true, Tier: 2}, 19},
	} {
		if got := stage.FallbackClass(tc.drop); got != tc.want {
			t.Fatalf("%s: class %d, want %d", name, got, tc.want)
		}
	}
	open := Stage{Level: 60, DropDegree: 7, TopC: true}
	if got := open.FallbackClass(Drop{Degree: 8, Equipment: true, Tier: 2}); got != 20 {
		t.Fatalf("a row that admits tier C fell back to class %d, want 20", got)
	}
}
