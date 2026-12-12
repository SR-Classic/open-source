/*
===========================================================================

conquest.go - Conquest: two teams hold capture points for their score

Port-only, not native. A mode of the lobby
(battleground.go) whose game is CONQUEST. It is a team match like Team
Deathmatch and runs on the same book (teammatch.go): random teams, the
party rules, the revive after fifteen seconds at the team's start, the
bans, the statistics, the rewards and the way home are that file's. What
is Conquest's own:

  - The field. A Conquest mode is played on a field of the open map, in a
    world layer of its own (instance.BattlegroundFieldWorld), so nobody
    walks in from outside. Its two starts and its capture points are rows
    of battlegroundpointdata.txt (classicmenu/arena.go); nothing of the
    field is written here.
  - Capturing. A player stands in a point when he is inside its radius,
    alive. A team that stands in a point alone for ten seconds owns it;
    the count starts again when the team steps out or the other team has
    been there alone. While both teams stand in it the point is contested
    and the count waits. A point that is owned stays owned until the
    other team takes it. Every player of the team who stands in the
    point at that moment has a capture in the statistics. Every player of the team who stands in the
    point at that moment has a capture in the statistics.
  - The score. Every owned point gives its team one point a second. The
    first team at five hundred wins; when the ten minutes end first, the
    higher score wins and an equal score is a draw. Kills are counted for
    the statistics only.

The board tells each player the state of every point, so the client can
draw the circles and the count (classicmenu.MatchPoint); while a Conquest
runs the board goes out every second.

The field's start points may lie on the top of a wall, which the movement
authority admits only in the regions of SRO_SEALED_DECK_REGIONS
(movement/sealeddeck.go): the operator lists the field's regions there.

===========================================================================
*/

package action

