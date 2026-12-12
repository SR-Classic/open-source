/*
===========================================================================

empire-layout-kit.ts - what every layout of the Empire window is made of

Port-only, not native (server SRO_SR_CLASSIC_EMPIRE). The Empire window's
places come from pure layouts, one per tab (empire-window-layout.ts,
empire-roster-layout.ts, empire-send-layout.ts, empire-market-layout.ts,
empire-suit-layout.ts): for a state and a way to measure text each returns the list of things to draw (EmpireItem), each
with its rectangle, and how tall they are together. empire-window.ts paints
such a list and decides nothing about places; the tests read the same list
and prove that no two texts, buttons or pictures share a pixel.

This module owns what those layouts share: the item and its kinds, the pen
a layout measures with, the kit's button measures, and the few steps every
layout is written in: a line of words, wrapped prose, a block's title over
its rule, the widest of some texts.

Nothing is estimated. Every text is measured with the font it is drawn in,
and a text that does not fit its width is wrapped and makes what holds it
taller. Lengths are in the window's own pixels; a place is relative to
whatever origin the caller lays the list at.

===========================================================================
*/
import type { EmpireTransport } from "@/engine/contracts/empire";
import type { UiRect } from "@/engine/contracts/ui";
import { textLines } from "@/engine/foundation/ui/text-lines";

// Every control of the window starts with this, so ui.ts routes by prefix.
export const EMPIRE_PREFIX = "empire-";

// The kit's button: its height, the pitch of a row of buttons, the room
// between two, and what a caption needs beside its words.
export const EMPIRE_BUTTON_HEIGHT = 24;
export const EMPIRE_BUTTON_ROW = 30;
export const EMPIRE_BUTTON_GAP = 8;
export const EMPIRE_CAPTION_PAD = 24;
// The room between two cells of a row.
export const EMPIRE_CELL_GAP = 14;
// A block's title: the rule under it and the room under the rule.
const TITLE_RULE = 2;
const TITLE_GAP = 6;

/*
================
EmpirePen

What a layout measures with: the width of a text in the font it is drawn
in, and the pitch of a line of it.
================
*/
export interface EmpirePen {
	readonly measure: ( value: string ) => number;
	readonly line: number;
}

// The colours a text or a mark may have; the painter owns their values.
export type EmpireInk = "white" | "gold" | "dim" | "good" | "warn" | "bad";

/*
================
EmpirePick

What a control is to the player: its id, its words, and whether it can be
pressed and is the chosen one.
================
*/
export interface EmpirePick {
	readonly id: string;
	readonly value: string;
	readonly disabled: boolean;
	readonly selected: boolean;
}

/*
================
EmpireItem

One thing the window draws, at its rectangle:

	text     one line of words; its box is as wide as its words
	button   the kit's button
	choice   a framed plate the player presses; its words are texts of
	         their own inside it
	picture  a transport's picture in a slot
	portrait a worker's face: his transport's picture in a slot whose
	         frame and badge are his own, told by his number, which the
	         badge names (empire-roster-layout.ts)
	item     an item of the player's inventory in a slot, by its inventory
	         slot: drawn and answered by the pointer as the game draws and
	         answers an item
	panel    a framed ground: a card, a card's head, or the inset panel
	         of the next transport
	hover    a place the pointer rests on for a tooltip: an upgrade's row,
	         the next transport's panel. Nothing is drawn for it, and the
	         buttons on it lie over it
	rule     a thin line
	pip      one level of an upgrade, bought or not
	mark     a coloured rectangle: the square before a worker's status,
	         a line of a chart, the filled part of a gauge
================
*/
export type EmpireItem =
	| { readonly kind: "text"; readonly rect: UiRect; readonly value: string; readonly ink: EmpireInk; }
	| ({ readonly kind: "button"; readonly rect: UiRect; } & EmpirePick)
	| ({ readonly kind: "choice"; readonly rect: UiRect; } & EmpirePick)
	| { readonly kind: "picture"; readonly rect: UiRect; readonly transport: EmpireTransport; }
	| {
		readonly kind: "portrait";
		readonly rect: UiRect;
		readonly transport: EmpireTransport;
		readonly number: number;
	}
	| { readonly kind: "item"; readonly rect: UiRect; readonly id: string; readonly slot: number; }
	| { readonly kind: "panel"; readonly rect: UiRect; readonly ground: "card" | "head" | "inset"; }
	| { readonly kind: "hover"; readonly rect: UiRect; readonly id: string; readonly value: string; }
	| { readonly kind: "rule"; readonly rect: UiRect; }
	| { readonly kind: "pip"; readonly rect: UiRect; readonly on: boolean; }
	| { readonly kind: "mark"; readonly rect: UiRect; readonly ink: EmpireInk; };

/*
================
EmpireBlock

A laid out piece of the window: its items and how tall they are together.
================
*/
export interface EmpireBlock {
	readonly items: readonly EmpireItem[];
	readonly height: number;
}

/*
================
widest

The widest of some texts, as a text's box is: its words and two pixels.
================
*/
export function widest( pen: EmpirePen, values: readonly string[] ): number {
	return Math.max( 0, ...values.map( value => pen.measure( value ) + 2 ) );
}

/*
================
wrap

A text broken into lines whose boxes fit a width: a box is two pixels
wider than its words (word).
================
*/
export function wrap( pen: EmpirePen, value: string, width: number ): string[] {
	return textLines( value, Math.max( 1, width - 2 ), pen.measure );
}

/*
================
word

One line of text at a place. Its box is as wide as its words and as tall
as a line, or as the row it is centred in.
================
*/
export function word(
	pen: EmpirePen,
	value: string,
	x: number,
	y: number,
	ink: EmpireInk,
	height = pen.line
): EmpireItem {
	return { kind: "text", rect: [ x, y, pen.measure( value ) + 2, height ], value, ink };
}

/*
================
prose

A text wrapped into a width, one line under the other. Returns where the
next line would stand.
================
*/
export function prose(
	pen: EmpirePen,
	items: EmpireItem[],
	value: string,
	at: readonly [number, number, number],
	ink: EmpireInk
): number {
	let y = at[1];
	for ( const text of wrap( pen, value, at[2] ) ) {
		items.push( word( pen, text, at[0], y, ink ) );
		y += pen.line;
	}
	return y;
}

/*
================
title

A block's title over a rule as wide as the block. Returns where the
block's body starts.
================
*/
export function title(
	pen: EmpirePen,
	items: EmpireItem[],
	value: string,
	at: readonly [number, number, number]
): number {
	const under = prose( pen, items, value, at, "gold" );
	items.push( { kind: "rule", rect: [ at[0], under + TITLE_RULE - 1, at[2], 1 ] } );
	return under + TITLE_RULE + TITLE_GAP;
}
