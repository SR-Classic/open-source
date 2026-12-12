/*
===========================================================================

sookarena_noescape.go - nobody leaves the Survival Arena by scroll

Port-only, not native (the arena itself is, SRO_SOOK_SURVIVAL_ARENA). The
arena has two ways out: a death, or leaving after a cleared stage with its
reward. A return scroll is neither. Without this rule
a player could scroll out of a run, and the run did not expect it: the
arena kept the character as its own, his movement in the town he arrived
in no longer matched the server's picture of him, and when the run ended
the arena "returned" him to the town he had entered from, wherever he
stood by then.

With SRO_SOOK_ARENA_NO_SCROLLS on, every way out that the zones' scroll
ban covers is refused to a character inside an arena run: a return
scroll, a Thief Den scroll, a reverse return scroll, a guild recall and a
fortress return (pvpzonebans.go asks this file's question beside its
own). Unset or "off" the arena is as it was.

===========================================================================
*/

package action

import (
	"fmt"
	"os"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

// EnvSookArenaNoScrolls names the setting: "on" keeps players in a run.
const EnvSookArenaNoScrolls = "SRO_SOOK_ARENA_NO_SCROLLS"

/*
================
ParseSookArenaNoScrolls

"" and "off" keep the arena as it was (false); "on" refuses the scrolls. A
malformed value is an error so a typo never ships the other rule silently.
================
*/
func ParseSookArenaNoScrolls(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvSookArenaNoScrolls, text)
}

/*
================
SookArenaNoScrollsFromEnv
================
*/
func SookArenaNoScrollsFromEnv() (bool, error) {
	return ParseSookArenaNoScrolls(os.Getenv(EnvSookArenaNoScrolls))
}

/*
================
Runtime.sookArenaBarsScrolls

Whether c is inside a Survival Arena run that may not be left by scroll.
================
*/
func (rt *Runtime) sookArenaBarsScrolls(c *enterworld.Character) bool {
	return rt.SookArenaNoScrolls && rt.sookArena != nil && c != nil && c.SookArenaActive
}
