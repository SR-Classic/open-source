/*
===========================================================================

conquest_test.go - Conquest: the field, capturing, the score, the end

===========================================================================
*/
package action

import (
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// The field of the tests: a start for each team in two regions, a middle
// point that belongs to nobody and one point each team owns at the start.
const (
	conquestTestMode   = "1|30|1|10|Conquest|icon/a.ddj|CONQUEST|2|4|0|0|20|140|ANY"
	conquestTestPoints = "1|30|START|1||31448|41|1210|1073|0;1|30|START|2||31447|1044|1154|25|0;" +
		"1|30|POINT|0|Mid|31447|1845|1199|65|150;1|30|POINT|1|Red|31447|1564|1197|660|100;1|30|POINT|2|Blue|31447|1084|1197|150|100"
)

// newConquestRig is the deathmatch rig with one Conquest mode instead:
// Alpha and Carol are team 0, Bravo and Delta team 1.
func newConquestRig(t *testing.T) *teamMatchRig {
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
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Battleground"), lobbyTestTable(conquestTestMode))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	if err := battleground.UsePoints(lobbyTestTable(conquestTestPoints)); err != nil {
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

// stand puts a participant at a pose for the next conquest tick, alive.
func conquestStand(match *flagWarMatch, c *enterworld.Character, pose simulation.Spawn) {
	p := match.participants[c.ID]
	p.lastSpawn, p.hasPose, p.dead = pose, true, false
}

// The middle point of the test field, and a place far from every point.
var (
	conquestTestMid  = simulation.Spawn{RegionID: 31447, X: 1845, Y: 1199, Z: 65}
	conquestTestAway = simulation.Spawn{RegionID: 31447, X: 300, Y: 1199, Z: 1500}
)

/*
================
TestConquestStartsOnItsFieldInItsOwnWorld

The players land on their team's start, in a layer of the field world,
and keep their team there; the first board carries the three points, the
two the table gives a team already owned, and the goal.
================
*/
func TestConquestStartsOnItsFieldInItsOwnWorld(t *testing.T) {
	r := newConquestRig(t)
	match := r.start(t)
	if match.arena == nil || match.tdm.conquest == nil || match.arena.definition != instance.BattlegroundFieldWorld {
		t.Fatalf("the match is no Conquest on the field world: arena %+v", match.arena)
	}
	for index, c := range r.players {
		want := uint16(31448)
		if index%2 == 1 {
			want = 31447
		}
		if c.World == nil || c.World.Spawn == nil || c.World.Spawn.RegionID == nil || uint16(*c.World.Spawn.RegionID) != want {
			t.Errorf("%s does not stand on the start of team %d", c.Name, index%2)
		}
		if c.EventTeam() != uint8(index%2) {
			t.Errorf("%s wears team %d on the field, want %d", c.Name, c.EventTeam(), index%2)
		}
	}
	board := r.boards(t, time.Second)[r.players[0].ID]
	if board.Goal != conquestGoal || len(board.Points) != 3 || board.Points[0].Name != "Mid" || board.Points[0].Owner != conquestNobody ||
		board.Points[1].Owner != 0 || board.Points[2].Owner != 1 || board.Points[0].Radius != 150 || board.Points[0].NeedMs != conquestCaptureMs {
		t.Fatalf("first board: goal %d, points %+v", board.Goal, board.Points)
	}
}

/*
================
TestConquestCapturesAPointAfterTenSecondsAlone

A team alone in a point takes it after the capture time; the other team
stepping in holds the count, and stepping out starts it again.
================
*/
func TestConquestCapturesAPointAfterTenSecondsAlone(t *testing.T) {
	r := newConquestRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	match.mu.Lock()
	defer match.mu.Unlock()
	state := match.tdm.conquest
	mid := &state.points[0]
	now := r.now.UnixMilli()
	state.lastMs = now
	for _, c := range r.players {
		conquestStand(match, c, conquestTestAway)
	}
	conquestStand(match, alpha, conquestTestMid)
	step := func(ms int64) {
		now += ms
		match.conquestTick(now)
	}
	step(1000)
	if mid.taker != 0 || mid.progressMs != 1000 || mid.owner != conquestNobody || mid.contested {
		t.Fatalf("after one second alone: %+v", *mid)
	}
	// An opponent steps in: contested, the count waits.
	conquestStand(match, bravo, conquestTestMid)
	step(1000)
	step(1000)
	if !mid.contested || mid.progressMs != 1000 {
		t.Fatalf("with both teams inside: %+v", *mid)
	}
	if board := match.conquestBoard(match.participants[bravo.ID]); !board[0].Contested || !board[0].Inside || board[1].Inside {
		t.Errorf("the opponent's board of a contested point: %+v", board)
	}
	// He leaves again: the count goes on to the end.
	conquestStand(match, bravo, conquestTestAway)
	for range 8 {
		step(1000)
	}
	if mid.owner != conquestNobody || mid.progressMs != 9000 {
		t.Fatalf("one second short of the capture: %+v", *mid)
	}
	step(1000)
	if mid.owner != 0 || mid.taker != conquestNobody || mid.progressMs != 0 {
		t.Fatalf("after ten seconds alone: %+v", *mid)
	}
	// Who stood in the point when it was taken has a capture; his team
	// mate elsewhere and the opponent have none.
	captures := func(c *enterworld.Character) int { return match.tdm.players[c.ID].row.Captures }
	if captures(alpha) != 1 || captures(r.players[2]) != 0 || captures(bravo) != 0 {
		t.Errorf("captures: Alpha %d, Carol %d, Bravo %d", captures(alpha), captures(r.players[2]), captures(bravo))
	}
	if notes := match.tdm.rankBonuses; len(notes) != 1 || notes[0].name != alpha.Name || notes[0].kind != pvprank.GainPoint {
		t.Errorf("the capture left the PvP rank %+v, want the point bonus of who stood in it", notes)
	}
	// Stepping out before the time is up loses the count; a dead player
	// and one standing far below the point do not count.
	conquestStand(match, alpha, conquestTestAway)
	conquestStand(match, bravo, conquestTestMid)
	step(1000)
	conquestStand(match, bravo, conquestTestAway)
	step(1000)
	if mid.owner != 0 || mid.taker != conquestNobody || mid.progressMs != 0 {
		t.Fatalf("after the taker stepped out: %+v", *mid)
	}
	below := conquestTestMid
	below.Y -= conquestHeightReach + 50
	conquestStand(match, bravo, below)
	step(1000)
	conquestStand(match, bravo, conquestTestMid)
	match.participants[bravo.ID].dead = true
	step(1000)
	if mid.taker != conquestNobody || mid.inside != [2]int{} {
		t.Fatalf("a player below the point or dead in it counted: %+v", *mid)
	}
}

/*
================
TestConquestPaysAPointASecondForEveryOwnedPoint

Each owned point gives its team one point a second, and a stalled tick
pays no more than its cap.
================
*/
func TestConquestPaysAPointASecondForEveryOwnedPoint(t *testing.T) {
	r := newConquestRig(t)
	match := r.start(t)
	match.mu.Lock()
	defer match.mu.Unlock()
	state := match.tdm.conquest
	now := r.now.UnixMilli()
	state.lastMs = now
	for _, c := range r.players {
		conquestStand(match, c, conquestTestAway)
	}
	state.points[0].owner = 0 // team 0 holds the middle and its own point
	for range 5 {
		now += 1000
		match.conquestTick(now)
	}
	if state.score != [2]int{10, 5} {
		t.Fatalf("after five seconds with two points against one: %v", state.score)
	}
	now += 60_000
	match.conquestTick(now)
	if want := [2]int{10 + 2*int(conquestStepCapMs/1000), 5 + int(conquestStepCapMs/1000)}; state.score != want {
		t.Fatalf("a stalled tick paid %v, want %v", state.score, want)
	}
	if match.tdm.score() != state.score {
		t.Error("the board's score is not the Conquest's")
	}
}

/*
================
TestConquestEndsAtTheGoal

The first team at the goal wins at once, whatever the kills say, and the
players are taken home.
================
*/
func TestConquestEndsAtTheGoal(t *testing.T) {
	r := newConquestRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	r.rt.recordFlagWarDeath(testDivision, alpha, bravo, r.now.UnixMilli())
	match.mu.Lock()
	match.tdm.conquest.score = [2]int{conquestGoal - 1, 3}
	match.tdm.conquest.points[2].owner = conquestNobody
	match.mu.Unlock()
	r.boards(t, time.Second)
	r.boards(t, time.Second)
	if r.rt.flagWarMatchFor(testDivision) != nil {
		t.Fatal("the match runs on past the goal")
	}
	if match.winner != 0 {
		t.Errorf("winner %d, want team 0 by points although team 1 has the kill", match.winner)
	}
	for _, c := range r.players {
		if c.EventTeam() != 0xff {
			t.Errorf("%s still wears a team in town", c.Name)
		}
	}
}
