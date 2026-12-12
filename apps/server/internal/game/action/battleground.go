/*
===========================================================================

battleground.go - the lobby's queues: sign-up, the register phase, the start

Port-only, not native. With SRO_SR_CLASSIC_BATTLEGROUND
on, the players start the team modes of the lobby (game/classicmenu,
battlegroundmodedata.txt), not a clock:

  - A player signs up for a mode on its card and may leave again. He is
    signed up for one mode at a time: signing up for another leaves the
    first. He must meet the mode's requirements when he signs up and for
    as long as he waits (classicMenuModeRefusal: in a town, alive, out of
    the job suit, inside no other mode, the mode's level range and race).
    A sign-up that stops meeting them lapses, and so does one whose
    player went offline: the sweep below looks at every waiting player
    twice a second.
  - When the mode's minimum is signed up, its register phase starts: it
    lasts the mode's register seconds, everyone on the shard is told, and
    more players may still sign up. When the phase ends the mode starts
    with everyone signed up; if players left and the minimum is no longer
    there, the match is cancelled, everyone is told how many were ready,
    and the mode waits again. The countdown is not cut short when the
    count falls under the minimum: a player who comes in time saves it,
    and one who signs up and leaves again cannot fill the notice channel.
  - When the mode's maximum is signed up, sign-up closes and the mode
    starts at once.
  - After a match the mode rests for its cooldown seconds before sign-up
    opens again.

Every number is the mode's own row of the table. The first game the lobby
starts is Capture the Flag: the lobby hands its players to the game's own
start (flagWarStart), and with the switch on the game's daily clock and
its sign-up at the NPC are off (flagwar.go), so there is one door.

Players who have the lobby window open are sent the fresh cards when
something changes, at most once a second, and every few seconds while a
countdown runs; nobody polls (classicMenuLobbyWatch).

Lock order: the division lane first, then the book's mu. The book's mu is
a leaf: nothing is called out of this file while it is held.

===========================================================================
*/

package action

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/instance"
	"opensro.online/server/internal/game/world/simulation"
)

// EnvBattleground names the setting: "on" lets the lobby start its modes.
const EnvBattleground = instance.EnvBattleground

// The lobby's clocks.
const (
	// battlegroundSweepMs is how often the waiting players are looked at.
	battlegroundSweepMs = 500
	// battlegroundPushMs is the shortest time between two pushes of fresh
	// cards to the open lobby windows of a division.
	battlegroundPushMs = 1000
	// battlegroundCountdownPushMs refreshes the cards while a countdown runs.
	battlegroundCountdownPushMs = 5000
	// battlegroundWatchMs is how long a lobby window counts as open after
	// its player last asked for it.
	battlegroundWatchMs = 15 * 60 * 1000
)

// The words of the lobby's queues.
const (
	battlegroundWaiting     = "WAITING"
	battlegroundRegister    = "REGISTER"
	battlegroundPlaying     = "PLAYING"
	battlegroundCooldown    = "COOLDOWN"
	battlegroundFull        = "FULL"
	battlegroundJoin        = "Join"
	battlegroundLeave       = "Leave"
	battlegroundNeedOne     = "1 more player needed to start the match."
	battlegroundNeedMore    = "%d more players needed to start the match."
	battlegroundStartsIn    = "Starts in %s. "
	battlegroundPlacesLeft  = "%d places left."
	battlegroundOnePlace    = "1 place left."
	battlegroundNoPlace     = "The match is full."
	battlegroundShort       = "%d of %d players ready: it is cancelled unless more sign up."
	battlegroundRunning     = "A match is running."
	battlegroundOpensIn     = "Sign-up opens again in %s."
	battlegroundSignedUp    = "You are signed up. "
	battlegroundJoined      = "%s: you are signed up. Stay in town until it starts."
	battlegroundLeft        = "%s: you left the queue."
	battlegroundLapsed      = "%s: your sign-up was cancelled. %s"
	battlegroundBusy        = "%s: a match is running. Sign-up opens when it is over."
	battlegroundResting     = "%s: sign-up opens again in %s."
	battlegroundIsFull      = "%s: the match is full and about to start."
	battlegroundAnnounce    = "%s starts in %s. %s Sign up in the Battleground (SR-Classic Menu)."
	battlegroundTooFew      = "%s was cancelled: only %d of %d players were ready."
	battlegroundAtThePlayer = "Capture the Flag: sign up in the Battleground (SR-Classic Menu)."
)

