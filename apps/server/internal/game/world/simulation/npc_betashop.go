/*
===========================================================================

npc_betashop.go - the testers' merchant behind SRO_BETA_SHOP (port-only, not native)

A shard may place merchants of its own for its testers: the NPC
NPC_BETA_SHOP and, beside it, NPC_BETA_AVATAR, which carries every avatar
so the first one's talk window stays short. Their positions (npcpos),
figures (characterdata) and shops (the refshop tables) are ordinary rows
of the text data. What they sell is a test helper, not part of the game,
so they stand in the world only while SRO_BETA_SHOP is on. Off, unset, or
without those rows, the roster is exactly the game's own.

Their position rows are the last ones a shard appends, so leaving them
out moves no other NPC's identity.

The setting is read by the running server only. The built data never
depends on it: the client's model list names the merchant either way, so
one build serves a shard with the merchant and one without.

===========================================================================
*/
package simulation

import (
	"fmt"
	"os"
	"strings"
)

// EnvBetaShop is the operator setting that places the testers' merchant.
const EnvBetaShop = "SRO_BETA_SHOP"

// BetaShopCodename is the testers' merchant, BetaAvatarShopCodename the
// avatar merchant beside it. The setting governs both. The asset build
// publishes their models whatever the setting says (sro-evidence
// spawnable-npcs).
const (
	BetaShopCodename       = "NPC_BETA_SHOP"
	BetaAvatarShopCodename = "NPC_BETA_AVATAR"
)

/*
================
BetaShopCodenames

Every NPC the setting governs, in the order their position rows stand.
================
*/
func BetaShopCodenames() []string {
	return []string{BetaShopCodename, BetaAvatarShopCodename}
}

/*
================
ParseBetaShop

"" and "off" are native (false); "on" places the merchant. A malformed
value is an error so a typo never ships the other rule silently.
================
*/
func ParseBetaShop(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvBetaShop, text)
}

/*
================
BetaShopFromEnv
================
*/
func BetaShopFromEnv() (bool, error) {
	return ParseBetaShop(os.Getenv(EnvBetaShop))
}

/*
================
betaShopHides

Whether a position row of this NPC stays out of the roster. A malformed
setting hides the merchants; the boot's check (BetaShopFromEnv in the
gameworld's wiring) refuses that shard first.
================
*/
func betaShopHides(codename string) bool {
	if codename != BetaShopCodename && codename != BetaAvatarShopCodename {
		return false
	}
	enabled, err := BetaShopFromEnv()
	return err != nil || !enabled
}
