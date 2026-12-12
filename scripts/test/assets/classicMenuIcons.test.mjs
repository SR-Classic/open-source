/*
===========================================================================

classicMenuIcons.test.mjs - the pictures the shard's own menu names

===========================================================================
*/
import { test } from "node:test";
import assert from "node:assert/strict";
import { CLASSIC_MENU_BUTTON_ICON, collectClassicMenuIconReferences } from "../../build/shared/classicMenuIcons.mjs";

const row = ( service, icon ) => [ service, "1", "10", "Winter Event", icon, "PAGE", "1", "ALWAYS" ].join( "\t" );

test("entries in service name their pictures; the button's picture is always asked for", () => {
	const table = [
		"// service\tentry\torder\ttitle\ticon\tkind\tcontent\tcondition",
		row( "1", "icon/srclassicmenu/winter.ddj" ),
		row( "0", "icon/srclassicmenu/off.ddj" ),
		row( "1", "icon/etc/eventguide_1.ddj" ),
		row( "1", "icon/srclassicmenu/winter.ddj" ),
		""
	].join( "\r\n" );
	assert.deepEqual( collectClassicMenuIconReferences( table ), [
		"icon/etc/eventguide_1.ddj",
		"icon/srclassicmenu/winter.ddj",
		CLASSIC_MENU_BUTTON_ICON
	] );
	assert.deepEqual( collectClassicMenuIconReferences( "" ), [ CLASSIC_MENU_BUTTON_ICON ] );
});

test("a cell that is not a picture path fails the build", () => {
	for ( const icon of [ "", "icon/../secret.ddj", "icon\\etc\\a.ddj", "Icon/A.ddj", "icon/etc/a.png" ] ) {
		assert.throws( () => collectClassicMenuIconReferences( row( "1", icon ) ), /picture path/ );
	}
});

test("the lobby's game modes name their pictures too", () => {
	const mode = ( service, icon ) =>
		[ service, "10", "1", "20", "Capture the Flag", icon, "CTF", "4", "16", "300", "600", "20" ].join( "\t" );
	const modes = [ mode( "1", "icon/srclassicmenu/ctf.ddj" ), mode( "0", "icon/srclassicmenu/off.ddj" ) ].join(
		"\r\n"
	);
	assert.deepEqual( collectClassicMenuIconReferences( row( "1", "icon/srclassicmenu/winter.ddj" ), modes ), [
		"icon/srclassicmenu/ctf.ddj",
		"icon/srclassicmenu/winter.ddj",
		CLASSIC_MENU_BUTTON_ICON
	] );
	assert.throws( () => collectClassicMenuIconReferences( "", mode( "1", "icon/../x.ddj" ) ), /battlegroundmodedata/ );
});
