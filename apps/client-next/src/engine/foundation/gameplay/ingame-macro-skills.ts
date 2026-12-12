/*
===========================================================================

ingame-macro-skills.ts - the shard's table of the Ingame Macro's skill lists

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). The shard names
for every skill the lists of the macro it may stand on: the attack
sequence, the self buffs, the imbue, the party's skills, or none. It sends
the table once at world entry (0x3FEB); the window then offers a learned
skill only where the table puts it, and a skill the table does not name
is not offered at all.

A shard that sends no table leaves the window with the rough rule it had
before (ingame-macro.ts: by what a skill is aimed at).

Settings made before the table, or under another table, are sorted once:
a skill that stands on a list the table does not give it moves to a list
the table does give it, when there is room, and is dropped otherwise.

===========================================================================
*/
import type { IngameMacroSettings, IngameMacroStep } from "@/engine/contracts/ingame-macro";
import type { WireFrame } from "@/engine/contracts/network";
import {
	INGAME_MACRO_PARTY_SLOTS,
	INGAME_MACRO_SEQUENCE_SLOTS,
	INGAME_MACRO_UPKEEP_SLOTS,
	ingameMacroAttackSkill,
	ingameMacroFriendSkill,
	ingameMacroOffered,
	ingameMacroPreset,
	ingameMacroReviveSkill,
	ingameMacroUpkeepSkill
} from "./ingame-macro";
import type { SkillMetadata } from "./skill-catalog";

export const OP_INGAME_MACRO_SKILLS = 0x3feb;
const SKILLS_VERSION = 1;
// The lists, as the bits of a skill's set.
export const INGAME_MACRO_LIST_ATTACK = 1;
export const INGAME_MACRO_LIST_SELF_BUFF = 2;
export const INGAME_MACRO_LIST_IMBUE = 4;
export const INGAME_MACRO_LIST_PARTY = 8;
const LIST_MASK = 15;
// A table names at most this many skills: far above what a game has.
const SKILLS_MAX = 20000;

/*
================
IngameMacroLists

The lists of every skill the shard's table names, by the skill's group
(the number all its levels share).
================
*/
export type IngameMacroLists = ReadonlyMap<number, number>;

/*
================
ingameMacroSkillsPacket

The table of a 0x3FEB frame, or null for any other frame. A body the
client cannot read is a protocol error.
================
*/
export function ingameMacroSkillsPacket( frame: WireFrame ): IngameMacroLists | null {
	if ( frame.opcode !== OP_INGAME_MACRO_SKILLS ) return null;
	let body: unknown;
	try {
		body = JSON.parse( new TextDecoder( "utf-8", { fatal: true } ).decode( frame.payload ) );
	} catch {
		throw Error( "Invalid Ingame Macro skill table" );
	}
	const value = body as { version?: unknown; skills?: unknown; };
	if (
		!value || value.version !== SKILLS_VERSION || !Array.isArray( value.skills ) || value.skills.length > SKILLS_MAX
	) throw Error( "Invalid Ingame Macro skill table" );
	const lists = new Map<number, number>();
	for ( const row of value.skills ) {
		const [group, set] = Array.isArray( row ) && row.length === 2 ? row as unknown[] : [];
		if (
			typeof group !== "number" || !Number.isInteger( group ) || group < 1 || typeof set !== "number" ||
			!Number.isInteger( set ) || set < 0 || set > LIST_MASK || lists.has( group )
		) throw Error( "Invalid Ingame Macro skill row" );
		lists.set( group, set );
	}
	return lists;
}

/*
================
ingameMacroOnList

Whether a skill of this group stands on a list. Without a table the rough
rule's answer counts.
================
*/
export function ingameMacroOnList(
	lists: IngameMacroLists | undefined,
	group: number,
	list: number,
	rough: boolean
): boolean {
	return lists ? ((lists.get( group ) ?? 0) & list) !== 0 : rough;
}

/*
================
rough

The rule the window sorted by before the table: what a skill is aimed at.
================
*/
function rough( skill: SkillMetadata, list: number ): boolean {
	if ( list === INGAME_MACRO_LIST_ATTACK ) return ingameMacroAttackSkill( skill );
	if ( list === INGAME_MACRO_LIST_PARTY ) return ingameMacroFriendSkill( skill ) || ingameMacroReviveSkill( skill );
	return ingameMacroUpkeepSkill( skill );
}

