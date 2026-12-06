package proposal

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entproposal "github.com/imeghazi/jellypick/backend/ent/proposal"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// testBundle carries everything a proposal test needs.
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

// guest creates a guest identity and enrolls it in a party, returning the
// principal standing for it together with its participant row.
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
// Every quota can be overridden so a test can reach a limit quickly.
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

// propose submits a movie and fails the test when the service refuses it.
func propose(t *testing.T, b testBundle, principal authn.Principal, partyID int, tmdbID int, title string) Item {
	t.Helper()

	item, apiErr := b.service.Propose(b.ctx, principal, partyID, ProposeInput{
		TMDBID: tmdbID,
		Title:  title,
	})
	if apiErr != nil {
		t.Fatalf("Propose returned %v", apiErr)
	}
	return item
}

func TestProposeStoresTheMovieAgainstTheParticipantRow(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, domain.DefaultMaxProposals, domain.DefaultMaxVetos)
	participant := b.participantRow(t, party.ID, owner.UserID)

	item := propose(t, b, owner, party.ID, 603, "The Matrix")

	if item.Proposal.TmdbID != 603 {
		t.Errorf("tmdb id = %d, want 603", item.Proposal.TmdbID)
	}
	if item.Proposal.Title != "The Matrix" {
		t.Errorf("title = %q, want %q", item.Proposal.Title, "The Matrix")
	}
	if item.Proposal.PartyID != party.ID {
		t.Errorf("party id = %d, want %d", item.Proposal.PartyID, party.ID)
	}
	// The author column points at the participant row, not at the account, so a
	// guest and a member are recorded the same way.
	if item.Proposal.AuthorID != participant.ID {
		t.Errorf("author id = %d, want the participant row %d", item.Proposal.AuthorID, participant.ID)
	}
	if item.Author != "Alice" {
		t.Errorf("author = %q, want Alice", item.Author)
	}
	if item.Proposal.CreatedAt.IsZero() {
		t.Error("the creation time must be stamped")
	}
}

func TestProposeStoresAnEmptyPosterPathWhenTheMovieHasNone(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-bare", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	item, apiErr := b.service.Propose(b.ctx, owner, party.ID, ProposeInput{
		TMDBID: 1,
		Title:  "Silent Film",
	})
	if apiErr != nil {
		t.Fatalf("Propose returned %v", apiErr)
	}

	if item.Proposal.PosterPath != "" {
		t.Errorf("poster path = %q, want empty", item.Proposal.PosterPath)
	}
}

func TestProposeTrimsTheSubmittedFields(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-trim", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	item, apiErr := b.service.Propose(b.ctx, owner, party.ID, ProposeInput{
		TMDBID:     9,
		Title:      "  Spaced Out  ",
		PosterPath: "  /nine.jpg  ",
	})
	if apiErr != nil {
		t.Fatalf("Propose returned %v", apiErr)
	}

	if item.Proposal.Title != "Spaced Out" {
		t.Errorf("title = %q, want the trimmed value", item.Proposal.Title)
	}
	if item.Proposal.PosterPath != "/nine.jpg" {
		t.Errorf("poster path = %q, want the trimmed value", item.Proposal.PosterPath)
	}
}

func TestProposeRejectsAnAnonymousCaller(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-anon", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, apiErr := b.service.Propose(b.ctx, anonymous(), party.ID, ProposeInput{TMDBID: 1, Title: "x"})
	if apiErr == nil {
		t.Fatal("an anonymous caller must not propose")
	}
	if apiErr.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", apiErr.Code)
	}
}

