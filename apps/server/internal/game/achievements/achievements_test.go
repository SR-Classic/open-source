/*
===========================================================================

achievements_test.go - the tables, the counting and the frames

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS). The tables are built
from rows in the test; the monsters and items they name are answered by
fakes, so no game data is needed.

===========================================================================
*/

package achievements

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opensro.online/server/internal/domain"
)

// testNow is the clock every count of these tests runs at.
const testNow = 1_700_000_000_000

// The reference ids of the test's items.
var testItemIDs = map[string]uint32{"ITEM_ETC_HP_POTION_03": 6, "ITEM_ETC_SCROLL_RETURN_01": 61}

/*
================
testSources

Two monsters, one unique and two items.
================
*/
func testSources() Sources {
	return Sources{
		Monster: func(codename string) (bool, bool) {
			switch codename {
			case "MOB_CH_MANGNYANG", "MOB_CH_BIGEYEGHOST":
				return true, false
			case "MOB_CH_TIGERWOMAN", "MOB_CH_TIGERWOMAN_L2":
				return true, true
			}
			return false, false
		},
		Item: func(codename string) (uint32, bool) {
			id, known := testItemIDs[codename]
			return id, known
		},
	}
}

/*
================
testTitleRows
================
*/
func testTitleRows() [][]string {
	return [][]string{
		{"1", "4", "Monster Hunter", "BBCCFF", "0"},
		{"1", "5", "Giant Slayer", "aabbff", "0"},
		{"1", "6", "Tiger Tamer", "aaeeaa", "1"},
		{"1", "7", "Forgemaster", "bbccff", "0"},
		{"1", "8", "Seasoned", "aabbff", "0"},
		{"0", "9", "Switched Off", "zzzzzz", "x"},
	}
}

/*
================
goalRow

One goal row with the cells the tests vary; the rest are fixed. The
achievement's name is its group's in lower case, the same in every tier.
================
*/
func goalRow(id, group, tier, kind, target, count, title, items, capLevel string) []string {
	name := strings.ToLower(strings.ReplaceAll(group, "_", " "))
	return []string{"1", id, group, tier, "MONSTERS", name, kind, target, count, title, items, "5", capLevel, "Do it " + count + " times", "0"}
}

/*
================
testGoalRows
================
*/
func testGoalRows() [][]string {
	return [][]string{
		goalRow("10", "MONSTER_HUNTER", "1", "MONSTER", "ANY", "2", "0", "ITEM_ETC_HP_POTION_03*50", "0"),
		goalRow("11", "MONSTER_HUNTER", "2", "MONSTER", "ANY", "3", "4", "-", "0"),
		goalRow("15", "CHAMPION_HUNTER", "1", "MONSTER", "CHAMPION", "1", "0", "-", "0"),
		goalRow("18", "GIANT_SLAYER", "1", "MONSTER", "GIANT", "2", "5", "-", "0"),
		goalRow("21", "PEST_CONTROL", "1", "MONSTER", "MOB_CH_MANGNYANG", "1", "0", "ITEM_ETC_SCROLL_RETURN_01*5", "0"),
		goalRow("23", "TIGER_GIRL", "1", "UNIQUE", "MOB_CH_TIGERWOMAN", "2", "6", "-", "0"),
		goalRow("38", "LATE_UNIQUE", "1", "UNIQUE", "ANY", "1", "0", "-", "80"),
		goalRow("50", "ENHANCER", "1", "ALCHEMY_PLUS", "ANY", "5", "0", "-", "0"),
		goalRow("51", "ENHANCER", "2", "ALCHEMY_PLUS", "ANY", "7", "7", "-", "0"),
		goalRow("55", "STEADY_HAND", "1", "ALCHEMY_SUCCESS", "8", "2", "0", "-", "0"),
		goalRow("60", "RNG_VICTIM", "1", "ALCHEMY_FAIL", "ANY", "2", "0", "-", "0"),
		goalRow("1", "RISING_STAR", "1", "LEVEL", "ANY", "10", "0", "-", "0"),
		goalRow("2", "RISING_STAR", "2", "LEVEL", "ANY", "20", "8", "-", "0"),
		goalRow("3", "RISING_STAR", "3", "LEVEL", "ANY", "70", "0", "-", "80"),
		{"0", "99", "OFF", "1", "NONSENSE", "x", "NOPE", "x", "0", "0", "-", "0", "0", "x"},
	}
}

