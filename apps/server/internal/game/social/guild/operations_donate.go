package guild

import (
	"fmt"

	"opensro.online/server/internal/game/enterworld"
	"opensro.online/server/internal/game/item/wire"
)

// GpDonateOutcome is one handled 0x740F request. AckPayload is the
// 0xB40F {u8 1}{u32 amount} answer for the DONATING ACTOR ONLY (the
// second-host guide line); GuildGpPushPayload is the 0x3B29 subOp-5
// &0x08 guild-GP delta and DonorGpPushPayload the subOp-6 &0x08
// donated-GP delta, both for every ONLINE member named in MemberNames -
// the FULL member list INCLUDING the actor (both deltas are silent data
// writes on the client and the ack carries no state, so excluding the
// donor would leave their own pane stale - the notice-edit inclusion
// rationale, DECISION). EVERY refusal stays fully wire-silent -
// deliberately no ErrorPayload slot: the client's 0xB40F result-2 arm
// exists (client CNetProcess_OnResponse0xB40F -> cat 0x10), but
// no donate trigger->code pair is pinned in the v1.150 dump or the
// v1.188 server dump (the recon chased the GP_Donation schema
// column only), so
// emitting a code would invent the pairing (errors.go posture; the
// insufficient-SP guard is client-LOCAL - the edit seeds against
// CICPlayer+0x838 and UIIT_MSG_GUILD_ERROR_GP_SUBSCRIPION_SP has no
// pinned wire carrier).
//
// DonorSkillPointsPayload is the 0x30B3 type-2 body for the DONATING ACTOR
// ONLY: the skill points the donation left, stored silently. The 0xB40F
// handler of the v1.150 client (0x00766B00 to 0x00766B57) reads the amount
// and prints the guide line; it writes nothing to the character's skill
// points, and the two 0x3B29 deltas carry guild points alone.
// The points update is the one frame that writes that field, so without it
// the donor's skill point number, and the donate box that reads it, stay at
// the old value until the next character data (a teleport).
type GpDonateOutcome struct {
	AckPayload              []byte
	DonorSkillPointsPayload []byte
	GuildGpPushPayload      []byte
	DonorGpPushPayload      []byte
	MemberNames             []string
	Refusal                 string
}

func refusedGpDonate(reason string) GpDonateOutcome {
	return GpDonateOutcome{Refusal: reason}
}

// HandleGpDonate applies one decoded 0x740F request through the ATOMIC
// DonateGuildPoints store door (SP debit + guild-GP credit + member
// DonatedGP credit, ONE commit - two sequential doors would tear SP-vs-
// GP state on a crash between commits). The arm is IN-GUILD ONLY: the
// client's donate button gates solely on CCharacterDependentData_IsInGuild (@0x005e4db8) with
// NO permission-mask bit and NO grade gate, so any member may donate.
// Validation order mirrors the v1.188 job posture (identity -> state ->
// resource last; EVIDENCE(v1.188, logic) - the 0x4c0c gold-deficit
// family checks resources after resolving both parties): the amount
// floor (>= 1), the SP sufficiency and the u32 wrap guards all
// re-validate INSIDE the door under the store lock.
func HandleGpDonate(deps Dependencies, divisionID string, actor *enterworld.Character, payload []byte) GpDonateOutcome {
	if actor == nil {
		return refusedGpDonate("characterNotFound")
	}
	actor = characterSnapshot(deps, divisionID, actor)
	if actor == nil {
		return refusedGpDonate("characterNotFound")
	}
	if actor.DeletePending {
		return refusedGpDonate("deletePending")
	}
	if deps.GuildAuthority() == nil {
		return refusedGpDonate("no guild store wired")
	}
	request, err := DecodeGpDonateRequest(payload)
	if err != nil {
		return refusedGpDonate(err.Error())
	}
	donation, refusal := deps.GuildAuthority().DonateGuildPoints(
		divisionID,
		actor.ID,
		request.Amount,
	)
	if refusal.Refused() {
		return refusedGpDonate(fmt.Sprintf(
			"the donation door refused amount %d (%s; re-validated under the store lock)",
			request.Amount,
			guildRefusalReason(refusal),
		))
	}

	names := make([]string, 0, len(donation.Snapshot.Members))
	for _, member := range donation.Snapshot.Members {
		names = append(names, member.Name)
	}
	return GpDonateOutcome{
		AckPayload: EncodeGpDonateAckB40F(request.Amount),
		// Silent: the ack's guide line already tells the donor what was spent.
		DonorSkillPointsPayload: wire.EncodePointsSkillUpdate(uint32(donation.RemainingSkillPoints), false),
		GuildGpPushPayload:      EncodeGuildGp3B29(donation.Snapshot.Guild.GP),
		DonorGpPushPayload:      EncodeMemberDonatedGp3B29(donation.Donor.JID, donation.Donor.DonatedGP),
		MemberNames:             names,
	}
}
