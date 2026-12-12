/*
===========================================================================

pvprank_buff.go - the rank's icon as a buff, worn wherever PvP is on

Port-only, not native (the PvP rank, pvprank.go). A player's rank shows as
a buff icon while he is where players fight each other: inside a
Battleground match, in a PvP zone, in a job suit or under a free-battle
cape. Others see it under his name when they select him, as they see any
buff. The buff does nothing: its skill row carries no effect, only the
icon and the name (the rows of pvprankleveldata.txt name them).

The icon follows the player's state instead of being hung on every door
that changes it (a suit put on, a cape, a teleport into a zone, a match's
start and end, a new rank, a new level): every online player is looked at
once every two seconds, and only a player whose icon is not the one he
should wear is touched. The look reads a few facts the runtime already
holds; it searches nothing.

The same look tells a player his standing anew when he reaches the start
level, so the character window stops saying what level unlocks the rank.

===========================================================================
*/

package action

import (
	"sync/atomic"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/statuseffect"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
Runtime.advancePvpRankPresence

Looks at every online player whose turn it is, under his division's lock.
A player who is gone leaves the list.
================
*/
func (rt *Runtime) advancePvpRankPresence(now int64) {
	rt.pvpRank.present.Range(func(key, value any) bool {
		entry := value.(*pvpRankPresence)
		if now < entry.nextCheck {
			return true
		}
		entry.nextCheck = now + pvpRankCheckMs
		unlock := rt.lockDivision(entry.division)
		defer unlock()
		c := rt.findCharacter(entry.division, entry.name)
		if c == nil {
			rt.pvpRank.present.Delete(key)
			return true
		}
		if _, online := rt.EntryPopulationLease(entry.division, entry.name); !online {
			rt.pvpRank.present.Delete(key)
			return true
		}
		unlocked := rt.pvpRankUnlocked(c)
		if unlocked != entry.unlocked {
			entry.unlocked = unlocked
			if rt.PushCharacterFrames != nil {
				rt.PushCharacterFrames(entry.division, entry.name, []wire.Frame{rt.pvpRankStateFrame(entry.division, c)})
			}
		}
		want := uint32(0)
		if unlocked && rt.pvpRankShown(entry.division, c, now) {
			want = rt.pvpRank.table.RankOf(rt.pvpRank.records.XP(pvpRankRecordKey(entry.division, c))).Skill
		}
		rt.pvpRankWear(entry.division, c, want, now)
		return true
	})
}

/*
================
Runtime.pvpRankShown

Whether c is where players fight each other.
================
*/
func (rt *Runtime) pvpRankShown(division string, c *enterworld.Character, now int64) bool {
	return enterworld.DressedJob(c) != 0 || rt.inFreeBattle(c) || rt.pvpZoneAt(division, c, now) != "" ||
		rt.lobbyMatchHolds(division, c)
}

/*
================
Runtime.pvpRankWear

Makes c wear exactly the icon of skill want (0 = none): every other rank
icon is taken off, and want is put on when he does not carry it. A player
who already wears the right one is not touched. The caller holds the
division lock and no door of c.
================
*/
func (rt *Runtime) pvpRankWear(division string, c *enterworld.Character, want uint32, now int64) {
	if rt.effects == nil || rt.deps.SkillData() == nil {
		return
	}
	wears, stale := false, false
	for _, effect := range rt.effects.Snapshot(division, c.Name) {
		if !rt.pvpRank.skills[effect.SkillID] {
			continue
		}
		if effect.SkillID == want && !wears {
			wears = true
			continue
		}
		stale = true
	}
	if !stale && wears == (want != 0) {
		return
	}
	var public, private []wire.Frame
	rt.deps.Update(c, "pvp-rank-icon", func() bool {
		if c.DeletePending {
			return false
		}
		public, private = rt.pvpRankWearInDoor(division, c, want, now)
		return len(public)+len(private) != 0
	})
	if len(public)+len(private) != 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, append(append([]wire.Frame{}, public...), private...))
	}
	if len(public) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, c.Name, public)
	}
}

/*
================
Runtime.pvpRankWearInDoor

Inside c's door, as the honor rank's buffs are reconciled
(SyncTrainingCampHonorBuffs): the instance survives a death and is not
the player's to cancel, whatever the table says.
================
*/
func (rt *Runtime) pvpRankWearInDoor(division string, c *enterworld.Character, want uint32, now int64) (public, private []wire.Frame) {
	wears := false
	var retire []uint32
	for _, effect := range rt.effects.Snapshot(division, c.Name) {
		if !rt.pvpRank.skills[effect.SkillID] {
			continue
		}
		if effect.SkillID == want && !wears {
			wears = true
			continue
		}
		retire = append(retire, effect.InstanceToken)
	}
	if len(retire) != 0 {
		public, private = rt.finishEndedEffects(division, c, rt.effects.RetireInstances(division, c.Name, retire), now)
	}
	row, known := rt.deps.SkillData().SkillByID(want)
	if want == 0 || wears || !known {
		return public, private
	}
	row.ReplacementPinned, row.Replacement.Cbuf, row.VoluntaryCancelBlocked = true, true, true
	token := atomic.AddUint32(&rt.castTokenCounter, 1)
	if token == 0 {
		token = atomic.AddUint32(&rt.castTokenCounter, 1)
	}
	frames, _ := rt.commitCharacterEffectWithCheckpoint(division, c, row, token, statuseffect.StateActive, false, EffectPresentation{Phase: 2}, now, false)
	return append(public, frames...), private
}
