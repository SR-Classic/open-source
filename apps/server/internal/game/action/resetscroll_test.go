/*
===========================================================================

resetscroll_test.go - a reset scroll through the real item-use door

The scroll and its reset happen together or not at all, every state the
rules name refuses the use and leaves the character untouched, and with
the switch off the items do nothing.

===========================================================================
*/

package action

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/statuseffect"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/resetscroll"
	worldgeom "opensro.online/server/internal/game/world"
	"opensro.online/server/internal/game/world/simulation"
)

const (
	// A region of Jangan: a town.
	resetTestTown = 23687
	// The scroll's bag slot in these tests.
	resetTestSlot = 21
	// The highest level the fixture reached. Its current level stays the
	// fixture's own (the combat fixture reads the level-1 row).
	resetTestMaxLevel = 60
)

/*
================
resetScrollRef

A reset scroll row as the shard's item table carries it: the recall's
type, the later client's parameter (2 stat, 5 skill) and one level
requirement.
================
*/
func resetScrollRef(codename string, level int64) *enterworld.ItemRef {
	id, param := uint32(7000520), 2.0
	if codename == resetscroll.SkillScrollItem {
		id, param = 7000521, 5
	}
	return &enterworld.ItemRef{RefObjID: id, Codename: codename, TypeIDs: [4]int64{3, 3, 13, 13}, Country: 3,
		ReqQuadTypes:  [4]int64{1, -1, -1, -1},
		ReqQuadValues: [4]int64{level, 0, 0, 0},
		NativeFields:  enterworld.NewNativeFields(map[string]float64{"canUse": 1, "itemParam1_29c": param})}
}

/*
================
resetScrollFixture

A character in town that reached level 60, spent 100 points on STR and 77
on INT, holds one paid skill of three ranks with a quick slot on it, one
mastery at level 3, 500 skill points and count scrolls of one kind. The
resets are the real ones, wired as GameWorld wires them.
================
*/
func resetScrollFixture(t *testing.T, codename string, count int64) (*Runtime, *enterworld.Character, *fakeClock) {
	t.Helper()
	c := testCharacter()
	c.MaxLevel = testInt64(resetTestMaxLevel)
	c.Strength, c.Intellect, c.StatPoints = testInt64(79+100), testInt64(79+77), testInt64(0)
	c.SkillPoints = testInt64(500)
	c.Skills = []uint32{1, 103}
	c.Masteries = enterworld.DefaultMasteries(enterworld.ResolveCharacterRaceKey(c))
	c.Masteries[0].Level = 3
	c.QuickSlots = []enterworld.QuickSlotBinding{{Slot: 0, Kind: 0x49, Payload: 103}, {Slot: 1, Kind: 0x49, Payload: 1}}
	c.World = resetTestWorld(resetTestTown)
	items := testItems()
	ref := resetScrollRef(codename, 1)
	items[codename] = ref
	c.MissionInventory = []enterworld.InventoryRow{{Slot: resetTestSlot, RefObjID: ref.RefObjID,
		Codename: codename, TypeFlags: ref.TypeFlags(), StackCount: count}}
	rt, clock := newTestRuntime(c, items)
	deps := rt.deps.(*enterworld.Deps)
	deps.Levels = overCapLevels{}
	deps.Skills = withdrawalSkills{staticSkillSource{
		1:   {ID: 1, Group: 172, Level: 1, Codename: "SKILL_PUNCH_01"},
		101: {ID: 101, Group: 77, Level: 1, SPCost: 2, Codename: "SKILL_CH_FIRE_GANGGI_A_01"},
		102: {ID: 102, Group: 77, Level: 2, SPCost: 7, Codename: "SKILL_CH_FIRE_GANGGI_A_02"},
		103: {ID: 103, Group: 77, Level: 3, SPCost: 13, Codename: "SKILL_CH_FIRE_GANGGI_A_03"},
		900: {ID: 900, Group: 900, Level: 1, Codename: "SKILL_MALL_MOVE_SPEED_UP_50_01"},
	}}
	stats := progression.NewRuntime(deps)
	rt.ResetScrolls = true
	rt.ResetStats, rt.ResetSkills = stats.StatResetUpdater(), stats.SkillResetUpdater()
	rt.Worlds.Forget(simulation.WorldKey(testDivision, c.Name))
	if !rt.inTown(testDivision, c) {
		t.Fatal("the fixture does not stand in a town")
	}
	return rt, c, clock
}

