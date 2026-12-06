package party

import (
	"context"
	"testing"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// testBundle carries everything a party test needs.
type testBundle struct {
	// service is the unit under test.
	service *Service
	// client is the database behind it.
	client *ent.Client
	// ctx is the context every call uses.
	ctx context.Context
}

// newBundle opens a migrated temporary database and builds a service over it.
func newBundle(t *testing.T) testBundle {
	t.Helper()

	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Database.Driver = config.DriverSQLite
	cfg.Database.URL = "file:" + dir + "/jellypick.db"
	cfg.Database.AutoMigrate = true

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return testBundle{
		service: New(client, nil),
		client:  client,
		ctx:     context.Background(),
	}
}

// member creates a member account and returns the principal standing for it.
func (b testBundle) member(t *testing.T, subject, displayName string, role domain.UserRole) authn.Principal {
	t.Helper()

	user, err := b.client.User.Create().
		SetSubject(subject).
		SetDisplayName(displayName).
		SetRole(entuser.Role(role)).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the member account: %v", err)
	}
	return authn.Principal{
		Kind:        domain.KindMember,
		UserID:      user.ID,
		GlobalRole:  role,
		DisplayName: displayName,
	}
}

// guest enrolls a guest identity in a party and returns the principal standing
// for it, together with the participant row it created.
func (b testBundle) guest(t *testing.T, partyID int, displayName string) (authn.Principal, *ent.PartyParticipant) {
	t.Helper()

	identity, err := b.client.GuestIdentity.Create().
		SetDisplayName(displayName).
		SetRecoveryCodeHash(authn.HashToken("recovery-code")).
		SetPartyID(partyID).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the guest identity: %v", err)
	}

	participant, err := b.client.PartyParticipant.Create().
		SetPartyID(partyID).
		SetGuestID(identity.ID).
		SetRole(entparticipant.RoleGUEST).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("enrolling the guest: %v", err)
	}

	return authn.Principal{
		Kind:        domain.KindGuest,
		GuestID:     identity.ID,
		DisplayName: displayName,
	}, participant
}

// anonymous builds the principal of a caller with no session.
func anonymous() authn.Principal {
	return authn.Principal{Kind: domain.KindAnonymous}
}

func TestCreateEnrollsTheOwnerAndStoresOnlyTheInviteHash(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Movie night"})
	if apiErr != nil {
		t.Fatalf("Create returned %v", apiErr)
	}

	if created.Party.Name != "Movie night" {
		t.Errorf("name = %q, want %q", created.Party.Name, "Movie night")
	}
	if created.Party.Status != entparty.StatusOPEN {
		t.Errorf("status = %q, want OPEN", created.Party.Status)
	}
	if created.Party.OwnerID != owner.UserID {
		t.Errorf("owner id = %d, want %d", created.Party.OwnerID, owner.UserID)
	}
	if created.Party.MaxProposals != domain.DefaultMaxProposals {
		t.Errorf("max proposals = %d, want the default %d",
			created.Party.MaxProposals, domain.DefaultMaxProposals)
	}
	if created.Party.MaxVetos != domain.DefaultMaxVetos {
		t.Errorf("max vetos = %d, want the default %d",
			created.Party.MaxVetos, domain.DefaultMaxVetos)
	}
	if !created.Party.InviteEnabled {
		t.Error("the invite link must start enabled")
	}

	if created.InviteToken == "" {
		t.Fatal("the invite token must be returned once")
	}
	if created.Party.InviteTokenHash == created.InviteToken {
		t.Fatal("the plaintext invite token must not be stored")
	}
	if created.Party.InviteTokenHash != authn.HashToken(created.InviteToken) {
		t.Error("the stored invite hash does not match the returned token")
	}

	row, err := b.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(created.Party.ID)).
		Only(b.ctx)
	if err != nil {
		t.Fatalf("loading the owner participant row: %v", err)
	}
	if row.Role != entparticipant.RoleOWNER {
		t.Errorf("owner role = %q, want OWNER", row.Role)
	}
	if row.UserID != owner.UserID {
		t.Errorf("owner user id = %d, want %d", row.UserID, owner.UserID)
	}
}

