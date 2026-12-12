/*
===========================================================================

lobby.go - the lobby window as the server describes it to the client

Port-only, not native. A BATTLEGROUND entry opens the lobby: a tab per
category and, on the open tab, a card per game mode. The server sends the
cards finished, as it sends lists (table.go): the client draws what it is
told and decides nothing.

	S->C 0x3FE3  JSON {version, entry, title, tabs: [{id, title}], tab,
	             cards: [{id, title, icon, subtitle, status, tone, have,
	             need, max, line, action, enabled}], note}

A card's status is one word with a tone (as a list's cell); have, need and
max are the players signed up, the players that start the mode and the
players that fill it (need 0 draws no bar); line is one sentence about the
moment; action is the label of the card's button and enabled whether it
can be pressed (an empty action draws no button). The client asks for
another tab with the view operation, like the boards of a ranking.

===========================================================================
*/

package classicmenu

import "encoding/json"

// OpLobby is the opcode of a lobby answer.
const OpLobby uint16 = 0x3FE3

// MaxLobbyCards bounds the cards of one tab; the client refuses more.
const MaxLobbyCards = 24

/*
================
Card

One game mode on the open tab.
================
*/
type Card struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Icon     string `json:"icon"`
	Subtitle string `json:"subtitle"`
	Status   string `json:"status"`
	Tone     Tone   `json:"tone,omitempty"`
	Have     int    `json:"have"`
	Need     int    `json:"need"`
	Max      int    `json:"max"`
	Line     string `json:"line"`
	Action   string `json:"action"`
	Enabled  bool   `json:"enabled"`
}

/*
================
Lobby

The lobby as one reader sees it: the tabs, the open one and its cards.
================
*/
type Lobby struct {
	Tabs  []Tab
	Tab   int
	Cards []Card
	Note  string
}

// lobbyProjection is the 0x3FE3 body.
type lobbyProjection struct {
	Version int    `json:"version"`
	Entry   int    `json:"entry"`
	Title   string `json:"title"`
	Tabs    []Tab  `json:"tabs"`
	Tab     int    `json:"tab"`
	Cards   []Card `json:"cards"`
	Note    string `json:"note"`
}

/*
================
EncodeLobby

The 0x3FE3 body for one opened lobby. Cards and tabs past their bounds are
left out and every text is cut to its bound.
================
*/
func EncodeLobby(entry Entry, lobby Lobby) []byte {
	tabs := lobby.Tabs
	if len(tabs) > MaxTableTabs {
		tabs = tabs[:MaxTableTabs]
	}
	cards := make([]Card, 0, min(len(lobby.Cards), MaxLobbyCards))
	for _, card := range lobby.Cards {
		if len(cards) == MaxLobbyCards {
			break
		}
		card.Title = cutRunes(card.Title, MaxTitleRunes)
		card.Subtitle = cutRunes(card.Subtitle, MaxCellRunes)
		card.Status = cutRunes(card.Status, MaxTitleRunes)
		card.Line = cutRunes(card.Line, MaxCellRunes)
		card.Action = cutRunes(card.Action, MaxTitleRunes)
		cards = append(cards, card)
	}
	projection := lobbyProjection{
		Version: ProjectionVersion, Entry: entry.ID, Title: entry.Title,
		Tabs: append([]Tab{}, tabs...), Tab: lobby.Tab, Cards: cards, Note: cutRunes(lobby.Note, MaxFilledRunes),
	}
	// Only bounded numbers and text: marshalling cannot fail.
	payload, _ := json.Marshal(projection)
	return payload
}
