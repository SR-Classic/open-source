/*
===========================================================================

empire_test.go - the Empire's adapter: both settings

Off, nothing of the Empire touches the game. On, a caravan is paid for
and entered, walks its route by the clock with or without a body, pays its
owner on arrival even when he is offline, and a body killed by a thief
drops the goods as loot only thieves can take and pays nothing.

===========================================================================
*/
package action

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/empire"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
)

// The fixture's road lies in the region the fixture's characters stand
// in: West (where they stand) to Mid is 100 units of walking, a ferry of
// 10 seconds and 100 more units; Mid to East is 400 units. The caravan
// walks 10 units a second, a trade good costs 1000.
const (
	empireTestActor = "MOB_TEST_CARAVAN"
	empireTestCamel = "MOB_TEST_CAMEL"
	empireTestRef   = 300
	empireTestSpeed = 10
	empireTestPrice = 1000
	empireTestGold  = 1_000_000
)

var empireTestRows = []string{
	"1|SETTING|fee|500",
	"1|SETTING|min_level|1",
	"1|SETTING|caravans_on_road|3",
	"1|SETTING|sight|1500",
	"1|SETTING|recovery_permille|100",
	"1|SETTING|recovery_step_seconds|5",
	"1|SETTING|recovery_delay_seconds|10",
	"1|SETTING|field_units_per_hour|100",
	"1|SETTING|field_storage_hours|4",
	"1|SETTING|field_interval_minutes|60",
	"1|SETTING|field_pay_percent|30",
	"1|SETTING|field_pay_floor_percent|10",
	"1|SETTING|market_glut_percent|10",
	"1|SETTING|coins_per_day|2",
	"1|SETTING|coin_stacks|2",
	"1|SETTING|coin_bounty_min|1000",
	"1|SETTING|suit_gold_line|0",
	"1|FIELD|1|700",
	"1|FIELD|2|2100",
	"1|STAR|1|10|10",
	"1|STAR|5|50|20",
	"1|TOWN|WEST|West|NPC_SR_CLASSIC_EMPIRE_CH|GOODS_W",
	"1|TOWN|MID|Mid|NPC_SR_CLASSIC_EMPIRE_WC|GOODS_M",
	"1|TOWN|EAST|East|NPC_SR_CLASSIC_EMPIRE_KT|GOODS_E",
	"1|ROUTE|WEST|MID|1|Ferry road|100|W-M-FERRY",
	"1|ROUTE|WEST|MID|2|Long road|120|W-M-LONG",
	"1|ROUTE|MID|EAST|1|Hill road|150|M-E",
	"1|ROUTE|WEST|EAST|1|Main road|250|W-M-FERRY,M-E",
	"1|ROUTE|WEST|EAST|2|Long way|270|W-M-LONG,M-E",
	"1|WORKER|1|0",
	"1|WORKER|2|9000",
	"1|TRANSPORT|1|Donkey|" + empireTestActor + "|GOODS_W|0|0|5",
	"1|TRANSPORT|2|Camel|" + empireTestCamel + "|GOODS_M|4000|2|5",
	"1|UPGRADE|1|SPEED|1|1000|100",
	"1|UPGRADE|2|SPEED|1|1000|100",
	"1|UPGRADE|1|PROFIT|1|2000|10",
	"1|UPGRADE|2|PROFIT|1|2000|10",
	"1|UPGRADE|1|ARMOUR|1|1500|50",
	"1|UPGRADE|2|ARMOUR|1|1500|50",
	"1|UPGRADE|1|RECOVERY|1|2500|200",
	"1|UPGRADE|2|RECOVERY|1|2500|200",
}

var empireTestRoutes = []string{
	"1|W-M-FERRY|10|WALK|23644|100|20|300|0",
	"1|W-M-FERRY|20|WALK|23644|200|20|300|0",
	"1|W-M-FERRY|30|FERRY|23644|300|20|300|10",
	"1|W-M-FERRY|40|WALK|23644|400|20|300|0",
	"1|M-E|10|WALK|23644|400|20|300|0",
	"1|M-E|20|WALK|23644|400|20|700|0",
	"1|W-M-LONG|10|WALK|23644|100|20|300|0",
	"1|W-M-LONG|20|WALK|23644|100|20|600|0",
	"1|W-M-LONG|30|WALK|23644|400|20|600|0",
	"1|W-M-LONG|40|WALK|23644|400|20|300|0",
}

func empireTestSplit(rows []string) [][]string {
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, strings.Split(row, "|"))
	}
	return out
}

