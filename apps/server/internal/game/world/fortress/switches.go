/*
===========================================================================

switches.go - one switch per fortress

Port-only, not native: the operator decides at each start which
fortresses the shard serves. A fortress whose switch is off has no
record in the authority (no war, no application, no entry), stands no
structures and is not in the list the client is sent; what the store
holds of it (its holder, its structures) is left alone and is there
again when the switch returns. Its war applications are the exception:
they are dropped at the start that finds the switch off (persist.go),
so no guild stays applied to a fortress it can neither fight for nor
withdraw from.

A switch only takes a fortress away. Whether a fortress exists at all
is the built data's word (siegefortress.txt and the regions the build
staged), so an "on" switch over a build without the fortress serves
nothing.

  - SRO_SR_CLASSIC_FORTRESS_JANGAN, on unless set off: Jangan's is the
    v1.150 game's own fortress war, so on is native.

  - SRO_FORT_CONSTANTINOPLE, off unless set on: the fortress imported
    from the v1.696 client; the build reads the same switch
    (scripts/constantinople_import.py).

  - SRO_FORT_HOTAN, off unless set on: the Hotan fortress, which the
    v1.150 game ships as an empty siege world (INS_FORT_HT) and the later
    clients fill.

A fortress without a row here is served as the data says.

===========================================================================
*/
package fortress

import (
	"fmt"
	"os"
	"strings"
)

const (
	EnvJangan         = "SRO_SR_CLASSIC_FORTRESS_JANGAN"
	EnvConstantinople = "SRO_FORT_CONSTANTINOPLE"
	EnvHotan          = "SRO_FORT_HOTAN"

	CodeJangan         = "FORTRESS_JANGAN"
	CodeConstantinople = "FORTRESS_CONSTANTINOPLE"
	CodeHotan          = "FORTRESS_HOTAN"
)

/*
================
Switch

One fortress's switch: the siegefortress codename it rules, its setting
and what an unset setting means.
================
*/
type Switch struct {
	CodeName string
	Env      string
	Default  bool
}

// switches is every fortress that has a switch, in fortress id order.
var switches = []Switch{
	{CodeName: CodeJangan, Env: EnvJangan, Default: true},
	{CodeName: CodeHotan, Env: EnvHotan, Default: false},
	{CodeName: CodeConstantinople, Env: EnvConstantinople, Default: false},
}

/*
================
Switches
================
*/
func Switches() []Switch {
	return append([]Switch(nil), switches...)
}

/*
================
parseSwitch

on/1/true and off/0/false; an empty value is the switch's default.
================
*/
func parseSwitch(row Switch, value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return row.Default, nil
	case "on", "1", "true":
		return true, nil
	case "off", "0", "false":
		return false, nil
	}
	return row.Default, fmt.Errorf("%s=%q: want on or off", row.Env, value)
}

/*
================
CheckSwitches

A malformed setting, for the boot to stop on.
================
*/
func CheckSwitches() error {
	for _, row := range switches {
		if _, err := parseSwitch(row, os.Getenv(row.Env)); err != nil {
			return err
		}
	}
	return nil
}

/*
================
Served

Whether the shard serves the fortress of this siegefortress codename. A
malformed setting reads as the default here; CheckSwitches refuses it at
boot.
================
*/
func Served(codeName string) bool {
	for _, row := range switches {
		if row.CodeName == codeName {
			on, _ := parseSwitch(row, os.Getenv(row.Env))
			return on
		}
	}
	return true
}
