/*
===========================================================================

resetscroll_test.go - the switch, the two names and the word to the client

===========================================================================
*/

package resetscroll

import (
	"encoding/json"
	"reflect"
	"testing"

	"opensro.online/server/internal/domain"
)

/*
================
TestSwitchIsOffUnlessSaidOn
================
*/
func TestSwitchIsOffUnlessSaidOn(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "0": false, "yes": false, "on": true, " ON ": true, "1": true, "true": true} {
		t.Setenv(Env, value)
		if FromEnv() != want {
			t.Fatalf("%s=%q read as %v, want %v", Env, value, !want, want)
		}
	}
}

/*
================
TestOnlyTheTwoNamesAreScrolls
================
*/
func TestOnlyTheTwoNamesAreScrolls(t *testing.T) {
	if KindOf(StatScrollItem) != KindStat || KindOf(SkillScrollItem) != KindSkill {
		t.Fatal("a scroll's own name is not its kind")
	}
	for _, other := range []string{"", "ITEM_MALL_STATS_POINT_RECALL", StatScrollItem + "_01", "item_sr_classic_stat_reset_scroll"} {
		if KindOf(other) != KindNone {
			t.Fatalf("%q was read as a reset scroll", other)
		}
	}
}

/*
================
TestDoneBodyCarriesTheListsLeft
================
*/
func TestDoneBodyCarriesTheListsLeft(t *testing.T) {
	var body struct {
		Version   int
		Kind      string
		Skills    []uint32
		Masteries [][2]int64
	}
	if err := json.Unmarshal(EncodeStatDone(), &body); err != nil || body.Version != 1 || body.Kind != "stat" || body.Skills != nil {
		t.Fatalf("stat word %s: %v", EncodeStatDone(), err)
	}
	payload := EncodeSkillDone([]uint32{1, 70}, []domain.CharacterMastery{{ID: 257}, {ID: 258}})
	if err := json.Unmarshal(payload, &body); err != nil || body.Kind != "skill" ||
		!reflect.DeepEqual(body.Skills, []uint32{1, 70}) || !reflect.DeepEqual(body.Masteries, [][2]int64{{257, 0}, {258, 0}}) {
		t.Fatalf("skill word %s: %v", payload, err)
	}
}
