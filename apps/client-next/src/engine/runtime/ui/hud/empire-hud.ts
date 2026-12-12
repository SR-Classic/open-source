/*
===========================================================================

empire-hud.ts - the Empire window: the player's workers and their caravans

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The original has no
such window. While the worker publishes one (0x3FEE, contracts/empire.ts)
ui.ts paints it through this module, which has empire-window.ts draw it:
one frame with its tabs (Workers, Send caravan, History, and where the
server has them Market, Wanted and Suit) and the server's line under them.

The server alone decides what anything costs and whether it happens; the
window only shows what it was sent and asks. Every text is written out in
full and wrapped, never cut short. The Workers tab lists the workers
beside the card of one of them; a press on a worker's plate shows his card,
and nothing there is paged.

This module owns what the player chose (the tab, the worker whose card the
Workers tab shows, the Send tab's worker, town, route and load, and how far
a workers' list too long for the screen is scrolled), which visit he
closed, where the window was last painted, the gold the player
carried then (the Suit tab's tooltips name what he is short of), and when
the lists were last asked for: while the window is open it asks again
every few seconds, on the worker's clock. ui.ts keeps only the hooks: clicks, the
wheel, Escape, the published state and the paint call.

While the player has caravans under way (0x3FEF, EmpireMarks) their
status stands at the screen's left edge without a box, one plain line
per caravan over a light shadow (empire-layout.ts):

	Worker 1: caravan to Donwhang, on the road, about 9 min
	Worker 2: caravan to Hotan, waits for a free place on the road

Over the lines stands a small Empire button that shows or hides them
; ui.ts paints both before any window, so a window
covers them. This module owns whether they are shown, and remembers
which list was drawn last, so ui.ts redraws when the server sent a new
one.

What a worker's next step changes is said by the game's own tooltip: ui.ts
asks tooltip for the rows of the control under the pointer, an improve
button or the row or panel it lies on, and draws them as it draws an
item's. The purse of Empire coins, the Fields card with its two buttons,
the plate that hires the next worker, the rows of the Suit tab and the buttons
of the wheel's three turns have their tooltips the same way; the suit in
that tab's head is an item of the inventory, and the game's own item
tooltip answers it (tooltip-target.ts).

===========================================================================
*/
import {
	EMPIRE_CLOSE,
	EMPIRE_HARVEST,
	EMPIRE_HIRE,
	EMPIRE_HIRE_FIELD,
	EMPIRE_IMPROVE,
	EMPIRE_REFRESH,
	EMPIRE_REFRESH_MS,
	EMPIRE_SEND,
	EMPIRE_SUIT_LEVEL,
	EMPIRE_WHEEL_OPERATIONS,
	EMPIRE_WHEEL_TURNS,
	type EmpireCommand,
	type EmpireImprovement,
	type EmpireMarks,
	type EmpireState,
	empireWorkerOnRoad
} from "@/engine/contracts/empire";
import type { UiRect } from "@/engine/contracts/ui";
import type { ClassicMenuKit } from "@/engine/foundation/ui/classic-menu-layout";
import {
	empireNote,
	empireOnRoadTooltip,
	empirePurseTooltip,
	empireTransportTooltip,
	empireUpgradeTooltip
} from "@/engine/foundation/ui/empire-layout";
import {
	empireFieldStoreTooltip,
	empireFieldTooltip,
	empireFieldWords
} from "@/engine/foundation/ui/empire-market-layout";
import {
	empireSuitShown,
	empireSuitTooltip,
	type EmpireWheelOffer,
	empireWheelOffer
} from "@/engine/foundation/ui/empire-suit-layout";
import type { TooltipRow } from "@/engine/foundation/ui/tooltip-rows";
import {
	EMPIRE_CLOSE_ID,
	EMPIRE_COINS_ID,
	EMPIRE_FIELD_HIRE_ID,
	EMPIRE_FIELD_SELL_ID,
	EMPIRE_FIELD_TIP_ID,
	EMPIRE_HIRE_ID,
	EMPIRE_HIRE_LINE,
	EMPIRE_IMPROVE_PREFIX,
	EMPIRE_OPTION_PREFIX,
	EMPIRE_PREFIX,
	EMPIRE_ROSTER_PREFIX,
	EMPIRE_ROUTE_PREFIX,
	EMPIRE_SEND_ID,
	EMPIRE_STARS_PREFIX,
	EMPIRE_SUIT_LEVEL_PREFIX,
	EMPIRE_SUIT_TIP_PREFIX,
	EMPIRE_TAB_PREFIX,
	EMPIRE_TIP_PREFIX,
	EMPIRE_TRACK_ORDER,
	EMPIRE_WHEEL_PREFIX,
	EMPIRE_STATUS_BUTTON_ID,
	EMPIRE_WORKER_PREFIX,
	type EmpireArt,
	type EmpireBag,
	type EmpireChoice,
	empireQuoteAllowed,
	type EmpireTab,
	empireTabs,
	type EmpireStatusPen,
	paintEmpireStatus,
	paintEmpireWindow
} from "./empire-window";

