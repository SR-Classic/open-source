/*
===========================================================================

empire_road.go - the Empire's caravans on the road

Port-only, not native (SRO_SR_CLASSIC_EMPIRE; empire.go has the board's
side). The one look per second at every caravan: waiting ones leave while
the road has room, walking ones are placed on their route's clock, get a
body while a player is near and lose it when none is, and arrive. A body
is a commanded actor (simulation/scriptedactor.go) only a thief may
strike; its kill is noted inside the damage transaction and settled by
the next look, which drops the goods. Owners are told where their
caravans are for their maps.

===========================================================================
*/

package action

import (
	"fmt"
	"math"
	"time"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	worldgeom "opensro.online/server/internal/game/world"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
Runtime.empireTargetRefused

Whether the monster is a caravan's body the attacker may not strike: only
a player in a thief's suit may, and never one of the owner's own account
(players may not rob their own caravan). The account,
not the character, so a second character in a thief's suit cannot take
the owner's goods either.
================
*/
func (rt *Runtime) empireTargetRefused(target monster.Instance, job uint8, attacker *enterworld.Character) bool {
	state := rt.empire
	if !target.Ref.Scripted || state == nil {
		return false
	}
	if job != uint8(domain.JobThief) {
		return true
	}
	account := empireAccount(attacker)
	state.mu.Lock()
	defer state.mu.Unlock()
	for _, body := range state.bodies {
		if body.gid == target.Gid {
			return body.account == account
		}
	}
	return false
}

/*
================
Runtime.empireKilled

Asked for every fatal hit, inside the damage transaction: whether the
monster is a caravan's body. Then the kill is noted for the next look and
the caller pays nothing of its own.
================
*/
func (rt *Runtime) empireKilled(division string, impact simulation.MonsterDamageResult, pose monster.Pose) bool {
	state := rt.empire
	if state == nil || !impact.Instance.Ref.Scripted {
		return false
	}
	state.mu.Lock()
	state.kills = append(state.kills, empireKill{division: division, gid: impact.Instance.Gid,
		at: simulation.Spawn{RegionID: pose.RegionID, X: pose.X, Y: pose.Y, Z: pose.Z}})
	state.mu.Unlock()
	return true
}

/*
================
Runtime.advanceEmpire

One look at the caravans, once a second, division by division under its
lock. What it answers are the bodies' movement frames, each for the
viewers of its body.
================
*/
func (rt *Runtime) advanceEmpire(nowMs int64) []simulation.DivisionFrames {
	state := rt.empire
	if state == nil || nowMs < state.nextTick {
		return nil
	}
	state.nextTick = nowMs + empireTickMs
	rt.saveEmpireMarket(nowMs)
	var out []simulation.DivisionFrames
	marks := nowMs >= state.nextMarks
	if marks {
		state.nextMarks = nowMs + empireMarksMs
	}
	for _, division := range rt.Monsters.StartedDivisions() {
		out = append(out, rt.advanceEmpireDivision(division, nowMs)...)
		if marks {
			rt.tellEmpireMarks(division, nowMs)
		}
	}
	return out
}

/*
================
Runtime.tellEmpireMarks

Tells every player in the world where his account's caravans are, for his
map: the waiting ones at their board, the walking ones on their route's
clock. A player without any is told nothing, except once after his last
one ended.
================
*/
func (rt *Runtime) tellEmpireMarks(division string, nowMs int64) {
	state := rt.empire
	if rt.PushCharacterFrames == nil {
		return
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	byAccount := map[string][]empire.Mark{}
	numbers := map[uint64]int{}
	for _, c := range rt.worldBossPresent(division) {
		for _, worker := range state.book.Workers(division, empireAccount(c)) {
			numbers[worker.ID] = worker.Number
		}
	}
	for _, caravan := range state.book.List(func(c empire.Caravan) bool { return c.Division == division && c.Open() }) {
		route := state.routeOf(caravan)
		to, _ := state.table.Town(caravan.To)
		mark := empire.Mark{ID: caravan.ID, Worker: numbers[caravan.Worker], To: to.Name, State: empire.ShownState(caravan.State)}
		place := route.Steps[0].From
		if caravan.State == empire.StateWalking {
			elapsed := nowMs - caravan.StartMs
			var aboard bool
			if place, aboard = route.At(elapsed); aboard {
				mark.State = empire.MarkFerry
			}
			mark.Minutes = empireMinutes(route.DurationMs() - elapsed)
		}
		mark.RegionID, mark.X, mark.Z = place.RegionID, place.X, place.Z
		byAccount[caravan.Account] = append(byAccount[caravan.Account], mark)
	}
	for _, c := range rt.worldBossPresent(division) {
		key := simulation.WorldKey(division, c.Name)
		marks := byAccount[empireAccount(c)]
		state.mu.Lock()
		told := state.marked[key]
		if len(marks) == 0 {
			delete(state.marked, key)
		} else {
			state.marked[key] = true
		}
		state.mu.Unlock()
		if len(marks) == 0 && !told {
			continue
		}
		if len(marks) > empireWindowCaravans {
			marks = marks[:empireWindowCaravans]
		}
		rt.PushCharacterFrames(division, c.Name, []wire.Frame{{Opcode: empire.OpMarks, Payload: empire.EncodeMarks(marks)}})
	}
}

/*
================
Runtime.advanceEmpireDivision

One division's look: noted kills are settled, waiting caravans leave
while the road has room, and every walking caravan is stepped.
================
*/
func (rt *Runtime) advanceEmpireDivision(division string, nowMs int64) []simulation.DivisionFrames {
	unlock := rt.lockDivision(division)
	defer unlock()
	state := rt.empire
	state.mu.Lock()
	var kills []empireKill
	rest := state.kills[:0]
	for _, kill := range state.kills {
		if kill.division == division {
			kills = append(kills, kill)
		} else {
			rest = append(rest, kill)
		}
	}
	state.kills = rest
	state.mu.Unlock()
	for _, kill := range kills {
		rt.settleEmpireKill(kill, nowMs)
	}
	if _, err := state.book.Depart(state.table.Settings.OnRoad, nowMs); err != nil {
		log.WithError(err).Error("empire: the book is not written")
	}
	walking := state.book.List(func(c empire.Caravan) bool {
		return c.Division == division && (c.State == empire.StateWalking || c.State == empire.StateArrived)
	})
	if len(walking) == 0 {
		return nil
	}
	watchers := rt.empireWatchers(division, nowMs)
	var out []simulation.DivisionFrames
	for _, caravan := range walking {
		if frames := rt.stepEmpireCaravan(caravan, watchers, nowMs); len(frames) != 0 {
			state.mu.Lock()
			body := state.bodies[caravan.ID]
			state.mu.Unlock()
			if body != nil {
				out = append(out, simulation.DivisionFrames{DivisionID: division, SourceGID: body.gid, Frames: frames})
			}
		}
	}
	return out
}

/*
================
Runtime.empireWatchers

Where the division's players stand on the open map: a caravan near one of
them needs a body.
================
*/
func (rt *Runtime) empireWatchers(division string, nowMs int64) []worldgeom.RegionXZ {
	var watchers []worldgeom.RegionXZ
	for _, c := range rt.worldBossPresent(division) {
		if domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
			continue
		}
		at := rt.liveSpawn(simulation.WorldKey(division, c.Name), c, nowMs)
		if !simulation.FeaturesAt(at.RegionID).EmpireCaravans {
			continue
		}
		watchers = append(watchers, worldgeom.RegionXZ{RegionID: at.RegionID, X: at.X, Z: at.Z})
	}
	return watchers
}

/*
================
empireWatched

Whether a player stands within sight of the place.
================
*/
func empireWatched(place worldgeom.RegionXZ, watchers []worldgeom.RegionXZ, sight float64) bool {
	for _, watcher := range watchers {
		if worldgeom.Distance(place, watcher) <= sight {
			return true
		}
	}
	return false
}

/*
================
Runtime.stepEmpireCaravan

One caravan at now. An arrived one is paid. A walking one is placed on its
route's clock; with a body, the body's place sets the clock first. It
gets a body when a player is near and loses it when none is, or while it
is on a ferry. Answers the body's movement frames.
================
*/
func (rt *Runtime) stepEmpireCaravan(caravan empire.Caravan, watchers []worldgeom.RegionXZ, nowMs int64) []simulation.Frame {
	state := rt.empire
	if caravan.State == empire.StateArrived {
		rt.payEmpireCaravan(caravan, nowMs)
		return nil
	}
	route := state.routeOf(caravan)
	state.mu.Lock()
	body := state.bodies[caravan.ID]
	state.mu.Unlock()
	elapsed := nowMs - caravan.StartMs
	var frames []simulation.Frame
	if body != nil {
		var kept bool
		if elapsed, frames, kept = rt.followEmpireBody(caravan, route, body, elapsed, nowMs); !kept {
			rt.dropEmpireBody(caravan, body)
			body = nil
		}
	}
	index, onRoad := route.StepAt(elapsed)
	if !onRoad {
		if body != nil {
			rt.dropEmpireBody(caravan, body)
		}
		if state.market != nil && caravan.Due > 0 {
			// The destination's market pays for the load as it comes in.
			factor := state.market.Deliver(caravan.To, caravan.From, caravan.Units, nowMs)
			state.book.Price(caravan.ID, caravan.Due*int64(factor)/empire.FactorBase)
		}
		if arrived, moved, err := state.book.Move(caravan.ID, empire.StateWalking, empire.StateArrived, nowMs); err != nil {
			log.WithError(err).Error("empire: the book is not written")
		} else if moved {
			rt.payEmpireCaravan(arrived, nowMs)
		}
		return nil
	}
	place, aboard := route.At(elapsed)
	watched := !aboard && empireWatched(place.RegionXZ, watchers, state.table.Settings.Sight)
	switch {
	case body != nil && !watched:
		rt.dropEmpireBody(caravan, body)
		return nil
	case body == nil && watched:
		return rt.raiseEmpireBody(caravan, route, index, place, nowMs)
	}
	return frames
}

/*
================
Runtime.raiseEmpireBody

Puts the caravan's body at its place and sends it to the end of its hop.
A place without ground is tried again at the next look.
================
*/
func (rt *Runtime) raiseEmpireBody(caravan empire.Caravan, route empire.Route, index int, place empire.Point, nowMs int64) []simulation.Frame {
	state := rt.empire
	if rt.ScriptedActors == nil {
		return nil
	}
	goal := route.Steps[index].To
	// A caravan from before the workers names no transport: the first.
	actor := caravan.Actor
	if actor == "" {
		actor = state.table.Transports[0].Actor
	}
	gid, raised := rt.Monsters.SpawnScriptedActor(simulation.ScriptedActorSpawn{
		Division: caravan.Division, Codename: actor, Name: fmt.Sprintf(empireBodyName, caravan.Owner),
		Position: empirePose(place), HP: caravan.HP, MaxHP: caravan.MaxHP, RunSpeed: caravan.Speed, NowMs: nowMs,
	})
	if !raised {
		return nil
	}
	body := &empireBody{gid: gid, step: index, bestLeft: math.Inf(1), stalledAt: nowMs, account: caravan.Account}
	state.mu.Lock()
	state.bodies[caravan.ID] = body
	state.mu.Unlock()
	frames, _ := rt.ScriptedActors.MoveScriptedActor(caravan.Division, gid, empirePose(goal), nowMs)
	return frames
}

// empirePose is a route's point as the mover reads one.
func empirePose(point empire.Point) monster.Pose {
	return monster.Pose{RegionID: point.RegionID, X: point.X, Y: point.Y, Z: point.Z}
}

/*
================
Runtime.followEmpireBody

Reads where the body stands and sets the caravan's clock by it. A body at
the end of its hop is sent on along the next one; one that stopped short
is sent again, and one that cannot come nearer for too long is given up:
the caravan goes on from the hop's end. Answers the clock, the frames and
whether the body stays. A dead or vanished body does not stay; its kill,
if it was one, is settled by the next look.
================
*/
func (rt *Runtime) followEmpireBody(caravan empire.Caravan, route empire.Route, body *empireBody, elapsed, nowMs int64) (int64, []simulation.Frame, bool) {
	state := rt.empire
	if rt.ScriptedActors == nil {
		return elapsed, nil, false
	}
	actor, stands := rt.ScriptedActors.ScriptedActor(caravan.Division, body.gid, nowMs)
	if !stands {
		return elapsed, nil, false
	}
	if actor.HP == 0 {
		// Dead and not yet cleared away: its kill is settled by a look's
		// first step, which needs the body's record to find the caravan.
		return elapsed, nil, true
	}
	// A hurt body keeps its wounds when it leaves the world and comes back,
	// and recovers once it has been left alone for a while.
	hurtMs, atMs := caravan.HurtMs, caravan.HPAtMs
	if actor.HP < body.lastHP || caravan.HP == 0 && actor.HP < actor.MaxHP {
		// Struck since the last look: recovery waits anew from here.
		hurtMs, atMs = nowMs, nowMs
	}
	settings := state.table.Settings
	hurt, atMs := empire.Recovered(actor.HP, actor.MaxHP, caravan.Recovery, settings.RecoveryStepMs, settings.RecoveryDelayMs, atMs, hurtMs, nowMs)
	if healed := hurt; healed != actor.HP && actor.HP < actor.MaxHP {
		if healed == 0 {
			healed = actor.MaxHP
		}
		rt.Monsters.HealScriptedActor(caravan.Division, body.gid, healed)
		actor.HP = healed
	}
	state.book.Hurt(caravan.ID, hurt, atMs, hurtMs)
	step := route.Steps[body.step]
	here := worldgeom.RegionXZ{RegionID: actor.Pose.RegionID, X: actor.Pose.X, Z: actor.Pose.Z}
	left := worldgeom.Distance(here, step.To.RegionXZ)
	if left < body.bestLeft-1 || actor.Held || hurtMs == nowMs {
		body.bestLeft, body.stalledAt = math.Min(left, body.bestLeft), nowMs
	}
	body.lastHP = actor.HP
	elapsed = route.ElapsedAt(body.step, here)
	var frames []simulation.Frame
	switch {
	case left <= empireArriveUnits:
		// The hop is walked: the next one, unless it is a ferry or the end.
		elapsed = step.EndMs
		next := body.step + 1
		if next >= len(route.Steps) || route.Steps[next].Ferry {
			state.book.Delay(caravan.ID, elapsed, nowMs)
			return elapsed, nil, false
		}
		body.step, body.bestLeft, body.stalledAt = next, math.Inf(1), nowMs
		frames, _ = rt.ScriptedActors.MoveScriptedActor(caravan.Division, body.gid, empirePose(route.Steps[next].To), nowMs)
	case nowMs-body.stalledAt > empireStallMs:
		log.WithFields(log.Fields{"caravan": caravan.ID, "hop": body.step, "region": here.RegionID, "x": here.X, "z": here.Z}).
			Warn("empire: a caravan's body cannot reach its waypoint; the caravan goes on from the waypoint")
		state.book.Delay(caravan.ID, step.EndMs, nowMs)
		return step.EndMs, nil, false
	case actor.Arrived && !actor.Held:
		frames, _ = rt.ScriptedActors.MoveScriptedActor(caravan.Division, body.gid, empirePose(step.To), nowMs)
	}
	state.book.Delay(caravan.ID, elapsed, nowMs)
	return elapsed, frames, true
}

/*
================
Runtime.dropEmpireBody

The caravan goes on without a body.
================
*/
func (rt *Runtime) dropEmpireBody(caravan empire.Caravan, body *empireBody) {
	state := rt.empire
	rt.Monsters.RemoveScriptedActor(caravan.Division, body.gid)
	state.mu.Lock()
	if state.bodies[caravan.ID] == body {
		delete(state.bodies, caravan.ID)
	}
	state.mu.Unlock()
}

/*
================
Runtime.settleEmpireKill

A body was killed: its caravan is robbed, and its goods drop where it
died, in stacks, as trade goods nobody owns. Such goods can only be picked
up by a thief (tradePickupRefusal) and name no account that lost them, so
they score no job honor (jobhonor.go).
================
*/
func (rt *Runtime) settleEmpireKill(kill empireKill, nowMs int64) {
	state := rt.empire
	var id uint64
	state.mu.Lock()
	for each, body := range state.bodies {
		if body.gid == kill.gid {
			id = each
			delete(state.bodies, each)
		}
	}
	state.mu.Unlock()
	if id == 0 {
		return
	}
	caravan, robbed, err := state.book.Move(id, empire.StateWalking, empire.StateRobbed, nowMs)
	if err != nil {
		log.WithError(err).Error("empire: the book is not written")
	}
	if !robbed {
		return
	}
	ref := state.goods[caravan.From]
	now := time.UnixMilli(nowMs)
	most := max(int(rt.maxStackFor(ref.TypeFlags(), ref.Codename)), 1)
	var dropped []grounditem.Item
	for left := caravan.Units; left > 0; left -= most {
		stack := inventory.Item{RefObjID: ref.RefObjID, Codename: ref.Codename, TypeFlags: ref.TypeFlags(), Quantity: uint16(min(left, most))}
		planned := rt.scatterMonsterDrop(PlanItemDrop(stack, stack.Quantity, kill.at, "", now), kill.at, cosCargoRarity)
		if added := rt.Ground.Add(kill.division, planned); added.Gid != 0 {
			dropped = append(dropped, added)
		}
	}
	if len(dropped) != 0 && rt.PushDivisionPeerFrames != nil {
		cargo := rt.groundReferences(dropped)
		for _, item := range dropped {
			cargo = append(cargo, wire.DropBroadcastFrames(item.SpawnRow(true))...)
		}
		rt.PushDivisionPeerFrames(kill.division, "", cargo)
	}
	to, _ := state.table.Town(caravan.To)
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(kill.division, caravan.Owner, []wire.Frame{worldBossLine(fmt.Sprintf(empireRobbedLine, to.Name))})
	}
	log.WithFields(log.Fields{"caravan": caravan.ID, "owner": caravan.Owner, "units": caravan.Units, "bags": len(dropped)}).
		Info("empire: a caravan was robbed")
}

