/*
===========================================================================

potion-plan.test.mjs - the player's own Auto Potion window

Which item a row uses (the kind the player gave it first, then what
auto-detect finds nearest the front of the bag), when a row wants its
item, how the worker spaces the uses out, and what the window keeps and
hands over. The rules never use an item: they name an inventory place.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";

const { defaultPotionPlan, potionPlan, potionPlanAccepts, potionPlanHasBar, potionPlanItem, potionPlanWants } =
	await import( "../../src/engine/foundation/gameplay/potion-plan.ts" );
const { createIngameMacroPotions: createPotions } = await import(
	"../../src/engine/runtime/simulation/worker/session/world/gameplay/ingame-macro/potions.ts"
);
const { createPotionPlanHud: createHud } = await import( "../../src/engine/runtime/ui/hud/potion-plan-hud.ts" );

/**
 * The worker's owner and the window, loosely typed: a test reads what a
 * pick or a saved plan holds without first proving there is one.
 * @returns {any}
 */
function createIngameMacroPotions() {
	return createPotions();
}
/**
 * @param {any} storage
 * @returns {any}
 */
function createPotionPlanHud( storage ) {
	return createHud( storage );
}

// The type word of a consumable of a group and kind (itemdata type ids 3/3/group/kind).
const etc = ( group, kind ) => 0x6c | (group << 7) | (kind << 11);
const HP = etc( 1, 1 ),
	MP = etc( 1, 2 ),
	VIGOR = etc( 1, 3 ),
	PET_HP = etc( 1, 4 ),
	GRASS = etc( 1, 6 ),
	HUNGER = etc( 1, 9 ),
	PURIFY = etc( 2, 1 ),
	UNIVERSAL = etc( 2, 6 ),
	PET_PILL = etc( 2, 7 );
// An attack pet's and a pickup pet's summoning item (type ids 3/2/1/kind).
const ATTACK_PET = 0xcc | (1 << 11), PICKUP_PET = 0xcc | (2 << 11);
const PET_GID = 500, RIDE_GID = 600;

/**
 * An inventory row.
 * @returns {any}
 */
function item( slot, refObjId, typeFlags, more = {} ) {
	return { slot, refObjId, typeFlags, quantity: 10, ...more };
}

/**
 * A plan with these rows changed.
 * @returns {any}
 */
function plan( rows, detect = true ) {
	const base = defaultPotionPlan();
	const next = { ...base.rows };
	for ( const [row, change] of Object.entries( rows ) ) next[row] = { ...base.rows[row], on: true, ...change };
	return { detect, rows: next };
}

/**
 * What one question sees: a healthy player with nothing around him.
 * @returns {any}
 */
function facts( more = {} ) {
	return {
		inventory: [],
		self: { alive: true, hp: 1000, mp: 1000, maxHp: 1000, maxMp: 1000, abnormal: 0 },
		records: [],
		maxima: [],
		abnormal: [],
		...more
	};
}

/**
 * A companion.
 * @returns {any}
 */
function companion( gid, band, more = {} ) {
	return { gid, refObjId: 1, band, hp: 100, mp: 0, status: 0, dead: false, ...more };
}

/** A browser storage that remembers. */
function memory() {
	const kept = new Map();
	return { kept, getItem: key => kept.get( key ) ?? null, setItem: ( key, value ) => void kept.set( key, value ) };
}

/**
 * The drawing kit of a paint, with the controls it collected.
 * @returns {any}
 */
function kit() {
	/** @type {any[]} */
	const controls = [];
	return {
		w: 1280,
		h: 720,
		now: 0,
		masteryIcon: () => "",
		full: [ 0, 0, 1280, 720 ],
		white: [ 1, 1, 1, 1 ],
		lineHeight: 12,
		quads: [],
		controls,
		blocks: [],
		measure: value => value.length * 6,
		textQuads: () => [],
		rect: () => {},
		image: () => {},
		hasImage: () => true,
		windowOrigin: ( _name, initial ) => initial,
		beginWindow: () => [ 0, 0, 0, 0 ],
		endWindow: () => {},
		windowBox: () => {},
		closeButton: ( x, y, id ) => void controls.push( { id, rect: [ x, y, 16, 16 ] } ),
		button: ( id, _value, x, y, width ) => void controls.push( { id, rect: [ x, y, width, 25 ] } ),
		comboBox: ( rect, id ) => void controls.push( { id, rect } ),
		editBox: ( rect, id ) => void controls.push( { id, rect } )
	};
}

