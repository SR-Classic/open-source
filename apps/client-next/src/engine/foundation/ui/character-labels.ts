/*
===========================================================================

character-labels.ts - place the interface's anchored quads for this frame

The UI owns native glyph extents; the renderer owns the current frame's
model and camera anchors. Each frame this turns anchored quads (names and
speech on characters, world-anchored text) into screen quads with a depth.
A missing model or a retired actor removes its whole anchored product.

A projection instance keeps last frame's placements: a label whose placed
values did not change is the same object again, and a frame where nothing
changed is the same scene again, so the UI device skips its records (it
trusts quad and scene identity, device/ui.ts prepare).

===========================================================================
*/
import type { UiQuad, UiScene } from "@/engine/contracts/ui";
import { regionRelativeXZ } from "@/engine/foundation/world/world-space";

// CICharactor_RenderOverheadNameAndIndicators (85F4A0): the board stands 2
// above the character's height, or 7 above its ride's.
const LABEL_LIFT = 2;
// How far (pixels) an anchor may leave the pixel its label is drawn at
// before the label follows (heldPixel).
const LABEL_PIXEL_HOLD = 0.25;
const RIDE_LABEL_LIFT = 7;
// CIItem labels stand five units above the ground (CIGIDObject height).
const GROUND_ITEM_LABEL_HEIGHT = 5;
// Port-only (the target marker): how far over the ground point a footprint
// quad stands, so the floor in front of it does not cover it.
const FOOTPRINT_LIFT = 1;

/*
================
characterLabelHeight

How far above its feet a character's name board is anchored. 85F4A0 adds
the lift to CICharactor +0x224, the height that eases toward +0x220 =
GetCompositeScale (characterInfo height x 0.5, record +0x08, times the
actor's scale) x 20: the published height, never the model's bounds, so a
quadruped whose rest pose is low still carries its name above it. bindTop
serves only an actor the catalogue gives no height (not a CICharactor).
================
*/
export function characterLabelHeight(
	body: {
		readonly height?: number;
		readonly scale: number;
		readonly groundItem?: boolean;
	},
	bindTop: number,
	riding: boolean
): number {
	if ( body.groundItem ) return GROUND_ITEM_LABEL_HEIGHT;
	const lift = riding ? RIDE_LABEL_LIFT : LABEL_LIFT;
	return (body.height ?? bindTop) * body.scale + lift;
}

/*
================
retainedPlacement

The placed quad kept for q when it has exactly these placed values. A
placed quad is q's fields with the rect's origin and the depth replaced, so
equal x, y and depth (Object.is: -0 and 0 pack different bytes) mean an
equal quad. Without placements (live quads) nothing is retained.
================
*/
function retainedPlacement(
	placements: WeakMap<UiQuad, UiQuad> | null,
	q: UiQuad,
	x: number,
	y: number,
	depth: number
): UiQuad | undefined {
	const kept = placements?.get( q );
	return kept && Object.is( kept.rect[0], x ) && Object.is( kept.rect[1], y ) && Object.is( kept.depth, depth ) ?
		kept :
		undefined;
}

/*
================
projectWorldAnchor

A world-anchored quad on screen, or null behind the eye or outside the
depth range. Its rect is an offset from the projected anchor.
================
*/
function projectWorldAnchor(
	q: UiQuad,
	scene: UiScene,
	world: { origin: number; matrix: Float32Array; },
	placements: WeakMap<UiQuad, UiQuad> | null
): UiQuad | null {
	const a = q.worldAnchor!, m = world.matrix;
	const [x, z] = regionRelativeXZ( world.origin, a ),
		y = a.y;
	const w = m[3]! * x + m[7]! * y + m[11]! * z + m[15]!;
	if ( w <= 0 ) return null;
	const px = (1 + (m[0]! * x + m[4]! * y + m[8]! * z + m[12]!) / w) * scene.width / 2,
		py = (1 - (m[1]! * x + m[5]! * y + m[9]! * z + m[13]!) / w) * scene.height / 2;
	const depth = (m[2]! * x + m[6]! * y + m[10]! * z + m[14]!) / w;
	if ( depth < 0 || depth > 1 ) return null;
	const left = px + q.rect[0], top = py + q.rect[1];
	const kept = retainedPlacement( placements, q, left, top, depth );
	if ( kept ) return kept;
	const { worldAnchor, ...quad } = q;
	const placed = { ...quad, depth, rect: [ left, top, q.rect[2], q.rect[3] ] as const };
	placements?.set( q, placed );
	return placed;
}

