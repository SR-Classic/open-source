/*
===========================================================================

customspawns_test.go - the own spawn table: switch, validation and nests

===========================================================================
*/
package monster

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// customSpawnRow is one valid row: three of the monster in region 25000,
// respawning after 5 to 10 seconds, roaming 40 units, appearing within 15,
// aggressive, seeing 60.
const customSpawnRow = "1\tMOB_UW_TEST\t25000\t100\t-2.5\t200\t3\t5\t10\t40\t15\t1\t60"

/*
================
writeCustomSpawns
================
*/
func writeCustomSpawns(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, customSpawnTableFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

/*
================
TestParseCustomSpawnsIsNativeUnlessOn
================
*/
func TestParseCustomSpawnsIsNativeUnlessOn(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "1": true, "true": true} {
		if got, err := ParseCustomSpawns(text); err != nil || got != want {
			t.Fatalf("%q: %v, %v", text, got, err)
		}
	}
	if _, err := ParseCustomSpawns("yes"); err == nil {
		t.Fatal("a typo passed for a setting")
	}
}

/*
================
TestCustomSpawnsOffNeverReadsTheTable

Native: the template is returned as it came, with no table on disk.
================
*/
func TestCustomSpawnsOffNeverReadsTheTable(t *testing.T) {
	template := tombTemplate("MOB_UW_TEST", 80, 0)
	got, err := AppendCustomSpawns(template, t.TempDir(), false)
	if err != nil || len(got.Nests) != 1 {
		t.Fatalf("off changed the population: %d nests, %v", len(got.Nests), err)
	}
}

