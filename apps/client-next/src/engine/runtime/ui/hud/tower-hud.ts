/*
===========================================================================

tower-hud.ts - the display of a climb in the Tower of Death

Port-only, not native (server game/tower, SRO_SR_CLASSIC_TOWER). While the
worker publishes a climb (0x3FE5, contracts/tower.ts) ui.ts paints it with
this module: one plate at the top edge of the screen, right of the target's
window, where every game mode's plate stands (classicMenuPlate):

	KILLS        FLOOR 27        TIME
	 1840                        02:14
	      Secured reward: Floor 25

Kills are the monsters of the whole climb. The clock counts the floor's
time down and turns red when little is left; before a floor's first wave
the lower line counts down to it instead, and while the floor's boss
stands it says so. A finished climb shows how it ended for a few seconds.

At a rest (after every fifth floor) the plate grows: it shows the items
leaving now pays, as the inventory shows an item (picture, count, tooltip),
and two buttons, to go on or to leave with them. The clock counts the rest
down:

	KILLS        FLOOR 25        REST
	 1840                        04:59
	   Floor 25 cleared. Leave with this reward or go on?
	          [] [] [] [] [] [] [] []
	          [ Continue ]    [ Leave ]

During the fight a small button at the end of the lower line unfolds the
items the secured floor pays, under the plate's rule, and folds them away
again (to see what dying now would pay).

A finished climb opens a result window in the middle of the screen
instead of the plate: how it ended, the floors cleared, the kills, and
every item it paid as the inventory shows an item (picture, count, tooltip),
eight to a row like the Survival Arena's chest, with a line for what went
to the storage or was lost when the bag was full. A result whose items the
server sent by name only lists the names instead. It closes by its button or by itself when the server stops
sending the result (twenty seconds).

The painters only draw; ui.ts calls them while the climb is still to be
shown (foundation/ui/tower-layout.ts, towerLive). The display's state,
which result the player closed and whether the secured reward is unfolded,
is owned here (createTowerHud).

===========================================================================
*/
import type { TowerRewardLine, TowerState } from "@/engine/contracts/tower";
import type { UiQuad, UiRect } from "@/engine/contracts/ui";
import {
	TOWER_CONTINUE_ID,
	TOWER_LEAVE_ID,
	TOWER_RESULT_CLOSE_ID,
	TOWER_REWARD_ITEM_PREFIX,
	TOWER_SECURED_TOGGLE_ID,
	type RewardWindow,
	towerResting,
	towerResultOpen
} from "@/engine/foundation/ui/tower-layout";
import {
	CLASSIC_MENU_DIM as DIM,
	CLASSIC_MENU_EDGE as EDGE,
	CLASSIC_MENU_FILL as FILL,
	CLASSIC_MENU_GOLD as GOLD,
	CLASSIC_MENU_RULE as RULE,
	CLASSIC_MENU_TONES as TONES,
	classicMenuClock,
	type ClassicMenuKit,
	classicMenuPlate
} from "@/engine/foundation/ui/classic-menu-layout";

// The game's large and title fonts (native-ui-font-atlas: 20 and 16 pixels).
const FONT_LARGE = 4;
const FONT_TITLE = 2;

// The plate, and the least width it is still whole at: its sides, its texts
// and the rest's buttons shrink with it.
const PLATE_WIDTH = 440;
const PLATE_LEAST = 240;
const PLATE_HEIGHT = 84;
const SIDE_WIDTH = 120;
const SIDE_SHARE = 0.28;
const LABEL_TOP = 6;
const LABEL_HEIGHT = 18;
const VALUE_TOP = 24;
const VALUE_HEIGHT = 30;
const RULE_TOP = 58;
const NOTE_TOP = 60;
const NOTE_HEIGHT = 22;
// The row of a rest's two buttons, under the note.
const REST_HEIGHT = 40;
const CHOICE_TOP = 86;
const CHOICE_WIDTH = 150;
const CHOICE_HEIGHT = 28;
const CHOICE_GAP = 24;
// What a narrow plate keeps free beside and between the buttons.
const CHOICE_MARGIN = 8;

