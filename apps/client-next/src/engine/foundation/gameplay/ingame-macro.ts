/*
===========================================================================

ingame-macro.ts - the Ingame Macro's settings: their bounds and their check

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). Pure: the
window and the worker both pass every settings value through here, the
window when it reads what the browser kept and the worker when a command
hands it settings, so neither trusts stored or sent data. It also says
which learned skills the macro may hold, and on which of its lists.

===========================================================================
*/
import { defaultIngameMacroWeapons, ingameMacroWeapons } from "./ingame-macro-weapons";
import type {
	IngameMacroBerserk,
	IngameMacroDeath,
	IngameMacroMode,
	IngameMacroParty,
	IngameMacroPartyMember,
	IngameMacroPoint,
	IngameMacroSettings,
	IngameMacroSkillSet,
	IngameMacroStep
} from "@/engine/contracts/ingame-macro";
import { REGION_SIZE } from "@/engine/foundation/world/world-space";
import { SKILL_TARGET_DEAD_BODY, type SkillMetadata } from "@/engine/foundation/gameplay/skill-catalog";

// Every control of the macro's window starts with the prefix, so the UI
// routes by it; the macro's line in the shard's menu carries the open id,
// so a click on it opens the window (runtime/ui/hud/ingame-macro-hud.ts).
export const INGAME_MACRO_PREFIX = "ingame-macro:";
export const INGAME_MACRO_OPEN_ID = "ingame-macro:open";

// The radius in metres: the stops the window offers and the value before
// the player chose one.
export const INGAME_MACRO_RADII = [ 5, 10, 25, 50, 75, 100, 150, 200 ] as const;
export const INGAME_MACRO_RADIUS_DEFAULT = 25;
// World units in one metre (a region's 1920 units are 192 m).
export const INGAME_MACRO_UNITS_PER_METRE = 10;
// A set point farther from the player than this (metres) is not walked to:
// the macro then starts where he stands.
export const INGAME_MACRO_POINT_REACH = 300;
// The places of the attack sequence and of the list of the player's own
// buffs (two rows of the window).
export const INGAME_MACRO_SEQUENCE_SLOTS = 8;
export const INGAME_MACRO_UPKEEP_SLOTS = 16;
// The Party tab: the skills kept active on one member (or on everyone), the
// members with skills of their own (a party of eight without the player),
// and the longest name kept (a character's name is far shorter).
export const INGAME_MACRO_PARTY_SLOTS = 8;
export const INGAME_MACRO_PARTY_MEMBERS = 7;
export const INGAME_MACRO_PARTY_NAME_MAX = 32;
// SkillMetadata.targets bits of a row another player of one's side may be
// the target of (server enterworld SkillUiTargetAlly, SkillUiTargetParty).
const SKILL_TARGET_ALLY = 16;
const SKILL_TARGET_PARTY = 32;
// The steps the lure mode presses at one monster: its ends and its default.
export const INGAME_MACRO_LURE_MIN = 1;
export const INGAME_MACRO_LURE_MAX = 4;
export const INGAME_MACRO_LURE_DEFAULT = 1;
export const INGAME_MACRO_MODES = [ "hunt", "lure", "buff" ] as const;
// The minutes without experience or skill points after which the macro
// returns to town: never, or one of two choices.
export const INGAME_MACRO_IDLE_MINUTES = [ 0, 2, 5 ] as const;
// A consumable's type word: bit 1 clear, type id 1 and 2 both 3 (bits 2..4
// and 5..6), then its family in bits 7..10 and its kind from bit 11.
const CONSUMABLE_MASK = 0x7e;
const CONSUMABLE_BITS = 0x6c;
const FAMILY_SHIFT = 7;
const KIND_SHIFT = 11;
// The families and kinds the macro reads (the server's item-use families):
// recovery potions (1: 1 HP, 2 MP), return scrolls (3/1), the resurrection
// scroll (13/6, the 60% and the 100% one alike), the repair hammer (13/7).
const FAMILY_POTION = 1;
const KIND_POTION_HP = 1;
const KIND_POTION_MP = 2;
const FAMILY_SCROLL = 3;
const KIND_RETURN_SCROLL = 1;
const FAMILY_MALL = 13;
const KIND_RESURRECTION_SCROLL = 6;
const KIND_REPAIR_HAMMER = 7;
// The line the player reads when his macro revived him with a scroll.
export const INGAME_MACRO_REVIVED_TEXT = "Macro used 1 resurrection scroll";
// The line the player reads when his macro gave a monster up, and for how
// long (seconds) the monster is then left alone.
export const INGAME_MACRO_IGNORE_SECONDS = 30;
export const INGAME_MACRO_IGNORED_TEXT = "Could not reach the monster, ignoring it for 30 seconds.";
// The first bag slot: the slots before it are worn.
const BAG_FIRST_SLOT = 13;
export const INGAME_MACRO_PRIORITIES = [ "closest", "highest", "lowest" ] as const;
export const INGAME_MACRO_BERSERKS = [ "never", "all", "champion", "giant", "party", "elite", "unique" ] as const;
// A monster's grade is the low nibble of its rarity byte (target-status.ts
// monsterGrade): 1 champion, 4 giant, 5 titan, 6 elite, 7 the strong event
// monster, 3 and 8 unique. A party monster carries the auxiliary flag 1.
const GRADE_MASK = 15;
const PARTY_FLAG = 1;
export const INGAME_MACRO_DEATHS = [ "wait", "scroll", "stop", "town" ] as const;
// The Actions window's Auto Attack row (actionwnddata 1002) and its picture.
export const INGAME_MACRO_ATTACK_ACTION_ID = 1002;
export const INGAME_MACRO_ATTACK_ICON = "action/icon_cha_auto_attack.ddj";
export const INGAME_MACRO_ATTACK_NAME = "UIIT_CTL_AUTOATTACK_TT";

