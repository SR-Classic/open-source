/*
===========================================================================

achievements_deeds.go - the deeds of part 2: where each one is noticed and whose it is

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
The counting is package achievements' (deeds.go); this file is where the
running world hands each deed over:

  - a magic or attribute stone that succeeded, and Sabakun's jewel on the
    Devil Suit, in the alchemy's door (alchemy.go, achievements.go);
  - a sealed item found: picked up from a monster's loot (by the
    character, his pickup pet, or a party member's pet for him; a drop
    of a player is no find), out of a crafted box or a Battleground chest
    (useCraftBox), the Survival Arena's chest, the Tower of Death's or a
    world boss's reward. Trade, storage, stalls and exchanges move an
    item someone already found and count nothing;
  - a kill that pays PvP XP, in the fatal hit's door (pvprank.go): the
    PvP rank decides it there, with its brake, so the count rides that
    door. The run of such kills without dying lives in memory only and
    ends with any death of the character (settlePlayerDeathInDoor);
  - a PvP rank that rose (pvpRankPay) and the rank held at a login;
  - a Battleground match at its end (teamMatchEnd): played to the end,
    won, the players its board credits the character with, the flags he
    delivered in Capture the Flag;
  - a Tower of Death floor passed (towerFloorPassed);
  - a world boss reward paid (payWorldBoss), with the kill it was earned
    by for the members of the killing blow's party, who win its Server
    First together.

Every deed outside a door is written down and counted on the tick
(settleAchievements). Off, nothing here runs.

===========================================================================
*/

package action

import (
	"fmt"

	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/alchemy"
	"opensro.online/server/internal/game/item/grounditem"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/nasrun"
)

/*
================
achievementsDevilSuit

Whether an item of typeFlags is the Devil Suit: the Devil's Spirit worn
in its own avatar socket (game/nasrun).
================
*/
func achievementsDevilSuit(typeFlags uint16) bool {
	return nasrun.IsSpirit(typeFlags)
}

/*
================
Runtime.countAchievementStoneInDoor

Inside the stone's door: a magic or attribute stone that succeeded on
c's item counts once. The caller writes the finished goals down once the
door committed.
================
*/
func (rt *Runtime) countAchievementStoneInDoor(c *enterworld.Character, outcome alchemy.Outcome, now int64) []achievements.Completion {
	if rt.achievements == nil || !outcome.Success || outcome.Advanced {
		return nil
	}
	return rt.achievements.table.CountStone(c, rt.achievementsCap(), now)
}

/*
================
Runtime.achievementSealTier

The seal of the item codename (enterworld.SealStar, SealMoon, SealSun), or
-1 for an item that is no sealed piece of equipment.
================
*/
func (rt *Runtime) achievementSealTier(codename string) int {
	refs := rt.deps.ItemReferences()
	if refs == nil {
		return -1
	}
	ref, found := refs.ItemRefByCodename(codename)
	if !found || ref == nil {
		return -1
	}
	tier, sealed := enterworld.EquipmentSeal(ref)
	if !sealed || tier < 0 || tier >= achievements.SealTiers {
		return -1
	}
	return tier
}

/*
================
Runtime.countAchievementFindInDoor

Inside the door that puts a found item (codename) into c's keeping: a
sealed one counts for its seal. The finished goals are written down for
the tick.
================
*/
func (rt *Runtime) countAchievementFindInDoor(division string, c *enterworld.Character, codename string, now int64) {
	if rt.achievements == nil || c == nil {
		return
	}
	tier := rt.achievementSealTier(codename)
	if tier < 0 {
		return
	}
	if finished := rt.achievements.table.CountFind(c, tier, 1, rt.achievementsCap(), now); len(finished) > 0 {
		rt.queueAchievements(achievementWork{division: division, name: c.Name, finished: finished})
	}
}

/*
================
Runtime.countAchievementPickupInDoor

Inside a pickup's door: a monster's loot that lands with c is a find. A
drop of a player (his own, a trade's, a death's) is none.
================
*/
func (rt *Runtime) countAchievementPickupInDoor(division string, c *enterworld.Character, item grounditem.Item, now int64) {
	if !item.MonsterLoot {
		return
	}
	rt.countAchievementFindInDoor(division, c, item.Codename, now)
}

/*
================
Runtime.achievementFinds

The sealed items among items, by seal: a reward's finds.
================
*/
func (rt *Runtime) achievementFinds(items []inventory.Item) [achievements.SealTiers]int64 {
	var finds [achievements.SealTiers]int64
	if rt.achievements == nil {
		return finds
	}
	for _, item := range items {
		if tier := rt.achievementSealTier(item.Codename); tier >= 0 {
			finds[tier]++
		}
	}
	return finds
}

/*
================
Runtime.noteAchievementDeeds

Writes deeds of the character name down for the tick's door. Without the
achievements, or with nothing to count, nothing is written.
================
*/
func (rt *Runtime) noteAchievementDeeds(division, name string, deeds achievements.Deeds) {
	if rt.achievements == nil {
		return
	}
	work := achievementWork{division: division, name: name, deeds: deeds}
	if work.door() {
		rt.queueAchievements(work)
	}
}

