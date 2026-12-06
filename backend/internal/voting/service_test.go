package voting

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	entvote "github.com/imeghazi/jellypick/backend/ent/vote"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// testBundle carries everything a voting test needs.
type testBundle struct {
	// service is the unit under test.
	service *Service
	// client is the database behind it.
	client *ent.Client
	// ctx is the context every call uses.
	ctx context.Context
	// nextTMDBID hands out a distinct provider identifier to every proposal the
	// fixtures write, since a party holds one movie per identifier. It is a
	// pointer because the fixture methods take the bundle by value.
	nextTMDBID *int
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

	next := 0
	return testBundle{
		service:    New(client, nil),
		client:     client,
		ctx:        context.Background(),
		nextTMDBID: &next,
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

// guest creates a guest identity enrolled in a party and returns the principal
// standing for it together with its participant row.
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

// newParty creates a party owned by the given member and enrolls the owner.
func (b testBundle) newParty(t *testing.T, owner authn.Principal, status domain.PartyStatus, maxProposals, maxVetos int) *ent.Party {
	t.Helper()

	_, inviteHash, tokenErr := authn.NewToken()
	if tokenErr != nil {
		t.Fatalf("building the invite hash: %v", tokenErr)
	}

	party, err := b.client.Party.Create().
		SetName("Movie night").
		SetOwnerID(owner.UserID).
		SetStatus(entparty.Status(status)).
		SetMaxProposals(maxProposals).
		SetMaxVetos(maxVetos).
		SetInviteTokenHash(inviteHash).
		SetInviteEnabled(true).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the party: %v", err)
	}

	if _, err := b.client.PartyParticipant.Create().
		SetPartyID(party.ID).
		SetUserID(owner.UserID).
		SetRole(entparticipant.RoleOWNER).
		Save(b.ctx); err != nil {
		t.Fatalf("enrolling the owner: %v", err)
	}
	return party
}

// enrollMember adds a member participant row to a party, giving a second person
// a place inside it.
func (b testBundle) enrollMember(t *testing.T, partyID int, principal authn.Principal) *ent.PartyParticipant {
	t.Helper()

	participant, err := b.client.PartyParticipant.Create().
		SetPartyID(partyID).
		SetUserID(principal.UserID).
		SetRole(entparticipant.RoleMEMBER).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("enrolling the member: %v", err)
	}
	return participant
}

// participantRow loads the participant row a principal holds inside a party.
func (b testBundle) participantRow(t *testing.T, partyID int, userID int) *ent.PartyParticipant {
	t.Helper()

	row, err := b.client.PartyParticipant.Query().
		Where(
			entparticipant.PartyIDEQ(partyID),
			entparticipant.UserIDEQ(userID),
		).
		Only(b.ctx)
	if err != nil {
		t.Fatalf("loading the participant row: %v", err)
	}
	return row
}

// addProposal writes a proposal straight to the database, because the proposal
// service only accepts movies while a party is still open and these tests run
// in the later stages.
func (b testBundle) addProposal(t *testing.T, partyID int, authorRowID int, title string) *ent.Proposal {
	t.Helper()

	*b.nextTMDBID++

	row, err := b.client.Proposal.Create().
		SetTmdbID(*b.nextTMDBID).
		SetTitle(title).
		SetPartyID(partyID).
		SetAuthorID(authorRowID).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the proposal: %v", err)
	}
	return row
}

// veto casts a veto and fails the test when the service refuses it.
func veto(t *testing.T, b testBundle, principal authn.Principal, partyID, proposalID int) *VetoItem {
	t.Helper()

	item, apiErr := b.service.CastVeto(b.ctx, principal, partyID, proposalID)
	if apiErr != nil {
		t.Fatalf("CastVeto returned %v", apiErr)
	}
	return item
}

// ballot stores a ranking and fails the test when the service refuses it.
func ballot(t *testing.T, b testBundle, principal authn.Principal, partyID int, rankings []int) []RankedProposal {
	t.Helper()

	ranked, apiErr := b.service.CastBallot(b.ctx, principal, partyID, rankings)
	if apiErr != nil {
		t.Fatalf("CastBallot returned %v", apiErr)
	}
	return ranked
}

