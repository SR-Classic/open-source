/*
===========================================================================

classic-menu-match.ts - the score plate and statistics of a team match

Port-only, not native (Team Deathmatch and Conquest, server
action/teammatch.go and action/conquest.go). While
the worker holds a match board (0x3FE4) ui.ts paints it with this module,
beside the menu's HUD (classic-menu-hud.ts):

  - the plate at the top edge of the screen: the two teams' scores, the
    player's own team underlined, the time left and the Stats button. It
    stands beside the target's window, which owns the top centre, and
    clear of the notices under it;
  - while the player lies dead, the count down to his revive at the camp;
  - in a Conquest, a badge per capture point under the plate (who owns
    it, the count of who is taking it), a box that says what the player's
    own standing in a point does, and each point's circle in the world: a
    ring of lights on the floor at the point's radius in its owner's
    colour, which fills with the taker's colour while the count runs, and
    a cross of lights on its middle;
  - in a Capture the Flag (server action/flagrun.go) the same circles and
    badges for the lying flag and the two bases, a flag of lights over the
    lying flag, a flag over the carrier's head that everyone sees, and
    what the carrier has to do;
  - in a match of rounds (Tag Team), which round runs under the plate,
    the count down to the next round in the pause before it, and for a
    dead player that he is out until the round ends;
  - the statistics window: one block per team, one row per player. After
    the match it says when it closes by itself.

The HUD owns what is open and ui.ts calls this module with it; this
module only draws. It has no state.

===========================================================================
*/
import type { ClassicMenuMatch, ClassicMenuMatchPoint, ClassicMenuMatchRow } from "@/engine/contracts/classic-menu";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_FILL as FILL,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_MATCH_CLOSE_ID as MATCH_CLOSE_ID,
	CLASSIC_MENU_MATCH_STATS_ID as MATCH_STATS_ID,
	CLASSIC_MENU_RULE as RULE,
	CLASSIC_MENU_TONES as TONES,
	classicMenuClock,
	type ClassicMenuKit,
	classicMenuPlate,
	classicMenuTeamRows
} from "@/engine/foundation/ui/classic-menu-layout";

// The game's large and title fonts (native-ui-font-atlas: 20 and 16 pixels).
const FONT_LARGE = 4;
const FONT_TITLE = 2;

// The plate (classicMenuPlate), and the least width it is still whole at:
// narrower than its own width its cells stand closer together, and below
// the names' width it leaves the team names out, which the scores' colours
// tell.
const PLATE_WIDTH = 500;
const PLATE_NAMES_LEAST = 378;
const PLATE_LEAST = 254;
const PLATE_HEIGHT = 50;
const PLATE_PAD = 12;
const PLATE_PAD_NARROW = 8;
const NAME_WIDTH = 62;
const SCORE_WIDTH = 60;
const SCORE_WIDTH_NARROW = 40;
const SCORE_GAP = 14;
const SCORE_GAP_NARROW = 4;
const COLON_WIDTH = 20;
const COLON_WIDTH_NARROW = 14;
const CLOCK_WIDTH = 96;
const CLOCK_WIDTH_NARROW = 64;
const STATS_BUTTON = 70;
const STATS_BUTTON_NARROW = 56;
const TEAM_NAMES = [ "Red", "Blue" ] as const;
const TEAM_COLORS: readonly UiQuad["color"][] = [ [ 1, 0.42, 0.38, 1 ], [ 0.45, 0.68, 1, 1 ] ];
const TEAM_BANDS: readonly UiQuad["color"][] = [ [ 1, 0.42, 0.38, 0.14 ], [ 0.45, 0.68, 1, 0.14 ] ];

// The revive count: a box in the upper third of the screen.
const REVIVE_WIDTH = 300;
const REVIVE_HEIGHT = 66;
const CROSS_SIZE = 34;
const CROSS_ARM = 8;
const CROSS_COLOR: UiQuad["color"] = [ 0.95, 0.42, 0.38, 1 ];

