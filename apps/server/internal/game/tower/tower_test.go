/*
===========================================================================

tower_test.go - the floor table and the climb's programme

Both settings of SRO_SR_CLASSIC_TOWER, the table's checks, the strength a
row gives each of its floors, and a climb played against the clock: two
monsters for every kill, a cleared floor, the three ways a climb ends and what it has secured.

===========================================================================
*/

package tower

import (
	"strings"
	"testing"
	"time"
)

// known is the monster source of the tests: two monsters and a boss.
var known = Sources{Monster: func(codename string) bool {
	return codename == "MOB_A" || codename == "MOB_B" || codename == "MOB_BOSS"
}}

/*
================
table

Rows from lines of cells separated by "|".
================
*/
func table(lines ...string) [][]string {
	rows := make([][]string, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, strings.Split(line, "|"))
	}
	return rows
}

/*
================
TestParseEnabled
================
*/
func TestParseEnabled(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, "on": true, " ON ": true, "1": true} {
		got, err := ParseEnabled(text)
		if err != nil || got != want {
			t.Errorf("ParseEnabled(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	if _, err := ParseEnabled("yes please"); err == nil {
		t.Error("a malformed setting was accepted")
	}
}

/*
================
TestCompileFloors

A row gives its first floor the written strength and every further floor
"plus per floor" more; comment rows and rows out of service never count.
================
*/
func TestCompileFloors(t *testing.T) {
	tower, err := Compile(table(
		"// service|floor from|floor to|monsters|count|hp|damage|plus|seconds|boss|boss hp",
		"1|1|4|MOB_A, mob_b|100|100|100|10|180|xxx|100",
		"1|5|5|MOB_A|80|200|150|0|240|MOB_BOSS|5",
		"0|6|9|MOB_A|80|200|150|0|240|xxx|100",
	), known)
	if err != nil {
		t.Fatal(err)
	}
	if tower.Last() != 5 {
		t.Fatalf("last floor = %d, want 5", tower.Last())
	}
	third, ok := tower.Floor(3)
	if !ok || third.HPPercent != 120 || third.DamagePercent != 120 || third.Count != 100 || third.Seconds != 180 {
		t.Errorf("floor 3 = %+v", third)
	}
	if len(third.Monsters) != 2 || third.Monsters[1] != "MOB_B" || len(third.Boss) != 0 {
		t.Errorf("floor 3 monsters = %v, boss = %v", third.Monsters, third.Boss)
	}
	fifth, _ := tower.Floor(5)
	if fifth.HPPercent != 200 || fifth.DamagePercent != 150 || len(fifth.Boss) != 1 || fifth.BossHPPercent != 5 {
		t.Errorf("floor 5 = %+v", fifth)
	}
	if _, ok := tower.Floor(6); ok {
		t.Error("a floor above the last was answered")
	}
	if names := tower.Codenames(); len(names) != 3 {
		t.Errorf("codenames = %v", names)
	}
}

/*
================
TestCompileRefuses

Every fault of the table fails the start and names its cause.
================
*/
func TestCompileRefuses(t *testing.T) {
	cases := map[string][]string{
		"no row in service":         {"0|1|1|MOB_A|10|100|100|0|60|xxx|100"},
		"has no row for floor 2":    {"1|1|1|MOB_A|10|100|100|0|60|xxx|100", "1|3|3|MOB_A|10|100|100|0|60|xxx|100"},
		"two rows for floor 2":      {"1|1|2|MOB_A|10|100|100|0|60|xxx|100", "1|2|3|MOB_A|10|100|100|0|60|xxx|100"},
		"not a monster":             {"1|1|1|MOB_NOBODY|10|100|100|0|60|xxx|100"},
		"names no monster":          {"1|1|1| |10|100|100|0|60|xxx|100"},
		"count":                     {"1|1|1|MOB_A|0|100|100|0|60|xxx|100"},
		"seconds":                   {"1|1|1|MOB_A|10|100|100|0|5|xxx|100"},
		"floor to":                  {"1|4|2|MOB_A|10|100|100|0|60|xxx|100"},
		"has 10 of 11 columns":      {"1|1|1|MOB_A|10|100|100|0|60|xxx"},
		"boss names \"MOB_NOBODY\"": {"1|1|1|MOB_A|10|100|100|0|60|MOB_NOBODY|100"},
	}
	for want, lines := range cases {
		_, err := Compile(table(lines...), known)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error naming %q, got %v", want, err)
		}
	}
}

