/*
===========================================================================

route.go - where a caravan is: the legs' waypoints and the route's clock

Port-only, not native. A stretch is a fixed chain of waypoints between
two places of the road: a town, a dock, a tunnel gate. A route between
two towns names the stretches it takes, so it can pass a town in between
by, and a pair of towns can have several routes. A route strings its
stretches into
hops with a start and an end time, so a caravan's place is plain
arithmetic on the time it has been walking: nothing has to stand in the
world for it to make its way.

A ferry hop crosses water the caravan cannot walk: it takes its written
time, and the caravan is nowhere to be met while it lasts.

===========================================================================
*/

package empire

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/world"
	"opensro.online/server/internal/game/world/simulation"
)

// The kinds of waypoint of RouteTableFile.
const (
	pointWalk  = "WALK"
	pointFerry = "FERRY"
)

// routeColumns are the columns read of a waypoint row: service, stretch,
// sequence, kind, region, x, y, z, seconds.
const routeColumns = 9

// maxFerrySeconds bounds a ferry hop's time.
const maxFerrySeconds = 3600

// millisecond converts the tables' seconds to the clock's unit.
const millisecond = 1000

// joinUnits is how far apart the end of one stretch and the start of the
// next may lie and still count as one place.
const joinUnits = 60

/*
================
Point

A place on the road: a region, the place inside it and its height.
================
*/
type Point struct {
	world.RegionXZ
	Y float64
}

/*
================
hop

One step of a road, from A to B. FerryMs is zero for a walked hop.
================
*/
type hop struct {
	a, b    Point
	ferryMs int64
}

/*
================
road

One route between two towns, in road order from the town named first in
the table: its hops, what the window calls it and the share of a load's
profit it pays.
================
*/
type road struct {
	hops   []hop
	name   string
	weight int
}

/*
================
roadDef

A route as its ROUTE row names it, before its stretches are joined.
================
*/
type roadDef struct {
	name      string
	weight    int
	stretches []string
}

/*
================
waypoint

One row of the route table before the stretches are built.
================
*/
type waypoint struct {
	sequence int
	point    Point
	ferryMs  int64
}

/*
================
compileStretches

The waypoints of every stretch, by its name, in sequence order. A ferry
row is the far bank: the hop that reaches it is the crossing.
================
*/
func compileStretches(rows [][]string) (map[string][]waypoint, error) {
	chains := map[string][]waypoint{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		row := strings.Join(cols, " ")
		if len(cols) < routeColumns {
			return nil, fmt.Errorf("empire: %s row %q has %d of %d columns", RouteTableFile, row, len(cols), routeColumns)
		}
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		point, err := compileWaypoint(cols)
		if err != nil {
			return nil, fmt.Errorf("empire: %s row %q: %w", RouteTableFile, row, err)
		}
		key := strings.ToUpper(cols[1])
		if key == "" {
			return nil, fmt.Errorf("empire: %s row %q names no stretch", RouteTableFile, row)
		}
		for _, other := range chains[key] {
			if other.sequence == point.sequence {
				return nil, fmt.Errorf("empire: %s row %q: sequence %d is used twice on this stretch", RouteTableFile, row, point.sequence)
			}
		}
		chains[key] = append(chains[key], point)
	}
	for key, points := range chains {
		sort.Slice(points, func(i, j int) bool { return points[i].sequence < points[j].sequence })
		if points[0].ferryMs != 0 {
			return nil, fmt.Errorf("empire: %s: the stretch %s starts with a ferry", RouteTableFile, key)
		}
		if len(points) < 2 {
			return nil, fmt.Errorf("empire: %s: the stretch %s has fewer than two waypoints", RouteTableFile, key)
		}
	}
	return chains, nil
}

