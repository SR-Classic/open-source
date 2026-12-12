/*
===========================================================================

resetscroll.go - using a reset scroll: where, when, and the one step it is

Port-only, not native (SRO_SR_CLASSIC_RESET_SCROLLS;
package resetscroll says what the two items are, progression/resetscroll.go
what a reset leaves). This file is the item lane's part:

  - A scroll is used like any item (0x75BD). The request names a bag slot
    and nothing else; what the reset does is the server's alone.
  - It is refused, with a line that says why, unless the character stands
    in a town of the ordinary world, out of battle and out of berserk, with
    no job suit and no free-battle cape, not riding and with no transport
    out, outside every game mode and event, and with nothing else open: no
    exchange, stall, shop, warehouse or NPC talk, no alchemy, no cast, no
    teleport. The level a scroll asks is its item row's own requirement,
    judged by the common walk (itemUseRequirements), as the dead are by the
    common door.
  - The reset and the scroll are one step: both happen inside the item-use
    character transaction, under the division lock every item operation
    and every cast takes. A reset that comes to anything but done leaves
    the scroll in the bag; a scroll is never spent without its reset.
  - A skill reset ends what the forgotten skills left running on the
    character, and the buffs of the skill books he holds, before the
    gauges are trimmed to the new maxima.
  - Every use that reached the reset is logged with what it found.

With the switch off the two items belong to no family: a use is refused
and nothing is read.

===========================================================================
*/

package action

import (
	"fmt"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/statuseffect"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/resetscroll"
)

/*
================
Runtime.resetScrollRefusal

Why c may not use a reset scroll now, in words he reads, or "" when he may.
The caller holds the division lock and the character door.
================
*/
func (rt *Runtime) resetScrollRefusal(division string, c *enterworld.Character, now int64) string {
	switch {
	case domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance,
		rt.teamMatchHolds(division, c), rt.lobbyMatchHolds(division, c), rt.towerHolds(division, c),
		rt.flagWarRegistered(division, c.Name), rt.sookRun(division, c) != nil:
		return resetscroll.ModeLine
	case !rt.inTown(division, c):
		return resetscroll.TownLine
	case inBattleState(c, now), c.BerserkUntilMs > now, rt.inFreeBattle(c):
		return resetscroll.BattleLine
	case rt.jobDressed(c), wearsJobSuit(c, rt.deps.ItemReferences()):
		return resetscroll.JobLine
	case c.ActiveCOS != nil, rt.characterRiding(division, c), rt.hasSummonedTransportCOS(c):
		return resetscroll.RideLine
	case rt.inventorySortBusy(division, c):
		return resetscroll.BusyLine
	}
	return ""
}

/*
================
resetScrollRefused

A use that changed nothing: the client's "cannot be used" answer, which
releases its pending use, and the line that says why.
================
*/
func resetScrollRefused(line string) OpResult {
	result := itemUseFailure(errCodeItemCannotBeUsed)
	result.Frames = append(result.Frames, wire.NotificationFrame(line))
	return result
}

/*
================
Runtime.useResetScroll

The item-use arm of both scrolls, called inside the item-use character
door. True commits: the reset is applied and the scroll is spent. False
commits nothing.
================
*/
func (rt *Runtime) useResetScroll(use skillItemUse, c *enterworld.Character, tail []byte, result *OpResult) bool {
	kind := resetscroll.KindOf(use.ref.Codename)
	if len(tail) != 0 || kind == resetscroll.KindNone || rt.ResetStats == nil || rt.ResetSkills == nil {
		return false
	}
	if line := rt.resetScrollRefusal(use.division, c, use.nowMs); line != "" {
		*result = resetScrollRefused(line)
		return false
	}
	before := resetScrollRecord(c)
	var frames []wire.Frame
	var forgotten []uint32
	var outcome resetscroll.Outcome
	if kind == resetscroll.KindStat {
		frames, outcome = rt.ResetStats(c)
	} else {
		frames, forgotten, outcome = rt.ResetSkills(c)
	}
	if outcome != resetscroll.OutcomeDone {
		// A record that does not add up is the one outcome staff must see.
		if outcome != resetscroll.OutcomeNothing {
			log.Warnf("action: reset scroll %s refused for %s (outcome %d): %s", use.ref.Codename, c.Name, outcome, before)
		}
		*result = resetScrollRefused(resetscroll.OutcomeLine(outcome))
		return false
	}
	remaining := rt.consumeItemUseRow(c, use.row)
	*result = OpResult{Frames: append([]wire.Frame{{Opcode: wire.OpItemUseResponse,
		Payload: wire.EncodeItemUseSuccess(use.request.Slot, remaining, use.request.TypeWord)}}, frames...)}
	if kind == resetscroll.KindSkill {
		result.Frames = append(result.Frames, rt.finishSkillReset(use.division, c, forgotten, use.nowMs)...)
	}
	result.Frames = append(result.Frames, rt.updateQuestInventory(c)...)
	log.Infof("action: reset scroll %s used by %s: %s -> %s", use.ref.Codename, c.Name, before, resetScrollRecord(c))
	return true
}

/*
================
Runtime.finishSkillReset

Ends what the forgotten skills left running on the character, the buffs
of the skill books he holds and the auras he plays, then trims the stored
gauges to the maxima that are left. The caller holds the character door
after the reset has been written, as finishWithdrawal's caller does.
================
*/
func (rt *Runtime) finishSkillReset(division string, c *enterworld.Character, forgotten []uint32, now int64) []wire.Frame {
	skills := rt.deps.SkillData()
	if rt.effects != nil && skills != nil {
		goneIDs, goneGroups := make(map[uint32]bool, len(forgotten)), make(map[uint32]bool, len(forgotten))
		for _, id := range forgotten {
			goneIDs[id] = true
			if row, ok := skills.SkillByID(id); ok && row.Group != 0 {
				goneGroups[row.Group] = true
			}
		}
		ended := rt.effects.RetireChosen(division, c.Name, func(effect statuseffect.Effect) bool {
			if goneIDs[effect.SkillID] || goneGroups[effect.SkillGroup] {
				return true
			}
			row, ok := skills.SkillByID(effect.SkillID)
			return ok && (row.Aura.Present || skillBookBuff(row, effect))
		})
		rt.publishEndedEffects(division, c, ended, now)
	}
	hp, mp := rt.clampStoredGaugeToKeeper(division, c)
	return rt.gaugeDropFrames(division, c, hp, mp, true)
}

/*
================
resetScrollRecord

What the log line says of a character: the fields a reset reads and writes.
================
*/
func resetScrollRecord(c *enterworld.Character) string {
	read := func(value *int64) int64 {
		if value == nil {
			return -1
		}
		return *value
	}
	trained := int64(0)
	for _, mastery := range c.Masteries {
		trained += mastery.Level
	}
	return fmt.Sprintf("level %d/%d str %d int %d statpoints %d sp %d skills %d masterylevels %d",
		read(c.Level), read(c.MaxLevel), read(c.Strength), read(c.Intellect), read(c.StatPoints),
		read(c.SkillPoints), len(c.Skills), trained)
}
