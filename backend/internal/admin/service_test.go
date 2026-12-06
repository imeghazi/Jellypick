package admin

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// testBundle carries everything an admin test needs.
type testBundle struct {
	// service is the unit under test.
	service *Service
	// client is the database behind it.
	client *ent.Client
	// auth is the session store the revocation paths call.
	auth *authn.Service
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
	cfg.Session.TTL = time.Hour

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return testBundle{
		service: New(client, authn.NewService(client, cfg), nil),
		auth:    authn.NewService(client, cfg),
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

// anonymous builds the principal of a caller with no session.
func anonymous() authn.Principal {
	return authn.Principal{Kind: domain.KindAnonymous}
}

// guest creates a guest identity and returns the principal standing for it.
func (b testBundle) guest(t *testing.T, partyID int, displayName string) *ent.GuestIdentity {
	t.Helper()

	identity, err := b.client.GuestIdentity.Create().
		SetDisplayName(displayName).
		SetRecoveryCodeHash(authn.HashToken("recovery-code")).
		SetPartyID(partyID).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the guest identity: %v", err)
	}
	return identity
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

// ownerParticipant returns the participant row of the party owner, which is the
// identifier a proposal points at rather than the member account.
func (b testBundle) ownerParticipant(t *testing.T, partyID int) *ent.PartyParticipant {
	t.Helper()

	participant, err := b.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID)).
		Order(ent.Asc(entparticipant.FieldID)).
		First(b.ctx)
	if err != nil {
		t.Fatalf("loading the owner participant: %v", err)
	}
	return participant
}

// addProposal adds a movie to a party, proposed by the given participant row.
func (b testBundle) addProposal(t *testing.T, partyID int, authorID int, title string, tmdbID int) *ent.Proposal {
	t.Helper()

	proposal, err := b.client.Proposal.Create().
		SetPartyID(partyID).
		SetAuthorID(authorID).
		SetTitle(title).
		SetTmdbID(tmdbID).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the proposal: %v", err)
	}
	return proposal
}

// addVeto records a veto against a movie.
func (b testBundle) addVeto(t *testing.T, partyID, participantID, proposalID int) {
	t.Helper()

	if _, err := b.client.Veto.Create().
		SetPartyID(partyID).
		SetParticipantID(participantID).
		SetProposalID(proposalID).
		Save(b.ctx); err != nil {
		t.Fatalf("recording the veto: %v", err)
	}
}

// openSession opens a session for a member and returns its row.
func (b testBundle) openSession(t *testing.T, principal authn.Principal) *ent.Session {
	t.Helper()

	request := authn.SessionRequest{
		UserID:    principal.UserID,
		IP:        "127.0.0.1",
		UserAgent: "test",
	}
	session, err := b.auth.OpenSession(b.ctx, httptest.NewRecorder(), request)
	if err != nil {
		t.Fatalf("opening the session: %v", err)
	}
	return session
}

// openGuestSession opens a session for a guest identity and returns its row.
func (b testBundle) openGuestSession(t *testing.T, identity *ent.GuestIdentity) *ent.Session {
	t.Helper()

	session, err := b.auth.OpenSession(b.ctx, httptest.NewRecorder(),
		authn.SessionRequest{GuestID: identity.ID, IP: "10.0.0.1", UserAgent: "test"})
	if err != nil {
		t.Fatalf("opening the guest session: %v", err)
	}
	return session
}

// adminOnly asserts a call was refused for a caller without the admin tier.
func assertRefused(t *testing.T, refusal *apierr.Error, wantCode string) {
	t.Helper()

	if refusal == nil {
		t.Fatalf("the call should have been refused with %q", wantCode)
	}
	if refusal.Code != wantCode {
		t.Fatalf("refused with %q, want %q", refusal.Code, wantCode)
	}
}

func TestListPartiesRefusesAnonymous(t *testing.T) {
	bundle := newBundle(t)
	bundle.member(t, "owner", "Owner", domain.UserRoleAdmin)

	_, refusal := bundle.service.ListParties(bundle.ctx, anonymous())
	assertRefused(t, refusal, "authentication_required")
}

