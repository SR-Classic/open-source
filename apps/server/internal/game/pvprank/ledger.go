/*
===========================================================================

ledger.go - the short memory a kill is judged from: who hit, who helped, who was killed before

Port-only, not native (the PvP rank, pvprank.go). An assist goes to
whoever hit the victim, or helped the killer with a skill, in the seconds
before the kill. Nobody is searched for when the kill happens: a hit and a
helping cast each leave one small mark here, and the kill reads the few
marks of its victim and its killer. A mark is a player and a time; a list
holds at most maxMarks of them, the oldest making room, so a hit costs a
map lookup and a short walk whatever the size of the fight.

The ledger also holds the brake of the open world: how often a killer has
been paid for the same victim since the first of those kills.

Nothing here is kept across a restart, and nothing needs to be: the marks
are seconds old and the brake is minutes old. Prune drops what has aged
out, so players who left leave nothing behind.

===========================================================================
*/

package pvprank

import "sync"

// maxMarks bounds one player's list of marks.
const maxMarks = 16

// pruneEveryMs is the least time between two sweeps of Prune.
const pruneEveryMs = 60_000

/*
================
Key

A player as the ledger knows him: his division and his object id.
================
*/
type Key struct {
	Division string
	GID      uint32
}

// mark is one player's latest hit or help, and when.
type mark struct {
	who  Key
	atMs int64
}

// brakeKey names a killer's count for one victim; cos tells a killed
// vehicle or transport of that owner from the owner himself.
type brakeKey struct {
	killer, victim Key
	cos            bool
}

// brake is that count: the kills paid since the first of them.
type brake struct {
	firstMs int64
	paid    int
}

/*
================
Ledger

Safe for concurrent use; a nil *Ledger remembers nothing and brakes
nothing.
================
*/
type Ledger struct {
	mu       sync.Mutex
	hits     map[Key][]mark
	help     map[Key][]mark
	brakes   map[brakeKey]*brake
	prunedAt int64
}

/*
================
NewLedger
================
*/
func NewLedger() *Ledger {
	return &Ledger{hits: map[Key][]mark{}, help: map[Key][]mark{}, brakes: map[brakeKey]*brake{}}
}

/*
================
Ledger.NoteHit

attacker damaged victim at nowMs.
================
*/
func (l *Ledger) NoteHit(victim, attacker Key, nowMs int64) {
	if l == nil || victim == attacker {
		return
	}
	l.mu.Lock()
	l.hits[victim] = noted(l.hits[victim], attacker, nowMs)
	l.mu.Unlock()
}

/*
================
Ledger.NoteHelp

helper cast a helping skill on helped at nowMs.
================
*/
func (l *Ledger) NoteHelp(helped, helper Key, nowMs int64) {
	if l == nil || helped == helper {
		return
	}
	l.mu.Lock()
	l.help[helped] = noted(l.help[helped], helper, nowMs)
	l.mu.Unlock()
}

/*
================
noted

marks with who's mark at nowMs: his old mark moved, or a new one in the
place of the oldest when the list is full.
================
*/
func noted(marks []mark, who Key, nowMs int64) []mark {
	oldest := 0
	for index := range marks {
		if marks[index].who == who {
			marks[index].atMs = nowMs
			return marks
		}
		if marks[index].atMs < marks[oldest].atMs {
			oldest = index
		}
	}
	if len(marks) < maxMarks {
		return append(marks, mark{who: who, atMs: nowMs})
	}
	marks[oldest] = mark{who: who, atMs: nowMs}
	return marks
}

/*
================
Ledger.Assistants

Everyone who hit victim or helped killer within windowMs before nowMs,
each once, without the two themselves. The victim's hits are forgotten: he
is dead, and a later kill of him starts anew.
================
*/
func (l *Ledger) Assistants(victim, killer Key, nowMs, windowMs int64) []Key {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Key
	add := func(marks []mark) {
		for _, m := range marks {
			if nowMs-m.atMs > windowMs || m.who == killer || m.who == victim {
				continue
			}
			seen := false
			for _, have := range out {
				seen = seen || have == m.who
			}
			if !seen {
				out = append(out, m.who)
			}
		}
	}
	add(l.hits[victim])
	add(l.help[killer])
	delete(l.hits, victim)
	return out
}

/*
================
Ledger.Pays

Whether a kill of victim (or, with cos, of his vehicle or transport) by
killer at nowMs is still paid, and counts it when it is: limit kills are
paid within windowMs of the first of them. A window of 0 brakes nothing.
================
*/
func (l *Ledger) Pays(killer, victim Key, cos bool, nowMs, windowMs int64, limit int) bool {
	if l == nil || windowMs <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	key := brakeKey{killer: killer, victim: victim, cos: cos}
	count := l.brakes[key]
	if count == nil || nowMs-count.firstMs >= windowMs {
		l.brakes[key] = &brake{firstMs: nowMs, paid: 1}
		return true
	}
	if count.paid >= limit {
		return false
	}
	count.paid++
	return true
}

/*
================
Ledger.Prune

Drops the marks older than marksMs and the brakes older than brakeMs. It
sweeps at most once a minute, so the tick may call it every time.
================
*/
func (l *Ledger) Prune(nowMs, marksMs, brakeMs int64) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if nowMs-l.prunedAt < pruneEveryMs {
		return
	}
	l.prunedAt = nowMs
	for _, lists := range []map[Key][]mark{l.hits, l.help} {
		for key, marks := range lists {
			fresh := false
			for _, m := range marks {
				fresh = fresh || nowMs-m.atMs <= marksMs
			}
			if !fresh {
				delete(lists, key)
			}
		}
	}
	for key, count := range l.brakes {
		if nowMs-count.firstMs >= brakeMs {
			delete(l.brakes, key)
		}
	}
}
