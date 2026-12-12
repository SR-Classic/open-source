/*
===========================================================================

classicmenu.go - the shard's own in-game menu from its two tables

Port-only, not native: the original has no such menu. With
SRO_SR_CLASSIC_MENU on, the shard offers its players a menu of entries the
operator writes as data; unset or "off" the tables are never read, nothing
is sent and the client shows no menu.

The tables are data, not code, beside the other text tables:

	classicmenudata.txt      service, entry, order, title, icon, kind,
	                         content, condition
	classicmenupagedata.txt  service, page, order, style, text

An entry is one line of the menu. Its kind says what a click opens. LINK
opens a web address in a new browser tab; the address is the entry's
content, and only an https address is accepted, so the menu can never be
made to open anything else. PAGE is a text page whose lines are the rows
of the page table
that carry the entry's content number; a line may hold placeholders the
server fills when the page is opened (placeholder.go). Its condition says when a player
sees the entry at all. The server alone evaluates conditions, when it
lists the menu and again when an entry is opened, so a client never opens
what its player may not see.

A row whose first cell is not "1" is out of service, as in the game's own
tables, so a comment or header line never counts and an entry is switched
off by writing 0 in front of it. Every row in service is checked at
startup: an unknown kind or condition, a page without lines or two entries
with one number fail the start, so a half-read menu never reaches a player.

===========================================================================
*/

package classicmenu

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// EnvClassicMenu names the setting: "on" serves the menu.
const EnvClassicMenu = "SRO_SR_CLASSIC_MENU"

// The tables in the text data directory.
const (
	EntryTableFile = "classicmenudata.txt"
	PageTableFile  = "classicmenupagedata.txt"
)

// The widths of one row of each table: the cells named in the banner. A
// page row may end before its text: that is an empty line of the page.
const (
	entryColumns = 8
	pageColumns  = 4
)

// The bounds of the cells. They keep one projection small enough to send
// on every opening of the menu.
const (
	// MaxEntries is how many entries in service the menu holds.
	MaxEntries = 32
	// MaxNumber bounds an entry, page and order number; the request
	// carries an entry number in two bytes.
	MaxNumber = 9999
	// MaxTitleRunes bounds an entry's title, one line of the menu.
	MaxTitleRunes = 40
	// MaxIconBytes bounds an icon's path.
	MaxIconBytes = 96
	// MaxLinkBytes bounds the address of a LINK entry.
	MaxLinkBytes = 200
	// MaxPageLines bounds the lines of one page.
	MaxPageLines = 60
	// MaxLineRunes bounds one line of a page; the client wraps it.
	MaxLineRunes = 300
)

/*
================
Kind

What a click on an entry opens.
================
*/
type Kind string

const (
	// KindPage is a text page read from the page table.
	KindPage Kind = "PAGE"
	// KindLink is a web address the client opens in a new browser tab.
	KindLink Kind = "LINK"
	// KindUniques is the list of the shard's unique monsters and whether
	// each is alive, built by the server when the entry is opened.
	KindUniques Kind = "UNIQUES"
	// KindEvents is the list of the shard's events and what each does now
	// (active, sign-up open, playing, upcoming), built like the uniques.
	KindEvents Kind = "EVENTS"
	// KindRanking is the shard's rankings, one board per tab, read from
	// the orderings the shard keeps for its community site.
	KindRanking Kind = "RANKING"
	// KindBattleground is the lobby: a tab per category and a card per game
	// mode, from the lobby's own two tables (battleground.go).
	KindBattleground Kind = "BATTLEGROUND"
	// KindIngameMacro is the shard's Ingame Macro (game/ingamemacro): the
	// client runs it, the entry only offers it. The entry table never
	// names this kind: the macro brings its entry from its own table
	// (Menu.AddIngameMacro), so the macro's setting alone decides whether
	// the menu has one, and the entry table reads the same with and
	// without the macro.
	KindIngameMacro Kind = "INGAME_MACRO"
)

// linkScheme is the only scheme a LINK entry may name.
const linkScheme = "https"

/*
================
Condition

When a player sees an entry.
================
*/
type Condition string