/*
================
empireFixture

A runtime that runs the Empire on the fixture's road, the characters
admitted at West with gold enough, and every frame pushed to a player
collected under his name.
================
*/
func empireFixture(t testing.TB, characters ...*enterworld.Character) (*Runtime, *fakeClock, map[string][]wire.Frame) {
	t.Helper()
	deps := &enterworld.Deps{
		Characters: enterworld.StaticCharacterSource{testDivision: characters},
		Items:      testItems(),
		NpcSpawns:  enterworld.NpcSpawnConfig{Roster: simulation.DefaultNpcRoster()},
	}
	rt := NewRuntime(deps, nil)
	clock := &fakeClock{now: time.UnixMilli(1_000_000)}
	rt.Now = clock.Now
	ref := monster.MonsterRef{RefObjID: empireTestRef, Codename: empireTestActor, Name: "Empire Caravan", TidWord: 0xc6,
		Level: 1, MaxHP: 1000, WalkSpeed: 5, RunSpeed: empireTestSpeed}
	camel := ref
	camel.RefObjID, camel.Codename, camel.MaxHP, camel.RunSpeed = empireTestRef+1, empireTestCamel, 3000, 2*empireTestSpeed
	rt.Monsters = simulation.NewMonsterState(monster.TemplateFromParts(map[uint32]monster.MonsterRef{empireTestRef: ref, camel.RefObjID: camel}, nil))
	rt.Monsters.StartDivision(testDivision)
	rt.ScriptedActors = &simulation.MonsterMoverOps{Monsters: rt.Monsters, Rand: func() float64 { return 0 }}
	items := rt.deps.ItemReferences().(staticItemSource)
	for index, codename := range []string{"GOODS_W", "GOODS_M", "GOODS_E"} {
		items[codename] = &enterworld.ItemRef{RefObjID: uint32(7000 + index), Codename: codename, TypeIDs: [4]int64{3, 3, 8, 1},
			NativeFields: enterworld.NewNativeFields(map[string]float64{"price": empireTestPrice, "maxStack": 40})}
	}
	table, err := empire.Compile(empireTestSplit(empireTestRows), empireTestSplit(empireTestRoutes))
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.openEmpire(table, ""); err != nil {
		t.Fatal(err)
	}
	pushed := map[string][]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, frames []wire.Frame) { pushed[name] = append(pushed[name], frames...) }
	for i, c := range characters {
		c.AccountID = "account-" + c.Name
		gold := int64(empireTestGold)
		c.Gold = &gold
		if err := rt.AdmitCharacterSession(testDivision, c.Name, uint64(i+1)); err != nil {
			t.Fatal(err)
		}
		rt.Worlds.Update(simulation.WorldKey(testDivision, c.Name),
			func() simulation.WorldState { return simulation.SeedWorldState(c) },
			func(w *simulation.WorldState) { w.Spawn, w.SpawnSet = instanceWorldTestStart, true })
	}
	return rt, clock, pushed
}

/*
================
empireTestAct

One choice of c at the board of West, as the window's request makes it
once the board is checked.
================
*/
func empireTestAct(rt *Runtime, c *enterworld.Character, request empire.Request) (string, string) {
	unlock := rt.lockDivision(testDivision)
	defer unlock()
	town, _ := rt.empire.table.Town(1)
	message, tone, _ := rt.empireAct(testDivision, c, town, request)
	return message, tone
}

/*
================
empireTestWorker

The first free worker of c's account; the account's first worker, which
costs nothing, is hired when it has none.
================
*/
func empireTestWorker(rt *Runtime, c *enterworld.Character) empire.Worker {
	account := empireAccount(c)
	if len(rt.empire.book.Workers(testDivision, account)) == 0 {
		empireTestAct(rt, c, empire.Request{Operation: empire.RequestHire})
	}
	for _, worker := range rt.empire.book.Workers(testDivision, account) {
		if _, busy := rt.empire.book.Busy(worker.ID); !busy {
			return worker
		}
	}
	return empire.Worker{}
}

/*
================
empireTestHire

Sends a caravan of c from West on the first route with a free worker of
the account.
================
*/
func empireTestHire(rt *Runtime, c *enterworld.Character, to, stars int) (string, string) {
	worker := empireTestWorker(rt, c)
	return empireTestAct(rt, c, empire.Request{Operation: empire.RequestSend, Town: to, Stars: stars, Variant: 1, Worker: worker.ID})
}

// empireTestLook advances the clock second by second and looks each time.
func empireTestLook(rt *Runtime, clock *fakeClock, seconds int) []simulation.DivisionFrames {
	var out []simulation.DivisionFrames
	for range seconds {
		clock.Advance(time.Second)
		out = append(out, rt.advanceEmpire(clock.Now().UnixMilli())...)
	}
	return out
}

