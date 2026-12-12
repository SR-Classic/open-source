/*
===========================================================================

achievements_firsts.go - the Server Firsts in the running world: who wins, his title, everyone told

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
A goal with a Server First gives the first character on the server to
finish it a title that exists only once; every online player is told,
and the Hall of Fame of every titles window names him (0x3FF3 version 3).

The tick decides (advanceAchievements): after its doors, every goal with
a first that was finished in this tick and is not claimed yet goes, in
the order the goals were finished, to its first finisher who may win it
(achievements.Table.FirstEligible: no staff account, no GM character, no
goal carried over from elsewhere). A BOSS_REWARD goal goes to the party
of the killing blow instead (owner): the first finisher who carries the
token of a kill wins it together with every other finisher of that same
kill, all of them paid in the same tick by the world boss settlement.
A finisher who may not win leaves the goal open for the next one.

The claim is written to its file first (game/achievements/firsts.go); the
titles follow in the winners' own doors, then their notices, then the
line to everyone. A winner whose title did not land (the shard stopped in
between) gets it at his next login.

===========================================================================
*/

package action

import (
	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
achievementFirstNotice

The line one Server First sends to every online player of a division.
================
*/
type achievementFirstNotice struct {
	division string
	text     string
}

/*
================
achievementCandidate

One finisher of a goal with a Server First in this tick, and the kill a
BOSS_REWARD completion was earned by ("" for none).
================
*/
type achievementCandidate struct {
	done  *achievementSettled
	party string
}

/*
================
Runtime.decideAchievementFirsts

Decides the Server Firsts of everything the tick's doors finished (see the
file header) and marks the winners' Settled; the lines to tell everyone.
Called with no lock held: the claim file has its own.
================
*/
func (rt *Runtime) decideAchievementFirsts(settled []*achievementSettled, now int64) []achievementFirstNotice {
	firsts := rt.achievements.firsts
	var order []*achievements.Goal
	byGoal := map[uint32][]achievementCandidate{}
	for _, done := range settled {
		for _, completion := range done.finished {
			goal := completion.Goal
			if goal.First == 0 || !done.eligible[goal.ID] {
				continue
			}
			if _, taken := firsts.Of(goal.ID); taken {
				continue
			}
			if byGoal[goal.ID] == nil {
				order = append(order, goal)
			}
			byGoal[goal.ID] = append(byGoal[goal.ID], achievementCandidate{done: done, party: completion.Party})
		}
	}
	var notices []achievementFirstNotice
	for _, goal := range order {
		winners := achievementFirstWinners(goal, byGoal[goal.ID])
		if len(winners) == 0 {
			continue
		}
		claim := achievements.Claim{Goal: goal.ID, Title: goal.First, Party: winners[0].party, At: now}
		names := make([]string, 0, len(winners))
		for _, winner := range winners {
			claim.By = append(claim.By, winner.done.holder)
			names = append(names, winner.done.holder.Name)
		}
		won, err := firsts.Claim(claim)
		if err != nil {
			log.WithError(err).WithField("goal", goal.ID).Error("achievements: a Server First could not be written; the goal stays open")
			continue
		}
		if !won {
			continue
		}
		for _, winner := range winners {
			winner.done.won = append(winner.done.won, goal)
		}
		log.WithFields(log.Fields{"goal": goal.ID, "title": goal.First, "by": names}).Info("achievements: Server First won")
		notices = append(notices, achievementFirstNotice{division: winners[0].done.work.division, text: achievements.FirstNotice(names, goal)})
	}
	return notices
}

/*
================
achievementFirstWinners

Who of a goal's finishers (in the order they finished it) wins its Server
First: the first one; for a BOSS_REWARD goal the first one who carries a
kill's token, with every other finisher of that kill.
================
*/
func achievementFirstWinners(goal *achievements.Goal, candidates []achievementCandidate) []achievementCandidate {
	if goal.Kind != achievements.KindBossReward {
		return candidates[:1]
	}
	party := ""
	for _, candidate := range candidates {
		if candidate.party != "" {
			party = candidate.party
			break
		}
	}
	if party == "" {
		return nil
	}
	var winners []achievementCandidate
	for _, candidate := range candidates {
		if candidate.party == party {
			winners = append(winners, candidate)
		}
	}
	return winners
}

/*
================
Runtime.grantAchievementFirsts

The titles of the Server Firsts c won in this tick, in a door of their
own, and the lines that tell him of them and of the ones his login gave
back. Called with the division's lock held.
================
*/
func (rt *Runtime) grantAchievementFirsts(division string, c *enterworld.Character, done *achievementSettled, now int64) []wire.Frame {
	titles := done.restored
	if len(done.won) > 0 {
		var granted []*achievements.Title
		if rt.deps.Update(c, "achievements-first", func() bool {
			if c.DeletePending {
				return false
			}
			for _, goal := range done.won {
				if title := rt.achievements.table.GrantTitle(c, goal.First, now); title != nil {
					granted = append(granted, title)
				}
			}
			return len(granted) > 0
		}) {
			titles = append(titles, granted...)
		}
	}
	frames := make([]wire.Frame, 0, len(titles))
	for _, title := range titles {
		frames = append(frames, sookBanner(achievements.TitleNotice(title)))
		log.WithFields(log.Fields{"division": division, "character": c.Name, "title": title.ID}).Info("achievements: Server First title granted")
	}
	return frames
}

/*
================
Runtime.achievementFirstsLacking

Whether c won a Server First whose title he does not own (the shard
stopped between the claim and the title). Read inside a read door.
================
*/
func (rt *Runtime) achievementFirstsLacking(division string, c *enterworld.Character) bool {
	for _, claim := range rt.achievements.firsts.HeldBy(achievementsKey(division, c)) {
		if rt.achievements.table.Title(claim.Title) == nil {
			continue
		}
		if c.SrAchievements == nil {
			return true
		}
		if _, owned := c.SrAchievements.Titles[claim.Title]; !owned {
			return true
		}
	}
	return false
}

/*
================
Runtime.restoreAchievementFirstsInDoor

Inside a login's door: gives c the title of every Server First he won and
lacks. The titles given.
================
*/
func (rt *Runtime) restoreAchievementFirstsInDoor(division string, c *enterworld.Character, now int64) []*achievements.Title {
	var restored []*achievements.Title
	for _, claim := range rt.achievements.firsts.HeldBy(achievementsKey(division, c)) {
		if title := rt.achievements.table.GrantTitle(c, claim.Title, now); title != nil {
			restored = append(restored, title)
		}
	}
	return restored
}

/*
================
Runtime.announceAchievementFirsts

Tells every online player of the division of each Server First won.
Called with no lock held, after the winners were told.
================
*/
func (rt *Runtime) announceAchievementFirsts(notices []achievementFirstNotice) {
	if rt.PushShardPeerFrames == nil {
		return
	}
	for _, notice := range notices {
		rt.PushShardPeerFrames(notice.division, "", []wire.Frame{achievementsFirstLine(notice.text)})
	}
}

/*
================
achievementsFirstLine

A Server First's line: the shard's own notice of a feat, as a Tower of
Death record is told (battlegroundNotice).
================
*/
func achievementsFirstLine(text string) wire.Frame {
	return wire.DropPlusNotificationFrame(clampNotice(text), wire.NoticeLink{})
}
