/*
===========================================================================

spawnratetable_test.go - the spawn rate table through the shared text reader

===========================================================================
*/
package enterworld

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestSpawnRateTableReadsAsTheOperatorWritesIt

The table as the content repository holds it (UTF-16 LE with a byte-order
mark, CRLF, comment lines between the rows) compiles through the reader
the bootstrap uses.
================
*/
func TestSpawnRateTableReadsAsTheOperatorWritesIt(t *testing.T) {
	text := "// Spawn amount and respawn speed.\r\n//\r\n// service\tname\tvalue\r\n\r\n" +
		"// How many times the monsters of a spot.\r\n1\tmultiplier\t1\r\n\r\n" +
		"// How many percent shorter.\r\n1\trespawn\t30\r\n\r\n1\texcluded\t102-119:67-79\r\n"
	raw := []byte{0xff, 0xfe}
	for _, unit := range utf16.Encode([]rune(text)) {
		raw = append(raw, byte(unit), byte(unit>>8))
	}
	path := filepath.Join(t.TempDir(), monster.SpawnRateTableFile)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rates, err := monster.CompileSpawnRates(readTextdataFile(path))
	if err != nil || rates.Multiplies() || rates.RespawnFasterPct != 30 || len(rates.ExcludedRegions) != 18*13 {
		t.Fatalf("table = %+v, %v; want multiplier 1, respawn 30 and the 234 regions of the box", rates, err)
	}
}
