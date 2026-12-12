/*
===========================================================================

wire.go - the Ingame Macro's conversation between client and shard

Port-only, not native (SRO_SR_CLASSIC_INGAME_MACRO). Two frames of the
shard's own:

	0x7FE7 C->S  u8 word: 1 the player asks to start his macro,
	             0 his macro ended
	0x3FE7 S->C  JSON { version: 1, running, reason }

The shard answers a start with running true, or with running false and
the reason in words a player reads. While a macro runs it sends running
false with a reason on its own when the player may no longer run one. The
end of a macro is not answered.

===========================================================================
*/

package ingamemacro

import "encoding/json"

const (
	// OpRequest is the client's word (0x7FE7).
	OpRequest uint16 = 0x7FE7
	// OpState is the shard's answer and its stop (0x3FE7).
	OpState uint16 = 0x3FE7
)

// The client's words.
const (
	RequestStop  uint8 = 0
	RequestStart uint8 = 1
)

// StateVersion is the version of the 0x3FE7 body.
const StateVersion = 1

/*
================
state

The 0x3FE7 body.
================
*/
type state struct {
	Version int    `json:"version"`
	Running bool   `json:"running"`
	Reason  string `json:"reason"`
}

/*
================
DecodeRequest

The word of a 0x7FE7 body; false for any other body.
================
*/
func DecodeRequest(payload []byte) (uint8, bool) {
	if len(payload) != 1 || payload[0] > RequestStart {
		return 0, false
	}
	return payload[0], true
}

/*
================
EncodeState

The 0x3FE7 body: the macro may run (reason ""), or may not and why.
================
*/
func EncodeState(running bool, reason string) []byte {
	// Only a bool and the shard's own text: marshalling cannot fail.
	payload, _ := json.Marshal(state{Version: StateVersion, Running: running, Reason: reason})
	return payload
}
