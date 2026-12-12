/*
===========================================================================

coins.go - Empire coins: what only playing earns

Port-only, not native. Gold buys the low steps of the Empire; the high
ones also cost Empire coins. A coin is earned by doing the job trade
oneself (a trade run sold at a profit, stolen goods sold, a bounty
collected), never by standing around, and an account earns only so many
a day. So the top of the Empire grows at the pace of play, the same for
everybody, while everything below it can be caught up on with gold; the
shard loosens the daily number when it wants the field to close up.

Coins are kept by account in one file in the Empire's state directory.
They cannot be traded.

===========================================================================
*/

package empire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// CoinFile is the coins' file in the Empire's state directory.
const CoinFile = "empire-coins.json"

// coinVersion is the version of the file's layout.
const coinVersion = 1

// dayMs is a day of the shard's clock (UTC).
const dayMs = 24 * hourMs

// CoinScrollItem is the testers' scroll that gives Empire coins when it is
// used, and CoinScrollCoins how many. It is sold only by the testers'
// merchant, which a live shard does not have.
const (
	CoinScrollItem  = "ITEM_SR_CLASSIC_EMPIRE_COIN_SCROLL"
	CoinScrollCoins = 100
)

// maxCoins bounds an account's balance.
const maxCoins = 1_000_000

/*
================
Purse

An account's coins: its balance, and how many it earned on the day Day
(days since the epoch, UTC).
================
*/
type Purse struct {
	Balance int   `json:"balance"`
	Day     int64 `json:"day,omitempty"`
	Earned  int   `json:"earned,omitempty"`
	// Stacks are the full stacks counted towards the next coin
	// (Coins.Count).
	Stacks int `json:"stacks,omitempty"`
}

/*
================
coinFile
================
*/
type coinFile struct {
	Version int              `json:"version"`
	Purses  map[string]Purse `json:"purses"`
}

/*
================
Coins

Every account's purse, by a key that names one account of one division.
Each change is written at once.
================
*/
type Coins struct {
	mu    sync.Mutex
	dir   string
	byKey map[string]Purse
}

/*
================
CoinKey

The key of an account's purse.
================
*/
func CoinKey(division, account string) string {
	return division + "\x00" + account
}

/*
================
OpenCoins

Reads the purses of that directory, or starts without any. "" keeps them
in memory only. A file that cannot be read is an error.
================
*/
func OpenCoins(dir string) (*Coins, error) {
	coins := &Coins{dir: dir, byKey: map[string]Purse{}}
	if dir == "" {
		return coins, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("empire: state directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, CoinFile))
	if errors.Is(err, fs.ErrNotExist) {
		return coins, nil
	}
	if err != nil {
		return nil, fmt.Errorf("empire: read %s: %w", CoinFile, err)
	}
	var file coinFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != coinVersion {
		return nil, fmt.Errorf("empire: %s is not a coin file of version %d (%v)", CoinFile, coinVersion, err)
	}
	for key, purse := range file.Purses {
		if purse.Balance < 0 || purse.Balance > maxCoins || purse.Earned < 0 {
			return nil, fmt.Errorf("empire: %s holds an invalid purse", CoinFile)
		}
		coins.byKey[key] = purse
	}
	return coins, nil
}

/*
================
Coins.saveLocked

Rewrites the file atomically (stage, then rename).
================
*/
func (c *Coins) saveLocked() error {
	if c.dir == "" {
		return nil
	}
	raw, err := json.Marshal(coinFile{Version: coinVersion, Purses: c.byKey})
	if err != nil {
		return fmt.Errorf("empire: encode coins: %w", err)
	}
	staged, err := os.CreateTemp(c.dir, ".empire-coins-*")
	if err != nil {
		return fmt.Errorf("empire: stage coins: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("empire: write coins: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: close coins: %w", err)
	}
	if err := os.Rename(name, filepath.Join(c.dir, CoinFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: replace coins: %w", err)
	}
	return nil
}

/*
================
Coins.changeLocked

Writes a purse, and puts the old one back when the file cannot be
written.
================
*/
func (c *Coins) changeLocked(key string, next Purse) error {
	before, had := c.byKey[key]
	c.byKey[key] = next
	if err := c.saveLocked(); err != nil {
		if had {
			c.byKey[key] = before
		} else {
			delete(c.byKey, key)
		}
		return err
	}
	return nil
}

/*
================
Coins.Purse

An account's purse as of nowMs: on a new day nothing is earned yet.
================
*/
func (c *Coins) Purse(key string, nowMs int64) Purse {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.purseLocked(key, nowMs)
}

func (c *Coins) purseLocked(key string, nowMs int64) Purse {
	purse := c.byKey[key]
	if day := nowMs / dayMs; purse.Day != day {
		purse.Day, purse.Earned = day, 0
	}
	return purse
}

/*
================
Coins.Earn

Gives an account one coin for something it did, unless it has earned its
day's number already. Answers the purse and whether a coin was given.
================
*/
func (c *Coins) Earn(key string, perDay int, nowMs int64) (Purse, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	purse := c.purseLocked(key, nowMs)
	if purse.Earned >= perDay || purse.Balance >= maxCoins {
		return purse, false, nil
	}
	purse.Balance++
	purse.Earned++
	if err := c.changeLocked(key, purse); err != nil {
		return c.purseLocked(key, nowMs), false, err
	}
	return purse, true, nil
}

/*
================
Coins.Count

Counts full stacks of trade goods towards an account's coins: every per
of them is a coin, while the day has room. What is left over waits for
the next stacks; on a full day nothing is counted, so a day's surplus
cannot be saved up for the morning. Answers the purse and how many coins
were given.
================
*/
func (c *Coins) Count(key string, stacks, per, perDay int, nowMs int64) (Purse, int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	purse := c.purseLocked(key, nowMs)
	if stacks <= 0 || per <= 0 {
		return purse, 0, nil
	}
	before, given := purse, 0
	purse.Stacks += stacks
	for purse.Stacks >= per && purse.Earned < perDay && purse.Balance < maxCoins {
		purse.Stacks -= per
		purse.Balance++
		purse.Earned++
		given++
	}
	if purse.Earned >= perDay || purse.Balance >= maxCoins {
		purse.Stacks = 0
	}
	if purse == before {
		return purse, 0, nil
	}
	if err := c.changeLocked(key, purse); err != nil {
		return c.purseLocked(key, nowMs), 0, err
	}
	return purse, given, nil
}

/*
================
Coins.Spend

Takes that many coins from an account. False when it has fewer, and then
nothing is taken.
================
*/
func (c *Coins) Spend(key string, coins int, nowMs int64) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	purse := c.purseLocked(key, nowMs)
	if coins < 0 || purse.Balance < coins {
		return false, nil
	}
	if coins == 0 {
		return true, nil
	}
	purse.Balance -= coins
	if err := c.changeLocked(key, purse); err != nil {
		return false, err
	}
	return true, nil
}

/*
================
Coins.Refund

Gives spent coins back: what they were to buy was not entered. It does
not count as earning.
================
*/
func (c *Coins) Refund(key string, coins int, nowMs int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if coins <= 0 {
		return nil
	}
	purse := c.purseLocked(key, nowMs)
	purse.Balance = min(purse.Balance+coins, maxCoins)
	return c.changeLocked(key, purse)
}
