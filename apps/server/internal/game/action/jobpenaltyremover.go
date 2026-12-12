/*
===========================================================================

jobpenaltyremover.go - the Job Penalty Remover: no wait for the next job

Port-only, not native (SRO_SR_CLASSIC_JOB_PENALTY_REMOVER, off by default). A
thief or hunter who leaves the job waits seven days
before joining any job again (job.go, jobRejoinWaitMs); a trader does not.
The shard's own item ITEM_SR_CLASSIC_JOB_PENALTY_REMOVER ends that wait:

  - It works only without a job. A character in a job is told to leave it
    first, and the scroll stays in the bag.
  - A character with no waiting time (never in a job, a former trader, or
    a wait already over) is told so, and the scroll stays.
  - Otherwise the wait ends and the scroll is spent, in one step inside the
    item-use character transaction, under the division lock a job join
    also takes.

With the switch on, a job guild's "wait" refusal also names the time left
and the scroll, so players learn that it exists. Off is native: the item
belongs to no family, a use is refused, and the refusal is the native
notice alone.

The original has no such item. The row is of the recall's type
(3/3/13/13), as the shard's other own scrolls, so the client asks before
it is used and sends the ordinary item use.

===========================================================================
*/

package action

import (
	"fmt"
	"os"
	"strings"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

// EnvJobPenaltyRemover switches the scroll on ("on", "1", "true").
const EnvJobPenaltyRemover = "SRO_SR_CLASSIC_JOB_PENALTY_REMOVER"

// JobPenaltyRemoverItem is the scroll, a row of the shard's own item block.
const JobPenaltyRemoverItem = "ITEM_SR_CLASSIC_JOB_PENALTY_REMOVER"

// What the player reads.
const (
	jobPenaltyInJobLine  = "Leave your job first. This scroll only works without a job."
	jobPenaltyNoWaitLine = "You have no waiting time for a new job."
	jobPenaltyDoneLine   = "Your waiting time is over. You can join a new job now."
	jobPenaltyWaitLine   = "You can join a new job in %s. A Job Penalty Remover ends the wait at once."
)

// The units of a waiting time; msPerMinute is fortress_upgrade.go's.
const (
	minutesPerHour = 60
	minutesPerDay  = 24 * minutesPerHour
)

/*
================
JobPenaltyRemoverFromEnv
================
*/
func JobPenaltyRemoverFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvJobPenaltyRemover))) {
	case "on", "1", "true":
		return true
	}
	return false
}

/*
================
waitText

A waiting time in the two largest whole units a player reads, rounded up
to the minute: "6 days 23 hours", "5 hours 12 minutes", "1 minute".
================
*/
func waitText(ms int64) string {
	minutes := max((ms+msPerMinute-1)/msPerMinute, 1)
	days, hours, rest := minutes/minutesPerDay, minutes/minutesPerHour%24, minutes%minutesPerHour
	switch {
	case days > 0 && hours > 0:
		return countText(days, "day") + " " + countText(hours, "hour")
	case days > 0:
		return countText(days, "day")
	case hours > 0 && rest > 0:
		return countText(hours, "hour") + " " + countText(rest, "minute")
	case hours > 0:
		return countText(hours, "hour")
	}
	return countText(rest, "minute")
}

/*
================
countText
================
*/
func countText(n int64, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

/*
================
jobRejoinWaitRefusal

The join refusal for a running wait: the native notice, and with the
scroll on, a line with the time left and the scroll's name.
================
*/
func (rt *Runtime) jobRejoinWaitRefusal(c *enterworld.Character, now int64) OpResult {
	result := jobRefusal(opJobJoinResponse, jobErrRejoinWait)
	if rt.JobPenaltyRemover {
		line := fmt.Sprintf(jobPenaltyWaitLine, waitText(c.Job.RejoinAtMs-now))
		result.Frames = append(result.Frames, wire.NotificationFrame(line))
	}
	return result
}

/*
================
Runtime.useJobPenaltyRemover

The item-use arm of the scroll, called inside the item-use character
door. True commits: the wait is over and the scroll is spent. False
commits nothing and keeps the scroll.
================
*/
func (rt *Runtime) useJobPenaltyRemover(use skillItemUse, c *enterworld.Character, tail []byte, result *OpResult) bool {
	if len(tail) != 0 {
		return false
	}
	switch {
	case c.Job.Type != domain.JobNone:
		*result = resetScrollRefused(jobPenaltyInJobLine)
		return false
	case use.nowMs >= c.Job.RejoinAtMs:
		*result = resetScrollRefused(jobPenaltyNoWaitLine)
		return false
	}
	left := c.Job.RejoinAtMs - use.nowMs
	c.Job.RejoinAtMs = 0
	remaining := rt.consumeItemUseRow(c, use.row)
	*result = OpResult{Frames: []wire.Frame{
		{Opcode: wire.OpItemUseResponse, Payload: wire.EncodeItemUseSuccess(use.request.Slot, remaining, use.request.TypeWord)},
		wire.NotificationFrame(jobPenaltyDoneLine),
	}}
	result.Frames = append(result.Frames, rt.updateQuestInventory(c)...)
	log.WithFields(log.Fields{"character": c.Name, "waitLeft": waitText(left)}).Info("action: a job penalty remover was used")
	return true
}
