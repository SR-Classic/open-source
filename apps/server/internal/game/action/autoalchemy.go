/*
===========================================================================

autoalchemy.go - Auto Alchemy: the run and its one door

Port-only, not native (SRO_SR_CLASSIC_AUTO_ALCHEMY;
package autoalchemy says what the two sides agree on, autoalchemy_door.go
holds the scroll and the requests). While an Auto Alchemy Scroll runs, the
server fuses what a player set for a few items of his bag, one fuse after
the other, as his hand would: the same wait, the same chances, the same
materials, through the same door.

Nothing can be gained by it that a hand could not gain:

  - A request names slots, reference ids and goals. It carries no result,
    no chance and no amount; the server picks the fuse (alchemy/auto.go)
    and rolls it.
  - Before every fuse the scroll, the player and the bag are looked at
    anew, and the materials are named. When its wait is over they are
    looked at again, inside the commit door that spends them and writes
    the result in one step: an item that was moved, swapped, sold or
    changed in between ends the run, unrolled. So there is never a try
    that costs nothing.
  - What a run works on stays on its slots meanwhile: a move of it is
    refused (autoAlchemyBarsMove), and so is a fuse by hand. An open
    exchange or stall ends the run before the next roll.
  - A run belongs to one entered character. Leaving the world ends it.

A fuse can be called off in the first half of its wait, as by hand; a stop
after that comes after the fuse. Between two fuses the
run pauses for autoAlchemyGapMs.

A run ends by itself when a material runs out, when the scroll does, or
when its list is done, and the player reads why. Only elixirs may run out
without ending it: the stones he set are worked off first.

A hundred players at once cost what a hundred players fusing by hand
cost. The runs that fall due together are spread over the next ticks
(autoAlchemyPerTick), and their writes join the tick's one commit.

===========================================================================
*/
package action

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/autoalchemy"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// autoAlchemyHoldMs is a fuse's wait on a shard that holds none by hand.
const autoAlchemyHoldMs = 2000

// autoAlchemyGapMs is the pause between a fuse's answer and the next fuse,
// as a hand takes one (every fuse is seen and heard as
// by hand). The result's effect plays in it, and the run may be stopped.
const autoAlchemyGapMs = 1000

// autoAlchemyPerTick is how many fuses one tick rolls at most. Ten ticks a
// second make 200 of them, four hundred players fusing without a pause.
const autoAlchemyPerTick = 20

// errAutoAlchemyMoved ends a run whose item or material is not where it was.
var errAutoAlchemyMoved = errors.New("auto alchemy: an item of the fuse was moved")

// What the player reads of a running list.
const (
	autoAlchemyFinishedLine = "Auto Alchemy is finished."
	autoAlchemyOverLine     = "Your Auto Alchemy Scroll has run out. Auto Alchemy stopped."
	autoAlchemyDeadLine     = "You died. Auto Alchemy stopped."
	autoAlchemyTradeLine    = "You opened an exchange or a stall. Auto Alchemy stopped."
	autoAlchemyMovedLine    = "An item was moved. Auto Alchemy stopped."
	autoAlchemyRefusedLine  = "This cannot be fused. Auto Alchemy stopped."
	autoAlchemyMissingLine  = "No %s left! Auto Alchemy stopped."
	autoAlchemyNoRoomLine   = "%s has no room for another magic option. Auto Alchemy stopped."
	autoAlchemyNoElixirLine = "No elixirs left for +%d."
	autoAlchemyStonesLine   = "No elixirs left for +%d, continuing with the stones."
	autoAlchemyDoneLine     = "%s (+%d) is finished."
	autoAlchemyBrokenLine   = "%s was destroyed."
	autoAlchemyHeldLine     = "Auto Alchemy is using this item."
	autoAlchemyBusyLine     = "Auto Alchemy is running. Stop it first."
)

/*
================
autoAlchemyRun

One character's running list. items are the tasks' items as they were last
seen; step is the fuse that waits, materials what it will spend as it was
seen when the wait began. charging says the fuse waits (else the run pauses
before the next), chargeAt when its wait began, stopAfter that the player
stopped the run too late to call this fuse off. Guarded by the division
lock.
================
*/
type autoAlchemyRun struct {
	character *enterworld.Character
	tasks     []autoalchemy.Task
	items     []inventory.Item
	status    []uint8
	at        int
	noElixirs bool
	step      alchemy.AutoStep
	materials []inventory.Item
	dueMs     int64
	tries     int
	charging  bool
	chargeAt  int64
	stopAfter bool
}

