/*
===========================================================================

ingame-macro-hud.ts - the Ingame Macro's window

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO): the original
game has no macro and no window for one. This window is the shard's own,
built from the client's own chrome; its key and the macro's line in the
shard's menu open it, and it is the only place the macro is started and
stopped.

It owns the settings. They are kept in the browser, per server and
character, written on every change; nothing of them is stored on the
server. The worker is handed them with the start and, while a macro runs,
with every change (contracts/ingame-macro.ts).

The status and the button that starts or stops are always there. Below
them the window has five tabs:

	General  the point the radius is measured from, then one row per
	         setting with the game's own combo box (the range, the mode,
	         the lure's steps, what happens on death), and the game's own
	         Auto Potion window. A box's list opens over the rows under
	         it, as the Auto Potion window's lists do; one is open at a
	         time, and a click anywhere else in the window closes it.
	Skills   the two skill presets, the imbue, the attack sequence, the
	         player's own buffs and the learned skills to fill them from
	         (drawn by ingame-macro-skills-tab.ts).
	Party    whether dead members are raised, the members of the party
	         (and "everyone"), the skills kept active on the chosen one,
	         and the learned skills that can be used on another player
	         (drawn by ingame-macro-party.ts).
	Auto Party  the party looked after whether a macro runs or not; its
	         settings and its drawing have their own owner
	         (ingame-macro-auto-party.ts), reached through autoParty.
	Weapons  the quick slots of the player's two weapon sets and the tick
	         that lets the macro change between them (drawn by
	         ingame-macro-weapons.ts).

===========================================================================
*/
import type {
	IngameMacroBerserk,
	IngameMacroCommand,
	IngameMacroDeath,
	IngameMacroMode,
	IngameMacroPoint,
	IngameMacroPriority,
	IngameMacroSettings,
	IngameMacroStep
} from "@/engine/contracts/ingame-macro";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	defaultIngameMacroSettings,
	INGAME_MACRO_OPEN_ID,
	INGAME_MACRO_POINT_REACH,
	INGAME_MACRO_PREFIX,
	INGAME_MACRO_RADII,
	INGAME_MACRO_UNITS_PER_METRE,
	ingameMacroSettings
} from "@/engine/foundation/gameplay/ingame-macro";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_TONES as TONES,
	type ClassicMenuKit
} from "@/engine/foundation/ui/classic-menu-layout";
import {
	INGAME_MACRO_ACTIVE_BAND as ACTIVE_BAND,
	INGAME_MACRO_BUTTON_HEIGHT as BUTTON_HEIGHT,
	INGAME_MACRO_GAP as GAP,
	INGAME_MACRO_INNER as INNER,
	INGAME_MACRO_LABEL as LABEL,
	INGAME_MACRO_OPTION_HEIGHT as OPTION_HEIGHT,
	INGAME_MACRO_ROW as ROW,
	INGAME_MACRO_SLOT as SLOT,
	INGAME_MACRO_SLOT_FILL as SLOT_FILL,
	INGAME_MACRO_SLOT_GAP as SLOT_GAP,
	type IngameMacroSettingsRow
} from "@/engine/foundation/ui/ingame-macro-layout";
import { planarDistance, samePlane } from "@/engine/foundation/world/world-space";
import {
	createIngameMacroAutoPartyHud,
	INGAME_MACRO_AUTO_PARTY_HEIGHT,
	INGAME_MACRO_AUTO_PARTY_PREFIX
} from "./ingame-macro-auto-party";
import {
	INGAME_MACRO_PARTY_ADD_PREFIX,
	INGAME_MACRO_PARTY_HEIGHT,
	INGAME_MACRO_PARTY_MEMBER_PREFIX,
	INGAME_MACRO_PARTY_NEXT_ID,
	INGAME_MACRO_PARTY_PREVIOUS_ID,
	INGAME_MACRO_PARTY_REVIVE_PREFIX,
	INGAME_MACRO_PARTY_SKILL_PREFIX,
	ingameMacroPartySkills,
	paintIngameMacroParty
} from "./ingame-macro-party";
import {
	INGAME_MACRO_SKILLS_HEIGHT,
	type IngameMacroPickerList,
	ingameMacroSkillOf,
	ingameMacroSkillsClick,
	ingameMacroSkillsDrop,
	paintIngameMacroSkills
} from "./ingame-macro-skills-tab";
import {
	INGAME_MACRO_WEAPONS_HEIGHT,
	INGAME_MACRO_WEAPONS_PREFIX,
	type IngameMacroWeaponOffer,
	ingameMacroWeaponsClick,
	paintIngameMacroWeapons
} from "./ingame-macro-weapons";

