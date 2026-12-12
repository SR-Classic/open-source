/*
===========================================================================

shardsettings.go - the shard settings and their deployment defaults

One table owns every shard-wide setting a deployment chooses: its
environment variable, the GameWorld job's Nomad variable and the value a
deployment uses when the operator names none. sro-nomad builds the job's
variables from it, and sro-catalogue resolves the settings it publishes
from it, so the site describes the shard a default deploy runs. The
GameWorld itself never reads this table: its own unset value stays native.

The job file repeats each default in its variable block (for a manual
"nomad job run"); a test pins the two equal.

Port-only beta rules (SRO_BETA_*) default native here (#606): off, rate 1,
no bands. A deployment names its own beta values in its environment; ours
are config/shard-settings.json, which the release passes to sro-nomad.

===========================================================================
*/
package shardsettings

import "strings"

/*
================
Source

Who fills a setting's job variable.
================
*/
type Source int

const (
	// FromTable: sro-nomad passes the operator's value, else Default.
	FromTable Source = iota
	// Built: sro-nomad computes the value itself (a state file or a parsed
	// list); the table still holds the default the job file and the
	// catalogue use.
	Built
)

/*
================
ValueValidation

The gameplay-owned parser the deployer applies to an effective job value.
These beta controls are port-only, not native. Validation never chooses a
default or changes the setting's value.
================
*/
type ValueValidation int

const (
	ValueUnchecked ValueValidation = iota
	ValueSwitch
	ValueBetaGrowth
	ValueBetaDropMix
	ValueBetaSilk
	// ValueBetaGrowthBands is progression.ParseGrowthBands's band list.
	ValueBetaGrowthBands
)

/*
================
Setting

One shard setting. Catalogue marks the settings sro-catalogue reads (what
the site publishes depends on them); the rest are server only.
================
*/
type Setting struct {
	Env        string
	NomadVar   string
	Default    string
	Catalogue  bool
	Source     Source
	Validation ValueValidation
}

