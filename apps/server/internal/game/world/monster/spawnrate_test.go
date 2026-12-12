/*
===========================================================================

spawnrate_test.go - the shard's spawn amount and respawn speed, both ways

===========================================================================
*/
package monster

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const spawnRateTestRegion = 24744

/*
================
spawnRateNest

One ordinary respawning field nest of reference refObjID holding count.
================
*/
func spawnRateNest(refObjID uint32, count int) NestRow {
	return NestRow{
		SpawnPoint:     SpawnPoint{RefObjID: refObjID, RegionID: spawnRateTestRegion},
		RetailEvidence: true, MaxCount: count, Respawn: true,
	}
}

/*
================
spawnRateRows

Table rows in service, one per "name value" pair.
================
*/
func spawnRateRows(pairs ...string) [][]string {
	rows := [][]string{{"// a comment the reader would have dropped"}, {"0", "multiplier", "9"}}
	for index := 0; index+1 < len(pairs); index += 2 {
		rows = append(rows, []string{"1", pairs[index], pairs[index+1]})
	}
	return rows
}

/*
================
TestCompileSpawnRates

A table without rows in service is native; a row out of service is not
read; a value out of range or an unknown name is refused, not clamped, and
the error names the table and the row.
================
*/
func TestCompileSpawnRates(t *testing.T) {
	native, err := CompileSpawnRates(spawnRateRows())
	if err != nil || native.Multiplies() || native.RespawnFasterPct != 0 || native.ExcludedRegions != nil {
		t.Fatalf("an empty table = %+v, %v; want native", native, err)
	}
	rates, err := CompileSpawnRates(spawnRateRows("Multiplier", " 1.5 ", "respawn", "30", "excluded", "102-119:67-79", "excluded", "31188"))
	if err != nil || rates.Multiplier != 1.5 || rates.RespawnFasterPct != 30 ||
		!rates.ExcludedRegions[67*256+102] || !rates.ExcludedRegions[31188] || len(rates.ExcludedRegions) != 18*13+1 {
		t.Fatalf("table = %+v, %v", rates, err)
	}
	for _, bad := range [][]string{
		{"multiplier", "0.5"}, {"multiplier", "11"}, {"multiplier", "two"}, {"respawn", "-1"}, {"respawn", "96"},
		{"respawn", "1.5"}, {"excluded", "x"}, {"speed", "2"}, {"respawn", "20", "respawn", "20"},
	} {
		_, err := CompileSpawnRates(spawnRateRows(bad...))
		if err == nil || !strings.Contains(err.Error(), SpawnRateTableFile) || !strings.Contains(err.Error(), bad[1]) {
			t.Errorf("rows %v: error %v; want one that names %s and the row", bad, err, SpawnRateTableFile)
		}
	}
	if _, err := CompileSpawnRates([][]string{{"1", "respawn"}}); err == nil {
		t.Error("a row without a value was accepted")
	}
}

