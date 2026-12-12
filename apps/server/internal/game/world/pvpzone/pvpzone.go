/*
===========================================================================

pvpzone.go - the shard's own free-for-all zones (port-only, not native)

Package pvpzone owns the tables an operator writes to make outdoor regions
a zone in which every player may attack every other player and a death
costs what the zone says. The original game has no such tables: who may
attack whom follows from capes, jobs, guild wars and the murderer rules
alone, and a death drops at most one item by chance. With SRO_PVP_ZONES on,
two players standing in the same zone are opponents unless they share a
party, and a zone's rules hold for its deaths (action/pvpzone.go). Unset
or "off" is native: no table is read.

The tables are data, not code, beside the other text tables:

	pvpzonedata.txt        service, zone, exp loss 0/1, kill reward,
	                       return region, return x, return y, return z,
	                       no scrolls 0/1, no resurrection 0/1, no pick pet 0/1,
	                       no berserk 0/1, corpse seconds, no logout 0/1
	pvpzoneregiondata.txt  service, zone, x from, x to, y from, y to
	pvpzonelootdata.txt    service, zone, item

The first table has one row per zone. Exp loss 1 lets a player killed by
an opponent lose experience as in an event world, 0 lets him keep it. The
kill reward is an item the killer of a player receives, one piece per
kill, or "xxx" for none. The return point is where a player who died in
the zone comes back to life; region 0 keeps the game's own choice. The
four cells after it are the zone's bans: no scrolls refuses return, Thief
Den and reverse return scrolls, a guild recall and a fortress return to a
player in the zone, and a reverse return or guild recall that would lead
into it; no resurrection lets nobody be revived where he
fell in the zone; no pick pet keeps grab pets from being summoned and from
picking up there; no berserk refuses the berserk state to a player in the
zone. Corpse seconds is how long a dead player may lie in the
zone before he is sent to the return point by himself; 0 leaves that to
the player. No logout shuts the way out through going offline: the logout
and restart request is refused in the zone, a connection that ends for
good there ends as a death on the spot, and a character that enters the
world alive inside the zone wakes at the return point without the items
of the loot list.

A row of the second table names a box of outdoor regions by their sector
columns (x) and rows (y), both ends included; a region id is
(y << 8) | x. Several rows may build one zone. A region belongs to at most
one zone.

The third table is the zone's loot list: every item of it that a player
carries in his bag falls to the ground when he dies in the zone, whatever
killed him. What he wears is never on the ground. The table is optional;
a zone without rows in it drops nothing of its own.

A row whose first cell is not "1" is out of service, as in the game's own
tables. Empty tables with the setting on change nothing.

===========================================================================
*/

package pvpzone

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

// EnvPvpZones names the setting: "on" or "off".
const EnvPvpZones = "SRO_PVP_ZONES"

// The tables in the text data directory.
const (
	ZoneTableFile   = "pvpzonedata.txt"
	RegionTableFile = "pvpzoneregiondata.txt"
	LootTableFile   = "pvpzonelootdata.txt"
)

// Row widths: the cells named in the file banner.
const (
	zoneTableColumns   = 14
	regionTableColumns = 6
	lootTableColumns   = 3
)

// maxCorpseSeconds bounds the corpse time: one day.
const maxCorpseSeconds = 86400

// noKillReward is the cell of a zone that pays its kills nothing.
const noKillReward = "xxx"

// An outdoor region's sector column and row. Row 128 and up is the dungeon
// plane, which has no sectors.
const (
	maxSectorColumn = 255
	maxSectorRow    = 127
)

/*
================
Point

A place in the open world: where a zone's dead come back to life.
================
*/
type Point struct {
	Region  uint16
	X, Y, Z float64
}

/*
================
Rule

What one zone's row says. A zero Rule is a zone that changes no death.
================
*/
type Rule struct {
	// ExpLoss lets a death in the zone cost experience: off, no death there
	// does, whoever or whatever dealt the blow (before
	// that only a kill by an opponent was spared).
	ExpLoss bool
	// KillReward is the item the killer of a player receives, "" for none.
	KillReward string
	// Return is where the zone's dead revive; HasReturn is false when the
	// game's own choice stands.
	Return    Point
	HasReturn bool
	// NoScrolls refuses return and reverse return scrolls in the zone and
	// a reverse return into it.
	NoScrolls bool
	// NoResurrection lets nobody be revived where he fell in the zone.
	NoResurrection bool
	// NoPickPet keeps grab pets out of use in the zone.
	NoPickPet bool
	// NoBerserk refuses the berserk state to a player in the zone.
	NoBerserk bool
	// CorpseSeconds is how long a corpse may lie in the zone before it is
	// sent to the return point; 0 never sends it.
	CorpseSeconds uint32
	// NoLogout shuts going offline as a way out of the zone.
	NoLogout bool
}