/*
================
testTable
================
*/
func testTable(t *testing.T) *Table {
	t.Helper()
	table, err := Compile(testTitleRows(), testGoalRows(), testSources())
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
goalIDs
================
*/
func goalIDs(done []Completion) []uint32 {
	ids := make([]uint32, 0, len(done))
	for _, completion := range done {
		ids = append(ids, completion.Goal.ID)
	}
	return ids
}

/*
================
sameIDs
================
*/
func sameIDs(got []uint32, want ...uint32) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

/*
================
TestEnabledFromEnvIsStrict
================
*/
func TestEnabledFromEnvIsStrict(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "0": false, "ON": true, "1": true, "true": true} {
		t.Setenv(Env, value)
		if on, err := EnabledFromEnv(); err != nil || on != want {
			t.Fatalf("%q: %v, %v", value, on, err)
		}
	}
	t.Setenv(Env, "yes")
	if _, err := EnabledFromEnv(); err == nil {
		t.Fatal("a typo was taken as a setting")
	}
}

/*
================
TestFromEnvOffReadsNothing

Off never reads the directory: a missing one is no error. On, a missing
table stops the start and names it.
================
*/
func TestFromEnvOffReadsNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	read := func(string) [][]string {
		t.Fatal("a table was read while the setting is off")
		return nil
	}
	t.Setenv(Env, "off")
	if table, err := FromEnv(dir, testSources(), read); table != nil || err != nil {
		t.Fatalf("off: %v, %v", table, err)
	}
	t.Setenv(Env, "on")
	if _, err := FromEnv(dir, testSources(), read); err == nil || !strings.Contains(err.Error(), TitleTableFile) {
		t.Fatalf("on without tables: %v", err)
	}
}

/*
================
TestLoadReadsTheThreeFiles
================
*/
func TestLoadReadsTheThreeFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{TitleTableFile, GoalTableFile, StaffTableFile} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) [][]string {
		switch filepath.Base(path) {
		case TitleTableFile:
			return testTitleRows()
		case StaffTableFile:
			return [][]string{{"1", "GameMaster"}, {"0", "Ignored"}}
		}
		return testGoalRows()
	}
	table, err := Load(dir, testSources(), read)
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Titles) != 5 || len(table.Goals) != 14 || table.Title(9) != nil || table.Goal(99) != nil {
		t.Fatalf("%d titles and %d goals loaded", len(table.Titles), len(table.Goals))
	}
	if table.Title(4).Color != "#bbccff" || table.Goal(1).ID != 1 || table.Goals[0].ID != 1 {
		t.Fatalf("rows read wrong: %+v %+v", table.Title(4), table.Goals[0])
	}
	if !table.Staff.Has("gamemaster") || table.Staff.Has("Ignored") || len(table.Staff) != 1 {
		t.Fatalf("staff read wrong: %v", table.Staff)
	}
}

