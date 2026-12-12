/*
===========================================================================

worldboss.go - the shard's own world bosses: their events, places and clock

Port-only, not native. The original game has no world
boss event. A shard that sets SRO_SR_CLASSIC_WORLD_BOSS=on runs two: a
DAILY boss that stands up several times a day, so every time zone meets
one, and a WEEKLY boss that stands up on one weekday. Off, nothing of
this package is read and the game is the original.

Everything an operator tunes is data in the text data directory:

	worldbosseventdata.txt   one row per event: its name, weekday, times of
	                         day, minimum level, how long a boss stays and
	                         when the notices go out
	worldbossdata.txt        one row per boss: its event, its monster and the
	                         one place it stands at
	worldbossrewarddata.txt  what a kill pays (reward.go)
	worldbossgroupdata.txt   the item groups a reward row may draw from

An event with several bosses draws one of them at every spawn: whichever
stands, it is the same event (the daily boss is one dragon in three
colours, each with its own place).

This file owns the tables and the clock: which spawn of an event is the
current one, when the next one is, and which day or week a moment belongs
to. All of it is UTC. Who was paid is claims.go; what the game does with a
boss is action/worldboss.go.

===========================================================================
*/

package worldboss

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// EnvWorldBoss names the setting: "on" runs the events.
const EnvWorldBoss = "SRO_SR_CLASSIC_WORLD_BOSS"

// The tables in the text data directory.
const (
	EventTableFile = "worldbosseventdata.txt"
	BossTableFile  = "worldbossdata.txt"
)

// The widths of the rows: the cells named in the tables' banners.
const (
	eventColumns = 10
	bossColumns  = 8
)

// Kind names an event. The words are the tables' and the wire's.
type Kind string

// The two events.
const (
	Daily  Kind = "DAILY"
	Weekly Kind = "WEEKLY"
)

// Kinds lists the events in the order they are shown.
var Kinds = [...]Kind{Daily, Weekly}

// The bounds of the cells.
const (
	// everyDay is the weekday cell of an event that runs on all seven.
	everyDay = 0
	// lastWeekday is Sunday; Monday is 1.
	lastWeekday = 7
	// maxTimes bounds the spawns of one day.
	maxTimes = 24
	// MaxLevel bounds the minimum level.
	MaxLevel = 140
	// MinStayMinutes and MaxStayMinutes bound how long a boss stands.
	MinStayMinutes = 5
	MaxStayMinutes = 24 * 60
	// MaxRadius bounds how far from the boss a player is still paid: ten
	// regions.
	MaxRadius = 19200
	// maxTitle and maxLabel bound the texts a player reads.
	maxTitle = 24
	maxLabel = 24
	maxPlace = 40
	// maxListedTimes bounds the times Schedule writes out.
	maxListedTimes = 4
	// maxBosses bounds the bosses of one event.
	maxBosses = 16
)

const (
	minutesPerDay = 24 * 60
	secondsPerDay = 24 * 60 * 60
	daysPerWeek   = 7
	regionUnits   = 1920
	// mondayShift moves the count of days since 1970-01-01, a Thursday, so
	// that a week begins on Monday.
	mondayShift = 3
)

/*
================
Event

One event as the game runs it. Weekday is 0 for every day, else 1 (Monday)
to 7 (Sunday). Times are minutes of the UTC day, ascending.
================
*/
type Event struct {
	Kind         Kind
	Title        string
	Weekday      int
	Times        []int
	MinLevel     int
	StayMinutes  int
	WarnMinutes  int
	LeaveMinutes int
	Radius       float64
	Bosses       []Boss
}

/*
================
Boss

One boss of an event: the monster and the one place it stands at. Label is
what the world map writes under its mark; Place is how a notice names the
spot ("north of Hotan").
================
*/
type Boss struct {
	Codename string
	RegionID uint16
	X, Z     float64
	Label    string
	Place    string
}

/*
================
Table

The loaded events, by kind.
================
*/
type Table struct {
	events map[Kind]*Event
}

/*
================
Sources

What the tables are checked against: Monster answers whether a codename is
a monster the shard can create.
================
*/
type Sources struct {
	Monster func(codename string) bool
}

