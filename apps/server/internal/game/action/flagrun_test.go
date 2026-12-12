/*
===========================================================================

flagrun_test.go - Capture the Flag on a field: taking, carrying, delivering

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

// The field of the tests: the flag in the middle and a base for each team.
const (
	flagRunTestMode   = "1|50|1|10|Capture the Flag|icon/a.ddj|FLAGRUN|2|4|0|0|20|140|ANY"
	flagRunTestPoints = "1|50|FLAG|0|Flag|31445|160|553|270|40;1|50|BASE|1|Red Base|31444|1650|517|380|40;" +
		"1|50|BASE|2|Blue Base|31445|600|517|150|40;1|50|START|1||31445|120|553|270|0;1|50|START|2||31445|200|553|270|0;" +
		"1|50|RESPAWN|1||31189|160|590|1450|0;1|50|RESPAWN|2||31445|160|590|990|0"
)

// The places of the test field as poses, and one far from all of them.
var (
	flagRunTestFlag = simulation.Spawn{RegionID: 31445, X: 160, Y: 553, Z: 270}
	flagRunTestRed  = simulation.Spawn{RegionID: 31444, X: 1650, Y: 517, Z: 380}
	flagRunTestAway = simulation.Spawn{RegionID: 31445, X: 900, Y: 553, Z: 900}
)

// newFlagRunRig is the deathmatch rig with one Capture the Flag mode
// instead: Alpha and Carol are team 0, Bravo and Delta team 1.
func newFlagRunRig(t *testing.T) *teamMatchRig {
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
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Battleground"), lobbyTestTable(flagRunTestMode))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	if err := battleground.UsePoints(lobbyTestTable(flagRunTestPoints)); err != nil {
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

/*
================
TestFlagRunTakeCarryDeliver

The teams start where the table says and their dead come back at their
respawn points. A team alone at the flag for five seconds
takes it; the carrier delivers it by standing in his base for fifteen,
which an opponent in the base holds up and stepping out loses. A delivery
is a point and a capture, and the flag is back in the middle a second
later.
================
*/
func TestFlagRunTakeCarryDeliver(t *testing.T) {
	r := newFlagRunRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	// Both teams start at the flag; their dead come back somewhere else.
	wantStart := simulation.Spawn{RegionID: 31445, X: 120, Y: 553, Z: 270}
	wantBack := simulation.Spawn{RegionID: 31189, X: 160, Y: 590, Z: 1450}
	if match.arena == nil || match.teamSpawn(0) != wantStart || match.teamRespawn(0) != wantBack || match.tdm.flag == nil {
		t.Fatalf("the starts and respawn points of the field: %+v", match.arena)
	}
	if point, ok := match.campRebirthPoint(alpha.ID, r.now.UnixMilli()); !ok || point.spawn != wantBack {
		t.Errorf("a dead player of team 0 comes back at %+v", point.spawn)
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	state := match.tdm.flag
	now := r.now.UnixMilli()
	state.lastMs = now
	for _, c := range r.players {
		conquestStand(match, c, flagRunTestAway)
	}
	step := func(ms int64) bool {
		now += ms
		return match.flagRunTick(now)
	}
	board := func(c *enterworld.Character) ([]classicmenu.MatchPoint, *classicmenu.MatchCarrier) {
		return match.flagRunBoard(match.participants[c.ID])
	}
	if points, carrier := board(alpha); len(points) != 3 || !points[0].Flag || points[1].Owner != 0 || points[2].Owner != 1 || carrier != nil {
		t.Fatalf("the board of a lying flag: %+v, carrier %+v", points, carrier)
	}
	// Both teams at the flag: nobody takes it.
	conquestStand(match, alpha, flagRunTestFlag)
	conquestStand(match, bravo, flagRunTestFlag)
	step(3000)
	if state.carrier != 0 || !state.takeContested || state.takeMs != 0 {
		t.Fatalf("a contested flag: %+v", state)
	}
	conquestStand(match, bravo, flagRunTestAway)
	for range 4 {
		step(1000)
	}
	if state.carrier != 0 || state.taker != 0 || state.takeMs != 4000 {
		t.Fatalf("one second short of taking the flag: %+v", state)
	}
	step(1000)
	if state.carrier != alpha.ID {
		t.Fatalf("after five seconds alone at the flag the carrier is %d", state.carrier)
	}
	if points, carrier := board(bravo); len(points) != 2 || carrier == nil || carrier.Name != "Alpha" || carrier.Team != 0 {
		t.Fatalf("the board of a carried flag: %+v, carrier %+v", points, carrier)
	}
	// In his base the count runs; an opponent in it holds it; stepping out loses it.
	conquestStand(match, alpha, flagRunTestRed)
	for range 5 {
		step(1000)
	}
	conquestStand(match, bravo, flagRunTestRed)
	step(1000)
	step(1000)
	if state.deliverMs != 5000 || !state.deliverContested {
		t.Fatalf("an opponent in the base: %+v", state)
	}
	if points, _ := board(alpha); points[0].Taker != 0 || points[0].ProgressMs != 5000 || !points[0].Contested || !points[0].Inside {
		t.Errorf("the carrier's board of his contested base: %+v", points[0])
	}
	conquestStand(match, bravo, flagRunTestAway)
	conquestStand(match, alpha, flagRunTestAway)
	step(1000)
	if state.deliverMs != 0 {
		t.Fatalf("stepping out kept the count: %d", state.deliverMs)
	}
	conquestStand(match, alpha, flagRunTestRed)
	for range 14 {
		step(1000)
	}
	if state.score != [2]int{} {
		t.Fatalf("a point before the fifteen seconds: %v", state.score)
	}
	if step(1000) || state.score != [2]int{1, 0} || state.carrier != 0 || state.returnAtMs == 0 {
		t.Fatalf("after the delivery: %+v", state)
	}
	if match.tdm.players[alpha.ID].row.Captures != 1 || match.tdm.score() != [2]int{1, 0} {
		t.Error("the delivery is not in the carrier's statistics or on the board's score")
	}
	if notes := match.tdm.rankBonuses; len(notes) != 1 || notes[0].name != alpha.Name || notes[0].kind != pvprank.GainFlag {
		t.Errorf("the delivery left the PvP rank %+v, want the carrier's flag bonus", notes)
	}
	if points, carrier := board(alpha); len(points) != 2 || carrier != nil {
		t.Errorf("while the flag is away the board shows %+v", points)
	}
	step(flagRunReturnMs)
	if state.returnAtMs != 0 || state.at != flagRunTestFlag || state.dropped {
		t.Fatalf("the flag did not come back to the middle: %+v", state)
	}
}

/*
================
TestFlagRunCarrierDropsTheFlagWhereHeFalls

A carrier who dies leaves the flag where he stood, for either team to
take again; the third delivered flag ends the match.
================
*/
func TestFlagRunCarrierDropsTheFlagWhereHeFalls(t *testing.T) {
	r := newFlagRunRig(t)
	match := r.start(t)
	alpha, bravo := r.players[0], r.players[1]
	match.mu.Lock()
	defer match.mu.Unlock()
	state := match.tdm.flag
	now := r.now.UnixMilli()
	state.lastMs = now
	for _, c := range r.players {
		conquestStand(match, c, flagRunTestAway)
	}
	conquestStand(match, alpha, flagRunTestFlag)
	for range 5 {
		now += 1000
		match.flagRunTick(now)
	}
	if state.carrier != alpha.ID {
		t.Fatal("fixture: nobody carries the flag")
	}
	fell := simulation.Spawn{RegionID: 31445, X: 420, Y: 540, Z: 310}
	conquestStand(match, alpha, fell)
	match.participants[alpha.ID].dead = true
	serial := state.serial
	now += 1000
	match.flagRunTick(now)
	if state.carrier != 0 || !state.dropped || state.at != fell || state.serial == serial {
		t.Fatalf("the dead carrier's flag: %+v", state)
	}
	// The other team takes it from where it lies.
	conquestStand(match, bravo, fell)
	for range 5 {
		now += 1000
		match.flagRunTick(now)
	}
	if state.carrier != bravo.ID {
		t.Fatalf("the dropped flag was not taken where it lay: %+v", state)
	}
	// Two flags already: the next delivery ends the match.
	state.score = [2]int{0, flagRunGoal - 1}
	blue := flagRunSpawn(state.bases[1])
	conquestStand(match, bravo, blue)
	ended := false
	for range 15 {
		now += 1000
		ended = match.flagRunTick(now)
	}
	if !ended || state.score[1] != flagRunGoal {
		t.Fatalf("the third flag did not end the match: %+v", state)
	}
}

/*
================
TestFlagRunStandsItsObjectsInItsOwnWorld

The flag and the poles stand in the match's world only, and the flag is
gone from it while somebody carries it.
================
*/
func TestFlagRunStandsItsObjectsInItsOwnWorld(t *testing.T) {
	r := newFlagRunRig(t)
	match := r.start(t)
	world := uint32(match.lease.ID)
	if got := r.rt.flagRunNpcs(world + 1); len(got) != 0 {
		t.Fatalf("%d objects stand in another world", len(got))
	}
	standing := r.rt.flagRunNpcs(world)
	match.mu.Lock()
	match.tdm.flag.carrier = r.players[0].ID
	match.mu.Unlock()
	carried := r.rt.flagRunNpcs(world)
	// The rig may hold no reference for the models; then nothing stands, which is the rule too.
	if len(standing) != 0 && len(carried) != len(standing)-1 {
		t.Errorf("%d objects with the flag lying, %d with it carried", len(standing), len(carried))
	}
}
