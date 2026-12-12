/*
===========================================================================
betamastery_test.go - beta training and return to native race budgets
===========================================================================
*/
package progression

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
TestBetaMasteryConfiguration
================
*/
func TestBetaMasteryConfiguration(t *testing.T) {
	for _, text := range []string{"", "off", "false", "0", "on", "true", "1", " ON ", "typo"} {
		t.Setenv(EnvBetaMastery, text)
		got, err := BetaMasteryFromEnv()
		if text == "typo" {
			if err == nil {
				t.Fatal("invalid switch admitted")
			}
			continue
		}
		want := int64(0)
		if text == "on" || text == "true" || text == "1" || text == " ON " {
			want = 5000
		}
		if err != nil || got != want {
			t.Fatalf("%q: %d, %v", text, got, err)
		}
	}
}

/*
================
TestBetaMasteryBothRacesAndNativeRestoration

Train beyond each native allowance, then disable the beta policy. Existing
levels and SP survive; further training is refused by the original budget.
================
*/
func TestBetaMasteryBothRacesAndNativeRestoration(t *testing.T) {
	for _, c := range []*enterworld.Character{testCharacter(), testEuCharacter(40)} {
		id := c.Masteries[0].ID
		loadMasterySum(t, c, id, 300)
		rt := newTestRuntime(c)
		rt.MasteryTotalOverride = BetaTotalMasteryCap
		if rt.masteryAllowance(c) != 5000 {
			t.Fatal("wrong beta allowance")
		}
		result := rt.HandleMasteryLevelUp(testDivision, c, masteryPayload(id, 1))
		if result.Frames[0].Payload[0] != wire.ResultSuccess || masteryLevelSum(c) != 301 {
			t.Fatalf("beta training refused: %+v", result)
		}
		sp := *c.SkillPoints
		rt.MasteryTotalOverride = 0
		assertTotalLimitRefusal(t, rt.HandleMasteryLevelUp(testDivision, c, masteryPayload(id, 1)))
		if masteryLevelSum(c) != 301 || *c.SkillPoints != sp {
			t.Fatal("native restoration changed saved training")
		}
	}
}

/*
================
TestBetaMasteryKeepsLevelAndSPGates
================
*/
func TestBetaMasteryKeepsLevelAndSPGates(t *testing.T) {
	for _, c := range []*enterworld.Character{testCharacter(), testEuCharacter(40)} {
		id := c.Masteries[0].ID
		rt := newTestRuntime(c)
		rt.MasteryTotalOverride = BetaTotalMasteryCap
		c.Level = int64Ptr(1)
		c.Masteries[0].Level = 1
		result := rt.HandleMasteryLevelUp(testDivision, c, masteryPayload(id, 1))
		if result.Frames[0].Payload[1] != wire.ErrCodeMasteryLevelLimit {
			t.Fatal("beta bypassed character level", result)
		}
		c.Level = int64Ptr(40)
		c.SkillPoints = int64Ptr(0)
		result = rt.HandleMasteryLevelUp(testDivision, c, masteryPayload(id, 1))
		if result.Frames[0].Payload[0] != wire.ResultError || c.Masteries[0].Level != 1 {
			t.Fatal("beta bypassed SP", result)
		}
	}
}

/*
================
TestStageMasteryCeilingsPerRace

Port-only, not native: SRO_PROGRESSIVE_CAP. Off the allowance and the
published value are native. On, China stops at its ceiling and Europe at
the lower of its own rule and its ceiling; the published value is the
ceiling only where it binds. Trained levels above a ceiling stay.
================
*/
func TestStageMasteryCeilingsPerRace(t *testing.T) {
	china, europe := testCharacter(), testEuCharacter(40)
	rt := newTestRuntime(china)
	if rt.masteryAllowance(china) != TotalMasteryCapChina || rt.PublishedMasteryTotal(china) != 0 {
		t.Fatal("the native game changed the Chinese allowance")
	}
	if rt.masteryAllowance(europe) != 80 || rt.PublishedMasteryTotal(europe) != 0 {
		t.Fatal("the native game changed the European allowance")
	}

	rt.StageMasteryChina, rt.StageMasteryEurope = 210, 120
	if rt.masteryAllowance(china) != 210 || rt.PublishedMasteryTotal(china) != 210 {
		t.Fatalf("China: %d, published %d", rt.masteryAllowance(china), rt.PublishedMasteryTotal(china))
	}
	if rt.masteryAllowance(europe) != 80 || rt.PublishedMasteryTotal(europe) != 0 {
		t.Fatalf("Europe below its ceiling: %d, published %d", rt.masteryAllowance(europe), rt.PublishedMasteryTotal(europe))
	}
	high := testEuCharacter(80)
	if rt.masteryAllowance(high) != 120 || rt.PublishedMasteryTotal(high) != 120 {
		t.Fatalf("Europe at its ceiling: %d, published %d", rt.masteryAllowance(high), rt.PublishedMasteryTotal(high))
	}

	id := china.Masteries[0].ID
	loadMasterySum(t, china, id, 210)
	sp := *china.SkillPoints
	assertTotalLimitRefusal(t, rt.HandleMasteryLevelUp(testDivision, china, masteryPayload(id, 1)))
	if masteryLevelSum(china) != 210 || *china.SkillPoints != sp {
		t.Fatal("a refused training changed the character")
	}
	rt.StageMasteryChina = 0
	result := rt.HandleMasteryLevelUp(testDivision, china, masteryPayload(id, 1))
	if result.Frames[0].Payload[0] != wire.ResultSuccess || masteryLevelSum(china) != 211 {
		t.Fatalf("training after the stage was lifted: %+v", result)
	}
}