/*
================
ingameMacroListed

The learned skills the window offers for a list, each skill once: those
the shard's table puts on it, or without a table those the rough rule
admits. raises narrows the party's skills to those for the dead (true) or
for the living (false). The racial base attack is never one of them.
================
*/
export function ingameMacroListed(
	learned: readonly number[],
	index: ReadonlyMap<number, SkillMetadata> | undefined,
	lists: IngameMacroLists | undefined,
	list: number,
	raises?: boolean
): SkillMetadata[] {
	return ingameMacroOffered(
		learned,
		index,
		skill =>
			!skill.basicAttack && ingameMacroOnList( lists, skill.group, list, rough( skill, list ) ) &&
			(raises === undefined || ingameMacroReviveSkill( skill ) === raises)
	);
}

/*
================
ingameMacroSortSettings

The settings with every skill on a list the table gives it. index says
the group of a skill (none known: such a skill is left where it stands, the
catalogue may not be here yet). An attack skill on the wrong list moves to
the attack sequence, a self buff to the self buffs, an imbue to the imbue
box, each only into a free place; a party skill on a wrong party row and
everything the table gives no list are dropped. Both presets are sorted
(other marks the pass over the second one). The same object comes back
when nothing moved.
================
*/
export function ingameMacroSortSettings(
	settings: IngameMacroSettings,
	lists: IngameMacroLists,
	index: ReadonlyMap<number, Pick<SkillMetadata, "group">>,
	other = false
): IngameMacroSettings {
	const groupOf = ( id: number ) => index.get( id )?.group ?? 0;
	const on = ( id: number, list: number ) => {
		const group = groupOf( id );
		return group === 0 || ((lists.get( group ) ?? 0) & list) !== 0;
	};
	const sequence: IngameMacroStep[] = [], upkeep: number[] = [], strays: number[] = [];
	let imbue = settings.imbue, moved = false;
	for ( const step of settings.sequence ) {
		if ( step.kind !== "skill" || on( step.id, INGAME_MACRO_LIST_ATTACK ) ) sequence.push( step );
		else strays.push( step.id );
	}
	for ( const id of settings.upkeep ) {
		if ( on( id, INGAME_MACRO_LIST_SELF_BUFF ) ) upkeep.push( id );
		else strays.push( id );
	}
	if ( imbue && !on( imbue, INGAME_MACRO_LIST_IMBUE ) ) {
		strays.push( imbue );
		imbue = 0;
	}
	for ( const id of strays ) {
		moved = true;
		const has = ( list: number ) => groupOf( id ) !== 0 && on( id, list );
		if ( has( INGAME_MACRO_LIST_IMBUE ) && !imbue ) imbue = id;
		else if (
			has( INGAME_MACRO_LIST_ATTACK ) && sequence.length < INGAME_MACRO_SEQUENCE_SLOTS &&
			!sequence.some( step => step.kind === "skill" && step.id === id )
		) sequence.push( { kind: "skill", id } );
		else if (
			has( INGAME_MACRO_LIST_SELF_BUFF ) && upkeep.length < INGAME_MACRO_UPKEEP_SLOTS && !upkeep.includes( id )
		) upkeep.push( id );
	}
	const party = ( skills: readonly number[] ) => {
		const kept = skills.filter( id => on( id, INGAME_MACRO_LIST_PARTY ) ).slice( 0, INGAME_MACRO_PARTY_SLOTS );
		if ( kept.length !== skills.length ) moved = true;
		return kept;
	};
	const everyone = party( settings.party.everyone );
	const members = settings.party.members.map( member => ({ name: member.name, skills: party( member.skills ) }) );
	const revive = settings.party.revive && !on( settings.party.revive, INGAME_MACRO_LIST_PARTY ) ?
		0 :
		settings.party.revive;
	if ( revive !== settings.party.revive ) moved = true;
	const sorted: IngameMacroSettings = moved ?
		{
			...settings,
			imbue,
			sequence,
			upkeep,
			party: { revive, everyone, members: members.filter( member => member.skills.length > 0 ) }
		} :
		settings;
	// The other preset is sorted the same way: once as the one in use.
	if ( other ) return sorted;
	const swapped = ingameMacroPreset( sorted, 1 - sorted.preset );
	const spare = ingameMacroSortSettings( swapped, lists, index, true );
	return spare === swapped ? sorted : ingameMacroPreset( spare, sorted.preset );
}
