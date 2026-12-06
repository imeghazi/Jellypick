package authn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// cookieFrom extracts a cookie by name from a recorder.
func cookieFrom(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func TestCookiePolicyAppliesSharedAttributes(t *testing.T) {
	cfg := newTestConfig()
	cfg.Session.CookieSecure = true
	cfg.Session.CookieDomain = "example.com"
	policy := newCookiePolicy(cfg)

	recorder := httptest.NewRecorder()
	policy.setSessionFor(recorder, "token", policy.sessionTTL)

	cookie := cookieFrom(t, recorder, "test_session")
	if cookie == nil {
		t.Fatal("the session cookie was not written")
	}
	if !cookie.HttpOnly {
		t.Fatal("the session cookie must be HttpOnly")
	}
	if !cookie.Secure {
		t.Fatal("the session cookie must be Secure when configured")
	}
	if cookie.Domain != "example.com" {
		t.Fatalf("domain = %q, want the configured one", cookie.Domain)
	}
	if cookie.Path != "/" {
		t.Fatalf("path = %q, want the whole site", cookie.Path)
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("same site = %v, want Lax", cookie.SameSite)
	}
	if cookie.MaxAge != int(time.Hour.Seconds()) {
		t.Fatalf("max age = %d, want the session TTL", cookie.MaxAge)
	}
}

func TestCSRFCookieIsReadableByThePage(t *testing.T) {
	policy := newCookiePolicy(newTestConfig())

	recorder := httptest.NewRecorder()
	policy.setCSRF(recorder, "token")

	cookie := cookieFrom(t, recorder, CSRFCookieName)
	if cookie == nil {
		t.Fatal("the CSRF cookie was not written")
	}
	if cookie.HttpOnly {
		t.Fatal("the CSRF cookie must be readable so the page can echo it back")
	}
}

func TestDeviceCookieOutlivesASession(t *testing.T) {
	policy := newCookiePolicy(newTestConfig())

	recorder := httptest.NewRecorder()
	policy.setDevice(recorder, "device-token")

	cookie := cookieFrom(t, recorder, DeviceCookieName)
	if cookie == nil {
		t.Fatal("the device cookie was not written")
	}
	if !cookie.HttpOnly {
		t.Fatal("the device cookie must be HttpOnly")
	}
	if cookie.MaxAge <= int(time.Hour.Seconds()) {
		t.Fatalf("max age = %d, want the device cookie to outlive a session", cookie.MaxAge)
	}
}

func TestOIDCStateCookieIsShortLived(t *testing.T) {
	policy := newCookiePolicy(newTestConfig())

	recorder := httptest.NewRecorder()
	policy.setOIDCState(recorder, "state-value")

	cookie := cookieFrom(t, recorder, OIDCStateCookieName)
	if cookie == nil {
		t.Fatal("the state cookie was not written")
	}
	if cookie.MaxAge != 300 {
		t.Fatalf("max age = %d, want the five minute window", cookie.MaxAge)
	}
}

func TestClearCredentialsRemovesEveryCookie(t *testing.T) {
	service, client := newTestService(t)
	ctx := context.Background()
	member := createMember(t, client, "sub-cookies", "Cookie Tester")

	recorder := httptest.NewRecorder()
	if _, err := service.OpenSession(ctx, recorder, SessionRequest{UserID: member.ID}); err != nil {
		t.Fatalf("opening the session: %v", err)
	}
	service.EnsureCSRFToken(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	service.cookies.setOIDCState(recorder, "state")

	// Clearing writes expired cookies, which the browser removes.
	cleared := httptest.NewRecorder()
	service.ClearCredentials(cleared)
	for _, name := range []string{"test_session", CSRFCookieName, OIDCStateCookieName} {
		cookie := cookieFrom(t, cleared, name)
		if cookie == nil {
			t.Fatalf("the %q cookie was not cleared", name)
		}
		if cookie.MaxAge >= 0 {
			t.Fatalf("the %q cookie must expire, got max age %d", name, cookie.MaxAge)
		}
	}
}

func TestPrincipalHelpers(t *testing.T) {
	member := Principal{Kind: domain.KindMember, UserID: 7, GlobalRole: domain.UserRoleMember}
	admin := Principal{Kind: domain.KindMember, UserID: 8, GlobalRole: domain.UserRoleAdmin}
	guest := Principal{Kind: domain.KindGuest, GuestID: 9}

	if member.IsMember() != true || member.IsGuest() || member.IsAdmin() {
		t.Fatal("a plain member must report itself correctly")
	}
	if !admin.IsAdmin() {
		t.Fatal("an administrator must report the admin tier")
	}
	if !guest.IsGuest() || guest.IsMember() || guest.IsAdmin() {
		t.Fatal("a guest must not report member properties")
	}

	actor := guest.Actor(domain.PartyRoleGuest)
	if actor.Kind != domain.KindGuest {
		t.Fatalf("actor kind = %v, want a guest", actor.Kind)
	}
	if actor.GuestID != 9 {
		t.Fatalf("actor guest id = %d, want 9", actor.GuestID)
	}
	if actor.PartyRole != domain.PartyRoleGuest {
		t.Fatalf("actor party role = %v, want GUEST", actor.PartyRole)
	}
	if !actor.IsParticipant() {
		t.Fatal("a guest holding a party role is a participant")
	}

	anonymous := anonymousPrincipal()
	if !anonymous.IsAnonymous() || anonymous.IsAuthenticated() {
		t.Fatal("the anonymous principal must report itself correctly")
	}
}

func TestOIDCClientWithoutAProvider(t *testing.T) {
	cfg := newTestConfig()
	cfg.OIDC.Enabled = false

	client, err := NewOIDCClient(context.Background(), cfg)
	if err != nil {
		t.Fatalf("building a disabled provider: %v", err)
	}
	if client != nil {
		t.Fatal("a disabled provider must not be built")
	}

	var missing *OIDCClient
	if missing.Enabled() {
		t.Fatal("a missing provider must report itself as disabled")
	}
	if missing.ProviderName() != "" {
		t.Fatal("a missing provider must have no name")
	}
}

func TestOIDCProviderName(t *testing.T) {
	cfg := newTestConfig()
	cfg.OIDC.ProviderName = "Authelia"

	client := &OIDCClient{cfg: cfg.OIDC}
	if !client.Enabled() {
		t.Fatal("a configured provider must report itself as enabled")
	}
	if client.ProviderName() != "Authelia" {
		t.Fatalf("provider name = %q, want the configured label", client.ProviderName())
	}
}

func TestFirstNonEmptyAndLocalPartOf(t *testing.T) {
	if got := firstNonEmpty("", "  ", "value"); got != "value" {
		t.Fatalf("firstNonEmpty = %q, want the first non blank value", got)
	}
	if got := firstNonEmpty(); got != "" {
		t.Fatalf("firstNonEmpty = %q, want an empty string", got)
	}
	if got := localPartOf("alice@example.com"); got != "alice" {
		t.Fatalf("localPartOf = %q, want the local part", got)
	}
	if got := localPartOf("@example.com"); got != "" {
		t.Fatalf("localPartOf = %q, want an empty string for a missing local part", got)
	}
	if got := localPartOf("not-an-email"); got != "" {
		t.Fatalf("localPartOf = %q, want an empty string without an at sign", got)
	}
}

func TestLocalSubject(t *testing.T) {
	if got := localSubject("  breakglass  "); got != "local:breakglass" {
		t.Fatalf("localSubject = %q, want the trimmed subject", got)
	}
}

func TestWithLoggerRoundTrips(t *testing.T) {
	if LoggerFrom(context.Background()) != nil {
		t.Fatal("a bare context must carry no logger")
	}

	ctx := WithLogger(context.Background(), nil)
	if LoggerFrom(ctx) != nil {
		t.Fatal("a nil logger must not be stored")
	}
}
