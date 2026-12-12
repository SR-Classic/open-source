/*
===========================================================================

rules.go - SR:Classic's own numbers for the Devil's Spirit

Port-only, not native. With SRO_SR_CLASSIC_DEVIL_SPIRIT
on, devilspiritdata.txt says what a Spirit gives at each plus, how far it
can be reinforced and how long it stays awake; off, the rules this package
was ported with stand (ability.go, extension.go, the item's own Param1).
The switch only changes the numbers: the Spirit itself is SRO_NASRUN's.

A failed jewel drops the Spirit to fail_plus; one at or below it keeps its
plus. The table has two row kinds, told apart by their second cell:

	1  SETTING  name  value
	1  LEVEL    plus  hp%  mp%  str  int  block  skill  ignore  chance

skill is the colour's skill step (1 Eccentric Demon, 2 Devil's Confusion,
3 Destroy the Devil), ignore the Monster Defence Ignore level (0 none) and
chance the percent of a jewel raising this plus by one. The levels run
from +0 without a gap; the last one is the highest plus, its chance 0.
What the skills do stands in skilldata, not here. A value outside its
range stops the start and names the row.

===========================================================================
*/
package nasrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// RulesEnv names the setting: "on" reads the table.
	RulesEnv = "SRO_SR_CLASSIC_DEVIL_SPIRIT"
	// RulesFile is the table in the text data directory.
	RulesFile = "devilspiritdata.txt"

	settingKind     = "SETTING"
	settingColumns  = 4
	failPlusSetting = "fail_plus"
	levelKind       = "LEVEL"
	levelColumns    = 11

	maxSettingDays = 365
	maxBonus       = 100
	maxSkillStep   = 3
	maxIgnoreStep  = 2
)

/*
================
Level

What a Spirit gives at one plus. Chance is the percent of a jewel raising
it to the next.
================
*/
type Level struct {
	HPPercent, MPPercent uint32
	Strength, Intellect  uint32
	Block                uint32
	SkillStep            int
	IgnoreStep           int
	Chance               int
}

/*
================
Rules

The table. AwakeSeconds is what waking a Spirit gives, ExtendSeconds what
one extension gear adds and CeilingSeconds the most a clock may run ahead.
FailPlus is the plus a failed jewel drops a higher Spirit to.
A nil *Rules is the ported rule, so callers need not ask which applies.
================
*/
type Rules struct {
	AwakeSeconds, ExtendSeconds, CeilingSeconds int64
	FailPlus                                    uint8
	Levels                                      []Level
}

/*
================
RulesFromEnv

The rules the environment asks for: nil while the setting is off, and then
the directory is not read. read decodes one text table.
================
*/
func RulesFromEnv(dir string, read func(path string) [][]string) (*Rules, error) {
	switch value := strings.ToLower(strings.TrimSpace(os.Getenv(RulesEnv))); value {
	case "", "0", "off", "false":
		return nil, nil
	case "1", "on", "true":
	default:
		return nil, fmt.Errorf("%s=%q is not on or off", RulesEnv, value)
	}
	path := filepath.Join(dir, RulesFile)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("nasrun: %s is on but %s is missing", RulesEnv, RulesFile)
		}
		return nil, fmt.Errorf("nasrun: %s: %w", RulesFile, err)
	}
	return CompileRules(read(path))
}

/*
================
CompileRules

The rules from the table's decoded rows. Rows whose service cell is not 1
are comments or switched off.
================
*/
func CompileRules(rows [][]string) (*Rules, error) {
	rules := &Rules{}
	days := map[string]*int64{
		"awake_days":   &rules.AwakeSeconds,
		"extend_days":  &rules.ExtendSeconds,
		"ceiling_days": &rules.CeilingSeconds,
	}
	failPlus := -1
	for _, cells := range rows {
		if len(cells) < settingColumns || strings.TrimSpace(cells[0]) != "1" {
			continue
		}
		switch kind := strings.TrimSpace(cells[1]); kind {
		case settingKind:
			name := strings.TrimSpace(cells[2])
			if name == failPlusSetting && failPlus < 0 {
				value, err := ruleNumber(cells[3], 0, MaxAbilityPlus)
				if err != nil {
					return nil, fmt.Errorf("nasrun: %s: setting %q: %w", RulesFile, name, err)
				}
				failPlus, rules.FailPlus = value, uint8(value)
				continue
			}
			target := days[name]
			if target == nil || *target != 0 {
				return nil, fmt.Errorf("nasrun: %s: setting %q is unknown or stands twice", RulesFile, name)
			}
			value, err := ruleNumber(cells[3], 1, maxSettingDays)
			if err != nil {
				return nil, fmt.Errorf("nasrun: %s: setting %q: %w", RulesFile, name, err)
			}
			*target = int64(value) * secondsPerDay
		case levelKind:
			level, err := compileLevel(cells, len(rules.Levels))
			if err != nil {
				return nil, fmt.Errorf("nasrun: %s: level row %d: %w", RulesFile, len(rules.Levels), err)
			}
			rules.Levels = append(rules.Levels, level)
		default:
			return nil, fmt.Errorf("nasrun: %s: unknown row kind %q", RulesFile, kind)
		}
	}
	for name, target := range days {
		if *target == 0 {
			return nil, fmt.Errorf("nasrun: %s: setting %q is missing", RulesFile, name)
		}
	}
	if failPlus < 0 {
		return nil, fmt.Errorf("nasrun: %s: setting %q is missing", RulesFile, failPlusSetting)
	}
	if rules.CeilingSeconds < rules.AwakeSeconds {
		return nil, fmt.Errorf("nasrun: %s: ceiling_days is below awake_days", RulesFile)
	}
	if len(rules.Levels) == 0 {
		return nil, fmt.Errorf("nasrun: %s has no level", RulesFile)
	}
	if rules.Levels[len(rules.Levels)-1].Chance != 0 {
		return nil, fmt.Errorf("nasrun: %s: the highest plus must have chance 0", RulesFile)
	}
	return rules, nil
}

