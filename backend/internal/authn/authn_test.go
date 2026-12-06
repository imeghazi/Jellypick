package authn

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entsession "github.com/imeghazi/jellypick/backend/ent/session"
	"github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// newTestConfig builds a minimal configuration for the tests, with the session
// cookie pointing at a name that cannot collide with a real deployment.
func newTestConfig() *config.Config {
	return &config.Config{
		Database: config.DatabaseConfig{
			Driver:      config.DriverSQLite,
			URL:         ":memory:",
			AutoMigrate: true,
		},
		Session: config.SessionConfig{
			TTL:        time.Hour,
			CookieName: "test_session",
		},
		OIDC: config.OIDCConfig{
			ProviderName: "Test provider",
		},
	}
}

// newTestService builds an authentication service over a throwaway database.
func newTestService(t *testing.T) (*Service, *ent.Client) {
	t.Helper()

	cfg := newTestConfig()
	cfg.Database.URL = filepath.Join(t.TempDir(), "authn.db")

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return NewService(client, cfg), client
}

// createMember inserts a member account and returns it.
func createMember(t *testing.T, client *ent.Client, subject, displayName string) *ent.User {
	t.Helper()

	member, err := client.User.Create().
		SetSubject(subject).
		SetDisplayName(displayName).
		SetRole(user.RoleMEMBER).
		Save(context.Background())
	if err != nil {
		t.Fatalf("creating the member account: %v", err)
	}
	return member
}

// requestWithCookie builds a request carrying the named cookie.
func requestWithCookie(name, value string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	r.AddCookie(&http.Cookie{Name: name, Value: value})
	return r
}

func TestNewTokenIsUniqueAndHashed(t *testing.T) {
	firstPlain, firstHash, err := NewToken()
	if err != nil {
		t.Fatalf("generating a token: %v", err)
	}
	secondPlain, _, err := NewToken()
	if err != nil {
		t.Fatalf("generating a token: %v", err)
	}

	if firstPlain == secondPlain {
		t.Fatal("two tokens must not collide")
	}
	if firstHash != HashToken(firstPlain) {
		t.Fatal("the hash must be the digest of the plaintext")
	}
	if len(firstHash) != 64 {
		t.Fatalf("the hash must be 64 hexadecimal characters, got %d", len(firstHash))
	}
	if firstHash == firstPlain {
		t.Fatal("the plaintext must never equal the hash")
	}
}

func TestTokensMatch(t *testing.T) {
	if TokensMatch("a", "a") != true {
		t.Fatal("identical secrets must match")
	}
	if TokensMatch("a", "b") {
		t.Fatal("different secrets must not match")
	}
	if TokensMatch("", "a") || TokensMatch("a", "") || TokensMatch("", "") {
		t.Fatal("an empty secret must never match")
	}
}

func TestClientIP(t *testing.T) {
	proxies := []*net.IPNet{{IP: net.ParseIP("10.0.0.0"), Mask: net.CIDRMask(8, 32)}}
	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		policy     ProxyPolicy
		want       string
	}{
		{
			name:       "peer address is used by default",
			remoteAddr: "203.0.113.7:51234",
			forwarded:  "198.51.100.1",
			want:       "203.0.113.7",
		},
		{
			name:       "trusted proxies are skipped from the right",
			remoteAddr: "10.0.0.1:40000",
			forwarded:  "198.51.100.9, 10.0.0.1",
			policy:     ProxyPolicy{Enabled: true, Trusted: proxies},
			want:       "198.51.100.9",
		},
		{
			name:       "forwarded entry without a port",
			remoteAddr: "10.0.0.1:40000",
			forwarded:  "198.51.100.9",
			policy:     ProxyPolicy{Enabled: true},
			want:       "198.51.100.9",
		},
		{
			name:       "a spoofed left-most entry is ignored",
			remoteAddr: "10.0.0.1:40000",
			forwarded:  "192.168.1.10, 198.51.100.9",
			policy:     ProxyPolicy{Enabled: true},
			want:       "198.51.100.9",
		},
		{
			name:       "a spoofed entry is ignored behind listed proxies",
			remoteAddr: "10.0.0.1:40000",
			forwarded:  "192.168.1.10, 198.51.100.9, 10.0.0.2",
			policy:     ProxyPolicy{Enabled: true, Trusted: proxies},
			want:       "198.51.100.9",
		},
		{
			name:       "the header of a peer outside the proxies is ignored",
			remoteAddr: "203.0.113.7:40000",
			forwarded:  "192.168.1.10",
			policy:     ProxyPolicy{Enabled: true, Trusted: proxies},
			want:       "203.0.113.7",
		},
		{
			name:       "an unparseable hop falls back to the peer",
			remoteAddr: "10.0.0.1:40000",
			forwarded:  "192.168.1.10, garbage",
			policy:     ProxyPolicy{Enabled: true},
			want:       "10.0.0.1",
		},
		{
			name:       "peer address without a port",
			remoteAddr: "203.0.113.7",
			want:       "203.0.113.7",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = test.remoteAddr
			if test.forwarded != "" {
				r.Header.Set("X-Forwarded-For", test.forwarded)
			}

			if got := ClientIP(r, test.policy); got != test.want {
				t.Fatalf("ClientIP = %q, want %q", got, test.want)
			}
		})
	}
}

