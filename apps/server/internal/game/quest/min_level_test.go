/*
===========================================================================

min_level_test.go - the level a quest opens at, and the mark that says so

The server's quest prerequisite check admits a quest when the character's
level reaches condition table 0xC2 +0x4 (flag 1). The questdata level
(+0x23) only picks the marker. QNO_EU_EASTEU_4 sets 2 and lists 12: the
Sunset Witch offers it from level 2, under the red scroll until 12. A quest
whose class's minimum is not known opens ten levels below its own
(admissionLevel), and no NPC ever shows a mark for a quest it does not
offer.

===========================================================================
*/
package quest

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/testsupport/clientdata"
)

/*
================
TestCompiledQuestOpensAtItsMinimumLevel
================
*/
func TestCompiledQuestOpensAtItsMinimumLevel(t *testing.T) {
	clientdata.RequireGameData(t)
	rt := expansionRuntime(t)
	def, ok := rt.Defs.ByCodename("QNO_EU_EASTEU_4")
	if !ok {
		t.Fatal("QNO_EU_EASTEU_4 is not loaded")
	}
	if def.MinLevel != 2 || def.Level != 12 {
		t.Fatalf("EASTEU_4 minimum %d level %d, want 2 and 12", def.MinLevel, def.Level)
	}
	for _, tc := range []struct {
		level   int64
		offered bool
		marker  uint8
	}{
		{1, false, 0},
		{2, true, markerStateTooLow},
		{11, true, markerStateTooLow},
		{12, true, markerStateOffer},
	} {
		level, gold := tc.level, int64(0)
		c := &enterworld.Character{ID: 11, Name: "stablehand", ModelCodename: "CHAR_EU_MAN_NOBLE", Level: &level, Gold: &gold}
		if _, offered := npcRow(rt, c, def.Codename, "NPC_EU_WITCH"); offered != tc.offered {
			t.Fatalf("level %d: offered %v, want %v", tc.level, offered, tc.offered)
		}
		marker, shown := rt.MarkerStates(c)[def.RefID]
		if shown != tc.offered || marker.State != tc.marker {
			t.Fatalf("level %d: marker %+v (shown %v), want state %d", tc.level, marker, shown, tc.marker)
		}
		_, err := rt.StartQuest(c, def.Codename)
		if (err == nil) != tc.offered {
			t.Fatalf("level %d: start error %v, want accepted %v", tc.level, err, tc.offered)
		}
	}
}

/*
================
levelledCharacter

A fresh character of one race at one level.
================
*/
func levelledCharacter(model string, level int64) *enterworld.Character {
	gold := int64(0)
	return &enterworld.Character{ID: 11, Name: "stablehand", ModelCodename: model, Level: &level, Gold: &gold}
}

/*
================
TestNoMarkWithoutAnOffer

At every level of both races, an NPC under an offer mark or a red scroll
offers the quest (players saw marks over NPCs with nothing to offer,
2026-12-11).
================
*/
func TestNoMarkWithoutAnOffer(t *testing.T) {
	clientdata.RequireGameData(t)
	rt := expansionRuntime(t)
	for _, model := range []string{"CHAR_CH_MAN_ADVENTURER", "CHAR_EU_MAN_NOBLE"} {
		red := 0
		for level := int64(1); level <= 100; level++ {
			c := levelledCharacter(model, level)
			for refID, marker := range rt.MarkerStates(c) {
				def, ok := rt.Defs.ByRefID(refID)
				if !ok {
					t.Fatalf("marker for unknown quest %d", refID)
				}
				if marker.State == markerStateTooLow {
					red++
				}
				if _, offered := npcRow(rt, c, def.Codename, marker.Codename); !offered {
					t.Errorf("%s level %d: %s shows mark %d for %s (level %d) and does not offer it", model, level, marker.Codename, marker.State, def.Codename, def.Level)
				}
			}
		}
		if red == 0 {
			t.Fatalf("%s: no red scroll at any level, the test checks nothing", model)
		}
	}
}

/*
================
TestQuestOfUnknownMinimumOpensTenLevelsEarly

Ten levels below the quest its mark and its offer appear together; a quest
above the shard's cap, an inventory quest and a special trade wait for
their own level.
================
*/
func TestQuestOfUnknownMinimumOpensTenLevelsEarly(t *testing.T) {
	clientdata.RequireGameData(t)
	rt := expansionRuntime(t)
	for _, tc := range []struct {
		codename     string
		cap          int64
		level, opens int64
	}{
		{"QNO_KT_SMITH_1", 0, 59, 49},
		{"QNO_KT_SMITH_1", 60, 59, 49},
		{"QNO_KT_SOLDIER_EA2_1", 0, 61, 51},
		{"QNO_KT_SOLDIER_EA2_1", 60, 61, 61},
		{"QNO_CH_POTION_1", 60, 5, 1},
		{"QSP_ALL_POTION_1", 0, 20, 20},
	} {
		def, ok := rt.Defs.ByCodename(tc.codename)
		if !ok {
			t.Fatalf("%s is not loaded", tc.codename)
		}
		rt.Defs.HoldAboveCap(tc.cap)
		if int64(def.Level) != tc.level || admissionLevel(def) != tc.opens {
			t.Fatalf("%s at cap %d: level %d opens at %d, want %d and %d", tc.codename, tc.cap, def.Level, admissionLevel(def), tc.level, tc.opens)
		}
		for level, offered := range map[int64]bool{tc.opens - 1: false, tc.opens: true} {
			if level < 1 {
				continue
			}
			c := levelledCharacter("CHAR_CH_MAN_ADVENTURER", level)
			if _, shown := rt.MarkerStates(c)[def.RefID]; shown != offered {
				t.Fatalf("%s at cap %d, level %d: mark shown %v, want %v", tc.codename, tc.cap, level, shown, offered)
			}
			if _, shown := npcRow(rt, c, def.Codename, def.StartNpcCodename); shown != offered {
				t.Fatalf("%s at cap %d, level %d: offered %v, want %v", tc.codename, tc.cap, level, shown, offered)
			}
		}
	}
}