/*
================
defaultIngameMacroSettings

The settings of a character that never opened the window: no set point,
the default radius, hunting with the Auto Attack alone, and a death ends
the macro. A first start already fights.
================
*/
export function defaultIngameMacroSettings(): IngameMacroSettings {
	return {
		point: null,
		radius: INGAME_MACRO_RADIUS_DEFAULT,
		priority: "closest",
		berserk: "never",
		mode: "hunt",
		lureSteps: INGAME_MACRO_LURE_DEFAULT,
		death: "stop",
		pickup: false,
		repair: false,
		unique: false,
		returnPotions: false,
		returnIdle: 0,
		imbue: 0,
		sequence: [ { kind: "attack" } ],
		upkeep: [],
		party: { revive: 0, everyone: [], members: [] },
		weapons: defaultIngameMacroWeapons(),
		preset: 0,
		spare: { imbue: 0, sequence: [ { kind: "attack" } ], upkeep: [] }
	};
}

/*
================
ingameMacroRadius

The stop nearest to the value; anything that is no number is the default.
================
*/
export function ingameMacroRadius( value: unknown ): number {
	if ( typeof value !== "number" || !Number.isFinite( value ) ) return INGAME_MACRO_RADIUS_DEFAULT;
	const stops: readonly number[] = INGAME_MACRO_RADII;
	let best = stops[0]!;
	for ( const stop of stops ) {
		if ( Math.abs( stop - value ) < Math.abs( best - value ) ) best = stop;
	}
	return best;
}

/*
================
ingameMacroRadiusStep

The stop after (direction 1) or before (-1) the radius, or the radius
itself at an end of the list.
================
*/
export function ingameMacroRadiusStep( radius: number, direction: 1 | -1 ): number {
	const stops: readonly number[] = INGAME_MACRO_RADII;
	const index = stops.indexOf( ingameMacroRadius( radius ) ) + direction;
	return stops[Math.max( 0, Math.min( stops.length - 1, index ) )]!;
}

/*
================
skillNumber

A skill id out of an untrusted value, or 0.
================
*/
function skillNumber( value: unknown ): number {
	return typeof value === "number" && Number.isInteger( value ) && value > 0 ? value : 0;
}

/*
================
skillList

A list of skill ids out of an untrusted value: cut to its places, every
entry a skill id and none twice.
================
*/
function skillList( value: unknown, slots: number ): number[] {
	const out: number[] = [];
	for ( const raw of Array.isArray( value ) ? value : [] ) {
		if ( out.length === slots ) break;
		const id = skillNumber( raw );
		if ( id && !out.includes( id ) ) out.push( id );
	}
	return out;
}

