/*
===========================================================================

auto-points.ts - the point ticks: Auto Str/Int, Max Mastery, Max Skills

Port-only, not native. The original spends a stat point, a mastery level
and a skill level by one click each. On a shard that offers them (server
SRO_SR_CLASSIC_AUTO_STAT_POINTS, SRO_SR_CLASSIC_MAX_MASTERY and
SRO_SR_CLASSIC_MAX_SKILLS, told at world entry) the character window shows
a tick beside Str and beside Int, and a mastery's page of the skill window
shows the ticks Max Mastery and Max Skills. While a tick is set this owner
sends the request the click would send, as long as the client's own
admission rule allows it:

	Auto Str/Int  every free stat point goes to the ticked value; one tick
	              at most, ticking the other moves it.
	Max Mastery   the ticked mastery is raised while the character's level
	              and the skill points allow.
	Max Skills    the skills of the ticked mastery are raised, the rank
	              with the lowest mastery requirement first, while the
	              mastery's level and the skill points allow.

Points spent cannot be taken back, so a tick is never a stored setting: it
lives here, in memory, and reset() clears it whenever the session leaves
the world or the character changes. Every login starts with no tick.

Pace: one request is in flight at a time. The next one waits for the
world to show the answer (points, levels or learned skills changed) and
then for AUTO_POINTS_PAUSE_MS. A request the server refuses changes
nothing; the tick that sent it is then cleared, quietly, so a refusal is
never repeated. With every tick set this is at most three requests a
second, far below the transport's per-session limit.

This owner decides and keeps the ticks; ui.ts draws them and sends what
step returns.

===========================================================================
*/
import type { GameplayCommand } from "@/engine/contracts/gameplay";
import type { Progression } from "@/engine/foundation/gameplay/progression";
import {
	masteryTrainingReason,
	type createSkillTrainingContext,
	type SkillMetadata
} from "@/engine/foundation/gameplay/skill-catalog";

type SkillTraining = ReturnType<typeof createSkillTrainingContext>;

// The pause between an answer and the next request.
export const AUTO_POINTS_PAUSE_MS = 300;
// After the server has let go of a training request with nothing changed,
// the world gets this long to show a change before it counts as refused.
export const AUTO_POINTS_REFUSAL_GRACE_MS = 600;
// A request no answer is seen for (a stat request has no pending mark).
export const AUTO_POINTS_ANSWER_TIMEOUT_MS = 5000;

export type AutoStat = "str" | "int";

/*
================
AutoPointsInput

What one step reads. offered is what the shard allows; a tick of a kind
that is not offered is cleared. learnable answers the skills the board
shows a level-up button for in one mastery (skill-slot.ts
SkillSlot_Learnable); it is asked only when a request may be sent.
================
*/
export interface AutoPointsInput {
	readonly offered: { readonly stat: boolean; readonly mastery: boolean; readonly skills: boolean; };
	readonly progression: Progression | undefined;
	readonly masteryCosts: Readonly<Record<number, number>> | undefined;
	readonly trainingPending: boolean;
	readonly training: SkillTraining;
	readonly learned: readonly number[];
	readonly learnable: ( mastery: number ) => readonly SkillMetadata[];
}

/*
================
autoPointsNextSkill

The skill Max Skills raises next in one mastery: of the ranks the board
offers a level-up button for (learnable, the board's own cell rule, so the
tick never asks for a rank the window would not show a button for) and the
character can pay, the one with the lowest mastery requirement, then the
cheapest, then the lowest id.
================
*/
export function autoPointsNextSkill( mastery: number, input: AutoPointsInput ): SkillMetadata | undefined {
	const progression = input.progression;
	if ( !progression ) return undefined;
	let best: SkillMetadata | undefined, bestLevel = 0;
	for ( const skill of input.learnable( mastery ) ) {
		if ( input.training.reason( skill, progression ) ) continue;
		const level = Math.max( 0, ...skill.masteries.map( requirement => requirement.Level ) );
		if (
			!best || level < bestLevel ||
			level === bestLevel && (skill.spCost < best.spCost || skill.spCost === best.spCost && skill.id < best.id)
		) {
			best = skill;
			bestLevel = level;
		}
	}
	return best;
}

/*
================
progressMark

What an answered request changes: the points, the two stats, the mastery
levels and the number of learned skills. Equal marks mean nothing happened.
================
*/
function progressMark( progression: Progression, learned: readonly number[] ): string {
	return [
		progression.statPoints ?? 0,
		progression.skillPoints ?? 0,
		progression.stats?.strength ?? 0,
		progression.stats?.intellect ?? 0,
		learned.length,
		...progression.masteries.map( mastery => mastery.id + ":" + mastery.level )
	].join( "|" );
}

type Source = { readonly kind: "stat"; } | { readonly kind: "mastery" | "skills"; readonly id: number; };

