/*
===========================================================================

customdrops_test.go - the own drop tables: switch, validation and roll

===========================================================================
*/

package customdrops

import (
	"os"
	"path/filepath"
	"testing"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
testItems

One installed item; every other codename is unknown.
================
*/
type testItems map[string]*enterworld.ItemRef

func (items testItems) ItemRefByCodename(codename string) (*enterworld.ItemRef, bool) {
	ref, ok := items[codename]
	return ref, ok
}

func (items testItems) ItemRefByID(uint32) (*enterworld.ItemRef, bool) {
	return nil, false
}

func testSources() Sources {
	return Sources{
		Items:        testItems{"ELEMENT": {RefObjID: 1, Codename: "ELEMENT"}},
		KnownMonster: func(codename string) bool { return codename == "MOB_A" || codename == "MOB_B" },
	}
}

/*
================
TestParseEnabledIsNativeUnlessOn
================
*/
func TestParseEnabledIsNativeUnlessOn(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "1": true, "true": true} {
		if got, err := ParseEnabled(text); err != nil || got != want {
			t.Fatalf("%q: %v, %v", text, got, err)
		}
	}
	if _, err := ParseEnabled("yes"); err == nil {
		t.Fatal("a typo passed for a setting")
	}
}

/*
================
TestNilTableIsTheNativeGame
================
*/
func TestNilTableIsTheNativeGame(t *testing.T) {
	var table *Table
	if rule := table.Rule("MOB_A"); !rule.Gold || !rule.NativeItems {
		t.Fatalf("native rule: %+v", rule)
	}
	if drops := table.Drops("MOB_A"); drops != nil {
		t.Fatalf("native drops: %+v", drops)
	}
}

/*
================
TestCompileReadsDropsAndRules

Out-of-service rows are skipped, an unlisted monster keeps the native
rule, and a chance keeps four decimals of a percent.
================
*/
func TestCompileReadsDropsAndRules(t *testing.T) {
	drops := [][]string{
		{"service", "monster", "item", "chance", "min", "max"},
		{"1", "MOB_A", "ELEMENT", "5", "1", "2"},
		{"1", "MOB_A", "ELEMENT", "0.0001", "3", "3"},
		{"0", "MOB_B", "NOT_INSTALLED", "5", "1", "1"},
	}
	monsters := [][]string{{"1", "MOB_A", "0", "1"}}
	table, err := Compile(drops, monsters, testSources())
	if err != nil {
		t.Fatal(err)
	}
	rows := table.Drops("MOB_A")
	if len(rows) != 2 || rows[0].Chance != 50_000 || rows[1].Chance != 1 || rows[0].Min != 1 || rows[0].Max != 2 {
		t.Fatalf("rows: %+v", rows)
	}
	if rule := table.Rule("MOB_A"); rule.Gold || !rule.NativeItems {
		t.Fatalf("listed rule: %+v", rule)
	}
	if rule := table.Rule("MOB_B"); !rule.Gold || !rule.NativeItems {
		t.Fatalf("unlisted rule: %+v", rule)
	}
}

