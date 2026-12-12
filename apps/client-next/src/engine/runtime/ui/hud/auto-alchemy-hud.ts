/*
===========================================================================

auto-alchemy-hud.ts - the Auto Alchemy window

Port-only, not native (server SRO_SR_CLASSIC_AUTO_ALCHEMY). The button
beside Auto Potion in the Ingame Macro's window opens it. On the left the
player drags an item from his bag in and sets what it shall become: a
plus, what is used beside the elixirs and from which plus on, white stats
and blue options. On the right stands the list of items to work through.

What can be set for an item is told by the server (which plus, which
helps, which stats and options); which percentages a stat can have is
worked out from the item's own tooltip (foundation auto-alchemy.ts). So
nothing can be set that a stone cannot reach.

Without a running scroll the window is grey and only its close button
works. While the list runs it shows how far it is and can only be
stopped: the server works on the list it was given. Every fuse is seen
as one by hand: the alchemy window's prepare light
while it waits, its success or failure effect with the answer. As by
hand, a fuse can be called off only in the first part of its wait; after
that the Stop button is grey until the next fuse. An item that is done
leaves the list for a note of what it reached.

The window owns its list, its notes and the goal being set. They last as
long as the page; nothing of them is kept.

===========================================================================
*/
import {
	AUTO_ALCHEMY_STATUS,
	type AutoAlchemyCommand,
	type AutoAlchemyHelp,
	type AutoAlchemyOptions,
	type AutoAlchemyState
} from "@/engine/contracts/auto-alchemy";
import type { InventoryItem } from "@/engine/contracts/gameplay";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	AUTO_ALCHEMY_ITEM_PREFIX,
	autoAlchemyFollow,
	autoAlchemySight,
	type AutoAlchemySight,
	type AutoAlchemyStat,
	autoAlchemyStats
} from "@/engine/foundation/gameplay/auto-alchemy";
import {
	ALCHEMY_SUCCESS,
	alchemyEffectAdditive,
	alchemyEffectCell,
	alchemyEffectTexture,
	alchemyOptionLabel,
	alchemyPrepareLayers
} from "@/engine/foundation/ui/alchemy-result";
import { isAlchemyEquipment } from "@/engine/foundation/ui/alchemy-selection";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_IMAGE_ROOT as IMAGE_ROOT,
	CLASSIC_MENU_TONES as TONES,
	classicMenuClock,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_ACTIVE_BAND as ACTIVE_BAND,
	INGAME_MACRO_BUTTON_HEIGHT as BUTTON_HEIGHT,
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_SLOT as SLOT,
	INGAME_MACRO_SLOT_FILL as SLOT_FILL,
	INGAME_MACRO_SLOT_GAP as SLOT_GAP
} from "@/engine/foundation/ui/ingame-macro-layout";
import {
	type Entry,
	followEntries,
	type Goal,
	goalTask,
	goalWords,
	hasGoal,
	HELPS,
	NO_GOAL,
	type Note,
	noteWords,
	stepped
} from "./auto-alchemy-goal";

export const AUTO_ALCHEMY_PREFIX = "auto-alchemy:";
const CLOSE_ID = "auto-alchemy:window-close" as const;
const TOGGLE_ID = AUTO_ALCHEMY_PREFIX + "toggle";
const ITEM_ID = AUTO_ALCHEMY_PREFIX + "item";
const PANE_ID = AUTO_ALCHEMY_PREFIX + "pane";
const ADD_ID = AUTO_ALCHEMY_PREFIX + "add";
const CLEAR_ID = AUTO_ALCHEMY_PREFIX + "clear";
const REMOVE_ID = AUTO_ALCHEMY_PREFIX + "remove";
const REMOVE_ALL_ID = AUTO_ALCHEMY_PREFIX + "remove-all";
const ASK_YES_ID = AUTO_ALCHEMY_PREFIX + "ask-yes";
const ASK_NO_ID = AUTO_ALCHEMY_PREFIX + "ask-no";
const ROW_PREFIX = AUTO_ALCHEMY_PREFIX + "row:";
const TICK_PREFIX = AUTO_ALCHEMY_PREFIX + "tick:";
// A step button: what it changes, then ":1" or ":-1".
const STEP_PREFIX = AUTO_ALCHEMY_PREFIX + "step:";
const NOTE_PREFIX = AUTO_ALCHEMY_PREFIX + "note:";

// The most entries the server takes in one list.
const MAX_ENTRIES = 10;

