package enterworld

import (
	"opensro.online/server/internal/game/world/fortress"
	"opensro.online/server/internal/game/world/instance"
)

// DefaultSiegeFortressDataRows is the exact enabled v1.150 projection of
// textdata/siegefortress.txt loaded by client 7F22D0 case 0x36 into
// CGlobalDataManager+0x488.
//
// The last source column is deliberately retained: client 5D8930 resolves the
// selected fortress official's effective RefObj codename and client 7D4B90
// matches it against the record's final +0x20 wstring (character data begins
// at +0x24). Dropping that column makes the 0x34 fortress-application row a
// silent no-op even though the NPC and menu render correctly.
func DefaultSiegeFortressDataRows() []SiegeFortressDataRow {
	return []SiegeFortressDataRow{
		{
			FortressID:      1,
			Icon:            "etc/fort_jangan.ddj",
			CodeName:        "FORTRESS_JANGAN",
			NameStrID:       "SN_FORTRESS_JANGAN",
			OfficialNpcCode: "NPC_CH_FORTRESS_OFFICIAL",
			RequestFee:      5000000,
			TaxTargets:      63,
		},
	}
}

// constantinopleSiegeFortressRow is the v1.696 siegefortress.txt
// Constantinople row (id 4), the projection DefaultSiegeFortressDataRows
// makes for Jangan. Port-only, not native: it joins the list only while
// SRO_FORT_CONSTANTINOPLE is on, the switch that also builds the
// fortress's regions and event zones; off is exactly the shipped list.
var constantinopleSiegeFortressRow = SiegeFortressDataRow{
	FortressID:      4,
	Icon:            "etc/fort_constantinople.ddj",
	CodeName:        "FORTRESS_CONSTANTINOPLE",
	NameStrID:       "SN_FORTRESS_CONSTANTINOPLE",
	OfficialNpcCode: "NPC_EU_FORTRESS_OFFICIAL",
	RequestFee:      5000000,
	TaxTargets:      63,
}

// hotanSiegeFortressRow is the later clients' siegefortress.txt Hotan row
// (id 3), projected as the Jangan row is. Port-only, not native: it joins
// the list only while SRO_FORT_HOTAN is on.
var hotanSiegeFortressRow = SiegeFortressDataRow{
	FortressID:      3,
	Icon:            "etc/fort_hotan.ddj",
	CodeName:        "FORTRESS_HOTAN",
	NameStrID:       "SN_FORTRESS_HOTAN",
	OfficialNpcCode: "NPC_KT_FORTRESS_OFFICIAL",
	RequestFee:      5000000,
	TaxTargets:      63,
}

// fortressOfficialIDs is the raw characterdata codename index
// (enterworld.TextdataItems).
type fortressOfficialIDs interface {
	CharacterRefObjIDByCodename(codename string) (uint32, bool)
}

/*
================
ServedSiegeFortressDataRows

The fortress rows this shard's switches leave in (port-only, not native,
fortress/switches.go): the shipped Jangan row unless its switch is off,
the Hotan and the Constantinople rows while their switches are on, in
fortress id order.
================
*/
func ServedSiegeFortressDataRows() []SiegeFortressDataRow {
	var rows []SiegeFortressDataRow
	for _, row := range append(DefaultSiegeFortressDataRows(), hotanSiegeFortressRow, constantinopleSiegeFortressRow) {
		if fortress.Served(row.CodeName) {
			rows = append(rows, row)
		}
	}
	return rows
}

/*
================
siegeFortressRows

The served rows with each official's RefObjID resolved from character
data; the authority catalog and the world's structures come from the
built tables, not from this projection.

The id resolves through the complete codename index, not
CharacterRefByCodename: the officials are stationary NPC rows (MaxHP
0), the full character reference refuses them, and a miss here ships
the row with no id, which leaves the fortress war window's list empty
(#4475).
================
*/
func siegeFortressRows(deps *Deps) []SiegeFortressDataRow {
	rows := ServedSiegeFortressDataRows()
	if deps == nil {
		return rows
	}
	characters, ok := deps.Items.(fortressOfficialIDs)
	if !ok {
		return rows
	}
	for i := range rows {
		if id, found := characters.CharacterRefObjIDByCodename(rows[i].OfficialNpcCode); found {
			rows[i].OfficialRefObjID = id
		}
	}
	return rows
}

// DefaultGameWorldDataRows projects the browser's fortress-name fields from
// the complete shipped catalog, including its native allocation inputs.
func DefaultGameWorldDataRows() []GameWorldDataRow {
	definitions := instance.Shipped()
	rows := make([]GameWorldDataRow, len(definitions))
	for i, definition := range definitions {
		rows[i] = GameWorldDataRow{GameWorldID: uint16(definition.ID), CodeName: definition.CodeName, WarName: definition.Strings[0]}
	}
	return rows
}