// battlegroundPhase is where a mode's queue stands.
type battlegroundPhase int

const (
	battlegroundPhaseWaiting battlegroundPhase = iota
	battlegroundPhaseRegister
	battlegroundPhasePlaying
	battlegroundPhaseCooldown
)

// battlegroundMember is one signed-up player, in sign-up order.
type battlegroundMember struct {
	characterID int64
	name        string
	seq         int64
}

// battlegroundQueue is one mode's queue in one division.
type battlegroundQueue struct {
	division string
	mode     classicmenu.Mode
	phase    battlegroundPhase
	untilMs  int64 // end of the register phase or of the cooldown
	members  map[string]battlegroundMember
}

// battlegroundWatch is one open lobby window: whose, which entry and tab.
type battlegroundWatch struct {
	division string
	name     string
	entry    classicmenu.Entry
	view     int
	untilMs  int64
}

/*
================
battlegroundBook

Every queue, who is signed up where, and the open lobby windows.
================
*/
type battlegroundBook struct {
	mu          sync.Mutex
	queues      map[string]*battlegroundQueue
	signed      map[string]int
	watchers    map[string]battlegroundWatch
	dirty       map[string]bool
	seq         int64
	lastSweepMs int64
	lastPushMs  map[string]int64
}

/*
================
ParseBattleground

"" and "off" keep the games on their own clocks (false); "on" lets the
lobby start them. A malformed value is an error.
================
*/
func ParseBattleground(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvBattleground, text)
}

/*
================
BattlegroundFromEnv
================
*/
func BattlegroundFromEnv() (bool, error) {
	return ParseBattleground(os.Getenv(EnvBattleground))
}

/*
================
Runtime.ConfigureBattleground

Turns the lobby's queues on. It needs the menu and its lobby tables, and
every mode the lobby is to start must fit its game: the arena of Capture
the Flag and Team Deathmatch takes 2 to 16 players. A mismatch fails the
start.
================
*/
func (rt *Runtime) ConfigureBattleground() error {
	on, err := BattlegroundFromEnv()
	if err != nil || !on {
		return err
	}
	battleground := rt.ClassicMenu.Battleground()
	if battleground == nil {
		return fmt.Errorf("%s is on but the menu has no BATTLEGROUND entry in service (%s)", EnvBattleground, classicmenu.EnvClassicMenu)
	}
	for _, category := range battleground.Categories() {
		for _, mode := range battleground.Modes(category.ID) {
			arena := mode.Game == classicmenu.GameFlagWar || mode.Game == classicmenu.GameTeamDeathmatch
			if arena && (mode.MinPlayers < flagWarMinPlayersFloor || mode.MaxPlayers > flagWarMinPlayersCeiling) {
				return fmt.Errorf("%s mode %d (%s): the arena takes %d to %d players, the row says %d to %d",
					classicmenu.ModeTableFile, mode.ID, mode.Title, flagWarMinPlayersFloor, flagWarMinPlayersCeiling, mode.MinPlayers, mode.MaxPlayers)
			}
			if !classicmenu.FieldGame(mode.Game) {
				continue
			}
			// A Conquest is played on its own field (conquest.go), which
			// takes more players than the flag war arena.
			if mode.MinPlayers < flagWarMinPlayersFloor || mode.MaxPlayers > conquestPlayerCap {
				return fmt.Errorf("%s mode %d (%s): a field takes %d to %d players, the row says %d to %d",
					classicmenu.ModeTableFile, mode.ID, mode.Title, flagWarMinPlayersFloor, conquestPlayerCap, mode.MinPlayers, mode.MaxPlayers)
			}
			if rt.teamFieldRegions == nil {
				rt.teamFieldRegions = map[uint16]bool{}
			}
			for _, point := range mode.Points {
				rt.teamFieldRegions[point.Region] = true
			}
		}
	}
	rt.BattlegroundOn = true
	return nil
}

