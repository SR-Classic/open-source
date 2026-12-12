/*
===========================================================================

ingame-macro-auto-party.ts - the Auto Party tab of the Ingame Macro's window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). Auto Party
looks after the player's party whether a macro runs or not, so this owner
keeps its settings apart from the macro's: in the browser, per server and
character, written on every change, and handed to the worker on every
change and whenever the worker does not hold them (a world just entered).

The tab shows the tick that turns it on, and one of three parts:

	My list    the names it knows, each with a button that removes it, and
	           a box to add one;
	As leader  whether the players of the list are invited, the party such
	           an invitation forms, and the entry in the game's party
	           matching with whose request to join is accepted;
	As member  whose invitation is accepted, and the one leader the player
	           wants.

The window (ingame-macro-hud.ts) draws the frame around it and lends its
own rows, so a combo box here opens and closes as the others do.

===========================================================================
*/
import type {
	IngameMacroAutoParty,
	IngameMacroAutoPartyAccept,
	IngameMacroCommand
} from "@/engine/contracts/ingame-macro";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import { INGAME_MACRO_PREFIX } from "@/engine/foundation/gameplay/ingame-macro";
import {
	defaultIngameMacroAutoParty,
	INGAME_MACRO_AUTO_PARTY_NAME_MAX as NAME_MAX,
	INGAME_MACRO_AUTO_PARTY_NAMES as NAMES,
	ingameMacroAutoParty,
	ingameMacroAutoPartyListed,
	ingameMacroAutoPartyName
} from "@/engine/foundation/gameplay/ingame-macro-auto-party";
import { PARTY_TITLE_MAX_LENGTH } from "@/engine/foundation/gameplay/party-matching";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_IMAGE_ROOT as IMAGE_ROOT,
	CLASSIC_MENU_TONES as TONES,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_BUTTON_HEIGHT as BUTTON_HEIGHT,
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_INNER as INNER,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_ROW as ROW,
	INGAME_MACRO_SLOT_GAP as SLOT_GAP,
	type IngameMacroSettingsRow
} from "@/engine/foundation/ui/ingame-macro-layout";

export const INGAME_MACRO_AUTO_PARTY_PREFIX = INGAME_MACRO_PREFIX + "auto-";
const TOGGLE_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "on";
const SECTION_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "section:";
const REMOVE_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "remove:";
const ADD_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "add";
const NAME_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "name";
const TITLE_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "title";
const MIN_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "min";
const MAX_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "max";
const LEADER_ID = INGAME_MACRO_AUTO_PARTY_PREFIX + "leader";
const INVITE_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "invite:";
const EXP_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "exp:";
const ITEMS_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "items:";
const MEMBER_INVITE_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "member-invite:";
const LISTING_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "listing:";
const REQUESTS_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "requests:";
const PURPOSE_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "purpose:";
const ACCEPT_PREFIX = INGAME_MACRO_AUTO_PARTY_PREFIX + "accept:";

// Where the settings are kept in the browser, followed by the scope.
const STORAGE_PREFIX = "sr-classic:ingame-macro-auto-party:1:";
// The worker is handed the settings again at most this often (ms).
const RESEND_MS = 1000;

const TICK = 16;
const FIELD_WIDTH = 190;
const FIELD_HEIGHT = 20;
const LEVEL_WIDTH = 60;
const REMOVE_WIDTH = 80;
const ADD_WIDTH = 80;
// The rows of the tallest part (As leader): nine settings and a heading.
const BODY_ROWS = 9;
// The three parts share a row of the window.
const SECTION_WIDTH = Math.floor( (INNER - 2 * SLOT_GAP) / 3 );
const LEVEL_DIGITS = 3;
const LEVEL_MAX = 255;

type Section = "list" | "leader" | "member";
const SECTION_WORDS: readonly (readonly [Section, string])[] = [
	[ "list", "My list" ],
	[ "leader", "As leader" ],
	[ "member", "As member" ]
];
const SWITCH_WORDS: readonly (readonly [string, string])[] = [ [ "off", "Off" ], [ "on", "On" ] ];
const SHARE_WORDS: readonly (readonly [string, string])[] = [ [ "off", "Free-for-all" ], [ "on", "Shared" ] ];
const MEMBER_INVITE_WORDS: readonly (readonly [string, string])[] = [ [ "off", "Leader only" ], [ "on", "Allowed" ] ];
const REQUESTS_WORDS: readonly (readonly [IngameMacroAutoPartyAccept, string])[] = [
	[ "none", "Accept none" ],
	[ "list", "My list only" ],
	[ "all", "Everyone" ]
];
const ACCEPT_WORDS: readonly (readonly [IngameMacroAutoPartyAccept, string])[] = [
	[ "none", "From nobody" ],
	[ "list", "My list only" ],
	[ "all", "From everyone" ]
];
// The purposes of a party matching entry, in the game's order.
const PURPOSE_WORDS: readonly (readonly [string, string])[] = [
	[ "0", "Hunting" ],
	[ "1", "Quest" ],
	[ "2", "Trade" ],
	[ "3", "Thief" ]
];

