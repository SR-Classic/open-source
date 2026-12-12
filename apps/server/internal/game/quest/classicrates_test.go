/*
===========================================================================

classicrates_test.go - the shard's flat EXP and SP factors on a quest reward

===========================================================================
*/
package quest

import (
	"path/filepath"
	"testing"

	"opensro.online/server/internal/data/store"
	"opensro.online/server/internal/game/action"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/testsupport/clientdata"
)

/*
================
classicRatesTurnIn

Turns quest 29 in (475 EXP, 375 gold, 28 potions) under the given factors
and returns the character afterwards.
================
*/
func classicRatesTurnIn(t *testing.T, rates progression.ClassicRates) *enterworld.Character {
	t.Helper()
	clientdata.RequireGameData(t)
	authority, err := store.Open(filepath.Join(t.TempDir(), "authority"), store.Options{DefaultSkills: rewardTestSkillSeeder})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { authority.Close() })
	definitions := loadTestDefinitions(t)
	definition, ok := definitions.ByRefID(29)
	if !ok {
		t.Fatal("test definition 29 missing")
	}
	definition.RewardExp = 475
	definition.RewardGold = 375
	definition.RewardItems = []RewardItemLead{{ItemCodename: "ITEM_ETC_HP_POTION_01", Count: 28}}
	level, experience, gold := int64(1), int64(0), int64(5_000)
	character := &enterworld.Character{
		Name:             "ratereward",
		ModelCodename:    "CHAR_CH_MAN_ADVENTURER",
		Level:            &level,
		Experience:       &experience,
		Gold:             &gold,
		MissionInventory: potionInventory(10),
		ActiveQuests:     []enterworld.ActiveQuestRecord{BuildActiveQuestRecord(definition, 10)},
	}
	if err := authority.CreateCharacter("global-official", "test-account", character); err != nil {
		t.Fatalf("CreateCharacter: %v", err)
	}
	character = authority.Characters().CharactersForDivision("global-official")[0]
	deps := &enterworld.Deps{Characters: authority.Characters(), Levels: rewardTestLevels{}}
	deps.MutateCharacter = authority.MutateCharacter
	deps.UpdateCharacter = authority.UpdateCharacter
	deps.ReadCharacter = func(divisionID string, read func()) {
		authority.ReadCharacters(divisionID, func([]*enterworld.Character) { read() })
	}
	runtime, err := NewRuntime(deps, definitions, progression.NewRuntime(deps).ExperienceUpdater())
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	if rates.Raised() {
		runtime.ScaleReward = rates.Scale
	}
	runtime.PlanInventory = action.NewRuntime(&enterworld.Deps{Items: fakeItems{}}, nil).PlanQuestInventory
	if _, err := runtime.HandleRewardSelect(character, u32le(29)); err != nil {
		t.Fatalf("HandleRewardSelect: %v", err)
	}
	return character
}

/*
================
TestClassicRatesMultiplyAQuestRewardsExperienceOnly

The experience is multiplied; the gold and the items of the same reward
are what the quest pays natively.
================
*/
func TestClassicRatesMultiplyAQuestRewardsExperienceOnly(t *testing.T) {
	for rate, wantExp := range map[int64]int64{0: 475, 1: 475, 20: 9_500} {
		c := classicRatesTurnIn(t, progression.ClassicRates{Exp: rate, SkillExp: rate})
		if len(c.CompletedQuestIds) != 1 || c.Experience == nil || *c.Experience != wantExp {
			t.Fatalf("x%d: experience %v, completed %v; want %d", rate, c.Experience, c.CompletedQuestIds, wantExp)
		}
		if c.Gold == nil || *c.Gold != 5_375 || len(c.MissionInventory) != 1 || c.MissionInventory[0].StackCount != 28 {
			t.Fatalf("x%d changed the gold or the items: gold %v, inventory %+v", rate, c.Gold, c.MissionInventory)
		}
	}
}
