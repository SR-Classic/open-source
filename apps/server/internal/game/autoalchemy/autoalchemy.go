/*
===========================================================================

autoalchemy.go - Auto Alchemy: the switch, the scroll and the wire

Port-only, not native. A player sets what each of a
few items shall become, and the server fuses them one after the other with
the materials of his own bag, as his hand would, while an Auto Alchemy
Scroll runs. The run is action/autoalchemy.go, the choice of the next fuse
item/alchemy/auto.go. This file owns what the two sides agree on.

	C->S 0x7FF4  u8 operation
	             1 options: u8 slot - what can be set for this item?
	             2 start:   u8 confirmed, u8 count, then the tasks:
	                        u8 slot, u32 reference id, u8 plus,
	                        5 x u8 the plus from which the powder, the
	                        lucky, steady, astral and immortal stone are
	                        used (0xFF never), u8 n, n x (u8 stat, u8
	                        value), u8 m, m x (u16 option, u16 value)
	             3 stop
	S->C 0x3FF4  JSON { v: 1, k: "state" | "item" | "ask", ... }
	             state  left (the scroll's time in ms), running, at (the
	                    task worked on), hold (the fuse's time in ms),
	                    cancel (how long it may be called off), charging
	                    (a fuse waits, else the run pauses between two),
	                    elapsed (ms of the fuse's wait gone), stopping (it
	                    stops after this fuse), slots (the waiting fuse's
	                    item, then its materials), tries, status (one word
	                    per task)
	             item   slot, ref, plus (the most that can be set), helps,
	                    stats, blues: [{ id, name, now, values }]
	             ask    the bag holds stones with assimilation: start?

With the switch off the shard has none of it: the scroll is an item
without a use and no client is told anything.

===========================================================================
*/
package autoalchemy

import (
	"encoding/json"
	"os"
	"strings"

	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/wire"
)

// Env switches Auto Alchemy on ("on", "1", "true").
const Env = "SRO_SR_CLASSIC_AUTO_ALCHEMY"

// ScrollItem is the scroll, a row of the shard's own item block. Its first
// item parameter is the time one scroll gives, in seconds.
const ScrollItem = "ITEM_SR_CLASSIC_AUTO_ALCHEMY_SCROLL"

// ScrollParam is the timed job's parameter id. No ParamKeeper the original
// reads has it, so the job changes nothing but the time it counts.
const ScrollParam uint16 = 0xF5A1

const (
	OpRequest uint16 = 0x7FF4
	OpState   uint16 = 0x3FF4
)

const (
	RequestOptions uint8 = 1
	RequestStart   uint8 = 2
	RequestStop    uint8 = 3
)

// The most one request may name: ten items, and no item has more stats or
// takes more options.
const (
	MaxTasks = 10
	maxStats = 8
	maxBlues = 16
)

const stateVersion = 1

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(Env))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
Task

What a player asks of the item on one bag slot. RefObjID is the item he
saw there.
================
*/
type Task struct {
	Slot     uint8
	RefObjID uint32
	Goal     alchemy.AutoGoal
}

/*
================
Request

One decoded 0x7FF4.
================
*/
type Request struct {
	Operation uint8
	Slot      uint8
	Confirmed bool
	Tasks     []Task
}

