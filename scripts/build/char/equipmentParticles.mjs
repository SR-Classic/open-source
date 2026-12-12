/*
===========================================================================

equipmentParticles.mjs - native item particles and private equipment sockets

Ordinary weapons need unweighted marker bones for skill launch points even
when they have no rare glow, and the shoulder garments carry ambient
particles on their own private bones. Publish all three through the
equipment owner, with the port-only enchant sparks beside the rare glows.

===========================================================================
*/

import fs from "node:fs";
import path from "node:path";
import { parseJmxVisualEffect } from "../effects/parseJmxVisualEffect.mjs";
import { clientV150ResinfoRoot, extractedRoot, retailTextdataRoot } from "../world/paths.mjs";
import { loadEquipmentRecords } from "./equipmentVisualRecords.mjs";
import { ownGlowTiers, vsroItemGlowRoot } from "./equipmentGlowMetadata.mjs";
import { dataAssetPath, loadDataAsset } from "../shared/jmxAssetIO.mjs";
import { parseCharacterBsr, parseBsk } from "./formats.mjs";

const WEAPON_TYPE = 6;
const DUAL_WEAPON_TYPES = new Set( [ 9, 13 ] );
const HARP_TYPE = 14;
const SHIELD_TYPE = 4;
// Weapon TypeID4 classes that carry their own enchant spark program.
const BOW_TYPES = new Set( [ 6, 12 ] );
const STAFF_TYPES = new Set( [ 10, 11, 15 ] );
// The fortress hammers are siege tools, never enchanted.
const FORTRESS_HAMMER_TYPE = 16;
// A beginner item names the model of its _01_A sibling.
const BEGINNER_SUFFIX = "_DEF";
const RARE_SUFFIX = "_RARE";
const SPARK_ROOT = "system/system_enchant";
// The weapon skeletons' effect-run anchor bones: a spark run travels the
// segment between them (a spark anchored at any other bone is a class
// pattern around that bone, not a run).
const RUN_START_BONE = "ai_start";
const RUN_END_BONE = "ai_end";
// How much of that segment a run may cover. The far bone sits at the hand,
// so a run over the whole segment ends with a star beside it.
const RUN_REACH = 0.85;
// The fallback sparks' lowest reinforcement (equipment-appearance.ts ENCHANT_SPARK_PLUS).
const ENCHANT_SPARK_PLUS = 8;
// The item data's rarity column: 2 is sealed, 6 is a sealed set piece (`_SET_A_RARE` / `_SET_B_RARE`).
const SEALED_STATES = new Set( [ 2, 6 ] );
// ModDataParticle set kind of the always-on ambient set (model-particles.ts).
export const AMBIENT_MODIFIER_KIND = 2;
// The mall avatar import's per-source markers (mall_avatar_import.py SOURCES).
const MALL_AVATAR_MARKERS = [
	".opensro-mall-avatars.json",
	".opensro-mall-avatars-v1696.json",
	".opensro-mall-avatars-archive.json"
];

/*
================
itemRareRows

itemrare.txt's rows for the sealed items (special state 2 or 6), by item code: the
authored effect, its bone and its scale.
================
*/
function itemRareRows( byCode ) {
	const out = new Map();
	for (
		const line of fs.readFileSync( path.join( clientV150ResinfoRoot, "itemrare.txt" ), "utf8" ).split( /\r?\n/ )
	) {
		if ( !line.trim() || line.trim().startsWith( "//" ) ) continue;
		const c = line.trim().split( /\s+/ ), item = byCode.get( c[0] );
		if ( !item || !SEALED_STATES.has( item.specialState ) ) continue;
		if (
			c.length !== 5 || !Number.isFinite( Number( c[2] ) ) || Number( c[2] ) <= 0 || c[4] !== "none"
		) throw Error( "Unsupported itemrare row " + line );
		const effectPath = c[1].replaceAll( "\\", "/" ).toLowerCase();
		if ( !effectPath.endsWith( ".efp" ) || effectPath.includes( ".." ) ) {
			throw Error(
				"Invalid special-state effect"
			);
		}
		if ( !out.has( item.code ) ) out.set( item.code, [] );
		out.get( item.code ).push( { effectPath, bone: c[3], scale: Math.fround( Number( c[2] ) / 100 ) } );
	}
	return out;
}

