/*
===========================================================================

battleground.go - the lobby's categories and game modes from their two tables

Port-only, not native. The Battleground is the lobby of the shard's menu
(kind BATTLEGROUND): a window with a tab per category and a card per game
mode, where players sign up and a mode starts once enough of them are in
. Which categories and modes exist is data the operator
writes, beside the menu's own tables:

	battlegroundcategorydata.txt  service, category, order, title
	battlegroundmodedata.txt      service, mode, category, order, title, icon,
	                            game, players min, players max,
	                            register seconds, cooldown seconds,
	                            level min, level max, race, summary,
	                            reward for all, reward for winners,
	                            respawn seconds, mate revive

A mode is one card. Its game names the game the server runs for it; the
server knows a fixed list of games (a new game is code, a new mode of a
known game is a row). The numbers are the lobby's rules for that mode:
how many players start it and fill it, how long sign-up stays open once
the minimum is in, how long the mode rests after a match, and who may
play it: a level range and a race (every mode sets its
own requirements; a mode for level 60 only is "60, 60"). A row whose first cell is not "1" is out of service, so a
mode is switched off by writing 0 in front of it.

The tables are read only when the menu holds a BATTLEGROUND entry in
service. Every row in service is checked at startup: an unknown game or
category, two modes with one number, or a maximum below the minimum fail
the start.

===========================================================================
*/

package classicmenu

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The lobby's tables in the text data directory.
const (
	CategoryTableFile = "battlegroundcategorydata.txt"
	ModeTableFile     = "battlegroundmodedata.txt"
)

// The widths of one row of each table. A mode row may end before its
// summary.
const (
	categoryColumns = 4
	modeColumns     = 14
)

// The bounds of the lobby's cells.
const (
	// MaxCategories and MaxModes bound the rows in service.
	MaxCategories = 8
	MaxModes      = 48
	// MaxModePlayers bounds a mode's player numbers.
	MaxModePlayers = 200
	// MaxModeSeconds bounds a register phase and a cooldown (one day).
	MaxModeSeconds = 86400
	// MaxModeLevel bounds a mode's minimum level.
	MaxModeLevel = 140
	// MaxSummaryRunes bounds the one line a card says about its mode.
	MaxSummaryRunes = 80
)

/*
================
Game

The game a mode runs. The server holds the list; the table picks from it.
================
*/
type Game string

const (
	// GameFlagWar is Capture the Flag (action/flagwar.go).
	GameFlagWar Game = "CTF"
	// GameSurvivalArena is the solo Survival Arena (game/sookarena).
	GameSurvivalArena Game = "SURVIVAL_ARENA"
	// GameTeamDeathmatch is two random teams and a kill count
	// (action/teammatch.go).
	GameTeamDeathmatch Game = "TDM"
	// GameTower is the Tower of Death, a solo climb (game/tower,
	// action/tower.go).
	GameTower Game = "TOWER"
	// GameConquest is two random teams holding capture points on a field
	// of the open map (action/conquest.go); its places are rows of the
	// point table (arena.go).
	GameConquest Game = "CONQUEST"
	// GameTagTeam is two against two over at most three rounds, on a
	// field of the open map (action/tagteam.go); its two starts are rows
	// of the point table.
	GameTagTeam Game = "TAGTEAM"
	// GameFlagRun is Capture the Flag on a field of the open map
	// (action/flagrun.go): one flag in the middle, a base for each team.
	// Its places are rows of the point table.
	GameFlagRun Game = "FLAGRUN"
)

// DefaultRespawnSeconds is how long a dead player of a team mode lies
// before he is revived at his team's start, when the mode's row says
// nothing else.
const DefaultRespawnSeconds = 15

// MaxRespawnSeconds bounds a mode's respawn wait.
const MaxRespawnSeconds = 600

/*
================
Race

Which race a mode is open to.
================
*/
type Race string

const (
	RaceAny      Race = "ANY"
	RaceChinese  Race = "CH"
	RaceEuropean Race = "EU"
)

// games is the list above; the mode table may name nothing else.
var games = map[Game]bool{GameFlagWar: true, GameSurvivalArena: true, GameTeamDeathmatch: true, GameTower: true, GameConquest: true, GameTagTeam: true, GameFlagRun: true}

/*
================
Category

One tab of the lobby.
================
*/
type Category struct {
	ID    int
	Order int
	Title string
}

