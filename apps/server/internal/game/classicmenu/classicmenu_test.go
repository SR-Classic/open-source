/*
===========================================================================

classicmenu_test.go - the menu tables: switch, validation, conditions, wire

===========================================================================
*/

package classicmenu

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// rows splits "a|b|c;d|e|f" into table rows; a cell may hold spaces.
func rows(text string) [][]string {
	var out [][]string
	for _, line := range strings.Split(text, ";") {
		out = append(out, strings.Split(line, "|"))
	}
	return out
}

// Two entries: a page everyone sees, listed second, and the winter page,
// listed first and seen only while the event runs.
const (
	testEntries = "1|10|20|Server Rules|icon/etc/rules.ddj|PAGE|1|ALWAYS;" +
		"1|20|10|Winter Event|icon/etc/winter.ddj|page|2|event_christmas;" +
		"0|30|5|Hidden|icon/etc/hidden.ddj|PAGE|1|ALWAYS;" +
		"// service|entry|order|title|icon|kind|content|condition"
	testPages = "1|1|2|TEXT|Be kind.;" +
		"1|1|1|HEAD|Rules;" +
		"1|2|1|TEXT|Snow slaves carry socks.;" +
		"1|2|2|TEXT;" +
		"0|2|3|TEXT|Switched off."
)

func compiled(t *testing.T) *Menu {
	t.Helper()
	menu, err := Compile(rows(testEntries), rows(testPages))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return menu
}

