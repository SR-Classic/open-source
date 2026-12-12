/*
===========================================================================

pvpzoneloot_test.go - a zone's death rules: loot list, kill reward, return point

===========================================================================
*/

package action

import (
	"strconv"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/pvpzone"
)

// The items of these tests: two a zone may list, one it never does.
const (
	pvpZoneDust   = "ITEM_ETC_UW_TEST_DUST"
	pvpZoneStone  = "ITEM_ETC_UW_TEST_STONE"
	pvpZonePotion = "ITEM_ETC_HP_POTION_01"
)

/*
================
stockPvpZoneBag

Installs the test items and gives c five dust in bag slot 13, three
potions in slot 14 and one stone in slot 15.
================
*/
func stockPvpZoneBag(rt *Runtime, c *enterworld.Character) {
	refs := rt.deps.ItemReferences().(staticItemSource)
	for i, codename := range []string{pvpZoneDust, pvpZonePotion, pvpZoneStone} {
		ref := &enterworld.ItemRef{RefObjID: uint32(9001 + i), Codename: codename, TypeIDs: [4]int64{3, 3, 1, 1}, CanDropOnDeath: true}
		refs[codename] = ref
		c.MissionInventory = append(c.MissionInventory, enterworld.InventoryRow{Slot: int64(13 + i), RefObjID: ref.RefObjID,
			Codename: codename, TypeFlags: ref.TypeFlags(), VarianceBits: "0", StackCount: int64(5 - 2*i)})
	}
}

/*
================
carriedPvpZoneItems

The codenames in c's bag, by slot.
================
*/
func carriedPvpZoneItems(c *enterworld.Character) map[int64]string {
	carried := map[int64]string{}
	for _, row := range c.MissionInventory {
		if row.Slot >= 13 {
			carried[row.Slot] = row.Codename
		}
	}
	return carried
}

/*
================
TestPvpZoneDeathDropsTheLootList

A death in a zone, by a player here, leaves every listed bag item on the
ground without an owner and keeps the rest. The native drop roll does not
run there, and outside the zone or without the setting nothing of this
happens.
================
*/
func TestPvpZoneDeathDropsTheLootList(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZone(t, "0", "xxx", []string{pvpZoneDust, pvpZoneStone})
	level := int64(40)
	a.Level, v.Level = &level, &level
	v.MissionInventory = nil
	stockPvpZoneBag(rt, v)
	rolled := false
	rt.CombatRoll = func() (uint32, error) { rolled = true; return 0, nil }
	cost := rt.settleDeathCostInDoor(testDivision, v, deathKiller{player: a}, clock.NowMs())
	carried := carriedPvpZoneItems(v)
	if carried[13] != "" || carried[15] != "" || carried[14] != pvpZonePotion {
		t.Fatalf("after the death the bag holds %v, want only the potion in slot 14", carried)
	}
	ground := rt.Ground.All(testDivision)
	if len(ground) != 2 {
		t.Fatalf("%d items on the ground, want the dust and the stone", len(ground))
	}
	counts := map[string]uint16{}
	for _, item := range ground {
		if item.OwnerJID != 0 {
			t.Fatalf("%s is reserved for %d, want free for anyone", item.Codename, item.OwnerJID)
		}
		counts[item.Codename] = item.StackCount
	}
	if counts[pvpZoneDust] != 5 || counts[pvpZoneStone] != 1 {
		t.Fatalf("stacks on the ground: %v, want 5 dust and 1 stone", counts)
	}
	moves := 0
	for _, frame := range cost.actor {
		if frame.Opcode == wire.OpItemMoveResponse {
			moves++
		}
	}
	held := rt.takePvpZoneDeathFrames(testDivision, v.Name)
	spawns := 0
	for _, frame := range held {
		if frame.Opcode == wire.OpSingleObjectSpawn {
			spawns++
		}
	}
	for _, frame := range cost.public {
		if frame.Opcode == wire.OpSingleObjectSpawn {
			t.Fatal("a drop's spawn went out with the death's other frames instead of waiting for the dead frame")
		}
	}
	if moves != 2 || spawns != 2 {
		t.Fatalf("%d bag frames and %d held spawns, want 2 and 2", moves, spawns)
	}
	if again := rt.takePvpZoneDeathFrames(testDivision, v.Name); again != nil {
		t.Fatalf("the held frames were handed out twice: %d", len(again))
	}
	if rolled {
		t.Fatal("the native drop roll ran in a zone")
	}

	for name, prepare := range map[string]func(*Runtime, *enterworld.Character){
		"outside the zone":    func(rt *Runtime, c *enterworld.Character) { placePvpZoneActor(rt, c, pvpZoneOutside) },
		"without the setting": func(rt *Runtime, _ *enterworld.Character) { rt.PvpZones = nil },
	} {
		rt, clock, a, v := newPvpZonePair(t, true)
		rt.PvpZones = compilePvpZone(t, "0", "xxx", []string{pvpZoneDust, pvpZoneStone})
		rt.NoDeathItemDrop = true
		v.MissionInventory = nil
		stockPvpZoneBag(rt, v)
		prepare(rt, v)
		rt.settleDeathCostInDoor(testDivision, v, deathKiller{player: a}, clock.NowMs())
		if carried := carriedPvpZoneItems(v); len(carried) != 3 || len(rt.Ground.All(testDivision)) != 0 {
			t.Fatalf("%s: the bag holds %v and %d items lie on the ground", name, carried, len(rt.Ground.All(testDivision)))
		}
	}
}

