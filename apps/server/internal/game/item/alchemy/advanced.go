/*
===========================================================================

advanced.go - the Advanced Elixir and its remover (port-only, not native)

The v1.150 game has no Advanced Elixir; the later client does (item type
3/3/10/4, "Advanced elixir is in effect [+%d]"). The shard's rules:

 1. An Advanced Elixir always works. Class A adds +1, class B adds +2.
 2. The bonus is the item's own, kept apart from the plus normal elixirs
    build. An item without one has bonus 0.
 3. A failed normal elixir resets only the normal plus: the item falls to
    its advanced bonus, not to +0.
 4. The limit for normal elixirs (SRO_ALCHEMY_MAX_PLUS) counts the normal
    plus only; the advanced bonus goes on top of it.
 5. The Advanced Elixir Remover takes the bonus off again; after that an
    Advanced Elixir can be used on the item once more.

Carried over from the later client's own messages: one Advanced Elixir per
item, and the elixir's level must match the item's degree. Inferred, as
the original would have done it: an elixir authored for sealed items
(rarity 2, the _RARE rows) fits only a sealed item and the plain one only
a plain item, since the later client ships both rows for every level.

The bonus lives on the item as one magic option (MATTR_ADVANCED_REINFORCE,
magnitude = bonus), so it rides every move, trade, drop and save the way
any option does and the v1.150 item body needs no new field. The item's
Plus is the sum the player sees and the stats read: normal plus + bonus.
The option does not take a magic stone's place (magicLimit).

SRO_SR_CLASSIC_ADVANCED_ELIXIR is "on" or unset/"off" (native). Off, the
elixir and the remover are refused like any item that is no reinforce
material, and nothing gains a bonus. An item that already carries one
keeps it through a normal failure either way, so switching the setting
off never damages an item.

===========================================================================
*/

package alchemy

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

// EnvAdvancedElixir names the setting: "on" or "off".
const EnvAdvancedElixir = "SRO_SR_CLASSIC_ADVANCED_ELIXIR"

// AdvancedOptionName is the magicoption.txt row that carries the bonus,
// and MagicTagAdvanced its four-character tag ("advr").
const (
	AdvancedOptionName        = "MATTR_ADVANCED_REINFORCE"
	MagicTagAdvanced   uint32 = 0x61647672
)

// advancedParamColumn is the itemdata column of the elixir's class
// (the later client's Param7: 1 for class A, 2 for class B). A row of the
// elixir's type whose class is 0 is the remover.
const advancedParamColumn = 130

// advancedMaxBonus bounds an authored class: the later client knows A and B.
const advancedMaxBonus = 2

// advancedSealedRarity is the rarity of an elixir authored for sealed
// items (the _RARE rows).
const advancedSealedRarity = 2

// The answers the later client names and v1.150 has no code for. They sit
// in a free part of the 0x54xx notice range; the client maps them to the
// shard's own texts (alchemy-notices.ts).
const (
	RefusalAdvancedApplied  Refusal = 0x70 // an Advanced Elixir is already in effect
	RefusalAdvancedGrade    Refusal = 0x71 // the elixir's level is not the item's degree
	RefusalAdvancedMissing  Refusal = 0x72 // the remover finds no bonus to take off
	RefusalAdvancedNoRoom   Refusal = 0x73 // the item cannot carry one more option
	nativeRefusalNotStuff   Refusal = 0x10
	nativeRefusalMismatch   Refusal = 0x09
	nativeRefusalDuplicate  Refusal = 0x12
	nativeRefusalNoMorePlus Refusal = 0x0f
)

/*
================
advancedFlags

The item type of the Advanced Elixir (3/3/10/4), unused by v1.150.
================
*/
func advancedFlags() uint16 {
	return wire.PackTypeFlags(3, 3, 10, 4)
}

/*
================
ParseAdvancedElixir

"" and "off" are native (false); "on" admits the Advanced Elixir. A
malformed value is an error so a typo never ships the other rule silently.
================
*/
func ParseAdvancedElixir(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvAdvancedElixir, text)
}

/*
================
AdvancedElixirFromEnv
================
*/
func AdvancedElixirFromEnv() (bool, error) {
	return ParseAdvancedElixir(os.Getenv(EnvAdvancedElixir))
}

