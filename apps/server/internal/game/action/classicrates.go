/*
===========================================================================

classicrates.go - the login line of the shard's flat EXP and SP factors

Port-only, not native (SRO_SR_CLASSIC_EXP_RATE, SRO_SR_CLASSIC_SP_RATE;
progression/classicrates.go). While a factor is above 1, a character
entering the world reads one system line with the configured numbers, the
way the Winter Event announces itself (christmas_waves.go). The factors
themselves are applied where a monster kill is settled (reward_group.go).

===========================================================================
*/
package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
Runtime.ClassicRatesEntryFrames

The login line, or nothing on a shard with native rates.
================
*/
func (rt *Runtime) ClassicRatesEntryFrames(c *enterworld.Character) []enterworld.Packet {
	notice := rt.ClassicRates.Notice()
	if c == nil || notice == "" {
		return nil
	}
	frame := wire.DropPlusNotificationFrame(clampNotice(notice), wire.NoticeLink{})
	return []enterworld.Packet{enterworld.NewPacket(frame.Opcode, frame.Payload)}
}
