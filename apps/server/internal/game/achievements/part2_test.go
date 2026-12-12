/*
===========================================================================

part2_test.go - the kinds of part 2, categories, Server Firsts, the board and window version 3

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
The tables are built from rows in the test; the shard's monsters and items
are answered by fakes (testSources), so no game data is needed.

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

// allSystems runs every system a kind may need, with a PvP rank of twenty
// ranks.
var allSystems = Systems{PvpRank: true, Battleground: true, Tower: true, WorldBoss: true, DevilSuit: true, PvpRanks: 20}

/*
================
part2Row

One goal row of part 2: every cell the tests vary, the rest fixed.
================
*/
func part2Row(id, group, tier, category, kind, target, count, title, points, first string) []string {
	name := strings.ToLower(strings.ReplaceAll(group, "_", " "))
	return []string{"1", id, group, tier, category, name, kind, target, count, title, "-", points, "0", "Do it", first}
}

/*
================
part2Titles
================
*/
func part2Titles() [][]string {
	return [][]string{
		{"1", "1", "Mason", "aabbcc", "0"},
		{"1", "2", "Finder", "aabbcc", "0"},
		{"1", "56", "First Mason", "eeffee", "1"},
		{"1", "57", "First Boss", "eeffee", "1"},
		{"1", "58", "First Of All", "eeffee", "1"},
	}
}

/*
================
part2Goals

One goal of every kind of part 2. ALCHEMY holds the stone, the finds and
the Devil Suit; PVP the rank, the kills and the run; MODES the matches and
the tower; UNIQUES the boss. SPECIAL holds a CATEGORY goal per category.
================
*/
func part2Goals() [][]string {
	return [][]string{
		part2Row("1", "STONE_MASON", "1", "ALCHEMY", "STONE_SUCCESS", "ANY", "2", "1", "5", "56"),
		part2Row("2", "SEAL_STAR", "1", "ALCHEMY", "SEAL_ITEM", "STAR", "1", "0", "5", "0"),
		part2Row("3", "SEAL_SUN", "1", "ALCHEMY", "SEAL_ITEM", "SUN", "1", "2", "5", "0"),
		part2Row("4", "DEVIL_SUIT", "1", "ALCHEMY", "DEVIL_PLUS", "ANY", "3", "0", "5", "0"),
		part2Row("10", "PVP_RANK", "1", "PVP", "PVP_RANK", "ANY", "1", "0", "10", "0"),
		part2Row("11", "PVP_RANK", "2", "PVP", "PVP_RANK", "ANY", "3", "0", "10", "0"),
		part2Row("12", "PVP_KILLS", "1", "PVP", "PVP_KILL", "ANY", "2", "0", "5", "0"),
		part2Row("13", "KILL_STREAK", "1", "PVP", "KILL_STREAK", "ANY", "3", "0", "5", "0"),
		part2Row("20", "BG_PLAYED", "1", "MODES", "MATCH_PLAYED", "ANY", "2", "0", "5", "0"),
		part2Row("21", "TDM_WON", "1", "MODES", "MATCH_WON", "TDM", "1", "0", "5", "0"),
		part2Row("22", "BG_KILLS", "1", "MODES", "MATCH_KILL", "ANY", "5", "0", "5", "0"),
		part2Row("23", "FLAG_BEARER", "1", "MODES", "FLAG_CAPTURE", "ANY", "2", "0", "5", "0"),
		part2Row("24", "TOWER", "1", "MODES", "TOWER_FLOOR", "ANY", "10", "0", "5", "0"),
		part2Row("30", "WORLD_BOSS", "1", "UNIQUES", "BOSS_REWARD", "WEEKLY", "1", "0", "5", "57"),
		part2Row("40", "CATEGORY_ALCHEMY", "1", "SPECIAL", "CATEGORY", "ALCHEMY", "1", "0", "50", "58"),
		part2Row("41", "CATEGORY_PVP", "1", "SPECIAL", "CATEGORY", "PVP", "1", "0", "50", "0"),
	}
}