//============================================================================

/*
================
Runtime.countAchievementPvpKillInDoor

Inside the fatal hit's door, for a kill the PvP rank pays (pvpRankKillInDoor
decided it, brake included): the killer's PvP kill and his run without
dying.
================
*/
func (rt *Runtime) countAchievementPvpKillInDoor(division string, killer *enterworld.Character, now int64) {
	if rt.achievements == nil || killer == nil {
		return
	}
	key := achievementsKey(division, killer)
	rt.achievements.mu.Lock()
	if rt.achievements.streaks == nil {
		rt.achievements.streaks = map[string]int64{}
	}
	rt.achievements.streaks[key]++
	run := rt.achievements.streaks[key]
	rt.achievements.mu.Unlock()
	if finished := rt.achievements.table.CountPvpKill(killer, run, rt.achievementsCap(), now); len(finished) > 0 {
		rt.queueAchievements(achievementWork{division: division, name: killer.Name, finished: finished})
	}
}

/*
================
Runtime.endAchievementStreak

c died: his run of PvP XP kills without dying ends. Safe inside a door.
================
*/
func (rt *Runtime) endAchievementStreak(division string, c *enterworld.Character) {
	if rt.achievements == nil || c == nil {
		return
	}
	rt.achievements.mu.Lock()
	delete(rt.achievements.streaks, achievementsKey(division, c))
	rt.achievements.mu.Unlock()
}

/*
================
Runtime.noteAchievementRankRose

c's PvP rank rose (pvpRankPay): its PVP_RANK goals are judged on the tick.
================
*/
func (rt *Runtime) noteAchievementRankRose(division string, c *enterworld.Character) {
	if rt.achievements == nil || c == nil {
		return
	}
	rt.queueAchievements(achievementWork{division: division, name: c.Name, rankRose: true})
}

//============================================================================

/*
================
achievementMatchNote

One player's part in a match that ended, left in the match's book.
================
*/
type achievementMatchNote struct {
	name  string
	match achievements.Match
}

/*
================
flagWarMatch.noteAchievementMatches

At a match's end, under match.mu: every player of its board, also one who
left, with the kills the board credits him and, in Capture the Flag, the
flags he delivered. Only who is still inside played it to its end, and a
cancelled match ran to no end at all.
================
*/
func (m *flagWarMatch) noteAchievementMatches() {
	book := m.tdm
	for _, id := range m.order {
		p, player := m.participants[id], book.players[id]
		if p == nil || player == nil {
			continue
		}
		played := p.entered && !book.cancelled
		match := achievements.Match{Game: string(book.mode.Game), Played: played, Won: played && m.winner == p.team,
			Kills: int64(player.row.Kills)}
		if book.flag != nil {
			match.Flags = int64(player.row.Captures)
		}
		if !match.Played && match.Kills == 0 && match.Flags == 0 {
			continue
		}
		book.achievementNotes = append(book.achievementNotes, achievementMatchNote{name: p.registrant.Name, match: match})
	}
}

/*
================
Runtime.achievementMatches

Takes a match's notes over for the tick. Called by the match tick with no
lane held.
================
*/
func (rt *Runtime) achievementMatches(division string, notes []achievementMatchNote) {
	for _, note := range notes {
		rt.noteAchievementDeeds(division, note.name, achievements.Deeds{Matches: []achievements.Match{note.match}})
	}
}

//============================================================================

/*
================
worldBossParty

The kill a world boss reward was earned by, for the Server First the
party of its killing blow wins together: the killer and every member of
his party at the moment the kill is paid. The token names the kill
(division, the boss's object and the moment), so two kills never share
one.
================
*/
type worldBossParty struct {
	token   string
	members map[uint32]bool
}

/*
================
Runtime.worldBossPartyOf

The party of a kill's killing blow, when the achievements run.
================
*/
func (rt *Runtime) worldBossPartyOf(kill worldBossKill, nowMs int64) worldBossParty {
	if rt.achievements == nil || kill.killer == 0 {
		return worldBossParty{}
	}
	party := worldBossParty{token: fmt.Sprintf("worldboss:%s:%d:%d", kill.division, kill.gid, nowMs),
		members: map[uint32]bool{kill.killer: true}}
	if group := rt.rewardPartyOf(kill.division, kill.killer); group != nil {
		for _, member := range group.Members {
			party.members[member] = true
		}
	}
	return party
}

/*
================
Runtime.noteAchievementBossReward

A world boss reward of event was paid to c: the reward, and the sealed
items among what it handed over (kept: in the bag or the storage). A
member of the killing blow's party carries the kill's token.
================
*/
func (rt *Runtime) noteAchievementBossReward(kill worldBossKill, c *enterworld.Character, event string, kept []inventory.Item) {
	if rt.achievements == nil || c == nil {
		return
	}
	deeds := achievements.Deeds{Boss: event, Finds: rt.achievementFinds(kept)}
	if kill.party.members[enterworld.ObjectIDForCharacter(c)] {
		deeds.Party = kill.party.token
	}
	rt.noteAchievementDeeds(kill.division, c.Name, deeds)
}