// Settings is the table, in the job file's order.
var Settings = []Setting{
	{Env: "SRO_SOOK_SURVIVAL_ARENA", NomadVar: "sook_survival_arena", Default: "off"},
	// The arena's tunables, bounded by the game/tunables registry: the
	// seconds between checkpoint chests (30..300) and a chest's capacity
	// (1..200).
	{Env: "SRO_SOOK_CHECKPOINT_SECONDS", NomadVar: "sook_checkpoint_seconds", Default: "300"},
	{Env: "SRO_SOOK_CHEST_CAPACITY", NomadVar: "sook_chest_capacity", Default: "200"},
	// The catalogue publishes the expansion's derived pet-gear drops
	// while it runs (items.json's petGear rows, droptables.json's
	// petGear rule), so it is a catalogue setting (#2542).
	{Env: "SRO_ATTACK_PET_EXPANSION", NomadVar: "attack_pet_expansion", Default: "off", Catalogue: true},
	{Env: "SRO_BETA_STARTER_KIT", NomadVar: "beta_starter_kit", Default: "off", Validation: ValueSwitch},
	{Env: "SRO_BETA_PLAYER_MAP", NomadVar: "beta_player_map", Default: "off", Validation: ValueSwitch},
	// Port-only, not native: several characters of one account in the
	// world at once, one per tab (the closed beta).
	// "off" is native: one world seat per account (#3137).
	{Env: "SRO_BETA_MULTI_CHARACTER", NomadVar: "beta_multi_character", Default: "off", Validation: ValueSwitch},
	{Env: "SRO_BETA_MASTERY", NomadVar: "beta_mastery", Default: "off", Catalogue: true, Source: Built,
		Validation: ValueSwitch},
	// Port-only, not native: the 110 cap. The default is
	// the native 90 (the non-native rule: the off value is native); the
	// cap-110 expansion names 110 when it ships (#1751).
	{Env: "SRO_LEVEL_CAP", NomadVar: "level_cap", Default: "90", Catalogue: true},
	// Port-only, not native: database-authored Alexandria field population.
	{Env: "SRO_CAP110_MONSTERS", NomadVar: "cap110_monsters", Default: "off", Catalogue: true},
	// Port-only, not native: the level-100 slice of that population,
	// admitted for hunting separately (#1741); switches on with the
	// cap-110 catalogue (#1607).
	{Env: "SRO_CAP110_LEVEL100", NomadVar: "cap110_level100", Default: "off", Catalogue: true},
	// Port-only, not native: degree-10/11 equipment set bonuses (#1747);
	// the v1.150 client ships no set rows, so off is the native state.
	// Server only: the catalogue publishes the set items themselves and
	// no set-bonus table, so nothing it publishes changes (#2542).
	{Env: "SRO_CAP110_SET_BONUSES", NomadVar: "cap110_set_bonuses", Default: "off"},
	// Port-only, not native: the degree-11 equipment and skill tiers
	// (#1745). Consumed at build time, not at runtime: the variant build's
	// import tools (cap110_item_import.py, cap110_skill_import.py) read
	// them when the server data is built, and the GameWorld reads neither.
	// Server only: the catalogue reads the built data, not its inputs.
	{Env: "SRO_CAP110_ITEMS", NomadVar: "cap110_items", Default: "off"},
	// Port-only, not native: the rest of the honor line the v1.150 client
	// authored and never shipped (#3548): degree 10-11 honor weapons, the
	// Chinese honor shields, the European tab and the degree 10-11 stones.
	// Build time only: honor_items.py and honor_shops.py read it when the
	// server data is built. Degrees 10-11 need SRO_CAP110_ITEMS too.
	{Env: "SRO_HONOR_GOODS", NomadVar: "honor_goods", Default: "off"},
	{Env: "SRO_CAP110_SKILLS", NomadVar: "cap110_skills", Default: "off"},
	// Port-only, not native: the later client's mall avatars (outfits, hats,
	// attachments). Cosmetic, so approved it on by default
	// (2026-11-04). Build time only, like the two above: mall_avatar_import.py
	// reads it when the server data is built and skips when the later client
	// is absent.
	{Env: "SRO_MALL_AVATARS", NomadVar: "mall_avatars", Default: "on"},
	// Port-only, not native: the Pharaoh Tomb 1-3 population and gates. Needs
	// SRO_CAP110_MONSTERS (its equipment drops).
	{Env: "SRO_PHARAOH_TOMB", NomadVar: "pharaoh_tomb", Default: "off", Catalogue: true},
	// Port-only, not native: the Pharaoh Temple (the job temple) in the
	// Storm and Cloud Desert: seven dungeons behind two desert gates. Needs
	// a variant built with the same flag (build_alexandria_variant.py stages
	// the dungeons and gates). Server only: the catalogue does not list the
	// temple's dungeons or gates. "off" is native.
	{Env: "SRO_PHARAOH_TEMPLE", NomadVar: "pharaoh_temple", Default: "off"},
	// Port-only, not native: the Qin-Shi tomb upper-floor population
	// (#1800). Needs SRO_CAP110_MONSTERS (its drops ride the shared
	// cap-110 loot catalogue).
	{Env: "SRO_CAP110_QINSHI", NomadVar: "cap110_qinshi", Default: "off", Catalogue: true},
	// Port-only, not native: the temple band population and its 22
	// instanced worlds (#1800 step 3). Needs SRO_CAP110_MONSTERS (the
	// importer writes cap110-temple.txt only on that pairing, and the
	// consumer refuses the same pairing at load). "off" is native.
	{Env: "SRO_CAP110_TEMPLE", NomadVar: "cap110_temple", Default: "off", Catalogue: true},
	// Port-only, not native: the Sky Temple fields A-D population from the
	// v1.696 client (monster/skytemple.go). The fields ride the Alexandria
	// variant build; the switch admits their kinds here. "off" is native.
	{Env: "SRO_SKYTEMPLE", NomadVar: "skytemple", Default: "off", Catalogue: true},
	// Port-only, not native: the Arabia continent population and its
	// dungeon world from the v1.696 client (monster/arabia.go). The
	// continent rides the Alexandria variant build; the switch admits
	// their kinds here. "off" is native.
	{Env: "SRO_ARABIA", NomadVar: "arabia", Default: "off", Catalogue: true},
	// Port-only, not native: the Jupiter field population and its world
	// (#3267). Build and server read the same switch; off leaves every
	// imported row out of the build and the population unread.
	{Env: "SRO_JUPITER", NomadVar: "jupiter", Default: "off", Catalogue: true},
	// Port-only, not native: the two Mirror Dimension temple sets beside
	// the Jupiter field (#3267). Needs SRO_JUPITER (the importer writes
	// jupiter-temple.txt only on that pairing, and the consumer refuses
	// the same pairing at load). "off" is native.
	{Env: "SRO_JUPITER_TEMPLE", NomadVar: "jupiter_temple", Default: "off", Catalogue: true},
	// Port-only, not native: Muhan, the Battlefield of Infinity - the
	// eight wave arenas and their twenty-wave runs (#3273). Build and
	// server read the same switch; off leaves every imported row out
	// of the build and the wave file unread.
	{Env: "SRO_MUHAN", NomadVar: "muhan", Default: "off", Catalogue: true},
	// Port-only, not native: the second hunting grounds population
	// (#3270). Build and server read the same switch; off leaves
	// every imported row out of the build and the population unread.
	{Env: "SRO_HUNTING2", NomadVar: "hunting2", Default: "off", Catalogue: true},
	// Port-only, not native: the Styria Clash arena map (#3272): its four
	// regions' terrain and navmesh from the v1.696 client. Build only for
	// now: no server code reads it until the Battle Arena engine (#3648)
	// lands behind the same switch. Not a catalogue setting: the map
	// adds no monsters or worlds. "off" is native.
	{Env: "SRO_STYRIA_CLASH", NomadVar: "styria_clash", Default: "off"},
	// Port-only, not native: AI caravan and thief agents on the Jangan -
	// Donwhang - Hotan highway (#3650, epic #3704). Slice 1 sends no
	// frames to a client and pays no reward. Its brain settings
	// (SRO_AGENT_*) are deliberately not job variables: the LLM brain is
	// off by decision and refuses any URL that is not loopback
	// (caravanai.LoopbackURL). Not a catalogue setting: the catalogue
	// publishes no agent state. "off" is native.
	{Env: "SRO_AI_CARAVANS", NomadVar: "ai_caravans", Default: "off"},
	// Port-only, not native: the Constantinople fortress area from the
	// v1.696 client (enterworld/fortressdata.go, #3275). Build and
	// server read the same switch; off leaves every imported row out of
	// the build and the fortress unregistered. Not a catalogue setting:
	// the catalogue publishes no fortress state.
	{Env: "SRO_FORT_CONSTANTINOPLE", NomadVar: "fort_constantinople", Default: "off"},
	// Port-only, not native: the Hotan fortress of the later clients
	// (fortress/switches.go); its data comes with the shard's content.
	// Off leaves the fortress unserved. Not a catalogue setting.
	{Env: "SRO_FORT_HOTAN", NomadVar: "fort_hotan", Default: "off"},
	// Port-only, not native: Jangan's own switch in the row of one
	// switch per fortress (fortress/switches.go). "on" is the native
	// game, whose only fortress war is Jangan's; off closes the fortress
	// and keeps what the store holds of it. Not a catalogue setting: the
	// catalogue publishes no fortress state.
	{Env: "SRO_SR_CLASSIC_FORTRESS_JANGAN", NomadVar: "sr_classic_fortress_jangan", Default: "on"},
	// Port-only, not native: a Pharaoh Tomb elite or unique rolls equipment this
	// many times as often (1 is native; 2 to 20). The catalogue models it
	// on the tomb monsters' drop counts, so it is a catalogue setting.
	{Env: "SRO_PHARAOH_TOMB_GEAR_RATE", NomadVar: "pharaoh_tomb_gear_rate", Default: "1", Catalogue: true},
	// Port-only, not native: the Halloween Day event (#2124). Off is native.
	// The catalogue publishes its window, box drop and exchange while it
	// runs (#2540), so the event and window rows are catalogue settings;
	// the helmet seal outlives the event and stays server-only.
	{Env: "SRO_HALLOWEEN_EVENT", NomadVar: "halloween_event", Default: "off", Catalogue: true},
	{Env: "SRO_HALLOWEEN_EVENT_WINDOW", NomadVar: "halloween_event_window", Default: "", Catalogue: true},
	{Env: "SRO_HALLOWEEN_HELMET_SEAL", NomadVar: "halloween_helmet_seal", Default: "off"},
	// Port-only, not native: the Christmas event's snow and town
	// decoration (progression/christmas.go). Off is native.
	{Env: "SRO_CHRISTMAS_EVENT", NomadVar: "christmas_event", Default: "off"},
	{Env: "SRO_CHRISTMAS_EVENT_WINDOW", NomadVar: "christmas_event_window", Default: ""},
	// Port-only, off by default: the regions the winter
	// event lands no monster in (a shard's own PvP map); a list of region
	// ids and "X1-X2:Y1-Y2" boxes.
	{Env: "SRO_CHRISTMAS_EVENT_EXCLUDED_REGIONS", NomadVar: "christmas_event_excluded_regions", Default: "off"},
	// Port-only, not native: which Christmas event the switch runs,
	// "winter" (#3603) or "so_ok_2006" (So-Ok's Christmas Gift,
	// progression/christmas_mode.go), and the 2006 event's box chance in
	// percent and gift weights (CODENAME=WEIGHT,...; empty keeps the
	// table).
	{Env: "SRO_CHRISTMAS_EVENT_MODE", NomadVar: "christmas_event_mode", Default: "winter"},
	{Env: "SRO_CHRISTMAS_SOOK_BOX_CHANCE", NomadVar: "christmas_sook_box_chance", Default: "1.5"},
	{Env: "SRO_CHRISTMAS_SOOK_GIFTS", NomadVar: "christmas_sook_gifts", Default: ""},
	{Env: "SRO_BETA_SILK", NomadVar: "beta_silk", Default: "off", Validation: ValueBetaSilk},
	{Env: "SRO_MALL_STARTER_SILK", NomadVar: "mall_starter_silk", Default: "700"},
	{Env: "SRO_BETA_SILK_ACTIVE_ONLY", NomadVar: "beta_silk_active_only", Default: "off", Validation: ValueSwitch},
	// Port-only, not native: maintenance refusals answer MAINTENANCE instead
	// of SHARD_OFFLINE (#2331). The one value fills both jobs: sro-nomad
	// passes it to the Agent too (agentVariables), so the two can never
	// answer different codes in the same window. Both read it with
	// agentapi.MaintenanceMessageFromEnv (on, 1 or true).
	{Env: "SRO_MAINTENANCE_MESSAGE", NomadVar: "maintenance_message", Default: "off"},
	// Grab and growth pets at four fifths of their run speed (#320): never
	// deployed, so the deployment default stays native.
	{Env: "SRO_PET_PACING", NomadVar: "pet_pacing", Default: "off"},
	// Port-only, not native: pet bags hold pages of 28 slots (#2770). Five
	// pages are on by default (2026-11-07); "off" is
	// native: a grab pet holds 28 slots and a transport its authored size.
	// The shared switch sets both kinds; each kind's own setting ("on",
	// "off" or a page count from 1 to 9) overrides it, and empty defers to
	// it (companion/inventorypages.go).
	{Env: "SRO_PET_INVENTORY_PAGES", NomadVar: "pet_inventory_pages", Default: "on"},
	{Env: "SRO_GRAB_PET_INVENTORY_PAGES", NomadVar: "grab_pet_inventory_pages", Default: ""},
	{Env: "SRO_TRANSPORT_PET_INVENTORY_PAGES", NomadVar: "transport_pet_inventory_pages", Default: ""},
	{Env: "SRO_STORAGE_AUTO_STACK", NomadVar: "storage_auto_stack", Default: "on"},
	// Alt+click links an item into a chat line. Off is
	// native: chat lines are text only. The limit is a tunable (game/tunables).
	{Env: "SRO_CHAT_ITEM_LINKS", NomadVar: "chat_item_links", Default: "off"},
	{Env: "SRO_CHAT_ITEM_LINKS_PER_MESSAGE", NomadVar: "chat_item_links_per_message", Default: "1"},
	// Port-only, not native: the position stream a moving player's viewers
	// get (simulation/position_stream.go, #3721): a live 0x30E3 every tick,
	// 0x3122 with every path and 0xB2F5 at the goal. "off" is native: one
	// 0xB738 per accepted move and nothing on arrival.
	{Env: "SRO_POSITION_STREAM", NomadVar: "position_stream", Default: "off"},
	// The Bandit Den scroll counts down half as long.
	{Env: "SRO_FAST_DEN_RETURN", NomadVar: "fast_den_return", Default: "on"},
	// Port-only, off by default: a unique's attackers see its damage ranking.
	{Env: "SRO_UNIQUE_DAMAGE_RANK", NomadVar: "unique_damage_rank", Default: "off"},
	// A login inside a closed object (a tree trunk) is
	// rescued to the nearest open ground.
	{Env: "SRO_CLOSED_OBJECT_RESCUE", NomadVar: "closed_object_rescue", Default: "on"},
	// Port-only, off by default: the regions whose sealed
	// object decks are stands (an arena played on wall tops); a list of
	// region ids.
	{Env: "SRO_SEALED_DECK_REGIONS", NomadVar: "sealed_deck_regions", Default: "off"},
	// The native cave route's doorway seam step (#1698):
	// a short landing step that would stay short of the doorway rounds on
	// toward it. Off is the native step.
	{Env: "SRO_CAVE_SEAM_STEP", NomadVar: "cave_seam_step", Default: "on"},
	{Env: "SRO_CAVE_MODERN_CHASE", NomadVar: "cave_modern_chase", Default: "on"},
	{Env: "SRO_CAVE_OBSTACLE_ESCAPE", NomadVar: "cave_obstacle_escape", Default: "on"},
	// Port-only, not native: the deep-water destination refusal. Off, as the
	// original server; on, a character on a deep seabed was stuck there.
	{Env: "SRO_DEEP_WATER_REFUSAL", NomadVar: "deep_water_refusal", Default: "off"},
	// The job-kill streak, its bonuses and bounty.
	{Env: "SRO_MOST_WANTED", NomadVar: "most_wanted", Default: "on"},
	// Temporary Most Wanted test pacing.
	{Env: "SRO_MOST_WANTED_TEST", NomadVar: "most_wanted_test", Default: "off"},
	// The test pacing's numbers (game/tunables).
	{Env: "SRO_MOST_WANTED_TEST_KILLS", NomadVar: "most_wanted_test_kills", Default: "5"},
	{Env: "SRO_MOST_WANTED_TEST_BOUNTY", NomadVar: "most_wanted_test_bounty", Default: "1000000"},
	// Owner and the balance advisor, 2026-10-15: the bounty is the victim's gold.
	{Env: "SRO_MOST_WANTED_BOUNTY_TRANSFER", NomadVar: "most_wanted_bounty_transfer", Default: "on"},
	// The killer's own progress notice per counted kill.
	{Env: "SRO_MOST_WANTED_STREAK_NOTICE", NomadVar: "most_wanted_streak_notice", Default: "off"},
	// A companion's job kill counts for its owner.
	{Env: "SRO_MOST_WANTED_COS_KILLS", NomadVar: "most_wanted_cos_kills", Default: "off"},
	// Trade stars by cargo gold, Jangan route profit.
	{Env: "SRO_TRADE_TIERS", NomadVar: "trade_tiers", Default: "on", Catalogue: true},
	// The revival's grace after a teleport arrival
	// (port-only, not native; off is native, #1518). Server only: the
	// catalogue publishes no arrival timing; the shard rules page states
	// the grace instead (#2542).
	{Env: "SRO_TELEPORT_GRACE", NomadVar: "teleport_grace", Default: "off"},
	// A strictly higher-grade premium ticket replaces
	// the running lower one; the replaced ticket's remaining time moves
	// the new ticket's end later (#1624, port-only, not native; "off"
	// refuses a second ticket while one runs).
	{Env: "SRO_PREMIUM_UPGRADE", NomadVar: "premium_upgrade", Default: "off"},
	// The name-change scroll (#1689, port-only, not
	// native; "off" is native: the scroll is neither sold nor usable).
	{Env: "SRO_NAME_CHANGE_SCROLL", NomadVar: "name_change_scroll", Default: "off"},
	// Count kills and EXP per online hour by level
	// band for the staff console (#1639, port-only, not native; "off"
	// counts nothing and the economy route answers 404).
	{Env: "SRO_KILL_STATS", NomadVar: "kill_stats", Default: "off"},
	// The market escrow (opensro#3529, opensro-web#148; port-only, not
	// native; "off" serves no market route and writes no market row).
	{Env: "SRO_CONSIGNMENT", NomadVar: "consignment", Default: "off"},
	// The referral system (#3518, port-only, not native; "off" serves no
	// referral route and pays nothing, which is native).
	{Env: "SRO_REFERRALS", NomadVar: "referrals", Default: "off"},
	// The Devil's Spirit's fifth avatar socket (#3456, port-only, not
	// native; "off" is native: avatar storage keeps four slots). The same
	// switch imports the Spirit's item rows at build time.
	{Env: "SRO_NASRUN", NomadVar: "nasrun", Default: "off"},
	// The Spirit's unique-kill tokens and the honor shops' token goods
	// (port-only, not native; acts only with SRO_NASRUN on).
	{Env: "SRO_NASRUN_UNIQUE_DROPS", NomadVar: "nasrun_unique_drops", Default: "off"},
	// Port-only, not native: SR:Classic's numbers for the
	// Spirit, from devilspiritdata.txt (nasrun/rules.go). "off" keeps the
	// ported rule; without SRO_NASRUN there is no Spirit either way.
	{Env: "SRO_SR_CLASSIC_DEVIL_SPIRIT", NomadVar: "sr_classic_devil_spirit", Default: "off"},
	// The connection census - staff census reads and
	// the public people counts (#2716/#2717, opensro-web#78; port-only,
	// not native; "off" opens no journal and installs no census route).
	{Env: "SRO_CONNECTION_JOURNAL", NomadVar: "connection_journal", Default: "off"},
	// F10 trade group (game/tunables): the Jangan route profit percents. The
	// site's trade quotes read them, so the catalogue does too.
	{Env: "SRO_TRADE_ROUTE_DONWHANG_PERCENT", NomadVar: "trade_route_donwhang_percent", Default: "50", Catalogue: true},
	{Env: "SRO_TRADE_ROUTE_HOTAN_PERCENT", NomadVar: "trade_route_hotan_percent", Default: "100", Catalogue: true},
	{Env: "SRO_TRADE_ROUTE_SAMARKAND_PERCENT", NomadVar: "trade_route_samarkand_percent", Default: "200", Catalogue: true},
	{Env: "SRO_TRADE_ROUTE_CONSTANTINOPLE_PERCENT", NomadVar: "trade_route_constantinople_percent", Default: "300",
		Catalogue: true},
	// #2958 (game/tunables): the 5-star caravan stakes - a bigger thief
	// cut, a bigger hunter escort share, and the bounty on a thief who
	// attacked a 5-star caravan. They bite only under SRO_TRADE_TIERS.
	// Like the trade job bonus numbers below they are runtime stakes the
	// rules page states, not catalogue inputs, so no Catalogue flag.
	{Env: "SRO_TRADE_FIVE_STAR_THIEF_PERCENT", NomadVar: "trade_five_star_thief_percent", Default: "50"},
	{Env: "SRO_TRADE_FIVE_STAR_HUNTER_PERCENT", NomadVar: "trade_five_star_hunter_percent", Default: "50"},
	{Env: "SRO_TRADE_FIVE_STAR_BOUNTY_PERCENT", NomadVar: "trade_five_star_bounty_percent", Default: "50"},
	{Env: "SRO_TRADE_FIVE_STAR_BOUNTY_FLOOR_PERCENT", NomadVar: "trade_five_star_bounty_floor_percent", Default: "10"},
	// Trader and hunter suits hide worn armour. Off (native) again; the rule
	// stays available.
	{Env: "SRO_JOB_SUIT_HIDES_ARMOR", NomadVar: "job_suit_hides_armor", Default: "off"},
	// A worn job suit's bonus tiered by job level
	// (#2475). Off (native) until the carrying release turns it on.
	{Env: "SRO_JOB_SUIT_TIERS", NomadVar: "job_suit_tiers", Default: "off"},
	// A finished dress reloads at the nearest town's
	// spawn, so a rival cannot follow the wearer. Off (native).
	{Env: "SRO_JOB_DRESS_TOWN_SPAWN", NomadVar: "job_dress_town_spawn", Default: "off"},
	// No resurrection or reverse return scroll while a
	// job suit is worn, each its own live tunable (game/tunables). 0 is
	// native.
	{Env: "SRO_JOB_BLOCK_RESURRECTION_SCROLL", NomadVar: "job_block_resurrection_scroll", Default: "0"},
	{Env: "SRO_JOB_BLOCK_REVERSE_RETURN_SCROLL", NomadVar: "job_block_reverse_return_scroll", Default: "0"},
	// Level-20 thief suits wear the Moonlit Ash look.
	{Env: "SRO_MOONLIT_THIEF_SUIT", NomadVar: "moonlit_thief_suit", Default: "on"},
	// No transport summon during the Bandit Den countdown.
	{Env: "SRO_DEN_NO_TRANSPORT_SUMMON", NomadVar: "den_no_transport_summon", Default: "on"},
	// Magic Pop prize pool v2 (port-only). Server
	// only: the catalogue publishes no Magic Pop pool, so nothing it
	// publishes changes; a pool export is its own change (#2542).
	{Env: "SRO_GACHA_POOL_V2", NomadVar: "gacha_pool_v2", Default: "on"},
	// A trader's goods drop on rider death and field logout.
	{Env: "SRO_TRADER_CARGO_DROP", NomadVar: "trader_cargo_drop", Default: "on"},
	// Item Mall transports move 1.5 times as fast.
	{Env: "SRO_MALL_TRANSPORT_SPEED", NomadVar: "mall_transport_speed", Default: "on"},
	// Item Mall vehicles and pets move 30% faster.
	{Env: "SRO_MALL_RIDE_SPEED", NomadVar: "mall_ride_speed", Default: "on"},
	// Shard notices for seal drops, +7 and above, and job kills.
	{Env: "SRO_ANNOUNCE_SOX_DROP", NomadVar: "announce_sox_drop", Default: "on"},
	// The weekly seal board counts Star,
	// Moon and Sun drops per job alias. Off is native: nothing counts.
	{Env: "SRO_SEAL_BOARD", NomadVar: "seal_board", Default: "off"},
	// Job honor points, a shared account
	// cap and daily tiers. Port-only; off is native: nothing scores.
	{Env: "SRO_JOB_HONOR", NomadVar: "job_honor", Default: "off"},
	// The staff seal census counts
	// seal items on the shard by degree and tier, name-free, staff-only.
	// Off is native: the route does not exist.
	{Env: "SRO_SEAL_CENSUS", NomadVar: "seal_census", Default: "off"},
	// Discord Contributor-role members carry a
	// yellow Contributor title, seen by everyone, hidden by their own
	// /contributor off. Off is native: no frame, no command.
	{Env: "SRO_CONTRIBUTOR_TITLES", NomadVar: "contributor_titles", Default: "off"},
	// Decision record, 2026-11-04 (#2538): one counting-only cycle
	// measures Sun drops and their recipients before any Sun knob is
	// considered. Count-only and off by default: nothing counts.
	{Env: "SRO_SUN_DROP_COUNT", NomadVar: "sun_drop_count", Default: "off"},
	{Env: "SRO_ANNOUNCE_PLUS", NomadVar: "announce_plus", Default: "on"},
	// The plus notice leads louder at +10 and
	// +11 and above. Off is the plain line, byte for byte.
	{Env: "SRO_ANNOUNCE_PLUS_TIERS", NomadVar: "announce_plus_tiers", Default: "off"},
	{Env: "SRO_ANNOUNCE_JOB_KILL", NomadVar: "announce_job_kill", Default: "on"},
	// Every job kill of a pair is announced (no window).
	{Env: "SRO_JOB_KILL_NOTICE_REPEAT", NomadVar: "job_kill_notice_repeat", Default: "on"},
	// The notice caps and the pair window (game/tunables).
	{Env: "SRO_JOB_KILL_NOTICES_PER_MINUTE", NomadVar: "job_kill_notices_per_minute", Default: "6"},
	{Env: "SRO_MOST_WANTED_NOTICES_PER_MINUTE", NomadVar: "most_wanted_notices_per_minute", Default: "6"},
	{Env: "SRO_JOB_KILL_REPEAT_MINUTES", NomadVar: "job_kill_repeat_minutes", Default: "10"},
	{Env: "SRO_SOX_NOTICE_MIN_DEGREE", NomadVar: "sox_notice_min_degree", Default: "6"},
	// The stable quest's purify chance (#3714, port-only, not native;
	// "50" is native).
	{Env: "SRO_STABLE_PURIFY_CHANCE", NomadVar: "stable_purify_chance", Default: "50"},
	// F10 uiTuning: the client values sent at world entry (game/tunables).
	{Env: "SRO_SHORT_NOTICE_SHOW_MS", NomadVar: "short_notice_show_ms", Default: "5000"},
	{Env: "SRO_SHORT_NOTICE_FADE_MS", NomadVar: "short_notice_fade_ms", Default: "1000"},
	{Env: "SRO_CHAT_ACK_TIMEOUT_MS", NomadVar: "chat_ack_timeout_ms", Default: "10000"},
	// Most Wanted levels and claimed bounties are announced.
	{Env: "SRO_ANNOUNCE_MOST_WANTED", NomadVar: "announce_most_wanted", Default: "on"},
	// Owner-approved vote, 2026-10-26 (#1604 P7.2 / #1738): an opted-in
	// player's destroyed reinforcement item is announced by job alias.
	// Off is native, in code and in the deployed default alike.
	{Env: "SRO_ALCHEMY_BREAK_NOTICE", NomadVar: "alchemy_break_notice", Default: "off"},
	// Owner report, 2026-11-08 (#2852): a Magic Pop win also posts an
	// Event-feed line naming the winner; the native win banner is
	// unchanged. Off is native, in code and in the deployed default.
	{Env: "SRO_ANNOUNCE_GACHA_WIN", NomadVar: "announce_gacha_win", Default: "off"},
	// Owner report, 2026-11-08 (#2852): an opted-in player's failed
	// reinforce at +9 attempted or above is announced by job alias
	// (#1738's rule for failures: alias only, never a character name).
	// Off is native, in code and in the deployed default alike.
	{Env: "SRO_ANNOUNCE_PLUS_FAIL", NomadVar: "announce_plus_fail", Default: "off"},
	{Env: "SRO_ANNOUNCE_PLUS_FAIL_MIN", NomadVar: "announce_plus_fail_min", Default: "9"},
	// +10% party EXP and gold per thief (cap 50%).
	{Env: "SRO_THIEF_PARTY_BONUS", NomadVar: "thief_party_bonus", Default: "on"},
	// F10 trade group (game/tunables): the per-thief percent and its cap.
	{Env: "SRO_THIEF_PARTY_PERCENT_EACH", NomadVar: "thief_party_percent_each", Default: "10"},
	{Env: "SRO_THIEF_PARTY_PERCENT_CAP", NomadVar: "thief_party_percent_cap", Default: "50"},
	// Trader +10%/hunter (cap 20%), hunter +10%/trader (cap 60%).
	{Env: "SRO_TRADE_JOB_BONUS", NomadVar: "trade_job_bonus", Default: "on"},
	// F10 trade group (game/tunables): the four trader and hunter percents.
	{Env: "SRO_TRADE_JOB_TRADER_PERCENT_PER_HUNTER", NomadVar: "trade_job_trader_percent_per_hunter", Default: "10"},
	{Env: "SRO_TRADE_JOB_TRADER_PERCENT_CAP", NomadVar: "trade_job_trader_percent_cap", Default: "20"},
	{Env: "SRO_TRADE_JOB_HUNTER_PERCENT_PER_TRADER", NomadVar: "trade_job_hunter_percent_per_trader", Default: "10"},
	{Env: "SRO_TRADE_JOB_HUNTER_PERCENT_CAP", NomadVar: "trade_job_hunter_percent_cap", Default: "60"},
	// Port-only, not native: a 10,000,000,000 stall price and a
	// 1,000,000,000 warehouse gold deposit replace the native
	// 1,000,000,000 and 100,000,000 caps. "off" is native.
	{Env: "SRO_RAISED_GOLD_CAPS", NomadVar: "raised_gold_caps", Default: "off"},
	{Env: "SRO_REVERSE_RETURN_MAP", NomadVar: "reverse_return_map", Default: ""},
	// Port-only, not native: a teleport gate lists the
	// reverse return scroll's two destinations while the player holds a
	// scroll (action/reversereturn.go). "off" is native: only the scroll's
	// own box and the beginner guides offer them.
	{Env: "SRO_GATE_REVERSE_RETURN", NomadVar: "gate_reverse_return", Default: "off"},
	// Port-only, not native: the item of a pick or
	// attack pet only summons; used while the pet is out it changes nothing
	// (action/petitemrecall.go). "off" is native: the item dismisses the pet.
	{Env: "SRO_SR_CLASSIC_TOWN_DRESS", NomadVar: "sr_classic_town_dress", Default: "off"},
	{Env: "SRO_SR_CLASSIC_PET_ITEM_KEEPS_PET", NomadVar: "sr_classic_pet_item_keeps_pet", Default: "off"},
	// Port-only, not native: while stunned, asleep,
	// frozen or petrified a character cannot put on or take off the weapon
	// or the shield (action/stunweaponlock.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_STUN_LOCKS_WEAPON", NomadVar: "sr_classic_stun_locks_weapon", Default: "off"},
	// Port-only, not native: each linked Warlock curse
	// has two charges, one caster holds it on two targets
	// (action/dotcharges.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_DOT_CHARGES", NomadVar: "sr_classic_dot_charges", Default: "off"},
	// Ordinary chat keeps its native type and reach
	// (chat/nearbychat.go). "off" is the port's beta behaviour, every
	// ordinary line shard-wide as Global chat.
	{Env: "SRO_SR_CLASSIC_NEARBY_CHAT", NomadVar: "sr_classic_nearby_chat", Default: "off"},
	// Port-only, not native: a team match of the
	// Battleground lobby tells the players inside its kills, flags and
	// points as a feed, with kill streaks and multi-kills
	// (action/killfeed.go). "off" is native: the board alone.
	{Env: "SRO_SR_CLASSIC_KILL_FEED", NomadVar: "sr_classic_kill_feed", Default: "off"},
	// Port-only, not native: a teleport ends the buffs
	// of the Chinese and European skill books; item buffs stay
	// (action/teleportbuffs.go). "off" keeps every skill buff across a
	// teleport, as before.
	{Env: "SRO_SR_CLASSIC_TELEPORT_ENDS_SKILL_BUFFS", NomadVar: "sr_classic_teleport_ends_skill_buffs", Default: "off"},
	// Port-only, not native: a knocked-down player is
	// free once its get-up has played, not after the striking skill's
	// recovery (action/fixknockdown.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_FIX_KNOCKDOWN", NomadVar: "sr_classic_fix_knockdown", Default: "off"},
	// Port-only, not native: the shard's stat reset and
	// skill reset scrolls can be used (game/resetscroll). "off" leaves the
	// two items without a use, as the original has no such item.
	{Env: "SRO_SR_CLASSIC_RESET_SCROLLS", NomadVar: "sr_classic_reset_scrolls", Default: "off"},
	// Port-only, not native: while an Auto Alchemy
	// Scroll runs, the server fuses a list of items toward set goals with
	// the player's own materials (action/autoalchemy.go). "off" has none.
	{Env: "SRO_SR_CLASSIC_AUTO_ALCHEMY", NomadVar: "sr_classic_auto_alchemy", Default: "off"},
	// Port-only: the Job Penalty Remover ends a former
	// thief's or hunter's seven-day wait for a new job (action/jobpenaltyremover.go).
	{Env: "SRO_SR_CLASSIC_JOB_PENALTY_REMOVER", NomadVar: "sr_classic_job_penalty_remover", Default: "off"},
	// Port-only, not native: no Academy can be opened;
	// the player reads that it is not activated yet (social/mentor/open.go).
	// "off" is native: an Academy opens at the storage keeper.
	{Env: "SRO_SR_CLASSIC_ACADEMY_CLOSED", NomadVar: "sr_classic_academy_closed", Default: "off"},
	{Env: "SRO_HUNTING_GUIDE", NomadVar: "hunting_guide", Default: ""},
	{Env: "SRO_GM_SETSPEED", NomadVar: "gm_setspeed", Default: "on"},
	{Env: "SRO_GM_TRAINING_DUMMY", NomadVar: "gm_training_dummy", Default: "off"},
	// Port-only GM item forge (issue #1980): off is native; test shards
	// enable it. Forged items are bound, so an enabled shard can only
	// mint items its GMs cannot move into the economy.
	{Env: "SRO_GM_ITEM_FORGE", NomadVar: "gm_item_forge", Default: "off"},
	{Env: "SRO_ALCHEMY_RATES", NomadVar: "alchemy_rates", Default: "on", Catalogue: true},
	// Reversed the 2026-10-13 +11 cap; the deployment
	// default stays native ("off", ceiling 250).
	{Env: "SRO_ALCHEMY_MAX_PLUS", NomadVar: "alchemy_max_plus", Default: "off", Catalogue: true},
	{Env: "SRO_TEAM_DEATH_REVIVE", NomadVar: "team_death_revive", Default: "on"},
	// The daily Capture the Flag match (#887) - its UTC
	// start (HH:MM) and the house minimum; the GameWorld refuses bad values.
	{Env: "SRO_FLAGWAR_START_UTC", NomadVar: "flagwar_start_utc", Default: "20:00"},
	{Env: "SRO_FLAGWAR_MIN_PLAYERS", NomadVar: "flagwar_min_players", Default: "4"},
	{Env: "SRO_BETA_GROWTH", NomadVar: "beta_growth", Default: "off", Catalogue: true, Validation: ValueSwitch},
	// Port-only, not native - a character's
	// inventory base is 2.5 pages from creation instead of the native one
	// page the expansion quests then grow. On by choice; "off"
	// is native. Existing records keep whatever capacity they hold.
	{Env: "SRO_INVENTORY_PAGES", NomadVar: "inventory_pages", Default: "on"},
	// Unset keeps every level at the level-1 pace; our deployment's bands
	// (#1606: 1-59 at the pace, 60-110 on one smooth curve) are in
	// config/shard-settings.json. The catalogue prices quest rewards
	// with the bands (BuildQuests' paidExp and paidSkillExp) but does
	// not publish the band table (#2542).
	{Env: "SRO_BETA_GROWTH_BANDS", NomadVar: "beta_growth_bands", Default: "", Catalogue: true,
		Validation: ValueBetaGrowthBands},
	{Env: "SRO_BETA_SKILL_EXP_RATE", NomadVar: "beta_skill_exp_rate", Default: "1", Catalogue: true,
		Validation: ValueBetaGrowth},
	{Env: "SRO_BETA_DROP_RATE", NomadVar: "beta_drop_rate", Default: "1", Catalogue: true, Validation: ValueBetaGrowth},
	{Env: "SRO_BETA_DROP_MIX", NomadVar: "beta_drop_mix", Default: "off", Catalogue: true, Validation: ValueBetaDropMix},
	{Env: "SRO_SHOP_EXTRA_GOODS", NomadVar: "shop_extra_goods", Default: "on", Catalogue: true},
	// Jangan's grocer as "OpenSRO Alchemy -
	// Jangan", the default list's alchemy goods on three tabs and the
	// elixirs off the smith. On by default (it extends the extra goods);
	// off restores the native name and tabs.
	{Env: "SRO_JANGAN_ALCHEMY_SHOP", NomadVar: "jangan_alchemy_shop", Default: "on", Catalogue: true},
	// Port-only (owners, 2026-12-04 and 2026-12-10): Jangan's grocer keeps
	// her original name and sells no alchemy at all; the elixirs and
	// stones leave the smith too (commerce.EnvPlainJanganGrocer). "off"
	// leaves the shop as SRO_JANGAN_ALCHEMY_SHOP makes it.
	{Env: "SRO_SR_CLASSIC_JANGAN_GROCER", NomadVar: "sr_classic_jangan_grocer", Default: "off", Catalogue: true},
	// X-Large HP/MP potions at Jangan's
	// potion merchant, at Hotan's native price of 900. On by default;
	// off restores the native Jangan shop.
	{Env: "SRO_JANGAN_XL_POTIONS", NomadVar: "jangan_xl_potions", Default: "on", Catalogue: true},
	// The stat point recall scroll's level
	// tiers sell by default beside the avatar outfits ("statrecall",
	// commerce/mallextra.go); "on" alone is the avatar-only mall.
	{Env: "SRO_MALL_EXTRA_GOODS", NomadVar: "mall_extra_goods", Default: "on,statrecall"},
	// Owner ask, 2026-11-12 (#3257): the later mall's categories, HOT
	// shop and goods badges. Build and server read the same switch:
	// the gears stone import stages its shard behind it, and off is
	// the shipped mall exactly (commerce/mallcategories.go).
	{Env: "SRO_MALL_CATEGORIES", NomadVar: "mall_categories", Default: "off"},
	{Env: "SRO_ALCHEMY_NO_ASSIMILATION", NomadVar: "alchemy_no_assimilation", Default: "on"},
	// Port-only, not native: recipe tablets that yield a box and boxes
	// that open into a rolled reward (item/crafting). "off" is native.
	{Env: "SRO_UNDERWORLD_CRAFTING", NomadVar: "underworld_crafting", Default: "off"},
	{Env: "SRO_ALCHEMY_STONE_CHECK_FIRST", NomadVar: "alchemy_stone_check_first", Default: "off"},
	{Env: "SRO_ALCHEMY_FUSE_TIME", NomadVar: "alchemy_fuse_time", Default: "off"},
	// Port-only, not native: the shard's own spawn table (monster/
	// customspawns.go) and own drop tables (item/customdrops). "off" is native.
	{Env: "SRO_CUSTOM_SPAWNS", NomadVar: "custom_spawns", Default: "off"},
	{Env: "SRO_CUSTOM_DROPS", NomadVar: "custom_drops", Default: "off"},
	// Port-only, not native: no death drops an item (action/nodeathdrop.go).
	{Env: "SRO_NO_DEATH_ITEM_DROP", NomadVar: "no_death_item_drop", Default: "off"},
	// Port-only, not native: the M window draws the map pages the build
	// publishes beyond the original ones (enterworld/custommappages.go).
	{Env: "SRO_CUSTOM_MAP_PAGES", NomadVar: "custom_map_pages", Default: "off"},
	// Port-only, not native: the main popup opens clear
	// of the system messages for every player of the shard
	// (enterworld/windowsclear.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_WINDOWS_CLEAR_OF_MESSAGES", NomadVar: "sr_classic_windows_clear_of_messages", Default: "off"},
	// Port-only, not native: two more interface
	// defaults for every player of the shard (enterworld/clientcomforts.go):
	// closing an NPC shop leaves the inventory open, and a refused quick
	// sell turns the cursor red for a moment. "off" is native.
	{Env: "SRO_SR_CLASSIC_SHOP_CLOSE_KEEPS_INVENTORY", NomadVar: "sr_classic_shop_close_keeps_inventory", Default: "off"},
	{Env: "SRO_SR_CLASSIC_REFUSAL_CURSOR", NomadVar: "sr_classic_refusal_cursor", Default: "off"},
	// Port-only, not native: the client's point ticks
	// (enterworld/clientcomforts.go): Auto Str/Int in the character window,
	// Max Mastery and Max Skills in the skill window. "off" is native: no
	// tick is drawn.
	{Env: "SRO_SR_CLASSIC_AUTO_STAT_POINTS", NomadVar: "sr_classic_auto_stat_points", Default: "off"},
	{Env: "SRO_SR_CLASSIC_MAX_MASTERY", NomadVar: "sr_classic_max_mastery", Default: "off"},
	{Env: "SRO_SR_CLASSIC_MAX_SKILLS", NomadVar: "sr_classic_max_skills", Default: "off"},
	// Port-only, not native: two more of the client's
	// shard defaults (enterworld/clientcomforts.go): the avatar magic option
	// window lists only the options an item does not carry yet, and
	// European characters wear the team clothes of the flag war arena.
	// "off" is native.
	{Env: "SRO_SR_CLASSIC_AVATAR_OPTIONS_ONCE", NomadVar: "sr_classic_avatar_options_once", Default: "off"},
	{Env: "SRO_SR_CLASSIC_EU_TEAM_SUIT", NomadVar: "sr_classic_eu_team_suit", Default: "off"},
	// Port-only, not native: the tooltip of a riding or
	// transport scroll shows the summoned animal's speed and cargo slots
	// (enterworld/ridescrollvalues.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_RIDE_SCROLL_VALUES", NomadVar: "sr_classic_ride_scroll_values", Default: "off"},
	// Port-only, not native: the client groups the
	// digits of every gold amount it draws (enterworld/clientcomforts.go).
	// "off" is native.
	{Env: "SRO_SR_CLASSIC_GROUPED_GOLD", NomadVar: "sr_classic_grouped_gold", Default: "off"},
	// Port-only, not native: an alchemy material shows
	// its degree as a Roman numeral on its icon (enterworld/clientcomforts.go).
	// "off" is native.
	{Env: "SRO_SR_CLASSIC_MATERIAL_DEGREE", NomadVar: "sr_classic_material_degree", Default: "off"},
	// Port-only, not native: the inventory's stack and
	// sort buttons; the server rearranges the bag itself
	// (action/inventorysort.go). "off" is native: no button, and a request
	// is refused.
	{Env: "SRO_SR_CLASSIC_INVENTORY_SORT", NomadVar: "sr_classic_inventory_sort", Default: "off"},
	// Port-only, not native: the guild window's GP line
	// groups its digits, its bar tells the next level's price on hover, and
	// the last level shows the points alone (enterworld/clientcomforts.go).
	// Display only. "off" is native.
	{Env: "SRO_SR_CLASSIC_GUILD_POINT_LINE", NomadVar: "sr_classic_guild_point_line", Default: "off"},
	// Port-only, not native: the shard's free-for-all zones (world/pvpzone).
	{Env: "SRO_PVP_ZONES", NomadVar: "pvp_zones", Default: "off"},
	// Port-only, not native: the shard's progressive cap stage, "off" or
	// the cap of a row of capstagedata.txt (world/capstage). "off" is native.
	{Env: "SRO_PROGRESSIVE_CAP", NomadVar: "progressive_cap", Default: "off"},
	// Port-only, not native: the Survival Arena's reward chest from the
	// shard's own three tables (item/arenachest). "off" is the arena's own
	// chest; the arena itself is SRO_SOOK_SURVIVAL_ARENA.
	{Env: "SRO_ARENA_CHEST_TABLES", NomadVar: "arena_chest_tables", Default: "off"},
	// Port-only, not native: the shard's own in-game menu from its two
	// tables (game/classicmenu). "off" is native: no menu, nothing sent.
	{Env: "SRO_SR_CLASSIC_MENU", NomadVar: "sr_classic_menu", Default: "off"},
	// Port-only, not native: no scroll leads out of a Survival Arena run
	// (action/sookarena_noescape.go). "off" is the arena as it was.
	{Env: "SRO_SOOK_ARENA_NO_SCROLLS", NomadVar: "sook_arena_no_scrolls", Default: "off"},
	// Port-only, not native: the menu's lobby starts the team modes once
	// enough players signed up, and Capture the Flag's daily clock is off
	// (action/battleground.go). "off" keeps the clock.
	{Env: "SRO_SR_CLASSIC_BATTLEGROUND", NomadVar: "sr_classic_battleground", Default: "off"},
	// Port-only, not native: the Tower of Death, a solo climb entered from
	// the lobby, from the shard's floor table (game/tower, action/tower.go).
	// "off" is native: no tower, the table is never read.
	{Env: "SRO_SR_CLASSIC_TOWER", NomadVar: "sr_classic_tower", Default: "off"},
	{Env: "SRO_SR_CLASSIC_TOWER_CLIMBS", NomadVar: "sr_classic_tower_climbs", Default: "3"},
	// Port-only, not native: the shard's world bosses, a daily and a weekly
	// one, from its own tables (game/worldboss, action/worldboss.go). "off"
	// is native: no such event, the tables are never read.
	{Env: "SRO_SR_CLASSIC_WORLD_BOSS", NomadVar: "sr_classic_world_boss", Default: "off"},
	// Port-only, not native: the shard's Ingame Macro, run by the client
	// and offered through the shard's menu (game/ingamemacro,
	// action/ingamemacro.go). "off" is native: no macro entry, no macro.
	{Env: "SRO_SR_CLASSIC_INGAME_MACRO", NomadVar: "sr_classic_ingame_macro", Default: "off"},
	// Port-only, not native: walk-in entrances named in
	// closedentrancedata.txt move nobody; the player reads "CLOSED"
	// (action/closedentrance.go). "off" is native: the table is not read.
	{Env: "SRO_SR_CLASSIC_CLOSED_ENTRANCES", NomadVar: "sr_classic_closed_entrances", Default: "off"},
	// Port-only, not native: the shard's PvP rank, its own XP for player
	// kills in matches, zones and the job (game/pvprank,
	// action/pvprank.go). "off" is native: no rank, the tables are never read.
	{Env: "SRO_SR_CLASSIC_PVP_RANK", NomadVar: "sr_classic_pvp_rank", Default: "off"},
	// Port-only, not native: the shard's achievements
	// and the titles they unlock, from its own tables (game/achievements,
	// action/achievements.go). "off" is native: nothing is counted, no
	// title is shown, the tables are never read.
	{Env: "SRO_SR_CLASSIC_ACHIEVEMENTS", NomadVar: "sr_classic_achievements", Default: "off"},
	// Port-only, not native: the Empire, trader caravans a player hires at
	// a town's board and thieves can rob (game/empire, action/empire.go).
	// "off" is native: no board, no caravan, the tables are never read.
	{Env: "SRO_SR_CLASSIC_EMPIRE", NomadVar: "sr_classic_empire", Default: "off"},
	// Port-only, not native: the towns' markets move the price of trade
	// goods, for players' transports and the Empire's caravans alike
	// (game/empire/market.go, action/empire_market.go). Needs the Empire.
	// "off" is native: the game's own fixed trade prices.
	{Env: "SRO_SR_CLASSIC_EMPIRE_MARKET", NomadVar: "sr_classic_empire_market", Default: "off"},
	// Port-only, not native: what a thief's sale of stolen goods does not
	// pay out of their full price becomes a bounty on his head, which a
	// hunter takes by killing him (game/empire/bounty.go,
	// action/empire_bounty.go). Needs the Empire. "off" is native.
	{Env: "SRO_SR_CLASSIC_EMPIRE_BOUNTY", NomadVar: "sr_classic_empire_bounty", Default: "off"},
	// Port-only, not native: an Empire board raises levels on a job suit
	// (defence, parry ratio, reinforcement) and spins the wheel for random bonuses on it
	// (game/empire/suit.go, action/empire_suit.go). Needs the Empire. "off"
	// is native.
	{Env: "SRO_SR_CLASSIC_EMPIRE_SUIT", NomadVar: "sr_classic_empire_suit", Default: "off"},
	// Port-only, not native: the client may show the target marker and
	// AuraKing, chosen buffs of other players over their names, from the
	// shard's table of released skills (game/auraking, action/auraking.go).
	// "off" is native: the client is told nothing, the table is never read.
	{Env: "SRO_SR_CLASSIC_AURAKING", NomadVar: "sr_classic_auraking", Default: "off"},
	// Port-only, not native: the Advanced Elixir of the later client and the
	// shard's own remover (item/alchemy/advanced.go). "off" is native: both
	// are refused like any item that is no reinforce material.
	{Env: "SRO_SR_CLASSIC_ADVANCED_ELIXIR", NomadVar: "sr_classic_advanced_elixir", Default: "off"},
	// Port-only, not native: the shard's skill balance adds effects to
	// skills from its own table and brings its own player skills into the
	// game (game/skillbalance, enterworld/skillbalance.go). "off" is native:
	// the original skills, the table is never read.
	{Env: "SRO_SR_CLASSIC_SKILL_BALANCE", NomadVar: "sr_classic_skill_balance", Default: "off"},
	// Port-only, not native: the testers' merchant NPC_BETA_SHOP stands in
	// the world (simulation/npc_betashop.go). "off" is the game's own roster.
	{Env: "SRO_BETA_SHOP", NomadVar: "beta_shop", Default: "off", Validation: ValueSwitch},
	// 8 per ambush (was 16), thieves and hunters alike.
	{Env: "SRO_CARAVAN_BANDIT_CAP", NomadVar: "caravan_bandit_cap", Default: "8"},
	// A fixed ambush per caravan star (2/3/4/7/10).
	{Env: "SRO_CARAVAN_STAR_AMBUSH", NomadVar: "caravan_star_ambush", Default: "on"},
	// Thief and hunter monsters move faster (20% then;
	// 30% since #2474, 2026-11-04).
	{Env: "SRO_JOB_MONSTER_SPEED", NomadVar: "job_monster_speed", Default: "on"},
	// Job monsters attack as soon as they
	// spawn (no spawn hold) and their damage is doubled.
	{Env: "SRO_JOB_MONSTER_AGGRESSION", NomadVar: "job_monster_aggression", Default: "on"},
	// Job trade transports move 30% faster.
	{Env: "SRO_JOB_TRANSPORT_SPEED", NomadVar: "job_transport_speed", Default: "on"},
	// Reversed the 2026-10-15 follow setting; the
	// deployment default stays native ("off").
	{Env: "SRO_TRANSPORT_FOLLOW", NomadVar: "transport_follow", Default: "off"},
	// A following transport keeps the 100 m tether. It
	// acts only with SRO_TRANSPORT_FOLLOW on.
	{Env: "SRO_TRANSPORT_FOLLOW_TETHER", NomadVar: "transport_follow_tether", Default: "on"},
	// SR:Classic A rider may step off a moving vehicle,
	// which halts where it is. The deployment default stays native ("off").
	{Env: "SRO_DISMOUNT_MOVING", NomadVar: "dismount_moving", Default: "off"},
	// Reversed the 2026-10-15 testing switch; the
	// deployment default stays native ("off", town gates refuse a transport).
	{Env: "SRO_JOB_GOODS_TELEPORT", NomadVar: "job_goods_teleport", Default: "off"},
	// Port-only, not native (#1982: default ON):
	// whispering a dressed player's job alias resolves to them, and the
	// whisper block list also matches a dressed sender's alias. "off"
	// restores the native name-only whisper resolution. The alias/name
	// collision refusals are unconditional and not behind this switch.
	{Env: "SRO_WHISPER_JOB_ALIAS", NomadVar: "whisper_job_alias", Default: "on"},
	// A thief's transport also stops at town
	// walls that stand in battlefield regions; "off" is the native region
	// rule alone.
	{Env: "SRO_THIEF_CART_TOWN_AREAS", NomadVar: "thief_cart_town_areas", Default: "on"},
	{Env: "SRO_ELIXIR_DROPS_OFF", NomadVar: "elixir_drops_off", Default: "on", Catalogue: true},
	// Community vote, 2026-10-24: the monster parts drop again, so the
	// deployment default is native ("off"); "on" restores the 2026-10-14
	// beta removal.
	{Env: "SRO_ALCHEMY_MATERIAL_DROPS_OFF", NomadVar: "alchemy_material_drops_off", Default: "off", Catalogue: true},
	// No drops above degree 9 while the area
	// polls run. The registry default keeps today's drops; the release
	// controls switch it on.
	{Env: "SRO_ABOVE_DEGREE9_DROPS_OFF", NomadVar: "above_degree9_drops_off", Default: "off", Catalogue: true},
	{Env: "SRO_BETA_DROP_CAP", NomadVar: "beta_drop_cap", Default: "0", Catalogue: true, Validation: ValueBetaGrowth},
	// Gold falls at 100 times retail (was 250).
	{Env: "SRO_BETA_GOLD_RATE", NomadVar: "beta_gold_rate", Default: "1", Catalogue: true, Validation: ValueBetaGrowth},
	{Env: "SRO_BETA_RARE_RATE", NomadVar: "beta_rare_rate", Default: "1", Catalogue: true, Validation: ValueBetaGrowth},
	{Env: "SRO_BETA_SHOP_ONLY_DEGREE9", NomadVar: "beta_shop_only_degree9", Default: "off", Catalogue: true,
		Validation: ValueSwitch},
	{Env: "SRO_BETA_SEAL_RATES", NomadVar: "beta_seal_rates", Default: "off", Catalogue: true, Validation: ValueSwitch},
	// Degree-9 Sun gear only from
	// unique monsters; superseded 2026-10-20 for drops (Sun drops at the
	// rate below; this gate now defaults off and only an operator's explicit
	// "on" still excludes). The shop half never returned: NPC Sun withholding
	// is permanent and does not read this setting (action/commerce.go).
	{Env: "SRO_SUN_EVENT_ONLY", NomadVar: "sun_event_only", Default: "off", Catalogue: true},
	// The degree-9 Sun drop rate (class mass 30 x rate
	// on levels 76-90). The widened class
	// is capped at the Moon class's width, so a Sun expects about twice
	// a Moon's kills; the cap supersedes the eleven-a-week calibration.
	{Env: "SRO_SUN_DROP_RATE", NomadVar: "sun_drop_rate", Default: "2", Catalogue: true},
	// Uniques ignore the level-gap drop admission and
	// always leave exactly one Magic Pop ticket; "off" is native.
	{Env: "SRO_UNIQUE_GAP_EXEMPT", NomadVar: "unique_gap_exempt", Default: "on", Catalogue: true},
	{Env: "SRO_UNIQUE_POP_TICKET", NomadVar: "unique_pop_ticket", Default: "on", Catalogue: true},
	// A unique in the top loot
	// band (own level within ten of the highest installed level: degree 9
	// at cap 90, degree 11 at cap 110) rolls its equipment at that level;
	// every other unique keeps its own level. Opt-in: "off" is native.
	{Env: "SRO_UNIQUE_MAX_LEVEL_LOOT", NomadVar: "unique_max_level_loot", Default: "off", Catalogue: true},
	// Every unique kill leaves one
	// Seal of Star of the top degree and a Moon one in ten; no guaranteed
	// Sun. Opt-in: "off" is native.
	{Env: "SRO_UNIQUE_SEAL_DROPS", NomadVar: "unique_seal_drops", Default: "off", Catalogue: true},
	// Respawning unique nests draw over 45-90 minutes
	// instead of the operator backup's 20-36 minute rows. "off" keeps the
	// authored row.
	{Env: "SRO_BETA_UNIQUE_RESPAWN", NomadVar: "beta_unique_respawn", Default: "off", Validation: ValueSwitch},
	// The Ch'in Tomb cave's authored 6-8 second
	// respawn delays keep it feeling empty; when on, respawning cave nests
	// (regions 32770-32775) draw over 1-3 seconds instead. Nests and drops
	// are unchanged. "off" is native.
	{Env: "SRO_JANGAN_CAVE_RESPAWN", NomadVar: "jangan_cave_respawn", Default: "off"},
	// Port-only, not native: the ordinary field
	// population takes its spawn amount, its respawn speed and the regions
	// both leave alone from spawnratedata.txt. Uniques, job monsters, other
	// worlds and the shard's own spawn table are never touched
	// (world/monster/spawnrate.go). "off" is native: the table is not read.
	{Env: "SRO_SR_CLASSIC_SPAWN_RATES", NomadVar: "sr_classic_spawn_rates", Default: "off"},
	// Port-only, not native: monsterswapdata.txt puts
	// another monster on the field spots of one kind, before the cap stage
	// decides what is placed (world/monster/monsterswap.go). "off" is
	// native: the table is not read.
	{Env: "SRO_SR_CLASSIC_MONSTER_SWAP", NomadVar: "sr_classic_monster_swap", Default: "off"},
	// Port-only, not native: one whole factor for the
	// experience and one for the skill experience of a monster kill and a
	// quest reward, nothing else (progression/classicrates.go). While one
	// is above 1 every login reads a line that says so. "off" or 1 is
	// native.
	{Env: "SRO_SR_CLASSIC_EXP_RATE", NomadVar: "sr_classic_exp_rate", Default: "off"},
	// A test stage caps every fortress structure's hit
	// points at this number, so one tester can play a war through. "off"
	// is native; never for players.
	{Env: "SRO_SR_CLASSIC_FORTRESS_TEST_HP", NomadVar: "sr_classic_fortress_test_hp", Default: "off"},
	// SR:Classic's own fortress war rules
	// (action/fortress_classic.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_FORTRESS_CAPTURE_EXPELS", NomadVar: "sr_classic_fortress_capture_expels", Default: "off"},
	{Env: "SRO_SR_CLASSIC_FORTRESS_NO_RIDING", NomadVar: "sr_classic_fortress_no_riding", Default: "off"},
	{Env: "SRO_SR_CLASSIC_FORTRESS_NO_BERSERK", NomadVar: "sr_classic_fortress_no_berserk", Default: "off"},
	{Env: "SRO_SR_CLASSIC_FORTRESS_STONE_STANDINGS", NomadVar: "sr_classic_fortress_stone_standings", Default: "off"},
	// SR:Classic: fortress structures are shown from the whole region ring
	// (simulation/monster_worlds.go). "off" is native.
	{Env: "SRO_SR_CLASSIC_FORTRESS_FAR_STRUCTURES", NomadVar: "sr_classic_fortress_far_structures", Default: "off"},
	{Env: "SRO_SR_CLASSIC_SP_RATE", NomadVar: "sr_classic_sp_rate", Default: "off"},
	// Lucky Powder stacks to 500; 2026-10-14:
	// arrows and bolts stack to 2500. "off" is native. The catalogue
	// publishes the caps the shard runs, so it reads the setting too.
	{Env: "SRO_STACK_SIZES", NomadVar: "stack_sizes", Default: "arrow=2500,bolt=2500,luckypowder=500", Catalogue: true, Source: Built},
	// Qin-Shi Emperor Tomb monsters, skills and walk-in
	// portals (port-only, not native: v1.150 shipped Tomb visual assets
	// before the Legend IV server tables); opened in the shard defaults
	// 2026-10-21 (GH #1013). "off" is native.
	{Env: "SRO_QINSHI_TOMB", NomadVar: "qinshi_tomb", Default: "on", Catalogue: true},
	// Port-only, not native: the Jangan town gate also offers the Qin-Shi
	// Emperor Tomb floors 1-4 (40000 gold, level 70+, the Alexandria
	// rows' terms; floor 4 by corner), shown by the client as one
	// "Ch'in Tomb" row opening the floor list. Needs SRO_QINSHI_TOMB.
	// "off" is native.
	{Env: "SRO_JANGAN_TOMB_TELEPORT", NomadVar: "jangan_tomb_teleport", Default: "off"},
	// The Alexandria city of a build_alexandria_variant.py game root: its
	// regions, gates and NPCs (port-only, not native; internal/game/world/
	// alexandria). "off" is native and hides them from a variant's data;
	// the catalogue's NPC list follows it.
	{Env: "SRO_ALEXANDRIA", NomadVar: "alexandria", Default: "off", Catalogue: true},
	// Port-only, not native: hide Alexandria's degree-11 shop goods
	// (#2842). The original game sold them there, so "off" is native;
	// "on" is for operators who want degree-11 gear from grinding only.
	// The catalogue's shop lists follow it.
	{Env: "SRO_ALEXANDRIA_HIDE_D11_GOODS", NomadVar: "alexandria_hide_d11_goods", Default: "off", Catalogue: true},
	// Port-only, not native: WebTransport as a public endpoint (epic
	// #1451). "off" keeps the loopback/development transport; "on" lets
	// the GameWorld serve WT publicly under its explicit TLS pair and
	// origin list. Server only: clients learn endpoints from the shard
	// catalogue, never from this switch.
	{Env: "SRO_WEBTRANSPORT_PUBLIC", NomadVar: "webtransport_public", Default: "off"},
}