// A Conquest's capture points. The badges stand under the plate.
const BADGE_WIDTH = 176;
const BADGE_HEIGHT = 38;
const BADGE_GAP = 6;
const BADGE_BAR = 4;
const NEUTRAL: UiQuad["color"] = [ 0.86, 0.84, 0.78, 1 ];
const BAR_BACK: UiQuad["color"] = [ 1, 1, 1, 0.1 ];
// The box that tells the player what his standing in a point does.
const CAPTURE_WIDTH = 340;
const CAPTURE_HEIGHT = 58;
// The circle in the world: lights on the point's radius, lying on the floor
// where the players' feet are (owner: nobody jumps in this game, the floor
// is where a circle belongs), and a small cross of lights on its middle.
// Each light has a dark rim, so it shows on bright stone as on dark. A
// light is anchored exactly on the floor, so the floor in front of it
// hides its lower half and it looks set into the stone (owner: half of
// each light looks out).
const RING_LIGHTS = 96;
const RING_LIGHT = 9;
const RING_LIFT = 0;
const RING_RIM = 2;
const CENTRE_ARM = 12;
// The flag of a Capture the Flag, as lights: a pole and a banner. Over the
// lying flag's circle it stands in the world; over the carrier's head it
// is laid out in pixels from his name's anchor.
const FLAG_POLE_LIGHTS = 6;
const FLAG_POLE_STEP = 16;
const FLAG_BANNER: UiRect = [ 3, -112, 34, 22 ];
const FLAG_HEAD_POLE: UiRect = [ -2, -96, 4, 44 ];
const FLAG_HEAD_BANNER: UiRect = [ 2, -96, 30, 18 ];
const FLAG_NEUTRAL: UiQuad["color"] = [ 1, 0.93, 0.6, 1 ];
const RIM: UiQuad["color"] = [ 0, 0, 0, 0.7 ];

// The statistics window. Columns: player, race, masteries, guild, kills,
// deaths, assists.
const STATS_WIDTH = 720;
const STATS_HEAD = 44;
const STATS_INSET = 18;
const STATS_MARGIN = 16;
const STATS_ROW = 24;
const STATS_TEAM_HEAD = 30;
const STATS_COLUMN_HEAD = 22;
const STATS_TEAM_GAP = 12;
const STATS_RESULT = 40;
const STATS_FOOT = 24;
const STATS_ICON = 18;
const STATS_GAP = 10;
// The last column is wide enough for "Captures", the longest heading.
const STATS_COLUMNS = [ 190, 50, 70, 152, 46, 46, 64 ] as const;
const STATS_TITLES = [ "Player", "Race", "Mastery", "Guild", "Kills", "Deaths", "Assists" ] as const;
// A Conquest counts the points a player helped to take in place of the assists.
const STATS_TITLES_CONQUEST = [ "Player", "Race", "Mastery", "Guild", "Kills", "Deaths", "Captures" ] as const;
const FIRST_NUMBER_COLUMN = 4;
const ROW_BAND: UiQuad["color"] = [ 1, 1, 1, 0.04 ];

/*
================
matchPlate
================
*/
function matchPlate( kit: ClassicMenuKit ) {
	return classicMenuPlate( kit.w, PLATE_WIDTH, PLATE_LEAST );
}

/*
================
badgeRect

The place of a badge under the plate: side by side while they end before
the minimap, else in rows.
================
*/
function badgeRect( kit: ClassicMenuKit, index: number ): UiRect {
	const plate = matchPlate( kit ), pitch = BADGE_WIDTH + BADGE_GAP;
	const perRow = Math.max( 1, Math.floor( (plate.room + BADGE_GAP) / pitch ) );
	return [
		plate.left + (index % perRow) * pitch,
		plate.top + PLATE_HEIGHT + 4 + Math.floor( index / perRow ) * (BADGE_HEIGHT + BADGE_GAP),
		BADGE_WIDTH,
		BADGE_HEIGHT
	];
}