/*
================
ingameMacroParty

The party settings out of an untrusted value. A member without a skill is
not kept, and no name is kept twice.
================
*/
export function ingameMacroParty( value: unknown ): IngameMacroParty {
	const record = value && typeof value === "object" && !Array.isArray( value ) ?
		value as Record<string, unknown> :
		{};
	const members: IngameMacroPartyMember[] = [];
	for ( const raw of Array.isArray( record.members ) ? record.members : [] ) {
		if ( members.length === INGAME_MACRO_PARTY_MEMBERS ) break;
		if ( !raw || typeof raw !== "object" ) continue;
		const { name, skills } = raw as { name?: unknown; skills?: unknown; };
		if ( typeof name !== "string" || !name || name.length > INGAME_MACRO_PARTY_NAME_MAX ) continue;
		if ( members.some( other => other.name === name ) ) continue;
		const list = skillList( skills, INGAME_MACRO_PARTY_SLOTS );
		if ( list.length ) members.push( { name, skills: list } );
	}
	return {
		revive: skillNumber( record.revive ),
		everyone: skillList( record.everyone, INGAME_MACRO_PARTY_SLOTS ),
		members
	};
}

/*
================
ingameMacroPoint

A set point out of an untrusted value, or null.
================
*/
export function ingameMacroPoint( value: unknown ): IngameMacroPoint | null {
	if ( !value || typeof value !== "object" ) return null;
	const { regionId, x, y, z } = value as Record<string, unknown>;
	if ( typeof regionId !== "number" || !Number.isInteger( regionId ) || regionId < 1 || regionId > 65535 ) {
		return null;
	}
	if ( typeof x !== "number" || typeof y !== "number" || typeof z !== "number" ) return null;
	if ( !Number.isFinite( x ) || !Number.isFinite( y ) || !Number.isFinite( z ) ) return null;
	return { regionId, x, y, z };
}

/*
================
skillSet

The skill lists of one preset from an untrusted record: the imbue, the
attack sequence and the self buffs, each cut to its places, every entry
well formed and none twice.
================
*/
function skillSet( record: Record<string, unknown> ): IngameMacroSkillSet {
	const sequence: IngameMacroStep[] = [];
	for ( const raw of Array.isArray( record.sequence ) ? record.sequence : [] ) {
		if ( sequence.length === INGAME_MACRO_SEQUENCE_SLOTS ) break;
		if ( !raw || typeof raw !== "object" ) continue;
		const step = raw as { kind?: unknown; id?: unknown; };
		if ( step.kind === "attack" ) {
			if ( !sequence.some( other => other.kind === "attack" ) ) sequence.push( { kind: "attack" } );
			continue;
		}
		const id = skillNumber( step.id );
		if ( step.kind !== "skill" || !id ) continue;
		if ( !sequence.some( other => other.kind === "skill" && other.id === id ) ) {
			sequence.push( { kind: "skill", id } );
		}
	}
	return {
		imbue: skillNumber( record.imbue ),
		sequence,
		upkeep: skillList( record.upkeep, INGAME_MACRO_UPKEEP_SLOTS )
	};
}

/*
================
ingameMacroPreset

The settings with the other preset in use: its lists become the lists the
macro works with, and the lists used until now are kept as the spare. The
same object comes back for the preset already in use.
================
*/
export function ingameMacroPreset( settings: IngameMacroSettings, preset: number ): IngameMacroSettings {
	if ( preset !== 0 && preset !== 1 || preset === settings.preset ) return settings;
	return {
		...settings,
		...settings.spare,
		preset,
		spare: { imbue: settings.imbue, sequence: settings.sequence, upkeep: settings.upkeep }
	};
}

/*
================
ingameMacroMoved

A list with the entry at `from` moved to the place `to`, the others
closing up; the same list when either place is outside it.
================
*/
export function ingameMacroMoved<Entry>( list: readonly Entry[], from: number, to: number ): readonly Entry[] {
	if (
		from === to || !Number.isInteger( from ) || from < 0 || from >= list.length || !Number.isInteger( to ) || to < 0
	) {
		return list;
	}
	const next = [ ...list ], [entry] = next.splice( from, 1 );
	next.splice( Math.min( to, next.length ), 0, entry! );
	return next;
}

