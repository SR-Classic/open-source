/*
===========================================================================

kinds.go - what a goal counts: the kinds, their targets and the systems they need

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS). A goal row names its kind
(column 7), its
target (column 8) and its count (column 9); this file checks the three
together and names the counter the goal reads.

Most kinds read a counter of the character's record. Three read a value
instead and keep none: LEVEL (the level held), PVP_RANK (the PvP rank
held) and CATEGORY (whether every other goal of a category is done).

Several kinds belong to one of the shard's own systems: the PvP rank, the
Battleground lobby, the Tower of Death, the world bosses and the Devil
Suit (the shard's Devil's Spirit rules). While that system is switched off
the kind is inactive: its rows are checked like every
other row, so a wrong one still stops the start, but they are left out of
the table: nothing counts them, the window does not show them, no
CATEGORY waits for them and their titles are listed only to an owner.

===========================================================================
*/

package achievements

import (
	"fmt"
	"strconv"
	"strings"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/worldboss"
)

// Kind names what a goal counts. The words are the table's.
type Kind string

// The kinds.
const (
	KindLevel          Kind = "LEVEL"
	KindMonster        Kind = "MONSTER"
	KindUnique         Kind = "UNIQUE"
	KindAlchemyPlus    Kind = "ALCHEMY_PLUS"
	KindAlchemySuccess Kind = "ALCHEMY_SUCCESS"
	KindAlchemyFail    Kind = "ALCHEMY_FAIL"
	KindStoneSuccess   Kind = "STONE_SUCCESS"
	KindSealItem       Kind = "SEAL_ITEM"
	KindDevilPlus      Kind = "DEVIL_PLUS"
	KindPvpRank        Kind = "PVP_RANK"
	KindPvpKill        Kind = "PVP_KILL"
	KindKillStreak     Kind = "KILL_STREAK"
	KindMatchPlayed    Kind = "MATCH_PLAYED"
	KindMatchWon       Kind = "MATCH_WON"
	KindMatchKill      Kind = "MATCH_KILL"
	KindFlagCapture    Kind = "FLAG_CAPTURE"
	KindTowerFloor     Kind = "TOWER_FLOOR"
	KindBossReward     Kind = "BOSS_REWARD"
	KindCategory       Kind = "CATEGORY"
)

/*
================
System

One of the shard's own systems a kind needs; systemNone is a kind every
shard counts.
================
*/
type System int

// The systems.
const (
	systemNone System = iota
	systemPvpRank
	systemBattleground
	systemTower
	systemWorldBoss
	systemDevilSuit
)

// knownKinds maps every kind a row may name to the system it needs.
var knownKinds = map[Kind]System{
	KindLevel: systemNone, KindMonster: systemNone, KindUnique: systemNone,
	KindAlchemyPlus: systemNone, KindAlchemySuccess: systemNone, KindAlchemyFail: systemNone,
	KindStoneSuccess: systemNone, KindSealItem: systemNone, KindCategory: systemNone,
	KindDevilPlus: systemDevilSuit,
	KindPvpRank:   systemPvpRank, KindPvpKill: systemPvpRank, KindKillStreak: systemPvpRank,
	KindMatchPlayed: systemBattleground, KindMatchWon: systemBattleground, KindMatchKill: systemBattleground,
	KindFlagCapture: systemBattleground,
	KindTowerFloor:  systemTower,
	KindBossReward:  systemWorldBoss,
}

/*
================
Systems

Which of the shard's own systems run (the action runtime reads its own
switches). PvpRanks is the number of ranks the PvP rank's table holds, so
a PVP_RANK goal of a rank it does not have is refused while the rank
runs.
================
*/
type Systems struct {
	PvpRank      bool
	Battleground bool
	Tower        bool
	WorldBoss    bool
	DevilSuit    bool
	PvpRanks     int
}

/*
================
Systems.runs
================
*/
func (s Systems) runs(system System) bool {
	switch system {
	case systemPvpRank:
		return s.PvpRank
	case systemBattleground:
		return s.Battleground
	case systemTower:
		return s.Tower
	case systemWorldBoss:
		return s.WorldBoss
	case systemDevilSuit:
		return s.DevilSuit
	}
	return true
}

// The bounds of the counts that are no counter of deeds.
const (
	// maxPvpRank bounds a PVP_RANK goal: the PvP rank table holds at most
	// as many ranks (pvprank.MaxRanks).
	maxPvpRank = 99
	// maxTowerFloor bounds a TOWER_FLOOR goal: the tower holds at most as
	// many floors (tower.MaxFloors).
	maxTowerFloor = 1000
)

// SealTiers is the number of seals: Star, Moon and Sun.
const SealTiers = 3

// sealTargets are the SEAL_ITEM targets, in the order of the seal tiers
// enterworld.EquipmentSeal answers (SealStar 0, SealMoon 1, SealSun 2).
var sealTargets = [SealTiers]string{"STAR", "MOON", "SUN"}

// The counter keys of the kinds that read one counter whatever their target.
const (
	keyStone      = string(KindStoneSuccess)
	keyDevilPlus  = string(KindDevilPlus)
	keyPvpKill    = string(KindPvpKill)
	keyKillStreak = string(KindKillStreak)
	keyMatchKill  = string(KindMatchKill)
	keyFlags      = string(KindFlagCapture)
	keyTower      = string(KindTowerFloor)
)

