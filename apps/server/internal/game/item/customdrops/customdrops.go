/*
===========================================================================

customdrops.go - the shard's own monster drops (port-only, not native)

Package customdrops owns two tables an operator writes: what a named
monster drops on top of (or instead of) the game's own drops, and whether
that monster still leaves gold and the game's own items. The original game
has neither table. With SRO_CUSTOM_DROPS on, a kill of a listed monster
rolls each of its rows once (action/customdrops.go). Unset or "off" is
native: the tables are never read and every kill drops as the game
authors it.

The tables are data, not code, beside the other text tables:

	customdropdata.txt         service, monster, item or group, chance %, min, max
	customdropmonsterdata.txt  service, monster, gold 0/1, own items 0/1
	customdropgroupdata.txt    service, group, item, weight

A monster without a row in the second table keeps its gold and the game's
own items. A drop row may name a group of the third table instead of an
item: a row that hits then leaves one item of the group, drawn by weight,
so two rows of one group may leave the same item twice. The group table
is optional; without it every drop row names an item. A row whose first cell is not "1" is out of service, as in the
game's own tables.

===========================================================================
*/

package customdrops

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

// EnvCustomDrops names the setting: "on" or "off".
const EnvCustomDrops = "SRO_CUSTOM_DROPS"

// The two tables in the text data directory.
const (
	DropTableFile    = "customdropdata.txt"
	MonsterTableFile = "customdropmonsterdata.txt"
	GroupTableFile   = "customdropgroupdata.txt"
)

// Row widths: service flag and the cells named in the file banner.
const (
	dropTableColumns    = 6
	monsterTableColumns = 4
	groupTableColumns   = 4
)

// maxGroupWeight bounds one group's summed weights, inside the 15-bit
// draw that picks its member.
const maxGroupWeight = 1 << 15

// ChanceDomain is the draw a chance is compared with: parts per million,
// so a chance keeps four decimals of a percent.
const ChanceDomain = 1_000_000

// chancePerPercent converts a percentage into ChanceDomain parts.
const chancePerPercent = ChanceDomain / 100

// maxDropCount is the largest stack one row may leave.
const maxDropCount = 0xFFFF

/*
================
Drop

One row of a monster's own drops: the item, or the group one item is
drawn from, its chance in parts per million, and the count range one kill
leaves.
================
*/
type Drop struct {
	Item     string
	Group    []Member
	Chance   uint32
	Min, Max uint16
}

/*
================
Member

One item of a drop group and its share of the group's summed weights.
================
*/
type Member struct {
	Item   string
	Weight uint32
}

/*
================
Rule

What a listed monster keeps of the game's own kill reward.
================
*/
type Rule struct {
	Gold        bool
	NativeItems bool
}

// nativeRule is the rule of every monster the tables do not name.
var nativeRule = Rule{Gold: true, NativeItems: true}

/*
================
Table

The loaded tables. A nil table is the native game: no own drop, every
monster on the native rule.
================
*/
type Table struct {
	drops map[string][]Drop
	rules map[string]Rule
}

/*
================
Sources

What the tables are checked against: the installed items and the installed
monsters, by codename, and the drop groups.
================
*/
type Sources struct {
	Items        enterworld.ItemRefSource
	KnownMonster func(codename string) bool
	// Groups are the compiled drop groups a drop row may name (CompileGroups).
	Groups map[string][]Member
}

/*
================
ParseEnabled

"" and "off" are native (false); "on" serves the tables. A malformed value
is an error so a typo never ships the other rule silently.
================
*/
func ParseEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvCustomDrops, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvCustomDrops))
}

