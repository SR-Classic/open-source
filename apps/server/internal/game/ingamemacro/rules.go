/*
===========================================================================

rules.go - where the Ingame Macro may run: the shard's rule table

Port-only, not native (SRO_SR_CLASSIC_INGAME_MACRO). The macro runs in the
player's client, but the shard decides where: a client asks before it
starts one, and the shard ends a running one when its player leaves the
allowed ground (wire.go, action/ingamemacro.go).

The table ingamemacroruledata.txt in the text data directory lists boxes
of map regions. The macro is forbidden everywhere; an ALLOW box permits it
in its regions, and a DENY box forbids it again inside an allowed one, so
a single spot (a unique's spawn) can be closed without redrawing the
allowed ground. DENY always wins.

	service  1 = the row is active
	rule     ALLOW or DENY
	x from   first region column of the box
	x to     last region column of the box
	y from   first region row of the box
	y to     last region row of the box

A region number is y * 256 + x, as in the zone tables. A dungeon region
(32768 and above) is in no box and so never allowed.

A row whose first cell is not "1" is out of service, as in the game's own
tables. Every row in service is checked at startup and a bad one fails
the start, naming the row.

===========================================================================
*/

package ingamemacro

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// RuleTableFile is the rule table in the text data directory.
const RuleTableFile = "ingamemacroruledata.txt"

// ruleColumns is the width of a rule row: the cells in the banner.
const ruleColumns = 6

// The two rules a row may name.
const (
	ruleAllow = "ALLOW"
	ruleDeny  = "DENY"
)

// regionSide is the number of region columns and of region rows; a
// dungeon region lies outside the grid the boxes are drawn on.
const (
	regionSide     = 256
	outdoorRegions = 0x8000
)

/*
================
box

A box of map regions, both ends included.
================
*/
type box struct {
	xFrom, xTo, yFrom, yTo int
}

/*
================
box.holds
================
*/
func (b box) holds(x, y int) bool {
	return x >= b.xFrom && x <= b.xTo && y >= b.yFrom && y <= b.yTo
}

/*
================
Rules

The compiled rule table. A nil Rules allows nothing.
================
*/
type Rules struct {
	allow []box
	deny  []box
}

/*
================
CompileRules

The rule rows in service. A table without an ALLOW row is valid: the macro
then runs nowhere.
================
*/
func CompileRules(rows [][]string) (*Rules, error) {
	rules := &Rules{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		if len(cols) < ruleColumns {
			return nil, fmt.Errorf("ingamemacro: %s row %q has %d of %d columns", RuleTableFile, strings.Join(cols, " "), len(cols), ruleColumns)
		}
		var ends [4]int
		for i := range ends {
			value, err := strconv.Atoi(strings.TrimSpace(cols[2+i]))
			if err != nil || value < 0 || value >= regionSide {
				return nil, fmt.Errorf("ingamemacro: %s row %q: %q is not a region number from 0 to %d",
					RuleTableFile, strings.Join(cols, " "), cols[2+i], regionSide-1)
			}
			ends[i] = value
		}
		area := box{xFrom: ends[0], xTo: ends[1], yFrom: ends[2], yTo: ends[3]}
		if area.xFrom > area.xTo || area.yFrom > area.yTo {
			return nil, fmt.Errorf("ingamemacro: %s row %q: a box runs from its smaller to its larger number", RuleTableFile, strings.Join(cols, " "))
		}
		switch strings.ToUpper(strings.TrimSpace(cols[1])) {
		case ruleAllow:
			rules.allow = append(rules.allow, area)
		case ruleDeny:
			rules.deny = append(rules.deny, area)
		default:
			return nil, fmt.Errorf("ingamemacro: %s row %q: rule %q is not %s or %s",
				RuleTableFile, strings.Join(cols, " "), cols[1], ruleAllow, ruleDeny)
		}
	}
	return rules, nil
}

/*
================
LoadRules

Reads the rule table. read decodes one text table.
================
*/
func LoadRules(dir string, read func(path string) [][]string) (*Rules, error) {
	path := filepath.Join(dir, RuleTableFile)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("ingamemacro: %s is on but %s is missing: %w", EnvIngameMacro, RuleTableFile, err)
	}
	return CompileRules(read(path))
}

/*
================
Rules.Allows

Whether the macro may run in the region: inside an ALLOW box and inside no
DENY box.
================
*/
func (r *Rules) Allows(region uint16) bool {
	if r == nil || region >= outdoorRegions {
		return false
	}
	x, y := int(region%regionSide), int(region/regionSide)
	for _, area := range r.deny {
		if area.holds(x, y) {
			return false
		}
	}
	for _, area := range r.allow {
		if area.holds(x, y) {
			return true
		}
	}
	return false
}
