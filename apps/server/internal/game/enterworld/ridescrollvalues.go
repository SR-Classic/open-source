/*
===========================================================================

ridescrollvalues.go - what a ride or transport scroll summons, in numbers (port-only, not native)

The original tooltip of a vehicle scroll shows the item's typed
description only; how fast the animal runs and how much a transport
carries is written by hand there, or not at all. With
SRO_SR_CLASSIC_RIDE_SCROLL_VALUES on, the entry blob carries
"rideScrollValues": for every scroll that summons a riding animal or a
transport, the run speed and the cargo slots of the creature it summons.
A scroll whose creature depends on the summoner's level (itemdata's level
list, summonreference.go) carries one step per level, so the client shows
the creature of the reader's own level.

The numbers are read from the reference rows the summon itself uses, after
the shard's speed and bag rules have been applied to them (mallride.go,
malltransport.go, jobtransport.go, companion.PetInventoryPages), so the
tooltip cannot disagree with the animal. Off, the default, is native: the
blob says nothing.

===========================================================================
*/

package enterworld

import (
	"math"
	"sort"
	"strconv"

	"opensro.online/server/internal/game/companion"
	"opensro.online/server/internal/game/item/wire"
)

// EnvRideScrollValues is the setting's name: "on" or "off".
const EnvRideScrollValues = "SRO_SR_CLASSIC_RIDE_SCROLL_VALUES"

// summonScrollTypeIDs is the vehicle summon scroll (collectSummonable).
var summonScrollTypeIDs = [4]int64{3, 3, 3, 2}

// The COS bands a vehicle scroll summons (characterdata TID4).
const (
	cosBandRide      = 1
	cosBandTransport = 2
)

/*
================
RideScrollStep

The creature one scroll summons from Level upwards. Level is 0 for a
scroll with one creature for everybody. Slots is 0 for a creature without
a cargo bag.
================
*/
type RideScrollStep struct {
	Level uint8  `json:"level"`
	Speed uint16 `json:"speed"`
	Slots uint8  `json:"slots"`
}

/*
================
RideScrollRow

One scroll's steps, ascending by level.
================
*/
type RideScrollRow struct {
	Item  uint32           `json:"item"`
	Steps []RideScrollStep `json:"steps"`
}

/*
================
rideScrollItem

The item side of a row, kept by the loader: the reference rows may still
be scaled by the shard's rules after the load, so the creature is read
when the table is asked for.
================
*/
type rideScrollItem struct {
	refObjID   uint32
	base       string
	thresholds []uint8
}

/*
================
RideScrollSource

The item source that knows its vehicle scrolls (TextdataItems).
================
*/
type RideScrollSource interface {
	RideScrollRows(pages companion.PetInventoryPages) []RideScrollRow
}

/*
================
collectRideScrolls

Every COS summon scroll with a creature. Whether the creature is a vehicle
is decided when the table is built. Runs inside load.
================
*/
func (t *TextdataItems) collectRideScrolls() {
	for _, item := range t.byCodename {
		if item == nil || (item.TypeIDs != summonScrollTypeIDs && !wire.IsCosSummoner(item.TypeFlags())) || item.AssociatedCharacterCodename == "" {
			continue
		}
		t.rideScrollItems = append(t.rideScrollItems, rideScrollItem{
			refObjID:   item.RefObjID,
			base:       item.AssociatedCharacterCodename,
			thresholds: item.SummonLevelThresholds,
		})
	}
	sort.Slice(t.rideScrollItems, func(i, j int) bool { return t.rideScrollItems[i].refObjID < t.rideScrollItems[j].refObjID })
}

/*
================
RideScrollRows

The table for the entry blob. A level whose creature is missing or is no
vehicle is left out, as the summon refuses it (itemuse.go); a scroll with
no step left is left out whole.
================
*/
func (t *TextdataItems) RideScrollRows(pages companion.PetInventoryPages) []RideScrollRow {
	t.once.Do(t.load)
	rows := make([]RideScrollRow, 0, len(t.rideScrollItems))
	for _, item := range t.rideScrollItems {
		var steps []RideScrollStep
		if len(item.thresholds) == 0 {
			if step, ok := t.rideScrollStep(item.base, 0, pages); ok {
				steps = append(steps, step)
			}
		}
		for _, level := range item.thresholds {
			if level == summonLevelEnd {
				continue
			}
			if step, ok := t.rideScrollStep(item.base+"_"+strconv.Itoa(int(level)), level, pages); ok {
				steps = append(steps, step)
			}
		}
		if len(steps) > 0 {
			rows = append(rows, RideScrollRow{Item: item.refObjID, Steps: steps})
		}
	}
	return rows
}

/*
================
rideScrollStep

One creature's numbers: the run speed the spawn publishes, rounded, and
the cargo bag the summon creates (itemuse.go: the authored capacity,
raised by the shard's transport pages).
================
*/
func (t *TextdataItems) rideScrollStep(codename string, level uint8, pages companion.PetInventoryPages) (RideScrollStep, bool) {
	ref := t.charactersByCodename[codename]
	if ref == nil || !ref.CanRide || ref.MaxHP == 0 {
		return RideScrollStep{}, false
	}
	band := ref.TidWord >> 11
	if band != cosBandRide && band != cosBandTransport {
		return RideScrollStep{}, false
	}
	step := RideScrollStep{Level: level, Speed: uint16(min(math.Round(float64(ref.RunSpeed)), math.MaxUint16))}
	if ref.InventoryCapacity > 0 {
		step.Slots = pages.TransportCapacity(ref.InventoryCapacity)
	}
	return step, true
}

/*
================
rideScrollValues

The entry blob's table: nil unless the shard asks for it and its item
source knows the scrolls.
================
*/
func rideScrollValues(deps *Deps) []RideScrollRow {
	if !deps.ClientComforts.RideScrollValues {
		return nil
	}
	source, ok := deps.Items.(RideScrollSource)
	if !ok {
		return nil
	}
	return source.RideScrollRows(deps.ClientComforts.TransportPages)
}
