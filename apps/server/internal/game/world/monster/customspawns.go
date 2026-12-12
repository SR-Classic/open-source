/*
===========================================================================

customspawns.go - the shard's own spawn table (port-only, not native)

Port-only, not native. The original game places monsters from its own
npcpos and nest data only. With SRO_CUSTOM_SPAWNS on, the rows of
customspawndata.txt beside the other text tables join the population as
ordinary nests of the default world: the registry, visibility, respawn,
combat and persistence paths are the normal game ones. Unset or "off" is
native: the table is never read.

One row is one spawn place of one installed monster:

	service, monster, region, x, y, z, count, respawn min s, respawn max s,
	radius, spawn radius, aggressive 0/1, sight range

The region is written as npcpos.txt writes it (a dungeon region prints
negative). A row whose first cell is not "1" is out of service, as in the
game's own tables. The monster keeps the grade its characterdata row
authors (a unique row spawns a unique); the table promotes nothing.

A second, optional table, customtacticsdata.txt, gives a monster of the
spawn table its tactics row, in the columns of the original server's
tactics table:

	service, monster, AIQoS, max stamina, stamina variance, sight range,
	aggress type, aggress data, change target, help request, help response,
	battle style, battle style data, diversion basis, its 8 data cells,
	diversion keep basis, its 8 data cells, keep distance, its data,
	trace type, trace boundary, trace data, homing type, homing data,
	aggress on homing, flee type, champion tactics, option flags

A monster with a tactics row runs the native tactics path (it returns
home when it leaves its nest radius, and its aggression and sight come
from the tactics row, not from the spawn row). Without one it keeps the
plain rule: the spawn row's aggression and sight and the class-wide idle
wander, which nothing calls home. The champion tactics cell is read and
ignored: the spawn table promotes nothing.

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
)

// EnvCustomSpawns names the setting: "on" or "off".
const EnvCustomSpawns = "SRO_CUSTOM_SPAWNS"

// customSpawnTableFile is the table in the text data directory.
const customSpawnTableFile = "customspawndata.txt"

// customSpawnColumns is a row's width: the cells named in the file banner.
const customSpawnColumns = 13

// customTacticsTableFile is the optional tactics table beside the spawn table.
const customTacticsTableFile = "customtacticsdata.txt"

// A tactics row: service, monster and the forty numbers of the banner.
const (
	customTacticsNumbers = 40
	customTacticsColumns = 2 + customTacticsNumbers
)

// maxTacticsChangeTarget is the largest native target policy (retain,
// latest, scored).
const maxTacticsChangeTarget = 2

// The bounds of one row: a typo must not flood a region or stall a nest.
const (
	maxCustomSpawnCount      = 200
	maxCustomSpawnRespawnSec = 7 * 24 * 60 * 60
	maxCustomSpawnRadius     = 1920
)

/*
================
ParseCustomSpawns

"" and "off" are native (false); "on" serves the table. A malformed value
is an error so a typo never ships the other rule silently.
================
*/
func ParseCustomSpawns(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvCustomSpawns, text)
}

/*
================
CustomSpawnsFromEnv
================
*/
func CustomSpawnsFromEnv() (bool, error) {
	return ParseCustomSpawns(os.Getenv(EnvCustomSpawns))
}

/*
================
AppendCustomSpawns

Off never reads the table. On fails before startup when the table is
absent or malformed, or names a monster that is not installed: a partial
population must not reach gameplay. A table with no row in service places
nothing, so an operator may switch the system on before filling it.
================
*/
func AppendCustomSpawns(template Template, textdataDir string, enabled bool) (Template, error) {
	if !enabled {
		return template, nil
	}
	path := filepath.Join(textdataDir, customSpawnTableFile)
	if _, err := os.Stat(path); err != nil {
		return Template{}, fmt.Errorf("own spawn table: %s is on but %s is missing: %w", EnvCustomSpawns, customSpawnTableFile, err)
	}
	var tacticsRows [][]string
	if tacticsPath := filepath.Join(textdataDir, customTacticsTableFile); customTableExists(tacticsPath) {
		tacticsRows = readTabbedFile(tacticsPath)
	}
	tactics, err := compileCustomTactics(template, tacticsRows)
	if err != nil {
		return Template{}, err
	}
	nests, err := compileCustomSpawns(template, readTabbedFile(path), tactics)
	if err != nil {
		return Template{}, err
	}
	return template.WithAdditionalNests(nests), nil
}

/*
================
customTableExists
================
*/
func customTableExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