func empireTestCaravans(rt *Runtime) []empire.Caravan {
	return rt.empire.book.List(func(empire.Caravan) bool { return true })
}

func TestEmpireOffChangesNothing(t *testing.T) {
	c := instanceWorldTestCharacter(11, "NoEmpire")
	rt, clock := newInstanceWorldRuntime(t, c)
	admitInstanceWorldCharacter(t, rt, c, 1, instanceWorldTestStart)
	if rt.EmpireOn() {
		t.Fatal("a shard without the switch runs the Empire")
	}
	if frames := rt.advanceEmpire(clock.Now().UnixMilli()); frames != nil {
		t.Fatalf("the look answered %d frames", len(frames))
	}
	scripted := monster.Instance{Ref: monster.MonsterRef{Scripted: true}}
	if rt.empireKilled(testDivision, simulation.MonsterDamageResult{Fatal: true, Instance: scripted}, monster.Pose{}) {
		t.Fatal("a kill was taken from the game's own reward")
	}
	if rt.empireTargetRefused(scripted, enterworld.NoJobClass, c) {
		t.Fatal("a target was refused")
	}
	if frames := rt.empireTalk(testDivision, c, simulation.NpcDef{Codename: "NPC_SR_CLASSIC_EMPIRE_CH"}, 1); frames != nil {
		t.Fatal("a board opened a window")
	}
	if result := rt.HandleEmpire(testDivision, c, []byte{empire.RequestHire}); result.DiagnosticRefusal == "" || len(result.Frames) != 0 {
		t.Fatalf("a request was answered: %+v", result)
	}
	if simulation.EnvEmpire != empire.Env {
		t.Fatalf("the board's setting %q is not the Empire's %q", simulation.EnvEmpire, empire.Env)
	}
}

