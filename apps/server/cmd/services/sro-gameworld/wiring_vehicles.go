/*
===========================================================================

wiring_vehicles.go - the port-only vehicle rules of this shard

Three operator settings change how a ridden companion behaves, all off
natively: a stepped-off trade transport follows its trader
(SRO_TRANSPORT_FOLLOW), a following transport keeps the 100 m tether
(SRO_TRANSPORT_FOLLOW_TETHER), and a rider may step off a vehicle that is
still travelling (SRO_DISMOUNT_MOVING). They are read once at boot and
logged when on, so the first lines of a server log say which rules run.

===========================================================================
*/
package main

import (
	log "github.com/sirupsen/logrus"
	"opensro.online/server/internal/game/action"
)

/*
================
wireVehicleRules
================
*/
func wireVehicleRules(items *action.Runtime) {
	items.TransportFollow = action.TransportFollowFromEnv()
	if items.TransportFollow {
		log.Infof("cos: a dismounted trade transport follows its trader (%s)", action.EnvTransportFollow)
	}
	items.TransportFollowTether = action.TransportFollowTetherFromEnv()
	if items.TransportFollow && items.TransportFollowTether {
		log.Infof("cos: a following transport keeps its trader within 100 m (%s)", action.EnvTransportFollowTether)
	}
	items.DismountMoving = action.DismountMovingFromEnv()
	if items.DismountMoving {
		log.Infof("cos: a rider steps off a moving vehicle, which halts where it is (%s)", action.EnvDismountMoving)
	}
}
