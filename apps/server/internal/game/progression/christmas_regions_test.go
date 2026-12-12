/*
===========================================================================

christmas_regions_test.go - the regions the winter event leaves alone

===========================================================================
*/
package progression

import "testing"

/*
================
TestParseChristmasExcludedRegions

Unset, empty and "off" name no region; a list names its ids in decimal
or hex and its boxes by column and row; a malformed entry is an error
and never a silent skip.
================
*/
func TestParseChristmasExcludedRegions(t *testing.T) {
	for _, value := range []string{"", "  ", "off", "OFF"} {
		regions, err := ParseChristmasExcludedRegions(value)
		if err != nil || regions != nil {
			t.Fatalf("%q: regions %v, error %v; want none", value, regions, err)
		}
	}
	regions, err := ParseChristmasExcludedRegions(" 31188, 0x79d5 ,24744")
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 3 || !regions[31188] || !regions[0x79d5] || !regions[24744] {
		t.Fatalf("regions = %v, want 31188, 0x79d5 and 24744", regions)
	}
	box, err := ParseChristmasExcludedRegions("102-119:67-79, 31188")
	if err != nil {
		t.Fatal(err)
	}
	if len(box) != 18*13+1 || !box[67*256+102] || !box[79*256+119] || box[66*256+102] || box[67*256+120] || !box[31188] {
		t.Fatalf("a box of 18 by 13 regions and one id named %d regions", len(box))
	}
	for _, value := range []string{"31188,", "abc", "0", "70000", "31188;24744", "119-102:67-79", "102-119:67", "102-119:67-200", "a-b:1-2", "1-2:3-4:5-6"} {
		if regions, err := ParseChristmasExcludedRegions(value); err == nil {
			t.Fatalf("%q parsed as %v, want an error", value, regions)
		}
	}
}

/*
================
TestChristmasEventExcludedRegions

The zero event leaves no region alone; the set a caller hands over is
the set the event reports.
================
*/
func TestChristmasEventExcludedRegions(t *testing.T) {
	var event ChristmasEvent
	if event.ExcludedRegions() != nil {
		t.Fatalf("the zero event excludes %v, want nothing", event.ExcludedRegions())
	}
	event = event.WithExcludedRegions(map[uint16]bool{31188: true})
	if !event.ExcludedRegions()[31188] || event.ExcludedRegions()[31189] {
		t.Fatalf("excluded = %v, want 31188 only", event.ExcludedRegions())
	}
}
