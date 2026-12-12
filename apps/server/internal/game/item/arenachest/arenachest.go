/*
===========================================================================

arenachest.go - the Survival Arena's reward chest from the shard's own tables

Port-only, not native. The Survival Arena (SRO_SOOK_SURVIVAL_ARENA, itself
port-only) fills its reward chest from the level tables: gear of the
character's level with fixed seal odds per stage. With
SRO_ARENA_CHEST_TABLES on, the chest is drawn from three tables the operator
writes instead, so every item a chest may hold is named. Unset or "off" the
tables are never read and the chest is the arena's own.

The tables are data, not code, beside the other text tables:

	arenachestslotdata.txt  service, stage, slots from, slots to
	arenachestsortdata.txt  service, stage, sort, chance, plus from, plus to,
	                        sure slots
	arenachestitemdata.txt  service, sort, item codename, count, weight

A chest is rolled in two steps, so the odds of a kind of reward are one
number and not the sum of hundreds of item weights:

  - slots: a stage's chest has between "from" and "to" slots, both included.
  - sort: a slot first draws its sort among the stage's sort rows, by their
    chance relative to each other. "sure slots" of a row are filled from
    that sort before any slot is drawn; they are part of the chest's slots,
    not on top of them. A row with chance 0 and sure slots is a sort the
    stage only ever pays as a promise.
  - item: the slot then draws one item of that sort, by weight. A piece of
    equipment is paid once, with a plus between the sort row's "plus from"
    and "plus to"; anything else is paid as a stack of "count".

A row whose first cell is not "1" is out of service, as in the game's own
tables, so a comment or header line never counts. Every row in service is
checked at startup against the installed items: a missing table, a stage
without slots or sorts, a sort without items or an unknown item fails the
start, so a half-read chest never reaches a player.

===========================================================================
*/

package arenachest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

// EnvArenaChestTables names the setting: "on" serves the tables.
const EnvArenaChestTables = "SRO_ARENA_CHEST_TABLES"

// The tables in the text data directory.
const (
	SlotTableFile = "arenachestslotdata.txt"
	SortTableFile = "arenachestsortdata.txt"
	ItemTableFile = "arenachestitemdata.txt"
)

// The widths of one row of each table: the cells named in the banner.
const (
	slotColumns = 4
	sortColumns = 7
	itemColumns = 5
)

// The bounds of the cells.
const (
	// Stages is how many stages the arena has; a chest belongs to one.
	Stages = 5
	// MaxSlots is the arena chest's own ceiling (action.arenaChestLimit);
	// the capacity tunable may hold a chest lower still.
	MaxSlots = 200
	// maxPlus is the highest enhancement a row may promise.
	maxPlus = 12
	// maxChance and maxWeight bound one row's share; the sums stay far
	// inside an int.
	maxChance = 1000000
	maxWeight = 1000000
	// maxCount is the largest stack a row may name; the item's own stack
	// limit is checked on top of it.
	maxCount = 50000
)

/*
================
Sort

One sort row of a stage: how often a slot is of this sort, the plus its
equipment carries and how many slots it fills for sure.
================
*/
type Sort struct {
	Name             string
	Chance           int
	PlusMin, PlusMax int
	Sure             int
}

/*
================
Item

One item row of a sort.
================
*/
type Item struct {
	Codename  string
	Count     int
	Weight    int
	Equipment bool
}

/*
================
Pick

One slot of a rolled chest: the item, its stack and, for equipment, its plus.
================
*/
type Pick struct {
	Codename  string
	Count     int
	Plus      int
	Equipment bool
}

// stage is one stage's slot range and sort rows.
type stage struct {
	slotsMin, slotsMax int
	sorts              []Sort
	chanceTotal        int
}

/*
================
Chest

The loaded tables. A nil chest is the arena's own chest.
================
*/
type Chest struct {
	stages [Stages]stage
	items  map[string][]Item
	totals map[string]int
}

/*
================
Sources

What the tables are checked against: the installed items by codename, and
the stack an item holds on this shard (the item's own limit as the shard's
stack settings raise it).
================
*/
type Sources struct {
	Items    enterworld.ItemRefSource
	MaxStack func(ref *enterworld.ItemRef) int
}

/*
================
ParseEnabled

"" and "off" keep the arena's own chest (false); "on" serves the tables. A
malformed value is an error so a typo never ships the other rule silently.
================
*/
func ParseEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvArenaChestTables, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvArenaChestTables))
}

