/*
===========================================================================

teleportbuffs_test.go - which buffs a loading screen ends, with the
shard's switch off and on

===========================================================================
*/

package action

import (
	"testing"

	"opensro.online/server/internal/game/item/statuseffect"
)

/*
================
TestTeleportEndsSkillBookBuffsOnlyWithTheSwitch

A character holds a buff of a skill book, the same buff in the kind an item
leaves behind, and an item mall scroll's buff. Off, a loading screen ends
none of them. On, it ends the skill book's buff and keeps the other two.
================
*/
func TestTeleportEndsSkillBookBuffsOnlyWithTheSwitch(t *testing.T) {
	rt, _, c, _, _ := warlockFixture(t, "SKILL_EU_WARLOCK_SOULA_CHAOS_A_01")
	// An ordinary self buff of the Chinese book: no party aura, which a
	// loading screen ends with the switch off too.
	book, ok := shippedSkills(t).SkillByCodename("SKILL_CH_FIRE_GANGGI_A_01")
	if !ok || book.Aura.Present {
		t.Fatalf("the fire shield row is missing or an aura: %+v", book.Aura)
	}
	scroll, found := shippedSkills(t).SkillByCodename("SKILL_MALL_MOVE_SPEED_UP_50_01")
	if !found {
		t.Fatal("the item mall speed scroll's skill is missing from the shipped data")
	}
	// The runtime reads its skill rows from the fixture's table.
	protected := book
	protected.ID, protected.Group = book.ID+1, book.Group+1
	table := rt.deps.SkillData().(staticSkillSource)
	table[book.ID], table[protected.ID], table[scroll.ID] = book, protected, scroll
	now := rt.Now().UnixMilli()
	const (
		bookToken      = 9
		protectedToken = 10
		scrollToken    = 11
	)
	install := func(effect statuseffect.Effect) {
		t.Helper()
		effect.DivisionID, effect.CharacterName = testDivision, c.Name
		effect.State, effect.StartedAtMs = statuseffect.StateActive, now-2000
		effect.DurationPresent, effect.ExpiresAtMs = true, now+600000
		if !rt.effects.Apply(effect) {
			t.Fatalf("effect %d did not install", effect.InstanceToken)
		}
	}
	install(statuseffect.Effect{SkillID: book.ID, SkillGroup: book.Group, InstanceToken: bookToken})
	// A skill-book row in the protected kind: what an item's use leaves.
	install(statuseffect.Effect{SkillID: book.ID + 1, SkillGroup: book.Group + 1, InstanceToken: protectedToken, DeathProtected: true})
	install(statuseffect.Effect{SkillID: scroll.ID, SkillGroup: scroll.Group, InstanceToken: scrollToken})
	held := func() map[uint32]bool {
		tokens := map[uint32]bool{}
		for _, effect := range rt.effects.Snapshot(testDivision, c.Name) {
			tokens[effect.InstanceToken] = true
		}
		return tokens
	}

	if got := held(); !got[bookToken] || !got[protectedToken] || !got[scrollToken] {
		t.Fatalf("the fixture's three buffs are not all held: %v", got)
	}
	rt.endPartyAurasForLoading(testDivision, c)
	if got := held(); !got[bookToken] || !got[protectedToken] || !got[scrollToken] {
		t.Fatalf("switch off: a loading screen ended a buff, held %v", got)
	}

	rt.TeleportEndsSkillBuffs = true
	rt.endPartyAurasForLoading(testDivision, c)
	got := held()
	if got[bookToken] {
		t.Error("switch on: the skill book's buff outlived the loading screen")
	}
	if !got[protectedToken] {
		t.Error("switch on: the protected (item-kind) buff was ended")
	}
	if !got[scrollToken] {
		t.Error("switch on: the item mall scroll's buff was ended")
	}
}
