/*
===========================================================================

teammatch.go - Team Deathmatch: two random teams, ten minutes, most kills

Port-only, not native. A mode of the lobby
(battleground.go) whose game is TDM. It runs in the flag war arena and on
the flag war's match book (flagwar_match.go), because everything a team
fight needs is already owned there and was seen working in the game: the
arena world and its transfers, the team byte that makes the two sides
enemies on the client, the hostility and death seams, the camp rebirth,
the reconciliation of players who leave. A match with a teamMatchBook is
a deathmatch: it has no poles, no flag, no doors and no monsters, and its
tick counts kills instead of running channels.

The rules:

  - The teams are random over everyone who signed up. A player who is in
    a party leaves it right before the teleport; inside, a party forms
    only among players of one team (TeamMatchSplitsParty).
  - The match lasts ten minutes and has no kill limit. The team with more
    kills wins; equal kills is a draw. Every player reads WIN, LOSE or
    DRAW at the end.
  - Nobody joins a running match. A player who leaves is out; his row
    stays on the board, marked.
  - When a team has nobody left inside (its players went offline, left or
    never arrived), the match is cancelled at once: whoever is still
    there goes home and reads CANCELLED, nobody wins, and the mode's
    cooldown starts, so nobody waits out the clock alone.
  - A dead player may be raised by a team mate's skill, where his mode
    allows it. After his mode's wait (fifteen seconds unless its row says
    otherwise) the match revives him at his team's respawn point; his
    board counts the seconds down. He cannot revive himself before:
    pressing the revive button does nothing while the match runs (no quick respawn).
  - When the clock ends everyone is taken back to town at once, and the
    final board follows him there: the client shows it a little longer.
    Nothing of the fight follows him: his abnormal states (a burn, a
    poison) and aggressor marks are cleared first, and one who lies dead is revived in town
    (teamMatchLeaveClean). Buffs and the shard's own marks are not
    abnormal states and stay.
  - A revived player may attack again after three seconds, and nobody
    may attack him for eight (owner: whoever camps a spawn is at a
    disadvantage). The native revive grace (spawnprotection.go) keeps
    him from attacking; it is cut to the three seconds, and the match
    keeps his shield (teamMatchShields).
  - Every death is a point for the other team, whoever or whatever
    dealt the last blow (a pet, a burn's tick). The kill itself goes to
    the opponent who struck the blow, else to the one who hit the victim
    last. A death the strike lane does not see at all is found by the
    tick.
  - A hit on an opponent makes nobody an aggressor (the purple name),
    and no such mark leaves the arena.
  - Berserk cannot be used (pvpZoneBarsBerserk), and no free-battle cape
    goes on inside (teamMatchBarsCape). A player who wears one cannot
    sign up, and putting one on while signed up cancels the sign-up
    (classicMenuModeRefusal, which the lobby asks again twice a second).
  - A death has no price (the flag war's event-world death, pkdeath.go),
    and no scroll leads out (pvpZoneBarsScrolls).
  - Nobody is pestered inside: a player in a match
    neither sends nor receives an exchange request, a friend request, a
    guild invitation or an academy invitation (TeamMatchQuiet; the
    requests of the other lanes are wired in wiring_owncontent.go).
  - No resurrection scroll revives inside (resurrectionscroll.go), no
    stall is opened, no grab pet is used, Pandora's Box and the party
    summon scroll do nothing, and no union or guild-war request reaches a
    player inside. A grab pet that is out is put away
    before the teleport (teamMatchPackGrabPet). A team mate's resurrection skill
    stays allowed.
  - A connection that drops and resumes changes nothing: the player
    stands where he stood and can be killed. A NEW entry of the character
    (a reloaded page, a login from elsewhere) takes him out of the match
    and puts him in town, alive, and he is rewarded nothing
    (teamMatchLoginHomeLocked).
  - No riding horse or other vehicle is summoned inside
    (teamMatchBarsVehicle), and a mounted player cannot sign up
    (classicMenuModeRefusal).
  - An assist is a hit on the victim in the ten seconds before a team
    mate's kill.

The board (classicmenu.Match) goes to every player inside whenever a
kill changes it and every ten seconds, so the clock the client draws is
corrected: the client shows the score and the time and opens the
statistics from it, and asks the server for nothing.

The rewards are chests (battleground_chest.go): the mode's row names one
for everyone who stays to the end and one more for the winners.

Not built yet: more than the arena world's sixteen players.

Lock order as in flagwar_match.go: the division lane, then match.mu.

===========================================================================
*/

