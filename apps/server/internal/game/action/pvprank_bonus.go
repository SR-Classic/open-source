/*
===========================================================================

pvprank_bonus.go - the PvP rank's match bonuses and its board in the menu

Port-only, not native (SRO_SR_CLASSIC_PVP_RANK, part
two). Beside its kills a Battleground match pays three bonuses: a win, to
every winner who stayed to the end; a delivered flag, to its carrier; and
a captured point, to everyone who stood in it. The numbers are rules of
pvprankdata.txt; a rule of 0 pays nothing. A cancelled match and a draw
have no winner.

The match says so where it books the event (teammatch.go, flagrun.go,
conquest.go), under its own lock, by leaving a note in its book; the match
tick hands the notes over with no lane held, and the rank pays them on its
next tick like a kill. A bonus is shown in the middle of the screen: it
belongs to no opponent.

The board is one more tab of the menu's rankings, after the tower's: the
first hundred characters by PvP XP with their rank, the reader's own row
marked. It is built from the rank's own records, as the tower's is.

===========================================================================
*/

package action

import (
	"fmt"
	"strconv"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/pvprank"
)

// The words of the board.
const (
	pvpRankBoardTitle = "PvP"
	pvpRankBoardOwn   = "Your place: %d of %d. %s, %d PvP XP."
	pvpRankBoardNone  = "%d ranked. Win a fight in the Battleground, the Underworld or the job suit to get on this board."
)

/*
================
pvpRankBonus

A match bonus written down for the tick: who earned it and for what (a
gain kind of package pvprank).
================
*/
type pvpRankBonus struct {
	division string
	name     string
	kind     string
}

/*
================
teamMatchBook.notePvpRankBonus

Leaves a note that name earned the bonus kind. match.mu is held.
================
*/
func (book *teamMatchBook) notePvpRankBonus(name, kind string) {
	book.rankBonuses = append(book.rankBonuses, pvpRankBonus{name: name, kind: kind})
}

/*
================
Runtime.pvpRankBonuses

Takes a match's notes over for the next tick. Called by the match tick
with no lane held.
================
*/
func (rt *Runtime) pvpRankBonuses(division string, bonuses []pvpRankBonus) {
	if rt.pvpRank == nil || len(bonuses) == 0 {
		return
	}
	rt.pvpRank.mu.Lock()
	for _, bonus := range bonuses {
		bonus.division = division
		rt.pvpRank.bonuses = append(rt.pvpRank.bonuses, bonus)
	}
	rt.pvpRank.mu.Unlock()
}

/*
================
Runtime.pvpRankSettleBonus

Pays one bonus, under its division's lock. The start level is asked as for
a kill.
================
*/
func (rt *Runtime) pvpRankSettleBonus(bonus pvpRankBonus) {
	c := rt.findCharacter(bonus.division, bonus.name)
	if c == nil || !rt.pvpRankUnlocked(c) {
		return
	}
	rules, xp := rt.pvpRank.table.Rules, int64(0)
	switch bonus.kind {
	case pvprank.GainWin:
		xp = rules.WinXP
	case pvprank.GainFlag:
		xp = rules.FlagXP
	case pvprank.GainPoint:
		xp = rules.PointXP
	}
	rt.pvpRankPay(bonus.division, c, xp, bonus.kind, 0)
}

/*
================
Runtime.pvpRankBoard

The menu's "PvP" board as one reader sees it: the first places by PvP XP,
the reader's own row marked and his place in the note. A reader below the
listed places finds his row under a break.
================
*/
func (rt *Runtime) pvpRankBoard(division string, reader *enterworld.Character, tabs []classicmenu.Tab, view int) classicmenu.Table {
	table := classicmenu.Table{
		Tabs: tabs, Tab: view,
		Columns: []classicmenu.Column{
			{Title: "#", Width: 34, Align: classicmenu.AlignRight},
			{Title: "Name", Width: 170, Align: classicmenu.AlignLeft},
			{Title: "Rank", Width: 40, Align: classicmenu.AlignRight},
			{Title: "Title", Width: 126, Align: classicmenu.AlignLeft},
			{Title: "PvP XP", Width: 90, Align: classicmenu.AlignRight},
		},
	}
	board := rt.pvpRank.records.Board(division + ":")
	if len(board) == 0 {
		table.Note = classicMenuRankingEmpty
		return table
	}
	own, key := -1, ""
	if reader != nil {
		key = pvpRankRecordKey(division, reader)
	}
	cells := func(row pvprank.Standing, tone classicmenu.Tone) []classicmenu.Cell {
		rank := rt.pvpRank.table.RankOf(row.XP)
		return []classicmenu.Cell{
			{Text: strconv.Itoa(row.Place), Tone: tone}, {Text: row.Name, Tone: tone}, {Text: strconv.Itoa(rank.Number), Tone: tone},
			{Text: rank.Name, Tone: tone}, {Text: strconv.FormatInt(row.XP, 10), Tone: tone},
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
		table.Note = fmt.Sprintf(pvpRankBoardNone, len(board))
		return table
	}
	table.Note = fmt.Sprintf(pvpRankBoardOwn, board[own].Place, len(board), rt.pvpRank.table.RankOf(board[own].XP).Name, board[own].XP)
	if own >= classicMenuRankingRows {
		breakRow := make([]classicmenu.Cell, len(table.Columns))
		breakRow[0] = classicmenu.Cell{Text: classicMenuRankingBreak}
		table.Rows = append(table.Rows, breakRow, cells(board[own], classicmenu.ToneSelf))
	}
	return table
}