test("a plan out of anything is a whole plan: every row, ticks off, percents in range", () => {
	const fresh = defaultPotionPlan();
	assert.equal( fresh.detect, true );
	assert.equal( Object.keys( fresh.rows ).length, 12 );
	assert.ok( Object.values( fresh.rows ).every( row => !row.on && row.percent === 50 && row.item === 0 ) );
	assert.deepEqual( potionPlan( null ), fresh );
	assert.deepEqual( potionPlan( "x" ), fresh );
	const checked = potionPlan( {
		detect: false,
		rows: { hp: { on: true, percent: 80, item: 7 }, mp: { on: "yes", percent: 0, item: -4 }, dance: { on: true } }
	} );
	assert.equal( checked.detect, false );
	assert.deepEqual( checked.rows.hp, { on: true, percent: 80, item: 7 } );
	assert.deepEqual( checked.rows.mp, { on: false, percent: 50, item: 0 } );
	assert.equal( "dance" in checked.rows, false );
});

test("each row takes its own kind of item and no other", () => {
	const kinds = /** @type {Record<any, number>} */ ({
		hp: HP,
		mp: MP,
		vigorHp: VIGOR,
		vigorMp: VIGOR,
		cure: UNIVERSAL,
		purify: PURIFY,
		petHp: PET_HP,
		rideHp: PET_HP,
		petHunger: HUNGER,
		petCure: PET_PILL,
		petRevive: GRASS,
		petSummon: ATTACK_PET
	});
	const rows = /** @type {any[]} */ (Object.keys( kinds ));
	for ( const row of rows ) {
		const flags = kinds[row];
		assert.equal( potionPlanAccepts( row, flags ), true, row );
		for ( const other of new Set( Object.values( kinds ) ) ) {
			if ( other !== flags ) assert.equal( potionPlanAccepts( row, other ), false, row + " " + other );
		}
	}
	assert.equal( potionPlanAccepts( "petSummon", PICKUP_PET ), false );
	// A weapon is no potion.
	assert.equal( potionPlanAccepts( "hp", 0x0c | 0x20 | (6 << 7) | (1 << 11) ), false );
	assert.deepEqual(
		rows.filter( potionPlanHasBar ),
		[ "hp", "mp", "vigorHp", "vigorMp", "petHp", "rideHp", "petHunger" ]
	);
});

test("the kind the player gave a row is used first, the one nearest the front", () => {
	const bag = [ item( 20, 4, HP ), item( 30, 9, HP ), item( 25, 9, HP ), item( 14, 5, MP ) ];
	assert.equal( potionPlanItem( plan( { hp: { item: 9 } } ), "hp", bag ).slot, 25 );
});

test("when the given kind is used up auto-detect takes what is left, nearest the front; without it nothing", () => {
	const bag = [ item( 40, 4, HP ), item( 22, 6, HP ), item( 30, 9, HP, { quantity: 0 } ), item( 15, 5, MP ) ];
	assert.equal( potionPlanItem( plan( { hp: { item: 9 } } ), "hp", bag ).slot, 22 );
	assert.equal( potionPlanItem( plan( { hp: { item: 9 } }, false ), "hp", bag ), undefined );
	// No kind given: auto-detect alone picks.
	assert.equal( potionPlanItem( plan( { hp: {} } ), "hp", bag ).slot, 22 );
	assert.equal( potionPlanItem( plan( { hp: {} }, false ), "hp", bag ), undefined );
});

test("only the bag counts: nothing worn is ever named", () => {
	assert.equal( potionPlanItem( plan( { hp: {} } ), "hp", [ item( 5, 4, HP ) ] ), undefined );
});