// The window's own key. It is fixed: the
// original's key table has no place for it.
export const INGAME_MACRO_KEY_CODE = "KeyO";
const KEY_NAME = "O";
// The tabs, left to right: the word a tab's control id ends with, and its name.
const TABS = [
	[ "general", "General" ],
	[ "skills", "Skills" ],
	[ "party", "Party" ],
	[ "auto", "Auto Party" ],
	[ "weapons", "Weapons" ]
] as const;
type Tab = (typeof TABS)[number][0];
const TAB_PREFIX = INGAME_MACRO_PREFIX + "tab-";

const CLOSE_ID = "ingame-macro:window-close" as const;
const TOGGLE_ID = INGAME_MACRO_PREFIX + "toggle";
const POINT_SET_ID = INGAME_MACRO_PREFIX + "point-set";
const POINT_CLEAR_ID = INGAME_MACRO_PREFIX + "point-clear";
const DROP_PREFIX = INGAME_MACRO_PREFIX + "drop:";
const RADIUS_PREFIX = INGAME_MACRO_PREFIX + "radius:";
const MODE_PREFIX = INGAME_MACRO_PREFIX + "mode:";
const LURE_PREFIX = INGAME_MACRO_PREFIX + "lure:";
const PRIORITY_PREFIX = INGAME_MACRO_PREFIX + "priority:";
const BERSERK_PREFIX = INGAME_MACRO_PREFIX + "berserk:";
const PICKUP_PREFIX = INGAME_MACRO_PREFIX + "pickup:";
const REPAIR_PREFIX = INGAME_MACRO_PREFIX + "repair:";
const UNIQUE_PREFIX = INGAME_MACRO_PREFIX + "unique:";
const RETURN_POTIONS_PREFIX = INGAME_MACRO_PREFIX + "return-potions:";
const RETURN_IDLE_PREFIX = INGAME_MACRO_PREFIX + "return-idle:";
const DEATH_PREFIX = INGAME_MACRO_PREFIX + "death:";
const POTIONS_ID = INGAME_MACRO_PREFIX + "potions";
const ALCHEMY_ID = INGAME_MACRO_PREFIX + "auto-alchemy";
const OWN_WINDOW_WIDTH = 130;
const ALCHEMY_NEEDS = "You need an active Auto Alchemy Scroll.";

// Where the settings are kept in the browser, followed by the scope.
const STORAGE_PREFIX = "sr-classic:ingame-macro:1:";

const INSET = 18;
const WIDTH = INNER + 2 * INSET;
const HEAD = 44;
const BAND = 40;
const TOGGLE_WIDTH = 110;
const TAB_WIDTH = 70;
const TAB_GAP = 6;
// A settings row: its name on the left, its combo box on the right. The
// box and the rows of its open list have the Auto Potion window's heights.
const COMBO_WIDTH = 190;
const COMBO_HEIGHT = 20;
// The band behind the settings row whose list is open.
const BAND_PAD = 4;
const LIST_FILL: UiQuad["color"] = [ 0, 0, 0, 1 ];
const OPTION_CHOSEN: UiQuad["color"] = [ 0.2, 0.25, 0.3, 1 ];
const FOOT = 16;

const BAND_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 0.85 ];
const TAKEN_SHADE: UiQuad["color"] = [ 0, 0, 0, 0.6 ];

