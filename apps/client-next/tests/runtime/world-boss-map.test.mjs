/*
===========================================================================

world-boss-map.test.mjs - the world bosses' marks on the world map

Exercise the HUD owner with the production projection: every boss's place
the worker publishes is a sign on the open map with its label under it,
whether or not its boss stands, and a shard without the events draws none.

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import test from "node:test";
import assert from "node:assert/strict";
const { experimentalOptions } = await import( "../../src/engine/foundation/ui/experimental-options.ts" );
const { createWorldMapHud } = await import( "../../src/engine/runtime/ui/hud/world-map.ts" );
const { WORLD_BOSS_SIGN } = await import( "../../src/engine/foundation/ui/world-boss-layout.ts" );

const GLYPH_WIDTH = 6, GLYPH_HEIGHT = 12;
// Hotan's region and one far to the north, outside Hotan's own map page.
const HOTAN = 92 * 256 + 135, FAR_NORTH = 98 * 256 + 135;

/*
================
present

One frame of the open world map for a player in Hotan, with the given
world boss state; the quads it painted.
================
*/
function present( worldBoss ) {
	const pose = { regionId: HOTAN, x: 960, y: 0, z: 960, angle: 0 };
	const hud = createWorldMapHud( {
		assets: { available: () => 0, request: () => 0, take: () => null, cancel: () => {} },
		base: "http://fixture.invalid",
		experimental: { state: () => ({ saved: experimentalOptions() }), restore: () => {} }
	} );
	/** @type {any} */
	const input = {
		next: { entities: [] },
		game: { pose, ...(worldBoss ? { worldBoss } : {}) },
		pose,
		panel: "Map",
		w: 1200,
		h: 900,
		full: [ 0, 0, 1200, 900 ],
		hover: null,
		hudData: { map: {} },
		trackedQuest: 0,
		minimapResources: { positions: () => undefined },
		mapTeleport: { view: () => {}, viewCave: () => {}, hide: () => {} },
		reverseScrollHud: { mapping: () => false },
		text: {
			path: () => null,
			run: ( /** @type {string} */ value ) => ({ width: value.length * GLYPH_WIDTH }),
			extentHeight: () => GLYPH_HEIGHT,
			quads: ( /** @type {string} */ value, /** @type {number[]} */ rect, /** @type {number[]} */ clip ) => [ {
				texture: "glyph:" + value,
				rect,
				uv: [ 0, 0, 1, 1 ],
				color: [ 1, 1, 1, 1 ],
				clip
			} ]
		},
		resources: { has: () => true, size: () => undefined },
		paths: [],
		quads: [],
		controls: [],
		hudCopy: ( /** @type {string} */ k ) => k,
		beginWindow: () => [ 0, 0, 0, 0 ],
		endWindow: () => {},
		windowBox: () => {},
		authoredButton: () => {},
		closeButton: () => {},
		image: () => {}
	};
	try {
		hud.present( input );
		return { quads: input.quads, paths: input.paths };
	} finally {
		hud.dispose();
	}
}

test("every boss's place is a sign with its label under it", () => {
	const { quads, paths } = present( {
		marks: [
			{ event: "WEEKLY", regionId: HOTAN, x: 1200, z: 1500, label: "World Boss", alive: false },
			{ event: "DAILY", regionId: HOTAN, x: 300, z: 300, label: "Daily Boss", alive: true }
		]
	} );
	const signs = quads.filter( ( /** @type {any} */ q ) => q.texture === WORLD_BOSS_SIGN );
	assert.equal( signs.length, 2 );
	assert.ok( paths.includes( WORLD_BOSS_SIGN ), "the sign's picture is asked for" );
	for ( const [index, label] of [ "World Boss", "Daily Boss" ].entries() ) {
		const name = quads.find( ( /** @type {any} */ q ) => q.texture === "glyph:" + label );
		assert.ok( name, label + " is written" );
		const sign = signs[index].rect;
		// Centred under the sign, its head on the sign's lower edge.
		assert.equal( name.rect[1], Math.trunc( sign[1] + sign[3] ) );
		assert.equal(
			name.rect[0],
			Math.trunc( sign[0] + sign[2] / 2 - Math.trunc( label.length * GLYPH_WIDTH / 2 ) )
		);
	}
	// The boss further north is drawn above the other.
	assert.ok( signs[0].rect[1] < signs[1].rect[1] );
});

test("a shard without the events marks nothing", () => {
	const { quads } = present( undefined );
	assert.equal( quads.filter( ( /** @type {any} */ q ) => q.texture === WORLD_BOSS_SIGN ).length, 0 );
	assert.equal( quads.filter( ( /** @type {any} */ q ) => q.texture.startsWith( "glyph:World" ) ).length, 0 );
});

test("a place outside the open page is not drawn on it", () => {
	// A player in Hotan opens Hotan's own page; a boss six regions north is on the overview only.
	const { quads } = present( {
		marks: [ { event: "WEEKLY", regionId: FAR_NORTH, x: 960, z: 960, label: "World Boss", alive: true } ]
	} );
	assert.equal( quads.filter( ( /** @type {any} */ q ) => q.texture === WORLD_BOSS_SIGN ).length, 0 );
	assert.equal( quads.filter( ( /** @type {any} */ q ) => q.texture === "glyph:World Boss" ).length, 0 );
});
