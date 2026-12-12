/*
===========================================================================

fortress-guide.ts - the fortress war's current step, as a few plain lines

Port-only, not native: while the local fortress's war
runs, a small guide names the step the war stands at and its countdown,
for the side the player is on, so a player sees what to do next and that
the game has noticed the phase. Everything is read from state the client
already holds: the structure roster (which gates, guard towers and the
fort stone stand), the war row's two countdowns and the holder's name.
The server is asked nothing.

===========================================================================
*/
import { fortressActive, type FortressState, localFortress } from "@/engine/foundation/gameplay/fortress";
import type { FortressMapCatalog } from "@/engine/foundation/gameplay/fortress-map";

// The structure roster's state word: bit 0 is destroyed.
const DESTROYED = 1;
// An event zone's codename names its kind after the fortress's short name
// (STRUCTURE_POS_JA_GATE_01, ..._GUARD_TOWER_02, ..._FORT_STONE_01).
const ZONE_PREFIX = "STRUCTURE_POS_";
type GuideKind = "GATE" | "GUARD_TOWER" | "FORT_STONE";

/*
================
zoneKind

The guide's kind of an event zone codename, or undefined for the kinds it
does not count (barricades, camps, defensive sites).
================
*/
function zoneKind( codeName: string ): GuideKind | undefined {
	if ( !codeName.startsWith( ZONE_PREFIX ) ) return undefined;
	const rest = codeName.slice( codeName.indexOf( "_", ZONE_PREFIX.length ) + 1 );
	if ( rest.startsWith( "GATE_" ) ) return "GATE";
	if ( rest.startsWith( "GUARD_TOWER_" ) ) return "GUARD_TOWER";
	if ( rest.startsWith( "FORT_STONE_" ) ) return "FORT_STONE";
	return undefined;
}

/*
================
FortressGuide

title names the side; step is the one thing to do now; tally counts what
still stands; standings is the heart's damage race.
================
*/
export interface FortressGuide {
	readonly title: string;
	readonly step: string;
	readonly tally: string;
	// The leading guilds' shares of the heart's damage, while it is struck.
	readonly standings?: string;
}

/*
================
FortressGuideViewer

The local guild's name and its allies' names; a guildless player
attacks nobody's fortress and reads the attacker's lines.
================
*/
export interface FortressGuideViewer {
	readonly guild: string;
	readonly allies: readonly string[];
}

/*
================
clock

Seconds as m:ss.
================
*/
function clock( seconds: number ): string {
	return Math.floor( seconds / 60 ) + ":" + String( seconds % 60 ).padStart( 2, "0" );
}

/*
================
fortressGuide

The guide for the fortress the player stands in, or undefined outside a
running war or before the roster arrived.
================
*/
export function fortressGuide(
	state: FortressState | undefined,
	catalog: FortressMapCatalog | undefined,
	viewer: FortressGuideViewer
): FortressGuide | undefined {
	if ( !state || !catalog || !fortressActive( state ) || !state.zones?.length ) return undefined;
	const fortress = localFortress( state )?.id, war = state.wars.find( row => row.id === fortress );
	if ( !war ) return undefined;
	const standing = { GATE: 0, GUARD_TOWER: 0, FORT_STONE: 0 }, total = { GATE: 0, GUARD_TOWER: 0, FORT_STONE: 0 };
	for ( const record of state.zones ) {
		const kind = zoneKind( catalog.zones.find( zone => zone.id === record.zone )?.codeName ?? "" );
		if ( !kind || !record.ref ) continue;
		total[kind]++;
		if ( record.hp > 0 && (record.state & DESTROYED) === 0 ) standing[kind]++;
	}
	const holder = war.name ?? "";
	const defending = holder !== "" && (holder === viewer.guild || viewer.allies.includes( holder ));
	const stoneWait = war.stoneWait ?? 0, captureWait = war.captureWait ?? 0;
	let step: string;
	if ( captureWait > 0 ) {
		step = defending ?
			"Your side took the fortress. The attackers may enter again in " + clock( captureWait ) :
			"The fortress was taken. You may enter again in " + clock( captureWait );
	} else if ( standing.GUARD_TOWER > 0 ) {
		const gateOpen = standing.GATE < total.GATE;
		step = defending ?
			(gateOpen ? "A gate has fallen. Defend the guard towers" : "Hold the gates and defend the guard towers") :
			(gateOpen ? "Destroy the guard towers" : "Break a gate to get in, then destroy the guard towers");
	} else if ( stoneWait > 0 ) {
		step = "All guard towers are down. The fortress heart can be attacked in " + clock( stoneWait );
	} else if ( standing.FORT_STONE > 0 ) {
		step = defending ? "Defend the fortress heart" : "Destroy the fortress heart";
	} else {
		step = "The fortress heart has fallen";
	}
	// The standings only mean something while the heart can be struck.
	const heartPhase = captureWait === 0 && standing.GUARD_TOWER === 0 && stoneWait === 0 && standing.FORT_STONE > 0;
	return {
		...(heartPhase && state.heartStandings ? { standings: "Heart damage: " + state.heartStandings } : {}),
		title: "Fortress war - " + (defending ? "defending" : "attacking") +
			(holder ? " (held by " + holder + ")" : ""),
		step,
		tally: "Gates " + standing.GATE + "/" + total.GATE + "   Guard towers " + standing.GUARD_TOWER + "/" +
			total.GUARD_TOWER + "   Fortress heart " + (standing.FORT_STONE > 0 ? "stands" : "down")
	};
}
