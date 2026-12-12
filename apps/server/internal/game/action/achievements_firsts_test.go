/*
===========================================================================

achievements_firsts_test.go - Server Firsts, the points board and the title roster at game-ready

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).

===========================================================================
*/

package action

import (
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/transport"
)

// The test's level goal with a Server First and its title.
const (
	firstTestGoal  = 5
	firstTestTitle = 9
)

/*
================
firstTestTable

Level 3 is a goal with the Server First "First Climber"; staff1 is a
staff account.
================
*/
func firstTestTable(t *testing.T) *achievements.Table {
	t.Helper()
	table := part2ActionTable(t, part2Systems,
		[]string{"1", "5", "CLIMB", "1", "CHARACTER", "Character level", "LEVEL", "ANY", "3", "0", "-", "10", "0", "Reach level 3", "9"})
	staff, err := achievements.CompileStaff([][]string{{"1", "Staff1"}})
	if err != nil {
		t.Fatal(err)
	}
	table.Staff = staff
	return table
}

/*
================
everyoneLines

The Server First lines among the pushes to every session.
================
*/
func everyoneLines(peers [][]wire.Frame) []string {
	var lines []string
	for _, frames := range peers {
		for _, frame := range frames {
			if frame.Opcode == achievementsFirstLine("x").Opcode {
				lines = append(lines, noticeFrameText(frame))
			}
		}
	}
	return lines
}

/*
================
TestAchievementsServerFirst

A GM and a staff character finish the goal first, in the same tick, and
win nothing; the first player after them wins: the claim is written, his
title granted and told, and everyone online reads one line. A later
finisher wins nothing, also after the claims are read again from their
file. A winner whose title went missing gets it back at his login, once.
================
*/
func TestAchievementsServerFirst(t *testing.T) {
	rt, c, pushed, peers := achievementsPayRuntime(t)
	dir := t.TempDir()
	firsts, err := achievements.OpenFirsts(dir)
	if err != nil {
		t.Fatal(err)
	}
	rt.achievements = &achievementsRuntime{table: firstTestTable(t), firsts: firsts}
	gm := part2Stored(rt, c, 20, "Keeper", nil)
	gm.GMPrivilege = true
	staffer := part2Stored(rt, c, 21, "Helper", nil)
	staffer.AccountID = "STAFF1"
	second := part2Stored(rt, c, 22, "Second", nil)
	c.AccountID, second.AccountID = "player", "other"
	for _, who := range []*enterworld.Character{gm, staffer, c} {
		rt.AchievementsLevelRaised(testDivision, who, 1, 3)
	}
	rt.advanceAchievements(rt.Now().UnixMilli())
	claim, taken := firsts.Of(firstTestGoal)
	if !taken || len(claim.By) != 1 || claim.By[0] != (achievements.Holder{Key: achievementsKey(testDivision, c), Name: c.Name}) || claim.Title != firstTestTitle {
		t.Fatalf("the claim %+v", claim)
	}
	if c.SrAchievements.Titles[firstTestTitle] == 0 || !hasNotice(pushed[c.Name], "New title unlocked: First Climber") {
		t.Fatalf("the winner's title: %+v", c.SrAchievements)
	}
	for _, loser := range []*enterworld.Character{gm, staffer} {
		if loser.SrAchievements.Done[firstTestGoal] == 0 || loser.SrAchievements.Titles[firstTestTitle] != 0 {
			t.Fatalf("%s: %+v", loser.Name, loser.SrAchievements)
		}
	}
	if lines := everyoneLines(*peers); len(lines) != 1 || lines[0] != "asd2 is the first on the server: Character level!" {
		t.Fatalf("everyone read %q", lines)
	}
	window := achievementsWindow(t, pushed[c.Name])
	if tier := window.Achievements[0].Tiers[0]; tier.First != firstTestTitle || len(tier.FirstBy) != 1 || tier.FirstBy[0] != c.Name ||
		len(window.Firsts) != 1 || window.Firsts[0].By[0] != c.Name {
		t.Fatalf("the window: %+v", window)
	}

	rt.AchievementsLevelRaised(testDivision, second, 1, 3)
	rt.advanceAchievements(rt.Now().UnixMilli())
	reloaded, err := achievements.OpenFirsts(dir)
	if err != nil {
		t.Fatal(err)
	}
	rt.achievements.firsts = reloaded
	third := part2Stored(rt, c, 23, "Third", nil)
	third.AccountID = "third"
	rt.AchievementsLevelRaised(testDivision, third, 1, 3)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if second.SrAchievements.Titles[firstTestTitle] != 0 || third.SrAchievements.Titles[firstTestTitle] != 0 || len(everyoneLines(*peers)) != 1 {
		t.Fatal("a later finisher won the first")
	}
	if again, _ := reloaded.Of(firstTestGoal); len(again.By) != 1 || again.By[0].Name != c.Name {
		t.Fatalf("after the reload the claim is %+v", again)
	}

	delete(c.SrAchievements.Titles, firstTestTitle)
	clear(pushed)
	rt.AchievementsEntryFrames(testDivision, c)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if c.SrAchievements.Titles[firstTestTitle] == 0 || !hasNotice(pushed[c.Name], "New title unlocked: First Climber") {
		t.Fatalf("the missing title did not come back: %+v", c.SrAchievements)
	}
	clear(pushed)
	rt.AchievementsEntryFrames(testDivision, c)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if len(pushed) != 0 || len(everyoneLines(*peers)) != 1 {
		t.Fatal("a login gave the title again")
	}
}

