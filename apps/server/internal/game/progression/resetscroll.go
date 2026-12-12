/*
===========================================================================

resetscroll.go - what the reset scrolls leave: stats and skills from the level and the tables

Port-only, not native (SRO_SR_CLASSIC_RESET_SCROLLS;
package resetscroll says what the two items are). The condition is
that a reset can never give a point too many or too few, whatever a player
does around it. What stands against that:

  - A reset reads nothing a client sends and nothing a client is shown. The
    stored STR and INT are the character's own values: equipment, avatars,
    buffs and passives are added on top of them for every stat block and
    never written back (combat/stats.go), so nothing worn or cast can raise
    what a reset counts.
  - The stat reset does not count what was spent. It writes what the level
    gives: STR and INT at BaseStatAtLevel of the highest level reached and
    StatPointsPerLevel for every level above the first in the pool, the
    growth rule of levelup.go. Before it writes, the record must already
    add up to exactly that sum; one that does not is left untouched and the
    use is refused (resetscroll.OutcomeMismatch), so a wrong record is read
    by staff and never made right or wrong by a scroll.
  - The skill reset gives back the price of every rank the character holds,
    read from the same rows learning charged (skilldata's SP cost per rank,
    leveldata's row per mastery level, the first mastery level free). A
    skill or level without its row refuses the whole reset.
  - Both are door-free updaters: the item lane calls them inside the
    character transaction that spends the scroll (action/resetscroll.go),
    under the division lock every item operation takes, so the reset and
    the scroll are one step and no training request runs between its read
    and its write.

The skills a character is created with cost nothing and stay. Quick slots
that named a forgotten skill are emptied in the same step, as the native
one-rank restoration does (withdrawal.go).

===========================================================================
*/

package progression

import (
	"math"
	"slices"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/resetscroll"
)

/*
================
PlanStatReset

The stats a stat reset leaves, from the highest level reached alone. The
record must hold exactly the points that level gives, spent or free;
otherwise OutcomeMismatch and nothing to write. OutcomeNothing when no
point is spent.
================
*/
func PlanStatReset(character *enterworld.Character) (StatReset, resetscroll.Outcome) {
	if character == nil || character.Level == nil || *character.Level < 1 || *character.Level > math.MaxUint8 ||
		character.Strength == nil || character.Intellect == nil {
		return StatReset{}, resetscroll.OutcomeMismatch
	}
	level := *character.Level
	if character.MaxLevel != nil && *character.MaxLevel > level {
		if *character.MaxLevel > math.MaxUint8 {
			return StatReset{}, resetscroll.OutcomeMismatch
		}
		level = *character.MaxLevel
	}
	base := BaseStatAtLevel(level)
	earned := StatPointsPerLevel * (level - 1)
	strength, intellect, free := *character.Strength, *character.Intellect, int64(0)
	if character.StatPoints != nil {
		free = *character.StatPoints
	}
	if strength < base || intellect < base || free < 0 ||
		(strength-base)+(intellect-base)+free != earned {
		return StatReset{}, resetscroll.OutcomeMismatch
	}
	if earned > statPointWordMax {
		return StatReset{}, resetscroll.OutcomeFailed
	}
	if strength == base && intellect == base {
		return StatReset{}, resetscroll.OutcomeNothing
	}
	return StatReset{Strength: base, Intellect: base, Points: earned}, resetscroll.OutcomeDone
}

/*
================
SkillReset

What a skill reset leaves: the skills that cost nothing, every mastery at
level 0, and the skill points the forgotten ranks cost. Forgotten names
the skills taken away, for the owner of their running effects.
================
*/
type SkillReset struct {
	Skills    []uint32
	Masteries []enterworld.CharacterMastery
	Forgotten []uint32
	Refund    int64
}

/*
================
PlanSkillReset

Prices every learned rank from the rows learning charged. Any skill or
mastery level without its row, and any refund the skill point field could
not hold, is OutcomeFailed: the reset is whole or it is nothing.
================
*/
func PlanSkillReset(
	character *enterworld.Character,
	skills enterworld.SkillDataSource,
	levels enterworld.LevelDataSource,
) (SkillReset, resetscroll.Outcome) {
	catalog, supported := skills.(withdrawalCatalog)
	if character == nil || !supported || levels == nil {
		return SkillReset{}, resetscroll.OutcomeFailed
	}
	var plan SkillReset
	for _, id := range character.Skills {
		row, known := catalog.SkillByID(id)
		if !known || row.ChainSub || row.Level <= 0 || row.Level > math.MaxUint8 {
			return SkillReset{}, resetscroll.OutcomeFailed
		}
		paid := int64(0)
		for rank := row.Level; rank >= 1; rank-- {
			learned, found := catalog.SkillByGroupLevel(row.Group, rank)
			if !found || learned.SPCost < 0 || learned.SPCost > math.MaxInt32 {
				return SkillReset{}, resetscroll.OutcomeFailed
			}
			paid += learned.SPCost
		}
		if paid == 0 {
			// A skill of the creation set: never bought, never taken.
			plan.Skills = append(plan.Skills, id)
			continue
		}
		plan.Forgotten = append(plan.Forgotten, id)
		plan.Refund += paid
		if plan.Refund > math.MaxInt32 {
			return SkillReset{}, resetscroll.OutcomeFailed
		}
	}
	trained := false
	plan.Masteries = slices.Clone(character.Masteries)
	for i := range plan.Masteries {
		level := plan.Masteries[i].Level
		if level < 0 || level > math.MaxUint8 {
			return SkillReset{}, resetscroll.OutcomeFailed
		}
		for rank := level; rank >= 1; rank-- {
			cost, priced := MasteryLevelUpCost(levels, rank-1)
			if !priced || cost < 0 || cost > math.MaxInt32 {
				return SkillReset{}, resetscroll.OutcomeFailed
			}
			plan.Refund += cost
			if plan.Refund > math.MaxInt32 {
				return SkillReset{}, resetscroll.OutcomeFailed
			}
		}
		trained = trained || level > 0
		plan.Masteries[i].Level = 0
	}
	if len(plan.Forgotten) == 0 && !trained {
		return SkillReset{}, resetscroll.OutcomeNothing
	}
	// The balance must stay inside what the points frame and every later
	// spend can carry; a reset never trims a refund to make it fit.
	if coercePoints(character.SkillPoints)+plan.Refund != clampSkillPoints(coercePoints(character.SkillPoints)+plan.Refund) {
		return SkillReset{}, resetscroll.OutcomeFailed
	}
	return plan, resetscroll.OutcomeDone
}