func TestIPInNetworks(t *testing.T) {
	if !IPInNetworks("203.0.113.7", nil) {
		t.Fatal("an empty list must allow every address")
	}
	if IPInNetworks("not-an-ip", []*net.IPNet{{IP: net.ParseIP("203.0.113.0"), Mask: net.CIDRMask(24, 32)}}) {
		t.Fatal("an unparseable address must be rejected")
	}

	network := &net.IPNet{IP: net.ParseIP("198.51.100.0"), Mask: net.CIDRMask(24, 32)}
	if !IPInNetworks("198.51.100.42", []*net.IPNet{network}) {
		t.Fatal("an address inside the network must be allowed")
	}
	if IPInNetworks("203.0.113.7", []*net.IPNet{network}) {
		t.Fatal("an address outside the network must be rejected")
	}
}

func TestSessionLifecycle(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	member := createMember(t, client, "sub-1", "Alice")

	recorder := httptest.NewRecorder()
	session, err := service.OpenSession(ctx, recorder, SessionRequest{
		UserID:    member.ID,
		IP:        "203.0.113.7",
		UserAgent: "test",
	})
	if err != nil {
		t.Fatalf("opening the session: %v", err)
	}

	cookie := recorder.Result().Cookies()
	var found *http.Cookie
	for _, item := range cookie {
		if item.Name == "test_session" {
			found = item
		}
	}
	if found == nil {
		t.Fatal("the session cookie was not written")
	}
	if !found.HttpOnly {
		t.Fatal("the session cookie must be HttpOnly")
	}

	principal, err := service.Authenticate(ctx, requestWithCookie("test_session", found.Value))
	if err != nil {
		t.Fatalf("authenticating: %v", err)
	}
	if principal.Kind != domain.KindMember {
		t.Fatalf("kind = %v, want a member", principal.Kind)
	}
	if principal.UserID != member.ID {
		t.Fatalf("user id = %d, want %d", principal.UserID, member.ID)
	}
	if principal.SessionID != session.ID {
		t.Fatalf("session id = %d, want %d", principal.SessionID, session.ID)
	}

	// The stored row must hold the digest, never the plaintext.
	stored, err := client.Session.Get(ctx, session.ID)
	if err != nil {
		t.Fatalf("reading the session: %v", err)
	}
	if stored.TokenHash == found.Value {
		t.Fatal("the database must not store the plaintext token")
	}
	if stored.TokenHash != HashToken(found.Value) {
		t.Fatal("the stored hash must be the digest of the cookie value")
	}

	if err := service.RevokeSession(ctx, session.ID); err != nil {
		t.Fatalf("revoking the session: %v", err)
	}

	principal, err = service.Authenticate(ctx, requestWithCookie("test_session", found.Value))
	if err != nil {
		t.Fatalf("authenticating after revocation: %v", err)
	}
	if !principal.IsAnonymous() {
		t.Fatal("a revoked session must authenticate as anonymous")
	}
}

func TestOpenSessionRequiresExactlyOnePrincipal(t *testing.T) {
	service, _ := newTestService(t)
	recorder := httptest.NewRecorder()

	if _, err := service.OpenSession(context.Background(), recorder, SessionRequest{}); err == nil {
		t.Fatal("a session with no principal must be rejected")
	}
	if _, err := service.OpenSession(context.Background(), recorder, SessionRequest{UserID: 1, GuestID: 2}); err == nil {
		t.Fatal("a session with both a member and a guest must be rejected")
	}
}