package action

import (
	"fmt"
	"math/rand/v2"
	"sort"

	log "github.com/sirupsen/logrus"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// The match's clocks and bounds.
const (
	// teamMatchDurationMs is the length of a match (owner: ten minutes).
	teamMatchDurationMs int64 = 10 * 60 * 1000
	// teamMatchReviveMs is how long a dead player lies before he is
	// revived at his camp (owner: fifteen seconds).
	teamMatchReviveMs int64 = 15 * 1000
	// teamMatchAttackAfterMs is how long after his revive a player cannot
	// attack, and teamMatchShieldMs how long nobody can attack him (owner:
	// three and eight seconds). Change the two numbers to change the rule.
	teamMatchAttackAfterMs int64 = 3 * 1000
	teamMatchShieldMs      int64 = 8 * 1000
	// teamMatchAssistWindowMs is how long a hit counts toward an assist.
	teamMatchAssistWindowMs int64 = 10 * 1000
	// teamMatchBoardMs is the longest time between two boards, so the
	// client's clock never drifts far.
	teamMatchBoardMs int64 = 10 * 1000
	// teamMatchPlayerCap is the arena world's resident limit (world 29).
	teamMatchPlayerCap = flagWarMinPlayersCeiling
)

// The lines of a match.
const (
	teamMatchTeamRed      = "Red"
	teamMatchTeamBlue     = "Blue"
	teamMatchStartLine    = "%s: you fight for team %s. Ten minutes, the team with more kills wins."
	conquestStartLine     = "%s: you fight for team %s. Capture the points: every point you hold scores, first to 500 wins."
	tagTeamStartLine      = "%s: you fight for team %s. Best of three rounds; a round lasts three minutes at most."
	flagRunStartLine      = "%s: you fight for team %s. Take the flag in the middle and stand in your base with it. Three flags win."
	teamMatchWinLine      = "%s: WIN. Your team won %d to %d."
	teamMatchLoseLine     = "%s: LOSE. Your team lost %d to %d."
	teamMatchDrawLine     = "%s: DRAW, %d to %d."
	teamMatchVoidLine     = "%s was cancelled: the other team left."
	teamMatchNoArena      = "%s did not start: the arena is not available."
	teamMatchNoEntry      = "%s: you could not enter the match."
	teamMatchPartyLine    = "A party forms only inside your own team here."
	teamMatchQuietLine    = "That is not possible during a match."
	teamMatchNoScrollLine = "Resurrection scrolls cannot be used during a match."
	teamMatchMountLine    = "Mounts cannot be used during a match."
	teamMatchRaceCH       = "CH"
	teamMatchRaceEU       = "EU"
)

// teamMatchTeamNames is the name of each side, by team number.
var teamMatchTeamNames = [2]string{teamMatchTeamRed, teamMatchTeamBlue}

/*
================
teamMatchPlayer

One player's row on the board, who hit him when (character id to the
time of the last hit) for the assists of his next death, and since when
he lies dead (0 while he lives).
================
*/
type teamMatchPlayer struct {
	row         classicmenu.MatchRow
	hits        map[int64]int64
	deadSinceMs int64
	// shieldUntilMs is until when nobody may attack him after a revive.
	shieldUntilMs int64
}

/*
================
teamMatchBook

What makes a flag war match a deathmatch: the mode it was started for,
the two teams' kills, the board's rows, and when the board last went out.
match.mu guards it.
================
*/
type teamMatchBook struct {
	mode        classicmenu.Mode
	kills       [2]int
	players     map[int64]*teamMatchPlayer
	dirty       bool
	lastBoardMs int64
	// revives are the players the tick found due for the camp revive;
	// revived are the ones it saw alive again, whose native grace is to
	// be cut; farewell is each player's last frames, sent behind the way
	// home. All are drained by the match tick outside every lane.
	revives  []string
	revived  []string
	farewell map[string][]wire.Frame
	// cancelled marks a match that ended early because a team was empty.
	cancelled bool
	// rewards are the chests each player who stayed to the end is handed
	// once he is home (battleground_chest.go), drained with the farewell.
	rewards map[string][]string
	// conquest makes the match a Conquest (conquest.go); nil is a
	// deathmatch, decided by kills.
	conquest *conquestState
	// tag makes the match a Tag Team (tagteam.go), decided by rounds; and
	// resets are the players its tick wants put back on their starts,
	// drained like the revives.
	tag    *tagTeamState
	resets []string
	// flag makes the match a Capture the Flag on a field (flagrun.go),
	// decided by delivered flags.
	flag *flagRunState
	// reviving names the players the match itself is bringing back at
	// this moment: every other revive of a player inside is refused
	// (teamMatchBarsRebirth).
	reviving map[string]bool
	// rankBonuses are the PvP rank's bonuses this match booked since the
	// last tick handed them over (pvprank_bonus.go).
	rankBonuses []pvpRankBonus
	// achievementNotes are the players' parts in the match, booked at its
	// end for the achievements (port-only, achievements_deeds.go).
	achievementNotes []achievementMatchNote
	// feed is the match's kill feed (killfeed.go, port-only); nil while
	// the shard's switch is off.
	feed *killFeed
}

/*
================
teamMatchDeal

The random order the teams are dealt in.
================
*/
func teamMatchDeal(members []battlegroundMember) {
	rand.Shuffle(len(members), func(i, j int) { members[i], members[j] = members[j], members[i] })
}

/*
================
Runtime.battlegroundStartTeamMatch

Starts a Team Deathmatch with the lobby's players: random teams, the
party each player holds is left, the transfer into the arena, the first
board. A player who is gone or cannot enter (dead, mounted, inside
another world by now) simply does not play. When the arena cannot open
or nobody arrives, everyone reads why and the queue waits again, because
no match is live.
================
*/
func (rt *Runtime) battlegroundStartTeamMatch(division string, mode classicmenu.Mode, members []battlegroundMember, nowMs int64) []simulation.DivisionFrames {
	sort.Slice(members, func(i, j int) bool { return members[i].seq < members[j].seq })
	// A Conquest is played on its own field; a deathmatch in the flag war
	// arena.
	var arena *teamArena
	definition, playerCap := instance.DefinitionID(29), teamMatchPlayerCap // INS_EVENT_RANDOMMATCH, the flag war arena
	if classicmenu.FieldGame(mode.Game) {
		arena = conquestArena(mode)
		definition, playerCap = arena.definition, arena.playerCap
	}
	if len(members) > playerCap {
		members = members[:playerCap]
	}
	deal := rt.teamMatchDeal
	if deal == nil {
		deal = teamMatchDeal
	}
	deal(members)
	failed := []simulation.DivisionFrames{battlegroundNotice(division, fmt.Sprintf(teamMatchNoArena, mode.Title))}
	if rt.Monsters == nil || rt.flagWarMatchFor(division) != nil {
		return failed
	}
	lease, status := rt.OpenInstanceWorld(InstanceOpenRequest{
		Division:   division,
		Definition: definition,
		DeadlineMs: nowMs + teamMatchDurationMs + flagWarDeadlineSlackMs,
	})
	if status != instance.Success {
		return failed
	}
	book := &teamMatchBook{mode: mode, players: make(map[int64]*teamMatchPlayer), dirty: true}
	if rt.KillFeed {
		book.feed = newKillFeed()
	}
	match := &flagWarMatch{
		division:     division,
		lease:        lease,
		startMs:      nowMs,
		endsMs:       nowMs + teamMatchDurationMs,
		participants: make(map[int64]*flagWarParticipant),
		objects:      make(map[uint32]*flagWarArenaObject),
		winner:       -1,
		announced:    true,
		tdm:          book,
		arena:        arena,
	}
	if mode.Game == classicmenu.GameConquest {
		book.conquest = newConquestState(mode, nowMs)
	}
	if mode.Game == classicmenu.GameTagTeam {
		book.tag = newTagTeamState(nowMs)
	}
	if mode.Game == classicmenu.GameFlagRun {
		book.flag = newFlagRunState(mode, nowMs)
	}
	for _, member := range members {
		// The teams alternate over the players who really arrive, in the
		// dealt (random) order: one who is not admitted leaves no gap, so
		// the sides never differ by more than one.
		team := len(match.order) % 2
		var row classicmenu.MatchRow
		var guildID int64
		admitted := false
		unlock := rt.lockDivision(division)
		character := rt.findCharacter(division, member.name)
		if character != nil {
			rt.deps.Read(division, func() {
				admitted = rt.flagWarCanEnter(character)
				row = teamMatchRow(character, team)
				if character.GuildID != nil {
					guildID = *character.GuildID
				}
			})
		}
		unlock()
		if character == nil || !admitted {
			log.WithField("character", member.name).WithField("online", character != nil).Warn("team match: a signed-up player was not admitted (gone, dead, mounted, in a free battle or in another world)")
			rt.teamMatchTell(division, member.name, fmt.Sprintf(teamMatchNoEntry, mode.Title))
			continue
		}
		row.Guild = rt.teamMatchGuildName(division, guildID)
		// The party goes before the teleport: inside, the sides are the
		// teams, and a party across them would make enemies allies.
		if rt.PartyDismiss != nil {
			rt.PartyDismiss(division, member.name)
		}
		rt.teamMatchPackGrabPet(division, member.name)
		rt.teamMatchClearStaleAnchor(division, member.name)
		if status := rt.flagWarTransfer(division, character, lease, team, match.teamSpawn(team)); status != instance.Success {
			log.WithField("character", member.name).WithField("status", status).Warn("team match: the transfer into the arena was refused")
			rt.teamMatchTell(division, member.name, fmt.Sprintf(teamMatchNoEntry, mode.Title))
			continue
		}
		registrant := FlagWarRegistrant{
			Division: division, CharacterID: member.characterID, Name: member.name,
			Gid: enterworld.ObjectIDForCharacter(character), Seq: member.seq,
		}
		participant := &flagWarParticipant{registrant: registrant, team: team, entered: true}
		match.participants[member.characterID] = participant
		match.order = append(match.order, member.characterID)
		book.players[member.characterID] = &teamMatchPlayer{row: row, hits: make(map[int64]int64)}
		line := teamMatchStartLine
		switch mode.Game {
		case classicmenu.GameConquest:
			line = conquestStartLine
		case classicmenu.GameTagTeam:
			line = tagTeamStartLine
		case classicmenu.GameFlagRun:
			line = flagRunStartLine
		}
		rt.teamMatchTell(division, member.name, fmt.Sprintf(line, mode.Title, teamMatchTeamNames[team]))
	}
	if len(match.order) == 0 {
		rt.CloseInstanceWorld(division, lease)
		return failed
	}
	// The first board rides the direct lane behind each transfer's
	// bootstrap: a tick batch is dropped while the arena scene loads. The
	// boards of the tick repeat it every few seconds in any case.
	if rt.PushCharacterFrames != nil {
		for _, id := range match.order {
			p := match.participants[id]
			rt.PushCharacterFrames(division, p.registrant.Name, rt.teamMatchSceneFrames(match, p, nowMs))
		}
	}
	// Publish last: until this store no other lane can see the match.
	rt.flagWarLive.mu.Lock()
	if rt.flagWarLive.byDivision == nil {
		rt.flagWarLive.byDivision = make(map[string]*flagWarMatch)
	}
	rt.flagWarLive.byDivision[division] = match
	rt.flagWarLive.mu.Unlock()
	return nil
}

/*
================
Runtime.teamMatchClearStaleAnchor

A character standing in the open world needs no way back from an
instance. One who left an arena by a road the closing world did not take
him on (the revive button after a match had ended, seen on dev
2026-11-25) keeps the anchor of that arena, and every later transfer is
then refused as "already inside". Called with no lane held, before a
transfer and after the arena closed.
================
*/
func (rt *Runtime) teamMatchClearStaleAnchor(division, name string) {
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, name)
	if c == nil {
		return
	}
	rt.deps.Update(c, "team-match-stale-anchor", func() bool {
		if c.World == nil || c.World.InstanceReturn == nil ||
			domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
			return false
		}
		c.World.InstanceReturn = nil
		return true
	})
}