const (
	// ConditionAlways shows the entry to everyone.
	ConditionAlways Condition = "ALWAYS"
	// ConditionChristmas shows the entry while the Christmas event runs
	// (SRO_CHRISTMAS_EVENT inside its window).
	ConditionChristmas Condition = "EVENT_CHRISTMAS"
)

/*
================
Style

How the client draws one line of a page.
================
*/
type Style string

const (
	// StyleHead is a heading inside the page.
	StyleHead Style = "HEAD"
	// StyleText is a paragraph; an empty one is a blank line.
	StyleText Style = "TEXT"
)

/*
================
Entry

One entry of the menu in service.
================
*/
type Entry struct {
	ID    int
	Order int
	Title string
	Icon  string
	Kind  Kind
	// Content is the page number of a PAGE entry; Link is the address of
	// a LINK entry. An entry has one of them.
	Content   int
	Link      string
	Condition Condition
}

/*
================
Line

One line of a text page.
================
*/
type Line struct {
	Style Style
	Text  string
}

/*
================
State

What the conditions are checked against, as the server knows it at the
moment of the question. The zero State is a shard with no event running.
================
*/
type State struct {
	Christmas bool
	// IngameMacro: the shard offers its Ingame Macro.
	IngameMacro bool
}

/*
================
Menu

The loaded tables: the entries in menu order and the lines of every page.
A nil menu is the native game, which has none.
================
*/
type Menu struct {
	entries []Entry
	pages   map[int][]Line
	// battleground is the lobby a BATTLEGROUND entry opens; nil without one.
	battleground *Battleground
}

// iconPath is a path inside the client's interface art: lower-case
// names, forward slashes, one extension, never a step up or a drive.
var iconPath = regexp.MustCompile(`^[a-z0-9_]+(/[a-z0-9_]+)*\.[a-z0-9]+$`)

/*
================
ParseEnabled

"" and "off" keep the native game (false); "on" serves the menu. A
malformed value is an error so a typo never ships the other rule silently.
================
*/
func ParseEnabled(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", EnvClassicMenu, text)
}

/*
================
EnabledFromEnv
================
*/
func EnabledFromEnv() (bool, error) {
	return ParseEnabled(os.Getenv(EnvClassicMenu))
}

/*
================
Load

Reads and validates the two tables. read decodes one text table.
================
*/
func Load(dir string, read func(path string) [][]string) (*Menu, error) {
	var rows [2][][]string
	for i, name := range [2]string{EntryTableFile, PageTableFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("classicmenu: %s is on but %s is missing: %w", EnvClassicMenu, name, err)
		}
		rows[i] = read(path)
	}
	menu, err := Compile(rows[0], rows[1])
	if err != nil || !menu.hasKind(KindBattleground) {
		return menu, err
	}
	// The lobby's own tables are read only for a menu that opens the lobby.
	var lobbyRows [2][][]string
	for i, name := range [2]string{CategoryTableFile, ModeTableFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("classicmenu: %s has a %s entry but %s is missing: %w", EntryTableFile, KindBattleground, name, err)
		}
		lobbyRows[i] = read(path)
	}
	battleground, err := CompileBattleground(lobbyRows[0], lobbyRows[1])
	if err != nil {
		return nil, err
	}
	// The table of places is there only for a lobby with a mode that is
	// played on a field; such a mode without its places fails here.
	var pointRows [][]string
	if path := filepath.Join(dir, PointTableFile); fileExists(path) {
		pointRows = read(path)
	}
	if err := battleground.UsePoints(pointRows); err != nil {
		return nil, err
	}
	menu.battleground = battleground
	return menu, nil
}

/*
================
fileExists
================
*/
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

/*
================
Menu.hasKind

Whether an entry in service is of the kind.
================
*/
func (m *Menu) hasKind(kind Kind) bool {
	return slices.ContainsFunc(m.entries, func(entry Entry) bool { return entry.Kind == kind })
}

/*
================
Menu.Battleground

The lobby's categories and modes; nil for a menu without a lobby entry.
================
*/
func (m *Menu) Battleground() *Battleground {
	if m == nil {
		return nil
	}
	return m.battleground
}