/*
================
autoAlchemyRuns

The running lists, one per character. Kept in memory only: a restart ends
them, which spends nothing. mu guards the map alone.
================
*/
type autoAlchemyRuns struct {
	mu   sync.Mutex
	runs map[fuseKey]*autoAlchemyRun
}

/*
================
autoAlchemyRuns.get / put / drop
================
*/
func (r *autoAlchemyRuns) get(key fuseKey) *autoAlchemyRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.runs[key]
}

func (r *autoAlchemyRuns) put(key fuseKey, run *autoAlchemyRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runs == nil {
		r.runs = map[fuseKey]*autoAlchemyRun{}
	}
	r.runs[key] = run
}

func (r *autoAlchemyRuns) drop(key fuseKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.runs, key)
}

/*
================
autoAlchemyRuns.keys

Every running character, in (division, name) order.
================
*/
func (r *autoAlchemyRuns) keys() []fuseKey {
	r.mu.Lock()
	defer r.mu.Unlock()
	keys := make([]fuseKey, 0, len(r.runs))
	for key := range r.runs {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].division != keys[j].division {
			return keys[i].division < keys[j].division
		}
		return keys[i].name < keys[j].name
	})
	return keys
}

/*
================
autoAlchemyItem

The bag's item on a slot.
================
*/
func autoAlchemyItem(bag []inventory.Item, slot uint8) (inventory.Item, bool) {
	i := slices.IndexFunc(bag, func(item inventory.Item) bool { return item.Slot == slot })
	if i < 0 {
		return inventory.Item{}, false
	}
	return bag[i], true
}

/*
================
sameAutoAlchemyItem

Whether two sights of a slot show one and the same piece of equipment:
everything a fuse could change, or a swap could hide.
================
*/
func sameAutoAlchemyItem(a, b inventory.Item) bool {
	return a.Slot == b.Slot && a.RefObjID == b.RefObjID && a.Codename == b.Codename && a.Plus == b.Plus &&
		a.VarianceBits == b.VarianceBits && a.RecordID == b.RecordID && slices.Equal(a.MagicOptions, b.MagicOptions)
}

/*
================
autoAlchemyRun.untouched

Whether the bag still holds what the waiting fuse was planned with.
================
*/
func (run *autoAlchemyRun) untouched(bag []inventory.Item) bool {
	item, found := autoAlchemyItem(bag, run.tasks[run.at].Slot)
	if !found || !sameAutoAlchemyItem(item, run.items[run.at]) {
		return false
	}
	for _, seen := range run.materials {
		row, found := autoAlchemyItem(bag, seen.Slot)
		if !found || row.Quantity == 0 || row.RefObjID != seen.RefObjID || row.Codename != seen.Codename || row.Plus != seen.Plus {
			return false
		}
	}
	return true
}

/*
================
autoAlchemyRun.next

On to the list's next item.
================
*/
func (run *autoAlchemyRun) next() {
	run.at++
	run.noElixirs = false
}

/*
================
autoAlchemyRun.describe
================
*/
func (run *autoAlchemyRun) describe(state *autoalchemy.State, now int64) {
	state.At, state.Tries = run.at, run.tries
	state.Charging, state.Stopping = run.charging, run.stopAfter
	if run.charging {
		state.Elapsed = max(now-run.chargeAt, 0)
		for _, slot := range run.step.Slots {
			state.Slots = append(state.Slots, int(slot))
		}
	}
	for _, status := range run.status {
		state.Status = append(state.Status, int(status))
	}
}

/*
================
Runtime.autoAlchemyStopReason

Why a run must end now, in words the player reads, or "".
================
*/
func (rt *Runtime) autoAlchemyStopReason(division string, c *enterworld.Character, now int64) string {
	switch {
	case !enterworld.CharacterAlive(c):
		return autoAlchemyDeadLine
	case autoAlchemyLeft(c, now) <= 0:
		return autoAlchemyOverLine
	case rt.stallBusy(division, c.Name):
		return autoAlchemyTradeLine
	}
	return ""
}

