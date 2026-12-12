/*
===========================================================================

fortress_siege_objects_test.go - a summoned siege object's registry row

A tablet summon registers its object's row; the object's death
releases it (the tick drains the exit) and its guild's dismissal
releases it in place (#5094). The rows live in memory only, so a
restart has nothing to stand back up.

===========================================================================
*/
package action

import (
	"bytes"
	"testing"

	"opensro.online/server/internal/domain"
	"opensro.online/server/internal/game/siege"
)

/*
================
storedSiegeRows

The registry's siege-object rows for the test division.
================
*/
func storedSiegeRows(t *testing.T, rt *Runtime) []domain.FortressSiegeObjectRecord {
	t.Helper()
	rt.fortressPersistMu.Lock()
	defer rt.fortressPersistMu.Unlock()
	var rows []domain.FortressSiegeObjectRecord
	for key, row := range rt.siegeObjects {
		if key.division == testDivision {
			rows = append(rows, row)
		}
	}
	return rows
}

/*
================
TestSiegeTabletSummonStoresItsRow

The summon writes the object's row (its fortress, gid, monster and
guild); the monster's death releases it once the tick drains the exit.
================
*/
func TestSiegeTabletSummonStoresItsRow(t *testing.T) {
	rt, c, jangan := siegeTabletFixture(t)
	if out := useTablet(rt, c, jangan, testTabletAt); itemUseRefused(out) {
		t.Fatalf("the tablet was refused: %+v", out.Frames)
	}
	summoned := tabletMonsters(rt, c)
	if len(summoned) != 1 {
		t.Fatalf("%d tablet monsters stand, want 1", len(summoned))
	}
	rows := storedSiegeRows(t, rt)
	if len(rows) != 1 {
		t.Fatalf("%d stored rows, want 1", len(rows))
	}
	row := rows[0]
	if row.FortressID != jangan || row.GID != summoned[0].Gid || row.GuildID != 77 || row.Codename != testTabletGroup {
		t.Fatalf("stored row %+v for monster gid %d in fortress %d", row, summoned[0].Gid, jangan)
	}
	if !rt.Monsters.Defeat(testDivision, summoned[0].Gid, rt.Now()) {
		t.Fatal("the monster's death was refused")
	}
	rt.advanceSiegeObjects(rt.Now().UnixMilli())
	if rows := storedSiegeRows(t, rt); len(rows) != 0 {
		t.Fatalf("the death left stored rows %+v", rows)
	}
}

/*
================
TestSiegeDismissalReleasesTheSummonedObject

The native dismissal (0x16) against a standing tablet monster, in its
refusal order: an unknown fortress answers 3, another guild's object
0x282C, a sub-commander 0x282E; the commander of the object's guild
releases it, and the monster and its stored row are gone.
================
*/
func TestSiegeDismissalReleasesTheSummonedObject(t *testing.T) {
	rt, c, jangan := siegeTabletFixture(t)
	if out := useTablet(rt, c, jangan, testTabletAt); itemUseRefused(out) {
		t.Fatalf("the tablet was refused: %+v", out.Frames)
	}
	actor := tabletMonsters(rt, c)[0]
	refused := func(code uint8) []byte { return []byte{siege.ActionDismiss, 2, code} }
	if got := dismantle(rt, c, siege.ActionDismiss, actor.Gid, jangan+100); !bytes.Equal(got, refused(fortressErrInvalid)) {
		t.Fatalf("unknown fortress: % x", got)
	}
	joinSiegeGuild(rt, c, 78, fortressRoleCommander)
	if got := dismantle(rt, c, siege.ActionDismiss, actor.Gid, jangan); !bytes.Equal(got, refused(fortressErrNotOwnGuild)) {
		t.Fatalf("another guild's object: % x", got)
	}
	joinSiegeGuild(rt, c, 77, fortressRoleSubCommander)
	if got := dismantle(rt, c, siege.ActionDismiss, actor.Gid, jangan); !bytes.Equal(got, refused(fortressErrDismissRole)) {
		t.Fatalf("a sub-commander: % x", got)
	}
	if _, stands := rt.Monsters.Get(testDivision, actor.Gid); !stands {
		t.Fatal("a refused dismissal removed the monster")
	}
	joinSiegeGuild(rt, c, 77, fortressRoleCommander)
	if got := dismantle(rt, c, siege.ActionDismiss, actor.Gid, jangan); !bytes.Equal(got, []byte{siege.ActionDismiss, 1}) {
		t.Fatalf("the commander's dismissal answered % x", got)
	}
	if _, stands := rt.Monsters.Get(testDivision, actor.Gid); stands {
		t.Fatal("the dismissed monster still stands")
	}
	if rows := storedSiegeRows(t, rt); len(rows) != 0 {
		t.Fatalf("the dismissal left stored rows %+v", rows)
	}
}