/*
================
Menu.UseBattleground

Gives a compiled menu its lobby. Load does this from the tables; a caller
that compiled both from rows of its own does it here.
================
*/
func (m *Menu) UseBattleground(battleground *Battleground) {
	m.battleground = battleground
}

/*
================
Compile

The menu from decoded rows of the entry and page tables. Every row in
service is validated, and so is the whole: an entry number is used once,
and every page an entry names has lines. A menu with no entry in service
is valid; its players simply see none.
================
*/
func Compile(entryRows, pageRows [][]string) (*Menu, error) {
	menu := &Menu{pages: map[int][]Line{}}
	if err := menu.compilePages(pageRows); err != nil {
		return nil, err
	}
	if err := menu.compileEntries(entryRows); err != nil {
		return nil, err
	}
	return menu, nil
}

// pageRow is one page line with the order it is sorted by.
type pageRow struct {
	page, order int
	line        Line
}

/*
================
Menu.compilePages

The lines of each page, sorted by their order cell; rows that share an
order keep the order of the file.
================
*/
func (m *Menu) compilePages(rows [][]string) error {
	var lines []pageRow
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < pageColumns {
			return shortRow(PageTableFile, cols, pageColumns)
		}
		page, err := cellNumber(PageTableFile, cols, 1, "page", 1, MaxNumber)
		if err != nil {
			return err
		}
		order, err := cellNumber(PageTableFile, cols, 2, "order", 0, MaxNumber)
		if err != nil {
			return err
		}
		style := Style(strings.ToUpper(strings.TrimSpace(cols[3])))
		if style != StyleHead && style != StyleText {
			return fmt.Errorf("classicmenu: %s row %q: style %q is not %s or %s",
				PageTableFile, strings.Join(cols, " "), cols[3], StyleHead, StyleText)
		}
		text := ""
		if len(cols) > pageColumns {
			text = strings.TrimSpace(cols[pageColumns])
		}
		if err := cellText(PageTableFile, cols, "text", text, MaxLineRunes); err != nil {
			return err
		}
		if err := checkPlaceholders(PageTableFile, cols, text); err != nil {
			return err
		}
		if style == StyleHead && text == "" {
			return fmt.Errorf("classicmenu: %s row %q: a heading has no text", PageTableFile, strings.Join(cols, " "))
		}
		lines = append(lines, pageRow{page: page, order: order, line: Line{Style: style, Text: text}})
	}
	slices.SortStableFunc(lines, func(a, b pageRow) int { return cmp.Compare(a.order, b.order) })
	for _, row := range lines {
		if len(m.pages[row.page]) == MaxPageLines {
			return fmt.Errorf("classicmenu: %s page %d has more than %d lines", PageTableFile, row.page, MaxPageLines)
		}
		m.pages[row.page] = append(m.pages[row.page], row.line)
	}
	return nil
}

