/*
===========================================================================

auraking.go - the shard's AuraKing: which skills a player may watch on others

Port-only, not native (SRO_SR_CLASSIC_AURAKING). AuraKing and the target
marker are drawn by the player's game alone, from what every client is
told about the characters around it anyway: the server sends nothing more
per player, per buff or per frame. The server's whole part is to say at
world entry that the shard has them, and which skills its table releases
for watching (0x3FEC).

Off is native: nothing is sent, the table is never read, and the client
shows neither tick nor window.

	S->C 0x3FEC  JSON { version: 1, skills: [[group, kind], ...],
	                    statuses: [bit, ...] }
	             kind: 0 a buff, 1 a debuff. A skill that is not named
	             cannot be chosen. statuses are the bad statuses that
	             can be chosen (stun, dull, division ...), each by its
	             bit in the status word every client is told anyway.

===========================================================================
*/

package auraking

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Env names the setting: "on" tells the client the shard has AuraKing and
// the target marker.
const Env = "SRO_SR_CLASSIC_AURAKING"

// TableFile is the table of the released skills, inside the textdata
// directory.
const TableFile = "aurakingskilldata.txt"

// StatusTableFile is the table of the released bad statuses, beside it.
const StatusTableFile = "aurakingstatusdata.txt"

// statusBits is the width of the status word: a status is one of its bits.
const statusBits = 32

// statusColumns are the columns read of a status row: service and bit.
const statusColumns = 2

// OpSkills carries the table to a client entering the world (0x3FEC).
const OpSkills uint16 = 0x3FEC

// SkillsVersion is the version of the 0x3FEC body.
const SkillsVersion = 1

// The kinds of a released skill, as the client reads them.
const (
	KindBuff   uint8 = 0
	KindDebuff uint8 = 1
)

// The table's columns that are read: service, group, code, kind. The name
// behind them is for the reader.
const skillColumns = 4

var kindWords = map[string]uint8{
	"buff":   KindBuff,
	"debuff": KindDebuff,
}

/*
================
Skills

The kind of every released skill, by the skill's group (the number all its
levels share).
================
*/
type Skills map[uint32]uint8

/*
================
ParseEnabled

"" and "off" keep the native game (false); "on" offers AuraKing. A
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
	return false, fmt.Errorf("%s: %q is not on or off", Env, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(Env))
}

/*
================
Compile

The rows in service. A row with an unknown kind or a group named twice is
an error that names the row.
================
*/
func Compile(rows [][]string) (Skills, error) {
	skills := Skills{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		row := strings.Join(cols, " ")
		if len(cols) < skillColumns {
			return nil, fmt.Errorf("auraking: %s row %q has %d of %d columns", TableFile, row, len(cols), skillColumns)
		}
		group, err := strconv.ParseUint(strings.TrimSpace(cols[1]), 10, 32)
		if err != nil || group == 0 {
			return nil, fmt.Errorf("auraking: %s row %q: %q is not a skill group", TableFile, row, cols[1])
		}
		if _, twice := skills[uint32(group)]; twice {
			return nil, fmt.Errorf("auraking: %s row %q: group %d has a row already", TableFile, row, group)
		}
		kind, known := kindWords[strings.ToLower(strings.TrimSpace(cols[3]))]
		if !known {
			return nil, fmt.Errorf("auraking: %s row %q: %q is not buff or debuff", TableFile, row, cols[3])
		}
		skills[uint32(group)] = kind
	}
	return skills, nil
}

/*
================
Load

Reads the table. AuraKing without its table has nothing to choose from,
so a missing file is an error; read decodes one text table.
================
*/
func Load(dir string, read func(path string) [][]string) (Skills, error) {
	path := filepath.Join(dir, TableFile)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("auraking: %s is on but %s is missing: %w", Env, TableFile, err)
	}
	return Compile(read(path))
}

/*
================
CompileStatuses

The status rows in service, as rising bits. A row whose bit is no bit of
the status word, or a bit named twice, is an error that names the row.
================
*/
func CompileStatuses(rows [][]string) ([]uint32, error) {
	seen := map[uint32]bool{}
	bits := []uint32{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		row := strings.Join(cols, " ")
		if len(cols) < statusColumns {
			return nil, fmt.Errorf("auraking: %s row %q has %d of %d columns", StatusTableFile, row, len(cols), statusColumns)
		}
		bit, err := strconv.ParseUint(strings.TrimSpace(cols[1]), 10, 32)
		if err != nil || bit >= statusBits {
			return nil, fmt.Errorf("auraking: %s row %q: %q is not a status bit (0 to %d)", StatusTableFile, row, cols[1], statusBits-1)
		}
		if seen[uint32(bit)] {
			return nil, fmt.Errorf("auraking: %s row %q: bit %d has a row already", StatusTableFile, row, bit)
		}
		seen[uint32(bit)] = true
		bits = append(bits, uint32(bit))
	}
	sort.Slice(bits, func(i, j int) bool { return bits[i] < bits[j] })
	return bits, nil
}

/*
================
LoadStatuses

Reads the status table. A shard without the file releases no status (no
error): the skills work alone.
================
*/
func LoadStatuses(dir string, read func(path string) [][]string) ([]uint32, error) {
	path := filepath.Join(dir, StatusTableFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return []uint32{}, nil
		}
		return nil, fmt.Errorf("auraking: %s: %w", StatusTableFile, err)
	}
	return CompileStatuses(read(path))
}

/*
================
Encode

The 0x3FEC body, the groups in rising order, then the status bits.
================
*/
func Encode(skills Skills, statuses []uint32) []byte {
	groups := make([]uint32, 0, len(skills))
	for group := range skills {
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i] < groups[j] })
	pairs := make([][2]uint32, 0, len(groups))
	for _, group := range groups {
		pairs = append(pairs, [2]uint32{group, uint32(skills[group])})
	}
	// Only numbers: marshalling cannot fail.
	if statuses == nil {
		statuses = []uint32{}
	}
	payload, _ := json.Marshal(struct {
		Version  int         `json:"version"`
		Skills   [][2]uint32 `json:"skills"`
		Statuses []uint32    `json:"statuses"`
	}{Version: SkillsVersion, Skills: pairs, Statuses: statuses})
	return payload
}
