/*
===========================================================================

records_test.go - the tower's records: standing, board, file and reset

A passed floor counts once and only upward; the shard's record falls only
to a higher floor; the board is ordered by the best floor, then by who was
first; everything survives a restart through the file; a reset keeps the
old ranking beside the new one; and a nil owner remembers nothing.

===========================================================================
*/

package tower

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

/*
================
TestRecordsStanding
================
*/
func TestRecordsStanding(t *testing.T) {
	records, err := OpenRecords("")
	if err != nil {
		t.Fatal(err)
	}
	if personal, shard, _ := records.Passed("d:1", "Anna", 1, 100); !personal || !shard {
		t.Fatal("the first floor ever is no record")
	}
	if personal, shard, _ := records.Passed("d:2", "Ben", 1, 200); !personal || shard {
		t.Fatal("a second player on floor 1: his own best, not the shard's record")
	}
	if personal, shard, _ := records.Passed("d:2", "Ben", 3, 300); !personal || !shard || records.Top() != 3 {
		t.Fatal("floor 3 did not take the record")
	}
	if personal, shard, _ := records.Passed("d:2", "Ben", 2, 400); personal || shard {
		t.Fatal("a lower floor counted")
	}
	if personal, shard, _ := records.Passed("d:1", "Anna", 3, 500); !personal || shard {
		t.Fatal("equalling the record beat it")
	}
	records.Finished("d:1", "Anna", 250)
	records.Finished("d:1", "Annabel", 50)
	if got := records.Of("d:1"); got != (Record{Name: "Annabel", Best: 3, BestAtMs: 500, Kills: 300, Climbs: 2}) {
		t.Fatalf("Anna's record = %+v", got)
	}
	if got := records.Of("d:9"); got != (Record{}) {
		t.Fatalf("a stranger's record = %+v", got)
	}
	// Ben passed floor 3 first: he stands above Anna.
	records.Finished("d:3", "Cleo", 999)
	board := records.Board()
	if len(board) != 3 || board[0].Name != "Ben" || board[0].Rank != 1 || board[1].Name != "Annabel" || board[2].Name != "Cleo" || board[2].Best != 0 {
		t.Fatalf("board = %+v", board)
	}
}

/*
================
TestRecordsFile
================
*/
func TestRecordsFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tower")
	records, err := OpenRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := records.Passed("d:1", "Anna", 7, 100); err != nil {
		t.Fatal(err)
	}
	if err := records.Finished("d:1", "Anna", 420); err != nil {
		t.Fatal(err)
	}
	again, err := OpenRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Of("d:1"); got.Best != 7 || got.Kills != 420 || got.Climbs != 1 || again.Top() != 7 {
		t.Fatalf("after a restart: %+v, top %d", got, again.Top())
	}
	if _, shard, _ := again.Passed("d:2", "Ben", 7, 200); shard {
		t.Fatal("the record was forgotten over the restart")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != RecordsFile {
		t.Fatalf("the directory holds %v, want only %s", entries, RecordsFile)
	}

	// A reset keeps the old ranking under the moment's name.
	archive, err := again.Reset(time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC))
	if err != nil || filepath.Base(archive) != "tower-records-20261128T030000Z.json" {
		t.Fatalf("reset: %q, %v", archive, err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatal("the archived ranking is not there")
	}
	if len(again.Board()) != 0 || again.Top() != 0 {
		t.Fatal("the ranking was not started anew")
	}
	fresh, err := OpenRecords(dir)
	if err != nil || len(fresh.Board()) != 0 {
		t.Fatalf("after a reset and a restart: %v, %v", fresh.Board(), err)
	}
	if err := os.WriteFile(filepath.Join(dir, RecordsFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRecords(dir); err == nil {
		t.Fatal("a broken file was read as an empty ranking")
	}
}

/*
================
TestRecordsNil
================
*/
func TestRecordsNil(t *testing.T) {
	var records *Records
	if personal, shard, err := records.Passed("k", "n", 5, 1); personal || shard || err != nil {
		t.Fatal("a nil owner took a floor")
	}
	if records.Finished("k", "n", 5) != nil || records.Top() != 0 || records.Board() != nil || records.Of("k") != (Record{}) {
		t.Fatal("a nil owner remembers something")
	}
	if archive, err := records.Reset(time.Now()); archive != "" || err != nil {
		t.Fatal("a nil owner archived something")
	}
}