/*
================
battlegroundRuns

Whether the lobby starts this mode: the switch is on and the mode's game
is one the lobby knows how to start.
================
*/
func (rt *Runtime) battlegroundRuns(mode classicmenu.Mode) bool {
	return rt.BattlegroundOn && (mode.Game == classicmenu.GameFlagWar || mode.Game == classicmenu.GameTeamDeathmatch ||
		classicmenu.FieldGame(mode.Game))
}

// battlegroundQueueKey names one mode's queue in one division.
func battlegroundQueueKey(division string, mode int) string {
	return division + "\x00" + strconv.Itoa(mode)
}

// battlegroundPlayerKey names one player in one division.
func battlegroundPlayerKey(division, name string) string {
	return division + "\x00" + strings.ToLower(name)
}

/*
================
battlegroundBook.queue

The mode's queue, made on first use. Called with mu held.
================
*/
func (book *battlegroundBook) queue(division string, mode classicmenu.Mode) *battlegroundQueue {
	if book.queues == nil {
		book.queues = map[string]*battlegroundQueue{}
		book.signed = map[string]int{}
		book.dirty = map[string]bool{}
		book.lastPushMs = map[string]int64{}
	}
	key := battlegroundQueueKey(division, mode.ID)
	queue := book.queues[key]
	if queue == nil {
		queue = &battlegroundQueue{division: division, members: map[string]battlegroundMember{}}
		book.queues[key] = queue
	}
	// The table row is the queue's rules; a restart reads it anew.
	queue.mode = mode
	return queue
}

/*
================
battlegroundBook.drop

Takes a player out of whatever queue he is in. True when he was in one.
Called with mu held.
================
*/
func (book *battlegroundBook) drop(division, name string) (classicmenu.Mode, bool) {
	player := battlegroundPlayerKey(division, name)
	modeID, signed := book.signed[player]
	if !signed {
		return classicmenu.Mode{}, false
	}
	delete(book.signed, player)
	queue := book.queues[battlegroundQueueKey(division, modeID)]
	if queue == nil {
		return classicmenu.Mode{}, false
	}
	delete(queue.members, strings.ToLower(name))
	book.dirty[division] = true
	return queue.mode, true
}

/*
================
battlegroundSpan

A countdown as the lobby prints it: "3 min 20 s", "45 s".
================
*/
func battlegroundSpan(ms int64) string {
	seconds := max(0, (ms+999)/1000)
	if seconds < 60 {
		return fmt.Sprintf("%d s", seconds)
	}
	if seconds%60 == 0 {
		return fmt.Sprintf("%d min", seconds/60)
	}
	return fmt.Sprintf("%d min %d s", seconds/60, seconds%60)
}

