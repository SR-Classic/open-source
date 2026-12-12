/*
===========================================================================

potion-plan-hud.ts - the player's own Auto Potion window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). On a shard
that offers the Ingame Macro this window opens in place of the game's
Auto Potion window. It lies beside the inventory, so a potion is dragged
from the bag into a row's place; the row then uses that kind of item, and
the rules (foundation potion-plan.ts) say what happens when it runs out.

Two tabs: Character (HP, MP, both vigor rows, the universal and the
purification pill) and Pet (the attack pet's health, hunger, pill,
raising and calling back, and the transport's health). A row with a bar
has a slider and two step buttons, so the percent can be set exactly.

The window works on a draft: Save keeps it, writes it to the browser for
this character and hands it to the worker (ingame-macro/potions.ts);
Cancel and the close button drop it. Until a plan was saved once, the
worker holds none and the game's own automatic potions stay as they are.

===========================================================================
*/
import type { IngameMacroCommand, PotionPlan, PotionPlanMaximum, PotionPlanRow } from "@/engine/contracts/ingame-macro";
import type { UiRect } from "@/engine/contracts/ui";
import {
	defaultPotionPlan,
	POTION_PLAN_PERCENT_MAX as PERCENT_MAX,
	POTION_PLAN_PERCENT_MIN as PERCENT_MIN,
	POTION_PLAN_ROWS,
	potionPlan,
	potionPlanAccepts,
	potionPlanHasBar,
	type PotionPlanItem,
	potionPlanItem
} from "@/engine/foundation/gameplay/potion-plan";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_IMAGE_ROOT as IMAGE_ROOT,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_BUTTON_HEIGHT as BUTTON_HEIGHT,
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_INNER as INNER,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_SLOT as SLOT,
	INGAME_MACRO_SLOT_FILL as SLOT_FILL,
	INGAME_MACRO_SLOT_GAP as SLOT_GAP
} from "@/engine/foundation/ui/ingame-macro-layout";

export const POTION_PLAN_PREFIX = "potion-plan:";
const CLOSE_ID = "potion-plan:window-close" as const;
const TAB_PREFIX = POTION_PLAN_PREFIX + "tab:";
const TICK_PREFIX = POTION_PLAN_PREFIX + "tick:";
const PLACE_PREFIX = POTION_PLAN_PREFIX + "place:";
const PERCENT_PREFIX = POTION_PLAN_PREFIX + "percent:";
const STEP_PREFIX = POTION_PLAN_PREFIX + "step:";
const DETECT_ID = POTION_PLAN_PREFIX + "detect";
const SAVE_ID = POTION_PLAN_PREFIX + "save";
const CANCEL_ID = POTION_PLAN_PREFIX + "cancel";

// Where the plan is kept in the browser, followed by the scope.
const STORAGE_PREFIX = "sr-classic:potion-plan:1:";
// The worker is handed the plan again at most this often (ms).
const RESEND_MS = 1000;

const INSET = 18;
const WIDTH = INNER + 2 * INSET;
const HEAD = 44;
const FOOT = 16;
const TAB_WIDTH = 120;
const TICK = 16;
const STEP_WIDTH = 24;
const THUMB = 16;
const PERCENT_WIDTH = 50;
// The count of an item ("x25000"): room for several full stacks.
const COUNT_WIDTH = 60;
// A bar row's name; the item it uses is written behind it.
const NAME_WIDTH = 76;
const SAVE_WIDTH = 100;
// A row: its place on the left, beside it the tick and name over the
// slider (a row with a bar) or over the item's name (a row without).
const ROW_HEIGHT = SLOT + SLOT_GAP + 2;
const GROOVE = [ 0.45, 0.45, 0.45, 1 ] as const;

type Tab = "character" | "pet";
const TABS: readonly (readonly [Tab, string])[] = [ [ "character", "Character" ], [ "pet", "Pet" ] ];
// What a tab shows, top to bottom: a heading, or a row with its name.
const LAYOUT: Readonly<Record<Tab, readonly (readonly [PotionPlanRow | "", string])[]>> = {
	character: [
		[ "hp", "HP" ],
		[ "mp", "MP" ],
		[ "vigorHp", "HP Vigor" ],
		[ "vigorMp", "MP Vigor" ],
		[ "cure", "Universal Pill" ],
		[ "purify", "Purification Pill" ]
	],
	pet: [
		[ "", "Attack pet" ],
		[ "petHp", "HP" ],
		[ "petHunger", "Hunger" ],
		[ "petCure", "Cure Status" ],
		[ "petRevive", "Resurrect" ],
		[ "petSummon", "Summon Trigger" ],
		[ "", "Transport" ],
		[ "rideHp", "HP" ]
	]
};

