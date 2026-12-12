/*
===========================================================================

capstage_test.go - the population a progressive cap stage leaves

===========================================================================
*/
package monster

import "testing"

/*
================
capStageTemplate

A field of three kinds at levels 60, 61 and 80 (the last a unique), a
fortress structure and a training dummy above the cap, and a hive whose two
members are on either side of it.
================
*/
func capStageTemplate() Template {
	refs := map[uint32]MonsterRef{
		1: {RefObjID: 1, Codename: "MOB_AT_CAP", Level: 60},
		2: {RefObjID: 2, Codename: "MOB_ABOVE", Level: 61},
		3: {RefObjID: 3, Codename: "MOB_UNIQUE", Level: 80, MonsterType: uniqueRarity},
		4: {RefObjID: 4, Codename: "STRUCT_GATE", Level: 100, Structure: true},
		5: {RefObjID: 5, Codename: "MOB_DUMMY", Level: 100, TrainingDummy: true},
	}
	nest := func(ref uint32, region uint16, hive string) NestRow {
		row := NestRow{SpawnPoint: SpawnPoint{RefObjID: ref, RegionID: region}, WorldCode: "INS_DEFAULT", MaxCount: 1}
		if hive != "" {
			row.HiveKey, row.HiveMaxCount = hive, 2
		}
		return row
	}
	template := TemplateFromParts(refs, []NestRow{
		nest(1, 100, ""), nest(2, 100, ""), nest(3, 101, ""), nest(4, 102, ""), nest(5, 103, ""),
		nest(1, 104, "HIVE"), nest(2, 104, "HIVE"),
	})
	template.SummonRefs = []uint32{2}
	template.EvidenceMatches = 7
	return template
}

/*
================
TestWithoutNestsAboveKeepsTheCapItself

On: the level above the cap leaves, the cap itself stays, and what is not
population stays whatever its level. The indexes follow.
================
*/
func TestWithoutNestsAboveKeepsTheCapItself(t *testing.T) {
	template := capStageTemplate()
	filtered, removed := template.WithoutNestsAbove(func(level uint8) bool { return level <= 60 })
	if removed != 3 {
		t.Fatalf("removed %d nests, want 3", removed)
	}
	var kept []uint32
	for _, nest := range filtered.Nests {
		kept = append(kept, nest.RefObjID)
	}
	if len(kept) != 4 || kept[0] != 1 || kept[1] != 4 || kept[2] != 5 || kept[3] != 1 {
		t.Fatalf("kept nests of %v", kept)
	}
	if len(filtered.UniqueNests()) != 0 {
		t.Fatal("a unique above the cap kept its nest")
	}
	if got := filtered.NestIndexesInRegion(100); len(got) != 1 || filtered.Nests[got[0]].RefObjID != 1 {
		t.Fatalf("region 100 holds %v", got)
	}
	if got := filtered.NestIndexesInRegion(101); len(got) != 0 {
		t.Fatalf("the region of the unique still holds %v", got)
	}
	if got := filtered.HiveNestIndexes("HIVE"); len(got) != 1 || filtered.Nests[got[0]].RefObjID != 1 {
		t.Fatalf("the hive holds %v", got)
	}
	if len(filtered.Refs) != len(template.Refs) || filtered.EvidenceMatches != 7 || len(filtered.SummonRefs) != 1 {
		t.Fatal("references, evidence count or summons did not carry over")
	}
	if len(template.Nests) != 7 {
		t.Fatal("the source template changed")
	}
}

/*
================
TestWithoutNestsAboveNativeIsUntouched

Off: an admit that refuses nothing returns the same nests.
================
*/
func TestWithoutNestsAboveNativeIsUntouched(t *testing.T) {
	template := capStageTemplate()
	filtered, removed := template.WithoutNestsAbove(func(uint8) bool { return true })
	if removed != 0 || len(filtered.Nests) != len(template.Nests) || len(filtered.UniqueNests()) != 1 {
		t.Fatalf("native: removed %d, %d nests", removed, len(filtered.Nests))
	}
}
