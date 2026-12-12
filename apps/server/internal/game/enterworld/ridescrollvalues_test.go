/*
===========================================================================

ridescrollvalues_test.go - the vehicle scroll table of the entry blob

===========================================================================
*/
package enterworld

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"opensro.online/server/internal/game/companion"
)

/*
================
rideScrollFixture

A horse for everybody, a transport whose animal grows with the level, a
scroll whose creature is a pet and one whose creature is missing.
================
*/
func rideScrollFixture() *TextdataItems {
	vehicle := func(codename string, band uint16, run float32, capacity uint8) *CharacterRef {
		return &CharacterRef{Codename: codename, RefObjID: 1, TidWord: band << 11, RunSpeed: run, InventoryCapacity: capacity, CanRide: true, MaxHP: 100}
	}
	characters := map[string]*CharacterRef{}
	for _, ref := range []*CharacterRef{
		vehicle("COS_C_HORSE1", cosBandRide, 89.6, 0),
		vehicle("COS_T_COW_1", cosBandTransport, 40, 30),
		vehicle("COS_T_COW_20", cosBandTransport, 45, 60),
		vehicle("COS_P_WOLF", 3, 70, 0),
	} {
		characters[ref.Codename] = ref
	}
	return &TextdataItems{
		charactersByCodename: characters,
		rideScrollItems: []rideScrollItem{
			{refObjID: 10, base: "COS_C_HORSE1"},
			{refObjID: 20, base: "COS_T_COW", thresholds: []uint8{1, 20, 40, summonLevelEnd}},
			{refObjID: 30, base: "COS_P_WOLF"},
			{refObjID: 40, base: "COS_C_GONE"},
		},
	}
}

/*
================
TestRideScrollRowsReadTheSummonedCreature

Each vehicle scroll carries the run speed and the cargo slots of the
creature it summons, one step per authored level. A level without a
creature, a pet scroll and a scroll without a creature carry nothing, as
the summon refuses them. The shard's rules show: a scaled speed and the
raised transport bag.
================
*/
func TestRideScrollRowsReadTheSummonedCreature(t *testing.T) {
	items := rideScrollFixture()
	items.once.Do(func() {})
	want := []RideScrollRow{
		{Item: 10, Steps: []RideScrollStep{{Level: 0, Speed: 90, Slots: 0}}},
		{Item: 20, Steps: []RideScrollStep{{Level: 1, Speed: 40, Slots: 30}, {Level: 20, Speed: 45, Slots: 60}}},
	}
	if got := items.RideScrollRows(companion.PetInventoryPages{}); !reflect.DeepEqual(got, want) {
		t.Fatalf("native rows = %+v, want %+v", got, want)
	}
	// The shard's rules land on the same rows the summon reads.
	items.charactersByCodename["COS_C_HORSE1"].RunSpeed *= 1.3
	want[0].Steps[0].Speed = 116
	want[1].Steps[0].Slots, want[1].Steps[1].Slots = 2*companion.PetInventoryPageSlots, 60
	if got := items.RideScrollRows(companion.PetInventoryPages{Transport: 2}); !reflect.DeepEqual(got, want) {
		t.Fatalf("shard rows = %+v, want %+v", got, want)
	}
}

/*
================
TestBootstrapPublishesRideScrollValuesOnlyWhenAsked

Off is native: the entry blob names no table. On, the table reaches the
client under "rideScrollValues".
================
*/
func TestBootstrapPublishesRideScrollValuesOnlyWhenAsked(t *testing.T) {
	items := rideScrollFixture()
	items.once.Do(func() {})
	deps := &Deps{Items: items}
	if rows := rideScrollValues(deps); rows != nil {
		t.Fatalf("off: %+v", rows)
	}
	deps.ClientComforts.RideScrollValues = true
	rows := rideScrollValues(deps)
	if len(rows) != 2 {
		t.Fatalf("on: %+v", rows)
	}
	for _, on := range []bool{false, true} {
		result := &BootstrapResult{
			NativeResult: nativeResultSuccess, Character: &Character{Name: "keeper", AccountID: "a"},
			LocalPlayerEntry: &LocalPlayerEntry{RaceKey: RaceKeyChina},
			ChatMessages:     []string{}, SystemMessages: []string{}, Packets: []Packet{},
		}
		if on {
			result.RideScrollValues = rows
		}
		blob, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		carries := strings.Contains(string(blob), `"rideScrollValues":[{"item":10,"steps":[{"level":0,"speed":90,"slots":0}]}`)
		if carries != on || (!on && strings.Contains(string(blob), "rideScrollValues")) {
			t.Fatalf("on=%v: blob carries the table = %v", on, carries)
		}
	}
	t.Setenv(EnvRideScrollValues, "on")
	comforts, err := ClientComfortsFromEnv()
	if err != nil || !comforts.RideScrollValues {
		t.Fatalf("env on: %+v, %v", comforts, err)
	}
}

/*
================
TestShippedRideScrollsCarrySpeedAndSlots

Over the shipped game data: every vehicle scroll resolves to at least one
creature with a speed, its steps ascend, and a transport carries a bag.
================
*/
func TestShippedRideScrollsCarrySpeedAndSlots(t *testing.T) {
	rows := sharedShippedItems(t).RideScrollRows(companion.PetInventoryPages{})
	if len(rows) == 0 {
		t.Fatal("the shipped item data names no vehicle scroll")
	}
	levelled, cargo := 0, 0
	for _, row := range rows {
		for index, step := range row.Steps {
			if step.Speed == 0 {
				t.Fatalf("item %d level %d: no speed", row.Item, step.Level)
			}
			if index > 0 && step.Level <= row.Steps[index-1].Level {
				t.Fatalf("item %d: steps do not ascend: %+v", row.Item, row.Steps)
			}
			if step.Slots > 0 {
				cargo++
			}
		}
		if len(row.Steps) > 1 {
			levelled++
		}
	}
	if levelled == 0 || cargo == 0 {
		t.Fatalf("%d scroll(s): %d with levels, %d step(s) with a bag; want both", len(rows), levelled, cargo)
	}
	t.Logf("%d vehicle scroll(s), %d with levels, %d step(s) with a bag; first %+v", len(rows), levelled, cargo, rows[0])
}
