/*
===========================================================================

clientcomforts.go - the shard's own defaults for the client's interface (port-only, not native)

The client has comforts the original game does not: each one is off unless
a player or a shard asks for it. A shard asks at world entry: with one of
the settings below on, the entry blob carries the matching field and the
client behaves that way for every player of the shard, without anyone
ticking a row. Unset or "off" is native: the blob says nothing. The server
itself draws no window and no cursor; it only passes the shard's choice on.

	SRO_SR_CLASSIC_WINDOWS_CLEAR_OF_MESSAGES   "windowsClearOfMessages"
	    The main popup (inventory, character, skills and its other pages)
	    opens above the system messages. The original opens it in the lower
	    right corner, on top of them.

	SRO_SR_CLASSIC_SHOP_CLOSE_KEEPS_INVENTORY  "shopCloseKeepsInventory"
	    Escape, or the shop window's close button, closes the NPC shop and
	    ends the talk, and leaves the inventory open; a second Escape closes
	    the inventory. The original closes both at once: its shared window
	    close (client 0x0053D480) asks the server to end the NPC talk
	    (client 0x0069F870 to 0x00693790, opcode 0x74B3), and that takes
	    the shop and the inventory beside it together.

	SRO_SR_CLASSIC_REFUSAL_CURSOR              "refusalCursor"
	    A quick sell the client refuses turns the mouse cursor red for a
	    moment. The original has no such cursor.

	SRO_SR_CLASSIC_AUTO_STAT_POINTS            "autoStatPoints"
	    The character window shows a tick beside Str and beside Int. While
	    one is ticked the client spends every free stat point on it.

	SRO_SR_CLASSIC_MAX_MASTERY                 "maxMastery"
	SRO_SR_CLASSIC_MAX_SKILLS                  "maxSkills"
	    The skill window shows the ticks "Max Mastery" and "Max Skills" on a
	    mastery's page. While ticked the client raises that mastery, or its
	    skills, as far as the ordinary rules allow.

	SRO_SR_CLASSIC_AVATAR_OPTIONS_ONCE         "avatarOptionsOnce"
	    The smith's avatar magic option window lists only the options the
	    dropped avatar part does not carry yet. The original lists every
	    option of the part whenever an item is dropped (client 0x006EB570)
	    and only takes a row away after its grant (client 0x006EB940); a
	    second grant of the same option rewrites the same value.

	SRO_SR_CLASSIC_EU_TEAM_SUIT                "euTeamSuit"
	    European characters wear the team clothes of the flag war arena and
	    of a fortress war. The original dresses Chinese characters only
	    (client 0x008E8F30 to 0x008E8F42 refuses every other player body),
	    so a European character stands there without armour or clothes.

	SRO_SR_CLASSIC_RIDE_SCROLL_VALUES          "rideScrollValues"
	    The tooltip of a riding or transport scroll shows the run speed and
	    the cargo slots of the creature it summons, for the reader's level
	    (ridescrollvalues.go). The original shows the typed description only.

	SRO_SR_CLASSIC_GROUPED_GOLD                "groupedGold"
	    Every gold amount the client draws groups its digits with commas
	    (389,000), as the inventory's gold readout does. The original groups
	    some readouts and prints others as bare digits; the amounts sent and
	    stored do not change, and entry fields keep taking plain digits.

	SRO_SR_CLASSIC_MATERIAL_DEGREE             "materialDegree"
	    An alchemy material that has a degree (a stone, a tablet, an
	    element, a lucky powder) shows it as a Roman numeral over the bottom
	    left of its icon, drawn as text like the stack amount. The original
	    tells the degree only in the tooltip; the icon pictures do not change.

	SRO_SR_CLASSIC_GUILD_POINT_LINE            "guildPointLine"
	    The guild window's "Guild point (GP)" line groups the digits of its
	    two numbers, the bar tells on hover what the next guild level costs
	    in points and gold, and a guild of the last level shows its points
	    alone. The original writes bare digits, has no hover line, and shows
	    "/ 0" and 0% at the last level. Display only.

	SRO_SR_CLASSIC_ACADEMY_CLOSED              "academyClosed"
	    No Academy can be opened. The storage keeper still lists the row; a
	    click skips the fee question and asks the server, which refuses
	    every opening with one red line and takes no gold
	    (social/mentor/open.go). The original opens one for 100,000 gold.

	SRO_SR_CLASSIC_INVENTORY_SORT              "inventorySort"
	    The inventory window's title bar has two small buttons: one merges
	    equal items into full stacks, one sorts the bag. The client only
	    asks; the server rearranges the bag itself (action/inventorysort.go)
	    and refuses a request while the switch is off. The original has
	    neither.

The three point ticks do nothing the server does not already answer: the
client sends the ordinary stat, mastery and skill requests (0x7552/0x727A,
0x7165, 0x72CB), one at a time, and every one is judged as a click is. A
tick lives in the client's memory only and is gone at the next world entry.
The original has no such ticks.

===========================================================================
*/