func TestEmpireWorkersAreHiredSentAndImproved(t *testing.T) {
	owner, alt := instanceWorldTestCharacter(11, "Owner"), instanceWorldTestCharacter(12, "Alt")
	rt, _, _ := empireFixture(t, owner, alt)
	alt.AccountID = owner.AccountID
	send := func(c *enterworld.Character, worker uint64, to, stars, variant int) (string, string) {
		return empireTestAct(rt, c, empire.Request{Operation: empire.RequestSend, Town: to, Stars: stars, Variant: variant, Worker: worker})
	}

	// No worker, no caravan. The first worker is free, the second costs.
	if message, tone := send(owner, 1, 2, 5, 1); tone != empire.ToneBad || message != empireWorkerBusy {
		t.Fatalf("a caravan without a worker: %q", message)
	}
	if message, tone := empireTestAct(rt, owner, empire.Request{Operation: empire.RequestHire}); tone != empire.ToneGood || message != "Worker 1 is hired." {
		t.Fatalf("the first worker: %q", message)
	}
	first := rt.empire.book.Workers(testDivision, owner.AccountID)[0]
	if *owner.Gold != empireTestGold {
		t.Fatalf("the free worker cost %d", empireTestGold-*owner.Gold)
	}

	poor := int64(50_499)
	owner.Gold = &poor
	if message, tone := send(owner, first.ID, 2, 5, 1); tone != empire.ToneBad || message != "You need 50,500 gold for this." {
		t.Fatalf("a caravan for too little gold: %q", message)
	}
	if *owner.Gold != poor || len(empireTestCaravans(rt)) != 0 {
		t.Fatal("the refusal took gold or entered a caravan")
	}
	rich := int64(empireTestGold)
	owner.Gold = &rich
	if message, tone := send(owner, first.ID, 2, 5, 1); tone != empire.ToneGood || message != "Worker 1 is on the way to Mid." {
		t.Fatalf("the first caravan: %q", message)
	}
	if *owner.Gold != empireTestGold-50_500 {
		t.Fatalf("gold after the caravan: %d", *owner.Gold)
	}
	// The worker leads one caravan at a time, whichever character asks.
	before := *owner.Gold
	if message, tone := send(alt, first.ID, 3, 1, 1); tone != empire.ToneBad || message != empireWorkerBusy {
		t.Fatalf("a second caravan of one worker: %q", message)
	}
	if *owner.Gold != before || *alt.Gold != empireTestGold {
		t.Fatal("the refused caravan cost gold")
	}

	// The account's second worker is bought by its second character, and
	// then the Empire has no more to offer.
	if message, tone := empireTestAct(rt, alt, empire.Request{Operation: empire.RequestHire}); tone != empire.ToneGood || message != "Worker 2 is hired." {
		t.Fatalf("the second worker: %q", message)
	}
	if *alt.Gold != empireTestGold-9000 {
		t.Fatalf("the second worker cost %d", empireTestGold-*alt.Gold)
	}
	if message, tone := empireTestAct(rt, alt, empire.Request{Operation: empire.RequestHire}); tone != empire.ToneBad || message != empireNoMoreWorker || *alt.Gold != empireTestGold-9000 {
		t.Fatalf("a third worker: %q, gold %d", message, *alt.Gold)
	}
	second := rt.empire.book.Workers(testDivision, owner.AccountID)[1]

	// Upgrades: speed doubles the pace, profit adds a tenth to the profit,
	// the camel is twice as fast again and tougher. Each is bought once.
	improve := func(what int) (string, string) {
		return empireTestAct(rt, alt, empire.Request{Operation: empire.RequestImprove, Worker: second.ID, What: what})
	}
	if message, tone := improve(1); tone != empire.ToneGood || message != "Worker 2: Speed is now level 1." {
		t.Fatalf("the speed upgrade: %q", message)
	}
	if message, tone := improve(1); tone != empire.ToneBad || message != empireNoUpgrade {
		t.Fatalf("a level beyond the table: %q", message)
	}
	// The camel starts the upgrades anew: the donkey's speed level is gone,
	// and the camel's own levels are bought again.
	// The camel also costs two Empire coins. Without them nothing is taken;
	// they are earned one at a time, two a day and no more.
	unpaid := *alt.Gold
	if message, tone := improve(empire.ImproveTransport); tone != empire.ToneBad || message != "You need 2 Empire coins for this. You have 0." || *alt.Gold != unpaid {
		t.Fatalf("a camel without coins: %q, gold %d", message, *alt.Gold)
	}
	for range 3 {
		rt.empireCoinEarn(testDivision, alt)
	}
	key := empire.CoinKey(testDivision, owner.AccountID)
	if purse := rt.empire.coins.Purse(key, rt.Now().UnixMilli()); purse.Balance != 2 || purse.Earned != 2 {
		t.Fatalf("three earnings on a day of two: %+v", purse)
	}
	if message, tone := improve(empire.ImproveTransport); tone != empire.ToneGood || message != "Worker 2 now leads a Camel. Its upgrades start anew." {
		t.Fatalf("the next transport: %q", message)
	}
	if purse := rt.empire.coins.Purse(key, rt.Now().UnixMilli()); purse.Balance != 0 {
		t.Fatalf("after the camel: %+v", purse)
	}
	if moved := rt.empire.book.Workers(testDivision, owner.AccountID)[1]; moved.Transport != 2 || moved.Speed != 0 {
		t.Fatalf("after the new transport: %+v", moved)
	}
	improve(1)
	improve(2)
	improve(3)
	if spent := empireTestGold - *alt.Gold; spent != 9000+1000+4000+1000+2000+1500 {
		t.Fatalf("the worker and its upgrades cost %d", spent)
	}
	// On the long road (900 units to Mid at four times the base pace, then
	// 400 more) with the profit bonus: 2 legs, weights 120 + 150.
	if message, tone := send(alt, second.ID, 3, 5, 2); tone != empire.ToneGood || message != "Worker 2 is on the way to East." {
		t.Fatalf("the upgraded worker's caravan: %q", message)
	}
	caravans := empireTestCaravans(rt)
	fast := caravans[len(caravans)-1]
	if fast.Payout != 50_000+29_700 || fast.Speed != 4*empireTestSpeed || fast.MaxHP != 4500 || fast.Actor != empireTestCamel || fast.Variant != 2 {
		t.Fatalf("the upgraded caravan: %+v", fast)
	}
	if duration := rt.empire.routeOf(fast).DurationMs(); duration != 32500 {
		t.Fatalf("the upgraded caravan needs %d ms", duration)
	}

	// The window names the workers, the routes with their options, the
	// quotes and, on an opening window only, the routes' drawings.
	town, _ := rt.empire.table.Town(1)
	var window empire.Window
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, town, true, "", "").Payload, &window); err != nil {
		t.Fatal(err)
	}
	if !window.Open || window.Town != "West" || len(window.Workers) != 2 || window.Hire != nil || len(window.Routes) != 2 || len(window.Routes[0].Options) != 2 {
		t.Fatalf("window %+v", window)
	}
	shown := window.Workers[1]
	if shown.State != "walking" || shown.Speed != 4*empireTestSpeed || shown.Profit != 10 || shown.HP != 4500 || shown.Transport.Name != "Camel" ||
		shown.NextTransport != nil || shown.Job == nil || shown.Job.To != "East" || shown.Job.Minutes != 1 || len(shown.Upgrades) != 4 || shown.Upgrades[0].NextCost != 0 ||
		shown.Recovery != 100 || shown.Upgrades[3].Track != "RECOVERY" || shown.Upgrades[3].Percent != 100 || shown.Upgrades[3].NextPercent != 200 ||
		window.RecoverySeconds != 5 || window.RecoveryDelay != 10 {
		t.Fatalf("the upgraded worker in the window: %+v", shown)
	}
	if idle := window.Workers[0]; idle.State != "walking" || idle.NextTransport == nil || idle.NextTransport.Cost != 4000 || idle.NextTransport.HP != 3000 || !idle.NextTransport.Resets ||
		idle.Upgrades[0].NextCost != 1000 || idle.Upgrades[0].NextPercent != 100 {
		t.Fatalf("the first worker in the window: %+v", idle)
	}
	long := window.Routes[0].Options[1]
	if long.Name != "Long road" || long.Length != 900 || long.FerrySeconds != 0 || len(long.Path) != 12 || long.Quotes[1].Profit != 12_000 ||
		window.Routes[0].Options[0].FerrySeconds != 10 || window.Routes[0].Options[0].Length != 200 {
		t.Fatalf("the routes in the window: %+v", window.Routes[0].Options)
	}
	var refreshed empire.Window
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, town, false, "", "").Payload, &refreshed); err != nil {
		t.Fatal(err)
	}
	if refreshed.Open || refreshed.Routes[0].Options[1].Path != nil {
		t.Fatal("a refresh carried the routes' drawings")
	}
}

