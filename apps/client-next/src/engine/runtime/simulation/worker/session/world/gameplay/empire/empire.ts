/*
===========================================================================

empire.ts - the Empire's lane: the window the server opens, the player's requests

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The lane of the two
frames the server sends and the one request the client makes; what is in
them, and how a body is read, is empire-wire.ts. The frame that tells of
a changed inventory item (0x3FF1, after a suit level or a turn of the wheel) is not
this lane's: the inventory owns its items and reads it (inventory.ts).

A state with open set opens the window; one without only refreshes a
window that is open, and is dropped when none is. This lane holds the open
window and nothing else: it is shut by the player's word (close) or by the
session's end, never by a teleport.

A route's path is sent only with a state that opens. The lane keeps every
path it was sent, by town, destination and route, and gives it to the
later states that leave it out. An option may also carry ferries, the
places of its path a ferry lands at; a server that does not send it leaves
every stretch drawn as walked.

A transport names the item whose picture stands for it by codename; the
lane asks the inventory's item references for that item's icon when the
state arrives and again whenever the references change (repicture), so a
reference sent just before or after the window is picked up and the
window draws the item like any other. A picture once known is kept: a
transport's picture is forgotten only with the session.

Activating a board sends operation 4 in place of the game's own NPC
select: the server answers with a state that opens the window, or with
nothing when the board is out of reach. No native talk menu is asked for,
so no selection waits for an answer.

0x3FEF lists the player's own caravans that are under way, for the world
map and the status list. The server sends it every few seconds while he
has any and once with an empty list when the last one ended. It is kept
through teleports and dropped at the session's end.

===========================================================================
*/
import {
	EMPIRE_CLOSE,
	EMPIRE_HARVEST,
	EMPIRE_HIRE,
	EMPIRE_HIRE_FIELD,
	EMPIRE_IMPROVE,
	EMPIRE_IMPROVE_TRANSPORT,
	EMPIRE_OPEN,
	EMPIRE_REFRESH,
	EMPIRE_REFRESH_MS,
	EMPIRE_SEND,
	EMPIRE_SUIT_LEVEL,
	EMPIRE_WHEEL_OPERATIONS,
	EMPIRE_WHEEL_TURNS,
	type EmpireCommand,
	type EmpireMarks,
	type EmpireState,
	type EmpireTransport,
	type EmpireWheelOperation,
	empireWheelTurnOpen,
	empireWorkerOnRoad
} from "@/engine/contracts/empire";
import type { WireFrame } from "@/engine/contracts/network";
import {
	type DecodedState,
	decodeEmpireMarks,
	decodeEmpireState,
	MAX_GID,
	OP_EMPIRE_MARKS,
	OP_EMPIRE_REQUEST,
	OP_EMPIRE_STATE,
	TRACKS
} from "./empire-wire";

// The frames' opcodes and readers are the wire's; the lane's users take
// them from here.
export { decodeEmpireMarks, decodeEmpireState, OP_EMPIRE_MARKS, OP_EMPIRE_REQUEST, OP_EMPIRE_STATE };

/*
================
ItemPicture

The icon of the item with a codename, as the item references name it;
undefined when the client knows no such item.
================
*/
export type ItemPicture = ( codename: string ) => string | undefined;

/*
================
empireOpenFrame

The request that opens the window of the board with this gid: u8 4, then
the gid.
================
*/
export function empireOpenFrame( gid: number ): WireFrame {
	if ( !Number.isInteger( gid ) || gid <= 0 || gid > MAX_GID ) throw new Error( "Invalid empire board" );
	const payload = new Uint8Array( 5 );
	payload[0] = EMPIRE_OPEN;
	new DataView( payload.buffer ).setUint32( 1, gid, true );
	return { opcode: OP_EMPIRE_REQUEST, payload };
}

/*
================
u32Frame

A request of one operation byte, a dword and the bytes after it.
================
*/
function u32Frame( head: readonly number[], dword: number, tail: readonly number[] ): WireFrame {
	const payload = new Uint8Array( head.length + 4 + tail.length );
	payload.set( head );
	new DataView( payload.buffer ).setUint32( head.length, dword, true );
	payload.set( tail, head.length + 4 );
	return { opcode: OP_EMPIRE_REQUEST, payload };
}

