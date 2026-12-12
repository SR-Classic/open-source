/*
===========================================================================

empire_bounty.go - the bounty on a thief, and the hunter who takes it

Port-only, not native (SRO_SR_CLASSIC_EMPIRE_BOUNTY; the book is
game/empire/bounty.go). When a thief sells stolen trade goods, what the
sale paid out stays below the goods' full price: he and his party get
their share, the town its tax. With the bounties on, the rest is put on
the selling thief's head at that moment, so however a sale is split and
raised, sale and bounty together never pay more than the goods cost the
trader who bought them.

A hunter who kills that thief takes the whole bounty. Only a hunter, in
his suit, against a thief in his: it is the hunters' own reward. A hunter
of the thief's account, party, guild or guild union takes nothing, and
the bounty stays where it is. It is paid after the kill has committed;
when it cannot be paid it is put back.

===========================================================================
*/

package action

import (
	"fmt"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

// empireDoorBounty is the door a collected bounty is paid through.
const empireDoorBounty = "empire-bounty"

// The lines of the bounties.
const (
	empireBountyRaised = "A bounty of %s gold is on your head now. Hunters will come for it."
	empireBountyTaken  = "You collected the bounty of %s gold on %s."
	empireBountyLost   = "%s collected the bounty of %s gold on your head."
)

/*
================
empireBountyClaim

A hunter's kill of a thief, noted inside the kill's door: who may be owed
the thief's bounty once the kill has committed.
================
*/
type empireBountyClaim struct {
	division string
	hunter   *enterworld.Character
	thief    *enterworld.Character
}

/*
================
Runtime.empireBounties

The bounties, and nil while they are off.
================
*/
func (rt *Runtime) empireBounties() *empire.Bounties {
	if rt.empire == nil {
		return nil
	}
	return rt.empire.bounties
}

/*
================
Runtime.empireBountyRaise

A thief's sale has committed: goods worth value at their full price paid
out paid gold in all, to the seller, his party and the town's tax. The
rest goes on the seller's head.
================
*/
func (rt *Runtime) empireBountyRaise(division string, thief *enterworld.Character, value, paid int64) {
	bounties := rt.empireBounties()
	if bounties == nil || thief == nil || value <= paid {
		return
	}
	total, err := bounties.Add(empire.BountyKey(division, thief.ID), empireWantedName(thief), value-paid)
	if err != nil {
		log.WithError(err).WithFields(log.Fields{"thief": thief.Name, "gold": value - paid}).Error("empire: a bounty was not written")
		return
	}
	log.WithFields(log.Fields{"thief": thief.Name, "added": value - paid, "total": total}).Info("empire: a bounty was raised")
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, thief.Name, []wire.Frame{worldBossLine(fmt.Sprintf(empireBountyRaised, empireAmount(total)))})
	}
}

/*
================
Runtime.empireBountyClaimInDoor

Asked inside the door of every job kill: a hunter in his suit killed a
thief in his, and the two are strangers. Then the kill is noted, to be
paid once it has committed. Whether the thief has a bounty at all is
looked up only then.
================
*/
func (rt *Runtime) empireBountyClaimInDoor(division string, killer, victim *enterworld.Character) (empireBountyClaim, bool) {
	if rt.empireBounties() == nil || killer == nil || victim == nil {
		return empireBountyClaim{}, false
	}
	if enterworld.DressedJob(killer) != domain.JobHunter || enterworld.DressedJob(victim) != domain.JobThief {
		return empireBountyClaim{}, false
	}
	if !rt.empireBountyStrangers(division, killer, victim) {
		return empireBountyClaim{}, false
	}
	return empireBountyClaim{division: division, hunter: killer, thief: victim}, true
}

/*
================
Runtime.empireBountyStrangers

The thief shares neither the hunter's account, party, guild nor guild
union: an alt, a party member or a guildmate can never cash a bounty.
The same test Most Wanted makes (mostWantedStrangers), without its
switch.
================
*/
func (rt *Runtime) empireBountyStrangers(division string, hunter, thief *enterworld.Character) bool {
	if hunter.AccountID != "" && hunter.AccountID == thief.AccountID {
		return false
	}
	if party := rt.rewardPartyOf(division, enterworld.ObjectIDForCharacter(hunter)); party != nil {
		thiefGid := enterworld.ObjectIDForCharacter(thief)
		for _, member := range party.Members {
			if member == thiefGid {
				return false
			}
		}
	}
	if hunter.GuildID != nil && thief.GuildID != nil {
		if *hunter.GuildID == *thief.GuildID || rt.Unions != nil && rt.Unions.Allied(division, *hunter.GuildID, *thief.GuildID) {
			return false
		}
	}
	return true
}

/*
================
Runtime.payEmpireBounty

The kill has committed: the thief's bounty is taken off his head and paid
to the hunter through its own door. A bounty that cannot be paid is put
back whole.
================
*/
func (rt *Runtime) payEmpireBounty(claim empireBountyClaim) []RecipientFrames {
	bounties := rt.empireBounties()
	if bounties == nil {
		return nil
	}
	key := empire.BountyKey(claim.division, claim.thief.ID)
	taken, err := bounties.Take(key)
	if err != nil {
		log.WithError(err).WithField("thief", claim.thief.Name).Error("empire: a bounty was not taken, it stays")
		return nil
	}
	if taken.Gold == 0 {
		return nil
	}
	if !rt.empireGold(claim.hunter, empireDoorBounty, taken.Gold) {
		if _, err := bounties.Add(key, empireWantedName(claim.thief), taken.Gold); err != nil {
			log.WithError(err).WithFields(log.Fields{"thief": claim.thief.Name, "gold": taken.Gold}).
				Error("empire: a bounty could be neither paid nor put back")
		}
		return nil
	}
	log.WithFields(log.Fields{"hunter": claim.hunter.Name, "thief": claim.thief.Name, "gold": taken.Gold}).Info("empire: a bounty was collected")
	// A bounty worth hunting earns the hunter an Empire coin.
	if rt.empire.table.Settings.CoinBountyMin <= taken.Gold {
		rt.empireCoinEarn(claim.division, claim.hunter)
	}
	amount := empireAmount(taken.Gold)
	return []RecipientFrames{
		{CharacterID: claim.hunter.ID, Frames: []wire.Frame{
			goldFrame(rt.characterSnapshot(claim.division, claim.hunter)),
			worldBossLine(fmt.Sprintf(empireBountyTaken, amount, claim.thief.Name)),
		}},
		{CharacterID: claim.thief.ID, Frames: []wire.Frame{worldBossLine(fmt.Sprintf(empireBountyLost, claim.hunter.Name, amount))}},
	}
}

/*
================
empireWantedName

The name a thief is wanted under: his job alias, as every other player
sees him in the suit. The wanted list must not give away the character
behind it. A thief without an alias cannot wear the suit; his own name
is the fallback for a damaged record only.
================
*/
func empireWantedName(thief *enterworld.Character) string {
	if thief.Job.Alias != "" {
		return thief.Job.Alias
	}
	return thief.Name
}
