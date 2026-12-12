/*
===========================================================================

rules_test.go - SR:Classic's Devil's Spirit table

===========================================================================
*/
package nasrun

import (
	"reflect"
	"strings"
	"testing"
)

// classicTable is the table of 2026-12-09.
const classicTable = `//service	kind	...
1	SETTING	awake_days	7
1	SETTING	extend_days	7
1	SETTING	ceiling_days	28
1	SETTING	fail_plus	0
1	LEVEL	0	10	10	0	0	0	1	0	70
1	LEVEL	1	11	11	1	1	0	1	0	60
1	LEVEL	2	12	12	2	2	0	1	0	50
1	LEVEL	3	13	13	3	3	0	2	1	40
1	LEVEL	4	14	14	4	4	0	2	1	30
1	LEVEL	5	15	15	5	5	0	3	2	0`

/*
================
tableRows
================
*/
func tableRows(text string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(text, "\n") {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

/*
================
TestClassicRules
================
*/
func TestClassicRules(t *testing.T) {
	rules, err := CompileRules(tableRows(classicTable))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		codename string
		plus     int64
		ability  Ability
	}{
		{"ITEM_MALL_AVATAR_M_NASRUN", 0, Ability{Skills: []string{"SKILL_MALL_NASRUN_ECCENTRICDEMON_01"}, HPPercent: 10, MPPercent: 10}},
		{"ITEM_MALL_AVATAR_W_NASRUN_BLUE", 2, Ability{Skills: []string{"SKILL_MALL_NASRUN_ECCENTRICDEMON_BLUE_01"},
			HPPercent: 12, MPPercent: 12, Strength: 2, Intellect: 2}},
		{"ITEM_MALL_AVATAR_W_NASRUN_YELLOW", 3, Ability{
			Skills:    []string{"SKILL_MALL_NASRUN_THEDEVILCONFUSION_YELLOW_01", "SKILL_MALL_NASRUN_MOBDEFENCEIGNORE_01"},
			HPPercent: 13, MPPercent: 13, Strength: 3, Intellect: 3}},
		{"ITEM_MALL_AVATAR_M_NASRUN", 5, Ability{
			Skills:    []string{"SKILL_MALL_NASRUN_DESTROYTHEDEVIL_01", "SKILL_MALL_NASRUN_MOBDEFENCEIGNORE_02"},
			HPPercent: 15, MPPercent: 15, Strength: 5, Intellect: 5}},
	} {
		if got, ok := rules.Ability(want.codename, want.plus); !ok || !reflect.DeepEqual(got, want.ability) {
			t.Errorf("%s +%d gives %+v, %v, want %+v", want.codename, want.plus, got, ok, want.ability)
		}
	}
	// A plus above the table keeps the last level's gifts; a foreign item has none.
	if got, ok := rules.Ability("ITEM_MALL_AVATAR_M_NASRUN", 7); !ok || got.Strength != 5 {
		t.Errorf("+7 under a +5 table gives %+v, %v", got, ok)
	}
	if _, ok := rules.Ability("ITEM_MALL_AVATAR_M_SANTA", 0); ok {
		t.Error("a dress has a Spirit's ability")
	}
	for plus, want := range []int{70, 60, 50, 40, 30} {
		if chance, ok := rules.Chance(uint8(plus)); !ok || chance != want {
			t.Errorf("chance from +%d = %d, %v, want %d", plus, chance, ok, want)
		}
	}
	if _, ok := rules.Chance(5); ok {
		t.Error("+5 can be raised")
	}
	const now, day = int64(1_800_000_000), int64(secondsPerDay)
	if rules.AwakePeriod(28*day) != 7*day || (*Rules)(nil).AwakePeriod(28*day) != 28*day {
		t.Error("the awakening does not follow the table")
	}
	data := uint32(now + 7*day)
	for i := int64(2); i <= 4; i++ {
		next, ok := rules.ExtendWithin(data, now)
		if !ok || int64(next) != now+7*i*day {
			t.Fatalf("extension %d: %d, %v", i-1, int64(next)-now, ok)
		}
		data = next
	}
	if _, ok := rules.ExtendWithin(data, now); ok {
		t.Error("a clock ran past the ceiling")
	}
	if bonuses := rules.Bonuses(); len(bonuses) != 6 || bonuses[5] != [5]uint32{15, 15, 5, 5, 0} {
		t.Errorf("tooltip numbers %v", bonuses)
	}
}

/*
================
TestClassicRulesRefuseBrokenTables
================
*/
func TestClassicRulesRefuseBrokenTables(t *testing.T) {
	for name, broken := range map[string]string{
		"gap":             strings.Replace(classicTable, "1	LEVEL	2	12	12	2	2	0	1	0	50\n", "", 1),
		"open top":        strings.Replace(classicTable, "15	15	5	5	0	3	2	0", "15	15	5	5	0	3	2	20", 1),
		"missing fail":    strings.Replace(classicTable, "1	SETTING	fail_plus	0\n", "", 1),
		"missing setting": strings.Replace(classicTable, "1	SETTING	extend_days	7\n", "", 1),
		"unknown skill":   strings.Replace(classicTable, "13	13	3	3	0	2	1	40", "13	13	3	3	0	4	1	40", 1),
		"low ceiling":     strings.Replace(classicTable, "ceiling_days	28", "ceiling_days	3", 1),
	} {
		if _, err := CompileRules(tableRows(broken)); err == nil {
			t.Errorf("%s: the table was accepted", name)
		}
	}
}
