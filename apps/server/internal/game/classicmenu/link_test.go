/*
===========================================================================

link_test.go - LINK entries: only an https address ever reaches a client

===========================================================================
*/

package classicmenu

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLinkEntryCarriesItsAddress(t *testing.T) {
	menu, err := Compile(rows("1|5|1|Discord|icon/a.ddj|link|https://discord.gg/example|ALWAYS;1|10|2|Rules|icon/a.ddj|PAGE|1|ALWAYS"), rows(testPages))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var list struct {
		Entries []map[string]any
	}
	if err := json.Unmarshal(EncodeMenu(menu.Visible(State{})), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Entries) != 2 || list.Entries[0]["kind"] != "link" || list.Entries[0]["url"] != "https://discord.gg/example" {
		t.Errorf("link entry = %+v", list.Entries)
	}
	if _, has := list.Entries[1]["url"]; has {
		t.Error("a page entry carries an address")
	}
	// A link is opened by the client alone; the server has no page for it.
	if _, _, ok := menu.Page(5, State{}); ok {
		t.Error("a link entry answered a page")
	}
}

func TestLinkEntryRefusesEverythingButHTTPS(t *testing.T) {
	for _, link := range []string{
		"", "discord.gg/example", "http://example.com", "javascript:alert(1)", "file:///c:/windows", "data:text/html,x",
		"https://", "https:///path", "https://user:pw@example.com", "https://example.com/a b", "https://example.com/\"x",
		"https://example.com/<x>", "//example.com", "HTTPS ://example.com", "https://example.com/" + strings.Repeat("a", MaxLinkBytes),
	} {
		if _, err := Compile(rows("1|5|1|Discord|icon/a.ddj|LINK|"+link+"|ALWAYS"), nil); err == nil {
			t.Errorf("the link %q was accepted", link)
		}
	}
	for _, link := range []string{"https://discord.gg/example", "https://sr-classic.com", "https://www.youtube.com/watch?v=abc&t=10s#top"} {
		if _, err := Compile(rows("1|5|1|Discord|icon/a.ddj|LINK|"+link+"|ALWAYS"), nil); err != nil {
			t.Errorf("the link %q was refused: %v", link, err)
		}
	}
}