/*
================
TestCompileRefusesWrongRows

Every wrong row stops the start, and the error names the file and the
row.
================
*/
func TestCompileRefusesWrongRows(t *testing.T) {
	good := func(edit func(row []string) []string) [][]string {
		rows := testGoalRows()
		rows[0] = edit(append([]string{}, rows[0]...))
		return rows
	}
	set := func(index int, value string) func(row []string) []string {
		return func(row []string) []string {
			row[index] = value
			return row
		}
	}
	cases := map[string]struct {
		titles, goals [][]string
		want          string
	}{
		"title columns":   {[][]string{{"1", "4", "Monster Hunter", "bbccff"}}, testGoalRows(), "cells"},
		"title colour":    {[][]string{{"1", "4", "Monster Hunter", "#bbccff", "0"}}, testGoalRows(), "colour"},
		"title chat":      {[][]string{{"1", "4", "Monster Hunter", "bbccff", "2"}}, testGoalRows(), "chat"},
		"title name":      {[][]string{{"1", "4", strings.Repeat("x", 25), "bbccff", "0"}}, testGoalRows(), "name"},
		"title duplicate": {append(testTitleRows(), []string{"1", "4", "Again", "ffffff", "0"}), testGoalRows(), "twice"},
		"group name": {testTitleRows(), append(testGoalRows(), func() []string {
			row := goalRow("12", "MONSTER_HUNTER", "3", "MONSTER", "ANY", "9", "0", "-", "0")
			row[goalName] = "Monster hunting III"
			return row
		}()), "name"},
		"group category": {testTitleRows(), append(testGoalRows(), func() []string {
			row := goalRow("12", "MONSTER_HUNTER", "3", "MONSTER", "ANY", "9", "0", "-", "0")
			row[goalCategory] = "UNIQUES"
			return row
		}()), "category"},
		"group kind": {testTitleRows(), append(testGoalRows(),
			goalRow("12", "MONSTER_HUNTER", "3", "UNIQUE", "ANY", "9", "0", "-", "0")), "kind"},
		"group target": {testTitleRows(), append(testGoalRows(),
			goalRow("12", "MONSTER_HUNTER", "3", "MONSTER", "GIANT", "9", "0", "-", "0")), "target"},
		"goal columns":      {testTitleRows(), good(func(row []string) []string { return row[:13] }), "cells"},
		"goal duplicate":    {testTitleRows(), append(testGoalRows(), goalRow("10", "AGAIN", "1", "MONSTER", "ANY", "1", "0", "-", "0")), "twice"},
		"kind":              {testTitleRows(), good(set(goalKind, "FISHING")), "kind"},
		"category":          {testTitleRows(), good(set(goalCategory, "FISHING")), "category"},
		"monster":           {testTitleRows(), good(set(goalTarget, "MOB_XX_NOBODY")), "MOB_XX_NOBODY"},
		"unique as monster": {testTitleRows(), good(set(goalTarget, "MOB_CH_TIGERWOMAN")), "UNIQUE goal"},
		"event copy": {testTitleRows(), append(testGoalRows(),
			goalRow("30", "COPY", "1", "UNIQUE", "MOB_CH_TIGERWOMAN_L2", "1", "0", "-", "0")), "event copy"},
		"monster as unique": {testTitleRows(), append(testGoalRows(),
			goalRow("30", "NOT_UNIQUE", "1", "UNIQUE", "MOB_CH_MANGNYANG", "1", "0", "-", "0")), "no unique"},
		"level target":   {testTitleRows(), append(testGoalRows(), goalRow("30", "LV", "1", "LEVEL", "60", "60", "0", "-", "0")), "ANY"},
		"success target": {testTitleRows(), append(testGoalRows(), goalRow("30", "SH", "1", "ALCHEMY_SUCCESS", "ANY", "1", "0", "-", "0")), "lowest plus"},
		"item":           {testTitleRows(), good(set(goalItems, "ITEM_NOTHING*1")), "ITEM_NOTHING"},
		"item format":    {testTitleRows(), good(set(goalItems, "ITEM_ETC_HP_POTION_03")), "CODENAME*count"},
		"item count":     {testTitleRows(), good(set(goalItems, "ITEM_ETC_HP_POTION_03*0")), "outside"},
		"items":          {testTitleRows(), good(set(goalItems, strings.Repeat("ITEM_ETC_HP_POTION_03*1,", 8)+"ITEM_ETC_HP_POTION_03*1")), "at most"},
		"title id":       {testTitleRows(), good(set(goalTitle, "9")), "title 9"},
		"count":          {testTitleRows(), good(set(goalCount, "0")), "count"},
		"level count":    {testTitleRows(), append(testGoalRows(), goalRow("30", "LV", "1", "LEVEL", "ANY", "141", "0", "-", "0")), "count"},
		"cap":            {testTitleRows(), good(set(goalCap, "150")), "cap"},
		"text":           {testTitleRows(), good(set(goalText, "")), "text"},
		"tier order": {testTitleRows(), append(testGoalRows(),
			goalRow("12", "MONSTER_HUNTER", "2", "MONSTER", "ANY", "9", "0", "-", "0")), "ascend"},
		"group": {testTitleRows(), good(set(goalGroup, "monster hunter")), "group"},
		"none":  {testTitleRows(), nil, "no active goal"},
	}
	for name, c := range cases {
		_, err := Compile(c.titles, c.goals, testSources())
		if err == nil {
			t.Fatalf("%s: the wrong row was taken", name)
		}
		file := GoalTableFile
		if strings.HasPrefix(name, "title ") && name != "title id" {
			file = TitleTableFile
		}
		if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "achievements:") {
			t.Fatalf("%s: %v (wants %q and %s)", name, err, c.want, file)
		}
	}
}