test("a row whose tick is off, whose bar is fine or whose item is missing wants nothing", () => {
	const bag = [ item( 20, 4, HP ), item( 21, 5, MP ) ];
	const low = { alive: true, hp: 400, mp: 300, maxHp: 1000, maxMp: 1000, abnormal: 0 };
	assert.deepEqual( potionPlanWants( defaultPotionPlan(), facts( { inventory: bag, self: low } ) ), [] );
	assert.deepEqual( potionPlanWants( plan( { hp: { percent: 30 } } ), facts( { inventory: bag, self: low } ) ), [] );
	assert.deepEqual( potionPlanWants( plan( { hp: {} } ), facts( { self: low } ) ), [] );
	assert.deepEqual(
		potionPlanWants( plan( { hp: {}, mp: {} } ), facts( { inventory: bag, self: low } ) ),
		[ { row: "hp", slot: 20 }, { row: "mp", slot: 21 } ]
	);
	// Exactly at the share counts; one point over it does not.
	const edge = { ...low, hp: 500, mp: 501 };
	assert.deepEqual(
		potionPlanWants( plan( { hp: {}, mp: {} } ), facts( { inventory: bag, self: edge } ) ),
		[ { row: "hp", slot: 20 } ]
	);
});

test("at 100 percent a row acts always, also on a full bar; at 99 only from 99 percent down", () => {
	const bag = [ item( 20, 4, HP ), item( 21, 5, MP ) ];
	const wanted = ( percent, hp, maxHp ) =>
		potionPlanWants(
			plan( { hp: { percent } } ),
			facts( { inventory: bag, self: { alive: true, hp, mp: 1, maxHp, maxMp: 1, abnormal: 0 } } )
		).length === 1;
	assert.equal( wanted( 100, 100, 100 ), true );
	assert.equal( wanted( 99, 100, 100 ), false );
	assert.equal( wanted( 99, 99, 100 ), true );
	// No rounding: of 28,347 hit points 99 percent are 28,063.53.
	assert.equal( wanted( 99, 28064, 28347 ), false );
	assert.equal( wanted( 99, 28063, 28347 ), true );
	assert.equal( wanted( 100, 28347, 28347 ), true );
	assert.equal( wanted( 1, 283, 28347 ), true );
	assert.equal( wanted( 1, 284, 28347 ), false );
	// The same rule for MP, the pet's health and its hunger.
	const mp = potionPlanWants(
		plan( { mp: { percent: 100 } } ),
		facts( { inventory: bag, self: { alive: true, hp: 1, mp: 50, maxHp: 1, maxMp: 50, abnormal: 0 } } )
	);
	assert.deepEqual( mp, [ { row: "mp", slot: 21 } ] );
	const pets = [ item( 22, 6, PET_HP ), item( 23, 7, HUNGER ) ];
	const pet = ( percent, more ) =>
		potionPlanWants(
			plan( { petHp: { percent }, petHunger: { percent } } ),
			facts( {
				inventory: pets,
				records: [ companion( PET_GID, 3, more ) ],
				maxima: [ { gid: PET_GID, maxHp: 100 } ]
			} )
		).map( want => want.row );
	assert.deepEqual( pet( 100, { hp: 100, satiety: 10000 } ), [ "petHp", "petHunger" ] );
	assert.deepEqual( pet( 99, { hp: 100, satiety: 9901 } ), [] );
	assert.deepEqual( pet( 99, { hp: 99, satiety: 9900 } ), [ "petHp", "petHunger" ] );
});

test("a dead player uses nothing, and a zombie no healing", () => {
	const bag = [ item( 20, 4, HP ), item( 21, 5, MP ), item( 22, 6, VIGOR ) ];
	const rows = plan( { hp: {}, mp: {}, vigorHp: {}, vigorMp: {} } );
	const dead = { alive: false, hp: 0, mp: 0, maxHp: 1000, maxMp: 1000, abnormal: 0 };
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: bag, self: dead } ) ), [] );
	const zombie = { alive: true, hp: 100, mp: 100, maxHp: 1000, maxMp: 1000, abnormal: 0x20 };
	assert.deepEqual(
		potionPlanWants( rows, facts( { inventory: bag, self: zombie } ) ).map( want => want.row ),
		[ "mp", "vigorMp" ]
	);
});

test("the universal pill answers the six element states, the purification pill the others it cures", () => {
	const bag = [ item( 20, 4, UNIVERSAL ), item( 21, 5, PURIFY ) ];
	const rows = plan( { cure: {}, purify: {} } );
	const self = abnormal => ({ alive: true, hp: 1000, mp: 1000, maxHp: 1000, maxMp: 1000, abnormal });
	const wanted = abnormal =>
		potionPlanWants( rows, facts( { inventory: bag, self: self( abnormal ) } ) ).map( want => want.row );
	assert.deepEqual( wanted( 0 ), [] );
	// Burn (bit 2) and poison (bit 4).
	assert.deepEqual( wanted( 0x04 ), [ "cure" ] );
	assert.deepEqual( wanted( 0x10 ), [ "cure" ] );
	// Sleep (bit 6) and fear (bit 9).
	assert.deepEqual( wanted( 0x40 ), [ "purify" ] );
	assert.deepEqual( wanted( 0x200 | 0x01 ), [ "cure", "purify" ] );
	// A stun (bit 14) is cured by neither, and lets no pill through.
	assert.deepEqual( wanted( 0x4000 ), [] );
	assert.deepEqual( wanted( 0x4000 | 0x04 ), [] );
});