// NotSettings are the job's other SRO_ variables: what a deployment
// derives (identity, paths, topology, release), not a rule it chooses.
// Each says why it is not in Settings; a test keeps the job file, Settings
// and this list in step.
var NotSettings = map[string]string{
	"SRO_SHARD_ID":                         "shard identity, from the catalogue",
	"SRO_SHARD_CATALOG_PATH":               "path to the shard catalogue",
	"SRO_AUTHORITY_STATE_DIR":              "path to the shard's authority store",
	"SRO_SERVER_GAME_DATA_ROOT":            "path to the released server game data",
	"SRO_SERVER_GAME_DATA_MANIFEST_DIGEST": "identity of the released server game data",
	"SRO_GM_CHARACTERS":                    "operator GM grants, from the state directory",
	"SRO_GAMEWORLD_PRIVATE_NETWORK":        "host topology",
	"SRO_CONTRIBUTORS_FILE":                "path to the operations sync's members file (opensro-ops#325)",
	"SRO_AGENT_URL":                        "the agent's address, fixed at deploy time",
	"SRO_BENCHMARK_FIXTURE_CONTROL":        "derived from the host network and namespace",
	"SRO_MOVE_PATH_GUARD":                  "movement enforcement mode, operational",
	"SRO_MOVE_CLIENT_CLIP":                 "movement enforcement mode, operational",
	"SRO_MAINTENANCE_GATE_PATH":            "release path: the maintenance gate file",
	"SRO_STANDBY_HANDOVER":                 "release machinery: the canary standby handover posture (opensro-ops#281), operational",
	"SRO_PUBLIC_API_ADDR":                  "the public API listener, per shard",
	"SRO_TRANSPORT_TLS_ID":                 "transport certificate identity",
	"SRO_RELEASE_ID":                       "release identity",
	// The store's write path (#2802, port-only): it moves the SQLite
	// commit off the store lock; what a player plays is unchanged.
	"SRO_STORE_ASYNC_COMMIT": "store write path: the asynchronous commit writer",
	// The monster leg's worker pool (#2137, port-only): it plans the leg
	// on more cores and commits in the serial order; what a player plays
	// is unchanged (#2150, the tick target).
	"SRO_MONSTER_LEG_WORKERS": "tick concurrency: the monster leg's planning workers",
	// The bug-report set (opensro-ops #213): the GameWorld hosts /report
	// beside the Agent and reads the same operator values; they shape report
	// delivery, not the game a player plays.
	"SRO_BUG_REPORT_REPLAY_DEFAULT": "bug-report delivery: replay recording default",
	"SRO_BUG_REPORT_MAX_BYTES":      "bug-report delivery: attachment size cap",
	"SRO_BUG_REPORT_DIRECTORY":      "bug-report delivery: report archive path",
}

