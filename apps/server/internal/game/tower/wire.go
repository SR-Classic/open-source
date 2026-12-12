/*
===========================================================================

wire.go - the climb as the player's display reads it (0x3FE5), his word at a rest (0x7FE5)

Port-only, not native (the Tower of Death, tower.go). While a player
climbs, he is sent the state of his climb: the floor, the time left on its
clock, the monsters the climb has cost and the floor whose reward is
secured. The state is small and sent whole on every change and once a
second, so the client asks for nothing and counts the clock down itself
between two states.

A state with Result set is the last one: the climb is over, and the client
takes its display down.

	S->C 0x3FE5  JSON {version, floor, passed, kills, secured, remainingMs,
	             countdownMs, breakMs, boss, hpPercent, reward, best, result,
	             id, closeMs, rewards: [{name, count, plus, where,
	             refObjId, typeFlags, body}]}
	C->S 0x7FE5  u8 choice: 1 goes on from a rest, 2 leaves at it

Both opcodes are free on both sides, beside the shard menu's own
(classicmenu/wire.go). A choice outside a rest is dropped.

===========================================================================
*/

package tower

import (
	"encoding/json"
	"unicode/utf8"
)

// OpState is the opcode of a climb's state.
const OpState uint16 = 0x3FE5

// OpChoice is the opcode of the player's word at a rest.
const OpChoice uint16 = 0x7FE5

// The choices of a rest.
const (
	ChoiceContinue byte = 1
	ChoiceLeave    byte = 2
)

// StateVersion is the version of the 0x3FE5 body.
const StateVersion = 1

// Where a paid item went when it is not in the bag.
const (
	RewardStored = "STORAGE"
	RewardLost   = "LOST"
)

// The bounds of what a state carries.
const (
	// maxRewardLines bounds the items a result lists; maxRewardText a name
	// or the reward's summary, in bytes.
	maxRewardLines = 64
	maxRewardText  = 96
)

/*
================
RewardLine

One paid item as the result lists it: its name, how many, its plus, and
where it went ("" for the bag). Ref, Type and Body are the item itself in
the form the client draws an item from (its picture and its tooltip), as a
shop preview carries it; without them the client lists the name.
================
*/
type RewardLine struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Plus  int    `json:"plus,omitempty"`
	Where string `json:"where,omitempty"`
	Ref   uint32 `json:"refObjId,omitempty"`
	Type  uint16 `json:"typeFlags,omitempty"`
	Body  []int  `json:"body,omitempty"`
}

// The words a finished climb says.
const (
	ResultDeath = "DEATH"
	ResultTime  = "TIME"
	ResultTop   = "TOP"
	ResultLeft  = "LEFT"
)

/*
================
State

The climb as its player reads it. CountdownMs is the wait before the
floor's first wave (0 while it is fought); BreakMs is what is left of a
rest (0 outside one), during which Floor is the floor just passed; Boss
says the floor's boss stands. HPPercent is the strength of the floor's
monsters, or of its boss once he stands, which the client needs to draw
their health, since it derives a monster's full health from the game's own
tables. Reward says in one line what the secured floor pays. Best is the
highest floor the character has ever passed (records.go).

A finished climb's state has Result set and also carries ID, which names
this one result while it is sent again, CloseMs, the time its window has
left, and Rewards, what the climb paid.
================
*/
type State struct {
	Floor       int          `json:"floor"`
	Passed      int          `json:"passed"`
	Kills       int          `json:"kills"`
	Secured     int          `json:"secured"`
	RemainingMs int64        `json:"remainingMs"`
	CountdownMs int64        `json:"countdownMs,omitempty"`
	BreakMs     int64        `json:"breakMs,omitempty"`
	Boss        bool         `json:"boss,omitempty"`
	HPPercent   int          `json:"hpPercent"`
	Reward      string       `json:"reward,omitempty"`
	Best        int          `json:"best,omitempty"`
	Result      string       `json:"result,omitempty"`
	ID          int64        `json:"id,omitempty"`
	CloseMs     int64        `json:"closeMs,omitempty"`
	Rewards     []RewardLine `json:"rewards,omitempty"`
}

// stateProjection is the 0x3FE5 body.
type stateProjection struct {
	Version int `json:"version"`
	State
}

/*
================
EncodeState

The 0x3FE5 body.
================
*/
func EncodeState(state State) []byte {
	state.RemainingMs = max(state.RemainingMs, 0)
	state.CountdownMs = max(state.CountdownMs, 0)
	state.BreakMs = max(state.BreakMs, 0)
	state.CloseMs = max(state.CloseMs, 0)
	state.Reward = clip(state.Reward)
	if len(state.Rewards) > maxRewardLines {
		state.Rewards = state.Rewards[:maxRewardLines]
	}
	for i := range state.Rewards {
		state.Rewards[i].Name = clip(state.Rewards[i].Name)
	}
	// Only bounded numbers and fixed words: marshalling cannot fail.
	payload, _ := json.Marshal(stateProjection{Version: StateVersion, State: state})
	return payload
}

/*
================
clip

A text inside the bound the client accepts, cut on a rune.
================
*/
func clip(text string) string {
	if len(text) <= maxRewardText {
		return text
	}
	cut := maxRewardText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

/*
================
Run.State

The state of a running climb at now.
================
*/
func (r *Run) State(now int64, floor Floor) State {
	state := State{
		Floor:       r.Floor,
		Passed:      r.Passed,
		Kills:       r.Kills,
		Secured:     r.Secured(),
		RemainingMs: r.RemainingMs(now, floor),
		CountdownMs: max(r.fightAt-now, 0),
		HPPercent:   floor.HPPercent,
	}
	if r.breakUntil != 0 {
		// At least one millisecond, so a rest never reads as none.
		state.BreakMs, state.CountdownMs = max(r.breakUntil-now, 1), 0
		return state
	}
	if r.bossSent {
		state.Boss, state.HPPercent = true, floor.BossHPPercent
	}
	return state
}

/*
================
DecodeChoice

The choice of a 0x7FE5 body; false for anything but one known choice.
================
*/
func DecodeChoice(payload []byte) (byte, bool) {
	if len(payload) != 1 || payload[0] != ChoiceContinue && payload[0] != ChoiceLeave {
		return 0, false
	}
	return payload[0], true
}
