/*
===========================================================================

mover_scripted.go - putting a commanded actor's mover back to rest

Port-only, not native (simulation/scriptedactor.go). A hit marks a
monster's mover: the damage door arms a retaliation, a knock-back
displaces it. The AI settles those marks at the monster's next step; an
actor without AI has no next step, so its owner settles them here before
it commands the actor again.

===========================================================================
*/

package monster

/*
================
MoverState.ScriptedRest

The mover at rest at pose: idle, without a target, a segment or a
navigation intent. The retaliation revision is kept, because a mover
commit from an older revision is refused as stale.
================
*/
func (m MoverState) ScriptedRest(instance Instance, pose Pose, nowMs int64) MoverState {
	rested := NewSpawnMover(instance, nowMs)
	if err := rested.Transition(MoverEventSpawnHoldElapsed, 0); err != nil {
		panic(err)
	}
	rested.Pose = pose
	rested.Activity, rested.Channel = m.Activity, m.Channel
	rested.retaliationRevision = m.retaliationRevision
	return rested
}
