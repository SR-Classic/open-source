/*
===========================================================================

ingame-macro.ts - the shard's Ingame Macro: what it presses next

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO): the original
game has no macro. It is the shard's own and shares nothing with the later
client's "SRO Macro".

A running macro has an anchor, the middle of its radius: the point the
player set, or the place he stood on at the start. It looks at the world a
few times a second, never every step, and gives at most one order per
look. In every mode it first keeps the player's buffs active: one whose
effect is gone is pressed again. Next it looks after the other members of
his party who stand inside the radius: a dead one is raised with the
resurrection skill he picked, and the skills he chose for a member
(or for everyone) are pressed at a member who does not hold their effect.
For that it selects the member, as a hand would, and the hunt takes its
monster again afterwards. Then, by its mode:

  hunt  no monster of its own: select a living one inside the radius,
        by the player's priority (the nearest, or the one with the most
        or the least maximum hit points); with none there, walk back to
        the anchor. A monster selected: use a full berserk gauge when the
        player's rule names the monster, press the imbue when its effect
        is gone, else the next
        step of the attack sequence that is ready, in order, then from the
        start again. A skill still cooling down is passed over; with no
        step ready the macro waits.
  lure  as hunt, but after a few steps at a monster it lets go of it,
        walks back to the anchor and takes a monster it has not lured
        yet, so the monsters follow to the anchor.
  buff  it selects and attacks nothing; it stands at the anchor.

The orders are the commands a click or a hotbar press gives, so the server
judges them as it judges a hand's. The Auto Attack is pressed once per
monster (the server swings by itself from there) and again only after a
pause, in case the first was lost or a skill ended the swinging.

A monster it cannot get at is given up: when its hit points do not move
for a while although the macro stands and attacks it (a wall in the line,
a place it cannot be reached at), or for longer whatever the player does
(a selection the server never grants, a walk that never arrives), the
monster is left alone for half a minute and the next one is taken. No
path is searched for it. The player reads that once, not for every
monster of a group behind the same wall.

Before the fight the macro looks after its player, as he set it: it uses
a return scroll and ends when his potions are used up or nothing was
gained for a while, it uses a repair hammer on gear that is nearly worn
out, and between two monsters it picks up the drops he may take.

When its player dies the macro does what he chose: it waits and goes on
once he was revived (another player's resurrection is accepted for him),
it revives him with a resurrection scroll from his
bag (a few seconds after the death, and it says so) and goes on, it ends,
or it sends him to town and ends. A click the player gives himself in the
world (a walk, a target, a pickup) does not end it:
his command is carried out and the macro looks away for a few seconds
before it takes over again. Its owner (gameplay.ts, core.ts) stops it
whenever the world is left; the player ends it through its menu line.

This owner is deterministic: the time and the world are handed in.

===========================================================================
*/
import type { EntityState } from "@/engine/contracts/world";
import type { Pose } from "@/engine/contracts/gameplay";
import type { IngameMacroPoint, IngameMacroPriority, IngameMacroSettings } from "@/engine/contracts/ingame-macro";
import {
	defaultIngameMacroSettings,
	type IngameMacroBag,
	ingameMacroBerserks,
	ingameMacroUnique,
	INGAME_MACRO_IGNORE_SECONDS,
	INGAME_MACRO_POINT_REACH,
	INGAME_MACRO_UNITS_PER_METRE
} from "@/engine/foundation/gameplay/ingame-macro";
import { planarDistanceSquared, samePlane } from "@/engine/foundation/world/world-space";
import { ingameMacroTarget } from "./target";

export { ingameMacroTarget };

