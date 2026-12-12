/*
===========================================================================

classicmenu_battleground_test.go - the lobby's tabs and cards on request

===========================================================================
*/
package action

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
)

// lobbyTestTable splits "a|b;c|d" into rows.
func lobbyTestTable(text string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(text, ";") {
		rows = append(rows, strings.Split(line, "|"))
	}
	return rows
}

// lobbyAnswer opens the lobby entry with a request and decodes the answer.
func lobbyAnswer(t *testing.T, rt *Runtime, payload []byte) (lobby struct {
	Tabs  []classicmenu.Tab
	Tab   int
	Cards []classicmenu.Card
	Note  string
}) {
	t.Helper()
	c := instanceWorldTestCharacter(11, "MenuReader")
	frames := rt.HandleClassicMenu(testDivision, c, payload).Frames
	if len(frames) != 1 || frames[0].Opcode != classicmenu.OpLobby {
		t.Fatalf("the request % x answers %+v", payload, frames)
	}
	if err := json.Unmarshal(frames[0].Payload, &lobby); err != nil {
		t.Fatal(err)
	}
	return lobby
}

/*
================
TestClassicMenuLobbyTabsAndCards

Opening the lobby shows the first category; a view request shows another.
Capture the Flag's card carries its clock's state and its queue against
the minimum; the arena's card says whether the arena is open. An unknown
category is the first one.
================
*/
func TestClassicMenuLobbyTabsAndCards(t *testing.T) {
	rt, _ := classicMenuFixture(t, false, false)
	menu, err := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	battleground, err := classicmenu.CompileBattleground(
		lobbyTestTable("1|1|10|Solo PvE;1|2|20|Battleground;1|3|30|Ranked"),
		lobbyTestTable("1|10|2|10|Capture the Flag|icon/a.ddj|CTF|4|16|300|600|20|140|ANY|Two teams;1|11|1|10|Survival Arena|icon/b.ddj|SURVIVAL_ARENA|1|1|0|0|20|140|ANY"),
	)
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	menu.UseBattleground(battleground)
	rt.ClassicMenu = menu
	clock := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	rt.Now = func() time.Time { return clock }

	solo := lobbyAnswer(t, rt, []byte{classicmenu.RequestOpen, 60, 0})
	if len(solo.Tabs) != 3 || solo.Tabs[0].Title != "Solo PvE" || solo.Tab != 1 {
		t.Fatalf("the first answer's tabs are %+v, tab %d", solo.Tabs, solo.Tab)
	}
	if len(solo.Cards) != 1 || solo.Cards[0].Title != "Survival Arena" || solo.Cards[0].Subtitle != "Solo, level 20+" ||
		solo.Cards[0].Status != classicMenuLobbyClosed || solo.Cards[0].Need != 0 || solo.Cards[0].Action != "" {
		t.Errorf("the solo tab's card is %+v", solo.Cards)
	}

	rt.flagWar.registrants = map[string]FlagWarRegistrant{flagWarKey(testDivision, "One"): {}}
	clock = clock.Add(time.Minute)
	play := lobbyAnswer(t, rt, []byte{classicmenu.RequestView, 60, 0, 2})
	if play.Tab != 2 || len(play.Cards) != 1 {
		t.Fatalf("the Battleground tab is %+v", play)
	}
	card := play.Cards[0]
	if card.Title != "Capture the Flag" || card.Subtitle != "4 to 16 players, level 20+" || card.Status != classicMenuEventUpcoming ||
		card.Have != 1 || card.Need != 4 || card.Max != 16 || !strings.Contains(card.Line, "sign-up opens in 7 h 49 min") ||
		!strings.Contains(card.Line, classicMenuLobbySignupAt) || card.Enabled {
		t.Errorf("Capture the Flag's card is %+v", card)
	}

	clock = clock.Add(time.Minute)
	if ranked := lobbyAnswer(t, rt, []byte{classicmenu.RequestView, 60, 0, 3}); len(ranked.Cards) != 0 || ranked.Note != classicMenuLobbyNoModes {
		t.Errorf("the empty Ranked tab is %+v", ranked)
	}
	if wild := lobbyAnswer(t, rt, []byte{classicmenu.RequestView, 60, 0, 77}); wild.Tab != 1 {
		t.Errorf("an unknown category answered tab %d", wild.Tab)
	}
}

/*
================
TestClassicMenuLobbyIsBuiltOncePerLife

Readers inside one life share one built tab: the queue that grew in
between shows only after it.
================
*/
func TestClassicMenuLobbyIsBuiltOncePerLife(t *testing.T) {
	rt, _ := classicMenuFixture(t, false, false)
	menu, _ := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	battleground, _ := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Battleground"),
		lobbyTestTable("1|10|1|10|Capture the Flag|icon/a.ddj|CTF|4|16|300|600|20|140|ANY"))
	menu.UseBattleground(battleground)
	rt.ClassicMenu = menu
	clock := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	rt.Now = func() time.Time { return clock }

	if first := rt.classicMenuLobby(testDivision, nil, 1); first.Cards[0].Have != 0 {
		t.Fatalf("the empty queue shows %d", first.Cards[0].Have)
	}
	rt.flagWar.registrants = map[string]FlagWarRegistrant{flagWarKey(testDivision, "One"): {}}
	if same := rt.classicMenuLobby(testDivision, nil, 1); same.Cards[0].Have != 0 {
		t.Error("the tab was built again inside its life")
	}
	clock = clock.Add(classicMenuLobbyLife)
	if fresh := rt.classicMenuLobby(testDivision, nil, 1); fresh.Cards[0].Have != 1 {
		t.Error("the tab was not built again after its life")
	}
}

