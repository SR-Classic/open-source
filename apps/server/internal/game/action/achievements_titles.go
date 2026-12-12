/*
===========================================================================

achievements_titles.go - the titles a player wears, his titles window and the title roster

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS). Titles are cosmetic only:
a worn title
stands before the character's name above his head and in chat, in the
title's own colour, and changes nothing else. This file answers the
player's titles request (0x7FF3: open the window, wear an owned title,
take it off) and keeps every client's roster of worn titles (0x3FF2)
current: a change to every world-ready session when a title is worn or
taken off and when a title wearer enters the game, and the whole roster
whenever a session's scene goes live (AchievementsSceneRoster).

The whole roster used to ride the login's seeds, built before the
session was world-ready, while a change goes only to world-ready
sessions: a title worn between the two reached the entering player never,
and a teleport did not help (reported 2026-12-10). Now the whole
roster is built at the moment it is sent, at every game-ready (the first
entry, every teleport and world re-entry, a resumed socket), under the
division's lock that every title change also holds: a change made before
it is in it, and one made after it reaches the session live, behind it.
Off, the request is ignored and nothing is sent.

===========================================================================
*/

package action

import (
	"sort"
	"strings"

	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
Runtime.HandleAchievements

0x7FF3: op 1 asks for the titles window, op 2 wears an owned title, op 3
takes the worn title off. Every answered request gets the window back;
a wear of a title the player does not own changes nothing and gets it
too, so the client's buttons follow the server. Off, or a body of any
other shape, is not answered.
================
*/
func (rt *Runtime) HandleAchievements(division string, c *enterworld.Character, payload []byte) OpResult {
	if c == nil || rt.achievements == nil {
		return OpResult{DiagnosticRefusal: "achievements: the achievements are off"}
	}
	op, id, ok := achievements.DecodeRequest(payload)
	if !ok {
		return OpResult{DiagnosticRefusal: "achievements: malformed titles request"}
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	table := rt.achievements.table
	changed, refusal := false, ""
	switch op {
	case achievements.RequestWear:
		committed := rt.deps.Update(c, "achievements-wear", func() bool {
			if c.DeletePending {
				return false
			}
			moved, owned := table.Wear(c, id)
			if !owned {
				refusal = "achievements: a title not owned cannot be worn"
			}
			changed = moved
			return moved
		})
		changed = changed && committed
	case achievements.RequestRemove:
		committed := rt.deps.Update(c, "achievements-remove", func() bool {
			if c.DeletePending {
				return false
			}
			changed = achievements.TakeOff(c)
			return changed
		})
		changed = changed && committed
	}
	if changed {
		rt.pushAchievementsRoster(division, c, "")
	}
	return OpResult{Frames: []wire.Frame{rt.achievementsWindowFrame(division, c)}, DiagnosticRefusal: refusal}
}

/*
================
Runtime.pushAchievementsRoster

c's title as a roster change, to every world-ready session of the
division but except's.
================
*/
func (rt *Runtime) pushAchievementsRoster(division string, c *enterworld.Character, except string) {
	if rt.PushShardPeerFrames == nil {
		return
	}
	entry := rt.achievements.table.RosterEntry(c)
	rt.PushShardPeerFrames(division, except, []wire.Frame{{Opcode: achievements.OpRoster,
		Payload: achievements.EncodeRoster(false, []achievements.RosterEntry{entry})}})
}

/*
================
Runtime.AchievementsEntryFrames

What a character entering the world sets going (EntryEventFrames). It
sends nothing itself: its whole roster follows when its scene goes live
(AchievementsSceneRoster). The others learn its title, when it wears one;
it is admitted by now, so a session that becomes ready later finds it in
its own roster. Without the setting nothing happens, so the native entry
is unchanged.

The values a character holds always count: when it
holds the level of a LEVEL goal or the PvP rank of a PVP_RANK goal it has
not finished, has finished every goal of a category but not the
category's own, or lacks the title of a Server First it won, the next tick
judges and gives them all (settleAchievements), with the same pay and
notices as a deed. Only then is a door opened.
================
*/
func (rt *Runtime) AchievementsEntryFrames(division string, c *enterworld.Character) []enterworld.Packet {
	if c == nil || rt.achievements == nil {
		return nil
	}
	table := rt.achievements.table
	var self achievements.RosterEntry
	waiting := false
	rank := rt.achievementsRank(division, c)
	rt.deps.Read(division, func() {
		self = table.RosterEntry(c)
		waiting = table.EntryWaiting(c, rank, rt.achievementsCap()) || rt.achievementFirstsLacking(division, c)
	})
	if waiting {
		rt.queueAchievements(achievementWork{division: division, name: c.Name, entry: true})
	}
	if self.Text != "" && rt.PushShardPeerFrames != nil {
		rt.PushShardPeerFrames(division, c.Name, []wire.Frame{{Opcode: achievements.OpRoster,
			Payload: achievements.EncodeRoster(false, []achievements.RosterEntry{self})}})
	}
	return nil
}

/*
================
Runtime.AchievementsSceneRoster

The game-ready hook's part (ReconcileScene): the whole roster of the
online characters wearing a title, the character himself among them,
built now and sent now under the division's lock, at every scene that
goes live. It goes even when nobody wears a title, so the client knows
the titles are on.
================
*/
func (rt *Runtime) AchievementsSceneRoster(division string, c *enterworld.Character) {
	if c == nil || rt.achievements == nil || rt.PushCharacterFrames == nil {
		return
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	rt.PushCharacterFrames(division, c.Name, []wire.Frame{{Opcode: achievements.OpRoster,
		Payload: achievements.EncodeRoster(true, rt.achievementsRoster(division, c.Name))}})
}

/*
================
Runtime.achievementsRoster

Every online character of the division who wears a title: self first,
then the others by name. Online is admitted with a live population
lease, as the world counts its players. The caller holds the division's
lock.
================
*/
func (rt *Runtime) achievementsRoster(division, self string) []achievements.RosterEntry {
	var names []string
	rt.characterAdmissions.Range(func(_, value any) bool {
		if admission := value.(populationAdmission); admission.division == division && !strings.EqualFold(admission.name, self) {
			names = append(names, admission.name)
		}
		return true
	})
	sort.Strings(names)
	characters := make([]*enterworld.Character, 0, len(names)+1)
	if c := rt.findCharacter(division, self); c != nil {
		characters = append(characters, c)
	}
	for _, name := range names {
		if _, online := rt.EntryPopulationLease(division, name); !online {
			continue
		}
		if c := rt.findCharacter(division, name); c != nil {
			characters = append(characters, c)
		}
	}
	roster := make([]achievements.RosterEntry, 0, len(characters))
	table := rt.achievements.table
	rt.deps.Read(division, func() {
		for _, c := range characters {
			if c.DeletePending {
				continue
			}
			if entry := table.RosterEntry(c); entry.Text != "" {
				roster = append(roster, entry)
			}
		}
	})
	return roster
}