/*
================
equipmentParticleCatalog

Only the sealed special states (2 and 6) activate itemrare's authored particle descriptors.
================
*/
export function equipmentParticleCatalog( records = loadEquipmentRecords( retailTextdataRoot ) ) {
	const byCode = new Map( [ ...records.values() ].map( r => [ r.code, r ] ) ), out = {};
	for ( const [code, rows] of itemRareRows( byCode ) ) {
		out[byCode.get( code ).id] = rows.map( row => ({ ...row, offset: [ 0, 0, 0 ], root: false }) );
	}
	return out;
}

/*
================
enchantSparkEffect

The spark program for one weapon or shield class, or null for an item
that is never enchanted.
================
*/
function enchantSparkEffect( record ) {
	if ( record.tid[2] === SHIELD_TYPE ) return SPARK_ROOT + "shield_a_01.efp";
	if ( record.tid[2] !== WEAPON_TYPE || record.tid[3] === FORTRESS_HAMMER_TYPE ) return null;
	if ( BOW_TYPES.has( record.tid[3] ) ) return SPARK_ROOT + "bow_a_01.efp";
	if ( record.tid[3] === HARP_TYPE ) return SPARK_ROOT + "harp_a_01.efp";
	if ( STAFF_TYPES.has( record.tid[3] ) ) return SPARK_ROOT + "staff_a_01.efp";
	return SPARK_ROOT + "_a_01.efp";
}

/*
================
officialEnchantSparks

Port-only, not native: the later client's per-item spark table
(resinfo/itemoptionefp.txt, imported by scripts/import_vsro_item_glow.py):
item codename, effect, scale percent, bone, offset ("none"), and the
lowest reinforcement that draws it. Null when the table is not imported.
================
*/
function officialEnchantSparks( byCode, vsroRoot ) {
	const file = path.join( vsroRoot, "itemoptionefp.txt" );
	if ( !fs.existsSync( file ) ) return null;
	const out = {};
	for ( const line of fs.readFileSync( file, "latin1" ).split( /\r?\n/ ) ) {
		if ( !line.trim() || line.trim().startsWith( "//" ) ) continue;
		const c = line.trim().split( /\t/ ), item = byCode.get( c[0] );
		// A later-client item the v1.150 data does not have draws nothing.
		if ( !item || item.slot === null ) continue;
		// The field count is checked before any field is read, so a short
		// row fails with this error instead of a TypeError on a missing one.
		if ( c.length < 6 ) throw Error( "Unsupported itemoptionefp row " + line );
		const effectPath = c[1].replaceAll( "\\", "/" ).toLowerCase(),
			scale = Number( c[2] ),
			threshold = Number( c[5] );
		if (
			!effectPath.endsWith( ".efp" ) || effectPath.includes( ".." ) ||
			!Number.isFinite( scale ) || scale <= 0 || !c[3] || c[4] !== "none" ||
			!Number.isInteger( threshold ) || threshold < 1 || threshold > 255
		) throw Error( "Unsupported itemoptionefp row " + line );
		(out[item.id] ??= []).push( {
			effectPath,
			bone: c[3],
			scale: Math.fround( scale / 100 ),
			offset: [ 0, 0, 0 ],
			root: false,
			threshold
		} );
	}
	return out;
}

/*
================
collectRunOffsets

Every station offset one parsed effect authors along its run axis: the
SetPosition values of its node render programs and Program controllers
(the two carry the same stations in the shipped effects).
================
*/
function collectRunOffsets( node, out ) {
	const programs = (node.controllers ?? []).filter( c => c.name === "Program" ).flatMap( c => c.program ?? [] );
	for ( const op of [ ...(node.renderProgram ?? []), ...programs ] ) {
		if ( op.name === "SetPosition" ) out.push( op.parameter?.value?.[0] );
	}
	for ( const child of node.children ?? [] ) collectRunOffsets( child, out );
}