func TestListPartiesRefusesAPartyOwner(t *testing.T) {
	bundle := newBundle(t)
	owner := bundle.member(t, "owner", "Owner", domain.UserRoleMember)
	bundle.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, refusal := bundle.service.ListParties(bundle.ctx, owner)
	assertRefused(t, refusal, "admin_required")
}

func TestListPartiesReturnsEveryPartyWithItsCounts(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	owner := bundle.member(t, "owner", "Owner", domain.UserRoleMember)
	party := bundle.newParty(t, owner, domain.StatusOpen, 3, 1)

	// A second party the administrator has nothing to do with, to prove the list
	// is not limited to the parties the caller takes part in.
	_, inviteHash, tokenErr := authn.NewToken()
	if tokenErr != nil {
		t.Fatalf("building the invite hash: %v", tokenErr)
	}
	if _, err := bundle.client.Party.Create().
		SetName("Another night").
		SetOwnerID(owner.UserID).
		SetStatus(entparty.StatusVOTING).
		SetMaxProposals(5).
		SetMaxVetos(2).
		SetInviteTokenHash(inviteHash).
		SetInviteEnabled(true).
		Save(bundle.ctx); err != nil {
		t.Fatalf("creating the second party: %v", err)
	}

	ownerRow := bundle.ownerParticipant(t, party.ID)
	added := bundle.addProposal(t, party.ID, ownerRow.ID, "Alien", 120)
	bundle.addVeto(t, party.ID, ownerRow.ID, added.ID)

	summaries, refusal := bundle.service.ListParties(bundle.ctx, admin)
	if refusal != nil {
		t.Fatalf("listing the parties: %v", refusal)
	}
	if len(summaries) != 2 {
		t.Fatalf("listed %d parties, want 2", len(summaries))
	}

	// The newest party comes first.
	if summaries[0].Name != "Another night" {
		t.Fatalf("first party is %q, want the newest", summaries[0].Name)
	}

	found := summaries[1]
	if found.ID != party.ID {
		t.Fatalf("listed party %d, want %d", found.ID, party.ID)
	}
	if found.Owner != "Owner" {
		t.Fatalf("owner is %q, want Owner", found.Owner)
	}
	if found.Participants != 1 {
		t.Fatalf("counted %d participants, want 1", found.Participants)
	}
	if found.Proposals != 1 {
		t.Fatalf("counted %d proposals, want 1", found.Proposals)
	}
	if found.Status != domain.StatusOpen {
		t.Fatalf("status is %q, want open", found.Status)
	}
}

func TestGetPartyRefusesAParticipant(t *testing.T) {
	bundle := newBundle(t)
	owner := bundle.member(t, "owner", "Owner", domain.UserRoleMember)
	party := bundle.newParty(t, owner, domain.StatusOpen, 3, 1)

	_, refusal := bundle.service.GetParty(bundle.ctx, owner, party.ID)
	assertRefused(t, refusal, "admin_required")
}

func TestGetPartyReportsAMissingParty(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	_, refusal := bundle.service.GetParty(bundle.ctx, admin, 4321)
	assertRefused(t, refusal, "party_not_found")
}