/*
================
Menu.compileEntries

The entries in menu order: by their order cell, then by their number.
================
*/
func (m *Menu) compileEntries(rows [][]string) error {
	seen := map[int]bool{}
	for _, cols := range rows {
		if !inService(cols) {
			continue
		}
		if len(cols) < entryColumns {
			return shortRow(EntryTableFile, cols, entryColumns)
		}
		entry, err := compileEntry(cols)
		if err != nil {
			return err
		}
		if entry.Kind == KindIngameMacro {
			return fmt.Errorf("classicmenu: %s entry %d: the Ingame Macro's entry is not written here, it comes from the macro's own table",
				EntryTableFile, entry.ID)
		}
		if seen[entry.ID] {
			return fmt.Errorf("classicmenu: %s has two rows for entry %d", EntryTableFile, entry.ID)
		}
		seen[entry.ID] = true
		if entry.Kind == KindPage && len(m.pages[entry.Content]) == 0 {
			return fmt.Errorf("classicmenu: %s entry %d opens page %d, which has no line in %s",
				EntryTableFile, entry.ID, entry.Content, PageTableFile)
		}
		if len(m.entries) == MaxEntries {
			return fmt.Errorf("classicmenu: %s has more than %d entries in service", EntryTableFile, MaxEntries)
		}
		m.entries = append(m.entries, entry)
	}
	slices.SortStableFunc(m.entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return nil
}

/*
================
compileEntry

One entry row, cell by cell.
================
*/
func compileEntry(cols []string) (Entry, error) {
	id, err := cellNumber(EntryTableFile, cols, 1, "entry", 1, MaxNumber)
	if err != nil {
		return Entry{}, err
	}
	order, err := cellNumber(EntryTableFile, cols, 2, "order", 0, MaxNumber)
	if err != nil {
		return Entry{}, err
	}
	title := strings.TrimSpace(cols[3])
	if title == "" {
		return Entry{}, fmt.Errorf("classicmenu: %s entry %d has no title", EntryTableFile, id)
	}
	if err := cellText(EntryTableFile, cols, "title", title, MaxTitleRunes); err != nil {
		return Entry{}, err
	}
	icon := strings.TrimSpace(cols[4])
	if len(icon) > MaxIconBytes || !iconPath.MatchString(icon) {
		return Entry{}, fmt.Errorf("classicmenu: %s entry %d: icon %q is not a path like icon/etc/name.ddj (lower case, forward slashes, at most %d characters)",
			EntryTableFile, id, cols[4], MaxIconBytes)
	}
	kind := Kind(strings.ToUpper(strings.TrimSpace(cols[5])))
	content, link := 0, ""
	switch kind {
	case KindPage:
		content, err = cellNumber(EntryTableFile, cols, 6, "content", 1, MaxNumber)
	case KindLink:
		link, err = cellLink(cols, id)
	case KindUniques, KindEvents, KindRanking, KindBattleground, KindIngameMacro:
		// The list is the server's own, and the macro is the client's;
		// the content cell is not read.
	default:
		err = fmt.Errorf("classicmenu: %s entry %d: kind %q is not %s, %s, %s, %s, %s, %s or %s",
			EntryTableFile, id, cols[5], KindPage, KindLink, KindUniques, KindEvents, KindRanking, KindBattleground, KindIngameMacro)
	}
	if err != nil {
		return Entry{}, err
	}
	condition := Condition(strings.ToUpper(strings.TrimSpace(cols[7])))
	if condition != ConditionAlways && condition != ConditionChristmas {
		return Entry{}, fmt.Errorf("classicmenu: %s entry %d: condition %q is not %s or %s",
			EntryTableFile, id, cols[7], ConditionAlways, ConditionChristmas)
	}
	return Entry{ID: id, Order: order, Title: title, Icon: icon, Kind: kind, Content: content, Link: link, Condition: condition}, nil
}

/*
================
cellLink

The address of a LINK entry: an https address with a host, of printable
ASCII without spaces, inside its length. Anything else (another scheme, a
script, a local file) is refused here, so no client is ever told to open it.
================
*/
func cellLink(cols []string, id int) (string, error) {
	link := strings.TrimSpace(cols[6])
	refuse := func(why string) (string, error) {
		return "", fmt.Errorf("classicmenu: %s entry %d: link %q %s; write it like https://example.com/page", EntryTableFile, id, cols[6], why)
	}
	if link == "" || len(link) > MaxLinkBytes {
		return refuse(fmt.Sprintf("is empty or longer than %d characters", MaxLinkBytes))
	}
	if strings.ContainsFunc(link, func(r rune) bool { return r <= 0x20 || r >= 0x7f || r == '"' || r == '\\' || r == '<' || r == '>' }) {
		return refuse("holds a space or a character an address cannot hold")
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Scheme != linkScheme || parsed.Host == "" || parsed.User != nil {
		return refuse("is not an https address")
	}
	return link, nil
}

/*
================
Condition.Holds
================
*/
func (c Condition) Holds(state State) bool {
	switch c {
	case ConditionAlways:
		return true
	case ConditionChristmas:
		return state.Christmas
	}
	return false
}

/*
================
Menu.AddIngameMacro

Puts the Ingame Macro's entry into the menu, from the cells of the macro's
own table: its entry number, its place, its title and its picture, checked
like a row of the entry table. It fails for a number the menu already
uses and for a second macro entry.
================
*/
func (m *Menu) AddIngameMacro(number, order, title, icon string) error {
	if m.hasKind(KindIngameMacro) {
		return fmt.Errorf("classicmenu: the menu already has an Ingame Macro entry")
	}
	entry, err := compileEntry([]string{"1", number, order, title, icon, string(KindIngameMacro), "0", string(ConditionAlways)})
	if err != nil {
		return err
	}
	if slices.ContainsFunc(m.entries, func(other Entry) bool { return other.ID == entry.ID }) {
		return fmt.Errorf("classicmenu: the Ingame Macro's entry number %d is already an entry of %s", entry.ID, EntryTableFile)
	}
	if len(m.entries) == MaxEntries {
		return fmt.Errorf("classicmenu: %s has %d entries in service, no room for the Ingame Macro's", EntryTableFile, MaxEntries)
	}
	m.entries = append(m.entries, entry)
	slices.SortStableFunc(m.entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return nil
}

/*
================
Entry.shown

Whether a player sees the entry now: its condition holds, and a macro
entry also needs a shard that offers the macro.
================
*/
func (e Entry) shown(state State) bool {
	if e.Kind == KindIngameMacro && !state.IngameMacro {
		return false
	}
	return e.Condition.Holds(state)
}

/*
================
Menu.Visible

The entries a player sees now, in menu order.
================
*/
func (m *Menu) Visible(state State) []Entry {
	if m == nil {
		return nil
	}
	visible := make([]Entry, 0, len(m.entries))
	for _, entry := range m.entries {
		if entry.shown(state) {
			visible = append(visible, entry)
		}
	}
	return visible
}

/*
================
Menu.Page

The entry a player opens and its lines. False when there is no such entry,
it is not a page, or the player does not see it now: the condition is
checked again here, so a menu that was listed before an event ended opens
nothing after it.
================
*/
func (m *Menu) Page(id int, state State) (Entry, []Line, bool) {
	if m == nil {
		return Entry{}, nil, false
	}
	for _, entry := range m.entries {
		if entry.ID != id {
			continue
		}
		if entry.Kind != KindPage || !entry.Condition.Holds(state) {
			return Entry{}, nil, false
		}
		return entry, m.pages[entry.Content], true
	}
	return Entry{}, nil, false
}

/*
================
Menu.Entry

The entry a player opens, of any kind. False when there is no such entry
or the player does not see it now: the condition is checked on every
opening.
================
*/
func (m *Menu) Entry(id int, state State) (Entry, bool) {
	if m == nil {
		return Entry{}, false
	}
	for _, entry := range m.entries {
		if entry.ID == id {
			return entry, entry.shown(state)
		}
	}
	return Entry{}, false
}

/*
================
inService

A row whose first cell is "1"; comment and header lines never are.
================
*/
func inService(cols []string) bool {
	return len(cols) > 0 && strings.TrimSpace(cols[0]) == "1"
}

/*
================
shortRow
================
*/
func shortRow(file string, cols []string, want int) error {
	return fmt.Errorf("classicmenu: %s row %q has %d of %d columns", file, strings.Join(cols, " "), len(cols), want)
}

/*
================
cellNumber

One whole-number cell inside its bounds.
================
*/
func cellNumber(file string, cols []string, index int, name string, low, high int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(cols[index]))
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("classicmenu: %s row %q: %s %q is not a number from %d to %d",
			file, strings.Join(cols, " "), name, cols[index], low, high)
	}
	return value, nil
}

/*
================
cellText

One text cell a player reads: valid UTF-8, no control character, inside
its length.
================
*/
func cellText(file string, cols []string, name, text string, limit int) error {
	if !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return fmt.Errorf("classicmenu: %s row %q: the %s holds a character that cannot be shown", file, strings.Join(cols, " "), name)
	}
	if count := utf8.RuneCountInString(text); count > limit {
		return fmt.Errorf("classicmenu: %s row %q: the %s has %d characters, at most %d fit", file, strings.Join(cols, " "), name, count, limit)
	}
	return nil
}