/*
================
compileCustomTactics

Builds the tactics rows by monster codename. Every cell is a whole number
inside its native field; a monster may have one row.
================
*/
func compileCustomTactics(template Template, rows [][]string) (map[string]TacticsControls, error) {
	known := make(map[string]bool, len(template.Refs))
	for _, ref := range template.Refs {
		known[ref.Codename] = true
	}
	tactics := map[string]TacticsControls{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		if len(cols) < customTacticsColumns {
			return nil, fmt.Errorf("own tactics table: row %q has %d of %d columns", strings.Join(cols, " "), len(cols), customTacticsColumns)
		}
		codename := strings.TrimSpace(cols[1])
		if !known[codename] {
			return nil, fmt.Errorf("own tactics table: %q is not an installed monster", codename)
		}
		if _, twice := tactics[codename]; twice {
			return nil, fmt.Errorf("own tactics table: %q has two rows", codename)
		}
		var n [customTacticsNumbers]int64
		for i := range n {
			value, err := strconv.ParseInt(strings.TrimSpace(cols[2+i]), 10, 32)
			if err != nil || value < 0 {
				return nil, fmt.Errorf("own tactics table: %q: %q is not a whole number of 0 or more", codename, cols[2+i])
			}
			n[i] = value
		}
		// The one-byte fields of the native row, by their place in n.
		for _, i := range [...]int{0, 2, 4, 6, 7, 8, 9, 11, 20, 29, 31, 32, 34, 36, 37} {
			if n[i] > math.MaxUint8 {
				return nil, fmt.Errorf("own tactics table: %q: %d does not fit its one-byte field", codename, n[i])
			}
		}
		if n[6] > maxTacticsChangeTarget {
			return nil, fmt.Errorf("own tactics table: %q: change target %d is not 0, 1 or 2", codename, n[6])
		}
		controls := TacticsControls{
			AIQoS: uint8(n[0]), MaxStamina: int32(n[1]), StaminaVariance: uint8(n[2]), SightRange: int32(n[3]),
			AggressType: uint8(n[4]), AggressData: int32(n[5]), ChangeTarget: uint8(n[6]),
			HelpRequest: uint8(n[7]), HelpResponse: uint8(n[8]), BattleStyle: uint8(n[9]), BattleStyleData: int32(n[10]),
			DiversionBasis: uint8(n[11]), DiversionKeepBasis: uint8(n[20]),
			KeepDistance: uint8(n[29]), KeepDistanceData: int32(n[30]),
			TraceType: uint8(n[31]), TraceBoundary: uint8(n[32]), TraceData: int32(n[33]),
			HomingType: uint8(n[34]), HomingData: int32(n[35]), AggressOnHoming: uint8(n[36]), FleeType: uint8(n[37]),
			Flags: uint32(n[39]),
		}
		for i := range controls.DiversionBasisData {
			controls.DiversionBasisData[i] = int32(n[12+i])
			controls.DiversionKeepBasisData[i] = int32(n[21+i])
		}
		tactics[codename] = controls
	}
	return tactics, nil
}

/*
================
compileCustomSpawns

Builds the nests from decoded rows. Comment and header lines never start
with "1", so they fall out with the out-of-service rows. A monster with a
tactics row takes its controls, aggression and sight from that row.
================
*/
func compileCustomSpawns(template Template, rows [][]string, tactics map[string]TacticsControls) ([]NestRow, error) {
	refs := make(map[string]MonsterRef, len(template.Refs))
	for _, ref := range template.Refs {
		refs[ref.Codename] = ref
	}
	var nests []NestRow
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		if len(cols) < customSpawnColumns {
			return nil, fmt.Errorf("own spawn table: row %q has %d of %d columns", strings.Join(cols, " "), len(cols), customSpawnColumns)
		}
		codename := strings.TrimSpace(cols[1])
		ref, known := refs[codename]
		if !known || ref.Structure {
			return nil, fmt.Errorf("own spawn table: %q is not an installed monster", codename)
		}
		regionID, ok := columnRegionID(cols, 2)
		if !ok {
			return nil, fmt.Errorf("own spawn table: %q has an invalid region %q", codename, cols[2])
		}
		var numbers [10]float64
		for i := range numbers {
			value, ok := columnFloat(cols, 3+i)
			if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("own spawn table: %q: %q is not a number", codename, cols[3+i])
			}
			numbers[i] = value
		}
		count, respawnMin, respawnMax := numbers[3], numbers[4], numbers[5]
		radius, spawnRadius, aggressive, sight := numbers[6], numbers[7], numbers[8], numbers[9]
		if count < 1 || count > maxCustomSpawnCount || count != math.Trunc(count) {
			return nil, fmt.Errorf("own spawn table: %q has a count outside 1..%d", codename, maxCustomSpawnCount)
		}
		if respawnMin < 0 || respawnMax < respawnMin || respawnMax > maxCustomSpawnRespawnSec ||
			respawnMin != math.Trunc(respawnMin) || respawnMax != math.Trunc(respawnMax) {
			return nil, fmt.Errorf("own spawn table: %q has an invalid respawn time", codename)
		}
		if radius < 0 || radius > maxCustomSpawnRadius || spawnRadius < 0 || spawnRadius > radius ||
			sight < 0 || sight > maxCustomSpawnRadius {
			return nil, fmt.Errorf("own spawn table: %q has a radius or sight range outside 0..%d, or a spawn radius above its radius", codename, maxCustomSpawnRadius)
		}
		if aggressive != 0 && aggressive != 1 {
			return nil, fmt.Errorf("own spawn table: %q: the aggressive flag must be 0 or 1", codename)
		}
		nest := NestRow{
			WorldCode:          "INS_DEFAULT",
			SpawnPoint:         SpawnPoint{RefObjID: ref.RefObjID, RegionID: regionID, X: numbers[0], Y: numbers[1], Z: numbers[2]},
			PolicyPinned:       true,
			OwnTable:           true,
			Radius:             radius,
			GenerateRadius:     spawnRadius,
			MaxCount:           int(count),
			RespawnDelayMinSec: int(respawnMin),
			RespawnDelayMaxSec: int(respawnMax),
			Respawn:            true,
			Aggressive:         aggressive == 1,
			SightRange:         sight,
		}
		if controls, listed := tactics[codename]; listed {
			controls.ObjectID = ref.RefObjID
			nest.Controls, nest.HasControls = controls, true
			nest.Aggressive = controls.AggressType == 0
			nest.SightRange = float64(controls.SightRange)
			nest.TargetPolicy = controls.ChangeTarget
			nest.NativeTacticsFlags = controls.Flags
		}
		nests = append(nests, nest)
	}
	return nests, nil
}
