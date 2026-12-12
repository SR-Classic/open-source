/*
===========================================================================

stonecheckfirst.go - magic stones checked before their roll (port-only, not native)

Natively a magic stone rolls first and its recipe gates (the option fits
the item's kind and degree, the value is below its cap, a slot is free)
run only on a passed roll. A stone that can never apply is therefore kept
on a passed roll and spent on a failed one: pressing fuse again on a
refused stone eventually loses it. With SRO_ALCHEMY_STONE_CHECK_FIRST on
the same gates also run before the roll, so such a stone is refused whole
and never spent. Unset or "off" is native.

===========================================================================
*/

package alchemy

import (
	"fmt"
	"os"
	"strings"
)

// EnvStoneCheckFirst names the setting: "on" or "off".
const EnvStoneCheckFirst = "SRO_ALCHEMY_STONE_CHECK_FIRST"

/*
================
ParseStoneCheckFirst

"" and "off" are native (false). A malformed value is an error so a typo
never ships the other rule silently.
================
*/
func ParseStoneCheckFirst(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvStoneCheckFirst, text)
}

/*
================
StoneCheckFirstFromEnv
================
*/
func StoneCheckFirstFromEnv() (bool, error) {
	return ParseStoneCheckFirst(os.Getenv(EnvStoneCheckFirst))
}
