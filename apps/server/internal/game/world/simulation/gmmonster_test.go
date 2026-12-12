/*
===========================================================================

gmmonster_test.go - GM /LOADMONSTER population, clamps and type resolution

===========================================================================
*/
package simulation

import (
	"testing"
	"time"

	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestArenaPassiveSpawnDoesNotChangeNativeGMPolicy
================
*/
func TestArenaPassiveSpawnDoesNotChangeNativeGMPolicy(t *testing.T) {
	for _, arena := range []bool{false, true} {
		for _, passive := range []bool{false, true} {
			s, lease := gmMonsterState(t, 0)
			ids := s.SpawnGMMonstersTracked(GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 1,
				Position: Spawn{RegionID: 23644, X: 100, Y: 0, Z: 100}, NowMs: 1000, Arena: arena, ArenaPassive: passive})
			if len(ids) != 1 {
				t.Fatal("spawn failed")
			}
			actor, ok := s.Get("gm", ids[0])
			if !ok || actor.Nest.Aggressive != (arena && !passive) {
				t.Fatalf("arena=%v passive=%v: wrong acquisition policy", arena, passive)
			}
		}
	}
}

/*
================
TestArenaEliteOverrideKeepsNativeGMResolution
================
*/
func TestArenaEliteOverrideKeepsNativeGMResolution(t *testing.T) {
	for _, arena := range []bool{false, true} {
		s, lease := gmMonsterState(t, 0)
		ids := s.SpawnGMMonstersTracked(GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 1,
			Position: Spawn{RegionID: 23644, X: 100, Z: 100}, Arena: arena, Type: 6, NowMs: 1000})
		if len(ids) != 1 {
			t.Fatal("spawn failed")
		}
		actor, _ := s.Get("gm", ids[0])
		want := uint8(0)
		if arena {
			want = 6
		}
		if actor.Rarity() != want {
			t.Fatalf("arena=%v grade=%d want=%d", arena, actor.Rarity(), want)
		}
	}
}

/*
================
TestSpawnStrengthStandsAtItsOwnHealth

Port-only (the Tower of Death): a spawn that asks for a strength stands at
that share of its reference's health and carries its damage percent; a
spawn that asks for none is the monster as the game ships it.
================
*/
func TestSpawnStrengthStandsAtItsOwnHealth(t *testing.T) {
	s, lease := gmMonsterState(t, 0)
	at := Spawn{RegionID: 23644, X: 100, Z: 100}
	plain := s.SpawnGMMonstersTracked(GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 1, Position: at, NowMs: 1000})
	strong := s.SpawnGMMonstersTracked(GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 1, Position: at, NowMs: 1000,
		HPPercent: 300, DamagePercent: 150})
	if len(plain) != 1 || len(strong) != 1 {
		t.Fatal("spawn failed")
	}
	native, _ := s.Get("gm", plain[0])
	scaled, _ := s.Get("gm", strong[0])
	if native.CurrentHP != native.Ref.MaxHP || native.DamagePercent() != 100 {
		t.Errorf("plain spawn: HP %d of %d, damage %d percent", native.CurrentHP, native.Ref.MaxHP, native.DamagePercent())
	}
	if scaled.CurrentHP != 3*scaled.Ref.MaxHP || scaled.EffectiveMaxHP() != scaled.CurrentHP || scaled.DamagePercent() != 150 {
		t.Errorf("strong spawn: HP %d of reference %d, damage %d percent", scaled.CurrentHP, scaled.Ref.MaxHP, scaled.DamagePercent())
	}
}

/*
================
gmMonsterState
================
*/
func gmMonsterState(t *testing.T, monsterType uint8) (*MonsterState, instance.Lease) {
	t.Helper()
	state := NewMonsterState(monster.TemplateFromParts(map[uint32]monster.MonsterRef{
		1: {RefObjID: 1, Codename: "MOB_CH_MANGNYANG", TidWord: 0xc6, MaxHP: 100, WalkSpeed: 8, RunSpeed: 20, MonsterType: monsterType},
	}, nil))
	state.SetRandomSource(func() float64 { return 0 })
	state.StartDivision("gm")
	lease, exists := state.PopulationLease("gm", instance.Pack(1, 1))
	if !exists {
		t.Fatal("ordinary population absent")
	}
	return state, lease
}

