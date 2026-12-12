/*
===========================================================================

teammatch_test.go - Team Deathmatch: teams, kills, assists, the result

===========================================================================
*/
package action

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/abnormal"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// teamMatchRig is a runtime with the lobby on, one Team Deathmatch mode
// (2 to 4 players, no countdown) and four players standing in town. The
// teams are dealt in sign-up order: Alpha and Carol are team 0, Bravo and
// Delta team 1.
type teamMatchRig struct {
	rt        *Runtime
	rig       *flagWarMatchRuntime
	now       time.Time
	players   []*enterworld.Character
	mode      classicmenu.Mode
	dismissed []string
}

func newTeamMatchRig(t *testing.T) *teamMatchRig {
	t.Helper()
	players := []*enterworld.Character{
		flagWarPlayer(1, "Alpha", 60), flagWarPlayer(2, "Bravo", 60), flagWarPlayer(3, "Carol", 60), flagWarPlayer(4, "Delta", 60),
	}
	rig := newFlagWarMatchRuntime(t, players...)
	menu, err := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Battleground"),
		lobbyTestTable("1|20|1|10|Team Deathmatch|icon/a.ddj|TDM|2|4|0|0|20|140|ANY"))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	menu.UseBattleground(battleground)
	rig.rt.ClassicMenu = menu
	t.Setenv(EnvBattleground, "on")
	if err := rig.rt.ConfigureBattleground(); err != nil || !rig.rt.BattlegroundOn {
		t.Fatalf("ConfigureBattleground: %v, on %v", err, rig.rt.BattlegroundOn)
	}
	out := &teamMatchRig{rt: rig.rt, rig: rig, now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC), players: players}
	rig.rt.Now = func() time.Time { return out.now }
	rig.rt.teamMatchDeal = func([]battlegroundMember) {}
	rig.rt.PartyDismiss = func(_, name string) bool {
		out.dismissed = append(out.dismissed, name)
		return true
	}
	out.mode = battleground.Modes(1)[0]
	return out
}

// start signs all four players up and runs the lobby's tick: with the
// maximum signed up the match starts at once.
func (r *teamMatchRig) start(t *testing.T) *flagWarMatch {
	t.Helper()
	for _, c := range r.players {
		unlock := r.rt.lockDivision(testDivision)
		r.rt.battlegroundToggle(testDivision, c, r.mode)
		unlock()
		r.now = r.now.Add(time.Millisecond)
	}
	r.now = r.now.Add(time.Second)
	r.rt.advanceBattleground(r.now.UnixMilli())
	match := r.rt.flagWarMatchFor(testDivision)
	if match == nil || match.tdm == nil {
		t.Fatalf("no deathmatch after the start: %+v", match)
	}
	return match
}

// boards runs the match tick and returns the board each player was sent.
func (r *teamMatchRig) boards(t *testing.T, step time.Duration) map[int64]classicmenu.Match {
	t.Helper()
	r.now = r.now.Add(step)
	return teamMatchBoardsIn(t, r.rt.advanceFlagWarMatches(r.now.UnixMilli()))
}

func teamMatchBoardsIn(t *testing.T, batches []simulation.DivisionFrames) map[int64]classicmenu.Match {
	t.Helper()
	out := map[int64]classicmenu.Match{}
	for _, batch := range batches {
		for _, frame := range batch.Frames {
			if frame.Opcode != classicmenu.OpMatch {
				continue
			}
			var board classicmenu.Match
			if err := json.Unmarshal(frame.Payload, &board); err != nil {
				t.Fatalf("board for %d: %v", batch.OnlyCharacterID, err)
			}
			out[batch.OnlyCharacterID] = board
		}
	}
	return out
}

