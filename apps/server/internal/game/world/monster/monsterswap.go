/*
===========================================================================

monsterswap.go - the shard's monster swaps: monster X stands where Y stood

Port-only, not native (SRO_SR_CLASSIC_MONSTER_SWAP): the
original places at every spot the monster its spawn data names. A shard
may put another monster on the spots of one kind: the table
monsterswapdata.txt holds rows "monster X is replaced by monster Y", by
codename. It is meant for fields a staged level cap leaves empty: with
the Taklamakan monsters swapped for monsters of the cap's levels, their
spots are populated again without touching the map or the spawn data.

A swap changes which monster a spot holds and nothing else of the spot:
its place, how many monsters it holds, how fast they come back and its
hive stay as they are. How the monster behaves comes with the monster: the
replacement brings the tactics of one of its own open-world spots (sight,
aggression, its controls and champion tactics), since a spot's tactics
were written for the monster that stood there.

Only ordinary open-world population is swapped. Unique monsters, thief
and hunter monsters, structures, the rows of customspawndata.txt, event
spots and every world that is no field keep their monster, and neither a
unique nor a structure can be the replacement. Quest monsters are other
references and are never named by a field spot.

The swap runs when the server builds its population, before the cap stage
(monster/capstage.go), so the replacement's own level decides whether a
spot is placed. Off reads no table and swaps nothing.

===========================================================================
*/
package monster

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// EnvMonsterSwap turns the table on ("on", "1", "true"); "", "off", "0"
	// and "false" are native.
	EnvMonsterSwap = "SRO_SR_CLASSIC_MONSTER_SWAP"
	// MonsterSwapTableFile is the table of swaps.
	MonsterSwapTableFile = "monsterswapdata.txt"
	// monsterSwapColumns: service, the monster replaced, its replacement.
	monsterSwapColumns = 3
	// monsterSwapDefaultWorld is the world code of the fields.
	monsterSwapDefaultWorld = "INS_DEFAULT"
)

/*
================
MonsterSwap

One row in service: the codename replaced and its replacement.
================
*/
type MonsterSwap struct {
	From string
	To   string
}

/*
================
ParseMonsterSwapEnabled

"" and "off" are native (false). A malformed value is an error so a typo
never ships the other population silently.
================
*/
func ParseMonsterSwapEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvMonsterSwap, text)
}

/*
================
MonsterSwapsFromEnv

The table's rows when the setting is on, none otherwise. read decodes a
text table into rows (enterworld's reader). The setting on without the
table is an error.
================
*/
func MonsterSwapsFromEnv(dir string, read func(path string) [][]string) ([]MonsterSwap, error) {
	enabled, err := ParseMonsterSwapEnabled(os.Getenv(EnvMonsterSwap))
	if err != nil || !enabled {
		return nil, err
	}
	path := filepath.Join(dir, MonsterSwapTableFile)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%s is on but %s is missing: %w", EnvMonsterSwap, MonsterSwapTableFile, err)
	}
	return CompileMonsterSwaps(read(path))
}

/*
================
CompileMonsterSwaps

The rows in service. Comment and header lines never start with "1", so
they fall out with the out-of-service rows. A monster may be replaced
once, and a replacement may not itself be replaced: a chain would make
the result depend on the order of the rows.
================
*/
func CompileMonsterSwaps(rows [][]string) ([]MonsterSwap, error) {
	var swaps []MonsterSwap
	from := make(map[string]bool)
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		line := strings.Join(cols, " ")
		if len(cols) < monsterSwapColumns {
			return nil, fmt.Errorf("%s: line %q has %d of %d columns", MonsterSwapTableFile, line, len(cols), monsterSwapColumns)
		}
		swap := MonsterSwap{From: strings.ToUpper(strings.TrimSpace(cols[1])), To: strings.ToUpper(strings.TrimSpace(cols[2]))}
		if swap.From == "" || swap.To == "" || swap.From == swap.To {
			return nil, fmt.Errorf("%s: line %q needs two different monster codenames", MonsterSwapTableFile, line)
		}
		if from[swap.From] {
			return nil, fmt.Errorf("%s: line %q replaces %s a second time", MonsterSwapTableFile, line, swap.From)
		}
		from[swap.From] = true
		swaps = append(swaps, swap)
	}
	for _, swap := range swaps {
		if from[swap.To] {
			return nil, fmt.Errorf("%s: %s replaces %s and is replaced itself; a replacement must be a monster that stays", MonsterSwapTableFile, swap.To, swap.From)
		}
	}
	return swaps, nil
}

