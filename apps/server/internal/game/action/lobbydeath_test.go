/*
===========================================================================

lobbydeath_test.go - a death inside a match the lobby started costs nothing

===========================================================================
*/
package action

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/pk"
	"opensro.online/server/internal/game/world/monster"
)

/*
================
TestLobbyMatchDeathCostsNothing

Port-only, not native (the lobby modes' "no consequences" rule): inside a
match the lobby started no death runs the experience penalty, whoever or
whatever dealt the blow - an opponent, a team mate's stray hit, a monster.
With the lobby off the same deaths cost what the game charges, so the
game's own clock-started flag war is unchanged.
================
*/
func TestLobbyMatchDeathCostsNothing(t *testing.T) {
	r := newTeamMatchRig(t)
	r.start(t)
	victim := r.players[0]
	applied := 0
	r.rt.ApplyDeathPenalty = func(*enterworld.Character, pk.DeathPenalty) ([]wire.Frame, bool) {
		applied++
		return nil, true
	}
	beast := monster.Instance{Ref: monster.MonsterRef{Codename: "MOB_TEST", Level: 60, MaxHP: 100}}
	killers := []deathKiller{{monster: &beast}}
	for _, other := range r.players[1:] {
		killers = append(killers, deathKiller{player: other})
	}
	if !r.rt.lobbyMatchHolds(testDivision, victim) {
		t.Fatal("the victim is not inside the lobby's match")
	}
	for index, killer := range killers {
		cost := r.rt.settleDeathCostInDoor(testDivision, victim, killer, r.now.UnixMilli())
		if applied != 0 || len(cost.actor) != 0 || len(cost.public) != 0 {
			t.Fatalf("killer %d: the penalty ran %d times, cost %+v", index, applied, cost)
		}
	}

	// The lobby off: the very same deaths are the game's own again.
	r.rt.BattlegroundOn = false
	if r.rt.lobbyMatchHolds(testDivision, victim) {
		t.Fatal("with the lobby off no match is the lobby's")
	}
	r.rt.settleDeathCostInDoor(testDivision, victim, killers[0], r.now.UnixMilli())
	if applied == 0 {
		t.Fatal("with the lobby off a monster's kill must cost experience")
	}
	if r.rt.lobbyMatchHolds(testDivision, nil) {
		t.Fatal("nobody holds no match")
	}
}
