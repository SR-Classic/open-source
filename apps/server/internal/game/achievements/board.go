/*
===========================================================================

board.go - the achievement points ranking

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
Achievement points only rank the players: no milestone, nothing to spend.
The SR-Classic Menu's rankings show the board as the tab "Achievements"
(action/achievements_board.go): the most points first, a tie broken by
the earlier last completion, so whoever got there first stays ahead.

The board is the points of every character that has some, built at the
start from the stored characters (their finished goals are in the store)
and kept current on every completion. It is memory only: the store is its
source, so a restart builds it again.

===========================================================================
*/

package achievements

import (
	"cmp"
	"slices"
	"strings"
	"sync"
)

/*
================
Standing

One character on the board: the key the action runtime knows him by
(his division and id), his name, his points, when he finished his last
goal (Unix ms) and his place (1 is the top).
================
*/
type Standing struct {
	Key    string
	Name   string
	Points int
	LastMs int64
	Place  int
}

/*
================
Board

The points of the characters, by key. Safe for concurrent use.
================
*/
type Board struct {
	mu      sync.Mutex
	entries map[string]Standing
}

/*
================
NewBoard
================
*/
func NewBoard() *Board {
	return &Board{entries: map[string]Standing{}}
}

/*
================
Board.Set

A character's points now; no points takes him off the board.
================
*/
func (b *Board) Set(key, name string, points int, lastMs int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if points <= 0 {
		delete(b.entries, key)
		return
	}
	b.entries[key] = Standing{Key: key, Name: name, Points: points, LastMs: lastMs}
}

/*
================
Board.Standings

Every character whose key starts with prefix (a division's), placed: the
most points first, then the earlier last completion, then the name and
the key, so one state is always one order.
================
*/
func (b *Board) Standings(prefix string) []Standing {
	b.mu.Lock()
	rows := make([]Standing, 0, len(b.entries))
	for key, entry := range b.entries {
		if strings.HasPrefix(key, prefix) {
			rows = append(rows, entry)
		}
	}
	b.mu.Unlock()
	slices.SortFunc(rows, func(a, b Standing) int {
		if a.Points != b.Points {
			return cmp.Compare(b.Points, a.Points)
		}
		if a.LastMs != b.LastMs {
			return cmp.Compare(a.LastMs, b.LastMs)
		}
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		return strings.Compare(a.Key, b.Key)
	})
	for index := range rows {
		rows[index].Place = index + 1
	}
	return rows
}
