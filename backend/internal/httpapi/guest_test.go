package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// postAnonymous performs a CSRF-protected POST from a browser with no session,
// which is the only way an invite link can be followed.
func (a authTestServer) postAnonymous(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return a.do(a.withCSRF(t, r))
}

// joinBody builds the body of a join request.
func joinBody(inviteToken, displayName string) string {
	return fmt.Sprintf(`{"invite_token":%q,"display_name":%q}`, inviteToken, displayName)
}

// partyWithInvite creates a party owned by a fresh member and returns it
// together with the plaintext invite token.
func (a authTestServer) partyWithInvite(t *testing.T, status entparty.Status,
	inviteEnabled bool) (*ent.Party, string) {
	t.Helper()

	owner := a.createMember(t, "sub-owner-"+t.Name(), "Host", entuser.RoleMEMBER)

	token, hash, err := authn.NewToken()
	if err != nil {
		t.Fatalf("generating the invite token: %v", err)
	}

	created, err := a.client.Party.Create().
		SetName("Movie night").
		SetOwnerID(owner.ID).
		SetStatus(status).
		SetMaxProposals(domain.DefaultMaxProposals).
		SetMaxVetos(domain.DefaultMaxVetos).
		SetInviteTokenHash(hash).
		SetInviteEnabled(inviteEnabled).
		Save(context.Background())
	if err != nil {
		t.Fatalf("creating the party: %v", err)
	}

	if _, err := a.client.PartyParticipant.Create().
		SetPartyID(created.ID).
		SetUserID(owner.ID).
		SetRole(entparticipant.RoleOWNER).
		Save(context.Background()); err != nil {
		t.Fatalf("enrolling the owner: %v", err)
	}
	return created, token
}

func TestJoinPartyAsAGuestReturnsTheRecoveryCodeOnce(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	recorder := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "Guest"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body joinedResponse
	decodeBody(t, recorder, &body)

	if body.Role != string(domain.PartyRoleGuest) {
		t.Errorf("role = %q, want GUEST", body.Role)
	}
	if body.RecoveryCode == "" {
		t.Fatal("the recovery code must be returned once")
	}
	if body.Party.ID != party.ID {
		t.Errorf("party id = %d, want %d", body.Party.ID, party.ID)
	}
	if body.Party.Participants != 2 {
		t.Errorf("participants = %d, want 2 with the owner", body.Party.Participants)
	}
	if body.Party.Role != string(domain.PartyRoleGuest) {
		t.Errorf("party role = %q, want GUEST", body.Party.Role)
	}

	count, err := server.client.GuestIdentity.Query().Count(context.Background())
	if err != nil {
		t.Fatalf("counting the guest identities: %v", err)
	}
	if count != 1 {
		t.Errorf("guest identities = %d, want 1", count)
	}
}

func TestJoinPartyWritesTheSessionAndDeviceCookies(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	recorder := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "Guest"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	session := cookieByName(t, recorder, server.cfg.Session.CookieName)
	if session == nil || session.Value == "" {
		t.Fatal("a session cookie must be written")
	}
	device := cookieByName(t, recorder, authn.DeviceCookieName)
	if device == nil || device.Value == "" {
		t.Fatal("a device cookie must be written")
	}
	if !device.HttpOnly {
		t.Error("the device cookie must be HttpOnly")
	}
}

func TestJoinPartyRequiresACSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	r := httptest.NewRequest(http.MethodPost, partyPath("/%d/join", party.ID),
		strings.NewReader(joinBody(token, "Guest")))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestJoinPartyRejectsAWrongInviteToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)

	recorder := server.postAnonymous(t, partyPath("/%d/join", party.ID),
		joinBody("not-the-token", "Guest"))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_invite" {
		t.Errorf("code = %q, want invalid_invite", body.Error.Code)
	}
}

func TestJoinPartyRejectsADisabledInvite(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, false)

	recorder := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "Guest"))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invite_disabled" {
		t.Errorf("code = %q, want invite_disabled", body.Error.Code)
	}
}

func TestJoinPartyRejectsAMissingParty(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.postAnonymous(t, partyPath("/%d/join", 4242),
		joinBody("anything", "Guest"))
	// A missing party answers exactly like a wrong token, so identifiers
	// cannot be probed through the join route.
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_invite" {
		t.Errorf("code = %q, want invalid_invite", body.Error.Code)
	}
}

func TestJoinPartyRejectsAnInvalidPartyID(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.postAnonymous(t, partyPath("/%s/join", "not-a-number"),
		joinBody("anything", "Guest"))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestJoinPartyRejectsAPartyPastTheProposalStage(t *testing.T) {
	for _, status := range []entparty.Status{
		entparty.StatusVETOING,
		entparty.StatusVOTING,
		entparty.StatusCLOSED,
	} {
		t.Run(string(status), func(t *testing.T) {
			server := newAuthTestServer(t, nil)
			party, token := server.partyWithInvite(t, status, true)

			recorder := server.postAnonymous(t, partyPath("/%d/join", party.ID),
				joinBody(token, "Guest"))
			if recorder.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409 (body %q)", recorder.Code, recorder.Body.String())
			}

			var body errorEnvelope
			decodeBody(t, recorder, &body)
			if body.Error.Code != "party_not_open" {
				t.Errorf("code = %q, want party_not_open", body.Error.Code)
			}
		})
	}
}

