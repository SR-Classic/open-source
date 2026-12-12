/*
===========================================================================

wire.go - what the client is told about achievements and titles, and what it asks

Port-only, not native (SRO_SR_CLASSIC_ACHIEVEMENTS). Three frames of the
shard's own, free in this tree and upstream's, unknown to an older client,
which drops them:

	S->C 0x3FF2  JSON {"v":1,"full":true|false,"titles":[{"n":name,
	             "t":title text,"c":"#rrggbb","chat":1}]}
	             the title roster: who wears which title, chat 1 when the
	             title also stands in chat (left out otherwise). full
	             replaces the client's whole map (at game ready, always,
	             even empty: every online character wearing a title); a
	             change merges into it, and "t":"" removes the name.
	S->C 0x3FF3  JSON version 3: the player's whole catalogue (Window
	             below): his worn title, points and finished goals, the
	             categories in use, every title a goal grants (also as
	             its Server First) or he owns with the goal granting it, every achievement with
	             its counter and its tiers (text, count, when finished,
	             cap, points, title, reward items by reference id, and
	             the Server First: its title and, once claimed, who won
	             it and when), and every Server First of the server, the
	             Hall of Fame. The order is the
	             table's, so one state always encodes to the same bytes.
	C->S 0x7FF3  u8 op, u32 id (little-endian): 1 send me 0x3FF3,
	             2 wear title id, 3 take the worn title off.

Names are the stored character names, the bytes the spawn row carries,
so nameplate and chat find the same entry.

===========================================================================
*/

package achievements

import (
	"encoding/binary"
	"encoding/json"
	"strings"

	"opensro.online/server/internal/domain"
)

// The opcodes.
const (
	OpRoster  uint16 = 0x3FF2
	OpWindow  uint16 = 0x3FF3
	OpRequest uint16 = 0x7FF3
)

// The versions of the two JSON bodies.
const (
	RosterVersion = 1
	WindowVersion = 3
)

// The ops of a 0x7FF3 request.
const (
	RequestWindow uint8 = 1
	RequestWear   uint8 = 2
	RequestRemove uint8 = 3
)

// requestBytes is the width of a 0x7FF3 body: u8 op, u32 id.
const requestBytes = 5

/*
================
RosterEntry

One name and the title it wears; an empty Text removes the name. Chat is
1 when the title also stands before the name in chat.
================
*/
type RosterEntry struct {
	Name  string `json:"n"`
	Text  string `json:"t"`
	Color string `json:"c"`
	Chat  int    `json:"chat,omitempty"`
}

// roster is the 0x3FF2 body.
type roster struct {
	Version int           `json:"v"`
	Full    bool          `json:"full"`
	Titles  []RosterEntry `json:"titles"`
}

/*
================
TitleSource

The goal that grants a title first (lowest goal id): its group and tier.
================
*/
type TitleSource struct {
	Group string `json:"group"`
	Tier  int    `json:"tier"`
}

/*
================
WindowTitle

One title of the window. From names the goal that grants it first (the
lowest id), or for a Server First title the goal whose first it is; it is
left out for an owned title no active goal grants.
================
*/
type WindowTitle struct {
	ID    uint32       `json:"id"`
	Name  string       `json:"name"`
	Color string       `json:"color"`
	Chat  int          `json:"chat"`
	Owned bool         `json:"owned"`
	From  *TitleSource `json:"from,omitempty"`
}

/*
================
WindowItem

One reward item of a tier: its reference id and how many.
================
*/
type WindowItem struct {
	ID    uint32 `json:"id"`
	Count int    `json:"n"`
}

/*
================
WindowTier

One tier of an achievement. Done is when it was finished (Unix ms), 0 when
not; Cap is the level cap it waits for while the shard has not reached
it, else 0; Title is the title it grants, 0 for none. First is the title
of its Server First, 0 for none; once it is claimed, FirstBy names the
winners and FirstAt says when (both left out before).
================
*/
type WindowTier struct {
	ID      uint32       `json:"id"`
	Tier    int          `json:"tier"`
	Text    string       `json:"text"`
	Count   int64        `json:"count"`
	Done    int64        `json:"done"`
	Cap     int64        `json:"cap"`
	Points  int          `json:"points"`
	Title   uint32       `json:"title"`
	Items   []WindowItem `json:"items"`
	First   uint32       `json:"first"`
	FirstBy []string     `json:"firstBy,omitempty"`
	FirstAt int64        `json:"firstAt,omitempty"`
}