/*
================
projectFootprintAnchor

Port-only, not native (the target marker): a quad on the ground under a
character, or null behind the eye or outside the depth range. foot is the
character's ground point in the view's world space and its footprint
radius; the quad's offset is counted in that radius, so a ring fits a
small and a large body alike.
================
*/
function projectFootprintAnchor(
	q: UiQuad,
	scene: UiScene,
	matrix: Float32Array,
	foot: readonly [number, number, number, number],
	placements: WeakMap<UiQuad, UiQuad>
): UiQuad | null {
	const m = matrix, offset = q.footprintAnchor!;
	const x = foot[0] + offset[0] * foot[3], y = foot[1] + FOOTPRINT_LIFT, z = foot[2] + offset[1] * foot[3];
	const w = m[3]! * x + m[7]! * y + m[11]! * z + m[15]!;
	if ( w <= 0 ) return null;
	const px = (1 + (m[0]! * x + m[4]! * y + m[8]! * z + m[12]!) / w) * scene.width / 2,
		py = (1 - (m[1]! * x + m[5]! * y + m[9]! * z + m[13]!) / w) * scene.height / 2;
	const depth = (m[2]! * x + m[6]! * y + m[10]! * z + m[14]!) / w;
	if ( depth < 0 || depth > 1 ) return null;
	const left = px + q.rect[0], top = py + q.rect[1];
	const kept = retainedPlacement( placements, q, left, top, depth );
	if ( kept ) return kept;
	const { characterAnchor, footprintAnchor, ...quad } = q;
	const placed = { ...quad, depth, rect: [ left, top, q.rect[2], q.rect[3] ] as const };
	placements.set( q, placed );
	return placed;
}

/*
================
projectCharacterAnchor

A character-anchored quad at its anchor: translated by the anchor's whole
pixel, so text layout stays translation-invariant, with the anchor's depth.
================
*/
function projectCharacterAnchor(
	q: UiQuad,
	anchor: readonly [number, number, number],
	placements: WeakMap<UiQuad, UiQuad>,
	pixel: readonly [number, number]
): UiQuad {
	const left = pixel[0] + q.rect[0], top = pixel[1] + q.rect[1];
	const kept = retainedPlacement( placements, q, left, top, anchor[2] );
	if ( kept ) return kept;
	const { characterAnchor, ...quad } = q;
	const placed = { ...quad, depth: anchor[2], rect: [ left, top, q.rect[2], q.rect[3] ] as const };
	placements.set( q, placed );
	return placed;
}

/*
================
heldPixel

The whole pixel of one anchor coordinate, held against jitter. The camera
follows the player, so his own name's anchor sits at the middle of the
screen: on a whole-pixel edge, where the float noise of a moving pose
flipped the cut value between two pixels from frame to frame (the name
wobbled while running and stood still at rest). The pixel last drawn is
kept until the anchor has left it by more than the margin.
================
*/
function heldPixel( value: number, held: number | undefined ): number {
	return held !== undefined && value > held - LABEL_PIXEL_HOLD && value < held + 1 + LABEL_PIXEL_HOLD ?
		held :
		Math.trunc( value );
}