func TestCreateRejectsACallerWhoIsNotAMember(t *testing.T) {
	b := newBundle(t)

	if _, apiErr := b.service.Create(b.ctx, anonymous(), CreateInput{Name: "Nope"}); apiErr == nil {
		t.Fatal("an anonymous caller must not create a party")
	} else if apiErr.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", apiErr.Code)
	}
}

func TestCreateRejectsAnEmptyName(t *testing.T) {
	b := newBundle(t)
	member := b.member(t, "sub-empty", "Alice", domain.UserRoleMember)

	_, apiErr := b.service.Create(b.ctx, member, CreateInput{Name: "   "})
	if apiErr == nil {
		t.Fatal("an empty name must be rejected")
	}
	if apiErr.Code != "invalid_name" {
		t.Errorf("code = %q, want invalid_name", apiErr.Code)
	}
}

func TestCreateRejectsAnOverLongName(t *testing.T) {
	b := newBundle(t)
	member := b.member(t, "sub-long", "Alice", domain.UserRoleMember)

	long := make([]byte, domain.MaxNameLength+1)
	for i := range long {
		long[i] = 'x'
	}

	_, apiErr := b.service.Create(b.ctx, member, CreateInput{Name: string(long)})
	if apiErr == nil {
		t.Fatal("an over-long name must be rejected")
	}
	if apiErr.Code != "invalid_name" {
		t.Errorf("code = %q, want invalid_name", apiErr.Code)
	}
}

func TestCreateRejectsAnInvalidQuota(t *testing.T) {
	b := newBundle(t)
	member := b.member(t, "sub-quota", "Alice", domain.UserRoleMember)

	tests := []struct {
		name         string
		maxProposals int
		maxVetos     int
	}{
		{name: "proposal quota above the bound", maxProposals: domain.MaxQuota + 1},
		{name: "veto quota above the bound", maxVetos: domain.MaxQuota + 1},
		{name: "negative proposal quota", maxProposals: -1},
		{name: "negative veto quota", maxVetos: -1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := CreateInput{Name: "Quota"}
			if test.maxProposals != 0 {
				input.MaxProposals = test.maxProposals
			}
			if test.maxVetos != 0 {
				input.MaxVetos = test.maxVetos
			}

			_, apiErr := b.service.Create(b.ctx, member, input)
			if apiErr == nil {
				t.Fatalf("the input %+v must be rejected", input)
			}
			if apiErr.Code != "invalid_quota" {
				t.Errorf("code = %q, want invalid_quota", apiErr.Code)
			}
		})
	}
}

func TestCreateHonoursAnExplicitQuota(t *testing.T) {
	b := newBundle(t)
	member := b.member(t, "sub-explicit", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, member, CreateInput{
		Name:         "Explicit",
		MaxProposals: 5,
		MaxVetos:     2,
	})
	if apiErr != nil {
		t.Fatalf("Create returned %v", apiErr)
	}
	if created.Party.MaxProposals != 5 || created.Party.MaxVetos != 2 {
		t.Errorf("quotas = %d/%d, want 5/2",
			created.Party.MaxProposals, created.Party.MaxVetos)
	}
}

func TestListReturnsOnlyTheParticipatedParties(t *testing.T) {
	b := newBundle(t)
	alice := b.member(t, "sub-alice", "Alice", domain.UserRoleMember)
	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)

	aliceParty, apiErr := b.service.Create(b.ctx, alice, CreateInput{Name: "Alice's"})
	if apiErr != nil {
		t.Fatalf("creating the first party: %v", apiErr)
	}
	if _, apiErr := b.service.Create(b.ctx, bob, CreateInput{Name: "Bob's"}); apiErr != nil {
		t.Fatalf("creating the second party: %v", apiErr)
	}

	summaries, apiErr := b.service.List(b.ctx, alice)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(summaries) != 1 {
		t.Fatalf("got %d parties, want 1", len(summaries))
	}
	if summaries[0].Party.ID != aliceParty.Party.ID {
		t.Errorf("listed party = %d, want %d", summaries[0].Party.ID, aliceParty.Party.ID)
	}
	if summaries[0].Role != domain.PartyRoleOwner {
		t.Errorf("role = %q, want OWNER", summaries[0].Role)
	}
	if summaries[0].Participants != 1 {
		t.Errorf("participants = %d, want 1", summaries[0].Participants)
	}
}