/*
================
TestStrengthStopsAtItsBound
================
*/
func TestStrengthStopsAtItsBound(t *testing.T) {
	tower, err := Compile(table("1|1|200|MOB_A|10|9999000|100|100000|60|xxx|100"), known)
	if err != nil {
		t.Fatal(err)
	}
	if floor, _ := tower.Floor(200); floor.HPPercent != MaxPercent {
		t.Errorf("hp percent = %d, want the bound %d", floor.HPPercent, MaxPercent)
	}
}

/*
================
TestClimb

A climb of two floors of twelve monsters: the countdown, the first group,
two more for every kill until the floor's count is reached, the floor
passed once all are sent and dead, the next floor's own clock, and the
top of the table.
================
*/
func TestClimb(t *testing.T) {
	floor := Floor{Number: 1, Count: 12, Seconds: 60}
	run := New(0)
	if step := run.Advance(0, floor, 0, false, 2); step.Countdown != FirstCountdownMs/1000 || step.Spawn != 0 {
		t.Fatalf("first look = %+v, want the countdown at its first second", step)
	}
	if step := run.Advance(500, floor, 0, false, 2); step.Countdown != 0 {
		t.Errorf("the same second was announced twice: %+v", step)
	}
	now := int64(FirstCountdownMs)
	if step := run.Advance(now, floor, 0, false, 2); step.Spawn != OpeningSize {
		t.Fatalf("first group = %+v, want %d", step, OpeningSize)
	}
	if step := run.Advance(now+100, floor, OpeningSize, false, 2); step.Spawn != 0 {
		t.Errorf("monsters came without a kill: %+v", step)
	}
	run.Kill()
	if step := run.Advance(now+200, floor, OpeningSize-1, false, 2); step.Spawn != PerKill {
		t.Fatalf("after one kill = %+v, want %d more", step, PerKill)
	}
	run.Kill()
	run.Kill()
	if step := run.Advance(now+300, floor, OpeningSize-1, false, 2); step.Spawn != 2 {
		t.Fatalf("after two more kills = %+v, want the 2 the floor still owes", step)
	}
	if step := run.Advance(now+400, floor, 3, false, 2); step.Cleared != 0 || step.Spawn != 0 {
		t.Errorf("a floor with living monsters moved on: %+v", step)
	}
	for range 9 {
		run.Kill()
	}
	step := run.Advance(now+500, floor, 0, false, 2)
	if step.Cleared != 1 || step.Ended != Running || run.Floor != 2 || run.Passed != 1 || run.Kills != 12 {
		t.Fatalf("after floor 1: step %+v, run %+v", step, run)
	}
	second := Floor{Number: 2, Count: 12, Seconds: 60}
	if left := run.RemainingMs(now+500, second); left != 60000 {
		t.Errorf("clock during the countdown = %d, want the whole 60000", left)
	}
	now += 500 + NextCountdownMs
	if step := run.Advance(now, second, 0, false, 2); step.Spawn != OpeningSize {
		t.Fatalf("floor 2 first group = %+v: the kills of floor 1 must not count for it", step)
	}
	for range 12 {
		run.Kill()
	}
	if step := run.Advance(now+100, second, 0, false, 2); step.Spawn != 12-OpeningSize {
		t.Fatalf("floor 2 rest = %+v", step)
	}
	if step := run.Advance(now+200, second, 0, false, 2); step.Ended != EndTop || step.Cleared != 2 {
		t.Errorf("the last floor passed = %+v, want the top", step)
	}
}

/*
================
TestClimbEnds

Death ends a climb after the fall; the clock ends it when it runs out; monsters
that found no ground are owed again.
================
*/
func TestClimbEnds(t *testing.T) {
	floor := Floor{Number: 1, Count: 100, Seconds: 30}
	run := New(0)
	// The fallen player lies for DeathReturnMs before the climb ends, and
	// nothing brings the climb back in between.
	if step := run.Advance(100, floor, 0, true, 9); step.Ended != Running {
		t.Errorf("the climb ended the moment the player fell: %+v", step)
	}
	if step := run.Advance(100+DeathReturnMs-1, floor, 0, false, 9); step.Ended != Running || step.Spawn != 0 {
		t.Errorf("before the fall is over = %+v", step)
	}
	if step := run.Advance(100+DeathReturnMs, floor, 0, false, 9); step.Ended != EndDeath {
		t.Errorf("a dead player's climb = %+v", step)
	}
	run = New(0)
	start := int64(FirstCountdownMs)
	run.Advance(start, floor, 0, false, 9)
	if step := run.Advance(start+29999, floor, 8, false, 9); step.Ended != Running {
		t.Errorf("the clock ended early: %+v", step)
	}
	if step := run.Advance(start+30000, floor, 8, false, 9); step.Ended != EndTime {
		t.Errorf("the clock did not end the climb: %+v", step)
	}
	run = New(0)
	run.Advance(start, floor, 0, false, 9)
	run.Unsend(3)
	if step := run.Advance(start+100, floor, OpeningSize-3, false, 9); step.Spawn != 3 {
		t.Fatalf("the three that found no ground were not sent again: %+v", step)
	}
}

