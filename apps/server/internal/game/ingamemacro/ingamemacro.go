/*
===========================================================================

ingamemacro.go - the shard's own Ingame Macro: its setting and its line in the menu

Port-only, not native: the original game has no macro. The macro itself
runs in the player's client (it presses what the player could press, and
the server judges every press as it judges a hand's); this package owns
only whether the shard offers it, and the line of the shard's menu that
does. Off is the native game: the table is never read, the menu lists no
macro entry, so a client shows no button for it and starts none.

The table ingamemacrodata.txt in the text data directory holds one row in
service, the macro's line in the menu:

	service  1 = the row is active
	entry    its entry number in the menu, one the menu's table does not use
	order    its place in the menu; the smallest number is on top
	title    the name shown in the menu
	icon     its picture, a path as in the menu's table

The menu checks the cells as it checks its own rows (classicmenu).

It is the shard's own macro and shares nothing with the later client's
"SRO Macro": other setting, other names, no packet of its own.

===========================================================================
*/

package ingamemacro

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EnvIngameMacro names the setting: "on" offers the macro.
const EnvIngameMacro = "SRO_SR_CLASSIC_INGAME_MACRO"

// TableFile is the macro's table in the text data directory.
const TableFile = "ingamemacrodata.txt"

// offerColumns is the width of the table's row: the cells in the banner.
const offerColumns = 5

/*
================
Offer

The macro's line in the shard's menu, as the table writes it. The menu
checks the cells when it takes the line.
================
*/
type Offer struct {
	Entry string
	Order string
	Title string
	Icon  string
}

/*
================
ParseEnabled

"" and "off" keep the native game (false); "on" offers the macro. A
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
	return false, fmt.Errorf("%s: %q is not on or off", EnvIngameMacro, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvIngameMacro))
}

/*
================
Compile

The one row in service of the macro's table. A row whose first cell is not
"1" is out of service, as in the game's own tables.
================
*/
func Compile(rows [][]string) (Offer, error) {
	var offer Offer
	found := false
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		if len(cols) < offerColumns {
			return Offer{}, fmt.Errorf("ingamemacro: %s row %q has %d of %d columns", TableFile, strings.Join(cols, " "), len(cols), offerColumns)
		}
		if found {
			return Offer{}, fmt.Errorf("ingamemacro: %s has more than one row in service", TableFile)
		}
		found = true
		offer = Offer{Entry: cols[1], Order: cols[2], Title: cols[3], Icon: cols[4]}
	}
	if !found {
		return Offer{}, fmt.Errorf("ingamemacro: %s has no row in service", TableFile)
	}
	return offer, nil
}

/*
================
Load

Reads the macro's table. read decodes one text table.
================
*/
func Load(dir string, read func(path string) [][]string) (Offer, error) {
	path := filepath.Join(dir, TableFile)
	if _, err := os.Stat(path); err != nil {
		return Offer{}, fmt.Errorf("ingamemacro: %s is on but %s is missing: %w", EnvIngameMacro, TableFile, err)
	}
	return Compile(read(path))
}
