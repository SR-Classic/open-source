/*
===========================================================================

sealeddeck_test.go - the sealed-deck regions: the setting and the rescue

===========================================================================
*/
package movement

import (
	"testing"

	"opensro.online/server/internal/game/world/simulation"
)

// sealedDeckSpawn stands on the synthetic root's sealed deck over walkable
// mainland (the stand TestRelocateStrandedSpawnSealedObjectDeck rescues).
var sealedDeckSpawn = simulation.Spawn{RegionID: 0x6B4F, X: 100, Y: 10, Z: 100, Angle: 11}

/*
================
TestParseSealedDeckRegions
================
*/
func TestParseSealedDeckRegions(t *testing.T) {
	for _, value := range []string{"", "  ", "off", "OFF"} {
		regions, err := ParseSealedDeckRegions(value)
		if err != nil || len(regions) != 0 {
			t.Errorf("%q must name no region: %v %v", value, regions, err)
		}
	}
	regions, err := ParseSealedDeckRegions(" 31445, 0x7AD7 ,31194")
	if err != nil {
		t.Fatalf("a list of ids must parse: %v", err)
	}
	if len(regions) != 3 || !regions[31445] || !regions[0x7AD7] || !regions[31194] {
		t.Fatalf("parsed the wrong set: %v", regions)
	}
	for _, value := range []string{"on", "31445,", "31445;31447", "0", "65536", "-1", "wall"} {
		if regions, err := ParseSealedDeckRegions(value); err == nil {
			t.Errorf("%q must be refused, parsed %v", value, regions)
		}
	}
}

/*
================
TestSealedDeckRegionKeepsTheStand

With the stand's region named, the sealed deck is a stand: the rescue
leaves the spawn exactly where it is.
================
*/
func TestSealedDeckRegionKeepsTheStand(t *testing.T) {
	validator := NewWaterValidator(syntheticObjectNavRoot(t))
	validator.SetSealedDeckRegions(map[uint16]bool{sealedDeckSpawn.RegionID: true})

	kept, stranded, found := validator.RelocateStrandedSpawn(sealedDeckSpawn)
	if stranded || found {
		t.Fatalf("a sealed deck in a named region must not strand: stranded=%v found=%v", stranded, found)
	}
	if kept != sealedDeckSpawn {
		t.Fatalf("the stand must be left untouched, got %+v", kept)
	}
}

/*
================
TestSealedDeckRegionIsPerRegion

Naming another region changes nothing for this one, and neither does an
unset setting: the deck still strands and the rescue drops to the ground.
================
*/
func TestSealedDeckRegionIsPerRegion(t *testing.T) {
	for name, regions := range map[string]map[uint16]bool{
		"unset":         nil,
		"anotherRegion": {sealedDeckSpawn.RegionID + 1: true},
	} {
		validator := NewWaterValidator(syntheticObjectNavRoot(t))
		validator.SetSealedDeckRegions(regions)
		rescued, stranded, found := validator.RelocateStrandedSpawn(sealedDeckSpawn)
		if !stranded || !found || rescued.Y != 0 {
			t.Errorf("%s: the deck must still strand and drop to the ground: %+v stranded=%v found=%v", name, rescued, stranded, found)
		}
	}
}