/*
================
TestArenaNeverOverfills

The arena never holds more than MaxAlive, however fast the player kills,
and an empty arena is always sent its next monsters, even when a death
was not counted.
================
*/
func TestArenaNeverOverfills(t *testing.T) {
	floor := Floor{Number: 1, Count: 100, Seconds: 300}
	run := New(0)
	start := int64(FirstCountdownMs)
	run.Advance(start, floor, 0, false, 9)
	for range 30 {
		run.Kill()
	}
	if step := run.Advance(start+100, floor, MaxAlive-3, false, 9); step.Spawn != 3 {
		t.Errorf("into a nearly full arena = %+v, want 3", step)
	}
	if step := run.Advance(start+200, floor, MaxAlive, false, 9); step.Spawn != 0 {
		t.Errorf("into a full arena = %+v, want none", step)
	}
	lonely := New(0)
	lonely.Advance(start, floor, 0, false, 9)
	if step := lonely.Advance(start+100, floor, 0, false, 9); step.Spawn != PerKill {
		t.Errorf("an empty arena with uncounted deaths = %+v, want %d", step, PerKill)
	}
}

/*
================
TestSecured

What a climb has secured is the last fifth floor passed: dying on floor 27 pays
floor 25, below floor 5 nothing.
================
*/
func TestSecured(t *testing.T) {
	for passed, want := range map[int]int{0: 0, 4: 0, 5: 5, 9: 5, 10: 10, 26: 25, 199: 195} {
		run := Run{Passed: passed}
		if got := run.Secured(); got != want {
			t.Errorf("passed %d secures %d, want %d", passed, got, want)
		}
	}
}

/*
================
TestState

The state names the floor's strength and counts the clock from the
floor's first wave.
================
*/
func TestState(t *testing.T) {
	floor := Floor{Number: 1, Count: 10, Seconds: 60, HPPercent: 250}
	run := New(0)
	state := run.State(4000, floor)
	if state.Floor != 1 || state.CountdownMs != FirstCountdownMs-4000 || state.RemainingMs != 60000 || state.HPPercent != 250 {
		t.Errorf("state during the countdown = %+v", state)
	}
	run.Advance(FirstCountdownMs, floor, 0, false, 9)
	state = run.State(FirstCountdownMs+15000, floor)
	if state.CountdownMs != 0 || state.RemainingMs != 45000 {
		t.Errorf("state in the fight = %+v", state)
	}
	if payload := string(EncodeState(state)); !strings.Contains(payload, `"version":1`) || !strings.Contains(payload, `"hpPercent":250`) {
		t.Errorf("payload = %s", payload)
	}
}

/*
================
clearFloor

Plays floor to its end on run from now: every monster sent and killed, the
boss too when the floor has one. The step that passed the floor and its
time.
================
*/
func clearFloor(t *testing.T, run *Run, floor Floor, now int64, last int) (Step, int64) {
	t.Helper()
	alive := 0
	for range 10 * floor.Count {
		now += 100
		step := run.Advance(now, floor, alive, false, last)
		if step.Cleared != 0 || step.Ended != Running {
			return step, now
		}
		alive += step.Spawn
		if step.Boss {
			alive++
		}
		for ; alive > 0; alive-- {
			run.Kill()
		}
	}
	t.Fatalf("floor %d never ended", floor.Number)
	return Step{}, now
}

