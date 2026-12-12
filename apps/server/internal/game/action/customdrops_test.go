/*
===========================================================================

customdrops_test.go - a kill under the shard's own drop tables

===========================================================================
*/

package action

import (
	"math/rand/v2"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/customdrops"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/world/monster"
)

// The own row of the fixture: a potion no level-80 monster drops by
// itself, always, in a stack no native drop has.
const (
	customDropItem  = "ITEM_ETC_HP_POTION_01"
	customDropCount = 7
	customDropKills = 200
)

/*
================
customDropFixture

A level-80 character and monster over the shipped items, with a seeded
roll source, and the kills of one table setting counted by kind.
================
*/
type customDropFixture struct {
	rt     *Runtime
	killer *enterworld.Character
	target monster.Instance
}

type customDropTally struct {
	gold, own, native int
}

func newCustomDropFixture(t *testing.T) *customDropFixture {
	t.Helper()
	items := shippedItems(t)
	rt, _, c, target := newCombatTestRuntimeAtLevel(t, 1, yieldProbeLevel)
	rt.deps.(*enterworld.Deps).Items = items
	level := int64(yieldProbeLevel)
	c.Level = &level
	source := rand.New(rand.NewPCG(yieldProbeSeed, 7))
	rt.DropRoll = func() (uint32, error) { return source.Uint32N(yieldProbeRollRange), nil }
	return &customDropFixture{rt: rt, killer: c, target: target}
}

/*
================
customDropFixture.install / kills
================
*/
func (f *customDropFixture) install(t *testing.T, rule []string) {
	t.Helper()
	code := f.target.Ref.Codename
	var rules [][]string
	if rule != nil {
		rules = [][]string{append([]string{"1", code}, rule...)}
	}
	table, err := customdrops.Compile(
		[][]string{{"1", code, customDropItem, "100", "7", "7"}},
		rules,
		customdrops.Sources{Items: f.rt.deps.ItemReferences(), KnownMonster: func(name string) bool { return name == code }},
	)
	if err != nil {
		t.Fatal(err)
	}
	f.rt.CustomDrops = table
}

func (f *customDropFixture) kills() customDropTally {
	pose := monster.Pose{RegionID: f.target.Spawn.RegionID, X: f.target.Spawn.X, Y: f.target.Spawn.Y, Z: f.target.Spawn.Z}
	var tally customDropTally
	for range customDropKills {
		for _, drop := range f.rt.planMonsterKillLoot(f.killer, f.target, pose, f.rt.Now().UnixMilli()) {
			switch {
			case drop.IsGold():
				tally.gold++
			case isCustomDrop(drop):
				tally.own++
			default:
				tally.native++
			}
		}
	}
	return tally
}

func isCustomDrop(drop grounditem.Item) bool {
	return drop.Codename == customDropItem && drop.StackCount == customDropCount
}

/*
================
TestCustomDropsOffIsTheNativeKill

Native: no table, so no own row drops and gold and items fall as authored.
================
*/
func TestCustomDropsOffIsTheNativeKill(t *testing.T) {
	f := newCustomDropFixture(t)
	tally := f.kills()
	if tally.own != 0 || tally.gold == 0 || tally.native == 0 {
		t.Fatalf("native kills: %+v", tally)
	}
}

/*
================
TestCustomDropsAddTheMonstersOwnRows

A listed monster without a monster row keeps gold and the game's own
items, and every kill leaves its own row once.
================
*/
func TestCustomDropsAddTheMonstersOwnRows(t *testing.T) {
	f := newCustomDropFixture(t)
	f.install(t, nil)
	tally := f.kills()
	if tally.own != customDropKills || tally.gold == 0 || tally.native == 0 {
		t.Fatalf("kills with own rows: %+v", tally)
	}
}

/*
================
TestCustomDropRulesSwitchGoldAndNativeItems

Gold and the game's own items are switched apart; the own row drops under
every rule.
================
*/
func TestCustomDropRulesSwitchGoldAndNativeItems(t *testing.T) {
	cases := map[string]struct {
		rule         []string
		gold, native bool
	}{
		"no gold":      {[]string{"0", "1"}, false, true},
		"no own items": {[]string{"1", "0"}, true, false},
		"neither":      {[]string{"0", "0"}, false, false},
	}
	for name, want := range cases {
		f := newCustomDropFixture(t)
		f.install(t, want.rule)
		tally := f.kills()
		if tally.own != customDropKills || (tally.gold > 0) != want.gold || (tally.native > 0) != want.native {
			t.Fatalf("%s: %+v", name, tally)
		}
	}
}

/*
================
TestCustomDropsPassTheLevelGapGate

A killer far above the monster gets no own row, as with every other drop.
================
*/
func TestCustomDropsPassTheLevelGapGate(t *testing.T) {
	f := newCustomDropFixture(t)
	f.install(t, []string{"0", "0"})
	level := int64(yieldProbeLevel) + 40
	f.killer.Level = &level
	if tally := f.kills(); tally.own != 0 || tally.gold != 0 || tally.native != 0 {
		t.Fatalf("kills far above the monster: %+v", tally)
	}
}
