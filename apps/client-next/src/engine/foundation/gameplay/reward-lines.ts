/*
===========================================================================

reward-lines.ts - the items of a reward as the shard's own modes list them

Port-only, not native. The Tower of Death's result and a world boss's
reward (server game/tower/wire.go, game/worldboss/wire.go) list what a
player was paid in the same lines:

	[ { name, count, plus, where, refObjId, typeFlags, body } ]

where is "" for the bag, "STORAGE" or "LOST". refObjId, typeFlags and body
are the item itself as a shop preview carries it; with them and a way from
a preview row to an item the line holds the item the inventory draws
(picture, tooltip), without them only its name.

A malformed line is a protocol error.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { TowerRewardLine, TowerRewardPlace } from "@/engine/contracts/tower";
import type { CommercePreview } from "./commerce";

// One item's body, as a shop preview bounds it (arena-chest.ts).
const MAX_ITEM_BODY = 2048;
const MAX_TEXT = 96;
const MAX_REWARDS = 64;
const MAX_COUNT = 65535;
const MAX_PLUS = 255;

// Turns an item's preview row into the item the inventory draws.
export type RewardItemPreview = ( row: CommercePreview ) => InventoryItem;

/*
================
count

One whole number of a line inside its bound.
================
*/
function count( value: unknown, limit: number, what: string ): number {
	if ( typeof value !== "number" || !Number.isInteger( value ) || value < 0 || value > limit ) {
		throw new Error( "Invalid " + what );
	}
	return value;
}

/*
================
rewardItem

The item of one reward line, when the server sent it and the caller can
turn a preview row into an item; undefined otherwise.
================
*/
function rewardItem(
	cells: Record<string, unknown>,
	name: string,
	preview: RewardItemPreview | undefined,
	what: string
): InventoryItem | undefined {
	if ( cells.body === undefined || !preview ) return undefined;
	if ( !Array.isArray( cells.body ) || cells.body.length > MAX_ITEM_BODY ) throw new Error( "Invalid " + what );
	const body = cells.body.map( ( byte: unknown ) => count( byte, 255, what ) );
	const refObjId = count( cells.refObjId, 0xffffffff, what ), typeFlags = count( cells.typeFlags, 65535, what );
	if ( refObjId < 1 ) throw new Error( "Invalid " + what );
	const item = preview( { refObjId, typeFlags, name, body } );
	if ( item.refObjId !== refObjId ) throw new Error( "Invalid " + what );
	return item;
}

/*
================
decodeRewardLines

The items a reward paid; absent is none. what names the body the lines
belong to in a refusal ("tower state").
================
*/
export function decodeRewardLines(
	value: unknown,
	preview: RewardItemPreview | undefined,
	what: string
): TowerRewardLine[] {
	if ( value === undefined ) return [];
	if ( !Array.isArray( value ) || value.length > MAX_REWARDS ) throw new Error( "Invalid " + what );
	return value.map( ( entry: unknown ) => {
		if ( !entry || typeof entry !== "object" ) throw new Error( "Invalid " + what );
		const cells = entry as Record<string, unknown>, where = (cells.where ?? "") as TowerRewardPlace;
		if ( where !== "" && where !== "STORAGE" && where !== "LOST" ) throw new Error( "Invalid " + what );
		const name = cells.name;
		if ( typeof name !== "string" || new TextEncoder().encode( name ).length > MAX_TEXT ) {
			throw new Error( "Invalid " + what );
		}
		const item = rewardItem( cells, name, preview, what );
		return {
			name,
			count: count( cells.count, MAX_COUNT, what ),
			plus: count( cells.plus ?? 0, MAX_PLUS, what ),
			where,
			...(item ? { item } : {})
		};
	} );
}