/*
================
Runtime.planAutoAlchemy

Names the next fuse of the list from the bag as it is and begins its wait,
or ends the list. The caller holds the division lock.
================
*/
func (rt *Runtime) planAutoAlchemy(key fuseKey, run *autoAlchemyRun, bag []inventory.Item, now int64) []wire.Frame {
	var frames []wire.Frame
	say := func(format string, args ...any) {
		frames = append(frames, wire.NotificationFrame(fmt.Sprintf(format, args...)))
	}
	end := func(line string) []wire.Frame {
		return append(frames, rt.endAutoAlchemy(key, run, now, line)...)
	}
	for run.at < len(run.tasks) {
		task := run.tasks[run.at]
		item, found := autoAlchemyItem(bag, task.Slot)
		if !found || !sameAutoAlchemyItem(item, run.items[run.at]) {
			return end(autoAlchemyMovedLine)
		}
		name, _ := rt.announceItemName(item.Codename)
		step := rt.Alchemy.AutoNext(bag, task.Slot, task.Goal, run.noElixirs)
		switch step.Kind {
		case alchemy.AutoFuse:
			run.step, run.materials = step, nil
			for _, slot := range step.Slots[1:] {
				row, _ := autoAlchemyItem(bag, slot)
				run.materials = append(run.materials, row)
			}
			run.status[run.at] = autoalchemy.StatusWorking
			run.charging, run.chargeAt = true, now
			run.dueMs = now + rt.autoAlchemyHold()
			return append(frames, rt.autoAlchemyState(key.division, run.character, now))
		case alchemy.AutoNoElixir:
			run.noElixirs = true
			if rt.Alchemy.AutoNext(bag, task.Slot, task.Goal, true).Kind == alchemy.AutoDone {
				say(autoAlchemyNoElixirLine, task.Goal.Plus)
			} else {
				say(autoAlchemyStonesLine, task.Goal.Plus)
			}
		case alchemy.AutoMissing:
			missing, _ := rt.announceItemName(step.Missing)
			return end(fmt.Sprintf(autoAlchemyMissingLine, missing))
		case alchemy.AutoNoRoom:
			return end(fmt.Sprintf(autoAlchemyNoRoomLine, name))
		default:
			run.status[run.at] = autoalchemy.StatusDone
			if run.noElixirs {
				run.status[run.at] = autoalchemy.StatusShort
			} else {
				say(autoAlchemyDoneLine, name, item.Plus)
			}
			run.next()
		}
	}
	return end(autoAlchemyFinishedLine)
}

/*
================
Runtime.endAutoAlchemy

Forgets the run and tells the player why.
================
*/
func (rt *Runtime) endAutoAlchemy(key fuseKey, run *autoAlchemyRun, now int64, line string) []wire.Frame {
	rt.autoRuns.drop(key)
	log.WithFields(log.Fields{"character": key.name, "tries": run.tries, "why": line}).Info("action: auto alchemy ended")
	run.charging = false
	state := autoalchemy.State{Left: max(autoAlchemyLeft(run.character, now), 0), Hold: rt.autoAlchemyHold(), Cancel: rt.autoAlchemyCancel()}
	run.describe(&state, now)
	return []wire.Frame{wire.NotificationFrame(line), {Opcode: autoalchemy.OpState, Payload: autoalchemy.EncodeState(state)}}
}

/*
================
Runtime.advanceAutoAlchemy

One tick step: rolls the fuses whose wait is over, the longest due first
and no more than autoAlchemyPerTick; the rest are due on the next tick.
================
*/
func (rt *Runtime) advanceAutoAlchemy(nowMs int64) {
	if !rt.autoAlchemy {
		return
	}
	type turn struct {
		key   fuseKey
		dueMs int64
	}
	var due []turn
	for _, key := range rt.autoRuns.keys() {
		if dueMs, ok := rt.autoAlchemyDue(key); ok && nowMs >= dueMs {
			due = append(due, turn{key, dueMs})
		}
	}
	sort.SliceStable(due, func(i, j int) bool { return due[i].dueMs < due[j].dueMs })
	for _, turn := range due[:min(len(due), autoAlchemyPerTick)] {
		frames := rt.autoAlchemyTurn(turn.key, nowMs)
		if len(frames) > 0 && rt.PushCharacterFrames != nil {
			rt.PushCharacterFrames(turn.key.division, turn.key.name, frames)
		}
	}
}

/*
================
Runtime.autoAlchemyDue

When a run's waiting fuse falls due.
================
*/
func (rt *Runtime) autoAlchemyDue(key fuseKey) (int64, bool) {
	unlock := rt.lockDivision(key.division)
	defer unlock()
	run := rt.autoRuns.get(key)
	if run == nil {
		return 0, false
	}
	return run.dueMs, true
}

