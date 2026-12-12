/*
===========================================================================

spawnrate.go - the shard's spawn amount and respawn speed (port-only)

Port-only, not native. The original game places as
many monsters at a spot as its nest row says and waits the row's delay
before the next one. A shard may change both for the ordinary field
population. With SRO_SR_CLASSIC_SPAWN_RATES on, the values come from a
table the operator writes, beside the other text tables:

	spawnratedata.txt  service, name, value

One row is one value, named in its second cell:

	multiplier  1 is the original. 1.5, 2 or 10 multiply the monsters a
	            spot holds. At most one row.
	respawn     0 is the original. 30 makes every respawn delay 30 %
	            shorter. At most one row.
	excluded    regions both values leave alone, written as a region list
	            (world.ParseRegionList). Any number of rows.

A row whose first cell is not "1" is out of service, as in the game's own
tables; a value without a row in service is the original one. A row that
cannot be read stops the server at start and is named, so the shard never
runs a population the operator did not mean. Unset or "off" is native: the
table is never read.

Neither value touches a nest that is not ordinary population
(SpawnRates.Covers): unique monsters, thief and hunter monsters, fortress
structures, the training dummy, nests that do not respawn (the scripted
chains fill those), the nests of another world than the default one (the
instanced dungeons and the game modes' own worlds) and the rows of the
shard's own spawn table, whose amounts the operator wrote by hand.
Monsters that code summons (events, the tower, world bosses) are not
nests at all and are never reached.

This file reads no table itself: the caller hands the reader in, as the
cap stage's loader does (world/capstage).

===========================================================================
*/
package monster

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	worldgeom "opensro.online/server/internal/game/world"
)

// EnvSpawnRates names the setting: "on" or "off".
const EnvSpawnRates = "SRO_SR_CLASSIC_SPAWN_RATES"

// SpawnRateTableFile is the table in the text data directory.
const SpawnRateTableFile = "spawnratedata.txt"

// The table's cells and the names its second cell may hold.
const (
	spawnRateColumns        = 3
	spawnRateNameMultiplier = "multiplier"
	spawnRateNameRespawn    = "respawn"
	spawnRateNameExcluded   = "excluded"
)

const (
	// nativeSpawnMultiplier and maxSpawnMultiplier bound the multiplier: a
	// value below one would thin the native population, which is not what
	// the table is for, and ten is the largest it allows.
	nativeSpawnMultiplier = 1.0
	maxSpawnMultiplier    = 10.0
	// maxRespawnFasterPct keeps a delay from reaching zero.
	maxRespawnFasterPct = 95
	// spawnRateDefaultWorld is the world code of the shared open world.
	spawnRateDefaultWorld = "INS_DEFAULT"
	// spawnCountEpsilon keeps 2 * 1.5 from landing on 2.9999.
	spawnCountEpsilon = 1e-9
)

/*
================
SpawnRates

The table's values as the shard runs them. The zero value is native.
================
*/
type SpawnRates struct {
	// Multiplier is the factor on a spot's monster count; zero and one
	// are both native.
	Multiplier float64
	// RespawnFasterPct is how many percent shorter a respawn delay is.
	RespawnFasterPct int
	// ExcludedRegions are the regions neither value touches. Read, never
	// written, after compiling.
	ExcludedRegions map[uint16]bool
}

/*
================
ParseSpawnRatesEnabled

"" and "off" are native (false). A malformed value is an error so a typo
never ships the other population silently.
================
*/
func ParseSpawnRatesEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvSpawnRates, text)
}

/*
================
SpawnRatesFromEnv

The table's values when the setting is on, the native values otherwise.
read decodes a text table into rows (enterworld's reader). The setting on
without the table is an error: a shard that asks for its own values and
gets the original ones would not notice.
================
*/
func SpawnRatesFromEnv(dir string, read func(path string) [][]string) (SpawnRates, error) {
	enabled, err := ParseSpawnRatesEnabled(os.Getenv(EnvSpawnRates))
	if err != nil || !enabled {
		return SpawnRates{}, err
	}
	path := filepath.Join(dir, SpawnRateTableFile)
	if _, err := os.Stat(path); err != nil {
		return SpawnRates{}, fmt.Errorf("%s is on but %s is missing: %w", EnvSpawnRates, SpawnRateTableFile, err)
	}
	return CompileSpawnRates(read(path))
}