/*
================
TestTeamMatchStartsWithTwoTeamsAndNoArenaObjects

Everyone who signed up is in, the teams alternate over the dealt order,
each player wears his team and left his party, and the arena holds none
of Capture the Flag's objects.
================
*/
func TestTeamMatchStartsWithTwoTeamsAndNoArenaObjects(t *testing.T) {
	r := newTeamMatchRig(t)
	match := r.start(t)
	if len(match.order) != 4 || len(match.objects) != 0 || match.endsMs-match.startMs != teamMatchDurationMs {
		t.Fatalf("match: %d players, %d objects, %d ms", len(match.order), len(match.objects), match.endsMs-match.startMs)
	}
	for index, c := range r.players {
		if c.EventTeam() != uint8(index%2) {
			t.Errorf("%s wears team %d, want %d", c.Name, c.EventTeam(), index%2)
		}
	}
	if len(r.dismissed) != 4 {
		t.Errorf("parties left before the teleport: %v", r.dismissed)
	}
	alpha, bravo, carol := r.players[0], r.players[1], r.players[2]
	if !r.rt.flagWarHostile(testDivision, alpha, bravo) || r.rt.flagWarHostile(testDivision, alpha, carol) {
		t.Error("the two teams are not the two sides")
	}
	if !r.rt.TeamMatchSplitsParty(testDivision, alpha.Name, bravo.Name) || r.rt.TeamMatchSplitsParty(testDivision, alpha.Name, carol.Name) ||
		!r.rt.TeamMatchSplitsParty(testDivision, "Outsider", alpha.Name) || r.rt.TeamMatchSplitsParty(testDivision, "Outsider", "Other") {
		t.Error("a party must form inside one team only")
	}
	if !r.rt.teamMatchHolds(testDivision, alpha) {
		t.Error("a player inside is not held against scrolls")
	}
	boards := r.boards(t, time.Second)
	if len(boards) != 4 || boards[alpha.ID].Team != 0 || boards[bravo.ID].Team != 1 || len(boards[alpha.ID].Rows) != 4 ||
		boards[alpha.ID].RemainingMs <= 0 || boards[alpha.ID].Result != "" {
		t.Fatalf("first boards: %+v", boards)
	}
}

/*
================
TestTeamMatchKeepsTheTeamsEvenWhenAPlayerIsNotAdmitted

The teams alternate over the players who arrive, not over the sign-ups:
Bravo mounts at the last moment and is refused at the door, so Carol takes the
place he would have had and the sides are two against one, not three
against none of his team.
================
*/
func TestTeamMatchKeepsTheTeamsEvenWhenAPlayerIsNotAdmitted(t *testing.T) {
	r := newTeamMatchRig(t)
	alpha, bravo, carol, delta := r.players[0], r.players[1], r.players[2], r.players[3]
	// He mounts in the instant of the start, after the lobby last looked
	// at him: only the arena's door can turn him away now.
	r.rt.teamMatchDeal = func([]battlegroundMember) {
		bravo.ActiveCOS = &domain.CharacterCOS{GID: 300, Summoned: true, Mounted: true}
	}
	match := r.start(t)
	if len(match.order) != 3 || len(r.dismissed) != 3 {
		t.Fatalf("%d players entered, want 3", len(match.order))
	}
	if alpha.EventTeam() != 0 || carol.EventTeam() != 1 || delta.EventTeam() != 0 || bravo.EventTeam() != 0xff {
		t.Errorf("teams: Alpha %d, Bravo %d, Carol %d, Delta %d", alpha.EventTeam(), bravo.EventTeam(), carol.EventTeam(), delta.EventTeam())
	}
}

/*
================
TestTeamMatchCountsKillsDeathsAndAssists
================
*/
func TestTeamMatchCountsKillsDeathsAndAssists(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	alpha, bravo, carol, delta := r.players[0], r.players[1], r.players[2], r.players[3]
	r.boards(t, time.Second)
	now := r.now.UnixMilli()
	// Carol and Delta hit Bravo; Delta is Bravo's own team and counts for nothing.
	r.rt.noteTeamMatchHit(testDivision, bravo, carol, now)
	r.rt.noteTeamMatchHit(testDivision, bravo, delta, now)
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, now+1000)
	// A hit older than the window is no assist. A death without a killer is still a point for
	// the other team: nobody hit Alpha, so nobody takes the kill.
	r.rt.noteTeamMatchHit(testDivision, delta, alpha, now)
	r.rt.recordFlagWarDeath(testDivision, delta, carol, now+teamMatchAssistWindowMs+1)
	r.rt.recordFlagWarDeath(testDivision, alpha, nil, now+2000)
	board := r.boards(t, time.Second)[bravo.ID]
	if board.Score != [2]int{2, 1} {
		t.Fatalf("score %v, want 2:1", board.Score)
	}
	want := map[string][3]int{"Alpha": {1, 1, 0}, "Bravo": {0, 1, 0}, "Carol": {1, 0, 1}, "Delta": {0, 1, 0}}
	for _, row := range board.Rows {
		if got := [3]int{row.Kills, row.Deaths, row.Assists}; got != want[row.Name] {
			t.Errorf("%s: kills/deaths/assists %v, want %v", row.Name, got, want[row.Name])
		}
	}
}