/*
================
paintPlate

Red's name and score, a colon with room on both sides, Blue's score and
name, the clock (or the result), the Stats button.
================
*/
function paintPlate( kit: ClassicMenuKit, match: ClassicMenuMatch, statsOpen: boolean ) {
	const plate = matchPlate( kit ), narrow = plate.width < PLATE_WIDTH, named = plate.width >= PLATE_NAMES_LEAST;
	const pad = narrow ? PLATE_PAD_NARROW : PLATE_PAD,
		nameWidth = named ? NAME_WIDTH : 0,
		scoreWidth = narrow ? SCORE_WIDTH_NARROW : SCORE_WIDTH,
		scoreGap = narrow ? SCORE_GAP_NARROW : SCORE_GAP,
		statsWidth = narrow ? STATS_BUTTON_NARROW : STATS_BUTTON;
	const r: UiRect = [ plate.left, plate.top, plate.width, PLATE_HEIGHT ];
	kit.rect( r, EDGE );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	const large = { fontIndex: FONT_LARGE, vAlign: 1 }, title = { fontIndex: FONT_TITLE, vAlign: 1 };
	let x = r[0] + pad;
	const cell = ( width: number ): UiRect => {
		const rect: UiRect = [ x, r[1], width, r[3] ];
		x += width;
		return rect;
	};
	const redName = cell( nameWidth ), redScore = cell( scoreWidth );
	x += scoreGap;
	const colon = cell( narrow ? COLON_WIDTH_NARROW : COLON_WIDTH );
	x += scoreGap;
	const blueScore = cell( scoreWidth ), blueName = cell( nameWidth );
	if ( named ) {
		kit.quads.push(
			...kit.textQuads( TEAM_NAMES[0], redName, redName, TEAM_COLORS[0]!, title ),
			...kit.textQuads( TEAM_NAMES[1], blueName, blueName, TEAM_COLORS[1]!, { ...title, hAlign: 2 } )
		);
	}
	kit.quads.push(
		...kit.textQuads( String( match.score[0] ), redScore, redScore, TEAM_COLORS[0]!, { ...large, hAlign: 2 } ),
		...kit.textQuads( ":", colon, colon, kit.white, { ...large, hAlign: 1 } ),
		...kit.textQuads( String( match.score[1] ), blueScore, blueScore, TEAM_COLORS[1]!, large )
	);
	const own = match.team === 0 ? redName : blueScore;
	kit.rect( [ own[0], r[1] + r[3] - 7, nameWidth + scoreWidth, 3 ], TEAM_COLORS[match.team]! );
	x += pad;
	const clock = cell( narrow ? CLOCK_WIDTH_NARROW : CLOCK_WIDTH );
	kit.quads.push(
		...kit.textQuads(
			match.result || classicMenuClock( match.endsAt - kit.now ),
			clock,
			clock,
			match.result ? GOLD : kit.white,
			{ ...large, hAlign: 1 }
		)
	);
	kit.button(
		MATCH_STATS_ID,
		"Stats",
		r[0] + r[2] - pad - statsWidth,
		r[1] + Math.floor( (r[3] - 24) / 2 ),
		statsWidth,
		false,
		statsOpen
	);
	kit.blocks.push( r );
}

/*
================
paintRevive

The dead player's wait: a cross, the seconds until he is revived at his
team's camp, and that a team mate may resurrect him before.
================
*/
function paintRevive( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	const r: UiRect = [
		Math.max( 0, Math.floor( (kit.w - REVIVE_WIDTH) / 2 ) ),
		Math.floor( kit.h * 0.28 ),
		REVIVE_WIDTH,
		REVIVE_HEIGHT
	];
	kit.rect( r, EDGE );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	const cx = r[0] + 16, cy = r[1] + Math.floor( (r[3] - CROSS_SIZE) / 2 );
	kit.rect( [ cx + Math.floor( (CROSS_SIZE - CROSS_ARM) / 2 ), cy, CROSS_ARM, CROSS_SIZE ], CROSS_COLOR );
	kit.rect( [ cx, cy + 9, CROSS_SIZE, CROSS_ARM ], CROSS_COLOR );
	const left = cx + CROSS_SIZE + 14, width = r[0] + r[2] - left - 10;
	const seconds = Math.max( 1, Math.ceil( (match.respawnAt - kit.now) / 1000 ) );
	const head: UiRect = [ left, r[1] + 8, width, 28 ], note: UiRect = [ left, r[1] + 38, width, 18 ];
	kit.quads.push(
		...kit.textQuads( "Revive in " + seconds, head, head, kit.white, { fontIndex: FONT_LARGE, vAlign: 1 } ),
		...kit.textQuads( "A team mate can resurrect you before.", note, note, DIM, { vAlign: 1 } )
	);
}