/*
================
TestPvpZoneDeathByMonsterDropsToo

The loot list holds for every death in the zone, a monster's included.
================
*/
func TestPvpZoneDeathByMonsterDropsToo(t *testing.T) {
	rt, clock, _, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZone(t, "0", "xxx", []string{pvpZoneDust})
	v.MissionInventory = nil
	stockPvpZoneBag(rt, v)
	rt.pvpZoneDeathDropsInDoor(testDivision, v, clock.NowMs())
	if carried := carriedPvpZoneItems(v); carried[13] != "" || len(carried) != 2 || len(rt.Ground.All(testDivision)) != 1 {
		t.Fatalf("the bag holds %v and %d items lie on the ground", carried, len(rt.Ground.All(testDivision)))
	}
}

/*
================
TestPvpZoneKillReward

A kill of an opponent leaves one piece of the zone's reward on the ground
where the victim fell, reserved for the killer; nothing enters a bag. A
zone without a reward, a kill outside the zone and a kill of a party
member leave nothing.
================
*/
func TestPvpZoneKillReward(t *testing.T) {
	rt, clock, a, v := newPvpZonePair(t, true)
	rt.PvpZones = compilePvpZone(t, "0", pvpZoneStone, nil)
	stockPvpZoneBag(rt, v)
	bag := len(a.MissionInventory)
	rt.pvpZoneKillRewardInDoor(testDivision, a, v, clock.NowMs())
	frames := rt.takePvpZoneDeathFrames(testDivision, v.Name)
	ground := rt.Ground.All(testDivision)
	if len(ground) != 1 || len(frames) == 0 || len(a.MissionInventory) != bag {
		t.Fatalf("%d items on the ground, %d frames, the killer's bag went from %d to %d rows", len(ground), len(frames), bag, len(a.MissionInventory))
	}
	stone := ground[0]
	if stone.Codename != pvpZoneStone || stone.StackCount != 1 || stone.OwnerJID != enterworld.ObjectIDForCharacter(a) ||
		stone.Position.RegionID != pvpZoneTestRegion {
		t.Fatalf("the reward on the ground: %+v", stone)
	}

	rt.PvpZones = compilePvpZone(t, "0", "xxx", nil)
	rt.pvpZoneKillRewardInDoor(testDivision, a, v, clock.NowMs())
	rt.PvpZones = compilePvpZone(t, "0", pvpZoneStone, nil)
	placePvpZoneActor(rt, v, pvpZoneOutside)
	rt.pvpZoneKillRewardInDoor(testDivision, a, v, clock.NowMs())
	placePvpZoneActor(rt, v, pvpZoneTestRegion)
	rt.RewardParties = func(string) []RewardParty {
		return []RewardParty{{Order: 7, Members: []uint32{enterworld.ObjectIDForCharacter(a), enterworld.ObjectIDForCharacter(v)}}}
	}
	rt.pvpZoneKillRewardInDoor(testDivision, a, v, clock.NowMs())
	if left := len(rt.Ground.All(testDivision)); left != 1 {
		t.Fatalf("a kill that pays nothing left %d items on the ground, want the one stone", left)
	}
}