/*
================
Runtime.teamMatchSettleAnchors

After a deathmatch's arena closed: nobody who played in it keeps a way
back into it, whichever road took him out. Capture the Flag is left as
it is. Called with no lane held.
================
*/
func (rt *Runtime) teamMatchSettleAnchors(match *flagWarMatch) {
	if match.tdm == nil {
		return
	}
	match.mu.Lock()
	names := make([]string, 0, len(match.order))
	for _, id := range match.order {
		if p := match.participants[id]; p != nil {
			names = append(names, p.registrant.Name)
		}
	}
	match.mu.Unlock()
	for _, name := range names {
		rt.teamMatchClearStaleAnchor(match.division, name)
	}
}

/*
================
Runtime.teamMatchTick

One deathmatch, one tick; match.mu is held and the match's clock has not
ended before. The dead are watched: one who was raised stops counting,
one who lay his time is handed to the camp revive. The board goes out
when something changed or its time is up; at the end of the clock the
match is decided.
================
*/
func (rt *Runtime) teamMatchTick(match *flagWarMatch, nowMs int64) []simulation.DivisionFrames {
	if nowMs >= match.endsMs {
		return rt.teamMatchEnd(match, nowMs)
	}
	book := match.tdm
	if match.teamMatchDeserted() {
		book.cancelled = true
		return rt.teamMatchEnd(match, nowMs)
	}
	for _, id := range match.order {
		p, player := match.participants[id], book.players[id]
		if p == nil || player == nil || !p.entered {
			continue
		}
		if player.deadSinceMs == 0 {
			if p.dead {
				// Dead without a recorded death: the strike lane did not
				// see it (the last tick of a burn or a poison).
				match.teamMatchDeath(id, 0, nowMs)
			}
			continue
		}
		switch {
		case !p.dead && nowMs > player.deadSinceMs:
			// Seen alive after the death: a team mate raised him, or he
			// revived himself.
			player.deadSinceMs = 0
			player.shieldUntilMs = nowMs + teamMatchShieldMs
			if book.tag != nil {
				// A Tag Team revives only between its rounds, and shields
				// everyone alike until the next begins.
				player.shieldUntilMs = book.tag.shieldUntil(nowMs)
			}
			book.revived = append(book.revived, p.registrant.Name)
			book.dirty = true
		case book.reviveMs() > 0 && nowMs-player.deadSinceMs >= book.reviveMs():
			// The clock starts again, so a revive that did not take is
			// tried once more after the same wait.
			player.deadSinceMs = nowMs
			book.revives = append(book.revives, p.registrant.Name)
			book.dirty = true
		}
	}
	// A Conquest counts its points after the dead were looked at; a team
	// at the goal ends the match in this tick.
	if book.conquest != nil && match.conquestTick(nowMs) {
		return rt.teamMatchEnd(match, nowMs)
	}
	// A Capture the Flag counts its flags; the third ends the match.
	if book.flag != nil && match.flagRunTick(nowMs) {
		return rt.teamMatchEnd(match, nowMs)
	}
	// A Tag Team counts its rounds; the deciding round ends the match.
	if book.tag != nil {
		if match.tagTeamTick(nowMs) {
			return rt.teamMatchEnd(match, nowMs)
		}
		if said := match.tagTeamAnnounce(); said != nil {
			return append(said, match.teamMatchBoards(nowMs)...)
		}
	}
	if book.dirty || nowMs-book.lastBoardMs >= book.boardMs() {
		return match.teamMatchBoards(nowMs)
	}
	return nil
}