/*
================
Runtime.battlegroundCard

The shared part of the card of a mode the lobby starts: its phase, how
many are signed up against the minimum and the maximum, and a line.
================
*/
func (rt *Runtime) battlegroundCard(card *classicmenu.Card, division string, mode classicmenu.Mode, nowMs int64) {
	book := &rt.battleground
	book.mu.Lock()
	defer book.mu.Unlock()
	queue := book.queue(division, mode)
	card.Have, card.Need, card.Max = len(queue.members), mode.MinPlayers, mode.MaxPlayers
	switch queue.phase {
	case battlegroundPhaseRegister:
		card.Status, card.Tone = battlegroundRegister, classicmenu.ToneWarn
		card.Line = fmt.Sprintf(battlegroundStartsIn, battlegroundSpan(queue.untilMs-nowMs))
		if card.Have < mode.MinPlayers {
			card.Line += fmt.Sprintf(battlegroundShort, card.Have, mode.MinPlayers)
		} else {
			card.Line += battlegroundPlaces(mode.MaxPlayers - card.Have)
		}
		if card.Have >= mode.MaxPlayers {
			card.Status = battlegroundFull
		}
	case battlegroundPhasePlaying:
		card.Status, card.Tone, card.Line = battlegroundPlaying, classicmenu.ToneGood, battlegroundRunning
		card.Need = 0
	case battlegroundPhaseCooldown:
		card.Status, card.Line = battlegroundCooldown, fmt.Sprintf(battlegroundOpensIn, battlegroundSpan(queue.untilMs-nowMs))
		card.Need = 0
	default:
		card.Status = battlegroundWaiting
		card.Line = battlegroundNeedOne
		if missing := mode.MinPlayers - card.Have; missing != 1 {
			card.Line = fmt.Sprintf(battlegroundNeedMore, max(0, missing))
		}
	}
}

/*
================
battlegroundPlaces

How many more may sign up, in words.
================
*/
func battlegroundPlaces(left int) string {
	switch {
	case left <= 0:
		return battlegroundNoPlace
	case left == 1:
		return battlegroundOnePlace
	}
	return fmt.Sprintf(battlegroundPlacesLeft, left)
}

/*
================
Runtime.battlegroundCardOwn

The reader's own part of such a card: the button that signs him up or
takes him out, and that he is signed up.
================
*/
func (rt *Runtime) battlegroundCardOwn(card *classicmenu.Card, division string, mode classicmenu.Mode, reader *enterworld.Character) {
	if reader == nil {
		return
	}
	book := &rt.battleground
	book.mu.Lock()
	defer book.mu.Unlock()
	queue := book.queue(division, mode)
	card.Action, card.Enabled = battlegroundJoin, true
	if book.signed[battlegroundPlayerKey(division, reader.Name)] == mode.ID {
		if _, in := queue.members[strings.ToLower(reader.Name)]; in {
			card.Action = battlegroundLeave
			card.Line = battlegroundSignedUp + card.Line
			card.Tone = classicmenu.ToneSelf
			if queue.phase == battlegroundPhaseRegister {
				card.Tone = classicmenu.ToneWarn
			}
		}
	}
	if queue.phase == battlegroundPhasePlaying || queue.phase == battlegroundPhaseCooldown {
		card.Action, card.Enabled = "", false
	}
}

/*
================
Runtime.battlegroundToggle

The button of a lobby-run mode's card: a signed-up player leaves, anyone
else signs up if the mode's requirements and its queue allow it. The
caller holds the division lane. The answer is the line the player reads.
================
*/
func (rt *Runtime) battlegroundToggle(division string, c *enterworld.Character, mode classicmenu.Mode) string {
	nowMs := rt.Now().UnixMilli()
	book := &rt.battleground
	book.mu.Lock()
	queue := book.queue(division, mode)
	if book.signed[battlegroundPlayerKey(division, c.Name)] == mode.ID {
		book.drop(division, c.Name)
		book.mu.Unlock()
		rt.battlegroundChanged(division)
		return fmt.Sprintf(battlegroundLeft, mode.Title)
	}
	phase, untilMs, full := queue.phase, queue.untilMs, len(queue.members) >= mode.MaxPlayers
	book.mu.Unlock()
	switch {
	case phase == battlegroundPhasePlaying:
		return fmt.Sprintf(battlegroundBusy, mode.Title)
	case phase == battlegroundPhaseCooldown:
		return fmt.Sprintf(battlegroundResting, mode.Title, battlegroundSpan(untilMs-nowMs))
	case full:
		return fmt.Sprintf(battlegroundIsFull, mode.Title)
	}
	if reason := rt.classicMenuModeRefusal(division, c, mode); reason != "" {
		return reason
	}
	book.mu.Lock()
	// One sign-up at a time: signing up here leaves any other queue.
	book.drop(division, c.Name)
	book.seq++
	queue.members[strings.ToLower(c.Name)] = battlegroundMember{characterID: c.ID, name: c.Name, seq: book.seq}
	book.signed[battlegroundPlayerKey(division, c.Name)] = mode.ID
	book.dirty[division] = true
	book.mu.Unlock()
	rt.battlegroundChanged(division)
	return fmt.Sprintf(battlegroundJoined, mode.Title)
}