/*
================
TestPvpZoneRebirthPoint

A corpse in a zone revives at the zone's return point; outside, and
without the setting, the game's own choice stands.
================
*/
func TestPvpZoneRebirthPoint(t *testing.T) {
	rt, _, _, _ := newPvpZonePair(t, true)
	point, ok := rt.pvpZoneRebirth(pvpZoneTestRegion)
	if !ok || point.spawn.RegionID != 23687 || point.spawn.X != 1138 || point.spawn.Y != 250 || point.spawn.Z != 153 {
		t.Fatalf("zone rebirth = %+v, %v", point, ok)
	}
	if _, ok := rt.pvpZoneRebirth(pvpZoneOutside); ok {
		t.Fatal("a corpse outside the zone got the zone's return point")
	}
	rt.PvpZones = nil
	if _, ok := rt.pvpZoneRebirth(pvpZoneTestRegion); ok {
		t.Fatal("a return point without the setting")
	}
}

/*
================
TestPvpZoneDropsFollowTheDeadFrame

A fatal blow in a zone publishes the victim's drops and the kill reward
directly after the victim's dead frame, with nothing but their own
reference frames between: the client holds what follows a dead frame until
the killing hit has landed. No drop goes out ahead of the dead frame.
================
*/
func TestPvpZoneDropsFollowTheDeadFrame(t *testing.T) {
	// The combat fixture fights where its world has ground, so the zone is
	// laid over the fixture's own region instead of moving the pair.
	rt, _, a, v := newPvpPair(t)
	a.Aggressions = nil
	x, y := strconv.Itoa(int(pvpRegion&0xff)), strconv.Itoa(int(pvpRegion>>8))
	table, err := pvpzone.Compile(
		[][]string{{"1", "TEST", "0", pvpZoneStone, "0", "0", "0", "0", "0", "0", "0", "0", "0", "0"}},
		[][]string{{"1", "TEST", x, x, y, y}},
		[][]string{{"1", "TEST", pvpZoneDust}},
		pvpzone.Sources{KnownItem: func(string) bool { return true }},
	)
	if err != nil {
		t.Fatal(err)
	}
	rt.PvpZones = table
	// Real attack rows ask for an enemy; the fixture's rows leave that
	// selector clear, which the relation check reads as a friendly skill.
	skills := rt.deps.SkillData().(staticSkillSource)
	for id, row := range skills {
		row.Replacement.MatchesExecutionSelector = true
		skills[id] = row
	}
	stockPvpZoneBag(rt, v)
	v.CurrentHP = testInt64(1)
	out := rt.HandleTargetInteract(testDivision, a, wire.BasicAttackEngage{TargetGid: enterworld.ObjectIDForCharacter(v)}.Encode())
	if enterworld.CharacterAlive(v) {
		t.Fatalf("the blow was not fatal: %s", out.DiagnosticRefusal)
	}
	references := map[uint16]bool{}
	for _, frame := range rt.groundReferences(rt.Ground.All(testDivision)) {
		references[frame.Opcode] = true
	}
	dead, spawns := -1, 0
	for i, frame := range out.Frames {
		switch {
		case frame.Opcode == 0x3122 && len(frame.Payload) == 6 && frame.Payload[4] == 0 && frame.Payload[5] == 2:
			dead = i
		case frame.Opcode == wire.OpSingleObjectSpawn:
			if dead < 0 {
				t.Fatalf("frame %d is a drop's spawn ahead of the dead frame", i)
			}
			for between := dead + 1; between < i; between++ {
				if op := out.Frames[between].Opcode; op != wire.OpSingleObjectSpawn && !references[op] {
					t.Fatalf("frame %d (opcode %#x) stands between the dead frame and a drop", between, op)
				}
			}
			spawns++
		}
	}
	if dead < 0 || spawns != 2 {
		t.Fatalf("dead frame at %d and %d drops after it, want the dust and the reward", dead, spawns)
	}
	if left := rt.takePvpZoneDeathFrames(testDivision, v.Name); left != nil {
		t.Fatalf("%d frames were never published", len(left))
	}
}
