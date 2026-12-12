/*
===========================================================================

advanced-elixir.ts - the Advanced Elixir on the client (port-only, not native)

The v1.150 client has no Advanced Elixir; the later client does, and the
shard brings it in behind the server's SRO_SR_CLASSIC_ADVANCED_ELIXIR
(server item/alchemy/advanced.go). This module owns what the client must
know about it: the item type, the option the bonus is stored in, the
refusal codes the server answers with and the later client's wording.

The item only reaches a bag on a shard that hands it out, so nothing here
shows on a native shard.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import { isSuitLevelOption } from "./suit-levels";

// Item type 3/3/10/4, beside the elixir (0x0d6c) and the lucky powder (0x156c).
export const ADVANCED_ELIXIR_TYPE = 0x256c;

// The magic option row whose magnitude is the item's advanced bonus.
export const ADVANCED_OPTION_NAME = "MATTR_ADVANCED_REINFORCE";

// The later client's text keys.
export const ADVANCED_ELIXIR_CONFIRM_KEY = "UIIT_STT_SPECIAL_ENCHANT_WARNING";
export const ADVANCED_ELIXIR_IN_EFFECT_KEY = "UIIT_STT_SOCKET_TIP_UPPER_REINFOREC_USED";

// The server's answers in the alchemy notice range (advanced.go), and the
// text key each one shows.
const ADVANCED_REFUSAL_KEYS = {
	0x70: "UIIT_MSG_REINFORCERR_ALREADY_DONE",
	0x71: "UIIT_MSG_REINFORCERR_RECIPE_LEVEL_MISMATCH",
	0x72: "UIIT_MSG_SRC_ADVANCED_ELIXIR_NOT_APPLIED",
	0x73: "UIIT_MSG_SRC_ADVANCED_ELIXIR_NO_ROOM"
} as const;

// The wording, for a text table that does not carry the keys: the later
// client's own lines, and the shard's for the two answers it added.
const ADVANCED_ELIXIR_COPY = {
	UIIT_STT_SPECIAL_ENCHANT_WARNING: "Do you want to use advanced elixir?",
	UIIT_STT_SOCKET_TIP_UPPER_REINFOREC_USED: "Advanced elixir is in effect  [+%d]",
	UIIT_MSG_REINFORCERR_ALREADY_DONE: "Unable to use an advanced elixir. Advanced elixir is already applied.",
	UIIT_MSG_REINFORCERR_RECIPE_LEVEL_MISMATCH: "You have to match Advanced elixir and equipment's grade.",
	UIIT_MSG_SRC_ADVANCED_ELIXIR_NOT_APPLIED: "No advanced elixir is in effect on this item.",
	UIIT_MSG_SRC_ADVANCED_ELIXIR_NO_ROOM: "This item cannot take an advanced elixir."
} as const;

/*
================
isAdvancedElixir

The Advanced Elixir and its remover share the type.
================
*/
export function isAdvancedElixir( typeFlags: number ): boolean {
	return (typeFlags & 0xfffe) === ADVANCED_ELIXIR_TYPE;
}

/*
================
advancedElixirRefusalKey

The text key of one of the server's own alchemy answers, or undefined
for a native code.
================
*/
export function advancedElixirRefusalKey( code: number ): string | undefined {
	return (ADVANCED_REFUSAL_KEYS as Readonly<Record<number, string>>)[code];
}

/*
================
advancedElixirCopy

The text of one of this module's keys: the table's when it has the key,
else the built-in wording; undefined for any other key.
================
*/
export function advancedElixirCopy( key: string, fromTable: string | undefined ): string | undefined {
	const builtIn = (ADVANCED_ELIXIR_COPY as Readonly<Record<string, string>>)[key];
	if ( builtIn === undefined ) return undefined;
	return fromTable && fromTable !== key ? fromTable : builtIn;
}

/*
================
advancedElixirBonus

The item's advanced bonus, 0 without one: the magnitude of its
MATTR_ADVANCED_REINFORCE option.
================
*/
export function advancedElixirBonus( item: Pick<InventoryItem, "magic" | "magicReferences"> ): number {
	const reference = item.magicReferences?.find( r => r.optionName === ADVANCED_OPTION_NAME );
	if ( !reference ) return 0;
	for ( const encoded of item.magic ) {
		const bits = BigInt( encoded );
		if ( Number( bits & 65535n ) === reference.paramId ) return Number( bits >> 32n );
	}
	return 0;
}

/*
================
itemHasBlueOptions

Whether the item carries a magic option of its own. The advanced bonus
is stored as an option but is no blue: an item with nothing else keeps
its plain name colour. Nor is a job suit's level (suit-levels.ts).
================
*/
export function itemHasBlueOptions( item: Pick<InventoryItem, "magic" | "magicReferences"> ): boolean {
	const reference = item.magicReferences?.find( r => r.optionName === ADVANCED_OPTION_NAME );
	return item.magic.some( encoded =>
		Number( BigInt( encoded ) & 65535n ) !== reference?.paramId && !isSuitLevelOption( item, encoded )
	);
}

/*
================
advancedElixirTooltipLine

The later client's tooltip line of an item whose bonus is bonus.
================
*/
export function advancedElixirTooltipLine( bonus: number, text: ( symbol: string ) => string ): string {
	const line = advancedElixirCopy( ADVANCED_ELIXIR_IN_EFFECT_KEY, text( ADVANCED_ELIXIR_IN_EFFECT_KEY ) ) ?? "";
	return line.replace( "%d", String( bonus ) );
}
