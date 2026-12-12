/*
===========================================================================

wiring_owncontent.go - the shard's own content rules on the gameplay plane

Port-only, not native. wiring_gameplay.go is at the source-size limit, so
the item runtime's own-content hooks live here: the own drop tables
(SRO_CUSTOM_DROPS, item/customdrops), the death that drops no item
(SRO_NO_DEATH_ITEM_DROP, action/nodeathdrop.go), the free-for-all zones
(SRO_PVP_ZONES, world/pvpzone), the progressive cap stage
(SRO_PROGRESSIVE_CAP, world/capstage), the Survival Arena's own chest
tables (SRO_ARENA_CHEST_TABLES, item/arenachest) and the shard's own
in-game menu (SRO_SR_CLASSIC_MENU, game/classicmenu) and the Survival
Arena that no scroll leads out of (SRO_SOOK_ARENA_NO_SCROLLS,
action/sookarena_noescape.go) and the lobby that starts the team modes
(SRO_SR_CLASSIC_BATTLEGROUND, action/battleground.go) and the testers'
merchant (SRO_BETA_SHOP, simulation/npc_betashop.go) and the Tower of
Death (SRO_SR_CLASSIC_TOWER, game/tower) and the arena regions whose
sealed object decks are stands (SRO_SEALED_DECK_REGIONS,
movement/sealeddeck.go) and the skill balance (SRO_SR_CLASSIC_SKILL_BALANCE,
game/skillbalance; the skill loader applies it, this file only says so)
and the achievements and titles (SRO_SR_CLASSIC_ACHIEVEMENTS,
game/achievements; wiring_achievements.go hands them the level rises and
builds their points board).
Unset, none changes anything.

===========================================================================
*/
package main

import (
	"fmt"

	log "github.com/sirupsen/logrus"

	"opensro.online/server/internal/game/achievements"
	"opensro.online/server/internal/game/action"
	"opensro.online/server/internal/game/auraking"
	"opensro.online/server/internal/game/autoalchemy"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/ingamemacro"
	"opensro.online/server/internal/game/item/arenachest"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/pvprank"
	"opensro.online/server/internal/game/skillbalance"
	"opensro.online/server/internal/game/social/match"
	"opensro.online/server/internal/game/social/party"
	"opensro.online/server/internal/game/tower"
	"opensro.online/server/internal/game/world/capstage"
	"opensro.online/server/internal/game/world/movement"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
	"opensro.online/server/internal/game/worldboss"
)

/*
================
wireZoneRuns

The seams of a zone's team run (port-only, not native: action/pvpzonerun.go):
a member of a run keeps his party and registers no matching entry, and a
run does not start while a member holds one. Without zones the hooks hold
nobody.
================
*/
func wireZoneRuns(items *action.Runtime, parties *party.Runtime, matches *match.Runtime, lanes warInvitationLanes) {
	guilds, mentors := lanes.guilds, lanes.mentors
	parties.UseMembershipLock(items.PvpZoneRunHoldsParty)
	matches.PartyListingLock = items.PvpZoneRunHoldsParty
	items.PartyMatchListed = matches.HasPartyListing
	// Team Deathmatch (port-only, not native: action/teammatch.go): the
	// party a player holds is left before the teleport, and inside only
	// players of one team form a party. Outside a match nobody is held.
	items.PartyDismiss = parties.Dismiss
	parties.UsePairLock(items.TeamMatchSplitsParty)
	// Nobody inside a match is pestered: to the guild and the academy
	// lane a player there counts as one who already holds a proposal, so
	// no invitation is sent to him, and to the union and the guild-war
	// lane too. The lanes refuse as they do natively for a busy target.
	guilds.PeerPending = withTeamMatchQuiet(guilds.PeerPending, items)
	mentors.PeerPending = withTeamMatchQuiet(mentors.PeerPending, items)
	lanes.unions.PeerPending = withTeamMatchQuiet(lanes.unions.PeerPending, items)
	lanes.wars.PeerPending = withTeamMatchQuiet(lanes.wars.PeerPending, items)
}

/*
================
withTeamMatchQuiet

A lane's "the target already holds a proposal" question, extended by the
players inside a Team Deathmatch.
================
*/
func withTeamMatchQuiet(pending func(divisionID, name string) bool, items *action.Runtime) func(divisionID, name string) bool {
	return func(divisionID, name string) bool {
		return items.TeamMatchQuiet(divisionID, name) || pending != nil && pending(divisionID, name)
	}
}

