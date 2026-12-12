/*
===========================================================================

closedentrance_test.go - walk-in entrances the shard keeps closed

Both settings: off reads no table and every entrance takes its players;
on, a named entrance moves nobody and says so once per entry, and its
neighbours stay open.

===========================================================================
*/
package action

import (
	"os"
	"path/filepath"
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

/*
================
closedEntranceTable

Writes a table with the given rows into a scratch directory and returns
the directory.
================
*/
func closedEntranceTable(t *testing.T, rows string) string {
	t.Helper()
	dir := t.TempDir()
	text := "// service\tentrance\tnote\r\n" + rows
	if err := os.WriteFile(filepath.Join(dir, ClosedEntranceTableFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

/*
================
TestClosedEntrancesFromEnv
================
*/
func TestClosedEntrancesFromEnv(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "0": false, " ON ": true, "1": true, "true": true} {
		t.Setenv(EnvClosedEntrances, value)
		if on, err := ClosedEntrancesFromEnv(); err != nil || on != want {
			t.Errorf("%q = %v, %v; want %v", value, on, err, want)
		}
	}
	t.Setenv(EnvClosedEntrances, "closed")
	if _, err := ClosedEntrancesFromEnv(); err == nil {
		t.Error("a value that is neither on nor off was accepted")
	}
}

/*
================
TestCompileClosedEntrances

Rows out of service and comments fall out; a row that names nothing or an
entrance the shard does not have is refused.
================
*/
func TestCompileClosedEntrances(t *testing.T) {
	known := func(zone string) bool { return zone == "GATE_DUNGEON_DH_IN" || zone == "GATE_JINSI_OUT" }
	closed, err := compileClosedEntrances([][]string{
		{"// service", "entrance"},
		{"1", " gate_dungeon_dh_in ", "Donwhang cave"},
		{"0", "GATE_JINSI_OUT", "open again"},
	}, known)
	if err != nil || len(closed) != 1 || !closed["GATE_DUNGEON_DH_IN"] {
		t.Fatalf("closed = %v, %v", closed, err)
	}
	for _, rows := range [][][]string{{{"1"}}, {{"1", " "}}, {{"1", "GATE_NOWHERE"}}} {
		if _, err := compileClosedEntrances(rows, known); err == nil {
			t.Errorf("rows %v were accepted", rows)
		}
	}
}

/*
================
TestConfigureClosedEntrancesOffReadsNothing

Off is native: no table is needed and nothing is closed. On without the
table, or with a row for an unknown entrance, stops the boot.
================
*/
func TestConfigureClosedEntrancesOffReadsNothing(t *testing.T) {
	rt, _, _ := walkInFixture(t)
	t.Setenv(EnvClosedEntrances, "off")
	if err := rt.ConfigureClosedEntrances(filepath.Join(t.TempDir(), "missing")); err != nil || rt.ClosedEntranceCount() != 0 {
		t.Fatalf("off: %v, %d closed", err, rt.ClosedEntranceCount())
	}
	t.Setenv(EnvClosedEntrances, "on")
	if err := rt.ConfigureClosedEntrances(t.TempDir()); err == nil {
		t.Fatal("on without the table was accepted")
	}
	if err := rt.ConfigureClosedEntrances(closedEntranceTable(t, "1\tGATE_NOWHERE\r\n")); err == nil {
		t.Fatal("a row for an entrance the shard does not have was accepted")
	}
}

/*
================
TestAClosedEntranceMovesNobodyAndSaysSoOnce

The cave mouth is closed: a level-60 player who walks in stays where he is
and reads CLOSED once; standing on in the zone says nothing more, walking
out and in again says it again. With the row switched off he is taken
inside as before.
================
*/
func TestAClosedEntranceMovesNobodyAndSaysSoOnce(t *testing.T) {
	rt, c, pushed := walkInFixture(t)
	level := int64(60)
	c.Level = &level
	t.Setenv(EnvClosedEntrances, "on")
	if err := rt.ConfigureClosedEntrances(closedEntranceTable(t, "1\tGATE_DUNGEON_DH_IN\tDonwhang cave\r\n")); err != nil {
		t.Fatal(err)
	}
	if rt.ClosedEntranceCount() != 1 {
		t.Fatalf("%d entrances closed", rt.ClosedEntranceCount())
	}
	want := wire.DropPlusNotificationFrame("CLOSED", wire.NoticeLink{})
	rt.advanceWalkIns(1000)
	for entry := 1; entry <= 2; entry++ {
		placeWalker(rt, c, 600)
		rt.advanceWalkIns(int64(1000 + entry*300))
		rt.advanceWalkIns(int64(1100 + entry*300))
		if len(*pushed) != entry {
			t.Fatalf("entry %d pushed %d answers", entry, len(*pushed))
		}
		frames := (*pushed)[entry-1]
		if len(frames) != 1 || frames[0].Opcode != want.Opcode || string(frames[0].Payload) != string(want.Payload) {
			t.Fatalf("entry %d answered %+v", entry, frames)
		}
		if c.World != nil && c.World.Spawn.RegionID != nil && uint16(*c.World.Spawn.RegionID) == caveRegion {
			t.Fatal("a closed entrance moved the player into the cave")
		}
		placeWalker(rt, c, 100)
		rt.advanceWalkIns(int64(1200 + entry*300))
	}

	// The row switched off: the entrance is the game's own again.
	if err := rt.ConfigureClosedEntrances(closedEntranceTable(t, "0\tGATE_DUNGEON_DH_IN\r\n")); err != nil {
		t.Fatal(err)
	}
	placeWalker(rt, c, 600)
	rt.advanceWalkIns(5000)
	if len(*pushed) != 3 || (*pushed)[2][0].Opcode != enterworld.OpcodeResetClient {
		t.Fatalf("an open entrance answered %+v", *pushed)
	}
}