/*
================
TestTeamMatchEndsWithWinLoseOrDraw

At the end of the clock the team with more kills wins, the arena closes
in the same tick, and each player's final board follows him to town on
the direct lane.
================
*/
func TestTeamMatchEndsWithWinLoseOrDraw(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, r.now.UnixMilli())
	for name := range r.rig.pushed {
		delete(r.rig.pushed, name)
	}
	if boards := r.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond); len(boards) != 0 {
		t.Fatalf("the final board rode the tick, where a loading town drops it: %+v", boards)
	}
	if r.rt.flagWarMatchFor(testDivision) != nil {
		t.Fatal("the match is still live after its clock")
	}
	final := map[string]classicmenu.Match{}
	for name, frames := range r.rig.pushed {
		for _, frame := range frames {
			if frame.Opcode != classicmenu.OpMatch {
				continue
			}
			var board classicmenu.Match
			if err := json.Unmarshal(frame.Payload, &board); err != nil {
				t.Fatalf("final board for %s: %v", name, err)
			}
			final[name] = board
		}
	}
	if len(final) != 4 || final["Alpha"].Result != classicmenu.MatchWin || final["Bravo"].Result != classicmenu.MatchLose ||
		final["Alpha"].RemainingMs != 0 || final["Alpha"].Score != [2]int{1, 0} {
		t.Fatalf("final boards: %+v", final)
	}
	for _, c := range r.players {
		if c.EventTeam() != 0xff {
			t.Errorf("%s still wears a team in town", c.Name)
		}
	}

	draw := newTeamMatchRig(t)
	draw.start(t)
	draw.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond)
	found := false
	for _, frame := range draw.rig.pushed["Alpha"] {
		var board classicmenu.Match
		if frame.Opcode == classicmenu.OpMatch && json.Unmarshal(frame.Payload, &board) == nil && board.Result == classicmenu.MatchDraw {
			found = true
		}
	}
	if !found {
		t.Fatal("a match without kills is a draw")
	}
}

/*
================
TestTeamMatchIsCancelledWhenATeamIsEmpty

While both teams have a player inside the match runs on, however many
left. When the last player of a team is gone the match is cancelled in
the same tick: the others go home and read CANCELLED, and nobody wins.
================
*/
func TestTeamMatchIsCancelledWhenATeamIsEmpty(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	alpha, bravo, carol, delta := r.players[0], r.players[1], r.players[2], r.players[3]
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, r.now.UnixMilli())
	// Bravo walks out: his team still has Delta inside.
	if status := r.rt.ReturnCharacterFromInstance(testDivision, bravo); status != instance.Success {
		t.Fatalf("bravo could not leave: %v", status)
	}
	r.boards(t, time.Second)
	if r.rt.flagWarMatchFor(testDivision) == nil {
		t.Fatal("the match ended although both teams still have a player inside")
	}
	for name := range r.rig.pushed {
		delete(r.rig.pushed, name)
	}
	if status := r.rt.ReturnCharacterFromInstance(testDivision, delta); status != instance.Success {
		t.Fatalf("delta could not leave: %v", status)
	}
	r.boards(t, time.Second)
	if r.rt.flagWarMatchFor(testDivision) != nil {
		t.Fatal("the match runs on with an empty team")
	}
	for _, c := range []*enterworld.Character{alpha, carol} {
		found := false
		for _, frame := range r.rig.pushed[c.Name] {
			var board classicmenu.Match
			if frame.Opcode == classicmenu.OpMatch && json.Unmarshal(frame.Payload, &board) == nil {
				found = board.Result == classicmenu.MatchCancelled && board.Score == [2]int{1, 0}
			}
		}
		if !found {
			t.Errorf("%s was not sent the cancelled board: %+v", c.Name, r.rig.pushed[c.Name])
		}
		if domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
			t.Errorf("%s is still inside the arena", c.Name)
		}
	}
	// The mode rests and then waits again: the next sign-up is taken.
	r.now = r.now.Add(time.Second)
	r.rt.advanceBattleground(r.now.UnixMilli())
	r.now = r.now.Add(time.Second)
	r.rt.advanceBattleground(r.now.UnixMilli())
	unlock := r.rt.lockDivision(testDivision)
	line := r.rt.battlegroundToggle(testDivision, alpha, r.mode)
	unlock()
	if !strings.Contains(line, "you are signed up") {
		t.Errorf("after a cancelled match the sign-up answers %q", line)
	}
}

/*
================
TestTeamMatchRevivesTheDeadAfterTheirWait

A dead player's board counts down to the camp revive; when the wait is
over he is handed to it, and one who was raised before stops counting.
The life state is set by hand: the tick reads what reconciliation saw.
================
*/
func TestTeamMatchRevivesTheDeadAfterTheirWait(t *testing.T) {
	r := newTeamMatchRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	start := r.now.UnixMilli()
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, start)
	match.mu.Lock()
	defer match.mu.Unlock()
	match.participants[bravo.ID].dead = true
	boards := teamMatchBoardsIn(t, r.rt.teamMatchTick(match, start+5000))
	if boards[bravo.ID].RespawnMs != teamMatchReviveMs-5000 || boards[alpha.ID].RespawnMs != 0 || len(match.tdm.revives) != 0 {
		t.Fatalf("five seconds dead: respawn %d / %d, revives %v", boards[bravo.ID].RespawnMs, boards[alpha.ID].RespawnMs, match.tdm.revives)
	}
	r.rt.teamMatchTick(match, start+teamMatchReviveMs)
	if len(match.tdm.revives) != 1 || match.tdm.revives[0] != "Bravo" {
		t.Fatalf("after the wait: revives %v", match.tdm.revives)
	}
	// Raised by a team mate: the count stops and his board says so.
	match.participants[bravo.ID].dead = false
	boards = teamMatchBoardsIn(t, r.rt.teamMatchTick(match, start+teamMatchReviveMs+1000))
	if boards[bravo.ID].RespawnMs != 0 || match.tdm.players[bravo.ID].deadSinceMs != 0 {
		t.Fatalf("after the revive: %+v", boards[bravo.ID])
	}
}