/*
================
Sources

What the tables are validated against.
================
*/
type Sources struct {
	// KnownItem says whether an item codename is installed.
	KnownItem func(codename string) bool
}

/*
================
Table

The zones by region, their rules and their loot lists. A nil *Table holds
no zone, so the setting's off value needs no branch at the callers.
================
*/
type Table struct {
	zones map[uint16]string
	rules map[string]Rule
	loot  map[string]map[string]bool
	// runs and gates are the zones entered as a team run (run.go).
	runs  map[string]Run
	gates map[string]string
}

/*
================
ParseEnabled

"" and "off" are native (false). A malformed value is an error so a typo
never ships the other rule silently.
================
*/
func ParseEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvPvpZones, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvPvpZones))
}

/*
================
Load

Reads and validates the tables. A missing zone or region table, or a
malformed row, fails startup, so a half-read table never reaches gameplay.
The loot table may be absent.
================
*/
func Load(dir string, sources Sources) (*Table, error) {
	var rows [2][][]string
	for i, name := range [2]string{ZoneTableFile, RegionTableFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("pvpzone: %s is on but %s is missing: %w", EnvPvpZones, name, err)
		}
		rows[i] = enterworld.ReadTextdataFile(path)
	}
	var lootRows [][]string
	if path := filepath.Join(dir, LootTableFile); fileExists(path) {
		lootRows = enterworld.ReadTextdataFile(path)
	}
	table, err := Compile(rows[0], rows[1], lootRows, sources)
	if err != nil {
		return nil, err
	}
	if err := table.loadRuns(dir); err != nil {
		return nil, err
	}
	return table, nil
}

/*
================
fileExists
================
*/
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

/*
================
Compile

Builds the table from decoded rows. Comment and header lines never start
with "1", so they fall out with the out-of-service rows. A region box and a
loot row must name a zone of the first table.
================
*/
func Compile(zoneRows, regionRows, lootRows [][]string, sources Sources) (*Table, error) {
	table := &Table{zones: map[uint16]string{}, rules: map[string]Rule{}, loot: map[string]map[string]bool{}}
	for _, cols := range inService(zoneRows) {
		zone, rule, err := compileRule(cols, sources)
		if err != nil {
			return nil, err
		}
		if _, twice := table.rules[zone]; twice {
			return nil, fmt.Errorf("pvpzone: zone %q has two rows in %s", zone, ZoneTableFile)
		}
		table.rules[zone] = rule
	}
	for _, cols := range inService(regionRows) {
		if len(cols) < regionTableColumns {
			return nil, fmt.Errorf("pvpzone: region row %q has %d of %d columns", strings.Join(cols, " "), len(cols), regionTableColumns)
		}
		zone := strings.TrimSpace(cols[1])
		if _, known := table.rules[zone]; !known {
			return nil, fmt.Errorf("pvpzone: region row names zone %q, which %s does not hold", zone, ZoneTableFile)
		}
		var box [4]int
		for i := range box {
			value, err := strconv.Atoi(strings.TrimSpace(cols[2+i]))
			if err != nil || value < 0 {
				return nil, fmt.Errorf("pvpzone: zone %q: %q is not a whole number of 0 or more", zone, cols[2+i])
			}
			box[i] = value
		}
		xFrom, xTo, yFrom, yTo := box[0], box[1], box[2], box[3]
		if xFrom > xTo || yFrom > yTo || xTo > maxSectorColumn || yTo > maxSectorRow {
			return nil, fmt.Errorf("pvpzone: zone %q: x %d..%d, y %d..%d is not a box of outdoor regions", zone, xFrom, xTo, yFrom, yTo)
		}
		for y := yFrom; y <= yTo; y++ {
			for x := xFrom; x <= xTo; x++ {
				region := uint16(y<<8 | x)
				if other, taken := table.zones[region]; taken && other != zone {
					return nil, fmt.Errorf("pvpzone: region %d belongs to zone %q and to zone %q", region, other, zone)
				}
				table.zones[region] = zone
			}
		}
	}
	for _, cols := range inService(lootRows) {
		if len(cols) < lootTableColumns {
			return nil, fmt.Errorf("pvpzone: loot row %q has %d of %d columns", strings.Join(cols, " "), len(cols), lootTableColumns)
		}
		zone, item := strings.TrimSpace(cols[1]), strings.TrimSpace(cols[2])
		if _, known := table.rules[zone]; !known {
			return nil, fmt.Errorf("pvpzone: loot row names zone %q, which %s does not hold", zone, ZoneTableFile)
		}
		if item == "" || sources.KnownItem == nil || !sources.KnownItem(item) {
			return nil, fmt.Errorf("pvpzone: zone %q: loot item %q is not an installed item", zone, item)
		}
		if table.loot[zone] == nil {
			table.loot[zone] = map[string]bool{}
		}
		table.loot[zone][item] = true
	}
	return table, nil
}