/*
================
resetTestWorld

A character's place in the ordinary world, standing in region.
================
*/
func resetTestWorld(region int64) *enterworld.CharacterWorld {
	x, y, z := 960.0, 20.0, 458.0
	return &enterworld.CharacterWorld{Spawn: &enterworld.WorldSpawn{RegionID: testInt64(region), X: &x, Y: &y, Z: &z}}
}

/*
================
useResetScroll

One 0x75BD for the fixture's scroll slot.
================
*/
func useResetScroll(rt *Runtime, c *enterworld.Character, codename string) OpResult {
	payload := []byte{resetTestSlot, 0, 0}
	binary.LittleEndian.PutUint16(payload[1:], resetScrollRef(codename, 1).TypeFlags())
	return rt.HandleItemUse(testDivision, c, payload)
}

/*
================
resetScrollCount

How many scrolls the bag still holds.
================
*/
func resetScrollCount(c *enterworld.Character) int64 {
	total := int64(0)
	for _, row := range c.MissionInventory {
		if resetscroll.KindOf(row.Codename) != resetscroll.KindNone {
			total += row.StackCount
		}
	}
	return total
}

/*
================
resetRefused

Whether result is a refusal that carries line, with the item-use answer
that releases the client's pending use in front.
================
*/
func resetRefused(result OpResult, line string) bool {
	if len(result.Frames) != 2 ||
		!bytes.Equal(result.Frames[0].Payload, wire.EncodeItemUseError(errCodeItemCannotBeUsed)) {
		return false
	}
	return bytes.Equal(result.Frames[1].Payload, wire.NotificationFrame(line).Payload)
}

/*
================
TestStatResetScrollResetsAndIsSpentInOneStep

One use: STR and INT at 79, 177 points in the pool, one scroll gone. The
second use finds nothing spent and keeps its scroll.
================
*/
func TestStatResetScrollResetsAndIsSpentInOneStep(t *testing.T) {
	rt, c, _ := resetScrollFixture(t, resetscroll.StatScrollItem, 2)
	result := useResetScroll(rt, c, resetscroll.StatScrollItem)
	if *c.Strength != 79 || *c.Intellect != 79 || *c.StatPoints != 177 || resetScrollCount(c) != 1 {
		t.Fatalf("STR %d INT %d points %d scrolls %d; want 79 79 177 and 1 scroll left (%+v)",
			*c.Strength, *c.Intellect, *c.StatPoints, resetScrollCount(c), result)
	}
	// The receipt first, and the word ahead of the points it explains.
	word, points := -1, -1
	for i, frame := range result.Frames {
		if frame.Opcode == resetscroll.OpDone {
			word = i
		}
		if frame.Opcode == wire.OpPointsUpdate {
			points = i
		}
	}
	if result.Frames[0].Opcode != wire.OpItemUseResponse || word < 0 || points < word {
		t.Fatalf("frames %+v; want the use receipt first and the word ahead of the points", result.Frames)
	}
	// The skills are not the stat scroll's to touch.
	if !reflect.DeepEqual(c.Skills, []uint32{1, 103}) || *c.SkillPoints != 500 || c.Masteries[0].Level != 3 {
		t.Fatalf("the stat scroll touched skills %v, points %d, mastery %d", c.Skills, *c.SkillPoints, c.Masteries[0].Level)
	}
	result = useResetScroll(rt, c, resetscroll.StatScrollItem)
	if !resetRefused(result, resetscroll.NothingLine) || resetScrollCount(c) != 1 || *c.StatPoints != 177 {
		t.Fatalf("second use: %+v, scrolls %d, points %d; want nothing to reset and the scroll kept",
			result.Frames, resetScrollCount(c), *c.StatPoints)
	}
}

