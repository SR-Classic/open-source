/*
===========================================================================

guild-point-line.ts - the guild window's "Guild point (GP)" line

CIFGuildMember's info refresh (5E2DB1..5E2EF1) fills three controls from
the guild's points and the points its next level costs (the table at
BE44A4, indexed by the guild's level: 50, 5400, 50400, 135000, 378000, 0):

  - the number (GDR_GUILD_INFO_GUILD_POINT_GP) reads "%d / %d", the points
    the guild has and the points the next level costs;
  - the gauge (GDR_GUILD_INFO_GP_GAUGE) takes their quotient as its value,
    which its own draw holds at one (CIFGauge 5238A6), so a guild with
    more than enough shows a full bar;
  - the text on the gauge (GDR_GUILD_INFO_GUILD_POINT_PERCENT) reads
    "%d%%", the quotient as a whole per cent, also above 100.

At the last level (5) the gauge is set to nothing and the text to 0%
(5E2EB7); the number still reads "%d / 0".

Port-only, not native (server SRO_SR_CLASSIC_GUILD_POINT_LINE): the numbers
group their digits, the bar tells on hover what
the next level costs in points and gold, and at the last level the line
shows the guild's points alone, without the "/ 0" and the 0%.

===========================================================================
*/
import { guildLevelUpPrice } from "@/engine/foundation/gameplay/guild-manager";

// BE44A4: the points the next level costs, by the guild's level.
const NEXT_LEVEL_POINTS = [ 50, 5400, 50400, 135000, 378000, 0 ] as const;
// 5E2EB7: the level whose line shows no progress.
const LAST_LEVEL = 5;
const PER_CENT = 100;

/*
================
GuildPointLine

What the line shows: the number's text, the gauge's filled share (0 to 1),
the text on the gauge, and the hover line of the gauge ("" none).
================
*/
export interface GuildPointLine {
	readonly points: string;
	readonly fill: number;
	readonly percent: string;
	readonly help: string;
}

/*
================
grouped

A whole number with a comma between its thousands.
================
*/
function grouped( value: number ): string {
	return String( Math.trunc( value ) ).replace( /\B(?=(\d{3})+(?!\d))/g, "," );
}

/*
================
guildPointLine

The line for a guild of this level with these points. enriched is the
shard's own form; nextLevel is its hover line's wording with the two
amounts as %s ("Next level: %s GP and %s gold").
================
*/
export function guildPointLine( points: number, level: number, enriched = false, nextLevel = "" ): GuildPointLine {
	const need = NEXT_LEVEL_POINTS[level] ?? 0, last = level === LAST_LEVEL || need <= 0;
	const show = ( value: number ) => enriched ? grouped( value ) : String( Math.trunc( value ) );
	if ( last ) {
		return enriched ?
			{ points: show( points ), fill: 0, percent: "", help: "" } :
			{ points: show( points ) + " / " + show( need ), fill: 0, percent: "0%", help: "" };
	}
	// 5E2DDC..5E2E09: the quotient is stored as a float, then times 100 and cut to a whole number.
	const quotient = Math.fround( Math.fround( points ) / need );
	const price = guildLevelUpPrice( level );
	return {
		points: show( points ) + " / " + show( need ),
		fill: Math.max( 0, Math.min( 1, quotient ) ),
		percent: show( Math.trunc( quotient * PER_CENT ) ) + "%",
		help: enriched && price && nextLevel ?
			nextLevel.replace( "%s", grouped( price.gp ) ).replace( "%s", grouped( price.gold ) ) :
			""
	};
}
