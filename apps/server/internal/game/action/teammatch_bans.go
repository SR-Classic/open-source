/*
===========================================================================

teammatch_bans.go - what a Team Deathmatch forbids: the doors' questions

Port-only, not native (teammatch.go has the rules). The match
itself lives in teammatch.go; this file holds the questions the other
lanes ask about a player inside one: whether he is inside at all, whether
two players are opponents, and what he may not do there (the free-battle
cape, a vehicle, a party across the teams, a request to or from another
player), and what a new entry of a character inside one does. Outside a
match every answer is "allowed".

===========================================================================
*/

package action

import (
	"strings"

	log "github.com/sirupsen/logrus"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
Runtime.teamMatchBarsCape

Whether the inventory move would put a free-battle cape on a player
inside a deathmatch. The cape has the job suit's socket; its class is
item type 3/1/7/5 (playerRelationEquipment reads the worn one the same
way).
================
*/
func (rt *Runtime) teamMatchBarsCape(division string, c *enterworld.Character, request wire.ItemMoveRequest) bool {
	if request.DestSlot != jobSuitSlot || !rt.teamMatchHolds(division, c) {
		return false
	}
	row, held := inventoryRowAt(c, request.SourceSlot)
	if !held {
		return false
	}
	ref, known := rt.deps.ItemReferences().ItemRefByCodename(row.Codename)
	return known && ref != nil && ref.TypeIDs[0] == 3 && ref.TypeIDs[1] == 1 && ref.TypeIDs[2] == 7 && ref.TypeIDs[3] == 5
}

/*
================
Runtime.teamMatchOpponents

Whether a and b are opponents inside a running deathmatch: legal
targets for each other, so a hit makes neither an aggressor
(registerPlayerAttack).
================
*/
func (rt *Runtime) teamMatchOpponents(division string, a, b *enterworld.Character) bool {
	return rt.teamMatchHolds(division, a) && rt.teamMatchHolds(division, b) && rt.flagWarHostile(division, a, b)
}

/*
================
Runtime.lobbyMatchHolds

Whether c stands inside a match the lobby started (SRO_SR_CLASSIC_BATTLEGROUND):
Capture the Flag, the flag run, Team Deathmatch, Conquest or Tag Team, all
of which are matches of the shared arena book. With the lobby off there is
no such match: the game's own clock-started flag war is not one.
================
*/
func (rt *Runtime) lobbyMatchHolds(division string, c *enterworld.Character) bool {
	if !rt.BattlegroundOn || c == nil {
		return false
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	p := match.participants[c.ID]
	return p != nil && p.entered
}

/*
================
Runtime.teamMatchHolds

Whether c is a player inside a running Team Deathmatch.
================
*/
func (rt *Runtime) teamMatchHolds(division string, c *enterworld.Character) bool {
	if c == nil {
		return false
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	p := match.participants[c.ID]
	return match.tdm != nil && p != nil && p.entered
}

/*
================
Runtime.TeamMatchQuiet

Whether the named character is a player inside a running Team
Deathmatch: the question the request lanes ask (exchange, friend, guild
and academy invitations), so nobody inside is asked anything and nobody
inside asks. Outside a match nobody is held.
================
*/
func (rt *Runtime) TeamMatchQuiet(division, name string) bool {
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	if match.tdm == nil {
		return false
	}
	for _, p := range match.participants {
		if p.entered && strings.EqualFold(p.registrant.Name, name) {
			return true
		}
	}
	return false
}

/*
================
Runtime.teamMatchBarsVehicle

Whether c may not summon a riding horse or another vehicle now: inside a
Team Deathmatch nobody rides.
================
*/
func (rt *Runtime) teamMatchBarsVehicle(division string, c *enterworld.Character) bool {
	return rt.teamMatchHolds(division, c)
}

/*
================
Runtime.teamMatchPackGrabPet

Puts a player's grab pet away before he is taken into a match (a pet is no
offence to refuse a sign-up for, it is simply
not taken along). It is the summoner's own "put away" without its
distance test: the pet's record stays with its item and the player calls
it again after the match. Other companions are left alone. Called with
no lane held.
================
*/
func (rt *Runtime) teamMatchPackGrabPet(division, name string) {
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, name)
	if c == nil {
		return
	}
	nowMs := rt.Now().UnixMilli()
	var owner, public []wire.Frame
	rt.deps.Update(c, "team-match-pack-grab-pet", func() bool {
		packed := false
		for index := range c.MissionInventory {
			pet := c.MissionInventory[index].Summon
			if pet == nil || !pet.Summoned {
				continue
			}
			ref, valid := rt.cosReference(pet)
			if !valid || ref.TidWord>>11 != domain.PickupPetBand {
				continue
			}
			pet.RefreshRentalTimes(nowMs / 1000)
			pet.Summoned = false
			pet.StateFlags &^= cosStateSummoned
			despawn := wire.Frame{Opcode: wire.OpObjectDespawn, Payload: wire.ObjectDespawn{Gid: pet.GID}.Encode()}
			owner = append(owner, rt.retireCosRuntime(division, c, pet.GID)...)
			owner = append(owner, cosRemovalNotice(pet.GID), despawn)
			owner = append(owner, companionItemStateFrames(c, pet)...)
			public = append(public, despawn)
			packed = true
		}
		return packed
	})
	if len(owner) != 0 && rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, name, owner)
	}
	if len(public) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, name, public)
	}
}

