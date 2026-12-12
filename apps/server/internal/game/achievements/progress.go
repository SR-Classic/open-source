/*
===========================================================================

progress.go - counting what a character does and judging it against the goals

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
The functions here and in deeds.go change one character's achievements
record (domain.SrAchievements) and answer the goals that count finished.
The caller holds the character's door: the action runtime calls them
inside the write that already happens (a kill's settlement, an elixir, a
pickup) or inside a door of its own on the tick (a level gained, a login,
the deeds of the shard's own modes), so a count is saved with it.

The counters, by key:

	MONSTER:ANY, MONSTER:CHAMPION, MONSTER:GIANT, MONSTER:<codename>
	    +1 a counted kill of a monster that is no unique
	UNIQUE:ANY, UNIQUE:<codename>
	    +1 a counted unique kill; an event copy (_L2, _L3) is the unique
	ALCHEMY_PLUS
	    the best normal plus a successful elixir reached (a max)
	ALCHEMY_SUCCESS:<n>
	    +1 a successful elixir whose normal plus is n or more
	ALCHEMY_FAIL
	    +1 a failed elixir
	STONE_SUCCESS, SEAL_ITEM:<seal>, DEVIL_PLUS, PVP_KILL, KILL_STREAK,
	MATCH_PLAYED:<mode>, MATCH_WON:<mode>, MATCH_KILL, FLAG_CAPTURE,
	TOWER_FLOOR, BOSS_REWARD:<event>
	    the deeds of part 2 (deeds.go)

Only a key some goal reads is kept, and only while one of its goals is
open: a goal waits for its cap (the progressive cap, SRO_PROGRESSIVE_CAP)
and counts nothing before. A LEVEL goal has no counter: the level a
character has always counts. It is judged when a level
is gained, against the levels gained, and at every login against every
level up to the highest the character holds (HighestLevel), so a level
reached before the setting went on finishes its goals at the next login.
PVP_RANK reads the PvP rank held in the same way, and a CATEGORY goal is
judged after every completion and at every login (deeds.go).

===========================================================================
*/

package achievements

import (
	"opensro.online/server/internal/domain"
)

// The rarity a kill names: the low nibble of the monster's rarity byte
// (monster.Instance.Rarity, the party flag 0x10 left out).
const (
	RarityChampion uint8 = 1
	RarityUnique   uint8 = 3
	RarityGiant    uint8 = 4
	rarityMask     uint8 = 0x0F
)

// The counter keys that are not built from a target.
const (
	keyMonsterAny  = "MONSTER:ANY"
	keyChampion    = "MONSTER:CHAMPION"
	keyGiant       = "MONSTER:GIANT"
	keyUniqueAny   = "UNIQUE:ANY"
	keyAlchemyPlus = "ALCHEMY_PLUS"
	keyAlchemyFail = "ALCHEMY_FAIL"
)

/*
================
Kill

One counted monster kill: the monster's codename and its rarity byte.
================
*/
type Kill struct {
	Codename string
	Rarity   uint8
}

/*
================
Completion

One goal a count finished, and the title it unlocked when the character
did not own it yet (nil otherwise). Party names the kill a world boss
reward was earned by, for the Server First its party wins together
(Deeds.Party); "" for every other completion.
================
*/
type Completion struct {
	Goal  *Goal
	Title *Title
	Party string
}

/*
================
Goal.Locked

Whether the goal waits for a cap the shard has not reached. shardCap is
the progressive cap in force, 0 when none: then nothing waits.
================
*/
func (g *Goal) Locked(shardCap int64) bool {
	return g.Cap > 0 && shardCap > 0 && g.Cap > shardCap
}

/*
================
Table.keyOpen

Whether a counter is kept: some goal reads it and one of them is open.
================
*/
func (t *Table) keyOpen(key string, shardCap int64) bool {
	lowest, read := t.keyCap[key]
	return read && (lowest == 0 || shardCap == 0 || lowest <= shardCap)
}

/*
================
UniqueOf

The unique an event copy stands for: the codename without its _L2 or _L3.
================
*/
func UniqueOf(codename string) string {
	for _, suffix := range uniqueCopySuffixes {
		if len(codename) > len(suffix) && codename[len(codename)-len(suffix):] == suffix {
			return codename[:len(codename)-len(suffix)]
		}
	}
	return codename
}

/*
================
Table.CountKill

One counted kill for c. A unique counts for the UNIQUE keys only, every
other monster for the MONSTER keys. The finished goals, in id order.
================
*/
func (t *Table) CountKill(c *domain.Character, kill Kill, shardCap, nowMs int64) []Completion {
	var keys [3]string
	count := 0
	add := func(key string) {
		if key != "" {
			keys[count] = key
			count++
		}
	}
	if kill.Rarity&rarityMask == RarityUnique {
		add(keyUniqueAny)
		add(t.namedUnique[UniqueOf(kill.Codename)])
	} else {
		add(keyMonsterAny)
		switch kill.Rarity & rarityMask {
		case RarityChampion:
			add(keyChampion)
		case RarityGiant:
			add(keyGiant)
		}
		add(t.namedMonster[kill.Codename])
	}
	var done []Completion
	for _, key := range keys[:count] {
		if !t.keyOpen(key, shardCap) {
			continue
		}
		record(c).Counters[key]++
		done = t.judge(c, key, shardCap, nowMs, done)
	}
	return t.settle(c, done, shardCap, nowMs)
}

