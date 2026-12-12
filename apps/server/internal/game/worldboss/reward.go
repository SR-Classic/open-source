/*
===========================================================================

reward.go - what a world boss pays, from the shard's own tables

Port-only, not native (the world bosses, worldboss.go).
A boss drops nothing on the ground. Every player who earned the kill is
paid on his own, and what he is paid is data the operator writes:

	worldbossrewarddata.txt  service, event, kind, item, count from,
	                         count to, plus from, plus to, chance percent
	worldbossgroupdata.txt   service, group, item, weight

Every row of an event is rolled on its own for every player: "chance
percent" is the chance that the row pays at all, 100 for always. The
kinds:

	ITEM       one named item; the counts are the size of the stack, or,
	           for a piece of equipment, how many pieces
	GROUP      one item drawn from a group of the group table, by weight;
	           "count" is how many draws the row makes
	EQUIPMENT  pieces fitting the player's level, drawn among everything
	           the game drops at that level; "item" is NORMAL or STAR
	EXP        experience points; the counts are the amount
	SP         skill points; the counts are the amount

"plus from" to "plus to" is the plus of a piece of equipment, drawn for
each piece; a row that pays no equipment writes 0 in both. A named or
drawn item that is no equipment ignores the plus.

Both tables are optional: without the reward table a kill pays nothing.
Tables that are there are checked at startup.

===========================================================================
*/

package worldboss

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The reward tables in the text data directory.
const (
	RewardTableFile = "worldbossrewarddata.txt"
	GroupTableFile  = "worldbossgroupdata.txt"
)

// The widths of the rows.
const (
	rewardColumns = 9
	groupColumns  = 4
)

// RewardKind is what a row pays.
type RewardKind string

// The words of the kind cell.
const (
	RewardItem      RewardKind = "ITEM"
	RewardGroup     RewardKind = "GROUP"
	RewardEquipment RewardKind = "EQUIPMENT"
	RewardExp       RewardKind = "EXP"
	RewardSP        RewardKind = "SP"
)

// The words of an equipment row's item cell.
const (
	rewardNormal = "NORMAL"
	rewardStar   = "STAR"
)

// The bounds of the cells.
const (
	// MaxRewardPieces bounds the pieces or draws of one row.
	MaxRewardPieces = 50
	// MaxRewardStack bounds the stack of one item row.
	MaxRewardStack = 50000
	// MaxRewardPoints bounds the experience or skill points of one row.
	MaxRewardPoints = 2000000000
	// MaxRewardPlus bounds a piece's plus.
	MaxRewardPlus = 12
	// MaxRewardRows bounds the rows of one event.
	MaxRewardRows = 24
	// MaxGroupWeight bounds one item's weight in its group.
	MaxGroupWeight = 1000000
	// fullChance is a row that always pays.
	fullChance = 100
)

/*
================
RewardRow

One row in service. Name is the item's codename, the group's name, or
NORMAL / STAR, by Kind.
================
*/
type RewardRow struct {
	Kind      RewardKind
	Name      string
	CountFrom int
	CountTo   int
	PlusFrom  int
	PlusTo    int
	Chance    int
}

// groupItem is one item of a group with its weight.
type groupItem struct {
	codename string
	weight   int
}

/*
================
Rewards

The loaded reward tables. A nil table pays nothing.
================
*/
type Rewards struct {
	rows   map[Kind][]RewardRow
	groups map[string][]groupItem
}

/*
================
RewardSources

What the tables are checked against: Item answers whether a codename is an
item of the shard.
================
*/
type RewardSources struct {
	Item func(codename string) bool
}

/*
================
RewardPick

One thing a rolled reward holds. Codename is set for a named or drawn
item, Equipment for a piece fitting the player's level (Star: Seal of
Star); Count is the stack, the pieces or the points.
================
*/
type RewardPick struct {
	Kind      RewardKind
	Codename  string
	Equipment bool
	Star      bool
	Count     int
	Plus      int
}

/*
================
LoadRewards

Reads and validates the reward tables; nil without an error when the shard
has no reward table. read decodes one text table.
================
*/
func LoadRewards(dir string, sources RewardSources, read func(path string) [][]string) (*Rewards, error) {
	present := func(name string) (bool, error) {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, fmt.Errorf("worldboss: %s: %w", name, err)
		}
		return true, nil
	}
	hasRewards, err := present(RewardTableFile)
	if err != nil || !hasRewards {
		return nil, err
	}
	var groupRows [][]string
	hasGroups, err := present(GroupTableFile)
	if err != nil {
		return nil, err
	}
	if hasGroups {
		groupRows = read(filepath.Join(dir, GroupTableFile))
	}
	return CompileRewards(read(filepath.Join(dir, RewardTableFile)), groupRows, sources)
}