/*
================
flagWarMatch.teamMatchDeserted

Whether a team has nobody inside any more. match.mu is held.
================
*/
func (m *flagWarMatch) teamMatchDeserted() bool {
	var inside [2]int
	for _, id := range m.order {
		if p := m.participants[id]; p != nil && p.entered && (p.team == 0 || p.team == 1) {
			inside[p.team]++
		}
	}
	return inside[0] == 0 || inside[1] == 0
}

/*
================
Runtime.teamMatchEnd

The clock ended, or the match was cancelled because a team was empty
(book.cancelled: nobody wins). More kills wins, equal kills is a draw. The arena
closes in this same tick onto the return anchors (owner: the players
stand in town at once), and each player's final board and result line
are kept as his farewell, which the tick sends behind his way home. The
rewards for winners and losers come here (owner: later).
================
*/
func (rt *Runtime) teamMatchEnd(match *flagWarMatch, nowMs int64) []simulation.DivisionFrames {
	book := match.tdm
	match.closeMs = nowMs
	match.winner = -1
	// The score is the kills of a deathmatch and the points of a Conquest.
	score := book.score()
	switch {
	case book.cancelled:
	case score[0] > score[1]:
		match.winner = 0
	case score[1] > score[0]:
		match.winner = 1
	}
	book.farewell = make(map[string][]wire.Frame, len(match.order))
	for _, id := range match.order {
		p := match.participants[id]
		if p == nil || !p.entered {
			continue
		}
		own, other := score[p.team], score[1-p.team]
		line := fmt.Sprintf(teamMatchDrawLine, book.mode.Title, own, other)
		switch {
		case book.cancelled:
			line = fmt.Sprintf(teamMatchVoidLine, book.mode.Title)
		case match.winner == p.team:
			line = fmt.Sprintf(teamMatchWinLine, book.mode.Title, own, other)
		case match.winner >= 0:
			line = fmt.Sprintf(teamMatchLoseLine, book.mode.Title, own, other)
		}
		book.farewell[p.registrant.Name] = []wire.Frame{
			{Opcode: classicmenu.OpMatch, Payload: classicmenu.EncodeMatch(match.teamMatchBoard(p, nowMs))},
			sookBanner(line),
		}
		// Only who is still inside is rewarded, and a cancelled match
		// rewards nobody (owner). A draw has no winner.
		if !book.cancelled {
			if book.rewards == nil {
				book.rewards = make(map[string][]string, len(match.order))
			}
			book.rewards[p.registrant.Name] = battlegroundRewards(book.mode, match.winner == p.team)
			if match.winner == p.team {
				book.notePvpRankBonus(p.registrant.Name, pvprank.GainWin)
			}
		}
	}
	if rt.achievements != nil {
		match.noteAchievementMatches()
	}
	return nil
}

