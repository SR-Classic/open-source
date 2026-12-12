/*
===========================================================================

fortress_data_complete_test.go - every fortress of the built data can be
fought over

A fortress joins by data alone (siegefortress.txt and what its tables
name), so one test asks of every row what the war needs: a teleporter in
the field that leads to it, gates inside its world to arrive at and to be
expelled to, a revival gate inside, and a pulley for every gate zone of
its world. A build with
Jangan alone checks Jangan; a later fortress is checked the moment its
rows are built in.

===========================================================================
*/
package action

import (
	"path/filepath"
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/testsupport/gamedatatest"
)

/*
================
TestEveryFortressOfTheDataIsComplete
================
*/
func TestEveryFortressOfTheDataIsComplete(t *testing.T) {
	dir := gamedatatest.TextdataDir(t)
	fortresses, err := loadFortressCatalog(dir)
	if err != nil {
		t.Fatal(err)
	}
	portals, err := loadPortalCatalog(dir)
	if err != nil {
		t.Fatal(err)
	}
	pulleys, zones, err := loadGatePulleys(dir)
	if err != nil {
		t.Fatal(err)
	}
	pulled := map[uint32]bool{}
	for _, zone := range pulleys {
		pulled[zone] = true
	}
	// The gate zones of each siege world, by the world's codename.
	gates := map[string][]string{}
	for _, row := range enterworld.ReadTextdataFile(filepath.Join(dir, "eventzonedata.txt")) {
		if len(row) > 10 && row[0] == "1" && row[4] == "3" {
			world := strings.TrimSpace(row[10])
			gates[world] = append(gates[world], strings.ToUpper(strings.TrimSpace(row[2])))
		}
	}
	for _, row := range fortresses {
		var world instance.Definition
		for _, definition := range instance.Shipped() {
			if definition.Siege() && definition.Strings[0] == row.CodeName {
				world = definition
			}
		}
		if world.CodeName == "" {
			t.Errorf("%s: no siege world names it", row.CodeName)
			continue
		}
		field, inside := 0, 0
		for _, d := range portals.destinations {
			if d.fortressGate && d.siegeFortress == row.CodeName {
				field++
			}
			if d.fortressGate && d.world == world.ID {
				inside++
			}
		}
		if field == 0 || inside == 0 {
			t.Errorf("%s: %d field teleporter(s) name it, %d gate(s) lie in %s", row.CodeName, field, inside, world.CodeName)
		}
		// The owner's revival gate is where "Return to fortress" lands and
		// where its defenders revive; a fortress without one sends both
		// to the field.
		revival := 0
		for _, d := range portals.destinations {
			if d.world == world.ID && d.gateKind == gateKindRevival {
				revival++
			}
		}
		if revival == 0 {
			t.Errorf("%s: %s has no revival gate", row.CodeName, world.CodeName)
		}
		if len(gates[world.CodeName]) == 0 {
			t.Errorf("%s: %s has no gate zone", row.CodeName, world.CodeName)
		}
		for _, name := range gates[world.CodeName] {
			if zone, known := zones[name]; !known || !pulled[zone.id] {
				t.Errorf("%s: gate zone %s has no pulley", row.CodeName, name)
			}
		}
		if row.OfficialNpc == "" || row.TownGate == "" {
			t.Errorf("%s: official %q, town gate %q", row.CodeName, row.OfficialNpc, row.TownGate)
		}
	}
}
