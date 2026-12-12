/*
===========================================================================

quick-status.ts - the small health and mana gauge over a character

Which characters wear the quick-status gauge over their heads and how full
it is: the player's own, a party member's, the selected monster's and the
player's own companion's, each behind its game option. Native: 85E3F0 /
85F660 select the shared full or half status window. Pure: no state and no
drawing (overhead-layout.ts places the gauge).

===========================================================================
*/
import type { EntityState } from "@/engine/contracts/world";
import type { GameplayState } from "@/engine/contracts/gameplay";
import type { GameOptions } from "@/engine/foundation/gameplay/game-options";
import { monsterMaximumHp } from "./target-status";
import { towerMaxHp } from "./tower-layout";
/*
================
quickStatus

The gauge of one character, or null when it wears none. A monster's full
health is its reference's by its grade (target-status.ts); inside the
Tower of Death the floor's strength scales it first (port-only,
tower-layout.ts). A maximum the server told (maxHpTotal) rules over both.
================
*/
export function quickStatus(
	entity: EntityState,
	local: EntityState | undefined,
	game: GameplayState,
	options: GameOptions
): { hp: number; mp?: number; } | null {
	const ratio = ( n: number | undefined, max: number | undefined ) =>
		n !== undefined && max !== undefined && max > 0 ? Math.fround( Math.min( n, max ) / max ) : undefined;
	const vital = game.vitals.find( v => v.gid === entity.gid );
	if ( entity.gid === game.localGid ) {
		if ( !options.ownStatus ) return null;
		const hp = ratio( vital?.hp, game.progression?.stats?.maxHp ?? vital?.maxHp ),
			mp = ratio( vital?.mp, game.progression?.stats?.maxMp ?? vital?.maxMp );
		return hp === undefined || mp === undefined ? null : { hp, mp };
	}
	if ( entity.kind === "player" ) {
		if ( !options.partyStatus ) return null;
		const member = game.social?.members.find( row => row.name === entity.name );
		return member ?
			{ hp: Math.min( 10, member.status & 15 ) / 10, mp: Math.min( 10, member.status >>> 4 ) / 10 } :
			null;
	}
	if ( entity.kind === "monster" ) {
		if ( !options.monsterStatus || game.target !== entity.gid ) return null;
		const hp = ratio(
			vital?.hp,
			monsterMaximumHp(
				entity.maxHp === undefined ? entity : { ...entity, maxHp: towerMaxHp( entity.maxHp, game.tower ) }
			)
		);
		return hp === undefined ? null : { hp };
	}
	if ( entity.kind === "cos" ) {
		if ( !options.cosStatus || !local || entity.ownerGid !== local.gid ) return null;
		const tid = entity.tidWord ?? 0, band = tid >>> 11;
		if ( (tid & 0x7fe) === 0x1c6 && (band === 4 || ([ 1, 2 ].includes( band ) && local.mountedOn)) ) return null;
		const cos = game.cosRecords?.find( row => row.gid === entity.gid ),
			hp = ratio( cos?.hp ?? vital?.hp, entity.maxHp );
		return hp === undefined ? null : { hp };
	}
	return null;
}
