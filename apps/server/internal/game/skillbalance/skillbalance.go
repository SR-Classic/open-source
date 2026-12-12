/*
===========================================================================

skillbalance.go - the shard's own skill balance: effects added to skills

Port-only, not native. The original game gives each
skill the effects its skilldata row names. A shard that sets
SRO_SR_CLASSIC_SKILL_BALANCE=on adds effects of its own from one table in
the text data directory:

	skillbalancedata.txt   one row per added effect: the skill, the effect,
	                       its chance, level, time and values

The original skill tables are never changed: the rows of this table are
turned into the same parameter words a skilldata row carries, and the
skill loader (enterworld/skillbalance.go) writes them behind a row's own
parameters while it reads the table. From there on a balanced skill is an
ordinary row to every reader: combat rolls the effect, and the client is
sent the same words for its tooltip. Off, nothing of this package is read
and the skills are the original ones.

The setting also brings the shard's own player skills into the game (the
id block OwnSkillFirst..OwnSkillLast of the own skilldata shard): off, the
loader leaves those rows out, so nobody sees or learns them.

This file owns the table and its vocabulary. It knows nothing of skill
rows.

===========================================================================
*/

package skillbalance

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Env names the setting: "on" applies the table.
const Env = "SRO_SR_CLASSIC_SKILL_BALANCE"

// TableFile is the table in the text data directory.
const TableFile = "skillbalancedata.txt"

// The shard's own player skills: the ids the setting brings into the game.
const (
	OwnSkillFirst = 8001000
	OwnSkillLast  = 8001999
)

// The cells of a row, as the table's banner names them.
const (
	colService = iota
	colSkill
	colEffect
	colChance
	colLevel
	colSeconds
	colValue
	colValue2
	columns
)

// The parameter tags of the effects, as skilldata writes them.
const (
	tagBleed     = 0x626c     // bl   {ms, chance, level, damage, defence cut}
	tagDivision  = 0x63736974 // csit {ms, chance, level, value}
	tagImpotent  = 0x63737372 // cssr {ms, chance, level, value}
	tagDull      = 0x736c     // sl   {ms, chance, level}
	tagStun      = 0x7374     // st   {ms, chance, level}
	tagKnockback = 0x6b62     // kb   {chance, distance}
	tagCritical  = 0x6372     // cr   {flat, percent}
	tagRange     = 0x7275     // ru   {tenths of a metre}
	tagDamage    = 0x647275   // dru  {physical percent, magical percent}
)

// The bounds of the cells.
const (
	maxChance  = 100
	maxLevel   = 20
	maxSeconds = 3600
	maxValue   = 100000
	maxMetres  = 100
	// MaxWords bounds the words one skill may be given: a row's parameter
	// tail holds 49.
	MaxWords = 32
)

/*
================
Table

The added effects by skill. A skill is named by its codename without the
level suffix (SKILL_CH_SWORD_SMASH_C names SKILL_CH_SWORD_SMASH_C_01 to
_09), so one row covers every level of the skill.
================
*/
type Table struct {
	words map[string][]uint32
	tags  map[string][]uint32
	order []string
}

/*
================
EnabledFromEnv

Whether the setting applies the table. Unset and "off" are the original
game; anything else but "on" is an error, so a typo never ships the other
rule silently.
================
*/
func EnabledFromEnv() (bool, error) {
	switch value := strings.ToLower(strings.TrimSpace(os.Getenv(Env))); value {
	case "", "0", "off", "false":
		return false, nil
	case "1", "on", "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s=%q is not on or off", Env, value)
	}
}

/*
================
FromEnv

The table the environment asks for: nil while the setting is off, and then
the directory is not read. read decodes one text table.
================
*/
func FromEnv(dir string, read func(path string) [][]string) (*Table, error) {
	on, err := EnabledFromEnv()
	if err != nil || !on {
		return nil, err
	}
	return Load(dir, read)
}

/*
================
Load
================
*/
func Load(dir string, read func(path string) [][]string) (*Table, error) {
	path := filepath.Join(dir, TableFile)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("skillbalance: %s is on but %s is missing", Env, TableFile)
		}
		return nil, fmt.Errorf("skillbalance: %s: %w", TableFile, err)
	}
	return Compile(read(path))
}

/*
================
Compile

The table from decoded rows. A skill may carry each effect once: the
game's own readers refuse a row that names a parameter twice.
================
*/
func Compile(rows [][]string) (*Table, error) {
	table := &Table{words: map[string][]uint32{}, tags: map[string][]uint32{}}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[colService]) != "1" {
			continue
		}
		if len(cols) < columns {
			return nil, fmt.Errorf("skillbalance: %s row %q has %d cells, needs %d", TableFile, strings.Join(cols, " "), len(cols), columns)
		}
		skill := strings.TrimSpace(cols[colSkill])
		if skill == "" {
			return nil, fmt.Errorf("skillbalance: %s row %q names no skill", TableFile, strings.Join(cols, " "))
		}
		words, err := compileEffect(cols)
		if err != nil {
			return nil, fmt.Errorf("skillbalance: %s row %q: %w", TableFile, strings.Join(cols, " "), err)
		}
		for _, tag := range table.tags[skill] {
			if tag == words[0] {
				return nil, fmt.Errorf("skillbalance: %s gives %s the effect %s twice", TableFile, skill, strings.TrimSpace(cols[colEffect]))
			}
		}
		if len(table.words[skill])+len(words) > MaxWords {
			return nil, fmt.Errorf("skillbalance: %s gives %s more effects than a skill row holds", TableFile, skill)
		}
		if _, known := table.words[skill]; !known {
			table.order = append(table.order, skill)
		}
		table.words[skill] = append(table.words[skill], words...)
		table.tags[skill] = append(table.tags[skill], words[0])
	}
	return table, nil
}

