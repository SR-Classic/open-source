/*
===========================================================================

pvpzonerun.go - the timed team run into a zone (port-only, not native)

A zone with a run row (world/pvpzone/run.go) is opened through one teleport
gate. The original gate moves the player who asked. This gate moves a team:

  - Only the master of a party of the row's exact size starts a run. Every
    member must be of the row's level, alive, in town and close to the
    master, and busy with nothing: no job suit, no ride or transport, no
    stall or trade, no battle, no teleport, no event sign-up, no party
    matching entry, no grab pet out where the zone forbids them, and no cooldown from an earlier
    run. One failing member refuses the start, and
    the whole party reads who and why.
  - The master pays the fee once every member has passed.
  - The team is put together at one start point, drawn by chance, and
    arrives untouchable for the teleport grace.
  - From then on the run's team, not the party, says who is on whose side:
    members do not fight each other and show one team number.
  - A member's run ends when he leaves the zone alive, when he dies there,
    and when the run's time is over, which kills him where he stands. A
    cooldown starts at that moment and keeps him from the next run.
  - Each kill of an opponent is counted for the killer's run, and his team
    reads the count; a member reads his own when his run ends.

Runs and cooldowns live in this process only: an ended server ends every
run (pvpzonepresence.go sends its members home) and forgets the cooldowns.

Unset, rt.PvpZones is nil and none of this runs.

===========================================================================
*/

package action

import (
	"fmt"
	"sort"
	"sync"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/pvpzone"
	"opensro.online/server/internal/game/world/simulation"
)

// The portal answers a refused start uses: the client's own "I am busy"
// and "not enough money" lines. The reason itself rides in a notice.
const (
	pvpZoneRunRefused uint8 = 0x0b
	pvpZoneRunNoGold  uint8 = 0x07
)

// pvpZoneRunReach is how far from the master a member may stand at the
// start, in world units: the town square around the gate.
const pvpZoneRunReach = 500

// pvpZoneRunSpacing sets the members a few steps apart at the start point.
const pvpZoneRunSpacing = 12

// pvpZoneRunSecondMs turns a row's seconds into the clock's unit.
const pvpZoneRunSecondMs = 1000

// pvpZoneRunWarnings are the seconds before the end at which a member is
// told how long he has left, longest first.
var pvpZoneRunWarnings = [...]int64{1800, 900, 600, 300, 60, 30, 10}

/*
================
pvpZoneRuns

Who is in a run, and who waits for the next one. One owner for every
division: a key names its division.
================
*/
type pvpZoneRuns struct {
	mu        sync.Mutex
	next      uint64
	members   map[string]pvpZoneRunMember
	cooldowns map[string]int64
	// cooldownZones names the zone each cooldown was earned in.
	cooldownZones map[string]string
}

/*
================
pvpZoneRunMember

One member's place in a run: who he is, the zone, the run's number and the
moment his time is over.
================
*/
type pvpZoneRunMember struct {
	division, name string
	zone           string
	run            uint64
	endsAtMs       int64
	// warned is how many of pvpZoneRunWarnings the member has read.
	warned int
	// kills is how many opponents the member has killed in this run.
	kills int
}

/*
================
member
================
*/
func (runs *pvpZoneRuns) member(key string) (pvpZoneRunMember, bool) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	member, in := runs.members[key]
	return member, in
}

/*
================
begin

Opens a run and returns its number.
================
*/
func (runs *pvpZoneRuns) begin() uint64 {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	runs.next++
	return runs.next
}

/*
================
join
================
*/
func (runs *pvpZoneRuns) join(key string, member pvpZoneRunMember) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	if runs.members == nil {
		runs.members = map[string]pvpZoneRunMember{}
	}
	runs.members[key] = member
}

/*
================
end

Ends key's run, if it has one, and starts its cooldown.
================
*/
func (runs *pvpZoneRuns) end(key string, cooldownUntilMs int64) (pvpZoneRunMember, bool) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	member, in := runs.members[key]
	if !in {
		return pvpZoneRunMember{}, false
	}
	delete(runs.members, key)
	if runs.cooldowns == nil {
		runs.cooldowns = map[string]int64{}
	}
	runs.cooldowns[key] = cooldownUntilMs
	if runs.cooldownZones == nil {
		runs.cooldownZones = map[string]string{}
	}
	runs.cooldownZones[key] = member.zone
	return member, true
}

