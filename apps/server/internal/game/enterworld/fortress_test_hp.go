/*
===========================================================================

fortress_test_hp.go - a test stage's low hit points for fortress structures

Port-only, not native (SRO_SR_CLASSIC_FORTRESS_TEST_HP, off by default): a
gate, a guard tower and the fort stone carry
hundreds of thousands of hit points, so one tester cannot play a war
through, and every capture stands them back up at full. With the switch
set to a number, every fortress structure reference - the upgraded ones
too - has at most that many hit points. It is a test aid for the local
and the test stage, never for players: off is native.

===========================================================================
*/
package enterworld

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/world/monster"
)

const (
	EnvFortressTestHP = "SRO_SR_CLASSIC_FORTRESS_TEST_HP"
	// fortressTestHPMax keeps a typing mistake from passing for a value:
	// the largest native structure has 2,340,000.
	fortressTestHPMax = 1000000
)

/*
================
ParseFortressTestHP

"", "off" or "0" is native (0); a whole number up to fortressTestHPMax
is the cap; anything else is refused, so a typing mistake stops the boot.
================
*/
func ParseFortressTestHP(value string) (uint32, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "off") || value == "0" {
		return 0, nil
	}
	hp, err := strconv.ParseUint(value, 10, 32)
	if err != nil || hp > fortressTestHPMax {
		return 0, fmt.Errorf("%s=%q: want off or a whole number from 1 to %d", EnvFortressTestHP, value, fortressTestHPMax)
	}
	return uint32(hp), nil
}

/*
================
FortressTestHPFromEnv
================
*/
func FortressTestHPFromEnv() (uint32, error) {
	return ParseFortressTestHP(os.Getenv(EnvFortressTestHP))
}

/*
================
withFortressTestHP

The template with every structure reference capped at hp hit points, and
how many references it lowered. hp 0 returns the template untouched. A
reference without hit points (an unbuilt site) stays without.
================
*/
func withFortressTestHP(template monster.Template, hp uint32) (monster.Template, int) {
	if hp == 0 {
		return template, 0
	}
	refs := make(map[uint32]monster.MonsterRef, len(template.Refs))
	lowered := 0
	for id, ref := range template.Refs {
		if ref.Structure && ref.MaxHP > hp {
			ref.MaxHP = hp
			lowered++
		}
		refs[id] = ref
	}
	template.Refs = refs
	return template, lowered
}
