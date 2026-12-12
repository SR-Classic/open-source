/*
===========================================================================

pvpzone_test.go - the free-for-all zones: both settings of SRO_PVP_ZONES

===========================================================================
*/

package action

import (
	"fmt"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pk"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

// pvpZoneTestRegion lies in the test zone and in no battle field of the
// game's own region table; pvpZoneOutside lies in neither.
const (
	pvpZoneTestRegion uint16 = 71<<8 | 108
	pvpZoneOutside    uint16 = 66<<8 | 108
)

/*
================
newPvpZonePair

The PvP fixture's pair, both level 5 and without any hostility of their
own, standing in the test zone. zones on installs the zone table; off
leaves the runtime native.
================
*/
func newPvpZonePair(t *testing.T, zones bool) (*Runtime, *fakeClock, *enterworld.Character, *enterworld.Character) {
	t.Helper()
	rt, clock, a, v := newPvpPair(t)
	level := int64(5)
	a.Level, v.Level = &level, &level
	a.Aggressions, v.Aggressions = nil, nil
	placePvpZoneActor(rt, a, pvpZoneTestRegion)
	placePvpZoneActor(rt, v, pvpZoneTestRegion)
	if zones {
		rt.PvpZones = compilePvpZone(t, "1", "xxx", nil)
	}
	return rt, clock, a, v
}

/*
================
compilePvpZone

The test zone with the given exp loss cell, kill reward cell and loot list.
================
*/
func compilePvpZone(t *testing.T, expLoss, reward string, loot []string) *pvpzone.Table {
	t.Helper()
	var lootRows [][]string
	for _, item := range loot {
		lootRows = append(lootRows, []string{"1", "TEST", item})
	}
	table, err := pvpzone.Compile(
		[][]string{{"1", "TEST", expLoss, reward, "23687", "1138", "250", "153", "1", "1", "1", "1", "0", "0"}},
		[][]string{{"1", "TEST", "102", "119", "67", "79"}},
		lootRows,
		pvpzone.Sources{KnownItem: func(string) bool { return true }},
	)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
placePvpZoneActor
================
*/
func placePvpZoneActor(rt *Runtime, c *enterworld.Character, region uint16) {
	rt.Worlds.Update(simulation.WorldKey(testDivision, c.Name), func() simulation.WorldState { return simulation.SeedWorldState(c) },
		func(w *simulation.WorldState) {
			w.Spawn.RegionID = region
			w.SpawnSet = true
		})
}

/*
================
TestPvpZoneOffKeepsTheNativeRefusal

Without the setting the zone's regions are what the game makes of them:
no battle field, so every attack on a player is refused (0x3009), no
relation is hostile and a kill is the ordinary player kill.
================
*/
func TestPvpZoneOffKeepsTheNativeRefusal(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, false)
	if code := rt.playerAttackTargetRefusal(testDivision, a, v, clock.NowMs()); code != 0x3009 {
		t.Fatalf("attack in an unlisted region = %#x, want 0x3009", code)
	}
	if rt.hostilePlayerRelation(testDivision, a, v) {
		t.Fatal("two neutral players are hostile without the setting")
	}
	if kind := rt.deathKind(testDivision, v, deathKiller{player: a}); kind != pk.DeathPlayer {
		t.Fatalf("kill kind %d, want the ordinary player kill %d", kind, pk.DeathPlayer)
	}
	rt.stampPvpZoneTeam(testDivision, a)
	if a.EventMembership != nil {
		t.Fatal("a team was stamped without the setting")
	}
}

/*
================
TestPvpZoneAdmitsEveryoneButTheParty

In a zone the zone decides alone: level floors and PK limits are not
read, direct and area attacks both pass, and the relation is hostile.
Party members stay protected (0x3022).
================
*/
func TestPvpZoneAdmitsEveryoneButTheParty(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, true)
	a.PK = &domain.PKRecord{DailyCount: playerCombatMaxDailyPK, Penalty: playerCombatMaxPenalty}
	now := clock.NowMs()
	for _, flags := range []uint8{0, playerAttackArea, petAttackArea} {
		if code := rt.playerAttackRefusal(testDivision, a, v, now, flags); code != 0 {
			t.Fatalf("attack with flags %d in a zone = %#x, want admitted", flags, code)
		}
	}
	if !rt.hostilePlayerRelation(testDivision, a, v) || !rt.hostilePlayerRelation(testDivision, v, a) {
		t.Fatal("two players of a zone are not hostile")
	}
	if code := rt.playerAttackRefusal(testDivision, a, a, now, 0); code != 0x3006 {
		t.Fatalf("attack on oneself = %#x, want 0x3006", code)
	}

	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Order: 7, Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(v)}}}
	}
	if code := rt.playerAttackRefusal(testDivision, a, v, now, 0); code != 0x3022 {
		t.Fatalf("attack on a party member in a zone = %#x, want 0x3022", code)
	}
	if rt.hostilePlayerRelation(testDivision, a, v) {
		t.Fatal("party members of a zone are hostile")
	}
}

