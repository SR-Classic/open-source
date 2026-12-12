/*
===========================================================================

worldboss_test.go - the world bosses' adapter: both settings

Off, no boss stands and no kill is taken from the game's own reward. On, a
boss stands up at its time and its coming is told; its kill pays every
player who damaged it and stood near, once per account, and whoever is
paid hears no more of the event that day; an unkilled boss leaves.

===========================================================================
*/
package action

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"opensro.online/server/internal/game/classicmenu"
	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
	"opensro.online/server/internal/game/world/monster"
	"opensro.online/server/internal/game/world/simulation"
	"opensro.online/server/internal/game/worldboss"
)

// The fixture's boss: a unique of the shard, placed where the fixture's
// characters stand.
const (
	worldBossTestRef  = 200
	worldBossTestName = "MOB_DAILYBOSS1"
	worldBossTestHP   = 500000
	// worldBossTestEvents runs a daily boss at 00:10 and 01:10 UTC that stays
	// 30 minutes; the fixture's clock starts at 00:16:40.
	worldBossTestEvents = "1|DAILY|Daily Boss|0|00:10,01:10|%LEVEL%|30|15|10|500"
	worldBossTestBosses = "1|DAILY|MOB_DAILYBOSS1|23644|100|300|Daily Boss|north of Hotan"
)

/*
================
worldBossFixture

A runtime that runs the daily boss for players of minLevel and above, the
characters admitted where the boss stands, and every frame pushed to a
player collected under his name. The kill pays 1000 experience.
================
*/
func worldBossFixture(t *testing.T, minLevel string, characters ...*enterworld.Character) (*Runtime, *fakeClock, map[string][]wire.Frame) {
	t.Helper()
	rt, clock := newInstanceWorldRuntime(t, characters...)
	ref := monster.MonsterRef{RefObjID: worldBossTestRef, Codename: worldBossTestName, Level: 1, MaxHP: worldBossTestHP, MonsterType: 3,
		CombatPinned: true, RewardActionPinned: true, RunSpeed: 60, ModelPath: "char/test.bsr", DefaultSkillIDs: [10]uint32{1}}
	rt.Monsters = simulation.NewMonsterState(monster.TemplateFromParts(map[uint32]monster.MonsterRef{worldBossTestRef: ref}, nil))
	rt.Monsters.StartDivision(testDivision)
	table, err := worldboss.Compile(
		[][]string{strings.Split(strings.Replace(worldBossTestEvents, "%LEVEL%", minLevel, 1), "|")},
		[][]string{strings.Split(worldBossTestBosses, "|")},
		worldboss.Sources{Monster: func(codename string) bool { return codename == worldBossTestName }})
	if err != nil {
		t.Fatal(err)
	}
	rewards, err := worldboss.CompileRewards([][]string{strings.Split("1|DAILY|EXP|xxx|1000|1000|0|0|100", "|")}, nil, worldboss.RewardSources{})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := worldboss.OpenClaims("")
	if err != nil {
		t.Fatal(err)
	}
	rt.worldBoss = &worldBossRuntime{table: table, rewards: rewards, claims: claims,
		refs:     map[string]monster.MonsterRef{worldBossTestName: ref},
		standing: map[worldBossKey]*worldBossStanding{}, drawn: map[worldBossKey]worldBossDraw{},
		told: map[worldBossKey]int64{}, retryAt: map[worldBossKey]int64{}}
	pushed := map[string][]wire.Frame{}
	rt.PushCharacterFrames = func(_, name string, frames []wire.Frame) { pushed[name] = append(pushed[name], frames...) }
	for i, c := range characters {
		c.AccountID = "account-" + c.Name
		admitInstanceWorldCharacter(t, rt, c, uint64(i+1), instanceWorldTestStart)
	}
	return rt, clock, pushed
}

/*
================
worldBossLines

The notice lines among frames, as text.
================
*/
func worldBossLines(frames []wire.Frame) []string {
	var lines []string
	for _, frame := range frames {
		if frame.Opcode == worldBossLine("x").Opcode {
			lines = append(lines, noticeFrameText(frame))
		}
	}
	return lines
}

// noticeFrameText decodes the message of a DropPlusNotificationFrame:
// [u8 channel][u16 n][n UTF-16 units]...
func noticeFrameText(frame wire.Frame) string {
	units := int(frame.Payload[1]) | int(frame.Payload[2])<<8
	text := make([]rune, 0, units)
	for index := range units {
		text = append(text, rune(int(frame.Payload[3+2*index])|int(frame.Payload[4+2*index])<<8))
	}
	return string(text)
}

