/*
===========================================================================

panels.ts - every window the HUD opens as its current panel

The one list of panel names (uiPanels). setPanel and the HUD's current
panel are typed against it, so a window name that is not registered fails
the type check, and the panel sweep test (ui-panel-sweep.test.mjs) opens every entry through
the production HUD to prove each window publishes unique control ids.

panelCloseId names each panel window's close control after the window.
A shared default ("close") was unique only while one window showed; five
crashes (BUG-064, #499, #627, the shop beside its transport) came from two.

===========================================================================
*/

/*
================
uiPanels
================
*/
export function uiPanels() {
	return [
		"Academy",
		"Academy honor",
		"Academy Matching",
		"Actions",
		"Alchemy",
		"Auto Potion",
		"Blocking",
		"COS inventory",
		"Character",
		"Chat",
		"Experimental",
		"Fortress war application",
		"Fortress war schedule",
		"Fortress tax",
		"Fortress map",
		"Fortress production",
		"Game Guide",
		"Guild",
		"Guild tools",
		"Inventory",
		"Job ranking",
		"Magic Pang",
		"Magic option",
		"Map",
		"Option",
		"Party",
		"Party Matching",
		"Quests",
		"Shop",
		"Skills",
		"Skin change",
		"Stall network",
		"Storage",
		"System"
	] as const;
}

export type UiPanel = ReturnType<typeof uiPanels>[number];

/*
================
isUiPanel

Admit a window name that arrives as text (an open-window control id).
================
*/
export function isUiPanel( name: string ): name is UiPanel {
	return (uiPanels() as readonly string[]).includes( name );
}

// The panel's close control: "close-window:" + its name, beside the
// select-window / open-window / toggle-window ids that name panels.
const CLOSE_WINDOW_PREFIX = "close-window:";

export type PanelCloseId = `${typeof CLOSE_WINDOW_PREFIX}${UiPanel}`;

/*
================
panelCloseId
================
*/
export function panelCloseId( panel: UiPanel ): PanelCloseId {
	return `${CLOSE_WINDOW_PREFIX}${panel}`;
}

/*
================
closedPanel

The panel a close control id names, or undefined for any other control.
================
*/
/*
================
panelAfterPlayerClose

The panel that stands after the player closes the drawn one. Natively
nothing: the shared close (CGInterface_CloseWindowByClass, 53D480) ends an
NPC talk as a whole, the shop and the inventory beside it together.
Port-only, not native (server SRO_SR_CLASSIC_SHOP_CLOSE_KEEPS_INVENTORY,
told at world entry as "shopCloseKeepsInventory"): on such a shard, closing
the NPC shop by Escape or by the shop window's own close control leaves the
inventory, so a second Escape closes that. The inventory's own close
control (byCompanion) still closes both, and so does a shop that sells
into a transport (its companion is the transport's bag, not the
inventory).
================
*/
export function panelAfterPlayerClose(
	panel: string,
	byCompanion: boolean,
	game:
		| {
			readonly shopCloseKeepsInventory?: boolean;
			readonly shop?: { readonly cosGid?: number; } | null;
		}
		| null
		| undefined
): UiPanel | "" {
	if ( panel !== "Shop" || byCompanion || game?.shopCloseKeepsInventory !== true || game.shop?.cosGid ) return "";
	return "Inventory";
}

export function closedPanel( id: string ): UiPanel | undefined {
	if ( !id.startsWith( CLOSE_WINDOW_PREFIX ) ) return undefined;
	const name = id.slice( CLOSE_WINDOW_PREFIX.length );
	return isUiPanel( name ) ? name : undefined;
}
