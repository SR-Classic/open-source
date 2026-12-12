/*
===========================================================================

reward.go - what a climb pays, from the shard's own table

Port-only, not native (the Tower of Death, tower.go).
A climb pays once, when it ends, for the last fifth floor it passed
(Run.Secured): whether the player left at a rest, fell or ran out of time
makes no difference. What a secured floor pays is data the operator
writes, beside the floor table:

	towerrewarddata.txt  service, tier floor, kind, item, count from,
	                     count to, plus from, plus to, chance percent

"tier floor" is the secured floor the row pays from. The rows of the
highest tier floor that is not above the secured floor are the reward: a
table with rows for 5, 10, 15, 20 and 25 pays the rows of 25 for floor 25
and for every secured floor above it, and nothing of the lower tiers on
top. Every row of the tier is rolled on its own: "chance percent" is the
chance that the row pays at all, 100 for always.

"kind" EQUIPMENT pays pieces of equipment fitting the player's level,
drawn among everything the game drops at that level (weapons, shields,
accessories and every armour of both races); "item" is then NORMAL for
plain pieces or STAR for Seal of Star pieces. "count from" to "count to"
is how many pieces the row pays, and each piece draws its own plus between
"plus from" and "plus to". "kind" ITEM pays one named item: "item" is its
codename, the counts are the size of the stack and the two plus cells are
0.

The table is optional: a tower without it runs and pays nothing. A table
that is there is checked at startup like the floor table.

===========================================================================
*/

package tower

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RewardTableFile is the reward table in the text data directory.
const RewardTableFile = "towerrewarddata.txt"

// rewardColumns is the width of one row: the cells named in the banner.
const rewardColumns = 9

// The words of the kind and item cells.
const (
	rewardKindEquipment = "EQUIPMENT"
	rewardKindItem      = "ITEM"
	rewardNormal        = "NORMAL"
	rewardStar          = "STAR"
)

// The bounds of the cells.
const (
	// MaxRewardPieces bounds the pieces of one equipment row.
	MaxRewardPieces = 50
	// MaxRewardStack bounds the stack of one item row.
	MaxRewardStack = 50000
	// MaxRewardPlus bounds a piece's plus.
	MaxRewardPlus = 12
	// MaxRewardRows bounds the rows of one tier, so a reward always fits
	// the window that lists it.
	MaxRewardRows = 12
	// fullChance is a row that always pays.
	fullChance = 100
)

/*
================
RewardRow

One row in service. Equipment rows have no codename; Star says Seal of
Star pieces.
================
*/
type RewardRow struct {
	Tier      int
	Equipment bool
	Star      bool
	Codename  string
	CountFrom int
	CountTo   int
	PlusFrom  int
	PlusTo    int
	Chance    int
}

/*
================
Rewards

The loaded reward table. A nil table pays nothing.
================
*/
type Rewards struct {
	tiers  map[int][]RewardRow
	floors []int
}

/*
================
RewardSources

What the table is checked against: Item answers whether a codename is an
item of the shard.
================
*/
type RewardSources struct {
	Item func(codename string) bool
}

/*
================
RewardPick

One thing a rolled reward holds: a piece of equipment at its plus, or
Count of a named item.
================
*/
type RewardPick struct {
	Equipment bool
	Star      bool
	Codename  string
	Count     int
	Plus      int
}

/*
================
LoadRewards

Reads and validates the reward table; nil without an error when the shard
has none. read decodes one text table.
================
*/
func LoadRewards(dir string, sources RewardSources, read func(path string) [][]string) (*Rewards, error) {
	path := filepath.Join(dir, RewardTableFile)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("tower: %s: %w", RewardTableFile, err)
	}
	return CompileRewards(read(path), sources)
}

/*
================
CompileRewards

The rewards from decoded rows of the reward table.
================
*/
func CompileRewards(rows [][]string, sources RewardSources) (*Rewards, error) {
	rewards := &Rewards{tiers: map[int][]RewardRow{}}
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < rewardColumns {
			return nil, fmt.Errorf("tower: %s row %q has %d of %d columns", RewardTableFile, strings.Join(cols, " "), len(cols), rewardColumns)
		}
		row, err := compileRewardRow(cols, sources)
		if err != nil {
			return nil, err
		}
		if len(rewards.tiers[row.Tier]) == MaxRewardRows {
			return nil, fmt.Errorf("tower: %s has more than %d rows for tier floor %d", RewardTableFile, MaxRewardRows, row.Tier)
		}
		rewards.tiers[row.Tier] = append(rewards.tiers[row.Tier], row)
	}
	if len(rewards.tiers) == 0 {
		return nil, fmt.Errorf("tower: %s has no row in service", RewardTableFile)
	}
	for floor := range rewards.tiers {
		rewards.floors = append(rewards.floors, floor)
	}
	sort.Ints(rewards.floors)
	return rewards, nil
}