/*
================
ingameMacroSettings

Settings from an untrusted value (browser storage, a command): every field
inside its bounds, both lists cut to their places, every entry well formed
and none twice. A field an older window did not keep reads as its default.
A value that is no settings object at all is the default.
================
*/
export function ingameMacroSettings( value: unknown ): IngameMacroSettings {
	const defaults = defaultIngameMacroSettings();
	if ( !value || typeof value !== "object" || Array.isArray( value ) ) return defaults;
	const record = value as Record<string, unknown>;
	const { imbue, sequence, upkeep } = skillSet( record );
	const lure = typeof record.lureSteps === "number" && Number.isInteger( record.lureSteps ) ?
		Math.max( INGAME_MACRO_LURE_MIN, Math.min( INGAME_MACRO_LURE_MAX, record.lureSteps ) ) :
		defaults.lureSteps;
	return {
		point: ingameMacroPoint( record.point ),
		radius: ingameMacroRadius( record.radius ),
		priority: INGAME_MACRO_PRIORITIES.find( priority => priority === record.priority ) ?? defaults.priority,
		berserk: INGAME_MACRO_BERSERKS.find( berserk => berserk === record.berserk ) ?? defaults.berserk,
		mode: INGAME_MACRO_MODES.find( mode => mode === record.mode ) ?? defaults.mode,
		lureSteps: lure,
		death: INGAME_MACRO_DEATHS.find( death => death === record.death ) ?? defaults.death,
		pickup: record.pickup === true,
		repair: record.repair === true,
		unique: record.unique === true,
		returnPotions: record.returnPotions === true,
		returnIdle: INGAME_MACRO_IDLE_MINUTES.find( minutes => minutes === record.returnIdle ) ?? defaults.returnIdle,
		imbue,
		sequence,
		upkeep,
		party: ingameMacroParty( record.party ),
		weapons: ingameMacroWeapons( record.weapons ),
		preset: record.preset === 1 ? 1 : 0,
		// A window that knew no presets kept none: the second one starts as the default.
		spare: record.spare && typeof record.spare === "object" ?
			skillSet( record.spare as Record<string, unknown> ) :
			defaults.spare
	};
}

// The strength of a unique (ingameMacroStrength).
const UNIQUE_STRENGTH = 4;

/*
================
ingameMacroStrength

How strong a monster's grade is, for the berserk rule: 0 a normal monster,
1 a champion, 2 a giant or a titan, 3 an elite or a strong event monster,
4 a unique.
================
*/
export function ingameMacroStrength( rarity: number | undefined ): number {
	switch ( (rarity ?? 0) & GRADE_MASK ) {
		case 1:
			return 1;
		case 4:
		case 5:
			return 2;
		case 6:
		case 7:
			return 3;
		case 3:
		case 8:
			return 4;
	}
	return 0;
}

/*
================
ingameMacroUnique

Whether a monster is a unique.
================
*/
export function ingameMacroUnique( monster: { readonly rarity?: number; } ): boolean {
	return ingameMacroStrength( monster.rarity ) >= UNIQUE_STRENGTH;
}

/*
================
ingameMacroBerserks

Whether the berserk rule names this monster.
================
*/
export function ingameMacroBerserks(
	rule: IngameMacroBerserk,
	monster: { readonly rarity?: number; readonly rarityAuxIcon?: number; }
): boolean {
	const strength = ingameMacroStrength( monster.rarity );
	switch ( rule ) {
		case "all":
			return true;
		case "champion":
			return strength >= 1;
		case "giant":
			return strength >= 2;
		case "elite":
			return strength >= 3;
		case "unique":
			return strength >= UNIQUE_STRENGTH;
		case "party":
			return monster.rarityAuxIcon === PARTY_FLAG;
	}
	return false;
}

/*
================
ingameMacroAttackSkill

Whether the macro may press this skill at a monster: a row that aims at a
target. Ground-target rows and the racial base attack (the Auto Attack
step stands for it) are left out.
================
*/
export function ingameMacroAttackSkill( skill: SkillMetadata ): boolean {
	return skill.targetRequired && !skill.groundTarget && !skill.basicAttack;
}