func TestProposeReportsAMissingParty(t *testing.T) {
	b := newBundle(t)
	member := b.member(t, "sub-missing", "Alice", domain.UserRoleMember)

	_, apiErr := b.service.Propose(b.ctx, member, 4242, ProposeInput{TMDBID: 1, Title: "x"})
	if apiErr == nil {
		t.Fatal("a party that does not exist must be reported")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestProposeDoesNotRevealAPartyTheCallerIsNotIn(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-stranger-host", "Alice", domain.UserRoleMember)
	stranger := b.member(t, "sub-stranger", "Bob", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, apiErr := b.service.Propose(b.ctx, stranger, party.ID, ProposeInput{TMDBID: 1, Title: "x"})
	if apiErr == nil {
		t.Fatal("a stranger must not propose")
	}
	// The answer is the same one a party that does not exist gives, so the
	// sequential identifiers cannot be probed.
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestProposeRejectsASecondProposalOfTheSameMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-dupe", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	propose(t, b, owner, party.ID, 603, "The Matrix")

	_, apiErr := b.service.Propose(b.ctx, owner, party.ID, ProposeInput{TMDBID: 603, Title: "The Matrix"})
	if apiErr == nil {
		t.Fatal("the same movie must not be proposed twice")
	}
	if apiErr.Code != "already_proposed" {
		t.Errorf("code = %q, want already_proposed", apiErr.Code)
	}
	if apiErr.Details == nil {
		t.Error("the conflict must carry the proposal that is already there")
	}
}

func TestProposeAllowsTheSameMovieInAnotherParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-other", "Alice", domain.UserRoleMember)
	first := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	second := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	propose(t, b, owner, first.ID, 603, "The Matrix")
	if _, apiErr := b.service.Propose(b.ctx, owner, second.ID, ProposeInput{TMDBID: 603, Title: "The Matrix"}); apiErr != nil {
		t.Fatalf("the same movie in another party must be accepted, got %v", apiErr)
	}
}

func TestProposeStopsWhenTheQuotaIsReached(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-quota", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 2, 1)

	propose(t, b, owner, party.ID, 1, "First")
	propose(t, b, owner, party.ID, 2, "Second")

	_, apiErr := b.service.Propose(b.ctx, owner, party.ID, ProposeInput{TMDBID: 3, Title: "Third"})
	if apiErr == nil {
		t.Fatal("the quota must stop a third proposal")
	}
	if apiErr.Code != "proposal_quota_reached" {
		t.Errorf("code = %q, want proposal_quota_reached", apiErr.Code)
	}
}

func TestProposeCountsEachParticipantSeparately(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-quota-a", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 1, 1)
	bobby := b.member(t, "sub-quota-b", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bobby)

	propose(t, b, owner, party.ID, 1, "Alice picks")
	if _, apiErr := b.service.Propose(b.ctx, owner, party.ID, ProposeInput{TMDBID: 2, Title: "Alice again"}); apiErr == nil {
		t.Fatal("Alice must be stopped by her own quota")
	}
	// Bob has his own quota, so the same party still accepts his movie.
	if _, apiErr := b.service.Propose(b.ctx, bobby, party.ID, ProposeInput{TMDBID: 2, Title: "Bob picks"}); apiErr != nil {
		t.Fatalf("Bob must still be able to propose, got %v", apiErr)
	}
}

func TestProposeRejectsAPartyThatMovedPastTheProposalStage(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-stage", "Alice", domain.UserRoleMember)

	for _, status := range []domain.PartyStatus{domain.StatusVetoing, domain.StatusVoting, domain.StatusClosed} {
		party := b.newParty(t, owner, status, 3, 1)

		_, apiErr := b.service.Propose(b.ctx, owner, party.ID, ProposeInput{TMDBID: 1, Title: "x"})
		if apiErr == nil {
			t.Fatalf("the %s stage must refuse a proposal", status)
		}
		if apiErr.Code != "party_not_open" {
			t.Errorf("status %s: code = %q, want party_not_open", status, apiErr.Code)
		}
	}
}

func TestProposeRejectsAnInvalidMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-invalid", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	tests := []struct {
		name  string
		input ProposeInput
		code  string
	}{
		{
			name:  "no identifier",
			input: ProposeInput{TMDBID: 0, Title: "Fine"},
			code:  "invalid_tmdb_id",
		},
		{
			name:  "negative identifier",
			input: ProposeInput{TMDBID: -7, Title: "Fine"},
			code:  "invalid_tmdb_id",
		},
		{
			name:  "empty title",
			input: ProposeInput{TMDBID: 1, Title: "   "},
			code:  "invalid_title",
		},
		{
			name:  "over long title",
			input: ProposeInput{TMDBID: 1, Title: strings.Repeat("a", domain.MaxTitleLength+1)},
			code:  "invalid_title",
		},
		{
			name: "over long poster path",
			input: ProposeInput{
				TMDBID:     1,
				Title:      "Fine",
				PosterPath: strings.Repeat("p", domain.MaxPosterPathLength+1),
			},
			code: "invalid_poster_path",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, apiErr := b.service.Propose(b.ctx, owner, party.ID, test.input)
			if apiErr == nil {
				t.Fatal("the input must be rejected")
			}
			if apiErr.Code != test.code {
				t.Errorf("code = %q, want %q", apiErr.Code, test.code)
			}
		})
	}
}

