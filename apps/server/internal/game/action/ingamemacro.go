/*
===========================================================================

ingamemacro.go - the shard's Ingame Macro on the gameplay plane

Port-only, not native (game/ingamemacro, SRO_SR_CLASSIC_INGAME_MACRO). The
macro runs in the client; the shard says whether it offers one and where
a player may run it.

The word that there is a macro reaches a client through the shard's menu:
the macro's own table (ingamemacro.TableFile) brings the menu its macro
entry, and only while the setting is on, so with the setting off no client
is ever told there is a macro and no table is read.

Where it may run is the shard's to judge. A client asks before it starts
its macro (0x7FE7) and is answered with a yes, or a no and the reason. The
shard keeps who runs one and looks at each of them once a second: a player
who leaves the allowed ground, puts on a job suit or a PvP cape, or enters
a game mode is told to stop, with the reason. A client that never asks is
not held by this; every press it sends is still judged like a hand's.

The rules: never in a job suit, never in a PvP cape, never in a world of
its own (the Tower, a team match, an arena run), and only on the ground
the rule table allows (ingamemacro.RuleTableFile).

===========================================================================
*/
package action

import (
	"fmt"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/ingamemacro"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// The reasons a player reads when his macro may not run.
const (
	ingameMacroNoJobSuit = "The Ingame Macro cannot run while you wear a job suit."
	ingameMacroNoCape    = "The Ingame Macro cannot run while you wear a PvP cape."
	ingameMacroNoMode    = "The Ingame Macro cannot run in this game mode."
	ingameMacroNoArea    = "The Ingame Macro is not allowed in this area."
)

// ingameMacroCheckMs is how often a running macro's player is looked at.
const ingameMacroCheckMs = 1000

/*
================
ingameMacroRun

One player whose client runs a macro the shard allowed.
================
*/
type ingameMacroRun struct {
	division  string
	name      string
	nextCheck int64
}

/*
================
Runtime.ConfigureIngameMacro

Reads the setting and, when it is on, the macro's tables (the table of
the skill lists may be missing: skills.go). Off never
reads them. It fails on a malformed value or table, and when the macro is
on without the menu that offers it: the macro would then be on in name
only. Call it after ConfigureClassicMenu.
================
*/
func (rt *Runtime) ConfigureIngameMacro(dir string) error {
	enabled, err := ingamemacro.EnabledFromEnv()
	if err != nil || !enabled {
		return err
	}
	if rt.ClassicMenu == nil {
		return fmt.Errorf("%s is on but the shard's menu is off (%s): the menu offers the macro",
			ingamemacro.EnvIngameMacro, classicmenu.EnvClassicMenu)
	}
	offer, err := ingamemacro.Load(dir, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rules, err := ingamemacro.LoadRules(dir, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	if err := rt.ClassicMenu.AddIngameMacro(offer.Entry, offer.Order, offer.Title, offer.Icon); err != nil {
		return fmt.Errorf("%s: %w", ingamemacro.TableFile, err)
	}
	skills, err := ingamemacro.LoadSkills(dir, enterworld.ReadTextdataFile)
	if err != nil {
		return err
	}
	rt.ingameMacro = true
	rt.ingameMacroRules = rules
	rt.ingameMacroSkillCount = len(skills)
	if skills != nil {
		rt.ingameMacroSkills = ingamemacro.EncodeSkills(skills)
	}
	return nil
}

/*
================
Runtime.IngameMacroSkillCount

How many skills the table of the macro's lists names; 0 without the table.
================
*/
func (rt *Runtime) IngameMacroSkillCount() int {
	return rt.ingameMacroSkillCount
}

/*
================
Runtime.ingameMacroEntryFrames

What a character entering the world is told about the macro beside its
menu line: the table of its skill lists (0x3FEB), when the shard has one.
================
*/
func (rt *Runtime) ingameMacroEntryFrames() []enterworld.Packet {
	if !rt.ingameMacro || rt.ingameMacroSkills == nil {
		return nil
	}
	return []enterworld.Packet{enterworld.NewPacket(ingamemacro.OpSkills, rt.ingameMacroSkills)}
}

/*
================
Runtime.IngameMacroOn
================
*/
func (rt *Runtime) IngameMacroOn() bool {
	return rt.ingameMacro
}

/*
================
Runtime.ingameMacroRefusal

Why c may not run a macro now, in words he reads, or "" when he may.
================
*/
func (rt *Runtime) ingameMacroRefusal(division string, c *enterworld.Character, now int64) string {
	switch {
	case wearsJobSuit(c, rt.deps.ItemReferences()):
		return ingameMacroNoJobSuit
	case rt.inFreeBattle(c):
		return ingameMacroNoCape
	case domain.CharacterWorldInstance(c) != domain.DefaultWorldInstance,
		rt.teamMatchHolds(division, c), rt.towerHolds(division, c):
		return ingameMacroNoMode
	}
	region := rt.liveSpawn(simulation.WorldKey(division, c.Name), c, now).RegionID
	if !rt.ingameMacroRules.Allows(region) {
		return ingameMacroNoArea
	}
	return ""
}

/*
================
ingameMacroState

The 0x3FE7 frame.
================
*/
func ingameMacroState(running bool, reason string) wire.Frame {
	return wire.Frame{Opcode: ingamemacro.OpState, Payload: ingamemacro.EncodeState(running, reason)}
}

/*
================
Runtime.HandleIngameMacro

0x7FE7: a player asks to start his macro, or says it ended. A request the
shard cannot answer (the macro off, a malformed body) is dropped without a
word, as the original drops what it does not know. A start is answered
with a yes or with the reason for the no; an end is not answered.
================
*/
func (rt *Runtime) HandleIngameMacro(division string, c *enterworld.Character, payload []byte) OpResult {
	if c == nil || !rt.ingameMacro {
		return OpResult{DiagnosticRefusal: "ingame macro: the macro is off"}
	}
	word, ok := ingamemacro.DecodeRequest(payload)
	if !ok {
		return OpResult{DiagnosticRefusal: "ingame macro: malformed request"}
	}
	key := simulation.WorldKey(division, c.Name)
	if word == ingamemacro.RequestStop {
		rt.ingameMacroRuns.Delete(key)
		return OpResult{}
	}
	now := rt.Now().UnixMilli()
	if reason := rt.ingameMacroRefusal(division, c, now); reason != "" {
		rt.ingameMacroRuns.Delete(key)
		return OpResult{Frames: []wire.Frame{ingameMacroState(false, reason)}}
	}
	rt.ingameMacroRuns.Store(key, &ingameMacroRun{division: division, name: c.Name, nextCheck: now + ingameMacroCheckMs})
	return OpResult{Frames: []wire.Frame{ingameMacroState(true, "")}}
}

/*
================
Runtime.advanceIngameMacro

The tick's look at every player whose macro runs, each once a second: one
who left the world is forgotten, and one who may no longer run a macro is
told to stop, with the reason, and forgotten.
================
*/
func (rt *Runtime) advanceIngameMacro(now int64) {
	if !rt.ingameMacro {
		return
	}
	rt.ingameMacroRuns.Range(func(key, value any) bool {
		run := value.(*ingameMacroRun)
		if now < run.nextCheck {
			return true
		}
		run.nextCheck = now + ingameMacroCheckMs
		unlock := rt.lockDivision(run.division)
		defer unlock()
		c := rt.findCharacter(run.division, run.name)
		if c == nil {
			rt.ingameMacroRuns.Delete(key)
			return true
		}
		if _, present := rt.EntryPopulationLease(run.division, run.name); !present {
			rt.ingameMacroRuns.Delete(key)
			return true
		}
		reason := rt.ingameMacroRefusal(run.division, c, now)
		if reason == "" {
			return true
		}
		rt.ingameMacroRuns.Delete(key)
		if rt.PushCharacterFrames != nil {
			rt.PushCharacterFrames(run.division, run.name, []wire.Frame{ingameMacroState(false, reason)})
		}
		return true
	})
}