/*
================
wireOwnContent

Off never reads the own tables. A malformed setting or table is an error,
so a typo never ships the other rule silently.
================
*/
func wireOwnContent(items *action.Runtime, textdataDir, authorityDir string) error {
	if err := items.ConfigureCustomDrops(textdataDir); err != nil {
		return fmt.Errorf("own drop tables: %w", err)
	}
	noDeathItemDrop, err := action.NoDeathItemDropFromEnv()
	if err != nil {
		return err
	}
	items.NoDeathItemDrop = noDeathItemDrop
	if noDeathItemDrop {
		log.Infof("death: no death drops an item (%s on, port-only)", action.EnvNoDeathItemDrop)
	}
	if err := simulation.CheckCustomNpcHeadings(textdataDir); err != nil {
		return fmt.Errorf("own NPC facing table: %w", err)
	}
	if err := items.ConfigurePvpZones(textdataDir); err != nil {
		return fmt.Errorf("zone table: %w", err)
	}
	if items.PvpZones != nil {
		log.Infof("pvp zones: the shard's zone table is in force (%s on, port-only)", pvpzone.EnvPvpZones)
	}
	stage, err := loadCapStage(textdataDir)
	if err != nil {
		return err
	}
	items.CapStage = stage
	if err := items.ConfigureArenaChest(textdataDir); err != nil {
		return fmt.Errorf("arena chest tables: %w", err)
	}
	if items.ArenaChest != nil {
		log.Infof("survival arena: the chest is rolled from the shard's own tables (%s on, port-only)", arenachest.EnvArenaChestTables)
	}
	noArenaScrolls, err := action.SookArenaNoScrollsFromEnv()
	if err != nil {
		return err
	}
	items.SookArenaNoScrolls = noArenaScrolls
	if noArenaScrolls {
		log.Infof("survival arena: no scroll leads out of a run (%s on, port-only)", action.EnvSookArenaNoScrolls)
	}
	if err := items.ConfigureClassicMenu(textdataDir); err != nil {
		return fmt.Errorf("menu tables: %w", err)
	}
	if items.ClassicMenu != nil {
		log.Infof("classic menu: the shard's own menu is served (%s on, port-only)", classicmenu.EnvClassicMenu)
	}
	if err := items.ConfigureBattleground(); err != nil {
		return fmt.Errorf("battleground lobby: %w", err)
	}
	if err := items.ConfigureBattlegroundChests(textdataDir); err != nil {
		return fmt.Errorf("battleground chests: %w", err)
	}
	if items.BattlegroundOn {
		log.Infof("battleground: the lobby starts its team modes; Capture the Flag's daily clock is off (%s on, port-only)", action.EnvBattleground)
	}
	// The tower keeps its records in its own directory inside the shard's
	// authority directory (action/tower_records.go).
	if err := items.ConfigureTower(textdataDir, authorityDir); err != nil {
		return fmt.Errorf("tower: %w", err)
	}
	if items.TowerOpen() {
		log.Infof("tower: the Tower of Death is open (%s on, port-only)", tower.EnvTower)
	}
	// The world bosses keep who was paid in their own directory there too
	// (action/worldboss.go).
	if err := items.ConfigureWorldBoss(textdataDir, authorityDir); err != nil {
		return fmt.Errorf("world bosses: %w", err)
	}
	if items.WorldBossOn() {
		log.Infof("worldboss: the daily and the weekly boss run (%s on, port-only)", worldboss.EnvWorldBoss)
	}
	// The closed entrances are checked against the walk-in zones
	// ConfigurePortals loaded (action/closedentrance.go).
	if err := items.ConfigureClosedEntrances(textdataDir); err != nil {
		return fmt.Errorf("closed entrances: %w", err)
	}
	if count := items.ClosedEntranceCount(); count > 0 {
		log.Infof("closed entrances: %d walk-in entrance(s) closed (%s on, port-only)", count, action.EnvClosedEntrances)
	}
	if err := items.ConfigureIngameMacro(textdataDir); err != nil {
		return fmt.Errorf("ingame macro: %w", err)
	}
	if items.IngameMacroOn() {
		log.Infof("ingamemacro: the shard's menu offers the Ingame Macro (%s on, port-only)", ingamemacro.EnvIngameMacro)
		if count := items.IngameMacroSkillCount(); count > 0 {
			log.Infof("ingamemacro: %s sorts %d skill(s) onto the macro's lists", ingamemacro.SkillTableFile, count)
		} else {
			log.Infof("ingamemacro: no %s; the client sorts the skills by its own rule", ingamemacro.SkillTableFile)
		}
	}
	if err := items.ConfigureAutoAlchemy(); err != nil {
		return fmt.Errorf("auto alchemy: %w", err)
	}
	if items.AutoAlchemyOn() {
		log.Infof("autoalchemy: an Auto Alchemy Scroll lets the server fuse a player's list (%s on, port-only)", autoalchemy.Env)
	}
	if err := items.ConfigureAuraKing(textdataDir); err != nil {
		return fmt.Errorf("auraking: %w", err)
	}
	if items.AuraKingOn() {
		log.Infof("auraking: clients may show the target marker and watch %d skill(s) and status(es) of %s and %s (%s on, port-only)",
			items.AuraKingSkillCount(), auraking.TableFile, auraking.StatusTableFile, auraking.Env)
	}
	// The PvP rank keeps its XP in its own directory inside the authority
	// directory (action/pvprank.go).
	if err := items.ConfigurePvpRank(textdataDir, authorityDir); err != nil {
		return fmt.Errorf("pvp rank: %w", err)
	}
	// The Empire keeps its book of caravans in its own directory there
	// (action/empire.go).
	if err := items.ConfigureEmpire(textdataDir, authorityDir); err != nil {
		return fmt.Errorf("empire: %w", err)
	}
	if items.EmpireOn() {
		log.Infof("empire: trader caravans can be hired at the towns' boards (%s on, port-only)", empire.Env)
	}
	if items.PvpRankOn() {
		log.Infof("pvprank: player kills pay PvP XP (%s on, port-only)", pvprank.Env)
	}
	// The achievements check their goals' monsters and items against the
	// shard's own, so they load after the monsters, and leave out the goals
	// of the systems above that are off, so they load after those too. The
	// Server Firsts are kept in their own directory inside the authority
	// directory (action/achievements.go).
	if err := items.ConfigureAchievements(textdataDir, authorityDir); err != nil {
		return fmt.Errorf("achievements: %w", err)
	}
	if table := items.AchievementsTable(); table != nil {
		log.Infof("achievements: %d active goals (%d with a Server First) and %d titles of %s and %s, %d staff accounts in %s (%s on, port-only)",
			len(table.Goals), len(table.Firsts), len(table.Titles), achievements.GoalTableFile, achievements.TitleTableFile,
			len(table.Staff), achievements.StaffTableFile, achievements.Env)
	}
	// The skill loader reads the balance itself (enterworld/skillbalance.go)
	// and fails its load on a bad table; a mistyped setting stops the start here.
	skillBalance, err := skillbalance.EnabledFromEnv()
	if err != nil {
		return err
	}
	if skillBalance {
		log.Infof("skillbalance: skills carry the effects of %s (%s on, port-only)", skillbalance.TableFile, skillbalance.Env)
	}
	betaShop, err := simulation.BetaShopFromEnv()
	if err != nil {
		return err
	}
	if betaShop {
		log.Infof("beta shop: the testers' merchant stands in the world (%s on, port-only)", simulation.EnvBetaShop)
	}
	return nil
}