/*
================
Load

Reads and validates the three tables against the shard's items. read
decodes one text table.
================
*/
func Load(dir string, sources Sources, read func(path string) [][]string) (*Chest, error) {
	var rows [3][][]string
	for i, name := range [3]string{SlotTableFile, SortTableFile, ItemTableFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("arenachest: %s is on but %s is missing: %w", EnvArenaChestTables, name, err)
		}
		rows[i] = read(path)
	}
	return Compile(rows[0], rows[1], rows[2], sources)
}

/*
================
Compile

The chest from decoded rows of the slot, sort and item tables. Every row in
service is validated, and so is the whole: each stage has its slots and at
least one sort, each sort a stage names has items, and a stage's sure slots
fit in its smallest chest.
================
*/
func Compile(slotRows, sortRows, itemRows [][]string, sources Sources) (*Chest, error) {
	chest := &Chest{items: map[string][]Item{}, totals: map[string]int{}}
	if err := chest.compileItems(itemRows, sources); err != nil {
		return nil, err
	}
	if err := chest.compileSlots(slotRows); err != nil {
		return nil, err
	}
	if err := chest.compileSorts(sortRows); err != nil {
		return nil, err
	}
	for index, st := range chest.stages {
		number := index + 1
		if st.slotsMax == 0 {
			return nil, fmt.Errorf("arenachest: %s has no row for stage %d", SlotTableFile, number)
		}
		if len(st.sorts) == 0 {
			return nil, fmt.Errorf("arenachest: %s has no row for stage %d", SortTableFile, number)
		}
		sure := 0
		for _, sort := range st.sorts {
			sure += sort.Sure
		}
		if sure > st.slotsMin {
			return nil, fmt.Errorf("arenachest: stage %d promises %d sure slots but its smallest chest has %d", number, sure, st.slotsMin)
		}
		if st.chanceTotal == 0 && sure < st.slotsMax {
			return nil, fmt.Errorf("arenachest: stage %d has no sort with a chance, so its slots beyond the %d sure ones cannot be filled", number, sure)
		}
	}
	return chest, nil
}

/*
================
Chest.compileItems
================
*/
func (c *Chest) compileItems(rows [][]string, sources Sources) error {
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < itemColumns {
			return shortRow(ItemTableFile, cols, itemColumns)
		}
		sort, codename := sortName(cols[1]), strings.TrimSpace(cols[2])
		if sort == "" || codename == "" {
			return fmt.Errorf("arenachest: %s row %q names no sort or no item", ItemTableFile, strings.Join(cols, " "))
		}
		count, err := cellNumber(ItemTableFile, cols, 3, "count", 1, maxCount)
		if err != nil {
			return err
		}
		weight, err := cellNumber(ItemTableFile, cols, 4, "weight", 1, maxWeight)
		if err != nil {
			return err
		}
		ref, found := sources.Items.ItemRefByCodename(codename)
		if !found || ref == nil {
			return fmt.Errorf("arenachest: %s names the item %q, which is not installed", ItemTableFile, codename)
		}
		equipment := enterworld.IsEquipment(ref)
		if equipment && count != 1 {
			return fmt.Errorf("arenachest: %s gives %q a count of %d; a piece of equipment is paid once", ItemTableFile, codename, count)
		}
		if stack := sources.MaxStack(ref); !equipment && count > stack {
			return fmt.Errorf("arenachest: %s gives %q a count of %d; its stack holds %d", ItemTableFile, codename, count, stack)
		}
		c.items[sort] = append(c.items[sort], Item{Codename: ref.Codename, Count: count, Weight: weight, Equipment: equipment})
		c.totals[sort] += weight
	}
	return nil
}

/*
================
Chest.compileSlots
================
*/
func (c *Chest) compileSlots(rows [][]string) error {
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < slotColumns {
			return shortRow(SlotTableFile, cols, slotColumns)
		}
		number, err := cellNumber(SlotTableFile, cols, 1, "stage", 1, Stages)
		if err != nil {
			return err
		}
		from, err := cellNumber(SlotTableFile, cols, 2, "slots from", 1, MaxSlots)
		if err != nil {
			return err
		}
		to, err := cellNumber(SlotTableFile, cols, 3, "slots to", from, MaxSlots)
		if err != nil {
			return err
		}
		st := &c.stages[number-1]
		if st.slotsMax != 0 {
			return fmt.Errorf("arenachest: %s has two rows for stage %d", SlotTableFile, number)
		}
		st.slotsMin, st.slotsMax = from, to
	}
	return nil
}

