/*
===========================================================================

battleground_test.go - the lobby's tables and its projection

===========================================================================
*/

package classicmenu

import (
	"strings"
	"testing"
)

// Two categories and three modes; one mode and one category are switched off.
const (
	testCategories = "1|1|20|Battleground;1|2|10|Solo PvE;0|3|30|Ranked;// service|category|order|title"
	testModes      = "1|10|1|20|Capture the Flag|icon/a.ddj|ctf|4|16|300|600|20|60|any|Two teams, three flags;" +
		"1|11|2|10|Survival Arena|icon/b.ddj|SURVIVAL_ARENA|1|1|0|0|20|140|CH;" +
		"0|12|1|10|Team Deathmatch|icon/c.ddj|CTF|8|16|300|600|40|140|ANY|Off for now"
)

func TestCompileBattlegroundOrdersTabsAndCards(t *testing.T) {
	lobby, err := CompileBattleground(rows(testCategories), rows(testModes))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	categories := lobby.Categories()
	if len(categories) != 2 || categories[0].Title != "Solo PvE" || categories[1].Title != "Battleground" {
		t.Errorf("the tabs are %+v", categories)
	}
	modes := lobby.Modes(1)
	if len(modes) != 1 || modes[0].Title != "Capture the Flag" || modes[0].Game != GameFlagWar ||
		modes[0].MinPlayers != 4 || modes[0].MaxPlayers != 16 || modes[0].RegisterSeconds != 300 ||
		modes[0].CooldownSeconds != 600 || modes[0].MinLevel != 20 || modes[0].MaxLevel != 60 || modes[0].Race != RaceAny ||
		modes[0].Summary != "Two teams, three flags" {
		t.Errorf("the Battleground tab holds %+v", modes)
	}
	if solo := lobby.Modes(2); len(solo) != 1 || solo[0].Summary != "" || solo[0].Race != RaceChinese || solo[0].MaxLevel != 140 {
		t.Errorf("the solo tab holds %+v", solo)
	}
	if got := strings.Join(lobby.Icons(), ","); got != "icon/b.ddj,icon/a.ddj" {
		t.Errorf("the lobby's pictures are %q", got)
	}
	var none *Battleground
	if none.Categories() != nil || none.Modes(1) != nil || none.Icons() != nil {
		t.Error("a nil lobby holds something")
	}
}

func TestCompileBattlegroundRefusesBrokenTables(t *testing.T) {
	mode := func(cells string) string { return "1|10|1|20|Capture the Flag|icon/a.ddj|" + cells }
	cases := map[string][2]string{
		"no category":       {"0|1|20|Battleground", testModes},
		"duplicate tab":     {"1|1|20|A;1|1|30|B", testModes},
		"tab without title": {"1|1|20| ", testModes},
		"unknown game":      {testCategories, mode("CHESS|4|16|300|600|20|140|ANY")},
		"unknown category":  {testCategories, "1|10|9|20|X|icon/a.ddj|CTF|4|16|300|600|20|140|ANY"},
		"switched-off tab":  {testCategories, "1|10|3|20|X|icon/a.ddj|CTF|4|16|300|600|20|140|ANY"},
		"max below min":     {testCategories, mode("CTF|8|4|300|600|20|140|ANY")},
		"no players":        {testCategories, mode("CTF|0|4|300|600|20|140|ANY")},
		"bad icon":          {testCategories, "1|10|1|20|X|icon/../a.ddj|CTF|4|16|300|600|20|140|ANY"},
		"level zero":        {testCategories, mode("CTF|4|16|300|600|0|140|ANY")},
		"level max below":   {testCategories, mode("CTF|4|16|300|600|60|40|ANY")},
		"unknown race":      {testCategories, mode("CTF|4|16|300|600|20|140|ELF")},
		"short row":         {testCategories, mode("CTF|4|16|300")},
		"duplicate mode":    {testCategories, mode("CTF|4|16|300|600|20|140|ANY") + ";" + mode("CTF|4|16|300|600|20|140|ANY")},
		"long summary":      {testCategories, mode("CTF|4|16|300|600|20|140|ANY|" + strings.Repeat("x", MaxSummaryRunes+1))},
	}
	for name, tables := range cases {
		if _, err := CompileBattleground(rows(tables[0]), rows(tables[1])); err == nil {
			t.Errorf("%s: CompileBattleground accepted the tables", name)
		}
	}
}

