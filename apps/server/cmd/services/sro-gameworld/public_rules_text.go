/*
===========================================================================

public_rules_text.go - the sentences the rules list builds from values

publicRules (public_rules.go) names each rule in fixed words; the few rows
whose words depend on a setting's value or on the running event mode are
written here, so the list itself stays one table.

===========================================================================
*/
package main

import (
	"fmt"
	"strconv"
	"time"

	"opensro.online/server/internal/agent/publicstats"
	"opensro.online/server/internal/game/companion"
	"opensro.online/server/internal/game/progression"
)

/*
================
groupedGold

A gold amount with comma thousands separators, as the rules page writes it.
================
*/
func groupedGold(gold int64) string {
	digits := strconv.FormatInt(gold, 10)
	var out []byte
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digits[i])
	}
	return string(out)
}

/*
================
petInventoryPagesNow

The rules page's description of one pet kind's bag pages.
================
*/
func petInventoryPagesNow(kind string, pages uint8) string {
	slots := int(pages) * int(companion.PetInventoryPageSlots)
	return fmt.Sprintf("Every %s's bag holds at least %d pages of %d slots (%d in all). A bag that is smaller gains the slots when summoned; a lower setting never removes an item or shrinks a bag.",
		kind, pages, companion.PetInventoryPageSlots, slots)
}

/*
================
christmasRule

The Christmas switch's rule in the mode it runs (progression/christmas_mode.go):
the winter event of #3603, or So-Ok's Christmas Gift.
================
*/
func christmasRule(now time.Time) publicstats.Rule {
	native := "No Christmas event runs: the towns stay undecorated, no event snow falls and no winter monsters come."
	if progression.ChristmasModeFromEnv() == progression.ChristmasModeSoOk2006 {
		return publicstats.Rule{Flag: progression.EnvChristmasEvent, On: progression.SoOkChristmasFromEnv().ActiveAt(now),
			Native: native,
			Now:    "So-Ok's Christmas Gift: while the event runs, the towns wear their Christmas decoration and play Christmas carols, and it snows for one hour every two hours (on the even UTC hours, none at 04:00), as in the winter event. Ordinary monsters sometimes drop a Jewel Box; Santa So-Ok trades each box for a random gift: a buff scroll or, rarely, a party Monster Summon Scroll or a Pandora's Box (strong monsters to hunt, level 30 and up, outside towns) or Rudolph. When the event ends, the boxes leave every bag.",
			Why:    "The December 2006 event, rebuilt for its seasonal window."}
	}
	return publicstats.Rule{Flag: progression.EnvChristmasEvent, On: progression.ChristmasEventFromEnv().ActiveAt(now),
		Native: native,
		Now:    "While the event runs, the towns wear their Christmas decoration, and every two hours it snows for an hour: Snow Slaves fill every field during the snowfall and melt when it stops. Every hit on a Snow Slave lands for 1, so it falls in five hits. They drop Red Santa Socks; So-ok trades each pair for a present. A White Knight comes to three fields every hour at half past, and Princess Miyene at 13:00 and 21:00 UTC. When the event ends, the socks leave every bag.",
		Why:    "The original Christmas event's snow, with the later client's town decoration, for its seasonal window."}
}
