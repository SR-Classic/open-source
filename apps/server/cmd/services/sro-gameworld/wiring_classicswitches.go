/*
===========================================================================

wiring_classicswitches.go - SR:Classic's small shard switches on the
gameplay plane

Port-only, not native. The switches that need nothing but a value handed
to their owners, such as the flat EXP and SP factors
(progression/classicrates.go), the inventory's stack and sort buttons
(action/inventorysort.go) and the closed Academy (social/mentor/open.go).
Each is off unless its setting says otherwise, and off is the native
game.

===========================================================================
*/
package main

import (
	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/action"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/quest"
	"opensro.online/server/internal/game/resetscroll"
	"opensro.online/server/internal/game/social/chat"
	"opensro.online/server/internal/game/world/fortress"
)

/*
================
gameplayPlane.wireClassicSwitches

Reads the settings and hands them on. A malformed value stops the boot.
The stack and sort switch is read from the setting itself, not from the
world-entry dependencies, so the handler does not depend on the order in
which the planes are wired.
================
*/
func (game *gameplayPlane) wireClassicSwitches(quests *quest.Runtime) error {
	rates, err := progression.ClassicRatesFromEnv()
	if err != nil {
		return err
	}
	if rates.Raised() {
		log.Infof("progression: flat rates ON: monster kills and quest rewards pay EXP x%d (%s) and SP x%d (%s); every login reads %q", rates.Exp, progression.EnvClassicExpRate, rates.SkillExp, progression.EnvClassicSpRate, rates.Notice())
		game.items.ClassicRates = rates
		quests.ScaleReward = rates.Scale
	}
	game.items.GateReverseReturn = action.GateReverseReturnFromEnv()
	if game.items.GateReverseReturn {
		log.Infof("reverse return: teleport gates list the scroll's destinations for a scroll holder (%s on, port-only)", action.EnvGateReverseReturn)
	}
	if err := fortress.CheckSwitches(); err != nil {
		return err
	}
	for _, row := range fortress.Switches() {
		if on := fortress.Served(row.CodeName); on != row.Default {
			log.Infof("fortress war: %s served=%t (%s, port-only)", row.CodeName, on, row.Env)
		}
	}
	game.items.FortressClassic = action.FortressClassicRulesFromEnv()
	if rules := game.items.FortressClassic; rules != (action.FortressClassicRules{}) {
		log.Infof("fortress war: own rules on (port-only): %+v", rules)
	}
	game.items.TeleportEndsSkillBuffs = action.TeleportEndsSkillBuffsFromEnv()
	if game.items.TeleportEndsSkillBuffs {
		log.Infof("buffs: a teleport ends the buffs of the skill books (%s on, port-only)", action.EnvTeleportEndsSkillBuffs)
	}
	game.items.FixKnockdown = action.FixKnockdownFromEnv()
	if game.items.FixKnockdown {
		log.Infof("combat: a knocked-down player is free once its get-up has played (%s on, port-only)", action.EnvFixKnockdown)
	}
	game.items.ResetScrolls = resetscroll.FromEnv()
	if game.items.ResetScrolls {
		log.Infof("reset scrolls: the stat and the skill reset scroll can be used (%s on, port-only)", resetscroll.Env)
	}
	game.items.JobPenaltyRemover = action.JobPenaltyRemoverFromEnv()
	if game.items.JobPenaltyRemover {
		log.Infof("jobs: the Job Penalty Remover ends the wait for a new job (%s on, port-only)", action.EnvJobPenaltyRemover)
	}
	game.items.KillFeed = action.KillFeedFromEnv()
	if game.items.KillFeed {
		log.Infof("battleground: team matches tell their kills, flags and points to the players inside (%s on, port-only)", action.EnvKillFeed)
	}
	game.items.StunLocksWeapon = action.StunLocksWeaponFromEnv()
	if game.items.StunLocksWeapon {
		log.Infof("equipment: no weapon or shield change while stunned, asleep, frozen or petrified (%s on, port-only)", action.EnvStunLocksWeapon)
	}
	game.items.DotCharges = action.DotChargesFromEnv()
	if game.items.DotCharges {
		game.deps.ClientComforts.DotCharges = action.DotCharges
		log.Infof("curses: one caster holds each linked Warlock curse on %d targets (%s on, port-only)", action.DotCharges, action.EnvDotCharges)
	}
	game.items.TownDress = action.TownDressFromEnv()
	if game.items.TownDress {
		log.Infof("equipment: cape and job suit go on and come off only in a town (%s on, port-only)", action.EnvTownDress)
	}
	game.items.PetItemKeepsPet = action.PetItemKeepsPetFromEnv()
	if game.items.PetItemKeepsPet {
		log.Infof("pets: a pet's item only summons, it does not dismiss a pet that is out (%s on, port-only)", action.EnvPetItemKeepsPet)
	}
	comforts, err := enterworld.ClientComfortsFromEnv()
	if err != nil {
		return err
	}
	game.items.InventorySort = comforts.InventorySort
	if game.items.InventorySort {
		log.Infof("inventory: the stack and sort buttons are ON (%s, port-only)", enterworld.EnvInventorySort)
	}
	game.mentorInvites.OpeningClosed = comforts.AcademyClosed
	if comforts.AcademyClosed {
		log.Infof("academy: no Academy can be opened (%s on, port-only)", enterworld.EnvAcademyClosed)
	}
	return nil
}

/*
================
gameplayPlane.wireNearbyChat

The chat owner's switch for the native reach of ordinary chat
(chat/nearbychat.go). Called once the chat owner exists, which is after
wireClassicSwitches.
================
*/
func (game *gameplayPlane) wireNearbyChat() {
	game.chat.NearbyChat = chat.NearbyChatFromEnv()
	if game.chat.NearbyChat {
		log.Infof("chat: ordinary chat keeps its native reach, the speaker's surroundings (%s on)", chat.EnvNearbyChat)
	}
}