func TestGetPartyNamesItsPeopleAndMovies(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	owner := bundle.member(t, "owner", "Owner", domain.UserRoleMember)
	party := bundle.newParty(t, owner, domain.StatusVetoing, 3, 1)

	guestIdentity := bundle.guest(t, party.ID, "Mystery guest")
	guestParticipant, err := bundle.client.PartyParticipant.Create().
		SetPartyID(party.ID).
		SetGuestID(guestIdentity.ID).
		SetRole(entparticipant.RoleGUEST).
		Save(bundle.ctx)
	if err != nil {
		t.Fatalf("enrolling the guest: %v", err)
	}

	ownerParticipant := bundle.ownerParticipant(t, party.ID)
	alien := bundle.addProposal(t, party.ID, ownerParticipant.ID, "Alien", 120)
	bundle.addVeto(t, party.ID, guestParticipant.ID, alien.ID)

	detail, refusal := bundle.service.GetParty(bundle.ctx, admin, party.ID)
	if refusal != nil {
		t.Fatalf("reading the party: %v", refusal)
	}

	if detail.Party.ID != party.ID {
		t.Fatalf("read party %d, want %d", detail.Party.ID, party.ID)
	}
	if len(detail.Participants) != 2 {
		t.Fatalf("listed %d participants, want 2", len(detail.Participants))
	}

	byName := map[string]ParticipantView{}
	for _, participant := range detail.Participants {
		byName[participant.Name] = participant
	}
	if ownerView, ok := byName["Owner"]; !ok {
		t.Fatalf("the owner is missing from the participants")
	} else if !ownerView.Member {
		t.Fatalf("the owner should be reported as a member")
	} else if ownerView.Role != domain.PartyRoleOwner {
		t.Fatalf("the owner role is %q, want owner", ownerView.Role)
	}
	if guestView, ok := byName["Mystery guest"]; !ok {
		t.Fatalf("the guest is missing from the participants")
	} else if guestView.Member {
		t.Fatalf("the guest should not be reported as a member")
	} else if guestView.Role != domain.PartyRoleGuest {
		t.Fatalf("the guest role is %q, want guest", guestView.Role)
	}

	if len(detail.Proposals) != 1 {
		t.Fatalf("listed %d proposals, want 1", len(detail.Proposals))
	}
	proposal := detail.Proposals[0]
	if proposal.Title != "Alien" {
		t.Fatalf("proposal title is %q, want Alien", proposal.Title)
	}
	if proposal.Author != "Owner" {
		t.Fatalf("proposal author is %q, want Owner", proposal.Author)
	}
	if proposal.Vetos != 1 {
		t.Fatalf("proposal carries %d vetoes, want 1", proposal.Vetos)
	}
}

func TestListUsersRefusesAnAnonymousCaller(t *testing.T) {
	bundle := newBundle(t)
	bundle.member(t, "member", "Member", domain.UserRoleMember)

	_, refusal := bundle.service.ListUsers(bundle.ctx, anonymous())
	assertRefused(t, refusal, "authentication_required")
}

func TestListUsersRefusesAMember(t *testing.T) {
	bundle := newBundle(t)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)

	_, refusal := bundle.service.ListUsers(bundle.ctx, member)
	assertRefused(t, refusal, "admin_required")
}

func TestListUsersCountsTheOpenSessions(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)

	bundle.openSession(t, admin)
	bundle.openSession(t, member)
	bundle.openSession(t, member)

	summaries, refusal := bundle.service.ListUsers(bundle.ctx, admin)
	if refusal != nil {
		t.Fatalf("listing the member accounts: %v", refusal)
	}
	if len(summaries) != 2 {
		t.Fatalf("listed %d accounts, want 2", len(summaries))
	}

	byName := map[string]UserSummary{}
	for _, summary := range summaries {
		byName[summary.DisplayName] = summary
	}
	if memberView, ok := byName["Member"]; !ok {
		t.Fatalf("the member is missing from the list")
	} else if memberView.Sessions != 2 {
		t.Fatalf("the member holds %d sessions, want 2", memberView.Sessions)
	} else if memberView.Role != domain.UserRoleMember {
		t.Fatalf("the member role is %q, want member", memberView.Role)
	} else if memberView.Local {
		t.Fatalf("the member should not be reported as a local account")
	}
}

func TestSetUserRoleRejectsAnUnknownTier(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)

	_, refusal := bundle.service.SetUserRole(bundle.ctx, admin, member.UserID, domain.UserRole("moderator"))
	assertRefused(t, refusal, "invalid_role")
}

func TestSetUserRoleReportsAMissingAccount(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	_, refusal := bundle.service.SetUserRole(bundle.ctx, admin, 4321, domain.UserRoleAdmin)
	assertRefused(t, refusal, "user_not_found")
}