/*
================
compileEffect

One row's parameter words: the tag, then its arguments in skilldata order.
================
*/
func compileEffect(cols []string) ([]uint32, error) {
	chance, err := cell(cols[colChance], "chance", maxChance)
	if err != nil {
		return nil, err
	}
	level, err := cell(cols[colLevel], "level", maxLevel)
	if err != nil {
		return nil, err
	}
	ms, err := scaled(cols[colSeconds], "seconds", maxSeconds, 1000)
	if err != nil {
		return nil, err
	}
	value, err := cell(cols[colValue], "value", maxValue)
	if err != nil {
		return nil, err
	}
	value2, err := cell(cols[colValue2], "second value", maxValue)
	if err != nil {
		return nil, err
	}
	timed := func(tag uint32, extra ...uint32) ([]uint32, error) {
		if chance == 0 || level == 0 || ms == 0 {
			return nil, errors.New("the effect needs a chance, a level and seconds")
		}
		return append([]uint32{tag, ms, chance, level}, extra...), nil
	}
	switch effect := strings.ToUpper(strings.TrimSpace(cols[colEffect])); effect {
	case "BLEED":
		return timed(tagBleed, value, value2)
	case "DIVISION":
		return timed(tagDivision, value)
	case "IMPOTENT":
		return timed(tagImpotent, value)
	case "DULL":
		return timed(tagDull)
	case "STUN":
		return timed(tagStun)
	case "KNOCKBACK":
		if chance == 0 || value == 0 {
			return nil, errors.New("knock-back needs a chance and a distance in the value cell")
		}
		return []uint32{tagKnockback, chance, value}, nil
	case "CRITICAL":
		if value == 0 {
			return nil, errors.New("critical needs its increase in the value cell")
		}
		return []uint32{tagCritical, value, 0}, nil
	case "RANGE":
		tenths, err := scaled(cols[colValue], "value", maxMetres, 10)
		if err != nil {
			return nil, err
		}
		if tenths == 0 {
			return nil, errors.New("range needs its metres in the value cell")
		}
		return []uint32{tagRange, tenths}, nil
	case "DAMAGE":
		if value == 0 && value2 == 0 {
			return nil, errors.New("damage needs a percent in a value cell")
		}
		return []uint32{tagDamage, value, value2}, nil
	default:
		return nil, fmt.Errorf("unknown effect %q", effect)
	}
}

/*
================
cell

A whole number cell; "" and "-" are 0.
================
*/
func cell(text, name string, limit uint32) (uint32, error) {
	return scaled(text, name, limit, 1)
}

/*
================
scaled

A cell that may carry a fraction (seconds, metres), in units of 1/scale.
================
*/
func scaled(text, name string, limit uint32, scale float64) (uint32, error) {
	text = strings.TrimSpace(text)
	if text == "" || text == "-" {
		return 0, nil
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(number) || number < 0 || number > float64(limit) {
		return 0, fmt.Errorf("%s %q is not a number from 0 to %d", name, text, limit)
	}
	units := math.Round(number * scale)
	if scale == 1 && units != number {
		return 0, fmt.Errorf("%s %q must be a whole number", name, text)
	}
	return uint32(units), nil
}

/*
================
Stem

A skill row's codename without its level suffix: the name the table uses.
"" when the codename carries no such suffix.
================
*/
func Stem(codename string) string {
	cut := strings.LastIndexByte(codename, '_')
	if cut <= 0 || cut == len(codename)-1 {
		return ""
	}
	for _, digit := range codename[cut+1:] {
		if digit < '0' || digit > '9' {
			return ""
		}
	}
	return codename[:cut]
}

/*
================
Words

The parameter words the table adds to the row of this codename; nil for a
skill the table does not name. The slice is the table's: do not write it.
================
*/
func (t *Table) Words(codename string) []uint32 {
	if t == nil {
		return nil
	}
	stem := Stem(codename)
	if stem == "" {
		return nil
	}
	return t.words[stem]
}

/*
================
Skills

The skills the table names, in the table's order.
================
*/
func (t *Table) Skills() []string {
	if t == nil {
		return nil
	}
	return t.order
}

/*
================
OwnSkill

Whether id is one of the shard's own player skills.
================
*/
func OwnSkill(id uint32) bool {
	return id >= OwnSkillFirst && id <= OwnSkillLast
}