// How often a running macro looks at the world.
export const INGAME_MACRO_THINK_MS = 500;
// A selection the server did not grant is asked for again after this long.
export const INGAME_MACRO_SELECT_RETRY_MS = 2000;
// The Auto Attack on a monster that still lives is pressed again after this long.
export const INGAME_MACRO_ATTACK_REPEAT_MS = 6000;
// The shortest time between two skill presses: the answer to the first (its
// cast, its cooldown) is in before the second is decided.
export const INGAME_MACRO_PRESS_GAP_MS = 1000;
// The shortest time between a press and the press that follows it into the
// game's one waiting place (the next skill, sent while the first still
// runs): long enough for the server's word that the place is taken.
export const INGAME_MACRO_AHEAD_GAP_MS = 400;
// How far from the anchor (world units) the macro lets its player stand
// before it walks him back, and how long it waits before ordering that
// walk again.
export const INGAME_MACRO_RETURN_SLACK = 30;
export const INGAME_MACRO_RETURN_REPEAT_MS = 3000;
// A berserk that was asked for is not asked for again before this long:
// the gauge empties with the server's answer.
export const INGAME_MACRO_BERSERK_REPEAT_MS = 3000;
// A repair hammer, and the pickup of one drop, are not asked for again
// before this long; a drop that was asked for this often and still lies
// there (a full bag) is left alone.
export const INGAME_MACRO_REPAIR_REPEAT_MS = 5000;
export const INGAME_MACRO_PICKUP_REPEAT_MS = 2000;
export const INGAME_MACRO_PICKUP_TRIES = 3;
// The dead player lies this long before his resurrection scroll is used
// (at once was too fast), and a scroll that was used is
// not used again before the repeat time: the revival comes with the
// server's answer.
export const INGAME_MACRO_REVIVE_DELAY_MS = 3000;
export const INGAME_MACRO_REVIVE_REPEAT_MS = 3000;
// A skill pressed at a party member is not pressed at him again before
// this long: its effect (or his revival) shows with the server's answer,
// and a skill that leaves no effect at all is not pressed without end.
export const INGAME_MACRO_PARTY_REPEAT_MS = 5000;
// The resurrection waits longer: the dead member has
// to accept it, and one who does not is not asked over and over.
export const INGAME_MACRO_PARTY_REVIVE_REPEAT_MS = 10000;
// A monster whose hit points did not move for this long while the macro
// stood and attacked it is given up; so is one without any change for the
// longer time, whatever the player did meanwhile (walking to it counts as
// no standing, so a far monster is not given up on the way).
export const INGAME_MACRO_STUCK_MS = 8000;
export const INGAME_MACRO_STUCK_LONG_MS = 30000;
// How long a monster that was given up is left alone, and the shortest
// time between two lines that say so.
export const INGAME_MACRO_IGNORE_MS = INGAME_MACRO_IGNORE_SECONDS * 1000;
// After a click of the player's own the macro presses nothing for this
// long, then goes on.
export const INGAME_MACRO_HAND_PAUSE_MS = 3000;
// A self buff that was pressed this often and still shows no effect does
// not hold the attack back any longer.
export const INGAME_MACRO_BUFF_TRIES = 2;
const MINUTE_MS = 60000;
// The player's main weapon set, as weapons.ts numbers the two.
const MAIN_SET = 1;
// The appearance byte of a dead character (gameplay.ts reads the same value).
const APPEARANCE_DEAD = 2;
// The rebirth choice that sends a dead player to his town.
const REBIRTH_TOWN = 1;

/*
================
IngameMacroOrder

What the macro presses now: a click on a monster, a hotbar press, a walk
back to its place, the death window's way to town, or the Yes of the
question whether another player may raise him.
================
*/
export type IngameMacroOrder =
	| { readonly kind: "select"; readonly gid: number; }
	| { readonly kind: "attack"; readonly gid: number; }
	| { readonly kind: "skill"; readonly skillId: number; readonly gid?: number; }
	| { readonly kind: "move"; readonly destination: Pose; }
	| { readonly kind: "berserk"; }
	| { readonly kind: "pickup"; readonly gid: number; }
	| { readonly kind: "item-use"; readonly slot: number; }
	// The press of a quick slot that holds a weapon or a shield (weapons.ts).
	| { readonly kind: "inventory-move"; readonly source: number; readonly destination: number; readonly quantity: 0; }
	| { readonly kind: "rebirth"; readonly choice: 1; }
	| { readonly kind: "resurrection-consent"; readonly accept: true; };

/*
================
IngameMacroMember

Another member of the player's party who is in sight: where he stands and
whether he is dead.
================
*/
export interface IngameMacroMember {
	readonly gid: number;
	readonly name: string;
	readonly regionId: number;
	readonly x: number;
	readonly z: number;
	readonly dead: boolean;
}

