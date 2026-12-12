/*
===========================================================================

suitlevels.go - the levels of a job suit (port-only, not native)

The v1.150 game gives a job suit no defence of its own. SR:Classic's
Empire lets a player raise levels on his suit (action/empire_suit.go) in
the stats a chest piece has: physical and magical defence, parry ratio,
physical and magical reinforcement, each its own magic option on the item, with the level as the option's magnitude. Being
options, they ride every move, trade and save, and the suit can be sold
with them.

What one level gives is authored in the option's own magicoption.txt row:
range word 0 holds it in hundredths (50 = half a point a level), so the
numbers are tuned in the table and every suit follows. The levels count
wherever the option is found, whatever the Empire's switch says: turning
the Empire off stops new levels, it never strips an item.

A job suit has no durability (itemdata gives it a maximum of 0), and the
stat pass reads durability 0 as broken and skips the item: a plain worn
suit gives nothing, not even the strength or intellect it is authored
with. That stays as it is. A suit a board has worked on is told apart by
the item itself, with no switch to pass around: it carries an option
other than the two it is authored with (strj, intj). Such a suit counts
whole, its authored option included.

===========================================================================
*/

package combat

import "opensro.online/server/internal/game/enterworld"

// The four-character tags of the suit-level options.
const (
	SuitLevelPhysicalDefense   = "sjpd"
	SuitLevelMagicalDefense    = "sjmd"
	SuitLevelParry             = "sjpr"
	SuitLevelPhysicalReinforce = "sjpe"
	SuitLevelMagicalReinforce  = "sjme"
)

// The tags of the wheel's own bonuses, which the game has no equipment
// option for: movement speed, physical and magical damage, physical and
// magical defence, each in percent (the option's magnitude).
const (
	WheelMoveSpeed       = "swms"
	WheelPhysicalDamage  = "swpa"
	WheelMagicalDamage   = "swma"
	WheelPhysicalDefence = "swpd"
	WheelMagicalDefence  = "swmd"
)

// The parameters that sum the armour pieces' reinforcement coefficients,
// in percent of strength and of intellect (playerParameterLinks).
const (
	suitPhysicalReinforceSum uint16 = 50
	suitMagicalReinforceSum  uint16 = 51
)

// suitLevelScale is the divisor of a row's authored amount per level.
const suitLevelScale = 100

/*
================
IsSuitLevelTag

Whether a packed option tag is one of the suit levels.
================
*/
func IsSuitLevelTag(tag uint32) bool {
	switch tag {
	case optionTag(SuitLevelPhysicalDefense), optionTag(SuitLevelMagicalDefense), optionTag(SuitLevelParry),
		optionTag(SuitLevelPhysicalReinforce), optionTag(SuitLevelMagicalReinforce):
		return true
	}
	return false
}

/*
================
SuitLevelAmount

What one level of a suit-level option row gives; 0 for any other row.
================
*/
func SuitLevelAmount(row *enterworld.MagicOptionRow) float64 {
	return suitLevelAmount(row)
}

func suitLevelAmount(row *enterworld.MagicOptionRow) float64 {
	if row == nil || row.RangeWords == nil || !IsSuitLevelTag(row.Tag) {
		return 0
	}
	return float64(row.RangeWords[0]) / suitLevelScale
}

/*
================
suitWorkedOn

Whether the item is a job suit that carries a level or a wheel bonus: any
option beyond the authored strj and intj. An option the table does not
know leaves it not worked on, so the stat pass treats it as before.
================
*/
func suitWorkedOn(ref *enterworld.ItemRef, row enterworld.InventoryRow, source enterworld.MagicOptionSource) bool {
	if enterworld.JobSuitJob(ref.TypeFlags()) == 0 || ref.MaxDurability != 0 || source == nil {
		return false
	}
	for _, encoded := range row.MagicOptions {
		option, known := source.MagicOptionByParamID(uint32(encoded & 0xffff))
		if !known || option == nil {
			return false
		}
		if option.Tag != optionTag("strj") && option.Tag != optionTag("intj") {
			return true
		}
	}
	return false
}

/*
================
SuitMoveSpeedPercent

The movement speed, in percent, the wheel put on a worn job suit: the
item's swms option. The action runtime folds it into the walker's speeds
(refreshMovementEffects); the stat graph has no part in it.
================
*/
func SuitMoveSpeedPercent(row enterworld.InventoryRow, source enterworld.MagicOptionSource) uint32 {
	if source == nil {
		return 0
	}
	for _, encoded := range row.MagicOptions {
		if option, known := source.MagicOptionByParamID(uint32(encoded & 0xffff)); known && option != nil &&
			option.Tag == optionTag(WheelMoveSpeed) {
			return uint32(encoded >> 32)
		}
	}
	return 0
}