/*
================
Catalog.EnableAdvancedElixir

Turns the system on. The tables must carry the option row the bonus is
stored in; a shard switched on without its data refuses to start rather
than hand out a bonus it cannot store.
================
*/
func (c *Catalog) EnableAdvancedElixir() error {
	if _, ok := c.advancedOption(); !ok {
		return fmt.Errorf("alchemy: %s is on but magicoption.txt has no %s row", EnvAdvancedElixir, AdvancedOptionName)
	}
	c.AdvancedElixir = true
	return nil
}

/*
================
advancedOption

The option row that stores the bonus, found by its tag.
================
*/
func (c *Catalog) advancedOption() (Magic, bool) {
	var found Magic
	ok := false
	for _, m := range c.Magic {
		// The lowest id wins so a table with several rows stays stable.
		if m.Tag == MagicTagAdvanced && (!ok || m.ID < found.ID) {
			found, ok = m, true
		}
	}
	return found, ok
}

/*
================
advancedIndex

The position of the item's advanced option, or -1.
================
*/
func (c *Catalog) advancedIndex(item inventory.Item) int {
	for i, v := range item.MagicOptions {
		if m, ok := c.Magic[uint16(v)]; ok && m.Tag == MagicTagAdvanced {
			return i
		}
	}
	return -1
}

/*
================
Catalog.AdvancedBonus

The item's advanced bonus: 0 without one. Never more than the item's
plus, so a damaged row cannot push the normal plus below zero.
================
*/
func (c *Catalog) AdvancedBonus(item inventory.Item) uint8 {
	i := c.advancedIndex(item)
	if i < 0 {
		return 0
	}
	bonus := uint32(item.MagicOptions[i] >> 32)
	if bonus > uint32(item.Plus) {
		bonus = uint32(item.Plus)
	}
	return uint8(bonus)
}

/*
================
readAdvancedClass

The class column of an Advanced Elixir row; 0 for every other item and
for the remover.
================
*/
func readAdvancedClass(row []string, flags uint16) (uint8, error) {
	if flags != advancedFlags() || len(row) <= advancedParamColumn {
		return 0, nil
	}
	class := strings.TrimSpace(row[advancedParamColumn])
	switch class {
	case "", "0", "-1":
		return 0, nil
	case "1":
		return 1, nil
	case "2":
		return advancedMaxBonus, nil
	}
	return 0, fmt.Errorf("alchemy: %s has advanced elixir class %q, not 0, 1 or 2", row[2], class)
}

/*
================
applyAdvanced

Plans one Advanced Elixir or remover on the detached bag. Nothing is
rolled: both always work once admitted. The material is consumed and the
target returns in Outcome.Items, as for a normal elixir.
================
*/
func (c *Catalog) applyAdvanced(out []inventory.Item, target, material int) (Outcome, error) {
	var zero Outcome
	item := &out[target]
	ref := c.Items[item.Codename]
	recipe := c.Items[out[material].Codename]
	option, ok := c.advancedOption()
	if !ok {
		return zero, fmt.Errorf("alchemy: missing %s option", AdvancedOptionName)
	}
	result := Outcome{Target: item.Slot, Success: true, From: item.Plus, Advanced: true}
	at := c.advancedIndex(*item)
	if recipe.Advanced == 0 {
		// The remover: it fits every item that carries a bonus.
		if at < 0 {
			return zero, RefusalAdvancedMissing
		}
		item.Plus -= c.AdvancedBonus(*item)
		item.MagicOptions = slices.Delete(item.MagicOptions, at, at+1)
	} else {
		if !slices.Contains(elixirClasses(recipe), item.TypeFlags>>7&15) {
			return zero, nativeRefusalMismatch
		}
		if (recipe.Rarity == advancedSealedRarity) != enterworld.RaritySealed(ref.Rarity) {
			return zero, nativeRefusalMismatch
		}
		if recipe.Class != ref.Degree() {
			return zero, RefusalAdvancedGrade
		}
		if at >= 0 {
			return zero, RefusalAdvancedApplied
		}
		if int(item.Plus)+int(recipe.Advanced) >= nativeReinforceCeiling {
			return zero, nativeRefusalNoMorePlus
		}
		if len(item.MagicOptions) >= wire.MaxMagicOptionsPerItem {
			return zero, RefusalAdvancedNoRoom
		}
		item.Plus += recipe.Advanced
		item.MagicOptions = append(item.MagicOptions, uint64(recipe.Advanced)<<32|uint64(option.ID))
	}
	out[material].Quantity--
	for _, row := range out {
		if row.Quantity > 0 {
			result.Items = append(result.Items, row)
		}
	}
	return result, nil
}
