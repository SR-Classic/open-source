/*
===========================================================================

worldboss_test.go - the world bosses' tables, clock, rewards and claims

===========================================================================
*/

package worldboss

import (
	"strings"
	"testing"
	"time"
)

// The fixture's tables, one row per line, cells separated by "|".
const (
	testEvents = `1|DAILY|Daily Boss|0|02:00,10:00,18:00|50|120|15|10|1500
1|WEEKLY|World Boss|6|12:00,20:00|50|180|15|10|1500`
	testBosses = `1|DAILY|MOB_DAILYBOSS1|25223|230|120|Daily Boss|north-west of Hotan
1|DAILY|MOB_DAILYBOSS2|24716|830|1285|Daily Boss|north-east of Hotan
1|WEEKLY|MOB_WORLDBOSS|25225|80|1385|World Boss|north of Hotan`
)

// rows splits a fixture table into decoded rows.
func rows(table string) [][]string {
	var out [][]string
	for _, line := range strings.Split(table, "\n") {
		out = append(out, strings.Split(line, "|"))
	}
	return out
}

// anyMonster and anyItem accept every codename.
var (
	anyMonster = Sources{Monster: func(string) bool { return true }}
	anyItem    = RewardSources{Item: func(string) bool { return true }}
)

// at is a UTC moment of the fixture's week: 2026-11-30 is a Monday.
func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.November, day, hour, minute, 0, 0, time.UTC)
}

/*
================
compiled

The fixture's table.
================
*/
func compiled(t *testing.T) *Table {
	t.Helper()
	table, err := Compile(rows(testEvents), rows(testBosses), anyMonster)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
TestTablesNameEventsAndBosses
================
*/
func TestTablesNameEventsAndBosses(t *testing.T) {
	table := compiled(t)
	daily, weekly := table.Event(Daily), table.Event(Weekly)
	if daily == nil || weekly == nil {
		t.Fatal("an event is missing")
	}
	if len(daily.Bosses) != 2 || len(weekly.Bosses) != 1 || weekly.Bosses[0].Place != "north of Hotan" {
		t.Fatalf("bosses: daily %d, weekly %+v", len(daily.Bosses), weekly.Bosses)
	}
	if got := daily.Schedule(); got != "02:00 10:00 18:00 UTC" {
		t.Fatalf("daily schedule %q", got)
	}
	if got := weekly.Schedule(); got != "Sat 12:00 20:00 UTC" {
		t.Fatalf("weekly schedule %q", got)
	}
	if got := table.Codenames(); len(got) != 3 {
		t.Fatalf("codenames %v", got)
	}
}

/*
================
TestTablesRefuseWrongRows

Each wrong cell stops the load and names what is wrong.
================
*/
func TestTablesRefuseWrongRows(t *testing.T) {
	cases := map[string][2]string{
		"is not hh:mm":        {strings.Replace(testEvents, "02:00", "2 o'clock", 1), testBosses},
		"ascending":           {strings.Replace(testEvents, "02:00,10:00", "10:00,02:00", 1), testBosses},
		"the next one comes":  {strings.Replace(testEvents, "|50|120|", "|50|600|", 1), testBosses},
		"weekday":             {strings.Replace(testEvents, "|6|", "|8|", 1), testBosses},
		"not a monster":       {testEvents, strings.Replace(testBosses, "MOB_WORLDBOSS", "MOB_NOBODY", 1)},
		"names no boss":       {testEvents, strings.Split(testBosses, "\n")[0]},
		"does not run":        {strings.Split(testEvents, "\n")[0], testBosses},
		"position":            {testEvents, strings.Replace(testBosses, "|230|", "|2300|", 1)},
		"two rows for WEEKLY": {testEvents + "\n" + strings.Split(testEvents, "\n")[1], testBosses},
	}
	for want, tables := range cases {
		sources := anyMonster
		if want == "not a monster" {
			sources = Sources{Monster: func(codename string) bool { return codename != "MOB_NOBODY" }}
		}
		_, err := Compile(rows(tables[0]), rows(tables[1]), sources)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error with %q, got %v", want, err)
		}
	}
}