/*
================
pointProgress

How much of its capture time a point has been stood at this moment, from
0 to 1: the board's count, plus the time since while the count runs.
================
*/
function pointProgress( point: ClassicMenuMatchPoint, now: number ): number {
	if ( point.taker === -1 || point.needMs <= 0 ) return 0;
	const stood = point.progressMs + (point.runningSince ? Math.max( 0, now - point.runningSince ) : 0);
	return Math.min( 1, stood / point.needMs );
}

/*
================
pointSecondsLeft

The whole seconds a point's count still needs, at least one. Counted in
milliseconds: a fraction of the progress rounds ten seconds up to eleven.
================
*/
function pointSecondsLeft( point: ClassicMenuMatchPoint, now: number ): number {
	const stood = point.progressMs + (point.runningSince ? Math.max( 0, now - point.runningSince ) : 0);
	return Math.max( 1, Math.ceil( (point.needMs - stood) / 1000 ) );
}

/*
================
pointColor

The colour of a point: its owner's, or the neutral one.
================
*/
function pointColor( owner: -1 | 0 | 1 ): UiQuad["color"] {
	return owner === -1 ? NEUTRAL : TEAM_COLORS[owner]!;
}

/*
================
paintBadges

A badge per capture point under the plate: its name in its owner's
colour, what happens there now, and the taker's count as a bar.
================
*/
function paintBadges( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	match.points.forEach( ( point, index ) => {
		const r = badgeRect( kit, index );
		const color = pointColor( point.owner );
		kit.rect( r, point.inside ? color : EDGE );
		kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
		kit.rect( [ r[0] + 1, r[1] + 1, 4, r[3] - 2 ], color );
		const name: UiRect = [ r[0] + 12, r[1] + 2, 96, 20 ], state: UiRect = [ r[0] + 106, r[1] + 2, r[2] - 112, 20 ];
		const progress = pointProgress( point, kit.now );
		const word = point.contested ?
			"Contested" :
			point.flag && point.taker === -1 ?
			"Take it" :
			point.taker !== -1 ?
			pointSecondsLeft( point, kit.now ) + " s" :
			point.owner === -1 ?
			"Free" :
			TEAM_NAMES[point.owner];
		kit.quads.push(
			...kit.textQuads( point.name, name, name, color, {
				fontIndex: FONT_TITLE,
				vAlign: 1,
				overflow: "ellipsis"
			} ),
			...kit.textQuads(
				word,
				state,
				state,
				point.contested ? TONES.warn : point.taker !== -1 ? pointColor( point.taker ) : DIM,
				{
					hAlign: 2,
					vAlign: 1
				}
			)
		);
		const bar: UiRect = [ r[0] + 12, r[1] + r[3] - BADGE_BAR - 6, r[2] - 20, BADGE_BAR ];
		kit.rect( bar, BAR_BACK );
		if ( point.taker !== -1 && progress > 0 ) {
			kit.rect(
				[ bar[0], bar[1], Math.round( bar[2] * progress ), bar[3] ],
				point.contested ? TONES.warn : pointColor( point.taker )
			);
		}
		kit.blocks.push( r );
	} );
	if ( match.goal > 0 ) {
		const badges = match.points.length + (match.carrier ? 1 : 0);
		const goal = badgeRect( kit, badges );
		kit.quads.push( ...kit.textQuads( "First to " + match.goal, goal, goal, DIM, { vAlign: 1 } ) );
	}
}

