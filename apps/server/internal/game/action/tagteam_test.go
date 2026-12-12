/*
===========================================================================

tagteam_test.go - Tag Team: rounds, the dead who stay down, the result

===========================================================================
*/
package action

import (
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/instance"
)

// The mode of the tests: four players, no respawn, no resurrection by a
// team mate; and its two starts.
const (
	tagTeamTestMode   = "1|40|1|10|Tag Team|icon/a.ddj|TAGTEAM|2|4|0|0|20|140|ANY|Two against two.|xxx|xxx|0|0"
	tagTeamTestPoints = "1|40|START|1||31194|450|592|1470|0;1|40|START|2||31194|1730|596|1470|0"
)

// newTagTeamRig is the deathmatch rig with one Tag Team mode instead:
// Alpha and Carol are team 0, Bravo and Delta team 1.
func newTagTeamRig(t *testing.T) *teamMatchRig {
	t.Helper()
	if err := instance.RegisterPortOnly(instance.BattlegroundDefinitions()); err != nil {
		t.Fatalf("RegisterPortOnly: %v", err)
	}
	players := []*enterworld.Character{
		flagWarPlayer(1, "Alpha", 60), flagWarPlayer(2, "Bravo", 60), flagWarPlayer(3, "Carol", 60), flagWarPlayer(4, "Delta", 60),
	}
	rig := newFlagWarMatchRuntime(t, players...)
	menu, err := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Battleground"), lobbyTestTable(tagTeamTestMode))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	if err := battleground.UsePoints(lobbyTestTable(tagTeamTestPoints)); err != nil {
		t.Fatalf("UsePoints: %v", err)
	}
	menu.UseBattleground(battleground)
	rig.rt.ClassicMenu = menu
	t.Setenv(EnvBattleground, "on")
	if err := rig.rt.ConfigureBattleground(); err != nil || !rig.rt.BattlegroundOn {
		t.Fatalf("ConfigureBattleground: %v, on %v", err, rig.rt.BattlegroundOn)
	}
	out := &teamMatchRig{rt: rig.rt, rig: rig, now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC), players: players}
	rig.rt.Now = func() time.Time { return out.now }
	rig.rt.teamMatchDeal = func([]battlegroundMember) {}
	rig.rt.PartyDismiss = func(string, string) bool { return true }
	out.mode = battleground.Modes(1)[0]
	return out
}

// tagTeamLife sets who is alive for the next tick of the round engine.
func tagTeamLife(match *flagWarMatch, dead map[*enterworld.Character]bool, players []*enterworld.Character) {
	for _, c := range players {
		match.participants[c.ID].dead = dead[c]
	}
}

