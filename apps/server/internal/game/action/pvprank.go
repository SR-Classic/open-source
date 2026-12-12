/*
===========================================================================

pvprank.go - the PvP rank in the running world: which kill pays, whom, and how the player is told

Port-only, not native (SRO_SR_CLASSIC_PVP_RANK). The
rules and their numbers are package pvprank's; this file decides, in the
running world, which kill is one of them and who was part of it.

A kill pays PvP XP in three places: inside a Battleground match, between
opponents of a PvP zone, and between opposing job suits. A free-battle
cape, a murder and a guild war pay nothing. Killer and victim both need
the start level. The kill is noticed where every player kill is booked
(payPlayerKillInDoor, whatever dealt the blow: a strike, a pet, a burn),
and judged there: its brake and its worth, from both players' ranks at
that moment. It is only written down there: the payment itself runs on
the next tick (advancePvpRank), outside every character door, because it
reaches other players (the assists) and reads the party and its
positions. Judging in the door lets the achievements count a kill that
pays in the door that already writes the killer (port-only,
achievements_deeds.go).

An assist is paid to whoever hit the victim or helped the killer with a
skill shortly before, and to the killer's party near the victim. Nobody
is searched for: a hit and a helping cast leave a mark in the ledger
(notePvpRankHit, notePvpRankHelp), and the kill reads the few marks of its
two players. A player gets one assist for a kill, never two, and gets it
also when the brake held the kill itself back.

The brake is for the open world alone (a zone, the job): the same victim
pays a killer only so many times within the table's window. A match has
no brake. A killed vehicle or transport pays its killer a small sum under
the same brake, and nobody an assist.

Nothing is ever taken away: there is no loss on death and no way down.

===========================================================================
*/

package action

import (
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pk"
	"opensro.online/server/internal/game/pvprank"
	worldgeom "opensro.online/server/internal/game/world"
	"opensro.online/server/internal/game/world/simulation"
)

// pvpRankStateDir is the rank's directory inside the shard's authority
// directory, beside the tower's and the world bosses'.
const pvpRankStateDir = "pvprank"

// pvpRankCheckMs is how often one online player's level and icon are
// looked at.
const pvpRankCheckMs = 2000

/*
================
pvpRankRuntime

The running PvP rank: the table, the XP, the ledger of marks, the kills
waiting for the tick and the players online. skills is every rank's icon
skill.
================
*/
type pvpRankRuntime struct {
	table   *pvprank.Table
	records *pvprank.Records
	ledger  *pvprank.Ledger
	skills  map[uint32]bool
	gains   atomic.Uint32

	mu      sync.Mutex
	pending []pvpRankKill
	// bonuses are the match bonuses waiting for the tick (pvprank_bonus.go).
	bonuses []pvpRankBonus

	// present holds the players online, by world key.
	present sync.Map
}

/*
================
pvpRankKill

A kill written down for the tick. victim is the fallen player, or the
owner of the fallen vehicle or transport when cos names one (a gain kind
of package pvprank); target is the object the number is shown at. open
says the kill happened in the open world, where the brake holds. xp is
what a player kill pays its killer, judged in its door: 0 when the brake
held it back.
================
*/
type pvpRankKill struct {
	division    string
	killer      string
	victim      int64
	victimLevel int64
	target      uint32
	cos         string
	open        bool
	xp          int64
}

// pvpRankPresence is one online player as the tick looks at him.
type pvpRankPresence struct {
	division  string
	name      string
	nextCheck int64
	unlocked  bool
}

/*
================
Runtime.ConfigurePvpRank

Called once at startup. Off never reads the tables. On, every rank's icon
skill must be a buff row the shard knows, so a client is never sent one it
cannot draw. stateDir is the shard's authority directory, in which the
rank keeps its XP; "" keeps it in memory only.
================
*/
func (rt *Runtime) ConfigurePvpRank(dir, stateDir string) error {
	table, err := pvprank.FromEnv(dir, enterworld.ReadTextdataFile)
	if err != nil || table == nil {
		return err
	}
	skills := table.Skills()
	for skill := range skills {
		if rt.deps.SkillData() == nil {
			return fmt.Errorf("pvprank: icon skill %d: skill data unavailable", skill)
		}
		if row, known := rt.deps.SkillData().SkillByID(skill); !known || row.Group == 0 {
			return fmt.Errorf("pvprank: %s names skill %d, which is no usable buff row of skilldata", pvprank.RankTableFile, skill)
		}
	}
	if stateDir != "" {
		stateDir = filepath.Join(stateDir, pvpRankStateDir)
	}
	records, err := pvprank.OpenRecords(stateDir)
	if err != nil {
		return err
	}
	rt.pvpRank = &pvpRankRuntime{table: table, records: records, ledger: pvprank.NewLedger(), skills: skills}
	return nil
}

