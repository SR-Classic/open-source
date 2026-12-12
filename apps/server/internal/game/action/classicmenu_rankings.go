/*
===========================================================================

classicmenu_rankings.go - the menu's rankings

Port-only, not native (game/classicmenu, kind RANKING). One entry holds
several boards, shown as tabs: players by level, by gear and by unique
kills, the guilds, and the three job boards. Each board lists its first
hundred places. On a player board the reader's own row is marked; a reader
below the hundred finds, under a break, his own row between the two
places above and the two below him, so everyone sees
where he stands and whom he can pass next without paging through the
whole shard.

The orderings are not computed here. The shard already keeps them for its
community site, refreshed on its own clock and without the characters who
hide from rankings (agent/publicstats); the service wires them in through
ClassicMenuRanks, so the game and the site show one ranking. Without that
source the entry says that rankings are not available.

A board is a table like every other list of the menu. A new board is one
more row in classicMenuBoards and, if its numbers are new, one more
source method: the client needs no change.

A shard that runs the Tower of Death has one more tab after those,
"Tower": its board comes from the tower's own records, not from the site's
source (tower_records.go). A shard that runs the PvP rank has the tab
"PvP" after that, from the rank's records (pvprank_bonus.go), and a shard
that runs the achievements the tab "Achievements" last, from the
characters' finished goals (achievements_board.go, port-only).

===========================================================================
*/
package action

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"opensro.online/server/internal/game/classicmenu"
)

// classicMenuRankingLife is how long one built board serves every reader.
const classicMenuRankingLife = 30 * time.Second

// classicMenuRankingRows is how many places of a board are listed.
const classicMenuRankingRows = 100

// classicMenuRankingNeighbours is how many places above and below a reader
// outside the listed places are shown with his own row.
const classicMenuRankingNeighbours = 2

// classicMenuRankingBreak fills the row between the listed places and the
// reader's own block.
const classicMenuRankingBreak = "..."

// The words of the boards.
const (
	classicMenuRankingOwnPlace = "Your place: %d of %d."
	classicMenuRankingNoPlace  = "%d ranked. You are not on this board."
	classicMenuRankingGuilds   = "%d guilds."
	classicMenuRankingMissing  = "Rankings are not available on this server right now."
	classicMenuRankingEmpty    = "Nobody is on this board yet."
)

/*
================
RankedPlayer

One player of a board, as the ranking source hands it over.
================
*/
type RankedPlayer struct {
	Rank        int
	Name        string
	Guild       string
	Level       int64
	ExpPercent  float64
	GearPoints  int
	UniqueKills int
	JobLevel    int
	JobExp      int64
}

/*
================
RankedGuild
================
*/
type RankedGuild struct {
	Rank    int
	Name    string
	Level   int
	Members int
	Master  string
}

/*
================
ClassicMenuRankSource

The shard's rankings. Players answers every visible player of a board in
rank order (board is one of the classicMenuBoards sources); Guilds answers
every guild in rank order. The slices are read, never kept or changed.
================
*/
type ClassicMenuRankSource interface {
	Players(board string) ([]RankedPlayer, error)
	Guilds() ([]RankedGuild, error)
}

// classicMenuBoard is one tab: its title, the source ordering it reads
// ("" for the guild board) and the heading of its value column.
type classicMenuBoard struct {
	title  string
	source string
	value  string
}

// classicMenuBoards are the tabs of a ranking entry, in order. The tab a
// client names is an index into this list.
var classicMenuBoards = []classicMenuBoard{
	{title: "Level", source: "level", value: "Exp"},
	{title: "Gear", source: "gear", value: "Gear"},
	{title: "Guilds"},
	{title: "Uniques", source: "uniques", value: "Kills"},
	{title: "Trader", source: "trader", value: "Job Exp"},
	{title: "Hunter", source: "hunter", value: "Job Exp"},
	{title: "Thief", source: "thief", value: "Job Exp"},
}

