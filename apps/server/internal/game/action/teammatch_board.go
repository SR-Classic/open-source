/*
===========================================================================

teammatch_board.go - the board of a team match: what each player is sent

Port-only, not native (teammatch.go has the rules). The match keeps its
state in the book; this file turns it into the board one player reads
(classicmenu.Match, 0x3FE4): his own team, the score, the clock, the rows
of the statistics, and whatever the match's game adds (a Conquest's
points, a Capture the Flag's flag and carrier, a Tag Team's round). It
also holds the row a player starts with and the plain line told to one
player.

===========================================================================
*/

package action

import (
	"strings"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
teamMatchRow

A player's row as the match starts: name, race and the two masteries he
trained most. The caller holds the character's read door.
================
*/
func teamMatchRow(c *enterworld.Character, team int) classicmenu.MatchRow {
	row := classicmenu.MatchRow{Name: c.Name, Team: team, Race: teamMatchRaceCH}
	if strings.HasPrefix(strings.ToUpper(c.ModelCodename), "CHAR_EU_") {
		row.Race = teamMatchRaceEU
	}
	row.Masteries[0], row.Masteries[1] = domain.TopMasteries(c.Masteries)
	return row
}

/*
================
Runtime.teamMatchGuildName

The name of a guild, "" for none. Called with no door held: the guild
store takes its own lock (petai.go reads it the same way).
================
*/
func (rt *Runtime) teamMatchGuildName(division string, guildID int64) string {
	if guildID == 0 {
		return ""
	}
	store := rt.deps.GuildAuthority()
	if store == nil {
		return ""
	}
	guild, found := store.GuildRecord(division, guildID)
	if !found {
		return ""
	}
	return guild.Name
}

/*
================
Runtime.teamMatchTell

One line to one player, as a banner.
================
*/
func (rt *Runtime) teamMatchTell(division, name, text string) {
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, name, []wire.Frame{sookBanner(text)})
	}
}

/*
================
flagWarMatch.teamMatchBoard

The board as one participant reads it. match.mu is held.
================
*/
func (m *flagWarMatch) teamMatchBoard(p *flagWarParticipant, nowMs int64) classicmenu.Match {
	book := m.tdm
	board := classicmenu.Match{
		Title: book.mode.Title, Team: p.team, Score: book.score(), RemainingMs: m.endsMs - nowMs,
		Rows: make([]classicmenu.MatchRow, 0, len(m.order)),
	}
	if book.conquest != nil {
		board.Goal, board.Points = conquestGoal, m.conquestBoard(p)
	}
	if book.flag != nil && m.closeMs == 0 {
		board.Goal = flagRunGoal
		board.Points, board.Carrier = m.flagRunBoard(p)
	}
	if player := book.players[p.registrant.CharacterID]; player != nil && player.deadSinceMs != 0 && m.closeMs == 0 && book.reviveMs() > 0 {
		board.RespawnMs = max(1, player.deadSinceMs+book.reviveMs()-nowMs)
	}
	if state := book.tag; state != nil {
		board.Round, board.Rounds = state.round, tagTeamRounds
		board.RemainingMs = state.phaseEndsMs - nowMs
		switch state.phase {
		case tagTeamPause:
			// The clock shows the round that is about to begin.
			board.PauseMs = max(1, state.phaseEndsMs-nowMs)
			board.RemainingMs += tagTeamRoundMs
		case tagTeamVerdict:
			board.RemainingMs, board.Notice = 0, state.verdict
		}
		board.Down = state.phase != tagTeamPause && p.dead && m.closeMs == 0
	}
	if m.closeMs != 0 {
		board.RemainingMs = 0
		switch {
		case book.cancelled:
			board.Result = classicmenu.MatchCancelled
		case m.winner < 0:
			board.Result = classicmenu.MatchDraw
		case m.winner == p.team:
			board.Result = classicmenu.MatchWin
		default:
			board.Result = classicmenu.MatchLose
		}
	}
	for _, id := range m.order {
		player, participant := book.players[id], m.participants[id]
		if player == nil || participant == nil {
			continue
		}
		row := player.row
		row.Left = !participant.entered
		board.Rows = append(board.Rows, row)
	}
	return board
}

/*
================
flagWarMatch.teamMatchBoards

The board to every participant who is still inside. match.mu is held.
================
*/
func (m *flagWarMatch) teamMatchBoards(nowMs int64) []simulation.DivisionFrames {
	m.tdm.dirty = false
	m.tdm.lastBoardMs = nowMs
	out := make([]simulation.DivisionFrames, 0, len(m.order))
	for _, id := range m.order {
		p := m.participants[id]
		if p == nil || !p.entered {
			continue
		}
		out = append(out, flagWarParticipantFrames(p, classicmenu.OpMatch, classicmenu.EncodeMatch(m.teamMatchBoard(p, nowMs))))
	}
	return out
}

/*
================
Runtime.teamMatchSceneFrames

What a participant's client is sent behind a scene reset (the camp
rebirth): the board, which carries the score and the clock. match.mu is
held.
================
*/
func (rt *Runtime) teamMatchSceneFrames(match *flagWarMatch, p *flagWarParticipant, nowMs int64) []wire.Frame {
	if p == nil || !p.entered {
		return nil
	}
	return []wire.Frame{{Opcode: classicmenu.OpMatch, Payload: classicmenu.EncodeMatch(match.teamMatchBoard(p, nowMs))}}
}