/*
================
createLabelProjection

One renderer owns one projection. Placements are keyed by the admitted
source quad (admission keeps an equal quad's object, ui.ts copyUiProduct)
and reused only when their placed values are equal, so the output equals a
fresh projection's quad for quad. The previous scene object comes back
only for the same source scene with every output quad identical: the scene
is the source's fields plus those quads, so nothing else can differ. Live
quads (damage text) are new objects every frame and are never retained.
================
*/
export function createLabelProjection() {
	const placements = new WeakMap<UiQuad, UiQuad>();
	// The pixel each character's labels were last drawn at (heldPixel), with
	// the frame that last used it; rows of characters gone are dropped.
	const pixels = new Map<number, [number, number, number]>();
	let frame = 0;
	// One sort row per anchored quad of a frame, reused across frames.
	const rows: { depth: number; order: number; quad: UiQuad | null; }[] = [];
	const characterRows: typeof rows = [];
	let lastSource: UiScene | null = null, lastScene: UiScene | null = null;
	let quads: UiQuad[] = [];
	return {
		/*
		================
		project

		The scene with its anchored quads placed. live quads (the frame's
		damage text) follow the scene's own, after the labels they cover;
		without world they are dropped like the scene's world-anchored quads.
		================
		*/
		project(
			scene: UiScene,
			anchors: ReadonlyMap<number, readonly [number, number, number]>,
			world?: { origin: number; matrix: Float32Array; },
			live: readonly UiQuad[] = [],
			footprints?: ReadonlyMap<number, readonly [number, number, number, number]>
		): UiScene {
			// A frame that threw part way leaves nothing behind.
			quads.length = 0;
			characterRows.length = 0;
			frame++;
			let order = 0, drawn = 0;
			const flushCharacters = () => {
				if ( !characterRows.length ) return;
				characterRows.sort( ( a, b ) => b.depth - a.depth || a.order - b.order );
				for ( const row of characterRows ) {
					quads.push( row.quad! );
					row.quad = null;
				}
				characterRows.length = 0;
			};
			for ( const q of scene.quads ) {
				if ( q.characterAnchor !== undefined && q.footprintAnchor ) {
					// Port-only: on the ground under the character, placed like a
					// world-anchored quad.
					flushCharacters();
					const foot = footprints?.get( q.characterAnchor );
					const placed = world && foot ?
						projectFootprintAnchor( q, scene, world.matrix, foot, placements ) :
						null;
					if ( placed ) quads.push( placed );
					continue;
				}
				if ( q.characterAnchor !== undefined ) {
					const anchor = anchors.get( q.characterAnchor );
					if ( !anchor ) continue;
					const row = rows[order] ??= { depth: 0, order: 0, quad: null };
					row.depth = anchor[2];
					row.order = order++;
					let pixel = pixels.get( q.characterAnchor );
					if ( pixel?.[2] !== frame ) {
						pixel = [ heldPixel( anchor[0], pixel?.[0] ), heldPixel( anchor[1], pixel?.[1] ), frame ];
						pixels.set( q.characterAnchor, pixel );
						drawn++;
					}
					row.quad = projectCharacterAnchor( q, anchor, placements, [ pixel[0], pixel[1] ] );
					characterRows.push( row );
					continue;
				}
				flushCharacters();
				if ( q.worldAnchor ) {
					const placed = world ? projectWorldAnchor( q, scene, world, placements ) : null;
					if ( placed ) quads.push( placed );
					continue;
				}
				quads.push( q );
			}
			flushCharacters();
			if ( pixels.size > drawn ) {
				for ( const [gid, pixel] of pixels ) if ( pixel[2] !== frame ) pixels.delete( gid );
			}
			for ( const q of live ) {
				const placed = world && q.worldAnchor ? projectWorldAnchor( q, scene, world, null ) : null;
				if ( placed ) quads.push( placed );
			}
			const previous = lastScene?.quads;
			let same = scene === lastSource && previous !== undefined && previous.length === quads.length;
			for ( let i = 0; same && i < quads.length; i++ ) same = quads[i] === previous![i];
			if ( same ) return lastScene!;
			lastSource = scene;
			lastScene = { ...scene, quads };
			quads = [];
			return lastScene;
		}
	};
}

/*
================
projectCharacterLabels

One frame's projection with nothing retained: what every frame of a
projection instance must equal.
================
*/
export function projectCharacterLabels(
	scene: UiScene,
	anchors: ReadonlyMap<number, readonly [number, number, number]>,
	world?: { origin: number; matrix: Float32Array; },
	live: readonly UiQuad[] = []
): UiScene {
	return createLabelProjection().project( scene, anchors, world, live );
}
