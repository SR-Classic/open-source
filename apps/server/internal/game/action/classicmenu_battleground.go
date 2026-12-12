/*
===========================================================================

classicmenu_battleground.go - the lobby's cards, from each game's own state

Port-only, not native (game/classicmenu, kind BATTLEGROUND). The lobby window
shows a tab per category and a card per
game mode of the operator's tables. This file fills the cards: for every
mode, what its game does at this moment and what the reader may do.

Where the lobby stands. The Tower of Death (tower.go) is entered from its
card under the mode's requirements. The solo Survival Arena is entered from its card:
the card shows the account's entries of today and when they come back,
and its button takes the player in under the mode's requirements and the
arena's own admission (a town instead of the NPC; sookarena.go). A team
mode is signed up for on its card and started by the lobby once enough
players are in (battleground.go), when SRO_SR_CLASSIC_BATTLEGROUND is on;
without that switch Capture the Flag keeps its daily clock and its
sign-up at Event So-Ok, and its card shows that clock without a button.

A mode's requirements are checked here, on the server, every time the
card is drawn for a reader and again when its button is pressed
(classicMenuModeRefusal): the table's level range and race, and the
standing rules of every mode: in a town, alive, not in a job suit, and
not inside another mode or instance already, so nobody is pulled out of
one game by another.

The cards read the games' state under their locks, so the shared part of
a tab is built at most once every few seconds per division and tab; only
the reader's own part (his entries, his refusal) is added per request.

===========================================================================
*/
package action

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/sookarena"
	"opensro.online/server/internal/game/tower"
)

// classicMenuLobbyLife is how long one built tab serves every reader.
const classicMenuLobbyLife = 3 * time.Second

// The words of the cards.
const (
	classicMenuLobbySolo       = "Solo"
	classicMenuLobbyPlayers    = "%d to %d players"
	classicMenuLobbyLevelFrom  = "level %d+"
	classicMenuLobbyLevelOnly  = "level %d only"
	classicMenuLobbyLevelRange = "level %d to %d"
	classicMenuLobbyChinese    = "Chinese only"
	classicMenuLobbyEuropean   = "Europeans only"
	classicMenuLobbyOpen       = "OPEN"
	classicMenuLobbyClosed     = "CLOSED"
	classicMenuLobbyEnter      = "Enter"
	classicMenuLobbyEntries    = "Entries today: %d of %d. Resets in %s."
	classicMenuLobbyClimbs     = "Climbs today: %d of %d. Resets in %s."
	classicMenuLobbyArenaOff   = "The arena is not open on this server."
	classicMenuLobbyTowerOff   = "The tower is not open on this server."
	classicMenuLobbySignupAt   = "Sign up at Event So-Ok in town."
	classicMenuLobbyNoModes    = "No mode in this category yet."
	classicMenuLobbyUnavailble = "The lobby is not available on this server right now."

	classicMenuRefuseTown     = "%s: you must be in a town."
	classicMenuRefuseAlive    = "%s: you must be alive."
	classicMenuRefuseLevel    = "%s: your level does not fit (%s)."
	classicMenuRefuseRace     = "%s: your race cannot join (%s)."
	classicMenuRefuseJob      = "%s: take off your job suit first."
	classicMenuRefuseCape     = "%s: take off your PvP cape first."
	classicMenuRefuseMount    = "%s: get off your mount first."
	classicMenuRefuseBusy     = "%s: you are in another mode already."
	classicMenuRefuseNoButton = "%s: this mode cannot be started from the lobby yet."
)

// classicMenuLobbyMemory remembers the built tabs for a few seconds.
type classicMenuLobbyMemory struct {
	mu   sync.Mutex
	tabs map[string]classicMenuLobbyTab
}

// classicMenuLobbyTab is one remembered tab, the modes of its cards in
// card order, and when it was built.
type classicMenuLobbyTab struct {
	lobby classicmenu.Lobby
	modes []classicmenu.Mode
	built time.Time
}