test("the attack pet and the transport are healed by their own rows, at their own share", () => {
	const bag = [ item( 20, 4, PET_HP ) ];
	const records = [ companion( PET_GID, 3, { hp: 40 } ), companion( RIDE_GID, 2, { hp: 90 } ) ];
	const maxima = [ { gid: PET_GID, maxHp: 100 }, { gid: RIDE_GID, maxHp: 100 } ];
	const rows = plan( { petHp: { percent: 50 }, rideHp: { percent: 50 } } );
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: bag, records, maxima } ) ), [
		{ row: "petHp", slot: 20, companionGid: PET_GID }
	] );
	const hurt = [ records[0], { ...records[1], hp: 20 } ];
	assert.deepEqual(
		potionPlanWants( rows, facts( { inventory: bag, records: hurt, maxima } ) ).map( want => want.companionGid ),
		[
			PET_GID,
			RIDE_GID
		]
	);
	// Without a known full health nothing is guessed.
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: bag, records: hurt } ) ), [] );
});

test("the pet is fed at its hunger share and given its pill on any bad state", () => {
	const bag = [ item( 20, 4, HUNGER ), item( 21, 5, PET_PILL ) ];
	const rows = plan( { petHunger: { percent: 30 }, petCure: {} } );
	const fed = [ companion( PET_GID, 3, { satiety: 8000 } ) ];
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: bag, records: fed } ) ), [] );
	const hungry = [ companion( PET_GID, 3, { satiety: 2500 } ) ];
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: bag, records: hungry } ) ), [
		{ row: "petHunger", slot: 20, companionGid: PET_GID }
	] );
	assert.deepEqual(
		potionPlanWants(
			rows,
			facts( { inventory: bag, records: fed, abnormal: [ { gid: PET_GID, abnormal: 0x10 } ] } )
		),
		[ { row: "petCure", slot: 21, companionGid: PET_GID } ]
	);
	// A pickup pet (band 4) is neither fed nor healed.
	assert.deepEqual(
		potionPlanWants( rows, facts( { inventory: bag, records: [ companion( 7, 4, { satiety: 0 } ) ] } ) ),
		[]
	);
});

test("a dead attack pet is raised with the grass, on its own item; a living one is called back when gone", () => {
	const rows = plan( { petRevive: {}, petSummon: {} } );
	const dead = [ item( 20, 4, GRASS ), item( 30, 8, ATTACK_PET, { quantity: 1, summon: { state: 4 } } ) ];
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: dead } ) ), [ {
		row: "petRevive",
		slot: 20,
		revivalSlot: 30
	} ] );
	const resting = [ dead[0], item( 30, 8, ATTACK_PET, { quantity: 1, summon: { state: 3 } } ) ];
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: resting } ) ), [ { row: "petSummon", slot: 30 } ] );
	// Out already (its record is there, or its item says so): nothing to call.
	assert.deepEqual(
		potionPlanWants( rows, facts( { inventory: resting, records: [ companion( PET_GID, 3 ) ] } ) ),
		[]
	);
	const out = [ item( 30, 8, ATTACK_PET, { quantity: 1, summon: { state: 2 } } ) ];
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: out } ) ), [] );
	// No grass in the bag: the dead pet stays dead, and is never "called".
	assert.deepEqual( potionPlanWants( rows, facts( { inventory: [ dead[1] ] } ) ), [] );
});