/*
================
TestCustomSpawnsAppendTheirNests

A row becomes one ordinary nest of the default world with its authored
values; header, comment and out-of-service rows place nothing.
================
*/
func TestCustomSpawnsAppendTheirNests(t *testing.T) {
	template := tombTemplate("MOB_UW_TEST", 80, 0)
	table := "// own spawns\nservice\tmonster\tregion\n" + customSpawnRow + "\n" +
		"0\tMOB_NOT_INSTALLED\t25000\t0\t0\t0\t1\t1\t1\t0\t0\t0\t0\n" +
		"1\tMOB_UW_TEST\t-32767\t1\t2\t3\t1\t0\t0\t0\t0\t0\t0\n"
	got, err := AppendCustomSpawns(template, writeCustomSpawns(t, table), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(template.Nests) != 1 || len(got.Nests) != 3 {
		t.Fatalf("population did not append immutably: %d and %d nests", len(template.Nests), len(got.Nests))
	}
	nest := got.Nests[1]
	if nest.WorldCode != "INS_DEFAULT" || nest.RefObjID != 4321 || nest.RegionID != 25000 ||
		nest.X != 100 || nest.Y != -2.5 || nest.Z != 200 || nest.MaxCount != 3 ||
		nest.RespawnDelayMinSec != 5 || nest.RespawnDelayMaxSec != 10 || !nest.Respawn ||
		nest.Radius != 40 || nest.GenerateRadius != 15 || !nest.Aggressive || nest.SightRange != 60 || !nest.PolicyPinned {
		t.Fatalf("authored nest values lost: %+v", nest)
	}
	if dungeon := got.Nests[2]; dungeon.RegionID != 0x8001 || dungeon.Aggressive {
		t.Fatalf("dungeon row: %+v", dungeon)
	}
	if len(got.NestIndexesInRegion(25000)) != 1 {
		t.Fatal("the region index does not hold the new nest")
	}
}

// customTacticsRow is the old server's ordinary tactics row: sight 300,
// aggressive, latest target, trace 250 inside the nest boundary, homing 0.
const customTacticsRow = "1\tMOB_UW_TEST\t0\t500\t50\t300\t0\t0\t2\t2\t2\t0\t0\t5\t0\t0\t0\t0\t0\t30\t0\t0\t4" +
	"\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t1\t250\t0\t0\t2\t0\t30\t0"

/*
================
TestCustomSpawnsTakeTheirTacticsRow

With a tactics row the nest runs the native tactics path: its controls,
and aggression and sight from the tactics row, not from the spawn row.
Without the tactics table the spawn row decides and no controls are set.
================
*/
func TestCustomSpawnsTakeTheirTacticsRow(t *testing.T) {
	template := tombTemplate("MOB_UW_TEST", 60, 0)
	passive := strings.Replace(customSpawnRow, "\t1\t60", "\t0\t60", 1)
	dir := writeCustomSpawns(t, passive+"\n")
	plain, err := AppendCustomSpawns(template, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if nest := plain.Nests[1]; nest.HasControls || nest.Aggressive || nest.SightRange != 60 {
		t.Fatalf("a nest without a tactics row: %+v", nest)
	}
	if err := os.WriteFile(filepath.Join(dir, customTacticsTableFile), []byte("// tactics\n"+customTacticsRow+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := AppendCustomSpawns(template, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	nest := got.Nests[1]
	if !nest.HasControls || !nest.Aggressive || nest.SightRange != 300 || nest.TargetPolicy != 2 || nest.Radius != 40 {
		t.Fatalf("a nest with a tactics row: %+v", nest)
	}
	c := nest.Controls
	if c.ObjectID != 4321 || c.MaxStamina != 500 || c.StaminaVariance != 50 || c.HelpRequest != 2 || c.DiversionBasis != 5 ||
		c.DiversionBasisData[5] != 30 || c.DiversionKeepBasis != 4 || c.TraceBoundary != 1 || c.TraceData != 250 ||
		c.HomingType != 0 || c.AggressOnHoming != 2 || c.ChampionID != 0 || c.Flags != 0 {
		t.Fatalf("tactics cells landed in the wrong fields: %+v", c)
	}
	if !c.InsideHome(39, float32(nest.Radius)) || c.InsideHome(41, float32(nest.Radius)) {
		t.Fatal("the nest radius does not bound the monster's home")
	}
	cells := strings.Split(customTacticsRow, "\t")
	bad := map[string]func([]string) []string{
		"unknown monster": func(c []string) []string { c[1] = "MOB_NOT_INSTALLED"; return c },
		"not a number":    func(c []string) []string { c[5] = "far"; return c },
		"negative":        func(c []string) []string { c[5] = "-1"; return c },
		"byte overflow":   func(c []string) []string { c[2] = "256"; return c },
		"change target":   func(c []string) []string { c[8] = "3"; return c },
		"short row":       func(c []string) []string { return c[:20] },
	}
	for name, spoil := range bad {
		row := strings.Join(spoil(append([]string(nil), cells...)), "\t")
		if err := os.WriteFile(filepath.Join(dir, customTacticsTableFile), []byte(row+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := AppendCustomSpawns(template, dir, true); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
	twice := customTacticsRow + "\n" + customTacticsRow + "\n"
	if err := os.WriteFile(filepath.Join(dir, customTacticsTableFile), []byte(twice), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AppendCustomSpawns(template, dir, true); err == nil {
		t.Fatal("two tactics rows of one monster passed")
	}
}

/*
================
TestCustomSpawnsRefuseABadTable
================
*/
func TestCustomSpawnsRefuseABadTable(t *testing.T) {
	template := tombTemplate("MOB_UW_TEST", 80, 0)
	if _, err := AppendCustomSpawns(template, t.TempDir(), true); err == nil {
		t.Fatal("a missing table passed")
	}
	cells := strings.Split(customSpawnRow, "\t")
	bad := map[string]func([]string) []string{
		"unknown monster":   func(c []string) []string { c[1] = "MOB_NOT_INSTALLED"; return c },
		"bad region":        func(c []string) []string { c[2] = "east"; return c },
		"bad coordinate":    func(c []string) []string { c[3] = "left"; return c },
		"zero count":        func(c []string) []string { c[6] = "0"; return c },
		"flooding count":    func(c []string) []string { c[6] = "201"; return c },
		"fractional count":  func(c []string) []string { c[6] = "1.5"; return c },
		"respawn reversed":  func(c []string) []string { c[7], c[8] = "10", "5"; return c },
		"negative radius":   func(c []string) []string { c[9] = "-1"; return c },
		"wide spawn radius": func(c []string) []string { c[10] = "41"; return c },
		"bad aggressive":    func(c []string) []string { c[11] = "2"; return c },
		"short row":         func(c []string) []string { return c[:8] },
	}
	for name, spoil := range bad {
		row := strings.Join(spoil(append([]string(nil), cells...)), "\t")
		if _, err := AppendCustomSpawns(template, writeCustomSpawns(t, row+"\n"), true); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
	got, err := AppendCustomSpawns(template, writeCustomSpawns(t, "// nothing in service\n"), true)
	if err != nil || len(got.Nests) != 1 {
		t.Fatalf("a table with no row in service: %d nests, %v", len(got.Nests), err)
	}
}
