/*
===========================================================================

capstage.go - the shard's progressive level cap (port-only, not native)

Package capstage owns the table an operator writes to open the game in
stages: a level cap below the native one that is raised later. The original
game of this version has one cap, 90, and every monster, drop and mastery
rule that goes with it. With SRO_PROGRESSIVE_CAP naming a stage, the row of
that stage holds for the whole shard. Unset or "off" is native: the table is
never read.

The table is data, not code, beside the other text tables:

	capstagedata.txt  service, cap, drop degree, top C 0/1, top Sun 0/1,
	                  fallback percent, mastery China, mastery Europe

One row is one stage, keyed by its cap. The setting names the cap of the
stage in force, so raising the cap is one number and a restart, and every
other stage stays in the file ready to be chosen. Nothing is written to a
character: a stage only decides what the world offers, so returning to
"off" returns the native game.

  - cap: a character stops gaining levels there, and no monster above that
    level is placed (a monster of exactly that level stays).
  - drop degree: the highest equipment degree and material degree a kill
    leaves.
  - top C, top Sun: whether the third strength tier of ordinary equipment
    and the Seal of Sun drop in that highest degree. Lower degrees keep
    every tier.
  - fallback percent: how many in a hundred of the equipment picks the
    stage excludes fall back to the best piece of the same kind it admits
    (tier C to B, Seal of Sun to Moon, a higher degree to the stage's own)
    instead of dropping nothing. The monsters of the cap level roll only
    excluded classes natively, so 0 leaves them without ordinary equipment
    and 100 gives them the native number of pieces, one tier lower.
  - mastery China, mastery Europe: the total-mastery allowance of each
    race; 0 keeps the native rule.

The drop degree also sets the shops: no NPC sells equipment of that degree
or a higher one, and of the degrees below only the first tier.

A row whose first cell is not "1" is out of service, as in the game's own
tables. This package reads no file itself: the caller hands the reader in,
so the population loader and the gameplay wiring share one decoder.

===========================================================================
*/

package capstage

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// EnvProgressiveCap names the setting: "off" or the cap of a stage.
const EnvProgressiveCap = "SRO_PROGRESSIVE_CAP"

// TableFile is the table in the text data directory.
const TableFile = "capstagedata.txt"

// tableColumns is a row's width: the cells named in the file banner.
const tableColumns = 8

// The bounds of one row.
const (
	// NativeLevelCap is the cap of the original game, the highest a stage
	// may name: a stage narrows the game, it never widens it.
	NativeLevelCap = 90
	// maxDegree is the highest equipment degree an item class encodes
	// (36 classes, three per degree).
	maxDegree = 12
	// maxPercent bounds the fallback cell.
	maxPercent = 100
	// tiersPerDegree is the item classes of one degree: A, B, C, or the
	// three seals.
	tiersPerDegree = 3
	// maxMastery bounds an allowance: seven masteries at the per-mastery
	// ceiling of 120.
	maxMastery = 840
)

/*
================
Stage

What one stage's row says. The zero Stage is the native game: no cap of
its own, nothing filtered.
================
*/
type Stage struct {
	// Level is the stage's character level cap; 0 is no stage.
	Level int64
	// DropDegree is the highest degree a kill leaves.
	DropDegree uint8
	// TopC and TopSun admit the third ordinary tier and the Seal of Sun in
	// DropDegree.
	TopC, TopSun bool
	// FallbackPercent is the share of excluded equipment picks that fall
	// back to the best admitted piece.
	FallbackPercent uint8
	// MasteryChina and MasteryEurope are the total-mastery allowances; 0
	// keeps the native rule.
	MasteryChina, MasteryEurope int64
}

/*
================
Stage.Active

Whether a stage is in force.
================
*/
func (s Stage) Active() bool {
	return s.Level > 0
}

/*
================
Stage.AdmitsMonsterLevel

Whether a monster of this level is placed. Without a stage every monster
is; with one, the cap itself is the last level that is.
================
*/
func (s Stage) AdmitsMonsterLevel(level uint8) bool {
	return !s.Active() || int64(level) <= s.Level
}

/*
================
Drop

What the drop rule needs to know of one item a kill would leave. Degree is
0 for an item without one (gold, potions, scrolls), which no stage touches.
Tier is the class within the degree, 0 to 2: the strength tier of an
ordinary piece, the seal of a sealed one.
================
*/
type Drop struct {
	Degree    int
	Equipment bool
	Sealed    bool
	Tier      int
}

// topTier is the third class of a degree: tier C, or the Seal of Sun.
const topTier = 2

/*
================
Stage.ExcludesDrop

Whether a kill leaves nothing in place of this item. Above the stage's
degree nothing drops, equipment and alchemy goods alike. In the stage's own
degree the third ordinary tier and the Seal of Sun drop only when the row
admits them; lower degrees are complete. The pick is not rolled again, so
every admitted item keeps its own chance and the top monsters drop less,
not more.
================
*/
func (s Stage) ExcludesDrop(drop Drop) bool {
	if !s.Active() || drop.Degree <= 0 {
		return false
	}
	if drop.Degree != int(s.DropDegree) {
		return drop.Degree > int(s.DropDegree)
	}
	if !drop.Equipment || drop.Tier != topTier {
		return false
	}
	if drop.Sealed {
		return !s.TopSun
	}
	return !s.TopC
}