/*
================
createEmpire
================
*/
export function createEmpire() {
	let state: EmpireState | null = null;
	let opened = 0, sequence = 0;
	// The player's caravans under way; null while he has none.
	let marks: EmpireMarks | null = null;
	let marksSequence = 0;
	// When the lists were last asked for or the window was opened.
	let askedAt = 0;
	// Every path the server sent this session, by town, destination and
	// route: a refresh leaves them out.
	const paths = new Map<string, { readonly path: readonly number[]; readonly ferries: readonly number[]; }>();
	// Every picture the references named this session, by the item's
	// codename: a bootstrap that forgets a reference does not blank it.
	const pictures = new Map<string, string>();

	/*
	================
	pictureOf

	The picture of the item with a codename: what the references say now,
	else what they said earlier this session, else "".
	================
	*/
	function pictureOf( codename: string, picture: ItemPicture | undefined ): string {
		const known = picture?.( codename );
		if ( known ) pictures.set( codename, known );
		return known || pictures.get( codename ) || "";
	}

	/*
	================
	complete

	A decoded body as the window is published: every option with the path
	it was sent now or earlier, every transport with its item's picture.
	================
	*/
	function complete(
		window: Omit<DecodedState, "open">,
		picture: ItemPicture | undefined
	): Omit<EmpireState, "opened" | "sequence"> {
		const pictured = <Transport extends EmpireTransport>( transport: Transport ): Transport => ({
			...transport,
			picture: pictureOf( transport.icon, picture )
		});
		return {
			...window,
			workers: window.workers.map( worker => ({
				...worker,
				transport: pictured( worker.transport ),
				nextTransport: worker.nextTransport && pictured( worker.nextTransport )
			}) ),
			routes: window.routes.map( route => ({
				...route,
				options: route.options.map( option => {
					const key = window.town + "|" + route.id + "|" + option.variant;
					if ( option.path && option.ferries ) {
						paths.set( key, { path: option.path, ferries: option.ferries } );
					}
					const kept = paths.get( key );
					return { ...option, path: kept?.path ?? [], ferries: kept?.ferries ?? [] };
				} )
			}) )
		};
	}

	/*
	================
	send

	The frame that sends a worker with a caravan of a size on a route to a
	town, or null when the open window offers no such caravan: the worker
	is not idle or stands in another town, the route does not quote the
	size, or his transport does not carry it. The server would refuse it.
	================
	*/
	function send( town: number, stars: number, variant: number, worker: number ): WireFrame | null {
		const leader = state?.workers.find( row => row.id === worker );
		const option = state?.routes.find( row => row.id === town )?.options.find( row => row.variant === variant );
		if ( !leader || leader.state !== "idle" || !leader.here || stars > leader.maxStars ) return null;
		if ( !option?.quotes.some( quote => quote.stars === stars ) ) return null;
		return u32Frame( [ EMPIRE_SEND, town, stars, variant ], worker, [] );
	}

	/*
	================
	hire

	The frame that hires the account's next worker, or null when the open
	window offers none.
	================
	*/
	function hire(): WireFrame | null {
		return state?.hire ? { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( EMPIRE_HIRE ) } : null;
	}

	/*
	================
	hireField

	The frame that hires the town's next field worker, or null when the
	open window offers none.
	================
	*/
	function hireField(): WireFrame | null {
		const field = state?.field;
		if ( !field || field.hireCost <= 0 || field.workers >= field.max ) return null;
		return { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( EMPIRE_HIRE_FIELD ) };
	}

	/*
	================
	harvest

	The frame that sells the fields' store to the town's market, or null
	when the market buys nothing now: the store is empty, or the market is
	full (the server's figure, EmpireField sells).
	================
	*/
	function harvest(): WireFrame | null {
		const field = state?.field;
		if ( !field || field.sells <= 0 ) return null;
		return { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( EMPIRE_HARVEST ) };
	}

	/*
	================
	suitLevel

	The frame of one attempt at the next level of a stat of the job suit,
	named by its place in the window's list, or null when the open window
	offers none: no suit lies in the inventory, or the stat is at its last
	level.
	================
	*/
	function suitLevel( stat: number ): WireFrame | null {
		const suit = state?.suit, row = suit?.stats[stat];
		if ( !suit?.item || !row || row.level >= row.max ) return null;
		return { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( EMPIRE_SUIT_LEVEL, stat ) };
	}

	/*
	================
	wheelTurn

	The frame of one of the wheel's three turns, named by its operation, or
	null when the open window offers no such turn: there is no wheel, no
	suit lies in the inventory, the suit has no room for one more bonus, or
	it carries none whose values or place could be rolled anew.
	================
	*/
	function wheelTurn( operation: EmpireWheelOperation ): WireFrame | null {
		const suit = state?.suit, turn = EMPIRE_WHEEL_TURNS.find( row => EMPIRE_WHEEL_OPERATIONS[row] === operation );
		if ( !suit?.item || !suit.wheel || !turn || !empireWheelTurnOpen( suit.wheel, turn ) ) return null;
		return { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( operation ) };
	}

	/*
	================
	improve

	The frame that improves a worker: what is 0 for his transport, else a
	track's place plus one. Null when the open window offers no such step:
	he leads the best transport, the track is at its last level, or he has
	a running caravan, and the server improves no worker on the road.
	================
	*/
	function improve( worker: number, what: number ): WireFrame | null {
		const trained = state?.workers.find( row => row.id === worker );
		if ( !trained || empireWorkerOnRoad( trained ) ) return null;
		if ( what === EMPIRE_IMPROVE_TRANSPORT ) {
			if ( !trained.nextTransport ) return null;
		} else {
			const upgrade = trained.upgrades.find( row => row.track === TRACKS[what - 1] );
			if ( !upgrade || upgrade.level >= upgrade.max || upgrade.nextCost <= 0 ) return null;
		}
		return u32Frame( [ EMPIRE_IMPROVE ], worker, [ what ] );
	}

	/*
	================
	refresh

	The frame that asks for the lists again, or null while no window is
	open or the last asking is less than EMPIRE_REFRESH_MS ago.
	================
	*/
	function refresh( now: number ): WireFrame | null {
		if ( !state || now >= askedAt && now - askedAt < EMPIRE_REFRESH_MS ) return null;
		askedAt = now;
		return { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( EMPIRE_REFRESH ) };
	}

	/*
	================
	close

	The player closed the window: it is shut here at once, and the frame
	tells the server. Null when none was open.
	================
	*/
	function close(): WireFrame | null {
		if ( !state ) return null;
		state = null;
		return { opcode: OP_EMPIRE_REQUEST, payload: Uint8Array.of( EMPIRE_CLOSE ) };
	}

	return {
		/*
		================
		receive

		Consumes a window's state or the caravans' marks; false for any
		other opcode. An empty list of marks ends them. now is the
		worker's clock, which the next refresh is counted from; picture
		names an item's icon by its codename. A state that does not open
		is dropped while no window is open: the player closed it, and an
		answer on the way must not bring it back.
		================
		*/
		receive( frame: WireFrame, now: number, picture?: ItemPicture ): boolean {
			if ( frame.opcode === OP_EMPIRE_MARKS ) {
				const caravans = decodeEmpireMarks( frame.payload );
				marks = caravans.length ? { caravans, sequence: ++marksSequence } : null;
				return true;
			}
			if ( frame.opcode !== OP_EMPIRE_STATE ) return false;
			const { open, ...window } = decodeEmpireState( frame.payload );
			if ( !state ) {
				if ( !open ) return true;
				opened++;
				askedAt = now;
			}
			state = { ...complete( window, picture ), opened, sequence: ++sequence };
			return true;
		},
		/*
		================
		repicture

		The item references changed: every transport of the open window is
		asked for its picture again. True when one changed; the window is
		then a new state, so the display draws it anew.
		================
		*/
		repicture( picture: ItemPicture | undefined ): boolean {
			if ( !state ) return false;
			let changed = false;
			const pictured = <Transport extends EmpireTransport>( transport: Transport ): Transport => {
				const known = pictureOf( transport.icon, picture );
				if ( known === transport.picture ) return transport;
				changed = true;
				return { ...transport, picture: known };
			};
			const workers = state.workers.map( worker => ({
				...worker,
				transport: pictured( worker.transport ),
				nextTransport: worker.nextTransport && pictured( worker.nextTransport )
			}) );
			if ( changed ) state = { ...state, workers, sequence: ++sequence };
			return changed;
		},
		state: () => state,
		marks: () => marks,
		/*
		================
		open

		The player activated the board with this gid: the request that
		opens its window.
		================
		*/
		open: empireOpenFrame,
		send,
		hire,
		hireField,
		harvest,
		improve,
		suitLevel,
		wheelTurn,
		refresh,
		close,
		/*
		================
		request

		The frame of one request of the window, or null when it is not to be
		sent. now is the worker's clock.
		================
		*/
		request( command: EmpireCommand, now: number ): WireFrame | null {
			if ( command.operation === EMPIRE_SEND ) {
				return send( command.town, command.stars, command.variant, command.worker );
			}
			if ( command.operation === EMPIRE_HIRE ) return hire();
			if ( command.operation === EMPIRE_HIRE_FIELD ) return hireField();
			if ( command.operation === EMPIRE_HARVEST ) return harvest();
			if ( command.operation === EMPIRE_IMPROVE ) return improve( command.worker, command.what );
			if ( command.operation === EMPIRE_SUIT_LEVEL ) return suitLevel( command.stat );
			if ( command.operation === EMPIRE_REFRESH ) return refresh( now );
			if ( command.operation === EMPIRE_CLOSE ) return close();
			if ( Object.values( EMPIRE_WHEEL_OPERATIONS ).includes( command.operation ) ) {
				return wheelTurn( command.operation );
			}
			throw new Error( "Invalid empire request" );
		},
		/*
		================
		clear
		================
		*/
		clear() {
			state = null;
			marks = null;
			askedAt = 0;
			paths.clear();
			pictures.clear();
		}
	};
}
