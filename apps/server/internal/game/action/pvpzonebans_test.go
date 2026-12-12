/*
===========================================================================

pvpzonebans_test.go - a zone's bans: scrolls, resurrection, pick pets

===========================================================================
*/

package action

import (
	"bytes"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pk"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
compilePvpZoneBans

The test zone with its three ban cells as given.
================
*/
func compilePvpZoneBans(t *testing.T, scrolls, resurrection, pickPet string) *pvpzone.Table {
	return compilePvpZoneRule(t, scrolls, resurrection, pickPet, "0", "0")
}

/*
================
compilePvpZonePresence

The test zone with the given loot list and its no-logout cell, returning
its dead to region 23687.
================
*/
func compilePvpZonePresence(t *testing.T, noLogout string, loot []string) *pvpzone.Table {
	t.Helper()
	var lootRows [][]string
	for _, item := range loot {
		lootRows = append(lootRows, []string{"1", "TEST", item})
	}
	table, err := pvpzone.Compile(
		[][]string{{"1", "TEST", "0", "xxx", "23687", "1138", "250", "153", "0", "0", "0", "0", "0", noLogout}},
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
compilePvpZoneRule

The test zone with every ban cell and its corpse time as given.
================
*/
func compilePvpZoneRule(t *testing.T, scrolls, resurrection, pickPet, berserk, corpseSeconds string) *pvpzone.Table {
	t.Helper()
	table, err := pvpzone.Compile(
		[][]string{{"1", "TEST", "0", "xxx", "0", "0", "0", "0", scrolls, resurrection, pickPet, berserk, corpseSeconds, "0"}},
		[][]string{{"1", "TEST", "102", "119", "67", "79"}},
		nil,
		pvpzone.Sources{},
	)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
carriesPvpZoneLine

Whether the frames hold the notice of a zone's refusal.
================
*/
func carriesPvpZoneLine(frames []wire.Frame, line string) bool {
	want := wire.NotificationFrame(line)
	for _, frame := range frames {
		if frame.Opcode == want.Opcode && bytes.Equal(frame.Payload, want.Payload) {
			return true
		}
	}
	return false
}

/*
================
TestPvpZoneBansFollowTheirCells

Each ban holds only in a zone whose row sets it, only for a character
standing there, and never without the setting.
================
*/
func TestPvpZoneBansFollowTheirCells(t *testing.T) {
	rt, _, a, _ := newPvpZonePair(t, true)
	asked := func() [3]bool {
		return [3]bool{rt.pvpZoneBarsScrolls(testDivision, a), rt.pvpZoneBarsResurrection(testDivision, a), rt.pvpZoneBarsPickPet(testDivision, a)}
	}
	for cells, want := range map[[3]string][3]bool{
		{"1", "1", "1"}: {true, true, true},
		{"0", "0", "0"}: {false, false, false},
		{"1", "0", "0"}: {true, false, false},
		{"0", "1", "0"}: {false, true, false},
		{"0", "0", "1"}: {false, false, true},
	} {
		rt.PvpZones = compilePvpZoneBans(t, cells[0], cells[1], cells[2])
		if got := asked(); got != want {
			t.Fatalf("cells %v ban %v, want %v", cells, got, want)
		}
		if got := rt.pvpZoneBarsArrival(pvpZoneTestRegion); got != want[0] {
			t.Fatalf("cells %v: arrival barred %v, want %v", cells, got, want[0])
		}
	}
	rt.PvpZones = compilePvpZoneBans(t, "1", "1", "1")
	if rt.pvpZoneBarsArrival(pvpZoneOutside) {
		t.Fatal("a region outside the zone is barred")
	}
	placePvpZoneActor(rt, a, pvpZoneOutside)
	if got := asked(); got != [3]bool{} {
		t.Fatalf("outside the zone the bans answer %v", got)
	}
	placePvpZoneActor(rt, a, pvpZoneTestRegion)
	rt.PvpZones = nil
	if got := asked(); got != [3]bool{} || rt.pvpZoneBarsArrival(pvpZoneTestRegion) {
		t.Fatalf("without the setting the bans answer %v", got)
	}
}

/*
================
TestPvpZoneRefusesReturnCasts

Every return cast shares one admission. In a zone that forbids scrolls it
is refused with the zone's line; the same character passes it where the
row does not forbid them, and outside the zone.
================
*/
func TestPvpZoneRefusesReturnCasts(t *testing.T) {
	rt, _, a, _ := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZoneBans(t, "1", "0", "0")
	var refused OpResult
	if rt.returnCastAdmission(testDivision, a, &refused) || !carriesPvpZoneLine(refused.Frames, pvpZoneScrollLine) {
		t.Fatalf("a return cast in the zone was admitted or refused without the zone's line: %+v", refused.Frames)
	}
	for name, prepare := range map[string]func(){
		"a zone that allows scrolls": func() { rt.PvpZones = compilePvpZoneBans(t, "0", "1", "1") },
		"outside the zone": func() {
			rt.PvpZones = compilePvpZoneBans(t, "1", "0", "0")
			placePvpZoneActor(rt, a, pvpZoneOutside)
		},
	} {
		prepare()
		var result OpResult
		if !rt.returnCastAdmission(testDivision, a, &result) || carriesPvpZoneLine(result.Frames, pvpZoneScrollLine) {
			t.Fatalf("%s: the return cast was refused: %+v", name, result)
		}
	}
}

/*
================
TestPvpZoneRefusesResurrection

A corpse in a zone that forbids it gets no offer and takes no scroll, and
a resurrection cast on it is refused even from its own party, whose
members the zone otherwise leaves alone.
================
*/
func TestPvpZoneRefusesResurrection(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, true)
	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Order: 7, Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(v)}}}
	}
	v.CurrentHP = testInt64(0)
	if enterworld.CharacterAlive(v) {
		t.Fatal("the fixture's victim did not die")
	}
	resu := enterworld.SkillRow{}
	resu.Abnormal.AdmitDeadParty = true
	resu.Targets.Present, resu.Targets.Animal, resu.Targets.DeadBody, resu.Targets.Party = true, true, true, true

	rt.PvpZones = compilePvpZoneBans(t, "0", "1", "0")
	if code := rt.playerSkillTargetWith(testDivision, a, v, resu, clock.NowMs(), 0); code != 0x3006 {
		t.Fatalf("a resurrection cast on a corpse in the zone = %#x, want 0x3006", code)
	}
	if offer := rt.proposeResurrection(testDivision, a, v, resu, clock.NowMs()); offer != nil {
		t.Fatalf("a corpse in the zone got an offer: %d frames", len(offer))
	}
	var scroll OpResult
	if _, ok := rt.resurrectWithScroll(testDivision, v, nil, clock.NowMs(), &scroll); ok || !carriesPvpZoneLine(scroll.Frames, pvpZoneResurrectionLine) {
		t.Fatalf("a resurrection scroll in the zone was used or refused without the zone's line: %+v", scroll.Frames)
	}

	rt.PvpZones = compilePvpZoneBans(t, "1", "0", "1")
	if code := rt.playerSkillTargetWith(testDivision, a, v, resu, clock.NowMs(), 0); code != 0 {
		t.Fatalf("a resurrection cast where the zone allows it = %#x, want admitted", code)
	}
	if rt.pvpZoneBarsResurrection(testDivision, v) {
		t.Fatal("the corpse is still barred where the zone allows resurrection")
	}
}

