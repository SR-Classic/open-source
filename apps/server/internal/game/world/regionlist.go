/*
===========================================================================

regionlist.go - a setting's list of map regions

A shard setting may name map regions: the regions an event leaves alone,
the regions a spawn rule skips. Every such setting is written the same
way, so one parser reads them all: a comma-separated list whose entries
are a region id (decimal or 0x hex) or a box of regions, "X1-X2:Y1-Y2",
the columns and rows a map covers as a zone table writes them (a region
id is y * 256 + x). "102-119:67-79" is one map of 18 by 13 regions.

===========================================================================
*/
package world

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	// maxRegionListID is the largest id a region can carry on the wire (u16).
	maxRegionListID = 0xFFFF
	// maxRegionListAxisX and maxRegionListAxisY are the largest column and
	// row of an open-world region: the id's high bit marks a dungeon,
	// which a box cannot name.
	maxRegionListAxisX = 0xFF
	maxRegionListAxisY = 0x7F
	// regionListRowSpan is the ids one row of regions spans.
	regionListRowSpan = 256
)

/*
================
ParseRegionList

The region set a setting value names; setting is the setting's name, for
the error. Empty or "off" names none. A malformed entry is an error and
not a silent skip: a mistyped region would apply the rule in a map the
operator meant to keep clear.
================
*/
func ParseRegionList(setting, value string) (map[uint16]bool, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "off") {
		return nil, nil
	}
	regions := map[uint16]bool{}
	for _, field := range strings.Split(value, ",") {
		field = strings.TrimSpace(field)
		if strings.Contains(field, ":") {
			if !addRegionListBox(regions, field) {
				return nil, fmt.Errorf("%s: %q is not a box of regions (X1-X2:Y1-Y2)", setting, field)
			}
			continue
		}
		id, err := strconv.ParseUint(field, 0, 32)
		if err != nil || id == 0 || id > maxRegionListID {
			return nil, fmt.Errorf("%s: %q is not a region id", setting, field)
		}
		regions[uint16(id)] = true
	}
	return regions, nil
}

/*
================
addRegionListBox

Adds the regions of one "X1-X2:Y1-Y2" box; false when the entry is not
one.
================
*/
func addRegionListBox(regions map[uint16]bool, field string) bool {
	axes := strings.Split(field, ":")
	if len(axes) != 2 {
		return false
	}
	xFrom, xTo, ok := regionListSpan(axes[0], maxRegionListAxisX)
	if !ok {
		return false
	}
	yFrom, yTo, ok := regionListSpan(axes[1], maxRegionListAxisY)
	if !ok {
		return false
	}
	for y := yFrom; y <= yTo; y++ {
		for x := xFrom; x <= xTo; x++ {
			regions[uint16(y*regionListRowSpan+x)] = true
		}
	}
	return true
}

/*
================
regionListSpan

One axis of a box, "FROM-TO" with FROM not above TO and both within
limit.
================
*/
func regionListSpan(value string, limit int) (int, int, bool) {
	ends := strings.Split(value, "-")
	if len(ends) != 2 {
		return 0, 0, false
	}
	from, fromErr := strconv.Atoi(strings.TrimSpace(ends[0]))
	to, toErr := strconv.Atoi(strings.TrimSpace(ends[1]))
	if fromErr != nil || toErr != nil || from < 0 || to > limit || from > to {
		return 0, 0, false
	}
	return from, to, true
}