/*
================
Runtime.teamMatchBarsRevive

Whether c is a player of a team match whose mode lets no team mate
resurrect the dead (classicmenu.Mode.MateRevive).
================
*/
func (rt *Runtime) teamMatchBarsRevive(division string, c *enterworld.Character) bool {
	if c == nil {
		return false
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	p := match.participants[c.ID]
	return match.tdm != nil && p != nil && p.entered && !match.tdm.mode.MateRevive
}

/*
================
Runtime.teamMatchBarsRebirth

Whether c may not revive himself now: he plays in a running team match,
and this revive is not the match's own. A match brings its dead back
itself, after its mode's wait or between its rounds (teamMatchRevive
marks those); the player's own revive button does nothing inside, so
nobody is back in the fight at once.
================
*/
func (rt *Runtime) teamMatchBarsRebirth(division string, c *enterworld.Character) bool {
	if c == nil {
		return false
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	book := match.tdm
	if p := match.participants[c.ID]; book == nil || p == nil || !p.entered || match.closeMs != 0 {
		return false
	}
	return !book.reviving[c.Name]
}

/*
================
Runtime.teamMatchWorld

Whether c stands in the world layer of a running team match, whether or
not the match still counts him as a player.
================
*/
func (rt *Runtime) teamMatchWorld(division string, c *enterworld.Character) bool {
	if c == nil {
		return false
	}
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	defer match.mu.Unlock()
	return match.tdm != nil && instance.ID(domain.CharacterWorldInstance(c)) == match.lease.ID
}

/*
================
Runtime.teamMatchLoginHomeLocked

The world-entry half of a team match's rule on connections, under the
division lock and before the entry is built (AdmitCharacterSession). A
session that already holds the character is resuming its socket: its
player never left and nothing happens. Any other entry is a new one, a
reloaded page or a login from elsewhere: the character leaves the match
for the point he entered from, alive. While the page before the reload
still holds him he is moved out as a player who walks out is; a
character nobody holds only has his record put right, and the entry
presents it.
================
*/
func (rt *Runtime) teamMatchLoginHomeLocked(division, name string, session uint64) {
	c := rt.findCharacter(division, name)
	if c == nil || c.DeletePending || !rt.teamMatchWorld(division, c) {
		return
	}
	key := simulation.WorldKey(division, name)
	if owner, admitted := rt.characterAdmissions.Load(key); admitted {
		if owner.(populationAdmission).session == session {
			return
		}
		if status := rt.returnCharacterFromInstance(division, c, rt.handlerDoors()); status != instance.Success {
			log.WithField("character", name).WithField("status", status).Warn("team match: a reloaded player could not be taken out of the match")
			return
		}
	} else {
		rt.deps.Update(c, "team-match-login-home", func() bool {
			if c.World == nil || c.World.InstanceReturn == nil {
				return false
			}
			anchor := *c.World.InstanceReturn
			state := simulation.SeedWorldState(c)
			state.Spawn = simulation.Spawn{RegionID: anchor.RegionID, X: float64(anchor.X), Y: float64(anchor.Y), Z: float64(anchor.Z), Angle: anchor.Angle}
			state.MoveSegment = nil
			writeBackWorld(c, state)
			world := instance.ID(anchor.PackedInstance)
			if world == 0 {
				world = instance.ID(domain.DefaultWorldInstance)
			}
			setCharacterWorld(c, world)
			c.World.InstanceReturn = nil
			rt.stampEventTeam(division, c)
			return true
		})
		// Admission must seed from the restored point, not the arena's pose.
		rt.Worlds.Forget(key)
	}
	rt.deps.Update(c, "team-match-login-alive", func() bool {
		if enterworld.CharacterAlive(c) {
			return false
		}
		hp, mp, _, _ := rt.playerKeeperVitals(division, c)
		c.CurrentHP, c.CurrentMP = &hp, &mp
		// As the native town teleport clears them.
		c.LastExpLoss, c.DeathKind = 0, 0
		return true
	})
}

/*
================
Runtime.TeamMatchSplitsParty

The party lane's pair lock: whether a and b may not come into one party
now. Inside a Team Deathmatch only players of one team may, and a player
inside takes nobody from outside; the one who asked reads why. Outside a
match nobody is held.
================
*/
func (rt *Runtime) TeamMatchSplitsParty(division, a, b string) bool {
	match := rt.flagWarMatchFor(division)
	if match == nil {
		return false
	}
	match.mu.Lock()
	split := false
	if match.tdm != nil {
		teamOf := func(name string) int {
			for _, p := range match.participants {
				if p.entered && p.registrant.Name == name {
					return p.team
				}
			}
			return -1
		}
		teamA, teamB := teamOf(a), teamOf(b)
		split = (teamA >= 0 || teamB >= 0) && teamA != teamB
	}
	match.mu.Unlock()
	if split {
		rt.teamMatchTell(division, a, teamMatchPartyLine)
	}
	return split
}
