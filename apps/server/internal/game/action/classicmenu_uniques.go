/*
===========================================================================

classicmenu_uniques.go - the menu's list of unique monsters

Port-only, not native (game/classicmenu, kind UNIQUES). One row per unique
the shard's nests can spawn: its name, its level, ALIVE or DEAD, and since
when. A dead unique shows how long ago it died; when
it returns is not told, the list holds no respawn time.

The list reads the monster state under its lock, so it is built at most
once every few seconds for a division and shared by everyone who opens it
in between (classicmenu.TableCache).

===========================================================================
*/
package action

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	"opensro.online/server/internal/game/classicmenu"
)

// classicMenuUniquesLife is how long one built list serves every reader.
const classicMenuUniquesLife = 5 * time.Second

// The words and columns of the list.
const (
	classicMenuUniqueAlive    = "ALIVE"
	classicMenuUniqueDead     = "DEAD"
	classicMenuUniqueSince    = "for %s"
	classicMenuUniqueDied     = "died %s ago"
	classicMenuUniqueUnseen   = "not seen since the server started"
	classicMenuUniquesNote    = "Open this entry again for a fresh list."
	classicMenuUniquesNoneYet = "This server has no unique monsters placed."
)

/*
================
classicMenuSpan

A length of time as the lists print it: "under a minute", "12 min",
"3 h 5 min", "2 days".
================
*/
func classicMenuSpan(span time.Duration) string {
	switch {
	case span < time.Minute:
		return "under a minute"
	case span < time.Hour:
		return fmt.Sprintf("%d min", int(span/time.Minute))
	case span < 48*time.Hour:
		return fmt.Sprintf("%d h %d min", int(span/time.Hour), int(span%time.Hour/time.Minute))
	}
	return fmt.Sprintf("%d days", int(span/(24*time.Hour)))
}

/*
================
Runtime.classicMenuUniques

The unique list of a division, remembered for a few seconds.
================
*/
func (rt *Runtime) classicMenuUniques(division string) classicmenu.Table {
	now := rt.Now()
	return rt.classicMenuTables.Get("uniques:"+division, now, classicMenuUniquesLife, func() classicmenu.Table {
		return rt.buildClassicMenuUniques(division, now)
	})
}

/*
================
Runtime.buildClassicMenuUniques

One row per unique, the lowest level first. A unique whose name the game
data does not hold is listed under its codename rather than left out.
================
*/
func (rt *Runtime) buildClassicMenuUniques(division string, now time.Time) classicmenu.Table {
	table := classicmenu.Table{
		Columns: []classicmenu.Column{
			{Title: "Unique", Width: 190, Align: classicmenu.AlignLeft},
			{Title: "Lv", Width: 36, Align: classicmenu.AlignRight},
			{Title: "Status", Width: 70, Align: classicmenu.AlignCenter},
			{Title: "", Width: 200, Align: classicmenu.AlignLeft},
		},
		Note: classicMenuUniquesNote,
	}
	if rt.Monsters == nil {
		table.Note = classicMenuUniquesNoneYet
		return table
	}
	states := rt.Monsters.UniqueStates(division)
	if len(states) == 0 {
		table.Note = classicMenuUniquesNoneYet
		return table
	}
	type row struct {
		name  string
		level int
		cells []classicmenu.Cell
	}
	rows := make([]row, 0, len(states))
	for _, state := range states {
		name := rt.Monsters.MonsterName(state.RefObjID)
		if name == "" {
			name = state.Codename
		}
		status := classicmenu.Cell{Text: classicMenuUniqueDead, Tone: classicmenu.ToneBad}
		detail := classicMenuUniqueUnseen
		switch {
		case state.Alive:
			status = classicmenu.Cell{Text: classicMenuUniqueAlive, Tone: classicmenu.ToneGood}
			detail = ""
			if state.SpawnedAtMs > 0 {
				detail = fmt.Sprintf(classicMenuUniqueSince, classicMenuSpan(now.Sub(time.UnixMilli(state.SpawnedAtMs))))
			}
		case state.DiedAtMs > 0:
			detail = fmt.Sprintf(classicMenuUniqueDied, classicMenuSpan(now.Sub(time.UnixMilli(state.DiedAtMs))))
		}
		rows = append(rows, row{name: name, level: int(state.Level), cells: []classicmenu.Cell{
			{Text: name}, {Text: strconv.Itoa(int(state.Level))}, status, {Text: detail},
		}})
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(a.level, b.level), cmp.Compare(a.name, b.name))
	})
	for _, r := range rows {
		table.Rows = append(table.Rows, r.cells)
	}
	return table
}
