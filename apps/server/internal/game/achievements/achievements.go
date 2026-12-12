/*
===========================================================================

achievements.go - the shard's achievements and titles: setting and tables

Port-only, not native. The original
game has no achievements and no titles of a player's choosing. With
SRO_SR_CLASSIC_ACHIEVEMENTS on, a character counts what it does (monster
and unique kills, elixirs and stones, levels, finds, the shard's own
modes), finishes the goals of the shard's table and earns their rewards:
a title to wear before its name, items, both or nothing. Off is the
original game: no table is read, nothing is counted and nothing is sent.

Three tables in the text data directory, all edited by the owner:

	achievementtitledata.txt  one title per row: id, text, colour and
	                          whether it also stands in chat
	achievementdata.txt       one goal (one tier of an achievement) per
	                          row: what is counted, how far, the reward,
	                          and the Server First title of the first
	                          character to finish it; the tiers of one
	                          achievement share a group and its name,
	                          category, kind and target
	achievementstaffdata.txt  the staff accounts, whose characters never
	                          win a Server First (staff.go)

Package achievements owns what does not need the running world: the
setting, the tables and their validation, the kinds (kinds.go), the
counter keys, the judging of a count against the goals (progress.go,
deeds.go), the Server Firsts' file (firsts.go), the points board
(board.go) and the frames of the conversation with the client (wire.go).
Which deed is counted, and for whom, is the action runtime's
(action/achievements*.go). A wrong row stops the start and names the
file and the row.

===========================================================================
*/

package achievements

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Env names the setting: "on" runs the achievements.
const Env = "SRO_SR_CLASSIC_ACHIEVEMENTS"

// The tables in the text data directory (and StaffTableFile, staff.go).
const (
	TitleTableFile = "achievementtitledata.txt"
	GoalTableFile  = "achievementdata.txt"
)

// The cells of a title row.
const (
	titleService = iota
	titleID
	titleName
	titleColour
	titleChat
	titleColumns
)

// The cells of a goal row.
const (
	goalService = iota
	goalID
	goalGroup
	goalTier
	goalCategory
	goalName
	goalKind
	goalTarget
	goalCount
	goalTitle
	goalItems
	goalPoints
	goalCap
	goalText
	goalFirst
	goalColumns
)

// The bounds of the cells.
const (
	// MaxID bounds a title's or goal's id; characters store it.
	MaxID = 65535
	// maxTitleName, maxGoalName and maxGoalText bound the texts, in
	// characters.
	maxTitleName = 24
	maxGoalName  = 40
	maxGoalText  = 80
	// maxCodename bounds a group's codename.
	maxCodename = 64
	// maxTier bounds the tiers of one achievement.
	maxTier = 99
	// MaxLevel bounds a LEVEL goal and a cap.
	MaxLevel = 140
	// MaxPlus bounds an alchemy goal's plus: an item's plus is one byte.
	MaxPlus = 255
	// maxCount bounds the kills, successes or fails a goal asks for.
	maxCount = 1_000_000_000
	// maxRewardItems bounds a goal's reward entries, maxRewardCount the
	// count of one entry.
	maxRewardItems = 8
	maxRewardCount = 10_000
	// maxPoints bounds a goal's points.
	maxPoints = 1000
	// colourDigits is the width of a title's colour.
	colourDigits = 6
)

// noItems is the items cell of a goal that pays no item.
const noItems = "-"

// anyTarget is the target of a goal that counts every kill or elixir of
// its kind.
const anyTarget = "ANY"

// The suffixes of a unique's event copies: they count as the unique.
var uniqueCopySuffixes = [...]string{"_L2", "_L3"}

// categoryOrder lists every category a row may name, in the order the
// titles window shows them.
var categoryOrder = [...]string{"CHARACTER", "MONSTERS", "UNIQUES", "ALCHEMY", "PVP", "MODES", "JOB", "QUESTS",
	"EVENTS", "SOCIAL", "SPECIAL"}

// The MONSTER targets that name a class of monster rather than one.
const (
	TargetChampion = "CHAMPION"
	TargetGiant    = "GIANT"
)

/*
================
Title

One row of achievementtitledata.txt. Color is "#rrggbb", lower case, as
the client reads it. Chat says the title also stands before the name in
chat; every worn title stands above the head.
================
*/
type Title struct {
	ID    uint32
	Name  string
	Color string
	Chat  bool
}

/*
================
RewardItem

One entry of a goal's items cell, with the item's reference id the
client's item catalogue resolves.
================
*/
type RewardItem struct {
	Codename string
	RefObjID uint32
	Count    int
}

