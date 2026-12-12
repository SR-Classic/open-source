/*
===========================================================================

wiring_alexandria.go - the M window's switches on the gameplay plane

Port-only, not native: Alexandria's regions exist only with
SRO_ALEXANDRIA. wiring_gameplay.go is at the source-size limit, so the
plane's two Alexandria hooks live here: the water validator hides the
regions while the switch is off, and the world-entry blob tells the
client whether its M window shows Alexandria's wider map. The shard's own
map pages (SRO_CUSTOM_MAP_PAGES, port-only, enterworld/custommappages.go)
reach the same blob from here.

===========================================================================
*/
package main

import (
	"opensro.online/server/internal/game/companion"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/alexandria"
	"opensro.online/server/internal/game/world/movement"
)

/*
================
wireAlexandria

wiring.go's alexandria.Check has already refused a malformed value, so
the switch is read here without its error.
================
*/
func wireAlexandria(water *movement.WaterValidator, deps *enterworld.Deps, textdataDir string) error {
	hidden, err := alexandria.Hidden(textdataDir)
	if err != nil {
		return err
	}
	water.HideAlexandria(hidden)
	deps.Alexandria, _ = alexandria.EnabledFromEnv()
	if deps.CustomMapPages, err = enterworld.CustomMapPagesFromEnv(); err != nil {
		return err
	}
	// Port-only, not native: the shard's interface defaults
	// (enterworld/clientcomforts.go), more switches the client learns at
	// world entry.
	deps.ClientComforts, err = enterworld.ClientComfortsFromEnv()
	if err != nil {
		return err
	}
	// The ride scroll table counts a transport's cargo slots with the same
	// pages the summon raises the bag to (wiring_gameplay.go).
	deps.ClientComforts.TransportPages, err = companion.PetInventoryPagesFromEnv()
	return err
}
