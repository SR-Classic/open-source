/*
===========================================================================

potion-plan.ts - the rules of the player's own Auto Potion window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). On a shard
that offers the Ingame Macro the game's Auto Potion window is replaced by
our own (runtime/ui/hud/potion-plan-hud.ts). Its rows name an item kind
the player dragged in, not a quick slot, and they cover what the game's
window does not: vigor, both pills, the attack pet (health, hunger, pill,
raising it, calling it back) and the transport.

This file owns the plan's check and the one question the worker asks
(ingame-macro/potions.ts): which rows want an item used now, and which
item of the inventory that is. Nothing here uses an item: the answer names
an inventory place, and the worker sends the game's ordinary item use for
it, which the server judges like a hand's.

===========================================================================
*/
import type { CosRecord } from "@/engine/contracts/gameplay";
import type { PotionPlan, PotionPlanEntry, PotionPlanMaximum, PotionPlanRow } from "@/engine/contracts/ingame-macro";

// The rows in the order they are served: the player's own life first.
export const POTION_PLAN_ROWS = [
	"hp",
	"mp",
	"vigorHp",
	"vigorMp",
	"cure",
	"purify",
	"petRevive",
	"petSummon",
	"petHp",
	"petCure",
	"petHunger",
	"rideHp"
] as const;
// The rows that act at a share of a bar; the others act on a state.
const PERCENT_ROWS = [
	"hp",
	"mp",
	"vigorHp",
	"vigorMp",
	"petHp",
	"petHunger",
	"rideHp"
] as const;
export const POTION_PLAN_PERCENT_MIN = 1;
export const POTION_PLAN_PERCENT_MAX = 100;
const DEFAULT_PERCENT = 50;
const PERCENT_FULL = 100;

// The first place of the bag: the places before it are worn.
const BAG_FIRST_SLOT = 13;
// A consumable's family (type ids 3/3), its group (type id 3) and its
// kind (type id 4) in the item's type word.
const ETC_FAMILY_MASK = 0x7c;
const ETC_FAMILY = 0x6c;
// A companion's summoning item (type ids 3/2/1) and the attack pet's kind.
const SUMMONER_MASK = 0x7fe;
const SUMMONER = 0xcc;
const SUMMONER_ATTACK_PET = 1;
// The group and kind a row takes (itemdata type ids 3 and 4): group 1
// holds the potions, group 2 the pills.
const ROW_KINDS = {
	hp: [ 1, 1 ],
	mp: [ 1, 2 ],
	vigorHp: [ 1, 3 ],
	vigorMp: [ 1, 3 ],
	petHp: [ 1, 4 ],
	rideHp: [ 1, 4 ],
	petRevive: [ 1, 6 ],
	petHunger: [ 1, 9 ],
	purify: [ 2, 1 ],
	cure: [ 2, 6 ],
	petCure: [ 2, 7 ]
} as const;
// A summoning item's state (item-slot-effects.ts): its companion is out,
// or dead.
const SUMMON_OUT = 2;
const SUMMON_DEAD = 4;

// The status word's bits (the server's abnormal.Status order). The
// universal pill cures the six of the elements; the purification pill
// cures what its item rows name (itemdata ITEM_ETC_CURE_RANDOM_*, Param1).
const STATUS_ELEMENTS = 0x3f;
const STATUS_PURIFIED = 0x17fafc0;
// A zombie is hurt by what heals and a stunned player takes no pill: the
// two states the game's own automatic potions hold back for
// (auto-potion.ts, autoPotionEligible).
const STATUS_ZOMBIE = 0x20;
const STATUS_STUN = 0x4000;

// A companion's band: the transports and the attack pet.
const BAND_RIDE = 1;
const BAND_TRADE = 2;
const BAND_ATTACK_PET = 3;
// The attack pet's hunger is counted in hundredths of a percent.
const SATIETY_PER_PERCENT = 100;

/*
================
PotionPlanItem

What the plan reads of an inventory row.
================
*/
export interface PotionPlanItem {
	readonly slot: number;
	readonly refObjId: number;
	readonly typeFlags: number;
	readonly quantity: number;
	readonly summon?: { readonly state: number; };
}

