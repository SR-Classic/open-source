/*
===========================================================================

classicmenu_rankings_test.go - the menu's rankings: boards, tabs, own place

===========================================================================
*/
package action

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"opensro.online/server/internal/game/classicmenu"
)

// testRanks is a ranking source with 150 players and two guilds; it counts
// how often each ordering is read.
type testRanks struct {
	reads map[string]int
}

func (r *testRanks) Players(board string) ([]RankedPlayer, error) {
	r.reads[board]++
	if board == "thief" {
		return nil, nil
	}
	players := make([]RankedPlayer, 150)
	for index := range players {
		players[index] = RankedPlayer{
			Rank: index + 1, Name: fmt.Sprintf("Player%03d", index+1), Guild: "Wolves", Level: int64(60 - index/10),
			ExpPercent: 12.5, GearPoints: 900 - index, UniqueKills: 150 - index, JobLevel: 3, JobExp: 4200,
		}
	}
	players[119].Name = "MenuReader"
	return players, nil
}

func (r *testRanks) Guilds() ([]RankedGuild, error) {
	r.reads["guilds"]++
	return []RankedGuild{{Rank: 1, Name: "Wolves", Level: 5, Members: 40, Master: "Alpha"}, {Rank: 2, Name: "Foxes", Level: 2, Members: 7, Master: "Red"}}, nil
}

