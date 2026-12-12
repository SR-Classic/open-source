/*
===========================================================================

spawnrate_test.go - the respawn-speed setting on the nest timer

===========================================================================
*/
package simulation

import (
	"testing"

	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestRespawnFasterShortensFieldNests

Port-only, not native: a field nest's drawn interval is 30 % shorter with
the setting at 30 and the authored 10 seconds without it. A unique nest
and a nest in an excluded region keep the authored interval either way.
================
*/
func TestRespawnFasterShortensFieldNests(t *testing.T) {
	uniqueRef := lifecycleRef(1)
	uniqueRef.MonsterType = 3
	rates := monster.SpawnRates{RespawnFasterPct: 30}
	excluding := rates
	excluding.ExcludedRegions = map[uint16]bool{lifecycleRegion: true}
	for _, tc := range []struct {
		name  string
		ref   monster.MonsterRef
		rates monster.SpawnRates
		want  uint32
	}{
		{"off", lifecycleRef(1), monster.SpawnRates{}, 10_000},
		{"on", lifecycleRef(1), rates, 7_000},
		{"unique", uniqueRef, rates, 10_000},
		{"excluded region", lifecycleRef(1), excluding, 10_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newLifecycleWorld(t, tc.ref, lifecycleNest(100))
			w.s.SetSpawnRates(tc.rates)
			w.s.StartDivision("division")
			if got := w.nest(0).intervalMs; got != tc.want {
				t.Fatalf("intervalMs = %d, want %d", got, tc.want)
			}
		})
	}
}