/*
================
part2Table
================
*/
func part2Table(t *testing.T, systems Systems) *Table {
	t.Helper()
	sources := testSources()
	sources.Systems = systems
	table, err := Compile(part2Titles(), part2Goals(), sources)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
TestPart2KindsCompileAndNameTheirCounters
================
*/
func TestPart2KindsCompileAndNameTheirCounters(t *testing.T) {
	table := part2Table(t, allSystems)
	want := map[uint32]string{1: "STONE_SUCCESS", 2: "SEAL_ITEM:STAR", 3: "SEAL_ITEM:SUN", 4: "DEVIL_PLUS", 10: "", 12: "PVP_KILL",
		13: "KILL_STREAK", 20: "MATCH_PLAYED:ANY", 21: "MATCH_WON:TDM", 22: "MATCH_KILL", 23: "FLAG_CAPTURE", 24: "TOWER_FLOOR",
		30: "BOSS_REWARD:WEEKLY", 40: ""}
	for id, key := range want {
		if goal := table.Goal(id); goal == nil || goal.Key != key {
			t.Fatalf("goal %d: %+v, want key %q", id, goal, key)
		}
	}
	if len(table.Goals) != 16 || len(table.Firsts) != 3 || table.Goal(30).First != 57 {
		t.Fatalf("%d goals, %d firsts", len(table.Goals), len(table.Firsts))
	}
}

/*
================
TestPart2InactiveKinds

A system that is off takes its goals out of the table: not counted, not
in the window, not waited for by a CATEGORY goal; a CATEGORY goal whose
category is left without a goal is out too. Its rows are still checked.
================
*/
func TestPart2InactiveKinds(t *testing.T) {
	table := part2Table(t, Systems{})
	for _, id := range []uint32{4, 10, 11, 12, 13, 20, 21, 22, 23, 24, 30, 41} {
		if table.Goal(id) != nil {
			t.Fatalf("goal %d of a system that is off is in the table", id)
		}
	}
	if table.Goal(1) == nil || table.Goal(40) == nil || len(table.Goals) != 4 {
		t.Fatalf("the active goals: %d", len(table.Goals))
	}
	c := &domain.Character{}
	if done := table.CountPvpKill(c, 9, 0, testNow); len(done) != 0 || c.SrAchievements != nil {
		t.Fatalf("an inactive kind counted: %+v", c.SrAchievements)
	}
	for _, title := range table.Window(c, View{}).Titles {
		if title.ID == 57 {
			t.Fatal("the title of an inactive goal's Server First is listed to a player who does not own it")
		}
	}
	// The Devil Suit off: ALCHEMY's category waits for the stone and the
	// finds alone.
	table.CountStone(c, 0, testNow)
	table.CountStone(c, 0, testNow)
	table.CountFind(c, 0, 1, 0, testNow)
	if done := table.CountFind(c, 2, 1, 0, testNow); len(done) != 2 || done[1].Goal.ID != 40 {
		t.Fatalf("the last find finished %v", goalIDs(done))
	}
	sources := testSources()
	bad := append(part2Goals(), part2Row("50", "NOPE", "1", "PVP", "PVP_KILL", "SOMEONE", "1", "0", "5", "0"))
	if _, err := Compile(part2Titles(), bad, sources); err == nil {
		t.Fatal("a wrong row of a system that is off was taken")
	}
}

/*
================
TestPart2RefusesWrongRows
================
*/
func TestPart2RefusesWrongRows(t *testing.T) {
	sources := testSources()
	sources.Systems = allSystems
	cases := map[string]struct {
		row  []string
		want string
	}{
		"seal":          {part2Row("50", "X", "1", "ALCHEMY", "SEAL_ITEM", "MOONS", "1", "0", "5", "0"), "STAR, MOON or SUN"},
		"native ctf":    {part2Row("50", "X", "1", "MODES", "MATCH_PLAYED", "CTF", "1", "0", "5", "0"), "team mode"},
		"boss":          {part2Row("50", "X", "1", "UNIQUES", "BOSS_REWARD", "ANY", "1", "0", "5", "0"), "DAILY or WEEKLY"},
		"rank":          {part2Row("50", "X", "1", "PVP", "PVP_RANK", "ANY", "21", "0", "5", "0"), "20 ranks"},
		"category one":  {part2Row("50", "X", "1", "SPECIAL", "CATEGORY", "PVP", "2", "0", "5", "0"), "count"},
		"category word": {part2Row("50", "X", "1", "SPECIAL", "CATEGORY", "FISHING", "1", "0", "5", "0"), "category"},
		"empty":         {part2Row("50", "X", "1", "SPECIAL", "CATEGORY", "JOB", "1", "0", "5", "0"), "holds no goal"},
		"first twice":   {part2Row("50", "X", "1", "ALCHEMY", "STONE_SUCCESS", "ANY", "9", "0", "5", "56"), "only once"},
		"first title":   {part2Row("50", "X", "1", "ALCHEMY", "STONE_SUCCESS", "ANY", "9", "56", "5", "0"), "only once"},
		"first unknown": {part2Row("50", "X", "1", "ALCHEMY", "STONE_SUCCESS", "ANY", "9", "0", "5", "99"), "first 99"},
		"stone target":  {part2Row("50", "X", "1", "ALCHEMY", "STONE_SUCCESS", "8", "9", "0", "5", "0"), "ANY"},
	}
	for name, c := range cases {
		_, err := Compile(part2Titles(), append(part2Goals(), c.row), sources)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), GoalTableFile) {
			t.Fatalf("%s: %v (wants %q)", name, err, c.want)
		}
	}
	short := part2Goals()
	short[0] = short[0][:14]
	if _, err := Compile(part2Titles(), short, sources); err == nil || !strings.Contains(err.Error(), "needs 15") {
		t.Fatalf("a row without the first column: %v", err)
	}
}

