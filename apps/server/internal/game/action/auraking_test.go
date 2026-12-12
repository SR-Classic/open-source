/*
===========================================================================

auraking_test.go - what a client is told about AuraKing at world entry

Both settings: off sends nothing and reads nothing; on sends the table of
the released skills once, and refuses to start without the shard's menu.

===========================================================================
*/
package action

import (
	"bytes"
	"strings"
	"testing"

	"opensro.online/server/internal/game/auraking"
	"opensro.online/server/internal/game/classicmenu"
)

/*
================
TestAuraKingOffIsNative

Off: no table is read (the directory does not even exist) and a character
entering the world is sent nothing.
================
*/
func TestAuraKingOffIsNative(t *testing.T) {
	t.Setenv(auraking.Env, "off")
	rt, _, actor, _ := newCombatTestRuntime(t, 100)
	if err := rt.ConfigureAuraKing("no-such-directory"); err != nil {
		t.Fatalf("off read something: %v", err)
	}
	if rt.AuraKingOn() || rt.AuraKingEntryFrames(actor) != nil {
		t.Fatal("a native shard told the client about AuraKing")
	}
}

/*
================
TestAuraKingNeedsTheMenu
================
*/
func TestAuraKingNeedsTheMenu(t *testing.T) {
	t.Setenv(auraking.Env, "on")
	rt, _, _, _ := newCombatTestRuntime(t, 100)
	err := rt.ConfigureAuraKing(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), classicmenu.EnvClassicMenu) {
		t.Fatalf("err = %v, want an error naming %s", err, classicmenu.EnvClassicMenu)
	}
	t.Setenv(auraking.Env, "sometimes")
	if err := rt.ConfigureAuraKing(t.TempDir()); err == nil {
		t.Fatal("a malformed setting was accepted")
	}
}

/*
================
TestAuraKingEntryFrame

On: one frame with the released skills, and none without a character.
================
*/
func TestAuraKingEntryFrame(t *testing.T) {
	rt, _, actor, _ := newCombatTestRuntime(t, 100)
	rt.auraKingSkills = auraking.Encode(auraking.Skills{759: auraking.KindBuff}, []uint32{14})
	if rt.AuraKingEntryFrames(nil) != nil {
		t.Fatal("a frame without a character")
	}
	packets := rt.AuraKingEntryFrames(actor)
	if len(packets) != 1 || packets[0].NativeOpcode != auraking.OpSkills ||
		!bytes.Equal(packets[0].Payload, []byte(`{"version":1,"skills":[[759,0]],"statuses":[14]}`)) {
		t.Fatalf("entry packets = %+v", packets)
	}
}
