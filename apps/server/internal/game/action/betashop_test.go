/*
===========================================================================

betashop_test.go - the testers' merchant's shelves: both settings of SRO_BETA_SHOP

===========================================================================
*/
package action

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/commerce"
	"opensro.online/server/internal/game/progression"
	"opensro.online/server/internal/game/world/simulation"
)

// The two tabs of the fixture: the merchant's and a town smith's.
const (
	betaFixtureTab  int32 = 2379
	smithFixtureTab int32 = 1903
)

/*
================
betaShelfCatalogue

A catalogue with one tab of the merchant and one of another shop, each
holding the same piece of gear a cap stage withholds.
================
*/
func betaShelfCatalogue(t *testing.T) (*commerce.Catalog, *enterworld.ItemRef) {
	t.Helper()
	dir := t.TempDir()
	tabs := "1\t11\t2379\tSTORE_BETA_GROUP1_TAB1\tSTORE_BETA_GROUP1\tSN_TAB\n" +
		"1\t11\t1903\tSTORE_CH_SMITH_TAB1\tSTORE_CH_SMITH_GROUP1\tSN_TAB\n"
	files := map[string]string{
		"refshoptab.txt": tabs, "refshopgoods.txt": "", "refscrapofpackageitem.txt": "", "refpricepolicyofitem.txt": "",
		"refconditiontosellpackageitem.txt": "", "refrewardpolicytosellpackageitem.txt": "",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := commerce.Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	gear := &enterworld.ItemRef{RefObjID: 89, Codename: "ITEM_CH_SWORD_07_A"}
	c.Tabs[betaFixtureTab] = []commerce.Offer{{Slot: 6, Ref: gear}}
	c.Tabs[smithFixtureTab] = []commerce.Offer{{Slot: 6, Ref: gear}}
	return c, gear
}

/*
================
TestBetaShelvesSurviveAWithholdingRuleOnlyWhileTheMerchantStands

On, the merchant's shelf is set aside and comes back as its tables wrote
it, while the other shop is thinned. Off, both are thinned alike.
================
*/
func TestBetaShelvesSurviveAWithholdingRuleOnlyWhileTheMerchantStands(t *testing.T) {
	for _, tc := range []struct {
		setting  string
		wantBeta int
	}{{"on", 1}, {"off", 0}, {"", 0}} {
		t.Setenv(simulation.EnvBetaShop, tc.setting)
		c, gear := betaShelfCatalogue(t)
		shelves, err := detachBetaShelves(c)
		if err != nil {
			t.Fatal(err)
		}
		c.WithholdGoodsClosingGaps(func(ref *enterworld.ItemRef) bool { return ref == gear })
		attachShelves(c, shelves)
		if got := len(c.Tabs[betaFixtureTab]); got != tc.wantBeta {
			t.Fatalf("%q: the merchant's shelf holds %d goods, want %d", tc.setting, got, tc.wantBeta)
		}
		if tc.wantBeta == 1 && c.Tabs[betaFixtureTab][0].Slot != 6 {
			t.Fatalf("%q: the merchant's good moved to slot %d", tc.setting, c.Tabs[betaFixtureTab][0].Slot)
		}
		if got := len(c.Tabs[smithFixtureTab]); got != 0 {
			t.Fatalf("%q: the other shop kept %d withheld goods", tc.setting, got)
		}
	}
}

/*
================
TestBetaShelvesRefuseATypo
================
*/
func TestBetaShelvesRefuseATypo(t *testing.T) {
	t.Setenv(simulation.EnvBetaShop, "onn")
	c, _ := betaShelfCatalogue(t)
	if _, err := detachBetaShelves(c); err == nil {
		t.Fatal("a malformed setting was accepted")
	}
}

/*
================
TestElixirSourceIsTheExtraGoodsOrTheStandingMerchant

With elixir drops off, the four B grade elixirs on the merchant's shelf
are a source only while it stands; the extra goods are one either way;
another shop's shelf is none, and nothing sold stops the boot.
================
*/
func TestElixirSourceIsTheExtraGoodsOrTheStandingMerchant(t *testing.T) {
	t.Setenv(progression.EnvElixirDropsOff, "on")
	elixirs := []string{"ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_WEAPON_B", "ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_SHIELD_B",
		"ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_ARMOR_B", "ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_ACCESSARY_B"}
	var shelf []commerce.Offer
	var extra []commerce.ExtraGood
	for i, codename := range elixirs {
		shelf = append(shelf, commerce.Offer{Slot: uint8(i), Ref: &enterworld.ItemRef{RefObjID: uint32(3800 + i), Codename: codename}})
		extra = append(extra, commerce.ExtraGood{Codename: codename})
	}
	check := func(setting string, tab int32, extra []commerce.ExtraGood) error {
		t.Setenv(simulation.EnvBetaShop, setting)
		c, _ := betaShelfCatalogue(t)
		c.Tabs[betaFixtureTab], c.Tabs[smithFixtureTab] = nil, nil
		c.Tabs[tab] = shelf
		rt := &Runtime{Commerce: c, ElixirDrops: progression.ElixirDropsFromEnv()}
		return rt.CheckElixirSource(extra)
	}
	if err := check("on", betaFixtureTab, nil); err != nil {
		t.Fatalf("the standing merchant sells them: %v", err)
	}
	if err := check("off", smithFixtureTab, extra); err != nil {
		t.Fatalf("the extra goods sell them: %v", err)
	}
	for _, tc := range []struct {
		setting string
		tab     int32
	}{{"off", betaFixtureTab}, {"", betaFixtureTab}, {"on", smithFixtureTab}} {
		if err := check(tc.setting, tc.tab, nil); err == nil || !strings.Contains(err.Error(), simulation.EnvBetaShop) {
			t.Fatalf("%q, tab %d: no source must stop the boot naming the merchant: %v", tc.setting, tc.tab, err)
		}
	}
	if err := check("onn", betaFixtureTab, nil); err == nil || strings.Contains(err.Error(), progression.EnvElixirDropsOff) {
		t.Fatalf("a malformed merchant setting must be its own error: %v", err)
	}
}
