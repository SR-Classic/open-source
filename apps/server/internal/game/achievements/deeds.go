/*
===========================================================================

deeds.go - the deeds of part 2: stones, finds, the Devil Suit, PvP, the modes, categories

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
The counters beside part 1's kills, elixirs and levels (progress.go):

	STONE_SUCCESS          +1 a magic or attribute stone that succeeded
	SEAL_ITEM:<seal>       +1 a sealed item found: picked up from a
	                       monster's drop, or out of a chest or a reward
	DEVIL_PLUS             the best plus the Devil Suit reached (a max)
	PVP_KILL               +1 a kill that pays PvP XP
	KILL_STREAK            the longest run of such kills without dying
	                       (a max; the run itself is the caller's)
	MATCH_PLAYED:<mode>    +1 a Battleground match played to its end
	MATCH_WON:<mode>       +1 a match the character's team won
	MATCH_KILL             +1 a player defeated inside a match
	FLAG_CAPTURE           +1 a flag delivered in Capture the Flag
	TOWER_FLOOR            the best Tower of Death floor passed (a max)
	BOSS_REWARD:<event>    +1 a world boss reward paid

<mode> is ANY or the Battleground game's codename, <event> DAILY or
WEEKLY. Two kinds read a value and keep no counter: PVP_RANK, the PvP
rank held (judged when it rises and at every login, like LEVEL), and
CATEGORY, finished when every other active, not cap-locked goal of its
category is finished. CATEGORY goals never count for one another, and a
category is judged after every completion and at every login, so a
completion that finishes the last goal of a category finishes the
category with it.

===========================================================================
*/

package achievements

import (
	"opensro.online/server/internal/domain"
)

/*
================
Match

One character's part in one Battleground match: the mode's game, whether
he stayed to its end (Played) and his team won it, and the players he
defeated and the flags he delivered in it.
================
*/
type Match struct {
	Game   string
	Played bool
	Won    bool
	Kills  int64
	Flags  int64
}

/*
================
Deeds

What the action runtime counts for one character in one door of its
tick: sealed items found (by seal tier), the best Tower of Death floor
passed, the matches played, a world boss reward (the event's word, ""
for none) and the PvP rank held (0 for none). Party names the kill a
world boss reward was earned by when the character belongs to the party
of its killing blow: the completions of BOSS_REWARD goals carry it, so
that party wins a Server First together.
================
*/
type Deeds struct {
	Finds      [SealTiers]int64
	TowerFloor int64
	Matches    []Match
	Boss       string
	Party      string
	Rank       int64
}

/*
================
Table.add

Adds n to the counter key when a goal still reads it, and appends the
goals it finishes to done.
================
*/
func (t *Table) add(c *domain.Character, key string, n, shardCap, nowMs int64, done []Completion) []Completion {
	if n <= 0 || !t.keyOpen(key, shardCap) {
		return done
	}
	record(c).Counters[key] += n
	return t.judge(c, key, shardCap, nowMs, done)
}

/*
================
Table.raise

Raises the counter key to value when a goal still reads it and value is
more (a best, never a sum), and appends the goals it finishes to done.
================
*/
func (t *Table) raise(c *domain.Character, key string, value, shardCap, nowMs int64, done []Completion) []Completion {
	if !t.keyOpen(key, shardCap) || value <= counter(c, key) {
		return done
	}
	record(c).Counters[key] = value
	return t.judge(c, key, shardCap, nowMs, done)
}

/*
================
Table.settle

The completions of one count, in id order, with the categories they
finished: a category is judged after every completion.
================
*/
func (t *Table) settle(c *domain.Character, done []Completion, shardCap, nowMs int64) []Completion {
	if len(done) == 0 {
		return done
	}
	return sortCompletions(append(done, t.judgeCategories(c, shardCap, nowMs)...))
}