/*
================
Runtime.teamMatchDrain

What the match tick carries out after it released the match lock: the
camp revives that are due, the revived whose native grace is to be cut,
and, when the arena closes now, each player's farewell. match.mu is
held. Capture the Flag has none of them.
================
*/
func (rt *Runtime) teamMatchDrain(match *flagWarMatch, closeNow bool) (teamMatchWork, map[string][]wire.Frame) {
	book := match.tdm
	if book == nil {
		return teamMatchWork{}, nil
	}
	work := teamMatchWork{revives: book.revives, revived: book.revived, resets: book.resets, rankBonuses: book.rankBonuses,
		achievementNotes: book.achievementNotes}
	book.revives, book.revived, book.resets, book.rankBonuses, book.achievementNotes = nil, nil, nil, nil, nil
	if !closeNow || rt.PushCharacterFrames == nil {
		return work, nil
	}
	farewell := book.farewell
	book.farewell = nil
	work = teamMatchWork{rewards: book.rewards, rankBonuses: work.rankBonuses, achievementNotes: work.achievementNotes}
	book.rewards = nil
	return work, farewell
}

// teamMatchWork is what one tick of a deathmatch leaves to be carried
// out with no lane held.
type teamMatchWork struct {
	revives []string
	revived []string
	// rewards are handed out by the match tick after the way home.
	rewards map[string][]string
	// resets are the players a Tag Team puts back on their starts.
	resets []string
	// rankBonuses are the PvP rank's bonuses booked in this tick.
	rankBonuses []pvpRankBonus
	// achievementNotes are the players' parts in a match that ended.
	achievementNotes []achievementMatchNote
}

