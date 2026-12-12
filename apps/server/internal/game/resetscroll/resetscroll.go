/*
===========================================================================

resetscroll.go - the reset scrolls: their names, their switch, their words

Port-only, not native (SRO_SR_CLASSIC_RESET_SCROLLS, off by default). Two items
of the shard's own item block:

	Stat Reset Scroll   every stat point back to the pool, STR and INT at
	                    the values the character's level gives by itself.
	Skill Reset Scroll  every paid skill forgotten and every mastery at
	                    level 0, the skill points they cost given back.

The original has neither: v1.150 ships the tiered Stat Point Recall
(progression/statrecall.go) and the one-rank restoration potion
(progression/withdrawal.go). The later v1.696 client ships a whole skill
recall as an item of the recall's own type (3/3/13/13) with 5 in the first
parameter where the stat recall carries 2; the two rows here follow that.

This package owns only what both sides of the server agree on: which items
they are, the switch, the outcome of a reset and what the client is told.
The rules are progression's (progression/resetscroll.go: what a reset
leaves, from the level and the tables alone) and the admission is the item
lane's (action/resetscroll.go: where and when a scroll may be used).

Wire, only after a reset was committed:

	S->C 0x3FED  JSON { version: 1, kind: "stat" | "skill",
	                    skills: [id, ...], masteries: [[id, level], ...] }

kind "skill" carries the skills and masteries the character holds now, so
the client shows the server's lists and works nothing out. The client also
takes it as the word to clear what would spend the points again at once
(its point ticks) and what names forgotten skills (its macro lists). A
client that does not know the frame ignores it and reads the new state at
its next loading screen.

===========================================================================
*/

package resetscroll

import (
	"encoding/json"
	"os"
	"strings"

	"opensro.online/server/internal/domain"
)

// Env switches the scrolls on ("on", "1", "true"). Off is native: the two
// items are of no family the server serves and using one does nothing.
const Env = "SRO_SR_CLASSIC_RESET_SCROLLS"

// The two items, rows of the shard's own item block.
const (
	StatScrollItem  = "ITEM_SR_CLASSIC_STAT_RESET_SCROLL"
	SkillScrollItem = "ITEM_SR_CLASSIC_SKILL_RESET_SCROLL"
)

// OpDone tells the client a reset was committed. It lies in the shard's own
// block (0x3FE0 and up), which the original client's registrar does not hold.
const OpDone uint16 = 0x3FED

// doneVersion is the version of the OpDone body.
const doneVersion = 1

/*
================
Kind

Which of the two scrolls.
================
*/
type Kind uint8

const (
	KindNone Kind = iota
	KindStat
	KindSkill
)

/*
================
Outcome

What a reset came to. Only OutcomeDone changes the character and spends
the scroll; every other outcome leaves both exactly as they were.
================
*/
type Outcome uint8

const (
	// OutcomeDone: the reset was applied.
	OutcomeDone Outcome = iota
	// OutcomeNothing: no point is spent, so there is nothing to give back.
	OutcomeNothing
	// OutcomeMismatch: the character's record does not add up to what its
	// level gives. Nothing is repaired here; staff reads the log line.
	OutcomeMismatch
	// OutcomeFailed: a table row the reset needs is missing, or a value
	// would leave its field.
	OutcomeFailed
)

// The lines a refused use shows.
const (
	MismatchLine = "Error pls contact admin"
	NothingLine  = "There is nothing to reset."
	FailedLine   = "The scroll cannot be used right now."
	TownLine     = "The scroll can only be used in a town."
	BattleLine   = "The scroll cannot be used in battle."
	BusyLine     = "Close every window and finish what you are doing first."
	JobLine      = "The scroll cannot be used in a job suit."
	RideLine     = "The scroll cannot be used while riding or with a transport out."
	ModeLine     = "The scroll cannot be used in a game mode or an event."
)

/*
================
FromEnv
================
*/
func FromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(Env))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
KindOf

The scroll a codename names, or KindNone.
================
*/
func KindOf(codename string) Kind {
	switch codename {
	case StatScrollItem:
		return KindStat
	case SkillScrollItem:
		return KindSkill
	}
	return KindNone
}

/*
================
OutcomeLine

The line a player reads for an outcome that changed nothing.
================
*/
func OutcomeLine(outcome Outcome) string {
	switch outcome {
	case OutcomeNothing:
		return NothingLine
	case OutcomeMismatch:
		return MismatchLine
	}
	return FailedLine
}

/*
================
doneBody

The OpDone body.
================
*/
type doneBody struct {
	Version   int        `json:"version"`
	Kind      string     `json:"kind"`
	Skills    []uint32   `json:"skills,omitempty"`
	Masteries [][2]int64 `json:"masteries,omitempty"`
}

/*
================
EncodeStatDone
================
*/
func EncodeStatDone() []byte {
	return encodeDone(doneBody{Version: doneVersion, Kind: "stat"})
}

/*
================
EncodeSkillDone

The skills and masteries the character holds after the reset.
================
*/
func EncodeSkillDone(skills []uint32, masteries []domain.CharacterMastery) []byte {
	body := doneBody{Version: doneVersion, Kind: "skill", Skills: append([]uint32{}, skills...)}
	for _, mastery := range masteries {
		body.Masteries = append(body.Masteries, [2]int64{int64(mastery.ID), mastery.Level})
	}
	return encodeDone(body)
}

/*
================
encodeDone

The body holds numbers and two fixed words only, so it always encodes.
================
*/
func encodeDone(body doneBody) []byte {
	payload, err := json.Marshal(body)
	if err != nil {
		panic("resetscroll: the done body does not encode: " + err.Error())
	}
	return payload
}