/*
================
Table.CountElixir

One elixir on c's item: success with the item's normal plus after it (its
plus without an Advanced Elixir's bonus), or a failure. The caller never
counts an Advanced Elixir. The finished goals, in id order.
================
*/
func (t *Table) CountElixir(c *domain.Character, success bool, plus int, shardCap, nowMs int64) []Completion {
	var done []Completion
	if !success {
		return t.settle(c, t.add(c, keyAlchemyFail, 1, shardCap, nowMs, nil), shardCap, nowMs)
	}
	done = t.raise(c, keyAlchemyPlus, int64(plus), shardCap, nowMs, done)
	for _, step := range t.successAt {
		if plus < step.plus {
			break
		}
		done = t.add(c, step.key, 1, shardCap, nowMs, done)
	}
	return t.settle(c, done, shardCap, nowMs)
}

/*
================
HighestLevel

The highest level c holds: its level or its MaxLevel watermark, whichever
is higher (1 for a record that carries neither).
================
*/
func HighestLevel(c *domain.Character) int64 {
	level := int64(1)
	if c.Level != nil && *c.Level > level {
		level = *c.Level
	}
	if c.MaxLevel != nil && *c.MaxLevel > level {
		level = *c.MaxLevel
	}
	return level
}

/*
================
Table.LevelGoalsWaiting

Whether a login of c would finish a LEVEL goal: one not finished yet, not
waiting for a cap, whose level c holds. False for a normal login, which
then writes nothing.
================
*/
func (t *Table) LevelGoalsWaiting(c *domain.Character, shardCap int64) bool {
	highest := HighestLevel(c)
	for _, goal := range t.levelGoals {
		if goal.Count <= highest && !goal.Locked(shardCap) && !isDone(c, goal.ID) {
			return true
		}
	}
	return false
}

/*
================
Table.ReachLevel

Judges c's LEVEL goals whose level lies above from and at most to: every
open, unfinished one is finished. A level gained passes the rise (the old
highest to the new); a login passes 0 to HighestLevel. A finished goal is
never finished again.
================
*/
func (t *Table) ReachLevel(c *domain.Character, from, to, shardCap, nowMs int64) []Completion {
	var done []Completion
	for _, goal := range t.levelGoals {
		if goal.Count <= from || goal.Count > to || goal.Locked(shardCap) || isDone(c, goal.ID) {
			continue
		}
		done = append(done, t.complete(c, goal, nowMs))
	}
	return t.settle(c, done, shardCap, nowMs)
}

/*
================
Table.judge

The goals of key that its counter has reached, finished and appended to
done.
================
*/
func (t *Table) judge(c *domain.Character, key string, shardCap, nowMs int64, done []Completion) []Completion {
	have := counter(c, key)
	for _, goal := range t.byKey[key] {
		if have < goal.Count || goal.Locked(shardCap) || isDone(c, goal.ID) {
			continue
		}
		done = append(done, t.complete(c, goal, nowMs))
	}
	return done
}

/*
================
Table.complete

Marks goal finished and grants its title when c does not own it yet.
================
*/
func (t *Table) complete(c *domain.Character, goal *Goal, nowMs int64) Completion {
	rec := record(c)
	rec.Done[goal.ID] = nowMs
	completion := Completion{Goal: goal}
	if goal.Title == 0 {
		return completion
	}
	if _, owned := rec.Titles[goal.Title]; !owned {
		rec.Titles[goal.Title] = nowMs
		completion.Title = t.titles[goal.Title]
	}
	return completion
}

/*
================
Table.Wear

c wears title id. False when the table has no such title or c does not
own it; changed says the worn title moved.
================
*/
func (t *Table) Wear(c *domain.Character, id uint32) (changed, ok bool) {
	if t.titles[id] == nil || c.SrAchievements == nil {
		return false, false
	}
	if _, owned := c.SrAchievements.Titles[id]; !owned {
		return false, false
	}
	if c.SrAchievements.Worn == id {
		return false, true
	}
	c.SrAchievements.Worn = id
	return true, true
}

/*
================
TakeOff

c wears no title; changed says it wore one.
================
*/
func TakeOff(c *domain.Character) (changed bool) {
	if c.SrAchievements == nil || c.SrAchievements.Worn == 0 {
		return false
	}
	c.SrAchievements.Worn = 0
	return true
}

/*
================
Table.WornTitle

The title c wears, nil for none or for one the table no longer has.
================
*/
func (t *Table) WornTitle(c *domain.Character) *Title {
	if c == nil || c.SrAchievements == nil || c.SrAchievements.Worn == 0 {
		return nil
	}
	if _, owned := c.SrAchievements.Titles[c.SrAchievements.Worn]; !owned {
		return nil
	}
	return t.titles[c.SrAchievements.Worn]
}

/*
================
record

c's record, made with its maps on the first count.
================
*/
func record(c *domain.Character) *domain.SrAchievements {
	if c.SrAchievements == nil {
		c.SrAchievements = &domain.SrAchievements{}
	}
	rec := c.SrAchievements
	if rec.Counters == nil {
		rec.Counters = map[string]int64{}
	}
	if rec.Done == nil {
		rec.Done = map[uint32]int64{}
	}
	if rec.Titles == nil {
		rec.Titles = map[uint32]int64{}
	}
	return rec
}

/*
================
counter
================
*/
func counter(c *domain.Character, key string) int64 {
	if c.SrAchievements == nil {
		return 0
	}
	return c.SrAchievements.Counters[key]
}

/*
================
isDone
================
*/
func isDone(c *domain.Character, id uint32) bool {
	if c.SrAchievements == nil {
		return false
	}
	_, done := c.SrAchievements.Done[id]
	return done
}

/*
================
sortCompletions

Completions in goal id order: one elixir may finish goals of several keys.
================
*/
func sortCompletions(done []Completion) []Completion {
	for i := 1; i < len(done); i++ {
		for j := i; j > 0 && done[j].Goal.ID < done[j-1].Goal.ID; j-- {
			done[j], done[j-1] = done[j-1], done[j]
		}
	}
	return done
}
