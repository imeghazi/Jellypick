package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// adminPrefix builds a path under the oversight namespace.
func adminPrefix(suffix string) string {
	return apiPrefix + "/admin" + suffix
}

// adminPartyPath builds the path of one party in the oversight namespace.
func adminPartyPath(partyID int) string {
	return adminPrefix(fmt.Sprintf("/parties/%d", partyID))
}

// adminUserPath builds the path of one member account in the oversight namespace.
func adminUserPath(userID int) string {
	return adminPrefix(fmt.Sprintf("/users/%d", userID))
}

// adminUserSessionsPath builds the path that ends every session of an account.
func adminUserSessionsPath(userID int) string {
	return adminPrefix(fmt.Sprintf("/users/%d/sessions", userID))
}

// adminGuestSessionsPath builds the path that ends every session of a guest.
func adminGuestSessionsPath(guestID int) string {
	return adminPrefix(fmt.Sprintf("/guests/%d/sessions", guestID))
}

// adminSessionPath builds the path of one session in the oversight namespace.
func adminSessionPath(sessionID int) string {
	return adminPrefix(fmt.Sprintf("/sessions/%d", sessionID))
}

// openSessionRow opens a session for a member and returns its row, so a test can
// name the session it wants to revoke.
func openSessionRow(t *testing.T, server authTestServer, userID int) *ent.Session {
	t.Helper()

	session, err := server.auth.OpenSession(context.Background(), httptest.NewRecorder(),
		authn.SessionRequest{UserID: userID, IP: "127.0.0.1", UserAgent: "test"})
	if err != nil {
		t.Fatalf("opening the session: %v", err)
	}
	return session
}

// guestIdentityRow creates a guest identity for a party and returns its row.
func guestIdentityRow(t *testing.T, server authTestServer, partyID int, displayName string) *ent.GuestIdentity {
	t.Helper()

	identity, err := server.client.GuestIdentity.Create().
		SetDisplayName(displayName).
		SetRecoveryCodeHash(authn.HashToken("recovery-code")).
		SetPartyID(partyID).
		Save(context.Background())
	if err != nil {
		t.Fatalf("creating the guest identity: %v", err)
	}
	return identity
}

// adminUser creates a member account and returns the principal standing for it.
func adminUser(t *testing.T, server authTestServer, subject, displayName string, role domain.UserRole) *ent.User {
	t.Helper()
	return server.createMember(t, subject, displayName, entuser.Role(role))
}

func TestAdminListPartiesRefusesAnAnonymousCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.get(adminPrefix("/parties"))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "authentication_required" {
		t.Errorf("code = %q, want authentication_required", body.Error.Code)
	}
}

func TestAdminListPartiesRefusesAMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := adminUser(t, server, "sub-admin-member", "Member", domain.UserRoleMember)

	recorder := server.getAs(t, member.ID, adminPrefix("/parties"))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "admin_required" {
		t.Errorf("code = %q, want admin_required", body.Error.Code)
	}
}

