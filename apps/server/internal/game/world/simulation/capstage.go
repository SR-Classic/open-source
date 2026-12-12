/*
===========================================================================

capstage.go - what a progressive cap stage leaves of the scripted spawns

Port-only, not native. A cap stage (world/capstage, SRO_PROGRESSIVE_CAP)
takes the nests of monsters above its cap out of the template
(monster/capstage.go). The tomb trigger chain spawns its own monsters at
stage points and resolves them against those nests, so it is a population
source of its own: with a stage below its monsters it is not installed at
all, and the tomb floors it owns stay as empty as the fields above the cap.

===========================================================================
*/
package simulation

import "opensro.online/server/internal/game/world/monster"

/*
================
TombChainAdmitted

Whether admit lets every monster of the default tomb chain be placed. The
chain is one encounter: a stage that refuses one of its monsters refuses
the chain, so no floor is left half armed. A codename the template does not
know is left to InstallTombChain, which names it.
================
*/
func TombChainAdmitted(template monster.Template, admit func(level uint8) bool) bool {
	levels := make(map[string]uint8, len(template.Refs))
	for _, ref := range template.Refs {
		levels[ref.Codename] = ref.Level
	}
	for _, floor := range TombChainDefaultDef().Floors {
		for _, spawner := range floor.Spawners {
			if level, known := levels[spawner.Codename]; known && !admit(level) {
				return false
			}
		}
	}
	return true
}