/*
================
TestSkillResetScrollResetsAndIsSpentInOneStep

One use: the paid skill is forgotten (2+7+13), the mastery is at 0 (two
priced levels of 10), 542 points, the scroll gone, the forgotten skill's
quick slot empty, its running buff ended and an item's buff kept.
================
*/
func TestSkillResetScrollResetsAndIsSpentInOneStep(t *testing.T) {
	rt, c, _ := resetScrollFixture(t, resetscroll.SkillScrollItem, 1)
	now := rt.Now().UnixMilli()
	for token, skill := range map[uint32][2]uint32{9: {103, 77}, 10: {900, 900}} {
		if !rt.effects.Apply(statuseffect.Effect{DivisionID: testDivision, CharacterName: c.Name, SkillID: skill[0],
			SkillGroup: skill[1], InstanceToken: token, State: statuseffect.StateActive, StartedAtMs: now - 2000,
			DurationPresent: true, ExpiresAtMs: now + 600000}) {
			t.Fatalf("effect %d did not install", token)
		}
	}
	result := useResetScroll(rt, c, resetscroll.SkillScrollItem)
	if !reflect.DeepEqual(c.Skills, []uint32{1}) || *c.SkillPoints != 542 || c.Masteries[0].Level != 0 || resetScrollCount(c) != 0 {
		t.Fatalf("skills %v points %d mastery %d scrolls %d; want [1] 542 0 0 (%+v)",
			c.Skills, *c.SkillPoints, c.Masteries[0].Level, resetScrollCount(c), result)
	}
	want := []enterworld.QuickSlotBinding{{Slot: 0}, {Slot: 1, Kind: 0x49, Payload: 1}}
	if !reflect.DeepEqual(c.QuickSlots, want) {
		t.Fatalf("quick slots %v; want %v", c.QuickSlots, want)
	}
	held := map[uint32]bool{}
	for _, effect := range rt.effects.Snapshot(testDivision, c.Name) {
		held[effect.InstanceToken] = true
	}
	if held[9] || !held[10] {
		t.Fatalf("effects held %v; want the forgotten skill's buff ended and the item's buff kept", held)
	}
	// The stats are not the skill scroll's to touch.
	if *c.Strength != 179 || *c.Intellect != 156 || *c.StatPoints != 0 {
		t.Fatalf("the skill scroll touched STR %d INT %d points %d", *c.Strength, *c.Intellect, *c.StatPoints)
	}
}

