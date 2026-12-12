/*
===========================================================================

inventory-arrange.ts - the inventory's stack and sort buttons, client side

Port-only, not native (server SRO_SR_CLASSIC_INVENTORY_SORT): the original
moves one item per request. On a shard that
offers it the inventory window has two buttons; a click sends one byte
and the shard rearranges the bag it holds itself:

	0x7FE9 C->S  u8 mode: 1 stack equal items, 2 sort the bag
	0x3FE9 S->C  u8 mode, u8 result
	             result 1 (done):    u8 n, n x { u8 slot, u8 from, u16 amount }
	             result 2 (refused): u8 reason

The client decides nothing about the items. The answer lists the whole
bag after the step, row by row: the slot a row has now, the slot it had,
and its amount; a bag slot no row names is empty. This file reads that
answer and rebuilds the bag from the rows the client holds, and says how
the hotbar's item references follow. An answer that names a row the
client does not hold cannot be applied: the bag is then out of step with
the shard's, and the inventory owner waits for the next world entry.

===========================================================================
*/
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { QuickslotInventoryMove } from "./quickslot-inventory";

export const OP_INVENTORY_ARRANGE_REQUEST = 0x7fe9;
export const OP_INVENTORY_ARRANGE_RESULT = 0x3fe9;
export const INVENTORY_ARRANGE_STACK = 1;
export const INVENTORY_ARRANGE_SORT = 2;
export type InventoryArrangeMode = typeof INVENTORY_ARRANGE_STACK | typeof INVENTORY_ARRANGE_SORT;

// The first bag slot: the slots below it are equipment and never move.
const BAG_START = 13;
const RESULT_DONE = 1;
const RESULT_REFUSED = 2;
const HEADER_BYTES = 3;
const PLACEMENT_BYTES = 4;
// What the player reads for each reason the shard refuses with.
const REFUSAL_BUSY = "You cannot tidy the inventory while trading, at a shop, in storage or during alchemy.";
const REFUSAL_DEAD = "You cannot tidy the inventory while dead.";
const REFUSAL_TOO_SOON = "Please wait a moment before tidying the inventory again.";
const REFUSAL_FAILED = "The inventory could not be tidied. Nothing was changed.";

/*
================
InventoryPlacement

One row of the bag after the step.
================
*/
export interface InventoryPlacement {
	readonly slot: number;
	readonly from: number;
	readonly quantity: number;
}

/*
================
InventoryArrangeResult
================
*/
export type InventoryArrangeResult =
	| { readonly mode: number; readonly placements: readonly InventoryPlacement[]; }
	| { readonly mode: number; readonly refusal: string; };

/*
================
inventoryArrangeRequest

The 0x7FE9 body.
================
*/
export function inventoryArrangeRequest( mode: InventoryArrangeMode ): Uint8Array {
	return Uint8Array.of( mode );
}

/*
================
inventoryArrangeRefusal

The line for a refusal reason; an unknown reason reads as the plain failure.
================
*/
export function inventoryArrangeRefusal( reason: number ): string {
	return reason === 1 ? REFUSAL_BUSY : reason === 2 ? REFUSAL_DEAD : reason === 3 ? REFUSAL_TOO_SOON : REFUSAL_FAILED;
}

/*
================
decodeInventoryArrangeResult

A 0x3FE9 body; throws on one that is not whole, as every malformed frame
ends the session.
================
*/
export function decodeInventoryArrangeResult( payload: Uint8Array ): InventoryArrangeResult {
	if ( payload.length < HEADER_BYTES ) throw Error( "Invalid inventory arrange result" );
	const mode = payload[0]!, result = payload[1]!;
	if ( result === RESULT_REFUSED && payload.length === HEADER_BYTES ) {
		return { mode, refusal: inventoryArrangeRefusal( payload[2]! ) };
	}
	if ( result !== RESULT_DONE || payload.length !== HEADER_BYTES + payload[2]! * PLACEMENT_BYTES ) {
		throw Error( "Invalid inventory arrange result" );
	}
	const view = new DataView( payload.buffer, payload.byteOffset, payload.byteLength );
	const placements: InventoryPlacement[] = [];
	for ( let offset = HEADER_BYTES; offset < payload.length; offset += PLACEMENT_BYTES ) {
		placements.push( {
			slot: payload[offset]!,
			from: payload[offset + 1]!,
			quantity: view.getUint16( offset + 2, true )
		} );
	}
	return { mode, placements };
}

/*
================
applyInventoryArrangement

The bag after the step, built from the rows the client holds, and the
moves the hotbar's item references follow; null when the answer cannot
be applied to these rows (a row it names is missing or used twice, or a
slot is named twice or lies outside the bag).

Equipment rows are kept as they are. Every bag row is replaced by the
answer's list. The moves are swaps, one per row that changed its slot,
in an order that stays true when read one after the other (574800 reads
them so); a row that was poured into another hands its references to the
first row of the same item.
================
*/
export function applyInventoryArrangement(
	slots: ReadonlyMap<number, InventoryItem>,
	placements: readonly InventoryPlacement[],
	slotCount: number
): { next: Map<number, InventoryItem>; moves: QuickslotInventoryMove[]; } | null {
	const next = new Map<number, InventoryItem>(), taken = new Set<number>();
	for ( const [slot, item] of slots ) if ( slot < BAG_START ) next.set( slot, item );
	for ( const { slot, from, quantity } of placements ) {
		const row = slots.get( from );
		if (
			!row || from < BAG_START || slot < BAG_START || slot >= slotCount || taken.has( from ) || next.has( slot )
		) {
			return null;
		}
		taken.add( from );
		next.set( slot, slot === row.slot && quantity === row.quantity ? row : { ...row, slot, quantity } );
	}
	// place[s] is the old slot whose row stands on s in the walk below.
	const place = new Map<number, number>();
	for ( const slot of slots.keys() ) if ( slot >= BAG_START ) place.set( slot, slot );
	const moves: QuickslotInventoryMove[] = [];
	for ( const { slot, from } of placements ) {
		let at = -1;
		for ( const [where, old] of place ) if ( old === from ) at = where;
		if ( at === slot ) continue;
		const other = place.get( slot );
		moves.push( { source: at, destination: slot, destinationMoves: true } );
		place.set( slot, from );
		if ( other === undefined ) place.delete( at );
		else place.set( at, other );
	}
	// A row that is gone was poured into the rows of its item that stayed.
	for ( const [where, old] of place ) {
		if ( taken.has( old ) ) continue;
		const gone = slots.get( old )!;
		const heir = placements.find( placement => slots.get( placement.from )!.refObjId === gone.refObjId );
		if ( heir ) moves.push( { source: where, destination: heir.slot, destinationMoves: false } );
	}
	return { next, moves };
}