// stage advances a party to the stage the test needs.
func (b testBundle) stage(t *testing.T, partyID int, status domain.PartyStatus) {
	t.Helper()

	if _, err := b.client.Party.UpdateOneID(partyID).
		SetStatus(entparty.Status(status)).
		Save(b.ctx); err != nil {
		t.Fatalf("advancing the party: %v", err)
	}
}

func TestCastVetoRemovesAMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	item := veto(t, b, owner, party.ID, movie.ID)

	if item.ProposalID != movie.ID {
		t.Errorf("proposal id = %d, want %d", item.ProposalID, movie.ID)
	}
	if item.Title != "Cats" {
		t.Errorf("title = %q, want Cats", item.Title)
	}
	if item.Author != "Alice" {
		t.Errorf("author = %q, want Alice", item.Author)
	}
	if item.Vetoer != "Alice" {
		t.Errorf("vetoer = %q, want Alice", item.Vetoer)
	}
	if item.CreatedAt.IsZero() {
		t.Error("the veto time must be stamped")
	}

	stored, err := b.client.Veto.Query().Only(b.ctx)
	if err != nil {
		t.Fatalf("reading back the veto: %v", err)
	}
	if stored.ParticipantID != row.ID {
		t.Errorf("participant id = %d, want the participant row %d", stored.ParticipantID, row.ID)
	}
	if stored.PartyID != party.ID {
		t.Errorf("party id = %d, want %d", stored.PartyID, party.ID)
	}
}

func TestCastVetoRefusesAnAnonymousCaller(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	_, apiErr := b.service.CastVeto(b.ctx, anonymous(), party.ID, movie.ID)
	if apiErr == nil {
		t.Fatal("an anonymous caller must be refused")
	}
	if apiErr.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", apiErr.Code)
	}
	if apiErr.Kind.Status() != 401 {
		t.Errorf("status = %d, want 401", apiErr.Kind.Status())
	}
}

func TestCastVetoRefusesAPartyTheCallerCannotSee(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	stranger := b.member(t, "sub-stranger", "Bob", domain.UserRoleMember)

	_, apiErr := b.service.CastVeto(b.ctx, stranger, party.ID, movie.ID)
	if apiErr == nil {
		t.Fatal("a stranger must be refused")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
	if apiErr.Kind.Status() != 404 {
		t.Errorf("status = %d, want 404", apiErr.Kind.Status())
	}
}

func TestCastVetoRefusesAMovieBelongingToAnotherParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	first := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	second := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)

	firstRow := b.participantRow(t, first.ID, owner.UserID)
	foreign := b.addProposal(t, second.ID, firstRow.ID, "Cats")

	_, apiErr := b.service.CastVeto(b.ctx, owner, first.ID, foreign.ID)
	if apiErr == nil {
		t.Fatal("a movie of another party must be refused")
	}
	if apiErr.Code != "proposal_not_found" {
		t.Errorf("code = %q, want proposal_not_found", apiErr.Code)
	}
	if apiErr.Kind.Status() != 404 {
		t.Errorf("status = %d, want 404", apiErr.Kind.Status())
	}
}

func TestCastVetoRefusesAMissingMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)

	_, apiErr := b.service.CastVeto(b.ctx, owner, party.ID, 4242)
	if apiErr == nil {
		t.Fatal("a missing movie must be refused")
	}
	if apiErr.Code != "proposal_not_found" {
		t.Errorf("code = %q, want proposal_not_found", apiErr.Code)
	}
}

func TestCastVetoRefusesAnAdministratorWhoDoesNotTakePart(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	admin := b.member(t, "sub-admin", "Root", domain.UserRoleAdmin)

	_, apiErr := b.service.CastVeto(b.ctx, admin, party.ID, movie.ID)
	if apiErr == nil {
		t.Fatal("an administrator outside the party must not veto")
	}
	if apiErr.Code != "not_a_participant" {
		t.Errorf("code = %q, want not_a_participant", apiErr.Code)
	}
	if apiErr.Kind.Status() != 403 {
		t.Errorf("status = %d, want 403", apiErr.Kind.Status())
	}
}