func TestSetUserRolePromotesAMember(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)

	updated, refusal := bundle.service.SetUserRole(bundle.ctx, admin, member.UserID, domain.UserRoleAdmin)
	if refusal != nil {
		t.Fatalf("promoting the member: %v", refusal)
	}
	if updated.Role != entuser.RoleADMIN {
		t.Fatalf("the tier is %q, want admin", updated.Role)
	}

	stored, err := bundle.client.User.Get(bundle.ctx, member.UserID)
	if err != nil {
		t.Fatalf("reloading the member account: %v", err)
	}
	if stored.Role != entuser.RoleADMIN {
		t.Fatalf("the stored tier is %q, want admin", stored.Role)
	}
}

func TestSetUserRoleRefusesToDemoteTheCaller(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	other := bundle.member(t, "other", "Other", domain.UserRoleAdmin)

	_, refusal := bundle.service.SetUserRole(bundle.ctx, admin, admin.UserID, domain.UserRoleMember)
	assertRefused(t, refusal, "cannot_demote_self")

	// The other administrator is fair game.
	updated, refusal := bundle.service.SetUserRole(bundle.ctx, admin, other.UserID, domain.UserRoleMember)
	if refusal != nil {
		t.Fatalf("demoting the other administrator: %v", refusal)
	}
	if updated.Role != entuser.RoleMEMBER {
		t.Fatalf("the tier is %q, want member", updated.Role)
	}
}

func TestListSessionsReportsASessionWithoutAnAccount(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	// The schema cannot express that exactly one owner is set, so a row carrying
	// neither identifier is reachable and must not break the listing.
	if _, err := bundle.client.Session.Create().
		SetTokenHash("orphan").
		SetExpiresAt(time.Now().Add(time.Hour)).
		Save(bundle.ctx); err != nil {
		t.Fatalf("creating the orphan session: %v", err)
	}

	summaries, refusal := bundle.service.ListSessions(bundle.ctx, admin)
	if refusal != nil {
		t.Fatalf("listing the sessions: %v", refusal)
	}
	if len(summaries) != 1 {
		t.Fatalf("listed %d sessions, want 1", len(summaries))
	}
	if summaries[0].Account != unknownAccount {
		t.Fatalf("account is %q, want the unknown placeholder", summaries[0].Account)
	}
	if summaries[0].Kind != domain.KindAnonymous {
		t.Fatalf("kind is %q, want anonymous", summaries[0].Kind)
	}
}

func TestListSessionsRefusesAMember(t *testing.T) {
	bundle := newBundle(t)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)

	_, refusal := bundle.service.ListSessions(bundle.ctx, member)
	assertRefused(t, refusal, "admin_required")
}

func TestListSessionsNamesBothKindsOfAccount(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)
	owner := bundle.member(t, "owner", "Owner", domain.UserRoleMember)
	party := bundle.newParty(t, owner, domain.StatusOpen, 3, 1)
	guestIdentity := bundle.guest(t, party.ID, "Mystery guest")

	bundle.openSession(t, member)
	bundle.openGuestSession(t, guestIdentity)

	summaries, refusal := bundle.service.ListSessions(bundle.ctx, admin)
	if refusal != nil {
		t.Fatalf("listing the sessions: %v", refusal)
	}
	if len(summaries) != 2 {
		t.Fatalf("listed %d sessions, want 2", len(summaries))
	}

	byAccount := map[string]SessionSummary{}
	for _, summary := range summaries {
		byAccount[summary.Account] = summary
	}

	memberView, ok := byAccount["Member"]
	if !ok {
		t.Fatalf("the member session is missing from the list")
	}
	if memberView.Kind != domain.KindMember {
		t.Fatalf("the kind is %q, want member", memberView.Kind)
	}
	if memberView.IP != "127.0.0.1" {
		t.Fatalf("the address is %q, want 127.0.0.1", memberView.IP)
	}

	guestView, ok := byAccount["Mystery guest"]
	if !ok {
		t.Fatalf("the guest session is missing from the list")
	}
	if guestView.Kind != domain.KindGuest {
		t.Fatalf("the kind is %q, want guest", guestView.Kind)
	}
}

func TestRevokeSessionReportsAMissingSession(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	refusal := bundle.service.RevokeSession(bundle.ctx, admin, 4321)
	assertRefused(t, refusal, "session_not_found")
}