/*
================
PotionPlanBagItem

An inventory row as ui.ts hands it over: what the rules read of it, its
name and the path of its picture ("" none).
================
*/
export interface PotionPlanBagItem extends PotionPlanItem {
	readonly name: string;
	readonly image: string;
}

/*
================
createPotionPlanHud
================
*/
export function createPotionPlanHud( storage: Pick<Storage, "getItem" | "setItem"> | null ) {
	let open = false, tab: Tab = "character";
	// scope: the server and character the plan belongs to ("" outside a
	// world). saved: the plan the worker is to hold, null until one was
	// saved for this character. draft: what the open window shows.
	let scope = "", saved: PotionPlan | null = null, draft: PotionPlan = defaultPotionPlan();
	// sentAt and sentFull: when the worker was last handed the plan, and
	// the companions' full health it was handed. fresh: a save not yet sent.
	let sentAt = -Infinity, sentFull = "", fresh = false;

	/*
	================
	withRow

	The draft with one row changed.
	================
	*/
	function withRow( row: PotionPlanRow, change: Partial<PotionPlan["rows"][PotionPlanRow]> ) {
		draft = potionPlan( { ...draft, rows: { ...draft.rows, [row]: { ...draft.rows[row], ...change } } } );
	}

	/*
	================
	rowOf

	The row a control's id names after its prefix, or null.
	================
	*/
	function rowOf( id: string, prefix: string ): PotionPlanRow | null {
		const name = id.slice( prefix.length ).split( ":" )[0];
		return id.startsWith( prefix ) ? POTION_PLAN_ROWS.find( row => row === name ) ?? null : null;
	}

	return {
		/*
		================
		sync

		Follows the character: another scope reads that character's plan.
		================
		*/
		sync( nextScope: string ) {
			if ( scope === nextScope ) return;
			scope = nextScope;
			saved = null;
			open = false;
			try {
				const raw = scope ? storage?.getItem( STORAGE_PREFIX + scope ) : null;
				if ( raw ) saved = potionPlan( JSON.parse( raw ) );
			} catch {
				saved = null;
			}
			sentAt = -Infinity;
			sentFull = "";
			fresh = false;
		},
		/*
		================
		reconcile

		The window closes on a shard that offers no macro. True when it did.
		================
		*/
		reconcile( offered: boolean ): boolean {
			if ( offered || !open ) return false;
			open = false;
			return true;
		},
		/*
		================
		show

		Opens the window on the saved plan, or on an empty one.
		================
		*/
		show() {
			open = true;
			draft = saved ?? defaultPotionPlan();
		},
		/*
		================
		escape

		Escape closes the window and drops the draft. True when it did.
		================
		*/
		escape(): boolean {
			if ( !open ) return false;
			open = false;
			return true;
		},
		isOpen: () => open,
		saved: () => saved,
		shown: () => ({ tab, draft }),
		/*
		================
		pending

		The plan for a worker that does not hold it as it is now: after a
		save, after a world entry (workerHolds is what the worker
		publishes), and when a companion's full health changed. Asked every
		frame, it answers once a second at most, a save at once.
		================
		*/
		pending( workerHolds: boolean, maxima: readonly PotionPlanMaximum[], now: number ): IngameMacroCommand | null {
			if ( !scope || !saved ) return null;
			const full = JSON.stringify( maxima );
			if ( !fresh && ((workerHolds && full === sentFull) || now - sentAt < RESEND_MS) ) return null;
			fresh = false;
			sentAt = now;
			sentFull = full;
			return { kind: "ingame-macro", operation: "potions", potions: saved, maxima };
		},
		/*
		================
		activate

		A click on one of the window's controls. True when it was one.
		================
		*/
		activate( id: string ): boolean {
			if ( !id.startsWith( POTION_PLAN_PREFIX ) ) return false;
			if ( id === CLOSE_ID || id === CANCEL_ID ) open = false;
			else if ( id === SAVE_ID ) {
				saved = draft;
				fresh = true;
				open = false;
				try {
					if ( scope ) storage?.setItem( STORAGE_PREFIX + scope, JSON.stringify( saved ) );
				} catch { /* Browser storage can be unavailable; this session still works. */ }
			} else if ( id === DETECT_ID ) draft = { ...draft, detect: !draft.detect };
			else if ( id.startsWith( TAB_PREFIX ) ) {
				tab = TABS.find( row => row[0] === id.slice( TAB_PREFIX.length ) )?.[0] ?? tab;
			} else {
				const ticked = rowOf( id, TICK_PREFIX ),
					emptied = rowOf( id, PLACE_PREFIX ),
					stepped = rowOf( id, STEP_PREFIX );
				if ( ticked ) withRow( ticked, { on: !draft.rows[ticked].on } );
				if ( emptied ) withRow( emptied, { item: 0 } );
				if ( stepped ) {
					const percent = draft.rows[stepped].percent + (id.endsWith( ":-1" ) ? -1 : 1);
					withRow( stepped, { percent: Math.max( PERCENT_MIN, Math.min( PERCENT_MAX, percent ) ) } );
				}
			}
			return true;
		},
		/*
		================
		edit

		A slider was moved. True when it was one of the window's.
		================
		*/
		edit( id: string, value: string ): boolean {
			const row = rowOf( id, PERCENT_PREFIX ), percent = Math.round( Number( value ) );
			if ( !row ) return false;
			if ( percent >= PERCENT_MIN && percent <= PERCENT_MAX ) withRow( row, { percent } );
			return true;
		},
		/*
		================
		drop

		An item of the bag was let go over a control: on a row's place that
		takes its kind, the row uses that kind from now on. True when taken.
		================
		*/
		drop( id: string, item: { readonly refObjId: number; readonly typeFlags: number; } ): boolean {
			const row = open ? rowOf( id, PLACE_PREFIX ) : null;
			if ( !row || !potionPlanAccepts( row, item.typeFlags ) ) return false;
			withRow( row, { item: item.refObjId } );
			return true;
		},
		/*
		================
		paint

		Draws the window. bag is the inventory with names and pictures: a
		row's place shows the item the row would use now.
		================
		*/
		paint( kit: ClassicMenuKit, bag: readonly PotionPlanBagItem[] ) {
			if ( !open ) return;
			const layout = LAYOUT[tab];
			const body = layout.reduce( ( sum, [row] ) => sum + (row ? ROW_HEIGHT : LABEL), 0 );
			const height = HEAD + BUTTON_HEIGHT + GAP + body + GAP + 3 * LABEL + GAP + BUTTON_HEIGHT + FOOT;
			const mark = kit.beginWindow();
			const [px, py] = kit.windowOrigin( "PotionPlan", [
				Math.max( 0, Math.round( (kit.w - WIDTH) / 2 ) ),
				Math.max( 0, Math.round( (kit.h - height) / 2 ) ),
				WIDTH,
				height
			] );
			kit.windowBox( "Auto Potion", px, py, WIDTH, height );
			kit.closeButton( px + WIDTH - 26, py + 10, CLOSE_ID );
			const left = px + INSET;
			const words = ( value: string, r: UiRect, color: typeof DIM | typeof kit.white, hAlign = 0 ) => {
				kit.quads.push( ...kit.textQuads( value, r, r, color, { hAlign, vAlign: 1 } ) );
			};
			const tick = ( id: string, label: string, on: boolean, x: number, y: number ) => {
				const r: UiRect = [ x, y + Math.round( (LABEL - TICK) / 2 ), TICK, TICK ];
				kit.image( r, IMAGE_ROOT + "interface/ifcommon/com_checkbutton_" + (on ? "on" : "off") + ".png" );
				kit.controls.push( { id, label, kind: "button", rect: r, selected: on } );
			};
			let y = py + HEAD;
			TABS.forEach( ( [value, name], index ) => {
				kit.button(
					TAB_PREFIX + value,
					name,
					left + index * (TAB_WIDTH + SLOT_GAP),
					y,
					TAB_WIDTH,
					false,
					value === tab
				);
			} );
			y += BUTTON_HEIGHT + GAP;

			for ( const [row, name] of layout ) {
				if ( !row ) {
					words( name, [ left, y, INNER, LABEL ], GOLD );
					y += LABEL;
					continue;
				}
				const entry = draft.rows[row], item = potionPlanItem( draft, row, bag );
				// The place: the item the row uses now. A click empties it.
				const place: UiRect = [ left, y, SLOT, SLOT ];
				kit.rect( place, EDGE );
				kit.rect( [ left + 1, y + 1, SLOT - 2, SLOT - 2 ], SLOT_FILL );
				if ( item?.image ) kit.image( [ left + 4, y + 4, SLOT - 8, SLOT - 8 ], item.image );
				const x = left + SLOT + SLOT_GAP, width = INNER - SLOT - SLOT_GAP;
				tick( TICK_PREFIX + row, name, entry.on, x, y );
				words(
					name,
					[ x + TICK + SLOT_GAP, y, potionPlanHasBar( row ) ? NAME_WIDTH : width - TICK - SLOT_GAP, LABEL ],
					entry.on ? kit.white : DIM
				);
				// Which item: the given kind, what auto-detect found, or nothing.
				const count = item && row !== "petSummon" ?
					bag.reduce( ( sum, other ) => other.refObjId === item.refObjId ? sum + other.quantity : sum, 0 ) :
					0;
				const what = item ?
					item.name + (item.refObjId === entry.item ? "" : " (auto)") :
					entry.item ?
					"None left" :
					draft.detect ?
					"Nothing in the bag" :
					"Empty";
				const amount = count ? "x" + count : "";
				kit.controls.push( {
					id: PLACE_PREFIX + row,
					label: name + (entry.item ? " item, click to empty" : " item place"),
					kind: "button",
					rect: place,
					helpText: (item ? what + (amount ? " " + amount : "") + ". " : "") +
						(entry.item ? "Click to empty." : "Drag an item from your inventory here.")
				} );
				const bar = potionPlanHasBar( row );
				// The count has a place of its own at the right, wide enough for
				// several full stacks, so a long name cannot cut it off.
				if ( !bar ) {
					words( what, [ x, y + LABEL, width - COUNT_WIDTH, LABEL ], DIM );
					words( amount, [ x + width - COUNT_WIDTH, y + LABEL, COUNT_WIDTH, LABEL ], DIM, 2 );
				} else {
					words( amount, [ x + width - PERCENT_WIDTH - COUNT_WIDTH, y, COUNT_WIDTH, LABEL ], DIM, 2 );
					words(
						what,
						[
							x + TICK + SLOT_GAP + NAME_WIDTH,
							y,
							width - TICK - SLOT_GAP - NAME_WIDTH - PERCENT_WIDTH - COUNT_WIDTH,
							LABEL
						],
						DIM
					);
					words( entry.percent + " %", [ x + width - PERCENT_WIDTH, y, PERCENT_WIDTH, LABEL ], kit.white, 2 );
					const sy = y + LABEL,
						groove = x + STEP_WIDTH + SLOT_GAP,
						span = width - 2 * (STEP_WIDTH + SLOT_GAP);
					kit.button( STEP_PREFIX + row + ":-1", "-", x, sy - 2, STEP_WIDTH, entry.percent <= PERCENT_MIN );
					kit.button(
						STEP_PREFIX + row + ":1",
						"+",
						x + width - STEP_WIDTH,
						sy - 2,
						STEP_WIDTH,
						entry.percent >= PERCENT_MAX
					);
					kit.rect( [ groove, sy + LABEL / 2 - 1, span, 2 ], GROOVE );
					kit.image(
						[
							groove +
							Math.trunc( (entry.percent - PERCENT_MIN) * (span - THUMB) / (PERCENT_MAX - PERCENT_MIN) ),
							sy + (LABEL - THUMB) / 2,
							THUMB,
							THUMB
						],
						IMAGE_ROOT + "interface/ifcommon/com_scroll_button.png"
					);
					kit.controls.push( {
						id: PERCENT_PREFIX + row,
						label: name + " percent",
						kind: "range",
						rect: [ groove, sy + (LABEL - THUMB) / 2, span, THUMB ],
						min: PERCENT_MIN,
						max: PERCENT_MAX,
						value: String( entry.percent ),
						valueText: entry.percent + " %"
					} );
				}
				y += ROW_HEIGHT;
			}
			y += GAP;
			tick( DETECT_ID, "Auto-detect enabled potions", draft.detect, left, y );
			words(
				"Auto-detect enabled potions",
				[ left + TICK + SLOT_GAP, y, INNER - TICK - SLOT_GAP, LABEL ],
				kit.white
			);
			y += LABEL;
			words(
				"Drag an item from your inventory into a place. Your item is used first;",
				[ left, y, INNER, LABEL ],
				DIM
			);
			y += LABEL;
			words( "with auto-detect the first fitting item of the bag follows.", [ left, y, INNER, LABEL ], DIM );
			y += LABEL + GAP;
			kit.button( SAVE_ID, "Save", left + INNER - 2 * SAVE_WIDTH - SLOT_GAP, y, SAVE_WIDTH, false );
			kit.button( CANCEL_ID, "Cancel", left + INNER - SAVE_WIDTH, y, SAVE_WIDTH, false );
			kit.endWindow( mark, "potion-plan" );
		}
	};
}