/*
================
enchantProgramRun

The run one spark program authors, as its least and greatest station
offset, or null when the game does not hold the effect or it authors no
station: a class pattern around its bone keeps its authored scale.
================
*/
function enchantProgramRun( effectPath ) {
	const file = path.join( extractedRoot, "Particles_extracted", effectPath );
	if ( !fs.existsSync( file ) ) return null;
	const parsed = parseJmxVisualEffect( fs.readFileSync( file ), effectPath );
	const offsets = [];
	collectRunOffsets( parsed.root, offsets );
	const finite = offsets.filter( Number.isFinite );
	if ( !finite.length ) return null;
	return { min: Math.min( ...finite ), max: Math.max( ...finite ) };
}

/*
================
quatMultiply

The Hamilton product of two unit quaternions in the BSKs' xyzw order:
the parent's rotation applied after the child's.
================
*/
function quatMultiply( a, b ) {
	const [ax, ay, az, aw] = a, [bx, by, bz, bw] = b;
	return [
		aw * bx + ax * bw + ay * bz - az * by,
		aw * by - ax * bz + ay * bw + az * bx,
		aw * bz + ax * by - ay * bx + az * bw,
		aw * bw - ax * bx - ay * by - az * bz
	];
}

/*
================
quatRotate

A vector turned by a unit quaternion (the BSKs pose their bones so).
================
*/
function quatRotate( q, v ) {
	const [x, y, z, w] = q, [vx, vy, vz] = v;
	const tx = 2 * (y * vz - z * vy), ty = 2 * (z * vx - x * vz), tz = 2 * (x * vy - y * vx);
	return [ vx + w * tx + (y * tz - z * ty), vy + w * ty + (z * tx - x * tz), vz + w * tz + (x * ty - y * tx) ];
}

/*
================
boneChainPosition

One bone's position in its skeleton's own space: its ancestors' local
poses composed root-first.
================
*/
function boneChainPosition( bones, index ) {
	const chain = [];
	for ( let n = index; n >= 0; n = bones[n].parentIndex ) chain.unshift( bones[n] );
	let position = [ 0, 0, 0 ], rotation = [ 0, 0, 0, 1 ];
	for ( const bone of chain ) {
		const moved = quatRotate( rotation, bone.local.t );
		position = [ position[0] + moved[0], position[1] + moved[1], position[2] + moved[2] ];
		rotation = quatMultiply( rotation, bone.local.q );
	}
	return position;
}

/*
================
equipmentRunSegment

The length of the effect run a worn model authors, between its ai_start
and ai_end bones, or null when the model names neither (bows, shields
and harps anchor their class patterns elsewhere). Skeletons are parsed
once per build (the skeletons map is the caller's cache).
================
*/
function equipmentRunSegment( record, skeletons ) {
	if ( !record.resolvedModel || !fs.existsSync( dataAssetPath( record.resolvedModel ) ) ) return null;
	const bsr = parseCharacterBsr( fs.readFileSync( dataAssetPath( record.resolvedModel ) ), record.resolvedModel );
	if ( !bsr.skeletonPath || !fs.existsSync( dataAssetPath( bsr.skeletonPath ) ) ) return null;
	if ( !skeletons.has( bsr.skeletonPath ) ) {
		const bytes = fs.readFileSync( dataAssetPath( bsr.skeletonPath ) );
		skeletons.set( bsr.skeletonPath, parseBsk( bytes, bsr.skeletonPath ) );
	}
	const bones = skeletons.get( bsr.skeletonPath ).bones,
		start = bones.findIndex( b => b.name === RUN_START_BONE ),
		end = bones.findIndex( b => b.name === RUN_END_BONE );
	if ( start < 0 || end < 0 ) return null;
	const a = boneChainPosition( bones, start ), b = boneChainPosition( bones, end );
	return Math.hypot( b[0] - a[0], b[1] - a[1], b[2] - a[2] );
}

