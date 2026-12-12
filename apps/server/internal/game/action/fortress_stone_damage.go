/*
===========================================================================

fortress_stone_damage.go - the fort stone's damage per guild, kept at hit time

The reference server credits every basic-attack hit a player lands on a
fort stone to the guild the player is in at that moment, one row per
guild in the fortress's stone-damage list, appended at the guild's first
hit. When the stone breaks, the top guild is the row with strictly
greater damage in list order, starting from 0: a tie keeps the guild that
hit first, a stone no player damaged answers guild 0, and guild 0 (the
guildless) is a row like any other.

The ledger lives in memory only: a war a restart cuts short is settled
at boot (#4977), so nothing here is saved.

===========================================================================
*/
package action

import (
	"sync"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

/*
================
stoneDamageKey
================
*/
type stoneDamageKey struct {
	division string
	fortress uint32
}

/*
================
stoneDamageRow

One guild's damage on the stone. Natively a dword, so it wraps.
================
*/
type stoneDamageRow struct {
	guild  int64
	damage uint32
}

/*
================
fortressStoneDamage

Each fortress's rows, in first-hit order.
================
*/
type fortressStoneDamage struct {
	mu   sync.Mutex
	rows map[stoneDamageKey][]stoneDamageRow
	// changed marks a fortress whose rows moved since its last standings
	// line; toldAtMs is when that line went out (fortress_classic.go).
	changed  map[stoneDamageKey]bool
	toldAtMs map[stoneDamageKey]int64
	// life is each fortress heart's full hit points as last struck, the
	// measure a guild's share is told against.
	life map[stoneDamageKey]uint32
}

/*
================
fortressStoneDamage.credit
================
*/
func (l *fortressStoneDamage) credit(key stoneDamageKey, guild int64, damage uint32) {
	l.creditOf(key, guild, damage, 0)
}

/*
================
fortressStoneDamage.creditOf

credit, also noting the heart's full hit points (0 leaves the last note).
================
*/
func (l *fortressStoneDamage) creditOf(key stoneDamageKey, guild int64, damage, life uint32) {
	if damage == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if life != 0 {
		if l.life == nil {
			l.life = map[stoneDamageKey]uint32{}
		}
		l.life[key] = life
	}
	if l.rows == nil {
		l.rows = map[stoneDamageKey][]stoneDamageRow{}
	}
	if l.changed == nil {
		l.changed = map[stoneDamageKey]bool{}
	}
	l.changed[key] = true
	rows := l.rows[key]
	for i := range rows {
		if rows[i].guild == guild {
			rows[i].damage += damage
			return
		}
	}
	l.rows[key] = append(rows, stoneDamageRow{guild: guild, damage: damage})
}

/*
================
fortressStoneDamage.standings

Every fortress whose rows moved since its last standings line and whose
line is at least everyMs old, with a copy of its rows; each is marked told
at nowMs.
================
*/
func (l *fortressStoneDamage) lifeOf(key stoneDamageKey) uint32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.life[key]
}

func (l *fortressStoneDamage) standings(nowMs, everyMs int64) map[stoneDamageKey][]stoneDamageRow {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out map[stoneDamageKey][]stoneDamageRow
	for key := range l.changed {
		if nowMs-l.toldAtMs[key] < everyMs {
			continue
		}
		if out == nil {
			out = map[stoneDamageKey][]stoneDamageRow{}
		}
		out[key] = append([]stoneDamageRow(nil), l.rows[key]...)
		delete(l.changed, key)
		if l.toldAtMs == nil {
			l.toldAtMs = map[stoneDamageKey]int64{}
		}
		l.toldAtMs[key] = nowMs
	}
	return out
}

/*
================
fortressStoneDamage.take

The top guild, and the fortress's rows cleared: the stone's break and
the war's end both start the next count from nothing.
================
*/
func (l *fortressStoneDamage) take(key stoneDamageKey) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	rows := l.rows[key]
	delete(l.rows, key)
	delete(l.changed, key)
	var best int64
	var most uint32
	for _, row := range rows {
		if row.damage > most {
			best, most = row.guild, row.damage
		}
	}
	return best
}

/*
================
creditStoneHit

A committed basic-attack hit on a fort stone, credited to the attacker's
guild as it is now. Called inside the attacker's character door, so it
reads only the character, never the guild store.
================
*/
func (rt *Runtime) creditStoneHit(division string, attacker *enterworld.Character, target monster.Instance, committed []simulation.MonsterDamageResult) {
	if !target.Ref.Structure || target.Ref.TypeID4 != structureKindFortStone {
		return
	}
	record, _, ok := rt.structureFortress(division, target)
	if !ok {
		return
	}
	var guild int64
	if attacker.GuildID != nil {
		guild = *attacker.GuildID
	}
	var damage uint32
	for _, hit := range committed {
		if hit.BeforeHP > 0 {
			damage += hit.Damage
		}
	}
	rt.fortressStoneDamage.creditOf(stoneDamageKey{division, record.ID}, guild, damage, target.EffectiveMaxHP())
}
