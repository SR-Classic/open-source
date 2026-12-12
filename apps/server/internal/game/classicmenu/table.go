/*
===========================================================================

table.go - a list the server builds for an entry, and its short memory

Port-only, not native. Some entries open no written page but a list the
server knows at that moment: which uniques are alive, later a ranking or
the events' timetable. Every such list travels in one shape, a table of
columns and rows of text cells, so the client needs one window for all of
them and a new list is server work alone.

	S->C 0x3FE2  JSON {version, entry, title, tabs: [{id, title}], tab,
	             columns: [{title, width, align}], rows: [[{text, tone}]], note}

A list may come in several views, shown as tabs (the boards of a
ranking): tabs names them and tab is the one this answer holds. The client
asks for another view with the request's third operation (wire.go).

A cell may carry a tone, which the client turns into a colour: "good"
(alive, open), "bad" (dead, closed), "warn" (soon), "self" (the reader's
own row). The texts are finished
when they leave: a time is already "12 min ago". The table is a snapshot;
opening the entry again reads a new one.

A list can cost more to build than a page (it reads the world's state), so
it is built at most once in a while and remembered for everyone who asks
in between (TableCache). A player can therefore never make the server
build lists faster than that, however fast he clicks.

===========================================================================
*/

package classicmenu

import (
	"encoding/json"
	"sync"
	"time"
)

// OpTable is the opcode of a table answer.
const OpTable uint16 = 0x3FE2

// The bounds of a table; the client refuses anything larger.
const (
	MaxTableColumns = 8
	MaxTableTabs    = 12
	MaxTableRows    = 200
	MaxCellRunes    = 120
)

/*
================
Tone

The colour class of one cell.
================
*/
type Tone string

const (
	ToneGood Tone = "good"
	ToneBad  Tone = "bad"
	ToneWarn Tone = "warn"
	// ToneSelf marks what is the reader's own: his row on a ranking.
	ToneSelf Tone = "self"
)

/*
================
Align

Where a column's text sits in its width.
================
*/
type Align string

const (
	AlignLeft   Align = "left"
	AlignCenter Align = "center"
	AlignRight  Align = "right"
)

/*
================
Column

One column: its heading, its width in pixels of the game's interface and
the alignment of its cells.
================
*/
type Column struct {
	Title string `json:"title"`
	Width int    `json:"width"`
	Align Align  `json:"align"`
}

/*
================
Cell
================
*/
type Cell struct {
	Text string `json:"text"`
	Tone Tone   `json:"tone,omitempty"`
}

/*
================
Tab

One view of a list that has several: the number the client asks for it
with, and its title.
================
*/
type Tab struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

/*
================
Table

A list as one entry shows it. Note is one line under the rows, or empty.
Tabs is empty for a list with one view; else Tab is the view this is.
================
*/
type Table struct {
	Tabs    []Tab
	Tab     int
	Columns []Column
	Rows    [][]Cell
	Note    string
}

// tableProjection is the 0x3FE2 body.
type tableProjection struct {
	Version int      `json:"version"`
	Entry   int      `json:"entry"`
	Title   string   `json:"title"`
	Tabs    []Tab    `json:"tabs"`
	Tab     int      `json:"tab"`
	Columns []Column `json:"columns"`
	Rows    [][]Cell `json:"rows"`
	Note    string   `json:"note"`
}

/*
================
EncodeTable

The 0x3FE2 body for one opened list. Rows past the bound are left out and
every cell is cut to its bound, so a list that grew too long still opens.
================
*/
func EncodeTable(entry Entry, table Table) []byte {
	columns := table.Columns
	if len(columns) > MaxTableColumns {
		columns = columns[:MaxTableColumns]
	}
	rows := make([][]Cell, 0, min(len(table.Rows), MaxTableRows))
	for _, row := range table.Rows {
		if len(rows) == MaxTableRows {
			break
		}
		cells := make([]Cell, len(columns))
		for index := range cells {
			if index < len(row) {
				cells[index] = Cell{Text: cutRunes(row[index].Text, MaxCellRunes), Tone: row[index].Tone}
			}
		}
		rows = append(rows, cells)
	}
	tabs := table.Tabs
	if len(tabs) > MaxTableTabs {
		tabs = tabs[:MaxTableTabs]
	}
	projection := tableProjection{
		Version: ProjectionVersion, Entry: entry.ID, Title: entry.Title,
		Tabs: append([]Tab{}, tabs...), Tab: table.Tab,
		Columns: append([]Column{}, columns...), Rows: rows, Note: cutRunes(table.Note, MaxFilledRunes),
	}
	// Only bounded numbers and text: marshalling cannot fail.
	payload, _ := json.Marshal(projection)
	return payload
}

/*
================
cutRunes
================
*/
func cutRunes(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

// cachedTable is one remembered list and when it was built.
type cachedTable struct {
	table Table
	built time.Time
}

/*
================
TableCache

The lists built lately, by key (an entry kind and its division). The zero
value is ready to use.
================
*/
type TableCache struct {
	mu     sync.Mutex
	tables map[string]cachedTable
}

/*
================
TableCache.Get

The list for key: the remembered one while it is younger than life, else a
new one from build, which then is remembered. build runs under the cache's
lock, so two players who ask at once build it once.
================
*/
func (c *TableCache) Get(key string, now time.Time, life time.Duration, build func() Table) Table {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cached, known := c.tables[key]; known {
		if age := now.Sub(cached.built); age >= 0 && age < life {
			return cached.table
		}
	}
	if c.tables == nil {
		c.tables = map[string]cachedTable{}
	}
	table := build()
	c.tables[key] = cachedTable{table: table, built: now}
	return table
}
