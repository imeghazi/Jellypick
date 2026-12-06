package guest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entsession "github.com/imeghazi/jellypick/backend/ent/session"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// testBundle carries everything a guest test needs.
type testBundle struct {
	// service is the unit under test.
	service *Service
	// sessionCookie is the name the session cookie is written under.
	sessionCookie string
	// client is the database behind it.
	client *ent.Client
	// ctx is the context every call uses.
	ctx context.Context
	// sequence makes the identifiers generated inside a test unique.
	sequence int
	// name names the test the bundle belongs to.
	name string
}

// newBundle opens a migrated temporary database and builds a guest service over
// it, together with the authentication service it depends on.
func newBundle(t *testing.T) testBundle {
	t.Helper()

	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Database.Driver = config.DriverSQLite
	cfg.Database.URL = "file:" + dir + "/jellypick.db"
	cfg.Database.AutoMigrate = true
	cfg.Session.TTL = time.Hour
	cfg.Session.CookieName = "test_session"

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return testBundle{
		service:       New(client, authn.NewService(client, cfg), authn.ProxyPolicy{}, nil),
		sessionCookie: cfg.Session.CookieName,
		client:        client,
		ctx:           context.Background(),
		name:          t.Name(),
	}
}

// next returns an identifier that is unique within the test.
func (b *testBundle) next() string {
	b.sequence++
	return fmt.Sprintf("%s-%d", b.name, b.sequence)
}

// party creates a party with an invite link and returns it together with the
// plaintext token.
func (b *testBundle) party(t *testing.T, status entparty.Status, inviteEnabled bool) (*ent.Party, string) {
	t.Helper()

	owner, err := b.client.User.Create().
		SetSubject("sub-owner-" + b.next()).
		SetDisplayName("Host").
		SetRole(entuser.RoleMEMBER).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the owner: %v", err)
	}

	token, hash, err := authn.NewToken()
	if err != nil {
		t.Fatalf("generating the invite token: %v", err)
	}

	created, err := b.client.Party.Create().
		SetName("Movie night").
		SetOwnerID(owner.ID).
		SetStatus(status).
		SetMaxProposals(domain.DefaultMaxProposals).
		SetMaxVetos(domain.DefaultMaxVetos).
		SetInviteTokenHash(hash).
		SetInviteEnabled(inviteEnabled).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the party: %v", err)
	}

	if _, err := b.client.PartyParticipant.Create().
		SetPartyID(created.ID).
		SetUserID(owner.ID).
		SetRole(entparticipant.RoleOWNER).
		Save(b.ctx); err != nil {
		t.Fatalf("enrolling the owner: %v", err)
	}
	return created, token
}

// member creates a member account and returns the principal standing for it.
func (b *testBundle) member(t *testing.T, displayName string) authn.Principal {
	t.Helper()

	user, err := b.client.User.Create().
		SetSubject("sub-member-" + b.next()).
		SetDisplayName(displayName).
		SetRole(entuser.RoleMEMBER).
		Save(b.ctx)
	if err != nil {
		t.Fatalf("creating the member account: %v", err)
	}
	return authn.Principal{
		Kind:        domain.KindMember,
		UserID:      user.ID,
		GlobalRole:  domain.UserRoleMember,
		DisplayName: displayName,
	}
}

// anonymous builds the principal of a caller with no session.
func anonymous() authn.Principal {
	return authn.Principal{Kind: domain.KindAnonymous}
}

// join issues a join request and returns the recorder alongside the outcome, so
// a test can inspect the cookies that were written.
func (b *testBundle) join(t *testing.T, principal authn.Principal, input JoinInput,
	device string) (*httptest.ResponseRecorder, Joined, *apierr.Error) {
	t.Helper()

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/parties/join", nil)
	if device != "" {
		req.AddCookie(&http.Cookie{Name: authn.DeviceCookieName, Value: device})
	}

	joined, apiErr := b.service.Join(b.ctx, recorder, req, principal, input)
	return recorder, joined, apiErr
}

// recover issues a recovery request and returns the recorder it wrote to.
func (b *testBundle) recover(t *testing.T, code string) (*httptest.ResponseRecorder, *ent.GuestIdentity, *apierr.Error) {
	t.Helper()

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/guests/recover", nil)
	guest, apiErr := b.service.Recover(b.ctx, recorder, req, code)
	return recorder, guest, apiErr
}