/*
================
fitEnchantSparkScale

Shortens one spark row that would run past RUN_REACH of the blade; any
other row keeps its authored scale. A row is a blade run when its program
authors a one-way run and it anchors at the ai bone that run marches away
from (ai_start outward, ai_end inward), on a model that names the pair.
The caches are the caller's, one per build.
================
*/
function fitEnchantSparkScale( row, record, runs, skeletons ) {
	if ( row.bone !== RUN_START_BONE && row.bone !== RUN_END_BONE ) return;
	if ( !runs.has( row.effectPath ) ) runs.set( row.effectPath, enchantProgramRun( row.effectPath ) );
	const run = runs.get( row.effectPath );
	if ( !run ) return;
	const span = run.max - run.min;
	if ( !(span > 0) ) return;
	// A run marches one way from its anchor: outward stations are all
	// ahead of ai_start, inward ones all behind ai_end.
	if ( row.bone === RUN_START_BONE ? run.min < 0 : run.max > 0 ) return;
	const segment = record ? equipmentRunSegment( record, skeletons ) : null;
	if ( !segment ) return;
	row.scale = Math.min( row.scale, Math.fround( segment * RUN_REACH / span ) );
}

/*
================
bladeSparkBones

The bones and scales one fallback spark takes from its rare twin's rows.
The rare glow authors a program of its own for each end of a blade, but
the spark programs all march one way, from the tip toward the grip
(stations 0 to -4.8 on X, where ai_end lies at +X of ai_start). On
ai_start the run left the pommel and floated behind the hand, so a row
there moves to ai_end; the twin's own ai_end row keeps its scale.
================
*/
function bladeSparkBones( twin ) {
	const bones = new Map();
	for ( const row of twin ) {
		if ( row.bone !== RUN_START_BONE && !bones.has( row.bone ) ) bones.set( row.bone, row.scale );
	}
	const start = twin.find( row => row.bone === RUN_START_BONE );
	if ( start && !bones.has( RUN_END_BONE ) ) bones.set( RUN_END_BONE, start.scale );
	return bones;
}

/*
================
fitEnchantSparkScales

Port-only: a blade spark stays on the blade. The run programs are fixed
templates (4.8 stations) and the scale column is no length, so on some
models a run reached the grip or went past it. The scale is never raised:
OpenSRO stretches each run to the whole segment, which also enlarges its
stars and puts the last one beside the hand (seen on ITEM_EU_TSWORD_07_A).
Class patterns around other bones, and runs a model cannot anchor, keep
their authored scale.
================
*/
function fitEnchantSparkScales( sparks, records ) {
	const byId = new Map( [ ...records.values() ].map( r => [ r.id, r ] ) ),
		runs = new Map(),
		skeletons = new Map();
	for ( const [id, rows] of Object.entries( sparks ) ) {
		for ( const row of rows ) fitEnchantSparkScale( row, byId.get( Number( id ) ), runs, skeletons );
	}
	return sparks;
}

