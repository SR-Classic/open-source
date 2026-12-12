/*
===========================================================================

npc_empire.go - the Empire's boards stand only while the Empire runs

Port-only, not native (SRO_SR_CLASSIC_EMPIRE, game/empire). The boards are
own position rows of the game data. With the setting off the roster
leaves them out, so the native world has no board; their rows stay last in
the position table, so leaving them out moves no other NPC's number.

===========================================================================
*/
package simulation

import (
	"os"
	"strings"
)

// EnvEmpire is the Empire's setting, as game/empire names it (its test
// holds the two together).
const EnvEmpire = "SRO_SR_CLASSIC_EMPIRE"

// EmpireBoardPrefix starts the codename of every board.
const EmpireBoardPrefix = "NPC_SR_CLASSIC_EMPIRE_"

/*
================
EmpireBoardCodenames

The boards of the five towns. The asset build publishes their model
whatever the setting says (sro-evidence spawnable-npcs).
================
*/
func EmpireBoardCodenames() []string {
	return []string{
		EmpireBoardPrefix + "CH", EmpireBoardPrefix + "WC", EmpireBoardPrefix + "KT",
		EmpireBoardPrefix + "CA", EmpireBoardPrefix + "EU",
	}
}

/*
================
empireBoardHides

Whether a position row of this NPC stays out of the roster: a board,
while the setting is not plainly on. A malformed setting hides the
boards; the boot's check (game/empire) refuses that shard first.
================
*/
func empireBoardHides(codename string) bool {
	if !strings.HasPrefix(codename, EmpireBoardPrefix) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvEmpire))) {
	case "on", "1", "true":
		return false
	}
	return true
}