/*
================
DecodeRequest

False for anything that is not exactly one request.
================
*/
func DecodeRequest(payload []byte) (Request, bool) {
	r := wire.NewReader(payload)
	var request Request
	var err error
	u8 := func() uint8 {
		if err != nil {
			return 0
		}
		var v uint8
		v, err = r.U8()
		return v
	}
	u16 := func() uint16 {
		if err != nil {
			return 0
		}
		var v uint16
		v, err = r.U16()
		return v
	}
	request.Operation = u8()
	switch request.Operation {
	case RequestOptions:
		request.Slot = u8()
	case RequestStart:
		request.Confirmed = u8() == 1
		count := u8()
		if count < 1 || count > MaxTasks {
			return Request{}, false
		}
		seen := map[uint8]bool{}
		for range count {
			task := Task{Slot: u8()}
			if err == nil {
				task.RefObjID, err = r.U32()
			}
			task.Goal = alchemy.AutoGoal{Plus: u8(), Powder: u8(), Luck: u8(), Steady: u8(), Astral: u8(), Immortal: u8()}
			stats := u8()
			if stats > maxStats {
				return Request{}, false
			}
			for range stats {
				task.Goal.Stats = append(task.Goal.Stats, alchemy.AutoStat{Index: int(u8()), Value: uint64(u8())})
			}
			blues := u8()
			if blues > maxBlues {
				return Request{}, false
			}
			for range blues {
				task.Goal.Blues = append(task.Goal.Blues, alchemy.AutoBlue{Option: u16(), Value: uint32(u16())})
			}
			if err != nil || seen[task.Slot] {
				return Request{}, false
			}
			seen[task.Slot] = true
			request.Tasks = append(request.Tasks, task)
		}
	case RequestStop:
	default:
		return Request{}, false
	}
	if err != nil || r.Done() != nil {
		return Request{}, false
	}
	return request, true
}

// The word the state tells of each task.
const (
	StatusWaiting uint8 = iota
	StatusWorking
	StatusDone
	StatusShort // its elixirs ran out; what stones could do is done
	StatusBroken
)

/*
================
State

The "state" body.
================
*/
type State struct {
	Version  int    `json:"v"`
	Kind     string `json:"k"`
	Left     int64  `json:"left"`
	Running  bool   `json:"running"`
	At       int    `json:"at"`
	Hold     int64  `json:"hold"`
	Cancel   int64  `json:"cancel"`
	Charging bool   `json:"charging"`
	Elapsed  int64  `json:"elapsed"`
	Stopping bool   `json:"stopping"`
	Slots    []int  `json:"slots"`
	Tries    int    `json:"tries"`
	Status   []int  `json:"status"`
}

/*
================
EncodeState
================
*/
func EncodeState(state State) []byte {
	state.Version, state.Kind = stateVersion, "state"
	if state.Status == nil {
		state.Status = []int{}
	}
	return encode(state)
}

/*
================
blueBody
================
*/
type blueBody struct {
	ID     uint16   `json:"id"`
	Name   string   `json:"name"`
	Now    uint32   `json:"now"`
	Values []uint32 `json:"values"`
}

/*
================
itemBody

The "item" body. helps names those the item takes; ok false says it is no
item for alchemy, and the rest is empty.
================
*/
type itemBody struct {
	Version int        `json:"v"`
	Kind    string     `json:"k"`
	Slot    uint8      `json:"slot"`
	Ref     uint32     `json:"ref"`
	OK      bool       `json:"ok"`
	Plus    uint8      `json:"plus"`
	Helps   []string   `json:"helps"`
	Stats   []int      `json:"stats"`
	Blues   []blueBody `json:"blues"`
}

/*
================
EncodeItem
================
*/
func EncodeItem(slot uint8, ref uint32, options alchemy.AutoOptions, ok bool) []byte {
	body := itemBody{Version: stateVersion, Kind: "item", Slot: slot, Ref: ref, OK: ok, Plus: options.MaxPlus,
		Helps: []string{}, Stats: []int{}, Blues: []blueBody{}}
	for _, help := range []struct {
		name string
		on   bool
	}{{"luck", options.Luck}, {"steady", options.Steady}, {"astral", options.Astral}, {"immortal", options.Immortal}} {
		if help.on {
			body.Helps = append(body.Helps, help.name)
		}
	}
	body.Stats = append(body.Stats, options.Stats...)
	for _, blue := range options.Blues {
		body.Blues = append(body.Blues, blueBody{ID: blue.Option, Name: blue.Name, Now: blue.Now, Values: blue.Values})
	}
	return encode(body)
}

/*
================
EncodeAsk
================
*/
func EncodeAsk() []byte {
	return encode(struct {
		Version int    `json:"v"`
		Kind    string `json:"k"`
	}{stateVersion, "ask"})
}

/*
================
encode

The bodies are plain structs of numbers and texts; none of them can fail.
================
*/
func encode(body any) []byte {
	out, err := json.Marshal(body)
	if err != nil {
		panic("autoalchemy: " + err.Error())
	}
	return out
}