/*
================
Load

Reads and validates both tables. Every row must pass: a missing file, an
unknown monster or item, or a malformed number fails startup, so a
half-read table never reaches gameplay.
================
*/
func Load(dir string, sources Sources) (*Table, error) {
	var rows [2][][]string
	for i, name := range [2]string{DropTableFile, MonsterTableFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("customdrops: %s is on but %s is missing: %w", EnvCustomDrops, name, err)
		}
		rows[i] = enterworld.ReadTextdataFile(path)
	}
	var groupRows [][]string
	if path := filepath.Join(dir, GroupTableFile); fileExists(path) {
		groupRows = enterworld.ReadTextdataFile(path)
	}
	groups, err := CompileGroups(groupRows, sources)
	if err != nil {
		return nil, err
	}
	sources.Groups = groups
	return Compile(rows[0], rows[1], sources)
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
CompileGroups

Builds the drop groups from decoded rows of the group table. A group may
not carry the name of an installed item, so a drop row is never ambiguous.
================
*/
func CompileGroups(rows [][]string, sources Sources) (map[string][]Member, error) {
	groups := map[string][]Member{}
	totals := map[string]uint64{}
	for _, cells := range rows {
		if len(cells) == 0 || cells[0] != "1" {
			continue
		}
		if len(cells) < groupTableColumns {
			return nil, fmt.Errorf("customdrops: group row %q has %d of %d columns", strings.Join(cells, " "), len(cells), groupTableColumns)
		}
		group, item := strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])
		if _, isItem := sources.Items.ItemRefByCodename(group); isItem || group == "" {
			return nil, fmt.Errorf("customdrops: group name %q is empty or the name of an item", group)
		}
		if ref, found := sources.Items.ItemRefByCodename(item); !found || ref == nil {
			return nil, fmt.Errorf("customdrops: group %q holds unknown item %q", group, item)
		}
		weight, err := strconv.ParseUint(strings.TrimSpace(cells[3]), 10, 32)
		if err != nil || weight == 0 || totals[group]+weight > maxGroupWeight {
			return nil, fmt.Errorf("customdrops: group %q item %q has an invalid weight, or the group weighs more than %d", group, item, maxGroupWeight)
		}
		groups[group] = append(groups[group], Member{Item: item, Weight: uint32(weight)})
		totals[group] += weight
	}
	return groups, nil
}

/*
================
Compile

Builds the table from decoded rows of the drop table and the monster table.
Tables with no row in service change nothing, so an operator may switch
the system on before filling them.
================
*/
func Compile(dropRows, monsterRows [][]string, sources Sources) (*Table, error) {
	table := &Table{drops: map[string][]Drop{}, rules: map[string]Rule{}}
	for _, cells := range dropRows {
		if len(cells) == 0 || cells[0] != "1" {
			continue
		}
		if len(cells) < dropTableColumns {
			return nil, fmt.Errorf("customdrops: drop row %q has %d of %d columns", strings.Join(cells, " "), len(cells), dropTableColumns)
		}
		monster, item := strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])
		if !sources.KnownMonster(monster) {
			return nil, fmt.Errorf("customdrops: drop row names unknown monster %q", monster)
		}
		group := sources.Groups[item]
		if ref, found := sources.Items.ItemRefByCodename(item); group == nil && (!found || ref == nil) {
			return nil, fmt.Errorf("customdrops: monster %q drops %q, which is neither an item nor a drop group", monster, item)
		}
		chance, err := parseChance(cells[3])
		if err != nil {
			return nil, fmt.Errorf("customdrops: monster %q item %q: %w", monster, item, err)
		}
		minimum, errMin := strconv.ParseUint(strings.TrimSpace(cells[4]), 10, 32)
		maximum, errMax := strconv.ParseUint(strings.TrimSpace(cells[5]), 10, 32)
		if errMin != nil || errMax != nil || minimum == 0 || maximum < minimum || maximum > maxDropCount {
			return nil, fmt.Errorf("customdrops: monster %q item %q has an invalid count range", monster, item)
		}
		table.drops[monster] = append(table.drops[monster], Drop{Item: item, Group: group, Chance: chance, Min: uint16(minimum), Max: uint16(maximum)})
	}
	for _, cells := range monsterRows {
		if len(cells) == 0 || cells[0] != "1" {
			continue
		}
		if len(cells) < monsterTableColumns {
			return nil, fmt.Errorf("customdrops: monster row %q has %d of %d columns", strings.Join(cells, " "), len(cells), monsterTableColumns)
		}
		monster := strings.TrimSpace(cells[1])
		if !sources.KnownMonster(monster) {
			return nil, fmt.Errorf("customdrops: monster row names unknown monster %q", monster)
		}
		if _, twice := table.rules[monster]; twice {
			return nil, fmt.Errorf("customdrops: monster %q has two monster rows", monster)
		}
		gold, errGold := parseFlag(cells[2])
		items, errItems := parseFlag(cells[3])
		if errGold != nil || errItems != nil {
			return nil, fmt.Errorf("customdrops: monster %q: the gold and item flags must be 0 or 1", monster)
		}
		table.rules[monster] = Rule{Gold: gold, NativeItems: items}
	}
	return table, nil
}