/*
================
TestResetScrollRefusalsChangeNothing

Every state that forbids the scroll: the use is refused with its line,
and the whole character, the scroll included, is as it was.
================
*/
func TestResetScrollRefusalsChangeNothing(t *testing.T) {
	field := int64(0)
	for id := 0; id <= 0xffff && field == 0; id++ {
		if allowed, known := worldgeom.RegionPlayerCombat(uint16(id)); known && allowed {
			field = int64(id)
		}
	}
	if field == 0 {
		t.Fatal("no region allows player combat")
	}
	suit := wire.PackTypeFlags(3, 1, 7, 1)
	for name, test := range map[string]struct {
		line string
		bend func(*Runtime, *enterworld.Character, *fakeClock)
	}{
		"outside a town": {resetscroll.TownLine, func(rt *Runtime, c *enterworld.Character, _ *fakeClock) {
			c.World = resetTestWorld(field)
			rt.Worlds.Forget(simulation.WorldKey(testDivision, c.Name))
		}},
		"in battle": {resetscroll.BattleLine, func(_ *Runtime, c *enterworld.Character, clock *fakeClock) {
			c.BattleUntilMs = clock.NowMs() + 1
		}},
		"in berserk": {resetscroll.BattleLine, func(_ *Runtime, c *enterworld.Character, clock *fakeClock) {
			c.BerserkUntilMs = clock.NowMs() + 1
		}},
		"in a job suit": {resetscroll.JobLine, func(_ *Runtime, c *enterworld.Character, _ *fakeClock) {
			c.MissionInventory = append(c.MissionInventory, enterworld.InventoryRow{Slot: enterworld.JobSuitSlot,
				RefObjID: 1, Codename: "ITEM_TEST_TRADER_SUIT", TypeFlags: suit, StackCount: 1})
		}},
		"with a transport out": {resetscroll.RideLine, func(_ *Runtime, c *enterworld.Character, _ *fakeClock) {
			c.ActiveCOS = &enterworld.CharacterCOS{GID: 77, RefObjID: 3914, Codename: "COS_T_DHORSE3", CurrentHP: 100, Summoned: true}
		}},
		"in another world instance": {resetscroll.ModeLine, func(_ *Runtime, c *enterworld.Character, _ *fakeClock) {
			instance := uint32(0x20001)
			c.World.PackedInstance = &instance
		}},
		"while teleporting": {resetscroll.BusyLine, func(_ *Runtime, c *enterworld.Character, _ *fakeClock) {
			c.NativeTeleportMode = 1
		}},
		"while trading": {resetscroll.BusyLine, func(rt *Runtime, c *enterworld.Character, _ *fakeClock) {
			rt.Exchanges.Open(testDivision, c.Name, "other")
		}},
	} {
		for _, codename := range []string{resetscroll.StatScrollItem, resetscroll.SkillScrollItem} {
			t.Run(name+"/"+strings.TrimPrefix(codename, "ITEM_SR_CLASSIC_"), func(t *testing.T) {
				rt, c, clock := resetScrollFixture(t, codename, 1)
				test.bend(rt, c, clock)
				before, _ := json.Marshal(c)
				result := useResetScroll(rt, c, codename)
				after, _ := json.Marshal(c)
				if !resetRefused(result, test.line) || !bytes.Equal(before, after) {
					t.Fatalf("frames %+v, changed=%v; want the refusal %q and nothing changed",
						result.Frames, !bytes.Equal(before, after), test.line)
				}
			})
		}
	}
}

/*
================
TestResetScrollCommonDoorRefusals

What the common use door judges before the scroll's own arm: the dead,
the item row's level requirement, and a request with a tail.
================
*/
func TestResetScrollCommonDoorRefusals(t *testing.T) {
	for _, codename := range []string{resetscroll.StatScrollItem, resetscroll.SkillScrollItem} {
		rt, c, _ := resetScrollFixture(t, codename, 1)
		before, _ := json.Marshal(c)
		unchanged := func(step string, result OpResult, want []byte) {
			t.Helper()
			after, _ := json.Marshal(c)
			if len(result.Frames) != 1 || !bytes.Equal(result.Frames[0].Payload, want) || !bytes.Equal(before, after) {
				t.Fatalf("%s %s: frames %+v, changed=%v", codename, step, result.Frames, !bytes.Equal(before, after))
			}
		}
		// The item row asks level 60; the fixture's current level is 1.
		rt.deps.ItemReferences().(staticItemSource)[codename].ReqQuadValues[0] = 60
		unchanged("below the level", useResetScroll(rt, c, codename), wire.EncodeItemUseError(wire.ErrCodeItemUseLevelRequired))
		rt.deps.ItemReferences().(staticItemSource)[codename].ReqQuadValues[0] = 1

		payload := []byte{resetTestSlot, 0, 0, 9}
		binary.LittleEndian.PutUint16(payload[1:], resetScrollRef(codename, 1).TypeFlags())
		unchanged("with a tail", rt.HandleItemUse(testDivision, c, payload), wire.EncodeItemUseError(wire.ErrCodeInvalidRequest))

		c.CurrentHP = testInt64(0)
		before, _ = json.Marshal(c)
		unchanged("dead", useResetScroll(rt, c, codename), wire.EncodeItemUseError(wire.ErrCodeItemUseDead))
	}
}

