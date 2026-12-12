/*
===========================================================================

petitemrecall.go - a pet's item does not send the pet away

Port-only, not native (SRO_SR_CLASSIC_PET_ITEM_KEEPS_PET, off by default).
Natively the item of a pick or attack pet is a toggle:
used while the pet is out, it dismisses the pet (cossummoning.go,
togglePersistentCompanion). A player clicking through his bag sends his
pet away by accident. With the switch on, the item only calls the pet:
a use while it is out is answered with the silent busy refusal and changes
nothing. The pet window's own dismissal (coscancel.go) is untouched.

===========================================================================
*/

package action

import (
	"os"
	"strings"
)

// EnvPetItemKeepsPet makes a pet's item summon only ("on", "1", "true").
// Off is native: the item toggles.
const EnvPetItemKeepsPet = "SRO_SR_CLASSIC_PET_ITEM_KEEPS_PET"

/*
================
PetItemKeepsPetFromEnv
================
*/
func PetItemKeepsPetFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvPetItemKeepsPet))) {
	case "on", "1", "true":
		return true
	}
	return false
}