func TestCastVetoRefusesOutsideTheVetoStage(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	_, apiErr := b.service.CastVeto(b.ctx, owner, party.ID, movie.ID)
	if apiErr == nil {
		t.Fatal("a veto outside the veto stage must be refused")
	}
	if apiErr.Code != "party_not_vetoing" {
		t.Errorf("code = %q, want party_not_vetoing", apiErr.Code)
	}
	if apiErr.Kind.Status() != 409 {
		t.Errorf("status = %d, want 409", apiErr.Kind.Status())
	}
}

func TestCastVetoRespectsThePerParticipantQuota(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	veto(t, b, owner, party.ID, first.ID)

	_, apiErr := b.service.CastVeto(b.ctx, owner, party.ID, second.ID)
	if apiErr == nil {
		t.Fatal("a second veto must be refused once the quota is used")
	}
	if apiErr.Code != "veto_quota_reached" {
		t.Errorf("code = %q, want veto_quota_reached", apiErr.Code)
	}
	details, ok := apiErr.Details.(map[string]int)
	if !ok {
		t.Fatalf("details = %v, want a quota map", apiErr.Details)
	}
	if details["limit"] != 1 {
		t.Errorf("limit detail = %d, want 1", details["limit"])
	}
	if details["used"] != 1 {
		t.Errorf("used detail = %d, want 1", details["used"])
	}
}

func TestCastVetoRefusesTheSameMovieTwice(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 5)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	veto(t, b, owner, party.ID, movie.ID)

	_, apiErr := b.service.CastVeto(b.ctx, owner, party.ID, movie.ID)
	if apiErr == nil {
		t.Fatal("a second veto on the same movie must be refused")
	}
	if apiErr.Code != "already_vetoed" {
		t.Errorf("code = %q, want already_vetoed", apiErr.Code)
	}
	if apiErr.Kind.Status() != 409 {
		t.Errorf("status = %d, want 409", apiErr.Kind.Status())
	}
}

func TestCastVetoLetsEveryParticipantVetoTheSameMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 5)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bob)

	veto(t, b, owner, party.ID, movie.ID)
	veto(t, b, bob, party.ID, movie.ID)

	count, err := b.client.Veto.Query().Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the vetoes: %v", err)
	}
	if count != 2 {
		t.Errorf("veto count = %d, want 2", count)
	}
}

func TestCastVetoWorksForAGuest(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	guest, _ := b.guest(t, party.ID, "Guest Bob")

	item := veto(t, b, guest, party.ID, movie.ID)
	if item.Vetoer != "Guest Bob" {
		t.Errorf("vetoer = %q, want Guest Bob", item.Vetoer)
	}
}

func TestListVetoesReturnsEveryVetoWithItsNames(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 5)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bob)

	veto(t, b, owner, party.ID, first.ID)
	veto(t, b, bob, party.ID, second.ID)

	items, apiErr := b.service.ListVetoes(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("ListVetoes returned %v", apiErr)
	}
	if len(items) != 2 {
		t.Fatalf("veto count = %d, want 2", len(items))
	}
	if items[0].Title != "Cats" || items[0].Vetoer != "Alice" {
		t.Errorf("first veto = %q vetoed by %q, want Cats vetoed by Alice", items[0].Title, items[0].Vetoer)
	}
	if items[1].Title != "Dogs" || items[1].Vetoer != "Bob" {
		t.Errorf("second veto = %q vetoed by %q, want Dogs vetoed by Bob", items[1].Title, items[1].Vetoer)
	}
}

func TestListVetoesIsEmptyWhenNothingWasVetoed(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)

	items, apiErr := b.service.ListVetoes(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("ListVetoes returned %v", apiErr)
	}
	if items == nil {
		t.Fatal("the list must be an empty slice, never nil, so it encodes as []")
	}
	if len(items) != 0 {
		t.Errorf("veto count = %d, want 0", len(items))
	}
}

func TestListVetoesRefusesAStranger(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	stranger := b.member(t, "sub-stranger", "Bob", domain.UserRoleMember)

	_, apiErr := b.service.ListVetoes(b.ctx, stranger, party.ID)
	if apiErr == nil {
		t.Fatal("a stranger must be refused")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestListVetoesRefusesAnAnonymousCaller(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)

	_, apiErr := b.service.ListVetoes(b.ctx, anonymous(), party.ID)
	if apiErr == nil {
		t.Fatal("an anonymous caller must be refused")
	}
	if apiErr.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", apiErr.Code)
	}
}