/*
================
paintCapture

What the player's own standing in a point does: he is taking it and for
how long still, an enemy in the circle holds the count, or the point is
his team's already.
================
*/
function paintCapture( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	const point = match.points.find( candidate => candidate.inside );
	if ( !point ) return;
	const r: UiRect = [
		Math.max( 0, Math.floor( (kit.w - CAPTURE_WIDTH) / 2 ) ),
		Math.floor( kit.h * 0.2 ),
		CAPTURE_WIDTH,
		CAPTURE_HEIGHT
	];
	const progress = pointProgress( point, kit.now ), mine = point.owner === match.team;
	const taking = point.taker === match.team;
	const color = point.contested ? TONES.warn : TEAM_COLORS[match.team]!;
	const head: UiRect = [ r[0] + 14, r[1] + 6, r[2] - 28, 24 ], note: UiRect = [ r[0] + 14, r[1] + 30, r[2] - 28, 18 ];
	const seconds = pointSecondsLeft( point, kit.now );
	// A point of another game names its own count and its own idle line; one
	// the player has no part in says nothing.
	if ( point.verb && !point.contested && !taking && !mine ) return;
	kit.rect( r, color );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	const verb = point.verb || "Capturing";
	const title = point.contested ?
		point.name + " is contested" :
		taking ?
		verb + " " + point.name + ": " + seconds + " s" :
		mine ?
		point.idle ? point.name : point.name + " is yours" :
		"Losing " + point.name;
	const line = point.contested ?
		"An enemy stands in the circle. Drive him out." :
		taking ?
		"Stay inside the circle." :
		mine ?
		point.idle || "Your team holds this point." :
		"The enemy is taking this point.";
	kit.quads.push(
		...kit.textQuads( title, head, head, color, { fontIndex: FONT_TITLE, hAlign: 1, vAlign: 1 } ),
		...kit.textQuads( line, note, note, DIM, { hAlign: 1, vAlign: 1 } )
	);
	if ( taking ) {
		kit.rect( [ r[0] + 14, r[1] + r[3] - 8, r[2] - 28, 3 ], BAR_BACK );
		kit.rect( [ r[0] + 14, r[1] + r[3] - 8, Math.round( (r[2] - 28) * progress ), 3 ], color );
	}
}

/*
================
paintCircles

Each capture point's circle in the world. The lights are quads anchored
to world places, which the renderer projects and hides behind what stands
in front of them; this module needs no camera. The ring has the owner's
colour and fills, light by light, with the taker's while the count runs;
a contested ring is orange. The ring of the point the player stands in is
drawn larger. Every light is two quads, a dark rim under its colour.
================
*/
function paintCircles( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	for ( const point of match.points ) {
		const owner = pointColor( point.owner ), taker = point.taker === -1 ? owner : pointColor( point.taker );
		const filled = Math.round( pointProgress( point, kit.now ) * RING_LIGHTS ),
			size = point.inside ? RING_LIGHT + 3 : RING_LIGHT;
		const light = ( x: number, y: number, z: number, side: number, color: UiQuad["color"] ) => {
			for ( const [edge, tint] of [ [ side + 2 * RING_RIM, RIM ], [ side, color ] ] as const ) {
				kit.quads.push( {
					worldAnchor: { regionId: point.regionId, x, y, z },
					rect: [ -edge / 2, -edge / 2, edge, edge ],
					clip: kit.full,
					uv: [ 0, 0, 1, 1 ],
					texture: "",
					color: tint
				} );
			}
		};
		const floor = point.y + RING_LIFT;
		for ( let index = 0; index < RING_LIGHTS; index++ ) {
			const angle = index / RING_LIGHTS * 2 * Math.PI;
			light(
				point.x + point.radius * Math.sin( angle ),
				floor,
				point.z + point.radius * Math.cos( angle ),
				size,
				point.contested ? TONES.warn : index < filled ? taker : owner
			);
		}
		const centre = point.contested ? TONES.warn : owner;
		for (
			const [dx, dz] of [ [ 0, 0 ], [ CENTRE_ARM, 0 ], [ -CENTRE_ARM, 0 ], [ 0, CENTRE_ARM ], [
				0,
				-CENTRE_ARM
			] ] as const
		) {
			light( point.x + dx, floor, point.z + dz, RING_LIGHT, centre );
		}
		if ( !point.flag ) continue;
		// The lying flag: a pole of lights over the middle and a banner at its top.
		for ( let index = 1; index <= FLAG_POLE_LIGHTS; index++ ) {
			light( point.x, floor + index * FLAG_POLE_STEP, point.z, RING_LIGHT - 2, FLAG_NEUTRAL );
		}
		for ( const [grow, tint] of [ [ RING_RIM, RIM ], [ 0, FLAG_NEUTRAL ] ] as const ) {
			kit.quads.push( {
				worldAnchor: { regionId: point.regionId, x: point.x, y: floor, z: point.z },
				rect: [
					FLAG_BANNER[0] - grow,
					FLAG_BANNER[1] - grow,
					FLAG_BANNER[2] + 2 * grow,
					FLAG_BANNER[3] + 2 * grow
				],
				clip: kit.full,
				uv: [ 0, 0, 1, 1 ],
				texture: "",
				color: tint
			} );
		}
	}
}

