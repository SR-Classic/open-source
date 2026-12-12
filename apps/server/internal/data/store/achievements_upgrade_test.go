/*
===========================================================================

achievements_upgrade_test.go - the schema 48 step (per-character achievements)

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS, game/achievements).

===========================================================================
*/
package store

import (
	"errors"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/testsupport/tier"
)

/*
================
TestAchievementsUpgradeRewritesNothing

A schema 47 authority at layout 14 upgrades to 48 with its records
untouched (the achievements record is optional and absent, so every
character has counted nothing); a second upgrade has nothing to do.
================
*/
func TestAchievementsUpgradeRewritesNothing(t *testing.T) {
	tier.Long(t, "a schema-47 layout-14 authority upgrades to 48 with its records untouched")
	dir := t.TempDir()
	s := openTest(t, dir, newTestClock())
	c := seededCharacter()
	if err := s.CreateCharacter(testDivision, "account", c); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := s.syncDBLocked().QueryRow("SELECT record FROM characters WHERE division = ? AND id = ?", testDivision, c.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	s.Close()
	rewriteDatabaseMeta(t, dir, metaKeySchemaVersion, preAchievementsVersion)
	if backup, err := UpgradeAuthority(dir, true); err != nil || backup == "" {
		t.Fatalf("upgrade %q: %v", backup, err)
	}
	reopened := openTest(t, dir, newTestClock())
	var after string
	if err := reopened.syncDBLocked().QueryRow("SELECT record FROM characters WHERE division = ? AND id = ?", testDivision, c.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("the upgrade rewrote the character")
	}
	reopened.Close()
	if _, err := UpgradeAuthority(dir, true); !errors.Is(err, ErrAuthorityCurrent) {
		t.Fatalf("second upgrade = %v, want ErrAuthorityCurrent", err)
	}
}

/*
================
TestAchievementsRecordRoundTrips

A character's achievements record is saved and read back whole: worn
title, owned titles, counters and finished goals, through the store's
strict decoder.
================
*/
func TestAchievementsRecordRoundTrips(t *testing.T) {
	dir := t.TempDir()
	s := openTest(t, dir, newTestClock())
	c := seededCharacter()
	c.SrAchievements = &domain.SrAchievements{
		Worn:     4,
		Titles:   map[uint32]int64{4: 1700000000000},
		Counters: map[string]int64{"MONSTER:ANY": 512, "ALCHEMY_PLUS": 7},
		Done:     map[uint32]int64{10: 1700000000000},
	}
	if err := s.CreateCharacter(testDivision, "account", c); err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened := openTest(t, dir, newTestClock())
	defer reopened.Close()
	loaded := reopened.Characters().(domain.CharacterLookup).CharacterByName(testDivision, c.Name)
	if loaded == nil || loaded.SrAchievements == nil {
		t.Fatalf("the record came back without its achievements: %+v", loaded)
	}
	got := loaded.SrAchievements
	if got.Worn != 4 || got.Titles[4] != 1700000000000 || got.Counters["MONSTER:ANY"] != 512 ||
		got.Counters["ALCHEMY_PLUS"] != 7 || got.Done[10] != 1700000000000 {
		t.Fatalf("achievements came back as %+v", got)
	}
}
