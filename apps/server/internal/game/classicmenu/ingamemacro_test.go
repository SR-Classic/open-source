/*
===========================================================================

ingamemacro_test.go - the menu's Ingame Macro entry in both positions

===========================================================================
*/

package classicmenu

import (
	"strings"
	"testing"
)

// A page everyone sees; the macro's entry comes from the macro's own table.
const macroEntries = "1|10|20|Server Rules|icon/etc/rules.ddj|PAGE|1|ALWAYS"

/*
================
TestIngameMacroEntryFollowsTheShard

Off is the native game: the entry is not listed and cannot be opened, so
no client learns there is a macro. On, it is listed as kind "macro".
================
*/
func TestIngameMacroEntryFollowsTheShard(t *testing.T) {
	menu, err := Compile(rows(macroEntries), rows(testPages))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if err := menu.AddIngameMacro("40", "30", "Ingame Macro", "icon/etc/macro.ddj"); err != nil {
		t.Fatalf("AddIngameMacro: %v", err)
	}
	off := string(EncodeMenu(menu.Visible(State{})))
	if strings.Contains(off, "Ingame Macro") || strings.Contains(off, `"kind":"macro"`) {
		t.Fatalf("a shard without the macro lists it: %s", off)
	}
	if _, found := menu.Entry(40, State{}); found {
		t.Fatal("a shard without the macro opens its entry")
	}
	on := string(EncodeMenu(menu.Visible(State{IngameMacro: true})))
	if !strings.Contains(on, `"kind":"macro"`) {
		t.Fatalf("a shard with the macro does not list it: %s", on)
	}
	if entry, found := menu.Entry(40, State{IngameMacro: true}); !found || entry.Kind != KindIngameMacro {
		t.Fatalf("the macro entry reads %+v, found %v", entry, found)
	}
}

/*
================
TestIngameMacroEntryComesFromItsOwnTable

The entry table never names the macro, and the macro's line is checked
like a row of that table: a used number, a bad picture and a second line
are refused.
================
*/
func TestIngameMacroEntryComesFromItsOwnTable(t *testing.T) {
	if _, err := Compile(rows(macroEntries+";1|40|30|Ingame Macro|icon/etc/macro.ddj|INGAME_MACRO|0|ALWAYS"), rows(testPages)); err == nil {
		t.Fatal("the entry table named the macro and was accepted")
	}
	menu, err := Compile(rows(macroEntries), rows(testPages))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if err := menu.AddIngameMacro("10", "30", "Ingame Macro", "icon/etc/macro.ddj"); err == nil {
		t.Fatal("the number of another entry was accepted")
	}
	if err := menu.AddIngameMacro("40", "30", "Ingame Macro", "../macro.ddj"); err == nil {
		t.Fatal("a picture outside the art was accepted")
	}
	if err := menu.AddIngameMacro("40", "30", "Ingame Macro", "icon/etc/macro.ddj"); err != nil {
		t.Fatalf("AddIngameMacro: %v", err)
	}
	if err := menu.AddIngameMacro("41", "31", "Ingame Macro", "icon/etc/macro.ddj"); err == nil {
		t.Fatal("a second macro entry was accepted")
	}
}
