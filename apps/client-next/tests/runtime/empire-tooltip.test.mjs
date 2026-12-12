/*
===========================================================================

empire-tooltip.test.mjs - the Empire window's words and tooltips

Loads the TypeScript sources directly through the shared native loader
(tests/helpers/native-source-loader.mjs). A worker's figures are written
in the game's own words: a caravan's life is its HP, a movement speed is
in tenths with the unit ms, and what his transport carries is its
capacity; what it gets back when it is left alone is a percentage of its
HP per recovery step. What a next step changes (the next level of a track, the next
transport) is said by a tooltip, in the worker's own figures and with its
price, for the step's button and for the row or panel it lies on. Where
those stand has its own test (empire-window.test.mjs).

===========================================================================
*/
import "../helpers/native-source-loader.mjs";
import { pathToFileURL as sourceFileUrl } from "node:url";
import { test } from "node:test";
import assert from "node:assert/strict";
import {
	armourTrack,
	busy,
	frame,
	idle,
	opening,
	profitTrack,
	recoveryTrack,
	speedTrack
} from "../helpers/empire-fixtures.mjs";

// How the fixture's caravans recover, and a server that knows no recovery.
const RECOVERY = { recoverySeconds: 5, recoveryDelay: 10 };
const NO_RECOVERY = { recoverySeconds: 0, recoveryDelay: 0 };

/*
================
load
================
*/
async function load( path ) {
	return import( sourceFileUrl( "src/engine/" + path ).href );
}
const { createEmpire } = await load( "runtime/simulation/worker/session/world/gameplay/empire/empire.ts" );
const {
	empireRecoveryRate,
	empireSpeed,
	empireTransportTooltip,
	empireUpgradeRow,
	empireUpgradeTooltip,
	empireWorkerFigures
} = await load( "foundation/ui/empire-layout.ts" );
const { createEmpireHud } = await load( "runtime/ui/hud/empire-hud.ts" );

test("a speed is written in tenths with the unit ms, and a caravan's life is its HP", () => {
	assert.equal( empireSpeed( 34 ), "3.4 ms" );
	assert.equal( empireSpeed( 37.44 ), "3.7 ms" );
	assert.equal( empireSpeed( 40 ), "4.0 ms" );
	assert.equal( empireSpeed( 44 ), "4.4 ms" );
	assert.equal( empireSpeed( 0 ), "0.0 ms" );
	assert.deepEqual( empireWorkerFigures( { ...idle, speed: 34, profit: 0, hp: 10000 }, RECOVERY ), [
		{ label: "Speed", value: "3.4 ms" },
		{ label: "Profit bonus", value: "+0%" },
		{ label: "HP", value: "10,000" },
		{ label: "HP recovery", value: "1.0% every 5 s" },
		{ label: "Capacity", value: "2 stars" }
	] );
	assert.equal(
		empireUpgradeRow( { ...armourTrack, level: 0, percent: 0, nextCost: 1000000, nextPercent: 15 }, RECOVERY )
			.effect,
		"+0% -> +15% HP"
	);
	assert.equal(
		empireUpgradeRow( speedTrack, RECOVERY ).effect,
		"+0% -> +10% speed",
		"a speed upgrade stays a percentage"
	);
});

test("what a caravan recovers is a percentage of its HP with one decimal place, and how often", () => {
	assert.deepEqual( [ 0, 5, 10, 15, 125, 1000 ].map( empireRecoveryRate ), [
		"0.0%",
		"0.5%",
		"1.0%",
		"1.5%",
		"12.5%",
		"100.0%"
	] );
	const figure = ( worker, recovery ) =>
		empireWorkerFigures( worker, recovery ).find( row => row.label === "HP recovery" )?.value;
	assert.equal( figure( { ...idle, recovery: 15 }, { recoverySeconds: 60, recoveryDelay: 0 } ), "1.5% every 60 s" );
	assert.equal( figure( idle, NO_RECOVERY ), undefined, "a server that knows no recovery has no such line" );
	// The track's row: the whole rate now and next, no bonus, and the Upgrade button like any other.
	assert.deepEqual( empireUpgradeRow( recoveryTrack, RECOVERY ), {
		name: "Recovery",
		level: "0 / 5",
		effect: "1.0% -> 1.5% HP every 5 s",
		button: "Upgrade: 800,000 gold",
		affordable: true
	} );
	assert.deepEqual( empireUpgradeRow( { ...recoveryTrack, level: 5, percent: 35, nextCost: 0 }, RECOVERY ), {
		name: "Recovery",
		level: "5 / 5",
		effect: "3.5% HP every 5 s",
		button: null,
		affordable: true
	} );
	assert.equal( empireUpgradeRow( recoveryTrack, NO_RECOVERY ).effect, "1.0% -> 1.5% HP" );
});