/*
================
TestPvpZoneRefusesBerserk

In a zone that forbids it the berserk request is answered with a refusal
and the zone's line, and the points are kept. Where the zone allows it
the zone's line never appears.
================
*/
func TestPvpZoneRefusesBerserk(t *testing.T) {
	rt, _, a, _ := newPvpZonePair(t, true)
	a.BerserkPoints = 5
	rt.PvpZones = compilePvpZoneRule(t, "0", "0", "0", "1", "0")
	out := rt.HandleBerserk(testDivision, a, []byte{1})
	if !carriesPvpZoneLine(out.Frames, pvpZoneBerserkLine) || a.BerserkPoints != 5 || a.NativeBodyStatus == 1 {
		t.Fatalf("berserk in the zone: frames %+v, points %d, body %d", out.Frames, a.BerserkPoints, a.NativeBodyStatus)
	}
	rt.PvpZones = compilePvpZoneRule(t, "1", "1", "1", "0", "0")
	if out := rt.HandleBerserk(testDivision, a, []byte{1}); carriesPvpZoneLine(out.Frames, pvpZoneBerserkLine) {
		t.Fatal("the zone's line reached a berserk the zone allows")
	}
}

/*
================
TestPvpZoneCorpseTime

A corpse is due once it has lain in a zone for the zone's time; a zone
with time 0, a living player and a corpse outside the zone are never due.
================
*/
func TestPvpZoneCorpseTime(t *testing.T) {
	rt, clock, _, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZoneRule(t, "0", "0", "0", "0", "10")
	now := clock.NowMs()
	if rt.pvpZoneCorpseDue(testDivision, v, now+60000) {
		t.Fatal("a living player is due")
	}
	v.CurrentHP = testInt64(0)
	v.SiegeDeathAtMs = now
	if rt.pvpZoneCorpseDue(testDivision, v, now+9999) {
		t.Fatal("the corpse is due before its time")
	}
	if !rt.pvpZoneCorpseDue(testDivision, v, now+10000) {
		t.Fatal("the corpse is not due when its time has run out")
	}
	rt.PvpZones = compilePvpZoneRule(t, "0", "0", "0", "0", "0")
	if rt.pvpZoneCorpseDue(testDivision, v, now+600000) {
		t.Fatal("a zone without a corpse time sends its dead home")
	}
	rt.PvpZones = compilePvpZoneRule(t, "0", "0", "0", "0", "10")
	placePvpZoneActor(rt, v, pvpZoneOutside)
	if rt.pvpZoneCorpseDue(testDivision, v, now+600000) {
		t.Fatal("a corpse outside the zone is due")
	}
	rt.PvpZones = nil
	if out := rt.advancePvpZoneCorpses(now + 600000); out != nil {
		t.Fatal("the corpse lane ran without the setting")
	}
}