/*
================
compileLevel

One LEVEL row; plus is the one it must name.
================
*/
func compileLevel(cells []string, plus int) (Level, error) {
	if len(cells) < levelColumns {
		return Level{}, fmt.Errorf("%d cells, want %d", len(cells), levelColumns)
	}
	limits := [...]struct{ min, max int }{
		{plus, min(plus, MaxAbilityPlus)},
		{0, maxBonus}, {0, maxBonus}, {0, maxBonus}, {0, maxBonus}, {0, maxBonus},
		{1, maxSkillStep}, {0, maxIgnoreStep}, {0, 100},
	}
	var n [len(limits)]int
	for i, limit := range limits {
		value, err := ruleNumber(cells[2+i], limit.min, limit.max)
		if err != nil {
			return Level{}, fmt.Errorf("column %d: %w", 2+i, err)
		}
		n[i] = value
	}
	return Level{HPPercent: uint32(n[1]), MPPercent: uint32(n[2]), Strength: uint32(n[3]), Intellect: uint32(n[4]),
		Block: uint32(n[5]), SkillStep: n[6], IgnoreStep: n[7], Chance: n[8]}, nil
}

/*
================
ruleNumber
================
*/
func ruleNumber(cell string, low, high int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(cell))
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("%q is not a number from %d to %d", strings.TrimSpace(cell), low, high)
	}
	return value, nil
}

/*
================
Rules.Ability

SpiritAbility under the table: every colour gives the same numbers and
lends its own skills. A plus above the table's last one gives what the
last one gives, so a lowered maximum never strips a Spirit bare.
================
*/
func (r *Rules) Ability(codename string, plus int64) (Ability, bool) {
	ability, ok := SpiritAbility(codename, plus)
	if r == nil || !ok {
		return ability, ok
	}
	level := r.Levels[min(int(plus), len(r.Levels)-1)]
	colour := skillColour(codename)
	step := [...]string{"ECCENTRICDEMON", "THEDEVILCONFUSION", "DESTROYTHEDEVIL"}[level.SkillStep-1]
	skills := []string{skillCodenamePrefix + step + colour + "_01"}
	if level.IgnoreStep > 0 {
		skills = append(skills, fmt.Sprintf("%sMOBDEFENCEIGNORE_%02d", skillCodenamePrefix, level.IgnoreStep))
	}
	return Ability{Skills: skills, HPPercent: level.HPPercent, MPPercent: level.MPPercent, Block: level.Block,
		Strength: level.Strength, Intellect: level.Intellect}, true
}

/*
================
skillColour

The skill codename's colour part for a Spirit: the red and the Unique
Spirit lend the skills without one.
================
*/
func skillColour(codename string) string {
	for _, colour := range []string{"_YELLOW", "_BLUE"} {
		if strings.HasSuffix(codename, colour) {
			return colour
		}
	}
	return ""
}

/*
================
Rules.Chance

The percent of a jewel raising a Spirit from plus, and false at or past
the table's highest.
================
*/
func (r *Rules) Chance(plus uint8) (int, bool) {
	if int(plus) >= len(r.Levels)-1 {
		return 0, false
	}
	return r.Levels[plus].Chance, true
}

/*
================
Rules.Bonuses

What each plus gives, for the client's tooltip: HP and MP percent, STR,
INT and block. Nil without the table; the client then shows the ported
rule's numbers.
================
*/
func (r *Rules) Bonuses() [][5]uint32 {
	if r == nil {
		return nil
	}
	out := make([][5]uint32, len(r.Levels))
	for plus, level := range r.Levels {
		out[plus] = [5]uint32{level.HPPercent, level.MPPercent, level.Strength, level.Intellect, level.Block}
	}
	return out
}

/*
================
Rules.AwakePeriod

The seconds waking a Spirit gives; period is its item row's own.
================
*/
func (r *Rules) AwakePeriod(period int64) int64 {
	if r == nil {
		return period
	}
	return r.AwakeSeconds
}

/*
================
Rules.ExtendWithin

ExtendWithin with the table's span and ceiling.
================
*/
func (r *Rules) ExtendWithin(data uint32, nowUnix int64) (next uint32, ok bool) {
	if r == nil {
		return ExtendWithin(data, nowUnix)
	}
	return extendWithin(data, nowUnix, r.ExtendSeconds, r.CeilingSeconds)
}