/*
================
Runtime.StatResetUpdater

The door-free stat reset for the item lane, which calls it inside the
character transaction that spends the scroll.
================
*/
func (rt *Runtime) StatResetUpdater() func(*enterworld.Character) ([]wire.Frame, resetscroll.Outcome) {
	return rt.resetStats
}

/*
================
Runtime.SkillResetUpdater

The door-free skill reset for the item lane. The forgotten skills come
back with the frames, so the lane can end the effects they left running.
================
*/
func (rt *Runtime) SkillResetUpdater() func(*enterworld.Character) ([]wire.Frame, []uint32, resetscroll.Outcome) {
	return rt.resetSkills
}

/*
================
Runtime.resetStats

Everything fallible runs on a detached candidate; the character is written
only when the whole reset stands.
================
*/
func (rt *Runtime) resetStats(character *enterworld.Character) ([]wire.Frame, resetscroll.Outcome) {
	if character == nil || character.DeletePending {
		return nil, resetscroll.OutcomeFailed
	}
	next := character.Snapshot()
	reset, outcome := PlanStatReset(next)
	if outcome != resetscroll.OutcomeDone {
		return nil, outcome
	}
	strength, intellect, points := reset.Strength, reset.Intellect, reset.Points
	next.Strength, next.Intellect, next.StatPoints = &strength, &intellect, &points
	// Lower maxima never heal; an absent current pins at the old maximum first.
	if next.CurrentHP == nil {
		full := keeperOrDerived(rt, character, true)
		next.CurrentHP = &full
	}
	if next.CurrentMP == nil {
		full := keeperOrDerived(rt, character, false)
		next.CurrentMP = &full
	}
	clampGaugeToProjection(rt, next)
	display, err := rt.playerBaseStats(next)
	if err != nil {
		return nil, resetscroll.OutcomeFailed
	}
	character.Strength, character.Intellect, character.StatPoints = next.Strength, next.Intellect, next.StatPoints
	character.CurrentHP, character.CurrentMP = next.CurrentHP, next.CurrentMP
	return []wire.Frame{
		// The word first: the client clears its point ticks before it reads
		// the returned points.
		{Opcode: resetscroll.OpDone, Payload: resetscroll.EncodeStatDone()},
		{Opcode: wire.OpBaseStats, Payload: enterworld.BuildLoginStatBlock(character, display)},
		{Opcode: wire.OpPointsUpdate, Payload: wire.EncodePointsStatUpdate(uint16(points))},
		{Opcode: 0x33A6, Payload: clampedGaugePayload(character, rt)},
	}, resetscroll.OutcomeDone
}

/*
================
Runtime.resetSkills

The same shape as resetStats. The gauges are the item lane's to trim: it
ends the forgotten skills' effects first, which lowers the maxima again.
================
*/
func (rt *Runtime) resetSkills(character *enterworld.Character) ([]wire.Frame, []uint32, resetscroll.Outcome) {
	if character == nil || character.DeletePending {
		return nil, nil, resetscroll.OutcomeFailed
	}
	next := character.Snapshot()
	plan, outcome := PlanSkillReset(next, rt.deps.SkillData(), rt.deps.LevelData())
	if outcome != resetscroll.OutcomeDone {
		return nil, nil, outcome
	}
	available := coercePoints(next.SkillPoints) + plan.Refund
	next.SkillPoints = &available
	next.Skills, next.Masteries = plan.Skills, plan.Masteries
	// Persist the shortcut repair in the same transaction, as the one-rank
	// restoration does: a logout must not bring a forgotten skill back.
	for i := range next.QuickSlots {
		binding := &next.QuickSlots[i]
		if binding.Kind == withdrawalSkillBindingKind && slices.Contains(plan.Forgotten, binding.Payload) {
			binding.Kind, binding.Payload = 0, 0
		}
	}
	display, err := rt.playerBaseStats(next)
	if err != nil {
		return nil, nil, resetscroll.OutcomeFailed
	}
	character.SkillPoints = next.SkillPoints
	character.Skills, character.Masteries = next.Skills, next.Masteries
	character.QuickSlots = next.QuickSlots
	return []wire.Frame{
		// The word first: the client clears its point ticks and its lists
		// before it reads the returned points.
		{Opcode: resetscroll.OpDone, Payload: resetscroll.EncodeSkillDone(plan.Skills, plan.Masteries)},
		{Opcode: wire.OpPointsUpdate, Payload: wire.EncodePointsSkillUpdate(uint32(available), false)},
		{Opcode: wire.OpBaseStats, Payload: enterworld.BuildLoginStatBlock(next, display)},
	}, plan.Forgotten, resetscroll.OutcomeDone
}
