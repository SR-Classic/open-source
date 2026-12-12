/*
===========================================================================

scriptedactor_test.go - a commanded actor walks only by command

===========================================================================
*/

package simulation

import (
	"math"
	"testing"

	"opensro.online/server/internal/game/world/monster"
)

const (
	scriptedTestDivision = "scripted"
	scriptedTestCodename = "MOB_TEST_SCRIPTED"
	scriptedTestRegion   = 0x62aa
	scriptedTestSpeed    = 50
)

/*
================
scriptedFixture

One reference row and no nest: the world holds nothing but what the test
puts into it.
================
*/
func scriptedFixture(t *testing.T) *MonsterMoverOps {
	t.Helper()
	ref := monster.MonsterRef{
		RefObjID: 9, Codename: scriptedTestCodename, Name: "Row name", TidWord: 0xc6,
		MaxHP: 1000, WalkSpeed: 20, RunSpeed: scriptedTestSpeed, Level: 1,
	}
	state := NewMonsterState(monster.TemplateFromParts(map[uint32]monster.MonsterRef{ref.RefObjID: ref}, nil))
	return &MonsterMoverOps{Monsters: state, Rand: func() float64 { return 0 }}
}

func TestScriptedActorWalksOnlyByCommand(t *testing.T) {
	ops := scriptedFixture(t)
	const now = int64(100000)
	start := monster.Pose{RegionID: scriptedTestRegion, X: 900, Z: 900}
	gid, spawned := ops.Monsters.SpawnScriptedActor(ScriptedActorSpawn{
		Division: scriptedTestDivision, Codename: scriptedTestCodename, Name: "Caravan by Tester", Position: start, NowMs: now,
	})
	if !spawned {
		t.Fatal("the actor was refused")
	}
	instance, _ := ops.Monsters.Get(scriptedTestDivision, gid)
	if def := MonsterWireDefFromInstance(instance, now); def.Name != "Caravan by Tester" {
		t.Fatalf("spawn row name %q, want the commanded one", def.Name)
	}

	// The AI leg runs for a long while and must leave the actor standing.
	for step := int64(0); step < 600; step++ {
		ops.RunMonsterLeg(now+step*100, nil, nil)
	}
	standing, known := ops.ScriptedActor(scriptedTestDivision, gid, now+60000)
	if !known || !standing.Arrived || standing.Pose.X != start.X || standing.Pose.Z != start.Z {
		t.Fatalf("the actor moved without a command: %+v", standing)
	}

	depart := now + 60000
	goal := monster.Pose{RegionID: scriptedTestRegion, X: start.X + 100, Z: start.Z}
	frames, moved := ops.MoveScriptedActor(scriptedTestDivision, gid, goal, depart)
	if !moved || len(frames) == 0 {
		t.Fatal("the command was refused or published nothing")
	}
	midway, _ := ops.ScriptedActor(scriptedTestDivision, gid, depart+1000)
	if midway.Arrived || math.Abs(midway.Pose.X-(start.X+scriptedTestSpeed)) > 1 {
		t.Fatalf("after one second at speed %d: %+v", scriptedTestSpeed, midway)
	}
	for step := int64(0); step < 40; step++ {
		ops.RunMonsterLeg(depart+step*100, nil, nil)
	}
	arrived, _ := ops.ScriptedActor(scriptedTestDivision, gid, depart+4000)
	if !arrived.Arrived || arrived.Pose.X != goal.X {
		t.Fatalf("the segment did not end at its goal: %+v", arrived)
	}

	// A second command from a finished segment, then removal.
	if _, moved := ops.MoveScriptedActor(scriptedTestDivision, gid, start, depart+4000); !moved {
		t.Fatal("the second command was refused")
	}
	ops.Monsters.RemoveScriptedActor(scriptedTestDivision, gid)
	if _, known := ops.ScriptedActor(scriptedTestDivision, gid, depart+5000); known {
		t.Fatal("the removed actor is still there")
	}
	if left := ops.Monsters.MaterializedInstances(scriptedTestDivision); len(left) != 0 {
		t.Fatalf("%d actor(s) left after removal", len(left))
	}
}