func TestEmpireOpeningWindowIsPrecededByTheTransportIcons(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, _, _ := empireFixture(t, owner)
	frames := rt.empireTalk(testDivision, owner, simulation.NpcDef{Codename: "NPC_SR_CLASSIC_EMPIRE_CH"}, 77)
	if len(frames) != 2 || frames[0].Opcode != opCommerceItemReferences || frames[1].Opcode != empire.OpWindow {
		t.Fatalf("the opening frames: %+v", frames)
	}
	var references struct {
		Items []struct {
			ID       uint32 `json:"refObjId"`
			Codename string `json:"codename"`
			MaxStack int    `json:"maxStack"`
		} `json:"items"`
	}
	if err := json.Unmarshal(frames[0].Payload, &references); err != nil {
		t.Fatal(err)
	}
	if len(references.Items) != 2 || references.Items[0].Codename != "GOODS_W" || references.Items[0].ID != 7000 || references.Items[0].MaxStack != 40 {
		t.Fatalf("the icons' references: %+v", references.Items)
	}
	if rt.empire.seats[simulation.WorldKey(testDivision, owner.Name)].npcGID != 77 {
		t.Fatal("the opened board was not remembered")
	}
}

func TestEmpireCaravanArrivesAndPaysAnOfflineOwner(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, pushed := empireFixture(t, owner)
	empireTestHire(rt, owner, 2, 5)
	// Nobody is in the world: the caravan needs no body to make its way.
	rt.RewardActorPresent = func(string, string) bool { return false }
	empireTestLook(rt, clock, 29)
	if len(rt.empire.bodies) != 0 {
		t.Fatal("a caravan nobody can see has a body")
	}
	if state := empireTestCaravans(rt)[0].State; state != empire.StateWalking || *owner.Gold != empireTestGold-50_500 {
		t.Fatalf("before its time: %s, gold %d", state, *owner.Gold)
	}
	empireTestLook(rt, clock, 2)
	if state := empireTestCaravans(rt)[0].State; state != empire.StatePaid {
		t.Fatalf("after its time the caravan is %s", state)
	}
	if *owner.Gold != empireTestGold-50_500+60_000 {
		t.Fatalf("gold after the arrival: %d", *owner.Gold)
	}
	if lines := worldBossLines(pushed[owner.Name]); len(lines) != 1 || lines[0] != "Your caravan to Mid has arrived. You receive 60,000 gold." {
		t.Fatalf("lines %q", lines)
	}
	empireTestLook(rt, clock, 30)
	if *owner.Gold != empireTestGold-50_500+60_000 {
		t.Fatal("the caravan was paid twice")
	}
	// The worker is free again, and the window's history names the run.
	town, _ := rt.empire.table.Town(1)
	var window empire.Window
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, town, false, "", "").Payload, &window); err != nil {
		t.Fatal(err)
	}
	if len(window.History) != 1 || window.History[0].State != "arrived" || window.History[0].Paid != 60_000 || window.History[0].To != "Mid" ||
		window.Workers[0].State != "idle" || window.Workers[0].Job != nil {
		t.Fatalf("after the arrival the window shows %+v / %+v", window.History, window.Workers)
	}
}

