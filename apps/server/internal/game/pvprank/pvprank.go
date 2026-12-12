/*
===========================================================================

pvprank.go - the PvP rank: its setting, its two tables and its arithmetic

Port-only, not native: the original game has no PvP
rank. With SRO_SR_CLASSIC_PVP_RANK on, a kill of another player in a
Battleground match, in a PvP zone or between opposing job suits pays PvP
XP, which is its own number and never level EXP, and the XP makes a rank.
Off is the original game: no table is read and nothing is sent.

Package pvprank owns what does not need the running world: the setting,
the rule table (pvprankdata.txt, one value per row), the rank table
(pvprankleveldata.txt, one rank per row), the XP a kill is worth and the
rank an XP total stands for. Who killed whom, and where, is decided by the
action runtime (action/pvprank.go); the XP is kept by records.go and the
short memory of hits and help by ledger.go.

Every number is the table's, so the shard's owner changes a rule without a
build of the server. A value outside its range stops the start and names
the file and the row.

===========================================================================
*/

package pvprank

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Env names the setting: "on" runs the PvP rank.
const Env = "SRO_SR_CLASSIC_PVP_RANK"

// The tables in the text data directory.
const (
	RuleTableFile = "pvprankdata.txt"
	RankTableFile = "pvprankleveldata.txt"
)

// MaxRanks bounds the rank table; the client draws no more.
const MaxRanks = 99

// maxRankName bounds a rank's name, in characters.
const maxRankName = 32

// unitsPerMetre turns the table's metres into world units.
const unitsPerMetre = 10

// The cells of a rule row.
const (
	ruleService = iota
	ruleName
	ruleValue
	ruleColumns
)

// The cells of a rank row.
const (
	rankService = iota
	rankNumber
	rankName
	rankSkill
	rankColumns
)

/*
================
Rules

The numbers of pvprankdata.txt. StartLevel is the level killer and victim
both need. A kill is worth KillBase, raised by HigherPercent for every
rank the victim stands above the killer, lowered by LowerPercent for every
rank below, never under KillMin. An assist is worth AssistXP to whoever
hit the victim or helped the killer within AssistMs, and to the killer's
party within PartyUnits. In the open world the same victim counts
BrakeKills times within BrakeMs of the first of them. A killed vehicle is
worth VehicleXP and a killed transport TransportXP. Inside a Battleground
match a win is worth WinXP to every winner who stayed, a delivered flag
FlagXP to its carrier and a captured point PointXP to everyone who stood
in it. The first rank step costs FirstStepXP and every further step
StepGrowthPercent more.
================
*/
type Rules struct {
	StartLevel        int
	KillBase          int64
	KillMin           int64
	HigherPercent     int64
	LowerPercent      int64
	AssistXP          int64
	AssistMs          int64
	PartyUnits        float64
	BrakeKills        int
	BrakeMs           int64
	VehicleXP         int64
	TransportXP       int64
	WinXP             int64
	FlagXP            int64
	PointXP           int64
	FirstStepXP       int64
	StepGrowthPercent int64
}

/*
================
Rank

One row of pvprankleveldata.txt: the rank's number, its name and the skill
row whose icon the rank shows as a buff. XP is the total a character needs
to stand on this rank; the table does not hold it, Compile derives it.
================
*/
type Rank struct {
	Number int
	Name   string
	Skill  uint32
	XP     int64
}

/*
================
Table

The rules and the ranks in order, rank 1 first.
================
*/
type Table struct {
	Rules Rules
	Ranks []Rank
}

/*
================
EnabledFromEnv

Whether the setting runs the PvP rank. Unset and "off" are the original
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
	for _, file := range []string{RuleTableFile, RankTableFile} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("pvprank: %s is on but %s is missing", Env, file)
			}
			return nil, fmt.Errorf("pvprank: %s: %w", file, err)
		}
	}
	return Compile(read(filepath.Join(dir, RuleTableFile)), read(filepath.Join(dir, RankTableFile)))
}

// ruleRange is one rule's name and the values the table may give it.
type ruleRange struct {
	name     string
	min, max int64
}

// ruleRanges lists every rule; each must stand in the table exactly once.
var ruleRanges = []ruleRange{
	{"start_level", 1, 140},
	{"kill_xp", 1, 1_000_000},
	{"kill_xp_min", 0, 1_000_000},
	{"higher_rank_percent", 0, 1000},
	{"lower_rank_percent", 0, 100},
	{"assist_xp", 0, 1_000_000},
	{"assist_seconds", 1, 600},
	{"party_assist_metres", 0, 2000},
	{"brake_kills", 1, 1000},
	{"brake_minutes", 0, 1440},
	{"vehicle_xp", 0, 1_000_000},
	{"transport_xp", 0, 1_000_000},
	{"win_xp", 0, 1_000_000},
	{"flag_xp", 0, 1_000_000},
	{"point_xp", 0, 1_000_000},
	{"first_rank_xp", 1, 1_000_000},
	{"rank_growth_percent", 0, 1000},
}

/*
================
Compile

The table from the decoded rows of both files.
================
*/
func Compile(ruleRows, rankRows [][]string) (*Table, error) {
	rules, err := compileRules(ruleRows)
	if err != nil {
		return nil, err
	}
	ranks, err := compileRanks(rankRows, rules)
	if err != nil {
		return nil, err
	}
	return &Table{Rules: rules, Ranks: ranks}, nil
}