/*
================
TestClassicMenuModeRulesInWords
================
*/
func TestClassicMenuModeRulesInWords(t *testing.T) {
	for want, mode := range map[string]classicmenu.Mode{
		"Solo, level 20+":                              {MinPlayers: 1, MaxPlayers: 1, MinLevel: 20, MaxLevel: classicmenu.MaxModeLevel, Race: classicmenu.RaceAny},
		"4 to 16 players, level 60 only":               {MinPlayers: 4, MaxPlayers: 16, MinLevel: 60, MaxLevel: 60, Race: classicmenu.RaceAny},
		"2 to 8 players, level 20 to 40, Chinese only": {MinPlayers: 2, MaxPlayers: 8, MinLevel: 20, MaxLevel: 40, Race: classicmenu.RaceChinese},
		"Solo, level 1+, Europeans only":               {MinPlayers: 1, MaxPlayers: 1, MinLevel: 1, MaxLevel: classicmenu.MaxModeLevel, Race: classicmenu.RaceEuropean},
	} {
		if got := classicMenuModeRules(mode); got != want {
			t.Errorf("the rules read %q, want %q", got, want)
		}
	}
}

/*
================
TestClassicMenuModeRefusalBeforeTheTown

A dead character and one inside another mode are refused before anything
else is looked at, so nobody is pulled out of a game by another.
================
*/
func TestClassicMenuModeRefusalBeforeTheTown(t *testing.T) {
	rt, c := classicMenuFixture(t, false, false)
	mode := classicmenu.Mode{Title: "Survival Arena", MinLevel: 1, MaxLevel: classicmenu.MaxModeLevel, Race: classicmenu.RaceAny}
	c.SookArenaActive = true
	if got := rt.classicMenuModeRefusal(testDivision, c, mode); got != "Survival Arena: you are in another mode already." {
		t.Errorf("a character inside the arena is told %q", got)
	}
	c.SookArenaActive = false
	if got := rt.classicMenuModeRefusal(testDivision, c, mode); strings.Contains(got, "another mode") {
		t.Errorf("a character outside every mode is told %q", got)
	}
	mode.MinLevel, mode.MaxLevel = 130, 140
	if got := rt.classicMenuModeRefusal(testDivision, c, mode); got != "" && !strings.Contains(got, "level") && !strings.Contains(got, "town") {
		t.Errorf("a character below the level range is told %q", got)
	}
}

/*
================
TestClassicMenuArenaCardShowsEntriesAndItsButton

With the arena open, its card tells the reader his account's entries of
today and when the day turns, and carries the Enter button. A press on a
mode the lobby does not hold is ignored; a press on a team mode says that
it has no button yet or why the reader may not join.
================
*/
func TestClassicMenuArenaCardShowsEntriesAndItsButton(t *testing.T) {
	c := instanceWorldTestCharacter(11, "ArenaReader")
	rt, clock := sookFixture(t, c)
	menu, _ := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Solo PvE"),
		lobbyTestTable("1|11|1|10|Survival Arena|icon/b.ddj|SURVIVAL_ARENA|1|1|0|0|1|140|ANY;1|10|1|20|Capture the Flag|icon/a.ddj|CTF|4|16|300|600|1|140|ANY"))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	menu.UseBattleground(battleground)
	rt.ClassicMenu = menu
	lobby := rt.classicMenuLobby(testDivision, c, 1)
	arena := lobby.Cards[0]
	if arena.Status != classicMenuLobbyOpen || arena.Action != classicMenuLobbyEnter || !arena.Enabled ||
		!strings.HasPrefix(arena.Line, "Entries today: 0 of 3. Resets in ") {
		t.Errorf("the arena card is %+v at %v", arena, clock.Now())
	}
	if flag := lobby.Cards[1]; flag.Action != "" {
		t.Errorf("Capture the Flag's card has the button %q", flag.Action)
	}
	// The shared card carries nothing of one reader: the next reader starts clean.
	if shared := rt.classicMenuLobby(testDivision, nil, 1).Cards[0]; shared.Action != "" || shared.Line != "" {
		t.Errorf("a reader's entries leaked into the shared card: %+v", shared)
	}
	if frames := rt.classicMenuLobbyAct(testDivision, c, classicmenu.Entry{ID: 60}, 999); frames != nil {
		t.Errorf("a press on an unknown mode answered %+v", frames)
	}
}
