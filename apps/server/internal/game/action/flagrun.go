/*
===========================================================================

flagrun.go - Capture the Flag on a field: one flag, two bases

Port-only, not native. A mode of the lobby
(battleground.go) whose game is FLAGRUN. It replaces the flag war of the
original arena (flagwar.go), which stays in the code for the shard that
wants its daily clock. It is a team match like Team Deathmatch and runs
on the same book (teammatch.go) and on a field of its own like a Conquest
(conquest.go): random teams, the respawn, the bans, the statistics, the
rewards and the way home are those files'. What is this game's own:

  - One flag lies in the middle of the field. A team that stands in its
    small circle alone for five seconds takes it: the first of its
    players in the circle carries it.
  - The carrier brings it to his own base and stands in the base's small
    circle for fifteen seconds, with no opponent in it. Stepping out
    starts the count again, so knocking the carrier out of the circle
    stops a delivery. A delivered flag is one point, and a capture in the
    carrier's statistics.
  - A carrier who dies, or leaves, drops the flag where he stood. It lies
    there until a team takes it again, as from the middle.
  - A second after a delivery the flag is back in the middle.
  - The first team with three flags wins; when the ten minutes end first,
    the team with more wins, and as many is a draw.

The flag's place and the two bases are rows of battlegroundpointdata.txt
(classicmenu/arena.go: FLAG and BASE), as are the teams' starts and the
places their dead come back to (START, RESPAWN).

What the players see. The board carries the flag's circle while it lies,
the two bases, and the carrier (classicmenu.Match.Points, Carrier), which
the client draws as circles of light and as a mark over the carrier's
head. The flag and a pole at each place also stand in the match's world
as objects (flagRunNpcs, the ticker's world NPC pass): they are the
original's own flag war models, shown when the built client holds them.

Open with the owner: whether the carrier is slowed or kept from skills.
Nothing restricts him yet.

===========================================================================
*/

package action

import (
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/simulation"
)

// The game's numbers.
const (
	// flagRunTakeMs is how long a team stands at the flag alone before one
	// of its players carries it.
	flagRunTakeMs int64 = 5 * 1000
	// flagRunDeliverMs is how long the carrier stands in his base before
	// the flag counts.
	flagRunDeliverMs int64 = 15 * 1000
	// flagRunReturnMs is how long after a delivery the flag is back in
	// the middle (owner: one second, to be raised if it is abused).
	flagRunReturnMs int64 = 1000
	// flagRunGoal is how many flags win the match at once.
	flagRunGoal = 3
)

// The names of the game's places on the board, and what the carrier's
// standing in his base is called.
const (
	flagRunFlagName    = "Flag"
	flagRunDeliverVerb = "Delivering to"
	flagRunTakeVerb    = "Taking the"
	flagRunBaseIdle    = "Bring the flag here to score."
	flagRunBaseWait    = "The flag is not here yet."
)

// flagRunBaseNames are the bases' names, by team.
var flagRunBaseNames = [2]string{"Red Base", "Blue Base"}

/*
================
flagRunState

What makes a team match a Capture the Flag: the places, the score, where
the flag is (carried, lying at `at`, or away until returnAtMs), and the
two counts that run at it. serial grows whenever the lying flag is put
somewhere, so its object in the world is a new one there. match.mu guards
it.
================
*/
type flagRunState struct {
	home  classicmenu.ArenaPoint
	bases [2]classicmenu.ArenaPoint
	score [2]int

	carrier    int64
	at         simulation.Spawn
	dropped    bool
	returnAtMs int64
	serial     uint32

	taker         int
	takeMs        int64
	takeContested bool
	inside        [2]int

	deliverMs        int64
	deliverContested bool

	lastMs int64
}

/*
================
newFlagRunState

The flag lies in the middle as the match starts.
================
*/
func newFlagRunState(mode classicmenu.Mode, nowMs int64) *flagRunState {
	state := &flagRunState{taker: conquestNobody, lastMs: nowMs}
	for _, point := range mode.Points {
		switch {
		case point.Kind == classicmenu.PointFlag:
			state.home = point
		case point.Kind == classicmenu.PointBase && point.Team >= 0 && point.Team < len(state.bases):
			state.bases[point.Team] = point
		}
	}
	state.at = flagRunSpawn(state.home)
	return state
}

// flagRunSpawn is a place of the table as a pose.
func flagRunSpawn(point classicmenu.ArenaPoint) simulation.Spawn {
	return simulation.Spawn{RegionID: point.Region, X: point.X, Y: point.Y, Z: point.Z}
}

/*
================
flagRunState.flagCircle

The lying flag's circle: the middle's radius, wherever the flag lies.
================
*/
func (state *flagRunState) flagCircle() conquestPoint {
	place := state.home
	place.Region, place.X, place.Y, place.Z = state.at.RegionID, state.at.X, state.at.Y, state.at.Z
	return conquestPoint{place: place}
}

