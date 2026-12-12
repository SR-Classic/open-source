/*
===========================================================================

pvpzone_test.go - the zone tables: the setting, the rows and their refusals

===========================================================================
*/

package pvpzone

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testSources knows three items.
var testSources = Sources{KnownItem: func(codename string) bool {
	return codename == "ITEM_STONE" || codename == "ITEM_DUST" || codename == "ITEM_ASH"
}}

// The rows most tests start from: two zones, the second of two boxes.
var (
	testZoneRows = [][]string{
		{"// service", "zone", "exp loss", "kill reward", "region", "x", "y", "z", "scrolls", "resurrection", "pick pet", "berserk", "corpse", "logout"},
		{"1", "UNDERWORLD", "0", "ITEM_STONE", "23687", "1138", "250", "153", "1", "1", "1", "1", "10", "1"},
		{"1", "WAR", "1", "xxx", "0", "0", "0", "0", "0", "1", "0", "0", "0", "0"},
		{"0", "OFF", "1", "xxx", "0", "0", "0", "0", "1", "1", "1", "1", "5", "1"},
	}
	testRegionRows = [][]string{
		{"1", "UNDERWORLD", "102", "119", "67", "79"},
		{"1", "WAR", "10", "10", "20", "20"},
		{"1", "WAR", "11", "11", "20", "20"},
	}
	testLootRows = [][]string{
		{"1", "UNDERWORLD", "ITEM_DUST"},
		{"1", "UNDERWORLD", "ITEM_STONE"},
		{"0", "UNDERWORLD", "ITEM_ASH"},
	}
)

