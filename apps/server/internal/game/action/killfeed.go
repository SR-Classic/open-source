/*
===========================================================================

killfeed.go - the kill feed of the Battleground's team matches

Port-only, not native (SRO_SR_CLASSIC_KILL_FEED, off by default). While the
switch is on, a team match of the Battleground
lobby notes what happens in it and tells the players inside, and nobody
else, with the match's next tick (classicmenu.OpFeed): a kill, a flag
taken, dropped or delivered, a point conquered.

Two counts ride on the kills, both kept only for the running match and
never stored:

  - a kill streak: a player's kills without dying; a line at 5, 10 and 15;
  - a multi-kill: every kill opens a five second window for its killer; a
    further kill inside it raises the step and opens the window anew (two
    kills at the same instant count as well).

Per player that is one count, one step and one time, touched at a kill or
a death and at no other moment: nothing runs per tick but the handing over
of the events a tick finds waiting, and with nothing waiting no frame is
built.

The book is the match's (match.mu guards it): the kill credit and the
modes' ticks note their events here, the match tick drains them.

===========================================================================
*/

package action

import (
	"os"
	"strings"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/world/simulation"
)

// EnvKillFeed turns the Battleground's kill feed on ("on", "1", "true").
// Off is native: a match tells its events on the board alone.
const EnvKillFeed = "SRO_SR_CLASSIC_KILL_FEED"

const (
	// killFeedMultiWindowMs is how long after a kill the next one still
	// counts into the same multi-kill.
	killFeedMultiWindowMs = 5000
	// killFeedStreakEvery is the step of the kill streak's lines, and
	// killFeedStreakLast the last one told.
	killFeedStreakEvery = 5
	killFeedStreakLast  = 15
	// killFeedWaiting bounds the events one tick hands over.
	killFeedWaiting = classicmenu.MaxFeedEvents
)

/*
================
KillFeedFromEnv
================
*/
func KillFeedFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvKillFeed))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
killRun

One player's counts in the running match: his kills since his last death,
the step of his multi-kill, and until when the next kill still raises it.
================
*/
type killRun struct {
	streak  int
	step    int
	untilMs int64
}

/*
================
killFeed

A match's feed: the events waiting for the next tick, whether its first
kill fell, and the players' counts by character id. A nil feed is a match
without one (the switch off); every method takes that.
================
*/
type killFeed struct {
	waiting []classicmenu.FeedEvent
	bled    bool
	runs    map[int64]*killRun
}

/*
================
newKillFeed
================
*/
func newKillFeed() *killFeed {
	return &killFeed{runs: make(map[int64]*killRun)}
}

/*
================
killFeed.note

Queues one event. A tick that cannot keep up loses the oldest lines, not
the match.
================
*/
func (f *killFeed) note(event classicmenu.FeedEvent) {
	if f == nil {
		return
	}
	if len(f.waiting) == killFeedWaiting {
		f.waiting = f.waiting[1:]
	}
	f.waiting = append(f.waiting, event)
}

/*
================
killFeed.died

A death ends the dead player's streak and his multi-kill.
================
*/
func (f *killFeed) died(victimID int64) {
	if f == nil {
		return
	}
	delete(f.runs, victimID)
}

/*
================
killFeed.killed

A credited kill: the killer's counts move, the kill line is queued with
its multi-kill step and the first-blood mark, and a streak line follows at
every fifth kill up to the last one told.
================
*/
func (f *killFeed) killed(killer, victim *flagWarParticipant, nowMs int64) {
	if f == nil || killer == nil || victim == nil {
		return
	}
	run := f.runs[killer.registrant.CharacterID]
	if run == nil {
		run = &killRun{}
		f.runs[killer.registrant.CharacterID] = run
	}
	if nowMs <= run.untilMs {
		run.step++
	} else {
		run.step = 1
	}
	run.untilMs = nowMs + killFeedMultiWindowMs
	run.streak++
	event := classicmenu.FeedEvent{
		Kind: classicmenu.FeedKill, Actor: killer.registrant.Name, ActorTeam: killer.team,
		Target: victim.registrant.Name, TargetTeam: victim.team, First: !f.bled,
	}
	if run.step > 1 {
		event.Step = run.step
	}
	f.bled = true
	f.note(event)
	if run.streak%killFeedStreakEvery == 0 && run.streak <= killFeedStreakLast {
		f.note(classicmenu.FeedEvent{Kind: classicmenu.FeedStreak, Actor: killer.registrant.Name,
			ActorTeam: killer.team, Streak: run.streak})
	}
}

/*
================
killFeed.did

A player's deed without a victim: a flag taken, dropped or delivered, or
a point conquered (place names it).
================
*/
func (f *killFeed) did(kind string, p *flagWarParticipant, place string) {
	if f == nil || p == nil {
		return
	}
	f.note(classicmenu.FeedEvent{Kind: kind, Actor: p.registrant.Name, ActorTeam: p.team, Place: place})
}

/*
================
flagWarMatch.killFeedFrames

The waiting events as one frame for every player inside, or nothing. The
match tick calls it with match.mu held.
================
*/
func (m *flagWarMatch) killFeedFrames() []simulation.DivisionFrames {
	if m.tdm == nil || m.tdm.feed == nil || len(m.tdm.feed.waiting) == 0 {
		return nil
	}
	feed := m.tdm.feed
	payload := classicmenu.EncodeFeed(feed.waiting)
	feed.waiting = feed.waiting[:0]
	return m.allFrames(classicmenu.OpFeed, payload)
}
