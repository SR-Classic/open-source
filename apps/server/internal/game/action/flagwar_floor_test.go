/*
===========================================================================

flagwar_floor_test.go - the arena's fixed points stand on the arena's floor

A team spawn outside the v1.150 arena's floor lands the player in the
void, where the client never finishes loading. The points are checked
against the shipped dungeon surface, not against themselves.

===========================================================================
*/
package action

import (
	"math"
	"testing"

	"opensro.online/server/internal/game/world/movement"
	"opensro.online/server/internal/game/world/simulation"
	"opensro.online/server/internal/testsupport/gamedatatest"
)

// The authored height is 0; a point further from the floor than this
// would hang in the air or sink into the lower court.
const flagWarFloorTolerance = 1.0

/*
================
TestFlagWarFixedPointsStandOnTheArenaFloor
================
*/
func TestFlagWarFixedPointsStandOnTheArenaFloor(t *testing.T) {
	validator := movement.NewAuthorityValidator(gamedatatest.Paths(t).WorldAuthorityDir)
	points := map[string]simulation.Spawn{
		"side 0 spawn": flagWarTeamSpawns[0],
		"side 1 spawn": flagWarTeamSpawns[1],
		"red pole":     flagWarPoleSpawns[1],
		"blue pole":    flagWarPoleSpawns[2],
	}
	for side := range flagWarTeamSpawns {
		door := flagWarTeamSpawns[side]
		door.Z += flagWarDoorOffset
		points["door "+string(rune('0'+side))] = door
	}
	for name, p := range points {
		height, ok := validator.WalkableSpawnHeightAt(p.RegionID, p.X, p.Y, p.Z)
		if !ok || math.Abs(height-p.Y) > flagWarFloorTolerance {
			t.Errorf("%s %+v: floor height %.3f, walkable %v; want floor within %.1f of Y", name, p, height, ok, flagWarFloorTolerance)
		}
	}
}
