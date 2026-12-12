/*
===========================================================================

tagteam.go - Tag Team: two against two, best of three rounds

Port-only, not native. A mode of the lobby
(battleground.go) whose game is TAGTEAM. It is a team match like Team
Deathmatch and runs on the same book (teammatch.go) and on a field of its
own like a Conquest (conquest.go): random teams, the bans, the statistics,
the rewards and the way home are those files'. What is Tag Team's own:

  - Rounds. A match is at most three rounds; the first team with two
    rounds wins it. A round lasts three minutes at most.
  - No way back into a round. A dead player lies until the round is over:
    his mode's row gives no respawn and lets no team mate resurrect him
    (classicmenu.Mode.RespawnSeconds, MateRevive), and his own revive is
    refused while the round runs (teamMatchBarsRebirth).
  - The end of a round. A team with no player alive loses the round; when
    both have none, or the three minutes end with as many alive on each
    side, nobody takes it. When the time ends otherwise, the side with
    more alive takes it.
  - A decided round stands for three seconds: the players see the last
    opponent fall and read who took the round before anything moves.
  - Between the rounds everyone is put back on his team's start, alive,
    with full health and mana and without anything of the fight on him,
    and nobody can be attacked until the next round begins. The match
    starts with the same pause, so nobody is struck while his arena loads.

The board carries the round and the pause, so the client can say which
round runs and count down to the next (classicmenu.Match.Round, PauseMs).

===========================================================================
*/

package action

import (
	"fmt"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/simulation"
)

// Tag Team's numbers.
const (
	// tagTeamRounds is the most rounds a match has, tagTeamWins how many
	// of them win it.
	tagTeamRounds = 3
	tagTeamWins   = 2
	// tagTeamRoundMs is the longest a round lasts.
	tagTeamRoundMs int64 = 3 * 60 * 1000
	// tagTeamPauseMs is the pause before every round, the first included:
	// the players are put on their starts and their arena loads.
	tagTeamPauseMs int64 = 8 * 1000
	// tagTeamVerdictMs is how long a decided round stands before anything
	// moves (owner: the last opponent falls, the players read who took the
	// round, and only then comes the way back to the starts).
	tagTeamVerdictMs int64 = 3 * 1000
)

// The lines of a decided round.
const (
	tagTeamRoundWon  = "Team %s won this round"
	tagTeamRoundDraw = "Nobody won this round"
)

// tagTeamPhase is where a Tag Team stands.
type tagTeamPhase int

const (
	// tagTeamPause is the time before a round: the players stand on their
	// starts and nobody can be attacked.
	tagTeamPause tagTeamPhase = iota
	// tagTeamFight is the round itself.
	tagTeamFight
	// tagTeamVerdict is the decided round standing for a moment.
	tagTeamVerdict
)

/*
================
tagTeamState

What makes a team match a Tag Team: the round that runs or comes next,
the rounds each team has taken, the phase and when it ends, and the line
of the round that was just decided. announce is that line while it has
not gone out to the chat yet. match.mu guards it.
================
*/
type tagTeamState struct {
	round       int
	wins        [2]int
	phase       tagTeamPhase
	phaseEndsMs int64
	verdict     string
	announce    string
}

/*
================
newTagTeamState

A match begins in the pause before its first round.
================
*/
func newTagTeamState(nowMs int64) *tagTeamState {
	return &tagTeamState{round: 1, phase: tagTeamPause, phaseEndsMs: nowMs + tagTeamPauseMs}
}

/*
================
tagTeamState.decided

Whether the rounds played decide the match: a team has its two rounds,
or the last round is over.
================
*/
func (state *tagTeamState) decided() bool {
	return state.wins[0] == tagTeamWins || state.wins[1] == tagTeamWins || state.round == tagTeamRounds
}

