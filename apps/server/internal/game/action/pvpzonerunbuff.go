/*
===========================================================================

pvpzonerunbuff.go - a run's clock and cooldown as buff icons (port-only, not native)

A run row may name two skills (world/pvpzone/run.go): one the members
carry while their run lasts, one they carry while they wait for the next.
Both are plain timed buffs without any effect on the game: the player sees
an icon and the time that is left, nothing else.

The server puts them on and takes them off; no cast is involved:

  - The clock is put on at the start, before the team is moved, so the
    arrival already shows it. It is taken off when the member's run ends.
  - The cooldown is put on at that same moment, also on a dead member, and
    runs out by itself.
  - Both survive a death and a teleport, and no player can cancel them.
  - A buff without an effect is not kept across a logout. The cooldown
    itself is (pvpzonerun.go), so a member who comes back while he still
    waits is given the icon again with the time that is left.

The client shows a buff put on in front of it with the duration its skill
row names, so a row's duration and its run's seconds must agree; the boot
refuses a table where they do not (checkPvpZoneRunBuffs).

===========================================================================
*/

package action

import (
	"fmt"
	"sync/atomic"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/statuseffect"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
checkPvpZoneRunBuffs

Every skill a run row names exists, can be carried as a buff and lasts as
long as the row says.
================
*/
func checkPvpZoneRunBuffs(table *pvpzone.Table, skills enterworld.SkillDataSource) error {
	for zone, run := range table.Runs() {
		for _, buff := range []struct {
			name    string
			skill   uint32
			seconds uint32
		}{{"clock", run.ClockSkill, run.Seconds}, {"cooldown", run.CooldownSkill, run.CooldownSeconds}} {
			if buff.skill == 0 {
				continue
			}
			if skills == nil {
				return fmt.Errorf("pvpzone: zone %q: %s buff %d: skill data unavailable", zone, buff.name, buff.skill)
			}
			row, known := skills.SkillByID(buff.skill)
			if !known || row.Group == 0 || !row.ReplacementPinned {
				return fmt.Errorf("pvpzone: zone %q: %s buff %d is no usable buff row of skilldata", zone, buff.name, buff.skill)
			}
			if uint64(row.EffectDurationMs) != uint64(buff.seconds)*pvpZoneRunSecondMs {
				return fmt.Errorf("pvpzone: zone %q: %s buff %d lasts %d ms in skilldata, the run row says %d seconds",
					zone, buff.name, buff.skill, row.EffectDurationMs, buff.seconds)
			}
		}
	}
	return nil
}

/*
================
pvpZoneRunBuffInDoor

Inside the character's door: every instance of the buff is taken off, and
with time left it is put on again for exactly that time. Returns what the
owner and those around him must see.
================
*/
func (rt *Runtime) pvpZoneRunBuffInDoor(division string, c *enterworld.Character, skill uint32, leftMs, now int64) (public, actor []wire.Frame) {
	if skill == 0 || rt.effects == nil || rt.deps.SkillData() == nil {
		return nil, nil
	}
	var tokens []uint32
	for _, effect := range rt.effects.Snapshot(division, c.Name) {
		if effect.SkillID == skill {
			tokens = append(tokens, effect.InstanceToken)
		}
	}
	public, actor = rt.finishEndedEffects(division, c, rt.effects.RetireInstances(division, c.Name, tokens), now)
	row, known := rt.deps.SkillData().SkillByID(skill)
	if leftMs <= 0 || !known {
		return public, actor
	}
	// The row is a copy: this instance lasts what is left, survives a death
	// and is not the player's to cancel, whatever the table says.
	row.EffectDurationMs = uint32(min(leftMs, int64(row.EffectDurationMs)))
	row.ReplacementPinned, row.Replacement.Cbuf, row.VoluntaryCancelBlocked = true, true, true
	token := atomic.AddUint32(&rt.castTokenCounter, 1)
	if token == 0 {
		token = atomic.AddUint32(&rt.castTokenCounter, 1)
	}
	frames, _ := rt.commitCharacterEffectWithCheckpoint(division, c, row, token, statuseffect.StateActive, false, EffectPresentation{Phase: 2}, now, false)
	return append(public, frames...), actor
}

/*
================
publishPvpZoneRunBuff
================
*/
func (rt *Runtime) publishPvpZoneRunBuff(division, name string, public, actor []wire.Frame) {
	if len(public)+len(actor) != 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, name, append(append([]wire.Frame{}, public...), actor...))
	}
	if len(public) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, name, public)
	}
}

/*
================
setPvpZoneRunBuff

pvpZoneRunBuffInDoor in its own door, published. The caller holds the
division lock and no door of c.
================
*/
func (rt *Runtime) setPvpZoneRunBuff(division string, c *enterworld.Character, skill uint32, leftMs int64) {
	if skill == 0 {
		return
	}
	var public, actor []wire.Frame
	rt.deps.Update(c, "pvp-zone-run-buff", func() bool {
		public, actor = rt.pvpZoneRunBuffInDoor(division, c, skill, leftMs, rt.Now().UnixMilli())
		return len(public)+len(actor) != 0
	})
	rt.publishPvpZoneRunBuff(division, c.Name, public, actor)
}

/*
================
restorePvpZoneRunBuffLocked

The admission half, under the division lock and before the entry is
built: a character that still waits for his next run carries the cooldown
icon again, for the time that is left. Nothing is published; the entry
presents it.
================
*/
func (rt *Runtime) restorePvpZoneRunBuffLocked(division, name string) {
	if rt.PvpZones == nil {
		return
	}
	key := simulation.WorldKey(division, name)
	now := rt.Now().UnixMilli()
	left := rt.pvpZoneRuns.cooldownLeftMs(key, now)
	run, known := rt.PvpZones.Run(rt.pvpZoneRuns.cooldownZone(key))
	c := rt.findCharacter(division, name)
	if left <= 0 || !known || run.CooldownSkill == 0 || c == nil || c.DeletePending {
		return
	}
	rt.deps.Update(c, "pvp-zone-run-buff-restore", func() bool {
		rt.pvpZoneRunBuffInDoor(division, c, run.CooldownSkill, left, now)
		return true
	})
}
