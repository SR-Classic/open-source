package action

import (
	"testing"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/fortress"
	"opensro.online/server/internal/game/world/instance"
)

/*
================
TestCaptureSendsAttackersOutToTheFortressTeleporter

Port-only (SRO_SR_CLASSIC_FORTRESS_CAPTURE_EXPELS): with the switch on the
old owner leaves the fortress world at the capture for one of the field's
teleporters into that fortress; the breaker stays.
Off, the old owner is reset inside (TestCaptureResetsAttackersToTheFortressGate).
================
*/
func TestCaptureSendsAttackersOutToTheFortressTeleporter(t *testing.T) {
	rt, c, clock, _ := captureFixture(t)
	rt.FortressClassic.CaptureExpels = true
	now := clock.NowMs()
	jangan := uint32(0)
	for _, record := range rt.Fortresses.Records(testDivision) {
		if record.CodeName == "FORTRESS_JANGAN" {
			jangan = record.ID
		}
	}
	rt.FortressWarChanged(testDivision, now, true)
	rt.Fortresses.SetPeriod(testDivision, fortress.PeriodWar, true)
	rt.Fortresses.Occupy(testDivision, jangan, 7)
	rt.Fortresses.SetApplication(testDivision, jangan, 9, fortress.RequestAttack, true)
	breaker := int64(9)
	c.GuildID = &breaker
	old := seatAtTheStone(t, rt, c, 41, "OldHolder", 7)
	rt.PushCharacterFrames = func(string, string, []wire.Frame) {}
	rt.FortressList = func(int64) []byte { return []byte{0} }
	rt.WarGuilds = func(fortress.Record) []byte { return []byte{0x10} }
	rt.RevivalRoll = func() (uint32, error) { return 0, nil }

	killStructure(t, rt, c, structureKindGuardTower, now)
	killStructure(t, rt, c, structureKindFortStone, now+1000)

	inside := func(x *enterworld.Character) bool {
		return x.World.PackedInstance != nil && instance.ID(*x.World.PackedInstance) == instance.Pack(2, 1)
	}
	if record, _ := rt.Fortresses.Get(testDivision, jangan); record.Holder() != 9 {
		t.Fatalf("after the stone fell %+v", record)
	}
	if !inside(c) {
		t.Fatal("the breaker left the fortress")
	}
	if inside(old) {
		t.Fatal("the old owner is still inside the fortress world")
	}
	regions := map[int64]bool{}
	for _, d := range rt.portals.destinations {
		if d.fortressGate && d.siegeFortress == "FORTRESS_JANGAN" {
			regions[int64(d.spawn.RegionID)] = true
		}
	}
	if len(regions) == 0 {
		t.Fatal("the field has no teleporter into the Jangan fortress")
	}
	if old.World.Spawn == nil || old.World.Spawn.RegionID == nil || !regions[*old.World.Spawn.RegionID] {
		t.Fatalf("the old owner did not land at a fortress teleporter: %+v", old.World.Spawn)
	}
}

/*
================
TestFortressWarBarsBerserkAndRidingOnlyWithItsSwitch

Port-only: each bar needs its switch, a fortress world and a running war.
================
*/
func TestFortressWarBarsBerserkAndRidingOnlyWithItsSwitch(t *testing.T) {
	rt, c, _ := fortressFixtureWithClock(t, testFieldFortGate)
	enterFortress(t, rt, c)
	if rt.Fortresses == nil {
		rt.Fortresses = fortress.New([]fortress.Catalog{{ID: 1}})
	}
	if rt.fortressBarsBerserk(testDivision, c) || rt.fortressBarsRiding(testDivision, c) {
		t.Fatal("barred with the switches off")
	}
	rt.FortressClassic = FortressClassicRules{NoRiding: true, NoBerserk: true}
	if rt.fortressBarsBerserk(testDivision, c) || rt.fortressBarsRiding(testDivision, c) {
		t.Fatal("barred outside a war")
	}
	rt.Fortresses.SetPeriod(testDivision, fortress.PeriodWar, true)
	if !rt.fortressBarsBerserk(testDivision, c) || !rt.fortressBarsRiding(testDivision, c) {
		t.Fatal("not barred inside the war")
	}
	c.World.PackedInstance = nil
	if rt.fortressBarsBerserk(testDivision, c) || rt.fortressBarsRiding(testDivision, c) {
		t.Fatal("barred outside the fortress world")
	}
}

/*
================
TestStoneStandingsLineAndPacing

The line names the leading guilds by share; the ledger hands a fortress
out once per change and not before its last line is ten seconds old.
================
*/
func TestStoneStandingsLineAndPacing(t *testing.T) {
	names := func(guild int64) string {
		return map[int64]string{7: "Holders", 9: "Raiders", 11: "Friends", 12: "Late"}[guild]
	}
	rows := []stoneDamageRow{{guild: 7, damage: 100}, {guild: 9, damage: 600}, {guild: 0, damage: 50}, {guild: 11, damage: 250}}
	if got := stoneStandingsLine(rows, 0, names); got != "Raiders 60%, Friends 25%, Holders 10%" {
		t.Fatalf("shares of the damage = %q", got)
	}
	// Against the heart's life the shares say how far it is from falling.
	rows = []stoneDamageRow{{guild: 7, damage: 100}, {guild: 9, damage: 600}, {guild: 0, damage: 50}, {guild: 11, damage: 250}}
	if got := stoneStandingsLine(rows, 2000, names); got != "Raiders 30%, Friends 12%, Holders 5%" {
		t.Fatalf("shares of the heart's life = %q", got)
	}
	if got := stoneStandingsLine(nil, 2000, names); got != "" {
		t.Fatalf("no damage told %q", got)
	}
	var ledger fortressStoneDamage
	key := stoneDamageKey{testDivision, 1}
	ledger.credit(key, 9, 10)
	if due := ledger.standings(20000, stoneStandingsEveryMs); len(due[key]) != 1 {
		t.Fatalf("first standings = %+v", due)
	}
	if due := ledger.standings(20300, stoneStandingsEveryMs); len(due) != 0 {
		t.Fatalf("told again without a hit: %+v", due)
	}
	ledger.credit(key, 7, 5)
	if due := ledger.standings(20900, stoneStandingsEveryMs); len(due) != 0 {
		t.Fatalf("told inside the pause: %+v", due)
	}
	if due := ledger.standings(30000, stoneStandingsEveryMs); len(due[key]) != 2 {
		t.Fatalf("after the pause = %+v", due)
	}
}
