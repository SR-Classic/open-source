/*
===========================================================================

records.go - how far every character has climbed, kept in the tower's own file

Port-only, not native (the Tower of Death, tower.go). For every character that has climbed the tower remembers the
highest floor he passed, when he first passed it, the monsters all his
climbs together have cost and how many climbs that were. The ranking is
read from here (best floor first; the kills of all climbs stand beside
it), and so is the shard's record, which a notice tells everyone about
when it falls.

The records are the tower's own state and live in one small file of their
own, beside the shard's authority and not inside it: the character record
is a schema shared with the upstream project, and a field added there
would be a store version of this shard alone. The file is rewritten whole
and atomically (staged, then renamed) on every change, as the crest index
is (social/crest/store.go). A change that cannot be written stays in
memory and is reported: the climb goes on.

Without a directory the records live in memory only (tests, a shard
without an authority directory).

===========================================================================
*/

package tower

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// RecordsFile is the records' file in the tower's state directory.
const RecordsFile = "tower-records.json"

// recordsVersion is the shape of the file.
const recordsVersion = 1

// archiveStamp names an archived file by the UTC moment of its reset.
const archiveStamp = "20060102T150405Z"

/*
================
Record

One character's standing: Best is the highest floor passed, BestAtMs when
it was first passed, Kills the monsters of all his climbs and Climbs how
many climbs ended. Name is the character's name at his last climb.
================
*/
type Record struct {
	Name     string `json:"name"`
	Best     int    `json:"best"`
	BestAtMs int64  `json:"bestAtMs,omitempty"`
	Kills    int64  `json:"kills"`
	Climbs   int    `json:"climbs"`
}

/*
================
Ranked

A record at its place on the board, counted from 1.
================
*/
type Ranked struct {
	Rank int
	Key  string
	Record
}

// recordsFile is the persisted shape.
type recordsFile struct {
	Version int                `json:"version"`
	Records map[string]*Record `json:"records"`
}

/*
================
Records

The owner of the records and their file. Safe for concurrent use; a nil
*Records remembers nothing.
================
*/
type Records struct {
	dir string

	mu    sync.Mutex
	byKey map[string]*Record
	top   int
}

/*
================
OpenRecords

The records of dir, read from its file when there is one. An empty dir
keeps them in memory only. A file that cannot be read is an error: the
shard must not start over a ranking it would then overwrite.
================
*/
func OpenRecords(dir string) (*Records, error) {
	records := &Records{dir: dir, byKey: map[string]*Record{}}
	if dir == "" {
		return records, nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("tower: records directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, RecordsFile))
	if errors.Is(err, os.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tower: read %s: %w", RecordsFile, err)
	}
	var file recordsFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != recordsVersion {
		return nil, fmt.Errorf("tower: %s is not a records file of version %d (%v)", RecordsFile, recordsVersion, err)
	}
	for key, record := range file.Records {
		if record == nil || record.Best < 0 || record.Kills < 0 || record.Climbs < 0 {
			return nil, fmt.Errorf("tower: %s holds an invalid record for %q", RecordsFile, key)
		}
		records.byKey[key] = record
		records.top = max(records.top, record.Best)
	}
	return records, nil
}

/*
================
Records.Passed

The character of key passed floor. Reports whether that is his own best
and whether it beats the shard's record; the error is a file that could
not be written (the record stands in memory).
================
*/
func (r *Records) Passed(key, name string, floor int, nowMs int64) (personal, shard bool, err error) {
	if r == nil {
		return false, false, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record := r.recordLocked(key, name)
	if floor <= record.Best {
		return false, false, nil
	}
	record.Best, record.BestAtMs = floor, nowMs
	shard = floor > r.top
	r.top = max(r.top, floor)
	return true, shard, r.saveLocked()
}

/*
================
Records.Finished

A climb of the character of key ended after kills monsters.
================
*/
func (r *Records) Finished(key, name string, kills int) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record := r.recordLocked(key, name)
	record.Kills += int64(max(kills, 0))
	record.Climbs++
	return r.saveLocked()
}

/*
================
Records.recordLocked

The record of key, made on first touch, under the character's name of now.
================
*/
func (r *Records) recordLocked(key, name string) *Record {
	record := r.byKey[key]
	if record == nil {
		record = &Record{}
		r.byKey[key] = record
	}
	record.Name = name
	return record
}

/*
================
Records.Of

The record of key; the zero record for a character who never climbed.
================
*/
func (r *Records) Of(key string) Record {
	if r == nil {
		return Record{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if record := r.byKey[key]; record != nil {
		return *record
	}
	return Record{}
}

/*
================
Records.Top

The shard's record: the highest floor anyone passed.
================
*/
func (r *Records) Top() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.top
}

/*
================
Records.Board

Every record in ranking order: the highest floor first; among equals
whoever passed it first, then the more kills, then the name.
================
*/
func (r *Records) Board() []Ranked {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	board := make([]Ranked, 0, len(r.byKey))
	for key, record := range r.byKey {
		board = append(board, Ranked{Key: key, Record: *record})
	}
	r.mu.Unlock()
	sort.Slice(board, func(i, j int) bool {
		a, b := board[i], board[j]
		switch {
		case a.Best != b.Best:
			return a.Best > b.Best
		case a.BestAtMs != b.BestAtMs:
			return a.BestAtMs < b.BestAtMs
		case a.Kills != b.Kills:
			return a.Kills > b.Kills
		}
		return a.Name < b.Name
	})
	for index := range board {
		board[index].Rank = index + 1
	}
	return board
}

/*
================
Records.Reset

Starts the ranking anew. The file as it stands is kept beside the new one
under the moment's name first, so a reset never destroys a ranking; its
path is answered ("" when there was nothing to keep).
================
*/
func (r *Records) Reset(now time.Time) (string, error) {
	if r == nil {
		return "", nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	archive := ""
	if r.dir != "" && len(r.byKey) > 0 {
		if err := r.saveLocked(); err != nil {
			return "", err
		}
		archive = filepath.Join(r.dir, "tower-records-"+now.UTC().Format(archiveStamp)+".json")
		if err := os.Rename(filepath.Join(r.dir, RecordsFile), archive); err != nil {
			return "", fmt.Errorf("tower: archive %s: %w", RecordsFile, err)
		}
	}
	r.byKey, r.top = map[string]*Record{}, 0
	return archive, nil
}

/*
================
Records.saveLocked

Rewrites the file atomically (stage, then rename).
================
*/
func (r *Records) saveLocked() error {
	if r.dir == "" {
		return nil
	}
	raw, err := json.Marshal(recordsFile{Version: recordsVersion, Records: r.byKey})
	if err != nil {
		return fmt.Errorf("tower: encode records: %w", err)
	}
	staged, err := os.CreateTemp(r.dir, ".tower-records-*")
	if err != nil {
		return fmt.Errorf("tower: stage records: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("tower: write records: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("tower: close records: %w", err)
	}
	if err := os.Rename(name, filepath.Join(r.dir, RecordsFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("tower: commit records: %w", err)
	}
	return nil
}