/*
================
Runtime.autoAlchemyTurn

Rolls one run's waiting fuse and pauses, or after the pause begins the
next fuse. A character that left or was replaced loses the fuse unrolled;
one between two places waits.
================
*/
func (rt *Runtime) autoAlchemyTurn(key fuseKey, now int64) []wire.Frame {
	unlock := rt.lockDivision(key.division)
	defer unlock()
	run := rt.autoRuns.get(key)
	if run == nil || now < run.dueMs {
		return nil
	}
	c := rt.findCharacter(key.division, key.name)
	if c == nil || c != run.character {
		rt.autoRuns.drop(key)
		return nil
	}
	if _, present := rt.EntryPopulationLease(key.division, key.name); !present {
		rt.autoRuns.drop(key)
		return nil
	}
	if c.NativeTeleportMode != 0 {
		run.dueMs = now + rt.autoAlchemyHold()
		return nil
	}
	if line := rt.autoAlchemyStopReason(key.division, c, now); line != "" {
		return rt.endAutoAlchemy(key, run, now, line)
	}
	if !run.charging {
		snapshot := rt.characterSnapshot(key.division, c)
		if snapshot == nil {
			rt.autoRuns.drop(key)
			return nil
		}
		return rt.planAutoAlchemy(key, run, invItemsFromBag(snapshot), now)
	}
	order := alchemyOrder{op: alchemy.OpStoneResult, slots: run.step.Slots, magic: run.step.Magic, doors: rt.tickDoors()}
	if run.step.Reinforce {
		order.op = alchemy.OpReinforceResult
	}
	order.check = func(bag []inventory.Item) error {
		if !run.untouched(bag) {
			return errAutoAlchemyMoved
		}
		return nil
	}
	frames, outcome, err := rt.commitAlchemy(key.division, c, order)
	if errors.Is(err, errAutoAlchemyMoved) {
		return rt.endAutoAlchemy(key, run, now, autoAlchemyMovedLine)
	}
	if err != nil {
		log.Warnf("action: auto alchemy of %s: %v", c.Name, err)
		return rt.endAutoAlchemy(key, run, now, autoAlchemyRefusedLine)
	}
	run.tries++
	if outcome.Destroyed {
		name, _ := rt.announceItemName(run.items[run.at].Codename)
		frames = append(frames, wire.NotificationFrame(fmt.Sprintf(autoAlchemyBrokenLine, name)))
		run.status[run.at] = autoalchemy.StatusBroken
		run.next()
	} else {
		run.items[run.at], _ = autoAlchemyItem(outcome.Items, outcome.Target)
	}
	if run.stopAfter {
		return append(frames, rt.endAutoAlchemy(key, run, now, autoAlchemyStopLine)...)
	}
	run.charging = false
	run.dueMs = now + autoAlchemyGapMs
	return append(frames, rt.autoAlchemyState(key.division, c, now))
}

//============================================================================
// What a run keeps from the hand

/*
================
Runtime.autoAlchemyRunning

Whether the character's list is running.
================
*/
func (rt *Runtime) autoAlchemyRunning(division string, c *enterworld.Character) bool {
	if !rt.autoAlchemy || c == nil {
		return false
	}
	run := rt.autoRuns.get(fuseKey{division, c.Name})
	return run != nil && run.character == c
}

/*
================
autoAlchemyBusy

The answer to a fuse by hand while a list runs: the window's plain
failure, which frees its button, and the reason.
================
*/
func autoAlchemyBusy(op uint16) []wire.Frame {
	return append(alchemyFailure(op, nil), wire.NotificationFrame(autoAlchemyBusyLine))
}

/*
================
Runtime.autoAlchemyBarsMove

Whether a move takes something from under a running list: what its waiting
fuse will spend, or an item it has yet to work on. The caller holds the
division lock.
================
*/
func (rt *Runtime) autoAlchemyBarsMove(division string, c *enterworld.Character, request wire.ItemMoveRequest) bool {
	if !rt.autoAlchemyRunning(division, c) {
		return false
	}
	run := rt.autoRuns.get(fuseKey{division, c.Name})
	if run == nil {
		return false
	}
	var slots []uint8
	switch request.MovementType {
	case wire.MoveTypeInventory:
		slots = []uint8{request.SourceSlot, request.DestSlot}
	case wire.MoveTypeGroundDrop, wire.MoveTypeShopSell, wire.MoveTypeStorageDeposit, wire.MoveTypeGuildStorageDeposit,
		wire.MoveTypePlayerToCos, wire.MoveTypePlayerToAvatar:
		slots = []uint8{request.SourceSlot}
	case wire.MoveTypeStorageWithdraw, wire.MoveTypeGuildStorageWithdraw, wire.MoveTypeCosToPlayer, wire.MoveTypeAvatarToPlayer:
		slots = []uint8{request.DestSlot}
	}
	for _, slot := range slots {
		if slices.Contains(run.step.Slots, slot) {
			return true
		}
		for _, task := range run.tasks[min(run.at, len(run.tasks)):] {
			if task.Slot == slot {
				return true
			}
		}
	}
	return false
}