/*
================
WindowFirst

One Server First of the Hall of Fame: the goal (its id, group and tier),
its title, and who won it when; By is empty and At 0 while nobody did.
================
*/
type WindowFirst struct {
	Goal  uint32   `json:"goal"`
	Group string   `json:"group"`
	Tier  int      `json:"tier"`
	Title uint32   `json:"title"`
	By    []string `json:"by"`
	At    int64    `json:"at"`
}

/*
================
WindowAchievement

One achievement: its group, name and category, how far the character is
(its counter, its level for LEVEL, its best normal plus for ALCHEMY_PLUS,
its PvP rank for PVP_RANK, 1 for a CATEGORY he has finished) and its
tiers in rising order.
================
*/
type WindowAchievement struct {
	Group    string       `json:"group"`
	Name     string       `json:"name"`
	Category string       `json:"category"`
	Have     int64        `json:"have"`
	Tiers    []WindowTier `json:"tiers"`
}

/*
================
Window

The 0x3FF3 body. Points is the sum of the finished goals' points; Done
and Total count the finished and the active goals. Firsts are the active
goals with a Server First, in id order.
================
*/
type Window struct {
	Version      int                 `json:"v"`
	Worn         uint32              `json:"worn"`
	Points       int                 `json:"points"`
	Done         int                 `json:"done"`
	Total        int                 `json:"total"`
	Categories   []string            `json:"categories"`
	Titles       []WindowTitle       `json:"titles"`
	Achievements []WindowAchievement `json:"achievements"`
	Firsts       []WindowFirst       `json:"firsts"`
}

/*
================
View

What a window is read against beside the character: the shard's level
cap stage (0 for none), the PvP rank the character holds (0 for none) and
the server's Server Firsts (nil for none claimed).
================
*/
type View struct {
	Cap     int64
	PvpRank int64
	Firsts  *Firsts
}

/*
================
DecodeRequest

The op and id of a 0x7FF3 body; false for any other body.
================
*/
func DecodeRequest(payload []byte) (op uint8, id uint32, ok bool) {
	if len(payload) != requestBytes {
		return 0, 0, false
	}
	op = payload[0]
	if op < RequestWindow || op > RequestRemove {
		return 0, 0, false
	}
	return op, binary.LittleEndian.Uint32(payload[1:]), true
}

/*
================
EncodeRequest

A 0x7FF3 body, as the client sends it (for tests and tools).
================
*/
func EncodeRequest(op uint8, id uint32) []byte {
	payload := make([]byte, requestBytes)
	payload[0] = op
	binary.LittleEndian.PutUint32(payload[1:], id)
	return payload
}

/*
================
EncodeRoster

The 0x3FF2 body: the whole roster (full) or a change.
================
*/
func EncodeRoster(full bool, entries []RosterEntry) []byte {
	if entries == nil {
		entries = []RosterEntry{}
	}
	// Only the table's checked texts and stored names: marshalling cannot fail.
	payload, _ := json.Marshal(roster{Version: RosterVersion, Full: full, Titles: entries})
	return payload
}

/*
================
Table.RosterEntry

The roster entry of c: its worn title, or a removal when it wears none.
================
*/
func (t *Table) RosterEntry(c *domain.Character) RosterEntry {
	title := t.WornTitle(c)
	if title == nil {
		return RosterEntry{Name: c.Name}
	}
	return RosterEntry{Name: c.Name, Text: title.Name, Color: title.Color, Chat: chatFlag(title)}
}

/*
================
chatFlag

1 for a title that also stands in chat, else 0.
================
*/
func chatFlag(title *Title) int {
	if title.Chat {
		return 1
	}
	return 0
}

/*
================
Table.have

How far c is with goal: its counter, its level for a LEVEL goal, its PvP
rank for a PVP_RANK goal, and 1 for a CATEGORY goal of a category it has
finished (0 before).
================
*/
func (t *Table) have(c *domain.Character, goal *Goal, view View) int64 {
	switch goal.Kind {
	case KindLevel:
		if c.Level == nil || *c.Level < 1 {
			return 1
		}
		return *c.Level
	case KindPvpRank:
		return view.PvpRank
	case KindCategory:
		if isDone(c, goal.ID) || t.categoryComplete(c, goal.Target, view.Cap) {
			return 1
		}
		return 0
	}
	return counter(c, goal.Key)
}

/*
================
claimNames

The names of a claim's winners.
================
*/
func claimNames(claim Claim) []string {
	names := make([]string, 0, len(claim.By))
	for _, holder := range claim.By {
		names = append(names, holder.Name)
	}
	return names
}