func TestAuthenticateUnknownAndExpiredCookies(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	member := createMember(t, client, "sub-2", "Bob")

	principal, err := service.Authenticate(ctx, httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatalf("authenticating without a cookie: %v", err)
	}
	if !principal.IsAnonymous() {
		t.Fatal("a request without a cookie must be anonymous")
	}

	principal, err = service.Authenticate(ctx, requestWithCookie("test_session", "not-a-real-token"))
	if err != nil {
		t.Fatalf("authenticating with an unknown token: %v", err)
	}
	if !principal.IsAnonymous() {
		t.Fatal("an unknown token must be anonymous")
	}

	plaintext, hash, err := NewToken()
	if err != nil {
		t.Fatalf("generating a token: %v", err)
	}
	expired, err := client.Session.Create().
		SetTokenHash(hash).
		SetExpiresAt(time.Now().Add(-time.Hour)).
		SetUserID(member.ID).
		Save(ctx)
	if err != nil {
		t.Fatalf("creating the expired session: %v", err)
	}

	principal, err = service.Authenticate(ctx, requestWithCookie("test_session", plaintext))
	if err != nil {
		t.Fatalf("authenticating with an expired session: %v", err)
	}
	if !principal.IsAnonymous() {
		t.Fatal("an expired session must be anonymous")
	}

	purged, err := service.PurgeExpired(ctx)
	if err != nil {
		t.Fatalf("purging the expired sessions: %v", err)
	}
	if purged != 1 {
		t.Fatalf("purged %d sessions, want 1", purged)
	}
	if _, err := client.Session.Get(ctx, expired.ID); !ent.IsNotFound(err) {
		t.Fatal("the expired session must be gone")
	}
}

func TestAuthenticateDeletedMemberIsAnonymous(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	member := createMember(t, client, "sub-3", "Carol")

	recorder := httptest.NewRecorder()
	if _, err := service.OpenSession(ctx, recorder, SessionRequest{UserID: member.ID}); err != nil {
		t.Fatalf("opening the session: %v", err)
	}
	token := ""
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "test_session" {
			token = cookie.Value
		}
	}

	if _, err := client.User.Delete().Where(user.IDEQ(member.ID)).Exec(ctx); err != nil {
		t.Fatalf("deleting the member: %v", err)
	}

	principal, err := service.Authenticate(ctx, requestWithCookie("test_session", token))
	if err != nil {
		t.Fatalf("authenticating after the account was deleted: %v", err)
	}
	if !principal.IsAnonymous() {
		t.Fatal("deleting an account must revoke its sessions")
	}
}

func TestRevokeAllForUserAndGuest(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	member := createMember(t, client, "sub-4", "Dave")

	for range 3 {
		if _, err := service.OpenSession(ctx, httptest.NewRecorder(), SessionRequest{UserID: member.ID}); err != nil {
			t.Fatalf("opening the session: %v", err)
		}
	}

	deleted, err := service.RevokeAllForUser(ctx, member.ID)
	if err != nil {
		t.Fatalf("revoking the member sessions: %v", err)
	}
	if deleted != 3 {
		t.Fatalf("revoked %d sessions, want 3", deleted)
	}

	count, err := client.Session.Query().Where(entsession.UserIDEQ(member.ID)).Count(ctx)
	if err != nil {
		t.Fatalf("counting the sessions: %v", err)
	}
	if count != 0 {
		t.Fatalf("%d sessions remain, want 0", count)
	}
}

