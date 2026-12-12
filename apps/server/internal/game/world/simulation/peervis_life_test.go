/*
===========================================================================

peervis_life_test.go - a dead peer comes into view dead.

===========================================================================
*/
package simulation

import (
	"testing"

	"opensro.online/server/internal/game/item/wire"
)

/*
================
shownLifeState

The life byte of the spawn row the ticker pushed to viewerID for gid, and
whether such a row was pushed at all.
================
*/
func shownLifeState(t *testing.T, push *fakePusher, viewerID string, gid uint32) (uint8, bool) {
	t.Helper()
	for _, pushed := range push.toSession {
		if pushed.sessionID != viewerID {
			continue
		}
		for _, frame := range pushed.frames {
			if frame.Opcode != wire.OpSingleObjectSpawn || frame.ScopeGID != gid {
				continue
			}
			row, err := wire.DecodePlayerSpawnRow(frame.Payload, nil, true)
			if err != nil {
				t.Fatalf("spawn row does not decode: %v", err)
			}
			return row.LifeState, true
		}
	}
	return 0, false
}

/*
================
TestDeadPeerComesIntoViewDead

A viewer who logs in beside a dead player is told so in the spawn row
(CICharactor +0x263, tested at client 0x008583CA): no later state frame
tells it, the death was published before the viewer arrived. A living
peer keeps the zero byte.
================
*/
func TestDeadPeerComesIntoViewDead(t *testing.T) {
	const startMs = int64(1_784_000_000_000)
	dead := peerSession("s2", "DIV_A", 2, "PeerB")
	dead.Dead = true
	source := &fakeSource{sessions: []SessionSnapshot{peerSession("s1", "DIV_A", 1, "PeerA"), dead}}
	push := &fakePusher{}

	newTestTicker(source, push).RunTick(startMs)

	life, shown := shownLifeState(t, push, "s1", PlayerObjectID(2))
	if !shown || life != wire.LifeStateDead {
		t.Fatalf("dead peer: shown=%v life=%d, want a spawn row with life %d", shown, life, wire.LifeStateDead)
	}
	life, shown = shownLifeState(t, push, "s2", PlayerObjectID(1))
	if !shown || life != 0 {
		t.Fatalf("living peer: shown=%v life=%d, want a spawn row with life 0", shown, life)
	}
}
