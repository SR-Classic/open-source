/*
===========================================================================

autoalchemy_bench_test.go - what many players' Auto Alchemy costs a tick

===========================================================================
*/
package action

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"opensro.online/server/internal/data/store"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/autoalchemy"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/wire"
)

// A hundred players with full bags, the question of 2026-12-11, and
// the tick they have to fit into.
const (
	autoBenchPlayers = 100
	autoBenchRows    = 80
	autoBenchTickMs  = 100
)

/*
================
BenchmarkAutoAlchemyTick

One tick of the fuses of a hundred players who all began together, with
the commit of the tick that keeps them. The slowest tick is told beside
the mean.
================
*/
func BenchmarkAutoAlchemyTick(b *testing.B) {
	rt, clock, _, _ := newCombatTestRuntime(b, 1000)
	authority, err := store.Open(filepath.Join(b.TempDir(), "authority"), store.Options{DefaultSkills: doorSkillSeeder})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(authority.Close)
	weapon := testCharacter().MissionInventory[0]
	for i := range autoBenchPlayers {
		c := testCharacter()
		c.ID, c.Name = 0, fmt.Sprintf("bench%d", i)
		c.MissionInventory = []enterworld.InventoryRow{weapon,
			{Slot: 21, RefObjID: 2, Codename: "elixir", TypeFlags: wire.PackTypeFlags(3, 3, 10, 1), StackCount: 60000}}
		for slot := int64(22); slot < 22+autoBenchRows; slot++ {
			c.MissionInventory = append(c.MissionInventory, enterworld.InventoryRow{Slot: slot, RefObjID: 3630,
				Codename: "ITEM_ETC_HP_POTION_01", TypeFlags: wire.PackTypeFlags(3, 3, 1, 1), StackCount: 50})
		}
		c.ParamJobs = []domain.ParamJob{{ItemRefObjID: 9, Codename: "scroll", Param: autoalchemy.ScrollParam, EndUnixMs: 1 << 50}}
		if err := authority.CreateCharacter(testDivision, fmt.Sprintf("account%d", i/4), c); err != nil {
			b.Fatal(err)
		}
	}
	deps := rt.deps.(*enterworld.Deps)
	deps.Characters = authority.Characters()
	deps.UpdateCharacter = authority.UpdateCharacter
	deps.UpdateCharacterDeferred = authority.UpdateCharacterDeferred
	deps.ReadCharacter = func(_ string, read func()) { authority.ReadState(read) }
	rt.Alchemy = &alchemy.Catalog{Items: map[string]alchemy.Reference{
		weapon.Codename: {ID: weapon.RefObjID, Name: weapon.Codename, Flags: weapon.TypeFlags, Class: 1, MaxMagic: 9},
		"elixir":        {ID: 2, Name: "elixir", Flags: wire.PackTypeFlags(3, 3, 10, 1), Params: [5]uint32{6 << 24, 420744970, 168430090, 168101125}},
	}, Magic: map[uint16]alchemy.Magic{}}
	// Every try fails below +5, so nothing ever breaks and no list ends.
	rt.AlchemyRoll = func() (uint32, error) { return 99, nil }
	rt.autoAlchemy = true
	frames := 0
	rt.PushCharacterFrames = func(_, _ string, pushed []wire.Frame) { frames += len(pushed) }
	now := clock.Now().UnixMilli()
	for i, c := range deps.CharactersForDivision(testDivision) {
		if err := rt.AdmitCharacterSession(testDivision, c.Name, uint64(i+1)); err != nil {
			b.Fatal(err)
		}
		key := fuseKey{testDivision, c.Name}
		goal := alchemy.AutoGoal{Plus: 4, Powder: alchemy.AutoNever, Luck: alchemy.AutoNever, Steady: alchemy.AutoNever, Astral: alchemy.AutoNever, Immortal: alchemy.AutoNever}
		run := &autoAlchemyRun{character: c, tasks: []autoalchemy.Task{{Slot: 20, RefObjID: weapon.RefObjID, Goal: goal}}, status: make([]uint8, 1)}
		bag := invItemsFromBag(c)
		run.items = bag[:1]
		rt.autoRuns.put(key, run)
		rt.planAutoAlchemy(key, run, bag, now)
	}
	if got := len(rt.autoRuns.keys()); got != autoBenchPlayers {
		b.Fatalf("%d runs", got)
	}
	slowest := time.Duration(0)
	b.ResetTimer()
	for i := range b.N {
		started := time.Now()
		authority.BeginTickBatch()
		rt.advanceAutoAlchemy(now + autoAlchemyHoldMs + int64(i)*autoBenchTickMs)
		if stats := authority.FlushTickBatch(); stats.Err != nil {
			b.Fatal(stats.Err)
		}
		slowest = max(slowest, time.Since(started))
	}
	b.StopTimer()
	if got := len(rt.autoRuns.keys()); got != autoBenchPlayers || frames == 0 {
		b.Fatalf("%d runs left, %d frames", got, frames)
	}
	b.ReportMetric(float64(slowest.Microseconds())/1000, "slowest-ms")
}
