/*
===========================================================================

skillbalance.go - the shard's skill balance, written into the skill rows

Port-only, not native (SRO_SR_CLASSIC_SKILL_BALANCE; game/skillbalance
owns the table and says what it adds). This file is the one place where
the table meets a skilldata row: while the loader reads a row, the words
the table adds are written behind the row's own parameters, before any
decoder sees the row. Combat, the passive projection and the catalogue
therefore read a balanced row exactly as they read an original one.

The same words are published to the client at world entry
(SkillBalanceView), so its tooltip shows what the server applies.

Off, the loader holds no table: no row is amended and the shard's own
player skills (skillbalance.OwnSkill) are left out of the table.

===========================================================================
*/

package enterworld

import (
	"fmt"
	"sort"
	"strconv"

	"opensro.online/server/internal/game/skillbalance"
)

// skilldataTailWords is the length of a row's parameter tail (columns 69
// to 117).
const skilldataTailWords = 49

// tagSsou ends a row's parameter stream.
const tagSsou = 0x73736f75

/*
================
SkillBalanceRow

One amended skill as the client is told: the words written into the
parameter tail and the tail index they start at.
================
*/
type SkillBalanceRow struct {
	ID    uint32   `json:"id"`
	At    int      `json:"at"`
	Words []uint32 `json:"words"`
}

/*
================
SkillBalanceView

What world entry publishes while the setting is on. Present with no rows
still tells the client the shard's own skills are in the game.
================
*/
type SkillBalanceView struct {
	Rows []SkillBalanceRow `json:"rows"`
}

/*
================
SkillBalancePublisher

A skill source that amends rows says which (TextdataSkills).
================
*/
type SkillBalancePublisher interface {
	SkillBalance() *SkillBalanceView
}

/*
================
amendSkillFields

A copy of fields with words written behind the row's last parameter, and
the tail index they start at. The stream is walked block by block, as the
readers walk it, so an argument that happens to be zero is never taken
for free room. A row that already names one of the added parameters is
refused: the game's readers refuse a duplicate, and the skill would stop
working.
================
*/
func amendSkillFields(fields []string, words []uint32) ([]string, int, error) {
	end := skilldataColEncodedTail
	for index := skilldataColEncodedTail; index < len(fields); {
		value, ok := textdataDword(fields[index])
		if !ok {
			return nil, 0, fmt.Errorf("parameter cell %d is not a number", index)
		}
		if value == tagSsou {
			return nil, 0, fmt.Errorf("the row ends its parameters with ssou")
		}
		if value == 0 {
			index++
			continue
		}
		for at := 0; at < len(words); at += 1 + spawnParamArity(words[at]) {
			if words[at] == value {
				return nil, 0, fmt.Errorf("the row already carries parameter 0x%x", value)
			}
		}
		index += 1 + spawnParamArity(value)
		end = index
	}
	at := end - skilldataColEncodedTail
	if at+len(words) > skilldataTailWords {
		return nil, 0, fmt.Errorf("no room for %d more parameter words", len(words))
	}
	amended := make([]string, max(len(fields), skilldataColEncodedTail+skilldataTailWords))
	copy(amended, fields)
	for index := len(fields); index < len(amended); index++ {
		amended[index] = "0"
	}
	for offset, word := range words {
		amended[end+offset] = strconv.FormatUint(uint64(word), 10)
	}
	return amended, at, nil
}

/*
================
balanceFields

The loader's hook for one row: the fields to parse, and whether the row is
in the game at all. It records what it wrote for SkillBalance and which of
the table's skills it met.
================
*/
func (t *TextdataSkills) balanceFields(id uint32, fields []string) ([]string, bool) {
	if t.balance == nil {
		return fields, !skillbalance.OwnSkill(id)
	}
	codename := fields[skilldataColCodename]
	words := t.balance.Words(codename)
	if len(words) == 0 {
		return fields, true
	}
	amended, at, err := amendSkillFields(fields, words)
	if err != nil {
		if t.balanceErr == nil {
			t.balanceErr = fmt.Errorf("skillbalance: %s cannot amend %s: %w", skillbalance.TableFile, codename, err)
		}
		return fields, true
	}
	t.balanceMet[skillbalance.Stem(codename)] = true
	t.balanceRows = append(t.balanceRows, SkillBalanceRow{ID: id, At: at, Words: words})
	return amended, true
}

/*
================
finishBalance

After every shard: a skill the table names and no row carries is a typing
mistake, and fails the load rather than silently balancing nothing.
================
*/
func (t *TextdataSkills) finishBalance() error {
	if t.balanceErr != nil {
		return t.balanceErr
	}
	if t.balance == nil {
		return nil
	}
	for _, skill := range t.balance.Skills() {
		if !t.balanceMet[skill] {
			return fmt.Errorf("skillbalance: %s names %s, which no skill row carries", skillbalance.TableFile, skill)
		}
	}
	sort.Slice(t.balanceRows, func(i, j int) bool { return t.balanceRows[i].ID < t.balanceRows[j].ID })
	return nil
}

/*
================
SkillBalance

SkillBalance implements SkillBalancePublisher: nil while the setting is
off.
================
*/
func (t *TextdataSkills) SkillBalance() *SkillBalanceView {
	t.once.Do(t.load)
	if t.balance == nil || t.loadErr != nil {
		return nil
	}
	return &SkillBalanceView{Rows: t.balanceRows}
}

/*
================
publishedSkillBalance
================
*/
func publishedSkillBalance(deps *Deps) *SkillBalanceView {
	if publisher, ok := deps.SkillData().(SkillBalancePublisher); ok {
		return publisher.SkillBalance()
	}
	return nil
}