/*
================
TestCountKillCountsEveryKey

A plain kill counts MONSTER:ANY, a champion and a giant their class too,
a targeted monster its own key; a unique counts only its UNIQUE keys, and
its event copy counts as it. A key no goal reads is never kept.
================
*/
func TestCountKillCountsEveryKey(t *testing.T) {
	table := testTable(t)
	c := &domain.Character{}
	if done := table.CountKill(c, Kill{Codename: "MOB_CH_BIGEYEGHOST", Rarity: 0x10 | RarityChampion}, 0, testNow); !sameIDs(goalIDs(done), 15) {
		t.Fatalf("a champion finished %v", goalIDs(done))
	}
	done := table.CountKill(c, Kill{Codename: "MOB_CH_MANGNYANG", Rarity: RarityGiant}, 0, testNow)
	if !sameIDs(goalIDs(done), 10, 21) || done[0].Title != nil {
		t.Fatalf("the second kill finished %v", goalIDs(done))
	}
	table.CountKill(c, Kill{Codename: "MOB_CH_TIGERWOMAN", Rarity: RarityUnique}, 0, testNow)
	done = table.CountKill(c, Kill{Codename: "MOB_CH_TIGERWOMAN_L2", Rarity: RarityUnique}, 0, testNow)
	if !sameIDs(goalIDs(done), 23) || done[0].Title == nil || done[0].Title.ID != 6 {
		t.Fatalf("the second Tiger Girl finished %+v", done)
	}
	counters := c.SrAchievements.Counters
	want := map[string]int64{"MONSTER:ANY": 2, "MONSTER:CHAMPION": 1, "MONSTER:GIANT": 1, "MONSTER:MOB_CH_MANGNYANG": 1,
		"UNIQUE:ANY": 2, "UNIQUE:MOB_CH_TIGERWOMAN": 2}
	if len(counters) != len(want) {
		t.Fatalf("counters %v, want %v", counters, want)
	}
	for key, count := range want {
		if counters[key] != count {
			t.Fatalf("counters %v, want %v", counters, want)
		}
	}
	if c.SrAchievements.Done[10] != testNow || c.SrAchievements.Titles[6] != testNow {
		t.Fatalf("the record does not hold what was finished: %+v", c.SrAchievements)
	}
	done = table.CountKill(c, Kill{Codename: "MOB_CH_BIGEYEGHOST"}, 0, testNow)
	if !sameIDs(goalIDs(done), 11) || done[0].Title == nil || done[0].Title.ID != 4 {
		t.Fatalf("the third kill finished %+v", done)
	}
	if done = table.CountKill(c, Kill{Codename: "MOB_CH_BIGEYEGHOST"}, 0, testNow); len(done) != 0 {
		t.Fatalf("a finished goal finished again: %v", goalIDs(done))
	}
}

/*
================
TestCapLocksGoals

Below a goal's cap it counts nothing and finishes nothing; without a
progressive cap every goal counts.
================
*/
func TestCapLocksGoals(t *testing.T) {
	table := testTable(t)
	c := &domain.Character{}
	table.CountKill(c, Kill{Codename: "MOB_CH_TIGERWOMAN", Rarity: RarityUnique}, 60, testNow)
	if c.SrAchievements.Counters["UNIQUE:ANY"] != 0 || c.SrAchievements.Done[38] != 0 {
		t.Fatalf("a locked goal counted: %+v", c.SrAchievements)
	}
	// Tiger Girl's own goal waits for no cap: the first kill counted for it.
	if done := table.CountKill(c, Kill{Codename: "MOB_CH_TIGERWOMAN", Rarity: RarityUnique}, 80, testNow); !sameIDs(goalIDs(done), 23, 38) {
		t.Fatalf("at cap 80 the kill finished %v", goalIDs(done))
	}
	other := &domain.Character{}
	if done := table.ReachLevel(other, 60, 70, 0, testNow); !sameIDs(goalIDs(done), 3) {
		t.Fatalf("without a cap level 70 finished %v", goalIDs(done))
	}
	if done := table.ReachLevel(&domain.Character{}, 60, 70, 60, testNow); len(done) != 0 {
		t.Fatalf("at cap 60 level 70 finished %v", goalIDs(done))
	}
}