/*
================
cooldownZone

The zone key's cooldown was earned in, "" when it has none.
================
*/
func (runs *pvpZoneRuns) cooldownZone(key string) string {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	return runs.cooldownZones[key]
}

/*
================
kill

Counts a kill for key and returns the member, the kills of his whole run
and its members still in it, in a stable order.
================
*/
func (runs *pvpZoneRuns) kill(key string) (killer pvpZoneRunMember, teamKills int, team []pvpZoneRunMember, in bool) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	killer, in = runs.members[key]
	if !in {
		return pvpZoneRunMember{}, 0, nil, false
	}
	killer.kills++
	runs.members[key] = killer
	for _, member := range runs.members {
		if member.run == killer.run {
			teamKills += member.kills
			team = append(team, member)
		}
	}
	sort.Slice(team, func(i, j int) bool { return team[i].name < team[j].name })
	return killer, teamKills, team, true
}

/*
================
cooldownLeftMs

How long key still waits, 0 when it may start.
================
*/
func (runs *pvpZoneRuns) cooldownLeftMs(key string, now int64) int64 {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	until, waiting := runs.cooldowns[key]
	if !waiting {
		return 0
	}
	if until <= now {
		delete(runs.cooldowns, key)
		delete(runs.cooldownZones, key)
		return 0
	}
	return until - now
}

/*
================
due

The members whose time is over, and those who are owed the next warning
(marked as warned here), each in a stable order.
================
*/
func (runs *pvpZoneRuns) due(now int64) (over, warn []pvpZoneRunMember) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	for key, member := range runs.members {
		if member.endsAtMs <= now {
			over = append(over, member)
			continue
		}
		step := member.warned
		for step < len(pvpZoneRunWarnings) && member.endsAtMs-now <= pvpZoneRunWarnings[step]*pvpZoneRunSecondMs {
			step++
		}
		if step != member.warned {
			member.warned = step
			runs.members[key] = member
			warn = append(warn, member)
		}
	}
	for _, list := range [][]pvpZoneRunMember{over, warn} {
		sort.Slice(list, func(i, j int) bool {
			if list[i].division != list[j].division {
				return list[i].division < list[j].division
			}
			return list[i].name < list[j].name
		})
	}
	return over, warn
}

/*
================
inPvpZoneRun
================
*/
func (rt *Runtime) inPvpZoneRun(division string, c *enterworld.Character) bool {
	_, in := rt.pvpZoneRuns.member(simulation.WorldKey(division, c.Name))
	return in
}

/*
================
PvpZoneRunHoldsParty

The party lane's membership lock, and the party matching board's: a member
of a run neither leaves his party nor is put out of it, takes part in no
invitation and registers no matching entry, and is told so. Without zones
nobody is held.
================
*/
func (rt *Runtime) PvpZoneRunHoldsParty(division, name string) bool {
	if rt.PvpZones == nil {
		return false
	}
	if _, in := rt.pvpZoneRuns.member(simulation.WorldKey(division, name)); !in {
		return false
	}
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, name, []wire.Frame{wire.NotificationFrame("The party cannot change during a run.")})
	}
	return true
}

/*
================
pvpZoneRunGateNpc

Whether npc is the teleporter a run is started at: one of its destinations
is a run's gate. Without zones no NPC is.
================
*/
func (rt *Runtime) pvpZoneRunGateNpc(npc simulation.NpcDef) bool {
	if rt.PvpZones == nil || rt.portals == nil {
		return false
	}
	source, known := rt.portals.sources[npc.RefObjID]
	if !known {
		return false
	}
	for link := range rt.portals.links {
		if link[0] != source {
			continue
		}
		if _, _, starts := rt.PvpZones.RunByGate(rt.portals.destinations[link[1]].code); starts {
			return true
		}
	}
	return false
}

/*
================
samePvpZoneRun

Whether a and b are members of one run.
================
*/
func (rt *Runtime) samePvpZoneRun(division string, a, b *enterworld.Character) bool {
	first, in := rt.pvpZoneRuns.member(simulation.WorldKey(division, a.Name))
	if !in {
		return false
	}
	second, in := rt.pvpZoneRuns.member(simulation.WorldKey(division, b.Name))
	return in && first.run == second.run
}