/*
================
Runtime.teamMatchCarryOut
================
*/
func (rt *Runtime) teamMatchCarryOut(division string, work teamMatchWork, nowMs int64) {
	for _, name := range work.revives {
		rt.teamMatchRevive(division, name)
	}
	for _, name := range work.revived {
		rt.teamMatchCutGrace(division, name, nowMs)
	}
	rt.pvpRankBonuses(division, work.rankBonuses)
	rt.achievementMatches(division, work.achievementNotes)
}

/*
================
Runtime.teamMatchCutGrace

A revive grants the native untouchable grace, which keeps its holder
from attacking for six seconds. Inside a deathmatch the revived player
may attack after teamMatchAttackAfterMs: the grace's scheduled end is
moved to that moment (a newer schedule replaces the older one,
BodyRestoreQueue), and the match's own shield keeps the other side off
him for longer (teamMatchShields). Called with no lane held.
================
*/
func (rt *Runtime) teamMatchCutGrace(division, name string, nowMs int64) {
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, name)
	if c == nil || c.NativeBodyStatus != untouchableBodyStatus || c.BodyStatusOwner == 0 {
		return
	}
	rt.bodyRestores.schedule(bodyRestore{division: division, name: name, owner: c.BodyStatusOwner, dueMs: nowMs + teamMatchAttackAfterMs})
}