/*
================
Runtime.battlegroundChanged

Something a card shows has changed: the remembered tabs of the division
are forgotten, so the next reader and the next push see the change.
================
*/
func (rt *Runtime) battlegroundChanged(division string) {
	memory := &rt.classicMenuLobbies
	memory.mu.Lock()
	for key := range memory.tabs {
		if strings.HasPrefix(key, division+":") {
			delete(memory.tabs, key)
		}
	}
	memory.mu.Unlock()
}

/*
================
Runtime.classicMenuLobbyWatch

A player asked for the lobby: his window counts as open for a while and
is sent the fresh cards when they change.
================
*/
func (rt *Runtime) classicMenuLobbyWatch(division, name string, entry classicmenu.Entry, view int) {
	if !rt.BattlegroundOn {
		return
	}
	book := &rt.battleground
	book.mu.Lock()
	defer book.mu.Unlock()
	if book.watchers == nil {
		book.watchers = map[string]battlegroundWatch{}
	}
	book.watchers[battlegroundPlayerKey(division, name)] = battlegroundWatch{
		division: division, name: name, entry: entry, view: view, untilMs: rt.Now().UnixMilli() + battlegroundWatchMs,
	}
}

/*
================
Runtime.advanceBattleground

The lobby's tick: lapse the sign-ups that no longer hold, move every
queue through its phases, start what is due, and send the open lobby
windows their fresh cards.
================
*/
func (rt *Runtime) advanceBattleground(nowMs int64) []simulation.DivisionFrames {
	if !rt.BattlegroundOn || rt.ClassicMenu == nil {
		return nil
	}
	book := &rt.battleground
	book.mu.Lock()
	if nowMs-book.lastSweepMs < battlegroundSweepMs && nowMs >= book.lastSweepMs {
		book.mu.Unlock()
		return nil
	}
	book.lastSweepMs = nowMs
	queues := make([]*battlegroundQueue, 0, len(book.queues))
	for _, queue := range book.queues {
		queues = append(queues, queue)
	}
	book.mu.Unlock()
	sort.Slice(queues, func(i, j int) bool {
		return battlegroundQueueKey(queues[i].division, queues[i].mode.ID) < battlegroundQueueKey(queues[j].division, queues[j].mode.ID)
	})
	var out []simulation.DivisionFrames
	for _, queue := range queues {
		rt.battlegroundLapse(queue)
		out = append(out, rt.battlegroundStep(queue, nowMs)...)
	}
	rt.battlegroundPush(nowMs)
	return out
}

/*
================
Runtime.battlegroundLapse

Every waiting player of a queue is asked the mode's requirements again;
one who no longer meets them, or is gone, leaves the queue and reads why.
================
*/
func (rt *Runtime) battlegroundLapse(queue *battlegroundQueue) {
	book := &rt.battleground
	book.mu.Lock()
	if queue.phase != battlegroundPhaseWaiting && queue.phase != battlegroundPhaseRegister {
		book.mu.Unlock()
		return
	}
	names := make([]string, 0, len(queue.members))
	for _, member := range queue.members {
		names = append(names, member.name)
	}
	mode := queue.mode
	book.mu.Unlock()
	if len(names) == 0 {
		return
	}
	lapsed := map[string]string{}
	unlock := rt.lockDivision(queue.division)
	for _, name := range names {
		c := rt.findCharacter(queue.division, name)
		_, present := rt.EntryPopulationLease(queue.division, name)
		switch {
		case c == nil || !present:
			lapsed[name] = ""
		default:
			if reason := rt.classicMenuModeRefusal(queue.division, c, mode); reason != "" {
				lapsed[name] = reason
			}
		}
	}
	unlock()
	if len(lapsed) == 0 {
		return
	}
	book.mu.Lock()
	for name := range lapsed {
		if book.signed[battlegroundPlayerKey(queue.division, name)] == mode.ID {
			book.drop(queue.division, name)
		}
	}
	book.mu.Unlock()
	rt.battlegroundChanged(queue.division)
	for name, reason := range lapsed {
		if reason != "" && rt.PushCharacterFrames != nil {
			rt.PushCharacterFrames(queue.division, name, []wire.Frame{sookBanner(fmt.Sprintf(battlegroundLapsed, mode.Title, reason))})
		}
	}
}

