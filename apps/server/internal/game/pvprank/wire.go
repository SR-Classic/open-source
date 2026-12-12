/*
===========================================================================

wire.go - the PvP rank as its player's display reads it (0x3FE8)

Port-only, not native (the PvP rank, pvprank.go). A player is sent his
standing when he enters the world and whenever it changes: the level the
rank starts at and whether he has it, his rank and its name, the skill
whose icon is the rank's picture, and how far he is inside the rank. The
state is small and sent whole, so the client asks for nothing.

A state that follows a payment also carries the gain: what was paid, for
what, and the object the number is shown at (the fallen player, vehicle or
transport). ID counts the gains of one character, so the client shows each
once however often a state reaches it.

	S->C 0x3FE8  JSON {version, startLevel, unlocked, rank, ranks, name,
	             skill, xp, into, need, gain: {id, target, xp, kind}}

The opcode is free on both sides, beside the shard's other own ones
(classicmenu/wire.go, tower/wire.go, worldboss/wire.go, ingamemacro/wire.go).

===========================================================================
*/

package pvprank

import "encoding/json"

// OpState is the opcode of a player's PvP rank state.
const OpState uint16 = 0x3FE8

// StateVersion is the version of the 0x3FE8 body.
const StateVersion = 1

// What a gain was paid for.
const (
	GainKill      = "KILL"
	GainAssist    = "ASSIST"
	GainParty     = "PARTY"
	GainVehicle   = "VEHICLE"
	GainTransport = "TRANSPORT"
	GainWin       = "WIN"
	GainFlag      = "FLAG"
	GainPoint     = "POINT"
)

/*
================
Gain

One payment: XP for Kind, shown at the object Target. ID tells the gains
of one character apart.
================
*/
type Gain struct {
	ID     uint32 `json:"id"`
	Target uint32 `json:"target"`
	XP     int64  `json:"xp"`
	Kind   string `json:"kind"`
}

/*
================
State

A player's standing. Below the start level Unlocked is false and the rank
fields are empty. Into is the XP gathered inside the rank and Need the
whole step to the next one (0 on the last rank); Ranks is how many ranks
there are.
================
*/
type State struct {
	StartLevel int    `json:"startLevel"`
	Unlocked   bool   `json:"unlocked"`
	Rank       int    `json:"rank,omitempty"`
	Ranks      int    `json:"ranks,omitempty"`
	Name       string `json:"name,omitempty"`
	Skill      uint32 `json:"skill,omitempty"`
	XP         int64  `json:"xp,omitempty"`
	Into       int64  `json:"into,omitempty"`
	Need       int64  `json:"need,omitempty"`
	Gain       *Gain  `json:"gain,omitempty"`
}

// stateProjection is the 0x3FE8 body.
type stateProjection struct {
	Version int `json:"version"`
	State
}

/*
================
Table.State

The standing of a character of level with xp PvP XP.
================
*/
func (t *Table) State(level int, xp int64) State {
	state := State{StartLevel: t.Rules.StartLevel, Unlocked: level >= t.Rules.StartLevel}
	if !state.Unlocked {
		return state
	}
	rank, into, need := t.Progress(xp)
	state.Rank, state.Ranks, state.Name, state.Skill = rank.Number, len(t.Ranks), rank.Name, rank.Skill
	state.XP, state.Into, state.Need = xp, into, need
	return state
}

/*
================
EncodeState

The 0x3FE8 body.
================
*/
func EncodeState(state State) []byte {
	// Only bounded numbers, fixed words and a checked name: marshalling cannot fail.
	payload, _ := json.Marshal(stateProjection{Version: StateVersion, State: state})
	return payload
}
