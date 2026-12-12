/*
===========================================================================

classicmenu_events.go - the menu's list of events and what each does now

Port-only, not native (game/classicmenu, kind EVENTS). One row per event
the shard runs, with a status word, what happens next and when the event
takes place:

	Winter Event      ACTIVE    next snow in 11 min        Nov 24 - Jan 3
	Capture the Flag  UPCOMING  sign-up opens in 3 h 5 min daily 20:00 UTC

The statuses: an event that runs is ACTIVE; one whose
sign-up is open is REGISTER, with the time left and how many signed up;
one whose match is being played is PLAYING, with the time since its
start; otherwise it is UPCOMING, with the time until its next step. Every
value is read from the event's own clock (progression.ChristmasEvent,
FlagWarSettings and the live match book), never kept twice.

An event the shard does not run has no row. The list is remembered for a
few seconds per division (classicmenu.TableCache), like the unique list.

===========================================================================
*/
package action

import (
	"fmt"
	"strings"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/world/fortress"
)

// classicMenuEventsLife is how long one built list serves every reader.
const classicMenuEventsLife = 5 * time.Second

// The words of the list.
const (
	classicMenuEventActive   = "ACTIVE"
	classicMenuEventUpcoming = "UPCOMING"
	classicMenuEventRegister = "REGISTER"
	classicMenuEventPlaying  = "PLAYING"

	classicMenuEventWinter  = "Winter Event"
	classicMenuEventFlagWar = "Capture the Flag"

	classicMenuEventStartsIn   = "starts in %s"
	classicMenuEventSnowing    = "snowing, %s left"
	classicMenuEventNextSnow   = "next snow in %s"
	classicMenuEventNoMoreSnow = "no more snowfall"
	classicMenuEventSignupIn   = "sign-up opens in %s"
	classicMenuEventSignupLeft = "%s left to sign up (%d of %d players)"
	classicMenuEventPlayingFor = "started %s ago"
	classicMenuEventDailyAt    = "daily %02d:%02d UTC"
	classicMenuEventInLobby    = "sign up in the Battleground"
	classicMenuEventAnyTime    = "when players sign up"
	classicMenuEventDayShape   = "Jan 2"
	classicMenuEventsNote      = "Server time (UTC)."
	// classicMenuEventNoReward fills the reader's reward cell of an event
	// that has no reward of its own to track.
	classicMenuEventNoReward    = "-"
	classicMenuEventsNoneNote   = "No event is planned right now."
	classicMenuEventSignupPlace = "Capture the Flag: sign up at Event So-Ok in town."

	// The list's sections: the fortress war with one
	// row per fortress, the bosses, then every other event.
	classicMenuSectionFortress = "- FORTRESS WAR"
	classicMenuSectionBosses   = "- BOSSES"
	classicMenuSectionGeneral  = "- GENERAL EVENTS"

	classicMenuFortressHeld       = "HELD"
	classicMenuFortressFree       = "FREE"
	classicMenuFortressHeldBy     = "held by %s"
	classicMenuFortressNoOwner    = "no guild holds it"
	classicMenuFortressApplicants = ", %d guild(s) registered"
)

// classicMenuFortressNames are the fortresses' names in the list, by
// siegefortress codename; another fortress shows its codename's town.
var classicMenuFortressNames = map[string]string{
	fortress.CodeJangan:         "Jangan Fortress",
	fortress.CodeConstantinople: "Constantinople Fortress",
	fortress.CodeHotan:          "Hotan Fortress",
}

/*
================
classicMenuSection

The rows that open a section: a gap under what stands above it, then its
heading. The list is plain rows, so a section costs the client nothing.
================
*/
func classicMenuSection(rows [][]classicmenu.Cell, title string) [][]classicmenu.Cell {
	if len(rows) > 0 {
		rows = append(rows, make([]classicmenu.Cell, classicMenuEventColumns))
	}
	heading := make([]classicmenu.Cell, classicMenuEventColumns)
	heading[0] = classicmenu.Cell{Text: title, Tone: classicmenu.ToneSelf}
	return append(rows, heading)
}

// classicMenuEventColumns is the event list's width in cells.
const classicMenuEventColumns = 5

/*
================
Runtime.classicMenuEvents

The event list of a division, remembered for a few seconds.
================
*/
func (rt *Runtime) classicMenuEvents(division string) classicmenu.Table {
	now := rt.Now()
	return rt.classicMenuTables.Get("events:"+division, now, classicMenuEventsLife, func() classicmenu.Table {
		return rt.buildClassicMenuEvents(division, now)
	})
}