/*
================
TestTeamMatchTakesAPlayerWithAStaleArenaAnchor

A player who stands in town but still carries the way back from an
earlier arena is taken into the match like anyone else, and after the
match nobody keeps one.
================
*/
func TestTeamMatchTakesAPlayerWithAStaleArenaAnchor(t *testing.T) {
	r := newTeamMatchRig(t)
	alpha := r.players[0]
	if alpha.World == nil {
		alpha.World = &domain.CharacterWorld{}
	}
	alpha.World.InstanceReturn = &domain.InstanceReturnAnchor{RegionID: 25000, X: 1, Z: 1}
	match := r.start(t)
	if len(match.order) != 4 || alpha.EventTeam() == 0xff {
		t.Fatalf("the player with the stale anchor did not enter: %d players, team %d", len(match.order), alpha.EventTeam())
	}
	r.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond)
	for _, c := range r.players {
		if c.World != nil && c.World.InstanceReturn != nil {
			t.Errorf("%s keeps a way back into the closed arena", c.Name)
		}
	}
}

/*
================
TestTeamMatchCountsADeathTheStrikeLaneMissed

A player found dead without a recorded death (a burn's last tick) is
counted by the tick: his death, and the kill for whoever hit him last.
================
*/
func TestTeamMatchCountsADeathTheStrikeLaneMissed(t *testing.T) {
	r := newTeamMatchRig(t)
	match := r.start(t)
	alpha, bravo, carol := r.players[0], r.players[1], r.players[2]
	now := r.now.UnixMilli()
	r.rt.noteTeamMatchHit(testDivision, bravo, carol, now)
	r.rt.noteTeamMatchHit(testDivision, bravo, alpha, now+500)
	match.mu.Lock()
	defer match.mu.Unlock()
	match.participants[bravo.ID].dead = true
	board := teamMatchBoardsIn(t, r.rt.teamMatchTick(match, now+2000))[bravo.ID]
	rows := map[string][3]int{}
	for _, row := range board.Rows {
		rows[row.Name] = [3]int{row.Kills, row.Deaths, row.Assists}
	}
	if board.Score != [2]int{1, 0} || rows["Alpha"] != [3]int{1, 0, 0} || rows["Bravo"] != [3]int{0, 1, 0} || rows["Carol"] != [3]int{0, 0, 1} ||
		board.RespawnMs != teamMatchReviveMs {
		t.Fatalf("missed death: score %v rows %v respawn %d", board.Score, rows, board.RespawnMs)
	}
	// The same death is not counted again while he lies there.
	r.rt.teamMatchTick(match, now+3000)
	if match.tdm.kills != [2]int{1, 0} || match.tdm.players[bravo.ID].row.Deaths != 1 {
		t.Fatalf("the death was counted twice: %v", match.tdm.kills)
	}
}

/*
================
TestTeamMatchShieldsARevivedPlayer

Inside his revive grace a deathmatch player cannot be attacked and is
nobody's enemy; afterwards the sides fight again. Outside a deathmatch
the same body state changes nothing here.
================
*/
func TestTeamMatchShieldsARevivedPlayer(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	now := r.now.UnixMilli()
	if !r.rt.hostilePlayerRelation(testDivision, alpha, bravo) {
		t.Fatal("the two sides are not enemies before the revive")
	}
	bravo.NativeBodyStatus = untouchableBodyStatus
	if !r.rt.teamMatchShields(testDivision, bravo) || r.rt.hostilePlayerRelation(testDivision, alpha, bravo) ||
		r.rt.playerAttackRefusal(testDivision, alpha, bravo, now, 0) != 0x3009 {
		t.Fatal("a revived player can be attacked inside his grace")
	}
	bravo.NativeBodyStatus = 0
	if r.rt.teamMatchShields(testDivision, bravo) || !r.rt.hostilePlayerRelation(testDivision, alpha, bravo) {
		t.Fatal("the grace did not end with the body state")
	}
	outsider := flagWarPlayer(9, "Zulu", 60)
	outsider.NativeBodyStatus = untouchableBodyStatus
	if r.rt.teamMatchShields(testDivision, outsider) {
		t.Fatal("a player outside the match is shielded by the deathmatch's rule")
	}
}