/*
================
TestCountElixir

A success counts the best plus (a max) and every ALCHEMY_SUCCESS step it
reaches; a failure counts ALCHEMY_FAIL.
================
*/
func TestCountElixir(t *testing.T) {
	table := testTable(t)
	c := &domain.Character{}
	if done := table.CountElixir(c, true, 5, 0, testNow); !sameIDs(goalIDs(done), 50) {
		t.Fatalf("+5 finished %v", goalIDs(done))
	}
	table.CountElixir(c, true, 3, 0, testNow)
	if c.SrAchievements.Counters["ALCHEMY_PLUS"] != 5 {
		t.Fatalf("the best plus fell: %v", c.SrAchievements.Counters)
	}
	table.CountElixir(c, true, 8, 0, testNow)
	done := table.CountElixir(c, true, 9, 0, testNow)
	if !sameIDs(goalIDs(done), 55) || c.SrAchievements.Counters["ALCHEMY_SUCCESS:8"] != 2 || c.SrAchievements.Counters["ALCHEMY_PLUS"] != 9 {
		t.Fatalf("+9 finished %v, counters %v", goalIDs(done), c.SrAchievements.Counters)
	}
	if c.SrAchievements.Titles[7] == 0 {
		t.Fatal("+8 did not unlock the +7 goal's title")
	}
	table.CountElixir(c, false, 0, 0, testNow)
	if done := table.CountElixir(c, false, 0, 0, testNow); !sameIDs(goalIDs(done), 60) {
		t.Fatalf("two fails finished %v", goalIDs(done))
	}
}

/*
================
TestReachLevelJudgesTheRangeItIsGiven

Only the levels above from and up to to finish a goal (a rise passes the
old highest and the new; a login 0 and the highest), and a finished goal
never finishes again.
================
*/
func TestReachLevelJudgesTheRangeItIsGiven(t *testing.T) {
	table := testTable(t)
	c := &domain.Character{}
	if done := table.ReachLevel(c, 10, 11, 0, testNow); len(done) != 0 {
		t.Fatalf("level 11 after 10 finished %v", goalIDs(done))
	}
	done := table.ReachLevel(c, 9, 20, 0, testNow)
	if !sameIDs(goalIDs(done), 1, 2) || done[1].Title == nil || done[1].Title.ID != 8 {
		t.Fatalf("9 to 20 finished %+v", done)
	}
	if done := table.ReachLevel(c, 9, 20, 0, testNow); len(done) != 0 {
		t.Fatalf("a level goal finished twice: %v", goalIDs(done))
	}
}

/*
================
TestLevelGoalsWaitingAtALogin

The level a character holds always counts: a level-25 character (or one
whose MaxLevel watermark is 25) has the level-10 and level-20 goals
waiting; once they are finished nothing waits, so the next login writes
nothing. A goal waiting for a cap the shard has not reached does not
wait at a login either, and does once the cap is reached.
================
*/
func TestLevelGoalsWaitingAtALogin(t *testing.T) {
	table := testTable(t)
	level, watermark := int64(25), int64(25)
	held := &domain.Character{Level: &level}
	fallen := &domain.Character{Level: testLevel(3), MaxLevel: &watermark}
	for _, c := range []*domain.Character{held, fallen} {
		if HighestLevel(c) != 25 || !table.LevelGoalsWaiting(c, 0) {
			t.Fatalf("highest %d: nothing waits", HighestLevel(c))
		}
		done := table.ReachLevel(c, 0, HighestLevel(c), 0, testNow)
		if !sameIDs(goalIDs(done), 1, 2) || table.LevelGoalsWaiting(c, 0) {
			t.Fatalf("a login finished %v", goalIDs(done))
		}
	}
	if HighestLevel(&domain.Character{}) != 1 || table.LevelGoalsWaiting(&domain.Character{}, 0) {
		t.Fatal("a record without a level has a goal waiting")
	}
	high := &domain.Character{Level: testLevel(75), SrAchievements: &domain.SrAchievements{Done: map[uint32]int64{1: testNow, 2: testNow}}}
	if table.LevelGoalsWaiting(high, 60) {
		t.Fatal("a goal waiting for cap 80 waits at cap 60")
	}
	if !table.LevelGoalsWaiting(high, 80) || !sameIDs(goalIDs(table.ReachLevel(high, 0, 75, 80, testNow)), 3) {
		t.Fatal("at cap 80 the level-70 goal does not finish")
	}
}

