/*
===========================================================================

monstermaxhp.go - telling a client a monster's real maximum of hit points

Port-only, not native. The client sizes a monster's health bar from the
hit points of its reference row and its spawn grade (monster.Instance.
ClientMaxHP). The shard's own modes give some monsters another maximum:
a floor of the Tower of Death, an arena unique, an Empire caravan with
armour. Their bars stood still until the hit points fell below the row's
figure. Such a monster's spawn is followed by this notice; a monster whose
maximum is the client's own figure, every native one, gets none.

	S->C 0x3FF0  u32 gid, u32 maximum hit points

===========================================================================
*/

package simulation

import (
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/monster"
)

// OpMonsterMaxHP names a monster's real maximum of hit points (0x3FF0).
const OpMonsterMaxHP uint16 = 0x3FF0

/*
================
MonsterState.MaxHPNotice

The notice for an instance whose maximum is not the one the client works
out, and false for every other instance. A structure's hit points ride
its own spawn row.
================
*/
func (s *MonsterState) MaxHPNotice(instance monster.Instance) ([]byte, bool) {
	if s == nil || instance.Ref.Structure {
		return nil, false
	}
	row, known := s.template.Refs[instance.Ref.RefObjID]
	if !known {
		return nil, false
	}
	maximum := instance.EffectiveMaxHP()
	if maximum == instance.ClientMaxHP(row.MaxHP) {
		return nil, false
	}
	return wire.NewWriter(8).U32(instance.Gid).U32(maximum).Payload(), true
}
