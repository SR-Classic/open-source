/*
===========================================================================

pvp-rank-hud.ts - the PvP XP gains on the screen right now (port-only, not native)

Starts a gain's short show for every gain the worker publishes (0x3FE8,
sent only with SRO_SR_CLASSIC_PVP_RANK on) and forgets it when its time is
over. The original has no such display. It shows only with the
Experimental "Show PvP XP on kill" row on.

Which gains are new is decided by the worker's numbering alone, never by
the UI phase: the worker still publishes the last gains after a teleport,
and they must not play again. With the row off a gain is still marked
seen, so turning it on never plays an old kill.

A gain does not start the moment it arrives. The shard pays when the kill
is decided; the screen shows the killing blow land (the damage number,
the opponent falling) only when the attack's animation reaches him. The
presentation says when that is: an object's published death state turns
true once its fatal impact has landed (contracts/gameplay.ts VitalState).
So a gain waits until its opponent is shown fallen, or is no longer among
the published objects, and starts on its own after a short while when
neither happens.

A match bonus has no opponent; it waits only for the world to be on the
screen, so a win paid on the way home from the arena is not played behind
the loading screen. A new rank is shown the same way, once per rank-up the
worker counted.

The hit marker is the second thing this owner keeps (the Experimental "Show
hit marker" row): it reads the local player's own casts, takes every new
impact on another player, and marks it when the screen shows the blow land,
which is when that player's presented HP falls or he is shown fallen. It
runs only on a shard that publishes a PvP rank.

How a gain looks and moves is foundation/ui/pvp-rank.ts; this owner only
knows which gains wait, which are alive, since when, and in which row.

===========================================================================
*/
import type { GameplayState } from "@/engine/contracts/gameplay";
import type { PvpRankGain } from "@/engine/contracts/pvp-rank";
import {
	PVP_RANK_GAIN_MS,
	PVP_RANK_GAIN_WAIT_MS,
	PVP_RANK_HIT_MS,
	PVP_RANK_HIT_WAIT_MS,
	PVP_RANK_KILL_MARK_MS,
	PVP_RANK_UP_MS
} from "@/engine/foundation/ui/pvp-rank";

// The impacts remembered as seen; older ones leave first.
const MAX_SEEN_IMPACTS = 512;

/*
================
PvpRankShown

A gain on the screen: since when, and its row among the gains at the same
opponent (0 on top).
================
*/
export interface PvpRankShown {
	readonly gain: PvpRankGain;
	readonly started: number;
	readonly row: number;
}

/*
================
PvpHitMark

A hit marker on the screen: at whom, whether it marks the kill, since when.
================
*/
export interface PvpHitMark {
	readonly target: number;
	readonly kill: boolean;
	readonly started: number;
}

/*
================
PvpRankOptions

What the player's Experimental rows allow, and whether the world is on the
screen.
================
*/
export interface PvpRankOptions {
	readonly gains: boolean;
	readonly hitMarker: boolean;
	readonly visible: boolean;
}

