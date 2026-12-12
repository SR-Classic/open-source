/*
===========================================================================

suitlevels_test.go - a job suit's levels count in the stats

===========================================================================
*/

package combat

import (
	"math"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
)

func TestSuitLevelsRaiseDefenceParryAndReinforcementByTheirRowsAmount(t *testing.T) {
	rows := optionRows()
	// Hundredths per level: 2.5 defence, 0.5 parry, 10 % physical and 4 %
	// magical reinforcement.
	for id, authored := range map[uint32]struct {
		tag    string
		amount uint32
	}{701: {SuitLevelPhysicalDefense, 250}, 702: {SuitLevelMagicalDefense, 250}, 703: {SuitLevelParry, 50},
		704: {SuitLevelPhysicalReinforce, 1000}, 705: {SuitLevelMagicalReinforce, 400}} {
		rows[id] = &enterworld.MagicOptionRow{ParamID: id, Tag: optionTag(authored.tag), RangeWords: &[3]uint32{authored.amount, 0, 0}}
	}
	ref := &enterworld.ItemRef{RefObjID: 1, Codename: "TEST_SUIT", TypeIDs: [4]int64{3, 1, 7, 1}, Combat: &enterworld.ItemCombatRef{}}
	// As the game makes it: a job suit has no durability, and it carries
	// the strength it is authored with.
	rows[224] = &enterworld.MagicOptionRow{ParamID: 224, Tag: optionTag("strj")}
	row := domain.InventoryRow{Slot: int64(domain.JobSuitSlot), RefObjID: 1, Codename: ref.Codename, VarianceBits: "0",
		MagicOptions: []uint64{encodedOption(224, 1)}}
	strength := int64(40)
	stats := func() Stats {
		t.Helper()
		character := &domain.Character{Level: pointer(10), Strength: pointer(strength), Intellect: pointer(30), MissionInventory: []domain.InventoryRow{row}}
		got, _, err := PlayerStats(character, Catalogs{Items: itemRefs{ref.Codename: ref}, MagicOptions: rows})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	plain := stats()
	// A plain suit gives nothing, as before: not even its own strength.
	bare := row
	bare.MagicOptions = nil
	row, kept := bare, row
	if naked := stats(); naked.Strength != plain.Strength {
		t.Fatalf("a plain suit moved strength from %v to %v", naked.Strength, plain.Strength)
	}
	row = kept
	// The levels are measured against a character who has the suit's one
	// strength himself, so only the levels differ.
	strength = 41
	row, kept = bare, row
	plain = stats()
	strength, row = 40, kept
	row.MagicOptions = []uint64{encodedOption(224, 1), encodedOption(701, 4), encodedOption(702, 2), encodedOption(703, 6), encodedOption(704, 3), encodedOption(705, 5)}
	worn := stats()
	// The keeper holds float32: a sum next to the character's own defence
	// is exact only to its last bit.
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-3 }
	// 4 levels of 2.5 defence, and 3 levels of 10 % reinforcement turn 30 %
	// of the 41 strength into defence as well.
	if got := worn.PhysicalDefense - plain.PhysicalDefense; !near(got, 10+12.3) {
		t.Errorf("physical defence rose by %v", got)
	}
	// 2 levels of 2.5, and 5 levels of 4 % of the 30 intellect.
	if got := worn.MagicalDefense - plain.MagicalDefense; !near(got, 5+6) {
		t.Errorf("magical defence rose by %v", got)
	}
	// The parry ratio of an armour piece is the evasion rating the
	// character window shows; the accessories' absorption stays.
	if got := worn.EvasionRate - plain.EvasionRate; !near(got, 3) {
		t.Errorf("6 levels of 0.5 parry ratio gave %v", got)
	}
	if worn.ParryRate != plain.ParryRate {
		t.Errorf("the absorption moved from %v to %v", plain.ParryRate, worn.ParryRate)
	}
	for _, param := range []uint16{3, 4} {
		before, _ := plain.Param(param)
		after, _ := worn.Param(param)
		if before != after {
			t.Errorf("param %d moved from %v to %v", param, before, after)
		}
	}
	// A suit that was worked on counts whole: its authored strength too.
	if worn.Strength != plain.Strength || worn.Intellect != plain.Intellect {
		t.Errorf("strength %v to %v, intellect %v to %v", plain.Strength, worn.Strength, plain.Intellect, worn.Intellect)
	}
}

func TestWheelBonusesRaiseDefenceAndDamageInPercentAndCarryTheSpeed(t *testing.T) {
	rows := optionRows()
	rows[224] = &enterworld.MagicOptionRow{ParamID: 224, Tag: optionTag("strj")}
	for id, tag := range map[uint32]string{706: WheelMoveSpeed, 707: WheelPhysicalDamage, 708: WheelMagicalDamage,
		709: WheelPhysicalDefence, 710: WheelMagicalDefence} {
		rows[id] = &enterworld.MagicOptionRow{ParamID: id, Tag: optionTag(tag)}
	}
	ref := &enterworld.ItemRef{RefObjID: 1, Codename: "TEST_SUIT", TypeIDs: [4]int64{3, 1, 7, 1}, Combat: &enterworld.ItemCombatRef{}}
	row := domain.InventoryRow{Slot: int64(domain.JobSuitSlot), RefObjID: 1, Codename: ref.Codename, VarianceBits: "0"}
	stats := func() Stats {
		t.Helper()
		character := &domain.Character{Level: pointer(10), Strength: pointer(40), Intellect: pointer(30), MissionInventory: []domain.InventoryRow{row}}
		got, _, err := PlayerStats(character, Catalogs{Items: itemRefs{ref.Codename: ref}, MagicOptions: rows})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	plain := stats()
	row.MagicOptions = []uint64{encodedOption(706, 4), encodedOption(707, 3), encodedOption(708, 2), encodedOption(709, 5), encodedOption(710, 5)}
	worn := stats()
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-3*math.Max(1, math.Abs(want)) }
	if !near(worn.PhysicalDefense, plain.PhysicalDefense*1.05) || !near(worn.MagicalDefense, plain.MagicalDefense*1.05) {
		t.Errorf("defence %v to %v and %v to %v, want 5 %% more", plain.PhysicalDefense, worn.PhysicalDefense, plain.MagicalDefense, worn.MagicalDefense)
	}
	for param, want := range map[uint16]float32{0x80: 3, 0x81: 3, 0x82: 2, 0x83: 2} {
		before, _ := plain.Param(param)
		after, _ := worn.Param(param)
		if after-before != want {
			t.Errorf("damage rate %#x rose by %v, want %v", param, after-before, want)
		}
	}
	if SuitMoveSpeedPercent(row, rows) != 4 {
		t.Errorf("the suit's speed bonus reads %d", SuitMoveSpeedPercent(row, rows))
	}
}