func TestRevokeSessionEndsASessionOfAnotherAccount(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)
	session := bundle.openSession(t, member)

	if refusal := bundle.service.RevokeSession(bundle.ctx, admin, session.ID); refusal != nil {
		t.Fatalf("ending the session: %v", refusal)
	}

	_, err := bundle.client.Session.Get(bundle.ctx, session.ID)
	if err == nil {
		t.Fatalf("the session should be gone")
	}
}

func TestRevokeSessionRefusesAMemberWhoOwnsNobodyElses(t *testing.T) {
	bundle := newBundle(t)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)
	other := bundle.member(t, "other", "Other", domain.UserRoleMember)
	session := bundle.openSession(t, other)

	refusal := bundle.service.RevokeSession(bundle.ctx, member, session.ID)
	assertRefused(t, refusal, "admin_required")
}

func TestRevokeUserSessionsEndsEverySessionOfAnAccount(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)
	bundle.openSession(t, member)
	bundle.openSession(t, member)

	count, refusal := bundle.service.RevokeUserSessions(bundle.ctx, admin, member.UserID)
	if refusal != nil {
		t.Fatalf("ending the sessions: %v", refusal)
	}
	if count != 2 {
		t.Fatalf("ended %d sessions, want 2", count)
	}

	remaining, err := bundle.client.Session.Query().All(bundle.ctx)
	if err != nil {
		t.Fatalf("reloading the sessions: %v", err)
	}
	for _, session := range remaining {
		if session.UserID == member.UserID {
			t.Fatalf("a session of the member survived")
		}
	}
}

func TestRevokeUserSessionsReportsAMissingAccount(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	_, refusal := bundle.service.RevokeUserSessions(bundle.ctx, admin, 4321)
	assertRefused(t, refusal, "user_not_found")
}

func TestRevokeGuestSessionsEndsEverySessionOfAGuest(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)
	owner := bundle.member(t, "owner", "Owner", domain.UserRoleMember)
	party := bundle.newParty(t, owner, domain.StatusOpen, 3, 1)
	guestIdentity := bundle.guest(t, party.ID, "Mystery guest")
	bundle.openGuestSession(t, guestIdentity)

	count, refusal := bundle.service.RevokeGuestSessions(bundle.ctx, admin, guestIdentity.ID)
	if refusal != nil {
		t.Fatalf("ending the guest sessions: %v", refusal)
	}
	if count != 1 {
		t.Fatalf("ended %d sessions, want 1", count)
	}

	// The recovery code would open a new session on demand, so revoking the
	// guest must also make it useless.
	reloaded, err := bundle.client.GuestIdentity.Get(bundle.ctx, guestIdentity.ID)
	if err != nil {
		t.Fatalf("reloading the guest: %v", err)
	}
	if reloaded.RecoveryCodeHash == guestIdentity.RecoveryCodeHash {
		t.Fatal("revoking a guest must invalidate their recovery code")
	}
}

func TestRevokeGuestSessionsReportsAMissingIdentity(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	_, refusal := bundle.service.RevokeGuestSessions(bundle.ctx, admin, 4321)
	assertRefused(t, refusal, "guest_not_found")
}

func TestRevokeAccountSessionsRefuseAMember(t *testing.T) {
	bundle := newBundle(t)
	member := bundle.member(t, "member", "Member", domain.UserRoleMember)

	_, userRefusal := bundle.service.RevokeUserSessions(bundle.ctx, member, member.UserID)
	assertRefused(t, userRefusal, "admin_required")

	_, guestRefusal := bundle.service.RevokeGuestSessions(bundle.ctx, member, 1)
	assertRefused(t, guestRefusal, "admin_required")
}

func TestServiceSurvivesANilLogger(t *testing.T) {
	bundle := newBundle(t)
	admin := bundle.member(t, "admin", "Admin", domain.UserRoleAdmin)

	if _, refusal := bundle.service.ListUsers(bundle.ctx, admin); refusal != nil {
		t.Fatalf("listing the member accounts: %v", refusal)
	}
}