/*
================
PotionPlanFacts

What one question sees. self is the player as the game's own automatic
potions see him; abnormal is every known status word by its owner.
================
*/
export interface PotionPlanFacts {
	readonly inventory: readonly PotionPlanItem[];
	readonly self: {
		readonly alive: boolean;
		readonly hp: number;
		readonly mp: number;
		readonly maxHp: number;
		readonly maxMp: number;
		readonly abnormal: number;
	};
	readonly records: readonly CosRecord[];
	readonly maxima: readonly PotionPlanMaximum[];
	readonly abnormal: readonly { readonly gid: number; readonly abnormal?: number; }[];
}

/*
================
PotionPlanUse

One row's wish: the inventory place of the item to use, and for a
companion's item the companion (companionGid) or the dead pet's summoning
item (revivalSlot).
================
*/
export interface PotionPlanUse {
	readonly row: PotionPlanRow;
	readonly slot: number;
	readonly companionGid?: number;
	readonly revivalSlot?: number;
}

/*
================
defaultPotionPlan
================
*/
export function defaultPotionPlan(): PotionPlan {
	const rows = {} as Record<PotionPlanRow, PotionPlanEntry>;
	for ( const row of POTION_PLAN_ROWS ) rows[row] = { on: false, percent: DEFAULT_PERCENT, item: 0 };
	return { detect: true, rows };
}

/*
================
potionPlan

The plan out of anything kept or handed over: what is not a tick, a
percent in range or an item id falls back to the default, so an old or
damaged record never reaches the worker.
================
*/
export function potionPlan( value: unknown ): PotionPlan {
	const fallback = defaultPotionPlan();
	if ( !value || typeof value !== "object" ) return fallback;
	const raw = value as { detect?: unknown; rows?: unknown; };
	const given = raw.rows && typeof raw.rows === "object" ? raw.rows as Record<string, unknown> : {};
	const rows = {} as Record<PotionPlanRow, PotionPlanEntry>;
	for ( const row of POTION_PLAN_ROWS ) {
		const entry = given[row] && typeof given[row] === "object" ? given[row] as Record<string, unknown> : {};
		const percent = entry.percent, item = entry.item;
		rows[row] = {
			on: entry.on === true,
			percent: typeof percent === "number" && Number.isInteger( percent ) &&
					percent >= POTION_PLAN_PERCENT_MIN && percent <= POTION_PLAN_PERCENT_MAX ?
				percent :
				DEFAULT_PERCENT,
			item: typeof item === "number" && Number.isInteger( item ) && item > 0 && item <= 0xffffffff ? item : 0
		};
	}
	return { detect: typeof raw.detect === "boolean" ? raw.detect : fallback.detect, rows };
}

/*
================
potionPlanHasBar

Whether a row acts at a share of a bar, and so has a percent.
================
*/
export function potionPlanHasBar( row: PotionPlanRow ): boolean {
	return (PERCENT_ROWS as readonly PotionPlanRow[]).includes( row );
}

/*
================
potionPlanAccepts

Whether an item of this type word is one a row takes.
================
*/
export function potionPlanAccepts( row: PotionPlanRow, typeFlags: number ): boolean {
	const kind = typeFlags >>> 11 & 31;
	if ( row === "petSummon" ) return (typeFlags & SUMMONER_MASK) === SUMMONER && kind === SUMMONER_ATTACK_PET;
	const [group, wanted] = ROW_KINDS[row];
	return (typeFlags & ETC_FAMILY_MASK) === ETC_FAMILY && (typeFlags >>> 7 & 15) === group && kind === wanted;
}

/*
================
potionPlanItem

The item of the bag a row uses: the kind the player gave the row, the one
nearest the front; when none of it is left, or none was given, and the
plan detects, the first fitting item of the bag. state narrows a
summoning item to a dead one (true) or one that is neither dead nor out.
================
*/
export function potionPlanItem<Item extends PotionPlanItem>(
	plan: PotionPlan,
	row: PotionPlanRow,
	inventory: readonly Item[],
	dead?: boolean
): Item | undefined {
	const own = plan.rows[row].item;
	let given: Item | undefined, found: Item | undefined;
	for ( const item of inventory ) {
		if ( item.slot < BAG_FIRST_SLOT || !potionPlanAccepts( row, item.typeFlags ) ) continue;
		if ( row === "petSummon" ) {
			const state = item.summon?.state;
			if (
				dead === undefined ?
					false :
					dead ?
					state !== SUMMON_DEAD :
					state === SUMMON_DEAD || state === SUMMON_OUT
			) {
				continue;
			}
		} else if ( item.quantity <= 0 ) continue;
		if ( item.refObjId === own ) {
			if ( !given || item.slot < given.slot ) given = item;
		} else if ( !found || item.slot < found.slot ) found = item;
	}
	return given ?? (plan.detect ? found : undefined);
}