/*
================
TestTeamMatchLeavesNoBurnBehind

A burn a player carries when the clock ends is gone before he stands in
town: nothing of the fight may hurt him there.
================
*/
func TestTeamMatchLeavesNoBurnBehind(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	seedPlayerStatus(r.rt, bravo, abnormal.Burn, 60000, r.now.UnixMilli(), enterworld.ObjectIDForCharacter(alpha))
	if block := r.rt.playerAbnormal(testDivision, bravo.Name); block == nil || !block.Has(abnormal.Burn) {
		t.Fatal("the fixture did not set the burn")
	}
	r.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond)
	if r.rt.flagWarMatchFor(testDivision) != nil {
		t.Fatal("the match did not end")
	}
	if block := r.rt.playerAbnormal(testDivision, bravo.Name); block != nil && block.Active() {
		t.Fatalf("the burn followed the player to town: %+v", block)
	}
}

/*
================
TestTeamMatchGivesThePointWhenAPetOrABurnKills

A death whose last blow has no player behind it (a pet, a burn's tick)
is a point for the other team all the same, and the kill goes to the
opponent who hit the victim last, however long ago.
================
*/
func TestTeamMatchGivesThePointWhenAPetOrABurnKills(t *testing.T) {
	r := newTeamMatchRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	now := r.now.UnixMilli()
	r.rt.noteTeamMatchHit(testDivision, alpha, bravo, now)
	r.rt.recordFlagWarDeath(testDivision, alpha, nil, now+60000)
	match.mu.Lock()
	defer match.mu.Unlock()
	if match.tdm.kills != [2]int{0, 1} || match.tdm.players[bravo.ID].row.Kills != 1 || match.tdm.players[alpha.ID].row.Deaths != 1 {
		t.Fatalf("score %v, Bravo %+v", match.tdm.kills, match.tdm.players[bravo.ID].row)
	}
}

/*
================
TestTeamMatchRevivedPlayerIsShieldedLongerThanHeIsHeld

After a revive nobody attacks the player for teamMatchShieldMs, while
his own native grace, which keeps him from attacking, is cut to
teamMatchAttackAfterMs.
================
*/
func TestTeamMatchRevivedPlayerIsShieldedLongerThanHeIsHeld(t *testing.T) {
	r := newTeamMatchRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	start := r.now.UnixMilli()
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, start)
	match.mu.Lock()
	match.participants[bravo.ID].dead = true
	r.rt.teamMatchTick(match, start+1000)
	match.participants[bravo.ID].dead = false
	r.rt.teamMatchTick(match, start+2000)
	work, _ := r.rt.teamMatchDrain(match, false)
	shield := match.tdm.players[bravo.ID].shieldUntilMs
	match.mu.Unlock()
	if shield != start+2000+teamMatchShieldMs || len(work.revived) != 1 || work.revived[0] != "Bravo" {
		t.Fatalf("revive seen: shield until %d, revived %v", shield-start, work.revived)
	}
	r.now = time.UnixMilli(start + 2000 + teamMatchAttackAfterMs + 1000)
	if !r.rt.teamMatchShields(testDivision, bravo) || r.rt.hostilePlayerRelation(testDivision, alpha, bravo) {
		t.Fatal("the revived player can be attacked inside his shield")
	}
	if !r.rt.hostilePlayerRelation(testDivision, bravo, alpha) {
		t.Fatal("the revived player cannot attack his opponent while shielded")
	}
	r.now = time.UnixMilli(start + 2000 + teamMatchShieldMs + 1)
	if r.rt.teamMatchShields(testDivision, bravo) || !r.rt.hostilePlayerRelation(testDivision, alpha, bravo) {
		t.Fatal("the shield did not end")
	}
	// The native grace of a revive is cut to the attack wait.
	bravo.NativeBodyStatus, bravo.BodyStatusOwner = untouchableBodyStatus, 77
	r.rt.bodyRestores.schedule(bodyRestore{division: testDivision, name: bravo.Name, owner: 77, dueMs: start + 100000})
	r.rt.teamMatchCutGrace(testDivision, bravo.Name, start)
	if due := r.rt.bodyRestores.due(start + teamMatchAttackAfterMs); len(due) != 1 || due[0].name != bravo.Name || due[0].owner != 77 {
		t.Fatalf("the grace was not cut: %+v", due)
	}
}