func TestProposeLetsAGuestContribute(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-guest-host", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	guest, participant := b.guest(t, party.ID, "Guest Bob")

	item := propose(t, b, guest, party.ID, 12, "Alien")

	if item.Proposal.AuthorID != participant.ID {
		t.Errorf("author id = %d, want the guest participant row %d", item.Proposal.AuthorID, participant.ID)
	}
	if item.Author != "Guest Bob" {
		t.Errorf("author = %q, want the guest display name", item.Author)
	}
}

func TestWithdrawRemovesTheProposal(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-withdraw", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	item := propose(t, b, owner, party.ID, 603, "The Matrix")

	removed, apiErr := b.service.Withdraw(b.ctx, owner, party.ID, item.Proposal.ID)
	if apiErr != nil {
		t.Fatalf("Withdraw returned %v", apiErr)
	}
	if removed.ID != item.Proposal.ID {
		t.Errorf("removed id = %d, want %d", removed.ID, item.Proposal.ID)
	}

	count, err := b.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(party.ID)).
		Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the proposals: %v", err)
	}
	if count != 0 {
		t.Errorf("proposals left = %d, want 0", count)
	}
}

func TestWithdrawLetsTheOwnerRemoveAnyMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner-withdraw", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	bobby := b.member(t, "sub-writer", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bobby)
	item := propose(t, b, bobby, party.ID, 12, "Bob picks")

	if _, apiErr := b.service.Withdraw(b.ctx, owner, party.ID, item.Proposal.ID); apiErr != nil {
		t.Fatalf("the owner must be able to withdraw anybody's movie, got %v", apiErr)
	}
}

func TestWithdrawLetsAnAdministratorRemoveAnyMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-admin-host", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	admin := b.member(t, "sub-admin", "Root", domain.UserRoleAdmin)
	item := propose(t, b, owner, party.ID, 12, "Alice picks")

	// The administrator takes no part in the party, so they are neither the
	// author nor the owner.
	if _, apiErr := b.service.Withdraw(b.ctx, admin, party.ID, item.Proposal.ID); apiErr != nil {
		t.Fatalf("an administrator must be able to withdraw, got %v", apiErr)
	}
}

func TestWithdrawRefusesAnotherParticipant(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-nosey-host", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	bobby := b.member(t, "sub-nosey", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bobby)
	item := propose(t, b, owner, party.ID, 12, "Alice picks")

	_, apiErr := b.service.Withdraw(b.ctx, bobby, party.ID, item.Proposal.ID)
	if apiErr == nil {
		t.Fatal("a stranger to the proposal must not withdraw it")
	}
	if apiErr.Code != "not_your_proposal" {
		t.Errorf("code = %q, want not_your_proposal", apiErr.Code)
	}
}

