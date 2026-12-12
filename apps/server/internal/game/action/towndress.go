/*
===========================================================================

towndress.go - the cape and the job suit change only in a town

Port-only, not native (SRO_SR_CLASSIC_TOWN_DRESS, off by default). Natively a
job suit comes off only in a town
(jobStripRefusal), but it goes on anywhere, and a free-battle cape goes
on and comes off anywhere outside a fight. With the switch on both
pieces are put on and taken off only in a town: a region that forbids player combat
(_RefRegion.IsBattleField, the test the Battleground's sign-up uses).
The thieves' den is such a region; a fortress is a fighting ground and
is not, in a war and outside one.

Both pieces share one socket (jobSuitSlot), so the rule is one question
asked of the inventory move before the suit's timer or the cape's
transfer starts: does the move touch that socket, and does the player
stand outside a town. The refusal is the suit's own "not here" code
with a line that says where it works. The game modes need nothing more:
they admit nobody who wears either piece and let neither go on inside.

===========================================================================
*/

package action

import (
	"os"
	"strings"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

// EnvTownDress turns the rule on ("on", "1", "true"). Off is native.
const EnvTownDress = "SRO_SR_CLASSIC_TOWN_DRESS"

// townDressLine is what the refused player reads.
const townDressLine = "A cape or a job suit can only be put on or taken off in a town."

/*
================
TownDressFromEnv
================
*/
func TownDressFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvTownDress))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
Runtime.townDressRefuses

Whether the inventory move puts a piece into the cape and job suit
socket or takes one out of it while the player stands outside a town.
================
*/
func (rt *Runtime) townDressRefuses(division string, c *enterworld.Character, request wire.ItemMoveRequest) bool {
	if !rt.TownDress || request.SourceSlot != jobSuitSlot && request.DestSlot != jobSuitSlot {
		return false
	}
	return !rt.inTown(division, c)
}

/*
================
townDressRefusal

The move's refusal and the line that names the reason.
================
*/
func townDressRefusal() OpResult {
	result := failureResult(jobWearErrNoPosition)
	result.Frames = append(result.Frames, sookBanner(townDressLine))
	return result
}
