/*
===========================================================================

christmas-carols.test.mjs - the carols follow the Christmas event group

Port-only, not native (Experimental "Christmas carols", on by default):
while the row is on and the Christmas event group (1) is on, during a
snowfall, the music takes the carol mode; the fortress war's music keeps
its latch; the row off is the native region music. So-Ok's Christmas
Gift's town carols group (2006) plays them in the six towns (Jangan,
Donwhang, Hotan, Samarkand, Constantinople, Alexandria) only, the whole
window, and the region's own track everywhere else.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
const { eventMusicMode, regionMusicMode, TOWN_CAROL_MUSIC_MODE } = await import(
	"../../src/engine/foundation/gameplay/event-environment.ts"
);
const { createMusicSelection } = await import( "../../src/engine/foundation/audio/music.ts" );
const { experimentalOptions } = await import( "../../src/engine/foundation/ui/experimental-options.ts" );

test("the carols row is on by default and only an explicit false turns it off", () => {
	assert.equal( experimentalOptions().christmasCarols, true );
	assert.equal( experimentalOptions( { christmasCarols: "false" } ).christmasCarols, true );
	assert.equal( experimentalOptions( { christmasCarols: false } ).christmasCarols, false );
});

test("the carols play only with the row on and the Christmas group on", () => {
	assert.equal( eventMusicMode( 0, { 1: 1 }, true ), 1 );
	assert.equal( eventMusicMode( 0, { 1: 1 }, false ), 0, "the row off is the native region music" );
	assert.equal( eventMusicMode( 0, { 1: 0 }, true ), 0, "the event over" );
	assert.equal(
		eventMusicMode( 0, { 5: 1, 7: 1 }, true ),
		0,
		"Halloween and the decoration groups are not Christmas"
	);
	assert.equal( eventMusicMode( 3, { 1: 1 }, true ), 3, "the fortress war keeps its music" );
});

test("the carol mode cycles the four native carols", () => {
	const select = createMusicSelection();
	const played = [];
	for ( let i = 0; i < 5; i++ ) played.push( select( 1, "/assets/audio/music/jangan.mp3", false, "" )?.path );
	assert.deepEqual( played, [
		"/assets/audio/music/event_carol_01.mp3",
		"/assets/audio/music/event_carol_02.mp3",
		"/assets/audio/music/event_carol_03.mp3",
		"/assets/audio/music/event_carol_04.mp3",
		"/assets/audio/music/event_carol_01.mp3"
	] );
});

test("the town carols group plays the carols in the towns only, snow or not", () => {
	const town = eventMusicMode( 0, { 2006: 1, 7: 1 }, true );
	assert.equal( town, TOWN_CAROL_MUSIC_MODE );
	assert.equal(
		eventMusicMode( 0, { 2006: 1, 7: 1, 1: 1 }, true ),
		TOWN_CAROL_MUSIC_MODE,
		"the snow does not spread them to the fields"
	);
	for ( const profile of [ "\uC7A5\uC548", "\uB3C8\uD669", "\uD638\uD0C4", "\uC0AC\uB9C8\uB974\uCE78\uD2B8", "\uCF58\uC2A4\uD0C4\uD2F0\uB178\uD50C", "\uC54C\uB809\uC0B0\uB4DC\uB9AC\uC544" ] ) {
		assert.equal( regionMusicMode( town, profile ), 1, profile );
	}
	for ( const profile of [ "\uC7A5\uC548\uD544\uB4DC", "\uC694\uC0C8_\uC7A5\uC548", "\uB3C8\uD669\uD544\uB4DC", "\uD638\uD0C4\uD544\uB4DC", "\uC911\uC559\uC544\uC2DC\uC544", "\uB3D9\uC720\uB7FD", "\uB378\uD0C0\uC9C0\uC5ED" ] ) {
		assert.equal( regionMusicMode( town, profile ), 0, "outside the towns: " + profile + "'s own music" );
	}
	assert.equal( regionMusicMode( town, null ), 0 );
	assert.equal( eventMusicMode( 0, { 2006: 1 }, false ), 0, "the row off is the native region music" );
	assert.equal( eventMusicMode( 3, { 2006: 1 }, true ), 3, "the fortress war keeps its music" );
	assert.equal( regionMusicMode( 1, "\uC7A5\uC548\uD544\uB4DC" ), 1, "the winter event's carols keep playing everywhere" );
	assert.equal( regionMusicMode( 3, "\uC7A5\uC548" ), 3 );
});