func TestAdminListPartiesShowsAPartyTheCallerDoesNotTakePartIn(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-list", "Admin", domain.UserRoleAdmin)
	owner := adminUser(t, server, "sub-admin-list-owner", "Owner", domain.UserRoleMember)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	recorder := server.getAs(t, admin.ID, adminPrefix("/parties"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []adminPartyResponse
	decodeBody(t, recorder, &body)
	if len(body) != 1 {
		t.Fatalf("listed %d parties, want 1", len(body))
	}
	if body[0].ID != party.ID {
		t.Errorf("listed party %d, want %d", body[0].ID, party.ID)
	}
	if body[0].Owner != "Owner" {
		t.Errorf("owner = %q, want Owner", body[0].Owner)
	}
	if body[0].ClosedAt != nil {
		t.Errorf("an open party must report a null closed_at")
	}
}

func TestAdminGetPartyNamesItsPeopleAndMovies(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-detail", "Admin", domain.UserRoleAdmin)
	owner := adminUser(t, server, "sub-admin-detail-owner", "Owner", domain.UserRoleMember)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")

	if _, err := server.client.Veto.Create().
		SetPartyID(party.ID).
		SetParticipantID(row.ID).
		SetProposalID(movie.ID).
		Save(context.Background()); err != nil {
		t.Fatalf("recording the veto: %v", err)
	}

	recorder := server.getAs(t, admin.ID, adminPartyPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body adminPartyDetailResponse
	decodeBody(t, recorder, &body)
	if body.Party.ID != party.ID {
		t.Errorf("party = %d, want %d", body.Party.ID, party.ID)
	}
	if len(body.Participants) != 1 {
		t.Fatalf("listed %d participants, want 1", len(body.Participants))
	}
	if body.Participants[0].Name != "Owner" {
		t.Errorf("participant = %q, want Owner", body.Participants[0].Name)
	}
	if !body.Participants[0].Member {
		t.Errorf("the owner should be reported as a member")
	}
	if body.Participants[0].Role != domain.PartyRoleOwner {
		t.Errorf("role = %q, want owner", body.Participants[0].Role)
	}
	if len(body.Proposals) != 1 {
		t.Fatalf("listed %d proposals, want 1", len(body.Proposals))
	}
	if body.Proposals[0].Title != "The Matrix" {
		t.Errorf("title = %q, want The Matrix", body.Proposals[0].Title)
	}
	if body.Proposals[0].Vetos != 1 {
		t.Errorf("vetos = %d, want 1", body.Proposals[0].Vetos)
	}
}

func TestAdminGetPartyReportsAMissingParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-missing", "Admin", domain.UserRoleAdmin)

	recorder := server.getAs(t, admin.ID, adminPartyPath(4321))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", body.Error.Code)
	}
}

func TestAdminGetPartyRefusesAMalformedIdentifier(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-bad-id", "Admin", domain.UserRoleAdmin)

	recorder := server.getAs(t, admin.ID, adminPrefix("/parties/not-a-number"))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_party_id" {
		t.Errorf("code = %q, want invalid_party_id", body.Error.Code)
	}
}

func TestAdminListUsersShowsEveryAccount(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-users", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-users-member", "Member", domain.UserRoleMember)
	openSessionRow(t, server, member.ID)

	recorder := server.getAs(t, admin.ID, adminPrefix("/users"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []adminUserResponse
	decodeBody(t, recorder, &body)
	if len(body) != 2 {
		t.Fatalf("listed %d accounts, want 2", len(body))
	}

	for _, user := range body {
		if user.DisplayName == "Member" && user.Sessions != 1 {
			t.Errorf("the member holds %d sessions, want 1", user.Sessions)
		}
	}
}

func TestAdminUpdateUserPromotesAMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-promote", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-promote-member", "Member", domain.UserRoleMember)

	recorder := server.patchAs(t, admin.ID, adminUserPath(member.ID), `{"role":"ADMIN"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body adminUserResponse
	decodeBody(t, recorder, &body)
	if body.Role != domain.UserRoleAdmin {
		t.Errorf("role = %q, want admin", body.Role)
	}

	stored, err := server.client.User.Get(context.Background(), member.ID)
	if err != nil {
		t.Fatalf("reloading the member account: %v", err)
	}
	if stored.Role != entuser.RoleADMIN {
		t.Errorf("the stored tier is %q, want admin", stored.Role)
	}
}

func TestAdminUpdateUserRefusesAnUnknownTier(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-bad-role", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-bad-role-member", "Member", domain.UserRoleMember)

	recorder := server.patchAs(t, admin.ID, adminUserPath(member.ID), `{"role":"moderator"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_role" {
		t.Errorf("code = %q, want invalid_role", body.Error.Code)
	}
}

func TestAdminUpdateUserRefusesToDemoteTheCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-self", "Admin", domain.UserRoleAdmin)

	recorder := server.patchAs(t, admin.ID, adminUserPath(admin.ID), `{"role":"MEMBER"}`)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "cannot_demote_self" {
		t.Errorf("code = %q, want cannot_demote_self", body.Error.Code)
	}
}

func TestAdminUpdateUserReportsAMissingAccount(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-missing-user", "Admin", domain.UserRoleAdmin)

	recorder := server.patchAs(t, admin.ID, adminUserPath(4321), `{"role":"ADMIN"}`)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "user_not_found" {
		t.Errorf("code = %q, want user_not_found", body.Error.Code)
	}
}

func TestAdminUpdateUserRefusesAMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-refuse", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-refuse-member", "Member", domain.UserRoleMember)

	recorder := server.patchAs(t, member.ID, adminUserPath(admin.ID), `{"role":"MEMBER"}`)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestAdminUpdateUserRefusesAMissingCSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-csrf", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-csrf-member", "Member", domain.UserRoleMember)

	r := server.withSession(t, admin.ID,
		httptest.NewRequest(http.MethodPatch, adminUserPath(member.ID), nil))
	r.Header.Set("Content-Type", "application/json")
	recorder := server.do(r)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestAdminListSessionsNamesBothKindsOfAccount(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-sessions", "Admin", domain.UserRoleAdmin)
	owner := adminUser(t, server, "sub-admin-sessions-owner", "Owner", domain.UserRoleMember)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	openSessionRow(t, server, owner.ID)
	identity := guestIdentityRow(t, server, party.ID, "Mystery guest")
	if _, err := server.auth.OpenSession(context.Background(), httptest.NewRecorder(),
		authn.SessionRequest{GuestID: identity.ID}); err != nil {
		t.Fatalf("opening the guest session: %v", err)
	}

	// The administrator reads the list through its own session, so the listing
	// carries one more session than the two it is about.
	recorder := server.getAs(t, admin.ID, adminPrefix("/sessions"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []adminSessionResponse
	decodeBody(t, recorder, &body)
	if len(body) < 2 {
		t.Fatalf("listed %d sessions, want at least 2", len(body))
	}

	kinds := map[string]string{}
	for _, session := range body {
		kinds[session.Account] = session.Kind
	}
	if kinds["Owner"] != domain.KindMember.String() {
		t.Errorf("the owner session kind = %q, want member", kinds["Owner"])
	}
	if kinds["Mystery guest"] != domain.KindGuest.String() {
		t.Errorf("the guest session kind = %q, want guest", kinds["Mystery guest"])
	}
}

func TestAdminRevokeSessionEndsASessionOfAnotherAccount(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-revoke-member", "Member", domain.UserRoleMember)
	session := openSessionRow(t, server, member.ID)

	recorder := server.deleteAs(t, admin.ID, adminSessionPath(session.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body revokeResponse
	decodeBody(t, recorder, &body)
	if body.Revoked != 1 {
		t.Errorf("revoked = %d, want 1", body.Revoked)
	}

	if _, err := server.client.Session.Get(context.Background(), session.ID); err == nil {
		t.Error("the session should be gone")
	}
}

func TestAdminRevokeSessionReportsAMissingSession(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke-missing", "Admin", domain.UserRoleAdmin)

	recorder := server.deleteAs(t, admin.ID, adminSessionPath(4321))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "session_not_found" {
		t.Errorf("code = %q, want session_not_found", body.Error.Code)
	}
}

func TestAdminRevokeSessionRefusesAMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke-refuse", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-revoke-refuse-member", "Member", domain.UserRoleMember)
	session := openSessionRow(t, server, admin.ID)

	recorder := server.deleteAs(t, member.ID, adminSessionPath(session.ID))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestAdminRevokeUserSessionsEndsEverySessionOfAnAccount(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke-all", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-revoke-all-member", "Member", domain.UserRoleMember)
	openSessionRow(t, server, member.ID)
	openSessionRow(t, server, member.ID)

	recorder := server.deleteAs(t, admin.ID, adminUserSessionsPath(member.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body revokeResponse
	decodeBody(t, recorder, &body)
	if body.Revoked != 2 {
		t.Errorf("revoked = %d, want 2", body.Revoked)
	}

	remaining, err := server.client.Session.Query().All(context.Background())
	if err != nil {
		t.Fatalf("reloading the sessions: %v", err)
	}
	for _, session := range remaining {
		if session.UserID == member.ID {
			t.Error("a session of the member survived")
		}
	}
}

func TestAdminRevokeUserSessionsReportsAMissingAccount(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke-all-missing", "Admin", domain.UserRoleAdmin)

	recorder := server.deleteAs(t, admin.ID, adminUserSessionsPath(4321))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestAdminRevokeGuestSessionsEndsEverySessionOfAGuest(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke-guest", "Admin", domain.UserRoleAdmin)
	owner := adminUser(t, server, "sub-admin-revoke-guest-owner", "Owner", domain.UserRoleMember)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	identity := guestIdentityRow(t, server, party.ID, "Mystery guest")

	if _, err := server.auth.OpenSession(context.Background(), httptest.NewRecorder(),
		authn.SessionRequest{GuestID: identity.ID}); err != nil {
		t.Fatalf("opening the guest session: %v", err)
	}

	recorder := server.deleteAs(t, admin.ID, adminGuestSessionsPath(identity.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body revokeResponse
	decodeBody(t, recorder, &body)
	if body.Revoked != 1 {
		t.Errorf("revoked = %d, want 1", body.Revoked)
	}
}

func TestAdminRevokeGuestSessionsReportsAMissingIdentity(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-revoke-guest-missing", "Admin", domain.UserRoleAdmin)

	recorder := server.deleteAs(t, admin.ID, adminGuestSessionsPath(4321))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestAdminRoutesRefuseAMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-plain", "Admin", domain.UserRoleAdmin)
	member := adminUser(t, server, "sub-admin-plain-member", "Member", domain.UserRoleMember)

	// A session of its own, so the revocation targets an account the caller does
	// not own rather than one an earlier request happened to open.
	adminSession := openSessionRow(t, server, admin.ID)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "list parties", method: http.MethodGet, path: adminPrefix("/parties")},
		{name: "list users", method: http.MethodGet, path: adminPrefix("/users")},
		{name: "list sessions", method: http.MethodGet, path: adminPrefix("/sessions")},
		{name: "update user", method: http.MethodPatch, path: adminUserPath(admin.ID), body: `{"role":"MEMBER"}`},
		{name: "revoke session", method: http.MethodDelete, path: adminSessionPath(adminSession.ID)},
		{name: "revoke user sessions", method: http.MethodDelete, path: adminUserSessionsPath(member.ID)},
		{name: "revoke guest sessions", method: http.MethodDelete, path: adminGuestSessionsPath(1)},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var recorder *httptest.ResponseRecorder
			switch testCase.method {
			case http.MethodGet:
				recorder = server.getAs(t, member.ID, testCase.path)
			case http.MethodPatch:
				recorder = server.patchAs(t, member.ID, testCase.path, testCase.body)
			case http.MethodDelete:
				recorder = server.deleteAs(t, member.ID, testCase.path)
			}

			if recorder.Code != http.StatusForbidden {
				t.Errorf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestAdminPartyClosedAtIsReported(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-closed", "Admin", domain.UserRoleAdmin)
	owner := adminUser(t, server, "sub-admin-closed-owner", "Owner", domain.UserRoleMember)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	setPartyStatus(t, server, party.ID, "CLOSED")

	closedAt := time.Now().UTC().Truncate(time.Second)
	if _, err := server.client.Party.UpdateOneID(party.ID).
		SetClosedAt(closedAt).
		Save(context.Background()); err != nil {
		t.Fatalf("closing the party: %v", err)
	}

	recorder := server.getAs(t, admin.ID, adminPrefix("/parties"))
	var body []adminPartyResponse
	decodeBody(t, recorder, &body)
	if len(body) != 1 {
		t.Fatalf("listed %d parties, want 1", len(body))
	}
	if body[0].ClosedAt == nil {
		t.Fatal("a closed party must report its closed_at")
	}
	if !body[0].ClosedAt.Equal(closedAt) {
		t.Errorf("closed_at = %v, want %v", body[0].ClosedAt, closedAt)
	}
}

func TestAdminParticipantRowIsUsedForTheAuthor(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := adminUser(t, server, "sub-admin-author", "Admin", domain.UserRoleAdmin)
	owner := adminUser(t, server, "sub-admin-author-owner", "Owner", domain.UserRoleMember)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)

	if row.PartyID != party.ID {
		t.Fatalf("participant belongs to party %d, want %d", row.PartyID, party.ID)
	}
	if row.Role != entparticipant.RoleOWNER {
		t.Errorf("role = %q, want owner", row.Role)
	}

	addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	recorder := server.getAs(t, admin.ID, adminPartyPath(party.ID))
	var body adminPartyDetailResponse
	decodeBody(t, recorder, &body)
	if len(body.Proposals) != 1 {
		t.Fatalf("listed %d proposals, want 1", len(body.Proposals))
	}
	if body.Proposals[0].Author != "Owner" {
		t.Errorf("author = %q, want Owner", body.Proposals[0].Author)
	}
}
