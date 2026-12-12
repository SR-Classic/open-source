/*
===========================================================================

tower_test.go - the Tower of Death's adapter: both settings

Off, nobody enters and nobody is held. On, a player gets his own arena
world, the floor's monsters stand at the floor's strength, the clock that
runs out takes him home alive, and a session that ends closes the climb.

===========================================================================
*/
package action

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/combat"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/tower"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

// towerTestHP is the reference health of the fixture's monster and
// towerTestBossHP of its boss.
const (
	towerTestHP     = 1000
	towerTestBossHP = 100000
)

// towerTestTable is the fixture's table: two floors without a boss.
const towerTestTable = "1|1|2|MOB_TOWER_TEST|12|300|150|0|30|xxx|100"

/*
================
towerFixture

A runtime with the tower open on a two-floor table (12 monsters at 300
percent health, 30 seconds a floor), the characters admitted to the world,
and every frame pushed to a player collected in the returned slice.
================
*/
func towerFixture(t *testing.T, characters ...*enterworld.Character) (*Runtime, *fakeClock, *[]wire.Frame) {
	t.Helper()
	return towerFixtureTable(t, towerTestTable, characters...)
}

/*
================
towerFixtureTable

towerFixture on a table of the caller's: one row, its cells separated by
"|". The shard knows the monster MOB_TOWER_TEST and the unique
MOB_TOWER_BOSS.
================
*/
func towerFixtureTable(t *testing.T, row string, characters ...*enterworld.Character) (*Runtime, *fakeClock, *[]wire.Frame) {
	t.Helper()
	rt, clock := newInstanceWorldRuntime(t, characters...)
	ref := monster.MonsterRef{RefObjID: 100, Codename: "MOB_TOWER_TEST", OriginalCodename: "MOB_CH_MANGNYANG", Level: 1, MaxHP: towerTestHP, CombatPinned: true,
		RewardActionPinned: true, RunSpeed: 60, ModelPath: "char/test.bsr", DefaultSkillIDs: [10]uint32{1}}
	boss := ref
	boss.RefObjID, boss.Codename, boss.MaxHP, boss.MonsterType = 101, "MOB_TOWER_BOSS", towerTestBossHP, 3
	refs := map[string]monster.MonsterRef{ref.Codename: ref, boss.Codename: boss}
	rt.Monsters = simulation.NewMonsterState(monster.TemplateFromParts(map[uint32]monster.MonsterRef{100: ref, 101: boss}, nil))
	floors, err := tower.Compile([][]string{strings.Split(row, "|")}, tower.Sources{Monster: func(codename string) bool {
		_, known := refs[codename]
		return known
	}})
	if err != nil {
		t.Fatal(err)
	}
	rt.tower = &towerRuntime{floors: floors, refs: refs,
		resolve: func(_ *enterworld.Character, at simulation.Spawn) (simulation.Spawn, bool) {
			at.RegionID = towerRegion
			return at, true
		}}
	pushed := &[]wire.Frame{}
	rt.PushCharacterFrames = func(_, _ string, frames []wire.Frame) { *pushed = append(*pushed, frames...) }
	for i, c := range characters {
		admitInstanceWorldCharacter(t, rt, c, uint64(i+1), instanceWorldTestStart)
	}
	return rt, clock, pushed
}

/*
================
towerStates

The climb states among pushed frames, in order.
================
*/
func towerStates(t *testing.T, frames []wire.Frame) []tower.State {
	t.Helper()
	var states []tower.State
	for _, frame := range frames {
		if frame.Opcode != tower.OpState {
			continue
		}
		var state tower.State
		if err := json.Unmarshal(frame.Payload, &state); err != nil {
			t.Fatal(err)
		}
		states = append(states, state)
	}
	return states
}

/*
================
TestTowerOffHoldsNobody
================
*/
func TestTowerOffHoldsNobody(t *testing.T) {
	c := instanceWorldTestCharacter(11, "NoTower")
	rt, clock := newInstanceWorldRuntime(t, c)
	admitInstanceWorldCharacter(t, rt, c, 1, instanceWorldTestStart)
	if rt.TowerOpen() || rt.towerHolds(testDivision, c) {
		t.Fatal("a shard without the switch runs a tower")
	}
	if frames := rt.enterTower(testDivision, c); frames != nil {
		t.Fatalf("entry without the switch answered %d frames", len(frames))
	}
	rt.advanceTower(clock.Now().UnixMilli())
	rt.forgetTower(testDivision, c.Name)
	if domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
		t.Fatal("the character left the open world")
	}
}