/*
================
TestTeamMatchMakesNobodyAnAggressor

A hit on an opponent leaves the attacker's name as it is, and a mark a
player carries when the clock ends does not reach the town.
================
*/
func TestTeamMatchMakesNobodyAnAggressor(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	now := r.now.UnixMilli()
	if frames := r.rt.registerPlayerAttack(testDivision, alpha, bravo, now); len(frames) != 0 || len(alpha.Aggressions) != 0 {
		t.Fatalf("a hit on an opponent marked the attacker: %v", alpha.Aggressions)
	}
	alpha.Aggressions = map[uint32]uint32{enterworld.ObjectIDForCharacter(bravo): 20}
	r.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond)
	if len(alpha.Aggressions) != 0 {
		t.Fatalf("an aggressor mark left the arena: %v", alpha.Aggressions)
	}
}

/*
================
TestTeamMatchBarsBerserkAndTheCape

Inside a deathmatch berserk is refused and a free-battle cape does not
go on; the same player outside a match is held by neither rule.
================
*/
func TestTeamMatchBarsBerserkAndTheCape(t *testing.T) {
	rt, _, c := jobFixture(t)
	items := rt.deps.ItemReferences().(staticItemSource)
	row, _ := inventoryRowAt(c, jobTestSuitSlot)
	cape := items[row.Codename]
	cape.TypeIDs[3] = 5
	cape.NativeFields = enterworld.NewNativeFields(map[string]float64{freeBattleGroupField: 1})
	for i := range c.MissionInventory {
		if c.MissionInventory[i].Slot == int64(jobTestSuitSlot) {
			c.MissionInventory[i].TypeFlags = cape.TypeFlags()
		}
	}
	wear := wire.ItemMoveRequest{MovementType: wire.MoveTypeInventory, SourceSlot: jobTestSuitSlot, DestSlot: jobSuitSlot, Quantity: 1}
	if rt.teamMatchBarsCape(testDivision, c, wear) || rt.pvpZoneBarsBerserk(testDivision, c) {
		t.Fatal("a player outside a match is held by the deathmatch's rules")
	}
	rt.flagWarLive.byDivision = map[string]*flagWarMatch{testDivision: {
		division:     testDivision,
		participants: map[int64]*flagWarParticipant{c.ID: {registrant: FlagWarRegistrant{Name: c.Name, CharacterID: c.ID}, entered: true}},
		order:        []int64{c.ID},
		tdm:          &teamMatchBook{players: map[int64]*teamMatchPlayer{c.ID: {hits: map[int64]int64{}}}},
	}}
	if !rt.pvpZoneBarsBerserk(testDivision, c) {
		t.Fatal("berserk is not refused inside a deathmatch")
	}
	out := rt.HandleItemMove(testDivision, c, encodeMove(t, wear))
	if len(out.Frames) != 1 || out.Frames[0].Opcode != wire.OpItemMoveResponse ||
		!bytes.Equal(out.Frames[0].Payload, wire.EncodeItemMoveError(jobWearErrNoPosition)) {
		t.Fatalf("the cape move inside a deathmatch answered %+v", out.Frames)
	}
	if _, worn := inventoryRowAt(c, jobSuitSlot); worn {
		t.Fatal("the cape went on inside a deathmatch")
	}
	// Another item into the same socket is not this rule's business.
	other := wear
	other.SourceSlot = jobTestSuitSlot + 1
	if rt.teamMatchBarsCape(testDivision, c, other) {
		t.Fatal("an empty source slot was taken for a cape")
	}
}

/*
================
TestTeamMatchKeepsItsPlayersUnpestered

Inside a match nobody is asked for an exchange and nobody asks, the
request lanes are told the players are busy, and no vehicle is summoned.
Before and after the match none of it holds.
================
*/
func TestTeamMatchKeepsItsPlayersUnpestered(t *testing.T) {
	r := newTeamMatchRig(t)
	alpha, bravo := r.players[0], r.players[1]
	ask := wire.NewWriter(4).U32(enterworld.ObjectIDForCharacter(bravo)).Payload()
	if r.rt.TeamMatchQuiet(testDivision, alpha.Name) || r.rt.teamMatchBarsVehicle(testDivision, alpha) {
		t.Fatal("a player in town is held by the deathmatch's rules")
	}
	r.start(t)
	if !r.rt.TeamMatchQuiet(testDivision, "alpha") || !r.rt.TeamMatchQuiet(testDivision, bravo.Name) || r.rt.TeamMatchQuiet(testDivision, "Outsider") {
		t.Fatal("the request lanes are not told who is inside the match")
	}
	if !r.rt.teamMatchBarsVehicle(testDivision, alpha) {
		t.Error("a vehicle may be summoned inside the match")
	}
	out := r.rt.HandleExchangeRequest(testDivision, alpha, ask)
	if len(out.Frames) != 2 || out.Frames[0].Opcode != wire.OpExchangeRequestResult {
		t.Fatalf("an exchange request inside the match answered %+v", out.Frames)
	}
	if r.rt.Exchanges.Pending(testDivision, bravo.Name, r.now.UnixMilli()) {
		t.Error("the exchange request reached its target inside the match")
	}
	r.boards(t, time.Duration(teamMatchDurationMs)*time.Millisecond)
	if r.rt.TeamMatchQuiet(testDivision, alpha.Name) || r.rt.teamMatchBarsVehicle(testDivision, alpha) {
		t.Error("the rules outlive the match")
	}
}