// The result window.
const RESULT_WIDTH = 460;
const RESULT_TOP = 150;
const RESULT_PAD = 16;
const RESULT_TITLE_HEIGHT = 36;
const RESULT_LINE_HEIGHT = 24;
const RESULT_ITEM_HEIGHT = 20;
const RESULT_FOOT_HEIGHT = 48;
const RESULT_COUNT_WIDTH = 70;
const RESULT_NOTE_WIDTH = 130;
// The items listed before the rest is summed up in one line.
const RESULT_MAX_ITEMS = 18;
// The grid of item pictures: the Survival Arena chest's cells (ui.ts).
const GRID_COLUMNS = 8;
const GRID_CELL = 36;
const GRID_ICON = 32;
// The room under the grid before what follows it.
const GRID_GAP = 8;
// The button that unfolds the secured reward during the fight.
const FOLD_WIDTH = 52;
const GRID_EDGE: UiQuad["color"] = [ 0.38, 0.34, 0.25, 1 ];
const GRID_FILL: UiQuad["color"] = [ 0.035, 0.04, 0.035, 1 ];

// Draws one item into a cell, as the inventory does (ui.ts nativeItem).
export type TowerItemPainter = ( id: string, item: NonNullable<TowerRewardLine["item"]>, r: UiRect ) => void;

const PLACE_NOTES: Readonly<Record<"STORAGE" | "LOST", string>> = { STORAGE: "to storage", LOST: "lost: no room" };

// The clock turns red when this little of the floor's time is left.
const HURRY_MS = 15000;

const RESULT_LINES: Readonly<Record<string, string>> = {
	DEATH: "You fell",
	TIME: "Time ran out",
	TOP: "Tower cleared",
	LEFT: "Climb ended"
};

/*
================
createTowerHud

The owner of the display's state: the id of the result the player closed,
so the server sending that result again does not open its window again,
and whether he unfolded the secured reward's items during the fight.
================
*/
export function createTowerHud() {
	let closedResult = 0;
	let securedOpen = false;
	return {
		/*
		================
		toggleSecured

		Unfolds or folds the secured reward's items.
		================
		*/
		toggleSecured() {
			securedOpen = !securedOpen;
		},
		securedOpen: () => securedOpen,
		/*
		================
		close

		The player closed the result of tower.
		================
		*/
		close( tower: TowerState | undefined ) {
			closedResult = tower?.id ?? 0;
		},
		/*
		================
		resultOpen

		Whether tower is a result whose window is to be shown.
		================
		*/
		resultOpen: ( tower: TowerState ) => towerResultOpen( tower, closedResult )
	};
}

/*
================
wholeItems

Whether a reward can be shown as pictures: it holds something and the
server sent every item whole.
================
*/
function wholeItems( rewards: readonly TowerRewardLine[] ): boolean {
	return rewards.length > 0 && rewards.every( line => line.item );
}

/*
================
gridHeight

The height of the item grid for a number of items.
================
*/
function gridHeight( items: number, columns: number = GRID_COLUMNS ): number {
	return Math.ceil( items / columns ) * GRID_CELL;
}

/*
================
gridColumns

The columns of an item grid inside width: eight, or as many as fit.
================
*/
function gridColumns( width: number ): number {
	return Math.max( 1, Math.min( GRID_COLUMNS, Math.floor( (width - 2 * CHOICE_MARGIN) / GRID_CELL ) ) );
}

/*
================
paintItemGrid

The reward's items in rows of as many as the rectangle holds, at most
eight, each row centred in its width, from top down.
================
*/
function paintItemGrid(
	kit: ClassicMenuKit,
	rewards: readonly TowerRewardLine[],
	r: UiRect,
	top: number,
	paintItem: TowerItemPainter,
	prefix: string = TOWER_REWARD_ITEM_PREFIX
) {
	const columns = gridColumns( r[2] );
	rewards.forEach( ( reward, index ) => {
		const column = index % columns, row = Math.floor( index / columns );
		const inRow = Math.min( columns, rewards.length - row * columns );
		const x = r[0] + Math.floor( (r[2] - inRow * GRID_CELL) / 2 ) + column * GRID_CELL + 2,
			y = top + row * GRID_CELL;
		kit.rect( [ x - 1, y - 1, GRID_ICON + 2, GRID_ICON + 2 ], GRID_EDGE );
		kit.rect( [ x, y, GRID_ICON, GRID_ICON ], GRID_FILL );
		paintItem( prefix + index, reward.item!, [ x, y, GRID_ICON, GRID_ICON ] );
	} );
}

