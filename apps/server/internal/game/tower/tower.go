/*
===========================================================================

tower.go - the Tower of Death's floors from the shard's own table

Port-only, not native. The Tower of Death is a solo
mode of the shard's lobby: a player enters alone and clears floor after
floor, each one harder than the last, until he dies or the floor's clock
runs out. With SRO_SR_CLASSIC_TOWER unset or "off" the table is never read
and the tower does not exist.

What stands on a floor is data the operator writes, beside the other text
tables:

	towerfloordata.txt  service, floor from, floor to, monsters, count,
	                    hp percent, damage percent, plus per floor, seconds,
	                    boss, boss hp percent

A row covers the floors "from" to "to", both included. "monsters" names one
or more monster codenames, separated by commas; every monster of the floor
is drawn among them. "count" is how many monsters the floor holds. "hp
percent" and "damage percent" are the monsters' strength on the row's first
floor, 100 being the monster as the game ships it; "plus per floor" is
added to both for every further floor of the row, so a row of fifty floors
is one line and still rises floor by floor. "seconds" is the floor's clock.
"boss" names the uniques one of which closes every fifth floor of the row
("xxx" for none) at "boss hp percent" of its own health; it strikes at the
floor's damage percent. The other floors of the row have no boss.

A row whose first cell is not "1" is out of service, as in the game's own
tables, so a comment or header line never counts. Every row in service is
checked at startup: an unknown monster, two rows for one floor or a gap
between the first floor and the last fail the start, so a tower with a
missing floor never reaches a player.

===========================================================================
*/

package tower

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// EnvTower names the setting: "on" opens the tower.
const EnvTower = "SRO_SR_CLASSIC_TOWER"

// FloorTableFile is the floor table in the text data directory.
const FloorTableFile = "towerfloordata.txt"

// floorColumns is the width of one row: the cells named in the banner.
const floorColumns = 11

// The bounds of the cells.
const (
	// MaxFloors bounds the tower's height.
	MaxFloors = 1000
	// MaxCount bounds the monsters of one floor.
	MaxCount = 500
	// MaxPercent bounds a strength: a hundred thousand times the monster.
	// A floor whose row would pass it stands at the bound.
	MaxPercent = 10000000
	// MaxPlus bounds what one floor adds to the row's strength.
	MaxPlus = 100000
	// MinSeconds and MaxSeconds bound a floor's clock.
	MinSeconds = 10
	MaxSeconds = 3600
	// maxCodenames bounds the names one cell may hold.
	maxCodenames = 16
	// NativePercent is a monster as the game ships it.
	NativePercent = 100
)

// noBoss is what the boss cell says for "none".
const noBoss = "xxx"

/*
================
Floor

One floor as the run plays it: which monsters stand on it, how many, how
strong, and how long the player has. Boss is empty on a floor without one:
only a fifth floor (TierFloors) has the row's.
================
*/
type Floor struct {
	Number        int
	Monsters      []string
	Count         int
	HPPercent     int
	DamagePercent int
	Seconds       int
	Boss          []string
	BossHPPercent int
}

// row is one row in service.
type row struct {
	from, to      int
	monsters      []string
	count         int
	hpPercent     int
	damagePercent int
	plus          int
	seconds       int
	boss          []string
	bossHPPercent int
}

/*
================
Tower

The loaded floor table. A nil tower is a shard without the mode.
================
*/
type Tower struct {
	rows []row
	last int
}

/*
================
Sources

What the table is checked against: Monster answers whether a codename is a
monster the shard can create.
================
*/
type Sources struct {
	Monster func(codename string) bool
}

/*
================
ParseEnabled

"" and "off" leave the tower closed (false); "on" opens it. A malformed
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
	return false, fmt.Errorf("%s: %q is not on or off", EnvTower, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvTower))
}

/*
================
Load

Reads and validates the floor table. read decodes one text table.
================
*/
func Load(dir string, sources Sources, read func(path string) [][]string) (*Tower, error) {
	path := filepath.Join(dir, FloorTableFile)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("tower: %s is on but %s is missing: %w", EnvTower, FloorTableFile, err)
	}
	return Compile(read(path), sources)
}

/*
================
Compile

The tower from decoded rows of the floor table. Every row in service is
validated, and so is the whole: the floors run from 1 to the last without
a gap and no floor has two rows.
================
*/
func Compile(rows [][]string, sources Sources) (*Tower, error) {
	tower := &Tower{}
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < floorColumns {
			return nil, fmt.Errorf("tower: %s row %q has %d of %d columns", FloorTableFile, strings.Join(cols, " "), len(cols), floorColumns)
		}
		compiled, err := compileRow(cols, sources)
		if err != nil {
			return nil, err
		}
		tower.rows = append(tower.rows, compiled)
		tower.last = max(tower.last, compiled.to)
	}
	if len(tower.rows) == 0 {
		return nil, fmt.Errorf("tower: %s has no row in service", FloorTableFile)
	}
	owners := make([]int, tower.last+1)
	for _, each := range tower.rows {
		for floor := each.from; floor <= each.to; floor++ {
			owners[floor]++
		}
	}
	for floor := 1; floor <= tower.last; floor++ {
		switch {
		case owners[floor] == 0:
			return nil, fmt.Errorf("tower: %s has no row for floor %d", FloorTableFile, floor)
		case owners[floor] > 1:
			return nil, fmt.Errorf("tower: %s has two rows for floor %d", FloorTableFile, floor)
		}
	}
	return tower, nil
}