func TestProvisionMemberAppliesAdminBootstrap(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	service.admin.emails = []string{"admin@example.com"}
	service.admin.subjects = []string{"subject-admin"}

	plain, err := service.ProvisionMember(ctx, Identity{
		Subject:     "subject-plain",
		Email:       "plain@example.com",
		DisplayName: "Plain",
	})
	if err != nil {
		t.Fatalf("provisioning: %v", err)
	}
	if plain.Role != user.RoleMEMBER {
		t.Fatalf("role = %q, want MEMBER", plain.Role)
	}

	unverified, err := service.ProvisionMember(ctx, Identity{
		Subject:     "subject-unverified",
		Email:       "admin@example.com",
		DisplayName: "Unverified email",
	})
	if err != nil {
		t.Fatalf("provisioning: %v", err)
	}
	if unverified.Role != user.RoleMEMBER {
		t.Fatalf("an unverified admin email must not grant the tier, role = %q", unverified.Role)
	}

	byEmail, err := service.ProvisionMember(ctx, Identity{
		Subject:       "subject-email",
		Email:         "Admin@Example.com",
		EmailVerified: true,
		DisplayName:   "By email",
	})
	if err != nil {
		t.Fatalf("provisioning: %v", err)
	}
	if byEmail.Role != user.RoleADMIN {
		t.Fatalf("role = %q, want ADMIN", byEmail.Role)
	}

	bySubject, err := service.ProvisionMember(ctx, Identity{
		Subject: "subject-admin",
		Email:   "other@example.com",
	})
	if err != nil {
		t.Fatalf("provisioning: %v", err)
	}
	if bySubject.Role != user.RoleADMIN {
		t.Fatalf("role = %q, want ADMIN", bySubject.Role)
	}

	// Provisioning twice must not create a second account.
	again, err := service.ProvisionMember(ctx, Identity{
		Subject:     "subject-plain",
		Email:       "plain@example.com",
		DisplayName: "Plain renamed",
	})
	if err != nil {
		t.Fatalf("provisioning again: %v", err)
	}
	if again.ID != plain.ID {
		t.Fatal("provisioning an existing subject must reuse the account")
	}
	if again.DisplayName != "Plain renamed" {
		t.Fatalf("display name = %q, want the refreshed value", again.DisplayName)
	}

	total, err := client.User.Query().Count(ctx)
	if err != nil {
		t.Fatalf("counting the accounts: %v", err)
	}
	if total != 4 {
		t.Fatalf("created %d accounts, want 4", total)
	}
}

func TestProvisionMemberNeverDemotes(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	service.admin.emails = nil

	admin := createMember(t, client, "subject-old-admin", "Old admin")
	if err := admin.Update().SetRole(user.RoleADMIN).Exec(ctx); err != nil {
		t.Fatalf("promoting the account: %v", err)
	}

	refreshed, err := service.ProvisionMember(ctx, Identity{
		Subject:     "subject-old-admin",
		Email:       "old@example.com",
		DisplayName: "Old admin",
	})
	if err != nil {
		t.Fatalf("provisioning: %v", err)
	}
	if refreshed.Role != user.RoleADMIN {
		t.Fatal("the bootstrap must never demote an existing administrator")
	}
}

func TestProvisionMemberRejectsEmptySubject(t *testing.T) {
	service, _ := newTestService(t)
	if _, err := service.ProvisionMember(context.Background(), Identity{}); err == nil {
		t.Fatal("an identity without a subject must be rejected")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("short", 10); got != "short" {
		t.Fatalf("truncate = %q, want the value unchanged", got)
	}
	if got := truncate("0123456789", 4); got != "0123" {
		t.Fatalf("truncate = %q, want the first four runes", got)
	}
}

func TestCheckCSRF(t *testing.T) {
	service, _ := newTestService(t)

	r := httptest.NewRequest(http.MethodPost, "/api/v1/parties", nil)
	if err := service.CheckCSRF(r); err == nil {
		t.Fatal("a request without the cookie must be rejected")
	}

	r.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: "token-value"})
	if err := service.CheckCSRF(r); err == nil {
		t.Fatal("a request without the header must be rejected")
	}

	r.Header.Set(CSRFHeader, "wrong")
	if err := service.CheckCSRF(r); err == nil {
		t.Fatal("a request with a mismatching header must be rejected")
	}

	r.Header.Set(CSRFHeader, "token-value")
	if err := service.CheckCSRF(r); err != nil {
		t.Fatalf("a matching request must be allowed, got %v", err)
	}
}

func TestEnsureCSRFTokenIsIdempotent(t *testing.T) {
	service, _ := newTestService(t)

	recorder := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	service.EnsureCSRFToken(recorder, r)

	first := ""
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == CSRFCookieName {
			first = cookie.Value
		}
	}
	if first == "" {
		t.Fatal("the CSRF cookie was not written")
	}

	// A request that already carries the token must not get a second cookie.
	recorder = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: first})
	service.EnsureCSRFToken(recorder, r)
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == CSRFCookieName {
			t.Fatal("an existing CSRF token must be left alone")
		}
	}
}

func TestIsSafeMethod(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace} {
		if !IsSafeMethod(method) {
			t.Fatalf("%s must be a safe method", method)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if IsSafeMethod(method) {
			t.Fatalf("%s must not be a safe method", method)
		}
	}
}