/*
================
monsterSwapCovers

Whether nest is ordinary open-world population a swap may change; the file
banner lists what is not.
================
*/
func monsterSwapCovers(nest NestRow, ref MonsterRef) bool {
	if ref.Structure || ref.TrainingDummy || TradeNpcMonster(ref) || NestIsUnique(nest, ref) {
		return false
	}
	if nest.OwnTable || nest.EventStructID != 0 || nest.HasRarityOverride {
		return false
	}
	return nest.WorldCode == "" || nest.WorldCode == monsterSwapDefaultWorld
}

/*
================
Template.WithMonsterSwaps

The template with every covered nest of a replaced monster holding its
replacement, and how many nests changed. A codename the shard does not
have, or a unique, a structure or a job monster as the replacement, is an
error that names the table and the row's monsters.
================
*/
func (t Template) WithMonsterSwaps(swaps []MonsterSwap) (Template, int, error) {
	if len(swaps) == 0 {
		return t, 0, nil
	}
	byCode := make(map[string]MonsterRef, len(t.Refs))
	for _, ref := range t.Refs {
		byCode[strings.ToUpper(ref.Codename)] = ref
	}
	replacement := make(map[uint32]MonsterRef, len(swaps))
	for _, swap := range swaps {
		from, known := byCode[swap.From]
		if !known {
			return t, 0, fmt.Errorf("%s: %s is not an installed monster", MonsterSwapTableFile, swap.From)
		}
		to, known := byCode[swap.To]
		if !known {
			return t, 0, fmt.Errorf("%s: %s is not an installed monster", MonsterSwapTableFile, swap.To)
		}
		if to.Structure || to.TrainingDummy || TradeNpcMonster(to) || to.MonsterType&uniqueRarityMask == uniqueRarity {
			return t, 0, fmt.Errorf("%s: %s cannot replace %s: a replacement is an ordinary monster", MonsterSwapTableFile, swap.To, swap.From)
		}
		replacement[from.RefObjID] = to
	}
	// The tactics a replacement brings: those of its first open-world nest.
	tactics := make(map[uint32]NestRow)
	for _, nest := range t.Nests {
		ref, known := t.Refs[nest.RefObjID]
		if _, seen := tactics[nest.RefObjID]; seen || !known || !monsterSwapCovers(nest, ref) {
			continue
		}
		tactics[nest.RefObjID] = nest
	}
	nests := append([]NestRow(nil), t.Nests...)
	swapped := 0
	for index := range nests {
		nest := &nests[index]
		ref, known := t.Refs[nest.RefObjID]
		to, replaced := replacement[nest.RefObjID]
		if !known || !replaced || !monsterSwapCovers(*nest, ref) {
			continue
		}
		nest.RefObjID = to.RefObjID
		if own, has := tactics[to.RefObjID]; has {
			nest.Controls, nest.HasControls = own.Controls, own.HasControls
			nest.ConditionalSkills, nest.TargetPolicy = own.ConditionalSkills, own.TargetPolicy
			nest.Aggressive, nest.SightRange, nest.NativeTacticsFlags = own.Aggressive, own.SightRange, own.NativeTacticsFlags
			nest.HasChampionTactics, nest.ChampionTactics = own.HasChampionTactics, own.ChampionTactics
		}
		swapped++
	}
	if swapped == 0 {
		return t, 0, nil
	}
	result := TemplateFromParts(t.Refs, nests)
	result.EvidenceMatches = t.EvidenceMatches
	result.SummonRefs = append([]uint32(nil), t.SummonRefs...)
	return result, swapped, nil
}