/*
================
TestBossClosesEveryFifthFloor

The table's boss stands on the fifth floors of its row only. It comes when
the floor's last monster is dead, once, on the floor's clock; the floor is
passed when it is dead, and a boss that found no ground comes again.
================
*/
func TestBossClosesEveryFifthFloor(t *testing.T) {
	floors, err := Compile(table("1|1|10|MOB_A|4|100|100|0|60|MOB_BOSS,MOB_A|2"), known)
	if err != nil {
		t.Fatal(err)
	}
	for number, want := range map[int]int{1: 0, 4: 0, 5: 2, 6: 0, 10: 2} {
		floor, _ := floors.Floor(number)
		if len(floor.Boss) != want || floor.BossHPPercent != 2 {
			t.Errorf("floor %d: boss %v at %d percent, want %d names at 2", number, floor.Boss, floor.BossHPPercent, want)
		}
	}
	fifth, _ := floors.Floor(5)
	run := Run{Floor: 5, Passed: 4}
	run.Advance(0, fifth, 0, false, 10)
	for range fifth.Count {
		run.Kill()
	}
	step := run.Advance(100, fifth, 0, false, 10)
	if !step.Boss || step.Cleared != 0 || !run.State(100, fifth).Boss || run.State(100, fifth).HPPercent != 2 {
		t.Fatalf("the floor's last monster died: %+v, state %+v, want the boss", step, run.State(100, fifth))
	}
	run.UnsendBoss()
	if step := run.Advance(200, fifth, 0, false, 10); !step.Boss {
		t.Fatalf("a boss without ground did not come again: %+v", step)
	}
	if step := run.Advance(300, fifth, 1, false, 10); step.Boss || step.Cleared != 0 || step.Spawn != 0 {
		t.Errorf("with the boss alive = %+v, want nothing", step)
	}
	if step := run.Advance(60000, fifth, 1, false, 10); step.Ended != EndTime {
		t.Errorf("the boss outlived the floor's clock: %+v, want the end", step)
	}
	run = Run{Floor: 5, Passed: 4}
	if step, _ := clearFloor(t, &run, fifth, 0, 10); step.Cleared != 5 || !step.Break {
		t.Errorf("the boss died: %+v, want floor 5 passed and a rest", step)
	}
}

/*
================
TestRestAfterEveryFifthFloor

After a fifth floor the climb rests: nothing comes and no clock ends it
while the player decides. Going on starts the next floor; leaving, or not
deciding in time, ends the climb with what is secured. A word outside a
rest counts for nothing, and the table's last floor has no rest.
================
*/
func TestRestAfterEveryFifthFloor(t *testing.T) {
	floor := Floor{Number: 5, Count: 4, Seconds: 30}
	rest := func() (Run, int64) {
		run := Run{Floor: 5, Passed: 4}
		step, now := clearFloor(t, &run, floor, 0, 10)
		if !step.Break || step.Cleared != 5 || !run.Resting() || run.Floor != 5 || run.Secured() != 5 {
			t.Fatalf("after floor 5: step %+v, run %+v, want a rest on floor 5", step, run)
		}
		return run, now
	}
	run, now := rest()
	if state := run.State(now+1000, floor); state.BreakMs != BreakMs-1000 || state.CountdownMs != 0 || state.Floor != 5 {
		t.Errorf("state at a rest = %+v", state)
	}
	if step := run.Advance(now+BreakMs-1, floor, 0, false, 10); step != (Step{}) {
		t.Errorf("a rest did something: %+v", step)
	}
	if !run.Continue(now+2000) || run.Resting() || run.Floor != 6 {
		t.Fatalf("going on left the run at %+v", run)
	}
	if run.Continue(now+2000) || run.Leave() {
		t.Error("a word outside a rest counted")
	}
	sixth := Floor{Number: 6, Count: 4, Seconds: 30}
	if step := run.Advance(now+2000+NextCountdownMs, sixth, 0, false, 10); step.Spawn != 4 {
		t.Errorf("floor 6 after the rest = %+v, want its monsters", step)
	}

	run, now = rest()
	if !run.Leave() || run.Continue(now) {
		t.Fatal("leaving did not hold")
	}
	if step := run.Advance(now+100, floor, 0, false, 10); step.Ended != EndLeft {
		t.Errorf("after the word to leave = %+v", step)
	}

	run, now = rest()
	if step := run.Advance(now+BreakMs, floor, 0, false, 10); step.Ended != EndLeft {
		t.Errorf("a rest nobody ended = %+v, want the player taken out", step)
	}

	run, now = rest()
	run.Advance(now+100, floor, 0, true, 10)
	if step := run.Advance(now+100+DeathReturnMs, floor, 0, true, 10); step.Ended != EndDeath {
		t.Errorf("a death at a rest = %+v", step)
	}

	top := Run{Floor: 5, Passed: 4}
	if step, _ := clearFloor(t, &top, floor, 0, 5); step.Ended != EndTop || step.Break {
		t.Errorf("the table's last floor = %+v, want the top without a rest", step)
	}
}