/*
================
equipmentEnchantSparks

Port-only, not native: the enchant sparks on a
reinforced weapon or shield. v1.150 ships system_enchant*_a_01.efp in Particles.pk2/system, but
neither SRO_Client.exe nor any v1.150 resinfo or textdata table names
them, so the original never drew them. With the later client's
itemoptionefp.txt imported, each item takes its authored effect, bone,
scale and threshold. Without it, each item wears its class's program on
the bones and at the scales itemrare.txt authors for its rare twin (the
same model): its own itemrare row, code_RARE, or for a beginner _DEF item
its _01_A sibling's twin when the model matches; an item without a twin
gets none, and the threshold is ENCHANT_SPARK_PLUS. A twin's ai_start
row moves to ai_end (bladeSparkBones). Either way, a blade run too long for
its model is shortened (fitEnchantSparkScales).
================
*/
export function equipmentEnchantSparks(
	records = loadEquipmentRecords( retailTextdataRoot ),
	vsroRoot = vsroItemGlowRoot
) {
	const byCode = new Map( [ ...records.values() ].map( r => [ r.code, r ] ) );
	const official = officialEnchantSparks( byCode, vsroRoot );
	if ( official ) return fitEnchantSparkScales( official, records );
	const rare = itemRareRows( byCode ), out = {};
	for ( const record of records.values() ) {
		if ( record.slot === null ) continue;
		const effectPath = enchantSparkEffect( record );
		if ( !effectPath ) continue;
		let twin = rare.get( record.code ) ?? rare.get( record.code + RARE_SUFFIX );
		if ( !twin && record.code.endsWith( BEGINNER_SUFFIX ) ) {
			const base = byCode.get( record.code.slice( 0, -BEGINNER_SUFFIX.length ) );
			if ( base && base.resolvedModel === record.resolvedModel ) twin = rare.get( base.code + RARE_SUFFIX );
		}
		if ( !twin ) continue;
		out[record.id] = [ ...bladeSparkBones( twin ) ].map( ( [bone, scale] ) => ({
			effectPath,
			bone,
			scale,
			offset: [ 0, 0, 0 ],
			root: false,
			threshold: ENCHANT_SPARK_PLUS
		}) );
	}
	return fitEnchantSparkScales( out, records );
}

/*
================
enchantSparkTiers

Port-only, not native: the own glow tiers that colour their sparks
(equipmentGlowMetadata.mjs ownGlowTiers), each with the effect it draws in
place of every plain one: the same program's copy named with the tier's
suffix, as system_enchant_a_01.efp becomes system_enchant_a_01_<suffix>.efp.
A copy the game does not hold fails the build rather than the client.
================
*/
export function enchantSparkTiers(
	sparks,
	tiers = ownGlowTiers(),
	particlesRoot = path.join( extractedRoot, "Particles_extracted" )
) {
	const plain = [ ...new Set( Object.values( sparks ).flat().map( row => row.effectPath ) ) ].sort();
	return tiers.map( tier => {
		const effects = {};
		for ( const effectPath of tier.sparks ? plain : [] ) {
			effects[effectPath] = effectPath.replace( /\.efp$/, `_${tier.sparks}.efp` );
			if ( !fs.existsSync( path.join( particlesRoot, effects[effectPath] ) ) ) {
				throw Error( "Missing own spark effect " + effects[effectPath] );
			}
		}
		return { plus: tier.plus, effects };
	} );
}

/*
================
avatarWornEffects

Port-only, not native: the worn auras of the later clients' mall avatars
(mall_avatar_import.py avatar_effects), by item id. Each import source's
marker lists its avatars' skilleffectset loops by codename; an off or
absent source lists none, so a v1.150 build publishes an empty table.
================
*/
export function avatarWornEffects( records = loadEquipmentRecords( retailTextdataRoot ), root = extractedRoot ) {
	const byCode = new Map( [ ...records.values() ].map( r => [ r.code, r ] ) ), out = {};
	for ( const name of MALL_AVATAR_MARKERS ) {
		const file = path.join( root, name );
		if ( !fs.existsSync( file ) ) continue;
		const marker = JSON.parse( fs.readFileSync( file, "utf8" ) );
		if ( !marker.enabled ) continue;
		for ( const [code, rows] of Object.entries( marker.effects ?? {} ) ) {
			const record = byCode.get( code );
			if ( !record || !Array.isArray( rows ) ) throw Error( "Avatar effect for an unknown item " + code );
			// The equipment records own what an avatar is (buildEquipmentVisuals
			// avatarSlot comes from the same flag), so a marker naming a
			// worn item that is not one refuses here, whichever dress asks.
			if ( !record.avatar ) throw Error( "Avatar effect for a non-avatar item " + code );
			out[record.id] = wornEffectRows( code, rows );
		}
	}
	return out;
}

