/*
===========================================================================

stonecheckfirst_test.go - a magic stone that does not fit is refused before its roll

===========================================================================
*/

package alchemy

import (
	"errors"
	"reflect"
	"testing"

	"opensro.online/server/internal/game/item/inventory"
)

/*
================
shieldOnlyStone

The fixture's magic stone, turned into one whose option belongs on a
shield while the target is a weapon.
================
*/
func shieldOnlyStone() (*Catalog, []inventory.Item) {
	c, items := stoneFixture(true)
	c.Magic[15] = Magic{ID: 15, Name: "MATTR_SHIELD", Degree: 1, Tag: 0x73686965, Categories: []string{"shield"}}
	r := c.Items["stone"]
	r.Descriptions[0] = "MATTR_SHIELD"
	c.Items["stone"] = r
	return c, items
}

/*
================
TestStoneCheckFirstRefusesAnUnfitStoneWithoutRolling

Off is native: the failed roll spends the stone. On refuses with the
gate's own code before any draw, so nothing is spent however often the
player presses fuse.
================
*/
func TestStoneCheckFirstRefusesAnUnfitStoneWithoutRolling(t *testing.T) {
	c, items := shieldOnlyStone()
	result, e := c.Stone(items, []uint8{13, 14}, true, 0, sequence(t, 51))
	if e != nil || result.Success || len(result.Items) != 1 {
		t.Fatalf("native failed roll: %+v, %v", result, e)
	}

	c.StoneCheckFirst = true
	before := clone(items)
	if _, e := c.Stone(items, []uint8{13, 14}, true, 0, sequence(t)); !errors.Is(e, Refusal(9)) {
		t.Fatalf("checked first: %v, want refusal 9 without a draw", e)
	}
	if !reflect.DeepEqual(items, before) {
		t.Fatal("a refused stone changed the bag")
	}
}

/*
================
TestStoneCheckFirstLeavesAFittingStoneAlone

A stone that fits rolls as before: a failed roll spends it, a passed one
applies it.
================
*/
func TestStoneCheckFirstLeavesAFittingStoneAlone(t *testing.T) {
	for _, on := range []bool{false, true} {
		c, items := stoneFixture(true)
		c.StoneCheckFirst = on
		failed, e := c.Stone(items, []uint8{13, 14}, true, 0, sequence(t, 51))
		if e != nil || failed.Success || len(failed.Items) != 1 {
			t.Fatalf("check first %v, failed roll: %+v, %v", on, failed, e)
		}
		passed, e := c.Stone(items, []uint8{13, 14}, true, 0, sequence(t, 50, 1, 100))
		if e != nil || !passed.Success || !reflect.DeepEqual(passed.Items[0].MagicOptions, []uint64{2<<32 | 11}) {
			t.Fatalf("check first %v, passed roll: %+v, %v", on, passed, e)
		}
	}
}

/*
================
TestParseStoneCheckFirst
================
*/
func TestParseStoneCheckFirst(t *testing.T) {
	for text, want := range map[string]bool{"": false, "off": false, "on": true, " ON ": true} {
		if got, e := ParseStoneCheckFirst(text); e != nil || got != want {
			t.Fatalf("%q: %v, %v", text, got, e)
		}
	}
	if _, e := ParseStoneCheckFirst("maybe"); e == nil {
		t.Fatal("a typo passed for a setting")
	}
}
