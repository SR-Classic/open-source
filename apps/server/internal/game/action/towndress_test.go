/*
===========================================================================

towndress_test.go - cape and job suit change only in a town, behind the switch

===========================================================================
*/

package action

import (
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
TestTownDressRefusesOutsideATown

With the switch off a suit goes on in the field as it natively does;
with it on the same move is refused there with the position code and a
line, and in a town the dress bar starts. Region 0x5F76 is a field,
0x61A8 is Jangan.
================
*/
func TestTownDressRefusesOutsideATown(t *testing.T) {
	const field, town = uint16(0x5F76), uint16(0x61A8)
	wear := wire.ItemMoveRequest{MovementType: wire.MoveTypeInventory, SourceSlot: jobTestSuitSlot, DestSlot: jobSuitSlot, Quantity: 1}
	for _, tc := range []struct {
		name    string
		on      bool
		region  uint16
		refused bool
	}{
		{"off in the field", false, field, false},
		{"on in the field", true, field, true},
		{"on in a town", true, town, false},
	} {
		rt, _, c := jobFixture(t)
		rt.TownDress = tc.on
		c.Job = domain.CharacterJob{Type: domain.JobTrader, Grade: 1, Alias: "Merchant"}
		rt.Worlds.Update(simulation.WorldKey(testDivision, c.Name), func() simulation.WorldState { return simulation.SeedWorldState(c) }, func(world *simulation.WorldState) {
			world.Spawn = simulation.Spawn{RegionID: tc.region, X: 960, Y: 20, Z: 960}
		})
		if got := rt.townDressRefuses(testDivision, c, wear); got != tc.refused {
			t.Fatalf("%s: refuses = %v, want %v", tc.name, got, tc.refused)
		}
		// A move that does not touch the socket is never this rule's.
		other := wear
		other.DestSlot = jobTestSuitSlot + 1
		if rt.townDressRefuses(testDivision, c, other) {
			t.Fatalf("%s: a move between bag slots was refused", tc.name)
		}
		out := rt.HandleItemMove(testDivision, c, encodeMove(t, wear))
		if tc.refused {
			if len(out.Frames) != 2 || out.Frames[0].Opcode != wire.OpItemMoveResponse || len(out.Frames[0].Payload) != 2 ||
				out.Frames[0].Payload[1] != jobWearErrNoPosition {
				t.Fatalf("%s: answered %+v, want the refusal and its line", tc.name, out.Frames)
			}
			if rt.jobDressPending(testDivision, c.Name) {
				t.Fatalf("%s: a dress started", tc.name)
			}
			continue
		}
		if len(out.Frames) != 1 || out.Frames[0].Opcode != opJobDressBar {
			t.Fatalf("%s: answered %+v, want the dress bar", tc.name, out.Frames)
		}
	}
	// Taking a piece off is the same question.
	rt, _, c := jobFixture(t)
	rt.TownDress = true
	rt.Worlds.Update(simulation.WorldKey(testDivision, c.Name), func() simulation.WorldState { return simulation.SeedWorldState(c) }, func(world *simulation.WorldState) {
		world.Spawn = simulation.Spawn{RegionID: field, X: 960, Y: 20, Z: 960}
	})
	strip := wire.ItemMoveRequest{MovementType: wire.MoveTypeInventory, SourceSlot: jobSuitSlot, DestSlot: jobTestSuitSlot + 1, Quantity: 1}
	if !rt.townDressRefuses(testDivision, c, strip) {
		t.Fatal("taking a piece off in the field was not refused")
	}
}