/*
================
EnabledFromEnv

Whether the setting runs the events. Unset and "off" are the original
game; anything else but "on" is an error, so a typo never ships the other
rule silently.
================
*/
func EnabledFromEnv() (bool, error) {
	switch value := strings.ToLower(strings.TrimSpace(os.Getenv(EnvWorldBoss))); value {
	case "", "0", "off", "false":
		return false, nil
	case "1", "on", "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s=%q is not on or off", EnvWorldBoss, value)
	}
}

/*
================
Load

Reads and validates the event and boss tables of dir. read decodes one
text table.
================
*/
func Load(dir string, sources Sources, read func(path string) [][]string) (*Table, error) {
	for _, name := range [...]string{EventTableFile, BossTableFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("worldboss: %s is on but %s is missing", EnvWorldBoss, name)
			}
			return nil, fmt.Errorf("worldboss: %s: %w", name, err)
		}
	}
	return Compile(read(filepath.Join(dir, EventTableFile)), read(filepath.Join(dir, BossTableFile)), sources)
}

/*
================
Compile

The events from decoded rows of the two tables. Every event in service
needs at least one boss; a boss of an event that is not in service is an
error, so a switched-off event takes its rows with it on purpose.
================
*/
func Compile(eventRows, bossRows [][]string, sources Sources) (*Table, error) {
	table := &Table{events: map[Kind]*Event{}}
	for _, cols := range eventRows {
		if !inService(cols) {
			continue
		}
		event, err := compileEvent(cols)
		if err != nil {
			return nil, err
		}
		if table.events[event.Kind] != nil {
			return nil, fmt.Errorf("worldboss: %s has two rows for %s", EventTableFile, event.Kind)
		}
		table.events[event.Kind] = &event
	}
	if len(table.events) == 0 {
		return nil, fmt.Errorf("worldboss: %s has no row in service", EventTableFile)
	}
	for _, cols := range bossRows {
		if !inService(cols) {
			continue
		}
		kind, boss, err := compileBoss(cols, sources)
		if err != nil {
			return nil, err
		}
		event := table.events[kind]
		if event == nil {
			return nil, fmt.Errorf("worldboss: %s row %q belongs to %s, which %s does not run", BossTableFile, strings.Join(cols, " "), kind, EventTableFile)
		}
		if len(event.Bosses) == maxBosses {
			return nil, fmt.Errorf("worldboss: %s has more than %d bosses for %s", BossTableFile, maxBosses, kind)
		}
		event.Bosses = append(event.Bosses, boss)
	}
	for kind, event := range table.events {
		if len(event.Bosses) == 0 {
			return nil, fmt.Errorf("worldboss: %s names no boss for %s", BossTableFile, kind)
		}
	}
	return table, nil
}

/*
================
compileEvent

One row of the event table, cell by cell.
================
*/
func compileEvent(cols []string) (Event, error) {
	refuse := func(format string, args ...any) (Event, error) {
		return Event{}, fmt.Errorf("worldboss: %s row %q: %s", EventTableFile, strings.Join(cols, " "), fmt.Sprintf(format, args...))
	}
	if len(cols) < eventColumns {
		return refuse("has %d of %d columns", len(cols), eventColumns)
	}
	number := func(index int, name string, low, high int) (int, error) {
		return cellNumber(EventTableFile, cols, index, name, low, high)
	}
	var event Event
	var err error
	if event.Kind, err = cellKind(EventTableFile, cols, 1); err != nil {
		return Event{}, err
	}
	event.Title = strings.TrimSpace(cols[2])
	if event.Title == "" || len(event.Title) > maxTitle {
		return refuse("the name is empty or longer than %d letters", maxTitle)
	}
	if event.Weekday, err = number(3, "weekday", everyDay, lastWeekday); err != nil {
		return Event{}, err
	}
	for _, part := range strings.Split(cols[4], ",") {
		minute, ok := minuteOfDay(part)
		if !ok {
			return refuse("time %q is not hh:mm", strings.TrimSpace(part))
		}
		if len(event.Times) > 0 && minute <= event.Times[len(event.Times)-1] {
			return refuse("the times are not in ascending order")
		}
		event.Times = append(event.Times, minute)
	}
	if len(event.Times) > maxTimes {
		return refuse("more than %d times", maxTimes)
	}
	if event.MinLevel, err = number(5, "minimum level", 1, MaxLevel); err != nil {
		return Event{}, err
	}
	if event.StayMinutes, err = number(6, "stay minutes", MinStayMinutes, MaxStayMinutes); err != nil {
		return Event{}, err
	}
	if event.WarnMinutes, err = number(7, "warn minutes", 0, MaxStayMinutes); err != nil {
		return Event{}, err
	}
	if event.LeaveMinutes, err = number(8, "leave minutes", 0, event.StayMinutes-1); err != nil {
		return Event{}, err
	}
	radius, err := number(9, "reward radius", 1, MaxRadius)
	if err != nil {
		return Event{}, err
	}
	event.Radius = float64(radius)
	// One boss of an event stands at a time: the next spawn must not come
	// before the last one has left.
	gap := minutesPerDay - event.Times[len(event.Times)-1] + event.Times[0]
	if event.Weekday != everyDay {
		gap += (daysPerWeek - 1) * minutesPerDay
	}
	for index := 1; index < len(event.Times); index++ {
		gap = min(gap, event.Times[index]-event.Times[index-1])
	}
	if event.StayMinutes > gap {
		return refuse("a boss stays %d minutes but the next one comes after %d", event.StayMinutes, gap)
	}
	return event, nil
}