/*
================
Runtime.payEmpireCaravan

Pays an arrived caravan to its owner's character, online or not, in two
written steps (book.go): marked as being paid, the gold given, marked as
paid. An owner who cannot be paid now (the character is gone or pending
deletion) keeps the caravan as arrived, and the next look tries again.
Called with the division's lock held.
================
*/
func (rt *Runtime) payEmpireCaravan(caravan empire.Caravan, nowMs int64) {
	state := rt.empire
	c := rt.findCharacter(caravan.Division, caravan.Owner)
	if c == nil || c.DeletePending {
		return
	}
	if _, marked, err := state.book.Move(caravan.ID, empire.StateArrived, empire.StatePaying, nowMs); err != nil || !marked {
		if err != nil {
			log.WithError(err).Error("empire: the book is not written, the caravan is not paid yet")
		}
		return
	}
	if !rt.empireGold(c, empireDoorPayout, caravan.Payout) {
		// Nothing was given: the caravan is owed again.
		if _, _, err := state.book.Move(caravan.ID, empire.StatePaying, empire.StateArrived, nowMs); err != nil {
			log.WithError(err).WithField("caravan", caravan.ID).Error("empire: an unpaid caravan stays marked as being paid")
		}
		return
	}
	if _, _, err := state.book.Move(caravan.ID, empire.StatePaying, empire.StatePaid, nowMs); err != nil {
		log.WithError(err).WithField("caravan", caravan.ID).Error("empire: a paid caravan stays marked as being paid")
	}
	to, _ := state.table.Town(caravan.To)
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(caravan.Division, c.Name, []wire.Frame{
			goldFrame(rt.characterSnapshot(caravan.Division, c)),
			worldBossLine(fmt.Sprintf(empireArrivedLine, to.Name, empireAmount(caravan.Payout))),
		})
	}
	log.WithFields(log.Fields{"caravan": caravan.ID, "owner": caravan.Owner, "payout": caravan.Payout}).Info("empire: a caravan arrived and was paid")
}
