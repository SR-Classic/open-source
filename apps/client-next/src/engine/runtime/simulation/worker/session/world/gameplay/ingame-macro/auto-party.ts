/*
===========================================================================

auto-party.ts - Auto Party: the Ingame Macro's care for the player's party

Port-only, not native (server SRO_SR_CLASSIC_INGAME_MACRO). While the
player has it on, this owner looks at his party every few seconds and
gives at most one of the game's ordinary party commands, the ones a hand
gives through the party windows. The server is asked nothing else and
judges each command as it judges a click. It works whether a macro runs
or not, in a town as in the field.

One look decides in this order:

	the player named a leader and stands in another one's party: he leaves;
	the player is a member of another one's party and his own entry
	still stands in party matching (he put it up while he was alone): it
	is taken down, since only a party's leader keeps an entry;
	an invitation waits and its sender is accepted: yes;
	a request to join through party matching waits and is accepted: yes;
	as the leader or without a party: a player of the list stands near
	and is no member: he is invited, with the party the player set;
	as the leader or without a party: no entry stands in party matching:
	the player's entry is put up.

It never refuses: an invitation or a request it does not accept stays the
player's question. A character with a leader named is a member: it invites
nobody and puts up no entry, so two such characters do not form parties
of their own while the leader is away.

The same player is invited again after a wait only, by the macro and by
the player's own hand alike, and the wait grows while he does not come
(he may sit in another party). A hand's invitation inside the wait is not
sent; its owner tells the player how long is left.

===========================================================================
*/
import type { IngameMacroAutoParty } from "@/engine/contracts/ingame-macro";
import {
	defaultIngameMacroAutoParty,
	INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MAX_MS as INVITE_WAIT_MAX_MS,
	INGAME_MACRO_AUTO_PARTY_INVITE_WAIT_MS as INVITE_WAIT_MS,
	INGAME_MACRO_AUTO_PARTY_LISTING_WAIT_MS as LISTING_WAIT_MS,
	INGAME_MACRO_AUTO_PARTY_LOOK_MS as LOOK_MS,
	ingameMacroAutoPartyListed,
	ingameMacroAutoPartyOptions,
	ingameMacroAutoPartySameName
} from "@/engine/foundation/gameplay/ingame-macro-auto-party";
import { partyDefaultPurpose, partyPurposeAllowed } from "@/engine/foundation/gameplay/party-matching";

// A partyless character puts up an entry from this level on (the party
// matching window's own register guard, 6356A0).
const LISTING_MIN_LEVEL = 5;
const MS_PER_SECOND = 1000;

/*
================
IngameMacroAutoPartyView

What one look sees. name, level and job are the player's own (job as
partyActiveJob names it). inParty, leading, leaderName, members (the
names of the others), options and full describe his party. near: the
names of the players standing close enough to be invited. inviter: the
sender of the party invitation that waits for an answer (null none, ""
a sender the client does not see). request: the request to join through
party matching that waits, with its two numbers. listed: the player's
entry stands in party matching; listingBusy: a word about it is on its
way. levelCap: the highest level an entry may name.
================
*/
export interface IngameMacroAutoPartyView {
	readonly now: number;
	readonly name: string;
	readonly level: number;
	readonly job: number;
	readonly inParty: boolean;
	readonly leading: boolean;
	readonly leaderName: string;
	readonly members: readonly string[];
	readonly options: number;
	readonly full: boolean;
	readonly near: readonly string[];
	readonly inviter: string | null;
	readonly request: { readonly name: string; readonly a: number; readonly b: number; } | null;
	readonly listed: boolean;
	readonly listingBusy: boolean;
	readonly levelCap: number;
}

/*
================
IngameMacroAutoPartyOrder

The party command a look gives, as the game's own windows give it.
================
*/
export type IngameMacroAutoPartyOrder =
	| { readonly kind: "party-leave"; }
	| { readonly kind: "party-match-delete"; }
	| { readonly kind: "social-consent"; readonly accept: true; }
	| { readonly kind: "party-match-answer"; readonly a: number; readonly b: number; readonly answer: 1; }
	| { readonly kind: "party-invite-named"; readonly name: string; readonly options: number; }
	| {
		readonly kind: "party-match-register";
		readonly registration: {
			readonly party: number;
			readonly type: number;
			readonly purpose: number;
			readonly min: number;
			readonly max: number;
			readonly title: string;
		};
	};

