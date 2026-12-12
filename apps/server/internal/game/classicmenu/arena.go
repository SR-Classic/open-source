/*
===========================================================================

arena.go - the places of a lobby mode: its start points and capture points

Port-only, not native. A team mode that is played on a
field of the open map names its places in a third table of the lobby:

	battlegroundpointdata.txt  service, mode, kind, team, name,
	                           region, x, y, z, radius

A START row is where a team stands when the match begins and, unless a
RESPAWN row names another place, where its dead come back; a POINT row is a place a team can capture (Conquest); a
FLAG row is where the flag lies and a BASE row where a team delivers it
(Capture the Flag). The
team cell is 1 or 2 for a team's own place and 0 for a place that belongs
to nobody at the start. x, y and z are a position inside the region, y
being the height; the radius of a POINT is how far around it a player
counts as standing in it.

The table is optional: a lobby without a mode that needs places has none.
A mode whose game needs places and has too few of them fails the start
(Battleground.UsePoints).

===========================================================================
*/

package classicmenu

import (
	"fmt"
	"strconv"
	"strings"
)

// PointTableFile is the lobby's table of places in the text data directory.
const PointTableFile = "battlegroundpointdata.txt"

// pointColumns is the width of one row of the table.
const pointColumns = 10

// The bounds of the table's cells.
const (
	// MaxModePoints bounds the places of one mode.
	MaxModePoints = 16
	// MaxPointRadius bounds a capture point's radius, in world units.
	MaxPointRadius = 1000
	// regionSpan is the side of a region, in world units.
	regionSpan = 1920
	// MaxPointHeight bounds a place's height above and below zero.
	MaxPointHeight = 20000
	// MaxPointNameRunes bounds a place's name on the board.
	MaxPointNameRunes = 12
)

/*
================
PointKind

What a place is for.
================
*/
type PointKind string

const (
	// PointStart is where a team begins and returns to.
	PointStart PointKind = "START"
	// PointCapture is a place a team can capture.
	PointCapture PointKind = "POINT"
	// PointFlag is where the flag of a Capture the Flag lies, and
	// PointBase where a team delivers it.
	PointFlag PointKind = "FLAG"
	PointBase PointKind = "BASE"
	// PointRespawn is where a team's dead come back, when that is not
	// where the team starts.
	PointRespawn PointKind = "RESPAWN"
)

// FieldGame says whether a game is played on a field of the open map and
// so has places in the point table.
func FieldGame(game Game) bool {
	return game == GameConquest || game == GameTagTeam || game == GameFlagRun
}

/*
================
ArenaPoint

One place of a mode. Team is -1 for nobody, else 0 or 1 (the table writes
0 for nobody and 1 or 2 for the teams, as a player counts them).
================
*/
type ArenaPoint struct {
	Kind   PointKind
	Team   int
	Name   string
	Region uint16
	X      float64
	Y      float64
	Z      float64
	Radius int
}

