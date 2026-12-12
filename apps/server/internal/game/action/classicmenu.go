/*
===========================================================================

classicmenu.go - the shard's own in-game menu on the gameplay plane

Port-only, not native (game/classicmenu, SRO_SR_CLASSIC_MENU). The menu a
character sees is sent once at world entry and again whenever its client
asks, which it does when the player opens the menu: an event that began
or ended since the login then shows or hides its entry without a poll.
Opening an entry is a request too; the answer is the entry's page or list
(classicmenu_uniques.go, classicmenu_events.go, classicmenu_rankings.go)
or the lobby (classicmenu_battleground.go), or the fresh menu when the player may no longer
see that entry.

Every condition is evaluated here, against the server's own state. The
client is told only which entries exist for its player. The live values
of a page (its placeholders) are filled here too, at the moment the page
is opened: the page is a snapshot, and opening it again reads the new one.

A character's requests are held to a reader's pace by their own small
budget (classicmenu/limiter.go), on top of the transport's frame budget.

===========================================================================
*/
package action

import (
	"fmt"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/progression"
)

// The words of the menu's live values. Times are UTC, as the event's
// notices print them, with the distance from now beside them.
const (
	classicMenuTimeShape      = "Jan 2 15:04"
	classicMenuNothingPlanned = "none planned"
	classicMenuSnowingNow     = "It is snowing now, until %s."
	classicMenuNextSnow       = "Next snowfall: %s."
	classicMenuNoSnow         = "No more snowfall in this event."
	classicMenuKnights        = "%s: %s"
)

