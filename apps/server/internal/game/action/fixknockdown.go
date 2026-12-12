/*
===========================================================================

fixknockdown.go - a knocked-down player is free once it has stood up

Port-only, not native (SRO_SR_CLASSIC_FIX_KNOCKDOWN, off by default). The
reference server holds a knocked-down player in
motion 8 for KORecover + the striking skill's action duration + 0.5 s
(knockdownConsequence). The client lays the player down for KORecover +
0.5 s from the hit (client 8E6720 arms timer 0xC with it), then plays the
0.666 s get-up, so after a skill whose action outlasts the get-up the
player stood on screen and could neither walk nor cast for up to a second.

With the switch on, a player's hold counts the get-up instead of the
skill's action, whichever is shorter: the server lets go no later than
the player is seen standing, and never later than the original. The hit
reaches the victim's screen after the server's strike, so the server
never lets go before the get-up has started there. Monsters and pets keep
the native hold; off, players do too.

===========================================================================
*/

package action

import (
	"os"
	"strings"
)

// EnvFixKnockdown frees a knocked-down player once its get-up has played
// ("on", "1", "true"). Off holds it for the striking skill's action.
const EnvFixKnockdown = "SRO_SR_CLASSIC_FIX_KNOCKDOWN"

// knockdownGetUpMs is the get-up every player model plays after a
// knockdown: chinaman_a_wakeup.ban and chinawoman_a_wakeup.ban, 9 frames
// in 666 ms (the European models use the same two clips).
const knockdownGetUpMs = 666

/*
================
FixKnockdownFromEnv
================
*/
func FixKnockdownFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvFixKnockdown))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
playerKnockdownActionCap

The cap a player's knockdown hold puts on the striking skill's action
duration: the get-up with the switch on, none (0) off.
================
*/
func (rt *Runtime) playerKnockdownActionCap() uint32 {
	if rt.FixKnockdown {
		return knockdownGetUpMs
	}
	return 0
}