func TestJoinPartyAsAMemberDoesNotReturnARecoveryCode(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)
	member := server.createMember(t, "sub-joiner", "Alice", entuser.RoleMEMBER)

	recorder := server.postAs(t, member.ID, partyPath("/%d/join", party.ID),
		joinBody(token, "Alice"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body joinedResponse
	decodeBody(t, recorder, &body)

	if body.Role != string(domain.PartyRoleMember) {
		t.Errorf("role = %q, want MEMBER", body.Role)
	}
	if body.RecoveryCode != "" {
		t.Errorf("recovery code = %q, want none for a member", body.RecoveryCode)
	}

	count, err := server.client.GuestIdentity.Query().Count(context.Background())
	if err != nil {
		t.Fatalf("counting the guest identities: %v", err)
	}
	if count != 0 {
		t.Errorf("guest identities = %d, want 0", count)
	}
}

func TestJoinPartyRejectsADuplicateMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)
	member := server.createMember(t, "sub-twice", "Alice", entuser.RoleMEMBER)

	body := joinBody(token, "Alice")
	first := server.postAs(t, member.ID, partyPath("/%d/join", party.ID), body)
	if first.Code != http.StatusOK {
		t.Fatalf("the first join returned %d (body %q)", first.Code, first.Body.String())
	}

	second := server.postAs(t, member.ID, partyPath("/%d/join", party.ID), body)
	if second.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", second.Code, second.Body.String())
	}

	var envelope errorEnvelope
	decodeBody(t, second, &envelope)
	if envelope.Error.Code != "already_a_participant" {
		t.Errorf("code = %q, want already_a_participant", envelope.Error.Code)
	}
}

func TestJoinPartyRequiresADisplayName(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	recorder := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "   "))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_display_name" {
		t.Errorf("code = %q, want invalid_display_name", body.Error.Code)
	}
}

func TestRecoverGuestReopensASession(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	joined := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "Guest"))
	if joined.Code != http.StatusOK {
		t.Fatalf("the join returned %d (body %q)", joined.Code, joined.Body.String())
	}
	var before joinedResponse
	decodeBody(t, joined, &before)

	recorder := server.postAnonymous(t, apiPrefix+"/guests/recover",
		fmt.Sprintf(`{"recovery_code":%q}`, before.RecoveryCode))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body joinedResponse
	decodeBody(t, recorder, &body)

	if body.Party.ID != party.ID {
		t.Errorf("party id = %d, want %d", body.Party.ID, party.ID)
	}
	if body.Role != string(domain.PartyRoleGuest) {
		t.Errorf("role = %q, want GUEST", body.Role)
	}
	if body.RecoveryCode != "" {
		t.Error("a recovery must not hand out a second recovery code")
	}

	cookie := cookieByName(t, recorder, server.cfg.Session.CookieName)
	if cookie == nil || cookie.Value == "" {
		t.Error("a session cookie must be written")
	}
}

func TestRecoverGuestNormalizesTheCode(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	joined := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "Guest"))
	var before joinedResponse
	decodeBody(t, joined, &before)

	typed := strings.ToLower(strings.ReplaceAll(before.RecoveryCode, "-", ""))
	recorder := server.postAnonymous(t, apiPrefix+"/guests/recover",
		fmt.Sprintf(`{"recovery_code":%q}`, typed))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestRecoverGuestRejectsAnUnknownCode(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.postAnonymous(t, apiPrefix+"/guests/recover",
		`{"recovery_code":"0000-0000-0000-0000"}`)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_recovery_code" {
		t.Errorf("code = %q, want invalid_recovery_code", body.Error.Code)
	}
}

func TestRecoverGuestRequiresACode(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.postAnonymous(t, apiPrefix+"/guests/recover", `{"recovery_code":"  "}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "recovery_code_required" {
		t.Errorf("code = %q, want recovery_code_required", body.Error.Code)
	}
}

func TestRecoverGuestRequiresACSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)

	r := httptest.NewRequest(http.MethodPost, apiPrefix+"/guests/recover",
		strings.NewReader(`{"recovery_code":"0000-0000-0000-0000"}`))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestGuestSessionAuthenticatesAfterRecovery(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	joined := server.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, "Guest"))
	var before joinedResponse
	decodeBody(t, joined, &before)

	recovered := server.postAnonymous(t, apiPrefix+"/guests/recover",
		fmt.Sprintf(`{"recovery_code":%q}`, before.RecoveryCode))
	cookie := cookieByName(t, recovered, server.cfg.Session.CookieName)
	if cookie == nil {
		t.Fatal("the recovery must write a session cookie")
	}

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/me", nil)
	r.AddCookie(cookie)
	me := server.do(r)
	if me.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", me.Code, me.Body.String())
	}

	var body map[string]any
	decodeBody(t, me, &body)
	if body["kind"] != domain.KindGuest.String() {
		t.Errorf("kind = %v, want GUEST", body["kind"])
	}
}