/*
================
TestTowerFloorStandsAtItsStrength

The player gets a world of his own; after the countdown the first wave
stands at the floor's health, and the display was told the floor and its
strength.
================
*/
func TestTowerFloorStandsAtItsStrength(t *testing.T) {
	a, b := instanceWorldTestCharacter(11, "Climber"), instanceWorldTestCharacter(12, "Other")
	rt, clock, _ := towerFixture(t, a, b)
	entry := rt.enterTower(testDivision, a)
	rt.enterTower(testDivision, b)
	ra, rb := rt.towerRunOf(testDivision, a), rt.towerRunOf(testDivision, b)
	if ra == nil || rb == nil || ra.lease.ID == rb.lease.ID {
		t.Fatal("two players did not get two worlds")
	}
	if !rt.towerHolds(testDivision, a) || rt.towerPopulation(testDivision, ra.lease) != ra {
		t.Fatal("the climb is not found by its player or its world")
	}
	states := towerStates(t, entry)
	if len(states) != 1 || states[0].Floor != 1 || states[0].HPPercent != 300 || states[0].CountdownMs != tower.FirstCountdownMs {
		t.Fatalf("entry state = %+v", states)
	}
	clock.now = clock.now.Add(tower.FirstCountdownMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	actors := rt.Monsters.PopulationInstances(testDivision, ra.lease, []uint16{ra.center.RegionID})
	if len(actors) != tower.OpeningSize {
		t.Fatalf("first group = %d monsters, want %d", len(actors), tower.OpeningSize)
	}
	// Every monster stands near the arena's centre, not around the player.
	reach := float64(towerSpawnRadius + (towerSpawnSteps-1)*towerSpawnStep)
	for _, actor := range actors {
		if away := math.Hypot(actor.Spawn.X-ra.center.X, actor.Spawn.Z-ra.center.Z); away > reach+1 || away < towerSpawnRadius-1 {
			t.Fatalf("a monster stands %.0f from the centre, want %d to %.0f", away, towerSpawnRadius, reach)
		}
	}
	// Every monster keeps running after the player at any distance: its
	// tactics row is the shard's, without the trace policy that would walk
	// it or call it off.
	for _, actor := range actors {
		if !actor.Nest.HasControls || actor.Nest.Controls.TraceEnabled() {
			t.Fatalf("a tower monster may still walk behind or give up a distant player: %+v", actor.Nest.Controls)
		}
	}
	for _, actor := range actors {
		if actor.CurrentHP != 3*towerTestHP || actor.DamagePercent() != 150 {
			t.Fatalf("monster stands at %d HP and %d percent damage, want %d and 150", actor.CurrentHP, actor.DamagePercent(), 3*towerTestHP)
		}
	}
	// Nothing follows without a kill; one kill brings two more.
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	if got := len(rt.Monsters.PopulationInstances(testDivision, ra.lease, []uint16{ra.center.RegionID})); got != tower.OpeningSize {
		t.Fatalf("%d monsters stand without a kill, want still %d", got, tower.OpeningSize)
	}
	ra.program.Kill()
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	if got := len(rt.Monsters.PopulationInstances(testDivision, ra.lease, []uint16{ra.center.RegionID})); got != tower.OpeningSize+tower.PerKill {
		t.Fatalf("after one kill %d monsters stand, want %d", got, tower.OpeningSize+tower.PerKill)
	}
}

/*
================
TestTowerClockTakesThePlayerHome

A floor not cleared in its time ends the climb: the player is back in the
open world, the display reads the result, and the arena world is closed.
================
*/
func TestTowerClockTakesThePlayerHome(t *testing.T) {
	c := instanceWorldTestCharacter(11, "TooSlow")
	rt, clock, pushed := towerFixture(t, c)
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if run == nil {
		t.Fatal("no climb")
	}
	clock.now = clock.now.Add(tower.FirstCountdownMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	clock.now = clock.now.Add(30 * time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	if rt.towerRunOf(testDivision, c) != nil || domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
		t.Fatal("the clock ran out and the player is still inside")
	}
	if c.World != nil && c.World.InstanceReturn != nil {
		t.Fatal("the way back was not taken off")
	}
	if _, live := rt.Monsters.PopulationLease(testDivision, run.lease.ID); live {
		t.Fatal("the arena world outlived its climb")
	}
	states := towerStates(t, *pushed)
	if len(states) == 0 || states[len(states)-1].Result != tower.ResultTime {
		t.Fatalf("last state = %+v, want the result %s", states, tower.ResultTime)
	}
	// A second climb starts from floor 1 in a new world.
	rt.enterTower(testDivision, c)
	if again := rt.towerRunOf(testDivision, c); again == nil || again.program.Floor != 1 {
		t.Fatal("the next climb did not start")
	}
}

/*
================
TestTowerForgetClosesTheClimb

A session that ends inside a climb: the character is saved on the point he
entered from, and nothing of the climb stays.
================
*/
func TestTowerForgetClosesTheClimb(t *testing.T) {
	c := instanceWorldTestCharacter(11, "Dropped")
	rt, _, _ := towerFixture(t, c)
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if run == nil {
		t.Fatal("no climb")
	}
	rt.ForgetCharacter(testDivision, c.Name)
	if rt.towerHolds(testDivision, c) || domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
		t.Fatal("the dropped player is still in the tower")
	}
	if c.World != nil && c.World.InstanceReturn != nil {
		t.Fatal("the way back was not taken off")
	}
	if _, held := rt.tower.byWorld.Load(instanceWorldKey{testDivision, run.lease.ID}); held {
		t.Fatal("the climb stayed on the books")
	}
}

/*
================
TestTowerCardOpensWithItsSwitch

The lobby's card of the tower: both settings. Off, the card says the tower
is closed, has no button, and a press takes nobody anywhere. On, it is
open and carries the Enter button; a press outside a town reads the
reason and stays out.
================
*/
func TestTowerCardOpensWithItsSwitch(t *testing.T) {
	c := instanceWorldTestCharacter(11, "CardReader")
	rt, _, _ := towerFixture(t, c)
	menu, _ := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Solo PvE"),
		lobbyTestTable("1|30|1|10|Tower of Death|icon/t.ddj|TOWER|1|1|0|0|1|140|ANY"))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	menu.UseBattleground(battleground)
	rt.ClassicMenu = menu
	card := rt.classicMenuLobby(testDivision, c, 1).Cards[0]
	if card.Status != classicMenuLobbyOpen || card.Action != classicMenuLobbyEnter || !card.Enabled {
		t.Errorf("the open tower's card is %+v", card)
	}
	inTown := rt.inTown(testDivision, c)
	frames := rt.classicMenuLobbyAct(testDivision, c, classicmenu.Entry{ID: 60}, 30)
	if inside := rt.towerHolds(testDivision, c); inside != inTown || len(frames) == 0 {
		t.Errorf("a press from town=%v left the player inside=%v with %d frames", inTown, inside, len(frames))
	}
	closed := instanceWorldTestCharacter(12, "ClosedReader")
	off, _ := newInstanceWorldRuntime(t, closed)
	admitInstanceWorldCharacter(t, off, closed, 1, instanceWorldTestStart)
	off.ClassicMenu = menu
	card = off.classicMenuLobby(testDivision, closed, 1).Cards[0]
	if card.Status != classicMenuLobbyClosed || card.Action != "" || card.Line != classicMenuLobbyTowerOff {
		t.Errorf("the closed tower's card is %+v", card)
	}
	off.classicMenuLobbyAct(testDivision, closed, classicmenu.Entry{ID: 60}, 30)
	if domain.CharacterWorldInstance(closed) != domain.DefaultWorldInstance {
		t.Error("a press on the closed tower moved the player")
	}
}

