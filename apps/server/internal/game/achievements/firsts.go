/*
===========================================================================

firsts.go - the Server Firsts: who was the first to finish a goal, kept in their own file

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS).
A goal with a Server First (achievementdata.txt, column "first") gives
the first character on the server to finish it a title that exists only
once. For a BOSS_REWARD goal the party of the killing blow wins together:
every member the same kill credited (Claim.Party names that kill).

A claim is the server's, not a character's: it is kept in a file of its
own in the shard's authority directory, beside the tower's records and
the world bosses' claims, and not in the character record (a character
store row cannot say "nobody else"; the file is one owner that can).
The file is written whole and atomically before a claim is announced or
its title granted, so a claim that is told always survives a restart,
and a goal once claimed is never claimed again. A claim that cannot be
written does not stand: the goal stays open and the next finisher may
claim it. The title itself rides the holder's own record; a holder whose
title was not granted (the shard stopped in between) gets it at his
next login (action/achievements_firsts.go).

Without a directory the claims live in memory only (tests).

===========================================================================
*/

package achievements

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// FirstsFile is the file in the achievements' state directory.
const FirstsFile = "achievements-firsts.json"

// firstsVersion is the shape of the file.
const firstsVersion = 1

/*
================
Holder

One character a claim names: the key the action runtime knows him by
(his division and id, so a rename keeps the claim) and his name when he
won it.
================
*/
type Holder struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

/*
================
Claim

One Server First: the goal, its title (kept with the claim, so a holder
gets it back at a login whatever becomes of the goal's row), the kill a
party claim was won by ("" for a claim of one), who won it and when (Unix
ms).
================
*/
type Claim struct {
	Goal  uint32   `json:"goal"`
	Title uint32   `json:"title"`
	Party string   `json:"party,omitempty"`
	By    []Holder `json:"by"`
	At    int64    `json:"at"`
}

// firstsFile is the persisted shape: the claims in goal order.
type firstsFile struct {
	Version int     `json:"version"`
	Claims  []Claim `json:"claims"`
}

/*
================
Firsts

The owner of the file. Safe for concurrent use; a nil *Firsts holds no
claim and takes none.
================
*/
type Firsts struct {
	dir string

	mu     sync.Mutex
	claims map[uint32]Claim
}

/*
================
OpenFirsts

The claims of dir, read from its file when there is one. An empty dir
keeps them in memory only. A file that cannot be read is an error: the
shard must not start over claims it would then hand out a second time.
================
*/
func OpenFirsts(dir string) (*Firsts, error) {
	firsts := &Firsts{dir: dir, claims: map[uint32]Claim{}}
	if dir == "" {
		return firsts, nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("achievements: firsts directory: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FirstsFile))
	if errors.Is(err, os.ErrNotExist) {
		return firsts, nil
	}
	if err != nil {
		return nil, fmt.Errorf("achievements: read %s: %w", FirstsFile, err)
	}
	var file firstsFile
	if err := json.Unmarshal(raw, &file); err != nil || file.Version != firstsVersion {
		return nil, fmt.Errorf("achievements: %s is not a firsts file of version %d (%v)", FirstsFile, firstsVersion, err)
	}
	for _, claim := range file.Claims {
		if claim.Goal == 0 || len(claim.By) == 0 {
			return nil, fmt.Errorf("achievements: %s holds a claim without a goal or a holder", FirstsFile)
		}
		if _, twice := firsts.claims[claim.Goal]; twice {
			return nil, fmt.Errorf("achievements: %s claims goal %d twice", FirstsFile, claim.Goal)
		}
		firsts.claims[claim.Goal] = claim
	}
	return firsts, nil
}

/*
================
Firsts.Claim

Takes the Server First of claim.Goal for claim.By. False when the goal is
claimed already, or when the file could not be written (the error): then
the claim does not stand either, so it is never told and never lost.
================
*/
func (f *Firsts) Claim(claim Claim) (bool, error) {
	if f == nil || claim.Goal == 0 || len(claim.By) == 0 {
		return false, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, taken := f.claims[claim.Goal]; taken {
		return false, nil
	}
	claim.By = slices.Clone(claim.By)
	f.claims[claim.Goal] = claim
	if err := f.saveLocked(); err != nil {
		delete(f.claims, claim.Goal)
		return false, err
	}
	return true, nil
}

/*
================
Firsts.Of

The claim of goal, false while nobody won it.
================
*/
func (f *Firsts) Of(goal uint32) (Claim, bool) {
	if f == nil {
		return Claim{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	claim, taken := f.claims[goal]
	if taken {
		claim.By = slices.Clone(claim.By)
	}
	return claim, taken
}

/*
================
Firsts.HeldBy

The claims that name key, in goal order.
================
*/
func (f *Firsts) HeldBy(key string) []Claim {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var held []Claim
	for _, claim := range f.claims {
		for _, holder := range claim.By {
			if holder.Key == key {
				claim.By = slices.Clone(claim.By)
				held = append(held, claim)
				break
			}
		}
	}
	slices.SortFunc(held, func(a, b Claim) int { return cmp.Compare(a.Goal, b.Goal) })
	return held
}

/*
================
Firsts.saveLocked

Rewrites the file atomically (stage, then rename), the claims in goal
order so one state is always the same bytes.
================
*/
func (f *Firsts) saveLocked() error {
	if f.dir == "" {
		return nil
	}
	file := firstsFile{Version: firstsVersion, Claims: make([]Claim, 0, len(f.claims))}
	for _, claim := range f.claims {
		file.Claims = append(file.Claims, claim)
	}
	slices.SortFunc(file.Claims, func(a, b Claim) int { return cmp.Compare(a.Goal, b.Goal) })
	raw, err := json.Marshal(file)
	if err != nil {
		return fmt.Errorf("achievements: encode firsts: %w", err)
	}
	staged, err := os.CreateTemp(f.dir, ".achievements-firsts-*")
	if err != nil {
		return fmt.Errorf("achievements: stage firsts: %w", err)
	}
	name := staged.Name()
	if _, err := staged.Write(raw); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("achievements: write firsts: %w", err)
	}
	if err := staged.Sync(); err != nil {
		staged.Close()
		os.Remove(name)
		return fmt.Errorf("achievements: sync firsts: %w", err)
	}
	if err := staged.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("achievements: close firsts: %w", err)
	}
	if err := os.Rename(name, filepath.Join(f.dir, FirstsFile)); err != nil {
		os.Remove(name)
		return fmt.Errorf("achievements: commit firsts: %w", err)
	}
	return nil
}