/*
================
TestBattlegroundRefusesARider

A mounted player cannot sign up: the arena's door would turn him away.
================
*/
func TestBattlegroundRefusesARider(t *testing.T) {
	r := newTeamMatchRig(t)
	alpha := r.players[0]
	alpha.ActiveCOS = &domain.CharacterCOS{GID: 300, Summoned: true, Mounted: true}
	unlock := r.rt.lockDivision(testDivision)
	line := r.rt.battlegroundToggle(testDivision, alpha, r.mode)
	unlock()
	if !strings.Contains(line, "get off your mount") {
		t.Errorf("a rider signing up is told %q", line)
	}
}

/*
================
TestTeamMatchRewardsTheChestsOfItsMode

Everyone who stays to the end is handed the mode's chest for all, and the
winners their chest on top. A chest that finds no room in the bag goes to
the storage; a draw has no winner; a cancelled match rewards nobody.
================
*/
func TestTeamMatchRewardsTheChestsOfItsMode(t *testing.T) {
	mode := classicmenu.Mode{RewardAll: "ITEM_BATTLE", RewardWinner: "ITEM_VICTORY"}
	if got := battlegroundRewards(mode, true); len(got) != 2 || got[0] != "ITEM_BATTLE" || got[1] != "ITEM_VICTORY" {
		t.Errorf("a winner is handed %v", got)
	}
	if got := battlegroundRewards(mode, false); len(got) != 1 || got[0] != "ITEM_BATTLE" {
		t.Errorf("a loser is handed %v", got)
	}
	if got := battlegroundRewards(classicmenu.Mode{}, true); len(got) != 0 {
		t.Errorf("a mode without rewards hands out %v", got)
	}

	r := newTeamMatchRig(t)
	match := r.start(t)
	match.tdm.mode.RewardAll, match.tdm.mode.RewardWinner = "ITEM_BATTLE", "ITEM_VICTORY"
	alpha, bravo := r.players[0], r.players[1]
	r.rt.recordFlagWarDeath(testDivision, bravo, alpha, r.now.UnixMilli())
	match.mu.Lock()
	r.rt.teamMatchEnd(match, r.now.UnixMilli())
	work, _ := r.rt.teamMatchDrain(match, true)
	match.mu.Unlock()
	if len(work.rewards) != 4 || len(work.rewards["Alpha"]) != 2 || len(work.rewards["Carol"]) != 2 ||
		len(work.rewards["Bravo"]) != 1 || work.rewards["Delta"][0] != "ITEM_BATTLE" {
		t.Fatalf("rewards after a win of team 0: %+v", work.rewards)
	}
	// The winners who stayed, and nobody else, earn the PvP rank's win bonus.
	won := map[string]bool{}
	for _, bonus := range work.rankBonuses {
		if bonus.kind == pvprank.GainWin {
			won[bonus.name] = true
		}
	}
	if len(won) != 2 || !won["Alpha"] || !won["Carol"] {
		t.Errorf("the win bonus went to %v, want Alpha and Carol", won)
	}

	void := newTeamMatchRig(t)
	cancelled := void.start(t)
	cancelled.tdm.mode.RewardAll = "ITEM_BATTLE"
	cancelled.mu.Lock()
	cancelled.tdm.cancelled = true
	void.rt.teamMatchEnd(cancelled, void.now.UnixMilli())
	none, _ := void.rt.teamMatchDrain(cancelled, true)
	cancelled.mu.Unlock()
	if len(none.rewards) != 0 {
		t.Errorf("a cancelled match rewards %+v", none.rewards)
	}
	if len(none.rankBonuses) != 0 {
		t.Errorf("a cancelled match pays the PvP rank %+v", none.rankBonuses)
	}
}

/*
================
TestTeamMatchBarsWhatWouldDisturbIt

Inside a match no grab pet is used and no stall is opened; outside it
neither rule holds.
================
*/
func TestTeamMatchBarsWhatWouldDisturbIt(t *testing.T) {
	r := newTeamMatchRig(t)
	alpha := r.players[0]
	if r.rt.pvpZoneBarsPickPet(testDivision, alpha) {
		t.Fatal("a player in town may not use a grab pet")
	}
	r.start(t)
	if !r.rt.pvpZoneBarsPickPet(testDivision, alpha) {
		t.Error("a grab pet may be used inside the match")
	}
	out := r.rt.HandleStallCreate(testDivision, alpha, wire.NewWriter(16).WStr("Shop").Payload())
	if len(out.Frames) != 2 || out.Frames[0].Opcode != wire.OpStallCreateResult {
		t.Errorf("opening a stall inside the match answered %+v", out.Frames)
	}
	if r.rt.Stalls.Keeping(testDivision, alpha.Name) {
		t.Error("a stall was opened inside the match")
	}
}