/*
================
Battleground.UsePoints

Reads the table of places into the modes that own them. A row for a mode
that is not in service is ignored, as its mode's row is; a row in service
that is wrong fails the start, and so does a mode played on a field
without a start for each team, or a Conquest without a point to capture.
================
*/
func (p *Battleground) UsePoints(rows [][]string) error {
	if p == nil {
		return nil
	}
	index := make(map[int]int, len(p.modes))
	for i, mode := range p.modes {
		index[mode.ID] = i
	}
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < pointColumns {
			return shortRow(PointTableFile, cols, pointColumns)
		}
		modeID, err := cellNumber(PointTableFile, cols, 1, "mode", 1, MaxNumber)
		if err != nil {
			return err
		}
		at, known := index[modeID]
		if !known {
			continue
		}
		point, err := compilePoint(cols)
		if err != nil {
			return err
		}
		if len(p.modes[at].Points) == MaxModePoints {
			return fmt.Errorf("classicmenu: %s has more than %d places for mode %d", PointTableFile, MaxModePoints, modeID)
		}
		p.modes[at].Points = append(p.modes[at].Points, point)
	}
	for _, mode := range p.modes {
		if !FieldGame(mode.Game) {
			continue
		}
		var starts, bases, respawns [2]int
		captures, flags := 0, 0
		for _, point := range mode.Points {
			switch point.Kind {
			case PointCapture:
				captures++
			case PointFlag:
				flags++
			case PointBase:
				bases[point.Team]++
			case PointRespawn:
				respawns[point.Team]++
			case PointStart:
				starts[point.Team]++
			}
		}
		if respawns[0] > 1 || respawns[1] > 1 {
			return fmt.Errorf("classicmenu: %s: mode %d (%s) has more than one RESPAWN for a team", PointTableFile, mode.ID, mode.Title)
		}
		if mode.Game == GameFlagRun && (flags != 1 || bases[0] != 1 || bases[1] != 1) {
			return fmt.Errorf("classicmenu: %s: mode %d (%s) needs one FLAG and one BASE for each team", PointTableFile, mode.ID, mode.Title)
		}
		if starts[0] != 1 || starts[1] != 1 {
			return fmt.Errorf("classicmenu: %s: mode %d (%s) needs one START for team 1 and one for team 2",
				PointTableFile, mode.ID, mode.Title)
		}
		if mode.Game == GameConquest && captures == 0 {
			return fmt.Errorf("classicmenu: %s: mode %d (%s) needs at least one POINT", PointTableFile, mode.ID, mode.Title)
		}
	}
	return nil
}

/*
================
compilePoint

One row of the table, cell by cell.
================
*/
func compilePoint(cols []string) (ArenaPoint, error) {
	point := ArenaPoint{Kind: PointKind(strings.ToUpper(strings.TrimSpace(cols[2])))}
	switch point.Kind {
	case PointStart, PointCapture, PointFlag, PointBase, PointRespawn:
	default:
		return ArenaPoint{}, fmt.Errorf("classicmenu: %s row %q: kind %q is not %s, %s, %s, %s or %s",
			PointTableFile, strings.Join(cols, " "), cols[2], PointStart, PointRespawn, PointCapture, PointFlag, PointBase)
	}
	team, err := cellNumber(PointTableFile, cols, 3, "team", 0, 2)
	if err != nil {
		return ArenaPoint{}, err
	}
	point.Team = team - 1
	if (point.Kind == PointStart || point.Kind == PointBase || point.Kind == PointRespawn) && point.Team < 0 {
		return ArenaPoint{}, fmt.Errorf("classicmenu: %s row %q: a %s belongs to team 1 or 2", PointTableFile, strings.Join(cols, " "), point.Kind)
	}
	point.Name = strings.TrimSpace(cols[4])
	if err := cellText(PointTableFile, cols, "name", point.Name, MaxPointNameRunes); err != nil {
		return ArenaPoint{}, err
	}
	if point.Kind == PointCapture && point.Name == "" {
		return ArenaPoint{}, fmt.Errorf("classicmenu: %s row %q: a POINT needs a name", PointTableFile, strings.Join(cols, " "))
	}
	region, err := cellNumber(PointTableFile, cols, 5, "region", 1, 0xFFFF)
	if err != nil {
		return ArenaPoint{}, err
	}
	point.Region = uint16(region)
	places := [3]struct {
		name      string
		low, high float64
		into      *float64
	}{
		{"x", 0, regionSpan, &point.X}, {"y", -MaxPointHeight, MaxPointHeight, &point.Y}, {"z", 0, regionSpan, &point.Z},
	}
	for i, place := range places {
		value, err := strconv.ParseFloat(strings.TrimSpace(cols[6+i]), 64)
		if err != nil || value < place.low || value > place.high {
			return ArenaPoint{}, fmt.Errorf("classicmenu: %s row %q: %s %q is not a number from %g to %g",
				PointTableFile, strings.Join(cols, " "), place.name, cols[6+i], place.low, place.high)
		}
		*place.into = value
	}
	low := 0
	if point.Kind != PointStart && point.Kind != PointRespawn {
		low = 1
	}
	if point.Radius, err = cellNumber(PointTableFile, cols, 9, "radius", low, MaxPointRadius); err != nil {
		return ArenaPoint{}, err
	}
	return point, nil
}
