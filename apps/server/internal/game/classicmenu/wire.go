/*
===========================================================================

wire.go - the menu's two projections and its one request

Port-only, not native. The opcodes are free on both sides: no v1.150
packet uses them, and they sit apart from the port's other own opcodes.
Nothing is sent or answered while SRO_SR_CLASSIC_MENU is off.

	S->C 0x3FE0  the menu: JSON {version, entries: [{id, title, icon, kind, url}]}
	             (url only on a link entry)
	S->C 0x3FE1  a text page: JSON {version, entry, title, lines: [{style, text}]}
	C->S 0x7FE0  u8 operation, u16 entry (little-endian)
	             operation 0 asks for the menu (entry 0), 1 opens an entry,
	             2 opens one view of an entry: a fourth byte names the view,
	             3 presses the button of a lobby card: a u16 names the mode

The bodies are JSON, as the arena chest's projection is: bounded text the
operator wrote, read by a client that validates every field. A condition
never travels: the client learns only what its player may see.

===========================================================================
*/

package classicmenu

import (
	"encoding/binary"
	"encoding/json"
	"strings"
)

// The opcodes of the menu.
const (
	OpMenu    uint16 = 0x3FE0
	OpPage    uint16 = 0x3FE1
	OpRequest uint16 = 0x7FE0
)

// ProjectionVersion is the shape of both JSON bodies.
const ProjectionVersion = 1

// The operations of a request.
const (
	RequestList byte = 0
	RequestOpen byte = 1
	RequestView byte = 2
	RequestAct  byte = 3
)

// requestBytes is the exact length of a list or open request; a view
// request carries one byte more.
const (
	requestBytes     = 3
	viewRequestBytes = 4
	actRequestBytes  = 5
)

// menuEntry is one entry as the client reads it.
type menuEntry struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
	Kind  string `json:"kind"`
	URL   string `json:"url,omitempty"`
}

// menuProjection is the 0x3FE0 body.
type menuProjection struct {
	Version int         `json:"version"`
	Entries []menuEntry `json:"entries"`
}

// pageLine is one line of a page as the client reads it.
type pageLine struct {
	Style string `json:"style"`
	Text  string `json:"text"`
}

// pageProjection is the 0x3FE1 body.
type pageProjection struct {
	Version int        `json:"version"`
	Entry   int        `json:"entry"`
	Title   string     `json:"title"`
	Lines   []pageLine `json:"lines"`
}

/*
================
EncodeMenu

The 0x3FE0 body for the entries a player sees. An empty list is sent as
such: it tells the client that the menu exists and holds nothing now.
================
*/
func EncodeMenu(entries []Entry) []byte {
	projection := menuProjection{Version: ProjectionVersion, Entries: make([]menuEntry, 0, len(entries))}
	for _, entry := range entries {
		projection.Entries = append(projection.Entries, menuEntry{
			ID: entry.ID, Title: entry.Title, Icon: entry.Icon, Kind: wireKind(entry.Kind), URL: entry.Link,
		})
	}
	// Only bounded numbers and validated text: marshalling cannot fail.
	payload, _ := json.Marshal(projection)
	return payload
}

/*
================
wireKind

The kind as the client knows it. Every entry whose answer is a list the
server builds (table.go) is a "table" to the client, whatever the list
holds, so a new list needs no new client.
================
*/
func wireKind(kind Kind) string {
	if kind == KindUniques || kind == KindEvents || kind == KindRanking {
		return "table"
	}
	if kind == KindBattleground {
		return "lobby"
	}
	if kind == KindIngameMacro {
		return "macro"
	}
	return strings.ToLower(string(kind))
}

/*
================
EncodePage

The 0x3FE1 body for one opened text page.
================
*/
func EncodePage(entry Entry, lines []Line) []byte {
	projection := pageProjection{Version: ProjectionVersion, Entry: entry.ID, Title: entry.Title, Lines: make([]pageLine, 0, len(lines))}
	for _, line := range lines {
		projection.Lines = append(projection.Lines, pageLine{Style: strings.ToLower(string(line.Style)), Text: line.Text})
	}
	// Only bounded numbers and validated text: marshalling cannot fail.
	payload, _ := json.Marshal(projection)
	return payload
}

/*
================
DecodeView

A 0x7FE0 body of the view operation: the entry and the view it names.
False for any other length or operation, or an entry out of range.
================
*/
func DecodeView(payload []byte) (entry, view int, ok bool) {
	if len(payload) != viewRequestBytes || payload[0] != RequestView {
		return 0, 0, false
	}
	entry = int(binary.LittleEndian.Uint16(payload[1:]))
	return entry, int(payload[3]), entry >= 1 && entry <= MaxNumber
}

/*
================
DecodeAct

A 0x7FE0 body of the act operation: the lobby entry and the mode whose
card button was pressed. False for any other length or operation, or a
number out of range.
================
*/
func DecodeAct(payload []byte) (entry, mode int, ok bool) {
	if len(payload) != actRequestBytes || payload[0] != RequestAct {
		return 0, 0, false
	}
	entry, mode = int(binary.LittleEndian.Uint16(payload[1:])), int(binary.LittleEndian.Uint16(payload[3:]))
	return entry, mode, entry >= 1 && entry <= MaxNumber && mode >= 1 && mode <= MaxNumber
}

/*
================
DecodeRequest

A 0x7FE0 body: the operation and the entry it names. False for any other
length, an unknown operation, a list request that names an entry or an
open request that names none.
================
*/
func DecodeRequest(payload []byte) (operation byte, entry int, ok bool) {
	if len(payload) != requestBytes {
		return 0, 0, false
	}
	operation, entry = payload[0], int(binary.LittleEndian.Uint16(payload[1:]))
	switch operation {
	case RequestList:
		return operation, entry, entry == 0
	case RequestOpen:
		return operation, entry, entry >= 1 && entry <= MaxNumber
	}
	return 0, 0, false
}
