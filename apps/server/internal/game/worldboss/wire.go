/*
===========================================================================

wire.go - what a client is told about the world bosses (0x3FE6)

Port-only, not native (the world bosses, worldboss.go). One frame carries
everything the client draws that the generic menu table does not:

	S->C 0x3FE6  JSON {version, marks: [{event, region, x, z, label,
	             alive}], result: {id, title, closeMs, exp, sp,
	             rewards: [{name, count, plus, where, refObjId,
	             typeFlags, body}]}}

"marks" are the bosses' places for the world map, each with whether its
boss stands now. They are sent to a character entering the world and to
everyone when a boss comes or goes. "result" is one player's reward after
a kill, for the window that lists it; a frame without it leaves an open
window alone. The opcode sits beside the shard's other own frames
(0x3FE0 to 0x3FE5: the menu and the tower) and is unknown to an older
client, which drops it.

===========================================================================
*/

package worldboss

import (
	"encoding/json"
	"unicode/utf8"
)

// OpState is the opcode of the bosses' state.
const OpState uint16 = 0x3FE6

// StateVersion is the version of the 0x3FE6 body.
const StateVersion = 1

// Where a paid item went when it is not in the bag.
const (
	RewardStored = "STORAGE"
	RewardLost   = "LOST"
)

// The bounds of what a state carries.
const (
	maxRewardLines = 64
	maxText        = 96
)

/*
================
Mark

One boss's place on the world map, and whether the boss stands there now.
================
*/
type Mark struct {
	Event  Kind    `json:"event"`
	Region uint16  `json:"region"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	Label  string  `json:"label"`
	Alive  bool    `json:"alive,omitempty"`
}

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

/*
================
Result

One player's reward for a kill. ID names this one result; CloseMs is how
long its window stays.
================
*/
type Result struct {
	ID      int64        `json:"id"`
	Title   string       `json:"title"`
	CloseMs int64        `json:"closeMs"`
	Exp     int64        `json:"exp,omitempty"`
	SP      int64        `json:"sp,omitempty"`
	Rewards []RewardLine `json:"rewards,omitempty"`
}

// stateProjection is the 0x3FE6 body.
type stateProjection struct {
	Version int     `json:"version"`
	Marks   []Mark  `json:"marks"`
	Result  *Result `json:"result,omitempty"`
}

/*
================
EncodeState

The 0x3FE6 body.
================
*/
func EncodeState(marks []Mark, result *Result) []byte {
	if marks == nil {
		marks = []Mark{}
	}
	if result != nil {
		clipped := *result
		clipped.Title = clip(clipped.Title)
		if len(clipped.Rewards) > maxRewardLines {
			clipped.Rewards = clipped.Rewards[:maxRewardLines]
		}
		clipped.Rewards = append([]RewardLine{}, clipped.Rewards...)
		for index := range clipped.Rewards {
			clipped.Rewards[index].Name = clip(clipped.Rewards[index].Name)
		}
		result = &clipped
	}
	// Only bounded numbers and checked texts: marshalling cannot fail.
	payload, _ := json.Marshal(stateProjection{Version: StateVersion, Marks: marks, Result: result})
	return payload
}

/*
================
clip

A text inside the bound the client accepts, cut on a rune.
================
*/
func clip(text string) string {
	if len(text) <= maxText {
		return text
	}
	cut := maxText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