/*
================
Runtime.PvpRankOn
================
*/
func (rt *Runtime) PvpRankOn() bool {
	return rt.pvpRank != nil
}

/*
================
Runtime.FlushPvpRank

Writes the XP that is not yet in the file. Called when the shard stops.
================
*/
func (rt *Runtime) FlushPvpRank() {
	if rt.pvpRank == nil {
		return
	}
	if err := rt.pvpRank.records.Flush(rt.Now().UnixMilli(), true); err != nil {
		log.WithError(err).Error("pvprank: the XP could not be written at shutdown")
	}
}

/*
================
pvpRankRecordKey

The name the records know a character by: a rename keeps the XP.
================
*/
func pvpRankRecordKey(division string, c *enterworld.Character) string {
	return division + ":" + strconv.FormatInt(c.ID, 10)
}

/*
================
pvpRankMark

The name the ledger knows a character by.
================
*/
func pvpRankMark(division string, c *enterworld.Character) pvprank.Key {
	return pvprank.Key{Division: division, GID: enterworld.ObjectIDForCharacter(c)}
}

/*
================
Runtime.pvpRankUnlocked
================
*/
func (rt *Runtime) pvpRankUnlocked(c *enterworld.Character) bool {
	return rewardLevel(c) >= int64(rt.pvpRank.table.Rules.StartLevel)
}

/*
================
Runtime.notePvpRankHit

attacker damaged victim. Called for every strike of a player on a player;
a mark is all it leaves.
================
*/
func (rt *Runtime) notePvpRankHit(division string, victim, attacker *enterworld.Character, now int64) {
	if rt.pvpRank == nil || victim == nil || attacker == nil {
		return
	}
	rt.pvpRank.ledger.NoteHit(pvpRankMark(division, victim), pvpRankMark(division, attacker), now)
}

/*
================
Runtime.notePvpRankHelp

helper cast a helping skill (a heal, a cure, a buff, a heal over time, a
movement skill) on helped.
================
*/
func (rt *Runtime) notePvpRankHelp(division string, helper, helped *enterworld.Character, now int64) {
	if rt.pvpRank == nil || helper == nil || helped == nil {
		return
	}
	rt.pvpRank.ledger.NoteHelp(pvpRankMark(division, helped), pvpRankMark(division, helper), now)
}

/*
================
Runtime.notePvpRankHelpGID

notePvpRankHelp for a lane that holds object ids.
================
*/
func (rt *Runtime) notePvpRankHelpGID(division string, helper, helped uint32, now int64) {
	if rt.pvpRank == nil || helper == 0 || helped == 0 {
		return
	}
	rt.pvpRank.ledger.NoteHelp(pvprank.Key{Division: division, GID: helped}, pvprank.Key{Division: division, GID: helper}, now)
}

/*
================
Runtime.pvpRankKillInDoor

Inside the fatal hit's door: writes the kill down for the tick when it is
one the rank pays. kill.kind already says where it happened: a match and
a zone are the special worlds, the job is its own kind, and everything
else (a cape, a murder, a guild war) pays nothing. What the killer earns
is judged here: the open world's brake, then the kill's worth by both
players' ranks now. A kill worth something counts for the killer's
achievements in this same door.
================
*/
func (rt *Runtime) pvpRankKillInDoor(division string, killer, victim *enterworld.Character, kill playerKill, now int64) {
	if rt.pvpRank == nil || killer.ID == victim.ID {
		return
	}
	open := false
	switch kill.kind {
	case pk.DeathJob:
		open = true
	case pk.DeathSpecialWorld:
		// A special world is a zone or a match; a match has no brake.
		_, open = rt.pvpZoneOpponents(division, killer, victim, now)
	default:
		return
	}
	rules := rt.pvpRank.table.Rules
	if !rt.pvpRankUnlocked(killer) || kill.victimLevel < int64(rules.StartLevel) {
		return
	}
	xp := int64(0)
	if !open || rt.pvpRank.ledger.Pays(pvpRankMark(division, killer), pvpRankMark(division, victim), false, now, rules.BrakeMs, rules.BrakeKills) {
		killerRank := rt.pvpRank.table.RankOf(rt.pvpRank.records.XP(pvpRankRecordKey(division, killer))).Number
		victimRank := rt.pvpRank.table.RankOf(rt.pvpRank.records.XP(pvpRankRecordKey(division, victim))).Number
		xp = rules.KillXP(killerRank, victimRank)
	}
	rt.pvpRankQueue(pvpRankKill{division: division, killer: killer.Name, victim: victim.ID, victimLevel: kill.victimLevel,
		target: enterworld.ObjectIDForCharacter(victim), open: open, xp: xp})
	if xp > 0 {
		rt.countAchievementPvpKillInDoor(division, killer, now)
	}
}

