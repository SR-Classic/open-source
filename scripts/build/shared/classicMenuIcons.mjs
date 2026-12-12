/*
===========================================================================

classicMenuIcons.mjs - the pictures the shard's own menu names

Port-only, not native. The shard's in-game menu (server SRO_SR_CLASSIC_MENU,
game/classicmenu) names a picture per entry in classicmenudata.txt, a table
the operator writes. No resinfo file and no client code names those
pictures, so the interface build would never publish them. This module
reads the table's picture column, as cifResources reads the item tables
for their icons, and adds the menu button's own picture. The table is the
operator's: a build without it publishes nothing here.

Only the picture paths leave this module. The table itself is server data
and is never published.

===========================================================================
*/

// The table in the text data directory, and its cells (classicmenu.go).
export const CLASSIC_MENU_TABLE = "classicmenudata.txt";
const SERVICE_CELL = 0;
const ICON_CELL = 4;

// The lobby's mode table names a picture per game mode (battleground.go).
export const BATTLEGROUND_MODE_TABLE = "battlegroundmodedata.txt";
const MODE_ICON_CELL = 5;

// The picture of the menu's button at the screen edge. The client draws a
// plain button until the operator puts this file into the game data. It
// sits outside icon/ on purpose: the client stands the game's default icon
// in for a missing picture under icon/, and a missing button picture must
// show the plain button instead.
export const CLASSIC_MENU_BUTTON_ICON = "interface/srclassicmenu/button.ddj";

// A picture path as the server accepts it: lower-case names, forward
// slashes, one extension, never a step up or a drive.
const ICON_PATH = /^[a-z0-9_]+(\/[a-z0-9_]+)*\.ddj$/;

/*
================
collectClassicMenuIconReferences

The pictures of every menu entry in service, of every lobby mode in
service (modeSource, the lobby's mode table; empty without one) and the
button's. A cell that is not a picture path the build converts (the server
refuses the same cell at start) is an error, so a typo is found when the
data is built.
================
*/
export function collectClassicMenuIconReferences( source, modeSource = "" ) {
	const references = new Set( [ CLASSIC_MENU_BUTTON_ICON ] );
	for ( const icon of serviceCells( source, ICON_CELL, CLASSIC_MENU_TABLE ) ) references.add( icon );
	for ( const icon of serviceCells( modeSource, MODE_ICON_CELL, BATTLEGROUND_MODE_TABLE ) ) references.add( icon );
	return [ ...references ].sort();
}

/*
================
serviceCells

The picture cell of every row in service of one table.
================
*/
function serviceCells( source, cell, table ) {
	const icons = [];
	for ( const line of source.split( /\r?\n/ ) ) {
		const cells = line.split( "\t" );
		if ( (cells[SERVICE_CELL] ?? "").replace( /^\uFEFF/, "" ).trim() !== "1" ) continue;
		const icon = (cells[cell] ?? "").trim();
		if ( !ICON_PATH.test( icon ) ) {
			throw new Error( `${table}: "${icon}" is not a picture path like icon/etc/name.ddj` );
		}
		icons.push( icon );
	}
	return icons;
}
