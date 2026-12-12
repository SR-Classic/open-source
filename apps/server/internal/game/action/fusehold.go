/*
===========================================================================

fusehold.go - the server holds a fuse before it rolls (port-only, not native)

The port answers a reinforcement or a stone the moment the request
arrives, so a fuse is as fast as a player can click. With
SRO_ALCHEMY_FUSE_TIME set to a number of milliseconds the server keeps the
request for that long, tells the client that it is charging, and rolls
only when the time has passed. Nothing is decided before then, so there is
nothing for a client to read ahead, and no client can shorten the wait:
the server takes one fuse per character at a time. During the first half
of the hold the client may call the fuse off, which spends nothing. Unset
or "off" is native: every request is answered at once.

A request that can never work (wrong items, a stone that does not fit) is
refused when it arrives, not after the hold. The fuse itself runs through
the ordinary alchemy door at the end, so a bag that changed in between is
refused there like any stale request.

The wire is the port's own, in the two result opcodes:

	server -> client  [3][hold ms u16][cancel ms u16]   the fuse is charging
	client -> server  [0]                               call the charging fuse off

===========================================================================
*/

package action

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/wire"
)

// EnvFuseTime names the setting: "off" or milliseconds, e.g. "2000".
const EnvFuseTime = "SRO_ALCHEMY_FUSE_TIME"

// maxFuseTimeMs bounds the setting: a typo must not lock alchemy away, and
// the announcement carries the time as u16.
const maxFuseTimeMs = 60000

// fuseCharging is the first byte of the charging announcement; the native
// answers use 0, 1 and 2.
const fuseCharging = 3

// errFuseNotRolled ends the admission pass at its first draw.
var errFuseNotRolled = errors.New("alchemy: fuse admitted, not rolled")

type fuseKey struct{ division, name string }

/*
================
fuseJob

One held fuse: the request as it arrived and when its hold began.
================
*/
type fuseJob struct {
	character *enterworld.Character
	op        uint16
	slots     []uint8
	magic     bool
	startMs   int64
}

/*
================
fuseHolds

The held fuses, one per character at most. Kept in memory only: a restart
drops a fuse that was never rolled, which spends nothing.
================
*/
type fuseHolds struct {
	mu   sync.Mutex
	jobs map[fuseKey]fuseJob
}

/*
================
ParseFuseTime

"" and "off" are native (0). Anything else is whole milliseconds in
1..60000; a malformed value is an error so a typo never ships native
silently.
================
*/
func ParseFuseTime(text string) (int64, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" || text == "off" {
		return 0, nil
	}
	ms, err := strconv.ParseInt(text, 10, 64)
	if err != nil || ms < 1 || ms > maxFuseTimeMs {
		return 0, fmt.Errorf("%s: %q is not off or 1..%d milliseconds", EnvFuseTime, text, maxFuseTimeMs)
	}
	return ms, nil
}

/*
================
FuseTimeFromEnv
================
*/
func FuseTimeFromEnv() (int64, error) {
	return ParseFuseTime(os.Getenv(EnvFuseTime))
}

/*
================
Runtime.fuseCancelMs

How long a held fuse may be called off: the first half of its hold.
================
*/
func (rt *Runtime) fuseCancelMs() int64 {
	return rt.FuseTimeMs / 2
}

/*
================
Runtime.fuseAdmission

Whether the request would reach its roll as the bag stands: the alchemy
pass on a detached bag, stopped at its first draw. A refusal it raises
before that is returned; nothing is changed either way.
================
*/
func (rt *Runtime) fuseAdmission(division string, character *enterworld.Character, job fuseJob) error {
	unlock := rt.lockDivision(division)
	defer unlock()
	if character.DeletePending || !enterworld.CharacterAlive(character) {
		return alchemy.Refusal(6)
	}
	unrolled := func() (uint32, error) { return 0, errFuseNotRolled }
	bag := invItemsFromBag(character)
	var err error
	if job.op == alchemy.OpReinforceResult {
		_, err = rt.Alchemy.Reinforce(bag, job.slots, 0, unrolled)
	} else {
		_, err = rt.Alchemy.Stone(bag, job.slots, job.magic, 0, unrolled)
	}
	if errors.Is(err, errFuseNotRolled) {
		return nil
	}
	return err
}