/*
================
Runtime.teamMatchRevive

Revives a dead player at his team's camp: the revive button's own lane
(HandleLocalRebirth, whose camp point is the flag war's), with its
frames sent as the relocation lane sends a re-entry. Called with no lane
held. A player who is gone or alive by now is left alone.
================
*/
func (rt *Runtime) teamMatchRevive(division, name string) {
	unlock := rt.lockDivision(division)
	character := rt.findCharacter(division, name)
	unlock()
	if character == nil || enterworld.CharacterAlive(character) || rt.PushCharacterFrames == nil {
		return
	}
	// Only the match brings its dead back: this revive is marked as its own.
	match := rt.flagWarMatchFor(division)
	mark := func(on bool) {
		if match == nil || match.tdm == nil {
			return
		}
		match.mu.Lock()
		if match.tdm.reviving == nil {
			match.tdm.reviving = map[string]bool{}
		}
		if on {
			match.tdm.reviving[name] = true
		} else {
			delete(match.tdm.reviving, name)
		}
		match.mu.Unlock()
	}
	mark(true)
	result := rt.HandleLocalRebirth(division, character, []byte{wire.RebirthAtSpecifiedPoint})
	mark(false)
	if len(result.Frames) != 0 {
		rt.PushCharacterFrames(division, name, result.Frames)
	}
	if len(result.Broadcast) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, name, result.Broadcast)
	}
}

/*
================
flagWarMatch.teamMatchHit

attacker hit victim: remembered for the assists of the victim's next
death. Only hits across the teams count. match.mu is held.
================
*/
func (m *flagWarMatch) teamMatchHit(victimID, attackerID, nowMs int64) {
	victim, attacker := m.participants[victimID], m.participants[attackerID]
	player := m.tdm.players[victimID]
	if victim == nil || attacker == nil || player == nil || !victim.entered || !attacker.entered ||
		victim.team == attacker.team || m.closeMs != 0 {
		return
	}
	player.hits[attackerID] = nowMs
}