// Every control of the window starts with this, so ui.ts routes by prefix.
export { EMPIRE_PREFIX };

const CLOSE_COMMAND = { kind: "empire", operation: EMPIRE_CLOSE } as const;
const REFRESH_COMMAND = { kind: "empire", operation: EMPIRE_REFRESH } as const;
const HIRE_COMMAND = { kind: "empire", operation: EMPIRE_HIRE } as const;
const HIRE_FIELD_COMMAND = { kind: "empire", operation: EMPIRE_HIRE_FIELD } as const;
const HARVEST_COMMAND = { kind: "empire", operation: EMPIRE_HARVEST } as const;

/*
================
createEmpireHud
================
*/
export function createEmpireHud() {
	// The tab that is shown.
	let tab: EmpireTab = "workers";
	// The Send tab's choice: the worker's id, the town's id, the route's
	// variant and the load's stars; while the window lists no such thing,
	// its first one is shown instead.
	let worker = 0, route = -1, variant = -1, stars = 0;
	// The worker whose card the Workers tab shows, by his id; 0 while the
	// player chose none, and then the tab's own first choice is shown and
	// becomes this at the next paint, so a refresh does not move it.
	let picked = 0;
	// The first plate a workers' list too long for the screen shows, and
	// the most it may be.
	let scroll = 0, scrollMost = 0;
	// Where the window was last painted, for the wheel; null while it is shut.
	let painted: UiRect | null = null;
	// seenOpened: the visit the choice belongs to. closedOpened: the visit
	// the player closed, hidden until the worker has shut it too.
	let seenOpened = 0, closedOpened = 0;
	// seenSequence: the last state that was drawn from.
	let seenSequence = 0;
	// When the lists were last asked for, on the worker's clock.
	let askedAt = 0;
	// The last list of the player's caravans the status was drawn from, and
	// whether the Empire button shows the lines.
	let seenMarks = 0;
	let statusShown = true;
	// The gold the player carried when the window was last painted; null
	// while that is not known.
	let carried: number | null = null;

	/*
	================
	visible
	================
	*/
	function visible( empire: EmpireState | null | undefined ): empire is EmpireState {
		return !!empire && empire.opened !== closedOpened;
	}

	/*
	================
	forget

	A new visit starts on the Workers tab with the first of everything.
	================
	*/
	function forget() {
		tab = "workers";
		worker =
			picked =
				0;
		route =
			variant =
				-1;
		stars =
			scroll =
			scrollMost =
				0;
	}

	/*
	================
	choice

	What the Send tab shows now (EmpireChoice). Only a worker that is idle
	and stands in this town leads a caravan from here.
	================
	*/
	function choice( empire: EmpireState ): EmpireChoice {
		const free = ( row: EmpireState["workers"][number] ) => row.state === "idle" && row.here;
		const picked = empire.workers.find( row => row.id === worker );
		const leader = (picked && free( picked ) ? picked : empire.workers.find( free )) ?? null;
		const figures = leader ?? picked ?? empire.workers[0] ?? null;
		const town = empire.routes.find( row => row.id === route ) ?? empire.routes[0] ?? null;
		const option = town?.options.find( row => row.variant === variant ) ?? town?.options[0] ?? null;
		const allowed = option?.quotes.filter( quote => empireQuoteAllowed( quote, figures ) ) ?? [];
		return {
			leader,
			figures,
			route: town,
			option,
			quote: allowed.find( quote => quote.stars === stars ) ?? allowed[0] ?? null
		};
	}

	/*
	================
	pin

	What is shown becomes what is chosen, so a refresh that lists the
	workers or the towns in another order does not move the choice.
	================
	*/
	function pin( empire: EmpireState ) {
		const shown = choice( empire );
		worker = shown.figures?.id ?? 0;
		route = shown.route?.id ?? -1;
		variant = shown.option?.variant ?? -1;
		stars = shown.quote?.stars ?? 0;
	}

	/*
	================
	shut

	The player closed the window; the word for the server, or null when
	none was open.
	================
	*/
	function shut( empire: EmpireState | null | undefined ): EmpireCommand | null {
		if ( !visible( empire ) ) return null;
		closedOpened = empire.opened;
		painted = null;
		return CLOSE_COMMAND;
	}

	/*
	================
	improvement

	The request of an improve button: its id names the worker and what is
	improved. Null for an id that names neither, and for a worker with a
	running caravan: the server improves none, and his buttons are greyed.
	================
	*/
	function improvement( id: string, empire: EmpireState ): EmpireCommand | null {
		const [who, what] = id.slice( EMPIRE_IMPROVE_PREFIX.length ).split( ":" ).map( Number );
		if ( !Number.isInteger( who ) || !Number.isInteger( what ) || what! < 0 || what! > EMPIRE_TRACK_ORDER.length ) {
			return null;
		}
		const row = empire.workers.find( entry => entry.id === who );
		if ( row && empireWorkerOnRoad( row ) ) return null;
		return { kind: "empire", operation: EMPIRE_IMPROVE, worker: who!, what: what as EmpireImprovement };
	}

	/*
	================
	suitStat

	The stat of the job suit a control of the Suit tab names after its
	prefix, by its place in the window's list; -1 for a control that names
	none the window has.
	================
	*/
	function suitStat( id: string, prefix: string, empire: EmpireState ): number {
		const place = Number( id.slice( prefix.length ) );
		return Number.isInteger( place ) && empire.suit?.stats[place] ? place : -1;
	}

	/*
	================
	suitLevel

	The request of a stat's Upgrade button: one attempt at its next level.
	Null while no job suit lies in the inventory and at the last level.
	================
	*/
	function suitLevel( id: string, empire: EmpireState ): EmpireCommand | null {
		const place = suitStat( id, EMPIRE_SUIT_LEVEL_PREFIX, empire ), row = empire.suit?.stats[place];
		if ( !empire.suit?.item || !row || row.level >= row.max ) return null;
		return { kind: "empire", operation: EMPIRE_SUIT_LEVEL, stat: place };
	}

	/*
	================
	wheelTurn

	The turn of the wheel a button names after its prefix, with what the
	window offers for it now (empireWheelOffer), counted with the gold the
	player carried at the last paint; null for a button that names none
	and on a server without a wheel.
	================
	*/
	function wheelTurn( id: string, empire: EmpireState ): { command: EmpireCommand; offer: EmpireWheelOffer; } | null {
		const turn = EMPIRE_WHEEL_TURNS.find( row => id === EMPIRE_WHEEL_PREFIX + row );
		const offer = turn && empire.suit ? empireWheelOffer( empire.suit, turn, empire.coins, carried ) : null;
		if ( !turn || !offer ) return null;
		return { command: { kind: "empire", operation: EMPIRE_WHEEL_OPERATIONS[turn] }, offer };
	}

	/*
	================
	tooltip

	The tooltip of a worker's next step, for an improve button and for the
	row or panel it lies on: the next transport, or the next level of a
	track; of the purse of Empire coins; of the Fields card, the button that
	sells its store and the one that hires the next field worker; of the
	plate that hires the next worker; of a stat of the job suit, for its
	row and its button; and of a turn of the wheel, which says what the turn
	does or why its button is greyed. An improve button of a worker with a running
	caravan says instead why it is greyed; the row or panel it lies on
	still says what the step would change. Null for any other control, a
	fully upgraded track and the best transport.
	================
	*/
	function tooltip( id: string, empire: EmpireState | null | undefined ): readonly TooltipRow[] | null {
		if ( !visible( empire ) ) return null;
		const suitPrefix = [ EMPIRE_SUIT_LEVEL_PREFIX, EMPIRE_SUIT_TIP_PREFIX ].find( value => id.startsWith( value ) );
		if ( suitPrefix ) {
			const stat = empire.suit?.stats[suitStat( id, suitPrefix, empire )];
			return stat ? empireSuitTooltip( stat, empire.coins, carried ) : null;
		}
		if ( id.startsWith( EMPIRE_WHEEL_PREFIX ) ) return wheelTurn( id, empire )?.offer.tooltip ?? null;
		if ( id === EMPIRE_COINS_ID ) return empire.coins ? empirePurseTooltip( empire.coins ) : null;
		if ( id === EMPIRE_HIRE_ID ) {
			return empire.hire ? empireNote( "Hire worker " + empire.hire.number, [ EMPIRE_HIRE_LINE ] ) : null;
		}
		if ( id === EMPIRE_FIELD_TIP_ID || id === EMPIRE_FIELD_SELL_ID ) {
			return empire.field ? empireFieldStoreTooltip() : null;
		}
		if ( id === EMPIRE_FIELD_HIRE_ID ) return empire.field ? empireFieldTooltip( empire.town, empire.field ) : null;
		const prefix = [ EMPIRE_IMPROVE_PREFIX, EMPIRE_TIP_PREFIX ].find( value => id.startsWith( value ) );
		if ( !prefix ) return null;
		const [who, what] = id.slice( prefix.length ).split( ":" ).map( Number );
		const row = empire.workers.find( entry => entry.id === who );
		if ( !row ) return null;
		const waits = prefix === EMPIRE_IMPROVE_PREFIX && empireWorkerOnRoad( row );
		if ( what === 0 ) {
			const tip = empireTransportTooltip( row, empire.coins );
			return tip && waits ? empireOnRoadTooltip() : tip;
		}
		const upgrade = row.upgrades.find( entry => entry.track === EMPIRE_TRACK_ORDER[what! - 1] );
		const tip = upgrade ? empireUpgradeTooltip( row, upgrade, empire, empire.coins ) : null;
		return tip && waits ? empireOnRoadTooltip() : tip;
	}

	return {
		visible,
		tooltip,
		/*
		================
		choice

		What the Send tab shows for a state (EmpireChoice).
		================
		*/
		choice,
		/*
		================
		tab

		The tab that is shown.
		================
		*/
		tab: () => tab,
		/*
		================
		reconcile

		Follows what the worker publishes. A new visit starts on the Workers
		tab with the first of everything; an open window asks for its lists
		again every EMPIRE_REFRESH_MS. changed says the window is to be drawn
		anew, command is the request to send, if any.
		================
		*/
		reconcile(
			empire: EmpireState | null | undefined,
			now: number
		): { changed: boolean; command: EmpireCommand | null; } {
			if ( !empire ) {
				const changed = seenSequence !== 0;
				forget();
				painted = null;
				seenOpened =
					closedOpened =
					seenSequence =
					askedAt =
						0;
				return { changed, command: null };
			}
			const changed = empire.sequence !== seenSequence;
			seenSequence = empire.sequence;
			if ( empire.opened !== seenOpened ) {
				seenOpened = empire.opened;
				forget();
				askedAt = now;
			}
			if ( !visible( empire ) || now >= askedAt && now - askedAt < EMPIRE_REFRESH_MS ) {
				return { changed, command: null };
			}
			askedAt = now;
			return { changed, command: REFRESH_COMMAND };
		},
		/*
		================
		activate

		A click on one of the window's controls. handled is false for any
		other id. The Send button asks for the caravan that is shown.
		================
		*/
		activate(
			id: string,
			empire: EmpireState | null | undefined
		): { handled: boolean; command: EmpireCommand | null; } {
			if ( !id.startsWith( EMPIRE_PREFIX ) ) return { handled: false, command: null };
			if ( id === EMPIRE_STATUS_BUTTON_ID ) {
				statusShown = !statusShown;
				return { handled: true, command: null };
			}
			if ( id === EMPIRE_CLOSE_ID ) return { handled: true, command: shut( empire ) };
			if ( !visible( empire ) ) return { handled: true, command: null };
			if ( id.startsWith( EMPIRE_TAB_PREFIX ) ) {
				tab = empireTabs( empire ).find( row => row.id === id.slice( EMPIRE_TAB_PREFIX.length ) )?.id ?? tab;
			} else if ( id.startsWith( EMPIRE_ROSTER_PREFIX ) ) {
				// A plate chooses its worker; a plate of none the window lists
				// leaves the choice.
				const who = Number( id.slice( EMPIRE_ROSTER_PREFIX.length ) );
				if ( empire.workers.some( row => row.id === who ) ) picked = who;
			} else if ( id === EMPIRE_HIRE_ID ) {
				return { handled: true, command: empire.hire ? HIRE_COMMAND : null };
			} else if ( id === EMPIRE_FIELD_HIRE_ID || id === EMPIRE_FIELD_SELL_ID ) {
				// The Fields card asks only for what it offers.
				const words = empire.field ? empireFieldWords( empire.field ) : null;
				if ( id === EMPIRE_FIELD_SELL_ID ) {
					return { handled: true, command: words?.sellable ? HARVEST_COMMAND : null };
				}
				return { handled: true, command: words?.hire ? HIRE_FIELD_COMMAND : null };
			} else if ( id.startsWith( EMPIRE_IMPROVE_PREFIX ) ) {
				return { handled: true, command: improvement( id, empire ) };
			} else if ( id.startsWith( EMPIRE_SUIT_LEVEL_PREFIX ) ) {
				return { handled: true, command: suitLevel( id, empire ) };
			} else if ( id.startsWith( EMPIRE_WHEEL_PREFIX ) ) {
				// The wheel asks only for what it offers: a greyed turn sends nothing.
				const turn = wheelTurn( id, empire );
				return { handled: true, command: turn && !turn.offer.disabled ? turn.command : null };
			} else if ( id.startsWith( EMPIRE_WORKER_PREFIX ) ) {
				pin( empire );
				worker = Number( id.slice( EMPIRE_WORKER_PREFIX.length ) );
			} else if ( id.startsWith( EMPIRE_ROUTE_PREFIX ) ) {
				pin( empire );
				route = Number( id.slice( EMPIRE_ROUTE_PREFIX.length ) );
				// Another town has routes of its own: its first one is shown.
				variant = -1;
			} else if ( id.startsWith( EMPIRE_OPTION_PREFIX ) ) {
				pin( empire );
				variant = Number( id.slice( EMPIRE_OPTION_PREFIX.length ) );
			} else if ( id.startsWith( EMPIRE_STARS_PREFIX ) ) {
				pin( empire );
				stars = Number( id.slice( EMPIRE_STARS_PREFIX.length ) );
			} else if ( id === EMPIRE_SEND_ID ) {
				const shown = choice( empire );
				if ( !shown.leader || !shown.route || !shown.option || !shown.quote ) {
					return { handled: true, command: null };
				}
				return {
					handled: true,
					command: {
						kind: "empire",
						operation: EMPIRE_SEND,
						town: shown.route.id,
						stars: shown.quote.stars,
						variant: shown.option.variant,
						worker: shown.leader.id
					}
				};
			}
			return { handled: true, command: null };
		},
		/*
		================
		wheel

		The mouse wheel over the open window: on the Workers tab it moves a
		list too long for the screen by one plate. True when the pointer is
		over the window, so the wheel never also zooms the camera behind it.
		================
		*/
		wheel( x: number, y: number, delta: number ): boolean {
			const r = painted;
			if ( !r || x < r[0] || y < r[1] || x >= r[0] + r[2] || y >= r[1] + r[3] ) return false;
			if ( tab === "workers" ) scroll = Math.max( 0, Math.min( scrollMost, scroll + Math.sign( delta ) ) );
			return true;
		},
		/*
		================
		escape

		Escape closes the window; the word for the server, or null when none
		was open.
		================
		*/
		escape: shut,
		/*
		================
		marksChanged

		Whether the player's caravans under way are another list than the
		one last looked at: the status list is to be drawn anew.
		================
		*/
		marksChanged( marks: EmpireMarks | null | undefined ): boolean {
			const sequence = marks?.sequence ?? 0;
			if ( sequence === seenMarks ) return false;
			seenMarks = sequence;
			return true;
		},
		/*
		================
		paintStatus

		The Empire button and, while it shows them, the status lines of the
		player's caravans under way; nothing while he has none. Painted
		before any window, so a window covers both.
		================
		*/
		paintStatus( pen: EmpireStatusPen, marks: EmpireMarks | null | undefined ) {
			paintEmpireStatus( pen, marks, statusShown );
		},
		/*
		================
		paint

		The window of one visit. Nothing while none is open or the player
		closed this one. Where it was painted and how far its list scrolls
		are remembered for the wheel, and the worker whose card was shown
		stays the chosen one while the window lists him. bag is what the Suit
		tab reads of the player's own: his inventory and his gold.
		================
		*/
		paint( kit: ClassicMenuKit, empire: EmpireState | null | undefined, art?: EmpireArt, bag?: EmpireBag | null ) {
			if ( !visible( empire ) ) {
				painted = null;
				return;
			}
			carried = empire.suit ? empireSuitShown( empire.suit, bag ).gold : null;
			const drawn = paintEmpireWindow( kit, art, { empire, shown: choice( empire ), tab, picked, scroll, bag } );
			painted = drawn.rect;
			picked = drawn.picked;
			scrollMost = drawn.scrollMost;
			scroll = Math.max( 0, Math.min( scroll, scrollMost ) );
		}
	};
}
