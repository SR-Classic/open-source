/*
===========================================================================

cursor-edge.test.mjs - the retail glyph is drawn where the browser drops it

Chrome shows the system arrow instead of a custom cursor whose image would
reach outside the viewport: the lowest rows of the page (the skill bar) and
the right edge. There the cursor adapter draws the current glyph itself, at
that glyph's hotspot, and hides the browser's cursor; away from the edges
the browser's cursor stands alone again. The production adapter is loaded
on a bare page: no game or session boot.

===========================================================================
*/
import { test } from "node:test";
import assert from "node:assert/strict";
import { launchProbeBrowser } from "../../../../scripts/lib/probeBrowser.mjs";
import { CLIENT_NEXT_BASE_URL } from "../../../../scripts/lib/probeEndpoints.mjs";

const VIEWPORT = { width: 1024, height: 768 };

test( "the adapter draws the glyph along the viewport's edges and nowhere else", { timeout: 30000 }, async () => {
	const { browser, page } = await launchProbeBrowser( { viewport: VIEWPORT } );
	try {
		await page.route(
			new URL( CLIENT_NEXT_BASE_URL ).href,
			route => route.fulfill( { contentType: "text/html", body: '<div id="hud">HUD</div>' } )
		);
		await page.goto( CLIENT_NEXT_BASE_URL );
		await page.evaluate( async () => {
			const { createCursor } = await import( "/src/engine/runtime/platform/ui/cursor.ts" );
			window.__cursorOwner = createCursor();
		} );
		const image = page.locator( "[data-typing-cursor]" );
		const loaded = () =>
			page.waitForFunction( () => {
				const drawn = document.querySelector( "[data-typing-cursor]" );
				return drawn instanceof HTMLImageElement && drawn.complete && drawn.naturalWidth > 0;
			} );
		const mode = () => page.evaluate( () => document.documentElement.dataset.sroCursorMode ?? null );
		const cssCursor = () => page.evaluate( () => getComputedStyle( document.body ).cursor );
		await loaded();

		// The middle of the page: the browser's cursor alone.
		await page.mouse.move( 500, 400 );
		assert.equal( await image.isVisible(), false );
		assert.equal( await mode(), null );
		assert.match( await cssCursor(), /sro_client_cursor_0x95\.png["']?\) 2 1, auto$/ );

		// The lowest rows, anywhere along the edge: the image, at hotspot 2, 1.
		for ( const [x, y] of [ [ 120, 767 ], [ 500, 750 ], [ 900, 740 ] ] ) {
			await page.mouse.move( x, y );
			assert.equal( await image.isVisible(), true, `drawn at ${x},${y}` );
			assert.equal( await mode(), "edge" );
			assert.equal( await cssCursor(), "none" );
			const box = await image.boundingBox();
			assert.ok( box, "the drawn glyph has a box" );
			assert.equal( box.x, x - 2 );
			assert.equal( box.y, y - 1 );
		}

		// One row above the image's height the browser's cursor returns.
		await page.mouse.move( 500, 730 );
		assert.equal( await image.isVisible(), false );
		assert.equal( await mode(), null );

		// The right edge.
		await page.mouse.move( 1010, 300 );
		assert.equal( await image.isVisible(), true );
		assert.equal( await mode(), "edge" );

		// Another glyph: its own image and hotspot (the stall cursor, 15 15).
		await page.mouse.move( 500, 752 );
		await page.evaluate( () => window.__cursorOwner.world( 0xa3 ) );
		await loaded();
		await page.waitForFunction( () => document.documentElement.dataset.sroCursorMode === "edge" );
		assert.match( await image.getAttribute( "src" ) ?? "", /sro_client_cursor_0xa3\.png$/ );
		const stall = await image.boundingBox();
		assert.ok( stall, "the stall glyph has a box" );
		assert.equal( stall.x, 500 - 15 );
		assert.equal( stall.y, 752 - 15 );
		// Its centre hotspot leaves room where the default glyph had none.
		await page.mouse.move( 500, 745 );
		assert.equal( await image.isVisible(), false );

		// SetCursor(NULL) hides the drawn glyph too; leaving the page as well.
		await page.mouse.move( 500, 760 );
		assert.equal( await image.isVisible(), true );
		await page.evaluate( () => window.__cursorOwner.setVisible( false ) );
		assert.equal( await image.isVisible(), false );
		assert.equal( await cssCursor(), "none" );
		await page.evaluate( () => window.__cursorOwner.setVisible( true ) );
		assert.equal( await image.isVisible(), true );
		await page.locator( "html" ).dispatchEvent( "pointerleave" );
		assert.equal( await image.isVisible(), false );
		assert.equal( await mode(), null );

		await page.evaluate( () => window.__cursorOwner.dispose() );
		assert.equal( await image.count(), 0 );
	} finally {
		await browser.close();
	}
} );