func TestScriptedActorWalksOnAfterAHitAndKeepsItsWounds(t *testing.T) {
	ops := scriptedFixture(t)
	const now = int64(100000)
	start := monster.Pose{RegionID: scriptedTestRegion, X: 900, Z: 900}
	goal := monster.Pose{RegionID: scriptedTestRegion, X: 1100, Z: 900}
	gid, _ := ops.Monsters.SpawnScriptedActor(ScriptedActorSpawn{
		Division: scriptedTestDivision, Codename: scriptedTestCodename, Position: start, HP: 400, NowMs: now,
	})
	if state, _ := ops.ScriptedActor(scriptedTestDivision, gid, now); state.HP != 400 || state.MaxHP != 1000 {
		t.Fatalf("a hurt actor came back with %d of %d", state.HP, state.MaxHP)
	}
	if _, moved := ops.MoveScriptedActor(scriptedTestDivision, gid, goal, now); !moved {
		t.Fatal("the first command was refused")
	}
	// A hit arms the monster's retaliation, mid-segment. Nothing settles
	// that for an actor without AI: the next command must still be taken,
	// from where the actor stands, and the leg must leave it alone.
	if !ops.Monsters.ArmRetaliation(scriptedTestDivision, gid, 77) {
		t.Fatal("the fixture's hit was not noted")
	}
	for step := int64(0); step < 20; step++ {
		ops.RunMonsterLeg(now+step*100, nil, nil)
	}
	struck, _ := ops.ScriptedActor(scriptedTestDivision, gid, now+2000)
	if !struck.Arrived {
		t.Fatal("a struck actor does not ask for a new command")
	}
	frames, moved := ops.MoveScriptedActor(scriptedTestDivision, gid, goal, now+2000)
	if !moved || len(frames) == 0 {
		t.Fatal("a struck actor took no command")
	}
	walking, _ := ops.ScriptedActor(scriptedTestDivision, gid, now+3000)
	if walking.Arrived || walking.Pose.X <= struck.Pose.X || walking.HP != 400 {
		t.Fatalf("after the hit: stood at %+v, now %+v", struck.Pose, walking)
	}
}

func TestScriptedActorRefusesUnknownRowsAndOrdinaryMonsters(t *testing.T) {
	ops := scriptedFixture(t)
	if _, spawned := ops.Monsters.SpawnScriptedActor(ScriptedActorSpawn{Division: scriptedTestDivision, Codename: "MOB_NONE"}); spawned {
		t.Fatal("an unknown row was spawned")
	}
	if _, moved := ops.MoveScriptedActor(scriptedTestDivision, monster.GidBase+77, monster.Pose{}, 1); moved {
		t.Fatal("an unknown actor took a command")
	}
}

func TestMaxHPNoticeOnlyForAMaximumTheClientCannotWorkOut(t *testing.T) {
	ops := scriptedFixture(t)
	start := monster.Pose{RegionID: scriptedTestRegion, X: 900, Z: 900}
	plain, _ := ops.Monsters.SpawnScriptedActor(ScriptedActorSpawn{Division: scriptedTestDivision, Codename: scriptedTestCodename, Position: start, NowMs: 1})
	raised, _ := ops.Monsters.SpawnScriptedActor(ScriptedActorSpawn{Division: scriptedTestDivision, Codename: scriptedTestCodename, Position: start, MaxHP: 1500, NowMs: 1})
	instance, _ := ops.Monsters.Get(scriptedTestDivision, plain)
	if _, told := ops.Monsters.MaxHPNotice(instance); told {
		t.Fatal("a monster with its row's hit points was announced")
	}
	instance, _ = ops.Monsters.Get(scriptedTestDivision, raised)
	notice, told := ops.Monsters.MaxHPNotice(instance)
	if !told || len(notice) != 8 || uint32(notice[4])|uint32(notice[5])<<8 != 1500 || uint32(notice[0])|uint32(notice[1])<<8|uint32(notice[2])<<16|uint32(notice[3])<<24 != raised {
		t.Fatalf("the raised maximum's notice: %v %v", notice, told)
	}
}