/*
================
TestPart2Deeds

Every deed counts its own key: the stone and the finds add, the Devil Suit
and the run and the tower keep the best, a match counts its mode and ANY,
a boss reward carries its party.
================
*/
func TestPart2Deeds(t *testing.T) {
	table := part2Table(t, allSystems)
	c := &domain.Character{}
	table.CountStone(c, 0, testNow)
	if done := table.CountStone(c, 0, testNow); !sameIDs(goalIDs(done), 1) || done[0].Title == nil || done[0].Title.ID != 1 {
		t.Fatalf("two stones finished %+v", done)
	}
	if done := table.CountDevilPlus(c, 3, 0, testNow); !sameIDs(goalIDs(done), 4) {
		t.Fatalf("+3 finished %v", goalIDs(done))
	}
	table.CountDevilPlus(c, 1, 0, testNow)
	if c.SrAchievements.Counters["DEVIL_PLUS"] != 3 {
		t.Fatalf("the best plus fell: %v", c.SrAchievements.Counters)
	}
	table.CountPvpKill(c, 1, 0, testNow)
	if done := table.CountPvpKill(c, 2, 0, testNow); !sameIDs(goalIDs(done), 12) {
		t.Fatalf("two PvP kills finished %v", goalIDs(done))
	}
	table.CountPvpKill(c, 1, 0, testNow)
	if c.SrAchievements.Counters["KILL_STREAK"] != 2 || c.SrAchievements.Counters["PVP_KILL"] != 3 {
		t.Fatalf("a new run lowered the best: %v", c.SrAchievements.Counters)
	}
	if done := table.CountPvpKill(c, 3, 0, testNow); !sameIDs(goalIDs(done), 13) {
		t.Fatalf("a run of three finished %v", goalIDs(done))
	}
	done := table.CountDeeds(c, Deeds{Matches: []Match{
		{Game: "TDM", Played: true, Won: true, Kills: 3, Flags: 0},
		{Game: "FLAGRUN", Played: true, Kills: 2, Flags: 2},
		{Game: "TDM", Won: true, Kills: 4},
	}, TowerFloor: 12, Boss: "WEEKLY", Party: "kill-1", Rank: 3}, 0, testNow)
	if !sameIDs(goalIDs(done), 10, 11, 20, 21, 22, 23, 24, 30, 41) {
		t.Fatalf("the deeds finished %v", goalIDs(done))
	}
	for _, completion := range done {
		if party := completion.Party; (completion.Goal.ID == 30) != (party == "kill-1") {
			t.Fatalf("goal %d carries party %q", completion.Goal.ID, party)
		}
	}
	counters := c.SrAchievements.Counters
	if counters["MATCH_PLAYED:ANY"] != 2 || counters["MATCH_WON:TDM"] != 1 || counters["MATCH_KILL"] != 9 || counters["FLAG_CAPTURE"] != 2 ||
		counters["TOWER_FLOOR"] != 12 || counters["BOSS_REWARD:WEEKLY"] != 1 {
		t.Fatalf("the deeds counted %v", counters)
	}
	table.CountDeeds(c, Deeds{TowerFloor: 5}, 0, testNow)
	if counters["TOWER_FLOOR"] != 12 {
		t.Fatal("a lower floor lowered the best")
	}
}