/*
================
TestGMMonstersSpawnAtTheGMWithNativeClamps

The retail server's summon command creates count instances on the GM's point
(count clamped 1..250),
with no respawning nest, and refuses an unknown reference.
================
*/
func TestGMMonstersSpawnAtTheGMWithNativeClamps(t *testing.T) {
	state, lease := gmMonsterState(t, 0)
	at := Spawn{RegionID: 0x655e, X: 253, Y: 85, Z: 449}
	request := GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 5, Position: at, NowMs: 1000}
	if created := state.SpawnGMMonsters(request); created != 5 {
		t.Fatalf("created %d, want 5", created)
	}
	actors := state.MaterializedInstances("gm")
	if len(actors) != 5 {
		t.Fatalf("population %d, want 5", len(actors))
	}
	for _, actor := range actors {
		if !actor.NestDetached || !actor.GMSpawned || actor.CurrentHP != 100 || actor.Spawn.X != 253 || actor.Spawn.Z != 449 {
			t.Fatalf("GM monster left the GM point, gained a nest or lost its HP: %+v", actor)
		}
	}
	zero := request
	zero.Count = 0
	if created := state.SpawnGMMonsters(zero); created != 1 {
		t.Fatalf("count 0 created %d, want the native minimum 1", created)
	}
	many := request
	many.Count = 255
	if created := state.SpawnGMMonsters(many); created != gmMonsterMaxCount {
		t.Fatalf("count 255 created %d, want the native maximum %d", created, gmMonsterMaxCount)
	}
	unknown := request
	unknown.RefObjID = 2
	if state.SpawnGMMonsters(unknown) != 0 {
		t.Fatal("an unknown reference spawned")
	}
	stale := request
	stale.Population.Generation++
	if state.SpawnGMMonsters(stale) != 0 {
		t.Fatal("a stale population generation spawned")
	}
	if !state.Defeat("gm", actors[0].Gid, time.UnixMilli(1001)) {
		t.Fatal("a GM monster could not die through the ordinary population owner")
	}
}

/*
================
TestGMMonstersFaceAroundTheFullTurn

The heading is a radian draw converted to the wire word, so random draws
spread over the whole circle rather than collapsing near zero.
================
*/
func TestGMMonstersFaceAroundTheFullTurn(t *testing.T) {
	state, lease := gmMonsterState(t, 0)
	draws := []float64{0, 0.25, 0.5, 0.75}
	next := 0
	state.SetRandomSource(func() float64 {
		value := draws[next%len(draws)]
		next++
		return value
	})
	request := GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 4,
		Position: Spawn{RegionID: 0x655e, X: 253, Y: 85, Z: 449}, NowMs: 1000}
	if state.SpawnGMMonsters(request) != 4 {
		t.Fatal("load refused")
	}
	largest := uint16(0)
	for _, actor := range state.MaterializedInstances("gm") {
		if actor.SpawnHeading > largest {
			largest = actor.SpawnHeading
		}
	}
	if largest < 0x8000 {
		t.Fatalf("headings stay below %#x; radians were not converted to the wire word", largest)
	}
}

/*
================
TestGMSpawnRarityMatchesNative
================
*/
func TestGMSpawnRarityMatchesNative(t *testing.T) {
	cases := []struct{ requested, own, want uint8 }{
		{0, 0, 0}, {1, 0, 1}, {4, 0, 4}, {7, 0, 7},
		{2, 0, 0}, {5, 1, 1}, {0x0f, 4, 4},
		{1, 3, 3}, {4, 8, 8}, {0, 3, 3},
		{0x11, 0, 1}, {4, 0x13, 3},
	}
	for _, c := range cases {
		if got := GMSpawnRarity(c.requested, c.own); got != c.want {
			t.Fatalf("GMSpawnRarity(%#x, %#x) = %#x, want %#x", c.requested, c.own, got, c.want)
		}
	}
	state, lease := gmMonsterState(t, 0)
	request := GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 1, Type: 4,
		Position: Spawn{RegionID: 0x655e, X: 253, Y: 85, Z: 449}, NowMs: 1000}
	if state.SpawnGMMonsters(request) != 1 {
		t.Fatal("giant request refused")
	}
	if actor := state.MaterializedInstances("gm")[0]; actor.Rarity() != 4 || actor.CurrentHP != actor.EffectiveMaxHP() {
		t.Fatalf("giant request produced rarity %d hp %d/%d", actor.Rarity(), actor.CurrentHP, actor.EffectiveMaxHP())
	}
}

