/*
===========================================================================

skills.go - which list of the Ingame Macro a skill belongs on

Port-only, not native (SRO_SR_CLASSIC_INGAME_MACRO). The macro runs in the
player's game, and its window offers each learned skill on the lists the
shard's table names: the attack sequence, the self buffs, the imbue, the
party's skills, or none. The server only reads the table and hands it to
the client at world entry (0x3FEB); it presses nothing and judges nothing
by it.

A shard that runs the macro without the table sends nothing, and the
client then sorts the skills by its own rough rule, as it did before the
table existed. That keeps a server from stopping when the code arrives
before the data.

	S->C 0x3FEB  JSON { version: 1, skills: [[group, lists], ...] }
	             lists is a bit set: 1 attack, 2 self buff, 4 imbue,
	             8 party; 0 the skill is never offered. A skill that is
	             not named is never offered either.

===========================================================================
*/

package ingamemacro

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// SkillTableFile is the table of the lists, inside the textdata directory.
const SkillTableFile = "ingamemacroskilldata.txt"

// OpSkills carries the table to a client entering the world (0x3FEB).
const OpSkills uint16 = 0x3FEB

// SkillsVersion is the version of the 0x3FEB body.
const SkillsVersion = 1

// The lists, as the bits of a skill's set.
const (
	ListAttack   uint8 = 1
	ListSelfBuff uint8 = 2
	ListImbue    uint8 = 4
	ListParty    uint8 = 8
)

// The table's columns that are read: service, group, code, lists. The
// check mark and the name behind them are for the reader.
const skillColumns = 4

// listNone is the word for a skill the macro never offers.
const listNone = "none"

var listWords = map[string]uint8{
	"attack":   ListAttack,
	"selfbuff": ListSelfBuff,
	"imbue":    ListImbue,
	"party":    ListParty,
}

/*
================
SkillLists

The lists of every skill the table names, by the skill's group (the number
all its levels share).
================
*/
type SkillLists map[uint32]uint8

/*
================
CompileSkills

The rows in service. A row that names an unknown list, the word none
beside another list, or a group twice is an error that names the row.
================
*/
func CompileSkills(rows [][]string) (SkillLists, error) {
	lists := SkillLists{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		row := strings.Join(cols, " ")
		if len(cols) < skillColumns {
			return nil, fmt.Errorf("ingamemacro: %s row %q has %d of %d columns", SkillTableFile, row, len(cols), skillColumns)
		}
		group, err := strconv.ParseUint(strings.TrimSpace(cols[1]), 10, 32)
		if err != nil || group == 0 {
			return nil, fmt.Errorf("ingamemacro: %s row %q: %q is not a skill group", SkillTableFile, row, cols[1])
		}
		if _, twice := lists[uint32(group)]; twice {
			return nil, fmt.Errorf("ingamemacro: %s row %q: group %d has a row already", SkillTableFile, row, group)
		}
		var set uint8
		words := strings.Split(cols[3], ",")
		for _, word := range words {
			word = strings.ToLower(strings.TrimSpace(word))
			if word == listNone && len(words) == 1 {
				continue
			}
			bit, known := listWords[word]
			if !known {
				return nil, fmt.Errorf("ingamemacro: %s row %q: %q is not attack, selfbuff, imbue, party or none alone",
					SkillTableFile, row, word)
			}
			set |= bit
		}
		lists[uint32(group)] = set
	}
	return lists, nil
}

/*
================
LoadSkills

Reads the table. A shard without the file has no table (nil, no error);
read decodes one text table.
================
*/
func LoadSkills(dir string, read func(path string) [][]string) (SkillLists, error) {
	path := filepath.Join(dir, SkillTableFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("ingamemacro: %s: %w", SkillTableFile, err)
	}
	return CompileSkills(read(path))
}

/*
================
EncodeSkills

The 0x3FEB body, the groups in rising order.
================
*/
func EncodeSkills(lists SkillLists) []byte {
	groups := make([]uint32, 0, len(lists))
	for group := range lists {
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i] < groups[j] })
	pairs := make([][2]uint32, 0, len(groups))
	for _, group := range groups {
		pairs = append(pairs, [2]uint32{group, uint32(lists[group])})
	}
	// Only numbers: marshalling cannot fail.
	payload, _ := json.Marshal(struct {
		Version int         `json:"version"`
		Skills  [][2]uint32 `json:"skills"`
	}{Version: SkillsVersion, Skills: pairs})
	return payload
}
