/*
===========================================================================

pvpzonerun_test.go - the timed team run into a zone: who may start one,
whose side its members are on, and how it ends

===========================================================================
*/

package action

import (
	"fmt"
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

// The test run: a team of two, opened at pvpZoneRunGate for pvpZoneRunFee,
// sixty seconds long with a quarter of an hour of cooldown. pvpZoneRunTown
// is a town region of the game's own table, where a team gets ready.
const (
	pvpZoneRunTown     uint16 = 23687
	pvpZoneRunGate            = "GATE_TEST"
	pvpZoneRunFee      uint64 = 1000
	pvpZoneRunSeconds         = 60
	pvpZoneRunCooldown        = 900
)

/*
================
newPvpZoneRunPair

The zone pair as a party of two that a leads, both standing in town, with the test run on the zone's table. frames collects what the
server pushes to each character.
================
*/
func newPvpZoneRunPair(t *testing.T, level string) (*Runtime, *fakeClock, *enterworld.Character, *enterworld.Character, map[string][]wire.Frame) {
	t.Helper()
	rt, clock, a, v := newPvpZonePair(t, true)
	if err := rt.PvpZones.AddRuns(
		[][]string{{"1", "TEST", pvpZoneRunGate, "2", level, fmt.Sprint(pvpZoneRunFee), fmt.Sprint(pvpZoneRunSeconds), fmt.Sprint(pvpZoneRunCooldown)}},
		[][]string{{"1", "TEST", fmt.Sprint(pvpZoneTestRegion), "10", "0", "10"}},
	); err != nil {
		t.Fatal(err)
	}
	placePvpZoneActor(rt, a, pvpZoneRunTown)
	placePvpZoneActor(rt, v, pvpZoneRunTown)
	a.BattleUntilMs, v.BattleUntilMs = 0, 0
	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Order: 7, LeaderID: enterworld.ObjectIDForCharacter(a),
			Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(v)}}}
	}
	frames := map[string][]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, pushed []wire.Frame) {
		frames[name] = append(frames[name], pushed...)
	}
	return rt, clock, a, v, frames
}

/*
================
joinPvpZoneRun

Puts the given characters into one run of the test zone that ends when
the test run's time is over, and into the zone itself.
================
*/
func joinPvpZoneRun(rt *Runtime, clock *fakeClock, members ...*enterworld.Character) {
	number := rt.pvpZoneRuns.begin()
	for _, c := range members {
		rt.pvpZoneRuns.join(simulation.WorldKey(testDivision, c.Name), pvpZoneRunMember{
			division: testDivision, name: c.Name, zone: "TEST", run: number, endsAtMs: clock.NowMs() + pvpZoneRunSeconds*pvpZoneRunSecondMs,
		})
		placePvpZoneActor(rt, c, pvpZoneTestRegion)
	}
}

/*
================
TestPvpZoneRunGateIsNativeWithoutARun

A gate no run row names, and every gate without the setting, is the
game's own teleporter.
================
*/
func TestPvpZoneRunGateIsNativeWithoutARun(t *testing.T) {
	rt, _, _, _, _ := newPvpZoneRunPair(t, "1")
	if _, _, ok := rt.PvpZones.RunByGate("GATE_OTHER"); ok {
		t.Fatal("a gate without a run row starts a run")
	}
	if zone, run, ok := rt.PvpZones.RunByGate(pvpZoneRunGate); !ok || zone != "TEST" || run.TeamSize != 2 || run.Fee != pvpZoneRunFee {
		t.Fatalf("the run's gate reads %q %+v %v", zone, run, ok)
	}
	rt.PvpZones = nil
	if _, _, ok := rt.PvpZones.RunByGate(pvpZoneRunGate); ok {
		t.Fatal("a gate starts a run without the setting")
	}
}

