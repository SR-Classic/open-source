/*
===========================================================================

npc_headings_custom_test.go - the shard's own NPC facings: both settings of
SRO_CUSTOM_SPAWNS

===========================================================================
*/
package simulation

import (
	"os"
	"path/filepath"
	"testing"

	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestCompassBearingsReachTheWire

North is a quarter turn on the wire, which counts from east towards north.
================
*/
func TestCompassBearingsReachTheWire(t *testing.T) {
	for degrees, want := range map[float64]uint16{0: 16384, 90: 0, 180: 49151, 270: 32768} {
		if got := headingWordFromCompass(degrees); got != want {
			t.Fatalf("%v degrees = %d, want %d", degrees, got, want)
		}
	}
	if north, toNorth := headingWordFromCompass(0), headingWordFromDelta(0, 1); north != toNorth {
		t.Fatalf("north by compass %d, by a step north %d", north, toNorth)
	}
}

/*
================
TestCustomNpcHeadingsFollowTheSetting

Off never reads the table, even a broken one. On reads it, and a broken
row is an error.
================
*/
func TestCustomNpcHeadingsFollowTheSetting(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, customNpcHeadingTableFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("// comment\n1\tNPC_OWN\t0\n0\tNPC_OFF\t90\n")

	t.Setenv(monster.EnvCustomSpawns, "off")
	if headings, err := loadCustomNpcHeadings(dir); headings != nil || err != nil {
		t.Fatalf("off read the table: %v %v", headings, err)
	}
	t.Setenv(monster.EnvCustomSpawns, "on")
	headings, err := loadCustomNpcHeadings(dir)
	if err != nil || len(headings) != 1 || headings["NPC_OWN"] != headingWordFromCompass(0) {
		t.Fatalf("on read %v %v", headings, err)
	}
	if headings, err := loadCustomNpcHeadings(t.TempDir()); headings != nil || err != nil {
		t.Fatalf("a directory without the table: %v %v", headings, err)
	}

	for name, text := range map[string]string{
		"a short row":        "1\tNPC_OWN\n",
		"no codename":        "1\t\t90\n",
		"a word":             "1\tNPC_OWN\tnorth\n",
		"a full turn":        "1\tNPC_OWN\t360\n",
		"an NPC named twice": "1\tNPC_OWN\t0\n1\tNPC_OWN\t90\n",
	} {
		write(text)
		if err := CheckCustomNpcHeadings(dir); err == nil {
			t.Fatalf("%s was accepted", name)
		}
		t.Setenv(monster.EnvCustomSpawns, "off")
		if err := CheckCustomNpcHeadings(dir); err != nil {
			t.Fatalf("%s stopped a shard that has the setting off: %v", name, err)
		}
		t.Setenv(monster.EnvCustomSpawns, "on")
	}
}

/*
================
TestCustomNpcHeadingNeverReplacesTheGamesOwn

An NPC the game has a facing for keeps it; one it has none for takes the
table's, and without a row looks the way it always did.
================
*/
func TestCustomNpcHeadingNeverReplacesTheGamesOwn(t *testing.T) {
	var known npcHeadingKey
	var facing uint16
	for key, heading := range supplementalNPCHeadings {
		known, facing = key, heading
		break
	}
	lookups := worldNpcLookups{customHeadings: map[string]uint16{known.Codename: facing + 1, "NPC_OWN": 16384}}
	at := Spawn{RegionID: known.Region, X: float64(known.X10) / 10, Y: float64(known.Y10) / 10, Z: float64(known.Z10) / 10}
	if npc := newWorldNpc(npcWorldRef{codename: known.Codename}, 1, at, lookups); npc.Spawn.Angle != facing {
		t.Fatalf("%s faces %d, want the game's %d", known.Codename, npc.Spawn.Angle, facing)
	}
	if npc := newWorldNpc(npcWorldRef{codename: "NPC_OWN"}, 2, at, lookups); npc.Spawn.Angle != 16384 {
		t.Fatalf("the own NPC faces %d, want the table's 16384", npc.Spawn.Angle)
	}
	if npc := newWorldNpc(npcWorldRef{codename: "NPC_OTHER"}, 3, at, lookups); npc.Spawn.Angle != 0 {
		t.Fatalf("an NPC without a row faces %d, want 0", npc.Spawn.Angle)
	}
}