/*
================
TestTowerPowerupsAreTheArenas

A climb carries the Survival Arena's power-ups with no arena running:
every fifth kill owes an egg, a picked-up Damage Surge multiplies the
player's damage for its thirty seconds and for nobody else, the ambush
egg brings more of the floor's monsters at the floor's strength, and the
end of the climb takes every power-up with it.
================
*/
func TestTowerPowerupsAreTheArenas(t *testing.T) {
	a, b := instanceWorldTestCharacter(11, "Powered"), instanceWorldTestCharacter(12, "Bystander")
	rt, clock, _ := towerFixture(t, a, b)
	if rt.sookArena != nil {
		t.Fatal("the fixture must run without the Survival Arena")
	}
	formula := combat.Result{Damage: 100, PhysicalDamage: 60, MagicalDamage: 40}
	if got := rt.sookDamageBoost(testDivision, a.Name, formula, clock.Now().UnixMilli()); got != formula {
		t.Fatal("a player outside every mode holds a power-up")
	}
	rt.enterTower(testDivision, a)
	run := rt.towerRunOf(testDivision, a)
	if run == nil || rt.powerRun(testDivision, a) != run.powers || rt.powerRun(testDivision, b) != nil {
		t.Fatal("the climb's power-ups are not found by its player alone")
	}
	for range towerPowerupKills - 1 {
		run.program.Kill()
		rt.noteTowerKill(run)
	}
	if run.powers.powerupsOwed != 0 {
		t.Fatalf("%d eggs owed after %d kills", run.powers.powerupsOwed, towerPowerupKills-1)
	}
	run.program.Kill()
	rt.noteTowerKill(run)
	if run.powers.powerupsOwed != 1 {
		t.Fatalf("%d eggs owed after %d kills, want 1", run.powers.powerupsOwed, towerPowerupKills)
	}
	// A Damage Surge lying in the climb's world: only its player picks it up.
	item := rt.addCharacterGround(testDivision, a, grounditem.Item{ArenaPowerup: sookDamage, RefObjID: 9272, Codename: sookEgg, DroppedAt: clock.Now()})
	if out := rt.pickupSookPowerup(testDivision, simulation.WorldKey(testDivision, b.Name), b, item); len(out.Broadcast) != 0 {
		t.Fatal("a player outside the climb picked its power-up up")
	}
	if out := rt.pickupSookPowerup(testDivision, simulation.WorldKey(testDivision, a.Name), a, item); len(out.Broadcast) == 0 {
		t.Fatal("the climb's player could not pick his power-up up")
	}
	now := clock.Now().UnixMilli()
	boosted := rt.sookDamageBoost(testDivision, a.Name, formula, now)
	if boosted.Damage < 200 || boosted.Damage > 1000 || boosted.Damage%100 != 0 {
		t.Fatalf("Damage Surge made 100 damage %d, want 2x to 10x", boosted.Damage)
	}
	if got := rt.sookDamageBoost(testDivision, b.Name, formula, now); got != formula {
		t.Fatal("the surge reached a player outside the climb")
	}
	if got := rt.sookDamageBoost(testDivision, a.Name, formula, now+30000); got != formula {
		t.Fatal("the surge outlived its thirty seconds")
	}
	// The ambush egg: more of the floor's monsters, at the floor's strength.
	egg := rt.addCharacterGround(testDivision, a, grounditem.Item{ArenaPowerup: sookAmbush, RefObjID: 9272, Codename: sookEgg, DroppedAt: clock.Now()})
	rt.pickupSookPowerup(testDivision, simulation.WorldKey(testDivision, a.Name), a, egg)
	ambush := rt.Monsters.PopulationInstances(testDivision, run.lease, []uint16{run.center.RegionID})
	if len(ambush) != 10 {
		t.Fatalf("the ambush brought %d monsters, want 10", len(ambush))
	}
	for _, actor := range ambush {
		if actor.CurrentHP != 3*towerTestHP {
			t.Fatalf("an ambush monster stands at %d HP, want the floor's %d", actor.CurrentHP, 3*towerTestHP)
		}
	}
	// The clock runs out: nothing of the power-ups follows the player home.
	clock.now = clock.now.Add(tower.FirstCountdownMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	clock.now = clock.now.Add(31 * time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	if rt.towerHolds(testDivision, a) || rt.powerRun(testDivision, a) != nil {
		t.Fatal("the climb ended and its power-ups are still held")
	}
	if got := rt.sookDamageBoost(testDivision, a.Name, formula, now); got != formula {
		t.Fatal("the surge followed the player out of the tower")
	}
}

/*
================
TestTowerPowerupLiesWhereThePlayerCanWalk

A power-up near a pillar or the wall lies on a point its player can walk to
in a straight line; walled in on every side, it lies at his feet.
================
*/
func TestTowerPowerupLiesWhereThePlayerCanWalk(t *testing.T) {
	c := instanceWorldTestCharacter(11, "Cornered")
	rt, clock, _ := towerFixture(t, c)
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if run == nil {
		t.Fatal("the climb did not start")
	}
	now := clock.Now().UnixMilli()
	feet := rt.liveSpawn(simulation.WorldKey(testDivision, c.Name), c, now)
	run.powers.center.RegionID = feet.RegionID
	rt.tower.resolve = func(_ *enterworld.Character, at simulation.Spawn) (simulation.Spawn, bool) { return at, true }
	// Everything west of the player is wall: a walk there stops at the wall.
	rt.ConstrainMovement = func(_ string, from, to simulation.Spawn) (simulation.Spawn, *simulation.MoveError) {
		if to.X < from.X {
			return from, nil
		}
		return to, nil
	}
	for sequence := range 16 {
		run.powers.sequence = sequence
		spot := rt.sookPropSpot(run.powers, c, now)
		if spot.X < feet.X {
			t.Fatalf("power-up %d lies behind the wall at x %.1f, the player stands at %.1f", sequence, spot.X, feet.X)
		}
		if spot.X == feet.X && spot.Z == feet.Z {
			t.Fatalf("power-up %d lies at the feet although half the ground is free", sequence)
		}
	}
	rt.ConstrainMovement = func(_ string, from, _ simulation.Spawn) (simulation.Spawn, *simulation.MoveError) { return from, nil }
	if spot := rt.sookPropSpot(run.powers, c, now); spot.X != feet.X || spot.Z != feet.Z {
		t.Fatalf("walled in, the power-up lies at %.1f %.1f, want the player's feet %.1f %.1f", spot.X, spot.Z, feet.X, feet.Z)
	}
}

/*
================
TestTowerPowerupLooksLikeTheShardsItem

A power-up of the tower lies on the floor as the shard's own item when the
shard has one, as the arena's egg otherwise; the arena's own run always
keeps its egg.
================
*/
func TestTowerPowerupLooksLikeTheShardsItem(t *testing.T) {
	c := instanceWorldTestCharacter(11, "Looker")
	rt, _, _ := towerFixture(t, c)
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if run == nil {
		t.Fatal("no climb")
	}
	if got := rt.powerupItem(run.powers); got != sookEgg {
		t.Errorf("without the shard's item a power-up lies as %q, want the egg", got)
	}
	rt.tower.powerupItem = towerPowerupItem
	if got := rt.powerupItem(run.powers); got != towerPowerupItem {
		t.Errorf("with the shard's item a power-up lies as %q", got)
	}
	arena := &sookArenaRun{division: testDivision, name: "Elsewhere"}
	if got := rt.powerupItem(arena); got != sookEgg {
		t.Errorf("an arena run's power-up lies as %q, want the egg", got)
	}
}

/*
================
towerKillAll

Kills every monster that stands in the climb's arena and counts each for
the climb, as a player's last strike does. How many died.
================
*/
func towerKillAll(t *testing.T, rt *Runtime, run *towerRun) int {
	t.Helper()
	killed := 0
	for _, actor := range rt.Monsters.PopulationInstances(testDivision, run.lease, []uint16{run.center.RegionID}) {
		if actor.CurrentHP == 0 {
			continue
		}
		if _, ok := rt.Monsters.ApplyDamage(testDivision, actor.Gid, actor.CurrentHP); !ok {
			t.Fatal("a monster of the climb took no damage")
		}
		run.program.Kill()
		killed++
	}
	return killed
}

/*
================
towerClimbTo

Plays the climb until it rests, a boss stands or it is over, killing what
comes. The boss when one stands.
================
*/
func towerClimbTo(t *testing.T, rt *Runtime, clock *fakeClock, c *enterworld.Character, run *towerRun, boss bool) *monster.Instance {
	t.Helper()
	for range 2000 {
		clock.now = clock.now.Add(time.Second)
		rt.advanceTower(clock.Now().UnixMilli())
		if rt.towerRunOf(testDivision, c) != run || run.program.Resting() {
			return nil
		}
		for _, actor := range rt.Monsters.PopulationInstances(testDivision, run.lease, []uint16{run.center.RegionID}) {
			if boss && actor.CurrentHP != 0 && actor.Ref.Codename == "MOB_TOWER_BOSS" {
				return &actor
			}
		}
		towerKillAll(t, rt, run)
	}
	t.Fatal("the climb never came to a rest")
	return nil
}

/*
================
TestTowerBossAndRest

The fifth floor's boss stands at the table's share of its own health and
the floor's damage, and the player is told. With the boss dead the climb
rests: nothing comes until the player's word. Going on plays floor 6;
leaving at the next rest takes him home with ten floors secured. A choice
from outside a rest or a climb changes nothing.
================
*/
func TestTowerBossAndRest(t *testing.T) {
	c := instanceWorldTestCharacter(11, "BossFighter")
	rt, clock, pushed := towerFixtureTable(t, "1|1|20|MOB_TOWER_TEST|4|100|150|0|300|MOB_TOWER_BOSS|2", c)
	if result := rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceContinue}); result.DiagnosticRefusal == "" {
		t.Fatal("a choice outside a climb was taken")
	}
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if run == nil {
		t.Fatal("no climb")
	}
	if result := rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceLeave}); result.DiagnosticRefusal == "" {
		t.Fatal("a choice outside a rest was taken")
	}
	boss := towerClimbTo(t, rt, clock, c, run, true)
	if boss == nil || run.program.Floor != 5 {
		t.Fatalf("no boss on floor 5: run %+v", run.program)
	}
	if boss.CurrentHP != towerTestBossHP*2/100 || boss.DamagePercent() != 150 || !boss.Arena {
		t.Fatalf("boss stands at %d HP and %d percent damage, want %d and 150", boss.CurrentHP, boss.DamagePercent(), towerTestBossHP*2/100)
	}
	told := false
	for _, frame := range *pushed {
		told = told || frame.Opcode == towerOpEventNotice
	}
	states := towerStates(t, *pushed)
	if last := states[len(states)-1]; !told || !last.Boss || last.HPPercent != 2 {
		t.Fatalf("the player was not told of the boss: notice %v, state %+v", told, last)
	}
	if towerClimbTo(t, rt, clock, c, run, false); !run.program.Resting() || run.program.Passed != 5 {
		t.Fatalf("the boss died and the climb does not rest: %+v", run.program)
	}
	clock.now = clock.now.Add(time.Minute)
	rt.advanceTower(clock.Now().UnixMilli())
	if got := towerKillAll(t, rt, run); got != 0 {
		t.Fatalf("%d monsters came during the rest", got)
	}
	states = towerStates(t, *pushed)
	if last := states[len(states)-1]; last.BreakMs == 0 || last.Floor != 5 || last.Secured != 5 {
		t.Fatalf("state at the rest = %+v", last)
	}
	if result := rt.HandleTowerChoice(testDivision, c, []byte{9}); result.DiagnosticRefusal == "" {
		t.Fatal("a malformed choice was taken")
	}
	result := rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceContinue})
	if went := towerStates(t, result.Frames); len(went) != 1 || went[0].Floor != 6 || went[0].BreakMs != 0 {
		t.Fatalf("going on answered %+v", went)
	}
	if towerClimbTo(t, rt, clock, c, run, false); !run.program.Resting() || run.program.Passed != 10 {
		t.Fatalf("no rest after floor 10: %+v", run.program)
	}
	rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceLeave})
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	if rt.towerRunOf(testDivision, c) != nil || domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
		t.Fatal("the player who left is still inside")
	}
	states = towerStates(t, *pushed)
	if last := states[len(states)-1]; last.Result != tower.ResultLeft || last.Secured != 10 {
		t.Fatalf("last state = %+v, want LEFT with floor 10 secured", last)
	}
}