func TestParseEnabled(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "1": true, "true": true} {
		got, err := ParseEnabled(text)
		if err != nil || got != want {
			t.Errorf("ParseEnabled(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	if _, err := ParseEnabled("yes"); err == nil {
		t.Error("ParseEnabled(\"yes\") accepted a value that is neither on nor off")
	}
}

func TestVisibleFollowsOrderServiceAndCondition(t *testing.T) {
	menu := compiled(t)
	titles := func(state State) string {
		var out []string
		for _, entry := range menu.Visible(state) {
			out = append(out, entry.Title)
		}
		return strings.Join(out, ",")
	}
	if got := titles(State{}); got != "Server Rules" {
		t.Errorf("without the event the menu lists %q", got)
	}
	if got := titles(State{Christmas: true}); got != "Winter Event,Server Rules" {
		t.Errorf("during the event the menu lists %q", got)
	}
	var none *Menu
	if got := none.Visible(State{Christmas: true}); got != nil {
		t.Errorf("a nil menu lists %v", got)
	}
}

func TestPageChecksTheConditionAgain(t *testing.T) {
	menu := compiled(t)
	entry, lines, ok := menu.Page(10, State{})
	if !ok || entry.Title != "Server Rules" || len(lines) != 2 || lines[0] != (Line{StyleHead, "Rules"}) || lines[1] != (Line{StyleText, "Be kind."}) {
		t.Errorf("Page(10) = %+v, %+v, %v", entry, lines, ok)
	}
	if _, _, ok := menu.Page(20, State{}); ok {
		t.Error("the winter page opened while the event does not run")
	}
	_, lines, ok = menu.Page(20, State{Christmas: true})
	if !ok || len(lines) != 2 || lines[1] != (Line{StyleText, ""}) {
		t.Errorf("Page(20) during the event = %+v, %v", lines, ok)
	}
	for _, id := range []int{0, 30, 99} {
		if _, _, ok := menu.Page(id, State{Christmas: true}); ok {
			t.Errorf("Page(%d) opened an entry that is not in service", id)
		}
	}
}

func TestCompileRefusesBrokenTables(t *testing.T) {
	long := strings.Repeat("x", MaxLineRunes+1)
	cases := map[string][2]string{
		"short entry row":   {"1|10|20|Rules|icon/etc/rules.ddj|PAGE|1", testPages},
		"duplicate entry":   {"1|10|1|A|icon/a.ddj|PAGE|1|ALWAYS;1|10|2|B|icon/b.ddj|PAGE|1|ALWAYS", testPages},
		"unknown kind":      {"1|10|1|A|icon/a.ddj|BROWSER|1|ALWAYS", testPages},
		"unknown condition": {"1|10|1|A|icon/a.ddj|PAGE|1|IN_TOWN", testPages},
		"page without line": {"1|10|1|A|icon/a.ddj|PAGE|7|ALWAYS", testPages},
		"empty title":       {"1|10|1| |icon/a.ddj|PAGE|1|ALWAYS", testPages},
		"long title":        {"1|10|1|" + strings.Repeat("x", MaxTitleRunes+1) + "|icon/a.ddj|PAGE|1|ALWAYS", testPages},
		"icon steps up":     {"1|10|1|A|icon/../a.ddj|PAGE|1|ALWAYS", testPages},
		"icon backslash":    {`1|10|1|A|icon\a.ddj|PAGE|1|ALWAYS`, testPages},
		"entry not number":  {"1|ten|1|A|icon/a.ddj|PAGE|1|ALWAYS", testPages},
		"unknown style":     {testEntries, "1|1|1|BOLD|Rules;1|2|1|TEXT|x"},
		"heading no text":   {testEntries, "1|1|1|HEAD;1|2|1|TEXT|x"},
		"long line":         {testEntries, "1|1|1|TEXT|" + long + ";1|2|1|TEXT|x"},
		"control character": {testEntries, "1|1|1|TEXT|a\x01b;1|2|1|TEXT|x"},
		"short page row":    {testEntries, "1|1|1;1|2|1|TEXT|x"},
	}
	for name, tables := range cases {
		if _, err := Compile(rows(tables[0]), rows(tables[1])); err == nil {
			t.Errorf("%s: Compile accepted the tables", name)
		}
	}
}

func TestCompileBoundsEntriesAndLines(t *testing.T) {
	var entries, lines []string
	for i := 1; i <= MaxEntries+1; i++ {
		entries = append(entries, "1|"+strconv.Itoa(i)+"|1|A|icon/a.ddj|PAGE|1|ALWAYS")
	}
	if _, err := Compile(rows(strings.Join(entries, ";")), rows(testPages)); err == nil {
		t.Errorf("Compile accepted %d entries", MaxEntries+1)
	}
	for i := 0; i <= MaxPageLines; i++ {
		lines = append(lines, "1|1|"+strconv.Itoa(i)+"|TEXT|x")
	}
	if _, err := Compile(rows("1|10|1|A|icon/a.ddj|PAGE|1|ALWAYS"), rows(strings.Join(lines, ";"))); err == nil {
		t.Errorf("Compile accepted a page of %d lines", MaxPageLines+1)
	}
}

func TestAnEmptyMenuIsValid(t *testing.T) {
	menu, err := Compile(rows("0|10|1|A|icon/a.ddj|PAGE|1|ALWAYS"), nil)
	if err != nil || len(menu.Visible(State{Christmas: true})) != 0 {
		t.Errorf("a menu with no entry in service: %v, %v", menu, err)
	}
}

func TestProjections(t *testing.T) {
	menu := compiled(t)
	var list struct {
		Version int
		Entries []map[string]any
	}
	if err := json.Unmarshal(EncodeMenu(menu.Visible(State{Christmas: true})), &list); err != nil {
		t.Fatal(err)
	}
	if list.Version != ProjectionVersion || len(list.Entries) != 2 || list.Entries[0]["title"] != "Winter Event" ||
		list.Entries[0]["icon"] != "icon/etc/winter.ddj" || list.Entries[0]["kind"] != "page" || list.Entries[0]["id"] != float64(20) {
		t.Errorf("menu projection = %+v", list)
	}
	if _, leaked := list.Entries[0]["condition"]; leaked {
		t.Error("the menu projection tells the client an entry's condition")
	}
	if got := string(EncodeMenu(nil)); got != `{"version":1,"entries":[]}` {
		t.Errorf("an empty menu encodes as %s", got)
	}
	entry, lines, _ := menu.Page(10, State{})
	if got := string(EncodePage(entry, lines)); got != `{"version":1,"entry":10,"title":"Server Rules","lines":[{"style":"head","text":"Rules"},{"style":"text","text":"Be kind."}]}` {
		t.Errorf("page projection = %s", got)
	}
}

func TestDecodeRequest(t *testing.T) {
	if op, entry, ok := DecodeRequest([]byte{RequestList, 0, 0}); !ok || op != RequestList || entry != 0 {
		t.Errorf("list request = %d, %d, %v", op, entry, ok)
	}
	if op, entry, ok := DecodeRequest([]byte{RequestOpen, 0x14, 0x00}); !ok || op != RequestOpen || entry != 20 {
		t.Errorf("open request = %d, %d, %v", op, entry, ok)
	}
	for name, payload := range map[string][]byte{
		"empty": {}, "short": {1, 20}, "long": {1, 20, 0, 0}, "unknown operation": {2, 20, 0},
		"list names an entry": {0, 1, 0}, "open names none": {1, 0, 0}, "entry out of range": {1, 0xff, 0xff},
	} {
		if _, _, ok := DecodeRequest(payload); ok {
			t.Errorf("%s: DecodeRequest accepted % x", name, payload)
		}
	}
}