/*
================
endPvpZoneRun

Ends c's run, however it ended, and starts the cooldown of its zone: the
clock's icon gives way to the cooldown's (pvpzonerunbuff.go). The caller
holds c's door.
================
*/
func (rt *Runtime) endPvpZoneRun(division string, c *enterworld.Character) {
	if rt.PvpZones == nil || c == nil {
		return
	}
	key := simulation.WorldKey(division, c.Name)
	member, in := rt.pvpZoneRuns.member(key)
	if !in {
		return
	}
	rt.endPvpZoneRunKey(key, member.zone)
	run, _ := rt.PvpZones.Run(member.zone)
	now := rt.Now().UnixMilli()
	public, actor := rt.pvpZoneRunBuffInDoor(division, c, run.ClockSkill, 0, now)
	waiting, _ := rt.pvpZoneRunBuffInDoor(division, c, run.CooldownSkill, int64(run.CooldownSeconds)*pvpZoneRunSecondMs, now)
	rt.publishPvpZoneRunBuff(division, c.Name, append(public, waiting...), actor)
}

/*
================
endPvpZoneRunKey
================
*/
func (rt *Runtime) endPvpZoneRunKey(key, zone string) {
	run, _ := rt.PvpZones.Run(zone)
	member, ended := rt.pvpZoneRuns.end(key, rt.Now().UnixMilli()+int64(run.CooldownSeconds)*pvpZoneRunSecondMs)
	if !ended || rt.PushCharacterFrames == nil {
		return
	}
	rt.PushCharacterFrames(member.division, member.name, []wire.Frame{wire.NotificationFrame(
		fmt.Sprintf("Your run is over. Kills: %d.", member.kills))})
}

/*
================
pvpZoneRunKillInDoor

A kill's count: the killer of an opponent, when he is in a run, has it
added, and his run reads who killed whom and how the count stands.
================
*/
func (rt *Runtime) pvpZoneRunKillInDoor(division string, killer, victim *enterworld.Character, now int64) {
	if _, hostile := rt.pvpZoneOpponents(division, killer, victim, now); !hostile {
		return
	}
	member, teamKills, team, in := rt.pvpZoneRuns.kill(simulation.WorldKey(division, killer.Name))
	if !in || rt.PushCharacterFrames == nil {
		return
	}
	notice := wire.NotificationFrame(fmt.Sprintf("%s killed %s. Kills this run: %d. Squad kills: %d.", killer.Name, victim.Name, member.kills, teamKills))
	for _, mate := range team {
		rt.PushCharacterFrames(mate.division, mate.name, []wire.Frame{notice})
	}
}

/*
================
pvpZoneRunLeftInDoor

Called wherever a character is placed: a member that now stands outside
its run's zone has left the run.
================
*/
func (rt *Runtime) pvpZoneRunLeftInDoor(division string, c *enterworld.Character, zoneNow string) {
	if member, in := rt.pvpZoneRuns.member(simulation.WorldKey(division, c.Name)); in && member.zone != zoneNow {
		rt.endPvpZoneRun(division, c)
	}
}