/*
================
TestPvpZoneRunNeedsTheMasterOfAFullParty

Only the master of a party of the row's exact size opens the gate, and a
refusal costs nothing and reaches the other members.
================
*/
func TestPvpZoneRunNeedsTheMasterOfAFullParty(t *testing.T) {
	rt, _, a, v, frames := newPvpZoneRunPair(t, "1")
	_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
	setGold(a, 5000)
	setGold(v, 5000)

	result := rt.startPvpZoneRun(testDivision, v, "TEST", run)
	if !carriesPvpZoneLine(result.Frames, "Only the master of a party of exactly 2 can open this gate.") {
		t.Fatalf("a member opened the gate: %+v", result.Frames)
	}
	rt.RewardParties = nil
	if result := rt.startPvpZoneRun(testDivision, a, "TEST", run); !carriesPvpZoneLine(result.Frames, "Only the master of a party of exactly 2 can open this gate.") {
		t.Fatal("a player without a party opened the gate")
	}
	if goldOf(a) != 5000 || goldOf(v) != 5000 {
		t.Fatalf("a refused start cost gold: %d and %d", goldOf(a), goldOf(v))
	}
	if len(frames[a.Name]) != 0 {
		t.Fatalf("the refusal of a lone player was pushed to %d frames of another", len(frames[a.Name]))
	}
}

/*
================
TestPvpZoneRunNamesTheMemberWhoIsNotReady

One member who is not ready refuses the start for all, by name, and the
whole party reads why.
================
*/
func TestPvpZoneRunNamesTheMemberWhoIsNotReady(t *testing.T) {
	for reason, prepare := range map[string]func(*Runtime, *fakeClock, *enterworld.Character){
		"is dead.": func(_ *Runtime, _ *fakeClock, c *enterworld.Character) {
			dead := int64(0)
			c.CurrentHP = &dead
		},
		"must wait 15 more minute(s) before the next run.": func(rt *Runtime, clock *fakeClock, c *enterworld.Character) {
			joinPvpZoneRun(rt, clock, c)
			placePvpZoneActor(rt, c, pvpZoneRunTown)
			rt.endPvpZoneRun(testDivision, c)
		},
		"is in berserk.": func(_ *Runtime, clock *fakeClock, c *enterworld.Character) {
			c.BerserkUntilMs = clock.NowMs() + 1000
		},
		"has a party matching entry open.": func(rt *Runtime, _ *fakeClock, c *enterworld.Character) {
			rt.PartyMatchListed = func(_, name string) bool { return name == c.Name }
		},
	} {
		rt, clock, a, v, frames := newPvpZoneRunPair(t, "1")
		_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
		setGold(a, 5000)
		prepare(rt, clock, v)
		result := rt.startPvpZoneRun(testDivision, a, "TEST", run)
		line := v.Name + " " + reason
		if !carriesPvpZoneLine(result.Frames, line) || !carriesPvpZoneLine(frames[v.Name], line) {
			t.Fatalf("%q: the master read %+v and the member %+v", reason, result.Frames, frames[v.Name])
		}
		if goldOf(a) != 5000 || rt.inPvpZoneRun(testDivision, a) {
			t.Fatalf("%q: the refused start cost gold or began a run", reason)
		}
	}

	rt, _, a, _, _ := newPvpZoneRunPair(t, "60")
	_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
	if result := rt.startPvpZoneRun(testDivision, a, "TEST", run); !carriesPvpZoneLine(result.Frames, a.Name+" is not level 60.") {
		t.Fatalf("a level 5 master passed a level 60 gate: %+v", result.Frames)
	}
}

/*
================
TestPvpZoneRunDecidesTheSide

Members of one run do not fight each other, with or without a party, and
show one team number. A party that reaches across two runs joins nobody.
================
*/
func TestPvpZoneRunDecidesTheSide(t *testing.T) {
	rt, clock, a, v, _ := newPvpZoneRunPair(t, "1")
	rt.RewardParties = nil
	joinPvpZoneRun(rt, clock, a, v)
	if together, hostile := rt.pvpZoneOpponents(testDivision, a, v, clock.NowMs()); !together || hostile {
		t.Fatalf("members of one run: together %v, hostile %v", together, hostile)
	}
	if rt.pvpZoneTeamKey(testDivision, a) != rt.pvpZoneTeamKey(testDivision, v) {
		t.Fatal("members of one run show two teams")
	}

	rt, clock, a, v, _ = newPvpZoneRunPair(t, "1")
	joinPvpZoneRun(rt, clock, a)
	joinPvpZoneRun(rt, clock, v)
	if _, hostile := rt.pvpZoneOpponents(testDivision, a, v, clock.NowMs()); !hostile {
		t.Fatal("a party joined two runs")
	}
	if rt.pvpZoneTeamKey(testDivision, a) == rt.pvpZoneTeamKey(testDivision, v) {
		t.Fatal("two runs show one team")
	}
}

