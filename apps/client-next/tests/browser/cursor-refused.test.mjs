/*
===========================================================================

cursor-refused.test.mjs - the cursor turns red for a moment and comes back

Port-only, not native. A browser cannot tint its own cursor, so for the
length of the refused tint the cursor adapter draws the current glyph
itself, under a red filter, at the glyph's hotspot, and hides the browser's
cursor; when the tint has run out the browser's cursor stands alone again.
Without a pointer on the page, or with the cursor hidden, nothing is drawn.
The production adapter is loaded on a bare page: no game or session boot.

===========================================================================
*/
import { test } from "node:test";
import assert from "node:assert/strict";
import { launchProbeBrowser } from "../../../../scripts/lib/probeBrowser.mjs";
import { CLIENT_NEXT_BASE_URL } from "../../../../scripts/lib/probeEndpoints.mjs";

const VIEWPORT = { width: 1024, height: 768 };

test( "refuse tints the drawn glyph in the middle of the page and steps back", { timeout: 30000 }, async () => {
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
		const mode = () => page.evaluate( () => document.documentElement.dataset.sroCursorMode ?? null );
		const cssCursor = () => page.evaluate( () => getComputedStyle( document.body ).cursor );
		await page.waitForFunction( () => {
			const drawn = document.querySelector( "[data-typing-cursor]" );
			return drawn instanceof HTMLImageElement && drawn.complete && drawn.naturalWidth > 0;
		} );

		// No pointer on the page yet: nothing to tint.
		await page.evaluate( () => window.__cursorOwner.refuse() );
		assert.equal( await mode(), null );
		assert.equal( await image.isVisible(), false );

		// The middle of the page, where the browser's cursor stands alone.
		await page.mouse.move( 500, 400 );
		assert.equal( await mode(), null );
		const tinted = await page.evaluate( () => {
			window.__cursorOwner.refuse();
			const drawn = document.querySelector( "[data-typing-cursor]" );
			return {
				mode: document.documentElement.dataset.sroCursorMode ?? null,
				animation: drawn ? getComputedStyle( drawn ).animationName : "",
				duration: drawn ? getComputedStyle( drawn ).animationDuration : ""
			};
		} );
		assert.deepEqual( tinted, { mode: "refused", animation: "sro-cursor-refused", duration: "0.4s" } );
		assert.equal( await image.isVisible(), true );
		assert.equal( await cssCursor(), "none" );
		// The glyph really is tinted while the animation runs.
		await page.waitForFunction( () => {
			const drawn = document.querySelector( "[data-typing-cursor]" );
			return !!drawn && getComputedStyle( drawn ).filter !== "none";
		} );
		const box = await image.boundingBox();
		assert.ok( box, "the tinted glyph has a box" );
		assert.equal( box.x, 500 - 2 );
		assert.equal( box.y, 400 - 1 );

		// The tint runs out on its own and the browser's cursor returns.
		await page.waitForFunction( () => !document.documentElement.dataset.sroCursorMode );
		assert.equal( await image.isVisible(), false );
		assert.match( await cssCursor(), /sro_client_cursor_0x95\.png["']?\) 2 1, auto$/ );
		assert.equal( await image.getAttribute( "data-refused" ), null );

		// A hidden cursor is not tinted.
		await page.evaluate( () => {
			window.__cursorOwner.setVisible( false );
			window.__cursorOwner.refuse();
		} );
		assert.equal( await mode(), null );
		assert.equal( await image.isVisible(), false );

		await page.evaluate( () => window.__cursorOwner.dispose() );
		assert.equal( await image.count(), 0 );
	} finally {
		await browser.close();
	}
} );