/*
================
startPvpZoneRun

The gate's answer under the division lock: every refusal names its
reason to the whole party; a start pays the fee and moves the team.
================
*/
func (rt *Runtime) startPvpZoneRun(division string, master *enterworld.Character, zone string, run pvpzone.Run) OpResult {
	now := rt.Now().UnixMilli()
	team, reason := rt.pvpZoneRunTeam(division, master, run, now)
	if reason == "" && rt.PvpZones.Rule(zone).NoPickPet {
		// What the zone forbids inside is not brought along from outside.
		for _, member := range team {
			if rt.pickPetOut(member) {
				reason = member.Name + " has a pick pet out."
				break
			}
		}
	}
	if reason != "" {
		notice := wire.NotificationFrame(reason)
		for _, member := range team {
			if member != master && rt.PushCharacterFrames != nil {
				rt.PushCharacterFrames(division, member.Name, []wire.Frame{notice})
			}
		}
		refusal := portalFailure(pvpZoneRunRefused)
		refusal.Frames = append(refusal.Frames, notice)
		return refusal
	}
	if goldOf(master) < run.Fee {
		return portalFailure(pvpZoneRunNoGold)
	}
	paid := rt.deps.Update(master, "pvp-zone-run-fee", func() bool {
		if goldOf(master) < run.Fee {
			return false
		}
		setGold(master, goldOf(master)-run.Fee)
		return true
	})
	if !paid {
		return portalFailure(pvpZoneRunNoGold)
	}
	point := run.Points[0]
	if rt.DropRoll != nil {
		if draw, err := rt.DropRoll(); err == nil {
			point = run.Points[int(draw%uint32(len(run.Points)))]
		}
	}
	number := rt.pvpZoneRuns.begin()
	endsAt := now + int64(run.Seconds)*pvpZoneRunSecondMs
	moved := 0
	for i, member := range team {
		key := simulation.WorldKey(division, member.Name)
		// The member joins before the move, so the placement stamps the
		// run's team number; a member that could not be moved leaves again.
		rt.pvpZoneRuns.join(key, pvpZoneRunMember{division: division, name: member.Name, zone: zone, run: number, endsAtMs: endsAt})
		// The clock is put on before the move, so the arrival shows it.
		rt.setPvpZoneRunBuff(division, member, run.ClockSkill, int64(run.Seconds)*pvpZoneRunSecondMs)
		spawn := simulation.Spawn{RegionID: point.Region, X: point.X + float64(i)*pvpZoneRunSpacing, Y: point.Y, Z: point.Z}
		if !rt.relocateCharacter(division, member, "pvp-zone-run", func() (travelPoint, bool) {
			return travelPoint{spawn: spawn, world: instance.ID(domain.DefaultWorldInstance)}, true
		}) {
			rt.pvpZoneRuns.end(key, 0)
			rt.setPvpZoneRunBuff(division, member, run.ClockSkill, 0)
			continue
		}
		rt.PushCharacterFrames(division, member.Name, []wire.Frame{wire.NotificationFrame(
			fmt.Sprintf("The run has begun. Leave through an exit within %d minutes, or you die.", run.Seconds/60))})
		moved++
	}
	if moved == 0 {
		// Nobody arrived: the run never took place and costs nothing.
		rt.deps.Update(master, "pvp-zone-run-refund", func() bool {
			setGold(master, goldOf(master)+run.Fee)
			return true
		})
		return portalFailure(pvpZoneRunRefused)
	}
	return OpResult{Frames: []wire.Frame{goldFrame(master)}}
}

/*
================
pvpZoneRunTeam

The master's party as the run's team, or the reason it may not start. The
party is returned in both cases so a refusal can reach every member.
================
*/
func (rt *Runtime) pvpZoneRunTeam(division string, master *enterworld.Character, run pvpzone.Run, now int64) ([]*enterworld.Character, string) {
	gid := enterworld.ObjectIDForCharacter(master)
	party := rt.rewardPartyOf(division, gid)
	if party == nil || party.LeaderID != gid || len(party.Members) != run.TeamSize {
		return []*enterworld.Character{master}, fmt.Sprintf("Only the master of a party of exactly %d can open this gate.", run.TeamSize)
	}
	team := make([]*enterworld.Character, 0, len(party.Members))
	for _, member := range party.Members {
		if c := rt.findCharacterByGid(division, member); c != nil {
			team = append(team, c)
		}
	}
	if len(team) != run.TeamSize {
		return team, "A member of the party is not here."
	}
	at := rt.liveSpawn(simulation.WorldKey(division, master.Name), master, now)
	for _, member := range team {
		if reason := rt.pvpZoneRunUnready(division, member, at, run, now); reason != "" {
			return team, member.Name + " " + reason
		}
	}
	return team, ""
}