// cookieByName returns the named cookie from a response, or nil.
func cookieByName(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// countSessions counts the sessions belonging to a guest identity.
func (b *testBundle) countSessions(t *testing.T, guestID int) int {
	t.Helper()

	count, err := b.client.Session.Query().
		Where(entsession.GuestIDEQ(guestID)).
		Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the sessions: %v", err)
	}
	return count
}

// countDevices counts the guest device rows.
func (b *testBundle) countDevices(t *testing.T) int {
	t.Helper()

	count, err := b.client.GuestDevice.Query().Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the guest devices: %v", err)
	}
	return count
}

func TestJoinAsGuestCreatesAnIdentityAndReturnsTheRecoveryCode(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	_, joined, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "  Guest  ",
	}, "")
	if apiErr != nil {
		t.Fatalf("Join returned %v", apiErr)
	}

	if joined.Role != domain.PartyRoleGuest {
		t.Errorf("role = %q, want GUEST", joined.Role)
	}
	if joined.Guest == nil {
		t.Fatal("a guest identity must be created")
	}
	if joined.Guest.DisplayName != "Guest" {
		t.Errorf("display name = %q, want the trimmed %q", joined.Guest.DisplayName, "Guest")
	}
	if joined.RecoveryCode == "" {
		t.Fatal("the recovery code must be returned once")
	}
	if joined.Guest.RecoveryCodeHash == joined.RecoveryCode {
		t.Fatal("the plaintext recovery code must not be stored")
	}
	if joined.Participants != 2 {
		t.Errorf("participants = %d, want 2 with the owner", joined.Participants)
	}

	row, err := b.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(party.ID), entparticipant.GuestIDEQ(joined.Guest.ID)).
		Only(b.ctx)
	if err != nil {
		t.Fatalf("loading the participant row: %v", err)
	}
	if row.Role != entparticipant.RoleGUEST {
		t.Errorf("role = %q, want GUEST", row.Role)
	}
}

func TestJoinAsGuestOpensASessionAndWritesTheDeviceCookie(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	recorder, joined, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "")
	if apiErr != nil {
		t.Fatalf("Join returned %v", apiErr)
	}

	sessionCookie := cookieByName(t, recorder, b.sessionCookie)
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatal("a session cookie must be written")
	}
	deviceCookie := cookieByName(t, recorder, authn.DeviceCookieName)
	if deviceCookie == nil || deviceCookie.Value == "" {
		t.Fatal("a device cookie must be written")
	}
	if !deviceCookie.HttpOnly {
		t.Error("the device cookie must be HttpOnly")
	}

	if count := b.countSessions(t, joined.Guest.ID); count != 1 {
		t.Errorf("sessions = %d, want 1", count)
	}
	if count := b.countDevices(t); count != 1 {
		t.Errorf("devices = %d, want 1", count)
	}
}

func TestJoinAsMemberDoesNotCreateAGuestIdentity(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)
	member := b.member(t, "Alice")

	_, joined, apiErr := b.join(t, member, JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Alice",
	}, "")
	if apiErr != nil {
		t.Fatalf("Join returned %v", apiErr)
	}

	if joined.Role != domain.PartyRoleMember {
		t.Errorf("role = %q, want MEMBER", joined.Role)
	}
	if joined.Guest != nil {
		t.Error("a member must not be given a guest identity")
	}
	if joined.RecoveryCode != "" {
		t.Errorf("recovery code = %q, want none for a member", joined.RecoveryCode)
	}

	count, err := b.client.GuestIdentity.Query().Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the guest identities: %v", err)
	}
	if count != 0 {
		t.Errorf("guest identities = %d, want 0", count)
	}
}

func TestJoinRejectsAMissingParty(t *testing.T) {
	b := newBundle(t)

	_, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     4242,
		InviteToken: "anything",
		DisplayName: "Guest",
	}, "")
	if apiErr == nil {
		t.Fatal("Join must refuse a party that does not exist")
	}
	if apiErr.Code != "invalid_invite" {
		t.Errorf("code = %q, want invalid_invite", apiErr.Code)
	}
}