/*
================
compileRow

One row, cell by cell.
================
*/
func compileRow(cols []string, sources Sources) (row, error) {
	number := func(index int, name string, low, high int) (int, error) {
		return cellNumber(cols, index, name, low, high)
	}
	var out row
	var err error
	if out.from, err = number(1, "floor from", 1, MaxFloors); err != nil {
		return row{}, err
	}
	if out.to, err = number(2, "floor to", out.from, MaxFloors); err != nil {
		return row{}, err
	}
	if out.monsters, err = cellCodenames(cols, 3, "monsters", sources); err != nil {
		return row{}, err
	}
	if len(out.monsters) == 0 {
		return row{}, fmt.Errorf("tower: %s floor %d names no monster", FloorTableFile, out.from)
	}
	if out.count, err = number(4, "count", 1, MaxCount); err != nil {
		return row{}, err
	}
	if out.hpPercent, err = number(5, "hp percent", 1, MaxPercent); err != nil {
		return row{}, err
	}
	if out.damagePercent, err = number(6, "damage percent", 1, MaxPercent); err != nil {
		return row{}, err
	}
	if out.plus, err = number(7, "plus per floor", 0, MaxPlus); err != nil {
		return row{}, err
	}
	if out.seconds, err = number(8, "seconds", MinSeconds, MaxSeconds); err != nil {
		return row{}, err
	}
	if !strings.EqualFold(strings.TrimSpace(cols[9]), noBoss) {
		if out.boss, err = cellCodenames(cols, 9, "boss", sources); err != nil {
			return row{}, err
		}
	}
	if out.bossHPPercent, err = number(10, "boss hp percent", 1, MaxPercent); err != nil {
		return row{}, err
	}
	return out, nil
}

/*
================
Tower.Last

The highest floor the table holds.
================
*/
func (t *Tower) Last() int {
	if t == nil {
		return 0
	}
	return t.last
}

/*
================
Tower.Floor

The floor with this number; false above the last one and below the first.
================
*/
func (t *Tower) Floor(number int) (Floor, bool) {
	if t == nil || number < 1 || number > t.last {
		return Floor{}, false
	}
	for _, each := range t.rows {
		if number < each.from || number > each.to {
			continue
		}
		rise := each.plus * (number - each.from)
		boss := each.boss
		if number%TierFloors != 0 {
			boss = nil
		}
		return Floor{
			Number:        number,
			Monsters:      each.monsters,
			Count:         each.count,
			HPPercent:     min(each.hpPercent+rise, MaxPercent),
			DamagePercent: min(each.damagePercent+rise, MaxPercent),
			Seconds:       each.seconds,
			Boss:          boss,
			BossHPPercent: each.bossHPPercent,
		}, true
	}
	return Floor{}, false
}

/*
================
Tower.Codenames

Every monster and boss the table names, once each, in table order.
================
*/
func (t *Tower) Codenames() []string {
	if t == nil {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, each := range t.rows {
		for _, list := range [2][]string{each.monsters, each.boss} {
			for _, name := range list {
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
		}
	}
	return names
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
cellNumber

One whole-number cell inside its bounds.
================
*/
func cellNumber(cols []string, index int, name string, low, high int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(cols[index]))
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("tower: %s row %q: %s %q is not a number from %d to %d",
			FloorTableFile, strings.Join(cols, " "), name, cols[index], low, high)
	}
	return value, nil
}

/*
================
cellCodenames

The monster codenames of one cell, separated by commas. Every name must be
a monster the shard can create.
================
*/
func cellCodenames(cols []string, index int, name string, sources Sources) ([]string, error) {
	var names []string
	for _, part := range strings.Split(cols[index], ",") {
		codename := strings.ToUpper(strings.TrimSpace(part))
		if codename == "" {
			continue
		}
		if sources.Monster == nil || !sources.Monster(codename) {
			return nil, fmt.Errorf("tower: %s row %q: %s names %q, which is not a monster of this shard",
				FloorTableFile, strings.Join(cols, " "), name, codename)
		}
		names = append(names, codename)
	}
	if len(names) > maxCodenames {
		return nil, fmt.Errorf("tower: %s row %q: %s names more than %d monsters",
			FloorTableFile, strings.Join(cols, " "), name, maxCodenames)
	}
	return names, nil
}