/*
================
Goal

One row of achievementdata.txt: one tier of an achievement. Name is the
achievement's, the same in every tier of its group; Shown is how a player
reads the tier (the name and the tier's roman numeral, or the name alone
for a group of one tier). Count is the kills, successes or fails to
reach, the level of a LEVEL goal, the plus of an ALCHEMY_PLUS or
DEVIL_PLUS goal, the rank of a PVP_RANK goal and the floor of a
TOWER_FLOOR goal. Target is the table's word (kinds.go). Cap is the shard
cap the goal waits for, 0 for none. First is the Server First title of the
first character on the server to finish it, 0 for none. Key is the
counter the goal reads; a LEVEL, PVP_RANK or CATEGORY goal reads a value
and has none.
================
*/
type Goal struct {
	ID       uint32
	Group    string
	Tier     int
	Category string
	Name     string
	Kind     Kind
	Target   string
	Count    int64
	Title    uint32
	Items    []RewardItem
	Points   int
	Cap      int64
	Text     string
	First    uint32
	Key      string
	Shown    string
}

/*
================
Group

One achievement: the goals of one group, its tiers in rising order. Every
tier shares the group's name, category, kind, target and so its counter.
================
*/
type Group struct {
	Codename string
	Name     string
	Category string
	Kind     Kind
	Key      string
	Goals    []*Goal
}

/*
================
Table

The loaded tables. Titles and Goals are in id order; Goals holds the
active goals only (a goal of a system that is switched off is left out,
kinds.go). byKey lists the goals that read each counter in id order,
keyCap the lowest cap among them (0 = one of them waits for no cap), so a
count whose every goal is locked is not kept. firstGoal is the lowest
goal id granting each title, firstOf the goal whose Server First each
Server First title is. namedMonster and namedUnique map a targeted
codename to its counter key, so a kill builds no string; successAt are
the ALCHEMY_SUCCESS steps in rising order. levelGoals, rankGoals and
categoryGoals are the goals that read a value; members holds, per
category, the goals a CATEGORY goal of it waits for. Firsts are the goals
with a Server First, in id order. Groups are the achievements in the order
of their lowest goal id, Categories the categories that hold a goal, in
categoryOrder. Staff are the accounts that never win a Server First.
================
*/
type Table struct {
	Titles        []Title
	Goals         []Goal
	Groups        []Group
	Categories    []string
	Firsts        []*Goal
	Staff         Staff
	titles        map[uint32]*Title
	goals         map[uint32]*Goal
	byKey         map[string][]*Goal
	keyCap        map[string]int64
	firstGoal     map[uint32]*Goal
	firstOf       map[uint32]*Goal
	levelGoals    []*Goal
	rankGoals     []*Goal
	categoryGoals []*Goal
	members       map[string][]*Goal
	successAt     []successStep
	namedMonster  map[string]string
	namedUnique   map[string]string
}

// successStep is one ALCHEMY_SUCCESS threshold and its counter key.
type successStep struct {
	plus int
	key  string
}

/*
================
Sources

What the tables are checked against. Monster answers whether a codename
is a monster the shard can create and whether it is a unique; Item
whether a codename is an item the shard knows, and its reference id.
Systems are the shard's own systems that run: a goal of a kind whose
system is off is checked and then left out (kinds.go).
================
*/
type Sources struct {
	Monster func(codename string) (known, unique bool)
	Item    func(codename string) (refObjID uint32, known bool)
	Systems Systems
}

/*
================
EnabledFromEnv

Whether the setting runs the achievements. Unset and "off" are the
original game; anything else but "on" is an error, so a typo never ships
the other rule silently.
================
*/
func EnabledFromEnv() (bool, error) {
	switch value := strings.ToLower(strings.TrimSpace(os.Getenv(Env))); value {
	case "", "0", "off", "false":
		return false, nil
	case "1", "on", "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s=%q is not on or off", Env, value)
	}
}

/*
================
FromEnv

The tables the environment asks for: nil while the setting is off, and
then the directory is not read. read decodes one text table.
================
*/
func FromEnv(dir string, sources Sources, read func(path string) [][]string) (*Table, error) {
	on, err := EnabledFromEnv()
	if err != nil || !on {
		return nil, err
	}
	return Load(dir, sources, read)
}