// The words of the choices, in the order their lists show them, and what
// the chosen mode does.
const MODE_WORDS: readonly (readonly [IngameMacroMode, string, string])[] = [
	[ "hunt", "Hunt", "Fights every monster in the range." ],
	[ "lure", "Lure", "Hits a monster, walks back to the point, takes the next." ],
	[ "buff", "Buff only", "Attacks nothing and keeps your buffs active." ]
];
// The priority's words say what is compared: the distance from the player
// himself (not from his point), or the monsters' full hit points.
const PRIORITY_WORDS: readonly (readonly [IngameMacroPriority, string])[] = [
	[ "closest", "Nearest to me" ],
	[ "highest", "Strongest first (max HP)" ],
	[ "lowest", "Weakest first (max HP)" ]
];
const UNIQUE_WORDS: readonly (readonly [string, string])[] = [ [ "off", "Like other monsters" ], [
	"on",
	"Always first"
] ];
const BERSERK_WORDS: readonly (readonly [IngameMacroBerserk, string])[] = [
	[ "never", "Never" ],
	[ "all", "Every monster" ],
	[ "champion", "Champion or stronger" ],
	[ "giant", "Giant or stronger" ],
	[ "party", "Party monsters" ],
	[ "elite", "Elite or stronger" ],
	[ "unique", "Uniques only" ]
];
// The two-way choices, as their lists show them.
const PICKUP_WORDS: readonly (readonly [string, string])[] = [ [ "off", "Off" ], [ "on", "Pick up myself" ] ];
const REPAIR_WORDS: readonly (readonly [string, string])[] = [ [ "off", "Off" ], [ "on", "Use repair hammer" ] ];
const RETURN_POTIONS_WORDS: readonly (readonly [string, string])[] = [
	[ "off", "Off" ],
	[ "on", "HP or MP potions empty" ]
];
const RETURN_IDLE_WORDS: readonly (readonly [string, string])[] = [
	[ "0", "Off" ],
	[ "2", "No EXP/SP for 2 min" ],
	[ "5", "No EXP/SP for 5 min" ]
];
const DEATH_WORDS: readonly (readonly [IngameMacroDeath, string])[] = [
	[ "wait", "Wait for resurrection" ],
	[ "scroll", "Use resurrection scroll" ],
	[ "stop", "Do nothing" ],
	[ "town", "Resurrect in town" ]
];
/*
================
IngameMacroOffer

One thing the window can put on a list, as ui.ts hands it over: the step
it stands for, its name and the path of its picture ("" none).
================
*/
export interface IngameMacroOffer {
	readonly step: IngameMacroStep;
	readonly name: string;
	readonly image: string;
}

/*
================
IngameMacroOffers

Everything the lists may hold: attack is the Auto Attack and the learned
skills that aim at a target, upkeep the learned skills pressed without one
(buffs, imbues), friend the learned skills that can be used on another
player of the party, revive the learned skills that raise a dead one. members are the names of the other players in the
party now.
================
*/
export interface IngameMacroOffers {
	readonly attack: readonly IngameMacroOffer[];
	readonly upkeep: readonly IngameMacroOffer[];
	readonly imbue?: readonly IngameMacroOffer[];
	readonly friend: readonly IngameMacroOffer[];
	readonly revive: readonly IngameMacroOffer[];
	readonly members: readonly string[];
	// The quick slots that hold a weapon, and a shield, now (the Weapons tab).
	readonly weapons?: readonly IngameMacroWeaponOffer[];
	readonly shields?: readonly IngameMacroWeaponOffer[];
	// Whether Auto Alchemy's window can be opened now; absent on a shard
	// without it.
	readonly alchemy?: boolean | undefined;
}

/*
================
IngameMacroClick

What a click on the window asks of ui.ts: a word to the worker, or the
game's own Auto Potion window or Auto Alchemy's opened.
================
*/
export interface IngameMacroClick {
	readonly handled: boolean;
	readonly command: IngameMacroCommand | null;
	readonly openPotions?: boolean;
	readonly openAlchemy?: boolean;
}

// The lure mode's choices of attack steps per monster.
const LURE_STEPS = [ 1, 2, 3, 4 ] as const;

