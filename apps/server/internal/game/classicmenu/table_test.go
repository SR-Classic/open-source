/*
===========================================================================

table_test.go - a list's projection and its short memory

===========================================================================
*/

package classicmenu

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestUniquesEntryNeedsNoContent(t *testing.T) {
	menu, err := Compile(rows("1|30|1|Uniques|icon/a.ddj|uniques|0|ALWAYS"), nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	entry, ok := menu.Entry(30, State{})
	if !ok || entry.Kind != KindUniques {
		t.Errorf("Entry(30) = %+v, %v", entry, ok)
	}
	if _, _, ok := menu.Page(30, State{}); ok {
		t.Error("a list entry answered a written page")
	}
	if _, ok := menu.Entry(31, State{}); ok {
		t.Error("an entry that does not exist was found")
	}
}

func TestEntryChecksTheCondition(t *testing.T) {
	menu := compiled(t)
	if _, ok := menu.Entry(20, State{}); ok {
		t.Error("the winter entry was found outside the event")
	}
	if _, ok := menu.Entry(20, State{Christmas: true}); !ok {
		t.Error("the winter entry was not found during the event")
	}
}

func TestEncodeTableKeepsItsBounds(t *testing.T) {
	table := Table{
		Columns: []Column{{Title: "Unique", Width: 190, Align: AlignLeft}, {Title: "Status", Width: 70, Align: AlignCenter}},
		Rows: [][]Cell{
			{{Text: "Tiger Girl"}, {Text: "ALIVE", Tone: ToneGood}, {Text: "a cell past the columns"}},
			{{Text: strings.Repeat("x", MaxCellRunes+20)}},
		},
		Note: "fresh",
	}
	got := string(EncodeTable(Entry{ID: 30, Title: "Uniques"}, table))
	want := `{"version":1,"entry":30,"title":"Uniques","tabs":[],"tab":0,"columns":[{"title":"Unique","width":190,"align":"left"},{"title":"Status","width":70,"align":"center"}],` +
		`"rows":[[{"text":"Tiger Girl"},{"text":"ALIVE","tone":"good"}],[{"text":"` + strings.Repeat("x", MaxCellRunes) + `"},{"text":""}]],"note":"fresh"}`
	if got != want {
		t.Errorf("table projection =\n%s\nwant\n%s", got, want)
	}
	for range MaxTableRows + 50 {
		table.Rows = append(table.Rows, []Cell{{Text: "row"}})
	}
	var decoded struct{ Rows [][]Cell }
	if err := json.Unmarshal(EncodeTable(Entry{ID: 30}, table), &decoded); err != nil || len(decoded.Rows) != MaxTableRows {
		t.Errorf("a long list encodes %d rows, the bound is %d (error %v)", len(decoded.Rows), MaxTableRows, err)
	}
	if got := string(EncodeTable(Entry{ID: 30}, Table{})); !strings.Contains(got, `"columns":[],"rows":[]`) {
		t.Errorf("an empty list encodes as %s", got)
	}
}

func TestTableCacheBuildsOncePerLife(t *testing.T) {
	var cache TableCache
	built := 0
	build := func() Table {
		built++
		return Table{Note: "list"}
	}
	now := time.Unix(1000, 0)
	// 2000 readers inside one life build the list once.
	for i := range 2000 {
		cache.Get("uniques:a", now.Add(time.Duration(i)*time.Millisecond), 5*time.Second, build)
	}
	if built != 1 {
		t.Fatalf("2000 readers built the list %d times", built)
	}
	cache.Get("uniques:a", now.Add(5*time.Second), 5*time.Second, build)
	cache.Get("uniques:b", now, 5*time.Second, build)
	if built != 3 {
		t.Errorf("after one life and another key the list was built %d times, want 3", built)
	}
	// A clock that steps back does not serve a list from the future.
	cache.Get("uniques:a", now, 5*time.Second, build)
	if built != 4 {
		t.Errorf("a clock stepping back served a remembered list (%d builds)", built)
	}
}

func TestEncodeTableCarriesItsTabs(t *testing.T) {
	table := Table{Tabs: []Tab{{ID: 0, Title: "Level"}, {ID: 1, Title: "Gear"}}, Tab: 1}
	if got := string(EncodeTable(Entry{ID: 40, Title: "Ranking"}, table)); !strings.Contains(got, `"tabs":[{"id":0,"title":"Level"},{"id":1,"title":"Gear"}],"tab":1`) {
		t.Errorf("the tabs encode as %s", got)
	}
}

func TestDecodeView(t *testing.T) {
	if entry, view, ok := DecodeView([]byte{RequestView, 0x28, 0x00, 3}); !ok || entry != 40 || view != 3 {
		t.Errorf("view request = %d, %d, %v", entry, view, ok)
	}
	for name, payload := range map[string][]byte{
		"three bytes": {RequestView, 40, 0}, "five bytes": {RequestView, 40, 0, 1, 1}, "open with a view": {RequestOpen, 40, 0, 1},
		"no entry": {RequestView, 0, 0, 1}, "entry out of range": {RequestView, 0xff, 0xff, 1},
	} {
		if _, _, ok := DecodeView(payload); ok {
			t.Errorf("%s: DecodeView accepted % x", name, payload)
		}
	}
	if _, _, ok := DecodeRequest([]byte{RequestView, 40, 0}); ok {
		t.Error("a view request without its view passed as a plain request")
	}
}

func TestDecodeAct(t *testing.T) {
	if entry, mode, ok := DecodeAct([]byte{RequestAct, 0x3c, 0x00, 0x0b, 0x00}); !ok || entry != 60 || mode != 11 {
		t.Errorf("act request = %d, %d, %v", entry, mode, ok)
	}
	for name, payload := range map[string][]byte{
		"four bytes": {RequestAct, 60, 0, 11}, "six bytes": {RequestAct, 60, 0, 11, 0, 0}, "view with a mode": {RequestView, 60, 0, 11, 0},
		"no entry": {RequestAct, 0, 0, 11, 0}, "no mode": {RequestAct, 60, 0, 0, 0}, "mode out of range": {RequestAct, 60, 0, 0xff, 0xff},
	} {
		if _, _, ok := DecodeAct(payload); ok {
			t.Errorf("%s: DecodeAct accepted % x", name, payload)
		}
	}
}
