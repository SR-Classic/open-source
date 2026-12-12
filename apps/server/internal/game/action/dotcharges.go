/*
===========================================================================

dotcharges.go - a Warlock's lasting curse holds on two targets at most

Port-only, not native (SRO_SR_CLASSIC_DOT_CHARGES, off by default). Natively
the Warlock's linked curses (Blaze, Toxin, Decayed,
Curse Breath and their second forms) are counted against each target: one
caster holds two of them on one target, and nothing counts the targets, so
one caster could keep the same curse on every enemy in reach. With the
switch on each of these skills has two charges: one caster holds it on two
targets, and a cast on a third is refused until one of the two has ended.
The count is per skill, so Toxin and Toxin Invasion have two charges each.

The rule lives in the linked-effect owner (linkedpulse.Effect.MaxTargets),
where the per-target count already is: it is read when a curse is admitted
and nothing is added to a frame. The refusal is the one the per-target
count gives (0x3029). The client is told the number in its world-entry
bootstrap (enterworld.ClientComforts.DotCharges), so the Ingame Macro does
not press a curse whose charges are spent.

===========================================================================
*/

package action

import (
	"os"
	"strings"
)

// EnvDotCharges turns the two charges on ("on", "1", "true"). Off is native.
const EnvDotCharges = "SRO_SR_CLASSIC_DOT_CHARGES"

// DotCharges is how many targets one caster holds one linked curse on.
const DotCharges = 2

/*
================
DotChargesFromEnv
================
*/
func DotChargesFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvDotCharges))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
Runtime.dotCharges

The target count a linked curse is admitted with: zero, no count, while the
switch is off.
================
*/
func (rt *Runtime) dotCharges() uint32 {
	if !rt.DotCharges {
		return 0
	}
	return DotCharges
}