/*
================
towerNote

The lower line: how the climb ended, the wait before the floor's first
wave, or the floor whose reward is secured; narrow says it in fewer words.
================
*/
function towerNote( tower: TowerState, now: number, narrow: boolean ): { text: string; color: UiQuad["color"]; } {
	if ( tower.result ) {
		return { text: RESULT_LINES[tower.result] + " - floors cleared: " + tower.passed, color: GOLD };
	}
	if ( towerResting( tower, now ) ) {
		// The items leaving now pays stand under this line when the server
		// sent them whole; else the tier's summary, when the table has one.
		if ( wholeItems( tower.rewards ) ) {
			return {
				text: narrow ?
					"Leave with this or go on?" :
					"Floor " + tower.floor + " cleared. Leave with this reward or go on?",
				color: GOLD
			};
		}
		if ( tower.reward ) return { text: "Leave now: " + tower.reward, color: GOLD };
		return { text: narrow ? "Go on or leave?" : "Floor " + tower.floor + " cleared. Go on or leave?", color: GOLD };
	}
	if ( tower.boss ) {
		return {
			text: narrow ? "Defeat the boss!" : "Defeat the boss of floor " + tower.floor + "!",
			color: TONES.bad
		};
	}
	if ( now < tower.fightAt ) {
		const seconds = Math.max( 1, Math.ceil( (tower.fightAt - now) / 1000 ) );
		return { text: "Floor " + tower.floor + " starts in " + seconds, color: TONES.warn };
	}
	if ( tower.secured > 0 ) {
		return { text: (narrow ? "Secured: Floor " : "Secured reward: Floor ") + tower.secured, color: TONES.good };
	}
	return { text: "No reward secured yet", color: DIM };
}

/*
================
paintChoice

One button of a rest: a framed word the player presses.
================
*/
function paintChoice( kit: ClassicMenuKit, id: string, word: string, r: UiRect, color: UiQuad["color"] ) {
	kit.rect( r, EDGE );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], RULE );
	kit.quads.push( ...kit.textQuads( word, r, r, color, { fontIndex: FONT_TITLE, vAlign: 1, hAlign: 1 } ) );
	kit.controls.push( { id, label: word, kind: "button", rect: r } );
}

/*
================
paintTowerHud

The plate of one climb.
================
*/
export function paintTowerHud(
	kit: ClassicMenuKit,
	tower: TowerState,
	paintItem?: TowerItemPainter,
	securedOpen = false
) {
	const resting = towerResting( tower, kit.now );
	// At a rest the reward's items stand between the note and the buttons;
	// during the fight they stand under the note while the player has them
	// unfolded.
	const whole = paintItem !== undefined && wholeItems( tower.rewards );
	const foldable = whole && !resting && !tower.result;
	const preview = whole && (resting || foldable && securedOpen);
	const plate = classicMenuPlate( kit.w, PLATE_WIDTH, PLATE_LEAST ), narrow = plate.width < PLATE_WIDTH;
	const grid = preview ? gridHeight( tower.rewards.length, gridColumns( plate.width ) ) + GRID_GAP : 0;
	const r: UiRect = [ plate.left, plate.top, plate.width, PLATE_HEIGHT + grid + (resting ? REST_HEIGHT : 0) ];
	kit.rect( r, EDGE );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	const label = { vAlign: 1, hAlign: 1 }, value = { fontIndex: FONT_LARGE, vAlign: 1, hAlign: 1 };
	const column = (
		x: number,
		width: number,
		top: number,
		height: number
	): UiRect => [ x, r[1] + top, width, height ];
	const side = Math.min( SIDE_WIDTH, Math.floor( r[2] * SIDE_SHARE ) ), middle = r[2] - 2 * side;
	const killsLabel = column( r[0], side, LABEL_TOP, LABEL_HEIGHT ),
		killsValue = column( r[0], side, VALUE_TOP, VALUE_HEIGHT ),
		floorCell = column( r[0] + side, middle, LABEL_TOP, VALUE_TOP + VALUE_HEIGHT - LABEL_TOP ),
		timeLabel = column( r[0] + side + middle, side, LABEL_TOP, LABEL_HEIGHT ),
		timeValue = column( r[0] + side + middle, side, VALUE_TOP, VALUE_HEIGHT ),
		// On a narrow plate the note ends before the fold's button.
		note = column( r[0], narrow && foldable ? r[2] - FOLD_WIDTH - 10 : r[2], NOTE_TOP, NOTE_HEIGHT );
	// The clock stands at the whole floor time until the first wave comes;
	// at a rest it counts the rest down.
	const left = tower.result ?
		0 :
		resting ?
		tower.restEndsAt - kit.now :
		tower.endsAt - Math.max( kit.now, tower.fightAt );
	const hurry = !tower.result && (resting || kit.now >= tower.fightAt) && left <= HURRY_MS;
	const line = towerNote( tower, kit.now, narrow );
	kit.quads.push(
		...kit.textQuads( "KILLS", killsLabel, killsLabel, DIM, label ),
		...kit.textQuads( String( tower.kills ), killsValue, killsValue, kit.white, value ),
		...kit.textQuads( "FLOOR " + tower.floor, floorCell, floorCell, GOLD, value ),
		...kit.textQuads( resting ? "REST" : "TIME", timeLabel, timeLabel, DIM, label ),
		...kit.textQuads( classicMenuClock( left ), timeValue, timeValue, hurry ? TONES.bad : kit.white, value ),
		...kit.textQuads( line.text, note, note, line.color, { fontIndex: FONT_TITLE, vAlign: 1, hAlign: 1 } )
	);
	kit.rect( [ r[0] + 12, r[1] + RULE_TOP, r[2] - 24, 1 ], RULE );
	if ( foldable ) {
		// The fold's button, at the right end of the note's line.
		const fold: UiRect = [ r[0] + r[2] - FOLD_WIDTH - 10, r[1] + NOTE_TOP + 2, FOLD_WIDTH, NOTE_HEIGHT - 4 ];
		paintChoice( kit, TOWER_SECURED_TOGGLE_ID, securedOpen ? "Hide" : "Show", fold, kit.white );
	}
	if ( preview && !resting ) paintItemGrid( kit, tower.rewards, r, r[1] + CHOICE_TOP + 2, paintItem! );
	if ( resting ) {
		if ( preview ) paintItemGrid( kit, tower.rewards, r, r[1] + CHOICE_TOP + 2, paintItem! );
		const width = Math.min( CHOICE_WIDTH, Math.floor( (r[2] - 3 * CHOICE_MARGIN) / 2 ) ),
			gap = Math.min( CHOICE_GAP, r[2] - 2 * width - 2 * CHOICE_MARGIN );
		const first = r[0] + Math.floor( (r[2] - 2 * width - gap) / 2 ), top = r[1] + CHOICE_TOP + grid;
		paintChoice( kit, TOWER_CONTINUE_ID, "Continue", [ first, top, width, CHOICE_HEIGHT ], TONES.good );
		paintChoice(
			kit,
			TOWER_LEAVE_ID,
			"Leave",
			[ first + width + gap, top, width, CHOICE_HEIGHT ],
			kit.white
		);
	}
	kit.blocks.push( r );
}