/*
================
TestSpawnRatesFromEnv

Off or unset never reads the table; on reads it and refuses a missing
one; a malformed setting is refused.
================
*/
func TestSpawnRatesFromEnv(t *testing.T) {
	dir := t.TempDir()
	read := func(string) [][]string { return spawnRateRows("respawn", "30") }
	unread := func(string) [][]string {
		t.Fatal("the table was read with the setting off")
		return nil
	}
	for _, off := range []string{"", "off"} {
		t.Setenv(EnvSpawnRates, off)
		if rates, err := SpawnRatesFromEnv(dir, unread); err != nil || rates.RespawnFasterPct != 0 || rates.Multiplies() {
			t.Fatalf("%q: %+v, %v; want native", off, rates, err)
		}
	}
	t.Setenv(EnvSpawnRates, "on")
	if _, err := SpawnRatesFromEnv(dir, read); err == nil {
		t.Fatal("on without the table was accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, SpawnRateTableFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if rates, err := SpawnRatesFromEnv(dir, read); err != nil || rates.RespawnFasterPct != 30 {
		t.Fatalf("on: %+v, %v", rates, err)
	}
	t.Setenv(EnvSpawnRates, "maybe")
	if _, err := SpawnRatesFromEnv(dir, read); err == nil {
		t.Fatal("a malformed setting was accepted")
	}
}

/*
================
TestSpawnMultiplierOffLeavesTheTemplate
================
*/
func TestSpawnMultiplierOffLeavesTheTemplate(t *testing.T) {
	template := TemplateFromParts(map[uint32]MonsterRef{1: {RefObjID: 1}}, []NestRow{spawnRateNest(1, 3)})
	for _, rates := range []SpawnRates{{}, {Multiplier: 1}} {
		scaled, grown := template.WithSpawnMultiplier(rates)
		if grown != 0 || scaled.Nests[0].MaxCount != 3 {
			t.Fatalf("multiplier %g changed the template: grown=%d count=%d", rates.Multiplier, grown, scaled.Nests[0].MaxCount)
		}
	}
}

/*
================
TestSpawnMultiplierCarriesFractions

1.5 on four single spots of one monster gives six monsters, not four and
not eight; 2 doubles a spot of three.
================
*/
func TestSpawnMultiplierCarriesFractions(t *testing.T) {
	refs := map[uint32]MonsterRef{1: {RefObjID: 1}, 2: {RefObjID: 2}}
	nests := []NestRow{spawnRateNest(1, 1), spawnRateNest(1, 1), spawnRateNest(2, 3), spawnRateNest(1, 1), spawnRateNest(1, 1)}
	template := TemplateFromParts(refs, nests)

	scaled, _ := template.WithSpawnMultiplier(SpawnRates{Multiplier: 1.5})
	total := 0
	for _, nest := range scaled.Nests {
		if nest.RefObjID == 1 {
			total += nest.MaxCount
		}
	}
	if total != 6 {
		t.Fatalf("four single spots at 1.5 hold %d, want 6", total)
	}
	doubled, grown := template.WithSpawnMultiplier(SpawnRates{Multiplier: 2})
	if doubled.Nests[2].MaxCount != 6 || grown != 5 {
		t.Fatalf("a spot of three at 2 holds %d (grown %d), want 6 (5)", doubled.Nests[2].MaxCount, grown)
	}
	if template.Nests[2].MaxCount != 3 {
		t.Fatal("the source template was changed")
	}
}

/*
================
TestSpawnRatesLeaveSpecialNestsAlone

Uniques, job monsters, other worlds, non-respawning nests, the own spawn
table, anchors without a population row and excluded regions keep their
count at any multiplier, and only the anchor is open to the respawn
setting.
================
*/
func TestSpawnRatesLeaveSpecialNestsAlone(t *testing.T) {
	const ordinary, unique, thief = 1, 2, 3
	const anchorIndex = 5
	refs := map[uint32]MonsterRef{
		ordinary: {RefObjID: ordinary},
		unique:   {RefObjID: unique, MonsterType: uniqueRarity},
		thief:    {RefObjID: thief, TidWord: 0x00C6, TypeID4: 2},
	}
	if !TradeNpcMonster(refs[thief]) {
		t.Fatal("fixture: the thief reference is not a job monster")
	}
	otherWorld := spawnRateNest(ordinary, 2)
	otherWorld.WorldCode = "INS_ARENA"
	once := spawnRateNest(ordinary, 2)
	once.Respawn = false
	own := spawnRateNest(ordinary, 2)
	own.OwnTable, own.PolicyPinned, own.RetailEvidence = true, true, false
	anchor := spawnRateNest(ordinary, 0)
	anchor.RetailEvidence = false
	excluded := spawnRateNest(ordinary, 2)
	excluded.RegionID = 67*256 + 102
	nests := []NestRow{spawnRateNest(unique, 1), spawnRateNest(thief, 2), otherWorld, once, own, anchor, excluded}
	rates, err := CompileSpawnRates(spawnRateRows("multiplier", "10", "respawn", "50", "excluded", "102-119:67-79"))
	if err != nil {
		t.Fatal(err)
	}

	scaled, grown := TemplateFromParts(refs, nests).WithSpawnMultiplier(rates)

	if grown != 0 {
		t.Fatalf("%d special nests grew", grown)
	}
	for index, nest := range scaled.Nests {
		if nest.InstanceLimit() != nests[index].InstanceLimit() {
			t.Errorf("nest %d holds %d, want %d", index, nest.InstanceLimit(), nests[index].InstanceLimit())
		}
		if rates.Covers(nest, refs[nest.RefObjID]) != (index == anchorIndex) {
			t.Errorf("nest %d: covered = %v", index, index != anchorIndex)
		}
	}
}

/*
================
TestSpawnMultiplierGrowsAHiveCap
================
*/
func TestSpawnMultiplierGrowsAHiveCap(t *testing.T) {
	first, second := spawnRateNest(1, 2), spawnRateNest(1, 2)
	first.HiveKey, first.HiveMaxCount, first.HiveOrder = "hive", 3, 0
	second.HiveKey, second.HiveMaxCount, second.HiveOrder = "hive", 3, 1
	template := TemplateFromParts(map[uint32]MonsterRef{1: {RefObjID: 1}}, []NestRow{first, second})

	scaled, _ := template.WithSpawnMultiplier(SpawnRates{Multiplier: 1.5})

	for index, nest := range scaled.Nests {
		if nest.HiveMaxCount != 5 || nest.MaxCount != 3 {
			t.Fatalf("hive member %d: cap %d count %d, want 5 and 3", index, nest.HiveMaxCount, nest.MaxCount)
		}
	}
}

/*
================
TestFasterInterval
================
*/
func TestFasterInterval(t *testing.T) {
	if got := (SpawnRates{}).FasterInterval(10_000); got != 10_000 {
		t.Fatalf("native interval = %d, want 10000", got)
	}
	if got := (SpawnRates{RespawnFasterPct: 30}).FasterInterval(10_000); got != 7_000 {
		t.Fatalf("30%% faster interval = %d, want 7000", got)
	}
}