/*
================
Runtime.classicMenuRankingTabs

The tabs of a ranking entry: the boards of classicMenuBoards and, on a
shard with the Tower of Death, the PvP rank or the achievements, their
boards after them, in that order.
================
*/
func (rt *Runtime) classicMenuRankingTabs() []classicmenu.Tab {
	tabs := make([]classicmenu.Tab, len(classicMenuBoards))
	for index, board := range classicMenuBoards {
		tabs[index] = classicmenu.Tab{ID: index, Title: board.title}
	}
	if rt.TowerOpen() {
		tabs = append(tabs, classicmenu.Tab{ID: len(tabs), Title: towerBoardTitle})
	}
	if rt.PvpRankOn() {
		tabs = append(tabs, classicmenu.Tab{ID: len(tabs), Title: pvpRankBoardTitle})
	}
	if rt.AchievementsOn() {
		tabs = append(tabs, classicmenu.Tab{ID: len(tabs), Title: achievementsBoardTitle})
	}
	return tabs
}

/*
================
Runtime.classicMenuOwnBoards

The tabs after the menu's own boards, by tab number: the tower's, the PvP
rank's and the achievements', each present only on a shard that runs it
(-1 when not).
================
*/
func (rt *Runtime) classicMenuOwnBoards() (towerTab, pvpTab, achievementsTab int) {
	towerTab, pvpTab, achievementsTab = -1, -1, -1
	next := len(classicMenuBoards)
	if rt.TowerOpen() {
		towerTab = next
		next++
	}
	if rt.PvpRankOn() {
		pvpTab = next
		next++
	}
	if rt.AchievementsOn() {
		achievementsTab = next
	}
	return towerTab, pvpTab, achievementsTab
}

/*
================
Runtime.classicMenuRanking

The board a reader asked for (view is its tab; an unknown one is the
first), with the reader's own place in the note. The rows are remembered
for a while per board; the note is the reader's and is written each time.
================
*/
func (rt *Runtime) classicMenuRanking(division, reader string, view int) classicmenu.Table {
	// The tower's, the PvP rank's and the achievements' boards are built
	// from their own records for every reader: they are small, and the
	// reader's row is part of them.
	switch towerTab, pvpTab, achievementsTab := rt.classicMenuOwnBoards(); view {
	case towerTab:
		return rt.towerBoard(division, rt.findCharacter(division, reader), rt.classicMenuRankingTabs(), view)
	case pvpTab:
		return rt.pvpRankBoard(division, rt.findCharacter(division, reader), rt.classicMenuRankingTabs(), view)
	case achievementsTab:
		return rt.achievementsBoard(division, rt.findCharacter(division, reader), rt.classicMenuRankingTabs(), view)
	}
	if view < 0 || view >= len(classicMenuBoards) {
		view = 0
	}
	board := classicMenuBoards[view]
	if rt.ClassicMenuRanks == nil {
		return classicmenu.Table{Tabs: rt.classicMenuRankingTabs(), Tab: view, Note: classicMenuRankingMissing}
	}
	now := rt.Now()
	table := rt.classicMenuTables.Get("ranking:"+division+":"+strconv.Itoa(view), now, classicMenuRankingLife, func() classicmenu.Table {
		if board.source == "" {
			return rt.buildClassicMenuGuildBoard(view)
		}
		return rt.buildClassicMenuPlayerBoard(view, board)
	})
	if board.source != "" && len(table.Rows) > 0 {
		table = rt.classicMenuOwnRows(table, board, reader)
	}
	return table
}

/*
================
Runtime.classicMenuOwnRows

A player board as one reader sees it: his own row marked, and for a reader
below the listed places a break and then his row between his neighbours.
The remembered board is shared by every reader, so its rows are copied
before one is marked or added.
================
*/
func (rt *Runtime) classicMenuOwnRows(table classicmenu.Table, board classicMenuBoard, reader string) classicmenu.Table {
	players, err := rt.ClassicMenuRanks.Players(board.source)
	if err != nil {
		return table
	}
	own := slices.IndexFunc(players, func(player RankedPlayer) bool { return strings.EqualFold(player.Name, reader) })
	if own < 0 {
		table.Note = fmt.Sprintf(classicMenuRankingNoPlace, len(players))
		return table
	}
	table.Note = fmt.Sprintf(classicMenuRankingOwnPlace, players[own].Rank, len(players))
	table.Rows = slices.Clone(table.Rows)
	if own < len(table.Rows) {
		table.Rows[own] = classicMenuPlayerCells(board, players[own], classicmenu.ToneSelf)
		return table
	}
	// Below the listed places: a break, then the reader among his
	// neighbours. A neighbour that is already listed is not repeated.
	first := max(own-classicMenuRankingNeighbours, len(table.Rows))
	last := min(own+classicMenuRankingNeighbours, len(players)-1)
	breakRow := make([]classicmenu.Cell, len(table.Columns))
	breakRow[0] = classicmenu.Cell{Text: classicMenuRankingBreak}
	table.Rows = append(table.Rows, breakRow)
	for index := first; index <= last; index++ {
		tone := classicmenu.Tone("")
		if index == own {
			tone = classicmenu.ToneSelf
		}
		table.Rows = append(table.Rows, classicMenuPlayerCells(board, players[index], tone))
	}
	return table
}