/*
================
createIngameMacroHud
================
*/
export function createIngameMacroHud( storage: Pick<Storage, "getItem" | "setItem"> | null ) {
	let open = false;
	// scope: the server and character the settings belong to ("" outside a world).
	let scope = "", settings: IngameMacroSettings = defaultIngameMacroSettings();
	let tab: Tab = "general";
	const autoParty = createIngameMacroAutoPartyHud( storage );
	// dropped: the settings row whose list is open ("" none).
	let dropped = "";
	// list: which learned skills the picker shows. page: its page, from 0;
	// pages: how many the last paint had, so the buttons cannot leave them.
	let list: IngameMacroPickerList = "attack", page = 0, pages = 1;
	// The Party tab. member: whose skills are shown ("" everyone). listed:
	// the names the last paint listed, so a click names its row. partyPage
	// and partyPages: the page of its skill picker, as above.
	let member = "", listed: readonly string[] = [ "" ], partyPage = 0, partyPages = 1;

	/*
	================
	withMemberSkills

	The settings with these skills for the chosen member. A member left
	without a skill is dropped by the check.
	================
	*/
	function withMemberSkills( skills: readonly number[] ) {
		const party = settings.party;
		if ( !member ) return { ...settings, party: { ...party, everyone: skills } };
		const others = party.members.filter( row => row.name !== member );
		return { ...settings, party: { ...party, members: [ ...others, { name: member, skills } ] } };
	}

	/*
	================
	changed

	The click's answer after a settings change: the checked settings are
	kept and written to the browser, and a running macro is handed them at
	once. Settings the check left as they were (a step already there, a
	full list) change nothing.
	================
	*/
	function changed( raw: unknown, running: boolean ): IngameMacroClick {
		const next = ingameMacroSettings( raw );
		if ( JSON.stringify( next ) === JSON.stringify( settings ) ) return { handled: true, command: null };
		settings = next;
		try {
			if ( scope ) storage?.setItem( STORAGE_PREFIX + scope, JSON.stringify( next ) );
		} catch { /* Browser storage can be unavailable; this session still works. */ }
		return {
			handled: true,
			command: running ? { kind: "ingame-macro", operation: "settings", settings: next } : null
		};
	}

	return {
		/*
		================
		sync

		Follows the character: another scope reads that character's settings.
		================
		*/
		sync( nextScope: string ) {
			autoParty.sync( nextScope );
			if ( scope === nextScope ) return;
			scope = nextScope;
			settings = defaultIngameMacroSettings();
			try {
				const raw = scope ? storage?.getItem( STORAGE_PREFIX + scope ) : null;
				if ( raw ) settings = ingameMacroSettings( JSON.parse( raw ) );
			} catch {
				settings = defaultIngameMacroSettings();
			}
		},
		/*
		================
		adopt

		Settings another owner worked out (ingame-macro-ranks.ts) become the
		window's, as a click's do. The word for a running macro, or null.
		================
		*/
		adopt: ( next: IngameMacroSettings, running: boolean ) => changed( next, running ).command,
		/*
		================
		reconcile

		Without a macro on this shard the window closes. True when it did.
		================
		*/
		reconcile( offered: boolean ): boolean {
			if ( offered || !open ) return false;
			open = false;
			return true;
		},
		/*
		================
		key

		The window's key opens and closes it.
		================
		*/
		key() {
			open = !open;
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
			return true;
		},
		settings: () => settings,
		/*
		================
		skillOf

		The skill a control of the window stands for (0 none): its tooltip is
		the skill's own, and a drag carries its picture.
		================
		*/
		skillOf( id: string ): number {
			if ( id.startsWith( INGAME_MACRO_PARTY_ADD_PREFIX ) ) {
				return Number( id.slice( INGAME_MACRO_PARTY_ADD_PREFIX.length ) ) || 0;
			}
			if ( id.startsWith( INGAME_MACRO_PARTY_SKILL_PREFIX ) ) {
				const index = Number( id.slice( INGAME_MACRO_PARTY_SKILL_PREFIX.length ) );
				return ingameMacroPartySkills( settings, member )[index] ?? 0;
			}
			return ingameMacroSkillOf( settings, id );
		},
		/*
		================
		drop

		A filled place was dragged from one control onto another: within a
		list the entry moves there. The word for a running macro, or null.
		================
		*/
		drop: ( from: string, to: string, running: boolean ) =>
			changed( ingameMacroSkillsDrop( settings, from, to ), running ).command,
		autoParty,
		isOpen: () => open,
		shown: () => ({ tab, list, page, dropped, member }),
		/*
		================
		activate

		A click on one of the window's controls, or on the macro's line in
		the shard's menu. here is where the player stands, for the button
		that sets the point, now the worker's clock. handled is false for
		any other id.
		================
		*/
		activate( id: string, running: boolean, here: IngameMacroPoint | null = null, now = 0 ): IngameMacroClick {
			if ( !id.startsWith( INGAME_MACRO_PREFIX ) ) return { handled: false, command: null };
			// A click on anything but a combo box closes the open list, as it
			// does in the game's own windows.
			const wasDropped = dropped;
			dropped = "";
			if ( id === INGAME_MACRO_OPEN_ID ) open = true;
			else if ( id === CLOSE_ID ) open = false;
			else if ( id === POTIONS_ID ) return { handled: true, command: null, openPotions: true };
			else if ( id === ALCHEMY_ID ) return { handled: true, command: null, openAlchemy: true };
			else if ( id.startsWith( TAB_PREFIX ) ) {
				tab = TABS.find( row => row[0] === id.slice( TAB_PREFIX.length ) )?.[0] ?? tab;
			} else if ( id.startsWith( INGAME_MACRO_WEAPONS_PREFIX ) ) {
				return changed( { ...settings, weapons: ingameMacroWeaponsClick( settings.weapons, id ) }, running );
			} else if ( id.startsWith( INGAME_MACRO_AUTO_PARTY_PREFIX ) ) {
				return { handled: true, command: autoParty.activate( id, now ) };
			} else if ( id === INGAME_MACRO_PARTY_PREVIOUS_ID ) partyPage = Math.max( 0, partyPage - 1 );
			else if ( id === INGAME_MACRO_PARTY_NEXT_ID ) partyPage = Math.min( partyPages - 1, partyPage + 1 );
			else if ( id.startsWith( INGAME_MACRO_PARTY_MEMBER_PREFIX ) ) {
				member = listed[Number( id.slice( INGAME_MACRO_PARTY_MEMBER_PREFIX.length ) )] ?? member;
			} else if ( id.startsWith( INGAME_MACRO_PARTY_REVIVE_PREFIX ) ) {
				const revive = Number( id.slice( INGAME_MACRO_PARTY_REVIVE_PREFIX.length ) );
				return changed( { ...settings, party: { ...settings.party, revive } }, running );
			} else if ( id.startsWith( INGAME_MACRO_PARTY_SKILL_PREFIX ) ) {
				const index = Number( id.slice( INGAME_MACRO_PARTY_SKILL_PREFIX.length ) );
				return changed(
					withMemberSkills( ingameMacroPartySkills( settings, member ).filter( ( _, at ) => at !== index ) ),
					running
				);
			} else if ( id.startsWith( INGAME_MACRO_PARTY_ADD_PREFIX ) ) {
				const skill = Number( id.slice( INGAME_MACRO_PARTY_ADD_PREFIX.length ) );
				return changed( withMemberSkills( [ ...ingameMacroPartySkills( settings, member ), skill ] ), running );
			} else if ( id.startsWith( DROP_PREFIX ) ) {
				const row = id.slice( DROP_PREFIX.length );
				dropped = wasDropped === row ? "" : row;
			} else if ( id === TOGGLE_ID ) {
				return {
					handled: true,
					command: running ?
						{ kind: "ingame-macro", operation: "stop" } :
						{ kind: "ingame-macro", operation: "start", settings }
				};
			} else if ( id === POINT_SET_ID ) {
				if ( here ) return changed( { ...settings, point: here }, running );
			} else if ( id === POINT_CLEAR_ID ) return changed( { ...settings, point: null }, running );
			else if ( id.startsWith( RADIUS_PREFIX ) ) {
				return changed( { ...settings, radius: Number( id.slice( RADIUS_PREFIX.length ) ) }, running );
			} else if ( id.startsWith( MODE_PREFIX ) ) {
				return changed( { ...settings, mode: id.slice( MODE_PREFIX.length ) }, running );
			} else if ( id.startsWith( LURE_PREFIX ) ) {
				return changed( { ...settings, lureSteps: Number( id.slice( LURE_PREFIX.length ) ) }, running );
			} else if ( id.startsWith( PRIORITY_PREFIX ) ) {
				return changed( { ...settings, priority: id.slice( PRIORITY_PREFIX.length ) }, running );
			} else if ( id.startsWith( BERSERK_PREFIX ) ) {
				return changed( { ...settings, berserk: id.slice( BERSERK_PREFIX.length ) }, running );
			} else if ( id.startsWith( PICKUP_PREFIX ) ) {
				return changed( { ...settings, pickup: id.slice( PICKUP_PREFIX.length ) === "on" }, running );
			} else if ( id.startsWith( UNIQUE_PREFIX ) ) {
				return changed( { ...settings, unique: id.slice( UNIQUE_PREFIX.length ) === "on" }, running );
			} else if ( id.startsWith( REPAIR_PREFIX ) ) {
				return changed( { ...settings, repair: id.slice( REPAIR_PREFIX.length ) === "on" }, running );
			} else if ( id.startsWith( RETURN_POTIONS_PREFIX ) ) {
				return changed(
					{ ...settings, returnPotions: id.slice( RETURN_POTIONS_PREFIX.length ) === "on" },
					running
				);
			} else if ( id.startsWith( RETURN_IDLE_PREFIX ) ) {
				return changed(
					{ ...settings, returnIdle: Number( id.slice( RETURN_IDLE_PREFIX.length ) ) },
					running
				);
			} else if ( id.startsWith( DEATH_PREFIX ) ) {
				return changed( { ...settings, death: id.slice( DEATH_PREFIX.length ) }, running );
			}
			const skills = ingameMacroSkillsClick( settings, id, { list, page, pages } );
			if ( skills ) {
				list = skills.list;
				page = skills.page;
				return changed( skills.settings, running );
			}
			return { handled: true, command: null };
		},
		/*
		================
		paint

		The window while it is open. here is where the player stands, for
		the distance to his point. A place of a list whose skill is no
		longer offered (unlearned) is drawn empty-handed and can still be
		emptied.
		================
		*/
		paint(
			kit: ClassicMenuKit,
			running: boolean,
			offers: IngameMacroOffers,
			here: IngameMacroPoint | null,
			notice = ""
		) {
			if ( !open ) return;
			const lure = settings.mode === "lure";
			// The settings rows of the General tab, top to bottom: a row's name,
			// its key, what it shows, and the choices its list offers.
			const rows: readonly IngameMacroSettingsRow[] = [
				{
					key: "radius",
					name: "Hunting range",
					value: settings.radius + " m",
					prefix: RADIUS_PREFIX,
					options: INGAME_MACRO_RADII.map( radius => [ String( radius ), radius + " m" ] as const ),
					chosen: String( settings.radius )
				},
				{ key: "mode", name: "Mode", prefix: MODE_PREFIX, options: MODE_WORDS, chosen: settings.mode },
				...(lure ?
					[ {
						key: "lure",
						name: "Attack steps per monster",
						prefix: LURE_PREFIX,
						options: LURE_STEPS.map( steps => [ String( steps ), String( steps ) ] as const ),
						chosen: String( settings.lureSteps )
					} ] :
					[]),
				{
					key: "priority",
					name: "Monster priority",
					prefix: PRIORITY_PREFIX,
					options: PRIORITY_WORDS,
					chosen: settings.priority
				},
				{
					key: "unique",
					name: "Unique monsters",
					prefix: UNIQUE_PREFIX,
					options: UNIQUE_WORDS,
					chosen: settings.unique ? "on" : "off"
				},
				{
					key: "berserk",
					name: "Berserk",
					prefix: BERSERK_PREFIX,
					options: BERSERK_WORDS,
					chosen: settings.berserk
				},
				{ key: "death", name: "On death", prefix: DEATH_PREFIX, options: DEATH_WORDS, chosen: settings.death },
				{
					key: "pickup",
					name: "Pick up items",
					prefix: PICKUP_PREFIX,
					options: PICKUP_WORDS,
					chosen: settings.pickup ? "on" : "off"
				},
				{
					key: "repair",
					name: "Auto repair",
					prefix: REPAIR_PREFIX,
					options: REPAIR_WORDS,
					chosen: settings.repair ? "on" : "off"
				},
				{
					key: "return-potions",
					name: "Return to town",
					prefix: RETURN_POTIONS_PREFIX,
					options: RETURN_POTIONS_WORDS,
					chosen: settings.returnPotions ? "on" : "off"
				},
				{
					key: "return-idle",
					name: "Return when idle",
					prefix: RETURN_IDLE_PREFIX,
					options: RETURN_IDLE_WORDS,
					chosen: String( settings.returnIdle )
				}
			];
			const body = tab === "general" ?
				LABEL + LABEL + BUTTON_HEIGHT + GAP + rows.length * ROW + LABEL + GAP + LABEL + BUTTON_HEIGHT :
				tab === "party" ?
				INGAME_MACRO_PARTY_HEIGHT :
				tab === "auto" ?
				INGAME_MACRO_AUTO_PARTY_HEIGHT :
				tab === "weapons" ?
				INGAME_MACRO_WEAPONS_HEIGHT :
				INGAME_MACRO_SKILLS_HEIGHT;
			// The shard's no, when there is one, has a line of its own under the status.
			const height = HEAD + BAND + (notice ? LABEL : 0) + GAP + BUTTON_HEIGHT + GAP + body + FOOT;
			const mark = kit.beginWindow();
			const [px, py] = kit.windowOrigin( "IngameMacro", [
				Math.max( 0, Math.round( (kit.w - WIDTH) / 2 ) ),
				Math.max( 0, Math.round( (kit.h - height) / 2 ) ),
				WIDTH,
				height
			] );
			kit.windowBox( "Ingame Macro (" + KEY_NAME + ")", px, py, WIDTH, height );
			kit.closeButton( px + WIDTH - 26, py + 10, CLOSE_ID );
			const left = px + INSET;
			const line = ( value: string, y: number, color: UiQuad["color"], hAlign = 0 ) => {
				const r: UiRect = [ left, y, INNER, LABEL ];
				kit.quads.push( ...kit.textQuads( value, r, r, color, { hAlign, vAlign: 1 } ) );
			};
			/*
			================
			cell

			One framed square with a picture: a place of a list or a skill of
			the picker. shaded dims it.
			================
			*/
			const cell = ( x: number, y: number, image: string, shaded: boolean ): UiRect => {
				const r: UiRect = [ x, y, SLOT, SLOT ];
				kit.rect( r, EDGE );
				kit.rect( [ x + 1, y + 1, SLOT - 2, SLOT - 2 ], SLOT_FILL );
				if ( image ) kit.image( [ x + 4, y + 4, SLOT - 8, SLOT - 8 ], image );
				if ( shaded ) kit.rect( r, TAKEN_SHADE );
				return r;
			};
			// The open combo box's list is drawn after everything else of the
			// tab, so it lies over the rows under its box.
			let openList: { readonly row: IngameMacroSettingsRow; readonly box: UiRect; } | null = null;
			/*
			================
			setting

			One settings row at y: its name, and its combo box showing the
			present choice.
			================
			*/
			const setting = ( row: IngameMacroSettingsRow, y: number ) => {
				const lit = dropped === row.key;
				if ( lit ) {
					kit.rect(
						[ left - BAND_PAD, y - BAND_PAD, INNER + 2 * BAND_PAD, COMBO_HEIGHT + 2 * BAND_PAD ],
						ACTIVE_BAND
					);
				}
				const name: UiRect = [ left, y, INNER - COMBO_WIDTH - SLOT_GAP, COMBO_HEIGHT ];
				kit.quads.push( ...kit.textQuads( row.name, name, name, lit ? GOLD : kit.white, { vAlign: 1 } ) );
				const box: UiRect = [ left + INNER - COMBO_WIDTH, y, COMBO_WIDTH, COMBO_HEIGHT ];
				const value = row.value ?? row.options.find( option => option[0] === row.chosen )?.[1] ?? "";
				kit.comboBox( box, DROP_PREFIX + row.key, row.name, value );
				if ( dropped === row.key ) openList = { row, box };
			};
			/*
			================
			choiceList

			The open combo box's choices under its box, the present one
			marked, over whatever lies there.
			================
			*/
			const choiceList = ( row: IngameMacroSettingsRow, box: UiRect ) => {
				const area: UiRect = [ box[0], box[1] + COMBO_HEIGHT, box[2], row.options.length * OPTION_HEIGHT ];
				kit.rect( [ area[0] - 1, area[1] - 1, area[2] + 2, area[3] + 2 ], EDGE );
				kit.rect( area, LIST_FILL );
				kit.blocks.push( area );
				row.options.forEach( ( [option, caption], index ) => {
					const r: UiRect = [ area[0], area[1] + index * OPTION_HEIGHT, area[2], OPTION_HEIGHT ];
					if ( option === row.chosen ) kit.rect( r, OPTION_CHOSEN );
					const words: UiRect = [ r[0] + 5, r[1], r[2] - 10, r[3] ];
					kit.quads.push( ...kit.textQuads( caption, words, r, kit.white, { vAlign: 1 } ) );
					kit.controls.push( {
						id: row.prefix + option,
						label: row.name + " " + caption,
						kind: "button",
						rect: r,
						selected: option === row.chosen
					} );
				} );
			};
			let y = py + HEAD;

			// Status: what the macro does now, and the one button that changes it.
			const band: UiRect = [ left, y, INNER, BAND ];
			kit.rect( band, EDGE );
			kit.rect( [ band[0] + 1, band[1] + 1, band[2] - 2, band[3] - 2 ], BAND_FILL );
			const state: UiRect = [ left + 12, y, 40, BAND ];
			kit.quads.push(
				...kit.textQuads( running ? "ON" : "OFF", state, state, running ? TONES.good : DIM, { vAlign: 1 } )
			);
			const mode = MODE_WORDS.find( row => row[0] === settings.mode )?.[1] ?? "";
			const where: UiRect = [ left + 52, y, INNER - TOGGLE_WIDTH - 64, BAND ];
			kit.quads.push(
				...kit.textQuads( (running ? "Running: " : "Mode: ") + mode, where, where, kit.white, { vAlign: 1 } )
			);
			kit.button(
				TOGGLE_ID,
				running ? "Stop" : "Start",
				left + INNER - TOGGLE_WIDTH - 8,
				y + Math.round( (BAND - BUTTON_HEIGHT) / 2 ),
				TOGGLE_WIDTH,
				false,
				running
			);
			y += BAND;
			if ( notice ) {
				line( notice, y, TONES.bad );
				y += LABEL;
			}
			y += GAP;
			TABS.forEach( ( [value, name], index ) => {
				kit.button(
					TAB_PREFIX + value,
					name,
					left + index * (TAB_WIDTH + TAB_GAP),
					y,
					TAB_WIDTH,
					false,
					value === tab
				);
			} );
			y += BUTTON_HEIGHT + GAP;

			if ( tab === "general" ) {
				// The point the range is measured from.
				line( "Point", y, GOLD );
				y += LABEL;
				const point = settings.point;
				let place = "No point set: the macro starts where you stand.";
				if ( point ) {
					const far = !here || !samePlane( point.regionId, here.regionId ) ?
						Infinity :
						planarDistance( here, point ) / INGAME_MACRO_UNITS_PER_METRE;
					place = far > INGAME_MACRO_POINT_REACH ?
						"Your point is too far away: the macro starts where you stand." :
						"Your point is " + Math.round( far ) + " m away.";
				}
				line( place, y, point ? kit.white : DIM );
				y += LABEL;
				kit.button( POINT_SET_ID, "Set point here", left, y, 150, !here );
				kit.button( POINT_CLEAR_ID, "Clear point", left + 150 + SLOT_GAP, y, 120, !point );
				y += BUTTON_HEIGHT + GAP;

				for ( const row of rows ) {
					setting( row, y );
					y += ROW;
				}
				line( MODE_WORDS.find( row => row[0] === settings.mode )?.[2] ?? "", y, DIM );
				y += LABEL + GAP;

				// Recovery: the game's own window; the macro asks nothing twice.
				line( "Potions and pet pickup work as set in the game's own windows.", y, DIM );
				y += LABEL;
				kit.button( POTIONS_ID, "Auto Potion", left, y, OWN_WINDOW_WIDTH, false );
				if ( offers.alchemy !== undefined ) {
					const x = left + INNER - OWN_WINDOW_WIDTH;
					kit.button( ALCHEMY_ID, "Auto Alchemy", x, y, OWN_WINDOW_WIDTH, !offers.alchemy );
					if ( !offers.alchemy ) {
						// A grey button tells why when the cursor rests on it.
						kit.controls.push( {
							id: ALCHEMY_ID + "-why",
							label: ALCHEMY_NEEDS,
							helpText: ALCHEMY_NEEDS,
							kind: "region",
							rect: [ x, y, OWN_WINDOW_WIDTH, BUTTON_HEIGHT ]
						} );
					}
				}
			} else if ( tab === "party" ) {
				const drawn = paintIngameMacroParty(
					kit,
					[ left, y ],
					{
						settings,
						friend: offers.friend,
						revive: offers.revive,
						members: offers.members,
						member,
						page: partyPage
					},
					{ line, cell, setting }
				);
				listed = drawn.listed;
				member = drawn.member;
				partyPage = drawn.page;
				partyPages = drawn.pages;
			} else if ( tab === "auto" ) autoParty.paint( kit, [ left, y ], { line, setting } );
			else if ( tab === "weapons" ) {
				paintIngameMacroWeapons( kit, [ left, y ], settings.weapons, offers, { line, setting } );
			} else {
				const drawn = paintIngameMacroSkills(
					kit,
					[ left, y ],
					{ settings, attack: offers.attack, upkeep: offers.upkeep, imbue: offers.imbue, list, page },
					{ line, cell }
				);
				page = drawn.page;
				pages = drawn.pages;
			}
			// The open combo box's list lies over everything else of its tab.
			const opened = openList as { readonly row: IngameMacroSettingsRow; readonly box: UiRect; } | null;
			if ( opened ) choiceList( opened.row, opened.box );
			kit.endWindow( mark, "ingame-macro" );
		}
	};
}