func TestCastBallotStoresTheRankingInOrder(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	ranked := ballot(t, b, owner, party.ID, []int{second.ID, first.ID})

	if len(ranked) != 2 {
		t.Fatalf("ranking length = %d, want 2", len(ranked))
	}
	if ranked[0].Rank != 1 || ranked[0].ProposalID != second.ID {
		t.Errorf("first choice = rank %d movie %d, want rank 1 movie %d", ranked[0].Rank, ranked[0].ProposalID, second.ID)
	}
	if ranked[1].Rank != 2 || ranked[1].ProposalID != first.ID {
		t.Errorf("second choice = rank %d movie %d, want rank 2 movie %d", ranked[1].Rank, ranked[1].ProposalID, first.ID)
	}

	stored, err := b.client.Vote.Query().Order(ent.Asc(entvote.FieldRank)).All(b.ctx)
	if err != nil {
		t.Fatalf("reading back the ballot: %v", err)
	}
	if len(stored) != 2 {
		t.Fatalf("stored rows = %d, want 2", len(stored))
	}
	if stored[0].Rank != 1 || stored[0].ProposalID != second.ID {
		t.Errorf("stored first row = rank %d movie %d, want rank 1 movie %d", stored[0].Rank, stored[0].ProposalID, second.ID)
	}
	if stored[0].ParticipantID != row.ID {
		t.Errorf("participant id = %d, want the participant row %d", stored[0].ParticipantID, row.ID)
	}
}

func TestCastBallotReplacesThePreviousRanking(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")
	third := b.addProposal(t, party.ID, row.ID, "Birds")

	ballot(t, b, owner, party.ID, []int{first.ID, second.ID, third.ID})
	ballot(t, b, owner, party.ID, []int{third.ID, second.ID})

	stored, err := b.client.Vote.Query().All(b.ctx)
	if err != nil {
		t.Fatalf("reading back the ballot: %v", err)
	}
	if len(stored) != 2 {
		t.Fatalf("stored rows = %d, want the replaced ranking of 2", len(stored))
	}
	for _, row := range stored {
		if row.Rank == 3 {
			t.Error("the abandoned third choice must be gone")
		}
	}
}

func TestCastBallotRefusesAnEmptyRanking(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)

	_, apiErr := b.service.CastBallot(b.ctx, owner, party.ID, nil)
	if apiErr == nil {
		t.Fatal("an empty ranking must be refused")
	}
	if apiErr.Code != "ranking_required" {
		t.Errorf("code = %q, want ranking_required", apiErr.Code)
	}
	if apiErr.Kind.Status() != 400 {
		t.Errorf("status = %d, want 400", apiErr.Kind.Status())
	}
}

func TestCastBallotRefusesARepeatedMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")

	_, apiErr := b.service.CastBallot(b.ctx, owner, party.ID, []int{first.ID, first.ID})
	if apiErr == nil {
		t.Fatal("a repeated movie must be refused")
	}
	if apiErr.Code != "duplicate_ranking" {
		t.Errorf("code = %q, want duplicate_ranking", apiErr.Code)
	}
}

func TestCastBallotRefusesAMovieOfAnotherParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	first := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	second := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)

	row := b.participantRow(t, first.ID, owner.UserID)
	foreign := b.addProposal(t, second.ID, row.ID, "Cats")

	_, apiErr := b.service.CastBallot(b.ctx, owner, first.ID, []int{foreign.ID})
	if apiErr == nil {
		t.Fatal("a movie of another party must be refused")
	}
	if apiErr.Code != "unknown_proposal" {
		t.Errorf("code = %q, want unknown_proposal", apiErr.Code)
	}
	if apiErr.Kind.Status() != 400 {
		t.Errorf("status = %d, want 400", apiErr.Kind.Status())
	}
}

func TestCastBallotRefusesAVetoedMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	veto(t, b, owner, party.ID, first.ID)
	b.stage(t, party.ID, domain.StatusVoting)

	_, apiErr := b.service.CastBallot(b.ctx, owner, party.ID, []int{first.ID, second.ID})
	if apiErr == nil {
		t.Fatal("a vetoed movie must not be rankable")
	}
	if apiErr.Code != "proposal_vetoed" {
		t.Errorf("code = %q, want proposal_vetoed", apiErr.Code)
	}
	if apiErr.Kind.Status() != 400 {
		t.Errorf("status = %d, want 400", apiErr.Kind.Status())
	}
}

func TestCastBallotRefusesOutsideTheVotingStage(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")

	_, apiErr := b.service.CastBallot(b.ctx, owner, party.ID, []int{first.ID})
	if apiErr == nil {
		t.Fatal("a ballot outside the voting stage must be refused")
	}
	if apiErr.Code != "party_not_voting" {
		t.Errorf("code = %q, want party_not_voting", apiErr.Code)
	}
	if apiErr.Kind.Status() != 409 {
		t.Errorf("status = %d, want 409", apiErr.Kind.Status())
	}
}

func TestCastBallotRefusesAnAdministratorWhoDoesNotTakePart(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")

	admin := b.member(t, "sub-admin", "Root", domain.UserRoleAdmin)

	_, apiErr := b.service.CastBallot(b.ctx, admin, party.ID, []int{first.ID})
	if apiErr == nil {
		t.Fatal("an administrator outside the party must not vote")
	}
	if apiErr.Code != "not_a_participant" {
		t.Errorf("code = %q, want not_a_participant", apiErr.Code)
	}
}

func TestCastBallotRefusesAPartyTheCallerCannotSee(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")

	stranger := b.member(t, "sub-stranger", "Bob", domain.UserRoleMember)

	_, apiErr := b.service.CastBallot(b.ctx, stranger, party.ID, []int{first.ID})
	if apiErr == nil {
		t.Fatal("a stranger must be refused")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestCastBallotWorksForAGuest(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")

	guest, _ := b.guest(t, party.ID, "Guest Bob")

	ranked := ballot(t, b, guest, party.ID, []int{first.ID})
	if ranked[0].Author != "Alice" {
		t.Errorf("author = %q, want Alice", ranked[0].Author)
	}
}

func TestMyBallotReturnsOnlyTheCallersRanking(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bob)

	ballot(t, b, owner, party.ID, []int{first.ID, second.ID})
	ballot(t, b, bob, party.ID, []int{second.ID, first.ID})

	mine, apiErr := b.service.MyBallot(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("MyBallot returned %v", apiErr)
	}
	if len(mine) != 2 {
		t.Fatalf("ranking length = %d, want 2", len(mine))
	}
	if mine[0].ProposalID != first.ID {
		t.Errorf("first choice = movie %d, want %d", mine[0].ProposalID, first.ID)
	}
}

func TestMyBallotIsEmptyWhenNothingWasRanked(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)

	mine, apiErr := b.service.MyBallot(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("MyBallot returned %v", apiErr)
	}
	if mine == nil {
		t.Fatal("the ranking must be an empty slice, never nil")
	}
	if len(mine) != 0 {
		t.Errorf("ranking length = %d, want 0", len(mine))
	}
}

func TestBallotsGroupsEveryRankingByParticipant(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bob)

	ballot(t, b, owner, party.ID, []int{first.ID, second.ID})
	ballot(t, b, bob, party.ID, []int{second.ID})

	closeParty(t, b, party.ID)
	ballots, apiErr := b.service.Ballots(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("Ballots returned %v", apiErr)
	}
	if len(ballots) != 2 {
		t.Fatalf("ballot count = %d, want 2", len(ballots))
	}
	if ballots[0].Participant != "Alice" || len(ballots[0].Rankings) != 2 {
		t.Errorf("first ballot = %q with %d rankings, want Alice with 2", ballots[0].Participant, len(ballots[0].Rankings))
	}
	if ballots[1].Participant != "Bob" || len(ballots[1].Rankings) != 1 {
		t.Errorf("second ballot = %q with %d rankings, want Bob with 1", ballots[1].Participant, len(ballots[1].Rankings))
	}
}

