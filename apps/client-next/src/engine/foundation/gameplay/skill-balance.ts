/*
===========================================================================

skill-balance.ts - what a shard's own skill rules tell the client

Port-only, not native. Two optional facts of the world-entry blob, both
absent on a shard that runs the original game:

	skillBalance	the parameter words the server wrote into skill rows
			(SRO_SR_CLASSIC_SKILL_BALANCE). The tooltip writes the
			same words into its own copy of the row, so it shows what
			the server applies. Its presence also brings the shard's
			own player skills (OWN_SKILL_FIRST..OWN_SKILL_LAST) onto
			the skill board.
	stageLevelCap	the level the shard's progressive cap stops characters
			at (SRO_PROGRESSIVE_CAP). The skill board ends each skill
			at the last rank that cap lets a character learn.

This module only reads and validates them. The server owns both.

===========================================================================
*/

/** The shard's own player skills (server: skillbalance.OwnSkillFirst/Last). */
export const OWN_SKILL_FIRST = 8001000;
export const OWN_SKILL_LAST = 8001999;

/** A skill row's parameter tail holds 49 words. */
const TAIL_WORDS = 49;
const MAX_ROWS = 4096;
const MAX_LEVEL_CAP = 140;

export interface SkillBalanceRow {
	readonly id: number;
	/** Tail index the words start at. */
	readonly at: number;
	readonly words: readonly number[];
}

export interface SkillBalance {
	/** Changes when the rows do: consumers key their caches on it. */
	readonly key: string;
	readonly rows: readonly SkillBalanceRow[];
}

/*
================
isOwnSkill
================
*/
export function isOwnSkill( id: number ): boolean {
	return id >= OWN_SKILL_FIRST && id <= OWN_SKILL_LAST;
}

/*
================
isWord
================
*/
function isWord( value: unknown ): value is number {
	return typeof value === "number" && Number.isInteger( value ) && value >= 0 && value <= 0xffffffff;
}

/*
================
skillBalanceFromBootstrap

Absent means the original skills. A malformed publication is refused: a
tooltip that silently differs from the server is worse than an error.
================
*/
export function skillBalanceFromBootstrap( value: unknown ): SkillBalance | undefined {
	const published = (value as { skillBalance?: unknown; } | null | undefined)?.skillBalance;
	if ( published === undefined || published === null ) return undefined;
	const list = (published as { rows?: unknown; }).rows;
	// The server writes no rows as null (an empty Go slice).
	const source = list === null || list === undefined ? [] : list;
	if ( !Array.isArray( source ) || source.length > MAX_ROWS ) throw new Error( "Invalid skill balance" );
	const rows: SkillBalanceRow[] = [], seen = new Set<number>();
	let key = "";
	for ( const entry of source ) {
		const { id, at, words } = (entry ?? {}) as { id?: unknown; at?: unknown; words?: unknown; };
		if (
			!isWord( id ) || id === 0 || seen.has( id ) || !isWord( at ) || !Array.isArray( words ) ||
			words.length === 0 || at + words.length > TAIL_WORDS || !words.every( isWord )
		) {
			throw new Error( "Invalid skill balance row" );
		}
		seen.add( id );
		rows.push( { id, at, words: words as number[] } );
		key += id + "@" + at + ":" + words.join( "," ) + ";";
	}
	return { key, rows };
}

/*
================
stageLevelCapFromBootstrap

Absent means no stage: the original board.
================
*/
export function stageLevelCapFromBootstrap( value: unknown ): number | undefined {
	const cap = (value as { stageLevelCap?: unknown; } | null | undefined)?.stageLevelCap;
	if ( cap === undefined || cap === null ) return undefined;
	if ( typeof cap !== "number" || !Number.isInteger( cap ) || cap < 1 || cap > MAX_LEVEL_CAP ) {
		throw new Error( "Invalid stage level cap" );
	}
	return cap;
}