/*
================
tipLines

A tooltip's rows as their words, and that the first is its title.
================
*/
function tipLines( rows ) {
	assert.equal( rows[0].heading, true );
	assert.ok( rows.slice( 1 ).every( row => !row.heading ) );
	return rows.map( row => row.value );
}

test("the tooltip of a next step says what it changes of the worker's own figures, and its price", () => {
	// The next transport: its name, every figure now and then, the price.
	const walker = { ...idle, speed: 34, hp: 10000, nextTransport: { ...idle.nextTransport, speed: 44, hp: 15000 } };
	assert.deepEqual( tipLines( empireTransportTooltip( walker ) ), [
		"Horse",
		"Speed 3.4 ms -> 4.4 ms",
		"HP 10,000 -> 15,000",
		"Capacity 2 -> 3 stars",
		" ",
		"Price 3,000,000 gold"
	] );
	assert.equal( empireTransportTooltip( busy ), null, "the best transport has no next step" );
	// An animal that starts the upgrades again says so in a row that stands
	// out, and its own figures stand beside the worker's upgraded ones as
	// they are: here the speed and the HP go down.
	const upgraded = {
		...idle,
		speed: 37,
		hp: 11500,
		nextTransport: { ...idle.nextTransport, speed: 44, hp: 15000, resets: true }
	};
	const warned = empireTransportTooltip( upgraded );
	assert.deepEqual( tipLines( warned ), [
		"Horse",
		"Speed 3.7 ms -> 4.4 ms",
		"HP 11,500 -> 15,000",
		"Capacity 2 -> 3 stars",
		"Upgrades start again at level 0 with a new animal.",
		" ",
		"Price 3,000,000 gold"
	] );
	assert.equal( warned[4].strong, true );
	assert.notEqual( warned[4].color, warned[1].color, "the warning has a colour of its own" );
	const lower = { ...upgraded, speed: 48, hp: 30000, nextTransport: { ...upgraded.nextTransport, maxStars: 2 } };
	assert.deepEqual( tipLines( empireTransportTooltip( lower ) ).slice( 1, 5 ), [
		"Speed 4.8 ms -> 4.4 ms",
		"HP 30,000 -> 15,000",
		"Capacity 2 -> 2 stars",
		"Upgrades start again at level 0 with a new animal."
	] );
	// An animal that keeps the upgrades has no such row.
	assert.ok( !tipLines( empireTransportTooltip( walker ) ).some( value => /start again/.test( value ) ) );
	// Speed: the figure without the track is speed / (1 + percent / 100).
	assert.deepEqual( tipLines( empireUpgradeTooltip( walker, speedTrack, RECOVERY ) ), [
		"Speed, level 1 of 5",
		"Speed bonus +0% -> +10%",
		"Speed 3.4 ms -> 3.7 ms",
		" ",
		"Price 1,000,000 gold"
	] );
	assert.deepEqual(
		tipLines(
			empireUpgradeTooltip(
				{ speed: 44, hp: 0 },
				{ ...speedTrack, level: 1, percent: 10, nextPercent: 20 },
				RECOVERY
			)
		).slice( 0, 3 ),
		[ "Speed, level 2 of 5", "Speed bonus +10% -> +20%", "Speed 4.4 ms -> 4.8 ms" ]
	);
	// Profit: the bonus is the figure itself.
	assert.deepEqual( tipLines( empireUpgradeTooltip( walker, profitTrack, RECOVERY ) ), [
		"Profit, level 3 of 5",
		"Profit bonus +20% -> +30%",
		" ",
		"Price 2,500,000 gold"
	] );
	// Armour: the HP likewise, from the worker's HP.
	const armour = { ...armourTrack, level: 1, percent: 15, nextCost: 1500000, nextPercent: 30 };
	assert.deepEqual( tipLines( empireUpgradeTooltip( { speed: 34, hp: 11500 }, armour, RECOVERY ) ), [
		"Armour, level 2 of 5",
		"HP bonus +15% -> +30%",
		"HP 11,500 -> 13,000",
		" ",
		"Price 1,500,000 gold"
	] );
	assert.equal(
		empireUpgradeTooltip( walker, armourTrack, RECOVERY ),
		null,
		"a fully upgraded track has no next step"
	);
});