/*
================
TestPvpZoneRefusesLogout

The logout request is refused in a zone that forbids going offline, and
answered as ever where the zone allows it and outside.
================
*/
func TestPvpZoneRefusesLogout(t *testing.T) {
	rt, _, a, _ := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZonePresence(t, "1", nil)
	if code := rt.departureRefusal(testDivision, a); code != departureRefusedInBattle {
		t.Fatalf("logout in the zone = %d, want refused", code)
	}
	rt.PvpZones = compilePvpZonePresence(t, "0", nil)
	if code := rt.departureRefusal(testDivision, a); code != 0 {
		t.Fatalf("logout where the zone allows it = %d, want admitted", code)
	}
	rt.PvpZones = compilePvpZonePresence(t, "1", nil)
	placePvpZoneActor(rt, a, pvpZoneOutside)
	if code := rt.departureRefusal(testDivision, a); code != 0 {
		t.Fatalf("logout outside the zone = %d, want admitted", code)
	}
}

/*
================
TestPvpZoneDisconnectIsADeath

A connection that ends for good while its player stands alive in a zone
that forbids going offline: he dies there and the loot list lies on the
ground where he stood, and his character is at the return point, alive,
for its next entry. Where the zone allows it, and outside, he just leaves.
================
*/
func TestPvpZoneDisconnectIsADeath(t *testing.T) {
	rt, clock, _, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZonePresence(t, "1", []string{pvpZoneDust})
	v.MissionInventory = nil
	stockPvpZoneBag(rt, v)
	rt.pvpZoneDisconnectFallLocked(testDivision, v.Name)
	ground := rt.Ground.All(testDivision)
	if carried := carriedPvpZoneItems(v); carried[13] != "" || len(carried) != 2 || len(ground) != 1 {
		t.Fatalf("after the disconnect the bag holds %v and %d items lie on the ground", carried, len(ground))
	}
	if ground[0].Position.RegionID != pvpZoneTestRegion {
		t.Fatalf("the loot fell in region %d, want where he stood", ground[0].Position.RegionID)
	}
	home := rt.liveSpawn(simulation.WorldKey(testDivision, v.Name), v, clock.NowMs())
	if home.RegionID != 23687 || !enterworld.CharacterAlive(v) || v.DeathKind != 0 {
		t.Fatalf("after the disconnect the character is at %d, alive %v, death kind %d", home.RegionID, enterworld.CharacterAlive(v), v.DeathKind)
	}
	if left := rt.takePvpZoneDeathFrames(testDivision, v.Name); left != nil {
		t.Fatalf("%d drop frames were never published", len(left))
	}

	for name, prepare := range map[string]func(*Runtime, *enterworld.Character){
		"a zone that allows it": func(rt *Runtime, _ *enterworld.Character) {
			rt.PvpZones = compilePvpZonePresence(t, "0", []string{pvpZoneDust})
		},
		"outside the zone":    func(rt *Runtime, c *enterworld.Character) { placePvpZoneActor(rt, c, pvpZoneOutside) },
		"without the setting": func(rt *Runtime, _ *enterworld.Character) { rt.PvpZones = nil },
	} {
		rt, _, _, v := newPvpZonePair(t, true)
		rt.PvpZones = compilePvpZonePresence(t, "1", []string{pvpZoneDust})
		v.MissionInventory = nil
		stockPvpZoneBag(rt, v)
		prepare(rt, v)
		rt.pvpZoneDisconnectFallLocked(testDivision, v.Name)
		if !enterworld.CharacterAlive(v) || len(carriedPvpZoneItems(v)) != 3 || len(rt.Ground.All(testDivision)) != 0 {
			t.Fatalf("%s: the disconnect cost the player something", name)
		}
	}
}