/*
================
createPvpRankHud
================
*/
export function createPvpRankHud() {
	let shown: PvpRankShown[] = [];
	// The gains that wait for their blow, with the time each arrived.
	let waiting: { readonly gain: PvpRankGain; readonly arrived: number; }[] = [];
	let seen = 0;
	// The new rank on the screen, and the rank-ups already shown.
	let rankUp: { readonly rank: number; readonly name: string; readonly started: number; } | null = null;
	let rankUps = -1;
	// The hit markers: the impacts already taken in, the ones waiting for
	// their blow (with the opponent's HP when they arrived), the ones shown.
	const impacts = new Set<string>();
	let hitsWaiting: {
		readonly target: number;
		readonly kill: boolean;
		readonly arrived: number;
		hp: number | undefined;
	}[] = [];
	let marks: PvpHitMark[] = [];
	return {
		/*
		================
		reconcile

		Takes in every gain newer than the last one seen and starts, at now,
		each waiting gain whose opponent is shown fallen or gone, or whose wait
		is over; true when one started. Gains whose time is over leave first,
		so a row is free again for the next kill of the same opponent.
		================
		*/
		reconcile(
			gameplay: Pick<GameplayState, "pvpRank" | "vitals"> | null | undefined,
			options: PvpRankOptions,
			now: number
		): boolean {
			const enabled = options.gains;
			shown = shown.filter( entry => now - entry.started < PVP_RANK_GAIN_MS );
			if ( rankUp && now - rankUp.started >= PVP_RANK_UP_MS ) rankUp = null;
			for ( const gain of gameplay?.pvpRank?.gains ?? [] ) {
				if ( gain.sequence <= seen ) continue;
				seen = gain.sequence;
				if ( enabled ) waiting.push( { gain, arrived: now } );
			}
			let started = false;
			const standing = gameplay?.pvpRank;
			if ( standing ) {
				// The first standing only sets the count: a rank-up from before
				// this screen existed is not played.
				if ( rankUps >= 0 && standing.rankUps > rankUps && enabled && options.visible ) {
					rankUp = { rank: standing.rank, name: standing.name, started: now };
					started = true;
				}
				if ( rankUps < 0 || options.visible || !enabled ) rankUps = standing.rankUps;
			}
			if ( !enabled ) {
				shown = [];
				waiting = [];
				rankUp = null;
				return false;
			}
			if ( waiting.length === 0 ) return started;
			const vitals = gameplay?.vitals ?? [];
			waiting = waiting.filter( ( { gain, arrived } ) => {
				if ( gain.target === 0 ) {
					// A match bonus waits for the world, however long the way takes.
					if ( !options.visible ) return true;
				} else {
					const opponent = vitals.find( row => row.gid === gain.target );
					if ( opponent && !opponent.deathState && now - arrived < PVP_RANK_GAIN_WAIT_MS ) return true;
				}
				const row = shown.filter( entry => entry.gain.target === gain.target ).length;
				shown.push( { gain, started: now, row } );
				started = true;
				return false;
			} );
			return started;
		},
		/*
		================
		reconcileHits

		Takes in the local player's new impacts on other players (entities are the objects
		in sight) and
		starts, at now, each waiting marker whose blow the screen shows; the
		number started (0 when none), so the caller sounds once. Off, or on a
		shard without a PvP rank, it marks nothing and forgets what waited.
		================
		*/
		reconcileHits(
			gameplay: Pick<GameplayState, "pvpRank" | "vitals" | "casts" | "localGid"> | null | undefined,
			entities: readonly { readonly gid: number; readonly kind: string; }[],
			enabled: boolean,
			now: number
		): number {
			marks = marks.filter( mark => now - mark.started < (mark.kill ? PVP_RANK_KILL_MARK_MS : PVP_RANK_HIT_MS) );
			const local = gameplay?.localGid ?? 0, vitals = gameplay?.vitals ?? [];
			const on = enabled && !!gameplay?.pvpRank && local !== 0;
			for ( const cast of gameplay?.casts ?? [] ) {
				if ( cast.caster !== local ) continue;
				for ( const result of cast.results ?? [] ) {
					if ( result.target === local ) continue;
					result.impacts.forEach( ( impact, index ) => {
						const key = cast.token + ":" + result.target + ":" + (impact.stage ?? index);
						if ( impacts.has( key ) ) return;
						impacts.add( key );
						if (
							!on || !(impact.damage > 0 || impact.fatal) ||
							!entities.some( entity => entity.gid === result.target && entity.kind === "player" )
						) return;
						hitsWaiting.push( {
							target: result.target,
							kill: impact.fatal,
							arrived: now,
							hp: vitals.find( row => row.gid === result.target )?.hp
						} );
					} );
				}
			}
			if ( impacts.size > MAX_SEEN_IMPACTS ) {
				// A Set keeps insertion order: the oldest keys leave.
				let excess = impacts.size - MAX_SEEN_IMPACTS;
				for ( const key of impacts ) {
					if ( excess-- <= 0 ) break;
					impacts.delete( key );
				}
			}
			if ( !on ) {
				hitsWaiting = [];
				marks = [];
				return 0;
			}
			let started = 0;
			// The HP a later hit on the same opponent must fall under: one fall
			// of the bar starts one marker, not all that wait.
			const floor = new Map<number, number | undefined>();
			hitsWaiting = hitsWaiting.filter( hit => {
				const row = vitals.find( entry => entry.gid === hit.target );
				if ( floor.has( hit.target ) ) hit.hp = floor.get( hit.target );
				const landed = !row ||
					(hit.kill ? !!row.deathState : hit.hp !== undefined && row.hp !== undefined && row.hp < hit.hp);
				if ( !landed && now - hit.arrived < PVP_RANK_HIT_WAIT_MS ) return true;
				floor.set( hit.target, row?.hp );
				marks.push( { target: hit.target, kill: hit.kill, started: now } );
				started++;
				return false;
			} );
			return started;
		},
		/*
		================
		alive

		Whether something of the rank is still moving at now: the UI redraws
		while it is.
		================
		*/
		alive: ( now: number ) =>
			shown.some( entry => now - entry.started < PVP_RANK_GAIN_MS ) ||
			(rankUp !== null && now - rankUp.started < PVP_RANK_UP_MS) ||
			hitsWaiting.length > 0 ||
			marks.some( mark => now - mark.started < (mark.kill ? PVP_RANK_KILL_MARK_MS : PVP_RANK_HIT_MS) ),
		/*
		================
		waiting

		How many gains still wait for their blow.
		================
		*/
		waiting: () => waiting.length,
		/*
		================
		state
		================
		*/
		state: (): readonly PvpRankShown[] => shown,
		/*
		================
		rankUp

		The new rank on the screen, or null.
		================
		*/
		rankUp: () => rankUp,
		/*
		================
		marks

		The hit markers on the screen.
		================
		*/
		marks: (): readonly PvpHitMark[] => marks,
		/*
		================
		reset

		Leaving the world takes the gains off the screen. It keeps what was
		seen: the same gains are still published when the player arrives again.
		================
		*/
		reset() {
			shown = [];
			waiting = [];
			rankUp = null;
			hitsWaiting = [];
			marks = [];
		}
	};
}
