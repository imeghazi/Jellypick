package domain

import "testing"

// TestNextStatus walks the lifecycle and checks that only the documented stage
// follows each one, and that the final stage is terminal.
func TestNextStatus(t *testing.T) {
	tests := []struct {
		from     PartyStatus
		want     PartyStatus
		wantNext bool
	}{
		{from: StatusOpen, want: StatusVetoing, wantNext: true},
		{from: StatusVetoing, want: StatusVoting, wantNext: true},
		{from: StatusVoting, want: StatusClosed, wantNext: true},
		{from: StatusClosed, want: PartyStatusNone, wantNext: false},
		{from: PartyStatus("NONSENSE"), want: PartyStatusNone, wantNext: false},
	}

	for _, tt := range tests {
		got, ok := NextStatus(tt.from)
		if got != tt.want || ok != tt.wantNext {
			t.Errorf("NextStatus(%q) = (%q, %v), want (%q, %v)", tt.from, got, ok, tt.want, tt.wantNext)
		}
	}
}

// TestCanTransition checks that only the immediate next stage is accepted, so a
// party cannot skip the veto round or reopen a closed party.
func TestCanTransition(t *testing.T) {
	tests := []struct {
		from PartyStatus
		to   PartyStatus
		want bool
	}{
		{from: StatusOpen, to: StatusVetoing, want: true},
		{from: StatusVetoing, to: StatusVoting, want: true},
		{from: StatusVoting, to: StatusClosed, want: true},
		{from: StatusOpen, to: StatusVoting, want: false},
		{from: StatusOpen, to: StatusClosed, want: false},
		{from: StatusVoting, to: StatusOpen, want: false},
		{from: StatusClosed, to: StatusVoting, want: false},
		{from: StatusOpen, to: StatusOpen, want: false},
	}

	for _, tt := range tests {
		if got := CanTransition(tt.from, tt.to); got != tt.want {
			t.Errorf("CanTransition(%q, %q) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

// TestIsValidStatus checks the stage validator against the flow list.
func TestIsValidStatus(t *testing.T) {
	for _, status := range StatusFlow {
		if !IsValidStatus(status) {
			t.Errorf("IsValidStatus(%q) = false, want true", status)
		}
	}
	if IsValidStatus(PartyStatus("ARCHIVED")) {
		t.Error("IsValidStatus accepted an unknown stage")
	}
}

// TestIsQuotaValid checks the quota bounds, including the zero veto quota that
// lets a party run without a veto round.
func TestIsQuotaValid(t *testing.T) {
	tests := []struct {
		quota int
		want  bool
	}{
		{quota: 0, want: true},
		{quota: 1, want: true},
		{quota: DefaultMaxProposals, want: true},
		{quota: MaxQuota, want: true},
		{quota: MaxQuota + 1, want: false},
		{quota: -1, want: false},
	}

	for _, tt := range tests {
		if got := IsQuotaValid(tt.quota); got != tt.want {
			t.Errorf("IsQuotaValid(%d) = %v, want %v", tt.quota, got, tt.want)
		}
	}
}

// TestPartyRoleString checks that the zero role renders as NONE, so an API
// client never has to interpret an empty string.
func TestPartyRoleString(t *testing.T) {
	tests := []struct {
		role PartyRole
		want string
	}{
		{role: PartyRoleNone, want: "NONE"},
		{role: PartyRoleOwner, want: "OWNER"},
		{role: PartyRoleMember, want: "MEMBER"},
		{role: PartyRoleGuest, want: "GUEST"},
	}

	for _, tt := range tests {
		if got := tt.role.String(); got != tt.want {
			t.Errorf("PartyRole(%q).String() = %q, want %q", string(tt.role), got, tt.want)
		}
	}
}

// TestProposalQuotaBounds checks that a proposal quota must leave room for at
// least one proposal, matching the database constraint on the column.
func TestProposalQuotaBounds(t *testing.T) {
	tests := []struct {
		quota int
		want  bool
	}{
		{quota: MinProposalQuota, want: true},
		{quota: MaxQuota, want: true},
		{quota: 0, want: false},
		{quota: -1, want: false},
		{quota: MaxQuota + 1, want: false},
	}

	for _, tt := range tests {
		if got := IsProposalQuotaValid(tt.quota); got != tt.want {
			t.Errorf("IsProposalQuotaValid(%d) = %v, want %v", tt.quota, got, tt.want)
		}
	}
}

// TestVetoQuotaBounds checks that a veto quota may be zero, so a party can run
// without a veto round.
func TestVetoQuotaBounds(t *testing.T) {
	tests := []struct {
		quota int
		want  bool
	}{
		{quota: 0, want: true},
		{quota: MaxQuota, want: true},
		{quota: -1, want: false},
		{quota: MaxQuota + 1, want: false},
	}

	for _, tt := range tests {
		if got := IsVetoQuotaValid(tt.quota); got != tt.want {
			t.Errorf("IsVetoQuotaValid(%d) = %v, want %v", tt.quota, got, tt.want)
		}
	}
}

// TestKindString checks the rendering used in logs.
func TestKindString(t *testing.T) {
	tests := []struct {
		kind Kind
		want string
	}{
		{KindAnonymous, "anonymous"},
		{KindMember, "member"},
		{KindGuest, "guest"},
		{Kind(42), "unknown kind(42)"},
	}

	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("Kind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}
}
