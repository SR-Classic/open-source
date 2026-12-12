/*
===========================================================================

empire-paint.mjs - what the Empire window draws, for the Empire's tests

A stand-in for the kit ui.ts lends the window (classic-menu-layout.ts
ClassicMenuKit): it records every text, button, picture, rectangle and
control the window draws for a state, with a font of six pixels a
character, so the tests of the painted window (empire-window.test.mjs,
empire-market.test.mjs, empire-suit.test.mjs) read what a player would see
and where. A test of the Suit tab hands in the player's own (the layout's
EmpireBag: his inventory and his gold); an item the
window draws from it is recorded with its id and its place.

===========================================================================
*/
/*
================
paint

Every text, button, picture, item and rectangle the window draws for a
state.
================
*/
/**
 * @param {any} hud
 * @param {any} state
 * @param {number} [height]
 * @param {number} [width]
 * @param {any} [bag]
 */
export function paint( hud, state, height = 900, width = 1600, bag = undefined ) {
	const texts = [], buttons = [], closes = [], windows = [], pictures = [], rects = [], items = [];
	const kit = {
		w: width,
		h: height,
		now: 0,
		full: [ 0, 0, width, height ],
		white: [ 1, 1, 1, 1 ],
		lineHeight: 14,
		quads: [],
		controls: /** @type {any[]} */ ([]),
		blocks: [],
		measure: value => value.length * 6,
		hasImage: () => false,
		rect( rect, color ) {
			rects.push( { rect, color } );
		},
		textQuads( value, rect, _clip, color ) {
			texts.push( [ value, color, rect ] );
			return [];
		},
		beginWindow: () => [ 0, 0, 0, 0 ],
		endWindow() {},
		windowOrigin: ( _name, initial ) => initial,
		windowBox( title, x, y, width, windowHeight ) {
			windows.push( { title, rect: [ x, y, width, windowHeight ] } );
		},
		closeButton( _x, _y, id ) {
			closes.push( id );
		},
		button( id, value, x, y, width, disabled, selected = false ) {
			buttons.push( { id, value, disabled, selected, rect: [ x, y, width, 24 ] } );
		}
	};
	hud.paint( /** @type {any} */ (kit), state, {
		picture: ( rect, path, clip ) => pictures.push( { rect, path, clip } ),
		item: ( id, item, rect ) => items.push( { id, item, rect } )
	}, bag );
	return {
		texts: texts.map( row => row[0] ),
		colors: new Map( texts.map( row => [ row[0], row[1] ] ) ),
		places: texts,
		buttons,
		button: id => buttons.find( row => row.id === id ),
		closes,
		windows,
		pictures,
		items,
		rects,
		controls: kit.controls
	};
}