/*
================
createIngameMacroAutoParty
================
*/
export function createIngameMacroAutoParty() {
	let settings: IngameMacroAutoParty = defaultIngameMacroAutoParty();
	// next: when the next look is due. listedAt: when an entry was last put up.
	let next = 0, listedAt = 0;
	// The players invited, by their name in small letters: when the last
	// invitation left and how long the next one waits.
	const invited = new Map<string, { at: number; wait: number; }>();

	/*
	================
	waitLeft

	How long (ms) the next invitation of this player still waits; 0 none.
	================
	*/
	function waitLeft( name: string, now: number ): number {
		const last = invited.get( name.toLowerCase() );
		return last ? Math.max( 0, last.at + last.wait - now ) : 0;
	}

	/*
	================
	accepted

	Whether a yes goes to this player under a rule.
	================
	*/
	function accepted( rule: IngameMacroAutoParty["accept"], name: string ): boolean {
		return rule === "all" || rule === "list" && ingameMacroAutoPartyListed( settings.names, name );
	}

	return {
		/*
		================
		set

		The player's settings, already checked. Turning it off forgets whom
		it invited.
		================
		*/
		set( value: IngameMacroAutoParty ) {
			settings = value;
			if ( !value.on ) {
				invited.clear();
				listedAt = 0;
			}
		},
		/*
		================
		clear

		The world was left: nothing is kept; the window hands the settings
		over again when the next one is entered.
		================
		*/
		clear() {
			settings = defaultIngameMacroAutoParty();
			invited.clear();
			next = 0;
			listedAt = 0;
		},
		on: () => settings.on,
		/*
		================
		due

		Whether it wants to look at the party now.
		================
		*/
		due( now: number ): boolean {
			return settings.on && now >= next;
		},
		/*
		================
		inviteWait

		How many whole seconds a hand's invitation of this player still has
		to wait; 0 when it may leave. Off, nothing waits.
		================
		*/
		inviteWait( name: string, now: number ): number {
			return settings.on ? Math.ceil( waitLeft( name, now ) / MS_PER_SECOND ) : 0;
		},
		/*
		================
		invitedNow

		An invitation of this player left, by the macro or by a hand. One
		that follows the last without the player having come waits longer.
		================
		*/
		invitedNow( name: string, now: number ) {
			if ( !settings.on ) return;
			const key = name.toLowerCase(), last = invited.get( key );
			// An invitation long after the last one starts with the short wait again.
			const follows = !!last && now - last.at <= 2 * INVITE_WAIT_MAX_MS;
			invited.set( key, {
				at: now,
				wait: follows ? Math.min( INVITE_WAIT_MAX_MS, last.wait * 2 ) : INVITE_WAIT_MS
			} );
		},
		/*
		================
		think

		One look: the command it gives now, or null.
		================
		*/
		think( view: IngameMacroAutoPartyView ): IngameMacroAutoPartyOrder | null {
			const now = view.now;
			next = now + LOOK_MS;
			if ( !settings.on ) return null;
			// A player who came is invited afresh the next time he is gone.
			for ( const name of view.members ) invited.delete( name.toLowerCase() );
			const wanted = settings.leader, member = !!wanted && !ingameMacroAutoPartySameName( wanted, view.name );
			if (
				member && view.inParty && !!view.leaderName && !ingameMacroAutoPartySameName( wanted, view.leaderName )
			) return { kind: "party-leave" };
			// The game's own form lets only a leader register; an entry put up
			// alone must not outlive the moment its owner joins someone else.
			if ( view.listed && !view.listingBusy && view.inParty && !view.leading ) {
				return { kind: "party-match-delete" };
			}
			if ( view.inviter !== null && !view.inParty && accepted( settings.accept, view.inviter ) ) {
				return { kind: "social-consent", accept: true };
			}
			if ( view.request && accepted( settings.requests, view.request.name ) ) {
				return { kind: "party-match-answer", a: view.request.a, b: view.request.b, answer: 1 };
			}
			// From here on the leader's work: a member with a leader named does none of it.
			if ( member || view.inParty && !view.leading || view.full ) return null;
			if ( settings.invite ) {
				const guest = view.near.find( name =>
					ingameMacroAutoPartyListed( settings.names, name ) &&
					!ingameMacroAutoPartySameName( name, view.name ) &&
					!ingameMacroAutoPartyListed( view.members, name ) && waitLeft( name, now ) === 0
				);
				if ( guest ) {
					// A standing party keeps its own kind; the settings form a new one.
					return {
						kind: "party-invite-named",
						name: guest,
						options: ingameMacroAutoPartyOptions( settings )
					};
				}
			}
			if (
				settings.listing && !view.listed && !view.listingBusy && settings.title.length > 0 &&
				(view.inParty || view.level >= LISTING_MIN_LEVEL) && (!listedAt || now - listedAt >= LISTING_WAIT_MS)
			) {
				listedAt = now;
				// The entry form offers a job's own purpose only; the levels end at the shard's cap.
				const purpose = partyPurposeAllowed( view.job, settings.purpose ) ?
					settings.purpose :
					partyDefaultPurpose( view.job );
				const max = Math.min( settings.max, view.levelCap );
				return {
					kind: "party-match-register",
					registration: {
						party: 0,
						type: view.inParty ? view.options : ingameMacroAutoPartyOptions( settings ),
						purpose,
						min: Math.min( settings.min, max ),
						max,
						title: settings.title
					}
				};
			}
			return null;
		}
	};
}