/*
================
testLevel
================
*/
func testLevel(level int64) *int64 {
	return &level
}

/*
================
TestWearAndTakeOff

Only an owned title of the table is worn; wearing it again changes
nothing.
================
*/
func TestWearAndTakeOff(t *testing.T) {
	table := testTable(t)
	c := &domain.Character{Name: "Hunter"}
	if _, ok := table.Wear(c, 4); ok {
		t.Fatal("a title nobody owns was worn")
	}
	c.SrAchievements = &domain.SrAchievements{Titles: map[uint32]int64{4: testNow, 9: testNow}}
	if _, ok := table.Wear(c, 9); ok {
		t.Fatal("a title the table does not have was worn")
	}
	if _, ok := table.Wear(c, 5); ok {
		t.Fatal("a title not owned was worn")
	}
	if changed, ok := table.Wear(c, 4); !changed || !ok || c.SrAchievements.Worn != 4 {
		t.Fatalf("wear: %v %v %+v", changed, ok, c.SrAchievements)
	}
	if changed, ok := table.Wear(c, 4); changed || !ok {
		t.Fatal("wearing the worn title again changed it")
	}
	if entry := table.RosterEntry(c); entry != (RosterEntry{Name: "Hunter", Text: "Monster Hunter", Color: "#bbccff"}) {
		t.Fatalf("roster entry %+v", entry)
	}
	if !TakeOff(c) || TakeOff(c) || c.SrAchievements.Worn != 0 {
		t.Fatal("take off")
	}
	if entry := table.RosterEntry(c); entry != (RosterEntry{Name: "Hunter"}) {
		t.Fatalf("roster entry after take off %+v", entry)
	}
}

