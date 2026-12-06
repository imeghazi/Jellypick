package domain

import "github.com/imeghazi/jellypick/backend/internal/apierr"

// Action identifies an operation exposed by the API. Keeping the list in one
// place lets the authorization matrix be tested exhaustively.
type Action int

// The actions the policy decides on.
const (
	// ActionCreateParty lets a member create a party.
	ActionCreateParty Action = iota
	// ActionViewParty lets a participant or an administrator read a party.
	ActionViewParty
	// ActionViewResults lets a participant or an administrator read the outcome.
	ActionViewResults
	// ActionUpdateParty lets the owner or an administrator change party settings.
	ActionUpdateParty
	// ActionCloseParty moves a party to the final stage.
	ActionCloseParty
	// ActionRotateInvite issues a new invite token, invalidating the previous one.
	ActionRotateInvite
	// ActionToggleInvite disables or re-enables the current invite link.
	ActionToggleInvite
	// ActionJoinParty admits a principal holding a valid invite token.
	ActionJoinParty
	// ActionPropose submits a movie during the proposal stage.
	ActionPropose
	// ActionWithdrawProposal removes a movie submitted during the proposal stage.
	ActionWithdrawProposal
	// ActionCastVeto removes a movie during the veto stage.
	ActionCastVeto
	// ActionCastVote submits a ranking during the voting stage.
	ActionCastVote
	// ActionOverseeParties lets an administrator read every party, including the
	// ones they do not take part in.
	ActionOverseeParties
	// ActionManageUsers lets an administrator list and adjust member accounts.
	ActionManageUsers
	// ActionRevokeSession ends a session, either its own or another one.
	ActionRevokeSession
)

// Actor is the principal performing an action, together with its place in the
// party under consideration.
type Actor struct {
	// Kind is whether the principal is anonymous, a member or a guest.
	Kind Kind
	// GlobalRole is the member account tier, empty for guests and anonymous.
	GlobalRole UserRole
	// UserID is the member account identifier, zero when not a member.
	UserID int
	// GuestID is the guest identity identifier, zero when not a guest.
	GuestID int
	// PartyRole is the role inside the party under consideration, PartyRoleNone
	// when the principal does not take part in it.
	PartyRole PartyRole
}

// IsAnonymous reports whether the caller is unauthenticated.
func (a Actor) IsAnonymous() bool {
	return a.Kind == KindAnonymous
}

// IsAuthenticated reports whether the caller has presented credentials.
func (a Actor) IsAuthenticated() bool {
	return a.Kind == KindMember || a.Kind == KindGuest
}

// IsAdmin reports whether the caller holds the administrator tier. Only a
// member account can, since a guest has no global tier.
func (a Actor) IsAdmin() bool {
	return a.Kind == KindMember && a.GlobalRole == UserRoleAdmin
}

// IsParticipant reports whether the caller takes part in the party.
func (a Actor) IsParticipant() bool {
	return a.PartyRole != PartyRoleNone
}

// IsOwner reports whether the caller created the party.
func (a Actor) IsOwner() bool {
	return a.PartyRole == PartyRoleOwner
}

// PartyView is the slice of party state the policy reads.
type PartyView struct {
	// Status is the current lifecycle stage.
	Status PartyStatus
	// MaxProposals is the per-participant proposal quota.
	MaxProposals int
	// MaxVetos is the per-participant veto quota.
	MaxVetos int
}

// QuotaUsage counts what the actor has already contributed to the party.
type QuotaUsage struct {
	// Proposals is the number of movies the actor already proposed.
	Proposals int
	// Vetos is the number of movies the actor already vetoed.
	Vetos int
}

// Context carries everything the policy needs beyond the actor and the action.
type Context struct {
	// Party is the party under consideration.
	Party PartyView
	// Quota is the actor's usage inside that party.
	Quota QuotaUsage
	// ProposalAuthor is true when the targeted proposal belongs to the actor.
	ProposalAuthor bool
	// TargetIsSelf is true when the targeted session belongs to the actor.
	TargetIsSelf bool
}

// Authorize reports whether the actor may perform the action, returning nil
// when it is allowed and an API error explaining the refusal otherwise.
//
// The rules are:
//   - an anonymous caller may do nothing;
//   - creating a party needs a member account;
//   - reading a party or its results needs participation, or the admin tier;
//   - changing party settings, closing it or managing its invite link needs the
//     owner role, or the admin tier;
//   - joining is decided by the invite token, checked by the service layer, so
//     it is the one action an anonymous caller may attempt;
//   - contributing follows the lifecycle stage and the party quotas;
//   - overseeing every party, managing users and reading every session need the
//     admin tier;
//   - revoking a session needs the admin tier, or ownership of that session.
func Authorize(actor Actor, action Action, ctx Context) *apierr.Error {
	// Joining is handled before the anonymous guard: a guest arrives through an
	// invite link and has no account yet, so the token is the only credential
	// there is. The service layer still verifies it, which is what makes the
	// admission meaningful.
	if action == ActionJoinParty {
		return nil
	}

	if actor.IsAnonymous() {
		return apierr.Unauthorized("authentication_required",
			"you must be signed in to perform this action")
	}

	switch action {
	case ActionCreateParty:
		return authorizeCreateParty(actor)
	case ActionViewParty, ActionViewResults:
		return authorizeViewParty(actor)
	case ActionUpdateParty, ActionCloseParty, ActionRotateInvite, ActionToggleInvite:
		return authorizeManageParty(actor)
	case ActionPropose:
		return authorizePropose(actor, ctx)
	case ActionWithdrawProposal:
		return authorizeWithdraw(actor, ctx)
	case ActionCastVeto:
		return authorizeVeto(actor, ctx)
	case ActionCastVote:
		return authorizeVote(actor, ctx)
	case ActionOverseeParties:
		return authorizeOverseeParties(actor)
	case ActionManageUsers:
		return authorizeManageUsers(actor)
	case ActionRevokeSession:
		return authorizeRevokeSession(actor, ctx)
	default:
		return apierr.Internal("the requested action is not recognised by the policy")
	}
}

