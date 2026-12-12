/*
===========================================================================

exchange-lock.ts - the mark over a locked side of the exchange window

The original marks every slot of a side that has locked its offer: the
lock handlers (own 0x6B21B0, partner 0x6B2120 on 0x37CF) set a flag on each
of the side's twelve slots, and the slot's painter draws an overlay while
it is set. The port drew nothing, so a player could not see that an offer
was fixed.

Port-only, not native in its look: the port marks the
side as a whole. Its twelve slots are dimmed a little and one padlock sits
over their middle, so the items underneath stay readable. The padlock is a
placeholder built from plain quads until the shard has a picture of its
own. This module owns the mark's geometry and nothing else: which side is
locked is the exchange state's, and the rules of the exchange are not
read or changed here.

===========================================================================
*/
import type { UiQuad, UiRect } from "@/engine/contracts/ui";

// The dim over the locked slots is this strong: enough to read as closed,
// light enough to keep the items and their counts readable.
const DIM_ALPHA = .38;
// The padlock's own box; its parts are placed in these pixels.
const LOCK_WIDTH = 34;
const LOCK_HEIGHT = 42;
const LOCK_ALPHA = .82;

/*
================
exchangeLockQuads

The mark over one side's slot block: the dim, then the padlock centred
in the block. Plain quads only, so the mark needs no picture.
================
*/
export function exchangeLockQuads( block: UiRect, clip: UiRect ): UiQuad[] {
	const left = Math.round( block[0] + (block[2] - LOCK_WIDTH) / 2 ),
		top = Math.round( block[1] + (block[3] - LOCK_HEIGHT) / 2 );
	const shackle = [ .82, .84, .88, LOCK_ALPHA ] as const,
		body = [ .93, .74, .26, LOCK_ALPHA ] as const,
		foot = [ .66, .48, .12, LOCK_ALPHA ] as const,
		keyhole = [ .12, .08, .03, .9 ] as const;
	/*
	================
	plain
	================
	*/
	const plain = ( rect: UiRect, color: UiQuad["color"] ): UiQuad => ({
		rect,
		color,
		texture: "",
		uv: [ 0, 0, 1, 1 ],
		clip
	});
	/*
	================
	part

	One piece of the padlock, placed in the padlock's own box.
	================
	*/
	const part = ( x: number, y: number, width: number, height: number, color: UiQuad["color"] ) =>
		plain( [ left + x, top + y, width, height ], color );
	return [
		plain( block, [ 0, 0, 0, DIM_ALPHA ] ),
		// The shackle: two posts and the bar across them.
		part( 6, 4, 5, 18, shackle ),
		part( 23, 4, 5, 18, shackle ),
		part( 6, 0, 22, 5, shackle ),
		// The body, its darker foot, and the keyhole.
		part( 0, 18, 34, 24, body ),
		part( 0, 37, 34, 5, foot ),
		part( 15, 24, 4, 5, keyhole ),
		part( 16, 28, 2, 6, keyhole )
	];
}