/*
================
Load

Reads and validates the three tables of dir.
================
*/
func Load(dir string, sources Sources, read func(path string) [][]string) (*Table, error) {
	for _, file := range [...]string{TitleTableFile, GoalTableFile, StaffTableFile} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("achievements: %s is on but %s is missing", Env, file)
			}
			return nil, fmt.Errorf("achievements: %s: %w", file, err)
		}
	}
	table, err := Compile(read(filepath.Join(dir, TitleTableFile)), read(filepath.Join(dir, GoalTableFile)), sources)
	if err != nil {
		return nil, err
	}
	if table.Staff, err = CompileStaff(read(filepath.Join(dir, StaffTableFile))); err != nil {
		return nil, err
	}
	return table, nil
}

/*
================
Compile

The table from the decoded rows of the title and the goal file. Rows
whose service cell is not 1 are left out; every other row must be right,
also the rows of a system that is switched off, which are then left out
of the table (kinds.go). The staff come apart (CompileStaff).
================
*/
func Compile(titleRows, goalRows [][]string, sources Sources) (*Table, error) {
	table := &Table{titles: map[uint32]*Title{}, goals: map[uint32]*Goal{}, byKey: map[string][]*Goal{},
		keyCap: map[string]int64{}, firstGoal: map[uint32]*Goal{}, namedMonster: map[string]string{},
		namedUnique: map[string]string{}}
	for _, cols := range titleRows {
		if !inService(cols) {
			continue
		}
		title, err := compileTitle(cols)
		if err != nil {
			return nil, err
		}
		if table.titles[title.ID] != nil {
			return nil, fmt.Errorf("achievements: %s uses title id %d twice", TitleTableFile, title.ID)
		}
		table.Titles = append(table.Titles, title)
		table.titles[title.ID] = &title
	}
	heads := map[string]Goal{}
	ids := map[uint32]bool{}
	var all []Goal
	for _, cols := range goalRows {
		if !inService(cols) {
			continue
		}
		goal, err := compileGoal(cols, table.titles, sources)
		if err != nil {
			return nil, err
		}
		if ids[goal.ID] {
			return nil, fmt.Errorf("achievements: %s uses goal id %d twice", GoalTableFile, goal.ID)
		}
		if head, seen := heads[goal.Group]; seen {
			if err := sameAchievement(head, goal); err != nil {
				return nil, err
			}
		}
		heads[goal.Group] = goal
		ids[goal.ID] = true
		all = append(all, goal)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("achievements: %s has no active goal", GoalTableFile)
	}
	if err := checkFirsts(all); err != nil {
		return nil, err
	}
	if err := checkCategories(all); err != nil {
		return nil, err
	}
	table.Goals = activeGoals(all, sources.Systems)
	sort.Slice(table.Titles, func(i, j int) bool { return table.Titles[i].ID < table.Titles[j].ID })
	sort.Slice(table.Goals, func(i, j int) bool { return table.Goals[i].ID < table.Goals[j].ID })
	table.index()
	return table, nil
}

/*
================
checkFirsts

A Server First title exists only once: it is the first
of one goal alone and the title of none.
================
*/
func checkFirsts(goals []Goal) error {
	firstOf, titled := map[uint32]uint32{}, map[uint32]uint32{}
	for _, goal := range goals {
		if goal.Title != 0 {
			titled[goal.Title] = goal.ID
		}
	}
	for _, goal := range goals {
		if goal.First == 0 {
			continue
		}
		if other, twice := firstOf[goal.First]; twice {
			return fmt.Errorf("achievements: %s row id %d: first %d is already the Server First of row id %d (it exists only once)",
				GoalTableFile, goal.ID, goal.First, other)
		}
		if other, granted := titled[goal.First]; granted {
			return fmt.Errorf("achievements: %s row id %d: first %d is the title of row id %d too (a Server First exists only once)",
				GoalTableFile, goal.ID, goal.First, other)
		}
		firstOf[goal.First] = goal.ID
	}
	return nil
}

/*
================
checkCategories

A CATEGORY goal waits for a category that holds some goal of another kind.
================
*/
func checkCategories(goals []Goal) error {
	held := map[string]bool{}
	for _, goal := range goals {
		if goal.Kind != KindCategory {
			held[goal.Category] = true
		}
	}
	for _, goal := range goals {
		if goal.Kind == KindCategory && !held[goal.Target] {
			return fmt.Errorf("achievements: %s row id %d: category %s holds no goal to finish", GoalTableFile, goal.ID, goal.Target)
		}
	}
	return nil
}

