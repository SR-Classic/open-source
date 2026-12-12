package enterworld

import (
	"testing"

	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestFortressTestHPCapsOnlyStructures

Off is native; a number caps every structure reference above it and
touches nothing else; a mistyped value is refused.
================
*/
func TestFortressTestHPCapsOnlyStructures(t *testing.T) {
	for _, off := range []string{"", "off", "OFF", "0"} {
		if hp, err := ParseFortressTestHP(off); err != nil || hp != 0 {
			t.Fatalf("%q = %d, %v; want native", off, hp, err)
		}
	}
	for _, bad := range []string{"-1", "abc", "2000000", "1.5"} {
		if _, err := ParseFortressTestHP(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
	template := monster.Template{Refs: map[uint32]monster.MonsterRef{
		1: {Codename: "STRUCTURE_BIG_GATE_JA_01", Structure: true, MaxHP: 1170000},
		2: {Codename: "STRUCTURE_HEADQUARTERS_00", Structure: true},
		3: {Codename: "STRUCTURE_SMALL", Structure: true, MaxHP: 900},
		4: {Codename: "MOB_CH_MANGNYANG", MaxHP: 5000},
	}}
	if same, lowered := withFortressTestHP(template, 0); lowered != 0 || same.Refs[1].MaxHP != 1170000 {
		t.Fatalf("off lowered %d reference(s)", lowered)
	}
	capped, lowered := withFortressTestHP(template, 2000)
	if lowered != 1 || capped.Refs[1].MaxHP != 2000 || capped.Refs[2].MaxHP != 0 ||
		capped.Refs[3].MaxHP != 900 || capped.Refs[4].MaxHP != 5000 {
		t.Fatalf("capped = %+v, lowered %d", capped.Refs, lowered)
	}
	if template.Refs[1].MaxHP != 1170000 {
		t.Fatal("the source template was changed")
	}
}