/*
================
flagWarMatch.tagTeamTick

One tick of a Tag Team: the pause running out, the round being decided,
or the decided round having stood its moment. True when the match is
over. match.mu is held; the life states are the ones reconciliation read
in this same tick.
================
*/
func (m *flagWarMatch) tagTeamTick(nowMs int64) bool {
	book := m.tdm
	state := book.tag
	switch state.phase {
	case tagTeamPause:
		if nowMs >= state.phaseEndsMs {
			state.phase, state.phaseEndsMs = tagTeamFight, nowMs+tagTeamRoundMs
			book.dirty = true
		}
		return false
	case tagTeamVerdict:
		if nowMs < state.phaseEndsMs {
			return false
		}
		if state.decided() {
			return true
		}
		state.round++
		state.phase, state.phaseEndsMs, state.verdict = tagTeamPause, nowMs+tagTeamPauseMs, ""
		book.dirty = true
		for _, id := range m.order {
			p, player := m.participants[id], book.players[id]
			if p == nil || player == nil || !p.entered {
				continue
			}
			// Nobody is attacked before the next round begins, and the
			// death of the last round is settled.
			player.shieldUntilMs, player.deadSinceMs = state.phaseEndsMs, 0
			book.resets = append(book.resets, p.registrant.Name)
		}
		return false
	}
	var alive [2]int
	for _, id := range m.order {
		if p := m.participants[id]; p != nil && p.entered && !p.dead && (p.team == 0 || p.team == 1) {
			alive[p.team]++
		}
	}
	out := alive[0] == 0 || alive[1] == 0
	if !out && nowMs < state.phaseEndsMs {
		return false
	}
	// More alive takes the round; as many on each side is nobody's.
	state.verdict = tagTeamRoundDraw
	switch {
	case alive[0] > alive[1]:
		state.wins[0]++
		state.verdict = fmt.Sprintf(tagTeamRoundWon, teamMatchTeamNames[0])
	case alive[1] > alive[0]:
		state.wins[1]++
		state.verdict = fmt.Sprintf(tagTeamRoundWon, teamMatchTeamNames[1])
	}
	state.announce = state.verdict
	state.phase, state.phaseEndsMs = tagTeamVerdict, nowMs+tagTeamVerdictMs
	book.dirty = true
	// The round is over: nobody strikes the survivors while it stands.
	for _, id := range m.order {
		if player := book.players[id]; player != nil {
			player.shieldUntilMs = state.phaseEndsMs
		}
	}
	return false
}

/*
================
flagWarMatch.tagTeamAnnounce

The line of a round that was just decided, once, to every player inside,
for the chat. match.mu is held.
================
*/
func (m *flagWarMatch) tagTeamAnnounce() []simulation.DivisionFrames {
	state := m.tdm.tag
	if state == nil || state.announce == "" {
		return nil
	}
	banner := sookBanner(m.tdm.mode.Title + ": " + state.announce + ".")
	state.announce = ""
	out := make([]simulation.DivisionFrames, 0, len(m.order))
	for _, id := range m.order {
		if p := m.participants[id]; p != nil && p.entered {
			out = append(out, flagWarParticipantFrames(p, banner.Opcode, banner.Payload))
		}
	}
	return out
}

/*
================
tagTeamState.shieldUntil

Until when a player who is seen alive again may not be attacked: the end
of the phase that runs, and not at all inside a round.
================
*/
func (state *tagTeamState) shieldUntil(nowMs int64) int64 {
	if state.phase == tagTeamFight {
		return nowMs
	}
	return state.phaseEndsMs
}

/*
================
Runtime.tagTeamCarryOut

Puts the players of a finished round back on their starts for the next:
nothing of the fight stays on them and the dead are revived at their
start (teamMatchLeaveClean), and who lived is moved there with full
health and mana. Called by the match tick with no lane held.
================
*/
func (rt *Runtime) tagTeamCarryOut(match *flagWarMatch, names []string) {
	for _, name := range names {
		unlock := rt.lockDivision(match.division)
		c := rt.findCharacter(match.division, name)
		alive := c != nil && enterworld.CharacterAlive(c)
		unlock()
		if c == nil {
			continue
		}
		match.mu.Lock()
		p := match.participants[c.ID]
		lease := match.lease
		entered := p != nil && p.entered && (p.team == 0 || p.team == 1)
		team := 0
		if entered {
			team = p.team
		}
		match.mu.Unlock()
		if !entered {
			continue
		}
		rt.teamMatchLeaveClean(match.division, name)
		if !alive {
			continue
		}
		start := travelPoint{spawn: match.teamSpawn(team), world: lease.ID}
		unlock = rt.lockDivision(match.division)
		if c = rt.findCharacter(match.division, name); c != nil {
			rt.relocateCharacter(match.division, c, "tag-team-round", func() (travelPoint, bool) {
				hp, mp, _, _ := rt.playerKeeperVitals(match.division, c)
				c.CurrentHP, c.CurrentMP = &hp, &mp
				return start, true
			})
		}
		unlock()
	}
}
