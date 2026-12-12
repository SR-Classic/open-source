/*
===========================================================================

switches_test.go - one switch per fortress, both settings

===========================================================================
*/
package fortress

import (
	"testing"

	"opensro.online/server/internal/domain"
)

/*
================
TestFortressSwitchesDefaultToTheNativeGame

Unset, Jangan is served and Constantinople is not; each switch turns its
own fortress alone, and a fortress without a switch is the data's word.
================
*/
func TestFortressSwitchesDefaultToTheNativeGame(t *testing.T) {
	t.Setenv(EnvJangan, "")
	t.Setenv(EnvConstantinople, "")
	if !Served(CodeJangan) || Served(CodeConstantinople) || !Served("FORTRESS_UNKNOWN") {
		t.Fatalf("defaults: jangan %t constantinople %t unknown %t", Served(CodeJangan), Served(CodeConstantinople), Served("FORTRESS_UNKNOWN"))
	}
	t.Setenv(EnvJangan, "off")
	if Served(CodeJangan) || Served(CodeConstantinople) {
		t.Fatal("jangan off must close jangan and leave constantinople alone")
	}
	t.Setenv(EnvConstantinople, "on")
	if Served(CodeJangan) || !Served(CodeConstantinople) {
		t.Fatal("constantinople on must open constantinople and leave jangan alone")
	}
	if Served(CodeHotan) {
		t.Fatal("hotan is served without its switch")
	}
	t.Setenv(EnvHotan, "on")
	if !Served(CodeHotan) || Served(CodeJangan) {
		t.Fatal("hotan on must open hotan and leave jangan alone")
	}
	if err := CheckSwitches(); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvJangan, "maybe")
	if err := CheckSwitches(); err == nil {
		t.Fatal("a malformed switch must stop the boot")
	}
}

/*
================
TestSwitchedOffFortressKeepsItsStoredRows

A fortress its switch keeps out has no record. The holder the store keeps
for it neither stops the restore nor changes; a request for it is dropped,
so no guild stays applied to a fortress it cannot reach.
================
*/
func TestSwitchedOffFortressKeepsItsStoredRows(t *testing.T) {
	t.Setenv(EnvJangan, "off")
	t.Setenv(EnvConstantinople, "on")
	store := &memoryFortressStore{
		records:  map[uint32]domain.FortressRecord{1: {FortressID: 1, GuildID: 7}},
		requests: map[int64]domain.FortressRequestRecord{9: {FortressID: 1, GuildID: 9, Kind: 1}},
	}
	served, dormant := SplitServed([]Catalog{{ID: 1, CodeName: CodeJangan}, {ID: 4, CodeName: CodeConstantinople}})
	if len(served) != 1 || served[0].ID != 4 || len(dormant) != 1 || dormant[0] != 1 {
		t.Fatalf("split: served %+v dormant %v", served, dormant)
	}
	a := New(served)
	a.LeaveStored(dormant)
	if err := a.Restore("d", store); err != nil {
		t.Fatalf("restore over a switched-off fortress: %v", err)
	}
	if _, ok := a.Get("d", 1); ok {
		t.Fatal("the switched-off fortress has a record")
	}
	if a.GuildHoldsFortress("d", 7) || a.Empty() {
		t.Fatal("the switched-off fortress's holder counts as a holder, or the shard reads as empty")
	}
	if store.records[1].GuildID != 7 {
		t.Fatalf("the stored holder changed: %+v", store.records)
	}
	if len(store.requests) != 0 {
		t.Fatalf("the request for the switched-off fortress stayed: %+v", store.requests)
	}
	// Without the switch the same stored row is a fortress nobody serves.
	if err := New(served).Restore("d", store); err == nil {
		t.Fatal("an unserved stored fortress must still stop the restore")
	}
	if !New(nil).Empty() {
		t.Fatal("a shard with every fortress off is empty")
	}
}