/*
================
TestTowerRestEndsByItself

A rest nobody ends takes the player home when its time is over.
================
*/
func TestTowerRestEndsByItself(t *testing.T) {
	c := instanceWorldTestCharacter(11, "Undecided")
	rt, clock, pushed := towerFixtureTable(t, "1|1|20|MOB_TOWER_TEST|4|100|100|0|300|xxx|100", c)
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if towerClimbTo(t, rt, clock, c, run, false); !run.program.Resting() {
		t.Fatal("no rest after floor 5")
	}
	clock.now = clock.now.Add(tower.BreakMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	if rt.towerRunOf(testDivision, c) != nil || domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance {
		t.Fatal("the rest ran out and the player is still inside")
	}
	states := towerStates(t, *pushed)
	if last := states[len(states)-1]; last.Result != tower.ResultLeft {
		t.Fatalf("last state = %+v, want LEFT", last)
	}
}

/*
================
TestTowerClimbsAreTheAccountsPerDay

An account has the operator's climbs per UTC day, whichever of its
characters climbs; another account is not charged; the next day starts
anew. The lobby's card reads the count.
================
*/
func TestTowerClimbsAreTheAccountsPerDay(t *testing.T) {
	main, alt, other := instanceWorldTestCharacter(11, "Main"), instanceWorldTestCharacter(12, "Alt"), instanceWorldTestCharacter(13, "Stranger")
	main.AccountID, alt.AccountID, other.AccountID = "account-a", "account-a", "account-b"
	rt, clock, _ := towerFixture(t, main, alt, other)
	limit := towerDailyClimbs()
	climb := func(c *enterworld.Character) bool {
		rt.enterTower(testDivision, c)
		run := rt.towerRunOf(testDivision, c)
		if run == nil {
			return false
		}
		// The floor's clock takes him home again.
		clock.now = clock.now.Add(tower.FirstCountdownMs * time.Millisecond)
		rt.advanceTower(clock.Now().UnixMilli())
		clock.now = clock.now.Add(30 * time.Second)
		rt.advanceTower(clock.Now().UnixMilli())
		if rt.towerRunOf(testDivision, c) != nil {
			t.Fatal("the climb did not end")
		}
		return true
	}
	for i := range limit {
		who := main
		if i%2 == 1 {
			who = alt
		}
		if !climb(who) {
			t.Fatalf("climb %d of %d was refused", i+1, limit)
		}
	}
	if rt.towerClimbsUsed(alt) != uint8(limit) {
		t.Fatalf("the account has %d climbs on its record, want %d", rt.towerClimbsUsed(alt), limit)
	}
	refusal := rt.enterTower(testDivision, alt)
	if rt.towerRunOf(testDivision, alt) != nil || len(refusal) != 1 || domain.CharacterWorldInstance(alt) != domain.DefaultWorldInstance {
		t.Fatal("a spent account climbed again")
	}
	if !climb(other) || rt.towerClimbsUsed(other) != 1 {
		t.Fatal("another account was charged for account-a's climbs")
	}
	card := classicmenu.Card{}
	rt.classicMenuLobbyOwn(&card, testDivision, classicmenu.Mode{Game: classicmenu.GameTower}, main, clock.Now())
	if !strings.Contains(card.Line, strconv.Itoa(limit)+" of "+strconv.Itoa(limit)) || !card.Enabled {
		t.Fatalf("card of a spent account = %+v", card)
	}
	clock.now = clock.now.Add(24 * time.Hour)
	if rt.towerClimbsUsed(main) != 0 || !climb(main) {
		t.Fatal("the next day did not start anew")
	}
}

/*
================
towerBagCount

How many of an item c carries in his bag.
================
*/
func towerBagCount(c *enterworld.Character, codename string) int {
	total := 0
	for _, item := range invItemsFromBag(c) {
		if item.Codename == codename {
			total += int(item.Quantity)
		}
	}
	return total
}

/*
================
TestTowerPaysWhatIsSecured

A climb pays once, at its end, for the last fifth floor passed: nothing
below floor 5, the tier's reward after it, into the bag. The result lists
what was paid and is sent again while its window stays, so the teleport
home cannot lose it. Without a reward table a climb pays nothing.
================
*/
func TestTowerPaysWhatIsSecured(t *testing.T) {
	const potion = "ITEM_ETC_HP_POTION_01"
	c := instanceWorldTestCharacter(11, "Paid")
	rt, clock, pushed := towerFixtureTable(t, "1|1|20|MOB_TOWER_TEST|4|100|100|0|300|xxx|100", c)
	rewards, err := tower.CompileRewards([][]string{strings.Split("1|5|ITEM|"+potion+"|7|7|0|0|100", "|")},
		tower.RewardSources{Item: func(codename string) bool { return codename == potion }})
	if err != nil {
		t.Fatal(err)
	}
	rt.tower.rewards = rewards
	before := towerBagCount(c, potion)

	// A climb that ends on floor 1 has secured nothing.
	rt.enterTower(testDivision, c)
	clock.now = clock.now.Add(tower.FirstCountdownMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	clock.now = clock.now.Add(300 * time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	states := towerStates(t, *pushed)
	if last := states[len(states)-1]; rt.towerRunOf(testDivision, c) != nil || last.Result != tower.ResultTime || len(last.Rewards) != 0 || towerBagCount(c, potion) != before {
		t.Fatalf("a climb without a passed fifth floor was paid: %+v", last)
	}

	// Leaving at the first rest pays floor 5.
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if towerClimbTo(t, rt, clock, c, run, false); !run.program.Resting() {
		t.Fatal("no rest after floor 5")
	}
	states = towerStates(t, *pushed)
	if last := states[len(states)-1]; last.Reward != "supplies" || len(last.Rewards) != 1 || last.Rewards[0].Count != 7 ||
		len(last.Rewards[0].Body) == 0 || last.Rewards[0].Where != "" {
		t.Fatalf("the rest does not show the items leaving pays: %+v", last)
	}
	rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceLeave})
	clock.now = clock.now.Add(time.Second)
	*pushed = nil
	rt.advanceTower(clock.Now().UnixMilli())
	if got := towerBagCount(c, potion); got != before+7 {
		t.Fatalf("the bag holds %d potions, want %d", got, before+7)
	}
	states = towerStates(t, *pushed)
	if len(states) != 1 {
		t.Fatalf("the end sent %d states, want the one result", len(states))
	}
	result := states[0]
	// The item travels whole, with its references ahead of the state, so
	// the window can draw its picture.
	if (*pushed)[len(*pushed)-2].Opcode != tower.OpState || result.Rewards[0].Ref == 0 || len(result.Rewards[0].Body) == 0 {
		t.Fatalf("the result does not carry its item: frames %d, line %+v", len(*pushed), result.Rewards)
	}
	references := false
	for _, frame := range *pushed {
		references = references || frame.Opcode == opCommerceItemReferences
	}
	if !references {
		t.Fatal("the result came without its item references")
	}
	if result.Result != tower.ResultLeft || result.ID == 0 || result.CloseMs != towerResultMs || len(result.Rewards) != 1 ||
		result.BreakMs != 0 || result.Rewards[0].Count != 7 || result.Rewards[0].Where != "" || result.Rewards[0].Name == "" {
		t.Fatalf("result = %+v", result)
	}

	// The result comes again every second with less time left, then stops.
	*pushed = nil
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	again := towerStates(t, *pushed)
	if len(again) != 1 || again[0].ID != result.ID || again[0].CloseMs != towerResultMs-1000 || len(again[0].Rewards) != 1 {
		t.Fatalf("the result was not sent again: %+v", again)
	}
	if towerBagCount(c, potion) != before+7 {
		t.Fatal("sending the result again paid again")
	}
	*pushed = nil
	clock.now = clock.now.Add(towerResultMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	if late := towerStates(t, *pushed); len(late) != 0 {
		t.Fatalf("the result outlived its window: %+v", late)
	}

	// A new climb takes the old result away at once (on a new day: the
	// account's climbs of this one are spent).
	clock.now = clock.now.Add(24 * time.Hour)
	rt.enterTower(testDivision, c)
	next := rt.towerRunOf(testDivision, c)
	towerClimbTo(t, rt, clock, c, next, false)
	rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceLeave})
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	rt.enterTower(testDivision, c)
	if rt.towerRunOf(testDivision, c) == nil {
		t.Fatal("the next climb did not start")
	}
	*pushed = nil
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	for _, state := range towerStates(t, *pushed) {
		if state.Result != "" {
			t.Fatalf("an old result reached a new climb: %+v", state)
		}
	}

	// Without a table nothing is paid and nothing is promised.
	bare := instanceWorldTestCharacter(12, "Unpaid")
	other, otherClock, otherPushed := towerFixtureTable(t, "1|1|20|MOB_TOWER_TEST|4|100|100|0|300|xxx|100", bare)
	other.enterTower(testDivision, bare)
	towerClimbTo(t, other, otherClock, bare, other.towerRunOf(testDivision, bare), false)
	other.HandleTowerChoice(testDivision, bare, []byte{tower.ChoiceLeave})
	otherClock.now = otherClock.now.Add(time.Second)
	other.advanceTower(otherClock.Now().UnixMilli())
	states = towerStates(t, *otherPushed)
	if last := states[len(states)-1]; last.Result != tower.ResultLeft || len(last.Rewards) != 0 || last.Reward != "" {
		t.Fatalf("a tower without a reward table paid: %+v", last)
	}
}