/*
================
TestPvpZoneNeedsBothInside

The zone holds only while both stand in it. One step outside and the
game's own rule answers again.
================
*/
func TestPvpZoneNeedsBothInside(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, true)
	placePvpZoneActor(rt, v, pvpZoneOutside)
	if code := rt.playerAttackTargetRefusal(testDivision, a, v, clock.NowMs()); code != 0x3009 {
		t.Fatalf("attack across the zone's border = %#x, want the native 0x3009", code)
	}
	if rt.hostilePlayerRelation(testDivision, a, v) {
		t.Fatal("a player outside the zone is hostile")
	}
	if kind := rt.deathKind(testDivision, v, deathKiller{player: a}); kind != pk.DeathPlayer {
		t.Fatalf("kill kind across the border %d, want the ordinary player kill", kind)
	}
}

/*
================
TestPvpZoneKillIsNoMurder

A zone kill settles as an event-world death, and a hit there makes the
attacker no aggressor.
================
*/
func TestPvpZoneKillIsNoMurder(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, true)
	if kind := rt.deathKind(testDivision, v, deathKiller{player: a}); kind != pk.DeathSpecialWorld {
		t.Fatalf("zone kill kind %d, want the event-world death %d", kind, pk.DeathSpecialWorld)
	}
	if frames := rt.registerPlayerAttack(testDivision, a, v, clock.NowMs()); len(frames) != 0 || len(a.Aggressions) != 0 || a.PVPState() != 0 {
		t.Fatalf("a zone hit made the attacker an aggressor: %d frames, %v", len(frames), a.Aggressions)
	}
}

/*
================
TestPvpZoneTeamNumbers

A placed character shows its team: a number of its own alone, its party's
number in a party, none outside a zone. Another event owner's membership
is left alone, and logging out gives the number back.
================
*/
func TestPvpZoneTeamNumbers(t *testing.T) {
	rt, _, a, v := newPvpZonePair(t, true)
	region := int64(pvpZoneTestRegion)
	for _, c := range []*enterworld.Character{a, v} {
		spawn := *c.World.Spawn
		spawn.RegionID = &region
		world := *c.World
		world.Spawn = &spawn
		c.World = &world
	}
	rt.stampPvpZoneTeam(testDivision, a)
	rt.stampPvpZoneTeam(testDivision, v)
	if a.EventTeam() == noPvpZoneTeam || v.EventTeam() == noPvpZoneTeam || a.EventTeam() == v.EventTeam() {
		t.Fatalf("two players alone show teams %d and %d, want two different numbers", a.EventTeam(), v.EventTeam())
	}
	rt.stampPvpZoneTeam(testDivision, a)
	if again := a.EventTeam(); again != firstPvpZoneTeamNumber {
		t.Fatalf("a second stamp moved the first team to %d", again)
	}

	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Order: 7, Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(v)}}}
	}
	rt.stampPvpZoneTeam(testDivision, a)
	rt.stampPvpZoneTeam(testDivision, v)
	if a.EventTeam() == noPvpZoneTeam || a.EventTeam() != v.EventTeam() {
		t.Fatalf("party members show teams %d and %d, want one number", a.EventTeam(), v.EventTeam())
	}

	outside := int64(pvpZoneOutside)
	spawn := *v.World.Spawn
	spawn.RegionID = &outside
	world := *v.World
	world.Spawn = &spawn
	v.World = &world
	rt.stampPvpZoneTeam(testDivision, v)
	if v.EventMembership != nil || v.EventTeam() != noPvpZoneTeam {
		t.Fatal("a player placed outside the zone keeps a team")
	}
	v.EventMembership = &domain.EventMembership{ID: 9, Team: 1}
	rt.stampPvpZoneTeam(testDivision, v)
	if v.EventMembership == nil || v.EventMembership.ID != 9 {
		t.Fatal("another event's membership was cleared")
	}

	rt.pvpZoneTeams.release(simulation.WorldKey(testDivision, a.Name))
	if len(rt.pvpZoneTeams.byTeam) != 0 || len(rt.pvpZoneTeams.byActor) != 0 {
		t.Fatalf("numbers still held after the last actor left: %d teams", len(rt.pvpZoneTeams.byTeam))
	}
}

