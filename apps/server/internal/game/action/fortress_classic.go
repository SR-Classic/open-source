/*
===========================================================================

fortress_classic.go - SR:Classic's own fortress war rules

Port-only, not native, each off by default:

  - SRO_SR_CLASSIC_FORTRESS_CAPTURE_EXPELS: when the fort stone falls,
    the attackers the capture sends away go to one of the field's
    teleporters into that fortress (out of the fortress world, so without
    the war suit) instead of the fortress's own gate inside it. The
    five-minute entry wait the capture starts then really keeps them out.
  - SRO_SR_CLASSIC_FORTRESS_NO_RIDING: while the war runs nobody summons
    or mounts a horse or a vehicle inside a fortress world, and nobody
    enters one mounted.
  - SRO_SR_CLASSIC_FORTRESS_NO_BERSERK: while the war runs berserk is
    refused inside a fortress world.
  - SRO_SR_CLASSIC_FORTRESS_STONE_STANDINGS: while the fortress heart is
    being struck, everyone in the fortress is sent every second which
    guilds lead its damage and how much of its life each has taken, the guild that would take the fortress
    first; the client shows it in its fortress war guide.

===========================================================================
*/
package action

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/fortress"
	"opensro.online/server/internal/game/world/instance"
)

const (
	EnvFortressCaptureExpels = "SRO_SR_CLASSIC_FORTRESS_CAPTURE_EXPELS"
	EnvFortressNoRiding      = "SRO_SR_CLASSIC_FORTRESS_NO_RIDING"
	EnvFortressNoBerserk     = "SRO_SR_CLASSIC_FORTRESS_NO_BERSERK"
	EnvFortressStoneStanding = "SRO_SR_CLASSIC_FORTRESS_STONE_STANDINGS"

	fortressRidingLine  = "Horses and vehicles cannot be used in a fortress war."
	fortressBerserkLine = "Berserk cannot be used in a fortress war."

	// stoneStandingsEveryMs spaces the standings lines; stoneStandingsRows
	// is how many guilds one line names.
	stoneStandingsEveryMs = 1000
	stoneStandingsRows    = 3
)

/*
================
FortressClassicRules

The three switches as the runtime holds them. The zero value is native.
================
*/
type FortressClassicRules struct {
	CaptureExpels bool
	NoRiding      bool
	NoBerserk     bool
	StoneStanding bool
}

/*
================
FortressClassicRulesFromEnv
================
*/
func FortressClassicRulesFromEnv() FortressClassicRules {
	on := func(name string) bool {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
		case "on", "1", "true":
			return true
		}
		return false
	}
	return FortressClassicRules{
		CaptureExpels: on(EnvFortressCaptureExpels),
		NoRiding:      on(EnvFortressNoRiding),
		NoBerserk:     on(EnvFortressNoBerserk),
		StoneStanding: on(EnvFortressStoneStanding),
	}
}

/*
================
inFortressWar

Whether the character stands in a fortress world while the war runs.
================
*/
func (rt *Runtime) inFortressWar(division string, c *enterworld.Character) bool {
	if rt.Fortresses == nil || c == nil || !rt.Fortresses.WarActive(division) {
		return false
	}
	definition, ok := instance.Lookup(instance.ID(domain.CharacterWorldInstance(c)).Definition())
	return ok && definition.Siege()
}

/*
================
fortressBarsRiding / fortressBarsBerserk
================
*/
func (rt *Runtime) fortressBarsRiding(division string, c *enterworld.Character) bool {
	return rt.FortressClassic.NoRiding && rt.inFortressWar(division, c)
}

func (rt *Runtime) fortressBarsBerserk(division string, c *enterworld.Character) bool {
	return rt.FortressClassic.NoBerserk && rt.inFortressWar(division, c)
}

/*
================
fortressBarsMountedEntry

Whether a war entry is refused because the entrant sits on a horse or a
vehicle; the entrant reads why.
================
*/
func (rt *Runtime) fortressBarsMountedEntry(division string, c *enterworld.Character) bool {
	if !rt.FortressClassic.NoRiding || c.ActiveCOS == nil || !c.ActiveCOS.Mounted {
		return false
	}
	if rt.PushCharacterFrames != nil {
		rt.PushCharacterFrames(division, c.Name, []wire.Frame{wire.NotificationFrame(fortressRidingLine)})
	}
	return true
}

/*
================
fortressFieldGate

One of the field's teleporters into the fortress (teleportbuilding's
fortress column names it, e.g. GATE_CH_FORT_GATE1 for FORTRESS_JANGAN),
picked as the capture picks its inside gate; the fortress's town gate
when the field has none.
================
*/
func (rt *Runtime) fortressFieldGate(record fortress.Record) (travelPoint, bool) {
	if rt.portals == nil {
		return travelPoint{}, false
	}
	var gates []portalDestination
	for _, d := range rt.portals.destinations {
		if d.fortressGate && d.siegeFortress == record.CodeName {
			gates = append(gates, d)
		}
	}
	if point, ok := rt.randomGate(gates); ok {
		return point, true
	}
	return rt.fortressTownGate(record.TownGate)
}

/*
================
announceStoneStandings

The tick's standings lines: for every fortress whose stone was struck
since its last line, the leading guilds' shares of the damage, told to
everyone in that fortress world.
================
*/
func (rt *Runtime) announceStoneStandings(nowMs int64) {
	if !rt.FortressClassic.StoneStanding || rt.PushCharacterFrames == nil {
		return
	}
	for key, rows := range rt.fortressStoneDamage.standings(nowMs, stoneStandingsEveryMs) {
		rt.tellStoneStandings(key, rows)
	}
}

/*
================
tellStoneStandings
================
*/
func (rt *Runtime) tellStoneStandings(key stoneDamageKey, rows []stoneDamageRow) {
	unlock := rt.lockDivision(key.division)
	defer unlock()
	world, known := rt.fortressWorlds()[key.fortress]
	if !known {
		return
	}
	line := stoneStandingsLine(rows, rt.fortressStoneDamage.lifeOf(key), func(guild int64) string { return rt.guildName(key.division, guild) })
	if line == "" {
		return
	}
	for _, c := range rt.worldResidents(key.division, world) {
		rt.PushCharacterFrames(key.division, c.Name, []wire.Frame{wire.FortressHeartNoticeFrame(line)})
	}
}

/*
================
stoneStandingsLine

"A 41%, B 12%, C 3%": the leading guilds by damage, each with the share
of the heart's full hit points it has taken (life), so the numbers also
say how far the heart is from falling; ties in first-hit order, guildless
damage as "no guild". Without a known life the shares are of the damage
dealt. Empty without damage.
================
*/
func stoneStandingsLine(rows []stoneDamageRow, life uint32, name func(int64) string) string {
	var total uint64
	for _, row := range rows {
		total += uint64(row.damage)
	}
	if total == 0 {
		return ""
	}
	measure := uint64(life)
	if measure == 0 {
		measure = total
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].damage > rows[j].damage })
	if len(rows) > stoneStandingsRows {
		rows = rows[:stoneStandingsRows]
	}
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		who := "no guild"
		if row.guild != 0 {
			who = name(row.guild)
		}
		parts = append(parts, fmt.Sprintf("%s %d%%", who, min(uint64(row.damage)*100/measure, 100)))
	}
	return strings.Join(parts, ", ")
}