func TestJoinDoesNotRevealADisabledInviteWithoutTheToken(t *testing.T) {
	b := newBundle(t)
	party, _ := b.party(t, entparty.StatusOPEN, false)

	_, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: "wrong-token",
		DisplayName: "Guest",
	}, "")
	if apiErr == nil || apiErr.Code != "invalid_invite" {
		t.Fatalf("error = %v, want invalid_invite", apiErr)
	}
}

func TestJoinRejectsADisabledInvite(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, false)

	_, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "")
	if apiErr == nil {
		t.Fatal("Join must refuse a closed invite link")
	}
	if apiErr.Code != "invite_disabled" {
		t.Errorf("code = %q, want invite_disabled", apiErr.Code)
	}
}

func TestJoinRejectsAWrongInviteToken(t *testing.T) {
	b := newBundle(t)
	party, _ := b.party(t, entparty.StatusOPEN, true)

	_, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: "not-the-token",
		DisplayName: "Guest",
	}, "")
	if apiErr == nil {
		t.Fatal("Join must refuse an unknown invite token")
	}
	if apiErr.Code != "invalid_invite" {
		t.Errorf("code = %q, want invalid_invite", apiErr.Code)
	}
}

func TestJoinRejectsAPartyPastTheProposalStage(t *testing.T) {
	for _, status := range []entparty.Status{
		entparty.StatusVETOING,
		entparty.StatusVOTING,
		entparty.StatusCLOSED,
	} {
		t.Run(string(status), func(t *testing.T) {
			b := newBundle(t)
			party, token := b.party(t, status, true)

			_, _, apiErr := b.join(t, anonymous(), JoinInput{
				PartyID:     party.ID,
				InviteToken: token,
				DisplayName: "Guest",
			}, "")
			if apiErr == nil {
				t.Fatal("Join must refuse a party that has moved on")
			}
			if apiErr.Code != "party_not_open" {
				t.Errorf("code = %q, want party_not_open", apiErr.Code)
			}
		})
	}
}

func TestJoinRejectsADuplicateMember(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)
	member := b.member(t, "Alice")

	input := JoinInput{PartyID: party.ID, InviteToken: token, DisplayName: "Alice"}
	if _, _, apiErr := b.join(t, member, input, ""); apiErr != nil {
		t.Fatalf("the first join returned %v", apiErr)
	}
	_, _, apiErr := b.join(t, member, input, "")
	if apiErr == nil {
		t.Fatal("the second join must be refused")
	}
	if apiErr.Code != "already_a_participant" {
		t.Errorf("code = %q, want already_a_participant", apiErr.Code)
	}

	count, err := b.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(party.ID), entparticipant.UserIDEQ(member.UserID)).
		Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the participant rows: %v", err)
	}
	if count != 1 {
		t.Errorf("participant rows = %d, want 1", count)
	}
}

func TestJoinRejectsADuplicateGuest(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	_, joined, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "")
	if apiErr != nil {
		t.Fatalf("the first join returned %v", apiErr)
	}

	principal := authn.Principal{
		Kind:        domain.KindGuest,
		GuestID:     joined.Guest.ID,
		DisplayName: "Guest",
	}
	_, _, apiErr = b.join(t, principal, JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "")
	if apiErr == nil {
		t.Fatal("a guest already in the party must not join it twice")
	}
	if apiErr.Code != "already_a_participant" {
		t.Errorf("code = %q, want already_a_participant", apiErr.Code)
	}
}

func TestJoinRequiresADisplayName(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	for _, name := range []string{"", "   ", "\t\n"} {
		_, _, apiErr := b.join(t, anonymous(), JoinInput{
			PartyID:     party.ID,
			InviteToken: token,
			DisplayName: name,
		}, "")
		if apiErr == nil {
			t.Fatalf("Join must refuse the display name %q", name)
		}
		if apiErr.Code != "invalid_display_name" {
			t.Errorf("code = %q, want invalid_display_name", apiErr.Code)
		}
	}
}

func TestJoinRejectsAnOverLongDisplayName(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	_, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: strings.Repeat("x", domain.MaxNameLength+1),
	}, "")
	if apiErr == nil {
		t.Fatal("Join must refuse an over-long display name")
	}
	if apiErr.Code != "invalid_display_name" {
		t.Errorf("code = %q, want invalid_display_name", apiErr.Code)
	}
}

