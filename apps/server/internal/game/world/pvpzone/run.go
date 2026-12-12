/*
===========================================================================

run.go - a zone that is entered only as a timed team run (port-only, not native)

A zone of the shard may be closed to the open road and opened through one
teleport gate instead: the master of a party of a set size starts a run
there, the server puts the whole team at one of the zone's start points,
and each member has a set time to leave again. Two more tables beside the
zone tables say so (action/pvpzonerun.go applies them):

	pvpzonerundata.txt       service, zone, gate, team size, level, fee,
	                         run seconds, cooldown seconds,
	                         clock buff, cooldown buff (both optional)
	pvpzonerunpointdata.txt  service, zone, region, x, y, z

The gate is the codename of the teleportdata row a player travels to. The
team size is exact. The level is the least level of every member. The fee
is gold taken from the master. A member who is still in the zone when the
run seconds are over dies there. The cooldown runs from the moment a
member's run ends, however it ends, and keeps him from the next run.

The two buffs are skill ids of skilldata, 0 or absent for none: the icon a
member carries while his run lasts, and the one he carries while he waits
for the next (action/pvpzonerunbuff.go).

Both tables are optional: a zone without a run row is entered as any open
field is. A run needs at least one start point.

===========================================================================
*/

package pvpzone

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

// The run tables in the text data directory.
const (
	RunTableFile      = "pvpzonerundata.txt"
	RunPointTableFile = "pvpzonerunpointdata.txt"
)

// Row widths: the cells named in the file banner.
const (
	runTableColumns      = 8
	runPointTableColumns = 6
)

// Bounds of a run row's numbers: a party holds eight at most, a level is
// one byte, and a run or cooldown lasts a day at most.
const (
	maxRunTeamSize = 8
	maxRunLevel    = 255
	maxRunSeconds  = 86400
)

/*
================
Run

One zone's run row with its start points.
================
*/
type Run struct {
	// Gate is the teleportdata codename that starts the run.
	Gate string
	// TeamSize is the exact number of party members.
	TeamSize int
	// Level is the least level of every member.
	Level int
	// Fee is the gold the master pays.
	Fee uint64
	// Seconds is how long a member may stay; CooldownSeconds how long he
	// waits after his run has ended.
	Seconds         uint32
	CooldownSeconds uint32
	// ClockSkill and CooldownSkill are the buffs that show the two times;
	// 0 shows none.
	ClockSkill    uint32
	CooldownSkill uint32
	// Points are the places a team may be put at.
	Points []Point
}

/*
================
loadRuns

Reads the run tables when they exist. Called by Load after the zones.
================
*/
func (t *Table) loadRuns(dir string) error {
	runPath := filepath.Join(dir, RunTableFile)
	if !fileExists(runPath) {
		return nil
	}
	pointPath := filepath.Join(dir, RunPointTableFile)
	if _, err := os.Stat(pointPath); err != nil {
		return fmt.Errorf("pvpzone: %s is present but %s is missing: %w", RunTableFile, RunPointTableFile, err)
	}
	return t.AddRuns(enterworld.ReadTextdataFile(runPath), enterworld.ReadTextdataFile(pointPath))
}

