/*
===========================================================================

craftproducts_test.go - a tablet that names a box (port-only, not native)

Natively a tablet yields a stone or a potion. With the box table loaded
(SRO_UNDERWORLD_CRAFTING) a listed box is a third product; without it the
same tablet is refused exactly as before.

===========================================================================
*/

package alchemy

import (
	"errors"
	"reflect"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/item/inventory"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
boxTabletFixture

The manufacture fixture with its tablet's product replaced by a box.
================
*/
func boxTabletFixture() (*Catalog, []inventory.Item, ProcessRequest) {
	c, items := processFixture()
	c.Items["box"] = Reference{ID: 20, Name: "box", Flags: wire.PackTypeFlags(3, 3, 15, 1), Stack: 1000}
	tablet := c.Items["tablet"]
	tablet.Descriptions[4] = "box"
	c.Items["tablet"] = tablet
	return c, items, ProcessRequest{BagEnd: domain.DefaultInventorySize, Mode: 2, Quantity: 1, Slots: []uint8{13, 14, 15, 16, 17}}
}

/*
================
TestBoxTabletIsRefusedNatively
================
*/
func TestBoxTabletIsRefusedNatively(t *testing.T) {
	c, items, request := boxTabletFixture()
	before := append([]inventory.Item(nil), items...)
	if out, err := c.Compound(items, request, nil); !errors.Is(err, Refusal(8)) || out.Completed != 0 {
		t.Fatalf("native refusal: %+v, %v", out, err)
	}
	if !reflect.DeepEqual(items, before) {
		t.Fatal("a refused tablet changed the bag")
	}
}

/*
================
TestBoxTabletYieldsOneListedBox

The ingredients go as authored, one tablet is spent and one plain box
arrives. A box the table does not list stays refused.
================
*/
func TestBoxTabletYieldsOneListedBox(t *testing.T) {
	c, items, request := boxTabletFixture()
	c.CraftProducts = map[string]bool{"another box": true}
	if _, err := c.Compound(items, request, nil); !errors.Is(err, Refusal(8)) {
		t.Fatalf("an unlisted box was produced: %v", err)
	}
	c.CraftProducts = map[string]bool{"box": true}
	out, err := c.Compound(items, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint16{9, 8, 7, 6, 5, 1} {
		if out.Items[i].Quantity != want {
			t.Fatalf("row %d: %+v", i, out.Items)
		}
	}
	if box := out.Items[5]; box.Codename != "box" || box.Plus != 0 || out.Completed != 1 {
		t.Fatalf("product %+v, completed %d", box, out.Completed)
	}
}

/*
================
TestStoneTabletIgnoresTheBoxTable

The native product is untouched by a loaded box table.
================
*/
func TestStoneTabletIgnoresTheBoxTable(t *testing.T) {
	c, items := processFixture()
	c.CraftProducts = map[string]bool{"box": true}
	out, err := c.Compound(items, ProcessRequest{BagEnd: domain.DefaultInventorySize, Mode: 2, Quantity: 1, Slots: []uint8{13, 14, 15, 16, 17}}, sequence(t, 0))
	if err != nil || out.Items[5].Codename != "stone" || out.Items[5].Plus != 30 {
		t.Fatalf("stone manufacture: %+v, %v", out.Items, err)
	}
}