/*
================
activeGoals

The goals a shard with systems counts: every goal of a kind whose system
runs, and a CATEGORY goal only while its category keeps a goal of another
kind that is active (else it would be finished by nothing at all).
================
*/
func activeGoals(goals []Goal, systems Systems) []Goal {
	held := map[string]bool{}
	active := make([]Goal, 0, len(goals))
	for _, goal := range goals {
		if !systems.runs(knownKinds[goal.Kind]) {
			continue
		}
		if goal.Kind != KindCategory {
			held[goal.Category] = true
		}
		active = append(active, goal)
	}
	kept := active[:0]
	for _, goal := range active {
		if goal.Kind == KindCategory && !held[goal.Target] {
			continue
		}
		kept = append(kept, goal)
	}
	return kept
}

/*
================
sameAchievement

A goal joins its group's last row: the same name, category, kind and
target (so one counter serves every tier), and a higher tier.
================
*/
func sameAchievement(last, goal Goal) error {
	fail := func(cell, was, is string) error {
		return fmt.Errorf("achievements: %s row id %d: group %s has the %s %q, but its row id %d has %q (every tier of a group shares it)",
			GoalTableFile, goal.ID, goal.Group, cell, is, last.ID, was)
	}
	switch {
	case goal.Name != last.Name:
		return fail("name", last.Name, goal.Name)
	case goal.Category != last.Category:
		return fail("category", last.Category, goal.Category)
	case goal.Kind != last.Kind:
		return fail("kind", string(last.Kind), string(goal.Kind))
	case goal.Target != last.Target:
		return fail("target", last.Target, goal.Target)
	case goal.Tier <= last.Tier:
		return fmt.Errorf("achievements: %s row id %d: tier %d of %s does not follow tier %d (the tiers of a group ascend)",
			GoalTableFile, goal.ID, goal.Tier, goal.Group, last.Tier)
	}
	return nil
}

/*
================
Table.index

The lookups the counting reads, built once from the sorted rows. The
maps point into the sorted slices, so nothing points at a row's old place.
================
*/
func (t *Table) index() {
	t.members, t.firstOf = map[string][]*Goal{}, map[uint32]*Goal{}
	for index := range t.Titles {
		t.titles[t.Titles[index].ID] = &t.Titles[index]
	}
	seen := map[string]bool{}
	groups := map[string]int{}
	for index := range t.Goals {
		goal := &t.Goals[index]
		t.goals[goal.ID] = goal
		place, known := groups[goal.Group]
		if !known {
			place = len(t.Groups)
			groups[goal.Group] = place
			t.Groups = append(t.Groups, Group{Codename: goal.Group, Name: goal.Name, Category: goal.Category, Kind: goal.Kind, Key: goal.Key})
		}
		t.Groups[place].Goals = append(t.Groups[place].Goals, goal)
		if goal.Title != 0 && t.firstGoal[goal.Title] == nil {
			t.firstGoal[goal.Title] = goal
		}
		if goal.First != 0 {
			t.Firsts = append(t.Firsts, goal)
			t.firstOf[goal.First] = goal
		}
		if goal.Kind != KindCategory {
			t.members[goal.Category] = append(t.members[goal.Category], goal)
		}
		switch goal.Kind {
		case KindLevel:
			t.levelGoals = append(t.levelGoals, goal)
			continue
		case KindPvpRank:
			t.rankGoals = append(t.rankGoals, goal)
			continue
		case KindCategory:
			t.categoryGoals = append(t.categoryGoals, goal)
			continue
		}
		if lowest, seen := t.keyCap[goal.Key]; !seen || goal.Cap < lowest {
			t.keyCap[goal.Key] = goal.Cap
		}
		t.byKey[goal.Key] = append(t.byKey[goal.Key], goal)
		switch goal.Kind {
		case KindMonster:
			if goal.Target != anyTarget && goal.Target != TargetChampion && goal.Target != TargetGiant {
				t.namedMonster[goal.Target] = goal.Key
			}
		case KindUnique:
			if goal.Target != anyTarget {
				t.namedUnique[goal.Target] = goal.Key
			}
		case KindAlchemySuccess:
			if !seen[goal.Key] {
				seen[goal.Key] = true
				plus, _ := strconv.Atoi(goal.Target)
				t.successAt = append(t.successAt, successStep{plus: plus, key: goal.Key})
			}
		}
	}
	sort.Slice(t.successAt, func(i, j int) bool { return t.successAt[i].plus < t.successAt[j].plus })
	used := map[string]bool{}
	for index := range t.Groups {
		group := &t.Groups[index]
		used[group.Category] = true
		sort.Slice(group.Goals, func(i, j int) bool { return group.Goals[i].Tier < group.Goals[j].Tier })
		for _, goal := range group.Goals {
			goal.Shown = goal.Name
			if len(group.Goals) > 1 {
				goal.Shown += " " + Roman(goal.Tier)
			}
		}
	}
	for _, category := range categoryOrder {
		if used[category] {
			t.Categories = append(t.Categories, category)
		}
	}
}