/*
================
ingameMacroUpkeepSkill

Whether the macro may keep this skill active: a row the caster presses
without a target, which is every buff on himself and every imbue. A
passive is not pressed at all; the catalog does not name passives, and
the sign of one is a row with neither an action time nor a cooldown.
================
*/
export function ingameMacroUpkeepSkill( skill: SkillMetadata ): boolean {
	if ( skill.targetRequired || skill.groundTarget || skill.basicAttack ) return false;
	return (skill.actionMs ?? 0) > 0 || skill.cooldownMs > 0;
}

/*
================
ingameMacroFriendSkill

Whether the macro may keep this skill active on another member of the
party: a row aimed at a target that a player of one's own side may be.
The rows for the dead are the resurrection's (ingameMacroReviveSkill).
================
*/
export function ingameMacroFriendSkill( skill: SkillMetadata ): boolean {
	if ( !skill.targetRequired || skill.groundTarget || skill.basicAttack ) return false;
	const targets = skill.targets ?? 0;
	return (targets & (SKILL_TARGET_ALLY | SKILL_TARGET_PARTY)) !== 0 && (targets & SKILL_TARGET_DEAD_BODY) === 0;
}

/*
================
ingameMacroReviveSkill

Whether this skill raises a dead member of the party: a row aimed at the
body of a player of one's own side.
================
*/
export function ingameMacroReviveSkill( skill: SkillMetadata ): boolean {
	if ( !skill.targetRequired || skill.groundTarget || skill.basicAttack ) return false;
	const targets = skill.targets ?? 0;
	return (targets & (SKILL_TARGET_ALLY | SKILL_TARGET_PARTY)) !== 0 && (targets & SKILL_TARGET_DEAD_BODY) !== 0;
}

// How many of the Warlock's lasting curses (Blaze, Toxin, Decayed, Curse
// Breath and their second forms) one caster may hold on one target: the
// outgoing count of their link. The client's skill catalogue does not
// carry that word, so the rule is named here; the server refuses the
// third, and the same curse twice.
export const INGAME_MACRO_LINKED_CURSES = 2;
const LINKED_CURSE_NAME = "_WARLOCK_DOTA_";

/*
================
ingameMacroLinkedCurse

Whether a skill, by the symbol of its name, is one of those curses.
================
*/
export function ingameMacroLinkedCurse( nameSymbol: string | undefined ): boolean {
	return !!nameSymbol && nameSymbol.includes( LINKED_CURSE_NAME );
}

/*
================
ingameMacroChargesSpent

Port-only (server SRO_SR_CLASSIC_DOT_CHARGES): whether
a lasting curse has no charge left for a target. The shard tells how many
targets one caster holds one curse on (charges; 0 is native, no count).
The caster's own half of each curse he holds is an effect on himself that
names the target as its subject, so the targets are counted from those.
A target that already carries the curse needs no charge.
================
*/
export function ingameMacroChargesSpent(
	effects: readonly { readonly gid: number; readonly skill: number; readonly subject?: { readonly gid: number; }; }[],
	caster: number,
	skill: number,
	target: number,
	charges: number
): boolean {
	if ( charges <= 0 ) return false;
	const held = new Set<number>();
	for ( const effect of effects ) {
		if ( effect.gid === caster && effect.skill === skill && effect.subject ) held.add( effect.subject.gid );
	}
	return !held.has( target ) && held.size >= charges;
}

/*
================
linkedCurseRefused

Whether the server will refuse the local caster's lasting curse on a
target, from what the caster holds: the same curse already on that target
(0x300c), two of his curses on it (0x3029), or, with the shard's charges,
no charge left. The press itself uses this beside the macro: a press the
server refuses must not be predicted, or its cast plays and snaps back
(press-admission.ts). curses are the effects of the curse skills alone.
================
*/
export function linkedCurseRefused(
	curses: readonly { readonly gid: number; readonly skill: number; readonly subject?: { readonly gid: number; }; }[],
	hold: { readonly caster: number; readonly skill: number; readonly target: number; readonly charges: number; }
): boolean {
	const onTarget = new Set<number>();
	for ( const effect of curses ) {
		if ( effect.gid === hold.caster && effect.subject?.gid === hold.target ) onTarget.add( effect.skill );
	}
	if ( onTarget.has( hold.skill ) || onTarget.size >= INGAME_MACRO_LINKED_CURSES ) return true;
	return ingameMacroChargesSpent( curses, hold.caster, hold.skill, hold.target, hold.charges );
}

