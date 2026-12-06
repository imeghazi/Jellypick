package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// withSession attaches a member session cookie to a request.
func (a authTestServer) withSession(t *testing.T, userID int, r *http.Request) *http.Request {
	t.Helper()

	r.AddCookie(a.sessionFor(t, userID))
	return r
}

// patch performs a PATCH request with a JSON body.
func (a authTestServer) patch(path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return a.do(r)
}

// patchAs performs an authenticated, CSRF-protected PATCH request.
func (a authTestServer) patchAs(t *testing.T, userID int, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := a.withSession(t, userID,
		httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	return a.do(a.withCSRF(t, r))
}

// postAs performs an authenticated, CSRF-protected POST request.
func (a authTestServer) postAs(t *testing.T, userID int, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := a.withSession(t, userID, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	return a.do(a.withCSRF(t, r))
}

// getAs performs an authenticated GET request.
func (a authTestServer) getAs(t *testing.T, userID int, path string) *httptest.ResponseRecorder {
	t.Helper()

	return a.do(a.withSession(t, userID, httptest.NewRequest(http.MethodGet, path, nil)))
}

// createParty drives the create endpoint and returns the decoded response.
func (a authTestServer) createParty(t *testing.T, userID int, body string) *httptest.ResponseRecorder {
	t.Helper()

	recorder := a.postAs(t, userID, apiPrefix+"/parties", body)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %q)", recorder.Code, recorder.Body.String())
	}
	return recorder
}

// partyPath builds the path of a party sub-resource.
func partyPath(format string, args ...any) string {
	return apiPrefix + "/parties" + fmt.Sprintf(format, args...)
}

func TestCreatePartyRequiresASignedInCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.post(apiPrefix+"/parties", `{"name":"Strangers"}`)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCreatePartyRequiresACSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-csrf", "Alice", entuser.RoleMEMBER)

	r := server.withSession(t, member.ID,
		httptest.NewRequest(http.MethodPost, apiPrefix+"/parties",
			strings.NewReader(`{"name":"No CSRF"}`)))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCreatePartyReturnsTheInviteTokenOnce(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-create", "Alice", entuser.RoleMEMBER)

	recorder := server.createParty(t, member.ID, `{"name":"Movie night"}`)

	var body createdPartyResponse
	decodeBody(t, recorder, &body)

	if body.Party.Name != "Movie night" {
		t.Errorf("name = %q, want the one sent", body.Party.Name)
	}
	if body.Party.Status != string(domain.StatusOpen) {
		t.Errorf("status = %q, want OPEN", body.Party.Status)
	}
	if body.Party.Role != domain.PartyRoleOwner.String() {
		t.Errorf("role = %q, want OWNER", body.Party.Role)
	}
	if body.Party.Participants != 1 {
		t.Errorf("participants = %d, want 1", body.Party.Participants)
	}
	if body.InviteToken == "" {
		t.Fatal("the invite token must be returned")
	}
	wantURL := server.cfg.Server.PublicBaseURL +
		fmt.Sprintf("/parties/%d/join?token=%s", body.Party.ID, url.QueryEscape(body.InviteToken))
	if body.InviteURL != wantURL {
		t.Errorf("invite url = %q, want %q", body.InviteURL, wantURL)
	}

	stored, err := server.client.Party.Get(context.Background(), body.Party.ID)
	if err != nil {
		t.Fatalf("reloading the party: %v", err)
	}
	if stored.InviteTokenHash == body.InviteToken {
		t.Fatal("the plaintext invite token must not be stored")
	}
	if stored.InviteTokenHash != authn.HashToken(body.InviteToken) {
		t.Error("the stored hash does not match the returned token")
	}
}