func TestListShowsEverythingToAnAdmin(t *testing.T) {
	b := newBundle(t)
	alice := b.member(t, "sub-alice2", "Alice", domain.UserRoleMember)
	admin := b.member(t, "sub-admin2", "Root", domain.UserRoleAdmin)

	if _, apiErr := b.service.Create(b.ctx, alice, CreateInput{Name: "Alice's"}); apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	summaries, apiErr := b.service.List(b.ctx, admin)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(summaries) != 1 {
		t.Fatalf("an administrator must see every party, got %d", len(summaries))
	}
	if summaries[0].Role != domain.PartyRoleNone {
		t.Errorf("role = %q, want none for an administrator who did not join", summaries[0].Role)
	}
}

func TestListRejectsAnAnonymousCaller(t *testing.T) {
	b := newBundle(t)
	if _, apiErr := b.service.List(b.ctx, anonymous()); apiErr == nil {
		t.Fatal("an anonymous caller must not list parties")
	}
}

func TestGetRejectsANonParticipant(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner2", "Alice", domain.UserRoleMember)
	outsider := b.member(t, "sub-outsider", "Bob", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Private"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	_, apiErr = b.service.Get(b.ctx, outsider, created.Party.ID)
	if apiErr == nil {
		t.Fatal("an outsider must not read the party")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found so the party cannot be probed", apiErr.Code)
	}
}

func TestGetAllowsAnAdminWhoDidNotJoin(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner3", "Alice", domain.UserRoleMember)
	admin := b.member(t, "sub-admin3", "Root", domain.UserRoleAdmin)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Managed"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	detail, apiErr := b.service.Get(b.ctx, admin, created.Party.ID)
	if apiErr != nil {
		t.Fatalf("Get returned %v", apiErr)
	}
	if detail.Role != domain.PartyRoleNone {
		t.Errorf("role = %q, want none", detail.Role)
	}
	if detail.Participants != 1 {
		t.Errorf("participants = %d, want 1", detail.Participants)
	}
}

func TestGetReportsAMissingParty(t *testing.T) {
	b := newBundle(t)
	member := b.member(t, "sub-missing", "Alice", domain.UserRoleMember)

	_, apiErr := b.service.Get(b.ctx, member, 4242)
	if apiErr == nil {
		t.Fatal("a missing party must be reported")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestUpdateChangesTheSettings(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-update", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Before"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	seven := 7
	updated, apiErr := b.service.Update(b.ctx, owner, created.Party.ID, UpdateInput{
		Name:         "After",
		MaxProposals: &seven,
	})
	if apiErr != nil {
		t.Fatalf("Update returned %v", apiErr)
	}
	if updated.Name != "After" {
		t.Errorf("name = %q, want After", updated.Name)
	}
	if updated.MaxProposals != 7 {
		t.Errorf("max proposals = %d, want 7", updated.MaxProposals)
	}
	if updated.MaxVetos != domain.DefaultMaxVetos {
		t.Errorf("max vetos = %d, want it untouched", updated.MaxVetos)
	}
}

func TestUpdateCanLowerTheVetoQuotaToZero(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-zero", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Strict"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	zero := 0
	updated, apiErr := b.service.Update(b.ctx, owner, created.Party.ID, UpdateInput{
		MaxVetos: &zero,
	})
	if apiErr != nil {
		t.Fatalf("Update returned %v", apiErr)
	}
	if updated.MaxVetos != 0 {
		t.Errorf("max vetos = %d, want 0", updated.MaxVetos)
	}
	if updated.MaxProposals != created.Party.MaxProposals {
		t.Errorf("max proposals = %d, want it untouched at %d",
			updated.MaxProposals, created.Party.MaxProposals)
	}
}

func TestUpdateRejectsAProposalQuotaOfZero(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-min", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Strict"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	zero := 0
	_, apiErr = b.service.Update(b.ctx, owner, created.Party.ID, UpdateInput{
		MaxProposals: &zero,
	})
	if apiErr == nil {
		t.Fatal("a proposal quota of zero must be rejected")
	}
	if apiErr.Code != "invalid_quota" {
		t.Errorf("code = %q, want invalid_quota", apiErr.Code)
	}
}

func TestUpdateRejectsANegativeQuota(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-negative", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Strict"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	negative := -1
	_, apiErr = b.service.Update(b.ctx, owner, created.Party.ID, UpdateInput{
		MaxProposals: &negative,
	})
	if apiErr == nil {
		t.Fatal("a negative quota must be rejected")
	}
	if apiErr.Code != "invalid_quota" {
		t.Errorf("code = %q, want invalid_quota", apiErr.Code)
	}
}

func TestUpdateRejectsANonOwner(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner4", "Alice", domain.UserRoleMember)
	outsider := b.member(t, "sub-outsider2", "Bob", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Private"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}
	if _, err := b.client.PartyParticipant.Create().
		SetPartyID(created.Party.ID).
		SetUserID(outsider.UserID).
		SetRole(entparticipant.RoleMEMBER).
		Save(b.ctx); err != nil {
		t.Fatalf("enrolling the outsider: %v", err)
	}

	_, apiErr = b.service.Update(b.ctx, outsider, created.Party.ID, UpdateInput{Name: "Hijacked"})
	if apiErr == nil {
		t.Fatal("a plain member must not change the settings")
	}
	if apiErr.Code != "owner_required" {
		t.Errorf("code = %q, want owner_required", apiErr.Code)
	}
}

func TestAdvanceWalksTheLifecycleAndStampsTheClosing(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-advance", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Lifecycle"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	want := []entparty.Status{
		entparty.StatusVETOING,
		entparty.StatusVOTING,
		entparty.StatusCLOSED,
	}
	current := created.Party
	for _, target := range want {
		current, apiErr = b.service.Advance(b.ctx, owner, current.ID)
		if apiErr != nil {
			t.Fatalf("advancing to %q returned %v", target, apiErr)
		}
		if current.Status != target {
			t.Fatalf("status = %q, want %q", current.Status, target)
		}
	}

	if current.ClosedAt.IsZero() {
		t.Error("closing the party must stamp the closing time")
	}
}

func TestAdvanceRefusesToReopenAClosedParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-closed", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Done"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}
	for range 3 {
		if _, apiErr := b.service.Advance(b.ctx, owner, created.Party.ID); apiErr != nil {
			t.Fatalf("advancing returned %v", apiErr)
		}
	}

	_, apiErr = b.service.Advance(b.ctx, owner, created.Party.ID)
	if apiErr == nil {
		t.Fatal("a closed party must not advance")
	}
	if apiErr.Code != "party_already_closed" {
		t.Errorf("code = %q, want party_already_closed", apiErr.Code)
	}
}

func TestAdvanceRejectsANonOwner(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner5", "Alice", domain.UserRoleMember)
	outsider := b.member(t, "sub-outsider3", "Bob", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Private"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	_, apiErr = b.service.Advance(b.ctx, outsider, created.Party.ID)
	if apiErr == nil {
		t.Fatal("an outsider must not advance the party")
	}
}

func TestRotateInviteInvalidatesThePreviousToken(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-rotate", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Invite"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}
	firstToken := created.InviteToken
	firstHash := created.Party.InviteTokenHash

	secondToken, apiErr := b.service.RotateInvite(b.ctx, owner, created.Party.ID)
	if apiErr != nil {
		t.Fatalf("RotateInvite returned %v", apiErr)
	}
	if secondToken == firstToken {
		t.Error("rotating must issue a different token")
	}

	stored, err := b.client.Party.Get(b.ctx, created.Party.ID)
	if err != nil {
		t.Fatalf("reloading the party: %v", err)
	}
	if stored.InviteTokenHash == firstHash {
		t.Error("the previous invite hash must be replaced")
	}
	if stored.InviteTokenHash != authn.HashToken(secondToken) {
		t.Error("the stored hash does not match the rotated token")
	}
	if stored.InviteRotatedAt.IsZero() {
		t.Error("rotating must stamp the rotation time")
	}
}

func TestRotateInviteRejectsANonOwner(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner6", "Alice", domain.UserRoleMember)
	outsider := b.member(t, "sub-outsider4", "Bob", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Invite"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}

	if _, apiErr := b.service.RotateInvite(b.ctx, outsider, created.Party.ID); apiErr == nil {
		t.Fatal("an outsider must not rotate the invite link")
	}
}

func TestToggleInviteKeepsTheToken(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-toggle", "Alice", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Toggle"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}
	hashBefore := created.Party.InviteTokenHash

	updated, apiErr := b.service.ToggleInvite(b.ctx, owner, created.Party.ID, false)
	if apiErr != nil {
		t.Fatalf("ToggleInvite returned %v", apiErr)
	}
	if updated.InviteEnabled {
		t.Error("the invite link must be disabled")
	}

	updated, apiErr = b.service.ToggleInvite(b.ctx, owner, created.Party.ID, true)
	if apiErr != nil {
		t.Fatalf("re-enabling returned %v", apiErr)
	}
	if !updated.InviteEnabled {
		t.Error("the invite link must be enabled again")
	}
	if updated.InviteTokenHash != hashBefore {
		t.Error("toggling must not destroy the existing token")
	}
}

func TestRoleForResolvesMembersAndGuests(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-role", "Alice", domain.UserRoleMember)
	outsider := b.member(t, "sub-role-outsider", "Bob", domain.UserRoleMember)

	created, apiErr := b.service.Create(b.ctx, owner, CreateInput{Name: "Roles"})
	if apiErr != nil {
		t.Fatalf("creating the party: %v", apiErr)
	}
	guest, _ := b.guest(t, created.Party.ID, "Carol")

	tests := []struct {
		name      string
		principal authn.Principal
		want      domain.PartyRole
	}{
		{name: "owner", principal: owner, want: domain.PartyRoleOwner},
		{name: "guest", principal: guest, want: domain.PartyRoleGuest},
		{name: "outsider", principal: outsider, want: domain.PartyRoleNone},
		{name: "anonymous", principal: anonymous(), want: domain.PartyRoleNone},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			role, err := b.service.RoleFor(b.ctx, test.principal, created.Party.ID)
			if err != nil {
				t.Fatalf("RoleFor returned %v", err)
			}
			if role != test.want {
				t.Errorf("role = %q, want %q", role, test.want)
			}
		})
	}
}

func TestNormalizeNameTrims(t *testing.T) {
	name, apiErr := normalizeName("  Movie night  ")
	if apiErr != nil {
		t.Fatalf("normalizeName returned %v", apiErr)
	}
	if name != "Movie night" {
		t.Errorf("name = %q, want the trimmed value", name)
	}
}

func TestNormalizeQuotasAppliesTheDefaults(t *testing.T) {
	proposals, vetos, apiErr := normalizeQuotas(0, 0)
	if apiErr != nil {
		t.Fatalf("normalizeQuotas returned %v", apiErr)
	}
	if proposals != domain.DefaultMaxProposals || vetos != domain.DefaultMaxVetos {
		t.Errorf("quotas = %d/%d, want the defaults", proposals, vetos)
	}
}