/*
================
TestAchievementsPointsBoard

The board ranks the stored characters by points, a tie by the earlier
last completion, a character without points not at all; a completion
moves its finisher at once. It is the last tab of the rankings, its three
columns as wide as the Tower's five with the client's gaps (492).
================
*/
func TestAchievementsPointsBoard(t *testing.T) {
	rt, c, _, _ := achievementsPayRuntime(t)
	rt.achievements = &achievementsRuntime{table: part2ActionTable(t, part2Systems,
		part2Goal("1", "STONES", "ALCHEMY", "STONE_SUCCESS", "ANY", "1", "0"),
		part2Goal("2", "TOWER", "MODES", "TOWER_FLOOR", "ANY", "5", "0"))}
	part2Stored(rt, c, 30, "Late", map[uint32]int64{1: 2000})
	part2Stored(rt, c, 31, "Early", map[uint32]int64{1: 1000})
	part2Stored(rt, c, 32, "Both", map[uint32]int64{1: 5000, 2: 6000, 99: 1})
	rt.BuildAchievementsBoard(testDivision)
	tabs := rt.classicMenuRankingTabs()
	view := len(tabs) - 1
	if tabs[view].Title != achievementsBoardTitle || tabs[view].ID != view {
		t.Fatalf("tabs %+v", tabs)
	}
	board := rt.classicMenuRanking(testDivision, c.Name, view)
	width := 0
	for _, column := range board.Columns {
		width += column.Width
	}
	if inner := width + (len(board.Columns)-1)*8; inner != 492 {
		t.Fatalf("the board's inner width is %d, want 492", inner)
	}
	payload := string(classicmenu.EncodeTable(classicmenu.Entry{ID: 4, Title: "Rankings"}, board))
	want := `{"version":1,"entry":4,"title":"Rankings","tabs":[{"id":0,"title":"Level"},{"id":1,"title":"Gear"},{"id":2,"title":"Guilds"},` +
		`{"id":3,"title":"Uniques"},{"id":4,"title":"Trader"},{"id":5,"title":"Hunter"},{"id":6,"title":"Thief"},{"id":7,"title":"Achievements"}],` +
		`"tab":7,"columns":[{"title":"#","width":34,"align":"right"},{"title":"Name","width":190,"align":"left"},{"title":"Points","width":252,"align":"right"}],` +
		`"rows":[[{"text":"1"},{"text":"Both"},{"text":"20"}],[{"text":"2"},{"text":"Early"},{"text":"10"}],[{"text":"3"},{"text":"Late"},{"text":"10"}]],` +
		`"note":"3 ranked. Finish an achievement to get on this board."}`
	if payload != want {
		t.Fatalf("the board\n got %s\nwant %s", payload, want)
	}
	rt.noteAchievementDeeds(testDivision, c.Name, achievements.Deeds{TowerFloor: 6})
	rt.advanceAchievements(rt.Now().UnixMilli())
	board = rt.classicMenuRanking(testDivision, c.Name, view)
	if len(board.Rows) != 4 || board.Rows[0][1].Text != "Both" || board.Rows[3][1].Text != c.Name ||
		board.Rows[3][1].Tone != classicmenu.ToneSelf || board.Note != "Your place: 4 of 4. 10 achievement points." {
		t.Fatalf("after a completion: %+v", board)
	}
	rt.achievements = nil
	if tabs := rt.classicMenuRankingTabs(); len(tabs) != len(classicMenuBoards) {
		t.Fatalf("without the achievements the tabs are %+v", tabs)
	}
}