func TestEmpireCaravanHasABodyWhileAPlayerIsNear(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, _ := empireFixture(t, owner)
	empireTestHire(rt, owner, 2, 5)
	empireTestLook(rt, clock, 1)
	body := rt.empire.bodies[empireTestCaravans(rt)[0].ID]
	if body == nil {
		t.Fatal("a caravan beside a player has no body")
	}
	instance, _ := rt.Monsters.Get(testDivision, body.gid)
	if instance.Ref.Name != "Caravan by Owner" || !instance.Ref.Scripted {
		t.Fatalf("the body: %+v", instance.Ref)
	}
	// It walks: three seconds later it stands about 30 units along its hop.
	frames := empireTestLook(rt, clock, 3)
	actor, _ := rt.ScriptedActors.ScriptedActor(testDivision, body.gid, clock.Now().UnixMilli())
	if actor.Pose.X < 120 || actor.Pose.X > 150 {
		t.Fatalf("after four seconds the body stands at %+v", actor.Pose)
	}
	for _, routed := range frames {
		if routed.SourceGID == 0 || routed.DivisionID != testDivision {
			t.Fatalf("a body's frames were not routed by its viewers: %+v", routed)
		}
	}
	// On the ferry it has none; on the far bank it has one again; then it
	// arrives and is paid.
	empireTestLook(rt, clock, 11)
	if len(rt.empire.bodies) != 0 {
		t.Fatal("a caravan on the ferry has a body")
	}
	empireTestLook(rt, clock, 8)
	if len(rt.empire.bodies) != 1 {
		t.Fatal("the caravan has no body on the far bank")
	}
	empireTestLook(rt, clock, 15)
	if state := empireTestCaravans(rt)[0].State; state != empire.StatePaid || len(rt.empire.bodies) != 0 {
		t.Fatalf("at the end the caravan is %s with %d bodies", state, len(rt.empire.bodies))
	}
	if left := rt.Monsters.MaterializedInstances(testDivision); len(left) != 0 {
		t.Fatalf("%d bodies were left in the world", len(left))
	}
}

func TestEmpireAStruckCaravanWalksOnAndKeepsItsWounds(t *testing.T) {
	owner := instanceWorldTestCharacter(11, "Owner")
	rt, clock, _ := empireFixture(t, owner)
	// The long way has no ferry: the body stays for the whole test.
	worker := empireTestWorker(rt, owner)
	empireTestAct(rt, owner, empire.Request{Operation: empire.RequestSend, Town: 3, Stars: 1, Variant: 2, Worker: worker.ID})
	empireTestLook(rt, clock, 2)
	caravan := empireTestCaravans(rt)[0]
	body := rt.empire.bodies[caravan.ID]
	// A thief's hit: damage, and the retaliation the damage door arms.
	result, struck := rt.Monsters.ApplyDamage(testDivision, body.gid, 300)
	if !struck || result.CurrentHP != 700 || !rt.Monsters.ArmRetaliation(testDivision, body.gid, 77) {
		t.Fatalf("the fixture's hit: %+v", result)
	}
	before, _ := rt.ScriptedActors.ScriptedActor(testDivision, body.gid, clock.Now().UnixMilli())
	empireTestLook(rt, clock, 5)
	after, stands := rt.ScriptedActors.ScriptedActor(testDivision, body.gid, clock.Now().UnixMilli())
	if !stands || rt.empire.bodies[caravan.ID] != body {
		t.Fatal("the struck caravan lost its body")
	}
	if after.Pose.Z < before.Pose.Z+30 || after.HP != 700 {
		t.Fatalf("five seconds after the hit: from %+v to %+v", before.Pose, after)
	}
	// Left alone it recovers: nothing for ten seconds after the hit, then a
	// tenth of its hit points every five seconds (the fixture's rate).
	empireTestLook(rt, clock, 4)
	if resting, _ := rt.ScriptedActors.ScriptedActor(testDivision, body.gid, clock.Now().UnixMilli()); resting.HP != 700 {
		t.Fatalf("nine seconds after the hit it has %d", resting.HP)
	}
	empireTestLook(rt, clock, 7)
	if healed, _ := rt.ScriptedActors.ScriptedActor(testDivision, body.gid, clock.Now().UnixMilli()); healed.HP != 800 {
		t.Fatalf("sixteen seconds after the hit it has %d", healed.HP)
	}
	// A new hit stops the recovery for its delay again.
	rt.Monsters.ApplyDamage(testDivision, body.gid, 100)
	empireTestLook(rt, clock, 9)
	if struck, _ := rt.ScriptedActors.ScriptedActor(testDivision, body.gid, clock.Now().UnixMilli()); struck.HP != 700 {
		t.Fatalf("nine seconds after the second hit it has %d", struck.HP)
	}
	// Out of everybody's sight the body goes; back in sight it returns with
	// the hit points it had, not with full ones.
	rt.RewardActorPresent = func(string, string) bool { return false }
	empireTestLook(rt, clock, 1)
	if len(rt.empire.bodies) != 0 {
		t.Fatal("an unseen caravan kept its body")
	}
	rt.RewardActorPresent = nil
	empireTestLook(rt, clock, 1)
	again := rt.empire.bodies[caravan.ID]
	if again == nil {
		t.Fatal("the caravan got no body back")
	}
	if returned, _ := rt.ScriptedActors.ScriptedActor(testDivision, again.gid, clock.Now().UnixMilli()); returned.HP != 700 {
		t.Fatalf("the caravan came back with %d hit points", returned.HP)
	}
}