/*
================
TestTagTeamRoundsDecideTheMatch

The match begins in a pause; a team with nobody alive loses the round; a
round that runs out goes to the side with more alive, and to nobody when
they are as many. A decided round stands for a moment with its line
before the players are sent back, and the last round's moment ends the
match.
================
*/
func TestTagTeamRoundsDecideTheMatch(t *testing.T) {
	r := newTagTeamRig(t)
	match := r.start(t)
	alpha, bravo, carol, delta := r.players[0], r.players[1], r.players[2], r.players[3]
	match.mu.Lock()
	defer match.mu.Unlock()
	state := match.tdm.tag
	if state == nil || state.round != 1 || state.phase != tagTeamPause || match.arena == nil {
		t.Fatalf("the match does not begin in the pause before round one: %+v", state)
	}
	now := r.now.UnixMilli()
	none := map[*enterworld.Character]bool{}
	// Nothing is decided in the pause, even with a team down.
	tagTeamLife(match, map[*enterworld.Character]bool{bravo: true, delta: true}, r.players)
	if match.tagTeamTick(now+1000) || state.wins != [2]int{} {
		t.Fatalf("a round was decided in the pause: %+v", state)
	}
	tagTeamLife(match, none, r.players)
	now += tagTeamPauseMs
	if match.tagTeamTick(now) || state.phase != tagTeamFight || state.phaseEndsMs != now+tagTeamRoundMs {
		t.Fatalf("the pause did not turn into round one: %+v", state)
	}
	// Round one runs out with two against one alive: team 0 takes it.
	tagTeamLife(match, map[*enterworld.Character]bool{bravo: true}, r.players)
	if match.tagTeamTick(now + 1000); state.phase != tagTeamFight {
		t.Fatal("one death ended the round")
	}
	now += tagTeamRoundMs
	if match.tagTeamTick(now) || state.wins != [2]int{1, 0} || state.phase != tagTeamVerdict || state.round != 1 {
		t.Fatalf("after round one on time: %+v", state)
	}
	// The decided round stands: its line is on the board, nobody is sent anywhere yet, nobody can be struck.
	board := match.teamMatchBoard(match.participants[bravo.ID], now+1000)
	if board.Notice != "Team Red won this round" || !board.Down || board.PauseMs != 0 || len(match.tdm.resets) != 0 {
		t.Fatalf("the board of a decided round: %+v, resets %v", board, match.tdm.resets)
	}
	if match.tdm.players[alpha.ID].shieldUntilMs != state.phaseEndsMs {
		t.Error("the survivors of a decided round can be struck")
	}
	if said := match.tagTeamAnnounce(); len(said) != 4 || match.tagTeamAnnounce() != nil {
		t.Errorf("the round's line went to %d players, or went twice", len(said))
	}
	if match.tagTeamTick(now + tagTeamVerdictMs - 1); state.phase != tagTeamVerdict {
		t.Fatal("the decided round did not stand its time")
	}
	now += tagTeamVerdictMs
	if match.tagTeamTick(now) || state.round != 2 || state.phase != tagTeamPause {
		t.Fatalf("after the verdict of round one: %+v", state)
	}
	if len(match.tdm.resets) != 4 || match.tdm.players[bravo.ID].shieldUntilMs != state.phaseEndsMs {
		t.Fatalf("the players are not sent back to their starts behind a shield: resets %v", match.tdm.resets)
	}
	board = match.teamMatchBoard(match.participants[alpha.ID], now)
	if board.Round != 2 || board.Rounds != tagTeamRounds || board.PauseMs != tagTeamPauseMs || board.Score != [2]int{1, 0} ||
		board.RemainingMs != tagTeamPauseMs+tagTeamRoundMs || board.Notice != "" {
		t.Fatalf("the board of the pause: %+v", board)
	}
	// Round two runs out with as many alive on each side: nobody's.
	tagTeamLife(match, none, r.players)
	now += tagTeamPauseMs
	match.tagTeamTick(now)
	now += tagTeamRoundMs
	match.tagTeamTick(now)
	if state.wins != [2]int{1, 0} || state.verdict != tagTeamRoundDraw {
		t.Fatalf("after a drawn round two: %+v", state)
	}
	now += tagTeamVerdictMs
	if match.tagTeamTick(now) || state.round != 3 {
		t.Fatalf("round three did not follow a drawn round: %+v", state)
	}
	// Round three: team 0 is wiped out at once. One round each after three rounds: a draw, once the round has stood.
	now += tagTeamPauseMs
	match.tagTeamTick(now)
	tagTeamLife(match, map[*enterworld.Character]bool{alpha: true, carol: true}, r.players)
	if board := match.teamMatchBoard(match.participants[alpha.ID], now+500); !board.Down || board.RespawnMs != 0 {
		t.Errorf("a dead player's board inside a round: down %v, respawn %d", board.Down, board.RespawnMs)
	}
	if match.tagTeamTick(now+1000) || state.wins != [2]int{1, 1} {
		t.Fatalf("the third round was not decided, or ended the match without standing: %+v", state)
	}
	if !match.tagTeamTick(now+1000+tagTeamVerdictMs) || match.tdm.score() != [2]int{1, 1} {
		t.Fatalf("the third round did not end the match: %+v", state)
	}
}