func TestBallotsIsEmptyWhenNobodyVoted(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)

	closeParty(t, b, party.ID)
	ballots, apiErr := b.service.Ballots(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("Ballots returned %v", apiErr)
	}
	if len(ballots) != 0 {
		t.Errorf("ballot count = %d, want 0", len(ballots))
	}
}

func TestResultsAppliesTheBordaCount(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")
	third := b.addProposal(t, party.ID, row.ID, "Birds")

	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bob)

	ballot(t, b, owner, party.ID, []int{first.ID, second.ID, third.ID})
	ballot(t, b, bob, party.ID, []int{second.ID, third.ID, first.ID})

	closeParty(t, b, party.ID)
	items, apiErr := b.service.Results(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("Results returned %v", apiErr)
	}
	if len(items) != 3 {
		t.Fatalf("result count = %d, want 3", len(items))
	}

	// Alice gives 3/2/1 and Bob 3/2/1 the other way round: Dogs 5, Cats 4, Birds 3.
	want := []struct {
		id    int
		title string
		score int
		rank  int
	}{
		{second.ID, "Dogs", 5, 1},
		{first.ID, "Cats", 4, 2},
		{third.ID, "Birds", 3, 3},
	}
	for i, expected := range want {
		if items[i].ProposalID != expected.id || items[i].Score != expected.score || items[i].Rank != expected.rank {
			t.Errorf("position %d = movie %d score %d rank %d, want movie %d score %d rank %d",
				i, items[i].ProposalID, items[i].Score, items[i].Rank, expected.id, expected.score, expected.rank)
		}
		if items[i].Vetoed {
			t.Errorf("position %d must not be reported as vetoed", i)
		}
	}
}

func TestResultsExcludesTheVetoedMoviesAndRenumbers(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")
	third := b.addProposal(t, party.ID, row.ID, "Birds")

	bob := b.member(t, "sub-bob", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bob)

	veto(t, b, owner, party.ID, third.ID)
	b.stage(t, party.ID, domain.StatusVoting)

	// The ranking only mentions the movies that survived, so the positions are
	// counted over the two eligible ones.
	ballot(t, b, owner, party.ID, []int{first.ID, second.ID})
	ballot(t, b, bob, party.ID, []int{second.ID, first.ID})

	closeParty(t, b, party.ID)
	items, apiErr := b.service.Results(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("Results returned %v", apiErr)
	}
	if len(items) != 3 {
		t.Fatalf("result count = %d, want 3", len(items))
	}

	vetoed := items[2]
	if !vetoed.Vetoed || vetoed.ProposalID != third.ID {
		t.Fatalf("the last position must be the vetoed movie, got %+v", vetoed)
	}
	if vetoed.Score != 0 || vetoed.Rank != 0 {
		t.Errorf("vetoed movie = score %d rank %d, want 0 and 0", vetoed.Score, vetoed.Rank)
	}

	// Only two movies survive, so the positions are counted over two: Cats 3, Dogs 3.
	// The tie falls back to the lower identifier.
	if items[0].ProposalID != first.ID || items[0].Score != 3 || items[0].Rank != 1 {
		t.Errorf("first = movie %d score %d rank %d, want movie %d score 3 rank 1",
			items[0].ProposalID, items[0].Score, items[0].Rank, first.ID)
	}
	if items[1].ProposalID != second.ID || items[1].Score != 3 || items[1].Rank != 2 {
		t.Errorf("second = movie %d score %d rank %d, want movie %d score 3 rank 2",
			items[1].ProposalID, items[1].Score, items[1].Rank, second.ID)
	}
}

func TestResultsCountsPartialBallots(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	first := b.addProposal(t, party.ID, row.ID, "Cats")
	second := b.addProposal(t, party.ID, row.ID, "Dogs")

	ballot(t, b, owner, party.ID, []int{second.ID})

	closeParty(t, b, party.ID)
	items, apiErr := b.service.Results(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("Results returned %v", apiErr)
	}
	if len(items) != 2 {
		t.Fatalf("result count = %d, want 2", len(items))
	}
	if items[0].ProposalID != second.ID || items[0].Score != 2 || items[0].Rank != 1 {
		t.Errorf("first = movie %d score %d, want movie %d score 2", items[0].ProposalID, items[0].Score, second.ID)
	}
	if items[1].ProposalID != first.ID || items[1].Score != 0 || items[1].Rank != 2 {
		t.Errorf("second = movie %d score %d, want movie %d score 0", items[1].ProposalID, items[1].Score, first.ID)
	}
}