func TestEmpireOnlyAThiefRobsACaravanAndOnlyThievesTakeTheGoods(t *testing.T) {
	owner, thief, trader := instanceWorldTestCharacter(11, "Owner"), instanceWorldTestCharacter(12, "Thief"), instanceWorldTestCharacter(13, "Trader")
	ownThief := instanceWorldTestCharacter(14, "OwnThief")
	rt, clock, pushed := empireFixture(t, owner, thief, trader, ownThief)
	ownThief.AccountID = owner.AccountID
	dressForJob(rt, thief, 9302, "ITEM_CH_M_TRADE_THIEF_04", 2)
	dressForJob(rt, trader, 9303, "ITEM_CH_M_TRADE_TRADER_04", 1)
	dressForJob(rt, ownThief, 9304, "ITEM_CH_M_TRADE_THIEF_04", 2)
	var public []wire.Frame
	rt.PushDivisionPeerFrames = func(_, _ string, frames []wire.Frame) { public = append(public, frames...) }
	empireTestHire(rt, owner, 2, 5)
	empireTestLook(rt, clock, 2)
	caravan := empireTestCaravans(rt)[0]
	body := rt.empire.bodies[caravan.ID]
	instance, _ := rt.Monsters.Get(testDivision, body.gid)

	now := clock.Now().UnixMilli()
	if rt.monsterTargetRefusal(testDivision, owner, instance, now) == 0 || rt.monsterTargetRefusal(testDivision, trader, instance, now) == 0 {
		t.Fatal("a player who is no thief may strike a caravan")
	}
	if code := rt.monsterTargetRefusal(testDivision, thief, instance, now); code != 0 {
		t.Fatalf("a thief is refused with %#x", code)
	}
	// A thief of the owner's own account may not rob it.
	if rt.monsterTargetRefusal(testDivision, ownThief, instance, now) == 0 {
		t.Fatal("a thief of the owner's own account may strike his caravan")
	}

	at := monster.Pose{RegionID: instanceWorldTestStart.RegionID, X: 115, Y: 20, Z: 300}
	if !rt.empireKilled(testDivision, simulation.MonsterDamageResult{Fatal: true, Instance: instance}, at) {
		t.Fatal("the body's kill was not taken")
	}
	empireTestLook(rt, clock, 1)
	if state := empireTestCaravans(rt)[0].State; state != empire.StateRobbed {
		t.Fatalf("the killed caravan is %s", state)
	}
	units, bags := 0, 0
	for _, item := range rt.CharacterGroundItems(testDivision, thief) {
		if item.Codename != "GOODS_W" || item.TradeOwner != "" || item.LostTo != "" {
			t.Fatalf("a dropped bag: %+v", item)
		}
		units += int(item.StackCount)
		bags++
	}
	if units != 50 || bags != 2 || len(public) == 0 {
		t.Fatalf("%d goods in %d bags on the ground, %d public frames", units, bags, len(public))
	}
	// Goods nobody owns: a thief takes them, a trader and a hunter never.
	if tradePickupRefusal(thief, "") != 0 || tradePickupRefusal(trader, "") == 0 || tradePickupRefusal(owner, "") == 0 {
		t.Fatal("the goods can be picked up by the wrong side")
	}
	if lines := worldBossLines(pushed[owner.Name]); len(lines) != 1 || lines[0] != "Thieves robbed your caravan to Mid. Its goods are lost." {
		t.Fatalf("the owner read %q", lines)
	}
	// Nothing is paid, now or later, and the account's place is free again.
	empireTestLook(rt, clock, 60)
	if *owner.Gold != empireTestGold-50_500 || rt.empire.book.OpenOf(owner.AccountID) != 0 {
		t.Fatalf("after the robbery: gold %d, open %d", *owner.Gold, rt.empire.book.OpenOf(owner.AccountID))
	}
	town, _ := rt.empire.table.Town(1)
	var window empire.Window
	if err := json.Unmarshal(rt.empireWindow(testDivision, owner, town, false, "", "").Payload, &window); err != nil {
		t.Fatal(err)
	}
	if len(window.History) != 1 || window.History[0].State != "robbed" || window.History[0].Paid != -50_500 {
		t.Fatalf("the robbery in the history: %+v", window.History)
	}
}