// rankingAnswer opens the ranking entry at a view and decodes the table.
func rankingAnswer(t *testing.T, rt *Runtime, payload []byte) (table struct {
	Tabs    []classicmenu.Tab
	Tab     int
	Columns []classicmenu.Column
	Rows    [][]classicmenu.Cell
	Note    string
}) {
	t.Helper()
	c := instanceWorldTestCharacter(11, "MenuReader")
	frames := rt.HandleClassicMenu(testDivision, c, payload).Frames
	if len(frames) != 1 || frames[0].Opcode != classicmenu.OpTable {
		t.Fatalf("the request % x answers %+v", payload, frames)
	}
	if err := json.Unmarshal(frames[0].Payload, &table); err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
TestClassicMenuRankingBoards

Opening the entry shows the first board; a view request shows another.
Each board lists a hundred places and tells the reader his own, the guild
board counts its guilds, and an empty board says so.
================
*/
func TestClassicMenuRankingBoards(t *testing.T) {
	rt, _ := classicMenuFixture(t, false, false)
	menu, err := classicmenu.Compile([][]string{strings.Split("1\t40\t1\tRanking\ticon/etc/rank.ddj\tRANKING\t0\tALWAYS", "\t")}, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	rt.ClassicMenu = menu
	ranks := &testRanks{reads: map[string]int{}}
	rt.ClassicMenuRanks = ranks

	level := rankingAnswer(t, rt, []byte{classicmenu.RequestOpen, 40, 0})
	if len(level.Tabs) != len(classicMenuBoards) || level.Tabs[0].Title != "Level" || level.Tab != 0 {
		t.Fatalf("the first answer's tabs are %+v, tab %d", level.Tabs, level.Tab)
	}
	if len(level.Rows) < classicMenuRankingRows || level.Rows[0][1].Text != "Player001" || level.Rows[0][4].Text != "12.50 %" {
		t.Errorf("the level board has %d rows, first %+v", len(level.Rows), level.Rows[0])
	}
	if level.Note != "Your place: 120 of 150." {
		t.Errorf("the level board's note is %q", level.Note)
	}
	// The reader is place 120: after the hundred a break, then places 118
	// to 122 with his own row marked and nobody else's.
	if len(level.Rows) != classicMenuRankingRows+1+5 {
		t.Fatalf("the level board has %d rows for a reader on place 120", len(level.Rows))
	}
	tail := level.Rows[classicMenuRankingRows:]
	if tail[0][0].Text != classicMenuRankingBreak || tail[1][0].Text != "118" || tail[5][0].Text != "122" {
		t.Errorf("the reader's block is %+v", tail)
	}
	for index, row := range tail[1:] {
		marked := row[1].Tone == classicmenu.ToneSelf
		if marked != (row[1].Text == "MenuReader") || marked != (index == 2) {
			t.Errorf("row %q of the reader's block has tone %q", row[1].Text, row[1].Tone)
		}
	}
	if level.Rows[0][1].Tone != "" {
		t.Error("another player's row in the hundred is marked")
	}

	gear := rankingAnswer(t, rt, []byte{classicmenu.RequestView, 40, 0, 1})
	if gear.Tab != 1 || gear.Columns[4].Title != "Gear" || gear.Rows[0][4].Text != "900" {
		t.Errorf("the gear board is tab %d, value column %q, first value %q", gear.Tab, gear.Columns[4].Title, gear.Rows[0][4].Text)
	}

	guilds := rankingAnswer(t, rt, []byte{classicmenu.RequestView, 40, 0, 2})
	if guilds.Tab != 2 || len(guilds.Rows) != 2 || guilds.Rows[0][1].Text != "Wolves" || guilds.Rows[0][2].Text != "Alpha" || guilds.Note != "2 guilds." {
		t.Errorf("the guild board is %+v, note %q", guilds.Rows, guilds.Note)
	}

	thief := rankingAnswer(t, rt, []byte{classicmenu.RequestView, 40, 0, 6})
	if thief.Tab != 6 || len(thief.Rows) != 0 || thief.Note != classicMenuRankingEmpty || thief.Columns[3].Title != "Job" {
		t.Errorf("the empty thief board is %+v, note %q", thief.Rows, thief.Note)
	}

	// A view that does not exist is the first board, never an error.
	if wild := rankingAnswer(t, rt, []byte{classicmenu.RequestView, 40, 0, 200}); wild.Tab != 0 {
		t.Errorf("an unknown view answered tab %d", wild.Tab)
	}
}

/*
================
TestClassicMenuRankingWithoutSource

A shard whose rankings are not wired says so, with the tabs still there.
================
*/
func TestClassicMenuRankingWithoutSource(t *testing.T) {
	rt, _ := classicMenuFixture(t, false, false)
	menu, err := classicmenu.Compile([][]string{strings.Split("1\t40\t1\tRanking\ticon/etc/rank.ddj\tRANKING\t0\tALWAYS", "\t")}, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	rt.ClassicMenu = menu
	table := rankingAnswer(t, rt, []byte{classicmenu.RequestOpen, 40, 0})
	if table.Note != classicMenuRankingMissing || len(table.Rows) != 0 || len(table.Tabs) != len(classicMenuBoards) {
		t.Errorf("without a source the answer is %+v", table)
	}
}

/*
================
TestClassicMenuRankingMarksAReaderInTheHundred

A reader inside the listed places is marked where he stands and gets no
block of his own; a reader just below them does not repeat a listed
neighbour; and one reader's marks never reach the next reader.
================
*/
func TestClassicMenuRankingMarksAReaderInTheHundred(t *testing.T) {
	rt, _ := classicMenuFixture(t, false, false)
	rt.ClassicMenuRanks = &testRanks{reads: map[string]int{}}
	board := classicMenuBoards[0]
	base := rt.buildClassicMenuPlayerBoard(0, board)

	inside := rt.classicMenuOwnRows(base, board, "player007")
	if len(inside.Rows) != classicMenuRankingRows || inside.Rows[6][1].Tone != classicmenu.ToneSelf || inside.Note != "Your place: 7 of 150." {
		t.Errorf("a reader on place 7 gets %d rows, tone %q, note %q", len(inside.Rows), inside.Rows[6][1].Tone, inside.Note)
	}
	if base.Rows[6][1].Tone != "" {
		t.Fatal("marking one reader changed the board every reader shares")
	}

	edge := rt.classicMenuOwnRows(base, board, "Player101")
	tail := edge.Rows[classicMenuRankingRows:]
	if len(tail) != 4 || tail[1][0].Text != "101" || tail[1][1].Tone != classicmenu.ToneSelf || tail[3][0].Text != "103" {
		t.Errorf("a reader on place 101 gets the block %+v", tail)
	}

	last := rt.classicMenuOwnRows(base, board, "Player150")
	tail = last.Rows[classicMenuRankingRows:]
	if len(tail) != 4 || tail[1][0].Text != "148" || tail[3][0].Text != "150" || tail[3][1].Tone != classicmenu.ToneSelf {
		t.Errorf("the last reader gets the block %+v", tail)
	}

	stranger := rt.classicMenuOwnRows(base, board, "Nobody")
	if len(stranger.Rows) != classicMenuRankingRows || stranger.Note != "150 ranked. You are not on this board." {
		t.Errorf("a reader who is not ranked gets %d rows and the note %q", len(stranger.Rows), stranger.Note)
	}
}