/*
================
TestPvpZoneRunEndsOnLeavingAndStartsTheCooldown

A member placed outside his run's zone has left the run and waits for the
next one; inside it he stays a member.
================
*/
func TestPvpZoneRunEndsOnLeavingAndStartsTheCooldown(t *testing.T) {
	rt, clock, a, _, _ := newPvpZoneRunPair(t, "1")
	key := simulation.WorldKey(testDivision, a.Name)
	joinPvpZoneRun(rt, clock, a)
	rt.pvpZoneRunLeftInDoor(testDivision, a, "TEST")
	if !rt.inPvpZoneRun(testDivision, a) || rt.pvpZoneRuns.cooldownLeftMs(key, clock.NowMs()) != 0 {
		t.Fatal("a placement inside the zone ended the run")
	}
	rt.pvpZoneRunLeftInDoor(testDivision, a, "")
	if rt.inPvpZoneRun(testDivision, a) {
		t.Fatal("a member outside the zone is still in his run")
	}
	if left := rt.pvpZoneRuns.cooldownLeftMs(key, clock.NowMs()); left != pvpZoneRunCooldown*pvpZoneRunSecondMs {
		t.Fatalf("cooldown after leaving %d ms, want %d", left, pvpZoneRunCooldown*pvpZoneRunSecondMs)
	}
	if left := rt.pvpZoneRuns.cooldownLeftMs(key, clock.NowMs()+pvpZoneRunCooldown*pvpZoneRunSecondMs); left != 0 {
		t.Fatalf("cooldown after its time %d ms, want none", left)
	}
}

/*
================
TestPvpZoneRunTimeKills

Before the end a member is told how long he has left; at the end he dies
where he stands, his run is over and the cooldown runs. A member who has
already left is not touched.
================
*/
func TestPvpZoneRunTimeKills(t *testing.T) {
	rt, clock, a, v, frames := newPvpZoneRunPair(t, "1")
	joinPvpZoneRun(rt, clock, a, v)
	placePvpZoneActor(rt, v, pvpZoneOutside)
	start := clock.NowMs()

	rt.advancePvpZoneRuns(start + 1000)
	if !carriesPvpZoneLine(frames[a.Name], "59 seconds left to leave.") || !enterworld.CharacterAlive(a) {
		t.Fatalf("one second into the run the member read %+v", frames[a.Name])
	}
	rt.advancePvpZoneRuns(start + pvpZoneRunSeconds*pvpZoneRunSecondMs)
	if enterworld.CharacterAlive(a) || !carriesPvpZoneLine(frames[a.Name], "Your time is over.") {
		t.Fatal("the member outlived his run")
	}
	if !enterworld.CharacterAlive(v) {
		t.Fatal("a member who had left the zone died with the run")
	}
	for _, c := range []*enterworld.Character{a, v} {
		if rt.inPvpZoneRun(testDivision, c) {
			t.Fatalf("%s is still in a run that is over", c.Name)
		}
		if rt.pvpZoneRuns.cooldownLeftMs(simulation.WorldKey(testDivision, c.Name), clock.NowMs()) == 0 {
			t.Fatalf("%s has no cooldown after the run", c.Name)
		}
	}
}

/*
================
TestPvpZoneRunHoldsTheParty

The party lane's lock holds exactly the members of a run, and tells them.
================
*/
func TestPvpZoneRunHoldsTheParty(t *testing.T) {
	rt, clock, a, v, frames := newPvpZoneRunPair(t, "1")
	joinPvpZoneRun(rt, clock, a)
	if !rt.PvpZoneRunHoldsParty(testDivision, a.Name) || !carriesPvpZoneLine(frames[a.Name], "The party cannot change during a run.") {
		t.Fatal("a member of a run may change his party")
	}
	if rt.PvpZoneRunHoldsParty(testDivision, v.Name) || len(frames[v.Name]) != 0 {
		t.Fatal("a player outside every run is held")
	}
	rt.PvpZones = nil
	if rt.PvpZoneRunHoldsParty(testDivision, a.Name) {
		t.Fatal("the lock holds without the setting")
	}
}

