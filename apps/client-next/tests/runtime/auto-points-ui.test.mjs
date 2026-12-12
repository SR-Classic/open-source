/*
===========================================================================

auto-points-ui.test.mjs - the point ticks in the drawn character window

Port-only, not native (runtime/ui/hud/auto-points.ts). The Auto Str/Int
ticks are drawn only on a shard that offers them; a set tick sends the
ordinary stat request for a free point, one at a time; and leaving the
world clears the tick, so the next login starts with none. The owner's own
rules are in auto-points.test.mjs.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { uiFixture, fontAtlas } from "../helpers/ui-fixture.mjs";

/*
================
characterFixture

A UI with the character window open on a shard with the given switches.
================
*/
function characterFixture( switches = {} ) {
	const sent = [];
	const f = uiFixture( command => sent.push( command.command ) );
	const game = f.state.gameplay;
	Object.assign( game, switches, {
		inventorySlotCount: 45,
		equipmentSlotCount: 13,
		progression: {
			level: 10,
			statPoints: 0,
			skillPoints: 0,
			stats: { strength: 30, intellect: 30 },
			masteries: []
		}
	} );
	let now = 0;
	const draw = () => f.ui.step( f.state, now += 400 );
	draw();
	f.ui.event( { kind: "activate", id: "open-window:Character" } );
	draw();
	const ids = () => f.presented().controls.map( control => control.id );
	const tick = id => f.presented().controls.find( control => control.id === id );
	return { f, game, sent, draw, ids, tick };
}

test("native: the character window has no ticks and a stray activation does nothing", () => {
	const s = characterFixture();
	try {
		assert.ok( s.ids().includes( "stat-str" ), "the window is open" );
		assert.equal( s.ids().some( id => id.startsWith( "auto-stat:" ) ), false );
		s.f.ui.event( { kind: "activate", id: "auto-stat:str" } );
		s.game.progression = { ...s.game.progression, statPoints: 2 };
		s.draw();
		s.draw();
		assert.deepEqual( s.sent, [] );
	} finally {
		s.f.dispose();
	}
});

test("the shard's ticks: one at most, a free point is spent on the ticked value, one request at a time", () => {
	const s = characterFixture( { autoStatPoints: true } );
	try {
		assert.equal( s.tick( "auto-stat:str" )?.selected, false );
		assert.equal( s.tick( "auto-stat:int" )?.selected, false, "every tick starts unticked" );
		s.f.ui.event( { kind: "activate", id: "auto-stat:str" } );
		s.f.ui.event( { kind: "activate", id: "auto-stat:int" } );
		s.draw();
		assert.equal( s.tick( "auto-stat:str" )?.selected, false );
		assert.equal( s.tick( "auto-stat:int" )?.selected, true, "ticking Int unticks Str" );
		assert.deepEqual( s.sent, [], "no free point yet" );

		s.game.progression = { ...s.game.progression, statPoints: 2 };
		s.draw();
		assert.deepEqual( s.sent, [ { kind: "stat-increase", stat: "int" } ] );
		s.draw();
		s.draw();
		assert.equal( s.sent.length, 1, "the next one waits for the answer" );
		s.game.progression = { ...s.game.progression, statPoints: 1, stats: { strength: 30, intellect: 31 } };
		s.draw();
		s.draw();
		assert.equal( s.sent.length, 2, "the answer and the pause, then the second point" );
	} finally {
		s.f.dispose();
	}
});

test("the tick is gone after the session leaves the world", () => {
	const s = characterFixture( { autoStatPoints: true } );
	try {
		s.f.ui.event( { kind: "activate", id: "auto-stat:str" } );
		s.draw();
		assert.equal( s.tick( "auto-stat:str" )?.selected, true );
		// A disconnect and a new login of the same character.
		const world = s.f.state.session;
		s.f.state.session = { ...world, phase: "disconnected" };
		s.draw();
		s.f.state.session = world;
		s.game.progression = { ...s.game.progression, statPoints: 3 };
		s.draw();
		s.draw();
		assert.deepEqual( s.sent, [], "nothing is spent after the new login" );
	} finally {
		s.f.dispose();
	}
});