/*
================
TestDailyClock

The current spawn is the latest one not after now, across midnight; the
next one is the first after now. The day changes at 00:00 UTC.
================
*/
func TestDailyClock(t *testing.T) {
	daily := compiled(t).Event(Daily)
	current, ran := daily.Current(at(30, 1, 0))
	if !ran || !current.Equal(at(29, 18, 0)) {
		t.Fatalf("current at 01:00 is %v", current)
	}
	if next := daily.Next(at(30, 1, 0)); !next.Equal(at(30, 2, 0)) {
		t.Fatalf("next at 01:00 is %v", next)
	}
	if next := daily.Next(at(30, 18, 0)); !next.Equal(time.Date(2026, time.December, 1, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("next at 18:00 is %v", next)
	}
	if daily.Period(at(30, 23, 59)) == daily.Period(at(30, 23, 59).Add(time.Minute)) {
		t.Fatal("the day did not change at midnight")
	}
	if daily.Period(at(30, 0, 0)) != daily.Period(at(30, 23, 59)) {
		t.Fatal("one day is two periods")
	}
	if end := daily.PeriodEnd(at(30, 9, 0)); !end.Equal(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the day ends at %v", end)
	}
}

/*
================
TestWeeklyClock

The weekly event runs on its weekday only; its week runs from Monday to
Sunday, so both spawns of the Saturday are one period.
================
*/
func TestWeeklyClock(t *testing.T) {
	weekly := compiled(t).Event(Weekly)
	saturday := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	if next := weekly.Next(at(30, 9, 0)); !next.Equal(saturday.Add(12 * time.Hour)) {
		t.Fatalf("next from Monday is %v", next)
	}
	current, ran := weekly.Current(saturday.Add(21 * time.Hour))
	if !ran || !current.Equal(saturday.Add(20*time.Hour)) {
		t.Fatalf("current on Saturday evening is %v", current)
	}
	if current, _ := weekly.Current(at(30, 9, 0)); !current.Equal(at(28, 20, 0)) {
		t.Fatalf("current on Monday is %v", current)
	}
	monday, sunday := at(30, 0, 0), time.Date(2026, time.December, 6, 23, 59, 0, 0, time.UTC)
	if weekly.Period(monday) != weekly.Period(sunday) {
		t.Fatal("Monday and Sunday of one week are two periods")
	}
	if weekly.Period(monday) == weekly.Period(monday.Add(-time.Minute)) {
		t.Fatal("the week did not change on Monday 00:00")
	}
	if end := weekly.PeriodEnd(saturday); !end.Equal(time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the week ends at %v", end)
	}
}

/*
================
TestRewardsRollEveryRowOnItsOwn

Counts and plus stay inside their ranges, a group pays one of its items,
points come as one pick, and an event without rows pays nothing.
================
*/
func TestRewardsRollEveryRowOnItsOwn(t *testing.T) {
	rewards, err := CompileRewards(rows(`1|DAILY|ITEM|ITEM_ETC_HP_POTION_04|50|100|0|0|100
1|DAILY|GROUP|CHESTS|2|2|3|5|100
1|DAILY|EQUIPMENT|STAR|1|1|0|0|100
1|DAILY|EXP|xxx|1000|1000|0|0|100
1|DAILY|SP|xxx|10|20|0|0|100
1|DAILY|ITEM|ITEM_NEVER|1|1|0|0|1`), rows(`1|CHESTS|ITEM_A|1
1|CHESTS|ITEM_B|3`), anyItem)
	if err != nil {
		t.Fatal(err)
	}
	// The draw answers the highest number every time: the largest count, the
	// highest plus, the last item of a group, and no luck on a 1 percent row.
	high := func(n int) int { return n - 1 }
	picks := rewards.Roll(Daily, high)
	if len(picks) != 6 {
		t.Fatalf("picks %+v", picks)
	}
	if picks[0].Codename != "ITEM_ETC_HP_POTION_04" || picks[0].Count != 100 {
		t.Fatalf("item pick %+v", picks[0])
	}
	for _, pick := range picks[1:3] {
		if pick.Kind != RewardGroup || pick.Codename != "ITEM_B" || pick.Count != 1 || pick.Plus != 5 {
			t.Fatalf("group pick %+v", pick)
		}
	}
	if !picks[3].Equipment || !picks[3].Star {
		t.Fatalf("equipment pick %+v", picks[3])
	}
	if picks[4].Kind != RewardExp || picks[4].Count != 1000 || picks[5].Kind != RewardSP || picks[5].Count != 20 {
		t.Fatalf("points %+v %+v", picks[4], picks[5])
	}
	low := func(int) int { return 0 }
	if first := rewards.Roll(Daily, low); first[1].Codename != "ITEM_A" || first[1].Plus != 3 || first[len(first)-1].Codename != "ITEM_NEVER" {
		t.Fatalf("lowest draw %+v", first)
	}
	if got := rewards.Roll(Weekly, high); got != nil {
		t.Fatalf("an event without rows paid %+v", got)
	}
}

/*
================
TestRewardsRefuseWrongRows
================
*/
func TestRewardsRefuseWrongRows(t *testing.T) {
	cases := map[string]string{
		"has no item for group": "1|DAILY|GROUP|NOWHERE|1|1|0|0|100",
		"points have no plus":   "1|DAILY|EXP|xxx|1|1|0|3|100",
		"is not ITEM":           "1|DAILY|GOLD|xxx|1|1|0|0|100",
		"count to":              "1|DAILY|ITEM|ITEM_A|5|2|0|0|100",
		"chance percent":        "1|DAILY|ITEM|ITEM_A|1|1|0|0|0",
		"equipment is NORMAL":   "1|DAILY|EQUIPMENT|MOON|1|1|0|0|100",
	}
	for want, row := range cases {
		if _, err := CompileRewards(rows(row), nil, anyItem); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error with %q, got %v", want, err)
		}
	}
}

/*
================
TestClaimsPayOncePerPeriodAndSurviveARestart
================
*/
func TestClaimsPayOncePerPeriodAndSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	claims, err := OpenClaims(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fresh, err := claims.Pay("account", Daily, 7); !fresh || err != nil {
		t.Fatalf("first claim: %v %v", fresh, err)
	}
	if fresh, _ := claims.Pay("account", Daily, 7); fresh {
		t.Fatal("one account was paid twice in a day")
	}
	if claims.Paid("account", Weekly, 7) || claims.Paid("other", Daily, 7) {
		t.Fatal("a claim leaked to another event or account")
	}
	if err := claims.Settle("division", Weekly, 1234); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenClaims(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.Paid("account", Daily, 7) || reopened.Paid("account", Daily, 8) {
		t.Fatal("the claim did not survive, or holds for the next day")
	}
	if reopened.Settled("division", Weekly) != 1234 || reopened.Settled("division", Daily) != 0 {
		t.Fatal("the settled spawn did not survive")
	}
	if fresh, _ := reopened.Pay("account", Daily, 8); !fresh {
		t.Fatal("the next day did not pay")
	}
}
