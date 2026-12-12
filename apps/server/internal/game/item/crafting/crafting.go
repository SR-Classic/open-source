/*
===========================================================================

crafting.go - crafted boxes and their loot tables (port-only, not native)

Package crafting owns the shard's box table: which items are boxes a
recipe tablet may produce, and what a box holds. The original game has
neither. With SRO_UNDERWORLD_CRAFTING on, an alchemy tablet may name a
listed box as its product (alchemy.Catalog.CraftProducts) and a listed box
opens from the bag into one weighted roll of its rows (action/craftbox.go).
Unset or "off" is native: the table is never read, no tablet yields a box
and no box opens.

The table is data, not code: craftboxdata.txt beside the other text
tables, one row per possible content of a box.

===========================================================================
*/

package crafting

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

// EnvUnderworldCrafting names the setting: "on" or "off".
const EnvUnderworldCrafting = "SRO_UNDERWORLD_CRAFTING"

// BoxTableFile is the box table in the text data directory.
const BoxTableFile = "craftboxdata.txt"

// boxTableColumns is a row's least width: service flag, box, item, weight,
// smallest and largest count. A seventh cell, the announce flag, is
// optional and off when absent.
const boxTableColumns = 6

// announceColumn is the optional seventh cell: "1" tells the whole shard
// when this row is rolled, "0" or nothing keeps it quiet.
const announceColumn = 6

// maxBoxWeight bounds one box's summed weights, so a 30-bit draw spreads
// evenly over them (Pick).
const maxBoxWeight = 1 << 20

// maxEntryCount is the largest stack one opening may grant.
const maxEntryCount = 0xFFFF

// boxTypeIDs is the only item type a box may have: the bag item no native
// use family claims by type (Pandora's Box, admitted by its codename).
var boxTypeIDs = [4]int64{3, 3, 15, 1}

/*
================
Entry

One possible content of a box: the item, its share of the box's summed
weights, the count range one opening grants, and whether rolling it is
announced to the shard.
================
*/
type Entry struct {
	Item     string
	Weight   uint32
	Min, Max uint32
	Announce bool
}

/*
================
Table

The loaded box table. A nil table is the native game: it holds no box.
================
*/
type Table struct {
	boxes  map[string][]Entry
	totals map[string]uint32
}

/*
================
ParseEnabled

"" and "off" are native (false); "on" serves the box table. A malformed
value is an error so a typo never ships the other rule silently.
================
*/
func ParseEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvUnderworldCrafting, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvUnderworldCrafting))
}

/*
================
Load

Reads and validates the box table. Every row must pass: a missing file, an
unknown item or a malformed number fails startup, so a half-read table
never reaches gameplay.
================
*/
func Load(dir string, source enterworld.ItemRefSource) (*Table, error) {
	path := filepath.Join(dir, BoxTableFile)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("crafting: %s is on but its box table is missing: %w", EnvUnderworldCrafting, err)
	}
	return Compile(enterworld.ReadTextdataFile(path), source)
}

/*
================
LoadFile

Reads another table of the box table's shape: the same columns and the
same checks under another file name, for a system that opens its own
items the same way (the lobby's reward chests). The file must exist.
================
*/
func LoadFile(dir, file string, source enterworld.ItemRefSource) (*Table, error) {
	path := filepath.Join(dir, file)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("crafting: the table %s is missing: %w", file, err)
	}
	table, err := Compile(enterworld.ReadTextdataFile(path), source)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return table, nil
}

/*
================
Compile

Builds the table from decoded rows. Rows whose first cell is not "1" are
out of service, as in the game's own tables.
================
*/
func Compile(rows [][]string, source enterworld.ItemRefSource) (*Table, error) {
	table := &Table{boxes: map[string][]Entry{}, totals: map[string]uint32{}}
	for _, cells := range rows {
		if len(cells) == 0 || cells[0] != "1" {
			continue
		}
		if len(cells) < boxTableColumns {
			return nil, fmt.Errorf("crafting: box table row %q has %d of %d columns", strings.Join(cells, " "), len(cells), boxTableColumns)
		}
		box, item := cells[1], cells[2]
		boxRef, known := source.ItemRefByCodename(box)
		if !known || boxRef == nil || boxRef.TypeIDs != boxTypeIDs {
			return nil, fmt.Errorf("crafting: box %q is not an installed item of type 3/3/15/1", box)
		}
		if itemRef, found := source.ItemRefByCodename(item); !found || itemRef == nil {
			return nil, fmt.Errorf("crafting: box %q holds unknown item %q", box, item)
		}
		numbers := [3]uint32{}
		for i := range numbers {
			value, err := strconv.ParseUint(cells[3+i], 10, 32)
			if err != nil {
				return nil, fmt.Errorf("crafting: box %q item %q: %q is not a number", box, item, cells[3+i])
			}
			numbers[i] = uint32(value)
		}
		entry := Entry{Item: item, Weight: numbers[0], Min: numbers[1], Max: numbers[2]}
		if len(cells) > announceColumn {
			switch strings.TrimSpace(cells[announceColumn]) {
			case "", "0":
			case "1":
				entry.Announce = true
			default:
				return nil, fmt.Errorf("crafting: box %q item %q: announce flag %q is not 0 or 1", box, item, cells[announceColumn])
			}
		}
		if entry.Weight == 0 || entry.Min == 0 || entry.Max < entry.Min || entry.Max > maxEntryCount {
			return nil, fmt.Errorf("crafting: box %q item %q has an invalid weight or count range", box, item)
		}
		total := table.totals[box] + entry.Weight
		if total > maxBoxWeight {
			return nil, fmt.Errorf("crafting: box %q weighs more than %d in total", box, maxBoxWeight)
		}
		table.boxes[box] = append(table.boxes[box], entry)
		table.totals[box] = total
	}
	if len(table.boxes) == 0 {
		return nil, fmt.Errorf("crafting: the box table names no box")
	}
	return table, nil
}

/*
================
Table.Holds
================
*/
func (t *Table) Holds(box string) bool {
	return t != nil && len(t.boxes[box]) > 0
}

/*
================
Table.Boxes

The boxes a tablet may produce, in the form the alchemy catalogue keeps.
================
*/
func (t *Table) Boxes() map[string]bool {
	if t == nil {
		return nil
	}
	boxes := make(map[string]bool, len(t.boxes))
	for box := range t.boxes {
		boxes[box] = true
	}
	return boxes
}

/*
================
Table.Pick

One weighted roll: draw modulo the box's summed weights, then the first
row whose running sum passes it. The rows keep their file order, so a
box's shares are exactly its weights.
================
*/
func (t *Table) Pick(box string, draw uint32) (Entry, bool) {
	if !t.Holds(box) {
		return Entry{}, false
	}
	at := draw % t.totals[box]
	for _, entry := range t.boxes[box] {
		if at < entry.Weight {
			return entry, true
		}
		at -= entry.Weight
	}
	return Entry{}, false
}

/*
================
Entry.Count

The granted count for one draw, even over Min..Max.
================
*/
func (e Entry) Count(draw uint32) uint32 {
	return e.Min + draw%(e.Max-e.Min+1)
}
