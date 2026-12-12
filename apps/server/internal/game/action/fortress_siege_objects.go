/*
===========================================================================

fortress_siege_objects.go - the registry of summoned siege objects

A summoned siege object (a fortress guard, a tablet monster, a flag)
is registered when it is raised and released when it leaves the world:
its countdown expiring, its death and its guild's dismissal each end
in the same removal (simulation.Defeat), which reports the exit
(TakeSiegeObjectExits) for this owner to answer by dropping the row.
An object whose population retires without that removal is reconciled
the same way. A restart stands none of them back up: a siege object
lives only while it stands (its lifetime is memory-only).

SR:Classic keeps the rows in memory only. OpenSRO also writes each row
to a fortress_siege_objects table that no boot path and no rule ever
reads back; leaving that table out keeps the database layout as it is.

The registry (Runtime.siegeObjects) says which row each live gid
answers to. It is guarded by fortressPersistMu, with the structure
rows it is kept beside.

===========================================================================
*/
package action

import (
	"opensro.online/server/internal/domain"
)

/*
================
siegeObjectKey

One standing siege object's registry key: its division and gid.
================
*/
type siegeObjectKey struct {
	division string
	gid      uint32
}

/*
================
storeSiegeObject

Registers a just-raised siege object's row under its gid.
================
*/
func (rt *Runtime) storeSiegeObject(division string, record domain.FortressSiegeObjectRecord) {
	rt.fortressPersistMu.Lock()
	defer rt.fortressPersistMu.Unlock()
	rt.registerSiegeObjectLocked(division, record)
}

/*
================
registerSiegeObjectLocked

The caller holds fortressPersistMu.
================
*/
func (rt *Runtime) registerSiegeObjectLocked(division string, record domain.FortressSiegeObjectRecord) {
	if rt.siegeObjects == nil {
		rt.siegeObjects = map[siegeObjectKey]domain.FortressSiegeObjectRecord{}
	}
	rt.siegeObjects[siegeObjectKey{division, record.GID}] = record
}

/*
================
deleteSiegeObjectRow

Releases one standing object's stored row, by gid. An object no
registry knows has no row to release.
================
*/
func (rt *Runtime) deleteSiegeObjectRow(division string, gid uint32) {
	rt.fortressPersistMu.Lock()
	defer rt.fortressPersistMu.Unlock()
	rt.deleteSiegeObjectRowLocked(division, gid)
}

/*
================
deleteSiegeObjectRowLocked

The caller holds fortressPersistMu.
================
*/
func (rt *Runtime) deleteSiegeObjectRowLocked(division string, gid uint32) {
	delete(rt.siegeObjects, siegeObjectKey{division, gid})
}

/*
================
advanceSiegeObjects

Releases the stored rows of the siege objects that left since the
last tick: every Defeat exit (a death, a countdown, a dismissal that
did not release its own row first) and every registered object whose
population retired without one.
================
*/
func (rt *Runtime) advanceSiegeObjects(nowMs int64) {
	if rt.Monsters == nil {
		return
	}
	exits := rt.Monsters.TakeSiegeObjectExits()
	rt.fortressPersistMu.Lock()
	defer rt.fortressPersistMu.Unlock()
	for _, exit := range exits {
		rt.deleteSiegeObjectRowLocked(exit.Division, exit.GID)
	}
	for key := range rt.siegeObjects {
		if _, stands := rt.Monsters.Get(key.division, key.gid); !stands {
			rt.deleteSiegeObjectRowLocked(key.division, key.gid)
		}
	}
}