/*
================
TestTeamMatchNewEntryLeavesTheMatch

A socket that resumes its own session stays in the match. A new entry of
the character, while the old page still holds him or after it is gone,
takes him out to where he came from, alive and without his team.
================
*/
func TestTeamMatchNewEntryLeavesTheMatch(t *testing.T) {
	r := newTeamMatchRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	inside := func(c *enterworld.Character) bool {
		return instance.ID(domain.CharacterWorldInstance(c)) == match.lease.ID
	}
	key := simulation.WorldKey(testDivision, alpha.Name)
	owner, held := r.rt.characterAdmissions.Load(key)
	if !held {
		t.Fatal("fixture: the rig admits no session for its players")
	}
	session := owner.(populationAdmission).session
	unlock := r.rt.lockDivision(testDivision)
	r.rt.teamMatchLoginHomeLocked(testDivision, alpha.Name, session)
	unlock()
	if !inside(alpha) || alpha.EventTeam() != 0 {
		t.Fatal("a resumed socket took its player out of the match")
	}
	// The page is reloaded: another session enters the same character.
	r.rt.recordFlagWarDeath(testDivision, alpha, bravo, r.now.UnixMilli())
	dead := int64(0)
	alpha.CurrentHP = &dead
	unlock = r.rt.lockDivision(testDivision)
	r.rt.teamMatchLoginHomeLocked(testDivision, alpha.Name, session+1000)
	unlock()
	if inside(alpha) || alpha.EventTeam() != 0xff || !enterworld.CharacterAlive(alpha) {
		t.Fatalf("after a new entry: inside %v, team %d, alive %v", inside(alpha), alpha.EventTeam(), enterworld.CharacterAlive(alpha))
	}
	// Nobody holds Bravo any more (his page is long gone): his record alone is put right.
	r.rt.characterAdmissions.Delete(simulation.WorldKey(testDivision, bravo.Name))
	unlock = r.rt.lockDivision(testDivision)
	r.rt.teamMatchLoginHomeLocked(testDivision, bravo.Name, 77)
	unlock()
	if inside(bravo) || bravo.EventTeam() != 0xff || bravo.World.InstanceReturn != nil {
		t.Fatalf("a character nobody holds stayed in the match: inside %v, team %d", inside(bravo), bravo.EventTeam())
	}
	// A player in town is nobody's business.
	unlock = r.rt.lockDivision(testDivision)
	r.rt.teamMatchLoginHomeLocked(testDivision, alpha.Name, 5)
	unlock()
}

/*
================
TestTeamMatchPutsTheGrabPetAway

Before the teleport a grab pet that is out is put away; the attack pets
stay out, and a second call finds nothing to do.
================
*/
func TestTeamMatchPutsTheGrabPetAway(t *testing.T) {
	rt, _, c, _, attackGID := companionTargetsFixture(t)
	const grabGID = uint32(60003)
	c.MissionInventory = append(c.MissionInventory, enterworld.InventoryRow{
		Slot: 22, RefObjID: 63, Codename: "ITEM_COS_GRAB",
		Summon: &enterworld.CharacterCOS{GID: grabGID, RefObjID: 9, Codename: "PET_GRAB", Level: 1, CurrentHP: 100, StateFlags: 1, Summoned: true},
	})
	var pushed []wire.Frame
	rt.PushCharacterFrames = func(_, _ string, frames []wire.Frame) { pushed = append(pushed, frames...) }
	rt.teamMatchPackGrabPet(testDivision, c.Name)
	summoned := map[uint32]bool{}
	for _, row := range c.MissionInventory {
		if row.Summon != nil {
			summoned[row.Summon.GID] = row.Summon.Summoned
		}
	}
	if summoned[grabGID] || !summoned[attackGID] || c.ActiveCOS == nil || !c.ActiveCOS.Summoned {
		t.Fatalf("after packing: grab %v, attack %v, active %+v", summoned[grabGID], summoned[attackGID], c.ActiveCOS)
	}
	gone := false
	for _, frame := range pushed {
		if frame.Opcode == wire.OpObjectDespawn {
			gone = true
		}
	}
	if !gone {
		t.Error("the owner was not told that his grab pet is gone")
	}
	pushed = nil
	rt.teamMatchPackGrabPet(testDivision, c.Name)
	if len(pushed) != 0 {
		t.Errorf("a second call sent %d frames", len(pushed))
	}
}
