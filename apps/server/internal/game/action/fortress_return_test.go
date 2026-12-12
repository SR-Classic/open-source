package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/instance"
	"testing"
)

/*
================
TestFortressReturnTakesTheOccupiersHome

Natively a member of the guild occupying Jangan returns to its revival gate
and the action window hears the 600 s cooldown (0x3792 [2][5]); a second
return is refused "not yet" (0xB025 [2][8]), and a PC without an occupied
fortress is refused 7.
================
*/
func TestFortressReturnTakesTheOccupiersHome(t *testing.T) {
	rt, c, _ := fortressFixtureWithClock(t, testFieldFortGate)
	var pushed []wire.Frame
	rt.PushCharacterFrames = func(_, _ string, frames []wire.Frame) { pushed = append(pushed, frames...) }
	rt.PushDivisionPeerFrames = func(_, _ string, _ []wire.Frame) {}
	request := []byte{1, 0, 0, 0}
	out := rt.HandleFortressReturn(testDivision, c, request)
	if len(out.Frames) != 1 || out.Frames[0].Opcode != opFortressReturnResult || string(out.Frames[0].Payload) != string([]byte{2, fortressReturnNoFortress}) {
		t.Fatalf("a guildless return answered %+v", out.Frames)
	}
	guild := int64(77)
	c.GuildID = &guild
	for _, record := range rt.Fortresses.Records(testDivision) {
		if record.CodeName == "FORTRESS_JANGAN" {
			rt.Fortresses.Occupy(testDivision, record.ID, guild)
		}
	}
	if out = rt.HandleFortressReturn(testDivision, c, request); len(out.Frames) != 0 {
		t.Fatalf("the occupier was refused: %+v", out.Frames)
	}
	if c.World.PackedInstance == nil || instance.ID(*c.World.PackedInstance) != instance.Pack(2, portalWorldLayer) || *c.World.Spawn.RegionID != 17735 {
		t.Fatalf("the occupier returned to %+v", c.World)
	}
	last := pushed[len(pushed)-1]
	if last.Opcode != opTimedJobState || string(last.Payload) != string([]byte{2, 5, 0x58, 0x02, 0, 0}) {
		t.Fatalf("cooldown frame %#x % X", last.Opcode, last.Payload)
	}
	out = rt.HandleFortressReturn(testDivision, c, request)
	if len(out.Frames) != 1 || string(out.Frames[0].Payload) != string([]byte{2, fortressReturnNotYet}) {
		t.Fatalf("a return during the cooldown answered %+v", out.Frames)
	}
	if frames := FortressReturnCooldownFrames(c, rt.Now().UnixMilli()); len(frames) != 1 {
		t.Fatal("entry does not restore the cooldown")
	}
}

/*
================
TestFortressReturnFollowsTheTemporaryHolder

The reference server's return test reads the fortress's temporary
holder while one is set, else its owner (#5400): during the war, after
guild 88 broke Jangan's stone, a member of 88 returns there and a
member of the displaced owner 77 is refused 7; once the war ends and
settles the fortress, the new owner returns.
================
*/
func TestFortressReturnFollowsTheTemporaryHolder(t *testing.T) {
	rt, c, _ := fortressFixtureWithClock(t, testFieldFortGate)
	rt.PushCharacterFrames = func(_, _ string, _ []wire.Frame) {}
	rt.PushDivisionPeerFrames = func(_, _ string, _ []wire.Frame) {}
	occupyJangan(t, rt, c)
	var jangan uint32
	for _, record := range rt.Fortresses.Records(testDivision) {
		if record.CodeName == "FORTRESS_JANGAN" {
			jangan = record.ID
		}
	}
	attacker := int64(88)
	rt.Fortresses.BeginWar(testDivision, jangan, false)
	if !rt.Fortresses.Capture(testDivision, jangan, attacker, rt.Now().UnixMilli()) {
		t.Fatal("the capture did not take")
	}
	request := []byte{1, 0, 0, 0}
	out := rt.HandleFortressReturn(testDivision, c, request)
	if len(out.Frames) != 1 || string(out.Frames[0].Payload) != string([]byte{2, fortressReturnNoFortress}) {
		t.Fatalf("the displaced owner answered %+v", out.Frames)
	}
	c.GuildID = &attacker
	if out = rt.HandleFortressReturn(testDivision, c, request); len(out.Frames) != 0 {
		t.Fatalf("the temporary holder was refused: %+v", out.Frames)
	}
	if *c.World.Spawn.RegionID != 17735 {
		t.Fatalf("the temporary holder returned to %+v", c.World)
	}
	c.FortressReturnUntilMs = 0
	rt.Fortresses.FinishWar(testDivision, jangan)
	if out = rt.HandleFortressReturn(testDivision, c, request); len(out.Frames) != 0 {
		t.Fatalf("the settled owner was refused: %+v", out.Frames)
	}
}

/*
================
occupyJangan

Puts guild 77 in occupation of Fortress Jangan on the fixture runtime.
================
*/
func occupyJangan(t *testing.T, rt *Runtime, c *enterworld.Character) {
	t.Helper()
	guild := int64(77)
	c.GuildID = &guild
	for _, record := range rt.Fortresses.Records(testDivision) {
		if record.CodeName == "FORTRESS_JANGAN" {
			rt.Fortresses.Occupy(testDivision, record.ID, guild)
		}
	}
}