/*
================
compileWaypoint
================
*/
func compileWaypoint(cols []string) (waypoint, error) {
	sequence, err := strconv.Atoi(cols[2])
	if err != nil || sequence < 0 {
		return waypoint{}, fmt.Errorf("%q is not a sequence number", cols[2])
	}
	region, err := strconv.ParseUint(cols[4], 10, 16)
	if err != nil || !simulation.FeaturesAt(uint16(region)).EmpireCaravans {
		return waypoint{}, fmt.Errorf("%q is not an outdoor region", cols[4])
	}
	var place [3]float64
	for i := range place {
		value, err := strconv.ParseFloat(cols[5+i], 64)
		if err != nil || value != value || value < -world.OutdoorRegionSize || value > 2*world.OutdoorRegionSize {
			return waypoint{}, fmt.Errorf("%q is not a place inside a region", cols[5+i])
		}
		place[i] = value
	}
	point := waypoint{sequence: sequence, point: Point{
		RegionXZ: world.NormalizeOutdoor(world.RegionXZ{RegionID: uint16(region), X: place[0], Z: place[2]}), Y: place[1],
	}}
	switch strings.ToUpper(cols[3]) {
	case pointWalk:
	case pointFerry:
		seconds, err := strconv.ParseFloat(cols[8], 64)
		if err != nil || !(seconds >= 1 && seconds <= maxFerrySeconds) {
			return waypoint{}, fmt.Errorf("%q is not a crossing time from 1 to %d seconds", cols[8], maxFerrySeconds)
		}
		point.ferryMs = int64(seconds * millisecond)
	default:
		return waypoint{}, fmt.Errorf("%q is not %s or %s", cols[3], pointWalk, pointFerry)
	}
	return point, nil
}

/*
================
newRoad

Joins a route's stretches into its hops. Every stretch must be known and
start where the one before it ended.
================
*/
func newRoad(def roadDef, chains map[string][]waypoint) (road, error) {
	built := road{name: def.name, weight: def.weight}
	var last Point
	for number, name := range def.stretches {
		points := chains[name]
		if len(points) == 0 {
			return road{}, fmt.Errorf("the stretch %s has no waypoints in %s", name, RouteTableFile)
		}
		if number > 0 {
			if apart := world.Distance(last.RegionXZ, points[0].point.RegionXZ); apart > joinUnits {
				return road{}, fmt.Errorf("the stretch %s starts %.0f units from where %s ends", name, apart, def.stretches[number-1])
			}
		}
		for i := 1; i < len(points); i++ {
			built.hops = append(built.hops, hop{a: points[i-1].point, b: points[i].point, ferryMs: points[i].ferryMs})
		}
		last = points[len(points)-1].point
	}
	return built, nil
}

/*
================
Table.Variants

How many routes lead from one town to the other. Zero for unknown towns
and for one town named twice.
================
*/
func (t *Table) Variants(from, to int) int {
	return len(t.roads[pairOf(from, to)])
}

// pairOf is two towns in table order: the key a pair's routes are kept
// under, whichever way a caravan travels.
func pairOf(from, to int) [2]int {
	if from > to {
		return [2]int{to, from}
	}
	return [2]int{from, to}
}

/*
================
Table.roadOf

That route between two towns, as written from the town the table names
first.
================
*/
func (t *Table) roadOf(from, to, variant int) (road, bool) {
	roads := t.roads[pairOf(from, to)]
	if from == to || variant < 1 || variant > len(roads) {
		return road{}, false
	}
	return roads[variant-1], true
}

/*
================
Table.RouteName

What the window calls that route.
================
*/
func (t *Table) RouteName(from, to, variant int) string {
	taken, _ := t.roadOf(from, to, variant)
	return taken.name
}