/*
================
Runtime.pvpRankCosKilledInDoor

Inside the owner's door, when his vehicle or transport dies of a player's
blow: writes it down for the tick, which judges whether the two were
opponents.
================
*/
func (rt *Runtime) pvpRankCosKilledInDoor(o *cosAbnormalOwner, transport bool) {
	if rt.pvpRank == nil || o.winnerName == "" || o.c == nil || o.pet == nil || o.winnerName == o.c.Name {
		return
	}
	kind := pvprank.GainVehicle
	if transport {
		kind = pvprank.GainTransport
	}
	rt.pvpRankQueue(pvpRankKill{division: o.division, killer: o.winnerName, victim: o.c.ID, victimLevel: rewardLevel(o.c),
		target: o.pet.GID, cos: kind, open: true})
}

/*
================
Runtime.pvpRankQueue
================
*/
func (rt *Runtime) pvpRankQueue(kill pvpRankKill) {
	rt.pvpRank.mu.Lock()
	rt.pvpRank.pending = append(rt.pvpRank.pending, kill)
	rt.pvpRank.mu.Unlock()
}

/*
================
Runtime.advancePvpRank

One tick: pays the kills and the match bonuses written down since the last
one, looks at the
online players whose turn it is (pvprank_buff.go), and lets the ledger and
the records do their housekeeping.
================
*/
func (rt *Runtime) advancePvpRank(now int64) {
	if rt.pvpRank == nil {
		return
	}
	rt.pvpRank.mu.Lock()
	pending, bonuses := rt.pvpRank.pending, rt.pvpRank.bonuses
	rt.pvpRank.pending, rt.pvpRank.bonuses = nil, nil
	rt.pvpRank.mu.Unlock()
	for _, bonus := range bonuses {
		unlock := rt.lockDivision(bonus.division)
		rt.pvpRankSettleBonus(bonus)
		unlock()
	}
	for _, kill := range pending {
		unlock := rt.lockDivision(kill.division)
		rt.pvpRankSettle(kill, now)
		unlock()
	}
	rt.advancePvpRankPresence(now)
	rules := rt.pvpRank.table.Rules
	rt.pvpRank.ledger.Prune(now, rules.AssistMs, rules.BrakeMs)
	if err := rt.pvpRank.records.Flush(now, false); err != nil {
		log.WithError(err).Warn("pvprank: the XP could not be written; it stands in memory and is tried again")
	}
}

/*
================
Runtime.pvpRankSettle

Pays one kill, under its division's lock.
================
*/
func (rt *Runtime) pvpRankSettle(kill pvpRankKill, now int64) {
	killer := rt.findCharacter(kill.division, kill.killer)
	victim := rt.findCharacterByID(kill.division, kill.victim)
	if killer == nil || victim == nil || killer.ID == victim.ID {
		return
	}
	rules, ledger := rt.pvpRank.table.Rules, rt.pvpRank.ledger
	killerMark, victimMark := pvpRankMark(kill.division, killer), pvpRankMark(kill.division, victim)
	if kill.cos != "" {
		rt.pvpRankSettleCos(kill, killer, victim, now)
		return
	}
	// The kill's door judged the brake and the worth (pvpRankKillInDoor).
	rt.pvpRankPay(kill.division, killer, kill.xp, pvprank.GainKill, kill.target)
	if rules.AssistXP == 0 {
		return
	}
	// One assist a player: whoever is paid for a hit or a helping cast is
	// not paid again as a party member.
	paid := map[uint32]bool{killerMark.GID: true, victimMark.GID: true}
	for _, helper := range ledger.Assistants(victimMark, killerMark, now, rules.AssistMs) {
		c := rt.findCharacterByGid(kill.division, helper.GID)
		if c == nil || paid[helper.GID] || !rt.pvpRankUnlocked(c) {
			continue
		}
		paid[helper.GID] = true
		rt.pvpRankPay(kill.division, c, rules.AssistXP, pvprank.GainAssist, kill.target)
	}
	party := rt.rewardPartyOf(kill.division, killerMark.GID)
	if party == nil || rules.PartyUnits <= 0 {
		return
	}
	at := rt.liveSpawn(simulation.WorldKey(kill.division, victim.Name), victim, now)
	for _, gid := range party.Members {
		if paid[gid] {
			continue
		}
		c := rt.findCharacterByGid(kill.division, gid)
		if c == nil || !rt.pvpRankUnlocked(c) || domain.CharacterWorldInstance(c) != domain.CharacterWorldInstance(victim) {
			continue
		}
		from := rt.liveSpawn(simulation.WorldKey(kill.division, c.Name), c, now)
		if !worldgeom.SamePlane(from.RegionID, at.RegionID) || simulation.WorldDistance2D(from, at) > rules.PartyUnits {
			continue
		}
		paid[gid] = true
		rt.pvpRankPay(kill.division, c, rules.AssistXP, pvprank.GainParty, kill.target)
	}
}

