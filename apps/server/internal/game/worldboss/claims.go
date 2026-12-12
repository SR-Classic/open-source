/*
===========================================================================

claims.go - who was paid, and which spawn is settled, kept in the events' own file

Port-only, not native (the world bosses, worldboss.go).
An ACCOUNT is paid once a day by the daily boss and once a week by the
weekly boss, whichever of its characters earns the kill and whichever of
the day's or week's spawns it is. The file remembers, per account and
event, the day or week it was last paid in (Event.Period).

It also remembers, per division and event, the last spawn that is settled
(killed, or left unkilled), so a shard that restarts while a boss stands
puts the boss back, and one that restarts after the kill does not.

The file is the events' own state, beside the shard's authority and not
inside the character record: that record is a schema shared with the
upstream project (the same choice as tower/records.go). It is rewritten
whole and atomically on every change. A change that cannot be written
stays in memory and is reported: the event goes on.

Without a directory everything lives in memory only (tests).

===========================================================================
*/

package worldboss

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ClaimsFile is the file in the events' state directory.
const ClaimsFile = "worldboss-claims.json"

// claimsVersion is the shape of the file.
const claimsVersion = 1

// claimsFile is the persisted shape: Paid maps an account to the period it
// was last paid in, per event; Settled maps "division/event" to the unix
// second of the last settled spawn.
type claimsFile struct {
	Version int                       `json:"version"`
	Paid    map[string]map[Kind]int64 `json:"paid"`
	Settled map[string]int64          `json:"settled"`
}

/*
================
Claims

The owner of the file. Safe for concurrent use; a nil *Claims remembers
nothing and has paid nobody.
================
*/
type Claims struct {
	dir string

	mu   sync.Mutex
	file claimsFile
}

/*
================
OpenClaims

The claims of dir, read from its file when there is one. An empty dir
keeps them in memory only. A file that cannot be read is an error: the
shard must not start over claims it would then overwrite and pay twice.
================
*/
func OpenClaims(dir string) (*Claims, error) {
	claims := &Claims{dir: dir, file: claimsFile{Version: claimsVersion, Paid: map[string]map[Kind]int64{}, Settled: map[string]int64{}}}
	if dir == "" {
		return claims, nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("worldboss: claims directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ClaimsFile))
	if errors.Is(err, os.ErrNotExist) {
		return claims, nil
	}
	if err != nil {
		return nil, fmt.Errorf("worldboss: read %s: %w", ClaimsFile, err)
	}
	var file claimsFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != claimsVersion {
		return nil, fmt.Errorf("worldboss: %s is not a claims file of version %d (%v)", ClaimsFile, claimsVersion, err)
	}
	if file.Paid != nil {
		claims.file.Paid = file.Paid
	}
	if file.Settled != nil {
		claims.file.Settled = file.Settled
	}
	return claims, nil
}

/*
================
Claims.Paid

Whether account was already paid by the event in period.
================
*/
func (c *Claims) Paid(account string, event Kind, period int64) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	paid, known := c.file.Paid[account][event]
	return known && paid == period
}

/*
================
Claims.Pay

Marks account as paid by the event in period. False when it already was:
the caller pays only on true, so two characters of one account that earn
the same kill are paid once. The error is a file that could not be
written (the claim stands in memory).
================
*/
func (c *Claims) Pay(account string, event Kind, period int64) (bool, error) {
	if c == nil {
		return true, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if paid, known := c.file.Paid[account][event]; known && paid == period {
		return false, nil
	}
	if c.file.Paid[account] == nil {
		c.file.Paid[account] = map[Kind]int64{}
	}
	c.file.Paid[account][event] = period
	return true, c.saveLocked()
}

/*
================
Claims.Settled

The unix second of the last settled spawn of the event in division; 0 when
none ever was.
================
*/
func (c *Claims) Settled(division string, event Kind) int64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.file.Settled[settledKey(division, event)]
}

/*
================
Claims.Settle

The spawn of the event at the unix second spawn is over in division.
================
*/
func (c *Claims) Settle(division string, event Kind, spawn int64) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.file.Settled[settledKey(division, event)] = spawn
	return c.saveLocked()
}

// settledKey names one event of one division in the file.
func settledKey(division string, event Kind) string {
	return division + "/" + string(event)
}

/*
================
Claims.saveLocked

Rewrites the file atomically (stage, then rename).
================
*/
func (c *Claims) saveLocked() error {
	if c.dir == "" {
		return nil
	}
	raw, err := json.Marshal(c.file)
	if err != nil {
		return fmt.Errorf("worldboss: encode claims: %w", err)
	}
	staged, err := os.CreateTemp(c.dir, ".worldboss-claims-*")
	if err != nil {
		return fmt.Errorf("worldboss: stage claims: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("worldboss: write claims: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("worldboss: close claims: %w", err)
	}
	if err := os.Rename(name, filepath.Join(c.dir, ClaimsFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("worldboss: commit claims: %w", err)
	}
	return nil
}
