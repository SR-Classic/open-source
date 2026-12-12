/*
===========================================================================

inventorysort.go - the inventory's stack and sort buttons: wire and order

Port-only, not native (SRO_SR_CLASSIC_INVENTORY_SORT).
Two frames of the shard's own:

	0x7FE9 C->S  u8 mode: 1 stack equal items, 2 sort the bag
	0x3FE9 S->C  u8 mode, u8 result
	             result 1 (done):    u8 n, n x { u8 slot, u8 from, u16 amount }
	             result 2 (refused): u8 reason

The request carries nothing but the mode: the shard works on the bag it
holds itself (item/inventory/arrange.go) and tells the client the bag
that came of it, row by row: the slot a row has now, the slot it had, and
its amount. A bag slot no row names is empty.

This file also owns the order of a sorted bag:
potions, arrows and other things that are used up first, then alchemy
material, weapons, armour, accessories, then everything else; inside a
group by rarity (Seal of Sun, Moon, Star, then the third, second and
first tier of a degree), then by degree, the highest first.

===========================================================================
*/
package inventorysort

import (
	"encoding/binary"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/inventory"
)

const (
	// OpRequest is the client's word (0x7FE9).
	OpRequest uint16 = 0x7FE9
	// OpResult is the shard's answer (0x3FE9).
	OpResult uint16 = 0x3FE9
)

// The answer's result byte.
const (
	ResultDone    uint8 = 1
	ResultRefused uint8 = 2
)

// Why a request is refused; the client has a line for each.
const (
	// ReasonBusy: an exchange, a stall, a shop, a warehouse, an NPC talk or
	// an alchemy step holds the bag.
	ReasonBusy uint8 = 1
	// ReasonDead: the character is dead.
	ReasonDead uint8 = 2
	// ReasonTooSoon: the last request was a moment ago.
	ReasonTooSoon uint8 = 3
	// ReasonFailed: the result did not pass its proof; nothing was changed.
	ReasonFailed uint8 = 4
)

const placementBytes = 4

/*
================
DecodeRequest

The mode of a 0x7FE9 body; false for any other body.
================
*/
func DecodeRequest(payload []byte) (inventory.ArrangeMode, bool) {
	if len(payload) != 1 {
		return 0, false
	}
	mode := inventory.ArrangeMode(payload[0])
	return mode, mode == inventory.ArrangeStack || mode == inventory.ArrangeSort
}

/*
================
EncodeDone
================
*/
func EncodeDone(mode inventory.ArrangeMode, placements []inventory.Placement) []byte {
	out := make([]byte, 0, 3+placementBytes*len(placements))
	out = append(out, uint8(mode), ResultDone, uint8(len(placements)))
	for _, placement := range placements {
		out = append(out, placement.Slot, placement.From)
		out = binary.LittleEndian.AppendUint16(out, placement.Quantity)
	}
	return out
}

/*
================
EncodeRefused
================
*/
func EncodeRefused(mode inventory.ArrangeMode, reason uint8) []byte {
	return []byte{uint8(mode), ResultRefused, reason}
}

//============================================================================

// The groups of a sorted bag, in their order.
const (
	groupExpendable = iota
	groupAlchemy
	groupWeapon
	groupArmour
	groupAccessory
	groupOther
)

// Type ids (itemdata TypeID1..4) the groups are told apart by.
const (
	typeItem           = 3
	typeEquipment      = 1
	typeExpendable     = 3
	typeAlchemyElixir  = 10
	typeAlchemyStone   = 11
	typeWeapon         = 6
	typeShield         = 4
	typeAccessoryCH    = 5
	typeAccessoryEU    = 12
	typeBodyCHLast     = 3
	typeBodyEUFirst    = 9
	typeBodyEULast     = 11
	rankSealedBase     = 10
	typeFlagsTid1Shift = 2
	typeFlagsTid2Shift = 5
	typeFlagsTid3Shift = 7
	typeFlagsTid4Shift = 11
)

/*
================
Key

Where a row stands in a sorted bag. Rank is its rarity: a sealed piece
above every unsealed one (Sun over Moon over Star), an unsealed piece by
its tier inside the degree; anything that is no equipment has none.
================
*/
type Key struct {
	Group  int
	Rank   int
	Degree int
	Tid3   int
	Tid4   int
}

/*
================
KeyOf

The key of a row; ref is its itemdata row, nil when the shard has none
(the row then sorts by its type alone).
================
*/
func KeyOf(item inventory.Item, ref *enterworld.ItemRef) Key {
	flags := int(item.TypeFlags)
	tid1, tid2 := flags>>typeFlagsTid1Shift&7, flags>>typeFlagsTid2Shift&3
	key := Key{Group: groupOther, Tid3: flags >> typeFlagsTid3Shift & 15, Tid4: flags >> typeFlagsTid4Shift & 31}
	if tid1 != typeItem {
		return key
	}
	switch {
	case tid2 == typeExpendable && (key.Tid3 == typeAlchemyElixir || key.Tid3 == typeAlchemyStone):
		key.Group = groupAlchemy
	case tid2 == typeExpendable:
		key.Group = groupExpendable
	case tid2 == typeEquipment && key.Tid3 == typeWeapon:
		key.Group = groupWeapon
	case tid2 == typeEquipment && (key.Tid3 == typeAccessoryCH || key.Tid3 == typeAccessoryEU):
		key.Group = groupAccessory
	case tid2 == typeEquipment && (key.Tid3 >= 1 && key.Tid3 <= typeBodyCHLast || key.Tid3 == typeShield ||
		key.Tid3 >= typeBodyEUFirst && key.Tid3 <= typeBodyEULast):
		key.Group = groupArmour
	}
	if ref == nil {
		return key
	}
	key.Degree = enterworld.ItemDegree(ref)
	if !enterworld.IsEquipment(ref) {
		return key
	}
	if tier, sealed := enterworld.EquipmentSeal(ref); sealed {
		key.Rank = rankSealedBase + tier
	} else if class, ok := ref.NativeFields.Lookup("itemClass"); ok && class >= 1 {
		key.Rank = (int(class)-1)%enterworld.SealTiers + 1
	}
	return key
}

/*
================
Less

Whether row a stands before row b: by group, then the rarer first, then
the higher degree first, then by kind, so equal items lie together, the
stronger and the fuller first.
================
*/
func Less(a, b inventory.Item, ka, kb Key) bool {
	switch {
	case ka.Group != kb.Group:
		return ka.Group < kb.Group
	case ka.Rank != kb.Rank:
		return ka.Rank > kb.Rank
	case ka.Degree != kb.Degree:
		return ka.Degree > kb.Degree
	case ka.Tid3 != kb.Tid3:
		return ka.Tid3 < kb.Tid3
	case ka.Tid4 != kb.Tid4:
		return ka.Tid4 < kb.Tid4
	case a.RefObjID != b.RefObjID:
		return a.RefObjID < b.RefObjID
	case a.Plus != b.Plus:
		return a.Plus > b.Plus
	case a.Quantity != b.Quantity:
		return a.Quantity > b.Quantity
	}
	return a.Slot < b.Slot
}