/*
================
TestChoiceBody
================
*/
func TestChoiceBody(t *testing.T) {
	for _, body := range [][]byte{nil, {0}, {3}, {1, 0}} {
		if _, ok := DecodeChoice(body); ok {
			t.Errorf("choice %v was accepted", body)
		}
	}
	if choice, ok := DecodeChoice([]byte{ChoiceLeave}); !ok || choice != ChoiceLeave {
		t.Error("the word to leave was not read")
	}
}

/*
================
TestDailyClimbs

A day's climbs are counted per UTC day: the limit refuses, the next day
starts anew, and a refund gives back only a climb of the same day.
================
*/
func TestDailyClimbs(t *testing.T) {
	now := time.Unix(20000*secondsPerDay+3600, 0)
	day, climbs := int32(0), uint8(0)
	for want := uint8(1); want <= 3; want++ {
		var ok bool
		if day, climbs, ok = AdmitClimb(day, climbs, 3, now); !ok || climbs != want || day != 20000 {
			t.Fatalf("climb %d: day %d, count %d, admitted %v", want, day, climbs, ok)
		}
	}
	if _, _, ok := AdmitClimb(day, climbs, 3, now); ok {
		t.Error("a fourth climb was admitted")
	}
	if got := ClimbsUsed(day, climbs, now); got != 3 {
		t.Errorf("used today = %d, want 3", got)
	}
	tomorrow := now.Add(24 * time.Hour)
	if got := ClimbsUsed(day, climbs, tomorrow); got != 0 {
		t.Errorf("used on the next day = %d, want 0", got)
	}
	if nextDay, next, ok := AdmitClimb(day, climbs, 3, tomorrow); !ok || next != 1 || nextDay != 20001 {
		t.Errorf("the next day's first climb = day %d, count %d, admitted %v", nextDay, next, ok)
	}
	if got := RefundClimb(day, climbs, day); got != 2 {
		t.Errorf("refund = %d, want 2", got)
	}
	if got := RefundClimb(day+1, 1, day); got != 1 {
		t.Errorf("a later day's count was refunded: %d", got)
	}
	if left := NextDay(now).Sub(now); left != 23*time.Hour {
		t.Errorf("the day turns in %s, want 23h", left)
	}
}

/*
================
rewardTable

The first tiers as a table: plain pieces and a potion from floor
5, more and better from floor 10, and Seal of Star mixed in from floor 25.
================
*/
func rewardTable(t *testing.T) *Rewards {
	t.Helper()
	rewards, err := CompileRewards(table(
		"// service|tier floor|kind|item|count from|count to|plus from|plus to|chance",
		"1|5|EQUIPMENT|NORMAL|1|3|0|3|100",
		"1|5|ITEM|ITEM_POTION|50|50|0|0|100",
		"1|10|EQUIPMENT|NORMAL|2|7|0|5|100",
		"1|25|EQUIPMENT|NORMAL|5|13|3|7|100",
		"1|25|EQUIPMENT|star|1|1|0|3|25",
		"1|25|ITEM|ITEM_POTION|100|200|0|0|100",
		"0|30|ITEM|ITEM_UNKNOWN|1|1|0|0|100",
	), RewardSources{Item: func(codename string) bool { return codename == "ITEM_POTION" }})
	if err != nil {
		t.Fatal(err)
	}
	return rewards
}

/*
================
TestRewardTiers

A secured floor pays the rows of the highest tier not above it, and only
those; below the first tier and without a table nothing is paid.
================
*/
func TestRewardTiers(t *testing.T) {
	rewards := rewardTable(t)
	for secured, want := range map[int]int{0: 0, 5: 2, 10: 1, 15: 1, 20: 1, 25: 3, 195: 3} {
		if got := len(rewards.Tier(secured)); got != want {
			t.Errorf("secured floor %d pays %d rows, want %d", secured, got, want)
		}
	}
	var none *Rewards
	if none.Tier(50) != nil || none.Roll(50, func(int) int { return 0 }) != nil || none.Summary(50) != "" {
		t.Error("a tower without a reward table pays something")
	}
	for secured, want := range map[int]string{
		0:  "",
		5:  "1-3 items (+0 to +3), supplies",
		10: "2-7 items (+0 to +5)",
		25: "5-13 items (+3 to +7), Seal of Star chance, supplies",
	} {
		if got := rewards.Summary(secured); got != want {
			t.Errorf("summary of floor %d = %q, want %q", secured, got, want)
		}
	}
}

