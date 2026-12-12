/*
===========================================================================

closedentrance.go - walk-in entrances the shard keeps closed

Port-only, not native (SRO_SR_CLASSIC_CLOSED_ENTRANCES):
in the original every walk-in gate (walkin.go) takes whoever may pass.
A shard may close single entrances for a while: the table
closedentrancedata.txt names them by the codename of their walk-in zone
(eventzonedata.txt, the teleport the zone belongs to). A player who walks
into a closed entrance is not moved and reads one red system line,
"CLOSED", once per entry.

Only the walk-in itself is closed. The way out of a cave is another zone
and stays open unless the table names it too, so nobody is shut in; a
teleport by an NPC, a scroll or a GM does not come through here.

Off reads no table and closes nothing. On, a row that names no walk-in
zone of this shard stops the boot: a typing mistake must not leave an
entrance open that the owner believes closed.

===========================================================================
*/
package action

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

const (
	// EnvClosedEntrances turns the table on ("on", "1", "true"); "", "off",
	// "0" and "false" are native.
	EnvClosedEntrances = "SRO_SR_CLASSIC_CLOSED_ENTRANCES"
	// ClosedEntranceTableFile is the table of closed walk-in zones.
	ClosedEntranceTableFile = "closedentrancedata.txt"
	// closedEntranceNotice is the line a player reads at a closed entrance.
	closedEntranceNotice = "CLOSED"
	// closedEntranceColumns: service, zone codename (a note may follow).
	closedEntranceColumns = 2
)

/*
================
ClosedEntrancesFromEnv

Whether the setting is on; a value that is neither on nor off is an error.
================
*/
func ClosedEntrancesFromEnv() (bool, error) {
	switch text := strings.ToLower(strings.TrimSpace(os.Getenv(EnvClosedEntrances))); text {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s: %q is not on or off", EnvClosedEntrances, text)
	}
}

/*
================
compileClosedEntrances

The zone codenames of the rows in service, upper case as walkin.go keys
its zones. known says whether a codename is a walk-in zone of this shard.
================
*/
func compileClosedEntrances(rows [][]string, known func(zone string) bool) (map[string]bool, error) {
	closed := make(map[string]bool)
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[0]) != "1" {
			continue
		}
		if len(cols) < closedEntranceColumns || strings.TrimSpace(cols[1]) == "" {
			return nil, fmt.Errorf("%s row %q names no entrance", ClosedEntranceTableFile, strings.Join(cols, " "))
		}
		zone := strings.ToUpper(strings.TrimSpace(cols[1]))
		if !known(zone) {
			return nil, fmt.Errorf("%s row %q: %s is no walk-in entrance of this shard", ClosedEntranceTableFile, strings.Join(cols, " "), zone)
		}
		closed[zone] = true
	}
	return closed, nil
}

/*
================
Runtime.ConfigureClosedEntrances

Reads the setting and, when it is on, the table. Call it after
ConfigurePortals, which loads the walk-in zones the rows are checked
against.
================
*/
func (rt *Runtime) ConfigureClosedEntrances(dir string) error {
	on, err := ClosedEntrancesFromEnv()
	if err != nil || !on {
		return err
	}
	path := filepath.Join(dir, ClosedEntranceTableFile)
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("%s is on but %s is missing: %w", EnvClosedEntrances, ClosedEntranceTableFile, err)
	}
	closed, err := compileClosedEntrances(enterworld.ReadTextdataFile(path), func(zone string) bool {
		if rt.portals == nil {
			return false
		}
		_, ok := rt.portals.walkIns[zone]
		return ok
	})
	if err != nil {
		return err
	}
	rt.closedEntrances = closed
	return nil
}

/*
================
Runtime.ClosedEntranceCount

How many entrances the shard keeps closed (the boot log's number).
================
*/
func (rt *Runtime) ClosedEntranceCount() int {
	return len(rt.closedEntrances)
}

/*
================
Runtime.closedEntranceRefusal

What a player who walked into zone is told when it is closed, and whether
it is. The line is the shard's own red system line (the event notices'
channel), sent to him alone.
================
*/
func (rt *Runtime) closedEntranceRefusal(zone string) (OpResult, bool) {
	if !rt.closedEntrances[zone] {
		return OpResult{}, false
	}
	return OpResult{Frames: []wire.Frame{wire.DropPlusNotificationFrame(closedEntranceNotice, wire.NoticeLink{})}}, true
}