/*
================
Runtime.classicMenuLobby

The lobby as one reader sees it: the tabs of the categories and the cards
of the one he asked for (view is a category number; an unknown one is the
first category). The shared cards are remembered; the reader's own part
is laid over a copy of them.
================
*/
func (rt *Runtime) classicMenuLobby(division string, reader *enterworld.Character, view int) classicmenu.Lobby {
	battleground := rt.ClassicMenu.Battleground()
	categories := battleground.Categories()
	if len(categories) == 0 {
		return classicmenu.Lobby{Note: classicMenuLobbyUnavailble}
	}
	category := categories[0]
	for _, candidate := range categories {
		if candidate.ID == view {
			category = candidate
		}
	}
	now := rt.Now()
	tab := rt.classicMenuLobbyShared(division, battleground, categories, category, now)
	lobby := tab.lobby
	lobby.Cards = append([]classicmenu.Card{}, lobby.Cards...)
	for index, mode := range tab.modes {
		rt.classicMenuLobbyOwn(&lobby.Cards[index], division, mode, reader, now)
	}
	return lobby
}

/*
================
Runtime.classicMenuLobbyShared

The part of a tab every reader shares, built at most once per life.
================
*/
func (rt *Runtime) classicMenuLobbyShared(division string, battleground *classicmenu.Battleground, categories []classicmenu.Category, category classicmenu.Category, now time.Time) classicMenuLobbyTab {
	key := division + ":" + strconv.Itoa(category.ID)
	memory := &rt.classicMenuLobbies
	memory.mu.Lock()
	defer memory.mu.Unlock()
	if cached, known := memory.tabs[key]; known {
		if age := now.Sub(cached.built); age >= 0 && age < classicMenuLobbyLife {
			return cached
		}
	}
	tab := classicMenuLobbyTab{built: now, modes: battleground.Modes(category.ID)}
	tab.lobby = classicmenu.Lobby{Tab: category.ID}
	for _, each := range categories {
		tab.lobby.Tabs = append(tab.lobby.Tabs, classicmenu.Tab{ID: each.ID, Title: each.Title})
	}
	for _, mode := range tab.modes {
		tab.lobby.Cards = append(tab.lobby.Cards, rt.classicMenuLobbyCard(division, mode, now))
	}
	if len(tab.lobby.Cards) == 0 {
		tab.lobby.Note = classicMenuLobbyNoModes
	}
	if memory.tabs == nil {
		memory.tabs = map[string]classicMenuLobbyTab{}
	}
	memory.tabs[key] = tab
	return tab
}

/*
================
classicMenuModeRules

A mode's requirements as its card states them: how many play, the level
range and the race.
================
*/
func classicMenuModeRules(mode classicmenu.Mode) string {
	rules := []string{classicMenuLobbySolo}
	if mode.MaxPlayers > 1 {
		rules[0] = fmt.Sprintf(classicMenuLobbyPlayers, mode.MinPlayers, mode.MaxPlayers)
	}
	rules = append(rules, classicMenuModeLevels(mode))
	switch mode.Race {
	case classicmenu.RaceChinese:
		rules = append(rules, classicMenuLobbyChinese)
	case classicmenu.RaceEuropean:
		rules = append(rules, classicMenuLobbyEuropean)
	}
	return strings.Join(rules, ", ")
}

/*
================
classicMenuModeLevels

The level range in words: "level 20+" up to the table's ceiling, "level 60
only", or "level 20 to 40".
================
*/
func classicMenuModeLevels(mode classicmenu.Mode) string {
	switch {
	case mode.MaxLevel >= classicmenu.MaxModeLevel:
		return fmt.Sprintf(classicMenuLobbyLevelFrom, mode.MinLevel)
	case mode.MaxLevel == mode.MinLevel:
		return fmt.Sprintf(classicMenuLobbyLevelOnly, mode.MinLevel)
	}
	return fmt.Sprintf(classicMenuLobbyLevelRange, mode.MinLevel, mode.MaxLevel)
}

