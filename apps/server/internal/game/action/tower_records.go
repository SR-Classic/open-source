/*
===========================================================================

tower_records.go - the Tower of Death's records: best floors, the board, the shard's record

Port-only, not native (the Tower of Death, tower.go). The records themselves and their file are game/tower's
(records.go). This file is where the game meets them: a passed floor is
written down the moment it is passed, and when it beats the shard's record
everyone is told who did it; a finished climb adds its kills; the lobby's
card reads the reader's best floor; and the menu's rankings get one more
board, "Tower", ordered by the best floor with the kills of all climbs
beside it.

A character is known to the records by his division and his id, so a
rename keeps his standing; the board shows the name of his last climb.

===========================================================================
*/
package action

import (
	"fmt"
	"strconv"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/tower"
	"opensro.online/server/internal/game/world/simulation"
)

// towerRecordsDir is the tower's directory inside the shard's authority
// directory: the one place every deployment keeps across releases, and the
// store's own walk skips subdirectories (the crest store lives beside it).
const towerRecordsDir = "tower"

// The words of the records.
const (
	towerRecordNotice = towerTitle + ": %s set a new record, floor %d!"
	towerBoardTitle   = "Tower"
	towerBoardOwn     = "Your place: %d of %d. Best floor %d, kills in all climbs %d."
	towerBoardNone    = "%d ranked. Climb the " + towerTitle + " to get on this board."
	towerCardBest     = "Best: Floor %d. "
)

/*
================
towerRecordKey

The name the records know a character by.
================
*/
func towerRecordKey(division string, c *enterworld.Character) string {
	return division + ":" + strconv.FormatInt(c.ID, 10)
}

/*
================
Runtime.towerFloorPassed

Writes a passed floor down, and hands it to the achievements (port-only,
achievements_deeds.go). When it beats the shard's record, the notice that
tells everyone; nil otherwise.
================
*/
func (rt *Runtime) towerFloorPassed(run *towerRun, c *enterworld.Character, floor int, now int64) []simulation.DivisionFrames {
	_, record, err := rt.tower.records.Passed(towerRecordKey(run.division, c), c.Name, floor, now)
	if err != nil {
		log.WithError(err).Warn("tower: a passed floor could not be written; it stands until the next restart")
	}
	rt.noteAchievementDeeds(run.division, c.Name, achievements.Deeds{TowerFloor: int64(floor)})
	if !record {
		return nil
	}
	log.WithFields(log.Fields{"character": c.Name, "floor": floor}).Info("tower: new record")
	return []simulation.DivisionFrames{battlegroundNotice(run.division, fmt.Sprintf(towerRecordNotice, c.Name, floor))}
}

/*
================
Runtime.towerClimbFinished

Adds a finished climb's kills to its character's standing.
================
*/
func (rt *Runtime) towerClimbFinished(run *towerRun, c *enterworld.Character) {
	if err := rt.tower.records.Finished(towerRecordKey(run.division, c), c.Name, run.program.Kills); err != nil {
		log.WithError(err).Warn("tower: a finished climb could not be written; it stands until the next restart")
	}
}

/*
================
Runtime.towerBoard

The menu's "Tower" board as one reader sees it: the first places by best
floor, each with the kills of all its climbs, the reader's own row marked,
and his place in the note. A reader below the listed places finds his row
under a break.
================
*/
func (rt *Runtime) towerBoard(division string, reader *enterworld.Character, tabs []classicmenu.Tab, view int) classicmenu.Table {
	table := classicmenu.Table{
		Tabs: tabs, Tab: view,
		Columns: []classicmenu.Column{
			{Title: "#", Width: 34, Align: classicmenu.AlignRight},
			{Title: "Name", Width: 190, Align: classicmenu.AlignLeft},
			{Title: "Floor", Width: 70, Align: classicmenu.AlignRight},
			{Title: "Kills", Width: 100, Align: classicmenu.AlignRight},
			{Title: "Climbs", Width: 66, Align: classicmenu.AlignRight},
		},
	}
	board := rt.tower.records.Board()
	if len(board) == 0 {
		table.Note = classicMenuRankingEmpty
		return table
	}
	own, key := -1, ""
	if reader != nil {
		key = towerRecordKey(division, reader)
	}
	cells := func(row tower.Ranked, tone classicmenu.Tone) []classicmenu.Cell {
		return []classicmenu.Cell{
			{Text: strconv.Itoa(row.Rank), Tone: tone}, {Text: row.Name, Tone: tone}, {Text: strconv.Itoa(row.Best), Tone: tone},
			{Text: strconv.FormatInt(row.Kills, 10), Tone: tone}, {Text: strconv.Itoa(row.Climbs), Tone: tone},
		}
	}
	for index, row := range board {
		tone := classicmenu.Tone("")
		if row.Key == key {
			own, tone = index, classicmenu.ToneSelf
		}
		if index < classicMenuRankingRows {
			table.Rows = append(table.Rows, cells(row, tone))
		}
	}
	if own < 0 {
		table.Note = fmt.Sprintf(towerBoardNone, len(board))
		return table
	}
	table.Note = fmt.Sprintf(towerBoardOwn, board[own].Rank, len(board), board[own].Best, board[own].Kills)
	if own >= classicMenuRankingRows {
		breakRow := make([]classicmenu.Cell, len(table.Columns))
		breakRow[0] = classicmenu.Cell{Text: classicMenuRankingBreak}
		table.Rows = append(table.Rows, breakRow, cells(board[own], classicmenu.ToneSelf))
	}
	return table
}