/*
================
flagWarMatch.teamMatchDeath

A participant died. His death counts, and with it one point for the
other team, whoever or whatever dealt the last blow. The kill goes to
the opponent who dealt it; when the blow has no such owner (a pet, a
burn's tick), to the opponent who hit him last. Every other opponent who
hit him in the last seconds takes an assist. match.mu is held.
================
*/
func (m *flagWarMatch) teamMatchDeath(victimID, killerID, nowMs int64) {
	book := m.tdm
	dead, player := m.participants[victimID], book.players[victimID]
	if dead == nil || player == nil || m.closeMs != 0 {
		return
	}
	player.row.Deaths++
	player.deadSinceMs = nowMs
	book.dirty = true
	book.feed.died(victimID)
	book.kills[1-dead.team]++
	if hunter := m.participants[killerID]; hunter == nil || hunter.team == dead.team {
		killerID = m.teamMatchLastHitter(player)
	}
	hits := player.hits
	player.hits = make(map[int64]int64)
	hunter, scorer := m.participants[killerID], book.players[killerID]
	if hunter == nil || scorer == nil || hunter.team == dead.team {
		return
	}
	scorer.row.Kills++
	book.feed.killed(hunter, dead, nowMs)
	for attackerID, atMs := range hits {
		helper, helped := m.participants[attackerID], book.players[attackerID]
		if attackerID == killerID || helper == nil || helped == nil || helper.team != hunter.team ||
			nowMs-atMs > teamMatchAssistWindowMs {
			continue
		}
		helped.row.Assists++
	}
}

/*
================
flagWarMatch.teamMatchLastHitter

Who hit the player last since his last death, 0 for nobody: the killer
of a death whose blow has no player behind it. match.mu is held.
================
*/
func (m *flagWarMatch) teamMatchLastHitter(player *teamMatchPlayer) int64 {
	last, lastMs := int64(0), int64(0)
	for attackerID, atMs := range player.hits {
		if last == 0 || atMs > lastMs || atMs == lastMs && attackerID < last {
			last, lastMs = attackerID, atMs
		}
	}
	return last
}

/*
================
Runtime.teamMatchShields

Whether target is a deathmatch player nobody may attack now: inside the
shield after his revive (teamMatchShieldMs), or still inside the native
untouchable grace, which covers the moment before the tick has seen him
alive. Port-only, not native.
================
*/
func (rt *Runtime) teamMatchShields(division string, target *enterworld.Character) bool {
	if target == nil {
		return false
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	if match.tdm == nil || match.closeMs != 0 {
		return false
	}
	p, player := match.participants[target.ID], match.tdm.players[target.ID]
	if p == nil || player == nil || !p.entered {
		return false
	}
	return target.NativeBodyStatus == untouchableBodyStatus || rt.Now().UnixMilli() < player.shieldUntilMs
}

/*
================
Runtime.teamMatchLeaveClean

Called for every player right before the arena closes, with no lane
held. Nothing of the fight may follow him to town: his abnormal states
are cleared the way a death clears them (a burn that ran on would
otherwise kill him in town and make his opponent a murderer, as seen on
dev 2026-11-25), and one who lies dead is revived, which after the
match's end is the ordinary town revive.
================
*/
func (rt *Runtime) teamMatchLeaveClean(division, name string) {
	unlock := rt.lockDivision(division)
	c := rt.findCharacter(division, name)
	if c == nil {
		unlock()
		return
	}
	rt.leaveFightBehind(division, c, rt.tickDoors(), rt.Now().UnixMilli())
	unlock()
	rt.teamMatchRevive(division, name)
}

/*
================
Runtime.noteTeamMatchHit

The player-strike seam: every strike of one player on another is offered
here. Outside a deathmatch nothing happens. The caller holds the division
lane; the match lock nests inside it.
================
*/
func (rt *Runtime) noteTeamMatchHit(division string, victim, attacker *enterworld.Character, nowMs int64) {
	if victim == nil || attacker == nil {
		return
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	if match.tdm != nil {
		match.teamMatchHit(victim.ID, attacker.ID, nowMs)
	}
}