const INSET = 18;
const LEFT = 500;
const RIGHT = 290;
const PANE_GAP = 18;
const INNER = LEFT + PANE_GAP + RIGHT;
const WIDTH = INNER + 2 * INSET;
// The window opens left of the inventory, which the player drags from.
const INVENTORY_ROOM = 400;
const HEAD = 44;
const FOOT = 16;
const BAND = 40;
const TOGGLE_WIDTH = 110;
const TICK = 16;
const LINE = 24;
const STEP_WIDTH = 22;
const VALUE_WIDTH = 50;
const COLUMN_GAP = 12;
const COLUMN = (LEFT - COLUMN_GAP) / 2;
const ENTRY_HEIGHT = 40;
const ENTRY_ICON = 32;
const STAT_LINES = 7;
// The plus line and the five helps.
const HELP_LINES = 6;
const HELP_NAME_WIDTH = 150;
const HALF_BUTTON = (RIGHT - SLOT_GAP) / 2;
const LEFT_BUTTON = 130;
const ASK_WIDTH = 420;
const ASK_BUTTON = 110;
const ASK_LINES = [
	"Attention: you have stones with assimilation in your inventory.",
	"They can also change other stats of the item.",
	"Do you really want to start?"
] as const;

const BAND_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 0.85 ];
const PANEL_FILL: UiQuad["color"] = [ 0.03, 0.03, 0.03, 0.97 ];
const PROGRESS: UiQuad["color"] = [ 1, 0.84, 0.5, 0.55 ];
const SHADE: UiQuad["color"] = [ 0, 0, 0, 0.6 ];
const PROGRESS_HEIGHT = 3;
// The alchemy window's light and effect sheets, drawn centred on the item.
const EFFECT = 72;
const PREPARE_SHEET = IMAGE_ROOT + "interface/alchemy/alcm_effect_prepare.png";
// The sheets a fuse shows: the prepare light, the success and the failure
// effect. The window demands them while it is open, as the Magic Pang
// window does its reels: a sheet that has to load again holds the window's
// controls (frame admission), which greyed Stop at every fuse's start.
const FUSE_SHEETS = [
	PREPARE_SHEET,
	IMAGE_ROOT + alchemyEffectTexture( ALCHEMY_SUCCESS ) + ".png",
	IMAGE_ROOT + alchemyEffectTexture( 0 ) + ".png"
] as const;

/*
================
AutoAlchemyClick

What a click asks of ui.ts: a word to the worker.
================
*/
export interface AutoAlchemyClick {
	readonly handled: boolean;
	readonly command: AutoAlchemyCommand | null;
}