/*
================
compileRules
================
*/
func compileRules(rows [][]string) (Rules, error) {
	values := map[string]int64{}
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[ruleService]) != "1" {
			continue
		}
		if len(cols) < ruleColumns {
			return Rules{}, fmt.Errorf("pvprank: %s row %q has %d cells, needs %d", RuleTableFile, strings.Join(cols, " "), len(cols), ruleColumns)
		}
		name := strings.ToLower(strings.TrimSpace(cols[ruleName]))
		if _, twice := values[name]; twice {
			return Rules{}, fmt.Errorf("pvprank: %s names %q twice", RuleTableFile, name)
		}
		value, err := strconv.ParseInt(strings.TrimSpace(cols[ruleValue]), 10, 64)
		if err != nil {
			return Rules{}, fmt.Errorf("pvprank: %s: %q is not a whole number for %q", RuleTableFile, cols[ruleValue], name)
		}
		values[name] = value
	}
	known := map[string]bool{}
	for _, rule := range ruleRanges {
		value, present := values[rule.name]
		if !present {
			return Rules{}, fmt.Errorf("pvprank: %s has no active row %q", RuleTableFile, rule.name)
		}
		if value < rule.min || value > rule.max {
			return Rules{}, fmt.Errorf("pvprank: %s: %s is %d, allowed is %d to %d", RuleTableFile, rule.name, value, rule.min, rule.max)
		}
		known[rule.name] = true
	}
	for name := range values {
		if !known[name] {
			return Rules{}, fmt.Errorf("pvprank: %s names %q, which is no rule", RuleTableFile, name)
		}
	}
	read := values
	return Rules{
		StartLevel:        int(read["start_level"]),
		KillBase:          read["kill_xp"],
		KillMin:           read["kill_xp_min"],
		HigherPercent:     read["higher_rank_percent"],
		LowerPercent:      read["lower_rank_percent"],
		AssistXP:          read["assist_xp"],
		AssistMs:          read["assist_seconds"] * 1000,
		PartyUnits:        float64(read["party_assist_metres"] * unitsPerMetre),
		BrakeKills:        int(read["brake_kills"]),
		BrakeMs:           read["brake_minutes"] * 60_000,
		VehicleXP:         read["vehicle_xp"],
		TransportXP:       read["transport_xp"],
		WinXP:             read["win_xp"],
		FlagXP:            read["flag_xp"],
		PointXP:           read["point_xp"],
		FirstStepXP:       read["first_rank_xp"],
		StepGrowthPercent: read["rank_growth_percent"],
	}, nil
}

/*
================
compileRanks

The ranks must be numbered 1, 2, 3 and so on without a gap, so a rank's
place in the table is its number.
================
*/
func compileRanks(rows [][]string, rules Rules) ([]Rank, error) {
	var ranks []Rank
	total, step := int64(0), rules.FirstStepXP
	for _, cols := range rows {
		if len(cols) == 0 || strings.TrimSpace(cols[rankService]) != "1" {
			continue
		}
		if len(cols) < rankColumns {
			return nil, fmt.Errorf("pvprank: %s row %q has %d cells, needs %d", RankTableFile, strings.Join(cols, " "), len(cols), rankColumns)
		}
		number, err := strconv.Atoi(strings.TrimSpace(cols[rankNumber]))
		if err != nil || number != len(ranks)+1 {
			return nil, fmt.Errorf("pvprank: %s: rank %q stands where rank %d belongs (ranks count 1, 2, 3 without a gap)", RankTableFile, cols[rankNumber], len(ranks)+1)
		}
		if number > MaxRanks {
			return nil, fmt.Errorf("pvprank: %s holds more than %d ranks", RankTableFile, MaxRanks)
		}
		name := strings.TrimSpace(cols[rankName])
		if name == "" || len([]rune(name)) > maxRankName {
			return nil, fmt.Errorf("pvprank: %s: rank %d needs a name of at most %d characters", RankTableFile, number, maxRankName)
		}
		skill, err := strconv.ParseUint(strings.TrimSpace(cols[rankSkill]), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("pvprank: %s: rank %d: %q is no skill number (0 = no icon)", RankTableFile, number, cols[rankSkill])
		}
		if number > 1 {
			total += step
			step += step * rules.StepGrowthPercent / 100
		}
		ranks = append(ranks, Rank{Number: number, Name: name, Skill: uint32(skill), XP: total})
	}
	if len(ranks) == 0 {
		return nil, fmt.Errorf("pvprank: %s has no active rank", RankTableFile)
	}
	return ranks, nil
}

/*
================
Table.RankOf

The rank an XP total stands for: the highest one whose XP it reaches.
================
*/
func (t *Table) RankOf(xp int64) Rank {
	rank := t.Ranks[0]
	for _, next := range t.Ranks[1:] {
		if xp < next.XP {
			break
		}
		rank = next
	}
	return rank
}

/*
================
Table.Progress

Where an XP total stands inside its rank: the XP gathered since the rank
was reached and the XP the whole step to the next rank costs. need is 0 on
the last rank.
================
*/
func (t *Table) Progress(xp int64) (rank Rank, into, need int64) {
	rank = t.RankOf(xp)
	if rank.Number >= len(t.Ranks) {
		return rank, 0, 0
	}
	return rank, xp - rank.XP, t.Ranks[rank.Number].XP - rank.XP
}

/*
================
Rules.KillXP

What a kill is worth to a killer of rank killer over a victim of rank
victim.
================
*/
func (r Rules) KillXP(killer, victim int) int64 {
	percent := int64(100)
	if victim > killer {
		percent += int64(victim-killer) * r.HigherPercent
	} else {
		percent -= int64(killer-victim) * r.LowerPercent
	}
	return max(r.KillBase*max(percent, 0)/100, r.KillMin)
}

/*
================
Table.Skills

Every skill a rank shows as its icon.
================
*/
func (t *Table) Skills() map[uint32]bool {
	skills := map[uint32]bool{}
	for _, rank := range t.Ranks {
		if rank.Skill != 0 {
			skills[rank.Skill] = true
		}
	}
	return skills
}
