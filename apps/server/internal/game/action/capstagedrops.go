/*
===========================================================================

capstagedrops.go - what a progressive cap stage sees of a dropped item

Port-only, not native (SRO_PROGRESSIVE_CAP, world/capstage). Every monster
drop ends in prepareSelectedDrop, which asks the stage whether the pick
stays. This file turns an item reference into the facts the stage's rule
reads, with the degree and seal rules the rest of the server already uses
(enterworld/itemgrade.go, progression.CarriesDegree), so one item has one
degree everywhere.

===========================================================================
*/
package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/loot"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/world/capstage"
)

/*
================
capStageDrop

The stage's view of one item. Only equipment and the alchemy goods carry a
degree in their item class; every other item reuses the class for something
else and answers degree 0, which no stage touches.
================
*/
func capStageDrop(ref *enterworld.ItemRef) capstage.Drop {
	if ref == nil || !progression.CarriesDegree(ref.TypeIDs) {
		return capstage.Drop{}
	}
	drop := capstage.Drop{Degree: enterworld.ItemDegree(ref), Equipment: enterworld.IsEquipment(ref)}
	if !drop.Equipment {
		return drop
	}
	class, _ := ref.NativeFields.Lookup("itemClass")
	if class > 0 {
		drop.Tier = (int(class) - 1) % enterworld.SealTiers
	}
	_, drop.Sealed = enterworld.EquipmentSeal(ref)
	return drop
}

// fallbackDomain is the fallback cell's scale: so many picks in a hundred.
const fallbackDomain = 100

/*
================
capStageEquipment

The equipment pick the stage lets a kill leave: the pick itself when the
stage admits it (always, when no stage is in force, and without a roll),
otherwise the best admitted piece of the same kind for the row's share of
such picks, and nothing for the rest. The monsters of the cap level roll
only excluded classes natively; the fallback gives them the native number
of pieces one tier lower, never more.
================
*/
func (rt *Runtime) capStageEquipment(chosen loot.EquipmentPick, level uint8) (loot.EquipmentPick, bool) {
	if !rt.CapStage.Active() {
		return chosen, true
	}
	items := rt.deps.ItemReferences()
	if items == nil {
		return chosen, true
	}
	ref, _ := items.ItemRefByCodename(chosen.Codename)
	drop := capStageDrop(ref)
	if !drop.Equipment || !rt.CapStage.ExcludesDrop(drop) {
		return chosen, true
	}
	percent := uint32(rt.CapStage.FallbackPercent)
	if percent == 0 {
		return chosen, false
	}
	if percent < fallbackDomain {
		roll, err := rt.DropRoll()
		if err != nil || roll%fallbackDomain >= percent {
			return chosen, false
		}
	}
	return loot.EquipmentOfKind(chosen, rt.CapStage.FallbackClass(drop), level, rt.DropRoll)
}
