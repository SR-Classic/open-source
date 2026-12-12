/*
===========================================================================

records.go - every character's PvP XP, kept in the rank's own file

Port-only, not native (the PvP rank, pvprank.go). A character's PvP XP is
permanent: it only ever grows, and the rank is read from it. The XP lives
in one small file of its own beside the shard's authority and not inside
it, as the tower's records do (tower/records.go): the character record is
a schema shared with the upstream project, and a field added there would
be a store version of this shard alone.

A fight can pay many times a second, so a gain is not written at once: it
marks the records as changed, and Flush, which the runtime calls from its
tick and at shutdown, rewrites the file whole and atomically (staged, then
renamed), at most once every few seconds. A write that fails stays in
memory and is tried again.

Without a directory the records live in memory only (tests, a shard
without an authority directory).

===========================================================================
*/

package pvprank

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// RecordsFile is the records' file in the rank's state directory.
const RecordsFile = "pvp-rank.json"

// recordsVersion is the shape of the file.
const recordsVersion = 1

// flushEveryMs is the least time between two writes of the file.
const flushEveryMs = 3000

/*
================
Record

One character's standing: his PvP XP, and his name at his last gain.
================
*/
type Record struct {
	Name string `json:"name"`
	XP   int64  `json:"xp"`
}

// recordsFile is the persisted shape.
type recordsFile struct {
	Version int                `json:"version"`
	Records map[string]*Record `json:"records"`
}

/*
================
Records

The owner of the XP and its file. Safe for concurrent use; a nil *Records
remembers nothing.
================
*/
type Records struct {
	dir string

	mu      sync.Mutex
	byKey   map[string]*Record
	dirty   bool
	savedAt int64
}

/*
================
OpenRecords

The records of dir, read from its file when there is one. An empty dir
keeps them in memory only. A file that cannot be read is an error: the
shard must not start over ranks it would then overwrite.
================
*/
func OpenRecords(dir string) (*Records, error) {
	records := &Records{dir: dir, byKey: map[string]*Record{}}
	if dir == "" {
		return records, nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("pvprank: records directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, RecordsFile))
	if errors.Is(err, os.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pvprank: read %s: %w", RecordsFile, err)
	}
	var file recordsFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != recordsVersion {
		return nil, fmt.Errorf("pvprank: %s is not a records file of version %d (%v)", RecordsFile, recordsVersion, err)
	}
	for key, record := range file.Records {
		if record == nil || record.XP < 0 {
			return nil, fmt.Errorf("pvprank: %s holds an invalid record for %q", RecordsFile, key)
		}
		records.byKey[key] = record
	}
	return records, nil
}

/*
================
Records.Add

Pays xp to the character of key and answers his total before and after.
================
*/
func (r *Records) Add(key, name string, xp int64) (before, after int64) {
	if r == nil || xp <= 0 {
		return r.XP(key), r.XP(key)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record := r.byKey[key]
	if record == nil {
		record = &Record{}
		r.byKey[key] = record
	}
	before = record.XP
	record.Name, record.XP = name, record.XP+xp
	r.dirty = true
	return before, record.XP
}

/*
================
Records.XP

The PvP XP of key; 0 for a character who never earned any.
================
*/
func (r *Records) XP(key string) int64 {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if record := r.byKey[key]; record != nil {
		return record.XP
	}
	return 0
}

/*
================
Standing

One character on the board: his key, his name at his last gain, his XP,
and his place (1 is the first; equal XP shares no place, the name decides).
================
*/
type Standing struct {
	Place int
	Key   string
	Name  string
	XP    int64
}

/*
================
Records.Board

Every character whose key starts with prefix, most XP first.
================
*/
func (r *Records) Board(prefix string) []Standing {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	board := make([]Standing, 0, len(r.byKey))
	for key, record := range r.byKey {
		if strings.HasPrefix(key, prefix) && record.XP > 0 {
			board = append(board, Standing{Key: key, Name: record.Name, XP: record.XP})
		}
	}
	r.mu.Unlock()
	sort.Slice(board, func(i, j int) bool {
		if board[i].XP != board[j].XP {
			return board[i].XP > board[j].XP
		}
		return board[i].Name < board[j].Name
	})
	for index := range board {
		board[index].Place = index + 1
	}
	return board
}

/*
================
Records.Flush

Writes the file when something changed and the last write is old enough;
force writes whatever changed at once (shutdown).
================
*/
func (r *Records) Flush(nowMs int64, force bool) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.dirty || !force && nowMs-r.savedAt < flushEveryMs {
		return nil
	}
	// A failed write is tried again after the same wait, not on every tick.
	r.savedAt = nowMs
	if err := r.saveLocked(); err != nil {
		return err
	}
	r.dirty = false
	return nil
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
		return fmt.Errorf("pvprank: encode records: %w", err)
	}
	staged, err := os.CreateTemp(r.dir, ".pvp-rank-*")
	if err != nil {
		return fmt.Errorf("pvprank: stage records: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("pvprank: write records: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("pvprank: close records: %w", err)
	}
	if err := os.Rename(name, filepath.Join(r.dir, RecordsFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("pvprank: replace records: %w", err)
	}
	return nil
}
