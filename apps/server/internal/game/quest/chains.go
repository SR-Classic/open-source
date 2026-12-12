/*
===========================================================================

chains.go - shared quest prerequisite admission and graph validation

Completed predecessors and currently active companions are distinct native
conditions. NPC offers, map markers and acceptance use the same predicate.

===========================================================================
*/
package quest

import (
	"fmt"
	"slices"
	"strings"

	"opensro.online/server/internal/game/enterworld"
)

/*
================
prerequisitesMet

An active requirement cannot be satisfied by an already completed quest.
Every required quest must be completed, as many times as its count asks;
every required ended quest must be ended and never completed; of the
any-of list, one.
================
*/
func prerequisitesMet(c *enterworld.Character, def *Definition) bool {
	if def.AcceptanceUnavailable != "" {
		return false
	}
	for i, id := range def.RequiredQuestIDs {
		need := uint32(1)
		if i < len(def.RequiredQuestCompletions) {
			need = def.RequiredQuestCompletions[i]
		}
		if !questCompleted(c, id) || completionCount(c, id) < need {
			return false
		}
	}
	for _, id := range def.RequiredActiveQuestIDs {
		if activeQuestIndex(c, id) < 0 {
			return false
		}
	}
	for _, id := range def.RequiredEndedQuestIDs {
		if !questEnded(c, id) || completionCount(c, id) > 0 {
			return false
		}
	}
	if !heldItemsMet(c, def) || !jobConditionMet(c, def.JobCondition) {
		return false
	}
	return len(def.RequiredAnyQuestIDs) == 0 || slices.ContainsFunc(def.RequiredAnyQuestIDs, func(id uint32) bool {
		return questCompleted(c, id)
	})
}

/*
================
heldItemsMet

The server's prerequisite check under flag 4: every RequiredHeldItems
codename held at least once (an item count above zero), and one of
RequiredAnyHeldItems when listed. The count's location argument (2) is
taken to mean the bag: inference, as every item these lists name is a
quest item that only the bag holds.
================
*/
func heldItemsMet(c *enterworld.Character, def *Definition) bool {
	for _, code := range def.RequiredHeldItems {
		if captureItemCount(c, code) == 0 {
			return false
		}
	}
	return len(def.RequiredAnyHeldItems) == 0 || slices.ContainsFunc(def.RequiredAnyHeldItems, func(code string) bool {
		return captureItemCount(c, code) > 0
	})
}

/*
================
JobCondition

The prerequisite check under flag 0x1000: byte +0x21 set requires the job state
(the server's player job state, the worn suit's job, zero outside job mode)
to equal +0x20; clear, to differ from it. The trade quests require a
dressed trader (1, set); Rahid 3 and 4 refuse a dressed thief (2, clear).
================
*/
type JobCondition struct {
	Job      uint8
	Required bool
}

/*
================
jobConditionMet
================
*/
func jobConditionMet(c *enterworld.Character, condition *JobCondition) bool {
	if condition == nil {
		return true
	}
	return (enterworld.DressedJob(c) == condition.Job) == condition.Required
}

// earlyOfferLevels is how far below its questdata level a quest opens whose
// class's own minimum is not known. Inference: the client's quest guide
// lists a quest from ten levels below it, and the minimums that are
// known sit ten below in most classes (QNO_EU_EASTEU_4 2 and 12,
// QNO_WC_POTION_4 22 and 32, QNO_RM_FLYSHIP1_2 72 and 82).
const earlyOfferLevels = 10

/*
================
admissionLevel

The lowest level that may take def: its MinLevel when the class sets one,
else earlyOfferLevels below the questdata level, which is where its NPC
starts to show the red scroll (offerMarkerState). The quests the guide
shows only at their level (QSP and the special trades) open there,
and so does a quest above the shard's progressive cap (HoldAboveCap).
================
*/
func admissionLevel(def *Definition) int64 {
	level := int64(def.Level)
	if def.MinLevel > 0 {
		return int64(def.MinLevel)
	}
	if def.heldAtLevel || strings.HasPrefix(def.Codename, "QSP") || strings.HasPrefix(def.Codename, "QNO_TRADE_") {
		return level
	}
	return max(min(level, 1), level-earlyOfferLevels)
}

/*
================
HoldAboveCap

Port-only (SRO_PROGRESSIVE_CAP): a quest above the shard's cap is not
offered early, for its monsters and places are closed until the cap
rises. Zero is no cap. Called once at startup, before any session reads a
definition.
================
*/
func (d *Definitions) HoldAboveCap(level int64) {
	for _, def := range d.All() {
		def.heldAtLevel = level > 0 && int64(def.Level) > level
	}
}

/*
================
validateQuestChains

Check both dependency families at load time, never recursively on NPC clicks.
================
*/
func validateQuestChains(defs *Definitions) error {
	visited := map[uint32]uint8{}
	var visit func(*Definition) error
	visit = func(def *Definition) error {
		if visited[def.RefID] == 1 {
			return fmt.Errorf("cyclic quest dependency at %s", def.Codename)
		}
		if visited[def.RefID] == 2 {
			return nil
		}
		visited[def.RefID] = 1
		parents := append([]uint32(nil), def.RequiredQuestIDs...)
		parents = append(parents, def.RequiredActiveQuestIDs...)
		parents = append(parents, def.RequiredAnyQuestIDs...)
		for _, id := range parents {
			parent, ok := defs.ByRefID(id)
			if !ok {
				if defs.externalPrerequisites[id] {
					continue
				}
				return fmt.Errorf("missing predecessor %d", id)
			}
			if err := visit(parent); err != nil {
				return err
			}
		}
		visited[def.RefID] = 2
		return nil
	}
	for _, def := range defs.All() {
		if err := visit(def); err != nil {
			return err
		}
	}
	return nil
}