/*
================
paintCarrier

The flag over the carrier's head, in his team's colour, anchored to his
character like his name: everyone who sees him sees who has the flag.
And for the carrier himself, what he has to do with it.
================
*/
function paintCarrier( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	const carrier = match.carrier;
	if ( !carrier ) return;
	const color = TEAM_COLORS[carrier.team]!;
	for (
		const [rect, tint] of [ [ FLAG_HEAD_POLE, RIM ], [ FLAG_HEAD_BANNER, RIM ], [
			FLAG_HEAD_BANNER,
			color
		] ] as const
	) {
		const grow = tint === RIM ? RING_RIM : 0;
		kit.quads.push( {
			characterAnchor: carrier.gid,
			rect: [ rect[0] - grow, rect[1] - grow, rect[2] + 2 * grow, rect[3] + 2 * grow ],
			clip: kit.full,
			uv: [ 0, 0, 1, 1 ],
			texture: "",
			color: tint
		} );
	}
	if ( !carrier.self || match.points.some( point => point.inside ) ) return;
	const r: UiRect = [
		Math.max( 0, Math.floor( (kit.w - CAPTURE_WIDTH) / 2 ) ),
		Math.floor( kit.h * 0.2 ),
		CAPTURE_WIDTH,
		CAPTURE_HEIGHT
	];
	kit.rect( r, color );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	const head: UiRect = [ r[0] + 14, r[1] + 6, r[2] - 28, 24 ], note: UiRect = [ r[0] + 14, r[1] + 30, r[2] - 28, 18 ];
	kit.quads.push(
		...kit.textQuads( "You carry the flag", head, head, color, { fontIndex: FONT_TITLE, hAlign: 1, vAlign: 1 } ),
		...kit.textQuads( "Bring it to your base and stay in its circle.", note, note, DIM, { hAlign: 1, vAlign: 1 } )
	);
}

/*
================
paintFlagBadge

A carried flag has no circle: its badge under the plate names the
carrier, in his team's colour, behind the badges of the places.
================
*/
function paintFlagBadge( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	const carrier = match.carrier;
	if ( !carrier ) return;
	const r = badgeRect( kit, match.points.length );
	const color = TEAM_COLORS[carrier.team]!;
	kit.rect( r, color );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	kit.rect( [ r[0] + 1, r[1] + 1, 4, r[3] - 2 ], color );
	const name: UiRect = [ r[0] + 12, r[1] + 2, 50, 20 ], who: UiRect = [ r[0] + 60, r[1] + 2, r[2] - 66, 20 ];
	kit.quads.push(
		...kit.textQuads( "Flag", name, name, color, { fontIndex: FONT_TITLE, vAlign: 1 } ),
		...kit.textQuads( carrier.name, who, who, color, { hAlign: 2, vAlign: 1, overflow: "ellipsis" } )
	);
	kit.blocks.push( r );
}