/*
================
createAutoPoints
================
*/
export function createAutoPoints() {
	let stat: AutoStat | null = null;
	const mastery = new Set<number>(), skills = new Set<number>();
	// The request in flight: who sent it, the mark it was sent at, and what
	// has been seen of its answer.
	let awaiting: { source: Source; mark: string; sentAt: number; sawPending: boolean; clearedAt: number; } | null =
		null;
	let nextAt = 0;
	// The session the ticks belong to (sync).
	let session = "";

	/*
	================
	untick

	The tick that sent a refused request is cleared; the others stay.
	================
	*/
	function untick( source: Source ) {
		if ( source.kind === "stat" ) stat = null;
		else if ( source.kind === "mastery" ) mastery.delete( source.id );
		else skills.delete( source.id );
	}

	/*
	================
	reset
	================
	*/
	function reset() {
		stat = null;
		mastery.clear();
		skills.clear();
		awaiting = null;
		nextAt = 0;
	}

	/*
	================
	answered

	Follows the request in flight. True while it is still open.
	================
	*/
	function answered( input: AutoPointsInput, mark: string, now: number ): boolean {
		if ( !awaiting ) return true;
		if ( mark !== awaiting.mark ) {
			awaiting = null;
			nextAt = now + AUTO_POINTS_PAUSE_MS;
			return true;
		}
		if ( input.trainingPending ) awaiting.sawPending = true;
		else if ( awaiting.sawPending && !awaiting.clearedAt ) awaiting.clearedAt = now;
		const refused = awaiting.clearedAt > 0 && now - awaiting.clearedAt >= AUTO_POINTS_REFUSAL_GRACE_MS ||
			now - awaiting.sentAt >= AUTO_POINTS_ANSWER_TIMEOUT_MS;
		if ( !refused ) return false;
		untick( awaiting.source );
		awaiting = null;
		nextAt = now + AUTO_POINTS_PAUSE_MS;
		return true;
	}

	/*
	================
	next

	The request to send now, with the tick that asks for it: the stat
	point first (it costs nothing else), then a mastery level, then a
	skill, so a mastery ticked for both is raised before its skills ask
	for the same skill points.
	================
	*/
	function next( input: AutoPointsInput ): { source: Source; command: GameplayCommand; } | null {
		const progression = input.progression!;
		if ( stat && (progression.statPoints ?? 0) > 0 ) {
			return { source: { kind: "stat" }, command: { kind: "stat-increase", stat } };
		}
		if ( input.masteryCosts ) {
			for ( const id of [ ...mastery ].sort( ( a, b ) => a - b ) ) {
				if ( !masteryTrainingReason( id, progression, input.masteryCosts ) ) {
					return { source: { kind: "mastery", id }, command: { kind: "mastery-train", id } };
				}
			}
		}
		for ( const id of [ ...skills ].sort( ( a, b ) => a - b ) ) {
			const skill = autoPointsNextSkill( id, input );
			if ( skill ) return { source: { kind: "skills", id }, command: { kind: "skill-train", id: skill.id } };
		}
		return null;
	}

	return {
		stat: (): AutoStat | null => stat,
		maxMastery: ( id: number ) => mastery.has( id ),
		maxSkills: ( id: number ) => skills.has( id ),
		/** Whether any tick is set: the caller steps only then. */
		active: () => stat !== null || mastery.size > 0 || skills.size > 0 || awaiting !== null,
		/*
		================
		toggleStat

		One tick at most: ticking the other value moves it, ticking the
		set one clears it.
		================
		*/
		toggleStat( value: AutoStat ) {
			stat = stat === value ? null : value;
		},
		toggleMastery( id: number ) {
			if ( !mastery.delete( id ) ) mastery.add( id );
		},
		toggleSkills( id: number ) {
			if ( !skills.delete( id ) ) skills.add( id );
		},
		reset,
		/*
		================
		sync

		key names the session the ticks belong to: the character while in
		the world, nothing otherwise. A changed key clears every tick, so a
		login, a reconnect and a character change all start with none.
		================
		*/
		sync( key: string ) {
			if ( key === session ) return;
			session = key;
			reset();
		},
		/*
		================
		step

		At most one request per call, and none while one is in flight, a
		training request of the player's own is pending, or the pause runs.
		================
		*/
		step( input: AutoPointsInput, now: number ): GameplayCommand | null {
			if ( !input.offered.stat ) stat = null;
			if ( !input.offered.mastery ) mastery.clear();
			if ( !input.offered.skills ) skills.clear();
			if ( !input.progression ) return null;
			const mark = progressMark( input.progression, input.learned );
			if ( !answered( input, mark, now ) ) return null;
			if ( now < nextAt || input.trainingPending ) return null;
			const request = next( input );
			if ( !request ) return null;
			awaiting = { source: request.source, mark, sentAt: now, sawPending: false, clearedAt: 0 };
			return request.command;
		}
	};
}
