/*
===========================================================================

modeleave.go - what a player leaves behind when a game mode lets him go

Every game mode of the shard plays in an instance world and sends its
players home through returnCharacterFromInstance: Capture the Flag, the
Battleground's modes, the Survival Arena, the Tower of Death and the
Underworld run. This file owns the one clean-up that return carries
out, so that a fight inside can neither hurt nor mark anyone outside.
A deathmatch calls it a moment earlier, before its dead are revived
(teamMatchLeaveClean), and a Tag Team between its rounds.

Port-only, not native: the modes are the shard's own, and the original
has no rule for their end. Seen on dev 2026-11-25 (a burn killed in
town and made the opponent a murderer) and 2026-12-06 (a Warlock's
curse cast just before a Capture the Flag ended ticked on in town).

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/statuseffect"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
Runtime.leaveFightBehind

Clears what a fight left on one player and what he left on others:

  - his abnormal states, the way a death clears them (burn, poison);
  - the linked curses he holds on others and the ones others hold on
    him (linkedpulse.StopActor: no pulse comes any more);
  - the enemy-cast debuffs on him (Vital Spot);
  - his aggressor marks (the purple name);
  - the attack he had chosen and the skills of his still in flight.

Buffs, premium and the shard's own marks stay. The
caller holds the division lane; a second call finds nothing to do.
================
*/
func (rt *Runtime) leaveFightBehind(division string, c *enterworld.Character, doors characterDoors, nowMs int64) {
	if c == nil {
		return
	}
	var cleared *playerAbnormalOwner
	var ended []statuseffect.Effect
	var actor, public []wire.Frame
	skills := rt.deps.SkillData()
	doors.update(c, "mode-leave-clean", func() bool {
		cleared = rt.clearPlayerAbnormalInDoor(division, c, nowMs)
		if len(c.Aggressions) != 0 {
			c.Aggressions = nil
			state := playerPVPStateFrame(c)
			actor, public = append(actor, state), append(public, state)
		}
		if rt.effects != nil && skills != nil {
			ended = rt.effects.RetireChosen(division, c.Name, func(effect statuseffect.Effect) bool {
				row, ok := skills.SkillByID(effect.SkillID)
				return ok && row.HostileDebuff.Pinned
			})
			if len(ended) != 0 {
				endedPublic, endedActor := rt.finishEndedEffects(division, c, ended, nowMs)
				// The holder reads the public teardown too (publishBodyStatus).
				public, actor = append(public, endedPublic...), append(append(actor, endedPublic...), endedActor...)
			}
		}
		return true
	})
	if cleared != nil {
		publication := rt.playerAbnormalPublication(division, c, cleared)
		actor, public = append(actor, publication.actor...), append(public, publication.public...)
	}
	rt.periodicEffects.StopActor(division, enterworld.ObjectIDForCharacter(c))
	rt.ClearCombatIntent(division, c.Name)
	rt.clearSkillFinalizes(division, c.Name)
	if len(actor) != 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, actor)
	}
	if len(public) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, c.Name, public)
	}
}
