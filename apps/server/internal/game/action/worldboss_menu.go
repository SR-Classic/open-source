/*
===========================================================================

worldboss_menu.go - the world bosses' rows in the menu's event list

Port-only, not native (the world bosses, worldboss.go; the menu's event
list, classicmenu_events.go). Every event of the bosses has a row in the
menu's "Events" list. Unlike the other rows it is the reader's own: it
says whether his account was already paid today (daily boss) or this week
(weekly boss), and what level the reward needs. So the rows are added to
the shared, remembered list for each reader, on a copy.

===========================================================================
*/
package action

import (
	"fmt"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/worldboss"
)

// The words of the bosses' rows.
const (
	worldBossMenuAlive  = "ALIVE"
	worldBossMenuStands = "%s, leaves in %s"
	worldBossMenuNext   = "next in %s"
	// The reader's own reward: green while it can
	// still be earned, red once it is taken.
	worldBossMenuAvailable = "available"
	worldBossMenuClaimed   = "CLAIMED"
	worldBossMenuLevel     = "needs level %d"
	worldBossMenuNote      = "Boss reward: level %d+, damage the boss, stay near it. Once per account a day / a week."
)

/*
================
Runtime.worldBossMenuRows

The event list with the bosses' rows for this reader, as a section of
their own above the general events. The list itself is shared between
readers and is not changed.
================
*/
func (rt *Runtime) worldBossMenuRows(table classicmenu.Table, division string, reader *enterworld.Character) classicmenu.Table {
	bosses := rt.worldBoss
	if bosses == nil || reader == nil {
		return table
	}
	now := rt.Now()
	var rows [][]classicmenu.Cell
	level := 0
	for _, kind := range worldboss.Kinds {
		event := bosses.table.Event(kind)
		if event == nil {
			continue
		}
		level = max(level, event.MinLevel)
		rows = append(rows, rt.worldBossMenuRow(division, event, reader, now))
	}
	if len(rows) == 0 {
		return table
	}
	// The general events' section starts at its gap row, or at its heading
	// when nothing stands above it.
	general := len(table.Rows)
	for i, row := range table.Rows {
		if len(row) > 0 && row[0].Text == classicMenuSectionGeneral {
			general = max(i-1, 0)
			break
		}
	}
	merged := classicMenuSection(append([][]classicmenu.Cell{}, table.Rows[:general]...), classicMenuSectionBosses)
	merged = append(merged, rows...)
	if rest := table.Rows[general:]; len(rest) > 0 {
		if general == 0 {
			merged = append(merged, make([]classicmenu.Cell, classicMenuEventColumns))
		}
		merged = append(merged, rest...)
	}
	table.Rows = merged
	if level > 0 {
		table.Note = table.Note + " " + fmt.Sprintf(worldBossMenuNote, level)
	}
	return table
}

/*
================
Runtime.worldBossMenuRow

One event's row: ALIVE with the place and the time left while its boss
stands, else UPCOMING with the time to the next spawn; then the reader's
own reward state in its own cell.
================
*/
func (rt *Runtime) worldBossMenuRow(division string, event *worldboss.Event, reader *enterworld.Character, now time.Time) []classicmenu.Cell {
	bosses := rt.worldBoss
	bosses.mu.Lock()
	standing := bosses.standing[worldBossKey{division, event.Kind}]
	var stands worldBossStanding
	if standing != nil {
		stands = *standing
	}
	bosses.mu.Unlock()
	status := classicmenu.Cell{Text: classicMenuEventUpcoming}
	when := fmt.Sprintf(worldBossMenuNext, classicMenuSpan(event.Next(now).Sub(now)))
	if standing != nil {
		status = classicmenu.Cell{Text: worldBossMenuAlive, Tone: classicmenu.ToneGood}
		when = fmt.Sprintf(worldBossMenuStands, stands.boss.Place, classicMenuSpan(stands.spawn.Add(event.Stay()).Sub(now)))
	}
	reward := classicmenu.Cell{Text: worldBossMenuAvailable, Tone: classicmenu.ToneGood}
	switch {
	case bosses.claims.Paid(worldBossAccount(reader), event.Kind, event.Period(now)):
		reward = classicmenu.Cell{Text: worldBossMenuClaimed, Tone: classicmenu.ToneBad}
	case rewardLevel(reader) < int64(event.MinLevel):
		reward = classicmenu.Cell{Text: fmt.Sprintf(worldBossMenuLevel, event.MinLevel), Tone: classicmenu.ToneBad}
	}
	return []classicmenu.Cell{{Text: event.Title}, status, {Text: when}, reward, {Text: event.Schedule()}}
}
