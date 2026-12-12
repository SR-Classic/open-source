/*
===========================================================================

suit-wheel.ts - the wheel's own options on a job suit (port-only, not native)

The original has no wheel. On a shard with one (server
SRO_SR_CLASSIC_EMPIRE_SUIT) a player spins it at an Empire board for
random bonuses on his job suit. Most of them are options the game has
(Str, HP, a resistance) and the item tooltip words those as it always
did. Five are the wheel's own: movement speed, physical and magical
damage, physical and magical defence, each a magic option row of its own,
ids 706 to 710, with the magnitude in percent. The client's option texts
know none of the five, so the item tooltip would say nothing of them.
This module owns what the client must know: which options they are and
the tooltip's line for one.

Unlike a suit's levels (suit-levels.ts, ids 701 to 705) they are blue
options like any other: their lines stand among the blue ones in the same
colour, and an item that carries one has the name colour of an item with
blue options.

The suit only gets such an option on a shard with a wheel, so nothing
here shows on a native shard.

===========================================================================
*/

// The first and the last magic option row of the wheel's own.
export const SUIT_WHEEL_FIRST_ID = 706;
export const SUIT_WHEEL_LAST_ID = 710;

// The word after the magnitude where the game's texts have none.
const INCREASE_WORD = "Increase";

/*
================
SuitWheelOption

One of the five options: the codename of its option row and what the
tooltip calls it.
================
*/
export interface SuitWheelOption {
	readonly optionName: string;
	readonly name: string;
}

// The options in the order of their ids.
const SUIT_WHEEL_OPTIONS = [
	{ optionName: "MATTR_SR_CLASSIC_WHEEL_MS", name: "Movement speed" },
	{ optionName: "MATTR_SR_CLASSIC_WHEEL_PA", name: "Phy. damage" },
	{ optionName: "MATTR_SR_CLASSIC_WHEEL_MA", name: "Mag. damage" },
	{ optionName: "MATTR_SR_CLASSIC_WHEEL_PD", name: "Phy. defence" },
	{ optionName: "MATTR_SR_CLASSIC_WHEEL_MD", name: "Mag. defence" }
] as const;

/*
================
suitWheelOption

The wheel's own option a magic option is, by its row's codename when the
client was sent the row and by its id when it was not; undefined for any
other option.
================
*/
export function suitWheelOption( paramId: number, optionName?: string ): SuitWheelOption | undefined {
	if ( optionName !== undefined ) return SUIT_WHEEL_OPTIONS.find( row => row.optionName === optionName );
	if ( !Number.isInteger( paramId ) || paramId < SUIT_WHEEL_FIRST_ID || paramId > SUIT_WHEEL_LAST_ID ) {
		return undefined;
	}
	return SUIT_WHEEL_OPTIONS[paramId - SUIT_WHEEL_FIRST_ID];
}

/*
================
suitWheelLine

The tooltip's line of one of the wheel's own options at a magnitude, as
the game words a percent option: "Movement speed 3% Increase". increase
is the game's own word after the magnitude (its text PARAM_INCREASE, as
its option lines use it); a table without it leaves the built-in word.
================
*/
export function suitWheelLine( option: SuitWheelOption, percent: number, increase: string ): string {
	return option.name + " " + percent + "% " + (increase || INCREASE_WORD);
}