import (
	"math"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// Conquest's numbers.
const (
	// conquestCaptureMs is how long a team stands in a point alone before
	// it owns it.
	conquestCaptureMs int64 = 10 * 1000
	// conquestScoreMs is how often an owned point gives its team a point.
	conquestScoreMs int64 = 1000
	// conquestGoal is the score that ends the match at once.
	conquestGoal = 500
	// conquestBoardMs is the time between two boards of a running Conquest.
	conquestBoardMs int64 = 1000
	// conquestStepCapMs bounds the time one tick may account for, so a
	// stalled tick neither captures a point nor pays a score in one leap.
	conquestStepCapMs int64 = 2000
	// conquestHeightReach is how far above or below a point a player still
	// stands in it: the field has ground under its walls.
	conquestHeightReach = 150.0
	// conquestPlayerCap is the field world's resident limit.
	conquestPlayerCap = 32
	// regionSpanUnits is the side of a region, in world units.
	regionSpanUnits = 1920.0
)

// conquestNobody is the owner of a point no team holds, and the taker of
// a point nobody is capturing.
const conquestNobody = -1

/*
================
teamArena

Where a team match is played when it is not the flag war's own arena: the
world definition its layer is opened from, the two starts, and how many
players the layer takes.
================
*/
type teamArena struct {
	definition instance.DefinitionID
	spawns     [2]simulation.Spawn
	// respawns is where each team's dead come back: the starts, unless
	// the table names another place.
	respawns  [2]simulation.Spawn
	playerCap int
}

/*
================
conquestPoint

One capture point of a running match: its place, who owns it, who is
taking it and for how long, and who stands in it at this tick.
================
*/
type conquestPoint struct {
	place      classicmenu.ArenaPoint
	owner      int
	taker      int
	progressMs int64
	contested  bool
	inside     [2]int
}

/*
================
conquestState

What makes a team match a Conquest: its points, the two scores, and the
clock its tick accounts with. match.mu guards it.
================
*/
type conquestState struct {
	points  []conquestPoint
	score   [2]int
	carryMs [2]int64
	lastMs  int64
}

/*
================
conquestArena

The field of a Conquest mode, from its rows of the point table.
================
*/
func conquestArena(mode classicmenu.Mode) *teamArena {
	arena := &teamArena{definition: instance.BattlegroundFieldWorld, playerCap: conquestPlayerCap}
	var named [2]bool
	for _, point := range mode.Points {
		if point.Team < 0 || point.Team >= len(arena.spawns) {
			continue
		}
		at := simulation.Spawn{RegionID: point.Region, X: point.X, Y: point.Y, Z: point.Z}
		switch point.Kind {
		case classicmenu.PointStart:
			arena.spawns[point.Team] = at
		case classicmenu.PointRespawn:
			arena.respawns[point.Team], named[point.Team] = at, true
		}
	}
	for team := range arena.respawns {
		if !named[team] {
			arena.respawns[team] = arena.spawns[team]
		}
	}
	return arena
}

/*
================
newConquestState

The points of a mode as a match starts: a point of the table that names a
team is that team's from the first second.
================
*/
func newConquestState(mode classicmenu.Mode, nowMs int64) *conquestState {
	state := &conquestState{lastMs: nowMs}
	for _, point := range mode.Points {
		if point.Kind == classicmenu.PointCapture {
			state.points = append(state.points, conquestPoint{place: point, owner: point.Team, taker: conquestNobody})
		}
	}
	return state
}

/*
================
globalXZ

A position on the open map as one pair of numbers across the regions: a
region id carries its column in the low byte and its row in the high one.
================
*/
func globalXZ(region uint16, x, z float64) (float64, float64) {
	return float64(region&0xFF)*regionSpanUnits + x, float64(region>>8)*regionSpanUnits + z
}

/*
================
conquestPoint.holds

Whether a player at the pose stands in the point.
================
*/
func (point *conquestPoint) holds(pose simulation.Spawn) bool {
	px, pz := globalXZ(point.place.Region, point.place.X, point.place.Z)
	x, z := globalXZ(pose.RegionID, pose.X, pose.Z)
	return math.Hypot(x-px, z-pz) <= float64(point.place.Radius) && math.Abs(pose.Y-point.place.Y) <= conquestHeightReach
}

/*
================
flagWarMatch.conquestTick

One tick of a Conquest: who stands where, the capture counts, the score.
True when the goal is reached. match.mu is held; the poses and the life
states are the ones reconciliation read in this same tick.
================
*/
func (m *flagWarMatch) conquestTick(nowMs int64) bool {
	book := m.tdm
	state := book.conquest
	step := min(max(nowMs-state.lastMs, 0), conquestStepCapMs)
	state.lastMs = nowMs
	for index := range state.points {
		point := &state.points[index]
		point.inside = [2]int{}
		for _, id := range m.order {
			p := m.participants[id]
			if p == nil || !p.entered || p.dead || !p.hasPose || (p.team != 0 && p.team != 1) {
				continue
			}
			if point.holds(p.lastSpawn) {
				point.inside[p.team]++
			}
		}
		before := *point
		switch {
		case point.inside[0] > 0 && point.inside[1] > 0:
			point.contested = true
		case point.inside[0] == 0 && point.inside[1] == 0:
			point.contested, point.taker, point.progressMs = false, conquestNobody, 0
		default:
			team := 0
			if point.inside[1] > 0 {
				team = 1
			}
			point.contested = false
			if point.owner == team {
				point.taker, point.progressMs = conquestNobody, 0
				break
			}
			if point.taker != team {
				point.taker, point.progressMs = team, 0
			}
			point.progressMs += step
			if point.progressMs >= conquestCaptureMs {
				point.owner, point.taker, point.progressMs = team, conquestNobody, 0
				m.conquestCredit(point, team)
			}
		}
		if before.owner != point.owner || before.taker != point.taker || before.contested != point.contested || before.inside != point.inside {
			book.dirty = true
		}
	}
	for _, point := range state.points {
		if point.owner == 0 || point.owner == 1 {
			state.carryMs[point.owner] += step
		}
	}
	for team := range state.score {
		state.score[team] += int(state.carryMs[team] / conquestScoreMs)
		state.carryMs[team] %= conquestScoreMs
	}
	return state.score[0] >= conquestGoal || state.score[1] >= conquestGoal
}

/*
================
flagWarMatch.conquestCredit

A point was taken: every living player of the team who stands in it has
helped, and his row counts it.
================
*/
func (m *flagWarMatch) conquestCredit(point *conquestPoint, team int) {
	told := false
	for _, id := range m.order {
		p, player := m.participants[id], m.tdm.players[id]
		if p == nil || player == nil || !p.entered || p.dead || !p.hasPose || p.team != team || !point.holds(p.lastSpawn) {
			continue
		}
		player.row.Captures++
		m.tdm.notePvpRankBonus(p.registrant.Name, pvprank.GainPoint)
		// The feed names one conqueror: the first of the team in the point.
		if !told {
			m.tdm.feed.did(classicmenu.FeedPoint, p, point.place.Name)
			told = true
		}
	}
}

/*
================
flagWarMatch.conquestBoard

The points as one participant reads them: Inside says whether he himself
stands in the point.
================
*/
func (m *flagWarMatch) conquestBoard(p *flagWarParticipant) []classicmenu.MatchPoint {
	state := m.tdm.conquest
	points := make([]classicmenu.MatchPoint, 0, len(state.points))
	for index := range state.points {
		point := &state.points[index]
		points = append(points, classicmenu.MatchPoint{
			Name: point.place.Name, Region: point.place.Region, X: point.place.X, Y: point.place.Y, Z: point.place.Z,
			Radius: point.place.Radius, Owner: point.owner, Taker: point.taker,
			ProgressMs: point.progressMs, NeedMs: conquestCaptureMs, Contested: point.contested,
			Inside: p != nil && p.entered && !p.dead && p.hasPose && point.holds(p.lastSpawn),
		})
	}
	return points
}

/*
================
teamMatchBook.score

What the board shows as the two teams' score, and what decides the match:
the points of a Conquest, the rounds of a Tag Team, else the kills.
================
*/
func (book *teamMatchBook) score() [2]int {
	if book.conquest != nil {
		return book.conquest.score
	}
	if book.tag != nil {
		return book.tag.wins
	}
	if book.flag != nil {
		return book.flag.score
	}
	return book.kills
}

/*
================
teamMatchBook.reviveMs

How long a dead player lies before he is revived at his team's start, by
his mode's row; 0 is no respawn.
================
*/
func (book *teamMatchBook) reviveMs() int64 {
	return int64(book.mode.RespawnSeconds) * 1000
}

/*
================
teamMatchBook.boardMs

The longest time between two boards.
================
*/
func (book *teamMatchBook) boardMs() int64 {
	if book.conquest != nil || book.flag != nil {
		return conquestBoardMs
	}
	return teamMatchBoardMs
}

/*
================
flagWarMatch.teamSpawn

Where a team stands at the start: the field's start of a match that has
one, else the flag war arena's.
================
*/
func (m *flagWarMatch) teamSpawn(team int) simulation.Spawn {
	if m.arena != nil {
		return m.arena.spawns[team]
	}
	return flagWarTeamSpawns[team]
}

/*
================
flagWarMatch.teamRespawn

Where a team's dead come back: the field's respawn point, which is its
start unless the table names another place.
================
*/
func (m *flagWarMatch) teamRespawn(team int) simulation.Spawn {
	if m.arena != nil {
		return m.arena.respawns[team]
	}
	return flagWarTeamSpawns[team]
}
