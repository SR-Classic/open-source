/*
===========================================================================

bounty.go - the bounties on thieves

Port-only, not native (SRO_SR_CLASSIC_EMPIRE_BOUNTY). Stolen trade goods
are worth their full price to nobody: the thief who sells them is paid a
share, and with the bounties on, what is missing to the full price is
put on that thief's head. It stays there, growing with every sale, until
a hunter kills him and takes it. A bounty never expires.

The bounties only hold gold that was paid for goods and came back to
nobody, so they create none: at worst the trade loses nothing to a
robbery, and it never gains by one.

They are kept in one file in the Empire's state directory, by the
thief's character.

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
	"sort"
	"strings"
	"sync"
)

// EnvBounty names the setting: "on" puts the unpaid share of stolen goods
// on the selling thief's head. It needs the Empire itself to be on.
const EnvBounty = "SRO_SR_CLASSIC_EMPIRE_BOUNTY"

// BountyFile is the bounties' file in the Empire's state directory.
const BountyFile = "empire-bounties.json"

// bountyVersion is the version of the file's layout.
const bountyVersion = 1

/*
================
BountyEnabledFromEnv

"" and "off" keep the game without bounties (false); "on" runs them.
================
*/
func BountyEnabledFromEnv() (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvBounty))) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvBounty, os.Getenv(EnvBounty))
}

/*
================
Bounty

The gold on one thief's head. Name is the character's name, for a list.
================
*/
type Bounty struct {
	Name string `json:"name"`
	Gold int64  `json:"gold"`
}

/*
================
bountyFile
================
*/
type bountyFile struct {
	Version  int               `json:"version"`
	Bounties map[string]Bounty `json:"bounties"`
}

/*
================
Bounties

Every bounty of the shard, by a key that names one character of one
division. Each change is written at once: a bounty is somebody's gold.
================
*/
type Bounties struct {
	mu    sync.Mutex
	dir   string
	byKey map[string]Bounty
}

/*
================
BountyKey

The key of a character's bounty.
================
*/
func BountyKey(division string, characterID int64) string {
	return fmt.Sprintf("%s:%d", division, characterID)
}

/*
================
OpenBounties

Reads the bounties of that directory, or starts without any. "" keeps
them in memory only. A file that cannot be read is an error: the shard
must not start as if nobody had a price on his head.
================
*/
func OpenBounties(dir string) (*Bounties, error) {
	bounties := &Bounties{dir: dir, byKey: map[string]Bounty{}}
	if dir == "" {
		return bounties, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("empire: state directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, BountyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return bounties, nil
	}
	if err != nil {
		return nil, fmt.Errorf("empire: read %s: %w", BountyFile, err)
	}
	var file bountyFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != bountyVersion {
		return nil, fmt.Errorf("empire: %s is not a bounty file of version %d (%v)", BountyFile, bountyVersion, err)
	}
	for key, bounty := range file.Bounties {
		if bounty.Gold < 0 || bounty.Gold > maxGold {
			return nil, fmt.Errorf("empire: %s holds an invalid bounty for %q", BountyFile, key)
		}
		if bounty.Gold > 0 {
			bounties.byKey[key] = bounty
		}
	}
	return bounties, nil
}

/*
================
Bounties.saveLocked

Rewrites the file atomically (stage, then rename).
================
*/
func (b *Bounties) saveLocked() error {
	if b.dir == "" {
		return nil
	}
	raw, err := json.Marshal(bountyFile{Version: bountyVersion, Bounties: b.byKey})
	if err != nil {
		return fmt.Errorf("empire: encode bounties: %w", err)
	}
	staged, err := os.CreateTemp(b.dir, ".empire-bounties-*")
	if err != nil {
		return fmt.Errorf("empire: stage bounties: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("empire: write bounties: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: close bounties: %w", err)
	}
	if err := os.Rename(name, filepath.Join(b.dir, BountyFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("empire: replace bounties: %w", err)
	}
	return nil
}

/*
================
Bounties.Add

Puts gold on a character's head and answers what is on it now. A bounty
is capped far below what gold can hold; what would pass the cap is not
added.
================
*/
func (b *Bounties) Add(key, name string, gold int64) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	before := b.byKey[key]
	if gold <= 0 {
		return before.Gold, nil
	}
	after := Bounty{Name: name, Gold: min(before.Gold+gold, maxGold)}
	b.byKey[key] = after
	if err := b.saveLocked(); err != nil {
		b.byKey[key] = before
		if before.Gold == 0 {
			delete(b.byKey, key)
		}
		return before.Gold, err
	}
	return after.Gold, nil
}

/*
================
Bounties.Take

Takes the whole bounty off a character's head and answers it: the caller
pays it out, or puts it back with Add when it cannot. Nothing is answered
when the file cannot be written, so a bounty is never paid and kept.
================
*/
func (b *Bounties) Take(key string) (Bounty, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	taken, wanted := b.byKey[key]
	if !wanted {
		return Bounty{}, nil
	}
	delete(b.byKey, key)
	if err := b.saveLocked(); err != nil {
		b.byKey[key] = taken
		return Bounty{}, err
	}
	return taken, nil
}

/*
================
Bounties.Of

What is on a character's head.
================
*/
func (b *Bounties) Of(key string) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.byKey[key].Gold
}

/*
================
Bounties.Top

The highest bounties of a division, the highest first, at most that many.
================
*/
func (b *Bounties) Top(division string, most int) []Bounty {
	b.mu.Lock()
	defer b.mu.Unlock()
	var list []Bounty
	for key, bounty := range b.byKey {
		if strings.HasPrefix(key, division+":") {
			list = append(list, bounty)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Gold != list[j].Gold {
			return list[i].Gold > list[j].Gold
		}
		return list[i].Name < list[j].Name
	})
	if len(list) > most {
		list = list[:most]
	}
	return list
}
