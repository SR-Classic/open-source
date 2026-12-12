/*
===========================================================================

skillbalance_test.go - the balance table: what a row becomes, what is refused

===========================================================================
*/

package skillbalance

import (
	"reflect"
	"strings"
	"testing"
)

/*
================
row
================
*/
func row(cells string) []string {
	return strings.Split(cells, " ")
}

/*
================
TestCompileWritesSkilldataWords

Each effect becomes the tag and argument order skilldata itself uses, and a
skill's effects keep the table's order.
================
*/
func TestCompileWritesSkilldataWords(t *testing.T) {
	table, err := Compile([][]string{
		row("1 SKILL_A BLEED 30 6 30 108 20"),
		row("1 SKILL_A DIVISION 25 6 30 35 0"),
		row("1 SKILL_B IMPOTENT 25 6 30 35 -"),
		row("1 SKILL_C DULL 20 6 20 0 0"),
		row("1 SKILL_D STUN 25 6 5 0 0"),
		row("1 SKILL_D CRITICAL 0 0 0 8 0"),
		row("1 SKILL_D RANGE 0 0 0 2.0 0"),
		row("1 SKILL_E KNOCKBACK 30 0 0 20 0"),
		row("1 SKILL_F DAMAGE 0 0 0 5 5"),
		row("0 SKILL_OFF STUN 25 6 5 0 0"),
	})
	if err != nil {
		t.Fatal(err)
	}
	for codename, want := range map[string][]uint32{
		"SKILL_A_01":   {0x626c, 30000, 30, 6, 108, 20, 0x63736974, 30000, 25, 6, 35},
		"SKILL_B_09":   {0x63737372, 30000, 25, 6, 35},
		"SKILL_C_04":   {0x736c, 20000, 20, 6},
		"SKILL_D_01":   {0x7374, 5000, 25, 6, 0x6372, 8, 0, 0x7275, 20},
		"SKILL_E_12":   {0x6b62, 30, 20},
		"SKILL_F_01":   {0x647275, 5, 5},
		"SKILL_OFF_01": nil,
		"SKILL_A2_01":  nil,
		"SKILL_A":      nil,
	} {
		if got := table.Words(codename); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: words %v, want %v", codename, got, want)
		}
	}
	if got := table.Skills(); len(got) != 6 || got[0] != "SKILL_A" {
		t.Errorf("skills %v", got)
	}
}

/*
================
TestCompileRefusesWhatWouldBreakASkill
================
*/
func TestCompileRefusesWhatWouldBreakASkill(t *testing.T) {
	for name, rows := range map[string][][]string{
		"unknown effect":    {row("1 SKILL_A FREEZE 30 6 30 0 0")},
		"same effect twice": {row("1 SKILL_A STUN 30 6 5 0 0"), row("1 SKILL_A STUN 10 6 5 0 0")},
		"no chance":         {row("1 SKILL_A STUN 0 6 5 0 0")},
		"chance above 100":  {row("1 SKILL_A STUN 130 6 5 0 0")},
		"short row":         {row("1 SKILL_A STUN 30 6")},
		"fraction of level": {row("1 SKILL_A STUN 30 6.5 5 0 0")},
		"no skill":          {{"1", "", "STUN", "30", "6", "5", "0", "0"}},
	} {
		if _, err := Compile(rows); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

/*
================
TestSettingOffReadsNothing
================
*/
func TestSettingOffReadsNothing(t *testing.T) {
	read := func(string) [][]string {
		t.Fatal("the table was read with the setting off")
		return nil
	}
	for _, value := range []string{"", "off"} {
		t.Setenv(Env, value)
		if table, err := FromEnv(t.TempDir(), read); table != nil || err != nil {
			t.Fatalf("%q: table %v, error %v", value, table, err)
		}
	}
	t.Setenv(Env, "maybe")
	if _, err := FromEnv(t.TempDir(), read); err == nil {
		t.Fatal("a mistyped setting was accepted")
	}
	t.Setenv(Env, "on")
	if _, err := FromEnv(t.TempDir(), read); err == nil {
		t.Fatal("the setting was on without its table")
	}
}