/*
================
Runtime.battlegroundStep

One queue's phase at this moment, and what follows from it: the register
phase opening with its notice to everyone, the start, the way back to
waiting when too few stayed, the cooldown after a match.
================
*/
func (rt *Runtime) battlegroundStep(queue *battlegroundQueue, nowMs int64) []simulation.DivisionFrames {
	book := &rt.battleground
	book.mu.Lock()
	mode, division := queue.mode, queue.division
	signed := len(queue.members)
	var out []simulation.DivisionFrames
	start := false
	switch queue.phase {
	case battlegroundPhaseWaiting:
		if signed >= mode.MinPlayers {
			queue.phase, queue.untilMs = battlegroundPhaseRegister, nowMs+int64(mode.RegisterSeconds)*1000
			book.dirty[division] = true
			out = append(out, battlegroundNotice(division, fmt.Sprintf(battlegroundAnnounce, mode.Title, battlegroundSpan(queue.untilMs-nowMs), battlegroundPlaces(mode.MaxPlayers-signed))))
			start = mode.RegisterSeconds == 0 || signed >= mode.MaxPlayers
		}
	case battlegroundPhaseRegister:
		switch {
		case signed >= mode.MaxPlayers:
			start = true
		case nowMs >= queue.untilMs && signed >= mode.MinPlayers:
			start = true
		case nowMs >= queue.untilMs:
			queue.phase = battlegroundPhaseWaiting
			book.dirty[division] = true
			out = append(out, battlegroundNotice(division, fmt.Sprintf(battlegroundTooFew, mode.Title, signed, mode.MinPlayers)))
		}
	case battlegroundPhasePlaying:
		if rt.flagWarMatchFor(division) == nil {
			queue.phase, queue.untilMs = battlegroundPhaseCooldown, nowMs+int64(mode.CooldownSeconds)*1000
			book.dirty[division] = true
		}
	case battlegroundPhaseCooldown:
		if nowMs >= queue.untilMs {
			queue.phase = battlegroundPhaseWaiting
			book.dirty[division] = true
		}
	}
	// Capture the Flag and Team Deathmatch share one arena: while a match
	// of either runs there, the other mode's start waits in its phase.
	if start && rt.flagWarMatchFor(division) != nil {
		start = false
	}
	var members []battlegroundMember
	if start {
		for _, member := range queue.members {
			members = append(members, member)
			delete(book.signed, battlegroundPlayerKey(division, member.name))
		}
		queue.members = map[string]battlegroundMember{}
		queue.phase = battlegroundPhasePlaying
		book.dirty[division] = true
	}
	changed := book.dirty[division]
	book.mu.Unlock()
	if changed {
		rt.battlegroundChanged(division)
	}
	if start && mode.Game != classicmenu.GameFlagWar {
		out = append(out, rt.battlegroundStartTeamMatch(division, mode, members, nowMs)...)
	} else if start {
		out = append(out, rt.battlegroundStartFlagWar(division, mode, members, nowMs)...)
	}
	return out
}

