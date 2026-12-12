/*
===========================================================================

classicrates_test.go - the shard's flat EXP and SP factors on a monster
kill, and their login line

===========================================================================
*/
package action

import (
	"bytes"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
classicRatesKill

What one kill of the fixture monster hands the progression updater under
the given factors.
================
*/
func classicRatesKill(t *testing.T, rates progression.ClassicRates) (int64, int64) {
	t.Helper()
	rt, _, actor, target := newCombatTestRuntime(t, 100)
	rt.ClassicRates = rates
	gid := enterworld.ObjectIDForCharacter(actor)
	hits := rt.Monsters.ApplyDamageSequence(testDivision, target.Gid, 100, []simulation.MonsterDamagePlan{{GID: target.Gid, Damage: 99, CreditGID: gid}})
	if len(hits) != 1 || hits[0].Fatal {
		t.Fatal("preparation failed")
	}
	var exp, sexp int64
	rt.UpdateExperience = func(_ *enterworld.Character, e, s int64, _ uint32) ([]wire.Frame, bool) {
		exp += e
		sexp += s
		return nil, true
	}
	rt.HandleTargetInteract(testDivision, actor, wire.SkillAction{ActionId: 2, HasTarget: true, TargetGid: target.Gid}.Encode())
	return exp, sexp
}

/*
================
TestClassicRatesMultiplyAMonsterKill

Off pays the native amounts; raised, each of the two is multiplied by its
own factor.
================
*/
func TestClassicRatesMultiplyAMonsterKill(t *testing.T) {
	exp, sexp := classicRatesKill(t, progression.ClassicRates{})
	if exp <= 0 || sexp <= 0 {
		t.Fatalf("the fixture kill pays %d exp and %d skill exp; the test needs both", exp, sexp)
	}
	if one, oneSkill := classicRatesKill(t, progression.ClassicRates{Exp: 1, SkillExp: 1}); one != exp || oneSkill != sexp {
		t.Fatalf("a factor of 1 paid %d, %d; native is %d, %d", one, oneSkill, exp, sexp)
	}
	raised, raisedSkill := classicRatesKill(t, progression.ClassicRates{Exp: 100, SkillExp: 7})
	if raised != exp*100 || raisedSkill != sexp*7 {
		t.Fatalf("x100 / x7 paid %d, %d; want %d, %d", raised, raisedSkill, exp*100, sexp*7)
	}
}

/*
================
TestClassicRatesEntryLine

A login reads one line while a factor is raised, and none on a native shard.
================
*/
func TestClassicRatesEntryLine(t *testing.T) {
	rt, _, actor, _ := newCombatTestRuntime(t, 100)
	if packets := rt.ClassicRatesEntryFrames(actor); packets != nil {
		t.Fatalf("a native shard sent %d packets", len(packets))
	}
	rt.ClassicRates = progression.ClassicRates{Exp: 100, SkillExp: 100}
	if rt.ClassicRatesEntryFrames(nil) != nil {
		t.Fatal("a line without a character")
	}
	packets := rt.ClassicRatesEntryFrames(actor)
	want := wire.DropPlusNotificationFrame("ALPHA TESTER: SERVER HAS 100X EXP (just for testing)", wire.NoticeLink{})
	if len(packets) != 1 || packets[0].NativeOpcode != want.Opcode || !bytes.Equal(packets[0].Payload, want.Payload) {
		t.Fatalf("entry packets = %+v", packets)
	}
}
