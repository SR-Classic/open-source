/*
===========================================================================

nodeathdrop.go - a death leaves the bag alone (port-only, not native)

The original game rolls an item drop on every penalized death above level
10: one bag item, or for a murderer one worn item, at 5 to 100 percent by
the death penalty (pkdeath.go, pk/deathdrop.go). With
SRO_NO_DEATH_ITEM_DROP on, that roll never runs: no death, by a monster or
by a player, drops an item. The experience loss, the penalty relief and
every other cost of dying are unchanged. Unset or "off" is native.

===========================================================================
*/

package action

import (
	"fmt"
	"os"
	"strings"
)

// EnvNoDeathItemDrop names the setting: "on" or "off".
const EnvNoDeathItemDrop = "SRO_NO_DEATH_ITEM_DROP"

/*
================
ParseNoDeathItemDrop

"" and "off" are native (false); "on" switches the death drop off. A
malformed value is an error so a typo never ships the other rule silently.
================
*/
func ParseNoDeathItemDrop(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvNoDeathItemDrop, text)
}

/*
================
NoDeathItemDropFromEnv
================
*/
func NoDeathItemDropFromEnv() (bool, error) {
	return ParseNoDeathItemDrop(os.Getenv(EnvNoDeathItemDrop))
}
