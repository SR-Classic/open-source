/*
===========================================================================

nearbychat.go - the switch that gives ordinary chat its native reach

The port sends ordinary (All and GM) chat across the shard as the Global
channel while the beta runs (chat.go, ClosedBetaGlobalChat): a line is
yellow, carries its author's name, enters the public history and reaches
everyone. SRO_SR_CLASSIC_NEARBY_CHAT=on puts the native lane back for a
shard: the line is type 1 (type 3 for a privileged
speaker), carries the speaker's object id, and goes to the sessions that
observe the speaker. Such a line is no public line: it enters neither the
history a login replays nor the website's transcript.

The setting's off value keeps the port's beta behaviour, so nothing
changes for a shard that does not set it.

===========================================================================
*/
package chat

import (
	"os"
	"strings"
)

// EnvNearbyChat is the switch; on is the native reach of ordinary chat.
const EnvNearbyChat = "SRO_SR_CLASSIC_NEARBY_CHAT"

/*
================
NearbyChatFromEnv

Whether SRO_SR_CLASSIC_NEARBY_CHAT is on ("on", "1" or "true").
================
*/
func NearbyChatFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvNearbyChat))) {
	case "on", "1", "true":
		return true
	}
	return false
}