/*
================
Table.categoryComplete

Whether c finished every goal category waits for: every active goal of
it that is no CATEGORY goal and does not wait for a cap. A category whose
every goal waits for a cap is not complete.
================
*/
func (t *Table) categoryComplete(c *domain.Character, category string, shardCap int64) bool {
	counted := 0
	for _, goal := range t.members[category] {
		if goal.Locked(shardCap) {
			continue
		}
		if !isDone(c, goal.ID) {
			return false
		}
		counted++
	}
	return counted > 0
}

/*
================
Table.judgeCategories

The CATEGORY goals c has now finished.
================
*/
func (t *Table) judgeCategories(c *domain.Character, shardCap, nowMs int64) []Completion {
	var done []Completion
	for _, goal := range t.categoryGoals {
		if isDone(c, goal.ID) || goal.Locked(shardCap) || !t.categoryComplete(c, goal.Target, shardCap) {
			continue
		}
		done = append(done, t.complete(c, goal, nowMs))
	}
	return done
}

/*
================
Table.CountStone

One magic or attribute stone on c's item that succeeded.
================
*/
func (t *Table) CountStone(c *domain.Character, shardCap, nowMs int64) []Completion {
	return t.settle(c, t.add(c, keyStone, 1, shardCap, nowMs, nil), shardCap, nowMs)
}

/*
================
Table.CountFind

n sealed items of tier (enterworld.EquipmentSeal's 0 Star, 1 Moon, 2 Sun)
found by c.
================
*/
func (t *Table) CountFind(c *domain.Character, tier int, n, shardCap, nowMs int64) []Completion {
	if tier < 0 || tier >= SealTiers {
		return nil
	}
	key := string(KindSealItem) + ":" + sealTargets[tier]
	return t.settle(c, t.add(c, key, n, shardCap, nowMs, nil), shardCap, nowMs)
}

/*
================
Table.CountDevilPlus

c's Devil Suit stands at plus after a successful jewel.
================
*/
func (t *Table) CountDevilPlus(c *domain.Character, plus int, shardCap, nowMs int64) []Completion {
	return t.settle(c, t.raise(c, keyDevilPlus, int64(plus), shardCap, nowMs, nil), shardCap, nowMs)
}

/*
================
Table.CountPvpKill

One kill of c's that pays PvP XP; run is his run of such kills without
dying, this one included.
================
*/
func (t *Table) CountPvpKill(c *domain.Character, run, shardCap, nowMs int64) []Completion {
	done := t.add(c, keyPvpKill, 1, shardCap, nowMs, nil)
	done = t.raise(c, keyKillStreak, run, shardCap, nowMs, done)
	return t.settle(c, done, shardCap, nowMs)
}

/*
================
Table.ReachRank

Judges c's PVP_RANK goals against the rank he holds: every open,
unfinished goal of a rank at most rank is finished. The rank never falls,
so a login and a rise judge alike.
================
*/
func (t *Table) ReachRank(c *domain.Character, rank, shardCap, nowMs int64) []Completion {
	var done []Completion
	for _, goal := range t.rankGoals {
		if goal.Count > rank || goal.Locked(shardCap) || isDone(c, goal.ID) {
			continue
		}
		done = append(done, t.complete(c, goal, nowMs))
	}
	return t.settle(c, done, shardCap, nowMs)
}