/*
================
TestParseEnabledIsNativeUnlessOn
================
*/
func TestParseEnabledIsNativeUnlessOn(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "on": true} {
		if got, err := ParseEnabled(text); err != nil || got != want {
			t.Fatalf("ParseEnabled(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	if _, err := ParseEnabled("maybe"); err == nil {
		t.Fatal("a malformed value passed")
	}
}

/*
================
TestCompileBuildsZones

A region row is a box with both ends included; rows of one zone add up;
comment lines and out-of-service rows are ignored. A zone's row carries
its rules and the loot table its item list. A nil table holds nothing.
================
*/
func TestCompileBuildsZones(t *testing.T) {
	table, err := Compile(testZoneRows, testRegionRows, testLootRows, testSources)
	if err != nil {
		t.Fatal(err)
	}
	for region, want := range map[uint16]string{
		67<<8 | 102: "UNDERWORLD", 79<<8 | 119: "UNDERWORLD", 71<<8 | 108: "UNDERWORLD",
		66<<8 | 102: "", 67<<8 | 101: "", 80<<8 | 119: "", 67<<8 | 120: "",
		20<<8 | 10: "WAR", 20<<8 | 11: "WAR", 20<<8 | 12: "",
	} {
		if got := table.Zone(region); got != want {
			t.Fatalf("region %d is in zone %q, want %q", region, got, want)
		}
	}
	under := table.Rule("UNDERWORLD")
	if under.ExpLoss || under.KillReward != "ITEM_STONE" || !under.HasReturn ||
		under.Return != (Point{Region: 23687, X: 1138, Y: 250, Z: 153}) ||
		!under.NoScrolls || !under.NoResurrection || !under.NoPickPet || !under.NoBerserk ||
		under.CorpseSeconds != 10 || !under.NoLogout {
		t.Fatalf("the Underworld row: %+v", under)
	}
	war := table.Rule("WAR")
	if !war.ExpLoss || war.KillReward != "" || war.HasReturn || war.NoScrolls || !war.NoResurrection || war.NoPickPet ||
		war.NoBerserk || war.CorpseSeconds != 0 || war.NoLogout {
		t.Fatalf("the war row: %+v", war)
	}
	if (table.Rule("OFF") != Rule{}) || (table.Rule("") != Rule{}) {
		t.Fatal("a zone out of service or without a name has rules")
	}
	if !table.Drops("UNDERWORLD", "ITEM_DUST") || !table.Drops("UNDERWORLD", "ITEM_STONE") ||
		table.Drops("UNDERWORLD", "ITEM_ASH") || table.Drops("WAR", "ITEM_DUST") || table.Drops("", "ITEM_DUST") {
		t.Fatal("the loot lists were not read as written")
	}
	var none *Table
	if none.Zone(71<<8|108) != "" || (none.Rule("WAR") != Rule{}) || none.Drops("UNDERWORLD", "ITEM_DUST") {
		t.Fatal("a nil table holds a zone")
	}
}

/*
================
TestCompileRefusesBadRows
================
*/
func TestCompileRefusesBadRows(t *testing.T) {
	zone := []string{"1", "Z", "0", "xxx", "0", "0", "0", "0", "0", "0", "0", "0", "0", "0"}
	spoil := func(column int, value string) []string {
		row := append([]string(nil), zone...)
		row[column] = value
		return row
	}
	badZones := map[string][]string{
		"short row":           zone[:13],
		"no zone name":        spoil(1, " "),
		"exp loss cell":       spoil(2, "yes"),
		"unknown reward":      spoil(3, "ITEM_NONE"),
		"empty reward":        spoil(3, ""),
		"return not a number": spoil(4, "town"),
		"return in a dungeon": spoil(4, "32769"),
		"return x":            spoil(5, "east"),
		"scrolls cell":        spoil(8, "2"),
		"resurrection cell":   spoil(9, "no"),
		"pick pet cell":       spoil(10, ""),
		"berserk cell":        spoil(11, "x"),
		"corpse not a number": spoil(12, "soon"),
		"corpse negative":     spoil(12, "-1"),
		"corpse too long":     spoil(12, "86401"),
		"logout cell":         spoil(13, "maybe"),
	}
	for name, row := range badZones {
		if _, err := Compile([][]string{row}, nil, nil, testSources); err == nil {
			t.Fatalf("zone table: %s passed", name)
		}
	}
	if _, err := Compile([][]string{zone, zone}, nil, nil, testSources); err == nil {
		t.Fatal("a zone with two rows passed")
	}
	badRegions := map[string][]string{
		"short row":       {"1", "Z", "1", "2", "3"},
		"unknown zone":    {"1", "Y", "1", "2", "3", "4"},
		"not a number":    {"1", "Z", "one", "2", "3", "4"},
		"negative":        {"1", "Z", "-1", "2", "3", "4"},
		"x ends reversed": {"1", "Z", "5", "4", "3", "4"},
		"y ends reversed": {"1", "Z", "1", "2", "9", "4"},
		"dungeon row":     {"1", "Z", "1", "2", "3", "128"},
		"column too wide": {"1", "Z", "1", "256", "3", "4"},
	}
	for name, row := range badRegions {
		if _, err := Compile([][]string{zone}, [][]string{row}, nil, testSources); err == nil {
			t.Fatalf("region table: %s passed", name)
		}
	}
	other := spoil(1, "B")
	overlap := [][]string{{"1", "Z", "1", "5", "1", "5"}, {"1", "B", "5", "6", "5", "6"}}
	if _, err := Compile([][]string{zone, other}, overlap, nil, testSources); err == nil {
		t.Fatal("a region in two zones passed")
	}
	same := [][]string{{"1", "Z", "1", "5", "1", "5"}, {"1", "Z", "5", "6", "5", "6"}}
	if _, err := Compile([][]string{zone}, same, nil, testSources); err != nil {
		t.Fatalf("two boxes of one zone may overlap: %v", err)
	}
	badLoot := map[string][]string{
		"short row":    {"1", "Z"},
		"unknown zone": {"1", "Y", "ITEM_DUST"},
		"unknown item": {"1", "Z", "ITEM_NONE"},
		"empty item":   {"1", "Z", " "},
	}
	for name, row := range badLoot {
		if _, err := Compile([][]string{zone}, nil, [][]string{row}, testSources); err == nil {
			t.Fatalf("loot table: %s passed", name)
		}
	}
}

/*
================
TestLoadNeedsTheZoneAndRegionTables

On, a missing zone or region table fails startup; empty ones load and
hold no zone; the loot table may be absent.
================
*/
func TestLoadNeedsTheZoneAndRegionTables(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(dir, testSources); err == nil || !strings.Contains(err.Error(), ZoneTableFile) {
		t.Fatalf("a missing zone table: %v", err)
	}
	write(ZoneTableFile, "// no zones yet\n")
	if _, err := Load(dir, testSources); err == nil || !strings.Contains(err.Error(), RegionTableFile) {
		t.Fatalf("a missing region table: %v", err)
	}
	write(RegionTableFile, "// no regions yet\n")
	table, err := Load(dir, testSources)
	if err != nil {
		t.Fatal(err)
	}
	if table.Zone(71<<8|108) != "" {
		t.Fatal("empty tables hold a zone")
	}
	write(ZoneTableFile, "1\tUNDERWORLD\t0\tITEM_STONE\t23687\t1138\t250\t153\t1\t1\t1\t1\t10\t1\n")
	write(RegionTableFile, "1\tUNDERWORLD\t102\t119\t67\t79\n")
	write(LootTableFile, "1\tUNDERWORLD\tITEM_DUST\n")
	table, err = Load(dir, testSources)
	if err != nil {
		t.Fatal(err)
	}
	if table.Zone(71<<8|108) != "UNDERWORLD" || !table.Drops("UNDERWORLD", "ITEM_DUST") ||
		table.Rule("UNDERWORLD").KillReward != "ITEM_STONE" {
		t.Fatal("the rows were not read")
	}
}