/*
================
AddRuns

Adds the runs from decoded rows. Every run names a zone of the table and a
gate no other run uses, and has at least one start point inside its zone.
================
*/
func (t *Table) AddRuns(runRows, pointRows [][]string) error {
	if t.runs == nil {
		t.runs, t.gates = map[string]Run{}, map[string]string{}
	}
	for _, cols := range inService(runRows) {
		if len(cols) < runTableColumns {
			return fmt.Errorf("pvpzone: run row %q has %d of %d columns", strings.Join(cols, " "), len(cols), runTableColumns)
		}
		zone, gate := strings.TrimSpace(cols[1]), strings.TrimSpace(cols[2])
		if _, known := t.rules[zone]; !known {
			return fmt.Errorf("pvpzone: run row names zone %q, which %s does not hold", zone, ZoneTableFile)
		}
		if _, twice := t.runs[zone]; twice {
			return fmt.Errorf("pvpzone: zone %q has two run rows", zone)
		}
		if other, taken := t.gates[gate]; gate == "" || taken {
			return fmt.Errorf("pvpzone: zone %q: gate %q is empty or already starts the run of zone %q", zone, gate, other)
		}
		var numbers [5]uint64
		limits := [5]uint64{maxRunTeamSize, maxRunLevel, 1<<63 - 1, maxRunSeconds, maxRunSeconds}
		for i := range numbers {
			value, err := strconv.ParseUint(strings.TrimSpace(cols[3+i]), 10, 64)
			if err != nil || value > limits[i] {
				return fmt.Errorf("pvpzone: zone %q: run cell %q is not a whole number from 0 to %d", zone, cols[3+i], limits[i])
			}
			numbers[i] = value
		}
		if numbers[0] == 0 || numbers[3] == 0 {
			return fmt.Errorf("pvpzone: zone %q: a run needs a team size and a run time above 0", zone)
		}
		var buffs [2]uint32
		for i := range buffs {
			if len(cols) <= runTableColumns+i || strings.TrimSpace(cols[runTableColumns+i]) == "" {
				continue
			}
			value, err := strconv.ParseUint(strings.TrimSpace(cols[runTableColumns+i]), 10, 32)
			if err != nil {
				return fmt.Errorf("pvpzone: zone %q: buff cell %q is not a skill id", zone, cols[runTableColumns+i])
			}
			buffs[i] = uint32(value)
		}
		t.runs[zone] = Run{Gate: gate, TeamSize: int(numbers[0]), Level: int(numbers[1]), Fee: numbers[2],
			Seconds: uint32(numbers[3]), CooldownSeconds: uint32(numbers[4]), ClockSkill: buffs[0], CooldownSkill: buffs[1]}
		t.gates[gate] = zone
	}
	for _, cols := range inService(pointRows) {
		if len(cols) < runPointTableColumns {
			return fmt.Errorf("pvpzone: start point row %q has %d of %d columns", strings.Join(cols, " "), len(cols), runPointTableColumns)
		}
		zone := strings.TrimSpace(cols[1])
		run, known := t.runs[zone]
		if !known {
			return fmt.Errorf("pvpzone: start point names zone %q, which has no run row", zone)
		}
		region, err := strconv.Atoi(strings.TrimSpace(cols[2]))
		if err != nil || region < 0 || region > 0xffff || t.zones[uint16(region)] != zone {
			return fmt.Errorf("pvpzone: zone %q: start point region %q does not lie in the zone", zone, cols[2])
		}
		var at [3]float64
		for i := range at {
			value, err := strconv.ParseFloat(strings.TrimSpace(cols[3+i]), 64)
			if err != nil {
				return fmt.Errorf("pvpzone: zone %q: start point position %q is not a number", zone, cols[3+i])
			}
			at[i] = value
		}
		run.Points = append(run.Points, Point{Region: uint16(region), X: at[0], Y: at[1], Z: at[2]})
		t.runs[zone] = run
	}
	for zone, run := range t.runs {
		if len(run.Points) == 0 {
			return fmt.Errorf("pvpzone: zone %q has a run row but no start point", zone)
		}
	}
	return nil
}

/*
================
Runs

Every run row, by zone.
================
*/
func (t *Table) Runs() map[string]Run {
	if t == nil {
		return nil
	}
	runs := make(map[string]Run, len(t.runs))
	for zone, run := range t.runs {
		runs[zone] = run
	}
	return runs
}

/*
================
RunByGate

The run a teleport gate starts: its zone and its row.
================
*/
func (t *Table) RunByGate(gate string) (string, Run, bool) {
	if t == nil {
		return "", Run{}, false
	}
	zone, known := t.gates[gate]
	if !known {
		return "", Run{}, false
	}
	return zone, t.runs[zone], true
}

/*
================
Run

The zone's run row, when it has one.
================
*/
func (t *Table) Run(zone string) (Run, bool) {
	if t == nil {
		return Run{}, false
	}
	run, known := t.runs[zone]
	return run, known
}