func TestBattlegroundEntryIsALobbyToTheClient(t *testing.T) {
	menu, err := Compile(rows("1|60|1|Battleground|icon/a.ddj|battleground|0|ALWAYS"), nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if list := string(EncodeMenu(menu.Visible(State{}))); !strings.Contains(list, `"kind":"lobby"`) {
		t.Errorf("the client is not told the entry is the lobby: %s", list)
	}
	if !menu.hasKind(KindBattleground) || menu.Battleground() != nil {
		t.Error("a compiled menu claims a lobby it was not given")
	}
	lobby, _ := CompileBattleground(rows(testCategories), rows(testModes))
	menu.UseBattleground(lobby)
	if menu.Battleground() != lobby {
		t.Error("the menu does not hold the lobby it was given")
	}
}

func TestEncodeLobby(t *testing.T) {
	lobby := Lobby{
		Tabs: []Tab{{ID: 2, Title: "Solo PvE"}, {ID: 1, Title: "Battleground"}}, Tab: 1,
		Cards: []Card{{ID: 10, Title: "Capture the Flag", Icon: "icon/a.ddj", Subtitle: "4 to 16 players, level 20+",
			Status: "REGISTER", Tone: ToneWarn, Have: 3, Need: 4, Max: 16, Line: "7 min left"}},
		Note: "note",
	}
	got := string(EncodeLobby(Entry{ID: 60, Title: "Battleground"}, lobby))
	want := `{"version":1,"entry":60,"title":"Battleground","tabs":[{"id":2,"title":"Solo PvE"},{"id":1,"title":"Battleground"}],"tab":1,` +
		`"cards":[{"id":10,"title":"Capture the Flag","icon":"icon/a.ddj","subtitle":"4 to 16 players, level 20+","status":"REGISTER",` +
		`"tone":"warn","have":3,"need":4,"max":16,"line":"7 min left","action":"","enabled":false}],"note":"note"}`
	if got != want {
		t.Errorf("lobby projection =\n%s\nwant\n%s", got, want)
	}
	for range MaxLobbyCards + 5 {
		lobby.Cards = append(lobby.Cards, Card{ID: 1})
	}
	if count := strings.Count(string(EncodeLobby(Entry{ID: 60}, lobby)), `"id":`); count != MaxLobbyCards+2 {
		t.Errorf("a crowded tab encodes %d ids, want %d cards and 2 tabs", count, MaxLobbyCards)
	}
}

/*
================
TestCompileBattlegroundReadsTheRewards

The two reward cells behind the summary: an item codename, "xxx" or
nothing for none, and anything else is refused.
================
*/
func TestCompileBattlegroundReadsTheRewards(t *testing.T) {
	row := "1|20|1|10|Team Deathmatch|icon/a.ddj|TDM|2|16|60|120|60|140|ANY|Most kills wins."
	read := func(tail string) (Mode, error) {
		lobby, err := CompileBattleground(rows("1|1|10|Battleground"), rows(row+tail))
		if err != nil {
			return Mode{}, err
		}
		return lobby.Modes(1)[0], nil
	}
	if mode, err := read("|ITEM_ETC_BG_CHEST_BATTLE|ITEM_ETC_BG_CHEST_VICTORY"); err != nil ||
		mode.RewardAll != "ITEM_ETC_BG_CHEST_BATTLE" || mode.RewardWinner != "ITEM_ETC_BG_CHEST_VICTORY" {
		t.Errorf("two rewards read as %+v, %v", mode, err)
	}
	if mode, err := read("|xxx|ITEM_ETC_BG_CHEST_VICTORY"); err != nil || mode.RewardAll != "" || mode.RewardWinner != "ITEM_ETC_BG_CHEST_VICTORY" {
		t.Errorf("xxx and a winners' reward read as %+v, %v", mode, err)
	}
	if mode, err := read(""); err != nil || mode.RewardAll != "" || mode.RewardWinner != "" {
		t.Errorf("a row without reward cells reads as %+v, %v", mode, err)
	}
	if _, err := read("|a chest|xxx"); err == nil {
		t.Error("a reward that is no codename was accepted")
	}
}
