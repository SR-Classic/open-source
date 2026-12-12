/*
===========================================================================

auraking.go - telling a client that the shard has AuraKing

Port-only, not native (SRO_SR_CLASSIC_AURAKING; game/auraking). AuraKing
and the target marker are drawn by the player's game from what it is told
about the characters around it anyway. The server only says, once at world
entry, that the shard has them and which skills its table releases
(0x3FEC). Nothing is sent per player, per buff or per tick.

===========================================================================
*/
package action

import (
	"fmt"

	"opensro.online/server/internal/game/auraking"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
)

/*
================
Runtime.ConfigureAuraKing

Reads the setting and, when it is on, the tables of the released skills
and bad statuses (the status table may be missing: none is released).
Off never reads it. It fails on a malformed value or table, and when
AuraKing is on without the shard's menu: the client draws AuraKing's window
with the menu's parts, so the tick would open nothing. Call it after
ConfigureClassicMenu.
================
*/
func (rt *Runtime) ConfigureAuraKing(dir string) error {
	enabled, err := auraking.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	if rt.ClassicMenu == nil {
		return fmt.Errorf("%s is on but the shard's menu is off (%s): AuraKing's window is drawn with the menu's parts",
			auraking.Env, classicmenu.EnvClassicMenu)
	}
	skills, err := auraking.Load(dir, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	statuses, err := auraking.LoadStatuses(dir, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rt.auraKingSkills = auraking.Encode(skills, statuses)
	rt.auraKingSkillCount = len(skills) + len(statuses)
	return nil
}

/*
================
Runtime.AuraKingOn
================
*/
func (rt *Runtime) AuraKingOn() bool {
	return rt.auraKingSkills != nil
}

/*
================
Runtime.AuraKingSkillCount

How many skills and bad statuses the tables release for watching.
================
*/
func (rt *Runtime) AuraKingSkillCount() int {
	return rt.auraKingSkillCount
}

/*
================
Runtime.AuraKingEntryFrames

What a character entering the world is told: the released skills. Off
sends nothing, so the native entry is unchanged.
================
*/
func (rt *Runtime) AuraKingEntryFrames(c *enterworld.Character) []enterworld.Packet {
	if c == nil || rt.auraKingSkills == nil {
		return nil
	}
	return []enterworld.Packet{enterworld.NewPacket(auraking.OpSkills, rt.auraKingSkills)}
}
