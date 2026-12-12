/*
===========================================================================

teleportbuffs.go - a teleport ends the buffs of the skill books

Port-only, not native (SRO_SR_CLASSIC_TELEPORT_ENDS_SKILL_BUFFS, off by
default). With the switch on, every loading screen (a
gate, a return scroll, a reverse return, a return to town) ends the buffs
a character holds from a skill of the Chinese or European skill books,
whoever cast them: they are cast again after the teleport. What an item
gives (a scroll, buff food: the authored cbuf kind, which also outlives a
death and a logout) stays, and so do the shard's own buffs and a monster's
debuffs, none of which are rows of the two books. Passive skills are no
running buffs and are not touched.

The owner remembers the original this way; the reference server was not
at hand to read, so the rule is the shard's own and sits behind its
switch. Off, a teleport ends the party auras and transforms only, as
before (skillparty.go, endPartyAurasForLoading, which is also where this
rule is applied).

===========================================================================
*/

package action

import (
	"os"
	"strings"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/statuseffect"
)

// EnvTeleportEndsSkillBuffs makes a loading screen end the skill books'
// buffs ("on", "1", "true"). Off keeps them.
const EnvTeleportEndsSkillBuffs = "SRO_SR_CLASSIC_TELEPORT_ENDS_SKILL_BUFFS"

/*
================
TeleportEndsSkillBuffsFromEnv
================
*/
func TeleportEndsSkillBuffsFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvTeleportEndsSkillBuffs))) {
	case "on", "1", "true":
		return true
	}
	return false
}

// The codename heads of the two races' skill books. Every learnable skill
// carries one; an item's skill (SKILL_MALL_...), a monster's (MSKILL_...),
// a pet's and the shard's own rows carry another.
var skillBookHeads = [2]string{"SKILL_CH_", "SKILL_EU_"}

/*
================
skillBookBuff

Whether an application is a buff of the skill books: its skill's codename
is one of the two books', and it is not of the kind an item leaves behind.
The codename decides, not the required mastery: the item mall's scroll
skills name a mastery too.
================
*/
func skillBookBuff(row enterworld.SkillRow, effect statuseffect.Effect) bool {
	if effect.Persistent || effect.DeathProtected {
		return false
	}
	for _, head := range skillBookHeads {
		if strings.HasPrefix(row.Codename, head) {
			return true
		}
	}
	return false
}