/*
================
inService

The rows whose first cell is "1".
================
*/
func inService(rows [][]string) [][]string {
	var live [][]string
	for _, cols := range rows {
		if len(cols) != 0 && strings.TrimSpace(cols[0]) == "1" {
			live = append(live, cols)
		}
	}
	return live
}

/*
================
compileRule

One row of the zone table.
================
*/
func compileRule(cols []string, sources Sources) (string, Rule, error) {
	if len(cols) < zoneTableColumns {
		return "", Rule{}, fmt.Errorf("pvpzone: zone row %q has %d of %d columns", strings.Join(cols, " "), len(cols), zoneTableColumns)
	}
	zone := strings.TrimSpace(cols[1])
	if zone == "" {
		return "", Rule{}, fmt.Errorf("pvpzone: zone row %q names no zone", strings.Join(cols, " "))
	}
	var rule Rule
	for _, cell := range []struct {
		column int
		name   string
		into   *bool
	}{
		{2, "exp loss", &rule.ExpLoss},
		{8, "no scrolls", &rule.NoScrolls},
		{9, "no resurrection", &rule.NoResurrection},
		{10, "no pick pet", &rule.NoPickPet},
		{11, "no berserk", &rule.NoBerserk},
		{13, "no logout", &rule.NoLogout},
	} {
		switch strings.TrimSpace(cols[cell.column]) {
		case "0":
		case "1":
			*cell.into = true
		default:
			return "", Rule{}, fmt.Errorf("pvpzone: zone %q: %s %q is not 0 or 1", zone, cell.name, cols[cell.column])
		}
	}
	if reward := strings.TrimSpace(cols[3]); reward != noKillReward {
		if reward == "" || sources.KnownItem == nil || !sources.KnownItem(reward) {
			return "", Rule{}, fmt.Errorf("pvpzone: zone %q: kill reward %q is not an installed item (write %s for none)", zone, reward, noKillReward)
		}
		rule.KillReward = reward
	}
	region, err := strconv.Atoi(strings.TrimSpace(cols[4]))
	if err != nil || region < 0 || region>>8 > maxSectorRow {
		return "", Rule{}, fmt.Errorf("pvpzone: zone %q: return region %q is not an outdoor region or 0", zone, cols[4])
	}
	var at [3]float64
	for i := range at {
		value, err := strconv.ParseFloat(strings.TrimSpace(cols[5+i]), 64)
		if err != nil {
			return "", Rule{}, fmt.Errorf("pvpzone: zone %q: return position %q is not a number", zone, cols[5+i])
		}
		at[i] = value
	}
	if region != 0 {
		rule.Return, rule.HasReturn = Point{Region: uint16(region), X: at[0], Y: at[1], Z: at[2]}, true
	}
	seconds, err := strconv.Atoi(strings.TrimSpace(cols[12]))
	if err != nil || seconds < 0 || seconds > maxCorpseSeconds {
		return "", Rule{}, fmt.Errorf("pvpzone: zone %q: corpse seconds %q is not a whole number from 0 to %d", zone, cols[12], maxCorpseSeconds)
	}
	rule.CorpseSeconds = uint32(seconds)
	return zone, rule, nil
}

/*
================
Zone

The zone a region belongs to, or "" for a region outside every zone.
================
*/
func (t *Table) Zone(region uint16) string {
	if t == nil {
		return ""
	}
	return t.zones[region]
}

/*
================
Rule

The zone's row; the zero Rule for "" or an unknown zone.
================
*/
func (t *Table) Rule(zone string) Rule {
	if t == nil {
		return Rule{}
	}
	return t.rules[zone]
}

/*
================
Drops

Whether the zone's loot list holds the item.
================
*/
func (t *Table) Drops(zone, item string) bool {
	return t != nil && t.loot[zone][item]
}