/*
================
rosterTest

Two admitted players and every roster pushed to one of them.
================
*/
func rosterTest(t *testing.T) (*Runtime, *enterworld.Character, *enterworld.Character, map[string][]wire.Frame) {
	t.Helper()
	wearer, late := instanceWorldTestCharacter(11, "Wearer"), instanceWorldTestCharacter(12, "Late")
	away := instanceWorldTestCharacter(13, "Away")
	away.SrAchievements = &domain.SrAchievements{Worn: achievementHunterTitle, Titles: map[uint32]int64{achievementHunterTitle: 1}}
	rt, _ := newInstanceWorldRuntime(t, wearer, late, away)
	rt.achievements = &achievementsRuntime{table: achievementsTestTable(t)}
	wearer.SrAchievements = &domain.SrAchievements{Titles: map[uint32]int64{achievementHunterTitle: 1, achievementClimbTitle: 1}}
	admitInstanceWorldCharacter(t, rt, wearer, 1, instanceWorldTestStart)
	pushed := map[string][]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, frames []wire.Frame) { pushed[name] = append(pushed[name], frames...) }
	rt.PushShardPeerFrames = func(string, string, []wire.Frame) {}
	return rt, wearer, late, pushed
}

/*
================
lastRoster

The last whole roster among frames.
================
*/
func lastRoster(frames []wire.Frame) string {
	roster := ""
	for _, frame := range frames {
		if frame.Opcode == achievements.OpRoster {
			roster = string(frame.Payload)
		}
	}
	return roster
}

/*
================
TestAchievementsRosterAtGameReady

The report of 2026-12-10: a title worn while another player was
still logging in never reached him, and a teleport did not help. Now his
whole roster is built when his scene goes live: a title worn during his
login is in it, and every teleport sends the roster as it stands then.
An offline wearer is never in it; with nobody wearing a title it still
goes out, empty. Off, nothing is sent.
================
*/
func TestAchievementsRosterAtGameReady(t *testing.T) {
	rt, wearer, late, pushed := rosterTest(t)
	rt.AchievementsEntryFrames(testDivision, late)
	admitInstanceWorldCharacter(t, rt, late, 2, instanceWorldTestStart)
	gameReady := func() string {
		t.Helper()
		before := len(pushed[late.Name])
		rt.ReconcileScene(&transport.Session{ID: 2}, testDivision, late)
		if len(pushed[late.Name]) != before+1 {
			t.Fatalf("game-ready sent %d frames, want the roster", len(pushed[late.Name])-before)
		}
		return lastRoster(pushed[late.Name])
	}
	// The wearer puts his title on while the late player still loads.
	rt.HandleAchievements(testDivision, wearer, achievements.EncodeRequest(achievements.RequestWear, achievementHunterTitle))
	if len(pushed[late.Name]) != 0 {
		t.Fatal("the loading player was sent a roster before his scene went live")
	}
	if got := gameReady(); got != `{"v":1,"full":true,"titles":[{"n":"Wearer","t":"Hunter","c":"#ffaaaa","chat":1}]}` {
		t.Fatalf("the roster at game-ready: %s", got)
	}
	// A change of title between two scenes: the teleport's roster has it.
	rt.HandleAchievements(testDivision, wearer, achievements.EncodeRequest(achievements.RequestWear, achievementClimbTitle))
	if got := gameReady(); got != `{"v":1,"full":true,"titles":[{"n":"Wearer","t":"Climber","c":"#aaffaa"}]}` {
		t.Fatalf("the roster after a teleport: %s", got)
	}
	late.SrAchievements = &domain.SrAchievements{Worn: achievementHunterTitle, Titles: map[uint32]int64{achievementHunterTitle: 1}}
	if got := gameReady(); got != `{"v":1,"full":true,"titles":[{"n":"Late","t":"Hunter","c":"#ffaaaa","chat":1},{"n":"Wearer","t":"Climber","c":"#aaffaa"}]}` {
		t.Fatalf("the roster with the player's own title: %s", got)
	}
	rt.HandleAchievements(testDivision, wearer, achievements.EncodeRequest(achievements.RequestRemove, 0))
	late.SrAchievements = nil
	if got := gameReady(); got != `{"v":1,"full":true,"titles":[]}` {
		t.Fatalf("the roster without a wearer: %s", got)
	}
	rt.achievements = nil
	clear(pushed)
	rt.ReconcileScene(&transport.Session{ID: 2}, testDivision, late)
	if len(pushed) != 0 {
		t.Fatal("the switch is off, yet game-ready sent a roster")
	}
}