/*
================
classicMenuPlayerCells

One player's row on a board, every cell in one tone. The value column is
the number the board is ordered by; a job board shows the job level where
the others show the level.
================
*/
func classicMenuPlayerCells(board classicMenuBoard, player RankedPlayer, tone classicmenu.Tone) []classicmenu.Cell {
	level, value := strconv.FormatInt(player.Level, 10), ""
	switch board.source {
	case "level":
		value = strconv.FormatFloat(player.ExpPercent, 'f', 2, 64) + " %"
	case "gear":
		value = strconv.Itoa(player.GearPoints)
	case "uniques":
		value = strconv.Itoa(player.UniqueKills)
	default:
		// A job board ranks by job level, then job experience.
		level, value = strconv.Itoa(player.JobLevel), strconv.FormatInt(player.JobExp, 10)
	}
	return []classicmenu.Cell{
		{Text: strconv.Itoa(player.Rank), Tone: tone}, {Text: player.Name, Tone: tone}, {Text: player.Guild, Tone: tone},
		{Text: level, Tone: tone}, {Text: value, Tone: tone},
	}
}

/*
================
Runtime.buildClassicMenuPlayerBoard

The first places of one player board. The value column is the number the
board is ordered by.
================
*/
func (rt *Runtime) buildClassicMenuPlayerBoard(view int, board classicMenuBoard) classicmenu.Table {
	table := classicmenu.Table{
		Tabs: rt.classicMenuRankingTabs(), Tab: view,
		Columns: []classicmenu.Column{
			{Title: "#", Width: 34, Align: classicmenu.AlignRight},
			{Title: "Name", Width: 150, Align: classicmenu.AlignLeft},
			{Title: "Guild", Width: 150, Align: classicmenu.AlignLeft},
			{Title: "Lv", Width: 36, Align: classicmenu.AlignRight},
			{Title: board.value, Width: 90, Align: classicmenu.AlignRight},
		},
	}
	if board.source == "trader" || board.source == "hunter" || board.source == "thief" {
		// A job board shows the job level where the others show the level.
		table.Columns[3].Title = "Job"
	}
	players, err := rt.ClassicMenuRanks.Players(board.source)
	if err != nil {
		table.Note = classicMenuRankingMissing
		return table
	}
	if len(players) == 0 {
		table.Note = classicMenuRankingEmpty
		return table
	}
	for _, player := range players[:min(len(players), classicMenuRankingRows)] {
		table.Rows = append(table.Rows, classicMenuPlayerCells(board, player, ""))
	}
	return table
}

/*
================
Runtime.buildClassicMenuGuildBoard
================
*/
func (rt *Runtime) buildClassicMenuGuildBoard(view int) classicmenu.Table {
	table := classicmenu.Table{
		Tabs: rt.classicMenuRankingTabs(), Tab: view,
		Columns: []classicmenu.Column{
			{Title: "#", Width: 34, Align: classicmenu.AlignRight},
			{Title: "Guild", Width: 170, Align: classicmenu.AlignLeft},
			{Title: "Master", Width: 150, Align: classicmenu.AlignLeft},
			{Title: "Lv", Width: 36, Align: classicmenu.AlignRight},
			{Title: "Members", Width: 70, Align: classicmenu.AlignRight},
		},
	}
	guilds, err := rt.ClassicMenuRanks.Guilds()
	if err != nil {
		table.Note = classicMenuRankingMissing
		return table
	}
	if len(guilds) == 0 {
		table.Note = classicMenuRankingEmpty
		return table
	}
	for _, guild := range guilds[:min(len(guilds), classicMenuRankingRows)] {
		table.Rows = append(table.Rows, []classicmenu.Cell{
			{Text: strconv.Itoa(guild.Rank)}, {Text: guild.Name}, {Text: guild.Master},
			{Text: strconv.Itoa(guild.Level)}, {Text: strconv.Itoa(guild.Members)},
		})
	}
	table.Note = fmt.Sprintf(classicMenuRankingGuilds, len(guilds))
	return table
}
