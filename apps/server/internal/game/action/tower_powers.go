/*
===========================================================================

tower_powers.go - the Tower of Death's power-ups: the Survival Arena's, one to one

Port-only, not native ("the power-ups as they were in
the other arena, one to one"; the classes differ so much that the mode is
meant to feel overpowered for everyone, and luck takes the blame). The
power-ups themselves are the Survival Arena's and stay in its files
(sookarena_powerups.go, sookarena_reflect.go, sookarena_transfer.go): the
eggs on the floor, what each one does, how long it lasts and the timers on
the player's screen. Nothing of them is copied here.

What this file owns is the seam. A climb holds a run of the arena's kind
that carries nothing but its power-ups (the deadlines, the eggs on the
floor, the fire pit); powerRun answers it wherever the arena's code asks
whose power-up this is, so a pick-up, a damage surge or a mirror shell
works inside a climb exactly as inside the arena. The climb's tick drops
an egg for every few kills, as the arena does, and keeps the eggs and the
timers running. The tower needs none of this from a running arena: with
the Survival Arena switched off the power-ups still work.

===========================================================================
*/
package action

import (
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/simulation"
)

// towerPowerupKills is how many kills drop one power-up: the Survival
// Arena's own rhythm (reward_group.go, "Kills%5").
const towerPowerupKills = 5

// towerPowerupItem is the shard's own item a power-up of the tower lies on
// the floor as (another look than the arena's egg). It
// is the egg's row under an own name and model in the shard's item table,
// so it behaves as the egg does; only its look and its name differ.
const towerPowerupItem = "ITEM_ETC_TOWER_POWERUP"

/*
================
Runtime.powerupItem

The item a power-up of run lies on the floor as: the tower's own inside a
climb when the shard has it, the arena's egg everywhere else.
================
*/
func (rt *Runtime) powerupItem(run *sookArenaRun) string {
	if climb := rt.towerPopulation(run.division, run.lease); climb != nil && climb.powers == run && rt.tower.powerupItem != "" {
		return rt.tower.powerupItem
	}
	return sookEgg
}

/*
================
newTowerPowers

The carrier of a climb's power-ups: a run of the arena's kind in the
climb's own world, with no programme of its own. It is never on the
arena's books, so nothing of the arena (stages, chests, the daily entry)
ever sees it.
================
*/
func newTowerPowers(run *towerRun, c *enterworld.Character) *sookArenaRun {
	return &sookArenaRun{division: run.division, name: run.name, ownerID: c.ID, lease: run.lease, center: run.center,
		bossPowerups: map[uint32]bool{}}
}

/*
================
Runtime.powerRun

Whose power-ups c holds: the Survival Arena run he is inside, or the
carrier of his climb in the Tower of Death, or nil.
================
*/
func (rt *Runtime) powerRun(division string, c *enterworld.Character) *sookArenaRun {
	if run := rt.sookRun(division, c); run != nil {
		return run
	}
	if climb := rt.towerRunOf(division, c); climb != nil {
		return climb.powers
	}
	return nil
}

/*
================
Runtime.powerResolve

The ground point for a power-up near c. Both modes resolve through the
same event navigation; the tower's is asked when the arena is off.
================
*/
func (rt *Runtime) powerResolve(c *enterworld.Character, at simulation.Spawn) (simulation.Spawn, bool) {
	if rt.sookArena != nil {
		return rt.sookArena.resolve(c, at)
	}
	if rt.tower != nil {
		return rt.tower.resolve(c, at)
	}
	return at, false
}

/*
================
Runtime.noteTowerKill

One monster of the climb died: every few kills the climb is owed a
power-up. Called inside the kill's settlement; the egg itself is dropped
by the climb's next tick, outside it.
================
*/
func (rt *Runtime) noteTowerKill(run *towerRun) {
	if run.powers != nil && run.program.Kills%towerPowerupKills == 0 {
		run.powers.powerupsOwed++
	}
}

/*
================
Runtime.tickTowerPowers

One tick of a climb's power-ups: the fire pit burns, an owed egg drops,
eggs past their time vanish, and a power-up that ran out takes its timer
off the player's screen. Returns the frames for the player.
================
*/
func (rt *Runtime) tickTowerPowers(run *towerRun, c *enterworld.Character, now int64) []wire.Frame {
	powers := run.powers
	if powers == nil {
		return nil
	}
	rt.tickSookFirePit(powers, c, now)
	if powers.powerupsOwed > 0 {
		powers.sequence = run.sequence
		rt.spawnSookPowerup(powers, c, now)
		powers.powerupsOwed--
	}
	rt.expireSookProps(powers, now)
	frames := sookPowerEnds(powers, now, false)
	if len(frames) > 0 {
		// A power-up that ended may have been the speed: tell the client.
		frames = append(frames, rt.refreshMovementEffects(run.division, c, now)...)
	}
	return frames
}

/*
================
Runtime.towerAmbush

The bad egg's ambush inside a climb: up to count more monsters of the
floor being played, at the floor's strength. They are extra: the floor's
own count is not spent on them. Returns how many stand.
================
*/
func (rt *Runtime) towerAmbush(run *towerRun, c *enterworld.Character, count int, now int64) int {
	floor, known := rt.tower.floors.Floor(run.program.Floor)
	if !known {
		return 0
	}
	spawned := 0
	for range count {
		if rt.spawnTowerMonster(run, c, floor, now) {
			spawned++
		}
	}
	return spawned
}
