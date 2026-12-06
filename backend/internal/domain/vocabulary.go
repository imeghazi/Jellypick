// Package domain holds the Jellypick business rules: the vocabulary shared by
// the whole application, who may do what, how a party moves through its
// lifecycle, and how ranked ballots become a result.
//
// It deliberately depends on nothing but the standard library and the API error
// type, so every rule can be exercised without a database.
package domain

import "fmt"

// Kind describes the type of principal performing an action.
type Kind int

// The principal kinds the application recognises.
const (
	// KindAnonymous is an unauthenticated caller.
	KindAnonymous Kind = iota
	// KindMember is a signed-in member account.
	KindMember
	// KindGuest is a non-member taking part through an invite link.
	KindGuest
)

// String renders the kind for logs and error messages.
func (k Kind) String() string {
	switch k {
	case KindAnonymous:
		return "anonymous"
	case KindMember:
		return "member"
	case KindGuest:
		return "guest"
	default:
		return fmt.Sprintf("unknown kind(%d)", int(k))
	}
}

// UserRole is the global tier of a member account. There is no moderator tier:
// a member either has the standard rights or the administrator rights.
type UserRole string

// The member account tiers.
const (
	// UserRoleAdmin grants management rights over every party and user.
	UserRoleAdmin UserRole = "ADMIN"
	// UserRoleMember is the default tier: create parties and take part in them.
	UserRoleMember UserRole = "MEMBER"
)

// PartyRole is the part a principal plays inside one party, independent of its
// global account tier.
type PartyRole string

// The roles a participant can hold inside a party.
const (
	// PartyRoleNone means the principal does not take part in the party.
	PartyRoleNone PartyRole = ""
	// PartyRoleOwner is the member who created the party.
	PartyRoleOwner PartyRole = "OWNER"
	// PartyRoleMember is a member who joined through the invite link.
	PartyRoleMember PartyRole = "MEMBER"
	// PartyRoleGuest is a non-member who joined through the invite link.
	PartyRoleGuest PartyRole = "GUEST"
)

// String renders the role for logs and API responses. The zero value becomes
// NONE so a client never has to interpret an empty string.
func (r PartyRole) String() string {
	if r == PartyRoleNone {
		return "NONE"
	}
	return string(r)
}

// PartyStatus is the lifecycle stage of a party. The stage decides which
// contributions are still accepted.
type PartyStatus string

// The lifecycle stages, in the order they are meant to be traversed.
const (
	// StatusOpen is the proposal stage.
	StatusOpen PartyStatus = "OPEN"
	// StatusVetoing is the stage where participants remove unwanted proposals.
	StatusVetoing PartyStatus = "VETOING"
	// StatusVoting is the ranking stage.
	StatusVoting PartyStatus = "VOTING"
	// StatusClosed is the read-only result stage.
	StatusClosed PartyStatus = "CLOSED"
)

// StatusFlow lists the stages in progression order. It is the single source of
// truth for the lifecycle, used by the transition rules and the API.
var StatusFlow = []PartyStatus{
	StatusOpen,
	StatusVetoing,
	StatusVoting,
	StatusClosed,
}

// Quota defaults and bounds applied when a party is created or configured.
const (
	// DefaultMaxProposals is the per-participant proposal quota used when a
	// party is created without an explicit value.
	DefaultMaxProposals = 3
	// DefaultMaxVetos is the per-participant veto quota used when a party is
	// created without an explicit value.
	DefaultMaxVetos = 1
	// MaxQuota is the highest quota value any party may configure.
	MaxQuota = 20
	// MinProposalQuota is the smallest per-participant proposal quota a party
	// may configure. A party that accepted no proposal could never run.
	MinProposalQuota = 1
	// MaxProposals is the highest number of proposals a party may hold in total.
	MaxProposals = 500
	// MaxNameLength is the longest accepted party name.
	MaxNameLength = 120
	// MaxTitleLength is the longest accepted movie title, matching the width of
	// the column that stores it.
	MaxTitleLength = 300
	// MaxPosterPathLength is the longest accepted poster path, matching the
	// width of the column that stores it.
	MaxPosterPathLength = 300
)

// NextStatus returns the stage that follows the given one. It reports false for
// the final stage, which makes CLOSED terminal.
func NextStatus(from PartyStatus) (PartyStatus, bool) {
	for i, status := range StatusFlow {
		if status != from {
			continue
		}
		if i+1 >= len(StatusFlow) {
			return PartyStatusNone, false
		}
		return StatusFlow[i+1], true
	}
	return PartyStatusNone, false
}

// PartyStatusNone is the zero value returned when no stage follows.
const PartyStatusNone PartyStatus = ""

// CanTransition reports whether moving from one stage to another is allowed.
// Only the immediate next stage is accepted, so a party cannot skip the veto
// round or reopen a closed party.
func CanTransition(from, to PartyStatus) bool {
	next, ok := NextStatus(from)
	return ok && next == to
}

// IsValidStatus reports whether the value is one of the known stages.
func IsValidStatus(status PartyStatus) bool {
	for _, candidate := range StatusFlow {
		if candidate == status {
			return true
		}
	}
	return false
}

// IsQuotaValid reports whether a quota value fits the configured bounds.
func IsQuotaValid(quota int) bool {
	return quota >= 0 && quota <= MaxQuota
}

// IsProposalQuotaValid reports whether a per-participant proposal quota fits
// the configured bounds. It mirrors the database constraint on the column.
func IsProposalQuotaValid(quota int) bool {
	return quota >= MinProposalQuota && quota <= MaxQuota
}

// IsVetoQuotaValid reports whether a per-participant veto quota fits the
// configured bounds. Vetoing is optional, so zero is a valid quota.
func IsVetoQuotaValid(quota int) bool {
	return quota >= 0 && quota <= MaxQuota
}
