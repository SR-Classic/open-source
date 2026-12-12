/*
===========================================================================

empire-layout-proofs.mjs - the proofs the Empire window's layout is held to

The Empire window's places come from pure layouts
(empire-window-layout.ts, empire-roster-layout.ts and those of the other
tabs) that return the things to draw, each with its rectangle. The tests of that layout share what is here: the fonts and the
body's width they lay out with, and the proofs that no two solid things
share a pixel and that nothing leaves its ground.

===========================================================================
*/
import assert from "node:assert/strict";

// A font as small as the game's and two larger ones.
export const PENS = [
	{ measure: value => value.length * 6, line: 13 },
	{ measure: value => value.length * 7, line: 18 },
	{ measure: value => value.length * 10, line: 24 }
];
// The width of the window's body.
export const BODY_WIDTH = 864;

/*
================
apart

Whether two items share no pixel.
================
*/
export function apart( a, b ) {
	return a.rect[0] + a.rect[2] <= b.rect[0] || b.rect[0] + b.rect[2] <= a.rect[0] ||
		a.rect[1] + a.rect[3] <= b.rect[1] || b.rect[1] + b.rect[3] <= a.rect[1];
}

/*
================
solid

The items of a layout that must not share a pixel: texts, buttons, plates,
pictures, workers' faces and items of the inventory.
================
*/
export function solid( items ) {
	return items.filter( item => [ "text", "button", "choice", "picture", "portrait", "item" ].includes( item.kind ) );
}

/*
================
disjoint

The proof that no two solid items share a pixel. A plate's own words and
the face on it lie inside it and are not held against it.
================
*/
export function disjoint( items, what ) {
	const rows = solid( items );
	const inside = ( inner, outer ) =>
		inner.rect[0] >= outer.rect[0] && inner.rect[1] >= outer.rect[1] &&
		inner.rect[0] + inner.rect[2] <= outer.rect[0] + outer.rect[2] &&
		inner.rect[1] + inner.rect[3] <= outer.rect[1] + outer.rect[3];
	for ( let first = 0; first < rows.length; first++ ) {
		for ( let second = first + 1; second < rows.length; second++ ) {
			const a = rows[first], b = rows[second];
			if ( a.kind === "choice" && [ "text", "portrait" ].includes( b.kind ) && inside( b, a ) ) continue;
			assert.ok(
				apart( a, b ),
				what + ": " + JSON.stringify( [ a.kind, a.value ?? "", a.rect ] ) + " lies on " +
					JSON.stringify( [ b.kind, b.value ?? "", b.rect ] )
			);
		}
	}
}

/*
================
within

The proof that all items lie inside a rectangle.
================
*/
export function within( items, rect, what ) {
	const [x, y, width, height] = rect;
	for ( const item of items ) {
		const [left, top, wide, tall] = item.rect;
		assert.ok(
			left >= x && top >= y && left + wide <= x + width && top + tall <= y + height,
			what + ": " + JSON.stringify( [ item.kind, item.value ?? "", item.rect ] ) + " leaves " +
				JSON.stringify( [ x, y, width, height ] )
		);
	}
}