/*
================
compileBoss

One row of the boss table, cell by cell.
================
*/
func compileBoss(cols []string, sources Sources) (Kind, Boss, error) {
	refuse := func(format string, args ...any) (Kind, Boss, error) {
		return "", Boss{}, fmt.Errorf("worldboss: %s row %q: %s", BossTableFile, strings.Join(cols, " "), fmt.Sprintf(format, args...))
	}
	if len(cols) < bossColumns {
		return refuse("has %d of %d columns", len(cols), bossColumns)
	}
	kind, err := cellKind(BossTableFile, cols, 1)
	if err != nil {
		return "", Boss{}, err
	}
	boss := Boss{Codename: strings.ToUpper(strings.TrimSpace(cols[2])), Label: strings.TrimSpace(cols[6]), Place: strings.TrimSpace(cols[7])}
	if sources.Monster == nil || !sources.Monster(boss.Codename) {
		return refuse("%q is not a monster of this shard", boss.Codename)
	}
	region, err := strconv.ParseInt(strings.TrimSpace(cols[3]), 10, 32)
	if err != nil || region <= 0 || region > 0x7fff {
		return refuse("region %q is not a region of the open map", cols[3])
	}
	boss.RegionID = uint16(region)
	for offset, into := range [...]*float64{&boss.X, &boss.Z} {
		cell := cols[4+offset]
		value, err := strconv.ParseFloat(strings.TrimSpace(cell), 64)
		if err != nil || value < 0 || value > regionUnits {
			return refuse("position %q is not a number from 0 to %d", cell, regionUnits)
		}
		*into = value
	}
	if boss.Label == "" || len(boss.Label) > maxLabel {
		return refuse("the map label is empty or longer than %d letters", maxLabel)
	}
	if boss.Place == "" || len(boss.Place) > maxPlace {
		return refuse("the place is empty or longer than %d letters", maxPlace)
	}
	return kind, boss, nil
}

/*
================
Table.Event

The event of kind; nil when the shard does not run it.
================
*/
func (t *Table) Event(kind Kind) *Event {
	if t == nil {
		return nil
	}
	return t.events[kind]
}

/*
================
Table.Codenames

Every monster the boss table names, once each.
================
*/
func (t *Table) Codenames() []string {
	seen := map[string]bool{}
	var names []string
	for _, kind := range Kinds {
		event := t.Event(kind)
		if event == nil {
			continue
		}
		for _, boss := range event.Bosses {
			if !seen[boss.Codename] {
				seen[boss.Codename] = true
				names = append(names, boss.Codename)
			}
		}
	}
	return names
}

/*
================
Event.Period

The day (daily event) or week (weekly event) now belongs to: the span in
which an account is paid once. A week begins on Monday 00:00 UTC.
================
*/
func (e *Event) Period(now time.Time) int64 {
	day := now.UTC().Unix() / secondsPerDay
	if e.Kind == Weekly {
		return (day + mondayShift) / daysPerWeek
	}
	return day
}