/*
================
wornEffectRows

One marker's aura rows (avatar_effects.py loop_effect) as published worn
particles. An authored scale replaces the wearer's model scale
(modelParticleAttachment); without one the aura follows the wearer, as
the body's own ambient set does. The offset takes the BSR particle's Z
flip (model-particles.ts).
================
*/
export function wornEffectRows( code, rows ) {
	return rows.map( row => {
		const effectPath = String( row.effectPath ).replaceAll( "\\", "/" ).toLowerCase();
		const offset = row.offset ?? [ 0, 0, 0 ];
		if (
			!effectPath.endsWith( ".efp" ) || effectPath.includes( ".." ) || typeof row.root !== "boolean" ||
			typeof row.bone !== "string" || (!row.root && !row.bone) || !(row.scale > 0) ||
			!Array.isArray( offset ) || offset.length !== 3 || !offset.every( Number.isFinite )
		) throw Error( "Invalid avatar effect " + code + ": " + JSON.stringify( row ) );
		return {
			effectPath,
			bone: row.bone,
			root: row.root,
			...(row.scale !== 1 ? { scale: Math.fround( row.scale ) } : {}),
			offset: [ Math.fround( offset[0] ), Math.fround( offset[1] ), Math.fround( -offset[2] ) || 0 ]
		};
	} );
}

/*
================
equipmentSources

The native resources of one item on one body: 870040 pairs EU axes and
daggers, and a female harp uses its authored _f resource.
================
*/
export function equipmentSources( record, female ) {
	const model = record.resolvedModel;
	if ( !model ) return [];
	if ( record.tid[2] === WEAPON_TYPE && DUAL_WEAPON_TYPES.has( record.tid[3] ) ) {
		return [ model.replace( /\.bsr$/, "_r.bsr" ), model.replace( /\.bsr$/, "_l.bsr" ) ];
	}
	if ( record.tid[2] === WEAPON_TYPE && record.tid[3] === HARP_TYPE && female ) {
		return [ model.replace( /\.bsr$/, "_f.bsr" ) ];
	}
	return [ model ];
}

/*
================
equipmentAmbientParticles

The ambient ModDataParticle sets authored inside worn equipment resources,
by source path. In v1.150 only the 36 shoulder garments carry one: their
orbs and crystals glow through item_equip_*shoulder*.efp on bones of the
garment's private skeleton.

INFERENCE: an equipped item is a CRes like any other model, so its ambient
set starts through the same ACD4D0 -> AE3840 path as a body's or a drop's;
those programs have no other owner in the data.
================
*/
export function equipmentAmbientParticles( records = loadEquipmentRecords( retailTextdataRoot ) ) {
	const out = new Map();
	for ( const record of records.values() ) {
		if ( record.slot === null ) continue;
		for ( const female of [ false, true ] ) {
			for ( const source of equipmentSources( record, female ) ) {
				if ( out.has( source ) || !fs.existsSync( dataAssetPath( source ) ) ) continue;
				const bsr = parseCharacterBsr( fs.readFileSync( dataAssetPath( source ) ), source );
				out.set( source, bsr.particleModifiers.filter( m => m.kind === AMBIENT_MODIFIER_KIND ) );
			}
		}
	}
	for ( const [source, modifiers] of out ) if ( !modifiers.length ) out.delete( source );
	return out;
}

