/*
===========================================================================

strength_test.go - a spawn's own strength: both settings

Port-only (the Tower of Death). A monster without a strength of its own is
the monster the game ships: its health and its strikes are untouched. A
spawn that carries one has its health and its strikes scaled by it, on top
of its grade.

===========================================================================
*/

package monster

import (
	"math"
	"testing"
)

/*
================
TestStrengthOffIsNative
================
*/
func TestStrengthOffIsNative(t *testing.T) {
	plain := Instance{Ref: MonsterRef{MaxHP: 1000}}
	if got := plain.EffectiveMaxHP(); got != 1000 {
		t.Errorf("max HP = %d, want the reference's 1000", got)
	}
	if got := plain.DamagePercent(); got != 100 {
		t.Errorf("damage percent = %d, want 100", got)
	}
}

/*
================
TestStrengthScalesHealthAndStrikes
================
*/
func TestStrengthScalesHealthAndStrikes(t *testing.T) {
	strong := Instance{Ref: MonsterRef{MaxHP: 1000}, Nest: NestRow{HPPercent: 250, DamagePercent: 175}}
	if got := strong.EffectiveMaxHP(); got != 2500 {
		t.Errorf("max HP = %d, want 2500", got)
	}
	if got := strong.DamagePercent(); got != 175 {
		t.Errorf("damage percent = %d, want 175", got)
	}
	// The grade's own multiplier stays: a champion (x2) at 250 percent.
	champion := Instance{Ref: MonsterRef{MaxHP: 1000}, Nest: NestRow{HasRarityOverride: true, RarityOverride: 1, HPPercent: 250}}
	if got := champion.EffectiveMaxHP(); got != 5000 {
		t.Errorf("champion max HP = %d, want 5000", got)
	}
	weak := Instance{Ref: MonsterRef{MaxHP: 3}, Nest: NestRow{HPPercent: 1}}
	if got := weak.EffectiveMaxHP(); got != 1 {
		t.Errorf("max HP = %d, want at least 1", got)
	}
	huge := Instance{Ref: MonsterRef{MaxHP: math.MaxUint32 / 2}, Nest: NestRow{HPPercent: 10000000}}
	if got := huge.EffectiveMaxHP(); got != math.MaxUint32 {
		t.Errorf("max HP = %d, want the ceiling", got)
	}
}

/*
================
TestStrengthReplacesTheArenaTwentieth

An arena unique without a strength of its own stands at one twentieth of
its health (the Survival Arena's rule); one that carries a strength stands
at exactly that share, so a table's "2 percent" is 2 percent.
================
*/
func TestStrengthReplacesTheArenaTwentieth(t *testing.T) {
	unique := MonsterRef{MaxHP: 100000, MonsterType: 3}
	if got := (Instance{Ref: unique, Arena: true}).EffectiveMaxHP(); got != 5000 {
		t.Errorf("arena unique = %d HP, want the twentieth 5000", got)
	}
	if got := (Instance{Ref: unique, Arena: true, Nest: NestRow{HPPercent: 2}}).EffectiveMaxHP(); got != 2000 {
		t.Errorf("boss at 2 percent = %d HP, want 2000", got)
	}
}
