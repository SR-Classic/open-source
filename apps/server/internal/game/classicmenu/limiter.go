/*
===========================================================================

limiter.go - how often one character may ask the menu for something

Port-only, not native. The transport already holds every session to a
frame budget (transport/ratelimit.go), but that budget is sized for play:
a few dozen frames a second. A menu is read by a person, so its requests
get a much smaller budget of their own, and whatever a later entry costs
to answer (a ranking, an event timetable) can never be driven faster than
this by a modified client. A request over the budget is dropped without
an answer; the honest client never gets there, because it does not repeat
a request it has just sent (client classic-menu.ts).

===========================================================================
*/

package classicmenu

import (
	"sync"
	"time"
)

// The budget of one character: a short burst for a person clicking through
// entries, refilled slowly.
const (
	// RequestBurst is how many requests may arrive at once.
	RequestBurst = 6
	// RequestInterval is how long one spent request takes to come back.
	RequestInterval = 500 * time.Millisecond
	// limiterIdle is how long a character's bucket is kept after its last
	// request; a full bucket needs no memory.
	limiterIdle = time.Minute
	// limiterSweep is how many requests pass between two sweeps of idle
	// buckets, so the map never grows with characters that left.
	limiterSweep = 256
)

// bucket is one character's budget: the tokens left at the stamp.
type bucket struct {
	tokens float64
	stamp  time.Time
}

/*
================
Limiter

The request budgets of every character that asked lately. The zero value
is ready to use.
================
*/
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]bucket
	calls   int
}

/*
================
Limiter.Allow

Spends one request of the character's budget. False when the budget is
empty: the request is to be dropped.
================
*/
func (l *Limiter) Allow(character string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = map[string]bucket{}
	}
	if l.calls++; l.calls >= limiterSweep {
		l.calls = 0
		for name, b := range l.buckets {
			if now.Sub(b.stamp) > limiterIdle {
				delete(l.buckets, name)
			}
		}
	}
	b, known := l.buckets[character]
	if !known {
		b = bucket{tokens: RequestBurst, stamp: now}
	}
	// A clock that steps back refills nothing; it never takes tokens away.
	if elapsed := now.Sub(b.stamp); elapsed > 0 {
		b.tokens = min(RequestBurst, b.tokens+float64(elapsed)/float64(RequestInterval))
		b.stamp = now
	}
	allowed := b.tokens >= 1
	if allowed {
		b.tokens--
	}
	l.buckets[character] = b
	return allowed
}