/*
================
paintRounds

A match of rounds: which round it is, under the plate; in the pause
before a round the seconds until it begins; for a player who lies dead
inside a round that he stays down until it is over; and who took the
round that was just decided, while the match holds it up.
================
*/
function paintRounds( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	const plate = matchPlate( kit );
	const label: UiRect = [ plate.left + PLATE_PAD, plate.top + PLATE_HEIGHT + 2, 220, 20 ];
	kit.quads.push(
		...kit.textQuads( "Round " + match.round + " of " + match.rounds, label, label, GOLD, { vAlign: 1 } )
	);
	const pause = match.pauseEndsAt > kit.now, verdict = match.notice !== "";
	if ( !verdict && !pause && !match.down ) return;
	const r: UiRect = [
		Math.max( 0, Math.floor( (kit.w - CAPTURE_WIDTH) / 2 ) ),
		Math.floor( kit.h * 0.2 ),
		CAPTURE_WIDTH,
		CAPTURE_HEIGHT
	];
	// The decided round first: it is said to the dead and the living alike.
	const edge = verdict ? GOLD : pause ? TEAM_COLORS[match.team]! : CROSS_COLOR;
	kit.rect( r, edge );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	const head: UiRect = [ r[0] + 14, r[1] + 6, r[2] - 28, 24 ], note: UiRect = [ r[0] + 14, r[1] + 30, r[2] - 28, 18 ];
	const seconds = Math.max( 1, Math.ceil( (match.pauseEndsAt - kit.now) / 1000 ) );
	const title = verdict ? match.notice : pause ? "Round " + match.round + " starts in " + seconds : "You are out";
	const line = verdict ?
		"Round " + match.round + " is over." :
		pause ?
		"Nobody can be attacked until it begins." :
		"You come back when this round is over.";
	kit.quads.push(
		...kit.textQuads( title, head, head, verdict ? GOLD : pause ? kit.white : CROSS_COLOR, {
			fontIndex: FONT_TITLE,
			hAlign: 1,
			vAlign: 1
		} ),
		...kit.textQuads( line, note, note, DIM, { hAlign: 1, vAlign: 1 } )
	);
}

/*
================
paintTeam

One team's block of the statistics: its name and score on a band, the
column headings, a row per player. A player who left is written dim.
Returns the y under the block.
================
*/
function paintTeam(
	kit: ClassicMenuKit,
	match: ClassicMenuMatch,
	team: 0 | 1,
	rows: readonly ClassicMenuMatchRow[],
	left: number,
	top: number,
	inner: number
): number {
	let y = top;
	kit.rect( [ left, y, inner, STATS_TEAM_HEAD - 4 ], TEAM_BANDS[team]! );
	const name: UiRect = [ left + 8, y, inner - 80, STATS_TEAM_HEAD - 4 ];
	const score: UiRect = [ left + inner - 68, y, 60, STATS_TEAM_HEAD - 4 ];
	kit.quads.push(
		...kit.textQuads(
			"Team " + TEAM_NAMES[team] + (team === match.team ? "  (your team)" : ""),
			name,
			name,
			TEAM_COLORS[team]!,
			{ fontIndex: FONT_TITLE, vAlign: 1 }
		),
		...kit.textQuads( String( match.score[team] ), score, score, TEAM_COLORS[team]!, {
			fontIndex: FONT_LARGE,
			hAlign: 2,
			vAlign: 1
		} )
	);
	y += STATS_TEAM_HEAD;
	const starts: number[] = [];
	STATS_COLUMNS.reduce( ( x, width ) => {
		starts.push( x );
		return x + width + STATS_GAP;
	}, left + 8 );
	const align = ( index: number ) => index >= FIRST_NUMBER_COLUMN ? 1 : 0;
	const conquest = match.points.length > 0 || match.goal > 0;
	(conquest ? STATS_TITLES_CONQUEST : STATS_TITLES).forEach( ( heading, index ) => {
		const cell: UiRect = [ starts[index]!, y, STATS_COLUMNS[index]!, STATS_COLUMN_HEAD - 4 ];
		kit.quads.push( ...kit.textQuads( heading, cell, cell, DIM, { hAlign: align( index ), vAlign: 1 } ) );
	} );
	kit.rect( [ left, y + STATS_COLUMN_HEAD - 3, inner, 1 ], RULE );
	y += STATS_COLUMN_HEAD;
	if ( !rows.length ) {
		const empty: UiRect = [ left + 8, y, inner - 16, STATS_ROW ];
		kit.quads.push( ...kit.textQuads( "Nobody.", empty, empty, DIM, { vAlign: 1 } ) );
	}
	rows.forEach( ( row, line ) => {
		const rowTop = y + line * STATS_ROW, color = row.left ? DIM : kit.white;
		if ( line % 2 === 1 ) kit.rect( [ left, rowTop, inner, STATS_ROW ], ROW_BAND );
		const values = [
			row.left ? row.name + " (left)" : row.name,
			row.race,
			"",
			row.guild,
			row.kills,
			row.deaths,
			conquest ? row.captures : row.assists
		];
		values.forEach( ( value, index ) => {
			if ( index === 2 ) return;
			const cell: UiRect = [ starts[index]!, rowTop, STATS_COLUMNS[index]!, STATS_ROW ];
			kit.quads.push(
				...kit.textQuads( String( value ), cell, cell, color, {
					hAlign: align( index ),
					vAlign: 1,
					overflow: "ellipsis"
				} )
			);
		} );
		row.masteries.forEach( ( id, index ) => {
			const path = id ? kit.masteryIcon( id ) : "";
			if ( path ) {
				kit.image( [ starts[2]! + index * (STATS_ICON + 4), rowTop + 3, STATS_ICON, STATS_ICON ], path );
			}
		} );
	} );
	return y + Math.max( 1, rows.length ) * STATS_ROW;
}

