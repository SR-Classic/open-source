/*
===========================================================================

wiring_levelcap_test.go - the level cap and growth bands at GameWorld boot

A valid cap sets the runtime's limit; a malformed growth band list refuses
the boot instead of running the all-pace fallback silently.

===========================================================================
*/
package main

import (
	"os"
	"path/filepath"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/world/capstage"
)

/*
================
TestApplyLevelCapRefusesMalformedBands
================
*/
func TestApplyLevelCapRefusesMalformedBands(t *testing.T) {
	t.Setenv(progression.EnvLevelCap, "110")
	t.Setenv(progression.EnvBetaGrowthBands, "1-59:pace,60-89:20,90-110:10")
	stats := &progression.Runtime{}
	if err := applyLevelCap(&enterworld.Deps{}, stats, capstage.Stage{}); err != nil || stats.LevelLimit != progression.ExpansionLevelCap {
		t.Fatalf("valid settings: limit %d, err %v", stats.LevelLimit, err)
	}
	t.Setenv(progression.EnvBetaGrowthBands, "90-110:10,1-59:pace")
	if err := applyLevelCap(&enterworld.Deps{}, &progression.Runtime{}, capstage.Stage{}); err == nil {
		t.Fatal("a descending band list booted")
	}
}

/*
================
TestPublishedLevelCap

Only the expansion cap reaches the world-entry blob; the native cap and
an unset limit publish nothing, so the native blob stays byte-identical.
================
*/
func TestPublishedLevelCap(t *testing.T) {
	for _, tc := range []struct {
		limit int64
		want  int64
	}{
		{0, 0},
		{progression.LevelCap, 0},
		{progression.ExpansionLevelCap, progression.ExpansionLevelCap},
	} {
		if got := publishedLevelCap(tc.limit); got != tc.want {
			t.Fatalf("limit %d: published %d, want %d", tc.limit, got, tc.want)
		}
	}
}

/*
================
TestCapStageAtBoot

Port-only, not native: SRO_PROGRESSIVE_CAP. Off reads no table and leaves
the runtime native; on puts the stage's cap on the runtime; a stage beside
the expansion cap refuses the boot.
================
*/
func TestCapStageAtBoot(t *testing.T) {
	dir := t.TempDir()
	row := "1\t60\t7\t0\t0\t0\t210\t120\n"
	if err := os.WriteFile(filepath.Join(dir, capstage.TableFile), []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv(capstage.EnvProgressiveCap, "off")
	stage, err := loadCapStage(t.TempDir())
	if err != nil || stage.Active() {
		t.Fatalf("off: %+v, %v", stage, err)
	}
	stats := &progression.Runtime{}
	if err := applyLevelCap(&enterworld.Deps{}, stats, stage); err != nil || stats.StageLevelLimit != 0 || stats.LevelLimit != progression.LevelCap {
		t.Fatalf("off: stage limit %d, limit %d, err %v", stats.StageLevelLimit, stats.LevelLimit, err)
	}

	t.Setenv(capstage.EnvProgressiveCap, "60")
	stage, err = loadCapStage(dir)
	if err != nil || stage.Level != 60 {
		t.Fatalf("on: %+v, %v", stage, err)
	}
	stats = &progression.Runtime{}
	if err := applyLevelCap(&enterworld.Deps{}, stats, stage); err != nil || stats.StageLevelLimit != 60 {
		t.Fatalf("on: stage limit %d, err %v", stats.StageLevelLimit, err)
	}
	if stats.StageMasteryChina != 210 || stats.StageMasteryEurope != 120 {
		t.Fatalf("on: mastery ceilings %d and %d", stats.StageMasteryChina, stats.StageMasteryEurope)
	}

	t.Setenv(progression.EnvLevelCap, "110")
	if _, err := loadCapStage(dir); err == nil {
		t.Fatal("a stage beside the expansion cap booted")
	}
}
