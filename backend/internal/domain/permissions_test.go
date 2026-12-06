package domain

import (
	"testing"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
)

// testActor builds an actor with the fields that matter for a case.
func testActor(kind Kind, globalRole UserRole, partyRole PartyRole) Actor {
	actor := Actor{Kind: kind, GlobalRole: globalRole, PartyRole: partyRole}
	if kind == KindMember {
		actor.UserID = 7
	}
	if kind == KindGuest {
		actor.GuestID = 11
	}
	return actor
}

// openParty is the party view used by most cases: proposals and vetos allowed,
// still in the proposal stage.
func openParty() PartyView {
	return PartyView{
		Status:       StatusOpen,
		MaxProposals: 3,
		MaxVetos:     1,
	}
}

// TestAuthorizeMatrix walks every action against every kind of principal and
// checks both the decision and the error code returned on refusal.
func TestAuthorizeMatrix(t *testing.T) {
	anonymous := testActor(KindAnonymous, "", PartyRoleNone)
	member := testActor(KindMember, UserRoleMember, PartyRoleNone)
	memberParticipant := testActor(KindMember, UserRoleMember, PartyRoleMember)
	owner := testActor(KindMember, UserRoleMember, PartyRoleOwner)
	guest := testActor(KindGuest, "", PartyRoleGuest)
	admin := testActor(KindMember, UserRoleAdmin, PartyRoleNone)
	adminOwner := testActor(KindMember, UserRoleAdmin, PartyRoleOwner)

	voting := func(view PartyView) PartyView {
		view.Status = StatusVoting
		return view
	}
	vetoing := func(view PartyView) PartyView {
		view.Status = StatusVetoing
		return view
	}

	tests := []struct {
		name        string
		actor       Actor
		action      Action
		ctx         Context
		wantAllowed bool
		wantCode    string
	}{
		// Anonymous callers are refused everywhere except joining, which is
		// admitted by the invite token the service layer verifies.
		{name: "anonymous creates a party", actor: anonymous, action: ActionCreateParty, ctx: Context{}, wantAllowed: false, wantCode: "authentication_required"},
		{name: "anonymous views a party", actor: anonymous, action: ActionViewParty, ctx: Context{}, wantAllowed: false, wantCode: "authentication_required"},
		{name: "anonymous proposes", actor: anonymous, action: ActionPropose, ctx: Context{Party: openParty()}, wantAllowed: false, wantCode: "authentication_required"},

		// Party creation needs a member account.
		{name: "member creates a party", actor: member, action: ActionCreateParty, ctx: Context{}, wantAllowed: true},
		{name: "admin creates a party", actor: admin, action: ActionCreateParty, ctx: Context{}, wantAllowed: true},
		{name: "guest creates a party", actor: guest, action: ActionCreateParty, ctx: Context{}, wantAllowed: false, wantCode: "members_only"},

		// Reading needs participation or the admin tier.
		{name: "member participant views", actor: memberParticipant, action: ActionViewParty, ctx: Context{}, wantAllowed: true},
		{name: "guest views", actor: guest, action: ActionViewParty, ctx: Context{}, wantAllowed: true},
		{name: "owner views", actor: owner, action: ActionViewParty, ctx: Context{}, wantAllowed: true},
		{name: "admin views a party they joined", actor: admin, action: ActionViewParty, ctx: Context{}, wantAllowed: true},
		{name: "non participant member views", actor: member, action: ActionViewParty, ctx: Context{}, wantAllowed: false, wantCode: "not_a_participant"},
		{name: "non participant member views results", actor: member, action: ActionViewResults, ctx: Context{}, wantAllowed: false, wantCode: "not_a_participant"},
		{name: "participant views results", actor: memberParticipant, action: ActionViewResults, ctx: Context{}, wantAllowed: true},

		// Managing the party needs the owner or the admin tier.
		{name: "owner updates the party", actor: owner, action: ActionUpdateParty, ctx: Context{}, wantAllowed: true},
		{name: "admin updates a party", actor: admin, action: ActionUpdateParty, ctx: Context{}, wantAllowed: true},
		{name: "admin owner updates", actor: adminOwner, action: ActionUpdateParty, ctx: Context{}, wantAllowed: true},
		{name: "member participant updates", actor: memberParticipant, action: ActionUpdateParty, ctx: Context{}, wantAllowed: false, wantCode: "owner_required"},
		{name: "guest updates", actor: guest, action: ActionUpdateParty, ctx: Context{}, wantAllowed: false, wantCode: "owner_required"},
		{name: "owner closes the party", actor: owner, action: ActionCloseParty, ctx: Context{}, wantAllowed: true},
		{name: "member closes the party", actor: memberParticipant, action: ActionCloseParty, ctx: Context{}, wantAllowed: false, wantCode: "owner_required"},
		{name: "owner rotates the invite", actor: owner, action: ActionRotateInvite, ctx: Context{}, wantAllowed: true},
		{name: "member rotates the invite", actor: memberParticipant, action: ActionRotateInvite, ctx: Context{}, wantAllowed: false, wantCode: "owner_required"},
		{name: "owner toggles the invite", actor: owner, action: ActionToggleInvite, ctx: Context{}, wantAllowed: true},
		{name: "guest toggles the invite", actor: guest, action: ActionToggleInvite, ctx: Context{}, wantAllowed: false, wantCode: "owner_required"},

		// Joining is decided by the invite token, so any caller passes here,
		// including one with no account yet.
		{name: "anonymous joins", actor: anonymous, action: ActionJoinParty, ctx: Context{}, wantAllowed: true},
		{name: "member joins", actor: member, action: ActionJoinParty, ctx: Context{}, wantAllowed: true},
		{name: "guest joins", actor: guest, action: ActionJoinParty, ctx: Context{}, wantAllowed: true},

		// Proposals follow the stage and the quota.
		{name: "member proposes while open", actor: memberParticipant, action: ActionPropose, ctx: Context{Party: openParty()}, wantAllowed: true},
		{name: "guest proposes while open", actor: guest, action: ActionPropose, ctx: Context{Party: openParty()}, wantAllowed: true},
		{name: "non participant proposes", actor: member, action: ActionPropose, ctx: Context{Party: openParty()}, wantAllowed: false, wantCode: "not_a_participant"},
		{name: "propose while vetoing", actor: memberParticipant, action: ActionPropose, ctx: Context{Party: vetoing(openParty())}, wantAllowed: false, wantCode: "party_not_open"},
		{name: "propose while voting", actor: memberParticipant, action: ActionPropose, ctx: Context{Party: voting(openParty())}, wantAllowed: false, wantCode: "party_not_open"},
		{name: "propose at the quota", actor: memberParticipant, action: ActionPropose, ctx: Context{Party: openParty(), Quota: QuotaUsage{Proposals: 3}}, wantAllowed: false, wantCode: "proposal_quota_reached"},
		{name: "propose below the quota", actor: memberParticipant, action: ActionPropose, ctx: Context{Party: openParty(), Quota: QuotaUsage{Proposals: 2}}, wantAllowed: true},
		{name: "admin who is not a participant proposes", actor: admin, action: ActionPropose, ctx: Context{Party: openParty()}, wantAllowed: false, wantCode: "not_a_participant"},

		// Withdrawal needs authorship or management rights.
		{name: "author withdraws", actor: memberParticipant, action: ActionWithdrawProposal, ctx: Context{Party: openParty(), ProposalAuthor: true}, wantAllowed: true},
		{name: "owner withdraws someone else's", actor: owner, action: ActionWithdrawProposal, ctx: Context{Party: openParty()}, wantAllowed: true},
		{name: "admin withdraws someone else's", actor: admin, action: ActionWithdrawProposal, ctx: Context{Party: openParty()}, wantAllowed: true},
		{name: "stranger withdraws", actor: guest, action: ActionWithdrawProposal, ctx: Context{Party: openParty()}, wantAllowed: false, wantCode: "not_your_proposal"},
		{name: "withdraw while vetoing", actor: memberParticipant, action: ActionWithdrawProposal, ctx: Context{Party: vetoing(openParty()), ProposalAuthor: true}, wantAllowed: false, wantCode: "party_not_open"},

		// Vetoes follow the veto stage and the quota.
		{name: "member vetoes", actor: memberParticipant, action: ActionCastVeto, ctx: Context{Party: vetoing(openParty())}, wantAllowed: true},
		{name: "guest vetoes", actor: guest, action: ActionCastVeto, ctx: Context{Party: vetoing(openParty())}, wantAllowed: true},
		{name: "veto while open", actor: memberParticipant, action: ActionCastVeto, ctx: Context{Party: openParty()}, wantAllowed: false, wantCode: "party_not_vetoing"},
		{name: "veto while voting", actor: memberParticipant, action: ActionCastVeto, ctx: Context{Party: voting(openParty())}, wantAllowed: false, wantCode: "party_not_vetoing"},
		{name: "veto at the quota", actor: memberParticipant, action: ActionCastVeto, ctx: Context{Party: vetoing(openParty()), Quota: QuotaUsage{Vetos: 1}}, wantAllowed: false, wantCode: "veto_quota_reached"},
		{name: "veto with a zero quota", actor: guest, action: ActionCastVeto, ctx: Context{Party: PartyView{Status: StatusVetoing, MaxVetos: 0}}, wantAllowed: false, wantCode: "veto_quota_reached"},

		// Votes follow the voting stage.
		{name: "member votes", actor: memberParticipant, action: ActionCastVote, ctx: Context{Party: voting(openParty())}, wantAllowed: true},
		{name: "guest votes", actor: guest, action: ActionCastVote, ctx: Context{Party: voting(openParty())}, wantAllowed: true},
		{name: "vote while open", actor: memberParticipant, action: ActionCastVote, ctx: Context{Party: openParty()}, wantAllowed: false, wantCode: "party_not_voting"},
		{name: "vote while closed", actor: memberParticipant, action: ActionCastVote, ctx: Context{Party: PartyView{Status: StatusClosed}}, wantAllowed: false, wantCode: "party_not_voting"},
		{name: "non participant votes", actor: member, action: ActionCastVote, ctx: Context{Party: voting(openParty())}, wantAllowed: false, wantCode: "not_a_participant"},

		// Oversight of every party needs the admin tier, even from an owner.
		{name: "admin oversees parties", actor: admin, action: ActionOverseeParties, ctx: Context{}, wantAllowed: true},
		{name: "owner oversees parties", actor: owner, action: ActionOverseeParties, ctx: Context{}, wantAllowed: false, wantCode: "admin_required"},
		{name: "participant oversees parties", actor: memberParticipant, action: ActionOverseeParties, ctx: Context{}, wantAllowed: false, wantCode: "admin_required"},
		{name: "guest oversees parties", actor: guest, action: ActionOverseeParties, ctx: Context{}, wantAllowed: false, wantCode: "admin_required"},

		// User management needs the admin tier.
		{name: "admin manages users", actor: admin, action: ActionManageUsers, ctx: Context{}, wantAllowed: true},
		{name: "owner manages users", actor: owner, action: ActionManageUsers, ctx: Context{}, wantAllowed: false, wantCode: "admin_required"},
		{name: "guest manages users", actor: guest, action: ActionManageUsers, ctx: Context{}, wantAllowed: false, wantCode: "admin_required"},

		// Session revocation needs the admin tier or session ownership.
		{name: "admin revokes any session", actor: admin, action: ActionRevokeSession, ctx: Context{}, wantAllowed: true},
		{name: "member revokes own session", actor: member, action: ActionRevokeSession, ctx: Context{TargetIsSelf: true}, wantAllowed: true},
		{name: "member revokes another session", actor: member, action: ActionRevokeSession, ctx: Context{}, wantAllowed: false, wantCode: "admin_required"},
		{name: "guest revokes own session", actor: guest, action: ActionRevokeSession, ctx: Context{TargetIsSelf: true}, wantAllowed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Authorize(tt.actor, tt.action, tt.ctx)

			if tt.wantAllowed {
				if err != nil {
					t.Fatalf("Authorize refused the action: %v", err)
				}
				return
			}

			if err == nil {
				t.Fatal("Authorize allowed the action, want a refusal")
			}
			if err.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", err.Code, tt.wantCode)
			}
		})
	}
}