/*
================
TestPvpZoneRunRowsAreChecked
================
*/
func TestPvpZoneRunRowsAreChecked(t *testing.T) {
	point := [][]string{{"1", "TEST", fmt.Sprint(pvpZoneTestRegion), "10", "0", "10"}}
	for name, rows := range map[string][2][][]string{
		"an unknown zone":      {{{"1", "NOWHERE", "GATE", "3", "60", "0", "60", "0"}}, nil},
		"no team":              {{{"1", "TEST", "GATE", "0", "60", "0", "60", "0"}}, point},
		"no time":              {{{"1", "TEST", "GATE", "3", "60", "0", "0", "0"}}, point},
		"no gate":              {{{"1", "TEST", "", "3", "60", "0", "60", "0"}}, point},
		"no start point":       {{{"1", "TEST", "GATE", "3", "60", "0", "60", "0"}}, nil},
		"a point outside":      {{{"1", "TEST", "GATE", "3", "60", "0", "60", "0"}}, {{"1", "TEST", fmt.Sprint(pvpZoneOutside), "1", "0", "1"}}},
		"a point without run":  {nil, point},
		"a short row":          {{{"1", "TEST", "GATE", "3"}}, point},
		"a fee that is a word": {{{"1", "TEST", "GATE", "3", "60", "much", "60", "0"}}, point},
	} {
		table := compilePvpZone(t, "1", "xxx", nil)
		if err := table.AddRuns(rows[0], rows[1]); err == nil || !strings.HasPrefix(err.Error(), "pvpzone: ") {
			t.Fatalf("%s was accepted: %v", name, err)
		}
	}
	var none *pvpzone.Table
	if _, ok := none.Run("TEST"); ok {
		t.Fatal("a nil table has a run")
	}
}

/*
================
TestPvpZoneRunStartMovesTheTeamAndTakesTheFee

A ready party is put into the zone as one run and the master pays once. A
master who cannot pay starts nothing.
================
*/
func TestPvpZoneRunStartMovesTheTeamAndTakesTheFee(t *testing.T) {
	rt, clock, a, v, frames := newPvpZoneRunPair(t, "1")
	_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
	setGold(a, pvpZoneRunFee-1)
	if result := rt.startPvpZoneRun(testDivision, a, "TEST", run); len(result.Frames) != 1 || result.Frames[0].Payload[1] != pvpZoneRunNoGold {
		t.Fatalf("a master without the fee read %+v", result.Frames)
	}
	if rt.inPvpZoneRun(testDivision, a) || goldOf(a) != pvpZoneRunFee-1 {
		t.Fatal("a start without the fee began a run or cost gold")
	}

	setGold(a, 5000)
	setGold(v, 5000)
	rt.startPvpZoneRun(testDivision, a, "TEST", run)
	if goldOf(a) != 5000-pvpZoneRunFee || goldOf(v) != 5000 {
		t.Fatalf("after the start the master holds %d and the member %d", goldOf(a), goldOf(v))
	}
	for _, c := range []*enterworld.Character{a, v} {
		if !rt.inPvpZoneRun(testDivision, c) || rt.pvpZoneAt(testDivision, c, clock.NowMs()) != "TEST" {
			t.Fatalf("%s is not in the run or not in the zone", c.Name)
		}
		if !carriesPvpZoneLine(frames[c.Name], "The run has begun. Leave through an exit within 1 minutes, or you die.") {
			t.Fatalf("%s was not told that the run began", c.Name)
		}
	}
	if !rt.samePvpZoneRun(testDivision, a, v) {
		t.Fatal("the party started two runs")
	}
}

/*
================
TestPvpZoneRunGateOffersNoScrollRows

The teleporter a run starts at is known by its destination; any other
teleporter, and every one without the setting, is not.
================
*/
func TestPvpZoneRunGateOffersNoScrollRows(t *testing.T) {
	rt, _, _, _, _ := newPvpZoneRunPair(t, "1")
	rt.portals = &portalCatalog{
		sources: map[uint32]uint32{9001: 1, 9002: 3},
		destinations: map[uint32]portalDestination{
			1: {code: "GATE_TOWN"}, 2: {code: pvpZoneRunGate}, 3: {code: "GATE_OTHER"}, 4: {code: "GATE_FAR"},
		},
		links: map[[2]uint32]portalLink{{1, 2}: {source: 1, target: 2}, {3, 4}: {source: 3, target: 4}},
	}
	if !rt.pvpZoneRunGateNpc(simulation.NpcDef{RefObjID: 9001}) {
		t.Fatal("the run's teleporter is not known as its gate")
	}
	for name, ref := range map[string]uint32{"another teleporter": 9002, "an NPC without a teleporter": 9003} {
		if rt.pvpZoneRunGateNpc(simulation.NpcDef{RefObjID: ref}) {
			t.Fatalf("%s is taken for a run's gate", name)
		}
	}
	rt.PvpZones = nil
	if rt.pvpZoneRunGateNpc(simulation.NpcDef{RefObjID: 9001}) {
		t.Fatal("a gate is a run's gate without the setting")
	}
}