/*
================
Table.Route

That route between two towns for a walker of that speed, in world units
per second. False for unknown towns, one town named twice, an unknown
route or no speed.
================
*/
func (t *Table) Route(from, to, variant int, speed float64) (Route, bool) {
	taken, ok := t.roadOf(from, to, variant)
	if !ok || !(speed > 0) {
		return Route{}, false
	}
	hops := append([]hop(nil), taken.hops...)
	if from > to {
		for i, j := 0, len(hops)-1; i < j; i, j = i+1, j-1 {
			hops[i], hops[j] = hops[j], hops[i]
		}
		for i := range hops {
			hops[i].a, hops[i].b = hops[i].b, hops[i].a
		}
	}
	route := Route{Steps: make([]Step, 0, len(hops))}
	clock := int64(0)
	for _, hop := range hops {
		took := hop.ferryMs
		if took == 0 {
			took = int64(world.Distance(hop.a.RegionXZ, hop.b.RegionXZ) / speed * millisecond)
		}
		if took < 1 {
			took = 1
		}
		route.Steps = append(route.Steps, Step{From: hop.a, To: hop.b, StartMs: clock, EndMs: clock + took, Ferry: hop.ferryMs != 0})
		clock += took
	}
	return route, true
}

/*
================
Step

One hop of a route with its times, in milliseconds since the caravan
left. Ferry hops are crossed without a body.
================
*/
type Step struct {
	From, To Point
	StartMs  int64
	EndMs    int64
	Ferry    bool
}

/*
================
Route

A caravan's whole way at one speed.
================
*/
type Route struct {
	Steps []Step
}

/*
================
Route.Path

The route's places in travel order, for a drawing of it.
================
*/
func (r Route) Path() []Point {
	if len(r.Steps) == 0 {
		return nil
	}
	path := []Point{r.Steps[0].From}
	for _, step := range r.Steps {
		path = append(path, step.To)
	}
	return path
}

/*
================
Route.DurationMs
================
*/
func (r Route) DurationMs() int64 {
	if len(r.Steps) == 0 {
		return 0
	}
	return r.Steps[len(r.Steps)-1].EndMs
}

/*
================
Route.StepAt

The hop a caravan is on after that many milliseconds, and false once it
has arrived.
================
*/
func (r Route) StepAt(elapsedMs int64) (int, bool) {
	if elapsedMs < 0 {
		elapsedMs = 0
	}
	index := sort.Search(len(r.Steps), func(i int) bool { return r.Steps[i].EndMs > elapsedMs })
	return index, index < len(r.Steps)
}

/*
================
Route.At

Where the caravan is after that many milliseconds. On a ferry it is on
neither bank: aboard answers true and the place is the bank it left.
================
*/
func (r Route) At(elapsedMs int64) (place Point, aboard bool) {
	index, walking := r.StepAt(elapsedMs)
	if !walking {
		return r.Steps[len(r.Steps)-1].To, false
	}
	step := r.Steps[index]
	if step.Ferry {
		return step.From, true
	}
	if elapsedMs < step.StartMs {
		elapsedMs = step.StartMs
	}
	share := float64(elapsedMs-step.StartMs) / float64(step.EndMs-step.StartMs)
	return Point{
		RegionXZ: world.Interpolate(step.From.RegionXZ, step.To.RegionXZ, share),
		Y:        step.From.Y + (step.To.Y-step.From.Y)*share,
	}, false
}

/*
================
Route.ElapsedAt

The time on the route's clock at which a caravan on that hop stands at
that place: how far the place is along the hop, as a share of its time.
A body that fell behind (a hit held it, a wall stopped it) sets its
caravan's clock back with this.
================
*/
func (r Route) ElapsedAt(index int, place world.RegionXZ) int64 {
	step := r.Steps[index]
	length := world.Distance(step.From.RegionXZ, step.To.RegionXZ)
	if step.Ferry || !(length > 0) {
		return step.StartMs
	}
	left := world.Distance(place, step.To.RegionXZ)
	share := 1 - left/length
	if share < 0 {
		share = 0
	}
	if share > 1 {
		share = 1
	}
	return step.StartMs + int64(share*float64(step.EndMs-step.StartMs))
}