/*
================
matchGame

Whether word names a Battleground game whose matches are counted: the
team modes the lobby plays to an end (classicmenu's TDM and its field
games). The native flag war (CTF) and the solo modes keep no match book
and count no match.
================
*/
func matchGame(word string) bool {
	game := classicmenu.Game(word)
	return game == classicmenu.GameTeamDeathmatch || classicmenu.FieldGame(game)
}

/*
================
compileTarget

The target and count of a goal, by its kind, and the counter it reads.
================
*/
func compileTarget(goal *Goal, countCell string, sources Sources) error {
	countMax := int64(maxCount)
	switch goal.Kind {
	case KindLevel:
		countMax = MaxLevel
	case KindAlchemyPlus, KindDevilPlus:
		countMax = MaxPlus
	case KindPvpRank:
		countMax = maxPvpRank
	case KindTowerFloor:
		countMax = maxTowerFloor
	case KindCategory:
		countMax = 1
	}
	count, err := boundedInt(countCell, 1, int(countMax))
	if err != nil {
		return fmt.Errorf("count: %v", err)
	}
	goal.Count = int64(count)
	anyOnly := func() error {
		if goal.Target != anyTarget {
			return fmt.Errorf("a %s goal's target is ANY, not %q", goal.Kind, goal.Target)
		}
		return nil
	}
	switch goal.Kind {
	case KindLevel:
		return anyOnly()
	case KindPvpRank:
		if ranks := sources.Systems.PvpRanks; sources.Systems.PvpRank && ranks > 0 && count > ranks {
			return fmt.Errorf("the PvP rank has %d ranks, no rank %d", ranks, count)
		}
		return anyOnly()
	case KindAlchemyPlus, KindAlchemyFail, KindStoneSuccess, KindDevilPlus, KindPvpKill, KindKillStreak,
		KindMatchKill, KindFlagCapture, KindTowerFloor:
		goal.Key = string(goal.Kind)
		return anyOnly()
	case KindAlchemySuccess:
		plus, err := boundedInt(goal.Target, 1, MaxPlus)
		if err != nil {
			return fmt.Errorf("an ALCHEMY_SUCCESS goal's target is the lowest plus that counts: %v", err)
		}
		goal.Target = strconv.Itoa(plus)
	case KindSealItem:
		if sealTier(goal.Target) < 0 {
			return fmt.Errorf("a SEAL_ITEM goal's target is STAR, MOON or SUN, not %q", goal.Target)
		}
	case KindMatchPlayed, KindMatchWon:
		if goal.Target != anyTarget && !matchGame(goal.Target) {
			return fmt.Errorf("a %s goal's target is ANY or a team mode of the Battleground (%s, %s, %s or %s), not %q", goal.Kind,
				classicmenu.GameTeamDeathmatch, classicmenu.GameConquest, classicmenu.GameTagTeam, classicmenu.GameFlagRun, goal.Target)
		}
	case KindBossReward:
		if worldboss.Kind(goal.Target) != worldboss.Daily && worldboss.Kind(goal.Target) != worldboss.Weekly {
			return fmt.Errorf("a BOSS_REWARD goal's target is %s or %s, not %q", worldboss.Daily, worldboss.Weekly, goal.Target)
		}
	case KindCategory:
		if !knownCategory(goal.Target) {
			return fmt.Errorf("a CATEGORY goal's target is a category, not %q", goal.Target)
		}
		return nil
	case KindMonster:
		if goal.Target != anyTarget && goal.Target != TargetChampion && goal.Target != TargetGiant {
			if err := checkMonster(goal.Target, false, sources); err != nil {
				return err
			}
		}
	case KindUnique:
		if goal.Target != anyTarget {
			if err := checkMonster(goal.Target, true, sources); err != nil {
				return err
			}
		}
	}
	goal.Key = string(goal.Kind) + ":" + goal.Target
	return nil
}

/*
================
sealTier

The seal tier of a SEAL_ITEM target, -1 for any other word.
================
*/
func sealTier(target string) int {
	for tier, word := range sealTargets {
		if target == word {
			return tier
		}
	}
	return -1
}

/*
================
checkMonster

A codename target: a monster the shard knows, a unique for a UNIQUE goal
and no unique for a MONSTER goal (a unique counts for UNIQUE goals only).
An event copy is refused: the unique itself is named, and its copies
count as it.
================
*/
func checkMonster(codename string, wantUnique bool, sources Sources) error {
	for _, suffix := range uniqueCopySuffixes {
		if wantUnique && strings.HasSuffix(codename, suffix) {
			return fmt.Errorf("target %q is an event copy: name the unique itself, its %s copies count as it", codename, suffix)
		}
	}
	if sources.Monster == nil {
		return fmt.Errorf("target %q cannot be checked: the shard runs no monsters", codename)
	}
	known, unique := sources.Monster(codename)
	switch {
	case !known:
		return fmt.Errorf("target %q is no monster the shard knows", codename)
	case wantUnique && !unique:
		return fmt.Errorf("target %q is no unique; count it with a MONSTER goal", codename)
	case !wantUnique && unique:
		return fmt.Errorf("target %q is a unique; count it with a UNIQUE goal", codename)
	}
	return nil
}