/*
================
TestPvpZoneTeamNumbersRunOut

253 teams fit: numbers 0 and 1 are an event match's two sides, which the
client dresses in the event's clothes, and are never handed out. The next
team gets no number, and one that leaves frees its number for the next.
================
*/
func TestPvpZoneTeamNumbersRunOut(t *testing.T) {
	var teams pvpZoneTeams
	seen := map[uint8]bool{}
	for i := 0; i < pvpZoneTeamCapacity; i++ {
		number, ok := teams.assign(fmt.Sprintf("actor%d", i), fmt.Sprintf("team%d", i))
		if !ok || number == noPvpZoneTeam || number < firstPvpZoneTeamNumber || seen[number] {
			t.Fatalf("team %d got number %d (ok %v)", i, number, ok)
		}
		seen[number] = true
	}
	if number, ok := teams.assign("late", "late"); ok || number != noPvpZoneTeam {
		t.Fatalf("a team beyond the capacity got number %d", number)
	}
	teams.release("actor17")
	if number, ok := teams.assign("late", "late"); !ok || number == noPvpZoneTeam {
		t.Fatal("a freed number was not handed out again")
	}
}

/*
================
TestPvpZoneExpLossFollowsTheRow

A zone's row decides whether a death in it costs experience: with the
loss off no death does, an opponent's kill and a monster's alike; with it on
both cost what they cost anywhere.
================
*/
func TestPvpZoneExpLossFollowsTheRow(t *testing.T) {
	for _, loss := range []bool{true, false} {
		rt, clock, a, v := newPvpZonePair(t, true)
		cell := "0"
		if loss {
			cell = "1"
		}
		rt.PvpZones = compilePvpZone(t, cell, "xxx", nil)
		level := int64(40)
		a.Level, v.Level = &level, &level
		applied := 0
		rt.ApplyDeathPenalty = func(*enterworld.Character, pk.DeathPenalty) ([]wire.Frame, bool) {
			applied++
			return nil, true
		}
		rt.settleDeathCostInDoor(testDivision, v, deathKiller{player: a}, clock.NowMs())
		if got := applied != 0; got != loss {
			t.Fatalf("exp loss %v: an opponent's kill ran the penalty %d times", loss, applied)
		}
		applied = 0
		beast := monster.Instance{Ref: monster.MonsterRef{Codename: "MOB_TEST", Level: 40, MaxHP: 100}}
		rt.settleDeathCostInDoor(testDivision, v, deathKiller{monster: &beast}, clock.NowMs())
		if got := applied != 0; got != loss {
			t.Fatalf("exp loss %v: a monster's kill ran the penalty %d times", loss, applied)
		}
	}
}