/*
================
Table.CountDeeds

Counts deeds for c in one go, the PvP rank held last. The completions of
a BOSS_REWARD goal carry deeds.Party.
================
*/
func (t *Table) CountDeeds(c *domain.Character, deeds Deeds, shardCap, nowMs int64) []Completion {
	var done []Completion
	for tier, n := range deeds.Finds {
		done = t.add(c, string(KindSealItem)+":"+sealTargets[tier], n, shardCap, nowMs, done)
	}
	done = t.raise(c, keyTower, deeds.TowerFloor, shardCap, nowMs, done)
	for _, match := range deeds.Matches {
		if match.Played {
			done = t.add(c, string(KindMatchPlayed)+":"+anyTarget, 1, shardCap, nowMs, done)
			done = t.add(c, string(KindMatchPlayed)+":"+match.Game, 1, shardCap, nowMs, done)
		}
		if match.Played && match.Won {
			done = t.add(c, string(KindMatchWon)+":"+anyTarget, 1, shardCap, nowMs, done)
			done = t.add(c, string(KindMatchWon)+":"+match.Game, 1, shardCap, nowMs, done)
		}
		done = t.add(c, keyMatchKill, match.Kills, shardCap, nowMs, done)
		done = t.add(c, keyFlags, match.Flags, shardCap, nowMs, done)
	}
	if deeds.Boss != "" {
		mark := len(done)
		done = t.add(c, string(KindBossReward)+":"+deeds.Boss, 1, shardCap, nowMs, done)
		for index := mark; index < len(done); index++ {
			done[index].Party = deeds.Party
		}
	}
	if deeds.Rank > 0 {
		done = append(done, t.ReachRank(c, deeds.Rank, shardCap, nowMs)...)
	}
	return t.settle(c, done, shardCap, nowMs)
}

/*
================
Table.EntryWaiting

Whether a login of c would finish a goal that reads a value: a LEVEL goal
of a level he holds (LevelGoalsWaiting), a PVP_RANK goal of the rank he
holds (rank, 0 for none) or a CATEGORY goal of a category he has
finished. False for a normal login, which then writes nothing.
================
*/
func (t *Table) EntryWaiting(c *domain.Character, rank, shardCap int64) bool {
	if t.LevelGoalsWaiting(c, shardCap) {
		return true
	}
	for _, goal := range t.rankGoals {
		if goal.Count <= rank && !goal.Locked(shardCap) && !isDone(c, goal.ID) {
			return true
		}
	}
	for _, goal := range t.categoryGoals {
		if !isDone(c, goal.ID) && !goal.Locked(shardCap) && t.categoryComplete(c, goal.Target, shardCap) {
			return true
		}
	}
	return false
}

/*
================
Table.Enter

What a login finishes: the LEVEL goals up to the highest level c holds,
the PVP_RANK goals up to rank, and the categories, in id order.
================
*/
func (t *Table) Enter(c *domain.Character, rank, shardCap, nowMs int64) []Completion {
	done := t.ReachLevel(c, 0, HighestLevel(c), shardCap, nowMs)
	done = append(done, t.ReachRank(c, rank, shardCap, nowMs)...)
	return t.settle(c, append(done, t.judgeCategories(c, shardCap, nowMs)...), shardCap, nowMs)
}

/*
================
Table.Points

c's achievement points (the sum of the points of the active goals he
finished) and when the last of them was finished (Unix ms, 0 for none).
The points ranking orders by the first and breaks a tie by the second.
================
*/
func (t *Table) Points(c *domain.Character) (points int, lastMs int64) {
	if c == nil || c.SrAchievements == nil {
		return 0, 0
	}
	for id, at := range c.SrAchievements.Done {
		goal := t.goals[id]
		if goal == nil {
			continue
		}
		points += goal.Points
		lastMs = max(lastMs, at)
	}
	return points, lastMs
}

/*
================
Table.FirstEligible

Whether c may win the Server First of goal: never a
character of a staff account and never a GM character. Goals carried over
from another server (the later EuroRoad import) will be refused here too,
once that import gives them a mark.
================
*/
func (t *Table) FirstEligible(c *domain.Character, goal *Goal) bool {
	return c != nil && goal != nil && goal.First != 0 && !c.GMPrivilege && !t.Staff.Has(c.AccountID)
}

/*
================
Table.GrantTitle

Gives c the title id (a Server First's) when he does not own it yet; the
title, or nil when he did or the table has none.
================
*/
func (t *Table) GrantTitle(c *domain.Character, id uint32, nowMs int64) *Title {
	title := t.titles[id]
	if title == nil {
		return nil
	}
	rec := record(c)
	if _, owned := rec.Titles[id]; owned {
		return nil
	}
	rec.Titles[id] = nowMs
	return title
}