/*
================
flagWarMatch.flagRunTick

One tick of a Capture the Flag: the flag coming back, the carrier's
delivery or his fall, or a team taking the lying flag. True when a team
has its three flags. match.mu is held; the poses and the life states are
the ones reconciliation read in this same tick.
================
*/
func (m *flagWarMatch) flagRunTick(nowMs int64) bool {
	book := m.tdm
	state := book.flag
	step := min(max(nowMs-state.lastMs, 0), conquestStepCapMs)
	state.lastMs = nowMs
	if state.returnAtMs != 0 {
		if nowMs < state.returnAtMs {
			return false
		}
		state.returnAtMs, state.dropped, state.at = 0, false, flagRunSpawn(state.home)
		state.serial++
		book.dirty = true
	}
	if state.carrier != 0 {
		return m.flagRunCarry(step, nowMs)
	}
	circle := state.flagCircle()
	var inside [2]int
	var first [2]int64
	for _, id := range m.order {
		p := m.participants[id]
		if p == nil || !p.entered || p.dead || !p.hasPose || (p.team != 0 && p.team != 1) || !circle.holds(p.lastSpawn) {
			continue
		}
		if inside[p.team] == 0 {
			first[p.team] = id
		}
		inside[p.team]++
	}
	wasTaker, wasContested := state.taker, state.takeContested
	switch {
	case inside[0] > 0 && inside[1] > 0:
		state.takeContested = true
	case inside[0] == 0 && inside[1] == 0:
		state.takeContested, state.taker, state.takeMs = false, conquestNobody, 0
	default:
		team := 0
		if inside[1] > 0 {
			team = 1
		}
		state.takeContested = false
		if state.taker != team {
			state.taker, state.takeMs = team, 0
		}
		state.takeMs += step
		if state.takeMs >= flagRunTakeMs {
			state.carrier, state.taker, state.takeMs = first[team], conquestNobody, 0
			state.deliverMs, state.deliverContested = 0, false
			state.serial++
			book.feed.did(classicmenu.FeedFlagPickup, m.participants[state.carrier], "")
		}
	}
	if wasTaker != state.taker || wasContested != state.takeContested || state.inside != inside || state.carrier != 0 {
		book.dirty = true
	}
	state.inside = inside
	return false
}

/*
================
flagWarMatch.flagRunCarry

The tick of a carried flag. A carrier who died or left drops it where he
stood. One who stands in his base alone counts toward the delivery; an
opponent in the base holds the count, and stepping out loses it.
================
*/
func (m *flagWarMatch) flagRunCarry(step, nowMs int64) bool {
	book := m.tdm
	state := book.flag
	p := m.participants[state.carrier]
	if p == nil || !p.entered || p.dead || (p.team != 0 && p.team != 1) {
		at := flagRunSpawn(state.home)
		if p != nil && p.hasPose {
			at = p.lastSpawn
		}
		book.feed.did(classicmenu.FeedFlagDrop, p, "")
		state.carrier, state.at, state.dropped = 0, at, true
		state.deliverMs, state.deliverContested = 0, false
		state.taker, state.takeMs, state.takeContested = conquestNobody, 0, false
		state.serial++
		book.dirty = true
		return false
	}
	base := conquestPoint{place: state.bases[p.team]}
	if !p.hasPose || !base.holds(p.lastSpawn) {
		if state.deliverMs != 0 || state.deliverContested {
			book.dirty = true
		}
		state.deliverMs, state.deliverContested = 0, false
		return false
	}
	opposed := false
	for _, id := range m.order {
		other := m.participants[id]
		if other != nil && other.entered && !other.dead && other.hasPose && other.team == 1-p.team && base.holds(other.lastSpawn) {
			opposed = true
		}
	}
	if opposed != state.deliverContested || state.deliverMs == 0 {
		book.dirty = true
	}
	state.deliverContested = opposed
	if opposed {
		return false
	}
	state.deliverMs += step
	if state.deliverMs < flagRunDeliverMs {
		return false
	}
	state.score[p.team]++
	if player := book.players[state.carrier]; player != nil {
		player.row.Captures++
	}
	book.notePvpRankBonus(p.registrant.Name, pvprank.GainFlag)
	book.feed.did(classicmenu.FeedFlagCapture, p, "")
	state.carrier, state.deliverMs, state.returnAtMs = 0, 0, nowMs+flagRunReturnMs
	state.serial++
	book.dirty = true
	return state.score[p.team] >= flagRunGoal
}

