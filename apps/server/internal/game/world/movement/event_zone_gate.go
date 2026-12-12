/*
===========================================================================

event_zone_gate.go - the event-zone doorway rule on placed object cells

A gate mesh's own nav cells carry one generic event name ("event" /
"EVENT"): natively the object's placement in navmesh\objectstring.ifo gives
that name its zone codename, so the cell walker's event callback can find
the zone's state: the v1.188 server's nav loader collapses the generic
name, binds it to the placement's codename, and routes each change of
event area to the registered callback
(../research/findings/event-zone-gate-blocking-v1188.md). The port's structure-zones projection keeps
those placements (world-authority/structure-zones.json); this file matches
a decoded nav placement to one and answers whether the doorway may be
crossed, from the rule the action lane injects.

The callback's decision is not here: the movement package must
not import game state, so the action lane installs a simulation.GateRule on
the runtime. The zero rule passes every crossing, the package's fail-open
posture for missing data.

===========================================================================
*/
package movement

import (
	"encoding/json"
	"math"
	"os"
	"strings"

	"opensro.online/server/internal/game/world/simulation"
)

const (
	// structureZoneMatchTolerance is how close a nav placement and an
	// objectstring row must stand to be the same object. The two rows are
	// authored from the same coordinates, so shipped matches are exact;
	// the tolerance absorbs the float32 round trip the projections take
	// (port choice, recorded in the PR).
	structureZoneMatchTolerance = 0.05
	// genericEventName is the event-name list entry natively replaced by
	// the placement's zone codename (the server's loader tests both
	// "event" and "EVENT").
	genericEventName = "EVENT"
	// cellEventEntering / cellEventLeaving are the two direction bits of a
	// cell's extra byte: 0x40 permits the entering event, 0x80 the leaving
	// one (the server's event router shifts out the two high bits; the client's
	// navigationEventDirection mirrors the same two bits).
	cellEventEntering byte = 0x40
	cellEventLeaving  byte = 0x80
	// structureZonePrefix opens every structure zone's codename, and
	// structureZoneTurnMark opens the turn suffix a named doorway cell adds
	// to it (namedEventZone).
	structureZonePrefix   = "STRUCTURE_POS_"
	structureZoneTurnMark = "_R"
	// unplacedZoneRegion is the region word of an objectstring row that
	// names no map object (object id 0xFFFFxxxx, the later fortresses' rows).
	unplacedZoneRegion = 0xFFFF
)

/*
================
structureZones

The objectstring placements the server bundle publishes, loaded once.
================
*/
type structureZones struct {
	zones []structureZoneBinding
	// unplaced holds the zones whose objectstring row names no map object
	// (unplacedZoneRegion): only a doorway cell's own name binds those.
	unplaced map[string]bool
}

/*
================
structureZoneBinding

One objectstring row: the zone codename and the placement it names. The
object id packs the region over the row's local object id, exactly as the
file's first column does.
================
*/
type structureZoneBinding struct {
	name     string
	objectID uint32
	regionID uint16
	x, z     float64
}

/*
================
loadStructureZones

The bundle's world-authority/structure-zones.json, or nil when the file is
absent or malformed (fail open: no placement binds to a zone, so no gate
blocks). The read runs once per validator; the file is build output beside
the movement root, not a data-driven path, so it reads through os directly.
================
*/
func (v *WaterValidator) loadStructureZones() *structureZones {
	v.structureZonesOnce.Do(func() {
		if v.structureZonesFile == "" {
			return
		}
		read := v.structureZonesRead
		if read == nil {
			read = os.ReadFile
		}
		raw, err := read(v.structureZonesFile)
		if err != nil {
			return
		}
		var file struct {
			Format string                   `json:"format"`
			Zones  []structureZonePlacement `json:"zones"`
		}
		if err := json.Unmarshal(raw, &file); err != nil || file.Format != "sro-server-structure-zones" {
			return
		}
		zones := &structureZones{zones: make([]structureZoneBinding, 0, len(file.Zones)), unplaced: map[string]bool{}}
		for _, zone := range file.Zones {
			if zone.ObjectID>>16 == unplacedZoneRegion {
				zones.unplaced[strings.ToUpper(strings.TrimSpace(zone.Name))] = true
			}
			zones.zones = append(zones.zones, structureZoneBinding{
				name:     strings.ToUpper(strings.TrimSpace(zone.Name)),
				objectID: zone.ObjectID,
				regionID: zone.RegionID,
				x:        zone.X,
				z:        zone.Z,
			})
		}
		v.structureZones = zones
	})
	return v.structureZones
}