test("the worker serves one row a look, spaces a row's uses out and skips an item that cools down", () => {
	const potions = createIngameMacroPotions();
	assert.equal( potions.held(), false );
	assert.equal( potions.due( 0 ), false );
	const low = { alive: true, hp: 100, mp: 100, maxHp: 1000, maxMp: 1000, abnormal: 0 };
	const view = now => ({
		...facts( { inventory: [ item( 20, 4, HP ), item( 21, 5, MP ) ], self: low } ),
		now,
		cooldowns: []
	});
	assert.equal( potions.pick( view( 0 ) ), null );
	potions.set( plan( { hp: {}, mp: {} } ), [] );
	assert.equal( potions.held(), true );
	assert.equal( potions.due( 1000 ), true );
	assert.equal( potions.pick( view( 1000 ) ).row, "hp" );
	potions.sent( "hp", 1000 );
	// The look itself is spaced out, and the row just served lets the next through.
	assert.equal( potions.due( 1050 ), false );
	assert.equal( potions.due( 1100 ), true );
	assert.equal( potions.pick( view( 1200 ) ).row, "mp" );
	potions.sent( "mp", 1200 );
	// Neither use started a cooldown (refused, or one the client does not
	// see): each row waits before it is asked for again.
	assert.equal( potions.pick( view( 1400 ) ), null );
	assert.equal( potions.pick( view( 2200 ) ).row, "hp" );
	potions.clear();
	assert.equal( potions.held(), false );
});

test("a use that started its item's cooldown is followed by the next one the moment the cooldown ends", () => {
	const potions = createIngameMacroPotions();
	potions.set( plan( { hp: {} } ), [] );
	const low = { alive: true, hp: 100, mp: 1000, maxHp: 1000, maxMp: 1000, abnormal: 0 };
	// The HP potions' cooldown as the inventory keeps it: category 1, one second from 1100.
	const cooling = [ { category: 1, startedAtMs: 1100, durationMs: 1000 } ];
	const view = ( now, cooldowns = [] ) => ({
		...facts( { inventory: [ item( 20, 4, HP ) ], self: low } ),
		now,
		cooldowns
	});
	assert.equal( potions.pick( view( 1000 ) ).row, "hp" );
	potions.sent( "hp", 1000 );
	// While it cools down nothing is asked for.
	for ( let now = 1100; now < 2100; now += 100 ) assert.equal( potions.pick( view( now, cooling ) ), null );
	// It is over: at once, with no wait of our own on top.
	assert.equal( potions.pick( view( 2100, cooling ) ).row, "hp" );
});

test("the pet is raised and called back two seconds after it is gone, and asked for again only after five", () => {
	const potions = createIngameMacroPotions();
	potions.set( plan( { petSummon: {} } ), [] );
	const resting = [ item( 30, 8, ATTACK_PET, { quantity: 1, summon: { state: 3 } } ) ];
	const view = ( now, records = [] ) => ({ ...facts( { inventory: resting, records } ), now, cooldowns: [] });
	assert.equal( potions.pick( view( 0 ) ), null );
	assert.equal( potions.pick( view( 1900 ) ), null );
	assert.deepEqual( potions.pick( view( 2000 ) ), { row: "petSummon", slot: 30 } );
	potions.sent( "petSummon", 2000 );
	assert.equal( potions.pick( view( 4000 ) ), null );
	assert.equal( potions.pick( view( 7000 ) ).row, "petSummon" );
	// Back and gone again: the two seconds count anew.
	assert.equal( potions.pick( view( 20000, [ companion( PET_GID, 3 ) ] ) ), null );
	assert.equal( potions.pick( view( 20200 ) ), null );
	assert.equal( potions.pick( view( 22200 ) ).row, "petSummon" );
});

test("a companion's full health comes with the plan", () => {
	const potions = createIngameMacroPotions();
	potions.set( plan( { petHp: {} } ), [ { gid: PET_GID, maxHp: 100 } ] );
	const view = {
		...facts( { inventory: [ item( 20, 4, PET_HP ) ], records: [ companion( PET_GID, 3, { hp: 30 } ) ] } ),
		now: 0,
		cooldowns: []
	};
	assert.deepEqual( potions.pick( view ), { row: "petHp", slot: 20, companionGid: PET_GID } );
});