/*
================
TestPvpZoneLoginReturnsHome

A character that enters the world alive inside a zone that forbids going
offline wakes at the zone's return point without the loot list's items,
and nothing lies on the ground. A dead one wakes there alive.
================
*/
func TestPvpZoneLoginReturnsHome(t *testing.T) {
	rt, clock, _, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZonePresence(t, "1", []string{pvpZoneDust, pvpZoneStone})
	v.MissionInventory = nil
	stockPvpZoneBag(rt, v)
	rt.pvpZoneLoginReturnLocked(testDivision, v.Name, 9)
	at := rt.liveSpawn(simulation.WorldKey(testDivision, v.Name), v, clock.NowMs())
	if at.RegionID != 23687 || at.X != 1138 || at.Z != 153 || !enterworld.CharacterAlive(v) {
		t.Fatalf("after the entry the character stands at %+v, alive %v", at, enterworld.CharacterAlive(v))
	}
	if v.World == nil || v.World.Spawn == nil || v.World.Spawn.RegionID == nil || *v.World.Spawn.RegionID != 23687 {
		t.Fatal("the saved position did not follow")
	}
	if carried := carriedPvpZoneItems(v); len(carried) != 1 || carried[14] != pvpZonePotion || len(rt.Ground.All(testDivision)) != 0 {
		t.Fatalf("after the entry the bag holds %v and %d items lie on the ground", carried, len(rt.Ground.All(testDivision)))
	}

	for name, prepare := range map[string]func(*Runtime, *enterworld.Character){
		"a zone that allows it": func(rt *Runtime, _ *enterworld.Character) {
			rt.PvpZones = compilePvpZonePresence(t, "0", []string{pvpZoneDust})
		},
		"outside the zone":    func(rt *Runtime, c *enterworld.Character) { placePvpZoneActor(rt, c, pvpZoneOutside) },
		"without the setting": func(rt *Runtime, _ *enterworld.Character) { rt.PvpZones = nil },
	} {
		rt, clock, _, v := newPvpZonePair(t, true)
		rt.PvpZones = compilePvpZonePresence(t, "1", []string{pvpZoneDust})
		v.MissionInventory = nil
		stockPvpZoneBag(rt, v)
		prepare(rt, v)
		before := rt.liveSpawn(simulation.WorldKey(testDivision, v.Name), v, clock.NowMs()).RegionID
		rt.pvpZoneLoginReturnLocked(testDivision, v.Name, 9)
		after := rt.liveSpawn(simulation.WorldKey(testDivision, v.Name), v, clock.NowMs()).RegionID
		if after != before || len(carriedPvpZoneItems(v)) != 3 {
			t.Fatalf("%s: the entry moved the character from %d to %d or took items", name, before, after)
		}
	}
}