/*
================
Event.PeriodEnd

When the span now belongs to is over and an account can be paid again.
================
*/
func (e *Event) PeriodEnd(now time.Time) time.Time {
	if e.Kind == Weekly {
		return time.Unix(((e.Period(now)+1)*daysPerWeek-mondayShift)*secondsPerDay, 0).UTC()
	}
	return time.Unix((e.Period(now)+1)*secondsPerDay, 0).UTC()
}

/*
================
Event.runsOn

Whether the event has spawns on the UTC day that begins at dayStart.
================
*/
func (e *Event) runsOn(dayStart time.Time) bool {
	if e.Weekday == everyDay {
		return true
	}
	weekday := int(dayStart.Weekday())
	if weekday == 0 {
		weekday = lastWeekday
	}
	return weekday == e.Weekday
}

/*
================
Event.Current

The latest spawn that is not after now; false when the event never ran a
spawn in the last eight days.
================
*/
func (e *Event) Current(now time.Time) (time.Time, bool) {
	now = now.UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for range daysPerWeek + 1 {
		if e.runsOn(dayStart) {
			for index := len(e.Times) - 1; index >= 0; index-- {
				if at := dayStart.Add(time.Duration(e.Times[index]) * time.Minute); !at.After(now) {
					return at, true
				}
			}
		}
		dayStart = dayStart.AddDate(0, 0, -1)
	}
	return time.Time{}, false
}

/*
================
Event.Next

The first spawn after now.
================
*/
func (e *Event) Next(now time.Time) time.Time {
	now = now.UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for range daysPerWeek + 1 {
		if e.runsOn(dayStart) {
			for _, minute := range e.Times {
				if at := dayStart.Add(time.Duration(minute) * time.Minute); at.After(now) {
					return at
				}
			}
		}
		dayStart = dayStart.AddDate(0, 0, 1)
	}
	// Unreachable: every event runs on at least one weekday.
	return now.AddDate(0, 0, daysPerWeek)
}

/*
================
Event.Stay

How long a boss of the event stands when nobody kills it.
================
*/
func (e *Event) Stay() time.Duration {
	return time.Duration(e.StayMinutes) * time.Minute
}

/*
================
Event.Schedule

The event's times for a reader: "02:00 10:00 18:00 UTC", with the weekday
in front for an event of one day. More than four times are counted, not
listed.
================
*/
func (e *Event) Schedule() string {
	parts := make([]string, 0, len(e.Times)+2)
	if e.Weekday != everyDay {
		parts = append(parts, time.Weekday(e.Weekday % daysPerWeek).String()[:3])
	}
	if len(e.Times) > maxListedTimes {
		// Too many to list in a table cell: the count says it.
		return strings.Join(append(parts, fmt.Sprintf("%d times a day", len(e.Times))), " ")
	}
	for _, minute := range e.Times {
		parts = append(parts, fmt.Sprintf("%02d:%02d", minute/60, minute%60))
	}
	return strings.Join(append(parts, "UTC"), " ")
}

/*
================
inService

A row whose first cell is "1"; comment and header lines never are.
================
*/
func inService(cols []string) bool {
	return len(cols) > 0 && strings.TrimSpace(cols[0]) == "1"
}

/*
================
cellNumber

One whole-number cell inside its bounds.
================
*/
func cellNumber(file string, cols []string, index int, name string, low, high int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(cols[index]))
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("worldboss: %s row %q: %s %q is not a number from %d to %d",
			file, strings.Join(cols, " "), name, cols[index], low, high)
	}
	return value, nil
}

/*
================
cellKind

The event cell of a row: DAILY or WEEKLY.
================
*/
func cellKind(file string, cols []string, index int) (Kind, error) {
	switch kind := Kind(strings.ToUpper(strings.TrimSpace(cols[index]))); kind {
	case Daily, Weekly:
		return kind, nil
	}
	return "", fmt.Errorf("worldboss: %s row %q: event is %s or %s, not %q", file, strings.Join(cols, " "), Daily, Weekly, cols[index])
}

/*
================
minuteOfDay

"hh:mm" as a minute of the day.
================
*/
func minuteOfDay(text string) (int, bool) {
	hour, minute, found := strings.Cut(strings.TrimSpace(text), ":")
	h, errHour := strconv.Atoi(hour)
	m, errMinute := strconv.Atoi(minute)
	if !found || errHour != nil || errMinute != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
