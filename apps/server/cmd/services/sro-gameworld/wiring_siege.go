/*
===========================================================================

wiring_siege.go - the fortress war lane's composition

The siege lane owns the war schedule; what it asks of the world (who
holds a fortress, who is allied, what a war's begin, end and boot
settle change) is answered by the action runtime and the union
authority. This file binds those answers for one shard.

===========================================================================
*/

package main

import (
	"opensro.online/server/internal/game/action"
	"opensro.online/server/internal/game/siege"
	"opensro.online/server/internal/game/social/union"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
newSiegeLane

The shard's siege lane over the action runtime's fortress authority.
================
*/
func newSiegeLane(shardID string, items *action.Runtime, unions *union.Authority) (*siege.Lane, error) {
	return siege.NewLane(siege.LaneConfig{
		Division:   shardID,
		Fortresses: items.Fortresses,
		Allied: func(holder, guildID int64) bool {
			return unions.Allied(shardID, holder, guildID)
		},
		Holder: func(guildID int64) siege.FortressHolder {
			return items.FortressHolder(shardID, guildID)
		},
		WarChanged: func(nowMs int64, active bool) []simulation.DivisionFrames {
			return items.FortressWarChanged(shardID, nowMs, active)
		},
		BootSettle: func(nowMs int64) []simulation.DivisionFrames {
			return items.FortressBootSettle(shardID, nowMs)
		},
	})
}