func TestJoinReusesTheExistingDevice(t *testing.T) {
	b := newBundle(t)
	first, firstToken := b.party(t, entparty.StatusOPEN, true)
	second, secondToken := b.party(t, entparty.StatusOPEN, true)

	recorder, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     first.ID,
		InviteToken: firstToken,
		DisplayName: "Guest",
	}, "")
	if apiErr != nil {
		t.Fatalf("the first join returned %v", apiErr)
	}
	device := cookieByName(t, recorder, authn.DeviceCookieName)
	if device == nil || device.Value == "" {
		t.Fatal("the first join must issue a device cookie")
	}

	secondRecorder, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     second.ID,
		InviteToken: secondToken,
		DisplayName: "Guest",
	}, device.Value)
	if apiErr != nil {
		t.Fatalf("the second join returned %v", apiErr)
	}
	if cookie := cookieByName(t, secondRecorder, authn.DeviceCookieName); cookie != nil {
		t.Error("a recognised browser must not be issued a second device cookie")
	}

	if count := b.countDevices(t); count != 1 {
		t.Errorf("devices = %d, want the browser to be recognised as the same one", count)
	}
	identities, err := b.client.GuestIdentity.Query().Count(b.ctx)
	if err != nil {
		t.Fatalf("counting the guest identities: %v", err)
	}
	if identities != 2 {
		t.Errorf("guest identities = %d, want one per party", identities)
	}
}

func TestJoinIssuesAFreshDeviceForAForgottenCookie(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	_, _, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "a-cookie-naming-a-device-that-was-deleted")
	if apiErr != nil {
		t.Fatalf("Join returned %v", apiErr)
	}
	if count := b.countDevices(t); count != 1 {
		t.Errorf("devices = %d, want a fresh one to be issued", count)
	}
}

func TestRecoverReopensASession(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	_, joined, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "")
	if apiErr != nil {
		t.Fatalf("Join returned %v", apiErr)
	}

	recorder, guest, apiErr := b.recover(t, joined.RecoveryCode)
	if apiErr != nil {
		t.Fatalf("Recover returned %v", apiErr)
	}
	if guest.ID != joined.Guest.ID {
		t.Errorf("guest id = %d, want %d", guest.ID, joined.Guest.ID)
	}

	cookie := cookieByName(t, recorder, b.sessionCookie)
	if cookie == nil || cookie.Value == "" {
		t.Error("Recover must write a session cookie")
	}
	if count := b.countSessions(t, joined.Guest.ID); count != 2 {
		t.Errorf("sessions = %d, want the original plus the recovered one", count)
	}
}

func TestRecoverNormalizesTheCode(t *testing.T) {
	b := newBundle(t)
	party, token := b.party(t, entparty.StatusOPEN, true)

	_, joined, apiErr := b.join(t, anonymous(), JoinInput{
		PartyID:     party.ID,
		InviteToken: token,
		DisplayName: "Guest",
	}, "")
	if apiErr != nil {
		t.Fatalf("Join returned %v", apiErr)
	}

	typed := "  " + strings.ToLower(strings.ReplaceAll(joined.RecoveryCode, "-", "")) + " "
	_, guest, apiErr := b.recover(t, typed)
	if apiErr != nil {
		t.Fatalf("Recover returned %v for a code typed by hand", apiErr)
	}
	if guest.ID != joined.Guest.ID {
		t.Errorf("guest id = %d, want %d", guest.ID, joined.Guest.ID)
	}
}

func TestRecoverRejectsAnUnknownCode(t *testing.T) {
	b := newBundle(t)

	_, _, apiErr := b.recover(t, "0000-0000-0000-0000")
	if apiErr == nil {
		t.Fatal("Recover must refuse an unknown recovery code")
	}
	if apiErr.Code != "invalid_recovery_code" {
		t.Errorf("code = %q, want invalid_recovery_code", apiErr.Code)
	}
}

func TestRecoverRequiresACode(t *testing.T) {
	b := newBundle(t)

	_, _, apiErr := b.recover(t, "   ")
	if apiErr == nil {
		t.Fatal("Recover must refuse an empty recovery code")
	}
	if apiErr.Code != "recovery_code_required" {
		t.Errorf("code = %q, want recovery_code_required", apiErr.Code)
	}
}
