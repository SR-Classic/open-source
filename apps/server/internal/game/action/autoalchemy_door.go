/*
===========================================================================

autoalchemy_door.go - Auto Alchemy: its switch, its scroll, its requests

Port-only, not native (SRO_SR_CLASSIC_AUTO_ALCHEMY; autoalchemy.go says
what a run is and why nothing can be gained by it). The scroll is a timed
job on the character (its end by the clock, in the world or out of it), so
it is kept, shown on the buff board and retired like every timed item.

===========================================================================
*/
package action

import (
	"fmt"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/autoalchemy"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/ingamemacro"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// maxAutoAlchemyScrollSeconds bounds the scroll's authored time.
const maxAutoAlchemyScrollSeconds = 1 << 24

// What the player reads at the door.
const (
	autoAlchemyTimeLine  = "Auto Alchemy can be used for %s."
	autoAlchemyCapLine   = "Auto Alchemy holds at most %s. You still have %s."
	autoAlchemyFullLine  = "Too many timed items are active. Wait until one has ended."
	autoAlchemyNeedLine  = "You need an active Auto Alchemy Scroll."
	autoAlchemyWaitLine  = "Wait until your fuse is over."
	autoAlchemyListLine  = "An item of your list is no longer there. Check your list."
	autoAlchemyStartLine = "Auto Alchemy started."
	autoAlchemyStopLine  = "Auto Alchemy stopped."
)

/*
================
Runtime.ConfigureAutoAlchemy

Reads the switch. On needs the Ingame Macro, whose window opens Auto
Alchemy. Call it after ConfigureIngameMacro.
================
*/
func (rt *Runtime) ConfigureAutoAlchemy() error {
	if !autoalchemy.EnabledFromEnv() {
		return nil
	}
	if !rt.ingameMacro {
		return fmt.Errorf("%s is on but the Ingame Macro is off (%s): its window opens Auto Alchemy",
			autoalchemy.Env, ingamemacro.EnvIngameMacro)
	}
	rt.autoAlchemy = true
	return nil
}

/*
================
Runtime.AutoAlchemyOn
================
*/
func (rt *Runtime) AutoAlchemyOn() bool {
	return rt.autoAlchemy
}

/*
================
autoAlchemyLeft

How long the character's scroll still runs, in ms.
================
*/
func autoAlchemyLeft(c *enterworld.Character, now int64) int64 {
	left := int64(0)
	for _, job := range c.ParamJobs {
		if job.Param == autoalchemy.ScrollParam {
			left = max(left, job.EndUnixMs-now)
		}
	}
	return left
}

/*
================
Runtime.useAutoAlchemyScroll

The item-use arm of the scroll, called inside the item-use character
door: a scroll gives its authored time (Param1, seconds), a further one
adds to it, up to the scroll's Param2 seconds in all (none: no bound). A
scroll that would pass the bound is refused and kept.
================
*/
func (rt *Runtime) useAutoAlchemyScroll(use skillItemUse, c *enterworld.Character, tail []byte, result *OpResult) bool {
	if len(tail) != 0 {
		return false
	}
	seconds, ok := use.ref.NativeFields.Lookup("itemParam1_29c")
	if !ok || seconds < 1 || seconds > maxAutoAlchemyScrollSeconds {
		result.DiagnosticRefusal = "item-use: the Auto Alchemy Scroll has no time"
		return false
	}
	left := autoAlchemyLeft(c, use.nowMs) + int64(seconds)*1000
	if most, ok := use.ref.NativeFields.Lookup("itemParam2_2a0"); ok && most > 0 && left > int64(most)*1000 {
		*result = resetScrollRefused(fmt.Sprintf(autoAlchemyCapLine,
			waitText(int64(most)*1000), waitText(autoAlchemyLeft(c, use.nowMs))))
		return false
	}
	jobs, ok := upsertParamJob(c.ParamJobs, domain.ParamJob{
		ItemRefObjID: use.ref.RefObjID,
		Codename:     use.ref.Codename,
		Param:        autoalchemy.ScrollParam,
		Value:        1,
		EndUnixMs:    use.nowMs + left,
	})
	if !ok {
		*result = resetScrollRefused(autoAlchemyFullLine)
		return false
	}
	c.ParamJobs = jobs
	remaining := rt.consumeItemUseRow(c, use.row)
	*result = OpResult{Frames: []wire.Frame{
		{Opcode: wire.OpItemUseResponse, Payload: wire.EncodeItemUseSuccess(use.request.Slot, remaining, use.request.TypeWord)},
		{Opcode: wire.OpParamJobStart, Payload: wire.EncodeParamJobRow(enterworld.ObjectIDForCharacter(c),
			enterworld.PetSkillWindowRemaining(use.nowMs+left, use.nowMs), use.ref.RefObjID)},
		wire.NotificationFrame(fmt.Sprintf(autoAlchemyTimeLine, waitText(left))),
		rt.autoAlchemyState(use.division, c, use.nowMs),
	}}
	result.Frames = append(result.Frames, rt.updateQuestInventory(c)...)
	rt.paramJobOwners.track(use.division, c.Name)
	log.WithFields(log.Fields{"character": c.Name, "left": waitText(left)}).Info("action: an auto alchemy scroll was used")
	return true
}

/*
================
Runtime.autoAlchemyHold

How long one fuse waits before it is rolled, as by hand.
================
*/
func (rt *Runtime) autoAlchemyHold() int64 {
	if rt.FuseTimeMs > 0 {
		return rt.FuseTimeMs
	}
	return autoAlchemyHoldMs
}

/*
================
Runtime.autoAlchemyCancel

How long a fuse may be called off: the first half of its wait, as by hand.
================
*/
func (rt *Runtime) autoAlchemyCancel() int64 {
	return rt.autoAlchemyHold() / 2
}

/*
================
Runtime.autoAlchemyState

The "state" word as it stands.
================
*/
func (rt *Runtime) autoAlchemyState(division string, c *enterworld.Character, now int64) wire.Frame {
	state := autoalchemy.State{Left: max(autoAlchemyLeft(c, now), 0), Hold: rt.autoAlchemyHold(), Cancel: rt.autoAlchemyCancel()}
	if run := rt.autoRuns.get(fuseKey{division, c.Name}); run != nil && run.character == c {
		state.Running = true
		run.describe(&state, now)
	}
	return wire.Frame{Opcode: autoalchemy.OpState, Payload: autoalchemy.EncodeState(state)}
}

/*
================
Runtime.autoAlchemyEntryFrames

What a character entering the world is told: that the shard has Auto
Alchemy, and how long his scroll still runs.
================
*/
func (rt *Runtime) autoAlchemyEntryFrames(c *enterworld.Character) []enterworld.Packet {
	if !rt.autoAlchemy {
		return nil
	}
	state := autoalchemy.State{Left: max(autoAlchemyLeft(c, rt.Now().UnixMilli()), 0), Hold: rt.autoAlchemyHold(), Cancel: rt.autoAlchemyCancel()}
	return []enterworld.Packet{enterworld.NewPacket(autoalchemy.OpState, autoalchemy.EncodeState(state))}
}

/*
================
Runtime.HandleAutoAlchemy

0x7FF4: what can be set for an item, the start of a list, its end.
================
*/
func (rt *Runtime) HandleAutoAlchemy(division string, c *enterworld.Character, payload []byte) OpResult {
	if c == nil || !rt.autoAlchemy || rt.Alchemy == nil {
		return OpResult{DiagnosticRefusal: "auto alchemy: it is off"}
	}
	request, ok := autoalchemy.DecodeRequest(payload)
	if !ok {
		return OpResult{DiagnosticRefusal: "auto alchemy: malformed request"}
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	snapshot := rt.characterSnapshot(division, c)
	if snapshot == nil || snapshot.DeletePending {
		return OpResult{DiagnosticRefusal: "auto alchemy: no such character"}
	}
	key, now := fuseKey{division, c.Name}, rt.Now().UnixMilli()
	bag := invItemsFromBag(snapshot)
	switch request.Operation {
	case autoalchemy.RequestOptions:
		item, _ := autoAlchemyItem(bag, request.Slot)
		options, ok := rt.Alchemy.AutoOptionsFor(item)
		return OpResult{Frames: []wire.Frame{{Opcode: autoalchemy.OpState,
			Payload: autoalchemy.EncodeItem(request.Slot, item.RefObjID, options, ok)}}}
	case autoalchemy.RequestStop:
		run := rt.autoRuns.get(key)
		if run == nil || run.character != c {
			return OpResult{Frames: []wire.Frame{rt.autoAlchemyState(division, c, now)}}
		}
		// Past the first half of a fuse's wait it is not called off: the
		// run stops after it, as a fuse by hand runs its course.
		if run.charging && now >= run.chargeAt+rt.autoAlchemyCancel() {
			run.stopAfter = true
			return OpResult{Frames: []wire.Frame{rt.autoAlchemyState(division, c, now)}}
		}
		return OpResult{Frames: rt.endAutoAlchemy(key, run, now, autoAlchemyStopLine)}
	}
	return rt.startAutoAlchemy(key, c, request, bag, now)
}

/*
================
Runtime.startAutoAlchemy

Checks a list whole and begins it. Nothing is spent before the first
fuse's wait is over. The caller holds the division lock.
================
*/
func (rt *Runtime) startAutoAlchemy(key fuseKey, c *enterworld.Character, request autoalchemy.Request, bag []inventory.Item, now int64) OpResult {
	refused := func(line string) OpResult {
		return OpResult{Frames: []wire.Frame{wire.NotificationFrame(line), rt.autoAlchemyState(key.division, c, now)}}
	}
	if rt.autoAlchemyRunning(key.division, c) {
		return refused(autoAlchemyBusyLine)
	}
	if autoAlchemyLeft(c, now) <= 0 {
		return refused(autoAlchemyNeedLine)
	}
	if line := rt.autoAlchemyStopReason(key.division, c, now); line != "" {
		return refused(line)
	}
	if rt.fusingByHand(key) {
		return refused(autoAlchemyWaitLine)
	}
	run := &autoAlchemyRun{character: c, tasks: request.Tasks, status: make([]uint8, len(request.Tasks))}
	ask := false
	for _, task := range request.Tasks {
		item, found := autoAlchemyItem(bag, task.Slot)
		if !found || item.RefObjID != task.RefObjID {
			return refused(autoAlchemyListLine)
		}
		if err := rt.Alchemy.CheckAutoGoal(item, task.Goal); err != nil {
			log.Debugf("action: auto alchemy of %s refused: %v", c.Name, err)
			return refused(autoAlchemyListLine)
		}
		ask = ask || rt.Alchemy.AutoAssimilates(bag, item, task.Goal)
		run.items = append(run.items, item)
	}
	if ask && !request.Confirmed {
		return OpResult{Frames: []wire.Frame{{Opcode: autoalchemy.OpState, Payload: autoalchemy.EncodeAsk()}}}
	}
	rt.autoRuns.put(key, run)
	log.WithFields(log.Fields{"character": c.Name, "items": len(run.tasks)}).Info("action: auto alchemy started")
	frames := []wire.Frame{wire.NotificationFrame(autoAlchemyStartLine)}
	return OpResult{Frames: append(frames, rt.planAutoAlchemy(key, run, bag, now)...)}
}

/*
================
Runtime.fusingByHand

Whether a fuse or a batch the player began himself is under way.
================
*/
func (rt *Runtime) fusingByHand(key fuseKey) bool {
	if _, batch := rt.compoundJob(compoundKey(key)); batch {
		return true
	}
	rt.fuseHolds.mu.Lock()
	defer rt.fuseHolds.mu.Unlock()
	_, held := rt.fuseHolds.jobs[key]
	return held
}
