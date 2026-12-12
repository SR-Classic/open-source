/*
===========================================================================

public_rules_unlisted.go - the shard settings the rules page leaves out

publicRules (public_rules.go) lists every player-facing switch. The
settings it leaves out (operator-only switches, data paths, tuning that is
not a rule a player meets) are named here, each with the reason, so the
list itself stays one table; a test keeps every setting in one place or
the other (public_rules_test.go).

===========================================================================
*/
package main

import (
	"opensro.online/server/internal/game/action"
	"opensro.online/server/internal/game/companion"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/social/contributor"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/movement"
	"opensro.online/server/internal/game/world/simulation"
	"opensro.online/server/internal/platform/connjournal"
	"opensro.online/server/internal/platform/economy"
)

// unlistedSettings are the shard settings the rules page leaves out, each
// with the reason; every other setting is a rule (public_rules_test.go).
var unlistedSettings = map[string]string{
	progression.EnvHalloweenEventWindow:          "the dates of the Halloween event rule, not a rule of its own",
	progression.EnvChristmasEventWindow:          "the dates of the Christmas event rule, not a rule of its own",
	progression.EnvChristmasEventMode:            "which Christmas event the Christmas rule describes, not a rule of its own",
	progression.EnvChristmasEventExcludedRegions: "which regions the Christmas event lands no monster in; a placement setting of the Christmas event rule, not a rule of its own",
	progression.EnvSoOkChristmasBoxChance:        "a tuning of the Christmas event rule, not a rule of its own",
	progression.EnvSoOkChristmasGifts:            "a tuning of the Christmas event rule, not a rule of its own",
	action.EnvGMSetSpeed:                         "a GM command, not a rule players meet",
	action.EnvGMItemForge:                        "a GM command, not a rule players meet",
	monster.EnvTrainingDummy:                     "GM-only training targets",
	movement.EnvSealedDeckRegions:                "which arena regions are played on their wall tops; a placement setting of a map, not a rule players meet",
	simulation.EnvBetaUniqueRespawn:              "unique monster spawn timing is not published",
	simulation.EnvJanganCaveRespawn:              "spawn timing is not published",
	monster.EnvSpawnRates:                        "spawn amounts and timing are not published",
	monster.EnvMonsterSwap:                       "which monster stands on a field's spots is shown by the world map's monster list, not as a rule",
	enterworld.EnvFortressTestHP:                 "a test stage's cap on fortress structure hit points; never set where players play",
	progression.EnvClassicExpRate:                "a test stage's or a timed event's EXP factor; every login reads it as a system line while it is raised",
	progression.EnvClassicSpRate:                 "a test stage's or a timed event's SP factor; every login reads it as a system line while it is raised",
	"SRO_MAINTENANCE_MESSAGE":                    "the refusal code during a release window, not a rule players meet",
	contributor.EnvContributorTitles:             "a title over Discord contributors' names, not a rule players meet",
	companion.EnvPetInventoryPages:               "the older shared value the grab pet and transport bag rules fall back to",
	// The tunables a rule's own text shows (game/tunables).
	"SRO_MOST_WANTED_TEST_KILLS":      "shown in the Most Wanted test pacing rule",
	"SRO_MOST_WANTED_TEST_BOUNTY":     "shown in the Most Wanted test pacing rule",
	"SRO_CHAT_ITEM_LINKS_PER_MESSAGE": "the limit of the item-link rule",
	// The movement packets a moving player's viewers get (#3721): a wire
	// detail that changes no rule a player meets.
	"SRO_POSITION_STREAM":             "which movement packets viewers get, not a rule players meet",
	"SRO_MALL_STARTER_SILK":           "the starting silk of the beta silk rule",
	"SRO_JOB_KILL_NOTICES_PER_MINUTE": "shown in the job-kill repeat rule",
	"SRO_JOB_KILL_REPEAT_MINUTES":     "shown in the job-kill repeat rule",
	"SRO_SOX_NOTICE_MIN_DEGREE":       "shown in the seal-drop notice rule",
	action.EnvAnnouncePlusFailMin:     "shown in the failed-reinforcement notice rule",
	// Client presentation values (uiTuning): the Short notices row is a
	// player's own Experimental choice, and the chat wait is the port's.
	"SRO_SHORT_NOTICE_SHOW_MS":           "timing of a player's own Experimental Short notices row",
	"SRO_SHORT_NOTICE_FADE_MS":           "timing of a player's own Experimental Short notices row",
	"SRO_CHAT_ACK_TIMEOUT_MS":            "the client's wait before warning that a chat line may not have arrived",
	"SRO_MOST_WANTED_NOTICES_PER_MINUTE": "a cap on the Most Wanted notices, an operator throttle",
	// The survival arena rule names its checkpoint chests, not their pacing.
	"SRO_SOOK_CHECKPOINT_SECONDS": "operator pacing of the survival arena rule's checkpoint chests",
	"SRO_SOOK_CHEST_CAPACITY":     "operator size of the survival arena rule's checkpoint chests",
	// The Tower of Death rule names the mode, not how often an account may climb.
	"SRO_SR_CLASSIC_TOWER_CLIMBS": "operator count of the Tower of Death rule's climbs per account and day",
	// The trade group: each number is shown in its own rule's text.
	"SRO_TRADE_ROUTE_DONWHANG_PERCENT":         "shown in the trade tiers rule",
	"SRO_TRADE_ROUTE_HOTAN_PERCENT":            "shown in the trade tiers rule",
	"SRO_TRADE_ROUTE_SAMARKAND_PERCENT":        "shown in the trade tiers rule",
	"SRO_TRADE_ROUTE_CONSTANTINOPLE_PERCENT":   "shown in the trade tiers rule",
	"SRO_TRADE_FIVE_STAR_THIEF_PERCENT":        "shown in the trade tiers rule",
	"SRO_TRADE_FIVE_STAR_HUNTER_PERCENT":       "shown in the trade tiers rule",
	"SRO_TRADE_FIVE_STAR_BOUNTY_PERCENT":       "shown in the trade tiers rule",
	"SRO_TRADE_FIVE_STAR_BOUNTY_FLOOR_PERCENT": "shown in the trade tiers rule",
	"SRO_THIEF_PARTY_PERCENT_EACH":             "shown in the thief party bonus rule",
	"SRO_THIEF_PARTY_PERCENT_CAP":              "shown in the thief party bonus rule",
	"SRO_TRADE_JOB_TRADER_PERCENT_PER_HUNTER":  "shown in the trade job bonus rule",
	"SRO_TRADE_JOB_TRADER_PERCENT_CAP":         "shown in the trade job bonus rule",
	"SRO_TRADE_JOB_HUNTER_PERCENT_PER_TRADER":  "shown in the trade job bonus rule",
	"SRO_TRADE_JOB_HUNTER_PERCENT_CAP":         "shown in the trade job bonus rule",
	// Deployment plumbing: how the shard's transport is served, not a
	// rule players meet (their client is offered the same world either
	// way).
	"SRO_WEBTRANSPORT_PUBLIC": "operator transport serving switch, not a gameplay rule",
	// Build-time inputs (#1745): the variant build's import tools read
	// them when the server data is built; the GameWorld reads neither,
	// so there is no running rule for the page to state.
	"SRO_CAP110_ITEMS":  "degree-11 equipment build input, consumed when the server data is built",
	"SRO_HONOR_GOODS":   "honor store goods build input, consumed when the server data is built",
	"SRO_CAP110_SKILLS": "degree-11 skill build input, consumed when the server data is built",
	// Cosmetic item rows the variant build imports; the GameWorld reads no
	// such switch, the items simply exist in the built data.
	"SRO_MALL_AVATARS": "mall avatar build input, consumed when the server data is built",
	// The Styria Clash arena map (#3272 slice 1): the variant build merges
	// its ground; nothing links to it and the GameWorld reads no switch
	// until the Battle Arena engine (#3648) makes it a rule.
	"SRO_REFERRALS":    "the website's referral page shows its own numbers from the referral route",
	"SRO_STYRIA_CLASH": "Styria Clash arena map build input; players cannot reach it until #3648",
	"SRO_AI_CARAVANS":  "the AI caravans are not seen by players or paid yet; they become a rule with the escort and parley rewards (#3704)",
	"SRO_CONSIGNMENT":  "the market pages state their own fee, duration and listing cap",
	// Staff telemetry (#1639): name-free kill and EXP rates for the
	// staff console; players never meet it.
	action.EnvKillStats: "staff kill and EXP rate telemetry, not a rule players meet",
	// Staff telemetry (#1691): name-free seal counts by degree and tier
	// for the staff console; players never meet it.
	economy.EnvSealCensus:            "staff seal census telemetry, not a rule players meet",
	connjournal.EnvConnectionJournal: "the staff connection census, not a rule players meet",
	// Staff telemetry (#2538): the Sun counting cycle measures supply
	// before any Sun knob; players never meet it.
	action.EnvSunDropCount: "staff Sun drop counting for one measurement cycle, not a rule players meet",
}
