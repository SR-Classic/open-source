/*
===========================================================================

world_admission_lost_test.go - a lost instance does not lock a character out

A character saved inside an instance that is gone after a restart must
be admitted again, at the point it entered the instance from.

===========================================================================
*/
package action

import (
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// An instance world of the flag war's definition that nobody allocated.
const lostInstanceWorld = uint32(29)<<16 | 0x1D

/*
================
TestAdmissionReturnsACharacterFromALostInstance
================
*/
func TestAdmissionReturnsACharacterFromALostInstance(t *testing.T) {
	rt, _, c, _ := newCombatTestRuntime(t, 1)
	home := simulation.SeedWorldState(c).Spawn
	lost := simulation.SeedWorldState(c)
	lost.Spawn = simulation.Spawn{RegionID: flagWarArenaRegionID, X: 2104, Y: 0, Z: -8}
	writeBackWorld(c, lost)
	setCharacterWorld(c, instance.ID(lostInstanceWorld))
	c.World.InstanceReturn = &domain.InstanceReturnAnchor{
		PackedInstance: domain.DefaultWorldInstance,
		RegionID:       home.RegionID,
		X:              float32(home.X),
		Y:              float32(home.Y),
		Z:              float32(home.Z),
	}

	if err := rt.admitPopulationSession(testDivision, c.Name, 1); err != nil {
		t.Fatalf("admission after a lost instance: %v", err)
	}
	if c.World.InstanceReturn != nil {
		t.Fatal("the return anchor outlived the recovery")
	}
	if got := instance.ID(domain.CharacterWorldInstance(c)); got != instance.ID(domain.DefaultWorldInstance) {
		t.Fatalf("world %08x, want the default world", uint32(got))
	}
	if got := simulation.SeedWorldState(c).Spawn; got.RegionID != home.RegionID {
		t.Fatalf("region %d, want the entry region %d", got.RegionID, home.RegionID)
	}
}