/*
================
Runtime.buildClassicMenuEvents
================
*/
func (rt *Runtime) buildClassicMenuEvents(division string, now time.Time) classicmenu.Table {
	table := classicmenu.Table{
		Columns: []classicmenu.Column{
			{Title: "Event", Width: 120, Align: classicmenu.AlignLeft},
			{Title: "Status", Width: 80, Align: classicmenu.AlignCenter},
			{Title: "Now", Width: 250, Align: classicmenu.AlignLeft},
			{Title: "Your reward", Width: 150, Align: classicmenu.AlignLeft},
			{Title: "When", Width: 170, Align: classicmenu.AlignLeft},
		},
		Note: classicMenuEventsNote,
	}
	// The fortress war stands above every other event.
	if rows := rt.classicMenuFortressRows(division, now); len(rows) > 0 {
		table.Rows = append(classicMenuSection(table.Rows, classicMenuSectionFortress), rows...)
		table.Rows = append(table.Rows, rt.classicMenuFortressHolderRows(division)...)
	}
	var general [][]classicmenu.Cell
	if row, listed := rt.classicMenuWinterRow(now); listed {
		general = append(general, row)
	}
	// With the lobby on, Capture the Flag is started from the Battleground
	// and has no time to list: its row is left out.
	if !rt.BattlegroundOn {
		general = append(general, rt.classicMenuFlagWarRow(division, now))
		table.Note += " " + classicMenuEventSignupPlace
	}
	if len(general) > 0 {
		table.Rows = append(classicMenuSection(table.Rows, classicMenuSectionGeneral), general...)
	}
	if len(table.Rows) == 0 {
		table.Note = classicMenuEventsNoneNote
	}
	return table
}

/*
================
Runtime.classicMenuFortressRows

The fortress war's three rows on a shard that runs one: the war itself,
the guilds' registration and the tax period, each with what happens now
and its window in the week. The status follows the period the server
really is in (an operator may open one by hand), the times follow the
schedule. No schedule wired or no fortress served, no rows.
================
*/
func (rt *Runtime) classicMenuFortressRows(division string, now time.Time) [][]classicmenu.Cell {
	if rt.FortressPeriods == nil || rt.Fortresses.Empty() {
		return nil
	}
	periods := rt.Fortresses.Periods(division)
	var rows [][]classicmenu.Cell
	for _, window := range rt.FortressPeriods(now.UnixMilli()) {
		row, known := classicMenuFortressRowShapes[window.Name]
		if !known {
			continue
		}
		running := periods&row.period != 0
		status := classicmenu.Cell{Text: classicMenuEventUpcoming}
		detail := fmt.Sprintf(row.opensIn, classicMenuSpan(window.Start.Sub(now)))
		switch {
		case running && window.Running:
			status = classicmenu.Cell{Text: row.status, Tone: row.tone}
			detail = fmt.Sprintf(row.endsIn, classicMenuSpan(window.End.Sub(now)))
		case running:
			status = classicmenu.Cell{Text: row.status, Tone: row.tone}
			detail = classicMenuFortressByHand
		}
		when := window.Start.UTC().Format(classicMenuFortressWhenShape) + " - " + window.End.UTC().Format(classicMenuFortressWhenShape)
		rows = append(rows, []classicmenu.Cell{{Text: row.title}, status, {Text: detail}, {Text: classicMenuEventNoReward}, {Text: when}})
	}
	return rows
}

/*
================
Runtime.classicMenuFortressHolderRows

One row per fortress the shard serves: who holds it and how many guilds
have registered for its next war.
================
*/
func (rt *Runtime) classicMenuFortressHolderRows(division string) [][]classicmenu.Cell {
	var rows [][]classicmenu.Cell
	for _, record := range rt.Fortresses.Records(division) {
		name, known := classicMenuFortressNames[record.CodeName]
		if !known {
			name = record.CodeName
		}
		status := classicmenu.Cell{Text: classicMenuFortressFree}
		detail := classicMenuFortressNoOwner
		if holder := record.Holder(); holder != 0 {
			status = classicmenu.Cell{Text: classicMenuFortressHeld, Tone: classicmenu.ToneGood}
			detail = fmt.Sprintf(classicMenuFortressHeldBy, rt.guildName(division, holder))
		}
		if len(record.Applicants) > 0 {
			detail += fmt.Sprintf(classicMenuFortressApplicants, len(record.Applicants))
		}
		rows = append(rows, []classicmenu.Cell{{Text: name}, status, {Text: detail}, {Text: classicMenuEventNoReward}, {Text: classicMenuEventNoReward}})
	}
	return rows
}

/*
================
classicMenuFortressRow

One fortress period's words: its title, the status while it runs and the
two sentences around it.
================
*/
type classicMenuFortressRow struct {
	title, status, opensIn, endsIn string
	tone                           classicmenu.Tone
	period                         fortress.Period
}