/*
================
CompileRewards

The rewards from decoded rows of the two tables.
================
*/
func CompileRewards(rewardRows, groupRows [][]string, sources RewardSources) (*Rewards, error) {
	rewards := &Rewards{rows: map[Kind][]RewardRow{}, groups: map[string][]groupItem{}}
	for _, cols := range groupRows {
		if !inService(cols) {
			continue
		}
		if len(cols) < groupColumns {
			return nil, fmt.Errorf("worldboss: %s row %q has %d of %d columns", GroupTableFile, strings.Join(cols, " "), len(cols), groupColumns)
		}
		group := strings.ToUpper(strings.TrimSpace(cols[1]))
		codename := strings.ToUpper(strings.TrimSpace(cols[2]))
		if group == "" {
			return nil, fmt.Errorf("worldboss: %s row %q names no group", GroupTableFile, strings.Join(cols, " "))
		}
		if sources.Item == nil || !sources.Item(codename) {
			return nil, fmt.Errorf("worldboss: %s row %q: %q is not an item of this shard", GroupTableFile, strings.Join(cols, " "), codename)
		}
		weight, err := cellNumber(GroupTableFile, cols, 3, "weight", 1, MaxGroupWeight)
		if err != nil {
			return nil, err
		}
		rewards.groups[group] = append(rewards.groups[group], groupItem{codename: codename, weight: weight})
	}
	for _, cols := range rewardRows {
		if !inService(cols) {
			continue
		}
		kind, row, err := rewards.compileRow(cols, sources)
		if err != nil {
			return nil, err
		}
		if len(rewards.rows[kind]) == MaxRewardRows {
			return nil, fmt.Errorf("worldboss: %s has more than %d rows for %s", RewardTableFile, MaxRewardRows, kind)
		}
		rewards.rows[kind] = append(rewards.rows[kind], row)
	}
	if len(rewards.rows) == 0 {
		return nil, fmt.Errorf("worldboss: %s has no row in service", RewardTableFile)
	}
	return rewards, nil
}

/*
================
Rewards.compileRow

One row of the reward table, cell by cell.
================
*/
func (r *Rewards) compileRow(cols []string, sources RewardSources) (Kind, RewardRow, error) {
	refuse := func(format string, args ...any) (Kind, RewardRow, error) {
		return "", RewardRow{}, fmt.Errorf("worldboss: %s row %q: %s", RewardTableFile, strings.Join(cols, " "), fmt.Sprintf(format, args...))
	}
	if len(cols) < rewardColumns {
		return refuse("has %d of %d columns", len(cols), rewardColumns)
	}
	event, err := cellKind(RewardTableFile, cols, 1)
	if err != nil {
		return "", RewardRow{}, err
	}
	row := RewardRow{Kind: RewardKind(strings.ToUpper(strings.TrimSpace(cols[2]))), Name: strings.ToUpper(strings.TrimSpace(cols[3]))}
	most, plus := MaxRewardPieces, true
	switch row.Kind {
	case RewardItem:
		if sources.Item == nil || !sources.Item(row.Name) {
			return refuse("%q is not an item of this shard", row.Name)
		}
		most = MaxRewardStack
	case RewardGroup:
		if len(r.groups[row.Name]) == 0 {
			return refuse("%s has no item for group %q", GroupTableFile, row.Name)
		}
	case RewardEquipment:
		if row.Name != rewardNormal && row.Name != rewardStar {
			return refuse("equipment is %s or %s, not %q", rewardNormal, rewardStar, cols[3])
		}
	case RewardExp, RewardSP:
		most, plus = MaxRewardPoints, false
	default:
		return refuse("kind %q is not %s, %s, %s, %s or %s", cols[2], RewardItem, RewardGroup, RewardEquipment, RewardExp, RewardSP)
	}
	number := func(index int, name string, low, high int) (int, error) {
		return cellNumber(RewardTableFile, cols, index, name, low, high)
	}
	if row.CountFrom, err = number(4, "count from", 0, most); err != nil {
		return "", RewardRow{}, err
	}
	if row.CountTo, err = number(5, "count to", max(row.CountFrom, 1), most); err != nil {
		return "", RewardRow{}, err
	}
	if row.PlusFrom, err = number(6, "plus from", 0, MaxRewardPlus); err != nil {
		return "", RewardRow{}, err
	}
	if row.PlusTo, err = number(7, "plus to", row.PlusFrom, MaxRewardPlus); err != nil {
		return "", RewardRow{}, err
	}
	if !plus && row.PlusTo != 0 {
		return refuse("points have no plus")
	}
	if row.Chance, err = number(8, "chance percent", 1, fullChance); err != nil {
		return "", RewardRow{}, err
	}
	return event, row, nil
}

/*
================
Rewards.Roll

One player's reward for a kill of the event's boss. draw(n) answers a
number from 0 to n-1. Every row is rolled on its own: whether it pays, how
much, and for each piece its plus. A named item comes as one pick with its
count; the caller splits it into pieces when it is equipment.
================
*/
func (r *Rewards) Roll(event Kind, draw func(n int) int) []RewardPick {
	if r == nil {
		return nil
	}
	var picks []RewardPick
	for _, row := range r.rows[event] {
		if row.Chance < fullChance && draw(fullChance) >= row.Chance {
			continue
		}
		count := row.CountFrom + draw(row.CountTo-row.CountFrom+1)
		if count == 0 {
			continue
		}
		plus := func() int { return row.PlusFrom + draw(row.PlusTo-row.PlusFrom+1) }
		switch row.Kind {
		case RewardExp, RewardSP:
			picks = append(picks, RewardPick{Kind: row.Kind, Count: count})
		case RewardItem:
			picks = append(picks, RewardPick{Kind: row.Kind, Codename: row.Name, Count: count, Plus: plus()})
		case RewardGroup:
			for range count {
				picks = append(picks, RewardPick{Kind: row.Kind, Codename: r.drawGroup(row.Name, draw), Count: 1, Plus: plus()})
			}
		case RewardEquipment:
			for range count {
				picks = append(picks, RewardPick{Kind: row.Kind, Equipment: true, Star: row.Name == rewardStar, Count: 1, Plus: plus()})
			}
		}
	}
	return picks
}

/*
================
Rewards.drawGroup

One item of a group, by weight.
================
*/
func (r *Rewards) drawGroup(group string, draw func(n int) int) string {
	items := r.groups[group]
	total := 0
	for _, item := range items {
		total += item.weight
	}
	roll := draw(total)
	for _, item := range items {
		if roll < item.weight {
			return item.codename
		}
		roll -= item.weight
	}
	return items[len(items)-1].codename
}
