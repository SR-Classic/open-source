/*
===========================================================================

skillbalance_test.go - the skill balance against the loader, on and off

===========================================================================
*/

package enterworld

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"opensro.online/server/internal/game/abnormal"
	"opensro.online/server/internal/game/skillbalance"
)

// The words of Crosswise Smash rank 1 (skill 5): att, then getv MAAT.
var balanceAttackTail = []string{"6386804", "5", "116", "163", "199", "116", "1734702198", "1296122196"}

/*
================
balanceSkillRow

A skill row with empty cells but its id, group, codename, level and tail.
================
*/
func balanceSkillRow(id int, codename string, tail []string) string {
	fields := make([]string, skilldataColEncodedTail+skilldataTailWords)
	for i := range fields {
		fields[i] = "0"
	}
	fields[0], fields[skilldataColID], fields[skilldataColGroup] = "1", strconv.Itoa(id), strconv.Itoa(id)
	fields[skilldataColCodename], fields[skilldataColLevel] = codename, "1"
	copy(fields[skilldataColEncodedTail:], tail)
	return strings.Join(fields, "\t")
}

/*
================
balanceShard

A text data directory with one attack skill, one of the shard's own skills
and the balance table.
================
*/
func balanceShard(t *testing.T, table string) string {
	t.Helper()
	dir := t.TempDir()
	shard := balanceSkillRow(5, "SKILL_CH_SWORD_SMASH_C_01", balanceAttackTail) + "\n" +
		balanceSkillRow(skillbalance.OwnSkillFirst, "SKILL_CH_SWORD_BALANCE_A_01", nil) + "\n"
	for name, text := range map[string]string{"skilldata.txt": "shard_a.txt\n", "shard_a.txt": shard, skillbalance.TableFile: table} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

/*
================
balanceBleeding
================
*/
func balanceBleeding(t *testing.T, row SkillRow) abnormal.Param {
	t.Helper()
	index, ok := abnormal.SourceIndex(0x626c)
	if !ok {
		t.Fatal("bl is no status source")
	}
	return row.Abnormal.Params[index]
}

/*
================
TestAmendSkillFieldsWritesBehindTheLastBlock

A zero that is an argument of the last block is not free room.
================
*/
func TestAmendSkillFieldsWritesBehindTheLastBlock(t *testing.T) {
	fields := strings.Split(balanceSkillRow(1, "X_01", []string{"25458", "5", "0"}), "\t") // cr {5, 0}
	amended, at, err := amendSkillFields(fields, []uint32{0x7374, 5000, 25, 6})
	if err != nil {
		t.Fatal(err)
	}
	if at != 3 {
		t.Fatalf("written at tail word %d, want 3", at)
	}
	if got := amended[skilldataColEncodedTail : skilldataColEncodedTail+8]; !reflect.DeepEqual(got, []string{"25458", "5", "0", "29556", "5000", "25", "6", "0"}) {
		t.Fatalf("tail %v", got)
	}
	if fields[skilldataColEncodedTail+3] != "0" {
		t.Fatal("the original fields were written")
	}
	if _, _, err := amendSkillFields(fields, []uint32{0x6372, 8, 0}); err == nil {
		t.Fatal("a parameter the row already carries was added again")
	}
}

/*
================
TestSkillBalanceOffIsTheOriginalTable
================
*/
func TestSkillBalanceOffIsTheOriginalTable(t *testing.T) {
	t.Setenv(skillbalance.Env, "off")
	skills := NewTextdataSkillsWithTomb(balanceShard(t, "1\tSKILL_CH_SWORD_SMASH_C\tBLEED\t30\t6\t30\t108\t20\n"), false)
	if err := skills.Load(); err != nil {
		t.Fatal(err)
	}
	row, ok := skills.SkillByID(5)
	if !ok || balanceBleeding(t, row).Present {
		t.Fatalf("found %v, bleeding %v: the original skill carries no bleeding", ok, balanceBleeding(t, row))
	}
	if _, ok := skills.SkillByID(skillbalance.OwnSkillFirst); ok {
		t.Fatal("the shard's own skill is in the game with the setting off")
	}
	if skills.SkillBalance() != nil {
		t.Fatal("a balance is published with the setting off")
	}
}

/*
================
TestSkillBalanceOnAmendsTheRow
================
*/
func TestSkillBalanceOnAmendsTheRow(t *testing.T) {
	t.Setenv(skillbalance.Env, "on")
	skills := NewTextdataSkillsWithTomb(balanceShard(t, "// comment\n1\tSKILL_CH_SWORD_SMASH_C\tBLEED\t30\t6\t30\t108\t20\n"), false)
	if err := skills.Load(); err != nil {
		t.Fatal(err)
	}
	row, _ := skills.SkillByID(5)
	bleeding := balanceBleeding(t, row)
	if !bleeding.Present || bleeding.Args[0] != 30000 || bleeding.Args[1] != 30 || bleeding.Args[2] != 6 || bleeding.Args[3] != 108 {
		t.Fatalf("bleeding %+v", bleeding)
	}
	// The fixture's empty cells are no castable envelope either way; the
	// added block must not change what the offense reader says of the row.
	t.Setenv(skillbalance.Env, "off")
	original := NewTextdataSkillsWithTomb(balanceShard(t, ""), false)
	if plain, _ := original.SkillByID(5); plain.OffenseRefusal != row.OffenseRefusal {
		t.Fatalf("the balance changed the offense verdict from %q to %q", plain.OffenseRefusal, row.OffenseRefusal)
	}
	if _, ok := skills.SkillByID(skillbalance.OwnSkillFirst); !ok {
		t.Fatal("the shard's own skill is missing with the setting on")
	}
	want := &SkillBalanceView{Rows: []SkillBalanceRow{{ID: 5, At: len(balanceAttackTail), Words: []uint32{0x626c, 30000, 30, 6, 108, 20}}}}
	if got := skills.SkillBalance(); !reflect.DeepEqual(got, want) {
		t.Fatalf("published %+v, want %+v", got, want)
	}
}

/*
================
TestSkillBalanceFailsTheLoadOnAMistake

A skill no row carries, or an effect the row already has, stops the load:
a silently unbalanced or broken skill is worse than a refused start.
================
*/
func TestSkillBalanceFailsTheLoadOnAMistake(t *testing.T) {
	t.Setenv(skillbalance.Env, "on")
	for name, table := range map[string]string{
		"unknown skill":   "1\tSKILL_CH_SWORD_SMASH_X\tSTUN\t30\t6\t5\t0\t0\n",
		"unknown effect":  "1\tSKILL_CH_SWORD_SMASH_C\tFREEZE\t30\t6\t5\t0\t0\n",
		"carried already": "1\tSKILL_CH_SWORD_SMASH_C\tCRITICAL\t0\t0\t0\t8\t0\n1\tSKILL_CH_SWORD_SMASH_C\tDAMAGE\t0\t0\t0\t5\t5\n",
	} {
		skills := NewTextdataSkillsWithTomb(balanceShard(t, table), false)
		err := skills.Load()
		if name == "carried already" {
			// Neither cr nor dru is on the row: this table is fine.
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}