/*
================
TestTowerRestShowsWhatIsPaid

The reward is rolled when its fifth floor is passed: the items the rest
shows are the items a death on a later floor pays, not a second roll.
================
*/
func TestTowerRestShowsWhatIsPaid(t *testing.T) {
	const potion = "ITEM_ETC_HP_POTION_01"
	c := instanceWorldTestCharacter(11, "Shown")
	rt, clock, pushed := towerFixtureTable(t, "1|1|20|MOB_TOWER_TEST|4|100|100|0|300|xxx|100", c)
	rewards, err := tower.CompileRewards([][]string{strings.Split("1|5|ITEM|"+potion+"|1|40|0|0|100", "|")},
		tower.RewardSources{Item: func(codename string) bool { return codename == potion }})
	if err != nil {
		t.Fatal(err)
	}
	rt.tower.rewards = rewards
	// Every roll answers another number, so a second roll would show.
	rolls := uint32(0)
	rt.DropRoll = func() (uint32, error) {
		rolls += 7
		return rolls, nil
	}
	before := towerBagCount(c, potion)
	rt.enterTower(testDivision, c)
	run := rt.towerRunOf(testDivision, c)
	if towerClimbTo(t, rt, clock, c, run, false); !run.program.Resting() {
		t.Fatal("no rest after floor 5")
	}
	states := towerStates(t, *pushed)
	shown := states[len(states)-1].Rewards
	if len(shown) != 1 || shown[0].Count < 1 {
		t.Fatalf("the rest shows %+v", shown)
	}
	// On to floor 6, where the player falls.
	rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceContinue})
	clock.now = clock.now.Add(tower.NextCountdownMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	if state := run.program.State(clock.Now().UnixMilli(), tower.Floor{}); state.Floor != 6 {
		t.Fatalf("the climb stands on floor %d, want 6", state.Floor)
	}
	dead := int64(0)
	c.CurrentHP = &dead
	clock.now = clock.now.Add(time.Second)
	rt.advanceTower(clock.Now().UnixMilli())
	clock.now = clock.now.Add(tower.DeathReturnMs * time.Millisecond)
	rt.advanceTower(clock.Now().UnixMilli())
	if rt.towerRunOf(testDivision, c) != nil {
		t.Fatal("the fallen player is still inside")
	}
	states = towerStates(t, *pushed)
	last := states[len(states)-1]
	if last.Result != tower.ResultDeath || len(last.Rewards) != 1 || last.Rewards[0].Count != shown[0].Count {
		t.Fatalf("the death paid %+v, the rest showed %+v", last.Rewards, shown)
	}
	if got := towerBagCount(c, potion); got != before+shown[0].Count {
		t.Fatalf("the bag gained %d potions, the rest showed %d", got-before, shown[0].Count)
	}
}

