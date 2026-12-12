/*
===========================================================================

npc_betashop_test.go - the testers' merchant: both settings of SRO_BETA_SHOP

===========================================================================
*/
package simulation

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

/*
================
writeBetaShopWorld

A text data directory with three NPCs placed in this order: one of the
game's own, the testers' merchant and the avatar merchant.
================
*/
func writeBetaShopWorld(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	npcRow := func(refID int, codename string) string {
		cols := make([]string, npcColMaxHP+1)
		for index := range cols {
			cols[index] = "0"
		}
		cols[npcColService], cols[npcColRefObjID], cols[npcColCodename] = "1", strconv.Itoa(refID), codename
		cols[npcColNameStrID] = "SN_" + codename
		cols[npcColCharBit], cols[npcColTid1], cols[npcColTid2], cols[npcColTid3] = "1", "1", "2", "2"
		cols[npcColScale] = "100"
		return strings.Join(cols, "\t")
	}
	files := map[string]string{
		"characterdata_test.txt": npcRow(2072, "NPC_KT_SMITH") + "\n" + npcRow(8000100, BetaShopCodename) + "\n" +
			npcRow(8000101, BetaAvatarShopCodename) + "\n",
		"npcpos.txt": "2072\t23687\t501\t243\t766\n8000100\t23687\t1050\t245\t410\n" +
			"8000101\t23687\t1085\t245\t375\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

/*
================
TestBetaShopStandsOnlyWhileTheSettingIsOn

Off and unset leave the game's own roster; on appends both merchants
behind it, so no other NPC's identity moves.
================
*/
func TestBetaShopStandsOnlyWhileTheSettingIsOn(t *testing.T) {
	dir := writeBetaShopWorld(t)
	for _, off := range []string{"", "off"} {
		t.Setenv(EnvBetaShop, off)
		roster := LoadNpcWorldRoster(dir)
		if len(roster) != 1 || roster[0].Codename != "NPC_KT_SMITH" {
			t.Fatalf("%q: roster %+v, want the game's own NPC alone", off, roster)
		}
	}
	t.Setenv(EnvBetaShop, "off")
	native := LoadNpcWorldRoster(dir)[0]

	t.Setenv(EnvBetaShop, "on")
	roster := LoadNpcWorldRoster(dir)
	if len(roster) != 3 || roster[1].Codename != BetaShopCodename || roster[2].Codename != BetaAvatarShopCodename {
		t.Fatalf("on: roster %+v, want both merchants behind the game's own NPC", roster)
	}
	if roster[0].ObjectID != native.ObjectID || roster[1].Spawn.X != 1050 {
		t.Fatalf("on: the game's own NPC moved from %d to %d, merchant at %+v", native.ObjectID, roster[0].ObjectID, roster[1].Spawn)
	}
}

/*
================
TestBetaShopSettingRefusesATypo

A value that is neither on nor off is an error at boot, and the roster
loaded meanwhile keeps the merchant out.
================
*/
func TestBetaShopSettingRefusesATypo(t *testing.T) {
	t.Setenv(EnvBetaShop, "onn")
	if _, err := BetaShopFromEnv(); err == nil {
		t.Fatal("a malformed setting was accepted")
	}
	if roster := LoadNpcWorldRoster(writeBetaShopWorld(t)); len(roster) != 1 {
		t.Fatalf("a malformed setting placed the merchant: %+v", roster)
	}
}
