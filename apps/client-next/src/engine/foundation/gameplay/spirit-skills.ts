/*
===========================================================================

spirit-skills.ts - the skills a worn Devil's Spirit lends its wearer

Port-only, not native to v1.150 (SRO_NASRUN, #4384). The later clients
show a worn Spirit's skills in the equipment window's skill strip
(resinfo/ifequipskillslotwnd.txt, CIFEquipSkillSlotWnd) and let its
wearer cast them unlearned. The server owns which skills those are
(nasrun.SpiritAbility): it names them in the bootstrap (spiritSkills) and
in the port-only 0x3FC9 frame whenever the worn Spirit changes, lapses or
comes off. Body: u8 count, then count x u32 skill id.

===========================================================================
*/

export const SPIRIT_SKILLS_OPCODE = 0x3fc9;
// The strip's four CIFSkillSlot nodes (GDR_AVATAR_SKILL_SLOT_01..04).
export const MAX_SPIRIT_SKILLS = 4;

// The later clients' equipment window (resinfo/ifequipment.txt, the same
// in the v1.188 VSRO and v1.696 Media.pk2; its four avatar sockets sit
// where v1.150's do): GDR_AVATAR_SLOT_05 (node 117) holds the Spirit
// under the dress socket, and GDR_AVATAR_SKILL_WND (node 500, a
// CIFEquipSkillSlotWnd) holds its skill strip under that, its slots
// placed by resinfo/ifequipskillslotwnd.txt. Rects relative to the
// equipment window, as the authored nodes'.
export const SPIRIT_SOCKET_RECT = [ 5, 172, 32, 32 ] as const;
export const SPIRIT_SKILL_STRIP_RECT = [ 0, 240, 177, 50 ] as const;
export const SPIRIT_SKILL_SLOT_X = [ 11, 52, 93, 134 ] as const;
export const SPIRIT_SKILL_SLOT_Y = 4;
export const SPIRIT_SKILL_SLOT_SIZE = 32;
// GDR_AVATAR_SKILL_SLOT_BG_01..04: a 40x40 pt_block02.ddj under each slot,
// drawn whether or not the slot holds a skill.
export const SPIRIT_SKILL_SLOT_BG_X = [ 9, 50, 91, 132 ] as const;
export const SPIRIT_SKILL_SLOT_BG_Y = 2;
export const SPIRIT_SKILL_SLOT_BG_SIZE = 40;

/*
================
spiritSkillList

A validated list: at most MAX_SPIRIT_SKILLS positive u32 ids, no repeat.
================
*/
export function spiritSkillList( value: unknown ): number[] {
	if ( value === undefined ) return [];
	if ( !Array.isArray( value ) || value.length > MAX_SPIRIT_SKILLS ) throw Error( "Invalid Spirit skills" );
	const out: number[] = [];
	for ( const id of value ) {
		if ( !Number.isInteger( id ) || id <= 0 || id > 0xffffffff || out.includes( id ) ) {
			throw Error( "Invalid Spirit skills" );
		}
		out.push( id );
	}
	return out;
}

/*
================
decodeSpiritSkills

The 0x3FC9 body's skill ids (empty: the Spirit lends nothing now).
================
*/
export function decodeSpiritSkills( payload: Uint8Array ): number[] {
	const count = payload[0];
	if ( count === undefined || payload.length !== 1 + 4 * count ) throw Error( "Invalid Spirit skills frame" );
	const view = new DataView( payload.buffer, payload.byteOffset, payload.byteLength );
	return spiritSkillList( Array.from( { length: count }, ( _, i ) => view.getUint32( 1 + 4 * i, true ) ) );
}

// The HP and MP percent a Spirit grows its wearer by: the ported rule
// (game/nasrun/ability.go SpiritAbility, the iSRO-R shard's
// _RefAbilityByItemOptLevel): 15 % + plus, the Unique's 20 % + plus, for a
// plus the table authors (0..10). Mirrored for the tooltip only; the
// server applies its own. A shard with its own table names its numbers.
const SPIRIT_BASE_GAUGE_PERCENT = 15;
const SPIRIT_UNIQUE_GAUGE_PERCENT = 20;
const SPIRIT_MAX_ABILITY_PLUS = 10;

/*
================
SpiritBonus

What a Spirit gives at one plus, as the tooltip shows it.
================
*/
export interface SpiritBonus {
	readonly hp: number;
	readonly mp: number;
	readonly str: number;
	readonly int: number;
	readonly block: number;
}

/*
================
spiritBonusList

The bootstrap's spiritBonuses (SRO_SR_CLASSIC_DEVIL_SPIRIT, server
nasrun/rules.go): one [hp, mp, str, int, block] row per plus from +0.
Absent is the ported rule.
================
*/
export function spiritBonusList( value: unknown ): SpiritBonus[] {
	if ( value === undefined ) return [];
	if ( !Array.isArray( value ) || value.length > SPIRIT_MAX_ABILITY_PLUS + 1 ) {
		throw Error( "Invalid Spirit bonuses" );
	}
	return value.map( row => {
		if ( !Array.isArray( row ) || row.length !== 5 || !row.every( n => Number.isInteger( n ) && n >= 0 ) ) {
			throw Error( "Invalid Spirit bonuses" );
		}
		const [hp, mp, str, int, block] = row as [number, number, number, number, number];
		return { hp, mp, str, int, block };
	} );
}

/*
================
spiritBonus

What a Spirit gives at plus: the shard's row (its last one for a higher
plus, as the server reads it), else the ported rule's HP and MP, or
undefined for a plus no row names.
================
*/
export function spiritBonus(
	codename: string | undefined,
	plus: number,
	shard: readonly SpiritBonus[] = []
): SpiritBonus | undefined {
	if ( !Number.isInteger( plus ) || plus < 0 || plus > SPIRIT_MAX_ABILITY_PLUS ) return undefined;
	if ( shard.length ) return shard[Math.min( plus, shard.length - 1 )];
	const unique = codename?.endsWith( "_NASRUN_UNIQUE" ) ?? false;
	const gauge = (unique ? SPIRIT_UNIQUE_GAUGE_PERCENT : SPIRIT_BASE_GAUGE_PERCENT) + plus;
	return { hp: gauge, mp: gauge, str: 0, int: 0, block: 0 };
}
