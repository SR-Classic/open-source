/*
===========================================================================

custommappages.go - the shard's own pages of the M window (port-only, not native)

The original M window knows the world overview and five town pages. A build
may publish more in worldmap_mapinfo.txt: a wider overview box and further
local pages. The client uses them only when the shard says so at world
entry, so a build that carries such rows still shows the original map on a
shard that has not asked for them. With SRO_CUSTOM_MAP_PAGES on, the entry
blob carries "customMapPages" and the M window draws the published rows.
Unset or "off" is native. The server itself reads none of those rows.

===========================================================================
*/

package enterworld

import (
	"fmt"
	"os"
	"strings"
)

// EnvCustomMapPages names the setting: "on" or "off".
const EnvCustomMapPages = "SRO_CUSTOM_MAP_PAGES"

/*
================
ParseCustomMapPages

"" and "off" are native (false). A malformed value is an error so a typo
never ships the other map silently.
================
*/
func ParseCustomMapPages(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvCustomMapPages, text)
}

/*
================
CustomMapPagesFromEnv
================
*/
func CustomMapPagesFromEnv() (bool, error) {
	return ParseCustomMapPages(os.Getenv(EnvCustomMapPages))
}