/*
================
Mode

One card of the lobby: a game under the lobby's rules for it.
================
*/
type Mode struct {
	ID              int
	Category        int
	Order           int
	Title           string
	Icon            string
	Game            Game
	MinPlayers      int
	MaxPlayers      int
	RegisterSeconds int
	CooldownSeconds int
	MinLevel        int
	MaxLevel        int
	Race            Race
	Summary         string
	// RewardAll is the item every player who stays to the end receives,
	// RewardWinner the one the winners receive on top; "" is none. The
	// table writes "xxx" (or nothing) for none, as the game's tables do.
	RewardAll    string
	RewardWinner string
	// Points are the mode's places on its field (arena.go): its starts
	// and capture points. Only a game played on a field has any.
	Points []ArenaPoint
	// RespawnSeconds is how long a dead player of a team mode lies before
	// he is revived at his team's start; 0 is no respawn at all. MateRevive
	// says whether a team mate may resurrect him before (these two are a
	// mode's own, every other rule of a match
	// holds in every mode).
	RespawnSeconds int
	MateRevive     bool
}

/*
================
Battleground

The loaded lobby tables: the categories in tab order, and the modes in
card order.
================
*/
type Battleground struct {
	categories []Category
	modes      []Mode
}

/*
================
CompileBattleground

The lobby from decoded rows of the category and mode tables.
================
*/
func CompileBattleground(categoryRows, modeRows [][]string) (*Battleground, error) {
	lobby := &Battleground{}
	seen := map[int]bool{}
	for _, cols := range categoryRows {
		if !inService(cols) {
			continue
		}
		if len(cols) < categoryColumns {
			return nil, shortRow(CategoryTableFile, cols, categoryColumns)
		}
		id, err := cellNumber(CategoryTableFile, cols, 1, "category", 1, MaxNumber)
		if err != nil {
			return nil, err
		}
		order, err := cellNumber(CategoryTableFile, cols, 2, "order", 0, MaxNumber)
		if err != nil {
			return nil, err
		}
		title := strings.TrimSpace(cols[3])
		if title == "" {
			return nil, fmt.Errorf("classicmenu: %s category %d has no title", CategoryTableFile, id)
		}
		if err := cellText(CategoryTableFile, cols, "title", title, MaxTitleRunes); err != nil {
			return nil, err
		}
		if seen[id] {
			return nil, fmt.Errorf("classicmenu: %s has two rows for category %d", CategoryTableFile, id)
		}
		seen[id] = true
		if len(lobby.categories) == MaxCategories {
			return nil, fmt.Errorf("classicmenu: %s has more than %d categories in service", CategoryTableFile, MaxCategories)
		}
		lobby.categories = append(lobby.categories, Category{ID: id, Order: order, Title: title})
	}
	if len(lobby.categories) == 0 {
		return nil, fmt.Errorf("classicmenu: %s has no category in service", CategoryTableFile)
	}
	slices.SortStableFunc(lobby.categories, func(a, b Category) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	modes := map[int]bool{}
	for _, cols := range modeRows {
		if !inService(cols) {
			continue
		}
		if len(cols) < modeColumns {
			return nil, shortRow(ModeTableFile, cols, modeColumns)
		}
		mode, err := compileMode(cols)
		if err != nil {
			return nil, err
		}
		if !seen[mode.Category] {
			return nil, fmt.Errorf("classicmenu: %s mode %d names category %d, which is not in service in %s",
				ModeTableFile, mode.ID, mode.Category, CategoryTableFile)
		}
		if modes[mode.ID] {
			return nil, fmt.Errorf("classicmenu: %s has two rows for mode %d", ModeTableFile, mode.ID)
		}
		modes[mode.ID] = true
		if len(lobby.modes) == MaxModes {
			return nil, fmt.Errorf("classicmenu: %s has more than %d modes in service", ModeTableFile, MaxModes)
		}
		lobby.modes = append(lobby.modes, mode)
	}
	slices.SortStableFunc(lobby.modes, func(a, b Mode) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return lobby, nil
}

/*
================
compileMode

One mode row, cell by cell.
================
*/
func compileMode(cols []string) (Mode, error) {
	number := func(index int, name string, low, high int) (int, error) {
		return cellNumber(ModeTableFile, cols, index, name, low, high)
	}
	mode := Mode{}
	var err error
	if mode.ID, err = number(1, "mode", 1, MaxNumber); err != nil {
		return Mode{}, err
	}
	if mode.Category, err = number(2, "category", 1, MaxNumber); err != nil {
		return Mode{}, err
	}
	if mode.Order, err = number(3, "order", 0, MaxNumber); err != nil {
		return Mode{}, err
	}
	mode.Title = strings.TrimSpace(cols[4])
	if mode.Title == "" {
		return Mode{}, fmt.Errorf("classicmenu: %s mode %d has no title", ModeTableFile, mode.ID)
	}
	if err := cellText(ModeTableFile, cols, "title", mode.Title, MaxTitleRunes); err != nil {
		return Mode{}, err
	}
	mode.Icon = strings.TrimSpace(cols[5])
	if len(mode.Icon) > MaxIconBytes || !iconPath.MatchString(mode.Icon) {
		return Mode{}, fmt.Errorf("classicmenu: %s mode %d: icon %q is not a path like icon/srclassicmenu/name.ddj",
			ModeTableFile, mode.ID, cols[5])
	}
	mode.Game = Game(strings.ToUpper(strings.TrimSpace(cols[6])))
	if !games[mode.Game] {
		return Mode{}, fmt.Errorf("classicmenu: %s mode %d: game %q is not one the server runs (%s, %s, %s, %s, %s, %s, %s)",
			ModeTableFile, mode.ID, cols[6], GameFlagWar, GameSurvivalArena, GameTeamDeathmatch, GameTower, GameConquest, GameTagTeam, GameFlagRun)
	}
	if mode.MinPlayers, err = number(7, "players min", 1, MaxModePlayers); err != nil {
		return Mode{}, err
	}
	if mode.MaxPlayers, err = number(8, "players max", mode.MinPlayers, MaxModePlayers); err != nil {
		return Mode{}, err
	}
	if mode.RegisterSeconds, err = number(9, "register seconds", 0, MaxModeSeconds); err != nil {
		return Mode{}, err
	}
	if mode.CooldownSeconds, err = number(10, "cooldown seconds", 0, MaxModeSeconds); err != nil {
		return Mode{}, err
	}
	if mode.MinLevel, err = number(11, "level min", 1, MaxModeLevel); err != nil {
		return Mode{}, err
	}
	if mode.MaxLevel, err = number(12, "level max", mode.MinLevel, MaxModeLevel); err != nil {
		return Mode{}, err
	}
	mode.Race = Race(strings.ToUpper(strings.TrimSpace(cols[13])))
	if mode.Race != RaceAny && mode.Race != RaceChinese && mode.Race != RaceEuropean {
		return Mode{}, fmt.Errorf("classicmenu: %s mode %d: race %q is not %s, %s or %s",
			ModeTableFile, mode.ID, cols[13], RaceAny, RaceChinese, RaceEuropean)
	}
	if len(cols) > modeColumns {
		mode.Summary = strings.TrimSpace(cols[modeColumns])
	}
	if err := cellText(ModeTableFile, cols, "summary", mode.Summary, MaxSummaryRunes); err != nil {
		return Mode{}, err
	}
	rewards := [2]*string{&mode.RewardAll, &mode.RewardWinner}
	for index, reward := range rewards {
		column := modeColumns + 1 + index
		if len(cols) <= column {
			break
		}
		cell := strings.TrimSpace(cols[column])
		if cell == "" || strings.EqualFold(cell, noReward) {
			continue
		}
		if !rewardCodename.MatchString(cell) {
			return Mode{}, fmt.Errorf("classicmenu: %s mode %d: reward %q is not an item codename", ModeTableFile, mode.ID, cell)
		}
		*reward = cell
	}
	// The two settings of the dead: a row that ends before them, or
	// leaves a cell empty, has the standard (fifteen seconds, a team mate
	// may resurrect).
	mode.RespawnSeconds, mode.MateRevive = DefaultRespawnSeconds, true
	if column := modeColumns + 3; len(cols) > column && strings.TrimSpace(cols[column]) != "" {
		if mode.RespawnSeconds, err = number(column, "respawn seconds", 0, MaxRespawnSeconds); err != nil {
			return Mode{}, err
		}
	}
	if column := modeColumns + 4; len(cols) > column && strings.TrimSpace(cols[column]) != "" {
		revive, err := number(column, "mate revive", 0, 1)
		if err != nil {
			return Mode{}, err
		}
		mode.MateRevive = revive == 1
	}
	return mode, nil
}

// noReward is what a reward cell says for "none".
const noReward = "xxx"

// rewardCodename is the shape of an item codename.
var rewardCodename = regexp.MustCompile(`^[A-Z][A-Z0-9_]{2,127}$`)

/*
================
Battleground.Categories

The tabs, in order.
================
*/
func (p *Battleground) Categories() []Category {
	if p == nil {
		return nil
	}
	return p.categories
}

/*
================
Battleground.Modes

The cards of one category, in order.
================
*/
func (p *Battleground) Modes(category int) []Mode {
	if p == nil {
		return nil
	}
	var modes []Mode
	for _, mode := range p.modes {
		if mode.Category == category {
			modes = append(modes, mode)
		}
	}
	return modes
}

/*
================
Battleground.Icons

Every picture the lobby's modes name, for the build that publishes them.
================
*/
func (p *Battleground) Icons() []string {
	if p == nil {
		return nil
	}
	icons := make([]string, 0, len(p.modes))
	for _, mode := range p.modes {
		icons = append(icons, mode.Icon)
	}
	return icons
}