/*
================
shapeTable

The window shape test's table: four achievements of three categories,
two of them with two tiers, one waiting for cap 80; a title with chat, a
title no goal grants, and one that is neither granted nor owned.
================
*/
func shapeTable(t *testing.T) *Table {
	t.Helper()
	row := func(id, group, tier, category, name, kind, target, count, title, items, points, capLevel, text string) []string {
		return []string{"1", id, group, tier, category, name, kind, target, count, title, items, points, capLevel, text, "0"}
	}
	table, err := Compile([][]string{
		{"1", "4", "Monster Hunter", "bbccff", "0"},
		{"1", "6", "Mangyang Butcher", "aaeeaa", "1"},
		{"1", "9", "Old Guard", "ccccdd", "0"},
		{"1", "10", "Unseen", "ffffff", "0"},
	}, [][]string{
		row("10", "MONSTER_HUNTER", "1", "MONSTERS", "Monster hunting", "MONSTER", "ANY", "500", "0", "-", "5", "0", "Defeat 500 monsters"),
		row("11", "MONSTER_HUNTER", "2", "MONSTERS", "Monster hunting", "MONSTER", "ANY", "5000", "4", "ITEM_ETC_HP_POTION_03*50", "10", "0", "Defeat 5,000 monsters"),
		row("21", "PEST_CONTROL", "1", "MONSTERS", "Mangyang hunting", "MONSTER", "MOB_CH_MANGNYANG", "40", "0", "ITEM_ETC_SCROLL_RETURN_01*5", "5", "0", "Defeat 40 Mangyang"),
		row("22", "PEST_CONTROL", "2", "MONSTERS", "Mangyang hunting", "MONSTER", "MOB_CH_MANGNYANG", "1000", "6",
			"ITEM_ETC_HP_POTION_03*1,ITEM_ETC_SCROLL_RETURN_01*2", "10", "0", "Defeat 1,000 Mangyang"),
		row("1", "RISING_STAR", "1", "CHARACTER", "Character level", "LEVEL", "ANY", "10", "0", "-", "5", "0", "Reach level 10"),
		row("38", "LORD_YARKAN", "1", "UNIQUES", "Lord Yarkan", "UNIQUE", "ANY", "1", "0", "-", "5", "80", "Defeat Lord Yarkan"),
	}, testSources())
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
TestWireShapes

The exact JSON the client reads, and the request it sends. The window is
version 3: the whole catalogue, in table order, so one state always
encodes to the same bytes. A finished goal the table no longer has (99)
counts for nothing. Version 3 carries each tier's Server First (0: none
here) and the Hall of Fame (empty here; TestWindowShowsTheServerFirsts).
================
*/
func TestWireShapes(t *testing.T) {
	table := shapeTable(t)
	level := int64(12)
	c := &domain.Character{Name: "Hunter", Level: &level, SrAchievements: &domain.SrAchievements{Worn: 9,
		Titles:   map[uint32]int64{9: testNow},
		Counters: map[string]int64{"MONSTER:ANY": 612, "MONSTER:MOB_CH_MANGNYANG": 51},
		Done:     map[uint32]int64{1: 1796857000000, 10: 1796857932000, 21: 1796857932000, 99: testNow}}}
	got := string(EncodeWindow(table.Window(c, View{Cap: 60})))
	want := `{"v":3,"worn":9,"points":15,"done":3,"total":6,"categories":["CHARACTER","MONSTERS","UNIQUES"],"titles":[` +
		`{"id":4,"name":"Monster Hunter","color":"#bbccff","chat":0,"owned":false,"from":{"group":"MONSTER_HUNTER","tier":2}},` +
		`{"id":6,"name":"Mangyang Butcher","color":"#aaeeaa","chat":1,"owned":false,"from":{"group":"PEST_CONTROL","tier":2}},` +
		`{"id":9,"name":"Old Guard","color":"#ccccdd","chat":0,"owned":true}],"achievements":[` +
		`{"group":"RISING_STAR","name":"Character level","category":"CHARACTER","have":12,"tiers":[` +
		`{"id":1,"tier":1,"text":"Reach level 10","count":10,"done":1796857000000,"cap":0,"points":5,"title":0,"items":[],"first":0}]},` +
		`{"group":"MONSTER_HUNTER","name":"Monster hunting","category":"MONSTERS","have":612,"tiers":[` +
		`{"id":10,"tier":1,"text":"Defeat 500 monsters","count":500,"done":1796857932000,"cap":0,"points":5,"title":0,"items":[],"first":0},` +
		`{"id":11,"tier":2,"text":"Defeat 5,000 monsters","count":5000,"done":0,"cap":0,"points":10,"title":4,"items":[{"id":6,"n":50}],"first":0}]},` +
		`{"group":"PEST_CONTROL","name":"Mangyang hunting","category":"MONSTERS","have":51,"tiers":[` +
		`{"id":21,"tier":1,"text":"Defeat 40 Mangyang","count":40,"done":1796857932000,"cap":0,"points":5,"title":0,"items":[{"id":61,"n":5}],"first":0},` +
		`{"id":22,"tier":2,"text":"Defeat 1,000 Mangyang","count":1000,"done":0,"cap":0,"points":10,"title":6,"items":[{"id":6,"n":1},{"id":61,"n":2}],"first":0}]},` +
		`{"group":"LORD_YARKAN","name":"Lord Yarkan","category":"UNIQUES","have":0,"tiers":[` +
		`{"id":38,"tier":1,"text":"Defeat Lord Yarkan","count":1,"done":0,"cap":80,"points":5,"title":0,"items":[],"first":0}]}],"firsts":[]}`
	if got != want {
		t.Fatalf("window\n got %s\nwant %s", got, want)
	}
	for range 3 {
		if again := string(EncodeWindow(table.Window(c, View{Cap: 60}))); again != got {
			t.Fatal("one state encoded to different bytes")
		}
	}
	if fresh := string(EncodeWindow(table.Window(&domain.Character{}, View{}))); !strings.HasPrefix(fresh, `{"v":3,"worn":0,"points":0,"done":0,"total":6,`) ||
		strings.Contains(fresh, `"owned":true`) || strings.Contains(fresh, `"cap":80`) {
		t.Fatalf("a fresh character without a cap: %s", fresh)
	}
	c.SrAchievements.Titles[6] = testNow
	c.SrAchievements.Worn = 6
	full := string(EncodeRoster(true, []RosterEntry{table.RosterEntry(c)}))
	if full != `{"v":1,"full":true,"titles":[{"n":"Hunter","t":"Mangyang Butcher","c":"#aaeeaa","chat":1}]}` {
		t.Fatalf("roster %s", full)
	}
	c.SrAchievements.Worn = 9
	if quiet := string(EncodeRoster(false, []RosterEntry{table.RosterEntry(c)})); quiet != `{"v":1,"full":false,"titles":[{"n":"Hunter","t":"Old Guard","c":"#ccccdd"}]}` {
		t.Fatalf("a title without chat %s", quiet)
	}
	if change := string(EncodeRoster(false, []RosterEntry{{Name: "Hunter"}})); change != `{"v":1,"full":false,"titles":[{"n":"Hunter","t":"","c":""}]}` {
		t.Fatalf("change %s", change)
	}
	if empty := string(EncodeRoster(true, nil)); empty != `{"v":1,"full":true,"titles":[]}` {
		t.Fatalf("empty roster %s", empty)
	}
	if op, id, ok := DecodeRequest(EncodeRequest(RequestWear, 70000)); !ok || op != RequestWear || id != 70000 {
		t.Fatalf("request %d %d %v", op, id, ok)
	}
	for _, payload := range [][]byte{nil, {1}, {4, 0, 0, 0, 0}, {0, 0, 0, 0, 0}, {1, 0, 0, 0, 0, 0}} {
		if _, _, ok := DecodeRequest(payload); ok {
			t.Fatalf("%v was taken as a request", payload)
		}
	}
}

