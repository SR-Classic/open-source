/*
===========================================================================

pvp-rank.ts - a player's PvP rank as the shard tells it

Port-only, not native, off by default (server SRO_SR_CLASSIC_PVP_RANK). The
worker decodes the port-only 0x3FE8 frame into this shape
(runtime/.../pvp-rank/pvp-rank.ts); the gameplay snapshot carries the
latest standing and the last few gains, the character window draws the
standing and the HUD shows each gain once at the object it was earned at.
Without the server setting no frame arrives and the snapshot has no such
field: the original game.

===========================================================================
*/

/*
================
PvpRankGainKind

What a gain was paid for: a kill, an assist by a hit or a helping skill,
the assist of the killer's party, a killed vehicle or a killed transport,
and a match's bonuses: its win, a delivered flag, a captured point.
================
*/
export type PvpRankGainKind = "KILL" | "ASSIST" | "PARTY" | "VEHICLE" | "TRANSPORT" | "WIN" | "FLAG" | "POINT";

/*
================
PvpRankGain

One payment of PvP XP. target is the object it is shown at (the fallen
player, vehicle or transport); a match bonus has none (0). sequence rises with every gain this client
received and never restarts, so each is shown once.
================
*/
export interface PvpRankGain {
	readonly sequence: number;
	readonly target: number;
	readonly xp: number;
	readonly kind: PvpRankGainKind;
}

/*
================
PvpRankState

The player's standing. Below startLevel unlocked is false and the rank
fields are zero. into is the XP gathered inside the rank and need the
whole step to the next one (0 on the last rank); skill is the buff row
whose icon is the rank's picture (0 = none). gains are the latest
payments, oldest first. rankUps counts the times a gain lifted the player
onto a higher rank while this client watched; like a gain's sequence it
never restarts.
================
*/
export interface PvpRankState {
	readonly startLevel: number;
	readonly unlocked: boolean;
	readonly rank: number;
	readonly ranks: number;
	readonly name: string;
	readonly skill: number;
	readonly xp: number;
	readonly into: number;
	readonly need: number;
	readonly gains: readonly PvpRankGain[];
	readonly rankUps: number;
}