/*
================
worldBossResult

The reward result among frames; nil when none was sent.
================
*/
func worldBossResult(t *testing.T, frames []wire.Frame) *worldboss.Result {
	t.Helper()
	for _, frame := range frames {
		if frame.Opcode != worldboss.OpState {
			continue
		}
		var state struct {
			Result *worldboss.Result `json:"result"`
		}
		if err := json.Unmarshal(frame.Payload, &state); err != nil {
			t.Fatal(err)
		}
		if state.Result != nil {
			return state.Result
		}
	}
	return nil
}

/*
================
worldBossTestKill

Notes the standing boss's kill as the damage transaction does, with the
given characters as its damagers, and runs the tick that pays it.
================
*/
func worldBossTestKill(t *testing.T, rt *Runtime, clock *fakeClock, damagers ...*enterworld.Character) {
	t.Helper()
	standing := rt.worldBoss.standing[worldBossKey{testDivision, worldboss.Daily}]
	if standing == nil {
		t.Fatal("no boss stands")
	}
	roster := rewardRoster{division: testDivision, actors: map[uint32]rewardActor{}}
	impact := simulation.MonsterDamageResult{Fatal: true, Instance: monster.Instance{Gid: standing.gid}}
	for _, c := range damagers {
		gid := enterworld.ObjectIDForCharacter(c)
		roster.actors[gid] = rewardActor{character: c}
		impact.Contributions = append(impact.Contributions, simulation.MonsterContribution{CreditGID: gid, Damage: 10})
	}
	at := instanceWorldTestStart
	if !rt.worldBossKilled(testDivision, nil, roster, impact, monster.Pose{RegionID: at.RegionID, X: at.X, Y: at.Y, Z: at.Z}) {
		t.Fatal("the boss's kill was not taken")
	}
	clock.Advance(2 * time.Second)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
}

/*
================
TestWorldBossOffChangesNothing
================
*/
func TestWorldBossOffChangesNothing(t *testing.T) {
	c := instanceWorldTestCharacter(11, "NoBoss")
	rt, clock := newInstanceWorldRuntime(t, c)
	admitInstanceWorldCharacter(t, rt, c, 1, instanceWorldTestStart)
	if rt.WorldBossOn() {
		t.Fatal("a shard without the switch runs world bosses")
	}
	if frames := rt.advanceWorldBoss(clock.Now().UnixMilli()); frames != nil {
		t.Fatalf("the tick answered %d frames", len(frames))
	}
	if rt.worldBossKilled(testDivision, nil, rewardRoster{}, simulation.MonsterDamageResult{Fatal: true}, monster.Pose{}) {
		t.Fatal("a kill was taken from the game's own reward")
	}
	if packets := rt.WorldBossEntryFrames(testDivision, c); packets != nil {
		t.Fatalf("login got %d frames", len(packets))
	}
}

/*
================
TestWorldBossStandsUpAndIsTold

Inside its time the boss stands at its place; everyone gets the marks, and
the players who are not yet paid read that it appeared.
================
*/
func TestWorldBossStandsUpAndIsTold(t *testing.T) {
	a := instanceWorldTestCharacter(11, "Hunter")
	rt, clock, pushed := worldBossFixture(t, "1", a)
	out := rt.advanceWorldBoss(clock.Now().UnixMilli())
	standing := rt.worldBoss.standing[worldBossKey{testDivision, worldboss.Daily}]
	if standing == nil || !rt.Monsters.QuestMonsterAlive(testDivision, standing.gid) {
		t.Fatal("the boss does not stand")
	}
	if len(out) != 1 || out[0].DivisionID != testDivision || out[0].Frames[0].Opcode != worldboss.OpState {
		t.Fatalf("the marks were not sent to the division: %+v", out)
	}
	marks := rt.worldBossMarks(testDivision)
	if len(marks) != 1 || !marks[0].Alive || marks[0].Label != "Daily Boss" {
		t.Fatalf("marks %+v", marks)
	}
	lines := worldBossLines(pushed[a.Name])
	if len(lines) != 1 || lines[0] != "Daily Boss has appeared north of Hotan!" {
		t.Fatalf("lines %q", lines)
	}
	// A second look inside the same spawn places nothing more.
	clock.Advance(5 * time.Second)
	if again := rt.advanceWorldBoss(clock.Now().UnixMilli()); again != nil {
		t.Fatalf("the standing boss was announced again: %+v", again)
	}
}