/*
================
compileRewardRow

One row, cell by cell.
================
*/
func compileRewardRow(cols []string, sources RewardSources) (RewardRow, error) {
	refuse := func(format string, args ...any) (RewardRow, error) {
		return RewardRow{}, fmt.Errorf("tower: %s row %q: %s", RewardTableFile, strings.Join(cols, " "), fmt.Sprintf(format, args...))
	}
	var row RewardRow
	var err error
	if row.Tier, err = rewardNumber(cols, 1, "tier floor", TierFloors, MaxFloors); err != nil {
		return RewardRow{}, err
	}
	if row.Tier%TierFloors != 0 {
		return refuse("tier floor %d is not a multiple of %d", row.Tier, TierFloors)
	}
	item := strings.ToUpper(strings.TrimSpace(cols[3]))
	most := MaxRewardStack
	switch strings.ToUpper(strings.TrimSpace(cols[2])) {
	case rewardKindEquipment:
		row.Equipment, most = true, MaxRewardPieces
		switch item {
		case rewardNormal:
		case rewardStar:
			row.Star = true
		default:
			return refuse("equipment is %s or %s, not %q", rewardNormal, rewardStar, cols[3])
		}
	case rewardKindItem:
		if sources.Item == nil || !sources.Item(item) {
			return refuse("%q is not an item of this shard", item)
		}
		row.Codename = item
	default:
		return refuse("kind is %s or %s, not %q", rewardKindEquipment, rewardKindItem, cols[2])
	}
	if row.CountFrom, err = rewardNumber(cols, 4, "count from", 0, most); err != nil {
		return RewardRow{}, err
	}
	if row.CountTo, err = rewardNumber(cols, 5, "count to", max(row.CountFrom, 1), most); err != nil {
		return RewardRow{}, err
	}
	if row.PlusFrom, err = rewardNumber(cols, 6, "plus from", 0, MaxRewardPlus); err != nil {
		return RewardRow{}, err
	}
	if row.PlusTo, err = rewardNumber(cols, 7, "plus to", row.PlusFrom, MaxRewardPlus); err != nil {
		return RewardRow{}, err
	}
	if !row.Equipment && row.PlusTo != 0 {
		return refuse("only equipment has a plus")
	}
	if row.Chance, err = rewardNumber(cols, 8, "chance percent", 1, fullChance); err != nil {
		return RewardRow{}, err
	}
	return row, nil
}

/*
================
rewardNumber

One whole-number cell of the reward table inside its bounds.
================
*/
func rewardNumber(cols []string, index int, name string, low, high int) (int, error) {
	value, err := cellNumber(cols, index, name, low, high)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", RewardTableFile, err)
	}
	return value, nil
}

/*
================
Rewards.Tier

The rows a secured floor pays: those of the highest tier floor not above
it. Nil below the first tier and without a table.
================
*/
func (r *Rewards) Tier(secured int) []RewardRow {
	if r == nil {
		return nil
	}
	var rows []RewardRow
	for _, floor := range r.floors {
		if floor > secured {
			break
		}
		rows = r.tiers[floor]
	}
	return rows
}

/*
================
Rewards.Roll

One reward for a secured floor. draw(n) answers a number from 0 to n-1.
Every row is rolled on its own: whether it pays, how many, and for each
piece of equipment its plus.
================
*/
func (r *Rewards) Roll(secured int, draw func(n int) int) []RewardPick {
	var picks []RewardPick
	for _, row := range r.Tier(secured) {
		if row.Chance < fullChance && draw(fullChance) >= row.Chance {
			continue
		}
		count := row.CountFrom + draw(row.CountTo-row.CountFrom+1)
		if count == 0 {
			continue
		}
		if !row.Equipment {
			picks = append(picks, RewardPick{Codename: row.Codename, Count: count})
			continue
		}
		for range count {
			picks = append(picks, RewardPick{Equipment: true, Star: row.Star, Count: 1,
				Plus: row.PlusFrom + draw(row.PlusTo-row.PlusFrom+1)})
		}
	}
	return picks
}

/*
================
Rewards.Summary

What a secured floor pays, in one line for the player's display:
"2-7 items (+0 to +5), Seal of Star chance, supplies". Empty when it pays
nothing.
================
*/
func (r *Rewards) Summary(secured int) string {
	var parts []string
	star, supplies := false, false
	for _, row := range r.Tier(secured) {
		switch {
		case !row.Equipment:
			supplies = true
		case row.Star:
			star = true
		default:
			parts = append(parts, fmt.Sprintf("%s items (%s)", span(row.CountFrom, row.CountTo, ""), span(row.PlusFrom, row.PlusTo, "+")))
		}
	}
	if star {
		parts = append(parts, "Seal of Star chance")
	}
	if supplies {
		parts = append(parts, "supplies")
	}
	return strings.Join(parts, ", ")
}

/*
================
span

"3" for one number, "2-7" for a range of counts, "+0 to +5" for a range
with a sign.
================
*/
func span(from, to int, sign string) string {
	switch {
	case from == to:
		return fmt.Sprintf("%s%d", sign, from)
	case sign == "":
		return fmt.Sprintf("%d-%d", from, to)
	}
	return fmt.Sprintf("%s%d to %s%d", sign, from, sign, to)
}
