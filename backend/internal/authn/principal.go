package authn

import (
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// Principal is the authenticated caller behind a request. Members and guests
// share the same shape, which lets the service layer treat both uniformly once
// the caller is known.
type Principal struct {
	// SessionID identifies the session that authenticated this request.
	SessionID int
	// Kind is whether the caller is a member or a guest.
	Kind domain.Kind
	// UserID is the member account identifier, zero for a guest.
	UserID int
	// GuestID is the guest identity identifier, zero for a member.
	GuestID int
	// GlobalRole is the member account tier, empty for a guest.
	GlobalRole domain.UserRole
	// DisplayName is the name shown in a party: the member display name, or the
	// name a guest chose when joining.
	DisplayName string
	// Local marks the break-glass account, whose sessions are bound to the
	// allowed networks.
	Local bool
}

// IsAnonymous reports whether no principal could be established. An anonymous
// caller carries no identifier at all.
func (p Principal) IsAnonymous() bool {
	return p.Kind == domain.KindAnonymous
}

// IsAuthenticated reports whether the caller presented usable credentials.
func (p Principal) IsAuthenticated() bool {
	return p.Kind == domain.KindMember || p.Kind == domain.KindGuest
}

// IsMember reports whether the caller is a member account.
func (p Principal) IsMember() bool {
	return p.Kind == domain.KindMember
}

// IsGuest reports whether the caller is a guest identity.
func (p Principal) IsGuest() bool {
	return p.Kind == domain.KindGuest
}

// IsAdmin reports whether the caller holds the administrator tier. Only a member
// account can hold it, since a guest has no global tier.
func (p Principal) IsAdmin() bool {
	return p.IsMember() && p.GlobalRole == domain.UserRoleAdmin
}

// Actor builds the domain actor for the given role inside the party under
// consideration. The party role is resolved by the caller, because the same
// principal can be an owner in one party and a non-participant in another.
func (p Principal) Actor(partyRole domain.PartyRole) domain.Actor {
	return domain.Actor{
		Kind:       p.Kind,
		GlobalRole: p.GlobalRole,
		UserID:     p.UserID,
		GuestID:    p.GuestID,
		PartyRole:  partyRole,
	}
}

// anonymousPrincipal is the value handed to handlers that do not require a
// signed-in caller.
func anonymousPrincipal() Principal {
	return Principal{Kind: domain.KindAnonymous}
}