/*
================
TestResetScrollsDoNothingWithTheSwitchOff

Off is native: the items are of no family, a use is refused without a
word and nothing is read or written.
================
*/
func TestResetScrollsDoNothingWithTheSwitchOff(t *testing.T) {
	for _, codename := range []string{resetscroll.StatScrollItem, resetscroll.SkillScrollItem} {
		rt, c, _ := resetScrollFixture(t, codename, 1)
		rt.ResetScrolls = false
		called := false
		rt.ResetStats = func(*enterworld.Character) ([]wire.Frame, resetscroll.Outcome) {
			called = true
			return nil, resetscroll.OutcomeDone
		}
		rt.ResetSkills = func(*enterworld.Character) ([]wire.Frame, []uint32, resetscroll.Outcome) {
			called = true
			return nil, nil, resetscroll.OutcomeDone
		}
		before, _ := json.Marshal(c)
		result := useResetScroll(rt, c, codename)
		after, _ := json.Marshal(c)
		if called || !bytes.Equal(before, after) || result.DiagnosticRefusal == "" ||
			len(result.Frames) != 1 || !bytes.Equal(result.Frames[0].Payload, wire.EncodeItemUseError(wire.ErrCodeInvalidRequest)) {
			t.Fatalf("%s with the switch off: called=%v changed=%v result %+v", codename, called, !bytes.Equal(before, after), result)
		}
	}
}

/*
================
TestResetScrollKeepsTheScrollWhenTheResetDoesNotStand

A record that does not add up, and a skill without its row: the owner's
line, the scroll still in the bag, the character untouched.
================
*/
func TestResetScrollKeepsTheScrollWhenTheResetDoesNotStand(t *testing.T) {
	rt, c, _ := resetScrollFixture(t, resetscroll.StatScrollItem, 1)
	*c.Strength += 40
	before, _ := json.Marshal(c)
	result := useResetScroll(rt, c, resetscroll.StatScrollItem)
	after, _ := json.Marshal(c)
	if !resetRefused(result, resetscroll.MismatchLine) || !bytes.Equal(before, after) {
		t.Fatalf("a boosted record: frames %+v, changed=%v", result.Frames, !bytes.Equal(before, after))
	}

	rt, c, _ = resetScrollFixture(t, resetscroll.SkillScrollItem, 1)
	c.Skills = append(c.Skills, 4242)
	before, _ = json.Marshal(c)
	result = useResetScroll(rt, c, resetscroll.SkillScrollItem)
	after, _ = json.Marshal(c)
	if !resetRefused(result, resetscroll.FailedLine) || !bytes.Equal(before, after) {
		t.Fatalf("an unknown skill: frames %+v, changed=%v", result.Frames, !bytes.Equal(before, after))
	}
}

/*
================
TestResetScrollsAreAdmittedByCodenameOnly

A row of the recall's type with the skill parameter but another name is
the native recall, never a reset: only the two names open the family.
================
*/
func TestResetScrollsAreAdmittedByCodenameOnly(t *testing.T) {
	other := resetScrollRef(resetscroll.SkillScrollItem, 1)
	other.Codename = "ITEM_MALL_STATS_POINT_RECALL"
	if family := admittedItemUseFamily(other); family != itemUseStatRecall {
		t.Fatalf("a recall row was admitted as family %d", family)
	}
	for _, codename := range []string{resetscroll.StatScrollItem, resetscroll.SkillScrollItem} {
		if family := admittedItemUseFamily(resetScrollRef(codename, 60)); family != itemUseResetScroll {
			t.Fatalf("%s was admitted as family %d", codename, family)
		}
	}
}
