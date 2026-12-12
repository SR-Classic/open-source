/*
===========================================================================

npc_headings_custom.go - the facing of the shard's own NPCs (port-only, not native)

The game's own NPCs take their facing from the recovered placement tables
(npc_headings.go), and the client's position table has no facing column, so
an NPC a shard adds would always look east. One optional table in the text
data directory says which way such an NPC looks:

	customnpcheadingdata.txt  service, NPC codename, degrees

Degrees are read as on a compass: 0 looks north, 90 east, 180 south, 270
west. A row applies to every placement of its NPC that has no facing of the
game's own; a placement the game knows keeps the game's facing.

The table belongs to the shard's own placements and is read only while
SRO_CUSTOM_SPAWNS is on. Off, or without the file, every NPC faces as the
game has it.

===========================================================================
*/
package simulation

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/world/monster"
)

// customNpcHeadingTableFile is the table in the text data directory.
const customNpcHeadingTableFile = "customnpcheadingdata.txt"

// customNpcHeadingColumns is a row's width: the cells named in the file banner.
const customNpcHeadingColumns = 3

// A full turn in compass degrees, and the bearing of north on the wire: the
// wire counts from east towards north (headingWordFromDelta).
const (
	compassTurnDegrees  = 360
	compassNorthDegrees = 90
)

/*
================
headingWordFromCompass

The wire heading of a compass bearing in degrees.
================
*/
func headingWordFromCompass(degrees float64) uint16 {
	bearing := math.Mod(math.Mod(compassNorthDegrees-degrees, compassTurnDegrees)+compassTurnDegrees, compassTurnDegrees)
	return uint16(int(math.Round(bearing/compassTurnDegrees*0xffff)) & 0xffff)
}

/*
================
CheckCustomNpcHeadings

The boot's check of the table: a malformed row stops the start, so a typo
never turns an NPC the other way silently. Off or absent is no error.
================
*/
func CheckCustomNpcHeadings(textdataDir string) error {
	_, err := loadCustomNpcHeadings(textdataDir)
	return err
}

/*
================
loadCustomNpcHeadings

The table's facings by NPC codename; nil while the setting is off or the
file is absent.
================
*/
func loadCustomNpcHeadings(textdataDir string) (map[string]uint16, error) {
	enabled, err := monster.CustomSpawnsFromEnv()
	if err != nil || !enabled {
		return nil, err
	}
	path := filepath.Join(textdataDir, customNpcHeadingTableFile)
	// The table is optional: without the file nothing is turned.
	if info, _ := os.Stat(path); info == nil {
		return nil, nil
	}
	return compileCustomNpcHeadings(readNpcTabbed(path))
}

/*
================
compileCustomNpcHeadings

Rows in service become facings; an NPC is named once.
================
*/
func compileCustomNpcHeadings(rows [][]string) (map[string]uint16, error) {
	headings := map[string]uint16{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		if len(cols) < customNpcHeadingColumns {
			return nil, fmt.Errorf("%s: row %q has %d of %d columns", customNpcHeadingTableFile, strings.Join(cols, " "), len(cols), customNpcHeadingColumns)
		}
		code := strings.TrimSpace(cols[1])
		degrees, err := strconv.ParseFloat(strings.TrimSpace(cols[2]), 64)
		if code == "" || err != nil || degrees < 0 || degrees >= compassTurnDegrees {
			return nil, fmt.Errorf("%s: row %q needs an NPC codename and degrees from 0 to below %d", customNpcHeadingTableFile, strings.Join(cols, " "), compassTurnDegrees)
		}
		if _, twice := headings[code]; twice {
			return nil, fmt.Errorf("%s: NPC %s is named twice", customNpcHeadingTableFile, code)
		}
		headings[code] = headingWordFromCompass(degrees)
	}
	return headings, nil
}
