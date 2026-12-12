/*
===========================================================================

unbound-joint.test.mjs - a worn piece brings its model-space joint

A piece whose mesh holds unbound vertices names the joint NativeUnbound
in its skin. Worn on a body without that node it once ended the session
("Attachment joint NativeUnbound is absent from body").

===========================================================================
*/

import "../helpers/native-source-loader.mjs";
import assert from "node:assert/strict";
import test from "node:test";

const { adoptUnboundJoint, NATIVE_UNBOUND_JOINT } = await import(
	"../../src/engine/foundation/animation/equipment-sockets.ts"
);

const node = ( name, parent ) => ({
	name,
	parent,
	translation: [ 0, 0, 0 ],
	rotation: [ 0, 0, 0, 1 ],
	scale: [ 1, 1, 1 ]
});

test("the joint and its model-space parent are carried over once", () => {
	const body = [ node( "Bip01", -1 ), node( "Bip01 Spine", 0 ) ];
	const piece = [ node( "NativeModelSpace", -1 ), node( "Bip01", 0 ), node( NATIVE_UNBOUND_JOINT, 0 ) ];
	const index = adoptUnboundJoint( body, piece, 2 );
	assert.equal( body.length, 4 );
	assert.equal( body[index].name, NATIVE_UNBOUND_JOINT );
	assert.equal( body[body[index].parent].name, "NativeModelSpace" );
	assert.equal( body[body[index].parent].parent, -1 );
	// A second piece finds the joint the first one brought.
	assert.equal( adoptUnboundJoint( body, piece, 2 ), index );
	assert.equal( body.length, 4 );
});

test("a body that holds the joint keeps its own", () => {
	const body = [ node( "Bip01", -1 ), node( NATIVE_UNBOUND_JOINT, -1 ) ];
	assert.equal( adoptUnboundJoint( body, [ node( NATIVE_UNBOUND_JOINT, -1 ) ], 0 ), 1 );
	assert.equal( body.length, 2 );
});
