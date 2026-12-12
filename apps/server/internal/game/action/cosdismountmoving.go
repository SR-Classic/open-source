/*
===========================================================================

cosdismountmoving.go - stepping off a vehicle that is still travelling
(port-only, not native)

The v1.150 rule this port ships refuses a dismount while the mount moves
(cosride.go, code 6 CMSERR_CANT_GETOFF_FROM_RUNNING_HORSE): the rider has to
stop the vehicle first. SR:Classic takes the later rule: with SRO_DISMOUNT_MOVING on, the request halts the vehicle
where it is and the rider steps down in the same answer, as cosride.go
records for v1.188. Nothing else changes: the dismount door already settles
the shared mover before it hands the pose to the vehicle. Unset or "off" is
the v1.150 refusal.

===========================================================================
*/
package action

import (
	"os"
	"strings"
)

// EnvDismountMoving lets a rider step off a moving vehicle ("on", "1",
// "true").
const EnvDismountMoving = "SRO_DISMOUNT_MOVING"

/*
================
DismountMovingFromEnv
================
*/
func DismountMovingFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvDismountMoving))) {
	case "on", "1", "true":
		return true
	}
	return false
}
