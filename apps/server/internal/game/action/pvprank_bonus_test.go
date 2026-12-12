/*
===========================================================================

pvprank_bonus_test.go - the PvP rank's match bonuses and its board

===========================================================================
*/

package action

import (
	"strings"
	"testing"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/pvprank"
)

/*
================
TestPvpRankBonusesArePaidOnTheTick

A match's notes pay on the rank's next tick: the win, the flag and the
point each their rule's XP, shown at no object. Without the setting the
notes are dropped.
================
*/
func TestPvpRankBonusesArePaidOnTheTick(t *testing.T) {
	rt, clock, players, frames := newPvpRankTrio(t)
	a, third := players[0], players[2]
	book := &teamMatchBook{}
	book.notePvpRankBonus(a.Name, pvprank.GainWin)
	book.notePvpRankBonus(a.Name, pvprank.GainFlag)
	book.notePvpRankBonus(third.Name, pvprank.GainPoint)
	book.notePvpRankBonus("Gone", pvprank.GainWin)
	rt.pvpRankBonuses(testDivision, book.rankBonuses)
	if len(frames) != 0 {
		t.Fatal("a bonus was paid before the tick")
	}
	rt.advancePvpRank(clock.NowMs())
	gains := pvpRankGains(t, frames[a.Name])
	if len(gains) != 2 || gains[0].XP != 150 || gains[0].Kind != pvprank.GainWin || gains[1].XP != 75 || gains[1].Kind != pvprank.GainFlag ||
		gains[0].Target != 0 {
		t.Fatalf("the winner and carrier read %+v", gains)
	}
	if gains := pvpRankGains(t, frames[third.Name]); len(gains) != 1 || gains[0].XP != 40 || gains[0].Kind != pvprank.GainPoint {
		t.Fatalf("the capturer read %+v", gains)
	}
	if xp := rt.pvpRank.records.XP(pvpRankRecordKey(testDivision, a)); xp != 225 {
		t.Fatalf("the winner holds %d XP", xp)
	}

	off, _, _, quiet := newPvpRankTrio(t)
	off.pvpRank = nil
	off.pvpRankBonuses(testDivision, book.rankBonuses)
	off.advancePvpRank(clock.NowMs())
	if len(quiet) != 0 {
		t.Fatalf("the rank is off, yet %+v was sent", quiet)
	}
}

/*
================
TestPvpRankBoardIsTheLastRankingTab

With the rank running the rankings have a "PvP" tab after the menu's own:
most XP first, each row with its rank, the reader's row marked and his
place in the note. Without the rank there is no such tab.
================
*/
func TestPvpRankBoardIsTheLastRankingTab(t *testing.T) {
	rt, _, players, _ := newPvpRankTrio(t)
	a, v := players[0], players[1]
	rt.pvpRank.records.Add(pvpRankRecordKey(testDivision, a), a.Name, 120)
	rt.pvpRank.records.Add(pvpRankRecordKey(testDivision, v), v.Name, 600)
	rt.pvpRank.records.Add("other:9", "Elsewhere", 9000)
	tabs := rt.classicMenuRankingTabs()
	view := len(classicMenuBoards)
	if len(tabs) != view+1 || tabs[view].Title != pvpRankBoardTitle || tabs[view].ID != view {
		t.Fatalf("tabs = %+v", tabs)
	}
	board := rt.classicMenuRanking(testDivision, a.Name, view)
	if board.Tab != view || len(board.Rows) != 2 {
		t.Fatalf("board = %+v", board)
	}
	first, second := board.Rows[0], board.Rows[1]
	if first[1].Text != v.Name || first[2].Text != "2" || first[3].Text != "Fighter" || first[4].Text != "600" || first[1].Tone == classicmenu.ToneSelf {
		t.Errorf("the first row = %+v", first)
	}
	if second[0].Text != "2" || second[1].Text != a.Name || second[2].Text != "1" || second[1].Tone != classicmenu.ToneSelf {
		t.Errorf("the reader's row = %+v", second)
	}
	if !strings.HasPrefix(board.Note, "Your place: 2 of 2. Recruit, 120 PvP XP.") {
		t.Errorf("note = %q", board.Note)
	}
	if stranger := rt.classicMenuRanking(testDivision, "Nobody", view); !strings.HasPrefix(stranger.Note, "2 ranked.") {
		t.Errorf("a stranger's note = %q", stranger.Note)
	}

	rt.pvpRank = nil
	if tabs := rt.classicMenuRankingTabs(); len(tabs) != len(classicMenuBoards) {
		t.Fatalf("without the rank the tabs are %+v", tabs)
	}
}