/*
================
Stage.FallbackClass

The item class, counted from 0, of the best piece the stage admits in place
of an excluded piece of equipment: the same tier in the stage's degree when
the piece is of a higher one, and one tier lower when that is the third
tier and the row does not admit it.
================
*/
func (s Stage) FallbackClass(drop Drop) int {
	degree, tier := min(drop.Degree, int(s.DropDegree)), drop.Tier
	if s.ExcludesDrop(Drop{Degree: degree, Equipment: true, Sealed: drop.Sealed, Tier: tier}) {
		tier--
	}
	return (degree-1)*tiersPerDegree + tier
}

/*
================
Stage.ExcludesShopGood

Whether no NPC sells this piece of equipment. The stage's own degree and
every degree above it are found, never bought; below it the shops keep the
first tier only (the native stock is the first tier already, so this holds
the honor stores' higher seals back too). Everything that is not equipment
stays on the shelf.
================
*/
func (s Stage) ExcludesShopGood(good Drop) bool {
	if !s.Active() || !good.Equipment || good.Degree <= 0 {
		return false
	}
	return good.Degree >= int(s.DropDegree) || good.Tier != 0
}

/*
================
ParseCap

"" and "off" are native (0). A cap is a whole number from 1 to the native
cap. A malformed value is an error so a typo never ships the other rule
silently.
================
*/
func ParseCap(text string) (int64, error) {
	value := strings.ToLower(strings.TrimSpace(text))
	switch value {
	case "", "off", "0", "false":
		return 0, nil
	}
	level, err := strconv.ParseInt(value, 10, 64)
	if err != nil || level < 1 || level > NativeLevelCap {
		return 0, fmt.Errorf("%s: %q is not off or a level from 1 to %d", EnvProgressiveCap, text, NativeLevelCap)
	}
	return level, nil
}

/*
================
CapFromEnv
================
*/
func CapFromEnv() (int64, error) {
	return ParseCap(os.Getenv(EnvProgressiveCap))
}

/*
================
FromEnv

The stage the setting names. Off never reads the table. On fails startup
when the table is absent or malformed or has no row for the cap, so a
half-read stage never reaches gameplay. read decodes one text table.
================
*/
func FromEnv(dir string, read func(path string) [][]string) (Stage, error) {
	level, err := CapFromEnv()
	if err != nil || level == 0 {
		return Stage{}, err
	}
	path := filepath.Join(dir, TableFile)
	if _, err := os.Stat(path); err != nil {
		return Stage{}, fmt.Errorf("capstage: %s is on but %s is missing: %w", EnvProgressiveCap, TableFile, err)
	}
	return Compile(read(path), level)
}

/*
================
Compile

The stage of one cap from decoded rows. Comment and header lines never
start with "1", so they fall out with the out-of-service rows. Every row in
service is validated, not only the chosen one: a typo in the next stage is
found today, not on the day the cap is raised.
================
*/
func Compile(rows [][]string, level int64) (Stage, error) {
	stages := map[int64]Stage{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		stage, err := compileRow(cols)
		if err != nil {
			return Stage{}, err
		}
		if _, twice := stages[stage.Level]; twice {
			return Stage{}, fmt.Errorf("capstage: cap %d has two rows", stage.Level)
		}
		stages[stage.Level] = stage
	}
	stage, found := stages[level]
	if !found {
		return Stage{}, fmt.Errorf("capstage: %s names cap %d but %s has no row for it", EnvProgressiveCap, level, TableFile)
	}
	return stage, nil
}

/*
================
compileRow
================
*/
func compileRow(cols []string) (Stage, error) {
	if len(cols) < tableColumns {
		return Stage{}, fmt.Errorf("capstage: row %q has %d of %d columns", strings.Join(cols, " "), len(cols), tableColumns)
	}
	level, err := cellNumber(cols, 1, "cap", 1, NativeLevelCap)
	if err != nil {
		return Stage{}, err
	}
	degree, err := cellNumber(cols, 2, "drop degree", 1, maxDegree)
	if err != nil {
		return Stage{}, err
	}
	topC, err := cellNumber(cols, 3, "top C", 0, 1)
	if err != nil {
		return Stage{}, err
	}
	topSun, err := cellNumber(cols, 4, "top Sun", 0, 1)
	if err != nil {
		return Stage{}, err
	}
	fallback, err := cellNumber(cols, 5, "fallback percent", 0, maxPercent)
	if err != nil {
		return Stage{}, err
	}
	china, err := cellNumber(cols, 6, "mastery China", 0, maxMastery)
	if err != nil {
		return Stage{}, err
	}
	europe, err := cellNumber(cols, 7, "mastery Europe", 0, maxMastery)
	if err != nil {
		return Stage{}, err
	}
	return Stage{
		Level:           level,
		DropDegree:      uint8(degree),
		TopC:            topC == 1,
		TopSun:          topSun == 1,
		FallbackPercent: uint8(fallback),
		MasteryChina:    china,
		MasteryEurope:   europe,
	}, nil
}

/*
================
cellNumber

One whole-number cell inside its bounds, both ends included.
================
*/
func cellNumber(cols []string, index int, name string, lowest, highest int64) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(cols[index]), 10, 64)
	if err != nil || value < lowest || value > highest {
		return 0, fmt.Errorf("capstage: %s %q is not a whole number from %d to %d", name, cols[index], lowest, highest)
	}
	return value, nil
}