/*
================
Runtime.classicMenuLobbyCard

The shared part of one mode's card. The title, picture and rules are the
table's; status, numbers and line are the game's state now.
================
*/
func (rt *Runtime) classicMenuLobbyCard(division string, mode classicmenu.Mode, now time.Time) classicmenu.Card {
	card := classicmenu.Card{ID: mode.ID, Title: mode.Title, Icon: mode.Icon, Subtitle: classicMenuModeRules(mode)}
	switch mode.Game {
	case classicmenu.GameTeamDeathmatch, classicmenu.GameConquest, classicmenu.GameTagTeam, classicmenu.GameFlagRun:
		// Only the lobby starts a deathmatch or a Conquest: without its
		// switch the card says so.
		card.Status, card.Tone = classicMenuLobbyClosed, classicmenu.ToneBad
		if rt.battlegroundRuns(mode) {
			card.Status, card.Tone = "", ""
			rt.battlegroundCard(&card, division, mode, now.UnixMilli())
		}
	case classicmenu.GameFlagWar:
		if rt.battlegroundRuns(mode) {
			// The lobby starts the match: the card shows its queue.
			rt.battlegroundCard(&card, division, mode, now.UnixMilli())
			break
		}
		// Without the lobby's switch the card shows the daily clock's state
		// and the queue at Event So-Ok, against that clock's own minimum.
		row := rt.classicMenuFlagWarRow(division, now)
		card.Status, card.Tone, card.Line = row[1].Text, row[1].Tone, row[2].Text
		card.Need, card.Max = rt.flagWarSettings().MinPlayers, mode.MaxPlayers
		card.Have = rt.classicMenuFlagWarSignedUp(division)
		if card.Status == classicMenuEventUpcoming {
			card.Line += ". " + classicMenuLobbySignupAt
		}
	case classicmenu.GameSurvivalArena:
		card.Status, card.Tone = classicMenuLobbyOpen, classicmenu.ToneGood
		if rt.sookArena == nil {
			card.Status, card.Tone, card.Line = classicMenuLobbyClosed, classicmenu.ToneBad, classicMenuLobbyArenaOff
		}
	case classicmenu.GameTower:
		// The Tower of Death (tower.go) is open with its own switch.
		card.Status, card.Tone = classicMenuLobbyOpen, classicmenu.ToneGood
		if !rt.TowerOpen() {
			card.Status, card.Tone, card.Line = classicMenuLobbyClosed, classicmenu.ToneBad, classicMenuLobbyTowerOff
		}
	}
	if mode.Summary != "" && card.Line == "" {
		card.Line = mode.Summary
	}
	return card
}

/*
================
Runtime.classicMenuLobbyOwn

The reader's own part of a card. For the Survival Arena: the entries his
account has used today, when the day turns (the entries are counted per
UTC day), and the button that takes him in. The button stays pressable
while the arena is open, whatever the reader lacks: pressing it answers
the reason, which a dead button could not.
================
*/
func (rt *Runtime) classicMenuLobbyOwn(card *classicmenu.Card, division string, mode classicmenu.Mode, reader *enterworld.Character, now time.Time) {
	if rt.battlegroundRuns(mode) {
		rt.battlegroundCardOwn(card, division, mode, reader)
		return
	}
	if mode.Game == classicmenu.GameTower && rt.TowerOpen() && reader != nil {
		// The tower's button stays pressable like the arena's: pressing it
		// answers what the reader lacks. The line is his account's climbs of
		// today and when the day turns (UTC).
		card.Line = fmt.Sprintf(classicMenuLobbyClimbs, rt.towerClimbsUsed(reader), towerDailyClimbs(), classicMenuSpan(tower.NextDay(now).Sub(now)))
		if best := rt.tower.records.Of(towerRecordKey(division, reader)).Best; best > 0 {
			card.Line = fmt.Sprintf(towerCardBest, best) + card.Line
		}
		card.Action, card.Enabled = classicMenuLobbyEnter, true
		return
	}
	if mode.Game != classicmenu.GameSurvivalArena || rt.sookArena == nil || reader == nil {
		return
	}
	used := rt.sookEntriesUsed(reader)
	turns := time.Unix(int64(sookarena.Day(now)+1)*86400, 0)
	card.Line = fmt.Sprintf(classicMenuLobbyEntries, used, domain.SookArenaDailyEntries, classicMenuSpan(turns.Sub(now)))
	card.Action, card.Enabled = classicMenuLobbyEnter, true
}

/*
================
Runtime.sookEntriesUsed

The Survival Arena entries the character's account has spent today. The
account record is read inside a write door that commits nothing, as
sookEntryLeft reads it.
================
*/
func (rt *Runtime) sookEntriesUsed(c *enterworld.Character) uint8 {
	var used uint8
	rt.deps.Update(c, "sook-entry-count", func() bool {
		account := rt.deps.SookArenaAccount(c.AccountID)
		used = sookarena.Used(account.Day, account.Entries, rt.Now())
		return false
	})
	return used
}