/*
================
ingameMacroOffered

The learned skills the window offers for one of the macro's lists, in the
order they were learned, each skill once.
================
*/
export function ingameMacroOffered(
	learned: readonly number[],
	index: ReadonlyMap<number, SkillMetadata> | undefined,
	admits: ( skill: SkillMetadata ) => boolean
): SkillMetadata[] {
	const out: SkillMetadata[] = [], seen = new Set<number>();
	for ( const id of learned ) {
		if ( seen.has( id ) ) continue;
		seen.add( id );
		const skill = index?.get( id );
		if ( skill && admits( skill ) ) out.push( skill );
	}
	return out;
}

/*
================
ingameMacroFollowRanks

The settings with every skill the player no longer holds replaced by the
rank of the same skill he holds now. A list names a skill by the row of
the rank that was picked; learning the next rank takes that row out of
the learned skills (the quick slots are rewritten the same way, 0xB2CB),
so without this the entry would point at nothing. A skill with no learned
rank at all keeps its entry. The same object comes back when nothing moved.
================
*/
export function ingameMacroFollowRanks(
	settings: IngameMacroSettings,
	learned: readonly number[],
	index: ReadonlyMap<number, Pick<SkillMetadata, "group">>
): IngameMacroSettings {
	let moved = false;
	const held = new Set( learned );
	const now = ( id: number ): number => {
		const group = id && !held.has( id ) ? index.get( id )?.group : 0;
		if ( !group ) return id;
		const rank = learned.find( other => index.get( other )?.group === group );
		if ( rank === undefined ) return id;
		moved = true;
		return rank;
	};
	const next: IngameMacroSettings = {
		...settings,
		imbue: now( settings.imbue ),
		sequence: settings.sequence.map( step => step.kind === "skill" ? { kind: "skill", id: now( step.id ) } : step ),
		upkeep: settings.upkeep.map( now ),
		spare: {
			imbue: now( settings.spare.imbue ),
			sequence: settings.spare.sequence.map( step =>
				step.kind === "skill" ? { kind: "skill", id: now( step.id ) } : step
			),
			upkeep: settings.spare.upkeep.map( now )
		},
		party: {
			revive: now( settings.party.revive ),
			everyone: settings.party.everyone.map( now ),
			members: settings.party.members.map( member => ({ name: member.name, skills: member.skills.map( now ) }) )
		}
	};
	return moved ? next : settings;
}

/*
================
ingameMacroForgetSkills

The settings with every skill taken out of the lists: no imbue, no skill
step in the sequence, nothing kept active, no party skill and no revive.
What is not a skill (the other steps, the radius, the point, the potions)
stays. A skill reset (reset-scroll.ts) leaves the lists like this, so they
name nothing the player no longer holds. The same object comes back when
no list named a skill.
================
*/
export function ingameMacroForgetSkills( settings: IngameMacroSettings ): IngameMacroSettings {
	const named = settings.imbue !== 0 || settings.upkeep.length > 0 || settings.party.revive !== 0 ||
		settings.party.everyone.length > 0 || settings.party.members.length > 0 ||
		settings.sequence.some( step => step.kind === "skill" );
	if ( !named ) return settings;
	return {
		...settings,
		imbue: 0,
		sequence: settings.sequence.filter( step => step.kind !== "skill" ),
		upkeep: [],
		party: { ...settings.party, revive: 0, everyone: [], members: [] }
	};
}

/*
================
ingameMacroEffectOn

Whether the caster already holds what this skill gives: one of his active
effects comes from this skill or from a skill of its group (another rank
of the same buff). held are the skills whose effects he holds.
================
*/
export function ingameMacroEffectOn(
	skill: Pick<SkillMetadata, "id" | "group">,
	held: readonly Pick<SkillMetadata, "id" | "group">[]
): boolean {
	return held.some( other => other.id === skill.id || !!skill.group && other.group === skill.group );
}