/*
================
Value

The operator's value for a setting, else its deployment default.
================
*/
func (s Setting) Value(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv(s.Env)); v != "" {
		return v
	}
	return s.Default
}

/*
================
Lookup

The setting named by its environment variable. A name outside the table
is a programming error.
================
*/
func Lookup(env string) Setting {
	for _, s := range Settings {
		if s.Env == env {
			return s
		}
	}
	panic("shardsettings: no setting " + env)
}

/*
================
JobVariables

Adds every table-filled setting to the GameWorld job's variables.
================
*/
func JobVariables(getenv func(string) string, variables map[string]any) map[string]any {
	for _, s := range Settings {
		if s.Source == FromTable {
			variables[s.NomadVar] = s.Value(getenv)
		}
	}
	return variables
}

/*
================
ApplyCatalogueDefaults

For each setting the catalogue reads that the operator left unset, sets
its deployment default through setenv, so the catalogue's readers (the
same parsers the GameWorld uses) see what a default deploy runs. Returns
the names it filled.
================
*/
func ApplyCatalogueDefaults(getenv func(string) string, setenv func(string, string) error) ([]string, error) {
	var filled []string
	for _, s := range Settings {
		if !s.Catalogue || strings.TrimSpace(getenv(s.Env)) != "" || s.Default == "" {
			continue
		}
		if err := setenv(s.Env, s.Default); err != nil {
			return filled, err
		}
		filled = append(filled, s.Env)
	}
	return filled, nil
}
