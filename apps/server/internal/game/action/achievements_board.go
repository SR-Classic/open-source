/*
===========================================================================

achievements_board.go - the achievement points board in the menu's rankings

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
Achievement points only rank: a shard that runs the achievements has the
tab "Achievements" after the menu's other boards (classicmenu_rankings.go):
the first fifty characters by points, a tie broken by the earlier last
completion, the reader's own row marked and his place in the note, as the
Tower's and the PvP rank's boards do.

The board (game/achievements/board.go) is built from every stored
character's finished goals when the shard starts (BuildAchievementsBoard,
wired in sro-gameworld) or, at the latest, when a division first needs
it, and each payment of a finished goal sets the character's points
again. Every build and update holds the division's lock, so a build never
writes an older standing over a newer one.

===========================================================================
*/

package action

import (
	"fmt"
	"strconv"

	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
)

// achievementsBoardRows is how many places the board lists (owner: the
// top fifty).
const achievementsBoardRows = 50

// The words of the board.
const (
	achievementsBoardTitle = "Achievements"
	achievementsBoardOwn   = "Your place: %d of %d. %d achievement points."
	achievementsBoardNone  = "%d ranked. Finish an achievement to get on this board."
)

// The widths of the board's columns. With the client's gap between two
// columns (8) they make the same width as the Tower's and the PvP rank's
// five columns, so the tab row stays where it is when a player switches
// tabs.
const (
	achievementsBoardPlaceWidth  = 34
	achievementsBoardNameWidth   = 190
	achievementsBoardPointsWidth = 252
)

/*
================
Runtime.BuildAchievementsBoard

Builds the points board of a division from its stored characters, once.
Called at startup; a division the startup did not name is built when it
first needs its board.
================
*/
func (rt *Runtime) BuildAchievementsBoard(division string) {
	if rt.achievements == nil {
		return
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	rt.achievementsBoardLocked(division)
}

/*
================
Runtime.achievementsBoardLocked

The board, the division's standings built first when they are not yet.
The caller holds the division's lock.
================
*/
func (rt *Runtime) achievementsBoardLocked(division string) *achievements.Board {
	state := rt.achievements
	state.mu.Lock()
	if state.board == nil {
		state.board = achievements.NewBoard()
	}
	board, built := state.board, state.built[division]
	state.mu.Unlock()
	if built {
		return board
	}
	// The division list takes the store's read lock itself, so it is taken
	// before the read door (monsterRewardRoster).
	characters := rt.deps.CharactersForDivision(division)
	rt.deps.Read(division, func() {
		for _, c := range characters {
			if c == nil || c.DeletePending {
				continue
			}
			points, lastMs := state.table.Points(c)
			board.Set(achievementsKey(division, c), c.Name, points, lastMs)
		}
	})
	state.mu.Lock()
	if state.built == nil {
		state.built = map[string]bool{}
	}
	state.built[division] = true
	state.mu.Unlock()
	return board
}

/*
================
Runtime.updateAchievementsBoard

c's points now, after a payment. The caller holds the division's lock.
================
*/
func (rt *Runtime) updateAchievementsBoard(division string, c *enterworld.Character) {
	board := rt.achievementsBoardLocked(division)
	points, lastMs := rt.achievements.table.Points(c)
	board.Set(achievementsKey(division, c), c.Name, points, lastMs)
}

/*
================
Runtime.achievementsBoard

The menu's "Achievements" board as one reader sees it: the first places
by points, the reader's own row marked and his place in the note. A reader
below the listed places finds his row under a break.
================
*/
func (rt *Runtime) achievementsBoard(division string, reader *enterworld.Character, tabs []classicmenu.Tab, view int) classicmenu.Table {
	table := classicmenu.Table{
		Tabs: tabs, Tab: view,
		Columns: []classicmenu.Column{
			{Title: "#", Width: achievementsBoardPlaceWidth, Align: classicmenu.AlignRight},
			{Title: "Name", Width: achievementsBoardNameWidth, Align: classicmenu.AlignLeft},
			{Title: "Points", Width: achievementsBoardPointsWidth, Align: classicmenu.AlignRight},
		},
	}
	state := rt.achievements
	state.mu.Lock()
	built := state.built[division]
	state.mu.Unlock()
	if !built {
		rt.BuildAchievementsBoard(division)
	}
	state.mu.Lock()
	board := state.board
	state.mu.Unlock()
	standings := board.Standings(division + ":")
	if len(standings) == 0 {
		table.Note = classicMenuRankingEmpty
		return table
	}
	own, key := -1, ""
	if reader != nil {
		key = achievementsKey(division, reader)
	}
	cells := func(row achievements.Standing, tone classicmenu.Tone) []classicmenu.Cell {
		return []classicmenu.Cell{
			{Text: strconv.Itoa(row.Place), Tone: tone}, {Text: row.Name, Tone: tone}, {Text: strconv.Itoa(row.Points), Tone: tone},
		}
	}
	for index, row := range standings {
		tone := classicmenu.Tone("")
		if row.Key == key {
			own, tone = index, classicmenu.ToneSelf
		}
		if index < achievementsBoardRows {
			table.Rows = append(table.Rows, cells(row, tone))
		}
	}
	if own < 0 {
		table.Note = fmt.Sprintf(achievementsBoardNone, len(standings))
		return table
	}
	table.Note = fmt.Sprintf(achievementsBoardOwn, standings[own].Place, len(standings), standings[own].Points)
	if own >= achievementsBoardRows {
		breakRow := make([]classicmenu.Cell, len(table.Columns))
		breakRow[0] = classicmenu.Cell{Text: classicMenuRankingBreak}
		table.Rows = append(table.Rows, breakRow, cells(standings[own], classicmenu.ToneSelf))
	}
	return table
}