/*
================
IngameMacroView

What one look sees: the player, the monsters around him, the monster the
server holds selected (0 none), whether a selection is still in flight,
whether the player is inside an action (a cast, a held press) or walking,
whether a skill could be pressed now (learned and off its cooldown),
whether the player already holds the effect a skill gives, whether his
berserk gauge is full, his bag as the macro reads it, whether worn gear is
nearly or fully worn out, the nearest drop he may take (0 none), a word
that changes whenever he gains experience or skill points, the members of
his party in sight, whether one of them holds the effect a skill gives,
whether another player's resurrection waits for his answer, and the hit
points of a monster as the client knows them (undefined not known).
weaponFor and weaponSwitch are the weapon change's (weapons.ts): which of
the player's two sets a skill needs first (0 none, -1 no set serves it),
and the next quick slot press toward a set (null none now). Without them
the macro never touches the weapon.
================
*/
export interface IngameMacroView {
	readonly now: number;
	readonly local: EntityState | undefined;
	readonly monsters: readonly EntityState[];
	readonly selected: number;
	readonly selecting: boolean;
	readonly busy: boolean;
	// An action already waits behind the running one (the game holds one).
	readonly queued: boolean;
	readonly moving: boolean;
	readonly skillReady: ( id: number ) => boolean;
	readonly effectOn: ( id: number ) => boolean;
	readonly berserkReady: boolean;
	readonly bag: IngameMacroBag;
	readonly worn: boolean;
	readonly drop: number;
	readonly progress: string;
	readonly party: readonly IngameMacroMember[];
	readonly memberEffectOn: ( gid: number, id: number ) => boolean;
	readonly raised: boolean;
	readonly hpOf: ( gid: number ) => number | undefined;
	// Whether pressing this skill at this monster would change nothing: it
	// already holds the skill's effect, or as many of its kind as one
	// caster may put on it (the Warlock's lasting curses).
	readonly wasted?: ( gid: number, id: number ) => boolean;
	readonly weaponFor?: ( id: number ) => number;
	readonly weaponSwitch?: ( set: number ) => IngameMacroOrder | null;
}

/*
================
ingameMacroAnchor

Where a macro started now has its anchor: the set point when the player
is near enough to walk to it, else the place he stands on.
================
*/
export function ingameMacroAnchor( pose: Pose, point: IngameMacroPoint | null ): IngameMacroPoint {
	const reach = INGAME_MACRO_POINT_REACH * INGAME_MACRO_UNITS_PER_METRE;
	if (
		point && samePlane( point.regionId, pose.regionId ) && planarDistanceSquared( point, pose ) <= reach * reach
	) {
		return { ...point };
	}
	return { regionId: pose.regionId, x: pose.x, y: pose.y, z: pose.z };
}