// romanDigits are the roman numerals of the tiers, largest first.
var romanDigits = [...]struct {
	value int
	text  string
}{{100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}

/*
================
Roman

A tier as the game shows it: 1 is I, 4 is IV, 12 is XII.
================
*/
func Roman(tier int) string {
	var text strings.Builder
	for _, digit := range romanDigits {
		for tier >= digit.value {
			text.WriteString(digit.text)
			tier -= digit.value
		}
	}
	return text.String()
}

/*
================
Table.Title

The title of id, nil when the table has none (an unknown id, or a row
whose service is off).
================
*/
func (t *Table) Title(id uint32) *Title {
	return t.titles[id]
}

/*
================
Table.Goal

The goal of id, nil when the table has none.
================
*/
func (t *Table) Goal(id uint32) *Goal {
	return t.goals[id]
}

/*
================
Table.RewardCodenames

Every item a goal pays, once each, in table order. The login's static item
references carry them, so the achievements window names a reward the
player has never held.
================
*/
func (t *Table) RewardCodenames() []string {
	seen := make(map[string]bool)
	var out []string
	for i := range t.Goals {
		for _, item := range t.Goals[i].Items {
			if seen[item.Codename] {
				continue
			}
			seen[item.Codename] = true
			out = append(out, item.Codename)
		}
	}
	return out
}

/*
================
inService
================
*/
func inService(cols []string) bool {
	return len(cols) > 0 && strings.TrimSpace(cols[0]) == "1"
}

/*
================
compileTitle
================
*/
func compileTitle(cols []string) (Title, error) {
	if len(cols) != titleColumns {
		return Title{}, fmt.Errorf("achievements: %s row %q has %d cells, needs %d", TitleTableFile, strings.Join(cols, " "), len(cols), titleColumns)
	}
	id, err := parseID(cols[titleID])
	if err != nil {
		return Title{}, fmt.Errorf("achievements: %s row %q: %w", TitleTableFile, strings.Join(cols, " "), err)
	}
	fail := func(format string, args ...any) (Title, error) {
		return Title{}, fmt.Errorf("achievements: %s row id %d: %s", TitleTableFile, id, fmt.Sprintf(format, args...))
	}
	name := strings.TrimSpace(cols[titleName])
	if !shownText(name, maxTitleName) {
		return fail("the name %q needs 1 to %d printable characters", name, maxTitleName)
	}
	colour := strings.ToLower(strings.TrimSpace(cols[titleColour]))
	if !hexColour(colour) {
		return fail("the colour %q is not six hex digits RRGGBB", cols[titleColour])
	}
	chat, err := boundedInt(cols[titleChat], 0, 1)
	if err != nil {
		return fail("chat is 1 (also in chat) or 0 (only above the head): %v", err)
	}
	return Title{ID: id, Name: name, Color: "#" + colour, Chat: chat == 1}, nil
}

/*
================
compileGoal

One goal row, checked cell by cell; titles are the active titles, every
title a goal grants must be one of them.
================
*/
func compileGoal(cols []string, titles map[uint32]*Title, sources Sources) (Goal, error) {
	if len(cols) != goalColumns {
		return Goal{}, fmt.Errorf("achievements: %s row %q has %d cells, needs %d", GoalTableFile, strings.Join(cols, " "), len(cols), goalColumns)
	}
	id, err := parseID(cols[goalID])
	if err != nil {
		return Goal{}, fmt.Errorf("achievements: %s row %q: %w", GoalTableFile, strings.Join(cols, " "), err)
	}
	fail := func(format string, args ...any) (Goal, error) {
		return Goal{}, fmt.Errorf("achievements: %s row id %d: %s", GoalTableFile, id, fmt.Sprintf(format, args...))
	}
	cell := func(index int) string { return strings.TrimSpace(cols[index]) }
	goal := Goal{ID: id, Group: cell(goalGroup), Category: cell(goalCategory), Name: cell(goalName),
		Kind: Kind(cell(goalKind)), Target: cell(goalTarget), Text: cell(goalText)}
	if !isCodename(goal.Group) {
		return fail("the group %q is no codename (A-Z, 0-9 and _, at most %d)", goal.Group, maxCodename)
	}
	if goal.Tier, err = boundedInt(cell(goalTier), 1, maxTier); err != nil {
		return fail("tier: %v", err)
	}
	if !knownCategory(goal.Category) {
		return fail("the category %q is unknown", goal.Category)
	}
	if !shownText(goal.Name, maxGoalName) {
		return fail("the name %q needs 1 to %d printable characters", goal.Name, maxGoalName)
	}
	if _, known := knownKinds[goal.Kind]; !known {
		return fail("the kind %q is unknown", goal.Kind)
	}
	if err := compileTarget(&goal, cell(goalCount), sources); err != nil {
		return fail("%v", err)
	}
	title, err := boundedInt(cell(goalTitle), 0, MaxID)
	if err != nil {
		return fail("title: %v", err)
	}
	if title != 0 && titles[uint32(title)] == nil {
		return fail("title %d is no active row of %s", title, TitleTableFile)
	}
	goal.Title = uint32(title)
	if goal.Items, err = parseItems(cell(goalItems), sources); err != nil {
		return fail("items: %v", err)
	}
	if goal.Points, err = boundedInt(cell(goalPoints), 0, maxPoints); err != nil {
		return fail("points: %v", err)
	}
	capLevel, err := boundedInt(cell(goalCap), 0, MaxLevel)
	if err != nil {
		return fail("cap: %v", err)
	}
	goal.Cap = int64(capLevel)
	if !shownText(goal.Text, maxGoalText) {
		return fail("the text %q needs 1 to %d printable characters", goal.Text, maxGoalText)
	}
	first, err := boundedInt(cell(goalFirst), 0, MaxID)
	if err != nil {
		return fail("first: %v", err)
	}
	if first != 0 && titles[uint32(first)] == nil {
		return fail("first %d is no active row of %s", first, TitleTableFile)
	}
	goal.First = uint32(first)
	return goal, nil
}

/*
================
parseItems

The items cell: "-", or up to maxRewardItems entries CODENAME*count
joined by commas, each an item the shard knows.
================
*/
func parseItems(text string, sources Sources) ([]RewardItem, error) {
	if text == noItems {
		return nil, nil
	}
	entries := strings.Split(text, ",")
	if len(entries) > maxRewardItems {
		return nil, fmt.Errorf("%d entries, at most %d", len(entries), maxRewardItems)
	}
	items := make([]RewardItem, 0, len(entries))
	for _, entry := range entries {
		codename, countText, found := strings.Cut(strings.TrimSpace(entry), "*")
		if !found || codename == "" {
			return nil, fmt.Errorf("%q is not CODENAME*count (write - for no item)", entry)
		}
		count, err := boundedInt(countText, 1, maxRewardCount)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", codename, err)
		}
		var refObjID uint32
		known := false
		if sources.Item != nil {
			refObjID, known = sources.Item(codename)
		}
		if !known {
			return nil, fmt.Errorf("%q is no item the shard knows", codename)
		}
		items = append(items, RewardItem{Codename: codename, RefObjID: refObjID, Count: count})
	}
	return items, nil
}

/*
================
knownCategory
================
*/
func knownCategory(category string) bool {
	for _, known := range categoryOrder {
		if category == known {
			return true
		}
	}
	return false
}

/*
================
parseID
================
*/
func parseID(text string) (uint32, error) {
	id, err := boundedInt(strings.TrimSpace(text), 1, MaxID)
	if err != nil {
		return 0, fmt.Errorf("id: %v", err)
	}
	return uint32(id), nil
}

/*
================
boundedInt

A whole number from low to high.
================
*/
func boundedInt(text string, low, high int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, fmt.Errorf("%q is not a whole number", text)
	}
	if value < low || value > high {
		return 0, fmt.Errorf("%d is outside %d to %d", value, low, high)
	}
	return value, nil
}

/*
================
shownText

A text a player reads: 1 to most characters, every one printable.
================
*/
func shownText(text string, most int) bool {
	count := utf8.RuneCountInString(text)
	if count == 0 || count > most || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

/*
================
isCodename
================
*/
func isCodename(text string) bool {
	if text == "" || len(text) > maxCodename {
		return false
	}
	for _, r := range text {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

/*
================
hexColour
================
*/
func hexColour(text string) bool {
	if len(text) != colourDigits {
		return false
	}
	for _, r := range text {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