/*
================
pvpZoneRunUnready

Why one member keeps the run from starting, "" when he is ready. The line
follows the member's name.
================
*/
func (rt *Runtime) pvpZoneRunUnready(division string, c *enterworld.Character, master simulation.Spawn, run pvpzone.Run, now int64) string {
	key := simulation.WorldKey(division, c.Name)
	if left := rt.pvpZoneRuns.cooldownLeftMs(key, now); left > 0 {
		return fmt.Sprintf("must wait %d more minute(s) before the next run.", (left+59999)/60000)
	}
	if _, in := rt.pvpZoneRuns.member(key); in {
		return "is already in a run."
	}
	at := rt.liveSpawn(key, c, now)
	switch {
	case c.DeletePending || !enterworld.CharacterAlive(c):
		return "is dead."
	case rewardLevel(c) < int64(run.Level):
		return fmt.Sprintf("is not level %d.", run.Level)
	case domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance || !rt.inTown(division, c):
		return "is not in town."
	case !samePlaneAdjacent(master, at) || areaDistance(master, at) > pvpZoneRunReach:
		return "is too far from the gate."
	case rt.jobDressed(c) || enterworld.DressedJob(c) != 0:
		return "is in job mode."
	case rt.characterRiding(division, c) || rt.hasSummonedTransportCOS(c):
		return "is riding or has a transport out."
	case rt.Stalls != nil && rt.Stalls.Keeping(division, c.Name):
		return "has a stall open."
	case rt.Exchanges != nil && rt.Exchanges.Trading(division, c.Name):
		return "is trading."
	case rt.PartyMatchListed != nil && rt.PartyMatchListed(division, c.Name):
		return "has a party matching entry open."
	case inBattleState(c, now):
		return "is in battle."
	case c.BerserkUntilMs > now:
		return "is in berserk."
	case c.NativeTeleportMode != 0 || rt.hasOpenSkillCast(division, c.Name):
		return "is casting or teleporting."
	case rt.flagWarRegistered(division, c.Name) || rt.sookRun(division, c) != nil:
		return "is signed up for an event."
	}
	return ""
}

/*
================
pickPetOut

Whether c has a grab pet summoned.
================
*/
func (rt *Runtime) pickPetOut(c *enterworld.Character) bool {
	for _, pet := range c.Companions() {
		if pet == nil || !pet.Summoned {
			continue
		}
		if ref, valid := rt.cosReference(pet); valid && ref.TidWord>>11 == domain.PickupPetBand {
			return true
		}
	}
	return false
}

/*
================
advancePvpZoneRuns

The tick lane: a member whose time is over dies where he stands, as the
zone's deaths do, and those around him see it. Before that he is told how
long he has left. A member who is no longer alive in the zone only loses
his place.
================
*/
func (rt *Runtime) advancePvpZoneRuns(nowMs int64) {
	if rt.PvpZones == nil || rt.PushCharacterFrames == nil {
		return
	}
	over, warn := rt.pvpZoneRuns.due(nowMs)
	for _, member := range warn {
		left := (member.endsAtMs - nowMs + pvpZoneRunSecondMs - 1) / pvpZoneRunSecondMs
		line := fmt.Sprintf("%d seconds left to leave.", left)
		if left >= 60 {
			line = fmt.Sprintf("%d minutes left to leave.", left/60)
		}
		rt.PushCharacterFrames(member.division, member.name, []wire.Frame{wire.NotificationFrame(line)})
	}
	for _, member := range over {
		rt.expirePvpZoneRunInDivision(member, nowMs)
	}
}

/*
================
expirePvpZoneRunInDivision
================
*/
func (rt *Runtime) expirePvpZoneRunInDivision(member pvpZoneRunMember, nowMs int64) {
	division := member.division
	unlock := rt.lockDivision(division)
	defer unlock()
	key := simulation.WorldKey(division, member.name)
	if current, in := rt.pvpZoneRuns.member(key); !in || current.run != member.run {
		return
	}
	c := rt.findCharacter(division, member.name)
	if c == nil || c.DeletePending || !enterworld.CharacterAlive(c) || rt.pvpZoneAt(division, c, nowMs) != member.zone {
		rt.endPvpZoneRunKey(key, member.zone)
		return
	}
	var public []wire.Frame
	rt.deps.Update(c, "pvp-zone-run-over", func() bool {
		public = rt.pvpZoneFallInDoor(division, c, nowMs)
		return true
	})
	// The fall ends the run through the death hook; a fall that did not
	// reach it must not leave the member in a run that is over.
	rt.endPvpZoneRunKey(key, member.zone)
	rt.PushCharacterFrames(division, c.Name, append(append([]wire.Frame{}, public...), wire.NotificationFrame("Your time is over.")))
	if len(public) != 0 && rt.PushDivisionPeerFrames != nil {
		rt.PushDivisionPeerFrames(division, c.Name, public)
	}
}