/*
================
TestArenaNonImmediateSpawnKeepsNativeProximityAggro
================
*/
func TestArenaNonImmediateSpawnKeepsNativeProximityAggro(t *testing.T) {
	ref := monster.MonsterRef{RefObjID: 2, Codename: "MOB_CH_TIGER", MaxHP: 100, WalkSpeed: 8, RunSpeed: 20}
	s := NewMonsterState(monster.TemplateFromParts(map[uint32]monster.MonsterRef{2: ref}, nil))
	s.SetRandomSource(func() float64 { return 0 })
	s.StartDivision("gm")
	lease, _ := s.PopulationLease("gm", instance.Pack(1, 1))
	tactics, ok := monster.ResolveSummonTactics(ref, 0, func() float64 { return 0 })
	if !ok || !tactics.HasControls || tactics.Controls.AggressType != 0 {
		t.Fatal("fixture needs native aggressive tactics")
	}
	ids := s.SpawnGMMonstersTracked(GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 2, Count: 1, Position: Spawn{RegionID: 23644, X: 100, Z: 100}, NowMs: 1000, Arena: true, ArenaPassive: true})
	if len(ids) != 1 {
		t.Fatal("spawn")
	}
	actor, _ := s.Get("gm", ids[0])
	policy := monster.ResolveTactics(&actor)
	if !policy.Aggressive || actor.Nest.Controls.SightRange != tactics.Controls.SightRange {
		t.Fatal("native proximity aggression overwritten")
	}
}

/*
================
TestRelentlessSpawnKeepsRunningBehindADistantTarget

Port-only (the Tower of Death). A plain arena spawn follows its tactics
row: five quiet seconds behind a moving target 200 away put it on the walk
channel, and at the trace distance it gives up. A relentless spawn of the
same reference does neither, and nothing else of its row changes.
================
*/
func TestRelentlessSpawnKeepsRunningBehindADistantTarget(t *testing.T) {
	const quietMs = 10000
	spawn := func(relentless bool) monster.Instance {
		s, lease := gmMonsterState(t, 0)
		ids := s.SpawnGMMonstersTracked(GMMonsterSpawn{Division: "gm", Population: lease, RefObjID: 1, Count: 1,
			Position: Spawn{RegionID: 23644, X: 100, Z: 100}, NowMs: 1000, Arena: true, Relentless: relentless})
		if len(ids) != 1 {
			t.Fatal("spawn failed")
		}
		actor, _ := s.Get("gm", ids[0])
		return actor
	}
	plain, relentless := spawn(false), spawn(true)
	if !plain.Nest.HasControls || !plain.Nest.Controls.TraceEnabled() {
		t.Fatal("the fixture's reference has no trace policy to switch off")
	}
	limit := float32(plain.Nest.Controls.TraceData)
	if got := plain.Nest.Controls.EvaluateTrace(200, true, false, quietMs, 0); got != monster.TraceWalk {
		t.Fatalf("plain spawn behind a distant target = %v, want the walk channel", got)
	}
	if got := plain.Nest.Controls.EvaluateTrace(limit, true, false, quietMs, 0); got != monster.TraceAbandon {
		t.Fatalf("plain spawn at the trace distance = %v, want abandon", got)
	}
	for _, distance := range []float32{200, limit, limit * 4} {
		if got := relentless.Nest.Controls.EvaluateTrace(distance, true, false, quietMs, 0); got != monster.TraceContinue {
			t.Fatalf("relentless spawn at %.0f = %v, want the chase left alone", distance, got)
		}
	}
	want := plain.Nest.Controls
	want.TraceBoundary = 0
	if relentless.Nest.Controls != want {
		t.Fatal("the relentless spawn changed more of its tactics row than the trace selector")
	}
}
