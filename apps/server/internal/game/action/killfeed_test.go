/*
===========================================================================

killfeed_test.go - the kill feed's counts: first blood, multi-kills,
streaks, and a match without a feed

===========================================================================
*/

package action

import (
	"encoding/json"
	"testing"

	"opensro.online/server/internal/game/classicmenu"
)

// feedPlayer is one participant of the tests below.
func feedPlayer(id int64, name string, team int) *flagWarParticipant {
	return &flagWarParticipant{registrant: FlagWarRegistrant{CharacterID: id, Name: name}, team: team, entered: true}
}

/*
================
TestKillFeedCountsMultiKillsStreaksAndFirstBlood

One killer, five kills: the first is first blood, a kill inside the five
second window raises the multi-kill step (two at the same instant too), a
kill after the window starts again at one, and the fifth kill adds the
streak line. A death ends both counts.
================
*/
func TestKillFeedCountsMultiKillsStreaksAndFirstBlood(t *testing.T) {
	feed := newKillFeed()
	red, blue := feedPlayer(1, "Red", 0), feedPlayer(2, "Blue", 1)
	for _, atMs := range []int64{1000, 1000, 5999, 20000, 21000} {
		feed.killed(red, blue, atMs)
	}
	want := []classicmenu.FeedEvent{
		{Kind: classicmenu.FeedKill, Actor: "Red", ActorTeam: 0, Target: "Blue", TargetTeam: 1, First: true},
		{Kind: classicmenu.FeedKill, Actor: "Red", ActorTeam: 0, Target: "Blue", TargetTeam: 1, Step: 2},
		{Kind: classicmenu.FeedKill, Actor: "Red", ActorTeam: 0, Target: "Blue", TargetTeam: 1, Step: 3},
		{Kind: classicmenu.FeedKill, Actor: "Red", ActorTeam: 0, Target: "Blue", TargetTeam: 1},
		{Kind: classicmenu.FeedKill, Actor: "Red", ActorTeam: 0, Target: "Blue", TargetTeam: 1, Step: 2},
		{Kind: classicmenu.FeedStreak, Actor: "Red", ActorTeam: 0, Streak: 5},
	}
	if len(feed.waiting) != len(want) {
		t.Fatalf("feed holds %d events, want %d: %+v", len(feed.waiting), len(want), feed.waiting)
	}
	for i := range want {
		if feed.waiting[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, feed.waiting[i], want[i])
		}
	}

	// His death ends the streak and the multi-kill: the next kill is a
	// plain one, inside the old window or not.
	feed.waiting = feed.waiting[:0]
	feed.died(1)
	feed.killed(red, blue, 21500)
	if len(feed.waiting) != 1 || feed.waiting[0].Step != 0 || feed.waiting[0].First {
		t.Fatalf("kill after a death = %+v, want one plain kill", feed.waiting)
	}
}

/*
================
TestKillFeedOffAndBounds

A match without a feed (the switch off) takes every note and sends
nothing; a feed keeps the newest events when a tick cannot keep up; and
the frame is the versioned JSON the client reads.
================
*/
func TestKillFeedOffAndBounds(t *testing.T) {
	var off *killFeed
	red, blue := feedPlayer(1, "Red", 0), feedPlayer(2, "Blue", 1)
	off.killed(red, blue, 1)
	off.died(2)
	off.did(classicmenu.FeedFlagPickup, red, "")
	match := &flagWarMatch{tdm: &teamMatchBook{}, participants: map[int64]*flagWarParticipant{1: red, 2: blue}, order: []int64{1, 2}}
	if frames := match.killFeedFrames(); frames != nil {
		t.Fatalf("a match without a feed sent %d frame(s)", len(frames))
	}

	match.tdm.feed = newKillFeed()
	if frames := match.killFeedFrames(); frames != nil {
		t.Fatal("an empty feed built a frame")
	}
	for i := 0; i < killFeedWaiting+3; i++ {
		match.tdm.feed.did(classicmenu.FeedPoint, red, "Gate")
	}
	match.tdm.feed.did(classicmenu.FeedFlagCapture, blue, "")
	frames := match.killFeedFrames()
	if len(frames) != 2 {
		t.Fatalf("feed went to %d players, want both", len(frames))
	}
	if len(match.tdm.feed.waiting) != 0 {
		t.Fatal("the tick left events waiting")
	}
	var body struct {
		Version int                     `json:"version"`
		Events  []classicmenu.FeedEvent `json:"events"`
	}
	if err := json.Unmarshal(frames[0].Frames[0].Payload, &body); err != nil {
		t.Fatal(err)
	}
	if frames[0].Frames[0].Opcode != classicmenu.OpFeed || body.Version != classicmenu.ProjectionVersion {
		t.Fatalf("frame opcode %#x version %d", frames[0].Frames[0].Opcode, body.Version)
	}
	if len(body.Events) != killFeedWaiting || body.Events[len(body.Events)-1].Kind != classicmenu.FeedFlagCapture {
		t.Fatalf("frame holds %d events ending in %+v, want the newest %d", len(body.Events), body.Events[len(body.Events)-1], killFeedWaiting)
	}
}