/*
================
TestPart2Categories

A category is done when every other active goal of it is; it is judged
after every completion and at a login, a cap-locked goal does not hold it
back, and a category whose every goal waits for a cap is not done.
================
*/
func TestPart2Categories(t *testing.T) {
	table := part2Table(t, allSystems)
	c := &domain.Character{SrAchievements: &domain.SrAchievements{Done: map[uint32]int64{10: testNow, 11: testNow, 12: testNow}}}
	// PVP still lacks the run (13): nothing waits.
	if table.EntryWaiting(c, 0, 0) {
		t.Fatal("a category with an open goal waits at a login")
	}
	c.SrAchievements.Done[13] = testNow
	if !table.EntryWaiting(c, 0, 0) {
		t.Fatal("a finished category does not wait at a login")
	}
	if done := table.Enter(c, 0, 0, testNow); !sameIDs(goalIDs(done), 41) || done[0].Goal.First != 0 {
		t.Fatalf("the login finished %v", goalIDs(done))
	}
	if table.EntryWaiting(c, 0, 0) {
		t.Fatal("a finished CATEGORY goal waits again")
	}
	// The rank waits at a login like a level.
	fresh := &domain.Character{}
	if !table.EntryWaiting(fresh, 1, 0) || table.EntryWaiting(fresh, 0, 0) {
		t.Fatal("the rank held does not wait at a login")
	}
	if done := table.Enter(fresh, 3, 0, testNow); !sameIDs(goalIDs(done), 10, 11) {
		t.Fatalf("rank 3 at a login finished %v", goalIDs(done))
	}

	locked := part2Goals()
	for _, row := range locked {
		if row[goalCategory] == "PVP" {
			row[goalCap] = "90"
		}
	}
	sources := testSources()
	sources.Systems = allSystems
	capped, err := Compile(part2Titles(), locked, sources)
	if err != nil {
		t.Fatal(err)
	}
	if done := capped.Enter(&domain.Character{}, 0, 80, testNow); len(done) != 0 {
		t.Fatalf("a category whose every goal waits for a cap finished: %v", goalIDs(done))
	}
}