/*
================
TestWorldBossKillPaysOncePerAccount

Whoever damaged the boss and stands near is paid and sees his result; a
player who stands far away is told why he is not. The paid account hears
nothing of the day's next spawn and is not paid by it; the other is.
================
*/
func TestWorldBossKillPaysOncePerAccount(t *testing.T) {
	near, far := instanceWorldTestCharacter(11, "Near"), instanceWorldTestCharacter(12, "Far")
	rt, clock, pushed := worldBossFixture(t, "1", near, far)
	var gained []int64
	rt.UpdateExperience = func(c *enterworld.Character, exp, skillExp int64, _ uint32) ([]wire.Frame, bool) {
		gained = append(gained, exp)
		return nil, true
	}
	rt.Worlds.Update(simulation.WorldKey(testDivision, far.Name),
		func() simulation.WorldState { return simulation.SeedWorldState(far) },
		func(w *simulation.WorldState) { w.Spawn.X += 1500 })
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	clear(pushed)
	worldBossTestKill(t, rt, clock, near, far)

	result := worldBossResult(t, pushed[near.Name])
	if result == nil || result.Exp != 1000 || result.Title != "Daily Boss" {
		t.Fatalf("the near player's result: %+v", result)
	}
	if len(gained) != 1 || gained[0] != 1000 {
		t.Fatalf("experience gained %v", gained)
	}
	if worldBossResult(t, pushed[far.Name]) != nil {
		t.Fatal("the far player was paid")
	}
	if lines := worldBossLines(pushed[far.Name]); len(lines) != 1 || !strings.Contains(lines[0], "too far away") {
		t.Fatalf("the far player read %q", lines)
	}
	if rt.worldBoss.standing[worldBossKey{testDivision, worldboss.Daily}] != nil {
		t.Fatal("the killed boss still stands on the books")
	}

	// The same spawn does not come back, and the day's next one tells and
	// pays only the account that is still open.
	clock.Advance(time.Minute)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	if rt.worldBoss.standing[worldBossKey{testDivision, worldboss.Daily}] != nil {
		t.Fatal("a settled spawn stood up again")
	}
	clear(pushed)
	clock.Advance(time.Hour)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	if lines := worldBossLines(pushed[near.Name]); len(lines) != 0 {
		t.Fatalf("the paid player was told %q", lines)
	}
	if lines := worldBossLines(pushed[far.Name]); len(lines) != 1 || !strings.Contains(lines[0], "has appeared") {
		t.Fatalf("the open player read %q", lines)
	}
	rt.Worlds.Update(simulation.WorldKey(testDivision, far.Name),
		func() simulation.WorldState { return simulation.SeedWorldState(far) },
		func(w *simulation.WorldState) { w.Spawn = instanceWorldTestStart })
	clear(pushed)
	worldBossTestKill(t, rt, clock, near, far)
	if worldBossResult(t, pushed[far.Name]) == nil {
		t.Fatal("the open player was not paid by the second spawn")
	}
	if worldBossResult(t, pushed[near.Name]) != nil {
		t.Fatal("one account was paid twice in a day")
	}
	if lines := worldBossLines(pushed[near.Name]); len(lines) != 1 || !strings.Contains(lines[0], "already received today's") {
		t.Fatalf("the paid player read %q", lines)
	}
}

/*
================
TestWorldBossMinimumLevel

A player below the event's level reads the extra line with every notice
and is not paid, and his account stays open.
================
*/
func TestWorldBossMinimumLevel(t *testing.T) {
	low := instanceWorldTestCharacter(11, "Low")
	rt, clock, pushed := worldBossFixture(t, "50", low)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	lines := worldBossLines(pushed[low.Name])
	if len(lines) != 2 || lines[1] != "(You need level 50 to earn its reward.)" {
		t.Fatalf("lines %q", lines)
	}
	clear(pushed)
	worldBossTestKill(t, rt, clock, low)
	if worldBossResult(t, pushed[low.Name]) != nil {
		t.Fatal("a player below the level was paid")
	}
	if lines := worldBossLines(pushed[low.Name]); len(lines) != 1 || lines[0] != "You need level 50 to earn the Daily Boss reward." {
		t.Fatalf("lines %q", lines)
	}
	if rt.worldBoss.claims.Paid(worldBossAccount(low), worldboss.Daily, rt.worldBoss.table.Event(worldboss.Daily).Period(clock.Now())) {
		t.Fatal("the refused account counts as paid")
	}
}

