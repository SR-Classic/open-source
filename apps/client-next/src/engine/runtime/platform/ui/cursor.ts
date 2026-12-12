/*
===========================================================================

cursor.ts - the retail mouse cursor, presented by the browser

Retail 0xA15AF0 uses SetCursor. Give the browser the extracted cursor and
hotspot; it owns pointer presentation independently of game frames outside
editor interaction. Admit the image on editor hover, before a click can
focus it and before Windows can hide the native pointer. Keep that owner
through focused editing/selection; never hand off on keys. The cursor files
are browser-loaded PNGs decoded from the native DIBs
(scripts/extract_client_cursors.py): every browser draws a PNG cursor, and
Safari drew no .cur at all (BUG-068). CCursorManager_SetVisible (A15A70)
owns whether any cursor stands at all - SetCursor(handle) or SetCursor(NULL);
the /ms console command (690C40 case 0x1E) is its only caller.

The browser also drops a custom cursor wherever its image would reach
outside the viewport (cursor-viewport.ts): along the bottom and right edges
of the page, where the skill bar is, the retail glyph became the system
arrow. Retail never shows that arrow, so there the image owner takes over
as it does over an editor, drawing the current glyph at its own hotspot.

Port-only, not native (refuse): a refused action may turn the cursor red
for a moment. A browser cannot tint its own cursor, so the image owner
draws the current glyph for that moment too, under a red filter, and
steps back when the tint has run out. Retail has no such cursor.

===========================================================================
*/
import { cursorAssetUrl } from "@/engine/foundation/assets/native-assets";
import { cursorHotspot, cursorLeavesViewport } from "@/engine/foundation/ui/cursor-viewport";
import type { WorldCursor } from "@/engine/foundation/ui/world-cursor";

const DEFAULT_CURSOR: WorldCursor = 0x95;
// SetCursor(NULL): no pointer anywhere, the editing caret included.
const CURSOR_HIDDEN_RULE = "html,html *{cursor:none!important}";
// The refused tint: how long it runs, and the rule that plays it on the
// image while it carries data-refused. The filter turns the glyph's own
// colours red; the glyph's shape and hotspot stay.
export const CURSOR_REFUSED_MS = 400;
const CURSOR_REFUSED_FILTER = "brightness(.7) sepia(1) saturate(12) hue-rotate(-50deg)";
const CURSOR_REFUSED_RULE =
	`@keyframes sro-cursor-refused{0%,100%{filter:none}15%,75%{filter:${CURSOR_REFUSED_FILTER}}}` +
	`img[data-typing-cursor][data-refused]{animation:sro-cursor-refused ${CURSOR_REFUSED_MS}ms linear}`;
const EDITABLE_INPUT_TYPES = [
	"text",
	"search",
	"url",
	"tel",
	"email",
	"password",
	"number",
	"date",
	"datetime-local",
	"month",
	"time",
	"week"
];

/*
================
cursorRule

The browser's cursor everywhere, and none at all while the image owner
draws the glyph (data-sro-cursor-mode: "editing" over an editor, "edge"
where the browser would fall back to the system arrow, "refused" while
the red tint runs).
================
*/
function cursorRule( value: WorldCursor ): string {
	const hotspot = cursorHotspot( value ).join( " " );
	return `html,html *{cursor:url("${cursorAssetUrl( value )}") ${hotspot},auto!important}` +
		`html[data-sro-cursor-mode],html[data-sro-cursor-mode] *{cursor:none!important}` + CURSOR_REFUSED_RULE;
}

/*
================
editable
================
*/
function editable( target: EventTarget | null ): boolean {
	if ( target instanceof HTMLInputElement ) return !target.disabled && EDITABLE_INPUT_TYPES.includes( target.type );
	if ( target instanceof HTMLTextAreaElement ) return !target.disabled;
	return target instanceof HTMLElement && target.isContentEditable;
}