/*
================
TestCompileRefusesABadRow
================
*/
func TestCompileRefusesABadRow(t *testing.T) {
	bad := map[string][2][][]string{
		"unknown monster":   {{{"1", "MOB_X", "ELEMENT", "5", "1", "1"}}, nil},
		"unknown item":      {{{"1", "MOB_A", "NOT_INSTALLED", "5", "1", "1"}}, nil},
		"zero chance":       {{{"1", "MOB_A", "ELEMENT", "0", "1", "1"}}, nil},
		"chance over 100":   {{{"1", "MOB_A", "ELEMENT", "100.0001", "1", "1"}}, nil},
		"five decimals":     {{{"1", "MOB_A", "ELEMENT", "1.00001", "1", "1"}}, nil},
		"chance not number": {{{"1", "MOB_A", "ELEMENT", "many", "1", "1"}}, nil},
		"zero count":        {{{"1", "MOB_A", "ELEMENT", "5", "0", "1"}}, nil},
		"max below min":     {{{"1", "MOB_A", "ELEMENT", "5", "3", "2"}}, nil},
		"short drop row":    {{{"1", "MOB_A", "ELEMENT", "5"}}, nil},
		"bad flag":          {nil, {{"1", "MOB_A", "2", "1"}}},
		"monster twice":     {nil, {{"1", "MOB_A", "1", "1"}, {"1", "MOB_A", "0", "0"}}},
		"unknown rule mob":  {nil, {{"1", "MOB_X", "1", "1"}}},
	}
	for name, rows := range bad {
		if _, err := Compile(rows[0], rows[1], testSources()); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
}

/*
================
TestCompileAcceptsTablesWithNoRowInService
================
*/
func TestCompileAcceptsTablesWithNoRowInService(t *testing.T) {
	table, err := Compile([][]string{{"0", "MOB_A", "ELEMENT", "5", "1", "1"}}, nil, testSources())
	if err != nil || len(table.Drops("MOB_A")) != 0 || !table.Rule("MOB_A").Gold {
		t.Fatalf("tables with no row in service: %+v, %v", table, err)
	}
}

/*
================
TestDropRowsMayNameAGroup

A row naming a group leaves one member by weight; a group may not carry
an item's name, hold an unknown item or weigh nothing.
================
*/
func TestDropRowsMayNameAGroup(t *testing.T) {
	sources := testSources()
	sources.Items = testItems{"ELEMENT": {RefObjID: 1, Codename: "ELEMENT"}, "SHARD": {RefObjID: 2, Codename: "SHARD"}}
	groups, err := CompileGroups([][]string{
		{"// group", "item", "weight"},
		{"1", "COMMONS", "ELEMENT", "1"},
		{"1", "COMMONS", "SHARD", "3"},
		{"0", "COMMONS", "NOT_INSTALLED", "1"},
	}, sources)
	if err != nil {
		t.Fatal(err)
	}
	sources.Groups = groups
	table, err := Compile([][]string{{"1", "MOB_A", "COMMONS", "50", "1", "1"}}, nil, sources)
	if err != nil {
		t.Fatal(err)
	}
	row := table.Drops("MOB_A")[0]
	for draw, want := range map[uint32]string{0: "ELEMENT", 1: "SHARD", 3: "SHARD", 4: "ELEMENT"} {
		if got := row.Pick(draw); got != want {
			t.Fatalf("draw %d: %s, want %s", draw, got, want)
		}
	}
	if single := (Drop{Item: "ELEMENT"}); single.Pick(9) != "ELEMENT" {
		t.Fatal("an item row picked something else")
	}
	bad := map[string][]string{
		"item name as group": {"1", "ELEMENT", "SHARD", "1"},
		"unknown member":     {"1", "COMMONS", "NOT_INSTALLED", "1"},
		"zero weight":        {"1", "COMMONS", "SHARD", "0"},
		"short row":          {"1", "COMMONS", "SHARD"},
	}
	for name, cells := range bad {
		if _, err := CompileGroups([][]string{cells}, sources); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
	if _, err := Compile([][]string{{"1", "MOB_A", "NO_SUCH_GROUP", "50", "1", "1"}}, nil, sources); err == nil {
		t.Fatal("a row naming neither an item nor a group passed")
	}
}

/*
================
TestDropRollAndCount
================
*/
func TestDropRollAndCount(t *testing.T) {
	drop := Drop{Chance: 50_000, Min: 3, Max: 5}
	if !drop.Rolled(49_999) || drop.Rolled(50_000) {
		t.Fatal("the chance boundary moved")
	}
	for draw, want := range map[uint32]uint16{0: 3, 1: 4, 2: 5, 3: 3} {
		if got := drop.Count(draw); got != want {
			t.Fatalf("draw %d: %d, want %d", draw, got, want)
		}
	}
	if always := (Drop{Chance: ChanceDomain}); !always.Rolled(ChanceDomain - 1) {
		t.Fatal("a 100% row missed")
	}
}

/*
================
TestLoadNeedsBothFiles
================
*/
func TestLoadNeedsBothFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir, testSources()); err == nil {
		t.Fatal("a missing drop table passed")
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(DropTableFile, "// own drops\n1\tMOB_A\tELEMENT\t5\t1\t2\n")
	if _, err := Load(dir, testSources()); err == nil {
		t.Fatal("a missing monster table passed")
	}
	write(MonsterTableFile, "1\tMOB_A\t0\t0\n")
	table, err := Load(dir, testSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Drops("MOB_A")) != 1 || table.Rule("MOB_A").Gold {
		t.Fatalf("loaded table: %+v", table)
	}
}