/*
================
parseChance

A percentage above 0 and at most 100, with up to four decimals, as parts
per million. Read as decimal text, not as a float, so "0.0001" is exactly
one part.
================
*/
func parseChance(text string) (uint32, error) {
	whole, fraction, _ := strings.Cut(strings.TrimSpace(text), ".")
	if whole == "" || len(fraction) > 4 {
		return 0, fmt.Errorf("chance %q is not a percentage with up to four decimals", text)
	}
	fraction += strings.Repeat("0", 4-len(fraction))
	percent, errWhole := strconv.ParseUint(whole, 10, 32)
	parts, errFraction := strconv.ParseUint(fraction, 10, 32)
	if errWhole != nil || errFraction != nil {
		return 0, fmt.Errorf("chance %q is not a percentage with up to four decimals", text)
	}
	chance := percent*chancePerPercent + parts
	if chance == 0 || chance > ChanceDomain {
		return 0, fmt.Errorf("chance %q is not above 0 and at most 100", text)
	}
	return uint32(chance), nil
}

/*
================
parseFlag
================
*/
func parseFlag(text string) (bool, error) {
	switch strings.TrimSpace(text) {
	case "0":
		return false, nil
	case "1":
		return true, nil
	}
	return false, fmt.Errorf("flag %q is not 0 or 1", text)
}

/*
================
Table.Rule

The monster's rule; the native rule for a nil table or an unlisted monster.
================
*/
func (t *Table) Rule(monster string) Rule {
	if t == nil {
		return nativeRule
	}
	if rule, listed := t.rules[monster]; listed {
		return rule
	}
	return nativeRule
}

/*
================
Table.Drops

The monster's own rows in file order; nil for a nil table.
================
*/
func (t *Table) Drops(monster string) []Drop {
	if t == nil {
		return nil
	}
	return t.drops[monster]
}

/*
================
Drop.Rolled

Whether a draw in 0..ChanceDomain-1 leaves this row.
================
*/
func (d Drop) Rolled(draw uint32) bool {
	return draw < d.Chance
}

/*
================
Drop.Pick

The item this row leaves for one draw: its own item, or the member of its
group the draw falls on. The members keep their file order, so a member's
share is exactly its weight.
================
*/
func (d Drop) Pick(draw uint32) string {
	if len(d.Group) == 0 {
		return d.Item
	}
	total := uint32(0)
	for _, member := range d.Group {
		total += member.Weight
	}
	at := draw % total
	for _, member := range d.Group {
		if at < member.Weight {
			return member.Item
		}
		at -= member.Weight
	}
	return d.Group[0].Item
}

/*
================
Drop.Count

The count for one draw, even over Min..Max.
================
*/
func (d Drop) Count(draw uint32) uint16 {
	return d.Min + uint16(draw%uint32(d.Max-d.Min+1))
}