/*
================
structureZonePlacement

The published structure-zones.json row fields the binding reads.
================
*/
type structureZonePlacement struct {
	Name     string  `json:"name"`
	ObjectID uint32  `json:"objectId"`
	RegionID uint16  `json:"regionId"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
}

/*
================
zoneForPlacement

The zone codename of the objectstring placement this nav placement is, or
"". A placement names at most one zone (the object id and the position
agree); when several rows sit within the tolerance, an exact object id
wins over the nearest position.
================
*/
func (z *structureZones) zoneForPlacement(placement objectNavPlacement, seedRegionID uint16) string {
	if z == nil {
		return ""
	}
	objectID := uint32(placement.regionID)<<16 | uint32(placement.localUID)
	// The placement's position is in its bundle's seed frame; the
	// objectstring row is in its own region's frame.
	best, bestDistance := "", math.Inf(1)
	for i := range z.zones {
		zone := &z.zones[i]
		offsetX := float64(simulation.SectorX(zone.regionID)-simulation.SectorX(seedRegionID)) * simulation.NativeRegionSize
		offsetZ := float64(simulation.SectorY(zone.regionID)-simulation.SectorY(seedRegionID)) * simulation.NativeRegionSize
		dx, dz := math.Abs(zone.x+offsetX-placement.x), math.Abs(zone.z+offsetZ-placement.z)
		if dx > structureZoneMatchTolerance || dz > structureZoneMatchTolerance {
			continue
		}
		if zone.objectID == objectID {
			return zone.name
		}
		if distance := dx + dz; distance < bestDistance {
			best, bestDistance = zone.name, distance
		}
	}
	return best
}

/*
================
meshEventZone

The event zone a mesh cell's event index names for this placement: with a
bound structure zone, a generic "event"/"EVENT" takes that zone's
codename. Every other name (the walk-in triggers such as
GATE_DUNGEON_DH_IN) is not this rule's and answers "".
================
*/
func meshEventZone(mesh *objectNavMesh, index int8, placementZone string) string {
	if index < 0 || int(index) >= len(mesh.eventNames) {
		return ""
	}
	if strings.ToUpper(mesh.eventNames[index]) == genericEventName {
		return placementZone
	}
	if int(index) < len(mesh.namedZones) {
		return mesh.namedZones[index]
	}
	return ""
}

/*
================
namedEventZone

The structure zone an event name names by itself, or "". The fortress
buildings of the later clients (Hotan's and Constantinople's walls) carry
their zones' own codenames on the doorway cells, with the cell's turn as a
suffix (structure_pos_ht_gate_01_r90), where Jangan's gate site carries
the generic name and is bound through its objectstring placement; their
objectstring rows name no map object (object id 0xFFFFxxxx), so the name
is the only binding there is.

INFERENCE: no server binary of those clients is at hand. The name is read
as the zone the way the bound generic name is, and the doorway rule decides
it only when the zone's type is its to decide. A zone a map object places
(Jangan's) keeps its placement as its one binding (namedZonesOf).
================
*/
func namedEventZone(name string) string {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if !strings.HasPrefix(upper, structureZonePrefix) {
		return ""
	}
	cut := strings.LastIndex(upper, structureZoneTurnMark)
	if cut < 0 || cut+len(structureZoneTurnMark) == len(upper) {
		return ""
	}
	for _, digit := range upper[cut+len(structureZoneTurnMark):] {
		if digit < '0' || digit > '9' {
			return ""
		}
	}
	return upper[:cut]
}

/*
================
namedZonesOf

Per event name, the unplaced structure zone it names, or nil when no name
of the list names one.
================
*/
func (z *structureZones) namedZonesOf(eventNames []string) []string {
	if z == nil || len(z.unplaced) == 0 {
		return nil
	}
	var named []string
	for index, name := range eventNames {
		zone := namedEventZone(name)
		if zone == "" || !z.unplaced[zone] {
			continue
		}
		if named == nil {
			named = make([]string, len(eventNames))
		}
		named[index] = zone
	}
	return named
}

/*
================
meshAsksGate

Whether a mesh's cells can name a zone at all: through a bound placement or
by their own names.
================
*/
func meshAsksGate(mesh *objectNavMesh, placementZone string) bool {
	return mesh.cellEvents != nil && (placementZone != "" || mesh.namedZones != nil)
}

/*
================
cellEventByte

The raw extra byte a cell carried in the nav payload (0 when it is not an
event cell). The bits gate the two directions; cellEvents keeps only the
name index.
================
*/
func cellEventByte(mesh *objectNavMesh, cell int) byte {
	if cell < 0 || cell >= len(mesh.cellEventBytes) {
		return 0
	}
	return mesh.cellEventBytes[cell]
}

/*
================
eventEdgeDecision

What the gate rule says about crossing one edge of a mesh whose cells
carry event zones, approached from the given side: blocked and known.
known false means the edge is not a gate boundary, or the zone's type is
not this port's to decide, and the ordinary wall rules stand.

An internal edge bounds a zone when its two cells name different event
indices; an outline edge bounds the zone of its own cell. The direction
bits and the crossing side choose entering or leaving: crossing onto the
event side is entering (0x40), off it leaving (0x80).
================
*/
func eventEdgeDecision(mesh *objectNavMesh, edges *objectNavEdges, edge int, outline, fromSrcSide bool, placementZone string, gate simulation.GateRule) (blocked, known bool) {
	if !gate.Enabled() || mesh.cellEvents == nil || len(mesh.cellEventBytes) == 0 {
		return false, false
	}
	srcCell := int(edges.srcCell[edge])
	if srcCell < 0 || srcCell >= mesh.cellCount() {
		return false, false
	}
	if outline {
		zone := meshEventZone(mesh, mesh.cellEvents[srcCell], placementZone)
		if zone == "" {
			return false, false
		}
		// The cell's side is the outline's inside; approach from there
		// leaves, approach from outside enters.
		entering := !fromSrcSide
		bit := cellEventLeaving
		if entering {
			bit = cellEventEntering
		}
		if cellEventByte(mesh, srcCell)&bit == 0 {
			return false, false
		}
		return gate.Answer(zone, entering)
	}
	dstCell := int(edges.dstCell[edge])
	if dstCell < 0 || dstCell >= mesh.cellCount() {
		return false, false
	}
	// The edge's stored src/dst are its own endpoints, not the walker's
	// direction: the chord approaches from one side, so that side's cell is
	// the source and the other the destination.
	sourceCell, destCell := srcCell, dstCell
	if !fromSrcSide {
		sourceCell, destCell = dstCell, srcCell
	}
	sourceZone := meshEventZone(mesh, mesh.cellEvents[sourceCell], placementZone)
	destZone := meshEventZone(mesh, mesh.cellEvents[destCell], placementZone)
	if sourceZone == destZone {
		// Within one event area: the native walker skips an index that
		// does not change.
		return false, false
	}
	// Crossing onto the event side is the entering event; crossing off it
	// is the leaving one. When both sides are events the destination's
	// entering event is the one the native adjacent-cell test fires.
	if destZone != "" && cellEventByte(mesh, destCell)&cellEventEntering != 0 {
		return gate.Answer(destZone, true)
	}
	if sourceZone != "" && cellEventByte(mesh, sourceCell)&cellEventLeaving != 0 {
		return gate.Answer(sourceZone, false)
	}
	return false, false
}

/*
================
gateMoverOf

The mover token a character-driven clip presents to the gate rule. An
unnamed clip (a route probe with no actor) presents no mover, and the rule
answers for that world alone.
================
*/
func gateMoverOf(characterName string) simulation.GateMover {
	if characterName == "" {
		return simulation.GateMover{}
	}
	// The ground walk seam passes the world-store key, not a bare name.
	if _, name, found := strings.Cut(characterName, ":"); found {
		return simulation.GateMover{Character: name}
	}
	return simulation.GateMover{Character: characterName}
}

/*
================
Runtime.gateFor

The doorway rule bound to the mover a clip names. A copy of the shard's
installed rule with the mover replaced: no closure is built per step.
================
*/
func (rt *Runtime) gateFor(characterName string) simulation.GateRule {
	rule := rt.GateRule
	if !rule.Enabled() {
		return simulation.GateRule{}
	}
	rule.Mover = gateMoverOf(characterName)
	return rule
}

/*
================
Runtime.ZoneContact

How far from `to` a straight walk from `from` is stopped by the named
event zone's doorway, or 0 when that zone does not stop it (the walk
arrives, another wall stops it first, or no applied clip is installed).
The action lane measures a fortress structure's footing with it: the zone
is asked as shut whatever its structure's state, and no other zone is
decided, so every other edge keeps its ordinary wall rules.
================
*/
func (rt *Runtime) ZoneContact(from simulation.Spawn, fromOwner simulation.NavOwner, to simulation.Spawn, zone string) float64 {
	clip := rt.ClientClip
	if clip == nil || clip.Mode != ClipApply {
		return 0
	}
	gated, ok := clip.Validator.(gateClipValidator)
	if !ok {
		return 0
	}
	from, to = simulation.NormalizeSpawnFrame(from), simulation.NormalizeSpawnFrame(to)
	stopped := false
	rule := simulation.GateRule{
		Blocks: func(_ simulation.GateMover, asked string, entering bool) (bool, bool) {
			if asked != zone {
				return false, false
			}
			if entering {
				stopped = true
			}
			return entering, true
		},
		Knows: func(asked string) bool { return asked == zone },
	}
	report := gated.ClipMovementPathFromGated(from, fromOwner, to, rule)
	if !stopped || report.Outcome != ClipBlocked {
		return 0
	}
	dx := report.Rest.X + float64(simulation.SectorX(report.Rest.RegionID)-simulation.SectorX(to.RegionID))*1920 - to.X
	dz := report.Rest.Z + float64(simulation.SectorY(report.Rest.RegionID)-simulation.SectorY(to.RegionID))*1920 - to.Z
	return math.Hypot(dx, dz)
}