// The height the tab takes under the window's tab buttons.
export const INGAME_MACRO_AUTO_PARTY_HEIGHT = ROW + LABEL + GAP + BUTTON_HEIGHT + GAP + BODY_ROWS * ROW + LABEL;

/*
================
IngameMacroAutoPartyTools

The window's own drawing the tab uses, so both look alike: a line of text
across the window, and a settings row with its combo box.
================
*/
export interface IngameMacroAutoPartyTools {
	readonly line: ( value: string, y: number, color: UiQuad["color"], hAlign?: number ) => void;
	readonly setting: ( row: IngameMacroSettingsRow, y: number ) => void;
}

/*
================
createIngameMacroAutoPartyHud
================
*/
export function createIngameMacroAutoPartyHud( storage: Pick<Storage, "getItem" | "setItem"> | null ) {
	// scope: the server and character the settings belong to ("" outside a world).
	let scope = "", settings: IngameMacroAutoParty = defaultIngameMacroAutoParty();
	let section: Section = "list";
	// What the boxes hold while the player types: the name to add, and the
	// two levels, which become settings only once both are levels in order.
	let name = "", min = "1", max = "1";
	// sentAt: when the worker was last handed the settings.
	let sentAt = -Infinity;

	/*
	================
	word

	The settings as the worker takes them.
	================
	*/
	function word(): IngameMacroCommand {
		return { kind: "ingame-macro", operation: "auto-party", autoParty: settings };
	}

	/*
	================
	changed

	Keeps the checked settings, writes them to the browser and hands them
	to the worker. Settings the check left as they were change nothing.
	================
	*/
	function changed( raw: unknown, now: number ): IngameMacroCommand | null {
		const next = ingameMacroAutoParty( raw );
		if ( JSON.stringify( next ) === JSON.stringify( settings ) ) return null;
		settings = next;
		try {
			if ( scope ) storage?.setItem( STORAGE_PREFIX + scope, JSON.stringify( next ) );
		} catch { /* Browser storage can be unavailable; this session still works. */ }
		sentAt = now;
		return word();
	}

	return {
		/*
		================
		sync

		Follows the character: another scope reads that character's settings.
		================
		*/
		sync( nextScope: string ) {
			if ( scope === nextScope ) return;
			scope = nextScope;
			settings = defaultIngameMacroAutoParty();
			try {
				const raw = scope ? storage?.getItem( STORAGE_PREFIX + scope ) : null;
				if ( raw ) settings = ingameMacroAutoParty( JSON.parse( raw ) );
			} catch {
				settings = defaultIngameMacroAutoParty();
			}
			name = "";
			min = String( settings.min );
			max = String( settings.max );
			sentAt = -Infinity;
		},
		/*
		================
		pending

		The settings for a worker that does not hold them: after a world
		entry it knows nothing of them, which shows in what it publishes
		(workerOn). Asked every frame, it answers once a second at most.
		================
		*/
		pending( workerOn: boolean, now: number ): IngameMacroCommand | null {
			if ( !scope || settings.on === workerOn || now - sentAt < RESEND_MS ) return null;
			sentAt = now;
			return word();
		},
		settings: () => settings,
		shown: () => ({ section, name, min, max }),
		/*
		================
		activate

		A click on one of the tab's controls: the word to the worker it
		leads to, or null.
		================
		*/
		activate( id: string, now: number ): IngameMacroCommand | null {
			const on = ( prefix: string ) => id.slice( prefix.length ) === "on";
			if ( id === TOGGLE_ID ) return changed( { ...settings, on: !settings.on }, now );
			if ( id.startsWith( SECTION_PREFIX ) ) {
				section = SECTION_WORDS.find( row => row[0] === id.slice( SECTION_PREFIX.length ) )?.[0] ?? section;
				return null;
			}
			if ( id.startsWith( REMOVE_PREFIX ) ) {
				const index = Number( id.slice( REMOVE_PREFIX.length ) );
				return changed( { ...settings, names: settings.names.filter( ( _, at ) => at !== index ) }, now );
			}
			if ( id === ADD_ID ) {
				const added = ingameMacroAutoPartyName( name );
				if ( !added ) return null;
				name = "";
				// The check drops a name already there and one past the last place.
				return changed( { ...settings, names: [ ...settings.names, added ] }, now );
			}
			if ( id.startsWith( INVITE_PREFIX ) ) return changed( { ...settings, invite: on( INVITE_PREFIX ) }, now );
			if ( id.startsWith( EXP_PREFIX ) ) return changed( { ...settings, expShare: on( EXP_PREFIX ) }, now );
			if ( id.startsWith( ITEMS_PREFIX ) ) return changed( { ...settings, itemShare: on( ITEMS_PREFIX ) }, now );
			if ( id.startsWith( MEMBER_INVITE_PREFIX ) ) {
				return changed( { ...settings, memberInvite: on( MEMBER_INVITE_PREFIX ) }, now );
			}
			if ( id.startsWith( LISTING_PREFIX ) ) {
				return changed( { ...settings, listing: on( LISTING_PREFIX ) }, now );
			}
			if ( id.startsWith( REQUESTS_PREFIX ) ) {
				return changed( { ...settings, requests: id.slice( REQUESTS_PREFIX.length ) }, now );
			}
			if ( id.startsWith( PURPOSE_PREFIX ) ) {
				return changed( { ...settings, purpose: Number( id.slice( PURPOSE_PREFIX.length ) ) }, now );
			}
			if ( id.startsWith( ACCEPT_PREFIX ) ) {
				return changed( { ...settings, accept: id.slice( ACCEPT_PREFIX.length ) }, now );
			}
			return null;
		},
		/*
		================
		type

		What the player typed into one of the tab's boxes. handled is false
		for any other box.
		================
		*/
		type( id: string, value: string, now: number ): { handled: boolean; command: IngameMacroCommand | null; } {
			if ( !id.startsWith( INGAME_MACRO_AUTO_PARTY_PREFIX ) ) return { handled: false, command: null };
			let command: IngameMacroCommand | null = null;
			if ( id === NAME_ID ) name = ingameMacroAutoPartyName( value );
			else if ( id === TITLE_ID ) command = changed( { ...settings, title: value }, now );
			else if ( id === LEADER_ID ) command = changed( { ...settings, leader: value }, now );
			else if ( id === MIN_ID || id === MAX_ID ) {
				const digits = value.replace( /\D/g, "" ).slice( 0, LEVEL_DIGITS );
				if ( id === MIN_ID ) min = digits;
				else max = digits;
				const from = Number( min ), to = Number( max );
				if ( from >= 1 && to <= LEVEL_MAX && from <= to ) {
					command = changed( { ...settings, min: from, max: to }, now );
				}
			}
			return { handled: true, command };
		},
		/*
		================
		paint

		Draws the tab from (left, top) down.
		================
		*/
		paint( kit: ClassicMenuKit, at: readonly [number, number], tools: IngameMacroAutoPartyTools ) {
			const [left, top] = at;
			let y = top;
			/*
			================
			field

			One row with a box to type into at its right: the row's name, and
			the box with what it holds.
			================
			*/
			const field = ( id: string, label: string, value: string, y: number, maxLength: number ) => {
				const words: UiRect = [ left, y, INNER - FIELD_WIDTH - SLOT_GAP, FIELD_HEIGHT ];
				kit.quads.push( ...kit.textQuads( label, words, words, kit.white, { vAlign: 1 } ) );
				kit.editBox(
					[ left + INNER - FIELD_WIDTH, y, FIELD_WIDTH, FIELD_HEIGHT ],
					id,
					label,
					value,
					maxLength
				);
			};
			const choice = (
				key: string,
				name: string,
				prefix: string,
				options: IngameMacroSettingsRow["options"],
				chosen: string,
				y: number
			) => tools.setting( { key: "auto-" + key, name, prefix, options, chosen }, y );
			const flag = ( value: boolean ) => value ? "on" : "off";

			// The tick, and what it means.
			const tick: UiRect = [ left, y + Math.round( (ROW - TICK) / 2 ), TICK, TICK ];
			kit.image(
				tick,
				IMAGE_ROOT + "interface/ifcommon/com_checkbutton_" + (settings.on ? "on" : "off") + ".png"
			);
			const caption: UiRect = [ left + TICK + SLOT_GAP, y, INNER - TICK - SLOT_GAP, ROW ];
			kit.quads.push( ...kit.textQuads( "Auto Party", caption, caption, kit.white, { vAlign: 1 } ) );
			kit.quads.push(
				...kit.textQuads( settings.on ? "ON" : "OFF", caption, caption, settings.on ? TONES.good : DIM, {
					hAlign: 2,
					vAlign: 1
				} )
			);
			kit.controls.push( {
				id: TOGGLE_ID,
				label: "Auto Party",
				kind: "button",
				rect: [ left, y, INNER, ROW ],
				selected: settings.on
			} );
			y += ROW;
			tools.line( "Looks after your party every 5 seconds, also in town and without a macro.", y, DIM );
			y += LABEL + GAP;
			SECTION_WORDS.forEach( ( [value, words], index ) => {
				kit.button(
					SECTION_PREFIX + value,
					value === "list" ? words + " (" + settings.names.length + "/" + NAMES + ")" : words,
					left + index * (SECTION_WIDTH + SLOT_GAP),
					y,
					SECTION_WIDTH,
					false,
					value === section
				);
			} );
			y += BUTTON_HEIGHT + GAP;

			if ( section === "list" ) {
				tools.line( "Players Auto Party knows", y, GOLD );
				y += LABEL;
				for ( let index = 0; index < NAMES; index++ ) {
					const listed = settings.names[index];
					const row: UiRect = [ left, y, INNER - REMOVE_WIDTH - SLOT_GAP, BUTTON_HEIGHT ];
					kit.quads.push(
						...kit.textQuads(
							(index + 1) + ".  " + (listed ?? "-"),
							row,
							row,
							listed ? kit.white : DIM,
							{ vAlign: 1 }
						)
					);
					if ( listed ) {
						kit.button(
							REMOVE_PREFIX + index,
							"Remove",
							left + INNER - REMOVE_WIDTH,
							y,
							REMOVE_WIDTH,
							false
						);
					}
					y += ROW;
				}
				const full = settings.names.length >= NAMES;
				const typed = ingameMacroAutoPartyName( name );
				kit.editBox(
					[
						left,
						y + Math.round( (BUTTON_HEIGHT - FIELD_HEIGHT) / 2 ),
						INNER - ADD_WIDTH - SLOT_GAP,
						FIELD_HEIGHT
					],
					NAME_ID,
					"Character name",
					name,
					NAME_MAX
				);
				kit.button(
					ADD_ID,
					"Add",
					left + INNER - ADD_WIDTH,
					y,
					ADD_WIDTH,
					full || !typed || ingameMacroAutoPartyListed( settings.names, typed )
				);
			} else if ( section === "leader" ) {
				choice( "invite", "Invite my list when near", INVITE_PREFIX, SWITCH_WORDS, flag( settings.invite ), y );
				y += ROW;
				choice( "exp", "EXP", EXP_PREFIX, SHARE_WORDS, flag( settings.expShare ), y );
				y += ROW;
				choice( "items", "Items", ITEMS_PREFIX, SHARE_WORDS, flag( settings.itemShare ), y );
				y += ROW;
				choice(
					"member-invite",
					"Invitations by members",
					MEMBER_INVITE_PREFIX,
					MEMBER_INVITE_WORDS,
					flag( settings.memberInvite ),
					y
				);
				y += ROW;
				tools.line( "Party matching", y, GOLD );
				y += LABEL;
				choice( "listing", "Keep an entry", LISTING_PREFIX, SWITCH_WORDS, flag( settings.listing ), y );
				y += ROW;
				choice( "requests", "Requests to join", REQUESTS_PREFIX, REQUESTS_WORDS, settings.requests, y );
				y += ROW;
				choice( "purpose", "Purpose", PURPOSE_PREFIX, PURPOSE_WORDS, String( settings.purpose ), y );
				y += ROW;
				field( TITLE_ID, "Title", settings.title, y, PARTY_TITLE_MAX_LENGTH );
				y += ROW;
				const words: UiRect = [ left, y, INNER - FIELD_WIDTH - SLOT_GAP, FIELD_HEIGHT ];
				kit.quads.push( ...kit.textQuads( "Level from - to", words, words, kit.white, { vAlign: 1 } ) );
				const boxes = left + INNER - FIELD_WIDTH;
				kit.editBox( [ boxes, y, LEVEL_WIDTH, FIELD_HEIGHT ], MIN_ID, "Lowest level", min, LEVEL_DIGITS );
				const dash: UiRect = [ boxes + LEVEL_WIDTH, y, FIELD_WIDTH - 2 * LEVEL_WIDTH, FIELD_HEIGHT ];
				kit.quads.push( ...kit.textQuads( "-", dash, dash, DIM, { hAlign: 1, vAlign: 1 } ) );
				kit.editBox(
					[ left + INNER - LEVEL_WIDTH, y, LEVEL_WIDTH, FIELD_HEIGHT ],
					MAX_ID,
					"Highest level",
					max,
					LEVEL_DIGITS
				);
			} else {
				choice( "accept", "Accept invitations", ACCEPT_PREFIX, ACCEPT_WORDS, settings.accept, y );
				y += ROW;
				field( LEADER_ID, "Leave if the leader is not", settings.leader, y, NAME_MAX );
				y += ROW;
				tools.line( "Leave the box empty to stay in any party.", y, DIM );
				y += LABEL + GAP;
				tools.line( "With a leader named, you leave every other party again,", y, DIM );
				y += LABEL;
				tools.line( "so you stand without a party while that leader is away.", y, DIM );
				y += LABEL;
				tools.line( "You then invite nobody and keep no entry yourself.", y, DIM );
			}
		}
	};
}