/*
================
Runtime.battlegroundStartFlagWar

Hands the lobby's players to Capture the Flag's own start, in sign-up
order, with the mode's minimum. The game re-checks every player's
admission and builds the match; when it cannot (too few admitted, no
match owner) it tells the players itself and the queue waits again at the
next step, because no match is live.
================
*/
func (rt *Runtime) battlegroundStartFlagWar(division string, mode classicmenu.Mode, members []battlegroundMember, nowMs int64) []simulation.DivisionFrames {
	sort.Slice(members, func(i, j int) bool { return members[i].seq < members[j].seq })
	// The division lane comes before the game's queue lock everywhere
	// (HandleFlagWarRegister), so the players are looked up first.
	gids := make(map[string]uint32, len(members))
	unlock := rt.lockDivision(division)
	for _, member := range members {
		if c := rt.findCharacter(division, member.name); c != nil {
			gids[member.name] = enterworld.ObjectIDForCharacter(c)
		}
	}
	unlock()
	event := &rt.flagWar
	event.mu.Lock()
	if event.registrants == nil {
		event.registrants = make(map[string]FlagWarRegistrant)
	}
	for _, member := range members {
		gid, present := gids[member.name]
		if !present {
			continue
		}
		event.seq++
		event.registrants[flagWarKey(division, member.name)] = FlagWarRegistrant{
			Division: division, CharacterID: member.characterID, Name: member.name, Gid: gid, Seq: event.seq,
		}
	}
	// The mode's minimum holds for this start, in the game's two checks:
	// the queue's (flagWarStart) and the match's own (flagWarStartDivision).
	event.lobbyMinimum = mode.MinPlayers
	event.mu.Unlock()
	settings := rt.flagWarSettings()
	settings.MinPlayers = mode.MinPlayers
	frames := rt.flagWarStart(settings, time.UnixMilli(nowMs))
	event.mu.Lock()
	event.lobbyMinimum = 0
	event.mu.Unlock()
	return frames
}

/*
================
battlegroundNotice

One line to every player of a division, on the notice channel the
events use.
================
*/
func battlegroundNotice(division, text string) simulation.DivisionFrames {
	frame := wire.DropPlusNotificationFrame(clampNotice(text), wire.NoticeLink{})
	return simulation.DivisionFrames{DivisionID: division, Frames: []simulation.Frame{{Opcode: frame.Opcode, Payload: frame.Payload}}}
}

/*
================
Runtime.battlegroundPush

Sends the open lobby windows their fresh cards: when something changed in
their division, at most once a second, and every few seconds while a
countdown runs. A window whose player is gone or has not asked for long
is forgotten.
================
*/
func (rt *Runtime) battlegroundPush(nowMs int64) {
	if rt.PushCharacterFrames == nil {
		return
	}
	book := &rt.battleground
	book.mu.Lock()
	counting := map[string]bool{}
	for _, queue := range book.queues {
		if queue.phase == battlegroundPhaseRegister || queue.phase == battlegroundPhaseCooldown {
			counting[queue.division] = true
		}
	}
	var due []battlegroundWatch
	pushed := map[string]bool{}
	for key, watch := range book.watchers {
		if nowMs >= watch.untilMs {
			delete(book.watchers, key)
			continue
		}
		since := nowMs - book.lastPushMs[watch.division]
		if (book.dirty[watch.division] && since >= battlegroundPushMs) || (counting[watch.division] && since >= battlegroundCountdownPushMs) {
			due = append(due, watch)
			pushed[watch.division] = true
		}
	}
	for division := range pushed {
		book.dirty[division] = false
		book.lastPushMs[division] = nowMs
	}
	book.mu.Unlock()
	for _, watch := range due {
		c := rt.findCharacter(watch.division, watch.name)
		if _, present := rt.EntryPopulationLease(watch.division, watch.name); c == nil || !present {
			book.mu.Lock()
			delete(book.watchers, battlegroundPlayerKey(watch.division, watch.name))
			book.mu.Unlock()
			continue
		}
		lobby := rt.classicMenuLobby(watch.division, c, watch.view)
		rt.PushCharacterFrames(watch.division, watch.name, []wire.Frame{{Opcode: classicmenu.OpLobby, Payload: classicmenu.EncodeLobby(watch.entry, lobby)}})
	}
}
