/*
===========================================================================

christmas_regions.go - the regions the winter event leaves alone

Port-only, not native. The winter event scatters its
Snow Slaves over every open-world nest and lands its waves in the middle
of a field's nests. A shard's own content can sit in the open world too
(a full-loot PvP map of its own), and an event crowd has no business
there. SRO_CHRISTMAS_EVENT_EXCLUDED_REGIONS names the regions the event
never lands a monster in. Unset, empty or "off" names none: the event as
it was.

Only where the event's own monsters land is changed. The regions' nests,
drops, zones and rules are not read or touched.

===========================================================================
*/
package progression

import (
	"os"

	worldgeom "opensro.online/server/internal/game/world"
)

// EnvChristmasEventExcludedRegions names the regions the winter event lands
// no monster in, written as a region list (world.ParseRegionList):
// "102-119:67-79" is one map of 18 by 13 regions.
const EnvChristmasEventExcludedRegions = "SRO_CHRISTMAS_EVENT_EXCLUDED_REGIONS"

/*
================
ParseChristmasExcludedRegions

The region set a setting value names. A malformed entry is an error and
not a silent skip: a mistyped region would leave the event's crowd in a
map the operator meant to keep clear.
================
*/
func ParseChristmasExcludedRegions(value string) (map[uint16]bool, error) {
	return worldgeom.ParseRegionList(EnvChristmasEventExcludedRegions, value)
}

/*
================
ChristmasExcludedRegionsFromEnv
================
*/
func ChristmasExcludedRegionsFromEnv() (map[uint16]bool, error) {
	return ParseChristmasExcludedRegions(os.Getenv(EnvChristmasEventExcludedRegions))
}

/*
================
ChristmasEvent.WithExcludedRegions

The event with the regions it leaves alone. The set is read, never
written, after this.
================
*/
func (e ChristmasEvent) WithExcludedRegions(regions map[uint16]bool) ChristmasEvent {
	e.excludedRegions = regions
	return e
}

/*
================
ChristmasEvent.ExcludedRegions

Nil when the event lands everywhere, the default.
================
*/
func (e ChristmasEvent) ExcludedRegions() map[uint16]bool {
	return e.excludedRegions
}