func TestResultsIsEmptyWhenThereAreNoMovies(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)

	closeParty(t, b, party.ID)
	items, apiErr := b.service.Results(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("Results returned %v", apiErr)
	}
	if len(items) != 0 {
		t.Errorf("result count = %d, want 0", len(items))
	}
}

func TestResultsAreVisibleToAnAdministratorOutsideTheParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusClosed, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	b.addProposal(t, party.ID, row.ID, "Cats")

	admin := b.member(t, "sub-admin", "Root", domain.UserRoleAdmin)

	closeParty(t, b, party.ID)
	items, apiErr := b.service.Results(b.ctx, admin, party.ID)
	if apiErr != nil {
		t.Fatalf("Results returned %v", apiErr)
	}
	if len(items) != 1 {
		t.Errorf("result count = %d, want 1", len(items))
	}
}

func TestResultsRefuseAStranger(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusClosed, domain.DefaultMaxProposals, 1)
	stranger := b.member(t, "sub-stranger", "Bob", domain.UserRoleMember)

	_, apiErr := b.service.Results(b.ctx, stranger, party.ID)
	if apiErr == nil {
		t.Fatal("a stranger must be refused")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestResultsRefuseAnAnonymousCaller(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusClosed, domain.DefaultMaxProposals, 1)

	_, apiErr := b.service.Results(b.ctx, anonymous(), party.ID)
	if apiErr == nil {
		t.Fatal("an anonymous caller must be refused")
	}
	if apiErr.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", apiErr.Code)
	}
}

func TestResultsRefuseAMissingParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)

	_, apiErr := b.service.Results(b.ctx, owner, 4242)
	if apiErr == nil {
		t.Fatal("a missing party must be refused")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

// closeParty moves a party to the closed stage, the only one in which the
// rankings and the result are revealed.
func closeParty(t *testing.T, b testBundle, partyID int) {
	t.Helper()
	b.stage(t, partyID, domain.StatusClosed)
}

func TestBallotsAndResultsAreSealedUntilThePartyCloses(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")
	ballot(t, b, owner, party.ID, []int{movie.ID})

	if _, apiErr := b.service.Ballots(b.ctx, owner, party.ID); apiErr == nil || apiErr.Code != "party_not_closed" {
		t.Fatalf("Ballots while voting = %v, want party_not_closed", apiErr)
	}
	if _, apiErr := b.service.Results(b.ctx, owner, party.ID); apiErr == nil || apiErr.Code != "party_not_closed" {
		t.Fatalf("Results while voting = %v, want party_not_closed", apiErr)
	}
}

func TestCastVetoRefusesAnAdministratorOutsideTheParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	admin := b.member(t, "sub-admin", "Root", domain.UserRoleAdmin)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)
	movie := b.addProposal(t, party.ID, row.ID, "Cats")

	if _, apiErr := b.service.CastVeto(b.ctx, admin, party.ID, movie.ID); apiErr == nil || apiErr.Code != "not_a_participant" {
		t.Fatalf("CastVeto by an outside administrator = %v, want not_a_participant", apiErr)
	}
}

func TestConcurrentVetoesCannotExceedTheQuota(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVetoing, domain.DefaultMaxProposals, 1)
	row := b.participantRow(t, party.ID, owner.UserID)

	movies := make([]int, 8)
	for i := range movies {
		movies[i] = b.addProposal(t, party.ID, row.ID, fmt.Sprintf("Movie %d", i)).ID
	}

	var wg sync.WaitGroup
	for _, id := range movies {
		wg.Add(1)
		go func(proposalID int) {
			defer wg.Done()
			_, _ = b.service.CastVeto(b.ctx, owner, party.ID, proposalID)
		}(id)
	}
	wg.Wait()

	count, err := b.client.Veto.Query().Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the vetoes: %v", err)
	}
	if count != 1 {
		t.Fatalf("vetoes = %d, want exactly the quota of 1", count)
	}
}
