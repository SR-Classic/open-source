/*
===========================================================================

ingamemacro_test.go - the Ingame Macro's setting in both positions

===========================================================================
*/

package ingamemacro

import "testing"

/*
================
TestParseEnabled

Off and unset are the native game; a typo is refused, never guessed.
================
*/
func TestParseEnabled(t *testing.T) {
	for _, text := range []string{"", "off", "OFF", "0", "false", " off "} {
		if on, err := ParseEnabled(text); err != nil || on {
			t.Fatalf("%q: on=%v err=%v, want the native game", text, on, err)
		}
	}
	for _, text := range []string{"on", "ON", "1", "true", " on "} {
		if on, err := ParseEnabled(text); err != nil || !on {
			t.Fatalf("%q: on=%v err=%v, want the macro offered", text, on, err)
		}
	}
	if _, err := ParseEnabled("yes please"); err == nil {
		t.Fatal("a malformed value was accepted")
	}
}

/*
================
TestCompile

One row in service is the macro's line; none, two or a short one fail.
================
*/
func TestCompile(t *testing.T) {
	row := []string{"1", "40", "60", "Ingame Macro", "icon/srclassicmenu/macro.ddj"}
	offer, err := Compile([][]string{{"// service", "entry", "order", "title", "icon"}, {"0", "41", "1", "Off", "icon/x.ddj"}, row})
	if err != nil || offer != (Offer{Entry: "40", Order: "60", Title: "Ingame Macro", Icon: "icon/srclassicmenu/macro.ddj"}) {
		t.Fatalf("offer %+v, err %v", offer, err)
	}
	if _, err := Compile(nil); err == nil {
		t.Fatal("a table without a row in service was accepted")
	}
	if _, err := Compile([][]string{row, row}); err == nil {
		t.Fatal("two rows in service were accepted")
	}
	if _, err := Compile([][]string{row[:4]}); err == nil {
		t.Fatal("a short row was accepted")
	}
}