/*
================
TestWorldBossLeavesUnkilled

Ten minutes before its time is over the boss's leaving is told; then it
leaves, the spawn is settled, and the next spawn is announced ahead.
================
*/
func TestWorldBossLeavesUnkilled(t *testing.T) {
	a := instanceWorldTestCharacter(11, "Late")
	rt, clock, pushed := worldBossFixture(t, "1", a)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	gid := rt.worldBoss.standing[worldBossKey{testDivision, worldboss.Daily}].gid
	clear(pushed)
	// 00:16:40 -> 00:31: inside the last ten minutes of 00:10 + 30.
	clock.Advance(14*time.Minute + 20*time.Second)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	if lines := worldBossLines(pushed[a.Name]); len(lines) != 1 || lines[0] != "Daily Boss leaves in 9 minutes." {
		t.Fatalf("lines %q", lines)
	}
	clear(pushed)
	clock.Advance(10 * time.Minute)
	if out := rt.advanceWorldBoss(clock.Now().UnixMilli()); len(out) != 1 {
		t.Fatalf("the marks were not sent when the boss left: %+v", out)
	}
	if rt.Monsters.QuestMonsterAlive(testDivision, gid) || rt.worldBoss.standing[worldBossKey{testDivision, worldboss.Daily}] != nil {
		t.Fatal("the boss did not leave")
	}
	if lines := worldBossLines(pushed[a.Name]); len(lines) != 1 || lines[0] != "Daily Boss has left. Nobody defeated it." {
		t.Fatalf("lines %q", lines)
	}
	clear(pushed)
	// 00:41 -> 00:56: fourteen minutes before the spawn of 01:10.
	clock.Advance(15 * time.Minute)
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	if lines := worldBossLines(pushed[a.Name]); len(lines) != 1 || lines[0] != "Daily Boss appears in 14 minutes north of Hotan." {
		t.Fatalf("lines %q", lines)
	}
}

/*
================
TestWorldBossLoginMarksAndMenuRow

A character entering the world gets the bosses' places, and the menu's
event list has the event's row with the reader's own reward state.
================
*/
func TestWorldBossLoginMarksAndMenuRow(t *testing.T) {
	a := instanceWorldTestCharacter(11, "Reader")
	rt, clock, _ := worldBossFixture(t, "1", a)
	packets := rt.WorldBossEntryFrames(testDivision, a)
	if len(packets) != 1 || packets[0].NativeOpcode != worldboss.OpState {
		t.Fatalf("login got %+v", packets)
	}
	var state struct {
		Marks []worldboss.Mark `json:"marks"`
	}
	if err := json.Unmarshal(packets[0].Payload, &state); err != nil || len(state.Marks) != 1 || state.Marks[0].Region != 23644 {
		t.Fatalf("login marks %+v (%v)", state.Marks, err)
	}
	// The reader's own reward: green while it can be earned, red once taken.
	var rewardTone classicmenu.Tone
	row := func() []string {
		rows := rt.worldBossMenuRows(classicmenu.Table{}, testDivision, a).Rows
		// The bosses' section: its heading, then the event's row.
		if len(rows) != 2 || rows[0][0].Text != classicMenuSectionBosses || len(rows[1]) != 5 {
			t.Fatalf("menu rows %+v", rows)
		}
		rows = rows[1:]
		cells := make([]string, 0, len(rows[0]))
		for _, cell := range rows[0] {
			cells = append(cells, cell.Text)
		}
		rewardTone = rows[0][3].Tone
		return cells
	}
	rt.advanceWorldBoss(clock.Now().UnixMilli())
	if got := row(); got[0] != "Daily Boss" || got[1] != "ALIVE" || got[2] != "north of Hotan, leaves in 23 min" || got[3] != "available" || rewardTone != classicmenu.ToneGood || got[4] != "00:10 01:10 UTC" {
		t.Fatalf("row while the boss stands: %q", got)
	}
	worldBossTestKill(t, rt, clock, a)
	if got := row(); got[1] != "UPCOMING" || got[2] != "next in 53 min" || got[3] != "CLAIMED" || rewardTone != classicmenu.ToneBad {
		t.Fatalf("row after the kill: %q", got)
	}
}