func TestEmpireTellsAnOwnerWhereHisCaravansAre(t *testing.T) {
	owner, other := instanceWorldTestCharacter(11, "Owner"), instanceWorldTestCharacter(12, "Other")
	rt, clock, pushed := empireFixture(t, owner, other)
	marksOf := func(name string) [][]empire.Mark {
		var bodies [][]empire.Mark
		for _, frame := range pushed[name] {
			if frame.Opcode != empire.OpMarks {
				continue
			}
			var body struct {
				Caravans []empire.Mark `json:"caravans"`
			}
			if err := json.Unmarshal(frame.Payload, &body); err != nil {
				t.Fatal(err)
			}
			bodies = append(bodies, body.Caravans)
		}
		return bodies
	}
	// Nobody has a caravan: nobody is told anything.
	empireTestLook(rt, clock, 6)
	if len(marksOf(owner.Name)) != 0 {
		t.Fatal("a player without a caravan was told of marks")
	}
	empireTestHire(rt, owner, 2, 5)
	empireTestLook(rt, clock, 5)
	told := marksOf(owner.Name)
	if len(told) != 1 || len(told[0]) != 1 || told[0][0].To != "Mid" || told[0][0].State != "walking" || told[0][0].RegionID != 23644 ||
		told[0][0].X < 100 || told[0][0].X > 200 || told[0][0].Minutes != 1 || told[0][0].Worker != 1 {
		t.Fatalf("the owner's marks: %+v", told)
	}
	if len(marksOf(other.Name)) != 0 {
		t.Fatal("another player was told of the owner's caravan")
	}
	// On the ferry the mark says so; after the arrival the list is sent
	// empty once and then no more.
	empireTestLook(rt, clock, 10)
	if told = marksOf(owner.Name); told[len(told)-1][0].State != empire.MarkFerry {
		t.Fatalf("on the ferry: %+v", told[len(told)-1])
	}
	empireTestLook(rt, clock, 40)
	told = marksOf(owner.Name)
	if last := told[len(told)-1]; len(last) != 0 || len(told[len(told)-2]) != 1 {
		t.Fatalf("after the arrival: %+v", told)
	}
	count := len(told)
	empireTestLook(rt, clock, 20)
	if len(marksOf(owner.Name)) != count {
		t.Fatal("the empty list was sent again")
	}
}

/*
================
BenchmarkEmpireLook

What one look costs with the road full: every caravan walking, and that
many players in the world. "far" has every player out of sight, so no
caravan has a body; "near" has every player beside the road, so every
caravan has one.
================
*/
func BenchmarkEmpireLook(b *testing.B) {
	for _, size := range []struct{ caravans, players int }{{40, 100}, {40, 500}, {200, 500}} {
		for _, near := range []bool{false, true} {
			name := fmt.Sprintf("caravans=%d/players=%d/near=%v", size.caravans, size.players, near)
			b.Run(name, func(b *testing.B) {
				characters := make([]*enterworld.Character, 0, size.players)
				for index := range size.players {
					characters = append(characters, instanceWorldTestCharacter(int64(100+index), fmt.Sprintf("P%d", index)))
				}
				rt, clock, _ := empireFixture(b, characters...)
				rt.empire.table.Settings.OnRoad = size.caravans
				if !near {
					for _, c := range characters {
						rt.Worlds.Update(simulation.WorldKey(testDivision, c.Name),
							func() simulation.WorldState { return simulation.SeedWorldState(c) },
							func(w *simulation.WorldState) { w.Spawn.RegionID += 20 })
					}
				}
				for index := range size.caravans {
					// Long routes, started one after another, so the
					// benchmark's looks find every caravan on the road.
					if _, tone := empireTestHire(rt, characters[index%size.players], 3, 1); tone != empire.ToneGood {
						b.Fatal("a caravan was refused")
					}
				}
				empireTestLook(rt, clock, 2)
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					// Hold the clock inside the first hop: every look
					// does the full work and no caravan ever arrives.
					rt.empire.nextTick = 0
					rt.advanceEmpire(clock.Now().UnixMilli())
				}
			})
		}
	}
}