test("the window works on a draft: Save keeps and hands it over, Cancel drops it", () => {
	const storage = memory();
	const hud = createPotionPlanHud( storage );
	hud.sync( "server|Hero" );
	assert.equal( hud.saved(), null );
	assert.equal( hud.pending( false, [], 0 ), null );
	hud.show();
	assert.equal( hud.activate( "classic-menu-entry:1" ), false );
	assert.equal( hud.activate( "potion-plan:tick:hp" ), true );
	assert.equal( hud.edit( "potion-plan:percent:hp", "73" ), true );
	hud.activate( "potion-plan:step:hp:1" );
	hud.activate( "potion-plan:cancel" );
	assert.equal( hud.isOpen(), false );
	assert.equal( hud.saved(), null );
	assert.equal( storage.kept.size, 0 );

	hud.show();
	hud.activate( "potion-plan:tick:hp" );
	hud.edit( "potion-plan:percent:hp", "73" );
	hud.activate( "potion-plan:step:hp:-1" );
	hud.activate( "potion-plan:detect" );
	hud.activate( "potion-plan:save" );
	assert.equal( hud.isOpen(), false );
	assert.deepEqual( hud.saved().rows.hp, { on: true, percent: 72, item: 0 } );
	assert.equal( hud.saved().detect, false );
	const word = hud.pending( false, [ { gid: PET_GID, maxHp: 100 } ], 5 );
	assert.deepEqual( word, {
		kind: "ingame-macro",
		operation: "potions",
		potions: hud.saved(),
		maxima: [ { gid: PET_GID, maxHp: 100 } ]
	} );
	// The worker holds it: nothing more, until a companion's full health changes.
	assert.equal( hud.pending( true, [ { gid: PET_GID, maxHp: 100 } ], 5000 ), null );
	assert.equal( hud.pending( true, [ { gid: PET_GID, maxHp: 120 } ], 6000 ).maxima[0].maxHp, 120 );
	// A worker that lost it (a new world) is handed it again, once a second at most.
	assert.equal( hud.pending( false, [ { gid: PET_GID, maxHp: 120 } ], 6500 ), null );
	assert.notEqual( hud.pending( false, [ { gid: PET_GID, maxHp: 120 } ], 7100 ), null );

	// Another character has no plan; the first one's is read back.
	hud.sync( "server|Other" );
	assert.equal( hud.saved(), null );
	hud.sync( "server|Hero" );
	assert.equal( hud.saved().rows.hp.percent, 72 );
});

test("an item dropped on a row's place names the row's kind when it fits; a click empties the place", () => {
	const hud = createPotionPlanHud( null );
	hud.sync( "server|Hero" );
	assert.equal( hud.drop( "potion-plan:place:hp", { refObjId: 9, typeFlags: HP } ), false );
	hud.show();
	assert.equal( hud.drop( "potion-plan:place:hp", { refObjId: 5, typeFlags: MP } ), false );
	assert.equal( hud.drop( "slot:20", { refObjId: 9, typeFlags: HP } ), false );
	assert.equal( hud.drop( "potion-plan:place:hp", { refObjId: 9, typeFlags: HP } ), true );
	assert.equal( hud.shown().draft.rows.hp.item, 9 );
	hud.activate( "potion-plan:place:hp" );
	assert.equal( hud.shown().draft.rows.hp.item, 0 );
});

test("every control of both tabs has its own id; a row with a bar has a slider and two steps", () => {
	const hud = createPotionPlanHud( null );
	hud.sync( "server|Hero" );
	hud.show();
	const bag = [ { ...item( 20, 4, HP ), name: "HP potion", image: "hp.png" } ];
	for ( const tab of [ "character", "pet" ] ) {
		hud.activate( "potion-plan:tab:" + tab );
		const drawn = kit();
		hud.paint( drawn, bag );
		const ids = drawn.controls.map( control => control.id );
		assert.equal( new Set( ids ).size, ids.length, tab );
		assert.ok( ids.includes( "potion-plan:save" ) && ids.includes( "potion-plan:window-close" ) );
		const row = tab === "character" ? "hp" : "petHunger", plain = tab === "character" ? "cure" : "petSummon";
		assert.equal( drawn.controls.find( control => control.id === "potion-plan:percent:" + row ).kind, "range" );
		assert.ok(
			ids.includes( "potion-plan:step:" + row + ":-1" ) && ids.includes( "potion-plan:step:" + row + ":1" )
		);
		assert.ok( ids.includes( "potion-plan:place:" + plain ) && ids.includes( "potion-plan:tick:" + plain ) );
		assert.equal( ids.includes( "potion-plan:percent:" + plain ), false );
	}
	// A closed window draws nothing.
	hud.escape();
	const closed = kit();
	hud.paint( closed, bag );
	assert.equal( closed.controls.length, 0 );
});