/*
================
rewardName

An item as the result names it: "Blade (+3)" for a piece with a plus.
================
*/
function rewardName( line: TowerRewardLine ): string {
	return line.plus > 0 ? line.name + " (+" + line.plus + ")" : line.name;
}

/*
================
placeNote

One line for what did not fit the bag: "2 items went to your storage. 1
item was lost: no room.", or "" when everything is in the bag.
================
*/
function placeNote( rewards: readonly TowerRewardLine[] ): string {
	const stored = rewards.filter( line => line.where === "STORAGE" ).length,
		lost = rewards.filter( line => line.where === "LOST" ).length;
	const items = ( amount: number ) => amount + (amount === 1 ? " item" : " items");
	return [
		stored > 0 ? items( stored ) + " went to your storage." : "",
		lost > 0 ? items( lost ) + (lost === 1 ? " was" : " were") + " lost: no room." : ""
	].filter( part => part ).join( " " );
}

/*
================
paintTowerResult

The result window of a finished climb.
================
*/
export function paintTowerResult( kit: ClassicMenuKit, tower: TowerState, paintItem?: TowerItemPainter ) {
	paintRewardWindow( kit, {
		title: "TOWER OF DEATH",
		lines: [
			{ text: RESULT_LINES[tower.result] + " on floor " + tower.floor, color: kit.white },
			{
				text: "Floors cleared: " + tower.passed + "     Kills: " + tower.kills +
					(tower.best > 0 ? "     Best: " + tower.best : ""),
				color: DIM
			}
		],
		heading: {
			text: tower.rewards.length > 0 ?
				"Reward of floor " + tower.secured :
				tower.secured > 0 ?
				"No reward for floor " + tower.secured :
				"No reward: clear floor 5 to secure one",
			color: tower.rewards.length > 0 ? TONES.good : DIM
		},
		rewards: tower.rewards,
		closesAt: tower.closesAt,
		closeId: TOWER_RESULT_CLOSE_ID,
		itemPrefix: TOWER_REWARD_ITEM_PREFIX
	}, paintItem );
}