/*
================
Runtime.pvpRankSettleCos

A killed vehicle or transport pays its killer when he and the owner are
opponents of the open world: opposing job suits, or opponents of a zone.
Both need the start level; the brake counts per owner, apart from the
kills of the owner himself.
================
*/
func (rt *Runtime) pvpRankSettleCos(kill pvpRankKill, killer, owner *enterworld.Character, now int64) {
	rules := rt.pvpRank.table.Rules
	if !rt.pvpRankUnlocked(killer) || !rt.pvpRankUnlocked(owner) {
		return
	}
	if !hostileJobs(enterworld.DressedJob(killer), enterworld.DressedJob(owner)) {
		if _, hostile := rt.pvpZoneOpponents(kill.division, killer, owner, now); !hostile {
			return
		}
	}
	xp := rules.VehicleXP
	if kill.cos == pvprank.GainTransport {
		xp = rules.TransportXP
	}
	if xp == 0 || !rt.pvpRank.ledger.Pays(pvpRankMark(kill.division, killer), pvpRankMark(kill.division, owner), true, now, rules.BrakeMs, rules.BrakeKills) {
		return
	}
	rt.pvpRankPay(kill.division, killer, xp, kill.cos, kill.target)
}

/*
================
Runtime.pvpRankPay

Pays xp to c and tells him: his new standing and the gain to show at
target. A new rank is logged and handed to the achievements (port-only,
achievements_deeds.go); his icon follows on his next look
(pvprank_buff.go).
================
*/
func (rt *Runtime) pvpRankPay(division string, c *enterworld.Character, xp int64, kind string, target uint32) {
	if xp <= 0 {
		return
	}
	before, after := rt.pvpRank.records.Add(pvpRankRecordKey(division, c), c.Name, xp)
	state := rt.pvpRank.table.State(int(rewardLevel(c)), after)
	state.Gain = &pvprank.Gain{ID: rt.pvpRank.gains.Add(1), Target: target, XP: xp, Kind: kind}
	if was := rt.pvpRank.table.RankOf(before).Number; was != state.Rank {
		log.WithFields(log.Fields{"division": division, "character": c.Name, "rank": state.Rank, "xp": after}).Info("pvprank: new rank")
		if entry, online := rt.pvpRank.present.Load(simulation.WorldKey(division, c.Name)); online {
			entry.(*pvpRankPresence).nextCheck = 0
		}
		rt.noteAchievementRankRose(division, c)
	}
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, []wire.Frame{{Opcode: pvprank.OpState, Payload: pvprank.EncodeState(state)}})
	}
}

/*
================
Runtime.pvpRankStateFrame

c's standing as he is told it, without a gain.
================
*/
func (rt *Runtime) pvpRankStateFrame(division string, c *enterworld.Character) wire.Frame {
	xp := rt.pvpRank.records.XP(pvpRankRecordKey(division, c))
	return wire.Frame{Opcode: pvprank.OpState, Payload: pvprank.EncodeState(rt.pvpRank.table.State(int(rewardLevel(c)), xp))}
}

/*
================
Runtime.PvpRankEntryFrames

What a character entering the world is told: his standing. He is also put
on the list of online players the tick looks at.
================
*/
func (rt *Runtime) PvpRankEntryFrames(division string, c *enterworld.Character) []enterworld.Packet {
	if rt.pvpRank == nil || c == nil {
		return nil
	}
	rt.pvpRank.present.Store(simulation.WorldKey(division, c.Name),
		&pvpRankPresence{division: division, name: c.Name, unlocked: rt.pvpRankUnlocked(c)})
	frame := rt.pvpRankStateFrame(division, c)
	return []enterworld.Packet{enterworld.NewPacket(frame.Opcode, frame.Payload)}
}