/*
================
Runtime.holdFuse

The request door while the setting is on. A character with a fuse already
held gets no second one and no answer: the held fuse's answer is still to
come. A request that cannot work is refused now. Anything else is held and
announced.
================
*/
func (rt *Runtime) holdFuse(division string, character *enterworld.Character, job fuseJob) []wire.Frame {
	if character == nil || rt.Alchemy == nil {
		return alchemyFailure(job.op, nil)
	}
	key := fuseKey{division, character.Name}
	rt.fuseHolds.mu.Lock()
	_, held := rt.fuseHolds.jobs[key]
	rt.fuseHolds.mu.Unlock()
	if held {
		return nil
	}
	if err := rt.fuseAdmission(division, character, job); err != nil {
		return alchemyFailure(job.op, err)
	}
	job.character = character
	job.startMs = rt.Now().UnixMilli()
	rt.fuseHolds.mu.Lock()
	if rt.fuseHolds.jobs == nil {
		rt.fuseHolds.jobs = map[fuseKey]fuseJob{}
	}
	rt.fuseHolds.jobs[key] = job
	rt.fuseHolds.mu.Unlock()
	announcement := wire.NewWriter(5).U8(fuseCharging).U16(uint16(rt.FuseTimeMs)).U16(uint16(rt.fuseCancelMs())).Payload()
	return []wire.Frame{{Opcode: job.op, Payload: announcement}}
}

/*
================
Runtime.cancelFuse

Calls the character's held fuse off while it may still be: nothing was
rolled, so nothing is spent, and the bare failure answer frees the
client's fuse button. Past the cancel time, or with no fuse held, there is
no answer: the fuse runs its course.
================
*/
func (rt *Runtime) cancelFuse(division string, character *enterworld.Character, op uint16) []wire.Frame {
	if character == nil {
		return nil
	}
	key := fuseKey{division, character.Name}
	rt.fuseHolds.mu.Lock()
	defer rt.fuseHolds.mu.Unlock()
	job, held := rt.fuseHolds.jobs[key]
	if !held || job.op != op || rt.Now().UnixMilli()-job.startMs >= rt.fuseCancelMs() {
		return nil
	}
	delete(rt.fuseHolds.jobs, key)
	return []wire.Frame{{Opcode: op, Payload: []byte{0}}}
}

/*
================
isFuseCancel

The port's own cancel request: one zero byte, which no native request is.
================
*/
func isFuseCancel(p []byte) bool {
	return len(p) == 1 && p[0] == 0
}

/*
================
Runtime.advanceFuseJobs

One tick step: every fuse whose hold has passed leaves the table and runs
through the ordinary alchemy door, in (division, name) order. A character
that left or was replaced in the meantime loses the fuse unrolled.
================
*/
func (rt *Runtime) advanceFuseJobs(nowMs int64) {
	if rt.FuseTimeMs <= 0 {
		return
	}
	rt.fuseHolds.mu.Lock()
	var due []fuseKey
	for key, job := range rt.fuseHolds.jobs {
		if nowMs-job.startMs >= rt.FuseTimeMs {
			due = append(due, key)
		}
	}
	jobs := make([]fuseJob, len(due))
	sort.Slice(due, func(i, j int) bool {
		if due[i].division != due[j].division {
			return due[i].division < due[j].division
		}
		return due[i].name < due[j].name
	})
	for i, key := range due {
		jobs[i] = rt.fuseHolds.jobs[key]
		delete(rt.fuseHolds.jobs, key)
	}
	rt.fuseHolds.mu.Unlock()
	for i, key := range due {
		job := jobs[i]
		if character := rt.findCharacter(key.division, key.name); character == nil || character != job.character {
			continue
		}
		frames := rt.applyAlchemy(key.division, job.character, job.op, job.slots, job.magic)
		if len(frames) > 0 && rt.PushCharacterFrames != nil {
			rt.PushCharacterFrames(key.division, key.name, frames)
		}
	}
}