/*
================
loadCapStage

The progressive cap stage the setting names. Off never reads the table. A
stage narrows the native game, so it is refused together with the
expansion cap: one shard has one cap.
================
*/
func loadCapStage(textdataDir string) (capstage.Stage, error) {
	stage, err := capstage.FromEnv(textdataDir, enterworld.ReadTextdataFile)
	if err != nil || !stage.Active() {
		return capstage.Stage{}, err
	}
	expansion, err := progression.LevelCapFromEnv()
	if err != nil {
		return capstage.Stage{}, err
	}
	if expansion != progression.LevelCap {
		return capstage.Stage{}, fmt.Errorf("%s and %s=%d are both set: a shard has one level cap",
			capstage.EnvProgressiveCap, progression.EnvLevelCap, expansion)
	}
	log.Infof("progression: cap stage %d is in force (%s, port-only)", stage.Level, capstage.EnvProgressiveCap)
	return stage, nil
}

/*
================
wireSealedDeckRegions

The arena regions whose sealed object decks are stands (port-only, not
native: movement/sealeddeck.go). Unset names none and the enter-world
rescue is unchanged. A malformed list stops the boot.
================
*/
func wireSealedDeckRegions(water *movement.WaterValidator) error {
	regions, err := movement.SealedDeckRegionsFromEnv()
	if err != nil {
		return err
	}
	water.SetSealedDeckRegions(regions)
	if len(regions) > 0 {
		log.Infof("movement: sealed object decks are stands in %d region(s) (%s, port-only)", len(regions), movement.EnvSealedDeckRegions)
	}
	return nil
}