/*
================
TestPart2FirstEligible

Never a staff account (however its login is cased), never a GM, never a
goal carried over.
================
*/
func TestPart2FirstEligible(t *testing.T) {
	table := part2Table(t, allSystems)
	staff, err := CompileStaff([][]string{{"1", "GameMaster"}, {"0", "Retired"}})
	if err != nil {
		t.Fatal(err)
	}
	table.Staff = staff
	goal := table.Goal(1)
	if !table.FirstEligible(&domain.Character{AccountID: "player"}, goal) || !table.FirstEligible(&domain.Character{AccountID: "Retired"}, goal) {
		t.Fatal("a player may not win a first")
	}
	for name, c := range map[string]*domain.Character{
		"staff": {AccountID: "gamemaster"},
		"gm":    {AccountID: "player", GMPrivilege: true},
	} {
		if table.FirstEligible(c, goal) {
			t.Fatalf("%s may win a first", name)
		}
	}
	if table.FirstEligible(&domain.Character{}, table.Goal(2)) {
		t.Fatal("a goal without a first can be won")
	}
	for name, rows := range map[string][][]string{
		"twice":   {{"1", "Admin"}, {"1", "ADMIN"}},
		"cells":   {{"1", "Admin", "x"}},
		"account": {{"1", " "}},
	} {
		if _, err := CompileStaff(rows); err == nil || !strings.Contains(err.Error(), StaffTableFile) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

/*
================
TestFirstsKeepTheirClaims

A claim is written before it stands, survives a reload, and is never
taken twice. A file that cannot be written leaves the goal open.
================
*/
func TestFirstsKeepTheirClaims(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "achievements")
	firsts, err := OpenFirsts(dir)
	if err != nil {
		t.Fatal(err)
	}
	won, err := firsts.Claim(Claim{Goal: 30, Title: 57, Party: "kill-1", By: []Holder{{Key: "d:1", Name: "Alpha"}, {Key: "d:2", Name: "Beta"}}, At: testNow})
	if err != nil || !won {
		t.Fatalf("the first claim: %v %v", won, err)
	}
	if won, err := firsts.Claim(Claim{Goal: 30, Title: 57, By: []Holder{{Key: "d:3", Name: "Gamma"}}, At: testNow + 1}); won || err != nil {
		t.Fatal("a goal was claimed twice")
	}
	reloaded, err := OpenFirsts(dir)
	if err != nil {
		t.Fatal(err)
	}
	claim, taken := reloaded.Of(30)
	if !taken || len(claim.By) != 2 || claim.By[1].Name != "Beta" || claim.Title != 57 || claim.At != testNow || claim.Party != "kill-1" {
		t.Fatalf("after a reload: %+v %v", claim, taken)
	}
	if won, _ := reloaded.Claim(Claim{Goal: 30, By: []Holder{{Key: "d:3", Name: "Gamma"}}}); won {
		t.Fatal("a reloaded claim was taken again")
	}
	if held := reloaded.HeldBy("d:2"); len(held) != 1 || held[0].Goal != 30 || len(reloaded.HeldBy("d:3")) != 0 {
		t.Fatalf("held by d:2: %+v", held)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FirstsFile))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"claims":[{"goal":30,"title":57,"party":"kill-1","by":[{"key":"d:1","name":"Alpha"},{"key":"d:2","name":"Beta"}],"at":1700000000000}]}`
	if string(raw) != want {
		t.Fatalf("the file\n got %s\nwant %s", raw, want)
	}
	if err := os.WriteFile(filepath.Join(dir, FirstsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFirsts(dir); err == nil {
		t.Fatal("a broken file was taken for no claims")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if won, err := reloaded.Claim(Claim{Goal: 1, By: []Holder{{Key: "d:1", Name: "Alpha"}}}); won || err == nil {
		t.Fatalf("an unwritten claim stood: %v %v", won, err)
	}
	if _, taken := reloaded.Of(1); taken {
		t.Fatal("an unwritten claim is held")
	}
}

/*
================
TestBoardOrder

Most points first, a tie by the earlier last completion; a division's
prefix keeps the others out; no points takes a character off.
================
*/
func TestBoardOrder(t *testing.T) {
	board := NewBoard()
	board.Set("d:1", "Late", 50, 3000)
	board.Set("d:2", "Early", 50, 1000)
	board.Set("d:3", "Top", 80, 9000)
	board.Set("d:4", "Gone", 10, 1)
	board.Set("x:9", "Elsewhere", 999, 1)
	board.Set("d:4", "Gone", 0, 0)
	got := board.Standings("d:")
	if len(got) != 3 {
		t.Fatalf("standings %+v", got)
	}
	for index, want := range []string{"Top", "Early", "Late"} {
		if got[index].Name != want || got[index].Place != index+1 {
			t.Fatalf("place %d: %+v", index+1, got[index])
		}
	}
}

/*
================
TestWindowShowsTheServerFirsts

Version 3: every tier names its Server First, a claimed one with its
winners and time; the Hall of Fame lists every active Server First in id
order, each pointing at a group and tier of the achievements, and every
Server First title is listed among the titles, owned or not, with the
goal it comes from. One state always encodes to the same bytes.
================
*/
func TestWindowShowsTheServerFirsts(t *testing.T) {
	sources := testSources()
	sources.Systems = allSystems
	table, err := Compile(part2Titles(), [][]string{
		part2Row("1", "STONE_MASON", "1", "ALCHEMY", "STONE_SUCCESS", "ANY", "2", "1", "5", "56"),
		part2Row("30", "WORLD_BOSS", "1", "UNIQUES", "BOSS_REWARD", "WEEKLY", "1", "0", "5", "57"),
	}, sources)
	if err != nil {
		t.Fatal(err)
	}
	firsts, err := OpenFirsts("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firsts.Claim(Claim{Goal: 30, Title: 57, Party: "kill", By: []Holder{{Key: "d:1", Name: "Alpha"}, {Key: "d:2", Name: "Beta"}}, At: testNow}); err != nil {
		t.Fatal(err)
	}
	c := &domain.Character{SrAchievements: &domain.SrAchievements{Worn: 57, Titles: map[uint32]int64{57: testNow},
		Counters: map[string]int64{"BOSS_REWARD:WEEKLY": 1}, Done: map[uint32]int64{30: testNow}}}
	got := string(EncodeWindow(table.Window(c, View{Firsts: firsts})))
	want := `{"v":3,"worn":57,"points":5,"done":1,"total":2,"categories":["UNIQUES","ALCHEMY"],"titles":[` +
		`{"id":1,"name":"Mason","color":"#aabbcc","chat":0,"owned":false,"from":{"group":"STONE_MASON","tier":1}},` +
		`{"id":56,"name":"First Mason","color":"#eeffee","chat":1,"owned":false,"from":{"group":"STONE_MASON","tier":1}},` +
		`{"id":57,"name":"First Boss","color":"#eeffee","chat":1,"owned":true,"from":{"group":"WORLD_BOSS","tier":1}}],"achievements":[` +
		`{"group":"STONE_MASON","name":"stone mason","category":"ALCHEMY","have":0,"tiers":[` +
		`{"id":1,"tier":1,"text":"Do it","count":2,"done":0,"cap":0,"points":5,"title":1,"items":[],"first":56}]},` +
		`{"group":"WORLD_BOSS","name":"world boss","category":"UNIQUES","have":1,"tiers":[` +
		`{"id":30,"tier":1,"text":"Do it","count":1,"done":1700000000000,"cap":0,"points":5,"title":0,"items":[],"first":57,` +
		`"firstBy":["Alpha","Beta"],"firstAt":1700000000000}]}],"firsts":[` +
		`{"goal":1,"group":"STONE_MASON","tier":1,"title":56,"by":[],"at":0},` +
		`{"goal":30,"group":"WORLD_BOSS","tier":1,"title":57,"by":["Alpha","Beta"],"at":1700000000000}]}`
	if got != want {
		t.Fatalf("window\n got %s\nwant %s", got, want)
	}
	for range 3 {
		if again := string(EncodeWindow(table.Window(c, View{Firsts: firsts}))); again != got {
			t.Fatal("one state encoded to different bytes")
		}
	}
	window := table.Window(c, View{Firsts: firsts})
	for _, first := range window.Firsts {
		found := false
		for _, achievement := range window.Achievements {
			for _, tier := range achievement.Tiers {
				found = found || achievement.Group == first.Group && tier.Tier == first.Tier && tier.ID == first.Goal
			}
		}
		if !found {
			t.Fatalf("the Hall of Fame names %+v, which the achievements do not hold", first)
		}
	}
	if notice := FirstNotice([]string{"Alpha", "Beta"}, table.Goal(30)); notice != "Alpha, Beta is the first on the server: world boss!" {
		t.Fatalf("notice %q", notice)
	}
}