/*
================
createIngameMacro
================
*/
export function createIngameMacro() {
	// anchor: the middle of the radius; null while no macro runs.
	let anchor: IngameMacroPoint | null = null;
	let settings: IngameMacroSettings = defaultIngameMacroSettings();
	// target: the monster being fought (0 none). selectAt: when it was last
	// selected. attacked: when its Auto Attack was last pressed (0 not yet).
	let target = 0, selectAt = 0, attacked = 0;
	// pressed: when a skill was last pressed (0 not yet).
	let pressed = 0;
	// cursor: the step of the sequence the next press starts looking at.
	let cursor = 0;
	// returned: when the walk back to the anchor was last ordered (0 not yet).
	let returned = 0;
	// The lure mode: the steps pressed at the present monster, the monsters
	// already lured, and whether the walk back after a lure is still owed.
	let lured = 0, homeward = false;
	// raged: when the berserk was last asked for (0 not yet).
	let raged = 0;
	// The care for the player. hadHp and hadMp: he carried such potions at
	// the start, so their running out is a reason to return. progress and
	// gainedAt: the last progress word seen and when it changed. repaired:
	// when the hammer was last used. asked and askedAt: how often each drop
	// was asked for, and when the last pickup was ordered.
	let hadHp = false, hadMp = false, known = false;
	let progress = "", gainedAt = 0, repaired = 0, askedAt = 0;
	// The party: the member a skill is being brought to (0 none) and when he
	// was selected for it, and when each skill was last pressed at each
	// member ("gid:skill").
	let friend = 0, friendAt = 0;
	const given = new Map<string, number>();
	// The watch over the present monster. taken: when it became the target.
	// struck: when the first press went at it (0 not yet). hp and changed:
	// its hit points as last seen and when they last moved. still: since
	// when the player stands (0 he walks). ignored: the monsters given up
	// and until when; told: when the player was last told of one.
	// wounded: its hit points fell while it was the target, so it can be
	// got at.
	let taken = 0, struck = 0, changed = 0, still = 0, told = 0;
	let hp: number | undefined, wounded = false;
	// handed: the player gave a command himself; the monster he selected is
	// taken over on the next look. tried: how often each self buff was
	// pressed without its effect showing.
	let handed = false;
	const tried = new Map<number, number>();
	const ignored = new Map<number, number>();
	// died: when the player was first seen dead (0 he lives). revived: when
	// a resurrection scroll was last used in this death (0 not yet), and
	// scrolls: how many he carried then.
	let died = 0, revived = 0, scrolls = 0;
	const asked = new Map<number, number>();
	const passed = new Set<number>();
	let nextThink = 0;

	/*
	================
	release

	Lets go of the present monster.
	================
	*/
	function release() {
		target = 0;
		selectAt = 0;
		attacked = 0;
		cursor = 0;
		lured = 0;
		taken = 0;
		struck = 0;
		changed = 0;
		still = 0;
		hp = undefined;
		wounded = false;
	}

	/*
	================
	take

	Makes a monster the present one and gives the click that selects it.
	================
	*/
	function take( view: IngameMacroView, gid: number ): IngameMacroOrder {
		release();
		target = gid;
		taken = view.now;
		changed = view.now;
		hp = view.hpOf( gid );
		selectAt = view.now;
		returned = 0;
		return { kind: "select", gid };
	}

	/*
	================
	stuck

	Whether the present monster is to be given up now. Its hit points are
	watched from the moment it is taken; a change of them, and anything
	the macro does for the party meanwhile, starts the wait anew. The
	short wait is for a monster that was never hurt: one whose hit points
	fell can be got at, so a pause in the fight (a stun, every skill
	cooling down) does not send the macro to another monster; such a one
	is given up only after the long wait without any change.
	================
	*/
	function stuck( view: IngameMacroView ): boolean {
		const now = view.now, seen = view.hpOf( target );
		if ( seen !== hp ) {
			if ( hp !== undefined && seen !== undefined && seen < hp ) wounded = true;
			hp = seen;
			changed = now;
		}
		if ( view.moving ) still = 0;
		else still ||= now;
		const since = Math.max( taken, changed );
		if ( now - since >= INGAME_MACRO_STUCK_LONG_MS ) return true;
		return !wounded && struck !== 0 && still !== 0 &&
			now - Math.max( since, struck, still ) >= INGAME_MACRO_STUCK_MS;
	}

	/*
	================
	stop

	True when a macro was running.
	================
	*/
	function stop(): boolean {
		const was = anchor !== null;
		anchor = null;
		release();
		pressed = 0;
		returned = 0;
		raged = 0;
		known = false;
		hadHp = false;
		hadMp = false;
		progress = "";
		gainedAt = 0;
		repaired = 0;
		died = 0;
		revived = 0;
		scrolls = 0;
		friend = 0;
		friendAt = 0;
		given.clear();
		told = 0;
		ignored.clear();
		askedAt = 0;
		asked.clear();
		homeward = false;
		passed.clear();
		nextThink = 0;
		return was;
	}

	/*
	================
	home

	The walk back to the anchor, or null: the player stands at it, is on
	his way or inside an action, or the walk was ordered a moment ago.
	================
	*/
	function home( view: IngameMacroView, local: EntityState ): IngameMacroOrder | null {
		if ( !anchor || view.busy || view.moving || !samePlane( local.regionId, anchor.regionId ) ) return null;
		if ( planarDistanceSquared( anchor, local ) <= INGAME_MACRO_RETURN_SLACK * INGAME_MACRO_RETURN_SLACK ) {
			return null;
		}
		if ( returned && view.now - returned < INGAME_MACRO_RETURN_REPEAT_MS ) return null;
		returned = view.now;
		return { kind: "move", destination: { ...anchor, angle: 0 } };
	}

	/*
	================
	leave

	Whether the macro should return to town now: the potions the player
	started with are used up, or nothing was gained for the time he set.
	The first look only takes stock.
	================
	*/
	function leave( view: IngameMacroView ): boolean {
		if ( !known ) {
			known = true;
			hadHp = view.bag.hpPotions > 0;
			hadMp = view.bag.mpPotions > 0;
			progress = view.progress;
			gainedAt = view.now;
			return false;
		}
		if ( view.progress !== progress ) {
			progress = view.progress;
			gainedAt = view.now;
		}
		if ( settings.returnPotions && (hadHp && view.bag.hpPotions === 0 || hadMp && view.bag.mpPotions === 0) ) {
			return true;
		}
		return settings.returnIdle > 0 && view.now - gainedAt >= settings.returnIdle * MINUTE_MS;
	}

	/*
	================
	gather

	What the drops ask of this look: the pickup of the nearest drop the
	player may take, "wait" while he is on his way to one or it was asked
	for a moment ago, or null when there is nothing to pick up. A drop is
	asked for a few times at most, so one that cannot be taken (a full
	bag) does not hold the hunt up for ever.
	================
	*/
	function gather( view: IngameMacroView ): IngameMacroOrder | "wait" | null {
		const gid = view.drop;
		if ( !settings.pickup || !gid ) return null;
		const tries = asked.get( gid ) ?? 0;
		if ( tries >= INGAME_MACRO_PICKUP_TRIES ) return null;
		if ( view.busy || view.moving || askedAt && view.now - askedAt < INGAME_MACRO_PICKUP_REPEAT_MS ) return "wait";
		asked.set( gid, tries + 1 );
		askedAt = view.now;
		return { kind: "pickup", gid };
	}

	/*
	================
	rearm

	The next quick slot press toward a weapon set, or null. Never while a
	skill runs or one waits behind it: the weapon is changed only after
	the last skill of the old weapon is over, so no cast is cut short and
	no waiting skill loses its weapon.
	================
	*/
	function rearm( view: IngameMacroView, set: number ): IngameMacroOrder | null {
		return view.busy || view.queued ? null : view.weaponSwitch?.( set ) ?? null;
	}

	/*
	================
	upkeep

	The first buff whose effect is gone and that can be pressed now, or
	null. A buff that needs the other weapon set gets it first: the press
	of its quick slot, or "wait" while that change is on its way.
	================
	*/
	function upkeep( view: IngameMacroView, gapOpen: boolean ): IngameMacroOrder | "wait" | null {
		for ( const id of gapOpen ? settings.upkeep : [] ) {
			if ( view.effectOn( id ) || !view.skillReady( id ) ) continue;
			const set = view.weaponFor?.( id ) ?? 0;
			if ( set < 0 ) continue;
			if ( set > 0 ) return rearm( view, set ) ?? "wait";
			pressed = view.now;
			tried.set( id, (tried.get( id ) ?? 0) + 1 );
			return { kind: "skill", skillId: id };
		}
		return null;
	}

	/*
	================
	owing

	Whether a self buff is still to be cast before the next attack: its
	effect is gone and it can be pressed (now, or as soon as the running
	action and the gap between two presses are over). A buff on cooldown,
	one no weapon set serves, and one that was pressed without ever
	showing an effect do not hold the attack back.
	================
	*/
	function owing( view: IngameMacroView ): boolean {
		for ( const id of settings.upkeep ) {
			if ( view.effectOn( id ) ) {
				tried.delete( id );
				continue;
			}
			if ( !view.skillReady( id ) || (view.weaponFor?.( id ) ?? 0) < 0 ) continue;
			if ( (tried.get( id ) ?? 0) < INGAME_MACRO_BUFF_TRIES ) return true;
		}
		return false;
	}

	/*
	================
	owed

	The skill a party member is owed now, or 0: the resurrection the player
	picked when he is dead, else the first of his skills (everyone's,
	then his own) whose effect he does not hold. A skill that cannot be
	pressed now, or was pressed at him a moment ago, is passed over.
	================
	*/
	function owed( view: IngameMacroView, member: IngameMacroMember ): number {
		const fresh = ( id: number, repeat = INGAME_MACRO_PARTY_REPEAT_MS ) => {
			const at = given.get( member.gid + ":" + id );
			return view.skillReady( id ) && (at === undefined || view.now - at >= repeat);
		};
		if ( member.dead ) {
			const revive = settings.party.revive;
			return revive && fresh( revive, INGAME_MACRO_PARTY_REVIVE_REPEAT_MS ) ? revive : 0;
		}
		const own = settings.party.members.find( row => row.name === member.name )?.skills ?? [];
		for ( const id of [ ...settings.party.everyone, ...own ] ) {
			if ( !view.memberEffectOn( member.gid, id ) && fresh( id ) ) return id;
		}
		return 0;
	}

	/*
	================
	support

	What the party asks of this look: the click on a member who is owed a
	skill, the press of that skill once he is selected, "wait" while the
	selection or the last press is still on its way, or null when nobody
	inside the radius is owed anything. The monster is let go of for it:
	the hunt selects it again afterwards.
	================
	*/
	function support( view: IngameMacroView, gapOpen: boolean ): IngameMacroOrder | "wait" | null {
		if ( !anchor ) return null;
		const party = settings.party;
		if ( !party.revive && !party.everyone.length && !party.members.length ) return null;
		const reach = settings.radius * INGAME_MACRO_UNITS_PER_METRE;
		for ( const member of view.party ) {
			if ( !samePlane( member.regionId, anchor.regionId ) ) continue;
			if ( planarDistanceSquared( anchor, member ) > reach * reach ) continue;
			const id = owed( view, member );
			if ( !id ) continue;
			// A skill neither weapon set serves is not this member's for a
			// while; one of the other set gets that set first.
			const set = view.weaponFor?.( id ) ?? 0;
			if ( set < 0 ) {
				given.set( member.gid + ":" + id, view.now );
				continue;
			}
			if ( view.busy ) return "wait";
			if ( set > 0 ) return rearm( view, set ) ?? "wait";
			if ( view.selected !== member.gid ) {
				const asked = friend === member.gid && view.now - friendAt < INGAME_MACRO_SELECT_RETRY_MS;
				if ( view.selecting || asked ) return "wait";
				friend = member.gid;
				friendAt = view.now;
				changed = view.now;
				// The monster's selection is gone with this click.
				selectAt = 0;
				attacked = 0;
				return { kind: "select", gid: member.gid };
			}
			if ( !gapOpen ) return "wait";
			pressed = view.now;
			changed = view.now;
			given.set( member.gid + ":" + id, view.now );
			selectAt = 0;
			attacked = 0;
			return { kind: "skill", skillId: id, gid: member.gid };
		}
		friend = 0;
		return null;
	}

	/*
	================
	strike

	The next press at the present monster: the imbue when its effect is
	gone, else the next step of the sequence that can be pressed now, from
	the cursor on and around once, or null. A step that is pressed moves
	the cursor past it; one that is not ready is passed over and looked at
	again on the next round. The imbue is no step: it does not count for
	the lure mode.

	With weapon sets in the smooth mode, a skill of the worn weapon goes
	first, so skills of one weapon follow each other: the second set is
	put on only when no skill of the worn weapon can be pressed, and the
	main weapon again as soon as one of its skills can. In the strict mode
	the first skill of the sequence that can be pressed decides. A skill
	no set serves is passed over. Behind a running skill only a
	skill of the worn weapon is sent ahead: at the border between two
	weapons the order is finish, change, press.
	================
	*/
	function strike( view: IngameMacroView, gapOpen: boolean, ahead = false ): IngameMacroOrder | null {
		const imbue = settings.imbue;
		// ahead: the press goes behind a running skill. Only a skill waits
		// there; the imbue and the Auto Attack are pressed in the open.
		if ( !ahead && imbue && gapOpen && !view.effectOn( imbue ) && view.skillReady( imbue ) ) {
			const set = view.weaponFor?.( imbue ) ?? 0;
			if ( set > 0 ) return rearm( view, set );
			if ( set === 0 ) {
				pressed = view.now;
				return { kind: "skill", skillId: imbue };
			}
		}
		const steps = settings.sequence;
		if ( !ahead && gapOpen && view.weaponFor ) {
			// want: the set the first skill that is not of the worn weapon
			// needs. worn: a skill of the worn weapon can be pressed. The
			// strict mode lets the first skill in the sequence's order decide.
			const strict = settings.weapons.mode === "strict";
			let want = 0, worn = false;
			for ( let offset = 0; offset < steps.length && !(strict && (want || worn)); offset++ ) {
				const step = steps[(cursor + offset) % steps.length]!;
				if ( step.kind !== "skill" || !view.skillReady( step.id ) || view.wasted?.( target, step.id ) ) {
					continue;
				}
				const set = view.weaponFor( step.id );
				if ( set === 0 ) worn = true;
				else if ( set > 0 ) want ||= set;
			}
			// Smooth: the second set only when the worn one has nothing to
			// press, and back to the main weapon as soon as it has.
			const change = want && (strict || !worn || want === MAIN_SET) ? rearm( view, want ) : null;
			if ( change ) return change;
		}
		for ( let offset = 0; offset < steps.length; offset++ ) {
			const index = (cursor + offset) % steps.length, step = steps[index]!;
			if ( step.kind === "attack" ) {
				if ( ahead ) continue;
				if ( attacked && view.now - attacked < INGAME_MACRO_ATTACK_REPEAT_MS ) continue;
				attacked = view.now;
				struck ||= view.now;
				cursor = (index + 1) % steps.length;
				lured++;
				return { kind: "attack", gid: target };
			}
			if ( !gapOpen || !view.skillReady( step.id ) || (view.weaponFor?.( step.id ) ?? 0) !== 0 ) continue;
			// A skill the monster already carries, or cannot take more of, is not pressed at it.
			if ( view.wasted?.( target, step.id ) ) continue;
			pressed = view.now;
			// A skill ends the server's swinging, so the Auto Attack may be
			// pressed again as soon as its turn comes.
			attacked = 0;
			struck ||= view.now;
			cursor = (index + 1) % steps.length;
			lured++;
			return { kind: "skill", skillId: step.id, gid: target };
		}
		return null;
	}

	return {
		/*
		================
		start

		Starts the macro: at the set point when it is in reach, else at the
		place the player stands on.
		================
		*/
		start( pose: Pose, now: number, next: IngameMacroSettings ) {
			stop();
			anchor = ingameMacroAnchor( pose, next.point );
			settings = next;
			nextThink = now;
		},
		/*
		================
		retune

		New settings for a running macro. The present monster stays the
		target: a change in the window (or a skill that followed its next
		rank) must not send the macro to another monster in the middle of
		a fight. The sequence starts at its first step again, and the
		anchor stays where it is.
		================
		*/
		retune( next: IngameMacroSettings ) {
			settings = next;
			cursor = 0;
			lured = 0;
			tried.clear();
			passed.clear();
			homeward = false;
		},
		stop,
		/*
		================
		pause

		The player gave a command himself: the macro looks away for a while
		and then decides anew. The Auto Attack and the walk home may be
		ordered again at once then (his command ended both), and the watch
		over the monster starts afresh, so the pause is not counted as a
		monster that cannot be reached. True when a macro is running.
		================
		*/
		pause( now: number ): boolean {
			if ( !anchor ) return false;
			nextThink = now + INGAME_MACRO_HAND_PAUSE_MS;
			attacked = 0;
			returned = 0;
			selectAt = 0;
			friend = 0;
			still = 0;
			handed = true;
			if ( target ) changed = nextThink;
			return true;
		},
		running: () => anchor !== null,
		/*
		================
		due

		Whether a look is due: the owner gathers the world only then.
		================
		*/
		due: ( now: number ) => anchor !== null && now >= nextThink,
		/*
		================
		think

		One look. The order to give now, or null; stopped is true when the
		look ended the macro (its player died and chose that); revived is
		set on the look that finds him alive again by a scroll the macro
		used, and ignored on a look that gave a monster up and owes the
		player a word about it.
		================
		*/
		think(
			view: IngameMacroView
		): { order: IngameMacroOrder | null; stopped: boolean; revived?: true; ignored?: true; } {
			const none = { order: null, stopped: false };
			if ( !anchor || view.now < nextThink ) return none;
			nextThink = view.now + INGAME_MACRO_THINK_MS;
			const local = view.local;
			if ( !local ) return none;
			if ( local.appearanceState?.[0] === APPEARANCE_DEAD ) {
				const death = settings.death;
				if ( death === "wait" || death === "scroll" ) {
					// It goes on once he was revived: from its point, with nothing held over.
					release();
					passed.clear();
					homeward = false;
					// The scroll is the one a hand would use from the bag; where the
					// shard refuses it, or with none left, he waits for a revival.
					died ||= view.now;
					// Another player raises him: that is what he waits for, so the
					// question is answered with Yes.
					if ( view.raised ) return { order: { kind: "resurrection-consent", accept: true }, stopped: false };
					const slot = death === "scroll" ? view.bag.reviveSlot : 0;
					if ( !slot || view.now - died < INGAME_MACRO_REVIVE_DELAY_MS ) return none;
					if ( revived && view.now - revived < INGAME_MACRO_REVIVE_REPEAT_MS ) return none;
					revived = view.now;
					scrolls = view.bag.reviveScrolls;
					return { order: { kind: "item-use", slot }, stopped: false };
				}
				stop();
				return { order: death === "town" ? { kind: "rebirth", choice: REBIRTH_TOWN } : null, stopped: true };
			}
			if ( died ) {
				// He lives again. It was the macro's scroll when one was used
				// and is gone from his bag; a revival by another's skill is not.
				const spent = revived !== 0 && view.bag.reviveScrolls < scrolls;
				died = 0;
				revived = 0;
				scrolls = 0;
				if ( spent ) return { order: null, stopped: false, revived: true };
			}
			// Back to town when the player's own conditions say so: with a
			// return scroll when he carries one, and the macro ends either way.
			if ( leave( view ) && !view.busy ) {
				const slot = view.bag.returnSlot;
				stop();
				return { order: slot ? { kind: "item-use", slot } : null, stopped: true };
			}
			// Worn gear is repaired before it breaks.
			if (
				settings.repair && view.worn && view.bag.hammerSlot && !view.busy &&
				(!repaired || view.now - repaired >= INGAME_MACRO_REPAIR_REPEAT_MS)
			) {
				repaired = view.now;
				return { order: { kind: "item-use", slot: view.bag.hammerSlot }, stopped: false };
			}
			const gapOpen = !pressed || view.now - pressed >= INGAME_MACRO_PRESS_GAP_MS;
			// One action at a time, as a hand at the hotbar has it; the buffs
			// come before everything else.
			const buff = view.busy ? null : upkeep( view, gapOpen );
			if ( buff ) return { order: buff === "wait" ? null : buff, stopped: false };
			// Then the party: a member's skill comes before the next monster.
			const help = support( view, gapOpen );
			if ( help ) return { order: help === "wait" ? null : help, stopped: false };
			if ( settings.mode === "buff" ) return { order: home( view, local ), stopped: false };
			if ( homeward ) {
				// The lure mode's walk back to the anchor comes before the next monster.
				const walk = home( view, local );
				if ( walk ) return { order: walk, stopped: false };
				if ( view.busy || view.moving ) return none;
				homeward = false;
			}
			const reach = settings.radius * INGAME_MACRO_UNITS_PER_METRE;
			if ( handed ) {
				// The player clicked a monster himself: when it lives and stands
				// inside the range it is the target from now on, instead of being
				// left for the one the macro had.
				handed = false;
				const picked = view.selected !== target &&
					ingameMacroTarget(
						view.monsters.filter( monster => monster.gid === view.selected ),
						anchor,
						local,
						reach
					);
				if ( picked ) {
					ignored.delete( picked.gid );
					take( view, picked.gid );
				}
			}
			// A unique inside the range comes before every other monster, at
			// once; the fight with it is not left for another.
			const boss = settings.unique ?
				ingameMacroTarget(
					view.monsters.filter( ingameMacroUnique ),
					anchor,
					local,
					reach,
					new Set( ignored.keys() )
				) :
				undefined;
			const current = target ? view.monsters.find( monster => monster.gid === target ) : undefined;
			const held = settings.unique && !!current && ingameMacroUnique( current );
			if ( boss && !held && boss.gid !== target && !view.busy ) {
				return { order: take( view, boss.gid ), stopped: false };
			}
			// Between two monsters, and at the start, the missing self buffs
			// are cast before anything is attacked: no monster is taken while
			// one is owed, and the next look presses it.
			const owed = owing( view );
			if ( !current || current.appearanceState?.[0] === APPEARANCE_DEAD ) {
				// The fight is over, or there was none: look for the next monster.
				// A lured monster that died or left is forgotten.
				for ( const gid of passed ) {
					const monster = view.monsters.find( candidate => candidate.gid === gid );
					if ( !monster || monster.appearanceState?.[0] === APPEARANCE_DEAD ) passed.delete( gid );
				}
				release();
				// Between two monsters the drops are picked up first.
				const drop = gather( view );
				if ( drop ) return { order: drop === "wait" ? null : drop, stopped: false };
				if ( owed ) return none;
				// A monster that was given up is left alone until its time is over.
				for ( const [gid, until] of ignored ) if ( view.now >= until ) ignored.delete( gid );
				const skipped = new Set( [ ...ignored.keys(), ...(settings.mode === "lure" ? passed : []) ] );
				const next = boss ??
					ingameMacroTarget( view.monsters, anchor, local, reach, skipped, settings.priority );
				if ( !next ) return { order: home( view, local ), stopped: false };
				return { order: take( view, next.gid ), stopped: false };
			}
			if ( stuck( view ) ) {
				// It cannot be got at: left alone for a while, and the next look
				// takes another. The player is told once for a group of them.
				ignored.set( target, view.now + INGAME_MACRO_IGNORE_MS );
				release();
				if ( told && view.now - told < INGAME_MACRO_IGNORE_MS ) return none;
				told = view.now;
				return { order: null, stopped: false, ignored: true };
			}
			if ( view.selected !== target ) {
				// The server has not granted the selection: wait for it, and ask
				// again when it does not come.
				if ( view.selecting || view.now - selectAt < INGAME_MACRO_SELECT_RETRY_MS ) return none;
				selectAt = view.now;
				return { order: { kind: "select", gid: target }, stopped: false };
			}
			if ( view.busy ) {
				// While a skill runs, the next one is sent after it, as a hand
				// pressing the next key early does: the game holds one action
				// in wait, so no swing falls between two skills. One in wait is
				// all there is; a second press would only replace it.
				// A self buff that is owed is not kept waiting behind another
				// attack skill: it is pressed as soon as the running one is over.
				if ( owed || view.queued || settings.mode === "lure" && lured >= settings.lureSteps && !held ) {
					return none;
				}
				const aheadOpen = !pressed || view.now - pressed >= INGAME_MACRO_AHEAD_GAP_MS;
				return { order: strike( view, aheadOpen, true ), stopped: false };
			}
			if ( settings.mode === "lure" && lured >= settings.lureSteps && !held ) {
				// Enough at this monster: let go of it and walk back, so it follows.
				passed.add( target );
				release();
				homeward = true;
				return { order: home( view, local ), stopped: false };
			}
			// A full gauge is used on the monsters the player's rule names.
			if (
				view.berserkReady && ingameMacroBerserks( settings.berserk, current ) &&
				(!raged || view.now - raged >= INGAME_MACRO_BERSERK_REPEAT_MS)
			) {
				raged = view.now;
				return { order: { kind: "berserk" }, stopped: false };
			}
			return { order: strike( view, gapOpen ), stopped: false };
		}
	};
}