/*
================
createAutoAlchemyHud
================
*/
export function createAutoAlchemyHud() {
	let open = false, scope = "";
	// The item in the window, the goal being set for it, and what the server
	// said can be set. edits is the entry of the list it belongs to, or -1.
	let sight: AutoAlchemySight | null = null, goal: Goal = NO_GOAL, edits = -1;
	let options: AutoAlchemyOptions | null = null;
	// The white stats of that item, worked out once per look of it.
	let stats: readonly AutoAlchemyStat[] = [], statsOf = "";
	let entries: readonly Entry[] = [], picked = -1, made = 0;
	// The entries the last run is done with, newest first.
	let notes: readonly Note[] = [];
	// The answer of the last fuse, while its effect plays.
	let effect: { flags: number; startedAt: number; } | null = null;
	// sent: the ids of the entries the server was given last, in its order,
	// so its words find theirs again. Forgotten when the list changes.
	// sentTurn: the state's turn when it was given, so the words of the run
	// before are not taken for this one's.
	let sent: readonly number[] = [], sentTurn = -1;
	// asked: the server's question about assimilation is open. asksSeen: how
	// many questions were answered or dropped.
	let asked = false, asksSeen = 0;
	// The bag and the state the last frame had, for the clicks between frames.
	let bag: readonly InventoryItem[] = [], last: AutoAlchemyState | undefined, clock = 0;

	const none: AutoAlchemyClick = { handled: true, command: null };
	const active = () => !!last && (last.running || last.endsAt > clock);
	// The fuse waits past the part of it that can be called off, or the run
	// already stops after it: Stop does nothing more.
	const lateStop = () => !!last && (last.stopping || last.charging && clock - last.turnAt >= last.cancelMs);
	const itemOf = ( seen: AutoAlchemySight | null ) =>
		seen ? bag.find( item => item.slot === seen.slot && item.refObjId === seen.refObjId ) : undefined;

	/*
	================
	take

	Puts an item of the bag into the window: the goal its entry has, or the
	last goal's plus and helps, so a set of armour is set up quickly.
	================
	*/
	function take( item: InventoryItem ): AutoAlchemyClick {
		sight = autoAlchemySight( item );
		edits = entries.findIndex( entry => !entry.gone && entry.sight.slot === item.slot );
		picked = edits;
		goal = edits >= 0 ? entries[edits]!.goal : {
			plus: goal.plus > item.plus ? goal.plus : 0,
			helps: goal.helps,
			stats: new Map(),
			blues: new Map()
		};
		options = null;
		return { handled: true, command: { kind: "auto-alchemy", operation: "options", slot: item.slot } };
	}

	/*
	================
	empty

	Takes the item out of the window; the goal's plus and helps stay for the
	next one.
	================
	*/
	function empty() {
		sight = null;
		options = null;
		edits = -1;
	}

	/*
	================
	noteDone

	The entries the server's words say are done leave the list for notes.
	A list that ran out of elixirs names a plus the item has anyway as
	reached.
	================
	*/
	function noteDone( state: AutoAlchemyState ) {
		if ( state.turnAt === sentTurn ) return;
		const done = new Map<number, number>();
		sent.forEach( ( id, task ) => {
			const status = state.status[task] ?? AUTO_ALCHEMY_STATUS.waiting;
			if ( status >= AUTO_ALCHEMY_STATUS.done ) done.set( id, status );
		} );
		const leaving = entries.filter( entry => done.has( entry.id ) );
		if ( !leaving.length ) return;
		const pickedId = entries[picked]?.id, editsId = entries[edits]?.id;
		notes = [
			...leaving.map( entry => {
				const status = done.get( entry.id )!, item = itemOf( entry.sight );
				const reached = status === AUTO_ALCHEMY_STATUS.short && !!item && item.plus >= entry.goal.plus;
				return { entry, status: reached ? AUTO_ALCHEMY_STATUS.done : status };
			} ),
			...notes
		].slice( 0, MAX_ENTRIES );
		entries = entries.filter( entry => !done.has( entry.id ) );
		picked = entries.findIndex( entry => entry.id === pickedId );
		edits = entries.findIndex( entry => entry.id === editsId );
		if ( editsId !== undefined && done.has( editsId ) ) empty();
	}

	/*
	================
	pick

	A line of the list was clicked: its item goes into the window.
	================
	*/
	function pick( index: number ): AutoAlchemyClick {
		picked = index;
		const entry = entries[picked], item = entry && !entry.gone ? itemOf( entry.sight ) : undefined;
		if ( item ) return take( item );
		empty();
		return none;
	}

	/*
	================
	helpsOf

	The helps of a goal this item takes.
	================
	*/
	function helpsOf( item: AutoAlchemyOptions ) {
		return HELPS.filter( row => row.help === "powder" || item.helps.includes( row.help ) );
	}

	/*
	================
	step

	A step button: "plus", "from-<help>", "stat-<place>" or "blue-<id>".
	================
	*/
	function step( what: string, up: boolean ) {
		const item = itemOf( sight );
		if ( !item || !options ) return;
		if ( what === "plus" ) {
			const least = item.plus + 1;
			if ( least > options.plus ) return;
			const plus = !goal.plus ? (up ? least : 0) : goal.plus + (up ? 1 : -1);
			goal = { ...goal, plus: plus < least ? 0 : Math.min( plus, options.plus ) };
			return;
		}
		const help = HELPS.find( row => "from-" + row.help === what )?.help;
		if ( help ) {
			const from = goal.helps[help];
			if ( from === undefined ) return;
			goal = {
				...goal,
				helps: { ...goal.helps, [help]: Math.max( 0, Math.min( options.plus - 1, from + (up ? 1 : -1) ) ) }
			};
			return;
		}
		const set = ( map: ReadonlyMap<number, number>, key: number, choices: readonly number[] ) => {
			const next = new Map( map ), value = stepped( choices, map.get( key ), up );
			if ( value === undefined ) next.delete( key );
			else next.set( key, value );
			return next;
		};
		const key = Number( what.slice( 5 ) );
		const stat = what.startsWith( "stat-" ) ? stats.find( row => row.index === key ) : undefined;
		if ( stat ) goal = { ...goal, stats: set( goal.stats, key, stat.choices.map( row => row.value ) ) };
		const blue = what.startsWith( "blue-" ) ? options.blues.find( row => row.id === key ) : undefined;
		if ( blue ) goal = { ...goal, blues: set( goal.blues, key, blue.values ) };
	}

	/*
	================
	tick

	A help's tick. The astral stone works only beside the immortal one, so it
	brings that along, and the immortal one's end ends it.
	================
	*/
	function tick( help: AutoAlchemyHelp ) {
		const helps = { ...goal.helps }, row = HELPS.find( entry => entry.help === help )!;
		if ( helps[help] === undefined ) {
			helps[help] = row.from;
			if ( help === "astral" ) helps.immortal ??= row.from;
		} else {
			delete helps[help];
			if ( help === "immortal" ) delete helps.astral;
		}
		goal = { ...goal, helps };
	}

	/*
	================
	fitted

	The goal as this item can have it: what the server did not offer for it
	(a stone another item took, a stat it lacks) is left out.
	================
	*/
	function fitted(): Goal {
		if ( !options ) return NO_GOAL;
		const helps = helpsOf( options ).filter( row => goal.helps[row.help] !== undefined );
		return {
			plus: Math.min( goal.plus, options.plus ),
			helps: Object.fromEntries( helps.map( row => [ row.help, goal.helps[row.help]! ] ) ),
			stats: new Map(
				[ ...goal.stats ].filter( ( [index, value] ) =>
					stats.find( row => row.index === index )?.choices.some( choice => choice.value === value )
				)
			),
			blues: new Map(
				[ ...goal.blues ].filter( ( [id, value] ) =>
					options!.blues.find( row => row.id === id )?.values.includes( value )
				)
			)
		};
	}

	return {
		isOpen: () => open,
		shown: () => ({ sight, goal, options, stats, entries, notes, picked, asked, effect }),
		/*
		================
		fused

		A fuse of the list was answered (its outcome flags): its effect plays.
		================
		*/
		fused( flags: number, now: number ) {
			effect = { flags, startedAt: now };
		},
		/*
		================
		escape

		Escape closes the window. True when it did.
		================
		*/
		escape(): boolean {
			if ( !open ) return false;
			open = false;
			asked = false;
			return true;
		},
		/*
		================
		available

		Whether the button that opens the window works: the shard has Auto
		Alchemy and a scroll runs.
		================
		*/
		available: () => active(),
		toggle() {
			open = !open && active();
		},
		/*
		================
		sync

		The frame's look: another character (scope names the server and the
		character) has an empty window; on a shard without Auto Alchemy there is
		none; every entry follows its item through the bag; the server's answers
		are taken in.
		================
		*/
		sync(
			nextScope: string,
			state: AutoAlchemyState | undefined,
			inventory: readonly InventoryItem[],
			now: number
		) {
			last = state;
			bag = inventory;
			clock = now;
			if ( scope !== nextScope ) {
				scope = nextScope;
				open = false;
				entries = [];
				notes = [];
				effect = null;
				sent = [];
				empty();
				goal = NO_GOAL;
				picked = -1;
				asked = false;
				asksSeen = state?.asks ?? 0;
			}
			if ( !state ) {
				open = false;
				return;
			}
			if ( state.asks !== asksSeen ) {
				asked = open && !state.running && state.asks > asksSeen;
				asksSeen = state.asks;
			}
			if ( state.running ) asked = false;
			entries = followEntries( entries, inventory, state.running );
			noteDone( state );
			if ( effect && !alchemyEffectCell( now - effect.startedAt ) ) effect = null;
			// While the list runs, the window shows the entry it works on.
			const at = state.running ? entries.findIndex( entry => entry.id === sent[state.at] ) : -1,
				worked = entries[at];
			if ( worked && !worked.gone && picked !== at ) {
				sight = worked.sight;
				goal = worked.goal;
				options = worked.options;
				edits = at;
				picked = at;
			}
			// The item in the window is the one of the entry it edits; another
			// follows by itself, never onto a listed item.
			const edited = entries[edits];
			if ( edited ) {
				if ( edited.gone ) empty();
				else sight = edited.sight;
			} else if ( sight ) {
				const listed = new Set( entries.flatMap( entry => entry.gone ? [] : [ entry.sight.slot ] ) );
				const seen = autoAlchemyFollow( sight, inventory, listed, state.running );
				if ( seen ) sight = seen;
				else empty();
			}
			if ( sight && state.options?.slot === sight.slot && state.options.refObjId === sight.refObjId ) {
				options = state.options;
			}
			const item = itemOf( sight ),
				key = item && options ? autoAlchemySight( item ).look + "|" + item.refObjId : "";
			if ( key !== statsOf ) {
				statsOf = key;
				stats = item && options ? autoAlchemyStats( item, options.stats ) : [];
			}
		},
		/*
		================
		drop

		An item of the bag was let go over the window. Taken (and handled)
		when alchemy works on it.
		================
		*/
		drop( id: string, item: InventoryItem ): AutoAlchemyClick {
			if ( !open || (!id.startsWith( AUTO_ALCHEMY_PREFIX ) && !id.startsWith( AUTO_ALCHEMY_ITEM_PREFIX )) ) {
				return { handled: false, command: null };
			}
			if ( !active() || last?.running || !isAlchemyEquipment( item.typeFlags ) ) return none;
			return take( item );
		},
		/*
		================
		activate

		A click on one of the window's controls. handled is false for any
		other id.
		================
		*/
		activate( id: string ): AutoAlchemyClick {
			if ( !id.startsWith( AUTO_ALCHEMY_PREFIX ) && !id.startsWith( AUTO_ALCHEMY_ITEM_PREFIX ) ) {
				return { handled: false, command: null };
			}
			if ( id === CLOSE_ID ) {
				open = false;
				asked = false;
				return none;
			}
			if ( id === TOGGLE_ID && last?.running ) {
				return lateStop() ? none : { handled: true, command: { kind: "auto-alchemy", operation: "stop" } };
			}
			if ( !active() || last?.running ) return none;
			const wasAsked = asked;
			asked = false;
			if ( id === TOGGLE_ID || (id === ASK_YES_ID && wasAsked) ) {
				const given = entries.filter( entry => !entry.gone );
				if ( !given.length ) return none;
				sent = given.map( entry => entry.id );
				sentTurn = last?.turnAt ?? -1;
				notes = [];
				const tasks = given.map( entry => goalTask( entry.sight, entry.goal ) );
				return {
					handled: true,
					command: { kind: "auto-alchemy", operation: "start", confirmed: id === ASK_YES_ID, tasks }
				};
			}
			if ( id.startsWith( AUTO_ALCHEMY_ITEM_PREFIX ) ) {
				// The item place takes its item out; a line of the list is picked.
				const place = id.slice( AUTO_ALCHEMY_ITEM_PREFIX.length ).split( ":" );
				if ( place.length < 2 ) empty();
				else return pick( Number( place[1] ) );
			} else if ( id === ITEM_ID || id === CLEAR_ID ) empty();
			else if ( id === ADD_ID ) {
				const next = fitted(), item = itemOf( sight );
				if ( !sight || !item || !options || !hasGoal( next ) ) return none;
				const entry: Entry = {
					id: edits >= 0 ? entries[edits]!.id : ++made,
					sight,
					name: item.name ?? "",
					goal: next,
					options,
					stats,
					gone: false
				};
				sent = [];
				if ( edits >= 0 ) entries = entries.map( ( row, at ) => at === edits ? entry : row );
				else if ( entries.length < MAX_ENTRIES ) entries = [ ...entries, entry ];
				empty();
				picked = -1;
			} else if ( id === REMOVE_ID ) {
				entries = entries.filter( ( _, at ) => at !== picked );
				sent = [];
				picked = -1;
				empty();
			} else if ( id === REMOVE_ALL_ID ) {
				entries = [];
				notes = [];
				sent = [];
				picked = -1;
				empty();
			} else if ( id.startsWith( ROW_PREFIX ) ) return pick( Number( id.slice( ROW_PREFIX.length ) ) );
			else if ( id.startsWith( TICK_PREFIX ) ) {
				const help = HELPS.find( row => row.help === id.slice( TICK_PREFIX.length ) );
				if ( help ) tick( help.help );
			} else if ( id.startsWith( STEP_PREFIX ) ) {
				const up = !id.endsWith( ":-1" );
				step( id.slice( STEP_PREFIX.length, id.lastIndexOf( ":" ) ), up );
			}
			return none;
		},
		/*
		================
		paint

		Draws the window. pictures are the paths of the items' icons by their
		reference id, copy the client's own texts.
		================
		*/
		paint(
			kit: ClassicMenuKit,
			pictures: ReadonlyMap<number, string>,
			copy: ( key: string ) => string
		) {
			const state = last;
			if ( !open || !state ) return;
			const working = state.running, usable = active(), late = working && lateStop();
			const leftHeight = LABEL + SLOT + GAP + LABEL + HELP_LINES * LINE + GAP + LABEL + STAT_LINES * LINE + GAP +
				BUTTON_HEIGHT;
			const height = HEAD + BAND + GAP + leftHeight + FOOT;
			const mark = kit.beginWindow();
			for ( const sheet of FUSE_SHEETS ) kit.demand( sheet );
			const [px, py] = kit.windowOrigin( "AutoAlchemy", [
				Math.max( 0, Math.min( Math.round( (kit.w - WIDTH) / 2 ), kit.w - WIDTH - INVENTORY_ROOM ) ),
				Math.max( 0, Math.round( (kit.h - height) / 2 ) ),
				WIDTH,
				height
			] );
			kit.windowBox( "Auto Alchemy", px, py, WIDTH, height );
			kit.closeButton( px + WIDTH - 26, py + 10, CLOSE_ID );
			const left = px + INSET, right = left + LEFT + PANE_GAP;
			const words = ( value: string, r: UiRect, color: UiQuad["color"], hAlign = 0 ) => {
				kit.quads.push( ...kit.textQuads( value, r, r, color, { hAlign, vAlign: 1 } ) );
			};
			const heading = ( value: string, x: number, y: number, width: number ) =>
				words( value, [ x, y, width, LABEL ], GOLD );
			/*
			================
			place

			A framed square with an item's picture.
			================
			*/
			const place = ( x: number, y: number, size: number, item: InventoryItem | undefined ): UiRect => {
				const r: UiRect = [ x, y, size, size ];
				kit.rect( r, EDGE );
				kit.rect( [ x + 1, y + 1, size - 2, size - 2 ], SLOT_FILL );
				const image = item ? pictures.get( item.refObjId ) : undefined;
				if ( image ) kit.image( [ x + 4, y + 4, size - 8, size - 8 ], image );
				return r;
			};
			/*
			================
			stepper

			A value between its two step buttons, right end at x.
			================
			*/
			const stepper = ( what: string, label: string, value: string, x: number, y: number, on: boolean ) => {
				const at = x - 2 * STEP_WIDTH - VALUE_WIDTH;
				kit.button( STEP_PREFIX + what + ":-1", "-", at, y, STEP_WIDTH, !on );
				words(
					value || "-",
					[ at + STEP_WIDTH, y, VALUE_WIDTH, BUTTON_HEIGHT ],
					value ? kit.white : DIM,
					1
				);
				kit.button( STEP_PREFIX + what + ":1", "+", x - STEP_WIDTH, y, STEP_WIDTH, !on );
				for ( const control of kit.controls.slice( -2 ) ) {
					if ( !control.id.startsWith( STEP_PREFIX + what ) ) continue;
					const i = kit.controls.indexOf( control );
					kit.controls[i] = { ...control, label: label + " " + control.label };
				}
			};
			const named = ( item: InventoryItem ) => (item.name ?? "") + (item.plus ? " (+" + item.plus + ")" : "");
			let y = py + HEAD;

			// The band: what goes on, and the one button that changes it.
			const band: UiRect = [ left, y, INNER, BAND ];
			kit.rect( band, EDGE );
			kit.rect( [ band[0] + 1, band[1] + 1, band[2] - 2, band[3] - 2 ], BAND_FILL );
			words( working ? "ON" : "OFF", [ left + 12, y, 40, BAND ], working ? TONES.good : DIM );
			const time = "Scroll: " + classicMenuClock( state.endsAt - clock ) + " left";
			const current = working ?
				itemOf( entries.find( entry => entry.id === sent[state.at] )?.sight ?? null ) :
				undefined;
			words(
				!usable ?
					"You need an active Auto Alchemy Scroll." :
					state.stopping && working ?
					"Stops after this fuse." :
					working ?
					(current ? named( current ) + ", " : "") + "attempt " + (state.tries + (state.charging ? 1 : 0)) :
					"Set up your items and press Start.",
				[ left + 52, y, INNER - TOGGLE_WIDTH - 220, BAND ],
				usable ? kit.white : TONES.bad
			);
			if ( usable ) {
				words( time, [ left + INNER - TOGGLE_WIDTH - 170, y, 150, BAND ], DIM, 2 );
				kit.button(
					TOGGLE_ID,
					working ? "Stop" : "Start",
					left + INNER - TOGGLE_WIDTH - 8,
					y + Math.round( (BAND - BUTTON_HEIGHT) / 2 ),
					TOGGLE_WIDTH,
					working ? late : !entries.some( entry => !entry.gone ),
					working
				);
			}
			if ( working && state.charging && state.holdMs > 0 ) {
				const share = Math.max( 0, Math.min( 1, (clock - state.turnAt) / state.holdMs ) );
				kit.rect(
					[ left + 1, y + BAND - 1 - PROGRESS_HEIGHT, (INNER - 2) * share, PROGRESS_HEIGHT ],
					PROGRESS
				);
			}
			y += BAND + GAP;
			const top = y, editable = usable && !working;

			// Left: the item and its goal.
			kit.controls.push( {
				id: PANE_ID,
				label: "Auto Alchemy item",
				kind: "region",
				rect: [ left, y, LEFT, leftHeight ]
			} );
			heading( "Item", left, y, LEFT );
			y += LABEL;
			const item = itemOf( sight );
			const slot = place( left, y, SLOT, item );
			// A held item shows its tooltip, as it stands after its last fuse.
			if ( item ) {
				kit.controls.push( {
					id: AUTO_ALCHEMY_ITEM_PREFIX + item.slot,
					label: "Auto Alchemy item place",
					kind: editable ? "button" : "region",
					rect: slot
				} );
			} else if ( editable ) {
				kit.controls.push( {
					id: ITEM_ID,
					label: "Auto Alchemy item place",
					kind: "button",
					rect: slot,
					helpText: "Drag an item from your inventory here."
				} );
			}
			// The alchemy window's light while a fuse waits, then its answer.
			const glow: UiRect = [ slot[0] + (SLOT - EFFECT) / 2, slot[1] + (SLOT - EFFECT) / 2, EFFECT, EFFECT ];
			if ( working && state.charging ) {
				for ( const layer of alchemyPrepareLayers( clock - state.turnAt, state.holdMs ) ) {
					kit.sprite( glow, PREPARE_SHEET, layer.cell, [ 1, 1, 1, layer.alpha ], true );
				}
			}
			const cell = effect ? alchemyEffectCell( clock - effect.startedAt ) : null;
			if ( effect && cell ) {
				kit.sprite(
					glow,
					IMAGE_ROOT + alchemyEffectTexture( effect.flags ) + ".png",
					cell,
					kit.white,
					alchemyEffectAdditive( effect.flags )
				);
			}
			const beside: UiRect = [ left + SLOT + SLOT_GAP, y, LEFT - SLOT - SLOT_GAP, SLOT ];
			const offered = options && options.ok ? options : null;
			words(
				item ?
					(options && !options.ok ? "Alchemy does not work on this item." : named( item )) :
					"Drag an item from your inventory here.",
				beside,
				item ? kit.white : DIM
			);
			y += SLOT + GAP;

			heading( "Reinforcement", left, y, LEFT );
			y += LABEL;
			const stepX = left + TICK + SLOT_GAP + HELP_NAME_WIDTH + 2 * STEP_WIDTH + VALUE_WIDTH;
			const plusOn = editable && !!item && !!offered && item.plus < offered.plus;
			words(
				"Target plus",
				[ left + TICK + SLOT_GAP, y, HELP_NAME_WIDTH, BUTTON_HEIGHT ],
				goal.plus && offered ? kit.white : DIM
			);
			stepper( "plus", "Target plus", goal.plus && offered ? "+" + goal.plus : "", stepX, y, plusOn );
			y += LINE;
			const helps = offered ? helpsOf( offered ) : HELPS;
			for ( const row of helps ) {
				const from = goal.helps[row.help],
					offer = !!offered && goal.plus > 0,
					on = editable && offer,
					ticked = offer && from !== undefined;
				const box: UiRect = [ left, y + Math.round( (BUTTON_HEIGHT - TICK) / 2 ), TICK, TICK ];
				kit.image( box, IMAGE_ROOT + "interface/ifcommon/com_checkbutton_" + (ticked ? "on" : "off") + ".png" );
				if ( on ) {
					kit.controls.push( {
						id: TICK_PREFIX + row.help,
						label: row.name,
						kind: "button",
						rect: [ left, y, TICK + SLOT_GAP + HELP_NAME_WIDTH, LINE ],
						selected: ticked,
						helpText: row.help === "astral" ?
							"The Astral Stone only works together with the Immortal Stone." :
							undefined
					} );
				}
				words(
					row.name,
					[ left + TICK + SLOT_GAP, y, HELP_NAME_WIDTH, BUTTON_HEIGHT ],
					ticked ? kit.white : DIM
				);
				stepper( "from-" + row.help, row.name + " from", ticked ? "+" + from : "", stepX, y, on && ticked );
				if ( ticked ) {
					words(
						"from this plus on",
						[ stepX + SLOT_GAP, y, left + LEFT - stepX - SLOT_GAP, BUTTON_HEIGHT ],
						DIM
					);
				}
				y += LINE;
			}
			y += (HELPS.length - helps.length) * LINE + GAP;

			heading( "Stats", left, y, COLUMN );
			heading( "Blue stats", left + COLUMN + COLUMN_GAP, y, COLUMN );
			y += LABEL;
			const nameWidth = COLUMN - 2 * STEP_WIDTH - VALUE_WIDTH - 4;
			if ( offered ) {
				stats.forEach( ( stat, index ) => {
					const row = y + index * LINE,
						chosen = stat.choices.find( choice => choice.value === goal.stats.get( stat.index ) );
					const label = copy( stat.key ) + " (" + stat.now + "%)";
					words( label, [ left, row, nameWidth, BUTTON_HEIGHT ], chosen ? kit.white : DIM );
					stepper(
						"stat-" + stat.index,
						label,
						chosen ? chosen.percent + "%" : "",
						left + COLUMN,
						row,
						editable
					);
				} );
				offered.blues.slice( 0, STAT_LINES ).forEach( ( blue, index ) => {
					const row = y + index * LINE, x = left + COLUMN + COLUMN_GAP, chosen = goal.blues.get( blue.id );
					const label = alchemyOptionLabel( blue.name, copy ) + (blue.now ? " (" + blue.now + ")" : "");
					words( label, [ x, row, nameWidth, BUTTON_HEIGHT ], chosen === undefined ? DIM : kit.white );
					stepper(
						"blue-" + blue.id,
						label,
						chosen === undefined ? "" : "+" + chosen,
						x + COLUMN,
						row,
						editable
					);
				} );
			}
			y = top + leftHeight - BUTTON_HEIGHT;
			kit.button(
				ADD_ID,
				edits >= 0 ? "Save changes" : "Add to list",
				left,
				y,
				LEFT_BUTTON,
				!editable || !item || !hasGoal( fitted() ) || (edits < 0 && entries.length >= MAX_ENTRIES)
			);
			kit.button( CLEAR_ID, "Clear", left + LEFT_BUTTON + SLOT_GAP, y, LEFT_BUTTON, !editable || !item );

			// Right: the list.
			y = top;
			heading( "List", right, y, RIGHT );
			y += LABEL;
			if ( !entries.length && !notes.length ) words( "No items yet.", [ right, y, RIGHT, LABEL ], DIM );
			entries.forEach( ( entry, index ) => {
				const r: UiRect = [ right, y, RIGHT, ENTRY_HEIGHT - 4 ],
					held = entry.gone ? undefined : itemOf( entry.sight );
				if ( index === picked ) kit.rect( r, ACTIVE_BAND );
				place( right, y + 2, ENTRY_ICON, held );
				const x = right + ENTRY_ICON + SLOT_GAP, width = RIGHT - ENTRY_ICON - SLOT_GAP;
				const told = state.turnAt === sentTurn ? undefined : state.status[sent.indexOf( entry.id )];
				// A stopped list works on nothing, whatever its last word was.
				const word = entry.gone ?
					"Not found" :
					working && told === AUTO_ALCHEMY_STATUS.working ?
					"Working" :
					"";
				words( held ? named( held ) : "", [ x, y, width, ENTRY_HEIGHT / 2 ], entry.gone ? DIM : kit.white );
				words( goalWords( entry.goal ), [ x, y + ENTRY_HEIGHT / 2 - 4, width, ENTRY_HEIGHT / 2 ], DIM );
				words(
					word,
					[ x, y + ENTRY_HEIGHT / 2 - 4, width, ENTRY_HEIGHT / 2 ],
					entry.gone ? TONES.bad : GOLD,
					2
				);
				// A line whose item is there shows its tooltip, also while the list runs.
				if ( editable || held ) {
					kit.controls.push( {
						id: held ? AUTO_ALCHEMY_ITEM_PREFIX + held.slot + ":" + index : ROW_PREFIX + index,
						label: "List entry " + (held ? named( held ) : index + 1),
						kind: editable ? "button" : "region",
						rect: r,
						selected: index === picked
					} );
				}
				y += ENTRY_HEIGHT;
			} );
			// Below the list, as many notes as there is room for.
			const room = Math.floor( (leftHeight - LABEL - BUTTON_HEIGHT - GAP) / ENTRY_HEIGHT ) - entries.length;
			notes.slice( 0, Math.max( 0, room ) ).forEach( ( note, index ) => {
				const said = noteWords( note, copy ), r: UiRect = [ right, y, RIGHT, ENTRY_HEIGHT - 4 ];
				words( note.entry.name, [ right, y, RIGHT, ENTRY_HEIGHT / 2 ], kit.white );
				kit.quads.push(
					...kit.textQuads(
						said.text,
						[ right, y + ENTRY_HEIGHT / 2 - 4, RIGHT, ENTRY_HEIGHT / 2 ],
						r,
						TONES[said.tone],
						{ vAlign: 1, overflow: "ellipsis" }
					)
				);
				kit.controls.push( {
					id: NOTE_PREFIX + index,
					label: note.entry.name,
					kind: "region",
					rect: r,
					helpText: note.entry.name + ": " + said.text
				} );
				y += ENTRY_HEIGHT;
			} );
			y = top + leftHeight - BUTTON_HEIGHT;
			kit.button(
				REMOVE_ID,
				"Remove",
				right,
				y,
				HALF_BUTTON,
				!editable || picked < 0 || picked >= entries.length
			);
			kit.button(
				REMOVE_ALL_ID,
				"Remove all",
				right + HALF_BUTTON + SLOT_GAP,
				y,
				HALF_BUTTON,
				!editable || !entries.length && !notes.length
			);

			if ( !usable ) kit.rect( [ px + 10, top - GAP / 2, WIDTH - 20, leftHeight + GAP ], SHADE );
			if ( asked && editable ) paintAsk( kit, [ px, py, WIDTH, height ], words );
			kit.endWindow( mark, "auto-alchemy" );
		}
	};

	/*
	================
	paintAsk

	The question about stones with assimilation, over the window.
	================
	*/
	function paintAsk(
		kit: ClassicMenuKit,
		over: UiRect,
		words: ( value: string, r: UiRect, color: UiQuad["color"], hAlign?: number ) => void
	) {
		const height = GAP + ASK_LINES.length * LABEL + GAP + BUTTON_HEIGHT + GAP;
		const x = over[0] + Math.round( (over[2] - ASK_WIDTH) / 2 ), y = over[1] + Math.round( (over[3] - height) / 2 );
		const r: UiRect = [ x, y, ASK_WIDTH, height ];
		kit.rect( over, SHADE );
		kit.rect( [ x - 1, y - 1, ASK_WIDTH + 2, height + 2 ], EDGE );
		kit.rect( r, PANEL_FILL );
		// Nothing under the question can be clicked while it is open.
		kit.controls.push( { id: PANE_ID + "-ask", label: "Auto Alchemy question", kind: "region", rect: over } );
		ASK_LINES.forEach( ( line, index ) =>
			words( line, [ x, y + GAP + index * LABEL, ASK_WIDTH, LABEL ], index ? kit.white : TONES.warn, 1 )
		);
		const at = y + height - GAP - BUTTON_HEIGHT, middle = x + ASK_WIDTH / 2;
		kit.button( ASK_YES_ID, "Start", middle - ASK_BUTTON - SLOT_GAP / 2, at, ASK_BUTTON, false );
		kit.button( ASK_NO_ID, "Cancel", middle + SLOT_GAP / 2, at, ASK_BUTTON, false );
	}
}