package enterworld

import (
	"fmt"
	"os"
	"strings"

	"opensro.online/server/internal/game/companion"
)

// The settings' names: each is "on" or "off".
const (
	EnvWindowsClearOfMessages  = "SRO_SR_CLASSIC_WINDOWS_CLEAR_OF_MESSAGES"
	EnvShopCloseKeepsInventory = "SRO_SR_CLASSIC_SHOP_CLOSE_KEEPS_INVENTORY"
	EnvRefusalCursor           = "SRO_SR_CLASSIC_REFUSAL_CURSOR"
	EnvAutoStatPoints          = "SRO_SR_CLASSIC_AUTO_STAT_POINTS"
	EnvMaxMastery              = "SRO_SR_CLASSIC_MAX_MASTERY"
	EnvMaxSkills               = "SRO_SR_CLASSIC_MAX_SKILLS"
	EnvAvatarOptionsOnce       = "SRO_SR_CLASSIC_AVATAR_OPTIONS_ONCE"
	EnvEuTeamSuit              = "SRO_SR_CLASSIC_EU_TEAM_SUIT"
	EnvGroupedGold             = "SRO_SR_CLASSIC_GROUPED_GOLD"
	EnvMaterialDegree          = "SRO_SR_CLASSIC_MATERIAL_DEGREE"
	EnvInventorySort           = "SRO_SR_CLASSIC_INVENTORY_SORT"
	EnvGuildPointLine          = "SRO_SR_CLASSIC_GUILD_POINT_LINE"
	EnvAcademyClosed           = "SRO_SR_CLASSIC_ACADEMY_CLOSED"
)

/*
================
ClientComforts

The shard's choices as the entry blob carries them. The zero value is
native: every field off.
================
*/
type ClientComforts struct {
	WindowsClearOfMessages  bool
	ShopCloseKeepsInventory bool
	RefusalCursor           bool
	AutoStatPoints          bool
	MaxMastery              bool
	MaxSkills               bool
	AvatarOptionsOnce       bool
	EuTeamSuit              bool
	RideScrollValues        bool
	GroupedGold             bool
	MaterialDegree          bool
	InventorySort           bool
	GuildPointLine          bool
	AcademyClosed           bool
	// TransportPages is the shard's transport bag rule the ride scroll
	// table counts cargo slots with (companion.PetInventoryPages); the
	// GameWorld's wiring sets it, no setting of this file does.
	TransportPages companion.PetInventoryPages
	// DotCharges publishes the port-only SRO_SR_CLASSIC_DOT_CHARGES rule
	// (action/dotcharges.go): how many targets one caster holds one linked
	// Warlock curse on. Zero is native: the targets are not counted. The
	// GameWorld's wiring sets it, as it sets the pages above.
	DotCharges uint32
}

/*
================
ParseClientComfort

One setting's value: "" and "off" are native (false). A malformed value is
an error so a typo never ships the other behaviour silently.
================
*/
func ParseClientComfort(env, text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "off", "0", "false":
		return false, nil
	case "on", "1", "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %q is not on or off", env, text)
}

/*
================
ClientComfortsFromEnv
================
*/
func ClientComfortsFromEnv() (ClientComforts, error) {
	var comforts ClientComforts
	for _, setting := range []struct {
		env   string
		value *bool
	}{
		{EnvWindowsClearOfMessages, &comforts.WindowsClearOfMessages},
		{EnvShopCloseKeepsInventory, &comforts.ShopCloseKeepsInventory},
		{EnvRefusalCursor, &comforts.RefusalCursor},
		{EnvAutoStatPoints, &comforts.AutoStatPoints},
		{EnvMaxMastery, &comforts.MaxMastery},
		{EnvMaxSkills, &comforts.MaxSkills},
		{EnvAvatarOptionsOnce, &comforts.AvatarOptionsOnce},
		{EnvEuTeamSuit, &comforts.EuTeamSuit},
		{EnvRideScrollValues, &comforts.RideScrollValues},
		{EnvGroupedGold, &comforts.GroupedGold},
		{EnvMaterialDegree, &comforts.MaterialDegree},
		{EnvInventorySort, &comforts.InventorySort},
		{EnvGuildPointLine, &comforts.GuildPointLine},
		{EnvAcademyClosed, &comforts.AcademyClosed},
	} {
		on, err := ParseClientComfort(setting.env, os.Getenv(setting.env))
		if err != nil {
			return ClientComforts{}, err
		}
		*setting.value = on
	}
	return comforts, nil
}
