/*
===========================================================================

sealeddeck.go - regions whose sealed object decks are legal stands

Port-only, not native, behind SRO_SEALED_DECK_REGIONS (unset or "off" is
the behaviour without it). The enter-world rescue
(water_rescue.go) drops a character who stands on a sealed object-nav deck
to the ground below, because a deck no walk can leave is a trap in the
open world, and a GM /warp onto one is refused for the same reason. An
arena whose playfield IS such a deck (the wall tops of the later client's
flag arena, where every outline edge of the wall mesh blocks and no link
leads to the ground) needs the opposite: characters are put on the deck by
a teleport and are meant to stay on it. The regions named here are those
arenas; everywhere else the rescue is unchanged.

===========================================================================
*/
package movement

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// EnvSealedDeckRegions names the regions whose sealed decks are stands: a
// comma-separated list of region ids (decimal or 0x hex). Unset, empty or
// "off" names none.
const EnvSealedDeckRegions = "SRO_SEALED_DECK_REGIONS"

// maxRegionID is the largest id a region can carry on the wire (u16).
const maxRegionID = 0xFFFF

/*
================
ParseSealedDeckRegions

The region set a setting value names. A malformed entry is an error and
not a silent skip: a mistyped region would leave an arena's players
dropped to the ground with no hint why.
================
*/
func ParseSealedDeckRegions(value string) (map[uint16]bool, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "off") {
		return nil, nil
	}
	regions := map[uint16]bool{}
	for _, field := range strings.Split(value, ",") {
		field = strings.TrimSpace(field)
		id, err := strconv.ParseUint(field, 0, 32)
		if err != nil || id == 0 || id > maxRegionID {
			return nil, fmt.Errorf("%s: %q is not a region id", EnvSealedDeckRegions, field)
		}
		regions[uint16(id)] = true
	}
	return regions, nil
}

/*
================
SealedDeckRegionsFromEnv
================
*/
func SealedDeckRegionsFromEnv() (map[uint16]bool, error) {
	return ParseSealedDeckRegions(os.Getenv(EnvSealedDeckRegions))
}

/*
================
WaterValidator.SetSealedDeckRegions

Names the regions whose sealed decks RelocateStrandedSpawn leaves alone
(EnvSealedDeckRegions). Set once at boot, before the first entry.
================
*/
func (v *WaterValidator) SetSealedDeckRegions(regions map[uint16]bool) {
	v.sealedDeckRegions = regions
}