/*
================
flagWarMatch.flagRunBoard

The game on the board as one participant reads it: the lying flag's
circle, the two bases, and the carrier. A base carries the delivery's
count while its team's carrier stands in it.
================
*/
func (m *flagWarMatch) flagRunBoard(p *flagWarParticipant) ([]classicmenu.MatchPoint, *classicmenu.MatchCarrier) {
	state := m.tdm.flag
	here := func(circle conquestPoint) bool {
		return p != nil && p.entered && !p.dead && p.hasPose && circle.holds(p.lastSpawn)
	}
	var points []classicmenu.MatchPoint
	var carrier *classicmenu.MatchCarrier
	var carrying *flagWarParticipant
	if state.carrier != 0 {
		if carrying = m.participants[state.carrier]; carrying != nil {
			carrier = &classicmenu.MatchCarrier{
				Name: carrying.registrant.Name, Gid: carrying.registrant.Gid, Team: carrying.team, Self: carrying == p,
			}
		}
	} else if state.returnAtMs == 0 {
		circle := state.flagCircle()
		points = append(points, classicmenu.MatchPoint{
			Name: flagRunFlagName, Region: circle.place.Region, X: circle.place.X, Y: circle.place.Y, Z: circle.place.Z,
			Radius: circle.place.Radius, Owner: conquestNobody, Taker: state.taker, ProgressMs: state.takeMs, NeedMs: flagRunTakeMs,
			Contested: state.takeContested, Inside: here(circle), Verb: flagRunTakeVerb, Flag: true,
		})
	}
	for team, place := range state.bases {
		base := conquestPoint{place: place}
		point := classicmenu.MatchPoint{
			Name: flagRunBaseNames[team], Region: place.Region, X: place.X, Y: place.Y, Z: place.Z, Radius: place.Radius,
			Owner: team, Taker: conquestNobody, NeedMs: flagRunDeliverMs, Inside: here(base), Verb: flagRunDeliverVerb, Idle: flagRunBaseWait,
		}
		if carrying != nil && carrying.team == team {
			point.Idle = flagRunBaseIdle
			if carrying.hasPose && base.holds(carrying.lastSpawn) {
				point.Taker, point.ProgressMs, point.Contested = team, state.deliverMs, state.deliverContested
			}
		}
		points = append(points, point)
	}
	return points, carrier
}

/*
================
Runtime.flagRunNpcs

The objects of a running Capture the Flag in one world, for the ticker's
world NPC pass (simulation.Ticker.WorldNpcs): a pole at each base and in
the middle, and the flag where it lies. The flag is a new object
wherever it is put (its id follows the state's serial), so every viewer
drops the old one and meets the new one. Nothing stands in any other
world, or while no reference for the models is installed.
================
*/
func (rt *Runtime) flagRunNpcs(world uint32) []simulation.NpcDef {
	rt.flagWarLive.mu.Lock()
	matches := make([]*flagWarMatch, 0, len(rt.flagWarLive.byDivision))
	for _, match := range rt.flagWarLive.byDivision {
		matches = append(matches, match)
	}
	rt.flagWarLive.mu.Unlock()
	var out []simulation.NpcDef
	for _, match := range matches {
		match.mu.Lock()
		if match.tdm == nil || match.tdm.flag == nil || uint32(match.lease.ID) != world || match.closeMs != 0 {
			match.mu.Unlock()
			continue
		}
		state := match.tdm.flag
		stand := func(slot uint32, codename string, at simulation.Spawn) {
			ref, known := rt.flagWarReference(codename)
			if !known {
				return
			}
			out = append(out, simulation.NpcDef{
				ObjectID: flagRunObjectGIDBase + slot, RefObjID: ref, Codename: codename,
				Name: rt.flagWarRefName(codename, codename), AuthoredSpawn: true, Spawn: at,
			})
		}
		stand(flagRunSlotHome, flagWarPoleCodenames[0][0], flagRunSpawn(state.home))
		stand(flagRunSlotBase0, flagWarPoleCodenames[1][0], flagRunSpawn(state.bases[0]))
		stand(flagRunSlotBase1, flagWarPoleCodenames[2][0], flagRunSpawn(state.bases[1]))
		if state.carrier == 0 && state.returnAtMs == 0 {
			stand(flagRunSlotFlag+state.serial%flagRunFlagSpan, flagWarCodenameFlagNPC, state.at)
		}
		match.mu.Unlock()
	}
	return out
}

// The ids of the game's objects: after the flag war's own slots, and a
// span of ids the lying flag walks through as it is put down again.
const (
	flagRunObjectGIDBase uint32 = uint32(flagWarObjectGIDBase) + 64
	flagRunSlotHome      uint32 = 0
	flagRunSlotBase0     uint32 = 1
	flagRunSlotBase1     uint32 = 2
	flagRunSlotFlag      uint32 = 16
	flagRunFlagSpan      uint32 = 4096
)

/*
================
Runtime.WorldNpcs

Every runtime object standing in one world: the quest gates and the
objects of a Capture the Flag.
================
*/
func (rt *Runtime) WorldNpcs(world uint32) []simulation.NpcDef {
	return append(rt.QuestGateNpcs(world), rt.flagRunNpcs(world)...)
}