// The ring that shows the radius on the minimap: the gap between two of
// its dots along the ring, and the fewest and the most dots it has.
export const INGAME_MACRO_RING_DOT_GAP = 6;
export const INGAME_MACRO_RING_DOTS_MIN = 16;
export const INGAME_MACRO_RING_DOTS_MAX = 120;

/*
================
ingameMacroRing

The dots of a ring on the minimap, as offsets from the minimap's middle:
a circle of the given radius (pixels) around the centre (the set point's
offset), evenly dotted. Only the dots inside the minimap's own reach (a
circle around its middle) are returned, so a ring larger than the minimap
shows as the arc that crosses it.
================
*/
export function ingameMacroRing(
	centre: readonly [number, number],
	radius: number,
	reach: number
): (readonly [number, number])[] {
	if ( !(radius > 0) || !(reach > 0) ) return [];
	const count = Math.max(
		INGAME_MACRO_RING_DOTS_MIN,
		Math.min( INGAME_MACRO_RING_DOTS_MAX, Math.round( 2 * Math.PI * radius / INGAME_MACRO_RING_DOT_GAP ) )
	);
	const dots: (readonly [number, number])[] = [];
	for ( let index = 0; index < count; index++ ) {
		const angle = index * 2 * Math.PI / count;
		const x = centre[0] + radius * Math.cos( angle ), y = centre[1] + radius * Math.sin( angle );
		if ( x * x + y * y <= reach * reach ) dots.push( [ x, y ] );
	}
	return dots;
}

/*
================
ingameMacroRingPixels

A radius in metres as pixels of the minimap at its zoom: the minimap draws
one region (REGION_SIZE world units) zoom pixels wide (minimap-markers.ts
minimapOffset).
================
*/
export function ingameMacroRingPixels( radius: number, zoom: number ): number {
	return radius * INGAME_MACRO_UNITS_PER_METRE * zoom / REGION_SIZE;
}

/*
================
IngameMacroBag

What the macro reads from the player's bag: how many HP and MP potions he
carries, the bag slots of a return scroll, of a resurrection scroll and
of a repair hammer (0 none), and how many resurrection scrolls he carries.
================
*/
export interface IngameMacroBag {
	readonly hpPotions: number;
	readonly mpPotions: number;
	readonly returnSlot: number;
	readonly reviveSlot: number;
	readonly reviveScrolls: number;
	readonly hammerSlot: number;
}

/*
================
ingameMacroBag

Reads the bag rows (worn slots are passed over). The first return scroll,
the first resurrection scroll and the first repair hammer are the ones the
macro uses.
================
*/
export function ingameMacroBag(
	rows: readonly { readonly slot: number; readonly typeFlags: number; readonly quantity: number; }[]
): IngameMacroBag {
	let hpPotions = 0, mpPotions = 0, returnSlot = 0, reviveSlot = 0, reviveScrolls = 0, hammerSlot = 0;
	for ( const row of rows ) {
		if ( row.slot < BAG_FIRST_SLOT || (row.typeFlags & CONSUMABLE_MASK) !== CONSUMABLE_BITS ) continue;
		const family = row.typeFlags >>> FAMILY_SHIFT & 15, kind = row.typeFlags >>> KIND_SHIFT;
		if ( family === FAMILY_POTION && kind === KIND_POTION_HP ) hpPotions += row.quantity;
		else if ( family === FAMILY_POTION && kind === KIND_POTION_MP ) mpPotions += row.quantity;
		else if ( family === FAMILY_SCROLL && kind === KIND_RETURN_SCROLL ) returnSlot ||= row.slot;
		else if ( family === FAMILY_MALL && kind === KIND_RESURRECTION_SCROLL ) {
			reviveSlot ||= row.slot;
			reviveScrolls += row.quantity;
		} else if ( family === FAMILY_MALL && kind === KIND_REPAIR_HAMMER ) hammerSlot ||= row.slot;
	}
	return { hpPotions, mpPotions, returnSlot, reviveSlot, reviveScrolls, hammerSlot };
}
