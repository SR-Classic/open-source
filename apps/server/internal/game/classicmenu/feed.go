/*
===========================================================================

feed.go - the kill feed of a Battleground match (0x3FEA)

Port-only, not native (SRO_SR_CLASSIC_KILL_FEED): what happened in a match
of the Battleground lobby, told to the players inside it as short lines: a
kill, a flag taken, dropped or delivered, a point conquered, a kill
streak. The server sends the facts (who, which side, what); the client
words and draws them. One frame carries the events of one tick.

===========================================================================
*/

package classicmenu

import "encoding/json"

// OpFeed is the opcode of a match's feed events.
const OpFeed uint16 = 0x3FEA

// MaxFeedEvents bounds the events of one frame; the client refuses more.
const MaxFeedEvents = 16

// The kinds of a feed event.
const (
	FeedKill        = "kill"
	FeedStreak      = "streak"
	FeedFlagPickup  = "flagPickup"
	FeedFlagDrop    = "flagDrop"
	FeedFlagCapture = "flagCapture"
	FeedPoint       = "point"
)

/*
================
FeedEvent

One line of the feed. Actor did it, on side ActorTeam (0 red, 1 blue). A
kill names its Target and his side, the Step of the killer's multi-kill
(2 double, 3 triple, 4 multi, 5 ultra, 6 and more godlike; 0 or 1 none)
and whether it was the match's First kill. A streak carries its Streak
count; a conquered point its Place.
================
*/
type FeedEvent struct {
	Kind       string `json:"kind"`
	Actor      string `json:"actor"`
	ActorTeam  int    `json:"actorTeam"`
	Target     string `json:"target,omitempty"`
	TargetTeam int    `json:"targetTeam,omitempty"`
	Place      string `json:"place,omitempty"`
	Step       int    `json:"step,omitempty"`
	Streak     int    `json:"streak,omitempty"`
	First      bool   `json:"first,omitempty"`
}

// feedProjection is the 0x3FEA body.
type feedProjection struct {
	Version int         `json:"version"`
	Events  []FeedEvent `json:"events"`
}

/*
================
EncodeFeed

The 0x3FEA body. Events past the bound are left out and every text is cut
to its bound.
================
*/
func EncodeFeed(events []FeedEvent) []byte {
	out := make([]FeedEvent, 0, min(len(events), MaxFeedEvents))
	for _, event := range events {
		if len(out) == MaxFeedEvents {
			break
		}
		event.Actor = cutRunes(event.Actor, MaxTitleRunes)
		event.Target = cutRunes(event.Target, MaxTitleRunes)
		event.Place = cutRunes(event.Place, MaxPointNameRunes)
		out = append(out, event)
	}
	// Only bounded numbers and text: marshalling cannot fail.
	payload, _ := json.Marshal(feedProjection{Version: ProjectionVersion, Events: out})
	return payload
}