/*
================
createCursor
================
*/
export function createCursor() {
	const lifetime = new AbortController(),
		style = document.createElement( "style" ),
		typing = document.createElement( "img" );
	style.textContent = cursorRule( DEFAULT_CURSOR );
	typing.alt = "";
	typing.setAttribute( "aria-hidden", "true" );
	typing.dataset.typingCursor = "";
	typing.hidden = true;
	typing.style.cssText =
		"position:fixed;left:0;top:0;pointer-events:none;z-index:2147483647;image-rendering:pixelated;will-change:transform";
	let point: readonly [number, number] | null = null;
	// The glyph the image holds; it follows shownCursor (glyph).
	let imageCursor: WorldCursor = DEFAULT_CURSOR;
	let worldCursor: WorldCursor = DEFAULT_CURSOR, shownCursor: WorldCursor = DEFAULT_CURSOR, mouseButtons = 0;
	// The cursor manager's +0x20 byte, standing from construction.
	let visible = true;
	// The red tint is running (refuse); the animation's end clears it.
	let refused = false;

	/*
	================
	world
	================
	*/
	function world() {
		const value = worldCursor === 0x99 && (mouseButtons & 1) ? 0x9a : worldCursor;
		if ( value === shownCursor ) return;
		shownCursor = value;
		document.documentElement.dataset.sroWorldCursor = value.toString( 16 );
		style.textContent = visible ? cursorRule( value ) : CURSOR_HIDDEN_RULE;
		glyph();
	}

	/*
	================
	glyph

	The image shows the glyph the browser's cursor shows. A new source
	clears the image's size until it is decoded, so the image owner steps
	back for that moment (present) and returns on the load event.
	================
	*/
	function glyph() {
		if ( imageCursor === shownCursor ) return;
		imageCursor = shownCursor;
		typing.src = cursorAssetUrl( shownCursor );
	}

	/*
	================
	present

	hit is the element under the pointer when the caller already knows it
	(a pointer event's own hit test); otherwise the current point is
	hit-tested here. elementFromPoint forces a synchronous layout, so it must
	not run on every pointer move.
	================
	*/
	function present( target: EventTarget | null = document.activeElement, hit?: Element | null ) {
		// Focus is not the start of an editor gesture: pointer entry precedes it.
		// Hit-test the current point rather than retaining a potentially removed UI
		// element or trusting event.target while an element owns pointer capture.
		const hovered = hit !== undefined ? hit : point ? document.elementFromPoint( point[0], point[1] ) : null;
		const drawable = visible && !!point && !document.hidden && typing.complete && typing.naturalWidth > 0;
		const hotspot = cursorHotspot( imageCursor );
		const editing = drawable && (editable( target ) || editable( hovered ));
		// Where the browser would show the system arrow instead of the glyph.
		const edge = drawable && !editing && cursorLeavesViewport(
			point!,
			[ window.innerWidth, window.innerHeight ],
			{ width: typing.naturalWidth, height: typing.naturalHeight, hotspot }
		);
		const mode = editing ? "editing" : edge ? "edge" : drawable && refused ? "refused" : undefined;
		if ( mode ) {
			const transform = `translate(${point![0] - hotspot[0]}px, ${point![1] - hotspot[1]}px)`;
			if ( typing.style.transform !== transform ) typing.style.transform = transform;
		}
		if ( typing.hidden === !!mode ) typing.hidden = !mode;
		if ( mode ) {
			if ( document.documentElement.dataset.sroCursorMode !== mode ) {
				document.documentElement.dataset.sroCursorMode = mode;
			}
		} else if ( document.documentElement.dataset.sroCursorMode ) {
			delete document.documentElement.dataset.sroCursorMode;
		}
	}

	/*
	================
	leave
	================
	*/
	function leave() {
		point = null;
		mouseButtons = 0;
		world();
		present();
	}

	/*
	================
	pointer
	================
	*/
	function pointer( event: PointerEvent ) {
		if ( event.pointerType !== "mouse" ) {
			if ( event.type === "pointerdown" ) leave();
			return;
		}
		point = [ event.clientX, event.clientY ];
		mouseButtons = event.buttons;
		world();
		// An uncaptured event's target is the browser's own hit at this point.
		// While an element holds capture (the camera drag on the canvas, a
		// dragged control) no editor under the pointer can take the gesture, so
		// none is hovered.
		const target = event.target instanceof Element ? event.target : null;
		present( document.activeElement, target && !target.hasPointerCapture( event.pointerId ) ? target : null );
	}

	/*
	================
	refusedOver

	The tint has run out, or was cancelled: the browser's cursor returns.
	================
	*/
	function refusedOver() {
		if ( !refused ) return;
		refused = false;
		delete typing.dataset.refused;
		present();
	}

	typing.addEventListener( "animationend", refusedOver, { signal: lifetime.signal } );
	typing.addEventListener( "animationcancel", refusedOver, { signal: lifetime.signal } );
	typing.addEventListener( "load", () => present(), { signal: lifetime.signal } );
	typing.addEventListener( "error", () => present(), { signal: lifetime.signal } );
	window.addEventListener( "pointerover", pointer, { signal: lifetime.signal, capture: true } );
	window.addEventListener( "pointermove", pointer, { signal: lifetime.signal, capture: true } );
	window.addEventListener( "pointerdown", pointer, { signal: lifetime.signal, capture: true } );
	window.addEventListener( "pointerup", pointer, { signal: lifetime.signal, capture: true } );
	window.addEventListener( "focusin", event => present( event.target ), { signal: lifetime.signal } );
	window.addEventListener( "focusout", event => present( event.relatedTarget ), { signal: lifetime.signal } );
	window.addEventListener( "resize", () => present(), { signal: lifetime.signal } );
	window.addEventListener( "pointercancel", leave, { signal: lifetime.signal } );
	window.addEventListener( "blur", leave, { signal: lifetime.signal } );
	document.documentElement.addEventListener( "pointerleave", leave, { signal: lifetime.signal } );
	document.addEventListener( "visibilitychange", () => {
		if ( document.hidden ) leave();
	}, { signal: lifetime.signal } );
	document.head.append( style );
	document.body.append( typing );
	typing.src = cursorAssetUrl( DEFAULT_CURSOR );
	return {
		world( value: WorldCursor ) {
			const before = shownCursor;
			worldCursor = value;
			world();
			// A glyph of another size or hotspot may fit where the last did not.
			if ( shownCursor !== before && point ) present();
		},
		/*
		================
		setVisible

		A15A70: an unchanged value does nothing; otherwise the stored byte
		flips and the cursor comes back as the current glyph or goes away.
		================
		*/
		setVisible( value: boolean ) {
			if ( value === visible ) return;
			visible = value;
			style.textContent = visible ? cursorRule( shownCursor ) : CURSOR_HIDDEN_RULE;
			present();
		},
		/*
		================
		refuse

		Port-only, not native: the glyph turns red for CURSOR_REFUSED_MS. A
		tint already running starts again. Without a pointer on the page, or
		with the cursor hidden, there is nothing to tint.
		================
		*/
		refuse() {
			if ( !point || !visible ) return;
			refused = true;
			// Dropping the attribute and reading a layout value restarts the
			// animation when one is still running.
			delete typing.dataset.refused;
			void typing.offsetWidth;
			typing.dataset.refused = "";
			present();
		},
		dispose() {
			lifetime.abort();
			typing.remove();
			style.remove();
			delete document.documentElement.dataset.sroCursorMode;
			delete document.documentElement.dataset.sroWorldCursor;
		}
	};
}