/*
================
TestRewardRoll

Every row is rolled on its own: the count and each piece's plus stay
inside the row, a row whose chance fails pays nothing, and a named item
is one stack.
================
*/
func TestRewardRoll(t *testing.T) {
	rewards := rewardTable(t)
	low := rewards.Roll(5, func(int) int { return 0 })
	if len(low) != 2 || !low[0].Equipment || low[0].Plus != 0 || low[1] != (RewardPick{Codename: "ITEM_POTION", Count: 50}) {
		t.Fatalf("lowest roll of floor 5 = %+v", low)
	}
	high := rewards.Roll(5, func(n int) int { return n - 1 })
	if len(high) != 4 || high[0].Plus != 3 || high[2].Plus != 3 || high[0].Star {
		t.Fatalf("highest roll of floor 5 = %+v", high)
	}
	// Floor 25 with the star row's chance failing (99 of 100) and passing (0).
	missed := rewards.Roll(25, func(n int) int { return n - 1 })
	for _, pick := range missed {
		if pick.Star {
			t.Fatalf("a failed chance paid a Seal of Star piece: %+v", missed)
		}
	}
	if len(missed) != 13+1 || missed[13].Count != 200 {
		t.Fatalf("floor 25 without luck = %d picks, last %+v", len(missed), missed[len(missed)-1])
	}
	lucky := rewards.Roll(25, func(int) int { return 0 })
	if len(lucky) != 5+1+1 || !lucky[5].Star || !lucky[5].Equipment || lucky[0].Plus != 3 {
		t.Fatalf("floor 25 with luck = %+v", lucky)
	}
}

/*
================
TestRewardTableRefuses

A wrong row stops the start and names itself.
================
*/
func TestRewardTableRefuses(t *testing.T) {
	sources := RewardSources{Item: func(codename string) bool { return codename == "ITEM_POTION" }}
	for name, line := range map[string]string{
		"a tier that is no fifth floor": "1|7|ITEM|ITEM_POTION|1|1|0|0|100",
		"an unknown kind":               "1|5|GOLD|ITEM_POTION|1|1|0|0|100",
		"an unknown item":               "1|5|ITEM|ITEM_NOPE|1|1|0|0|100",
		"an unknown seal":               "1|5|EQUIPMENT|MOON|1|1|0|0|100",
		"a count that runs backwards":   "1|5|EQUIPMENT|NORMAL|3|1|0|0|100",
		"a plus that runs backwards":    "1|5|EQUIPMENT|NORMAL|1|1|4|2|100",
		"a plus on a named item":        "1|5|ITEM|ITEM_POTION|1|1|0|2|100",
		"a chance of nothing":           "1|5|ITEM|ITEM_POTION|1|1|0|0|0",
		"a short row":                   "1|5|ITEM|ITEM_POTION|1|1|0|0",
	} {
		if _, err := CompileRewards(table(line), sources); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := CompileRewards(table("// nothing in service"), sources); err == nil {
		t.Error("an empty table was accepted")
	}
}

/*
================
TestResultState

A result carries its reward lines inside the bounds the client accepts.
================
*/
func TestResultState(t *testing.T) {
	state := State{Floor: 7, Passed: 6, Secured: 5, HPPercent: 100, Result: ResultDeath, ID: 99, CloseMs: 20000,
		Reward:  strings.Repeat("x", 300),
		Rewards: []RewardLine{{Name: strings.Repeat("\u00e4", 200), Count: 1, Plus: 3, Where: RewardStored}}}
	payload := string(EncodeState(state))
	for _, want := range []string{`"result":"DEATH"`, `"id":99`, `"closeMs":20000`, `"plus":3`, `"where":"STORAGE"`} {
		if !strings.Contains(payload, want) {
			t.Errorf("payload lacks %s: %s", want, payload)
		}
	}
	if len(payload) > 600 {
		t.Errorf("texts were not cut: %d bytes", len(payload))
	}
}