/*
================
TestNoticesNameTheTier

A tier of a group of several reads with its roman numeral; a group of one
tier reads its name alone.
================
*/
func TestNoticesNameTheTier(t *testing.T) {
	table := shapeTable(t)
	for id, want := range map[uint32]string{
		11: "Achievement complete: Monster hunting II",
		21: "Achievement complete: Mangyang hunting I",
		38: "Achievement complete: Lord Yarkan",
	} {
		if got := CompleteNotice(table.Goal(id)); got != want {
			t.Fatalf("goal %d: %q, want %q", id, got, want)
		}
	}
	for tier, want := range map[int]string{1: "I", 4: "IV", 9: "IX", 12: "XII", 40: "XL", 99: "XCIX"} {
		if got := Roman(tier); got != want {
			t.Fatalf("tier %d: %q, want %q", tier, got, want)
		}
	}
}

/*
================
TestWindowShowsTheCapAGoalWaitsFor

A tier that waits for a higher cap says so; at that cap, or without a
progressive cap, it does not.
================
*/
func TestWindowShowsTheCapAGoalWaitsFor(t *testing.T) {
	table := shapeTable(t)
	c := &domain.Character{}
	late := func(shardCap int64) int64 {
		achievements := table.Window(c, View{Cap: shardCap}).Achievements
		return achievements[len(achievements)-1].Tiers[0].Cap
	}
	if got := late(60); got != 80 {
		t.Fatalf("at cap 60: %d", got)
	}
	if got := late(80); got != 0 {
		t.Fatalf("at cap 80: %d", got)
	}
	if got := late(0); got != 0 {
		t.Fatalf("without a cap: %d", got)
	}
}

/*
================
TestRewardCodenamesNameEveryPaidItemOnce

The login's static item references take these, so the window can name a
reward the player never held: every paid item once, in table order.
================
*/
func TestRewardCodenamesNameEveryPaidItemOnce(t *testing.T) {
	got := testTable(t).RewardCodenames()
	want := []string{"ITEM_ETC_HP_POTION_03", "ITEM_ETC_SCROLL_RETURN_01"}
	if len(got) != len(want) {
		t.Fatalf("RewardCodenames = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("RewardCodenames = %v, want %v", got, want)
		}
	}
}