/*
================
CompileSpawnRates

The values from decoded rows. Comment and header lines never start with
"1", so they fall out with the out-of-service rows. Every error names the
table and the row as the operator wrote it.
================
*/
func CompileSpawnRates(rows [][]string) (SpawnRates, error) {
	rates := SpawnRates{Multiplier: nativeSpawnMultiplier}
	seen := map[string]bool{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		line := strings.Join(cols, " ")
		if len(cols) < spawnRateColumns {
			return SpawnRates{}, fmt.Errorf("%s: line %q needs three cells: 1, a name and a value", SpawnRateTableFile, line)
		}
		name, value := strings.ToLower(strings.TrimSpace(cols[1])), strings.TrimSpace(cols[2])
		if name != spawnRateNameExcluded && seen[name] {
			return SpawnRates{}, fmt.Errorf("%s: line %q: %s has two rows in service", SpawnRateTableFile, line, name)
		}
		seen[name] = true
		switch name {
		case spawnRateNameMultiplier:
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(parsed) || parsed < nativeSpawnMultiplier || parsed > maxSpawnMultiplier {
				return SpawnRates{}, fmt.Errorf("%s: line %q: the multiplier must be a number from %g to %g", SpawnRateTableFile, line, nativeSpawnMultiplier, maxSpawnMultiplier)
			}
			rates.Multiplier = parsed
		case spawnRateNameRespawn:
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 0 || parsed > maxRespawnFasterPct {
				return SpawnRates{}, fmt.Errorf("%s: line %q: respawn must be a whole percentage from 0 to %d", SpawnRateTableFile, line, maxRespawnFasterPct)
			}
			rates.RespawnFasterPct = parsed
		case spawnRateNameExcluded:
			regions, err := worldgeom.ParseRegionList(SpawnRateTableFile, value)
			if err != nil {
				return SpawnRates{}, fmt.Errorf("%w (line %q)", err, line)
			}
			if rates.ExcludedRegions == nil && len(regions) > 0 {
				rates.ExcludedRegions = map[uint16]bool{}
			}
			for region := range regions {
				rates.ExcludedRegions[region] = true
			}
		default:
			return SpawnRates{}, fmt.Errorf("%s: line %q: %q is not %s, %s or %s", SpawnRateTableFile, line, cols[1], spawnRateNameMultiplier, spawnRateNameRespawn, spawnRateNameExcluded)
		}
	}
	return rates, nil
}

/*
================
SpawnRates.Multiplies
================
*/
func (r SpawnRates) Multiplies() bool {
	return r.Multiplier > nativeSpawnMultiplier
}

/*
================
SpawnRates.Covers

Whether nest is ordinary field population the table's values may change;
the file banner lists what is not.
================
*/
func (r SpawnRates) Covers(nest NestRow, ref MonsterRef) bool {
	if ref.Structure || ref.TrainingDummy || TradeNpcMonster(ref) || NestIsUnique(nest, ref) {
		return false
	}
	if !nest.Respawn || nest.OwnTable || nest.StartVacant || nest.EventStructID != 0 {
		return false
	}
	if nest.WorldCode != "" && nest.WorldCode != spawnRateDefaultWorld {
		return false
	}
	return !r.ExcludedRegions[nest.RegionID]
}

/*
================
SpawnRates.FasterInterval

A respawn interval in milliseconds, RespawnFasterPct percent shorter.
================
*/
func (r SpawnRates) FasterInterval(intervalMs uint32) uint32 {
	if r.RespawnFasterPct <= 0 {
		return intervalMs
	}
	return uint32(uint64(intervalMs) * uint64(100-r.RespawnFasterPct) / 100)
}

/*
================
Template.WithSpawnMultiplier

The template with the monster count of every covered nest multiplied, and
how many nests grew. A count that does not multiply to a whole number is
rounded down and the lost fraction is carried to the next covered nest of
the same monster, so 1.5 turns two single spots into one of one and one of
two instead of leaving both at one: the field as a whole holds the
multiplied amount. An overwrite hive's shared cap grows by the same
factor, rounded up, so its members can fill what they were given.
================
*/
func (t Template) WithSpawnMultiplier(rates SpawnRates) (Template, int) {
	if !rates.Multiplies() {
		return t, 0
	}
	nests := append([]NestRow(nil), t.Nests...)
	carry := make(map[uint32]float64)
	hiveCaps := make(map[string]int)
	grown := 0
	for index := range nests {
		nest := &nests[index]
		ref, known := t.Refs[nest.RefObjID]
		if !known || !rates.Covers(*nest, ref) {
			continue
		}
		// An anchor without a population row has no authored count to
		// multiply: its single fallback slot is InstanceLimit's own rule,
		// and pinning a count on it would change its tactics.
		if !nest.PolicyPinned && !nest.RetailEvidence {
			continue
		}
		before := nest.InstanceLimit()
		exact := float64(before)*rates.Multiplier + carry[nest.RefObjID]
		after := int(math.Floor(exact + spawnCountEpsilon))
		carry[nest.RefObjID] = exact - float64(after)
		if after != before {
			grown++
		}
		nest.MaxCount = after
		if nest.HiveMaxCount > 0 {
			if _, seen := hiveCaps[nest.HiveKey]; !seen {
				hiveCaps[nest.HiveKey] = int(math.Ceil(float64(nest.HiveMaxCount)*rates.Multiplier - spawnCountEpsilon))
			}
		}
	}
	// Every member of a hive carries the hive's cap; a member the settings
	// do not cover must not disagree with its siblings.
	for index := range nests {
		if scaled, seen := hiveCaps[nests[index].HiveKey]; seen && nests[index].HiveKey != "" {
			nests[index].HiveMaxCount = scaled
		}
	}
	result := TemplateFromParts(t.Refs, nests)
	result.EvidenceMatches = t.EvidenceMatches
	result.SummonRefs = append([]uint32(nil), t.SummonRefs...)
	return result, grown
}