// TestAuthorizeQuotaDetails checks that a quota refusal carries the limit and
// the usage, which the client needs to render the message.
func TestAuthorizeQuotaDetails(t *testing.T) {
	actor := testActor(KindMember, UserRoleMember, PartyRoleMember)
	ctx := Context{Party: openParty(), Quota: QuotaUsage{Proposals: 3}}

	err := Authorize(actor, ActionPropose, ctx)
	if err == nil {
		t.Fatal("Authorize allowed the action, want a refusal")
	}

	details, ok := err.Details.(map[string]int)
	if !ok {
		t.Fatalf("details have type %T, want map[string]int", err.Details)
	}
	if details["limit"] != 3 || details["used"] != 3 {
		t.Errorf("details = %v, want limit 3 and used 3", details)
	}
}

// TestAuthorizeUnknownAction checks that an action the policy does not know is
// reported as a server error rather than silently allowed.
func TestAuthorizeUnknownAction(t *testing.T) {
	actor := testActor(KindMember, UserRoleMember, PartyRoleOwner)

	err := Authorize(actor, Action(99), Context{})
	if err == nil {
		t.Fatal("Authorize allowed an unknown action")
	}
	if err.Kind != apierr.KindInternal {
		t.Errorf("kind = %v, want internal", err.Kind)
	}
}

// TestActorHelpers checks the predicates the rest of the code relies on.
func TestActorHelpers(t *testing.T) {
	anonymous := testActor(KindAnonymous, "", PartyRoleNone)
	if !anonymous.IsAnonymous() || anonymous.IsAuthenticated() || anonymous.IsAdmin() || anonymous.IsParticipant() {
		t.Error("the anonymous actor reports the wrong predicates")
	}

	guest := testActor(KindGuest, "", PartyRoleGuest)
	if guest.IsAdmin() {
		t.Error("a guest must never hold the admin tier")
	}
	if !guest.IsParticipant() {
		t.Error("a guest participant must report as a participant")
	}

	admin := testActor(KindMember, UserRoleAdmin, PartyRoleNone)
	if !admin.IsAdmin() || admin.IsParticipant() {
		t.Error("the admin actor reports the wrong predicates")
	}

	owner := testActor(KindMember, UserRoleMember, PartyRoleOwner)
	if !owner.IsOwner() || owner.IsAdmin() {
		t.Error("the owner actor reports the wrong predicates")
	}
}