/*
================
Runtime.ConfigureClassicMenu

Reads the menu's tables when the setting asks for them. Off never reads
them. It fails when the setting is malformed or a table is missing or
malformed, so a half-read menu never reaches a player.
================
*/
func (rt *Runtime) ConfigureClassicMenu(dir string) error {
	enabled, err := classicmenu.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	menu, err := classicmenu.Load(dir, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rt.ClassicMenu = menu
	return nil
}

/*
================
Runtime.classicMenuState

What the menu's conditions are checked against at this moment.
================
*/
func (rt *Runtime) classicMenuState() classicmenu.State {
	return classicmenu.State{Christmas: rt.Christmas.ActiveAt(rt.Now()), IngameMacro: rt.ingameMacro}
}

/*
================
Runtime.classicMenuFrame

The menu as a player sees it now. An empty menu is sent too: the client
then knows the shard has one and shows its button.
================
*/
func (rt *Runtime) classicMenuFrame() wire.Frame {
	entries := rt.ClassicMenu.Visible(rt.classicMenuState())
	return wire.Frame{Opcode: classicmenu.OpMenu, Payload: classicmenu.EncodeMenu(entries)}
}

/*
================
Runtime.ClassicMenuEntryFrames

The menu a character entering the world gets. Without the menu nothing
is sent, so the native entry is unchanged.
================
*/
func (rt *Runtime) ClassicMenuEntryFrames(character *enterworld.Character) []enterworld.Packet {
	if character == nil || rt.ClassicMenu == nil {
		return nil
	}
	frame := rt.classicMenuFrame()
	packets := append([]enterworld.Packet{enterworld.NewPacket(frame.Opcode, frame.Payload)}, rt.ingameMacroEntryFrames()...)
	return append(packets, rt.autoAlchemyEntryFrames(character)...)
}

/*
================
Runtime.HandleClassicMenu

0x7FE0: the menu again, or one entry's page. A request the shard's menu
cannot answer (the menu off, a malformed body) is dropped without a word,
as the original drops what it does not know. An entry the player may not
see is answered with the fresh menu, so the stale line leaves the client.
================
*/
func (rt *Runtime) HandleClassicMenu(division string, character *enterworld.Character, payload []byte) OpResult {
	if character == nil || rt.ClassicMenu == nil {
		return OpResult{DiagnosticRefusal: "classic menu: the menu is off"}
	}
	if !rt.classicMenuRequests.Allow(character.Name, rt.Now()) {
		return OpResult{DiagnosticRefusal: "classic menu: request budget spent"}
	}
	operation, id, ok := classicmenu.DecodeRequest(payload)
	view := 0
	if !ok {
		// The view operation is one byte longer: an entry and one of its views.
		if id, view, ok = classicmenu.DecodeView(payload); ok {
			operation = classicmenu.RequestView
		} else if entryID, modeID, act := classicmenu.DecodeAct(payload); act {
			// The button of a lobby card: only an open lobby entry has cards.
			if entry, found := rt.ClassicMenu.Entry(entryID, rt.classicMenuState()); found && entry.Kind == classicmenu.KindBattleground {
				return OpResult{Frames: rt.classicMenuLobbyAct(division, character, entry, modeID)}
			}
			return OpResult{DiagnosticRefusal: "classic menu: act on an entry that is not the lobby"}
		} else {
			return OpResult{DiagnosticRefusal: "classic menu: malformed request"}
		}
	}
	if operation == classicmenu.RequestList {
		return OpResult{Frames: []wire.Frame{rt.classicMenuFrame()}}
	}
	state := rt.classicMenuState()
	entry, found := rt.ClassicMenu.Entry(id, state)
	if !found {
		return OpResult{Frames: []wire.Frame{rt.classicMenuFrame()}}
	}
	switch entry.Kind {
	case classicmenu.KindPage:
		if _, lines, ok := rt.ClassicMenu.Page(id, state); ok {
			lines = classicmenu.Fill(lines, rt.classicMenuValue)
			return OpResult{Frames: []wire.Frame{{Opcode: classicmenu.OpPage, Payload: classicmenu.EncodePage(entry, lines)}}}
		}
	case classicmenu.KindUniques:
		table := rt.classicMenuUniques(division)
		return OpResult{Frames: []wire.Frame{{Opcode: classicmenu.OpTable, Payload: classicmenu.EncodeTable(entry, table)}}}
	case classicmenu.KindEvents:
		table := rt.worldBossMenuRows(rt.classicMenuEvents(division), division, character)
		return OpResult{Frames: []wire.Frame{{Opcode: classicmenu.OpTable, Payload: classicmenu.EncodeTable(entry, table)}}}
	case classicmenu.KindRanking:
		table := rt.classicMenuRanking(division, character.Name, view)
		return OpResult{Frames: []wire.Frame{{Opcode: classicmenu.OpTable, Payload: classicmenu.EncodeTable(entry, table)}}}
	case classicmenu.KindBattleground:
		lobby := rt.classicMenuLobby(division, character, view)
		// The window is open now: it is sent the fresh cards when they change.
		rt.classicMenuLobbyWatch(division, character.Name, entry, lobby.Tab)
		return OpResult{Frames: []wire.Frame{{Opcode: classicmenu.OpLobby, Payload: classicmenu.EncodeLobby(entry, lobby)}}}
	}
	// A link is opened by the client alone; asking for it changes nothing.
	return OpResult{Frames: []wire.Frame{rt.classicMenuFrame()}}
}

/*
================
classicMenuMoment

A moment as a page prints it: the UTC time and how far away it is, "Nov 24
22:30 UTC (in 12 min)". A moment less than a minute away is "in under a
minute".
================
*/
func classicMenuMoment(at, now time.Time) string {
	stamp := at.UTC().Format(classicMenuTimeShape) + " UTC"
	left := at.Sub(now)
	switch {
	case left <= 0:
		return stamp
	case left < time.Minute:
		return stamp + " (in under a minute)"
	case left < time.Hour:
		return fmt.Sprintf("%s (in %d min)", stamp, int(left/time.Minute))
	case left < 48*time.Hour:
		return fmt.Sprintf("%s (in %d h %d min)", stamp, int(left/time.Hour), int(left%time.Hour/time.Minute))
	}
	return fmt.Sprintf("%s (in %d days)", stamp, int(left/(24*time.Hour)))
}

/*
================
Runtime.classicMenuValue

The value of one placeholder now (classicmenu/placeholder.go). Outside
the event every Christmas value is "none planned"; the entry that shows
them is hidden then anyway. A wave that lands in no field of this shard
is not promised, as the event's own notices do not promise it.
================
*/
func (rt *Runtime) classicMenuValue(name string) string {
	now := rt.Now()
	if !rt.Christmas.ActiveAt(now) {
		return classicMenuNothingPlanned
	}
	switch name {
	case classicmenu.PlaceholderChristmasEnd:
		return classicMenuMoment(rt.Christmas.EndsAt(), now)
	case classicmenu.PlaceholderChristmasSnow:
		if rt.Christmas.SnowingAt(now) {
			return fmt.Sprintf(classicMenuSnowingNow, classicMenuMoment(rt.Christmas.SnowEndsAt(now), now))
		}
		if at, ok := rt.Christmas.NextSnowfall(now); ok {
			return fmt.Sprintf(classicMenuNextSnow, classicMenuMoment(at, now))
		}
		return classicMenuNoSnow
	case classicmenu.PlaceholderChristmasKnights:
		if wave, ok := rt.Christmas.NextWave(now, progression.ChristmasKnights); ok && rt.Monsters != nil {
			if areas := rt.christmasWaveAreas(wave); areas != "" {
				return fmt.Sprintf(classicMenuKnights, classicMenuMoment(wave.At, now), areas)
			}
		}
	case classicmenu.PlaceholderChristmasPrincess:
		if wave, ok := rt.Christmas.NextWave(now, progression.ChristmasPrincess); ok && rt.Monsters != nil {
			if rt.christmasWaveAreas(wave) != "" {
				return classicMenuMoment(wave.At, now)
			}
		}
	}
	return classicMenuNothingPlanned
}