/*
================
Table.Window

c's whole catalogue as view reads it. A finished goal the table no
longer has counts for nothing.
================
*/
func (t *Table) Window(c *domain.Character, view View) Window {
	shardCap := view.Cap
	window := Window{Version: WindowVersion, Total: len(t.Goals), Categories: append([]string{}, t.Categories...),
		Titles: []WindowTitle{}, Achievements: make([]WindowAchievement, 0, len(t.Groups)), Firsts: make([]WindowFirst, 0, len(t.Firsts))}
	if worn := t.WornTitle(c); worn != nil {
		window.Worn = worn.ID
	}
	var owned, done map[uint32]int64
	if c.SrAchievements != nil {
		owned, done = c.SrAchievements.Titles, c.SrAchievements.Done
	}
	for index := range t.Titles {
		title := &t.Titles[index]
		_, has := owned[title.ID]
		// Every Server First title of an active goal is listed, owned or
		// not: the Hall of Fame draws its name and colour from this list.
		first := t.firstGoal[title.ID]
		if first == nil {
			first = t.firstOf[title.ID]
		}
		if !has && first == nil {
			continue
		}
		entry := WindowTitle{ID: title.ID, Name: title.Name, Color: title.Color, Chat: chatFlag(title), Owned: has}
		if first != nil {
			entry.From = &TitleSource{Group: first.Group, Tier: first.Tier}
		}
		window.Titles = append(window.Titles, entry)
	}
	for index := range t.Groups {
		group := &t.Groups[index]
		achievement := WindowAchievement{Group: group.Codename, Name: group.Name, Category: group.Category,
			Have: t.have(c, group.Goals[0], view), Tiers: make([]WindowTier, 0, len(group.Goals))}
		for _, goal := range group.Goals {
			tier := WindowTier{ID: goal.ID, Tier: goal.Tier, Text: goal.Text, Count: goal.Count, Done: done[goal.ID],
				Points: goal.Points, Title: goal.Title, Items: make([]WindowItem, 0, len(goal.Items)), First: goal.First}
			if goal.Locked(shardCap) {
				tier.Cap = goal.Cap
			}
			if claim, taken := view.Firsts.Of(goal.ID); taken && goal.First != 0 {
				tier.FirstBy, tier.FirstAt = claimNames(claim), claim.At
			}
			for _, item := range goal.Items {
				tier.Items = append(tier.Items, WindowItem{ID: item.RefObjID, Count: item.Count})
			}
			if tier.Done != 0 {
				window.Done++
				window.Points += goal.Points
			}
			achievement.Tiers = append(achievement.Tiers, tier)
		}
		window.Achievements = append(window.Achievements, achievement)
	}
	for _, goal := range t.Firsts {
		first := WindowFirst{Goal: goal.ID, Group: goal.Group, Tier: goal.Tier, Title: goal.First, By: []string{}}
		if claim, taken := view.Firsts.Of(goal.ID); taken {
			first.By, first.At = claimNames(claim), claim.At
		}
		window.Firsts = append(window.Firsts, first)
	}
	return window
}

/*
================
EncodeWindow

The 0x3FF3 body.
================
*/
func EncodeWindow(window Window) []byte {
	if window.Categories == nil {
		window.Categories = []string{}
	}
	if window.Titles == nil {
		window.Titles = []WindowTitle{}
	}
	if window.Achievements == nil {
		window.Achievements = []WindowAchievement{}
	}
	if window.Firsts == nil {
		window.Firsts = []WindowFirst{}
	}
	// Only the table's checked texts and numbers: marshalling cannot fail.
	payload, _ := json.Marshal(window)
	return payload
}

// The notices a finished goal sends, as the shard's chat notice lines.
const (
	noticeComplete  = "Achievement complete: "
	noticeNewTitle  = "New title unlocked: "
	noticeFirst     = " is the first on the server: "
	NoticeInBag     = "Reward placed in your inventory."
	NoticeInStorage = "Inventory full: reward placed in your storage."
	NoticeLost      = "Inventory and storage full: reward lost."
)

/*
================
CompleteNotice

"Achievement complete: Monster hunting II"; a group of one tier is named
alone.
================
*/
func CompleteNotice(goal *Goal) string {
	return noticeComplete + goal.Shown
}

/*
================
TitleNotice
================
*/
func TitleNotice(title *Title) string {
	return noticeNewTitle + title.Name
}

/*
================
FirstNotice

What every online player reads when a Server First is won: "Hunter is the first
on the server: Character level VI!", a
party's names joined with ", ".
================
*/
func FirstNotice(names []string, goal *Goal) string {
	return strings.Join(names, ", ") + noticeFirst + goal.Shown + "!"
}