/*
================
below

A bar is at or under its share. Compared on the whole numbers themselves,
never on a rounded percent: at 100 the row acts always, also on a full
bar; at 99 a full bar is left alone and 99
of 100 is not.
================
*/
function below( current: number, max: number, percent: number ): boolean {
	return max > 0 && current * PERCENT_FULL <= max * percent;
}

/*
================
potionPlanWants

Every row that wants its item used now, in the order of the rows, each
with the item it would use. A row whose tick is off, whose state is fine
or whose item is not in the bag wants nothing. When to send, and how
often, is the worker's (ingame-macro/potions.ts).
================
*/
export function potionPlanWants( plan: PotionPlan, facts: PotionPlanFacts ): PotionPlanUse[] {
	const self = facts.self;
	if ( !self.alive || self.hp <= 0 ) return [];
	const wants: PotionPlanUse[] = [];
	const status = ( gid: number ) => facts.abnormal.find( row => row.gid === gid )?.abnormal ?? 0;
	const alive = ( bands: readonly number[] ) =>
		facts.records.find( record => bands.includes( record.band ) && !record.dead && record.hp > 0 );
	const pet = alive( [ BAND_ATTACK_PET ] ), ride = alive( [ BAND_RIDE, BAND_TRADE ] );
	const maxHp = ( record: CosRecord ) => facts.maxima.find( row => row.gid === record.gid )?.maxHp ?? 0;
	const stunned = (self.abnormal & STATUS_STUN) !== 0, zombie = (self.abnormal & STATUS_ZOMBIE) !== 0;

	for ( const row of POTION_PLAN_ROWS ) {
		const entry = plan.rows[row];
		if ( !entry.on ) continue;
		let companion: CosRecord | undefined, revival: PotionPlanItem | undefined, wanted = false;
		if ( row === "hp" || row === "vigorHp" ) wanted = !zombie && below( self.hp, self.maxHp, entry.percent );
		else if ( row === "mp" || row === "vigorMp" ) wanted = below( self.mp, self.maxMp, entry.percent );
		else if ( row === "cure" ) wanted = !stunned && (self.abnormal & STATUS_ELEMENTS) !== 0;
		else if ( row === "purify" ) wanted = !stunned && (self.abnormal & STATUS_PURIFIED) !== 0;
		else if ( row === "petRevive" ) {
			// The dead pet is found whether or not its item was given to a row.
			revival = potionPlanItem( { ...plan, detect: true }, "petSummon", facts.inventory, true );
			wanted = !!revival;
		} else if ( row === "petSummon" ) {
			// Called back only when no attack pet is out: a dead one is raised first.
			wanted = !facts.records.some( record => record.band === BAND_ATTACK_PET );
		} else if ( row === "petHp" || row === "rideHp" ) {
			companion = row === "petHp" ? pet : ride;
			wanted = !!companion && below( companion.hp, maxHp( companion ), entry.percent );
		} else if ( row === "petCure" ) {
			companion = [ pet, ride ].find( record => record && status( record.gid ) !== 0 );
			wanted = !!companion;
		} else {
			companion = pet;
			wanted = pet?.satiety !== undefined && pet.satiety <= entry.percent * SATIETY_PER_PERCENT;
		}
		if ( !wanted ) continue;
		const item = potionPlanItem( plan, row, facts.inventory, row === "petSummon" ? false : undefined );
		if ( !item ) continue;
		wants.push( {
			row,
			slot: item.slot,
			...(companion ? { companionGid: companion.gid } : {}),
			...(revival ? { revivalSlot: revival.slot } : {})
		} );
	}
	return wants;
}