/*
================
Chest.compileSorts
================
*/
func (c *Chest) compileSorts(rows [][]string) error {
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < sortColumns {
			return shortRow(SortTableFile, cols, sortColumns)
		}
		number, err := cellNumber(SortTableFile, cols, 1, "stage", 1, Stages)
		if err != nil {
			return err
		}
		name := sortName(cols[2])
		if len(c.items[name]) == 0 {
			return fmt.Errorf("arenachest: %s stage %d names the sort %q, which has no item in %s", SortTableFile, number, strings.TrimSpace(cols[2]), ItemTableFile)
		}
		chance, err := cellNumber(SortTableFile, cols, 3, "chance", 0, maxChance)
		if err != nil {
			return err
		}
		plusMin, err := cellNumber(SortTableFile, cols, 4, "plus from", 0, maxPlus)
		if err != nil {
			return err
		}
		plusMax, err := cellNumber(SortTableFile, cols, 5, "plus to", plusMin, maxPlus)
		if err != nil {
			return err
		}
		sure, err := cellNumber(SortTableFile, cols, 6, "sure slots", 0, MaxSlots)
		if err != nil {
			return err
		}
		if chance == 0 && sure == 0 {
			return fmt.Errorf("arenachest: %s stage %d sort %q has neither a chance nor a sure slot", SortTableFile, number, name)
		}
		st := &c.stages[number-1]
		for _, other := range st.sorts {
			if other.Name == name {
				return fmt.Errorf("arenachest: %s has two rows for stage %d sort %q", SortTableFile, number, name)
			}
		}
		st.sorts = append(st.sorts, Sort{Name: name, Chance: chance, PlusMin: plusMin, PlusMax: plusMax, Sure: sure})
		st.chanceTotal += chance
	}
	return nil
}

/*
================
Chest.Roll

One stage's chest, at most room slots: the sure slots first, in the order
of the sort rows, then the drawn ones. draw(n) answers a number from 0 to
n-1; the chest asks nothing else of chance, so the caller's dice decide
everything. A stage outside the arena's five has no chest.
================
*/
func (c *Chest) Roll(number, room int, draw func(n int) int) []Pick {
	if c == nil || number < 1 || number > Stages || draw == nil {
		return nil
	}
	st := c.stages[number-1]
	slots := min(st.slotsMin+draw(st.slotsMax-st.slotsMin+1), room)
	picks := make([]Pick, 0, max(slots, 0))
	for _, sort := range st.sorts {
		for range sort.Sure {
			if len(picks) < slots {
				picks = append(picks, c.pick(sort, draw))
			}
		}
	}
	for len(picks) < slots && st.chanceTotal > 0 {
		wanted := draw(st.chanceTotal)
		for _, sort := range st.sorts {
			if wanted < sort.Chance {
				picks = append(picks, c.pick(sort, draw))
				break
			}
			wanted -= sort.Chance
		}
	}
	return picks
}

/*
================
Chest.pick

One item of a sort, by weight, with the sort row's plus for equipment.
================
*/
func (c *Chest) pick(sort Sort, draw func(n int) int) Pick {
	wanted := draw(c.totals[sort.Name])
	rows := c.items[sort.Name]
	chosen := rows[len(rows)-1]
	for _, item := range rows {
		if wanted < item.Weight {
			chosen = item
			break
		}
		wanted -= item.Weight
	}
	pick := Pick{Codename: chosen.Codename, Count: chosen.Count, Equipment: chosen.Equipment}
	if chosen.Equipment {
		pick.Plus = sort.PlusMin + draw(sort.PlusMax-sort.PlusMin+1)
	}
	return pick
}

/*
================
inService

A row whose first cell is "1"; comment and header lines never are.
================
*/
func inService(cols []string) bool {
	return len(cols) > 0 && strings.TrimSpace(cols[0]) == "1"
}

/*
================
sortName

A sort's name as the tables are joined on it: trimmed, case ignored.
================
*/
func sortName(cell string) string {
	return strings.ToUpper(strings.TrimSpace(cell))
}

/*
================
shortRow
================
*/
func shortRow(file string, cols []string, want int) error {
	return fmt.Errorf("arenachest: %s row %q has %d of %d columns", file, strings.Join(cols, " "), len(cols), want)
}

/*
================
cellNumber

One whole-number cell inside its bounds.
================
*/
func cellNumber(file string, cols []string, index int, name string, low, high int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(cols[index]))
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("arenachest: %s row %q: %s %q is not a number from %d to %d",
			file, strings.Join(cols, " "), name, cols[index], low, high)
	}
	return value, nil
}