/*
================
paintStats

The match statistics: the result when the match is decided, a block per
team, and after the match the seconds until the window closes by itself.
================
*/
function paintStats( kit: ClassicMenuKit, match: ClassicMenuMatch ) {
	const teams = [ classicMenuTeamRows( match.rows, 0 ), classicMenuTeamRows( match.rows, 1 ) ];
	const result = match.result ? STATS_RESULT : 0, foot = match.result ? STATS_FOOT : 0;
	const height = STATS_HEAD + result +
		teams.reduce(
			( sum, rows ) => sum + STATS_TEAM_HEAD + STATS_COLUMN_HEAD + Math.max( 1, rows.length ) * STATS_ROW,
			STATS_TEAM_GAP
		) + foot + STATS_MARGIN;
	const mark = kit.beginWindow();
	const [px, py] = kit.windowOrigin( "ClassicMenuMatch", [
		Math.max( 0, Math.floor( (kit.w - STATS_WIDTH) / 2 ) ),
		Math.max( 0, Math.min( 130, kit.h - height ) ),
		STATS_WIDTH,
		height
	] );
	kit.windowBox( match.title, px, py, STATS_WIDTH, height );
	kit.closeButton( px + STATS_WIDTH - 26, py + 10, MATCH_CLOSE_ID );
	const left = px + STATS_INSET, inner = STATS_WIDTH - 2 * STATS_INSET;
	let y = py + STATS_HEAD;
	if ( match.result ) {
		const line: UiRect = [ left, y, inner, STATS_RESULT - 8 ];
		kit.quads.push(
			...kit.textQuads(
				match.result + "     " + match.score[match.team] + "  :  " + match.score[1 - match.team],
				line,
				line,
				match.result === "WIN" ? TONES.good : match.result === "LOSE" ? TONES.bad : GOLD,
				{ fontIndex: FONT_LARGE, hAlign: 1, vAlign: 1 }
			)
		);
		y += STATS_RESULT;
	}
	y = paintTeam( kit, match, 0, teams[0]!, left, y, inner ) + STATS_TEAM_GAP;
	y = paintTeam( kit, match, 1, teams[1]!, left, y, inner );
	if ( match.result ) {
		const seconds = Math.max( 1, Math.ceil( (match.expiresAt - kit.now) / 1000 ) );
		const line: UiRect = [ left, y + 6, inner, STATS_FOOT - 6 ];
		kit.quads.push(
			...kit.textQuads( "This window closes in " + seconds + " seconds.", line, line, DIM, {
				hAlign: 1,
				vAlign: 1
			} )
		);
	}
	kit.endWindow( mark, "classic-menu-match" );
}

/*
================
paintClassicMenuMatch

Everything of a match board: the plate always, a Conquest's points while
it runs, the revive count while the player lies dead in a running match,
the statistics while they are open.
================
*/
export function paintClassicMenuMatch( kit: ClassicMenuKit, match: ClassicMenuMatch, statsOpen: boolean ) {
	// The circles first: they lie in the world, under everything of the HUD.
	if ( !match.result && match.points.length ) {
		paintCircles( kit, match );
		paintBadges( kit, match );
		paintCapture( kit, match );
	}
	if ( !match.result && match.carrier ) {
		paintFlagBadge( kit, match );
		paintCarrier( kit, match );
	}
	if ( !match.result && match.rounds > 0 ) paintRounds( kit, match );
	paintPlate( kit, match, statsOpen );
	if ( !match.result && match.respawnAt > kit.now ) paintRevive( kit, match );
	if ( statsOpen ) paintStats( kit, match );
}