// The fortress rows by their schedule's name (siege schedule.cfg).
var classicMenuFortressRowShapes = map[string]classicMenuFortressRow{
	"SiegeProgressing": {title: "Fortress War", status: classicMenuEventPlaying, tone: classicmenu.ToneGood,
		opensIn: "starts in %s", endsIn: "ends in %s", period: fortress.PeriodWar},
	"AllowSiegeRequest": {title: "Fortress War registration", status: classicMenuEventRegister, tone: classicmenu.ToneWarn,
		opensIn: "opens in %s", endsIn: "%s left to register", period: fortress.PeriodRequest},
	"AllowSiegeTaxJob": {title: "Fortress tax change", status: classicMenuEventActive, tone: classicmenu.ToneGood,
		opensIn: "opens in %s", endsIn: "%s left to change the tax", period: fortress.PeriodTax},
}

const (
	classicMenuFortressWhenShape = "Mon 15:04"
	classicMenuFortressByHand    = "opened by the server team"
)

/*
================
Runtime.classicMenuWinterRow

The winter event's row, from before its window opens until it closes.
Switched off, without a window or after its end the event has no row.
================
*/
func (rt *Runtime) classicMenuWinterRow(now time.Time) ([]classicmenu.Cell, bool) {
	startsAt, endsAt, valid := rt.Christmas.Window()
	if !rt.Christmas.Enabled() || !valid || !now.Before(endsAt) {
		return nil, false
	}
	when := startsAt.UTC().Format(classicMenuEventDayShape) + " - " + endsAt.UTC().Format(classicMenuEventDayShape)
	status := classicmenu.Cell{Text: classicMenuEventUpcoming}
	detail := fmt.Sprintf(classicMenuEventStartsIn, classicMenuSpan(startsAt.Sub(now)))
	if rt.Christmas.ActiveAt(now) {
		status = classicmenu.Cell{Text: classicMenuEventActive, Tone: classicmenu.ToneGood}
		detail = classicMenuEventNoMoreSnow
		if rt.Christmas.SnowingAt(now) {
			detail = fmt.Sprintf(classicMenuEventSnowing, classicMenuSpan(rt.Christmas.SnowEndsAt(now).Sub(now)))
		} else if at, ok := rt.Christmas.NextSnowfall(now); ok {
			detail = fmt.Sprintf(classicMenuEventNextSnow, classicMenuSpan(at.Sub(now)))
		}
	}
	return []classicmenu.Cell{{Text: classicMenuEventWinter}, status, {Text: detail}, {Text: classicMenuEventNoReward}, {Text: when}}, true
}

/*
================
Runtime.classicMenuFlagWarRow

Capture the Flag's row on a shard whose daily clock starts it (with the
lobby on the row is left out). A live match in this division is PLAYING; inside
the sign-up window it is REGISTER with the time left and the house so
far against the minimum; otherwise UPCOMING until the next sign-up.
================
*/
func (rt *Runtime) classicMenuFlagWarRow(division string, now time.Time) []classicmenu.Cell {
	settings := rt.flagWarSettings()
	when := fmt.Sprintf(classicMenuEventDailyAt, settings.StartMinuteOfDay/60, settings.StartMinuteOfDay%60)
	signupAt, startsAt := settings.NextMatch(now)
	status := classicmenu.Cell{Text: classicMenuEventUpcoming}
	detail := fmt.Sprintf(classicMenuEventSignupIn, classicMenuSpan(signupAt.Sub(now)))
	if startedMs, playing := rt.classicMenuFlagWarPlaying(division); playing {
		status = classicmenu.Cell{Text: classicMenuEventPlaying, Tone: classicmenu.ToneGood}
		detail = fmt.Sprintf(classicMenuEventPlayingFor, classicMenuSpan(now.Sub(time.UnixMilli(startedMs))))
	} else if settings.signupOpen(now) {
		status = classicmenu.Cell{Text: classicMenuEventRegister, Tone: classicmenu.ToneWarn}
		detail = fmt.Sprintf(classicMenuEventSignupLeft, classicMenuSpan(startsAt.Sub(now)),
			rt.classicMenuFlagWarSignedUp(division), settings.MinPlayers)
	}
	return []classicmenu.Cell{{Text: classicMenuEventFlagWar}, status, {Text: detail}, {Text: classicMenuEventNoReward}, {Text: when}}
}

/*
================
Runtime.classicMenuFlagWarPlaying

When the division's live match started, while it has not ended.
================
*/
func (rt *Runtime) classicMenuFlagWarPlaying(division string) (int64, bool) {
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return 0, false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	return match.startMs, match.closeMs == 0
}

/*
================
Runtime.classicMenuFlagWarSignedUp

How many characters of the division are in the sign-up queue.
================
*/
func (rt *Runtime) classicMenuFlagWarSignedUp(division string) int {
	event := &rt.flagWar
	event.mu.Lock()
	defer event.mu.Unlock()
	signed := 0
	for key := range event.registrants {
		if strings.HasPrefix(key, division+"\x00") {
			signed++
		}
	}
	return signed
}