/*
================
Runtime.classicMenuModeRefusal

Why a character may not join a mode now, or "" when he may. The table's
level range and race, then the rules every mode shares: in a town, alive,
out of the job suit and the free-battle cape, on foot, and in the open
world, which a character inside another mode or instance is not.
================
*/
func (rt *Runtime) classicMenuModeRefusal(division string, c *enterworld.Character, mode classicmenu.Mode) string {
	level := int(rewardLevel(c))
	model := strings.ToUpper(c.ModelCodename)
	switch {
	case !enterworld.CharacterAlive(c):
		return fmt.Sprintf(classicMenuRefuseAlive, mode.Title)
	case domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance || c.SookArenaActive:
		return fmt.Sprintf(classicMenuRefuseBusy, mode.Title)
	case !rt.inTown(division, c):
		return fmt.Sprintf(classicMenuRefuseTown, mode.Title)
	case level < mode.MinLevel || level > mode.MaxLevel:
		return fmt.Sprintf(classicMenuRefuseLevel, mode.Title, classicMenuModeLevels(mode))
	case mode.Race == classicmenu.RaceChinese && !strings.HasPrefix(model, "CHAR_CH_"):
		return fmt.Sprintf(classicMenuRefuseRace, mode.Title, classicMenuLobbyChinese)
	case mode.Race == classicmenu.RaceEuropean && !strings.HasPrefix(model, "CHAR_EU_"):
		return fmt.Sprintf(classicMenuRefuseRace, mode.Title, classicMenuLobbyEuropean)
	case rt.jobDressed(c):
		return fmt.Sprintf(classicMenuRefuseJob, mode.Title)
	case rt.inFreeBattle(c):
		return fmt.Sprintf(classicMenuRefuseCape, mode.Title)
	case c.ActiveCOS != nil && c.ActiveCOS.Mounted:
		// The arena's door refuses a rider (flagWarCanEnter): he is told
		// here, where he can still get off.
		return fmt.Sprintf(classicMenuRefuseMount, mode.Title)
	}
	return ""
}

/*
================
Runtime.classicMenuLobbyAct

The button of a mode's card was pressed. A mode the tables do not hold is
ignored. A character who does not meet the mode's requirements reads the
reason. The Survival Arena then runs its own admission and entry from the
lobby's door; a team mode has no button yet.
================
*/
func (rt *Runtime) classicMenuLobbyAct(division string, character *enterworld.Character, entry classicmenu.Entry, modeID int) []wire.Frame {
	var mode classicmenu.Mode
	found := false
	for _, category := range rt.ClassicMenu.Battleground().Categories() {
		for _, candidate := range rt.ClassicMenu.Battleground().Modes(category.ID) {
			if candidate.ID == modeID {
				mode, found = candidate, true
			}
		}
	}
	if !found {
		return nil
	}
	unlock := rt.lockDivision(division)
	defer unlock()
	c := rt.findCharacter(division, character.Name)
	if c == nil {
		return nil
	}
	if rt.battlegroundRuns(mode) {
		// A team mode of the lobby: the button signs up or leaves. The
		// requirements are asked inside, only on the way in: leaving is
		// always allowed.
		line := rt.battlegroundToggle(division, c, mode)
		lobby := rt.classicMenuLobby(division, c, mode.Category)
		return []wire.Frame{sookBanner(line), {Opcode: classicmenu.OpLobby, Payload: classicmenu.EncodeLobby(entry, lobby)}}
	}
	if reason := rt.classicMenuModeRefusal(division, c, mode); reason != "" {
		return []wire.Frame{sookBanner(reason)}
	}
	if mode.Game == classicmenu.GameSurvivalArena && rt.sookArena != nil {
		return rt.enterSookArenaFrom(division, c, true)
	}
	if mode.Game == classicmenu.GameTower && rt.TowerOpen() {
		return rt.enterTower(division, c)
	}
	return []wire.Frame{sookBanner(fmt.Sprintf(classicMenuRefuseNoButton, mode.Title))}
}
