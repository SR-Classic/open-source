/*
===========================================================================

arena_test.go - the lobby's table of places

===========================================================================
*/
package classicmenu

import (
	"strings"
	"testing"
)

// A Conquest mode and a deathmatch beside it.
const arenaTestModes = "1|30|1|10|Conquest|icon/a.ddj|CONQUEST|2|32|60|120|60|140|ANY;1|20|1|20|Team Deathmatch|icon/a.ddj|TDM|2|16|60|120|60|140|ANY"

// Its places: a start for each team, a free point and one team 2 owns.
const arenaTestPoints = "1|30|START|1||31447|1841|1210|1213|0;1|30|START|2||31447|1044|1154.5|25|0;" +
	"1|30|POINT|0|Mid|31447|1845|1199|65|150;1|30|POINT|2|Blue|31447|1084|1197|150|100"

func arenaTestLobby(t *testing.T) *Battleground {
	t.Helper()
	lobby, err := CompileBattleground(rows("1|1|10|Battleground"), rows(arenaTestModes))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	return lobby
}

/*
================
TestUsePointsReadsAModesPlaces

The places go to the mode that owns them: the table's team 1 and 2 are
the teams 0 and 1, its 0 is nobody; a row of another mode and a row that
is switched off are not this mode's.
================
*/
func TestUsePointsReadsAModesPlaces(t *testing.T) {
	lobby := arenaTestLobby(t)
	extra := ";0|30|POINT|0|Off|31447|1|1|1|50;1|99|POINT|0|Other|31447|1|1|1|50"
	if err := lobby.UsePoints(rows(arenaTestPoints + extra)); err != nil {
		t.Fatalf("UsePoints: %v", err)
	}
	modes := lobby.Modes(1)
	points := modes[0].Points
	if len(points) != 4 || len(modes[1].Points) != 0 {
		t.Fatalf("the Conquest has %d places and the deathmatch %d", len(points), len(modes[1].Points))
	}
	if points[0].Kind != PointStart || points[0].Team != 0 || points[1].Team != 1 || points[1].Y != 1154.5 ||
		points[2].Kind != PointCapture || points[2].Team != -1 || points[2].Name != "Mid" || points[2].Radius != 150 ||
		points[2].Region != 31447 || points[3].Team != 1 {
		t.Errorf("the places read as %+v", points)
	}
}

/*
================
TestUsePointsRefusesBrokenTables

A Conquest without its starts or without a point, and every wrong cell,
fail the start with the table's name.
================
*/
func TestUsePointsRefusesBrokenTables(t *testing.T) {
	bad := map[string]string{
		"no table at all":        "",
		"one start only":         "1|30|START|1||31447|1|1|1|0;1|30|POINT|0|Mid|31447|1|1|1|50",
		"two starts of one team": "1|30|START|1||31447|1|1|1|0;1|30|START|1||31447|2|1|2|0;1|30|START|2||31447|1|1|1|0;1|30|POINT|0|Mid|31447|1|1|1|50",
		"no point":               "1|30|START|1||31447|1|1|1|0;1|30|START|2||31447|1|1|1|0",
		"a start of nobody":      arenaTestPoints + ";1|30|START|0||31447|1|1|1|0",
		"an unknown kind":        arenaTestPoints + ";1|30|GATE|0|Mid|31447|1|1|1|50",
		"a point without a name": arenaTestPoints + ";1|30|POINT|0||31447|1|1|1|50",
		"a point without radius": arenaTestPoints + ";1|30|POINT|0|Mid|31447|1|1|1|0",
		"x outside the region":   arenaTestPoints + ";1|30|POINT|0|Mid|31447|1921|1|1|50",
		"a height that is text":  arenaTestPoints + ";1|30|POINT|0|Mid|31447|1|top|1|50",
		"a short row":            arenaTestPoints + ";1|30|POINT|0|Mid|31447|1|1|1",
		"team three":             arenaTestPoints + ";1|30|POINT|3|Mid|31447|1|1|1|50",
	}
	for name, table := range bad {
		lobby := arenaTestLobby(t)
		var pointRows [][]string
		if table != "" {
			pointRows = rows(table)
		}
		if err := lobby.UsePoints(pointRows); err == nil || !strings.Contains(err.Error(), PointTableFile) {
			t.Errorf("%s: accepted, or refused without the table's name: %v", name, err)
		}
	}
}