/*
================
TestPvpZoneDeadOfflineIsHome

A player who is dead in the zone when his connection ends, and one who
enters the world dead in it, stands at the return point alive: going
offline dead is the death window's town button.
================
*/
func TestPvpZoneDeadOfflineIsHome(t *testing.T) {
	for name, leave := range map[string]func(*Runtime, string){
		"connection ends": func(rt *Runtime, who string) { rt.pvpZoneDisconnectFallLocked(testDivision, who) },
		"world entry":     func(rt *Runtime, who string) { rt.pvpZoneLoginReturnLocked(testDivision, who, 9) },
	} {
		rt, clock, _, v := newPvpZonePair(t, true)
		rt.PvpZones = compilePvpZonePresence(t, "1", []string{pvpZoneDust})
		v.CurrentHP = testInt64(0)
		v.DeathKind = uint8(pk.DeathSpecialWorld)
		leave(rt, v.Name)
		at := rt.liveSpawn(simulation.WorldKey(testDivision, v.Name), v, clock.NowMs())
		if at.RegionID != 23687 || !enterworld.CharacterAlive(v) || v.DeathKind != 0 {
			t.Fatalf("%s: the dead player is at %d, alive %v, death kind %d", name, at.RegionID, enterworld.CharacterAlive(v), v.DeathKind)
		}
		if len(rt.Ground.All(testDivision)) != 0 {
			t.Fatalf("%s: a second death dropped something", name)
		}
	}
	rt, clock, _, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZonePresence(t, "0", nil)
	v.CurrentHP = testInt64(0)
	rt.pvpZoneDisconnectFallLocked(testDivision, v.Name)
	if at := rt.liveSpawn(simulation.WorldKey(testDivision, v.Name), v, clock.NowMs()); at.RegionID != pvpZoneTestRegion || enterworld.CharacterAlive(v) {
		t.Fatal("a zone that allows going offline moved or revived a corpse")
	}
}

/*
================
TestPvpZoneReloadIsLeaving

A page reload enters the world again while another session still holds
the character. In a zone that forbids going offline that is leaving: the
character dies where it stands, the loot list lies there, and the entry
finds it at the return point. The session that holds the character
resuming its socket is no entry at all.
================
*/
func TestPvpZoneReloadIsLeaving(t *testing.T) {
	rt, clock, _, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZonePresence(t, "1", []string{pvpZoneDust})
	v.MissionInventory = nil
	stockPvpZoneBag(rt, v)
	key := simulation.WorldKey(testDivision, v.Name)
	// A real admission: the ground registry asks it for the character's
	// population.
	if err := rt.admitPopulationSession(testDivision, v.Name, 7); err != nil {
		t.Fatalf("admit the first session: %v", err)
	}

	rt.pvpZoneLoginReturnLocked(testDivision, v.Name, 7)
	if at := rt.liveSpawn(key, v, clock.NowMs()); at.RegionID != pvpZoneTestRegion || len(carriedPvpZoneItems(v)) != 3 {
		t.Fatalf("a socket resume moved the character to %d or took items: %v", at.RegionID, carriedPvpZoneItems(v))
	}

	rt.pvpZoneLoginReturnLocked(testDivision, v.Name, 9)
	ground := rt.Ground.All(testDivision)
	if len(ground) != 1 || ground[0].Codename != pvpZoneDust || ground[0].Position.RegionID != pvpZoneTestRegion {
		t.Fatalf("after the reload the ground holds %+v, want the dust where he stood", ground)
	}
	if at := rt.liveSpawn(key, v, clock.NowMs()); at.RegionID != 23687 || !enterworld.CharacterAlive(v) || len(carriedPvpZoneItems(v)) != 2 {
		t.Fatalf("after the reload the character is at %d, alive %v, carrying %v", at.RegionID, enterworld.CharacterAlive(v), carriedPvpZoneItems(v))
	}
}