/*
================
TestPvpZoneRunRefusesAGrabPetThatIsOut

A zone that forbids grab pets lets none in: a member with one out refuses
the start by name. An attack pet does not, and neither does a grab pet
where the zone allows them.
================
*/
func TestPvpZoneRunRefusesAGrabPetThatIsOut(t *testing.T) {
	const grabBand, attackBand = 4, 3
	for name, c := range map[string]struct {
		band    uint16
		refused bool
	}{"a grab pet": {grabBand, true}, "an attack pet": {attackBand, false}} {
		rt, _, a, v, frames := newPvpZoneRunPair(t, "1")
		_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
		setGold(a, 5000)
		equipCombatTestPet(t, rt, v, c.band)
		result := rt.startPvpZoneRun(testDivision, a, "TEST", run)
		line := v.Name + " has a pick pet out."
		if refused := carriesPvpZoneLine(result.Frames, line) && carriesPvpZoneLine(frames[v.Name], line); refused != c.refused {
			t.Fatalf("%s: refused %v, want %v", name, refused, c.refused)
		}
		if c.refused && (goldOf(a) != 5000 || rt.inPvpZoneRun(testDivision, a)) {
			t.Fatalf("%s: the refused start cost gold or began a run", name)
		}
	}

	rt, _, a, v, _ := newPvpZoneRunPair(t, "1")
	rt.PvpZones = compilePvpZoneBans(t, "1", "1", "0")
	if err := rt.PvpZones.AddRuns(
		[][]string{{"1", "TEST", pvpZoneRunGate, "2", "1", "0", "60", "0"}},
		[][]string{{"1", "TEST", fmt.Sprint(pvpZoneTestRegion), "10", "0", "10"}},
	); err != nil {
		t.Fatal(err)
	}
	_, run, _ := rt.PvpZones.RunByGate(pvpZoneRunGate)
	equipCombatTestPet(t, rt, v, grabBand)
	if result := rt.startPvpZoneRun(testDivision, a, "TEST", run); carriesPvpZoneLine(result.Frames, v.Name+" has a pick pet out.") {
		t.Fatal("a zone that allows grab pets refused one")
	}
}

/*
================
TestPvpZoneRunCountsKills

A kill of an opponent is counted for the killer's run and told to his
team; a member reads his count when his run ends. A kill by a player
outside every run is not counted.
================
*/
func TestPvpZoneRunCountsKills(t *testing.T) {
	rt, clock, a, v, frames := newPvpZoneRunPair(t, "1")
	rt.RewardParties = nil
	joinPvpZoneRun(rt, clock, a)
	placePvpZoneActor(rt, v, pvpZoneTestRegion)
	now := clock.NowMs()

	rt.pvpZoneRunKillInDoor(testDivision, a, v, now)
	rt.pvpZoneRunKillInDoor(testDivision, a, v, now)
	line := fmt.Sprintf("%s killed %s. Kills this run: 2. Squad kills: 2.", a.Name, v.Name)
	if !carriesPvpZoneLine(frames[a.Name], line) {
		t.Fatalf("after two kills the killer read %+v", frames[a.Name])
	}
	rt.pvpZoneRunKillInDoor(testDivision, v, a, now)
	if len(frames[v.Name]) != 0 {
		t.Fatal("a kill outside every run was counted")
	}
	rt.endPvpZoneRun(testDivision, a)
	if !carriesPvpZoneLine(frames[a.Name], "Your run is over. Kills: 2.") {
		t.Fatal("the member did not read his count at the end of his run")
	}

	rt, clock, a, v, frames = newPvpZoneRunPair(t, "1")
	joinPvpZoneRun(rt, clock, a, v)
	rt.pvpZoneRunKillInDoor(testDivision, a, v, clock.NowMs())
	if len(frames[a.Name]) != 0 || len(frames[v.Name]) != 0 {
		t.Fatal("a kill inside one run was counted")
	}
}
