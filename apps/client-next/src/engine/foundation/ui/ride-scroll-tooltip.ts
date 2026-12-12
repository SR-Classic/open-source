/*
===========================================================================

ride-scroll-tooltip.ts - what a riding or transport scroll summons, in the item tooltip

Port-only, not native (the server's SRO_SR_CLASSIC_RIDE_SCROLL_VALUES).
The original tooltip of a vehicle scroll shows the typed description only.
With the rule the enter payload carries rideScrollValues: per scroll, the
run speed and the cargo slots of the creature it summons, one step per
level the creature changes at. The tooltip then names both numbers for the
reader's own level, read from the rows the summon itself uses.

Owns the table's decoding and the two rows; the tooltip window appends
them to the item's rows (runtime/ui/ui.ts).

===========================================================================
*/
import type { TooltipRow } from "./tooltip-rows";

const MAX_ROWS = 4096;
const MAX_STEPS = 32;
const VALUE_COLOR = 0xffffffff;
// A speed reads as the reference value in
// tenths, one decimal: 30 reads 3.0, 120 reads 12.0.
const SPEED_UNIT = 10;

/*
================
RideScrollStep

The creature a scroll summons from level upwards: its run speed and its
cargo slots (0 when it carries nothing). level is 0 for a scroll with one
creature for everybody.
================
*/
export interface RideScrollStep {
	readonly level: number;
	readonly speed: number;
	readonly slots: number;
}

/*
================
RideScrollRow
================
*/
export interface RideScrollRow {
	readonly item: number;
	readonly steps: readonly RideScrollStep[];
}

/*
================
decodeRideScrollValues

The enter payload's table. Absent is native: no rows. A malformed table is
a broken snapshot.
================
*/
export function decodeRideScrollValues( value: unknown ): readonly RideScrollRow[] {
	if ( value === undefined || value === null ) return [];
	if ( !Array.isArray( value ) || value.length > MAX_ROWS ) throw Error( "Invalid ride scroll values" );
	const seen = new Set<number>();
	return (value as { item?: unknown; steps?: unknown; }[]).map( row => {
		const item = row?.item;
		if (
			typeof item !== "number" || !Number.isInteger( item ) || item < 1 || item > 0xffffffff ||
			seen.has( item ) ||
			!Array.isArray( row.steps ) || row.steps.length < 1 || row.steps.length > MAX_STEPS
		) throw Error( "Invalid ride scroll row" );
		seen.add( item );
		let previous = -1;
		const steps = (row.steps as Partial<RideScrollStep>[]).map( step => {
			const { level, speed, slots } = step ?? {};
			if (
				!Number.isInteger( level ) || level! <= previous || level! > 255 ||
				!Number.isInteger( speed ) || speed! < 0 || speed! > 0xffff ||
				!Number.isInteger( slots ) || slots! < 0 || slots! > 255
			) throw Error( "Invalid ride scroll step" );
			previous = level!;
			return { level: level!, speed: speed!, slots: slots! };
		} );
		return { item, steps };
	} );
}

/*
================
rideScrollStepFor

The step a character of the given level summons: the last one that starts
at or below it, as the server picks the creature (upper bound, one back).
Below the first step the scroll summons nothing; the first step is shown,
since that is what the scroll gives once it can be used.
================
*/
export function rideScrollStepFor( steps: readonly RideScrollStep[], level: number ): RideScrollStep | undefined {
	let chosen = steps[0];
	for ( const step of steps ) {
		if ( step.level <= level ) chosen = step;
	}
	return chosen;
}

/*
================
RideScrollLabels

The native words the rows are made of: PARAM_HSTE ("Moving speed"),
UIIT_STT_INVENTORY ("Inventory") and UIIT_STT_SLOT_AMOUNT ("Slots").
================
*/
export interface RideScrollLabels {
	readonly speed: string;
	readonly inventory: string;
	readonly slots: string;
}

/*
================
rideScrollTooltip

The rows a vehicle scroll adds to its tooltip: the moving speed, and the
inventory slots when the creature carries a bag. Nothing for any other
item, and nothing while the shard publishes no table.
================
*/
export function rideScrollTooltip(
	refObjId: number | undefined,
	table: readonly RideScrollRow[] | undefined,
	level: number,
	labels: RideScrollLabels
): readonly TooltipRow[] {
	const row = refObjId === undefined ? undefined : table?.find( entry => entry.item === refObjId ),
		step = row && rideScrollStepFor( row.steps, level );
	if ( !step ) return [];
	const rows: TooltipRow[] = [
		{ value: " ", color: 0 },
		{ value: `${labels.speed}: ${(step.speed / SPEED_UNIT).toFixed( 1 )}`, color: VALUE_COLOR }
	];
	if ( step.slots > 0 ) {
		rows.push( {
			value: `${labels.inventory}: ${step.slots} ${labels.slots}`,
			color: VALUE_COLOR
		} );
	}
	return rows;
}