/*
================
TestTowerRecords

A passed floor is written down at once: the first climber of the shard
sets the record on every floor and everyone is told; a second climber on
the same floors is told nothing. A finished climb adds its kills. The
card and the menu's "Tower" board read the standing, and it survives a
restart through the tower's file.
================
*/
func TestTowerRecords(t *testing.T) {
	first, second := instanceWorldTestCharacter(11, "First"), instanceWorldTestCharacter(12, "Second")
	first.AccountID, second.AccountID = "account-a", "account-b"
	rt, clock, pushed := towerFixtureTable(t, "1|1|20|MOB_TOWER_TEST|4|100|100|0|300|xxx|100", first, second)
	dir := t.TempDir()
	records, err := tower.OpenRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	rt.tower.records = records
	// Climbs to the first rest, collecting what the tick tells everyone.
	climb := func(c *enterworld.Character) int {
		rt.enterTower(testDivision, c)
		run := rt.towerRunOf(testDivision, c)
		notices := 0
		for range 2000 {
			clock.now = clock.now.Add(time.Second)
			notices += len(rt.advanceTower(clock.Now().UnixMilli()))
			if run.program.Resting() {
				break
			}
			towerKillAll(t, rt, run)
		}
		if !run.program.Resting() {
			t.Fatal("no rest after floor 5")
		}
		rt.HandleTowerChoice(testDivision, c, []byte{tower.ChoiceLeave})
		clock.now = clock.now.Add(time.Second)
		rt.advanceTower(clock.Now().UnixMilli())
		return notices
	}
	if got := climb(first); got != 5 {
		t.Fatalf("the first climber's five floors told everyone %d times, want 5", got)
	}
	if got := climb(second); got != 0 {
		t.Fatalf("a climber who only equalled the record told everyone %d times", got)
	}
	states := towerStates(t, *pushed)
	if last := states[len(states)-1]; last.Result != tower.ResultLeft || last.Best != 5 {
		t.Fatalf("the result does not carry the best floor: %+v", last)
	}
	own := records.Of(towerRecordKey(testDivision, first))
	if own.Best != 5 || own.Kills != 20 || own.Climbs != 1 || records.Top() != 5 {
		t.Fatalf("the first climber's record = %+v, top %d", own, records.Top())
	}

	card := classicmenu.Card{}
	rt.classicMenuLobbyOwn(&card, testDivision, classicmenu.Mode{Game: classicmenu.GameTower}, first, clock.Now())
	if !strings.HasPrefix(card.Line, "Best: Floor 5. Climbs today: 1 of ") {
		t.Fatalf("card line = %q", card.Line)
	}

	// The board: one more tab after the menu's own, the reader's row marked.
	tabs := rt.classicMenuRankingTabs()
	if len(tabs) != len(classicMenuBoards)+1 || tabs[len(tabs)-1].Title != towerBoardTitle {
		t.Fatalf("tabs = %+v", tabs)
	}
	board := rt.classicMenuRanking(testDivision, second.Name, len(classicMenuBoards))
	if board.Tab != len(classicMenuBoards) || len(board.Rows) != 2 || board.Rows[0][1].Text != "First" || board.Rows[0][2].Text != "5" ||
		board.Rows[0][3].Text != "20" || board.Rows[1][1].Tone != classicmenu.ToneSelf || board.Rows[0][1].Tone == classicmenu.ToneSelf {
		t.Fatalf("board = %+v", board)
	}
	if !strings.HasPrefix(board.Note, "Your place: 2 of 2.") {
		t.Fatalf("note = %q", board.Note)
	}
	stranger := rt.classicMenuRanking(testDivision, "Nobody", len(classicMenuBoards))
	if len(stranger.Rows) != 2 || !strings.HasPrefix(stranger.Note, "2 ranked.") {
		t.Fatalf("a stranger's board: %d rows, note %q", len(stranger.Rows), stranger.Note)
	}

	again, err := tower.OpenRecords(dir)
	if err != nil || again.Top() != 5 || len(again.Board()) != 2 {
		t.Fatalf("after a restart: top %d, %d on the board, %v", again.Top(), len(again.Board()), err)
	}

	// Without the tower the menu has no such tab.
	plain, _ := newInstanceWorldRuntime(t)
	if len(plain.classicMenuRankingTabs()) != len(classicMenuBoards) {
		t.Fatal("a shard without the tower shows its board")
	}
}
