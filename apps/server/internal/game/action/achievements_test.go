/*
===========================================================================

achievements_test.go - which deed counts for whom, the pay after the door, and the titles

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS). Kills run through
the real settlement (HandleTargetInteract, as the token tests do), the
elixirs through the real handler; the switch is tested on and off.

===========================================================================
*/

package action

import (
	"bytes"
	"encoding/json"
	"testing"
	"unicode/utf16"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/capstage"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

// The goals of the test table.
const (
	achievementKillGoal    = 1
	achievementNamedGoal   = 2
	achievementPlusGoal    = 3
	achievementFailGoal    = 4
	achievementLevelGoal   = 5
	achievementHunterTitle = 1
	achievementClimbTitle  = 2
	achievementPotion      = "ITEM_ETC_HP_POTION_01"
)

/*
================
achievementsTestTable

One kill of anything pays 60 potions (more than one stack of 50) and the
Hunter title; a Mangyang kill, a +1 and a failed elixir finish a goal
each; level 3 pays the Climber title.
================
*/
func achievementsTestTable(t *testing.T) *achievements.Table {
	t.Helper()
	row := func(id, group, name, kind, target, count, title, items string) []string {
		return []string{"1", id, group, "1", "MONSTERS", name, kind, target, count, title, items, "5", "0", "Do it", "0"}
	}
	table, err := achievements.Compile([][]string{
		{"1", "1", "Hunter", "ffaaaa", "1"}, {"1", "2", "Climber", "aaffaa", "0"},
	}, [][]string{
		row("1", "FIRST_KILL", "First blood", "MONSTER", "ANY", "1", "1", achievementPotion+"*60"),
		row("2", "MANGYANG", "Mangyang hunting", "MONSTER", "MOB_CH_MANGNYANG", "1", "0", "-"),
		row("3", "PLUS", "Enhancement", "ALCHEMY_PLUS", "ANY", "1", "0", "-"),
		row("4", "FAIL", "Alchemy failure", "ALCHEMY_FAIL", "ANY", "1", "0", "-"),
		row("5", "CLIMB", "Character level", "LEVEL", "ANY", "3", "2", "-"),
	}, achievements.Sources{
		Monster: func(codename string) (bool, bool) { return codename == "MOB_CH_MANGNYANG", false },
		Item: func(codename string) (uint32, bool) {
			if codename != achievementPotion {
				return 0, false
			}
			return testItems()[achievementPotion].RefObjID, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return table
}

/*
================
achievementsKill

One fatal blow by the actor on the fixture's Mangyang, which an outsider
has already hit for 99 of its 100 HP. A partner stands beside the actor;
shareOptions are the options of the actor's party with him (no party
when negative). on is the switch.
================
*/
func achievementsKill(t *testing.T, on bool, shareOptions int) (actor, partner, outsider *enterworld.Character) {
	t.Helper()
	rt, _, actor, target := newCombatTestRuntime(t, 100)
	if on {
		rt.achievements = &achievementsRuntime{table: achievementsTestTable(t)}
	}
	source := fixtureCharacters(rt.deps.(*enterworld.Deps).Characters)
	partnerCopy, outsiderCopy := *actor, *actor
	partnerCopy.ID, partnerCopy.Name, partnerCopy.MissionInventory = 4, "partner", nil
	outsiderCopy.ID, outsiderCopy.Name, outsiderCopy.MissionInventory = 5, "outsider", nil
	partner, outsider = &partnerCopy, &outsiderCopy
	source[testDivision] = append(source[testDivision], partner, outsider)
	if shareOptions >= 0 {
		actorGID, partnerGID := enterworld.ObjectIDForCharacter(actor), enterworld.ObjectIDForCharacter(partner)
		rt.RewardParties = func(string) []RewardParty {
			return []RewardParty{{Order: 1, Options: uint8(shareOptions), LeaderID: actorGID, Members: []uint32{actorGID, partnerGID}}}
		}
	}
	hits := rt.Monsters.ApplyDamageSequence(testDivision, target.Gid, 100, []simulation.MonsterDamagePlan{
		{GID: target.Gid, Damage: 99, CreditGID: enterworld.ObjectIDForCharacter(outsider)},
	})
	if len(hits) != 1 || hits[0].Fatal {
		t.Fatal("nonfatal contribution setup failed")
	}
	rt.DropRoll = constantDropRoll(0)
	rt.HandleTargetInteract(testDivision, actor, wire.SkillAction{ActionId: 2, HasTarget: true, TargetGid: target.Gid}.Encode())
	if on && len(rt.achievements.pending) == 0 {
		t.Fatal("the kill finished no goal for anybody")
	}
	return actor, partner, outsider
}

/*
================
achievementCount
================
*/
func achievementCount(c *enterworld.Character, key string) int64 {
	if c.SrAchievements == nil {
		return 0
	}
	return c.SrAchievements.Counters[key]
}

/*
================
TestAchievementsKillCountsKillerAndSharingParty

The killer and his experience-sharing party member count the kill; the
outsider who dealt nearly all the damage, and a party member of a party
that does not share, do not. Off, nobody counts.
================
*/
func TestAchievementsKillCountsKillerAndSharingParty(t *testing.T) {
	actor, partner, outsider := achievementsKill(t, true, partyShareOption)
	for _, c := range []*enterworld.Character{actor, partner} {
		if achievementCount(c, "MONSTER:ANY") != 1 || achievementCount(c, "MONSTER:MOB_CH_MANGNYANG") != 1 {
			t.Fatalf("%s counted %+v", c.Name, c.SrAchievements)
		}
		if c.SrAchievements.Done[achievementKillGoal] == 0 || c.SrAchievements.Titles[achievementHunterTitle] == 0 {
			t.Fatalf("%s did not finish the first kill: %+v", c.Name, c.SrAchievements)
		}
	}
	if outsider.SrAchievements != nil {
		t.Fatalf("the outsider counted %+v", outsider.SrAchievements)
	}
	actor, partner, _ = achievementsKill(t, true, 0)
	if achievementCount(actor, "MONSTER:ANY") != 1 || partner.SrAchievements != nil {
		t.Fatalf("a party that does not share: actor %+v, partner %+v", actor.SrAchievements, partner.SrAchievements)
	}
	actor, partner, outsider = achievementsKill(t, false, partyShareOption)
	if actor.SrAchievements != nil || partner.SrAchievements != nil || outsider.SrAchievements != nil {
		t.Fatal("the switch is off, yet a kill was counted")
	}
}

/*
================
TestAchievementsKillsThatNeverCount

A GM-made monster, the GM kill path and the training dummy count for
nobody.
================
*/
func TestAchievementsKillsThatNeverCount(t *testing.T) {
	rt, _, actor, target := newCombatTestRuntime(t, 100)
	rt.achievements = &achievementsRuntime{table: achievementsTestTable(t)}
	impact := simulation.MonsterDamageResult{Fatal: true, Instance: target}
	if rt.achievementKillStart(actor, rewardRoster{}, impact, true) == nil {
		t.Fatal("a hunted monster's kill counts for nobody")
	}
	if rt.achievementKillStart(actor, rewardRoster{}, impact, false) != nil {
		t.Fatal("the GM kill path counted")
	}
	impact.Instance.GMSpawned = true
	if rt.achievementKillStart(actor, rewardRoster{}, impact, true) != nil {
		t.Fatal("a GM-made monster counted")
	}
	dummy := simulation.MonsterDamageResult{Fatal: true, Instance: monster.Instance{Ref: monster.MonsterRef{TrainingDummy: true, Codename: "MOB_CH_MANGNYANG"}}}
	rt.settleMonsterInsideDoorCounted(testDivision, actor, rewardRoster{}, dummy, monster.Pose{}, rt.Now().UnixMilli(), true)
	if actor.SrAchievements != nil || len(rt.achievements.pending) != 0 {
		t.Fatalf("the training dummy counted: %+v", actor.SrAchievements)
	}
}

/*
================
achievementsPayRuntime

A plain runtime whose character's work is paid; every pushed frame is
kept by character name, every roster change in peers.
================
*/
func achievementsPayRuntime(t *testing.T) (*Runtime, *enterworld.Character, map[string][]wire.Frame, *[][]wire.Frame) {
	t.Helper()
	c := testCharacter()
	rt, _ := newTestRuntime(c, testItems())
	rt.achievements = &achievementsRuntime{table: achievementsTestTable(t)}
	pushed := map[string][]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, frames []wire.Frame) {
		pushed[name] = append(pushed[name], frames...)
	}
	peers := &[][]wire.Frame{}
	rt.PushShardPeerFrames = func(_, _ string, frames []wire.Frame) {
		*peers = append(*peers, frames)
	}
	return rt, c, pushed, peers
}

/*
================
hasNotice

Whether a frame carries text as a notice (UTF-16 on the wire).
================
*/
func hasNotice(frames []wire.Frame, text string) bool {
	var encoded []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		encoded = append(encoded, byte(unit), byte(unit>>8))
	}
	for _, frame := range frames {
		if bytes.Contains(frame.Payload, encoded) {
			return true
		}
	}
	return false
}

/*
================
achievementsWindow

The last titles window among frames.
================
*/
func achievementsWindow(t *testing.T, frames []wire.Frame) *achievements.Window {
	t.Helper()
	var window *achievements.Window
	for _, frame := range frames {
		if frame.Opcode != achievements.OpWindow {
			continue
		}
		window = &achievements.Window{}
		if err := json.Unmarshal(frame.Payload, window); err != nil {
			t.Fatal(err)
		}
	}
	return window
}

/*
================
bagQuantities

The quantities of codename's stacks in c's bag, slot order.
================
*/
func bagQuantities(c *enterworld.Character, codename string) []int64 {
	var quantities []int64
	for _, row := range c.MissionInventory {
		if row.Codename == codename && row.Slot >= int64(inventory.EquipmentSlotEnd) {
			quantities = append(quantities, row.StackCount)
		}
	}
	return quantities
}

/*
================
TestAchievementsPayAfterTheDoor

A goal finished inside a door is paid on the next tick: its notice, its
title's, 60 potions in stacks of 50 and 10 into the bag with the bag's
line, and the titles window last. Nothing is paid twice.
================
*/
func TestAchievementsPayAfterTheDoor(t *testing.T) {
	rt, c, pushed, _ := achievementsPayRuntime(t)
	finished := rt.achievements.table.CountKill(c, achievements.Kill{Codename: "MOB_CH_BIGEYEGHOST"}, 0, rt.Now().UnixMilli())
	rt.queueAchievements(achievementWork{division: testDivision, name: c.Name, finished: finished})
	if len(pushed) != 0 {
		t.Fatal("a reward was paid inside the door")
	}
	rt.advanceAchievements(rt.Now().UnixMilli())
	frames := pushed[c.Name]
	for _, line := range []string{"Achievement complete: First blood", "New title unlocked: Hunter", achievements.NoticeInBag} {
		if !hasNotice(frames, line) {
			t.Fatalf("the player was not told %q", line)
		}
	}
	if hasNotice(frames, achievements.NoticeLost) || hasNotice(frames, achievements.NoticeInStorage) {
		t.Fatal("a reward that fit the bag was told lost or stored")
	}
	if got := bagQuantities(c, achievementPotion); len(got) != 2 || got[0]+got[1] != 60 || max(got[0], got[1]) != 50 {
		t.Fatalf("potions in the bag %v, want 50 and 10", got)
	}
	window := achievementsWindow(t, frames)
	if frames[len(frames)-1].Opcode != achievements.OpWindow || window == nil || !window.Titles[0].Owned ||
		window.Done != 1 || window.Points != 5 || window.Achievements[0].Tiers[0].Done == 0 {
		t.Fatalf("the window does not close the burst: %+v", window)
	}
	clear(pushed)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if len(pushed) != 0 || len(bagQuantities(c, achievementPotion)) != 2 {
		t.Fatal("the reward was paid twice")
	}
}

/*
================
TestAchievementsRewardLostWhenNothingHasRoom

A full bag and no storage: the reward is lost and the player is told.
================
*/
func TestAchievementsRewardLostWhenNothingHasRoom(t *testing.T) {
	rt, c, pushed, _ := achievementsPayRuntime(t)
	size := uint8(inventory.EquipmentSlotEnd + 1)
	c.InventorySize = size
	c.MissionInventory = []enterworld.InventoryRow{{Slot: int64(inventory.EquipmentSlotEnd), RefObjID: 62, Codename: "ITEM_ETC_GOLD_02",
		TypeFlags: wire.PackTypeFlags(3, 3, 5, 2), StackCount: 1}}
	finished := rt.achievements.table.CountKill(c, achievements.Kill{Codename: "MOB_CH_BIGEYEGHOST"}, 0, rt.Now().UnixMilli())
	rt.queueAchievements(achievementWork{division: testDivision, name: c.Name, finished: finished})
	rt.advanceAchievements(rt.Now().UnixMilli())
	if !hasNotice(pushed[c.Name], achievements.NoticeLost) || len(bagQuantities(c, achievementPotion)) != 0 {
		t.Fatalf("the lost reward: bag %+v", c.MissionInventory)
	}
}

/*
================
TestAchievementsLevelGoalsJudgeGainedLevels

A rise from level 1 to 3 finishes the level-3 goal and unlocks its title
on the next tick; a rise from 3 to 4 finishes nothing more. Off, a rise is
not even written down.
================
*/
func TestAchievementsLevelGoalsJudgeGainedLevels(t *testing.T) {
	rt, c, pushed, _ := achievementsPayRuntime(t)
	rt.AchievementsLevelRaised(testDivision, c, 1, 3)
	if c.SrAchievements != nil {
		t.Fatal("a level was judged inside the grant")
	}
	rt.advanceAchievements(rt.Now().UnixMilli())
	if c.SrAchievements == nil || c.SrAchievements.Done[achievementLevelGoal] == 0 || c.SrAchievements.Titles[achievementClimbTitle] == 0 {
		t.Fatalf("level 3 finished nothing: %+v", c.SrAchievements)
	}
	if !hasNotice(pushed[c.Name], "New title unlocked: Climber") {
		t.Fatal("the title was not told")
	}
	clear(pushed)
	rt.AchievementsLevelRaised(testDivision, c, 3, 4)
	rt.advanceAchievements(rt.Now().UnixMilli())
	if len(pushed) != 0 {
		t.Fatalf("level 4 told %d frames", len(pushed[c.Name]))
	}
	other, _, _, _ := achievementsPayRuntime(t)
	other.achievements = nil
	other.AchievementsLevelRaised(testDivision, c, 1, 3)
	other.advanceAchievements(other.Now().UnixMilli())
}

/*
================
TestAchievementsLoginCountsTheLevelHeld

The level a character has always counts. A level-60
character entering the world finishes the level goals 10 to 60 on the
next tick: their notices, the level-60 title and the level-10 reward
items, then the window. The level-70 goal, which waits for cap 80, stays
open. A second login finishes nothing and opens no door. With the shard
at cap 60 a level-75 character's level-70 goal still waits; at cap 80 a
login finishes it.
================
*/
func TestAchievementsLoginCountsTheLevelHeld(t *testing.T) {
	row := func(id, tier, count, title, items, capLevel string) []string {
		return []string{"1", id, "RISING_STAR", tier, "CHARACTER", "Character level", "LEVEL", "ANY", count, title, items, "5", capLevel, "Reach level " + count, "0"}
	}
	table, err := achievements.Compile([][]string{{"1", "1", "Seasoned", "aabbff", "0"}}, [][]string{
		row("1", "1", "10", "0", achievementPotion+"*5", "0"), row("2", "2", "20", "0", "-", "0"), row("3", "3", "30", "0", "-", "0"),
		row("4", "4", "40", "0", "-", "0"), row("5", "5", "50", "0", "-", "0"), row("6", "6", "60", "1", "-", "0"),
		row("7", "7", "70", "0", "-", "80"),
	}, achievements.Sources{Item: func(codename string) (uint32, bool) {
		ref, known := testItems()[codename]
		if !known {
			return 0, false
		}
		return ref.RefObjID, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	rt, c, pushed, _ := achievementsPayRuntime(t)
	rt.achievements = &achievementsRuntime{table: table}
	level := int64(60)
	c.Level, c.MaxLevel = &level, &level
	levelDoors := 0
	deps := rt.deps.(*enterworld.Deps)
	deps.UpdateCharacter = func(_ *enterworld.Character, label string, update func() bool) bool {
		if label == "achievements-level" {
			levelDoors++
		}
		return update()
	}
	login := func() {
		t.Helper()
		// The roster follows at game-ready (AchievementsSceneRoster): the
		// login's seeds carry nothing of the achievements.
		if packets := rt.AchievementsEntryFrames(testDivision, c); packets != nil {
			t.Fatalf("login packets %+v", packets)
		}
		rt.advanceAchievements(rt.Now().UnixMilli())
	}

	login()
	for id := uint32(1); id <= 6; id++ {
		if c.SrAchievements == nil || c.SrAchievements.Done[id] == 0 {
			t.Fatalf("goal %d is not finished after the login: %+v", id, c.SrAchievements)
		}
	}
	if c.SrAchievements.Done[7] != 0 || c.SrAchievements.Titles[1] == 0 || levelDoors != 1 {
		t.Fatalf("after the login: %+v, %d level doors", c.SrAchievements, levelDoors)
	}
	frames := pushed[c.Name]
	for _, line := range []string{"Achievement complete: Character level I", "Achievement complete: Character level VI",
		"New title unlocked: Seasoned", achievements.NoticeInBag} {
		if !hasNotice(frames, line) {
			t.Fatalf("the player was not told %q", line)
		}
	}
	if got := bagQuantities(c, achievementPotion); len(got) != 1 || got[0] != 5 {
		t.Fatalf("the level-10 reward in the bag: %v", got)
	}
	if window := achievementsWindow(t, frames); frames[len(frames)-1].Opcode != achievements.OpWindow || window.Done != 6 ||
		window.Achievements[0].Have != 60 {
		t.Fatalf("the window after the login: %+v", window)
	}

	clear(pushed)
	login()
	if len(pushed) != 0 || levelDoors != 1 || len(rt.achievements.pending) != 0 {
		t.Fatalf("a second login told %d frames and opened %d level doors", len(pushed[c.Name]), levelDoors)
	}

	level = 75
	rt.CapStage = capstage.Stage{Level: 60}
	login()
	if c.SrAchievements.Done[7] != 0 || levelDoors != 1 {
		t.Fatal("a goal waiting for cap 80 finished at cap 60")
	}
	rt.CapStage = capstage.Stage{Level: 80}
	login()
	if c.SrAchievements.Done[7] == 0 || levelDoors != 2 {
		t.Fatalf("at cap 80 the level-70 goal did not finish: %+v", c.SrAchievements)
	}
}

/*
================
TestAchievementsTitlesRequest

0x7FF3: the window on request; a title not owned is not worn and nobody
is told; an owned one is worn and every session learns it; taking it off
tells everyone the name wears none. Off, or a wrong body, is not
answered.
================
*/
func TestAchievementsTitlesRequest(t *testing.T) {
	rt, c, _, peers := achievementsPayRuntime(t)
	result := rt.HandleAchievements(testDivision, c, achievements.EncodeRequest(achievements.RequestWindow, 0))
	if window := achievementsWindow(t, result.Frames); window == nil || window.Version != achievements.WindowVersion || window.Worn != 0 ||
		len(window.Titles) != 2 || window.Titles[0].From == nil || window.Total != 5 || len(window.Achievements) != 5 {
		t.Fatalf("the window: %+v", window)
	}
	result = rt.HandleAchievements(testDivision, c, achievements.EncodeRequest(achievements.RequestWear, achievementHunterTitle))
	if window := achievementsWindow(t, result.Frames); window == nil || window.Worn != 0 || len(*peers) != 0 || result.DiagnosticRefusal == "" {
		t.Fatalf("a title not owned was worn: %+v, %d pushes", window, len(*peers))
	}
	c.SrAchievements = &domain.SrAchievements{Titles: map[uint32]int64{achievementHunterTitle: 1}}
	result = rt.HandleAchievements(testDivision, c, achievements.EncodeRequest(achievements.RequestWear, achievementHunterTitle))
	if window := achievementsWindow(t, result.Frames); window == nil || window.Worn != achievementHunterTitle || c.SrAchievements.Worn != achievementHunterTitle {
		t.Fatalf("an owned title was not worn: %+v", window)
	}
	want := `{"v":1,"full":false,"titles":[{"n":"asd2","t":"Hunter","c":"#ffaaaa","chat":1}]}`
	if len(*peers) != 1 || (*peers)[0][0].Opcode != achievements.OpRoster || string((*peers)[0][0].Payload) != want {
		t.Fatalf("the roster change: %+v", *peers)
	}
	rt.HandleAchievements(testDivision, c, achievements.EncodeRequest(achievements.RequestWear, achievementHunterTitle))
	if len(*peers) != 1 {
		t.Fatal("wearing the worn title again was told")
	}
	rt.HandleAchievements(testDivision, c, achievements.EncodeRequest(achievements.RequestRemove, 0))
	want = `{"v":1,"full":false,"titles":[{"n":"asd2","t":"","c":""}]}`
	if c.SrAchievements.Worn != 0 || len(*peers) != 2 || string((*peers)[1][0].Payload) != want {
		t.Fatalf("taking it off: worn %d, %d pushes", c.SrAchievements.Worn, len(*peers))
	}
	if result := rt.HandleAchievements(testDivision, c, []byte{9, 0, 0, 0, 0}); len(result.Frames) != 0 {
		t.Fatal("a wrong body was answered")
	}
	rt.achievements = nil
	if result := rt.HandleAchievements(testDivision, c, achievements.EncodeRequest(achievements.RequestWindow, 0)); len(result.Frames) != 0 {
		t.Fatal("the switch is off, yet the request was answered")
	}
}

/*
================
TestAchievementsEntryTellsTheOthers

A title wearer entering the world sends nothing in his login's seeds (his
roster follows at game-ready); the others learn his title. Without a
title nobody is told anything. Off, nothing happens.
================
*/
func TestAchievementsEntryTellsTheOthers(t *testing.T) {
	rt, c, _, peers := achievementsPayRuntime(t)
	c.SrAchievements = &domain.SrAchievements{Worn: achievementHunterTitle, Titles: map[uint32]int64{achievementHunterTitle: 1}}
	if packets := rt.AchievementsEntryFrames(testDivision, c); packets != nil {
		t.Fatalf("entry packets %+v", packets)
	}
	if len(*peers) != 1 || string((*peers)[0][0].Payload) != `{"v":1,"full":false,"titles":[{"n":"asd2","t":"Hunter","c":"#ffaaaa","chat":1}]}` {
		t.Fatalf("the others were told %+v", *peers)
	}
	quiet, plain, _, quietPeers := achievementsPayRuntime(t)
	if packets := quiet.AchievementsEntryFrames(testDivision, plain); packets != nil || len(*quietPeers) != 0 {
		t.Fatalf("entry without a title: %+v, %d pushes", packets, len(*quietPeers))
	}
	rt.achievements = nil
	if rt.AchievementsEntryFrames(testDivision, c) != nil || len(*peers) != 1 {
		t.Fatal("the switch is off, yet the entry did something")
	}
}

/*
================
TestAchievementsElixirs

A successful normal elixir counts its plus, a failed one a fail, through
the real handler; the finished goal is paid on the tick. An Advanced
Elixir never counts, and an advanced bonus is not part of the plus.
Off, nothing counts.
================
*/
func TestAchievementsElixirs(t *testing.T) {
	for _, on := range []bool{true, false} {
		rt, character := alchemyRuntime()
		if on {
			rt.achievements = &achievementsRuntime{table: achievementsTestTable(t)}
		}
		frames := rt.HandleAlchemyReinforce(testDivision, character, []byte{2, 20, 21})
		if last := frames[len(frames)-1]; last.Opcode != alchemy.OpReinforceResult || last.Payload[0] != 1 {
			t.Fatalf("on=%v: the elixir did not commit", on)
		}
		if !on {
			if character.SrAchievements != nil {
				t.Fatal("the switch is off, yet an elixir was counted")
			}
			continue
		}
		if achievementCount(character, "ALCHEMY_PLUS") != 1 || len(rt.achievements.pending) != 1 ||
			rt.achievements.pending[0].finished[0].Goal.ID != achievementPlusGoal {
			t.Fatalf("a +1 counted %+v", character.SrAchievements)
		}
	}
	rt, character := alchemyRuntime()
	rt.achievements = &achievementsRuntime{table: achievementsTestTable(t)}
	rates, err := alchemy.ParseReinforceRates("2")
	if err != nil {
		t.Fatal(err)
	}
	rt.Alchemy.Rates = rates
	rt.AlchemyRoll = func() (uint32, error) { return 99, nil }
	rt.HandleAlchemyReinforce(testDivision, character, []byte{2, 20, 21})
	if achievementCount(character, "ALCHEMY_FAIL") != 1 || achievementCount(character, "ALCHEMY_PLUS") != 0 {
		t.Fatalf("a failed elixir counted %+v", character.SrAchievements)
	}

	const advancedOption = 700
	rt.Alchemy.Magic = map[uint16]alchemy.Magic{advancedOption: {ID: advancedOption, Name: alchemy.AdvancedOptionName, Degree: 1, Tag: alchemy.MagicTagAdvanced}}
	fresh := testCharacter()
	item := inventory.Item{Slot: 20, Plus: 7, MagicOptions: []uint64{2<<32 | advancedOption}}
	if finished := rt.countAchievementElixirInDoor(fresh, alchemy.Outcome{Items: []inventory.Item{item}, Target: 20, Success: true, Advanced: true}, 1); finished != nil || fresh.SrAchievements != nil {
		t.Fatal("an Advanced Elixir counted")
	}
	rt.countAchievementElixirInDoor(fresh, alchemy.Outcome{Items: []inventory.Item{item}, Target: 20, Success: true}, 1)
	if achievementCount(fresh, "ALCHEMY_PLUS") != 5 {
		t.Fatalf("a +7 carrying a +2 advanced bonus counted %+v", fresh.SrAchievements)
	}
}