test("the skill window: the two mastery ticks are drawn only when offered, and Max Mastery sends the level-up", () => {
	const BICHEON = 257;
	for ( const offered of [ false, true ] ) {
		const sent = [];
		const f = uiFixture( command => sent.push( command.command ) );
		try {
			Object.assign( f.state.gameplay, offered ? { maxMastery: true, maxSkills: true } : {}, {
				inventorySlotCount: 45,
				equipmentSlotCount: 13,
				skills: [],
				skillCatalog: [],
				progression: {
					level: 10,
					statPoints: 0,
					skillPoints: 1000,
					stats: { strength: 30, intellect: 30 },
					masteries: [ { id: BICHEON, level: 0 } ]
				}
			} );
			let now = 0;
			const draw = () => f.ui.step( f.state, now += 400 );
			draw();
			f.ui.event( { kind: "activate", id: "open-window:Skills" } );
			draw();
			draw();
			const ticks = () => f.presented().controls.filter( control => control.id.startsWith( "auto-max-" ) );
			assert.deepEqual(
				ticks().map( control => [ control.id, control.selected ] ),
				offered ? [ [ "auto-max-mastery:" + BICHEON, false ], [ "auto-max-skills:" + BICHEON, false ] ] : []
			);
			// The mastery's own level-up button is there either way.
			assert.ok( f.presented().controls.some( control => control.id === "mastery:" + BICHEON ) );
			f.ui.event( { kind: "activate", id: "auto-max-mastery:" + BICHEON } );
			draw();
			draw();
			assert.deepEqual( sent, offered ? [ { kind: "mastery-train", id: BICHEON } ] : [] );
			if ( offered ) {
				const [mastery, skills] = ticks();
				assert.equal( mastery?.selected, true );
				assert.ok( mastery.rect[0] + mastery.rect[2] <= skills.rect[0], "the two ticks do not overlap" );
			}
		} finally {
			f.dispose();
		}
	}
});

/*
================
labelGlyphs

The drawn glyphs of a stat row left of its plus button: the row's label.
================
*/
function labelGlyphs( f, plus ) {
	return f.scenes.at( -1 ).quads.filter( quad =>
		quad.texture === fontAtlas.image && quad.rect[1] >= plus.rect[1] - 2 && quad.rect[1] <= plus.rect[1] + 16 &&
		quad.rect[0] < plus.rect[0]
	);
}

test("the Str and Int labels, their ticks and the plus buttons stand side by side; native is untouched", () => {
	const native = characterFixture(), ticked = characterFixture( { autoStatPoints: true } );
	try {
		for ( const stat of [ "str", "int" ] ) {
			const plus = ticked.tick( "stat-" + stat ), tick = ticked.tick( "auto-stat:" + stat );
			const glyphs = labelGlyphs( ticked.f, plus );
			assert.ok( glyphs.length > 0, "the label is drawn" );
			for ( const glyph of glyphs ) {
				assert.ok( glyph.rect[0] + glyph.rect[2] <= tick.rect[0], stat + ": no letter under the tick" );
			}
			assert.ok( tick.rect[0] + tick.rect[2] <= plus.rect[0], stat + ": the tick ends before the plus button" );
			// The plus button and the native label keep their place.
			const nativePlus = native.tick( "stat-" + stat );
			assert.deepEqual( plus.rect, nativePlus.rect );
			const nativeGlyphs = labelGlyphs( native.f, nativePlus );
			assert.equal( nativeGlyphs.length, glyphs.length );
			assert.ok(
				nativeGlyphs[0].rect[0] > glyphs[0].rect[0],
				stat + ": with the ticks the label stands further left than the native one"
			);
		}
	} finally {
		native.f.dispose();
		ticked.f.dispose();
	}
});

test("the skill header with the ticks: one line at the icon's height, clear of the level-up button", () => {
	const BICHEON = 257;
	const f = uiFixture();
	try {
		Object.assign( f.state.gameplay, { maxMastery: true, maxSkills: true }, {
			inventorySlotCount: 45,
			equipmentSlotCount: 13,
			skills: [],
			skillCatalog: [],
			progression: {
				level: 10,
				statPoints: 0,
				skillPoints: 1000,
				stats: { strength: 30, intellect: 30 },
				masteries: [ { id: BICHEON, level: 0 } ]
			}
		} );
		let now = 0;
		const draw = () => f.ui.step( f.state, now += 400 );
		draw();
		f.ui.event( { kind: "activate", id: "open-window:Skills" } );
		draw();
		draw();
		const control = id => f.presented().controls.find( row => row.id === id ).rect,
			icon = control( "mastery-info:" + BICHEON ),
			mastery = control( "auto-max-mastery:" + BICHEON ),
			skills = control( "auto-max-skills:" + BICHEON ),
			levelUp = control( "mastery:" + BICHEON ),
			centre = rect => rect[1] + rect[3] / 2;
		assert.ok( icon[0] + icon[2] <= mastery[0], "the ticks begin after the icon" );
		assert.ok( mastery[0] + mastery[2] <= skills[0], "the two ticks and their captions do not overlap" );
		assert.ok( skills[0] + skills[2] <= levelUp[0], "the captions end before the level-up button" );
		assert.equal( centre( mastery ), centre( icon ), "the row is centred on the icon" );
		assert.equal( centre( skills ), centre( icon ) );
		assert.equal( centre( levelUp ), centre( icon ), "and on the level-up button" );
		// The name line is gone: no glyph is drawn above the tick row in the header.
		const above = f.scenes.at( -1 ).quads.filter( quad =>
			quad.texture === fontAtlas.image && quad.rect[0] >= mastery[0] && quad.rect[0] < levelUp[0] &&
			quad.rect[1] >= icon[1] - 2 && quad.rect[1] + quad.rect[3] <= mastery[1]
		);
		assert.equal( above.length, 0 );
	} finally {
		f.dispose();
	}
});