func TestWithdrawRefusesAStranger(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-stranger-withdraw", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	item := propose(t, b, owner, party.ID, 12, "Alice picks")
	stranger := b.member(t, "sub-stranger-withdraw-2", "Bob", domain.UserRoleMember)

	_, apiErr := b.service.Withdraw(b.ctx, stranger, party.ID, item.Proposal.ID)
	if apiErr == nil {
		t.Fatal("a stranger must not reach the proposals of a party")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestWithdrawRefusesOnceThePartyMovedOn(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-locked", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusVoting, 3, 1)
	// The proposal is written straight to the database, because the service only
	// accepts one while the party is open.
	written, err := b.client.Proposal.Create().
		SetTmdbID(12).
		SetTitle("Alice picks").
		SetPartyID(party.ID).
		SetAuthorID(b.participantRow(t, party.ID, owner.UserID).ID).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("writing the proposal: %v", err)
	}

	_, apiErr := b.service.Withdraw(b.ctx, owner, party.ID, written.ID)
	if apiErr == nil {
		t.Fatal("a proposal must not be withdrawn once the party moved on")
	}
	if apiErr.Code != "party_not_open" {
		t.Errorf("code = %q, want party_not_open", apiErr.Code)
	}
}

func TestWithdrawReportsAMissingProposal(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-gone", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, apiErr := b.service.Withdraw(b.ctx, owner, party.ID, 9999)
	if apiErr == nil {
		t.Fatal("a proposal that does not exist must be reported")
	}
	if apiErr.Code != "proposal_not_found" {
		t.Errorf("code = %q, want proposal_not_found", apiErr.Code)
	}
}

func TestWithdrawReportsAProposalFromAnotherPartyAsMissing(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-cross", "Alice", domain.UserRoleMember)
	first := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	second := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	item := propose(t, b, owner, first.ID, 12, "Alice picks")

	_, apiErr := b.service.Withdraw(b.ctx, owner, second.ID, item.Proposal.ID)
	if apiErr == nil {
		t.Fatal("a proposal of another party must not be reachable")
	}
	if apiErr.Code != "proposal_not_found" {
		t.Errorf("code = %q, want proposal_not_found", apiErr.Code)
	}
}

func TestListReturnsTheProposalsWithTheirAuthors(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-list-host", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	bobby := b.member(t, "sub-list-guest", "Bob", domain.UserRoleMember)
	b.enrollMember(t, party.ID, bobby)

	propose(t, b, owner, party.ID, 1, "First")
	propose(t, b, bobby, party.ID, 2, "Second")

	items, apiErr := b.service.List(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if items[0].Author != "Alice" || items[1].Author != "Bob" {
		t.Errorf("authors = %q / %q, want Alice / Bob", items[0].Author, items[1].Author)
	}
}

func TestListOrdersTheProposalsBySubmission(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-order", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	propose(t, b, owner, party.ID, 3, "Third")
	propose(t, b, owner, party.ID, 1, "First")
	propose(t, b, owner, party.ID, 2, "Second")

	items, apiErr := b.service.List(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d, want 3", len(items))
	}
	for i, want := range []int{3, 1, 2} {
		if items[i].Proposal.TmdbID != want {
			t.Errorf("position %d = %d, want %d", i, items[i].Proposal.TmdbID, want)
		}
	}
}

func TestListCountsTheVetos(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-veto-host", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	first := propose(t, b, owner, party.ID, 1, "First")
	second := propose(t, b, owner, party.ID, 2, "Second")

	if _, err := b.client.Party.UpdateOneID(party.ID).
		SetStatus(entparty.Status(domain.StatusVetoing)).
		Save(b.ctx); err != nil {
		t.Fatalf("moving the party to the veto stage: %v", err)
	}

	// One participant may veto a proposal only once, so the two vetos against
	// the first movie come from two different people.
	ownerRow := b.participantRow(t, party.ID, owner.UserID)
	bobby := b.member(t, "sub-veto-bobby", "Bob", domain.UserRoleMember)
	bobbyRow := b.enrollMember(t, party.ID, bobby)

	vetoed := []struct {
		participant int
		proposal    int
	}{
		{ownerRow.ID, first.Proposal.ID},
		{bobbyRow.ID, first.Proposal.ID},
		{ownerRow.ID, second.Proposal.ID},
	}
	for _, entry := range vetoed {
		if _, err := b.client.Veto.Create().
			SetPartyID(party.ID).
			SetParticipantID(entry.participant).
			SetProposalID(entry.proposal).
			Save(b.ctx); err != nil {
			t.Fatalf("writing the veto: %v", err)
		}
	}

	items, apiErr := b.service.List(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if items[0].Vetos != 2 {
		t.Errorf("first vetos = %d, want 2", items[0].Vetos)
	}
	if items[1].Vetos != 1 {
		t.Errorf("second vetos = %d, want 1", items[1].Vetos)
	}
}

func TestListResolvesAGuestAuthor(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-guest-list", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	guest, _ := b.guest(t, party.ID, "Guest Bob")

	propose(t, b, guest, party.ID, 1, "Guest picks")

	items, apiErr := b.service.List(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(items) != 1 || items[0].Author != "Guest Bob" {
		t.Fatalf("items = %+v, want the guest display name", items)
	}
}

func TestListIsEmptyForAPartyWithNoMovie(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-empty-list", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	items, apiErr := b.service.List(b.ctx, owner, party.ID)
	if apiErr != nil {
		t.Fatalf("List returned %v", apiErr)
	}
	if len(items) != 0 {
		t.Errorf("items = %d, want none", len(items))
	}
}

func TestListLetsAnAdministratorReadAPartyTheyAreNotIn(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-admin-list", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	propose(t, b, owner, party.ID, 1, "Alice picks")
	admin := b.member(t, "sub-admin-list-2", "Root", domain.UserRoleAdmin)

	items, apiErr := b.service.List(b.ctx, admin, party.ID)
	if apiErr != nil {
		t.Fatalf("an administrator must be able to read the party, got %v", apiErr)
	}
	if len(items) != 1 {
		t.Errorf("items = %d, want 1", len(items))
	}
}

func TestListRefusesAStranger(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-list-stranger", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)
	stranger := b.member(t, "sub-list-stranger-2", "Bob", domain.UserRoleMember)

	_, apiErr := b.service.List(b.ctx, stranger, party.ID)
	if apiErr == nil {
		t.Fatal("a stranger must not read the proposals of a party")
	}
	if apiErr.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", apiErr.Code)
	}
}

func TestListRejectsAnAnonymousCaller(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-list-anon", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, apiErr := b.service.List(b.ctx, anonymous(), party.ID)
	if apiErr == nil {
		t.Fatal("an anonymous caller must not read the proposals")
	}
	if apiErr.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", apiErr.Code)
	}
}

// participantRow loads the participant row a member holds inside a party.
func (b testBundle) participantRow(t *testing.T, partyID, userID int) *ent.PartyParticipant {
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

func TestProposeRefusesAnAdministratorOutsideTheParty(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	admin := b.member(t, "sub-admin", "Root", domain.UserRoleAdmin)
	party := b.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, apiErr := b.service.Propose(b.ctx, admin, party.ID, ProposeInput{TMDBID: 603, Title: "The Matrix"})
	if apiErr == nil || apiErr.Code != "not_a_participant" {
		t.Fatalf("Propose by an outside administrator = %v, want not_a_participant", apiErr)
	}
}

func TestConcurrentProposalsCannotExceedTheQuota(t *testing.T) {
	b := newBundle(t)
	owner := b.member(t, "sub-owner", "Alice", domain.UserRoleMember)
	party := b.newParty(t, owner, domain.StatusOpen, 1, 1)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(tmdbID int) {
			defer wg.Done()
			_, _ = b.service.Propose(b.ctx, owner, party.ID, ProposeInput{
				TMDBID: tmdbID,
				Title:  fmt.Sprintf("Movie %d", tmdbID),
			})
		}(1000 + i)
	}
	wg.Wait()

	count, err := b.client.Proposal.Query().Where(entproposal.PartyIDEQ(party.ID)).Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the proposals: %v", err)
	}
	if count != 1 {
		t.Fatalf("proposals = %d, want exactly the quota of 1", count)
	}
}
