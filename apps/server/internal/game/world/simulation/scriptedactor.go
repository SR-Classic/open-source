/*
===========================================================================

scriptedactor.go - actors a feature walks by command

Port-only, not native (the Empire caravans, game/empire). A scripted actor
is a monster row that no AI ever steps (monster.MonsterRef.Scripted): it
stands where it was put until its owner commands a straight segment, and it
takes damage and dies like any monster. It belongs to no nest, never
respawns, never sleeps and has no lifetime, so its owner must remove it.

The owner keeps the plan (where to, how fast, what the actor is worth);
this file only holds the body in the world.

===========================================================================
*/

package simulation

import (
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/monster"
)

/*
================
ScriptedActorSpawn

Codename names the reference row the actor is built from; Name, when not
empty, replaces the row's name on the actor's spawn row. MaxHP and
RunSpeed, when not zero, replace the row's hit points and run speed for
this actor. HP, when not zero, is what the actor has left of its hit
points: an owner that takes a hurt actor out of the world and puts it
back keeps its wounds.
================
*/
type ScriptedActorSpawn struct {
	Division string
	Codename string
	Name     string
	Position monster.Pose
	MaxHP    uint32
	RunSpeed float64
	HP       uint32
	NowMs    int64
}

/*
================
SpawnScriptedActor

Puts the actor on the ground at the position, in the division's open
world, and answers its gid. A position without ground is refused.
================
*/
func (s *MonsterState) SpawnScriptedActor(request ScriptedActorSpawn) (uint32, bool) {
	ref, exists := s.ReferenceByCodename(request.Codename)
	if !exists || ref.MaxHP == 0 {
		return 0, false
	}
	ref.Scripted = true
	if request.Name != "" {
		ref.Name = request.Name
	}
	if request.MaxHP != 0 {
		ref.MaxHP = request.MaxHP
	}
	if request.RunSpeed > 0 {
		ref.RunSpeed = request.RunSpeed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counter >= domain.MaxMonsterGIDCounter {
		return 0, false
	}
	pose := request.Position
	spawn := normalizeGeneratedMonsterSpawn(monster.SpawnPoint{
		RefObjID: ref.RefObjID, RegionID: pose.RegionID, X: pose.X, Y: pose.Y, Z: pose.Z,
	})
	spawn, grounded := s.resolveSpawnGround(spawn, pose.Y)
	if !grounded {
		return 0, false
	}
	s.counter++
	actor := monster.Instance{
		Gid: monster.GidBase + s.counter, Ref: ref, Spawn: spawn, NestDetached: true,
		SpawnHeading: pose.Heading, Nest: monster.NestRow{SpawnPoint: spawn, PolicyPinned: true},
	}
	actor.CurrentHP = actor.EffectiveMaxHP()
	if request.HP != 0 && request.HP < actor.CurrentHP {
		actor.CurrentHP = request.HP
	}
	mover := monster.NewSpawnMover(actor, request.NowMs)
	mustMoverTransition(&mover, monster.MoverEventSpawnHoldElapsed, 0)
	state := s.division(request.Division)
	if state.movers == nil {
		state.movers = newMoverStorage(nil)
	}
	state.instances.set(actor.Gid, actor)
	state.movers.set(actor.Gid, mover)
	state.listRegionGid(spawn.RegionID, actor.Gid)
	return actor.Gid, true
}

/*
================
ScriptedActorState

Where a scripted actor is and how it fares. Arrived says its last
commanded segment has ended (or none was commanded yet), or that a hit
took the actor off it; Held says a hit has it down or pushed, or a status
(stun, freeze, sleep, root) holds it, so a new command must wait.
================
*/
type ScriptedActorState struct {
	Pose    monster.Pose
	HP      uint32
	MaxHP   uint32
	Arrived bool
	Held    bool
}

/*
================
ScriptedActor

False once the actor is gone: removed, or dead and cleared away.
================
*/
func (ops *MonsterMoverOps) ScriptedActor(division string, gid uint32, nowMs int64) (ScriptedActorState, bool) {
	instance, alive := ops.Monsters.Get(division, gid)
	if !alive || !instance.Ref.Scripted {
		return ScriptedActorState{}, false
	}
	mover, known := ops.Monsters.Mover(division, gid)
	if !known {
		return ScriptedActorState{}, false
	}
	return ScriptedActorState{
		Pose:    mover.LivePoseAt(nowMs, ops.GroundHeight),
		HP:      instance.CurrentHP,
		MaxHP:   instance.EffectiveMaxHP(),
		Arrived: !mover.InFlight(nowMs) || mover.Mode() != monster.MoverWandering,
		Held:    instance.Motion.StateAt(nowMs) != 0 || instance.MovementBlocked(),
	}, true
}

/*
================
MoveScriptedActor

Commands one straight segment to the destination at the actor's run
speed, as the fixture leader's (development_follow.go): a segment in
flight is ended where the actor stands first. The frames are for the
actor's viewers. A dead, held or unknown actor takes no command.

A hit leaves its mark on a monster's mover: the damage door arms a
retaliation and a knock-back displaces it (ArmRetaliation,
applyDamageLocked). No AI step ever settles those for a scripted actor,
so a command first puts the mover back to rest where the actor stands.
================
*/
func (ops *MonsterMoverOps) MoveScriptedActor(division string, gid uint32, destination monster.Pose, nowMs int64) ([]Frame, bool) {
	instance, alive := ops.Monsters.Get(division, gid)
	if !alive || !instance.Ref.Scripted || instance.CurrentHP == 0 || instance.Motion.StateAt(nowMs) != 0 || instance.MovementBlocked() {
		return nil, false
	}
	mover, known := ops.Monsters.Mover(division, gid)
	if !known {
		return nil, false
	}
	if mover.Mode() == monster.MoverWandering {
		mover.Pose = mover.LivePoseAt(nowMs, ops.GroundHeight)
		mover.From, mover.To = monster.Pose{}, monster.Pose{}
		mover.DepartMs, mover.ArriveMs = 0, 0
		mustMoverTransition(&mover, monster.MoverEventSegmentArrived, 0)
	}
	if mover.Mode() != monster.MoverIdle {
		mover = mover.ScriptedRest(instance, mover.LivePoseAt(nowMs, ops.GroundHeight), nowMs)
	}
	mustMoverTransition(&mover, monster.MoverEventStartWander, 0)
	return ops.commitSegment(division, &instance, mover, destination, instance.RunSpeed(), wire.MoveStateRun, nowMs), true
}

/*
================
HealScriptedActor

Sets a living scripted actor's hit points to hp, at most its maximum and
never below what it has, and has its viewers' bars follow. A dead or
unknown actor is left as it is.
================
*/
func (s *MonsterState) HealScriptedActor(division string, gid uint32, hp uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.division(division)
	instance, exists := state.instances.lookup(gid)
	if !exists || !instance.Ref.Scripted || instance.CurrentHP == 0 {
		return
	}
	hp = min(hp, instance.EffectiveMaxHP())
	if hp <= instance.CurrentHP {
		return
	}
	instance.CurrentHP = hp
	state.instances.set(gid, instance)
	s.noteVitalsLocked(division, gid, VitalsSourceNaturalRecovery)
}

/*
================
RemoveScriptedActor

Takes the actor out of the world; its viewers see it leave at their next
scope pass. Nothing is paid and nothing drops.
================
*/
func (s *MonsterState) RemoveScriptedActor(division string, gid uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.division(division)
	instance, exists := state.instances.lookup(gid)
	if !exists || !instance.Ref.Scripted {
		return
	}
	state.instances.remove(gid)
	delete(state.contributions, gid)
	state.releaseApproachActor(gid)
	state.movers.remove(gid)
	state.behavior.remove(gid)
	delete(state.aiTimers, gid)
	delete(state.storedAITimers, gid)
	state.removeRegionGid(instance.Spawn.RegionID, gid)
}
