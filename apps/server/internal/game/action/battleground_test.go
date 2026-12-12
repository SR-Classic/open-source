/*
===========================================================================

battleground_test.go - the lobby's queues: sign-up, lapse, register phase, start

===========================================================================
*/
package action

import (
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// battlegroundRig is a runtime with the lobby on, two Capture the Flag
// modes (2 to 3 players, 5 minutes register, 10 minutes cooldown) and
// four players standing in town.
type battlegroundRig struct {
	rt      *Runtime
	rig     *flagWarMatchRuntime
	now     time.Time
	players []*enterworld.Character
	first   classicmenu.Mode
	second  classicmenu.Mode
}

func newBattlegroundRig(t *testing.T) *battlegroundRig {
	t.Helper()
	players := []*enterworld.Character{
		flagWarPlayer(1, "Alpha", 60), flagWarPlayer(2, "Bravo", 60), flagWarPlayer(3, "Carol", 60), flagWarPlayer(4, "Delta", 60),
	}
	rig := newFlagWarMatchRuntime(t, players...)
	menu, err := classicmenu.Compile(lobbyTestTable("1|60|1|Battleground|icon/etc/lobby.ddj|BATTLEGROUND|0|ALWAYS"), nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	battleground, err := classicmenu.CompileBattleground(lobbyTestTable("1|1|10|Battleground"),
		lobbyTestTable("1|10|1|10|Capture the Flag|icon/a.ddj|CTF|2|3|300|600|20|140|ANY;1|12|1|20|Flag Rush|icon/a.ddj|CTF|2|3|0|0|20|140|ANY"))
	if err != nil {
		t.Fatalf("CompileBattleground: %v", err)
	}
	menu.UseBattleground(battleground)
	rig.rt.ClassicMenu = menu
	t.Setenv(EnvBattleground, "on")
	if err := rig.rt.ConfigureBattleground(); err != nil || !rig.rt.BattlegroundOn {
		t.Fatalf("ConfigureBattleground: %v, on %v", err, rig.rt.BattlegroundOn)
	}
	out := &battlegroundRig{rt: rig.rt, rig: rig, now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC), players: players}
	rig.rt.Now = func() time.Time { return out.now }
	modes := battleground.Modes(1)
	out.first, out.second = modes[0], modes[1]
	return out
}

// plainText reads a notice body for a test: the wire carries its text in
// two bytes a character, so the zero bytes are dropped.
func plainText(payload []byte) string {
	return strings.ReplaceAll(string(payload), "\x00", "")
}

// press presses a mode's card button for a player and returns the line he reads.
func (p *battlegroundRig) press(c *enterworld.Character, mode classicmenu.Mode) string {
	unlock := p.rt.lockDivision(testDivision)
	defer unlock()
	return p.rt.battlegroundToggle(testDivision, c, mode)
}

// tick advances the clock and runs the lobby's tick; it returns the notices sent to everyone.
func (p *battlegroundRig) tick(step time.Duration) []simulation.DivisionFrames {
	p.now = p.now.Add(step)
	return p.rt.advanceBattleground(p.now.UnixMilli())
}

// card is the mode's card as a reader sees it now.
func (p *battlegroundRig) card(reader *enterworld.Character, mode classicmenu.Mode) classicmenu.Card {
	p.rt.battlegroundChanged(testDivision)
	for _, card := range p.rt.classicMenuLobby(testDivision, reader, 1).Cards {
		if card.ID == mode.ID {
			return card
		}
	}
	return classicmenu.Card{}
}

/*
================
TestBattlegroundSignUpLeaveAndOneQueueAtATime
================
*/
func TestBattlegroundSignUpLeaveAndOneQueueAtATime(t *testing.T) {
	p := newBattlegroundRig(t)
	alpha := p.players[0]
	if line := p.press(alpha, p.first); !strings.Contains(line, "you are signed up") {
		t.Fatalf("signing up in town answers %q", line)
	}
	card := p.card(alpha, p.first)
	if card.Status != battlegroundWaiting || card.Have != 1 || card.Need != 2 || card.Max != 3 || card.Action != battlegroundLeave ||
		!strings.Contains(card.Line, "1 more player needed to start the match") || !strings.HasPrefix(card.Line, battlegroundSignedUp) {
		t.Errorf("the signed-up player's card is %+v", card)
	}
	if other := p.card(p.players[1], p.first); other.Action != battlegroundJoin || other.Have != 1 || strings.Contains(other.Line, "You are signed up") {
		t.Errorf("another player's card is %+v", other)
	}
	// Signing up for another mode leaves the first: one sign-up at a time.
	p.press(alpha, p.second)
	if first, second := p.card(alpha, p.first), p.card(alpha, p.second); first.Have != 0 || first.Action != battlegroundJoin || second.Have != 1 || second.Action != battlegroundLeave {
		t.Errorf("after signing up elsewhere the cards are %+v and %+v", first, second)
	}
	if line := p.press(alpha, p.second); !strings.Contains(line, "left the queue") {
		t.Errorf("leaving answers %q", line)
	}
	if card := p.card(alpha, p.second); card.Have != 0 {
		t.Errorf("after leaving the card still counts %d", card.Have)
	}
}

/*
================
TestBattlegroundRefusesWhoMayNotJoin

The mode's requirements are asked on the way in, and a player inside
another mode is refused before anything else.
================
*/
func TestBattlegroundRefusesWhoMayNotJoin(t *testing.T) {
	p := newBattlegroundRig(t)
	alpha := p.players[0]
	alpha.SookArenaActive = true
	if line := p.press(alpha, p.first); !strings.Contains(line, "another mode") {
		t.Errorf("a player inside the arena is told %q", line)
	}
	alpha.SookArenaActive = false
	low := int64(10)
	alpha.Level = &low
	if line := p.press(alpha, p.first); !strings.Contains(line, "level") {
		t.Errorf("a level 10 player is told %q", line)
	}
	if card := p.card(alpha, p.first); card.Have != 0 {
		t.Errorf("a refused player is counted: %+v", card)
	}
}

/*
================
TestBattlegroundRegisterPhaseStartsAtTheMaximum

The minimum opens the register phase and tells everyone; the maximum
closes sign-up and starts at once; after the match the mode rests for its
cooldown and then waits again.
================
*/
func TestBattlegroundRegisterPhaseStartsAtTheMaximum(t *testing.T) {
	p := newBattlegroundRig(t)
	p.press(p.players[0], p.first)
	if notices := p.tick(time.Second); len(notices) != 0 || p.card(nil, p.first).Status != battlegroundWaiting {
		t.Fatalf("one player of two opened the register phase: %+v", notices)
	}
	p.press(p.players[1], p.first)
	notices := p.tick(time.Second)
	if len(notices) != 1 || !strings.Contains(plainText(notices[0].Frames[0].Payload), "Capture the Flag starts in 5 min. 1 place left.") {
		t.Fatalf("the minimum sends %+v", notices)
	}
	card := p.card(p.players[0], p.first)
	if card.Status != battlegroundRegister || card.Tone != classicmenu.ToneWarn || !strings.Contains(card.Line, "Starts in 5 min. 1 place left.") {
		t.Errorf("in the register phase the card is %+v", card)
	}
	// More may still sign up; the third fills the mode.
	if line := p.press(p.players[2], p.first); !strings.Contains(line, "you are signed up") {
		t.Fatalf("a third player in the register phase is told %q", line)
	}
	if line := p.press(p.players[3], p.first); !strings.Contains(line, "full") {
		t.Errorf("a fourth player of three is told %q", line)
	}
	p.tick(time.Second)
	// The match is really live: the game's own start accepted three players
	// although its schedule's minimum is four. A start that the game cancels
	// against its own minimum was the first bug of this lobby.
	if p.rt.flagWarSettings().MinPlayers <= 3 {
		t.Fatalf("the schedule's minimum is %d; this test needs it above the mode's", p.rt.flagWarSettings().MinPlayers)
	}
	if p.rt.flagWarMatchFor(testDivision) == nil {
		t.Fatal("the lobby started the mode but no match is live: the game cancelled the start")
	}
	if card := p.card(p.players[0], p.first); card.Have != 0 || card.Status != battlegroundPlaying {
		t.Errorf("at the maximum the mode did not start at once: %+v", card)
	}
	if p.rt.flagWarStartMinimum() != p.rt.flagWarSettings().MinPlayers {
		t.Error("the lobby's minimum outlived its start")
	}
	if line := p.press(p.players[3], p.first); !strings.Contains(line, "running") && !strings.Contains(line, "opens again") {
		t.Errorf("signing up during a match answers %q", line)
	}
}

/*
================
TestBattlegroundRegisterPhaseEndsWithTooFew

Players who leave during the countdown leave the mode short: nothing
starts, everyone is told, and the mode waits again.
================
*/
func TestBattlegroundRegisterPhaseEndsWithTooFew(t *testing.T) {
	p := newBattlegroundRig(t)
	p.press(p.players[0], p.first)
	p.press(p.players[1], p.first)
	p.tick(time.Second)
	p.press(p.players[1], p.first)
	if notices := p.tick(4 * time.Minute); len(notices) != 0 || p.card(nil, p.first).Status != battlegroundRegister {
		t.Fatalf("the countdown ended early: %+v", notices)
	}
	if card := p.card(nil, p.first); !strings.Contains(card.Line, "1 of 2 players ready") {
		t.Errorf("a short countdown's card says %q", card.Line)
	}
	notices := p.tick(2 * time.Minute)
	if len(notices) != 1 || !strings.Contains(plainText(notices[0].Frames[0].Payload), "was cancelled: only 1 of 2 players were ready") {
		t.Fatalf("a short mode at the end of its countdown sends %+v", notices)
	}
	if card := p.card(p.players[0], p.first); card.Status != battlegroundWaiting || card.Have != 1 || card.Action != battlegroundLeave {
		t.Errorf("after a short countdown the card is %+v", card)
	}
}

/*
================
TestBattlegroundSignUpLapses

A waiting player who no longer meets the requirements leaves the queue
at the next sweep and reads why.
================
*/
func TestBattlegroundSignUpLapses(t *testing.T) {
	p := newBattlegroundRig(t)
	alpha := p.players[0]
	p.press(alpha, p.first)
	p.tick(time.Second)
	if card := p.card(alpha, p.first); card.Have != 1 {
		t.Fatalf("a player standing in town lapsed: %+v", card)
	}
	alpha.SookArenaActive = true
	p.tick(time.Second)
	if card := p.card(alpha, p.first); card.Have != 0 || card.Action != battlegroundJoin {
		t.Errorf("a player who entered another mode is still signed up: %+v", card)
	}
	told := false
	for _, frame := range p.rig.pushed["Alpha"] {
		told = told || strings.Contains(plainText(frame.Payload), "sign-up was cancelled")
	}
	if !told {
		t.Errorf("the lapsed player was not told: %d frames", len(p.rig.pushed["Alpha"]))
	}
}

/*
================
TestBattlegroundTurnsTheDailyClockOff

With the lobby on, Capture the Flag's own clock neither announces nor
starts a match, and the events list has no row for it.
================
*/
func TestBattlegroundTurnsTheDailyClockOff(t *testing.T) {
	p := newBattlegroundRig(t)
	start := flagWarStart()
	p.rt.advanceFlagWar(start.Add(-11 * time.Minute).UnixMilli())
	if frames := p.rt.advanceFlagWar(start.Add(time.Second).UnixMilli()); len(frames) != 0 {
		t.Errorf("the daily clock still sends %d frames", len(frames))
	}
	p.rt.BattlegroundOn = false
	p.rt.advanceFlagWar(start.Add(24*time.Hour - 11*time.Minute).UnixMilli())
	if frames := p.rt.advanceFlagWar(start.Add(24*time.Hour - 9*time.Minute).UnixMilli()); len(frames) == 0 {
		t.Error("with the lobby off the daily clock is silent too")
	}
	p.rt.BattlegroundOn = true
	for _, row := range p.rt.buildClassicMenuEvents(testDivision, p.now).Rows {
		if row[0].Text == classicMenuEventFlagWar {
			t.Errorf("the events list shows %+v", row)
		}
	}
}

/*
================
TestBattlegroundSpanAndSwitch
================
*/
func TestBattlegroundSpanAndSwitch(t *testing.T) {
	for ms, want := range map[int64]string{0: "0 s", 400: "1 s", 45000: "45 s", 60000: "1 min", 200000: "3 min 20 s", 300000: "5 min"} {
		if got := battlegroundSpan(ms); got != want {
			t.Errorf("%d ms reads %q, want %q", ms, got, want)
		}
	}
	if _, err := ParseBattleground("maybe"); err == nil {
		t.Error("a value that is neither on nor off was accepted")
	}
	rt, _ := classicMenuFixture(t, true, false)
	t.Setenv(EnvBattleground, "on")
	if err := rt.ConfigureBattleground(); err == nil {
		t.Error("the lobby was turned on for a menu without a BATTLEGROUND entry")
	}
}

/*
================
TestBattlegroundStartsWithTheModesMinimum

Two players, the mode's minimum, start a match when the countdown ends,
although the game's own schedule asks for four.
================
*/
func TestBattlegroundStartsWithTheModesMinimum(t *testing.T) {
	p := newBattlegroundRig(t)
	p.press(p.players[0], p.first)
	p.press(p.players[1], p.first)
	p.tick(time.Second)
	if p.rt.flagWarMatchFor(testDivision) != nil {
		t.Fatal("the match started before the countdown ended")
	}
	frames := p.tick(6 * time.Minute)
	for _, frame := range frames {
		for _, inner := range frame.Frames {
			if inner.Opcode == wire.OpFlagWarEvent && len(inner.Payload) == 2 && inner.Payload[1] == wire.FlagWarGameCancel {
				t.Fatalf("the game cancelled the lobby's start: %+v", frame)
			}
		}
	}
	if p.rt.flagWarMatchFor(testDivision) == nil {
		t.Fatal("two players of a two-player mode did not get their match")
	}
}