// authorizeCreateParty checks that only a member account may create a party.
func authorizeCreateParty(actor Actor) *apierr.Error {
	if actor.Kind != KindMember {
		return apierr.Forbidden("members_only",
			"only a member account can create a party")
	}
	return nil
}

// authorizeViewParty checks that the caller takes part in the party or holds
// the admin tier.
func authorizeViewParty(actor Actor) *apierr.Error {
	if actor.IsParticipant() || actor.IsAdmin() {
		return nil
	}
	return apierr.Forbidden("not_a_participant",
		"you do not take part in this party")
}

// authorizeManageParty checks that the caller owns the party or holds the admin
// tier. Guests never manage a party, even one they joined.
func authorizeManageParty(actor Actor) *apierr.Error {
	if actor.IsOwner() || actor.IsAdmin() {
		return nil
	}
	return apierr.Forbidden("owner_required",
		"only the party owner or an administrator can change these settings")
}

// authorizePropose checks participation, the proposal stage and the quota.
func authorizePropose(actor Actor, ctx Context) *apierr.Error {
	if !actor.IsParticipant() {
		return apierr.Forbidden("not_a_participant",
			"only a participant can propose a movie")
	}
	if ctx.Party.Status != StatusOpen {
		return apierr.Conflict("party_not_open",
			"movies can only be proposed while the party is open")
	}
	if ctx.Quota.Proposals >= ctx.Party.MaxProposals {
		return apierr.WithDetails(
			apierr.Conflict("proposal_quota_reached",
				"you have reached the proposal limit for this party"),
			map[string]int{"limit": ctx.Party.MaxProposals, "used": ctx.Quota.Proposals},
		)
	}
	return nil
}

// authorizeWithdraw checks that the caller wrote the proposal or manages the
// party, and that the proposal stage is still open. The author of a proposal is
// always a participant, so authorship implies participation.
func authorizeWithdraw(actor Actor, ctx Context) *apierr.Error {
	if !ctx.ProposalAuthor && !actor.IsOwner() && !actor.IsAdmin() {
		return apierr.Forbidden("not_your_proposal",
			"only the author of a proposal, the party owner or an administrator can withdraw it")
	}
	if ctx.Party.Status != StatusOpen {
		return apierr.Conflict("party_not_open",
			"proposals can only be withdrawn while the party is open")
	}
	return nil
}

// authorizeVeto checks participation, the veto stage and the quota.
func authorizeVeto(actor Actor, ctx Context) *apierr.Error {
	if !actor.IsParticipant() {
		return apierr.Forbidden("not_a_participant",
			"only a participant can veto a movie")
	}
	if ctx.Party.Status != StatusVetoing {
		return apierr.Conflict("party_not_vetoing",
			"movies can only be vetoed during the veto stage")
	}
	if ctx.Quota.Vetos >= ctx.Party.MaxVetos {
		return apierr.WithDetails(
			apierr.Conflict("veto_quota_reached",
				"you have reached the veto limit for this party"),
			map[string]int{"limit": ctx.Party.MaxVetos, "used": ctx.Quota.Vetos},
		)
	}
	return nil
}

// authorizeVote checks participation and the voting stage.
func authorizeVote(actor Actor, ctx Context) *apierr.Error {
	if !actor.IsParticipant() {
		return apierr.Forbidden("not_a_participant",
			"only a participant can vote")
	}
	if ctx.Party.Status != StatusVoting {
		return apierr.Conflict("party_not_voting",
			"votes can only be cast during the voting stage")
	}
	return nil
}

// authorizeOverseeParties checks the admin tier, since only an administrator
// may read a party they do not take part in.
func authorizeOverseeParties(actor Actor) *apierr.Error {
	if !actor.IsAdmin() {
		return apierr.Forbidden("admin_required",
			"only an administrator can read every party")
	}
	return nil
}

// authorizeManageUsers checks the admin tier.
func authorizeManageUsers(actor Actor) *apierr.Error {
	if !actor.IsAdmin() {
		return apierr.Forbidden("admin_required",
			"only an administrator can manage member accounts")
	}
	return nil
}

// authorizeRevokeSession checks the admin tier, or that the caller owns the
// session it wants to end.
func authorizeRevokeSession(actor Actor, ctx Context) *apierr.Error {
	if actor.IsAdmin() || ctx.TargetIsSelf {
		return nil
	}
	return apierr.Forbidden("admin_required",
		"you can only end your own sessions unless you are an administrator")
}