test("the tooltip of the recovery's next level says the rate, the HP of a step and when it applies", () => {
	// A step gives floor( HP * rate / 1000 ), as the server works it out.
	assert.deepEqual( tipLines( empireUpgradeTooltip( { speed: 34, hp: 10000 }, recoveryTrack, RECOVERY ) ), [
		"Recovery, level 1 of 5",
		"HP recovery 1.0% -> 1.5% every 5 s",
		"100 HP -> 150 HP every 5 s",
		"Starts after 10 s without damage.",
		" ",
		"Price 800,000 gold"
	] );
	const second = { ...recoveryTrack, level: 1, percent: 15, nextCost: 1200000, nextPercent: 20 };
	assert.deepEqual(
		tipLines( empireUpgradeTooltip( { speed: 34, hp: 11999 }, second, { recoverySeconds: 3, recoveryDelay: 0 } ) ),
		[
			"Recovery, level 2 of 5",
			"HP recovery 1.5% -> 2.0% every 3 s",
			"179 HP -> 239 HP every 3 s",
			"Also recovers while it is being attacked.",
			" ",
			"Price 1,200,000 gold"
		]
	);
	// A caravan without HP has no line in HP.
	assert.deepEqual( tipLines( empireUpgradeTooltip( { speed: 34, hp: 0 }, recoveryTrack, RECOVERY ) ).slice( 1, 3 ), [
		"HP recovery 1.0% -> 1.5% every 5 s",
		"Starts after 10 s without damage."
	] );
	assert.equal(
		empireUpgradeTooltip( { speed: 34, hp: 10000 }, { ...recoveryTrack, level: 5, nextCost: 0 }, RECOVERY ),
		null
	);
});

test("the window answers the pointer over a next step with that tooltip, on the button and on its row or panel", () => {
	const lane = createEmpire(), hud = createEmpireHud();
	lane.receive( frame( opening ), 0 );
	hud.reconcile( lane.state(), 0 );
	const state = lane.state(), [first] = state.workers;
	for ( const prefix of [ "empire-improve:", "empire-tip:" ] ) {
		assert.deepEqual( hud.tooltip( prefix + "12:0", state ), empireTransportTooltip( first ), prefix );
		assert.deepEqual(
			hud.tooltip( prefix + "12:1", state ),
			empireUpgradeTooltip( first, speedTrack, state ),
			prefix
		);
		assert.deepEqual(
			hud.tooltip( prefix + "12:2", state ),
			empireUpgradeTooltip( first, profitTrack, state ),
			prefix
		);
		assert.equal( hud.tooltip( prefix + "12:3", state ), null, "fully upgraded" );
		assert.deepEqual( hud.tooltip( prefix + "12:4", state ).map( row => row.value ), [
			"Recovery, level 1 of 5",
			"HP recovery 1.0% -> 1.5% every 5 s",
			"200 HP -> 300 HP every 5 s",
			"Starts after 10 s without damage.",
			" ",
			"Price 800,000 gold"
		], prefix );
		assert.equal( hud.tooltip( prefix + "12:9", state ), null );
		assert.equal( hud.tooltip( prefix + "99:1", state ), null, "no such worker" );
		assert.equal( hud.tooltip( prefix + state.workers[1].id + ":0", state ), null, "the best transport" );
	}
	for ( const id of [ "empire-tab:send", "empire-close", "empire-roster:12", "skill:1" ] ) {
		assert.equal( hud.tooltip( id, state ), null, id );
	}
	// The plate that hires the next worker says what one more worker is.
	assert.deepEqual( hud.tooltip( "empire-hire", state ).map( row => row.value ), [
		"Hire worker 3",
		"Every worker leads one caravan at a time. One more worker is one more caravan on the road."
	] );
	// A shut window has no tooltip.
	hud.escape( state );
	assert.equal( hud.tooltip( "empire-improve:12:1", state ), null );
});