func TestCreatePartyRejectsAnEmptyName(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-empty-name", "Alice", entuser.RoleMEMBER)

	recorder := server.postAs(t, member.ID, apiPrefix+"/parties", `{"name":"   "}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_name" {
		t.Errorf("code = %q, want invalid_name", body.Error.Code)
	}
}

func TestCreatePartyRejectsAMalformedBody(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-malformed", "Alice", entuser.RoleMEMBER)

	recorder := server.postAs(t, member.ID, apiPrefix+"/parties", `{not json`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestListPartiesShowsOnlyTheOnesTheCallerTakesPartIn(t *testing.T) {
	server := newAuthTestServer(t, nil)
	alice := server.createMember(t, "sub-list-alice", "Alice", entuser.RoleMEMBER)
	bob := server.createMember(t, "sub-list-bob", "Bob", entuser.RoleMEMBER)

	server.createParty(t, alice.ID, `{"name":"Alice's"}`)
	server.createParty(t, bob.ID, `{"name":"Bob's"}`)

	var body []partyResponse
	decodeBody(t, server.getAs(t, alice.ID, apiPrefix+"/parties"), &body)

	if len(body) != 1 {
		t.Fatalf("got %d parties, want 1", len(body))
	}
	if body[0].Name != "Alice's" {
		t.Errorf("name = %q, want the caller's own party", body[0].Name)
	}
	if body[0].Proposals != 0 {
		t.Errorf("proposals = %d, want it omitted on a list entry", body[0].Proposals)
	}
}

func TestListPartiesShowsEverythingToAnAdmin(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-list-member", "Alice", entuser.RoleMEMBER)
	admin := server.createMember(t, "sub-list-admin", "Root", entuser.RoleADMIN)

	server.createParty(t, member.ID, `{"name":"Managed"}`)

	var body []partyResponse
	decodeBody(t, server.getAs(t, admin.ID, apiPrefix+"/parties"), &body)

	if len(body) != 1 {
		t.Fatalf("an administrator must see every party, got %d", len(body))
	}
	if body[0].Role != domain.PartyRoleNone.String() {
		t.Errorf("role = %q, want NONE for an administrator who did not join", body[0].Role)
	}
}

func TestGetPartyRejectsANonParticipant(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-get-owner", "Alice", entuser.RoleMEMBER)
	outsider := server.createMember(t, "sub-get-outsider", "Bob", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Private"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	recorder := server.getAs(t, outsider.ID, partyPath("/%d", body.Party.ID))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var envelope errorEnvelope
	decodeBody(t, recorder, &envelope)
	if envelope.Error.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found so the party cannot be probed",
			envelope.Error.Code)
	}
}

func TestGetPartyReportsAMissingParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-get-missing", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, partyPath("/%d", 4242))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestGetPartyRejectsAMalformedIdentifier(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-get-badid", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, partyPath("/%s", "not-a-number"))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_party_id" {
		t.Errorf("code = %q, want invalid_party_id", body.Error.Code)
	}
}

func TestGetPartyAllowsAnAdminWhoDidNotJoin(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-get-admin-owner", "Alice", entuser.RoleMEMBER)
	admin := server.createMember(t, "sub-get-admin", "Root", entuser.RoleADMIN)

	created := server.createParty(t, owner.ID, `{"name":"Managed"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	recorder := server.getAs(t, admin.ID, partyPath("/%d", body.Party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var detail partyResponse
	decodeBody(t, recorder, &detail)
	if detail.Role != domain.PartyRoleNone.String() {
		t.Errorf("role = %q, want NONE", detail.Role)
	}
	if detail.Participants != 1 {
		t.Errorf("participants = %d, want 1", detail.Participants)
	}
	if detail.ParticipantID != 0 {
		t.Errorf("participant_id = %d, want 0 for an administrator who did not join",
			detail.ParticipantID)
	}
}

// TestGetPartyReportsTheCallerParticipantRow checks that a participant is told
// which participant row they hold, so the client can tell their own proposals
// apart from everyone else's.
func TestGetPartyReportsTheCallerParticipantRow(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-get-participant-owner", "Alice", entuser.RoleMEMBER)
	member := server.createMember(t, "sub-get-participant", "Bob", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Shared"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	joined := server.postAs(t, member.ID, partyPath("/%d/join", body.Party.ID),
		`{"invite_token":"`+body.InviteToken+`","display_name":"Bob"}`)
	if joined.Code != http.StatusOK {
		t.Fatalf("joining status = %d, want 200 (body %q)", joined.Code, joined.Body.String())
	}

	recorder := server.getAs(t, member.ID, partyPath("/%d", body.Party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var detail partyResponse
	decodeBody(t, recorder, &detail)
	if detail.ParticipantID == 0 {
		t.Fatal("participant_id = 0, want the caller's participant row")
	}

	stored, err := server.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(detail.ID),
			entparticipant.UserIDEQ(member.ID)).
		Only(context.Background())
	if err != nil {
		t.Fatalf("loading the participant row: %v", err)
	}
	if detail.ParticipantID != stored.ID {
		t.Errorf("participant_id = %d, want %d", detail.ParticipantID, stored.ID)
	}
}

func TestUpdatePartyChangesTheSettings(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-update-http", "Alice", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Before"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	recorder := server.patchAs(t, owner.ID, partyPath("/%d", body.Party.ID),
		`{"name":"After","max_proposals":7}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var updated partyResponse
	decodeBody(t, recorder, &updated)
	if updated.Name != "After" {
		t.Errorf("name = %q, want After", updated.Name)
	}
	if updated.MaxProposals != 7 {
		t.Errorf("max proposals = %d, want 7", updated.MaxProposals)
	}
	if updated.MaxVetos != body.Party.MaxVetos {
		t.Errorf("max vetos = %d, want it left alone", updated.MaxVetos)
	}
	if updated.Participants != 1 {
		t.Errorf("participants = %d, want the real count of 1", updated.Participants)
	}
	if updated.Role != domain.PartyRoleOwner.String() {
		t.Errorf("role = %q, want OWNER", updated.Role)
	}
}

func TestUpdatePartyRejectsANonOwner(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-update-owner", "Alice", entuser.RoleMEMBER)
	member := server.createMember(t, "sub-update-member", "Bob", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Private"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	if _, err := server.client.PartyParticipant.Create().
		SetPartyID(body.Party.ID).
		SetUserID(member.ID).
		SetRole(entparticipant.RoleMEMBER).
		Save(context.Background()); err != nil {
		t.Fatalf("enrolling the member: %v", err)
	}

	recorder := server.patchAs(t, member.ID, partyPath("/%d", body.Party.ID), `{"name":"Hijacked"}`)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestAdvancePartyWalksTheLifecycle(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-advance-http", "Alice", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Lifecycle"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	for _, want := range []string{
		string(domain.StatusVetoing),
		string(domain.StatusVoting),
		string(domain.StatusClosed),
	} {
		recorder := server.postAs(t, owner.ID, partyPath("/%d/advance", body.Party.ID), ``)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
		}

		var advanced partyResponse
		decodeBody(t, recorder, &advanced)
		if advanced.Status != want {
			t.Fatalf("status = %q, want %q", advanced.Status, want)
		}
		body.Party.Status = advanced.Status
	}

	var closed partyResponse
	decodeBody(t, server.getAs(t, owner.ID, partyPath("/%d", body.Party.ID)), &closed)
	if closed.ClosedAt == nil {
		t.Error("a closed party must report its closing time")
	}
}

func TestAdvancePartyRefusesANonOwner(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-advance-owner", "Alice", entuser.RoleMEMBER)
	outsider := server.createMember(t, "sub-advance-outsider", "Bob", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Private"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	recorder := server.postAs(t, outsider.ID, partyPath("/%d/advance", body.Party.ID), ``)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestRotateInviteIssuesANewToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-rotate-http", "Alice", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Invite"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	recorder := server.postAs(t, owner.ID, partyPath("/%d/invite/rotate", body.Party.ID), ``)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var rotated inviteResponse
	decodeBody(t, recorder, &rotated)
	if rotated.InviteToken == body.InviteToken {
		t.Error("rotating must issue a different token")
	}
	wantRotatedURL := server.cfg.Server.PublicBaseURL +
		fmt.Sprintf("/parties/%d/join?token=%s", body.Party.ID, url.QueryEscape(rotated.InviteToken))
	if rotated.InviteURL != wantRotatedURL {
		t.Errorf("invite url = %q, want %q", rotated.InviteURL, wantRotatedURL)
	}

	stored, err := server.client.Party.Get(context.Background(), body.Party.ID)
	if err != nil {
		t.Fatalf("reloading the party: %v", err)
	}
	if stored.InviteTokenHash != authn.HashToken(rotated.InviteToken) {
		t.Error("the stored hash must match the rotated token")
	}
	if stored.Status != entparty.StatusOPEN {
		t.Errorf("status = %q, want it untouched", stored.Status)
	}
}

func TestToggleInviteSwitchesTheLink(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-toggle-http", "Alice", entuser.RoleMEMBER)

	created := server.createParty(t, owner.ID, `{"name":"Toggle"}`)
	var body createdPartyResponse
	decodeBody(t, created, &body)

	recorder := server.postAs(t, owner.ID, partyPath("/%d/invite/toggle", body.Party.ID),
		`{"enabled":false}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var disabled partyResponse
	decodeBody(t, recorder, &disabled)
	if disabled.InviteEnabled {
		t.Error("the invite link must be disabled")
	}

	recorder = server.postAs(t, owner.ID, partyPath("/%d/invite/toggle", body.Party.ID),
		`{"enabled":true}`)
	var enabled partyResponse
	decodeBody(t, recorder, &enabled)
	if !enabled.InviteEnabled {
		t.Error("the invite link must be enabled again")
	}
}

func TestPartyRoutesRequireASignedInCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "list", method: http.MethodGet, path: apiPrefix + "/parties"},
		{name: "detail", method: http.MethodGet, path: partyPath("/%d", 1)},
		{name: "update", method: http.MethodPatch, path: partyPath("/%d", 1), body: `{}`},
		{name: "advance", method: http.MethodPost, path: partyPath("/%d/advance", 1)},
		{name: "rotate", method: http.MethodPost, path: partyPath("/%d/invite/rotate", 1)},
		{name: "toggle", method: http.MethodPost, path: partyPath("/%d/invite/toggle", 1), body: `{}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var reader io.Reader
			if test.body != "" {
				reader = strings.NewReader(test.body)
			}

			r := httptest.NewRequest(test.method, test.path, reader)
			if test.body != "" {
				r.Header.Set("Content-Type", "application/json")
			}

			recorder := server.do(r)
			if recorder.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
			}
		})
	}
}