/*
================
paintRewardWindow

A reward window. With paintItem and a reward whose items the server sent
whole, the items are a grid of pictures; otherwise they are listed by
name.
================
*/
export function paintRewardWindow( kit: ClassicMenuKit, model: RewardWindow, paintItem?: TowerItemPainter ) {
	const pictures = paintItem !== undefined && wholeItems( model.rewards );
	const shown = pictures ? model.rewards : model.rewards.slice( 0, RESULT_MAX_ITEMS ),
		more = model.rewards.length - shown.length;
	const note = pictures ? placeNote( model.rewards ) : "";
	const body = pictures ?
		gridHeight( shown.length ) + GRID_GAP + (note ? RESULT_LINE_HEIGHT : 0) :
		(shown.length + (more > 0 ? 1 : 0)) * RESULT_ITEM_HEIGHT;
	const height = RESULT_PAD + RESULT_TITLE_HEIGHT + (model.lines.length + 1) * RESULT_LINE_HEIGHT + body +
		RESULT_FOOT_HEIGHT + RESULT_PAD;
	const r: UiRect = [ Math.max( 0, Math.floor( (kit.w - RESULT_WIDTH) / 2 ) ), RESULT_TOP, RESULT_WIDTH, height ];
	kit.rect( r, EDGE );
	kit.rect( [ r[0] + 1, r[1] + 1, r[2] - 2, r[3] - 2 ], FILL );
	// The window takes the clicks inside it before the item cells do.
	kit.blocks.push( r );
	const left = r[0] + RESULT_PAD, width = r[2] - 2 * RESULT_PAD;
	const centred = { fontIndex: FONT_TITLE, vAlign: 1, hAlign: 1 };
	let top = r[1] + RESULT_PAD;
	const line = ( height: number ): UiRect => {
		const cell: UiRect = [ left, top, width, height ];
		top += height;
		return cell;
	};
	const title = line( RESULT_TITLE_HEIGHT );
	kit.quads.push(
		...kit.textQuads( model.title, title, title, GOLD, { fontIndex: FONT_LARGE, vAlign: 1, hAlign: 1 } )
	);
	for ( const entry of model.lines ) {
		const row = line( RESULT_LINE_HEIGHT );
		kit.quads.push( ...kit.textQuads( entry.text, row, row, entry.color, centred ) );
	}
	kit.rect( [ left, top + 2, width, 1 ], RULE );
	const heading = line( RESULT_LINE_HEIGHT );
	kit.quads.push( ...kit.textQuads( model.heading.text, heading, heading, model.heading.color, centred ) );
	if ( pictures ) {
		paintItemGrid( kit, shown, r, top + 4, paintItem!, model.itemPrefix );
		top += 4;
		top += gridHeight( shown.length ) + GRID_GAP - 4;
		if ( note ) {
			const row = line( RESULT_LINE_HEIGHT );
			kit.quads.push( ...kit.textQuads( note, row, row, TONES.warn, { vAlign: 1, hAlign: 1 } ) );
		}
	}
	for ( const item of pictures ? [] : shown ) {
		const row = line( RESULT_ITEM_HEIGHT );
		const name: UiRect = [ row[0], row[1], row[2] - RESULT_COUNT_WIDTH - RESULT_NOTE_WIDTH, row[3] ],
			amount: UiRect = [ name[0] + name[2], row[1], RESULT_COUNT_WIDTH, row[3] ],
			place: UiRect = [ amount[0] + amount[2], row[1], RESULT_NOTE_WIDTH, row[3] ];
		kit.quads.push(
			...kit.textQuads( rewardName( item ), name, name, kit.white, { vAlign: 1 } ),
			...kit.textQuads( "x " + item.count, amount, amount, DIM, { vAlign: 1 } )
		);
		if ( item.where ) {
			kit.quads.push(
				...kit.textQuads(
					PLACE_NOTES[item.where],
					place,
					place,
					item.where === "LOST" ? TONES.bad : TONES.warn,
					{ vAlign: 1 }
				)
			);
		}
	}
	if ( more > 0 ) {
		const row = line( RESULT_ITEM_HEIGHT );
		kit.quads.push( ...kit.textQuads( "... and " + more + " more", row, row, DIM, { vAlign: 1 } ) );
	}
	const seconds = Math.max( 1, Math.ceil( (model.closesAt - kit.now) / 1000 ) );
	const button: UiRect = [
		r[0] + Math.floor( (r[2] - CHOICE_WIDTH) / 2 ),
		top + 6,
		CHOICE_WIDTH,
		CHOICE_HEIGHT
	];
	paintChoice( kit, model.closeId, "Close (" + seconds + ")", button, kit.white );
}