/*
================
publishEquipmentParticleMetadata

ABC680 links the private hierarchy; A981A0 searches its markers for skill
attachments. Mesh weights and rarity do not determine whether a bone exists.
Namespaced handles let item particles continue to select an exact branch.
A branch also carries its resource's ambient particle set, whose bones are
private nodes of that branch; an animated resource is an auxiliary handle
instead and carries the set itself.
================
*/
export async function publishEquipmentParticleMetadata( dress, vsroRoot = vsroItemGlowRoot, tiers = ownGlowTiers() ) {
	const records = loadEquipmentRecords( retailTextdataRoot ),
		particles = equipmentParticleCatalog( records ),
		sparks = equipmentEnchantSparks( records, vsroRoot ),
		ambient = equipmentAmbientParticles( records ),
		cache = new Map();
	dress.specialGlows = particles;
	dress.enchantSparks = sparks;
	// Port-only, not native: avatarWornEffects. Their bones are the wearer's
	// own, so no private branch is needed.
	const avatarEffects = avatarWornEffects( records );
	dress.avatarEffects = avatarEffects;
	for ( const [id, record] of records ) {
		// A shield needs its private branch for its sparks' bones too.
		const effects = [ ...(particles[id] ?? []), ...(sparks[id] ?? []) ], visual = dress.equipment[id];
		if ( !visual ) continue;
		for ( const [body, entry] of Object.entries( visual.bodies ) ) {
			// An auxiliary entry carries its own ambient set on its own bones.
			if ( !entry || entry.auxiliary ) continue;
			const paths = equipmentSources( record, body.endsWith( "_W" ) );
			if ( record.tid[2] !== WEAPON_TYPE && effects.length === 0 && !paths.some( p => ambient.has( p ) ) ) {
				continue;
			}
			if ( entry.parts.length !== paths.length ) throw Error( "Equipment private branch/part mismatch " + id );
			entry.branches = [];
			for ( let i = 0; i < paths.length; i++ ) {
				const source = paths[i];
				let branch = cache.get( source );
				if ( branch === undefined ) {
					const bsr = parseCharacterBsr( await loadDataAsset( source ), source );
					if ( !bsr.skeletonPath || !bsr.skeletonAttachBone ) branch = null;
					else {
						// An animated resource is its own auxiliary handle
						// (buildEquipmentVisuals animatedEquipmentEntry); a
						// branch here would freeze its bones at the bind pose.
						if ( bsr.animationPaths.length ) {
							throw Error( "Unresolved animated equipment branch " + source );
						}
						const skeleton = parseBsk( await loadDataAsset( bsr.skeletonPath ), bsr.skeletonPath );
						branch = {
							attachBone: bsr.skeletonAttachBone,
							nodes: skeleton.bones.map( b => ({
								name: b.name,
								parent: b.parentIndex,
								translation: [ b.local.t[0], b.local.t[1], -b.local.t[2] ],
								rotation: [ -b.local.q[0], -b.local.q[1], b.local.q[2], b.local.q[3] ],
								scale: [ 1, 1, 1 ]
							}) ),
							...(ambient.has( source ) ? { particleModifiers: ambient.get( source ) } : {})
						};
					}
					if ( ambient.has( source ) ) {
						for ( const entry of ambient.get( source ).flatMap( m => m.entries ) ) {
							if ( !branch?.nodes.some( n => n.name === entry.boneName ) ) {
								throw Error(
									"Missing native ambient particle socket " + source + ":" + entry.boneName
								);
							}
						}
					}
					cache.set( source, branch );
				}
				for ( const effect of particles[id] ?? [] ) {
					if ( !branch?.nodes.some( n => n.name === effect.bone ) ) {
						throw Error( "Missing native special-state socket " + source + ":" + effect.bone );
					}
				}
				// Port-only sparks name the later client's bones; one a v1.150
				// model lacks is left out rather than failing the build.
				if ( sparks[id] ) {
					sparks[id] = sparks[id].filter( effect => branch?.nodes.some( n => n.name === effect.bone ) );
					if ( !sparks[id].length ) delete sparks[id];
				}
				if ( branch ) entry.branches.push( { ...branch, part: entry.parts[i] } );
			}
		}
	}
	dress.enchantSparkTiers = enchantSparkTiers( sparks, tiers );
	return {
		items: Object.keys( particles ).length,
		sparks: Object.keys( sparks ).length,
		avatarEffects: Object.keys( avatarEffects ).length,
		ambient: ambient.size,
		sources: cache.size
	};
}