/*
================
TestTagTeamEndsWhenATeamHasTwoRounds

Two rounds for one team end the match before the third.
================
*/
func TestTagTeamEndsWhenATeamHasTwoRounds(t *testing.T) {
	r := newTagTeamRig(t)
	match := r.start(t)
	alpha, carol := r.players[0], r.players[2]
	match.mu.Lock()
	defer match.mu.Unlock()
	state := match.tdm.tag
	now := r.now.UnixMilli()
	for round := 1; round <= 2; round++ {
		now += tagTeamPauseMs
		tagTeamLife(match, map[*enterworld.Character]bool{}, r.players)
		match.tagTeamTick(now)
		tagTeamLife(match, map[*enterworld.Character]bool{alpha: true, carol: true}, r.players)
		now += 1000
		if match.tagTeamTick(now) || state.wins[1] != round {
			t.Fatalf("round %d: %+v", round, state)
		}
		now += tagTeamVerdictMs
		if decided := match.tagTeamTick(now); decided != (round == 2) {
			t.Fatalf("after round %d the match is over: %v (%+v)", round, decided, state)
		}
	}
	if state.wins != [2]int{0, 2} || state.round != 2 {
		t.Fatalf("two rounds for team 1 did not end the match in round two: %+v", state)
	}
}

/*
================
TestTeamMatchesBringTheirDeadBackThemselves

Inside a running team match the dead player's own revive is refused, in
every mode and at every moment: only the match brings him back. A Tag
Team lets no team mate resurrect him and never revives him inside a
round; a deathmatch lets a team mate resurrect him and revives him after
its wait.
================
*/
func TestTeamMatchesBringTheirDeadBackThemselves(t *testing.T) {
	r := newTagTeamRig(t)
	match := r.start(t)
	alpha := r.players[0]
	if !r.rt.teamMatchBarsRevive(testDivision, alpha) || !r.rt.teamMatchBarsRebirth(testDivision, alpha) {
		t.Fatal("a Tag Team lets its dead be resurrected, or revive themselves")
	}
	match.mu.Lock()
	match.tagTeamTick(r.now.UnixMilli() + tagTeamPauseMs)
	match.mu.Unlock()
	dead := int64(0)
	alpha.CurrentHP = &dead
	out := r.rt.HandleLocalRebirth(testDivision, alpha, []byte{wire.RebirthAtSpecifiedPoint})
	if enterworld.CharacterAlive(alpha) || out.DiagnosticRefusal == "" {
		t.Errorf("a dead player revived himself inside a round: %+v", out)
	}
	// The match tick lets him lie, however long.
	r.now = r.now.Add(time.Duration(tagTeamPauseMs) * time.Millisecond)
	for range 4 {
		r.boards(t, 20*time.Second)
	}
	if enterworld.CharacterAlive(alpha) || len(match.tdm.revives) != 0 {
		t.Error("the tick revived a dead player of a Tag Team")
	}
	// The match's own revive is not refused: it marks itself.
	match.mu.Lock()
	match.tdm.reviving = map[string]bool{alpha.Name: true}
	match.mu.Unlock()
	if r.rt.teamMatchBarsRebirth(testDivision, alpha) {
		t.Error("the match's own revive is refused")
	}

	// A deathmatch: a team mate may resurrect, the player himself may not revive, the match does it.
	tdm := newTeamMatchRig(t)
	tdm.start(t)
	bravo := tdm.players[1]
	if tdm.rt.teamMatchBarsRevive(testDivision, bravo) {
		t.Error("a deathmatch lets no team mate resurrect its dead")
	}
	bravo.CurrentHP = &dead
	early := tdm.rt.HandleLocalRebirth(testDivision, bravo, []byte{wire.RebirthAtSpecifiedPoint})
	if enterworld.CharacterAlive(bravo) || early.DiagnosticRefusal == "" {
		t.Errorf("a dead player of a deathmatch revived himself before the wait: %+v", early)
	}
	tdm.rt.teamMatchRevive(testDivision, bravo.Name)
	if !enterworld.CharacterAlive(bravo) {
		t.Error("the match could not bring its dead player back")
	}
	// Outside a match nothing of this holds.
	town := newTeamMatchRig(t)
	if town.rt.teamMatchBarsRebirth(testDivision, town.players[0]) {
		t.Error("a player in town is kept from reviving")
	}
}
