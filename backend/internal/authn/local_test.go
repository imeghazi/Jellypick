package authn

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	entlocalcredential "github.com/imeghazi/jellypick/backend/ent/localcredential"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// newTestLocalAuth builds a break-glass login over a throwaway database.
func newTestLocalAuth(t *testing.T, mutate func(*config.LocalAuthConfig)) *LocalAuth {
	t.Helper()

	service, _ := newTestService(t)
	cfg := newTestConfig()
	cfg.LocalAuth = config.LocalAuthConfig{
		Enabled:    true,
		Username:   "breakglass",
		Password:   "correct-horse-battery",
		RateLimit:  3,
		RateWindow: time.Minute,
		AllowedCIDRs: []*net.IPNet{
			{IP: net.ParseIP("203.0.113.0").To4(), Mask: net.CIDRMask(24, 32)},
			{IP: net.ParseIP("198.51.100.0").To4(), Mask: net.CIDRMask(24, 32)},
		},
	}
	if mutate != nil {
		mutate(&cfg.LocalAuth)
	}

	return NewLocalAuth(service, cfg)
}

// loginRequest builds a sign-in request from a client address.
func loginRequest(address string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/local/login", nil)
	r.RemoteAddr = address + ":51234"
	return r
}

// signIn attempts a break-glass sign-in and returns the resulting error.
func signIn(local *LocalAuth, address, username, password string) error {
	_, err := local.Authenticate(context.Background(), httptest.NewRecorder(),
		loginRequest(address), username, password)
	return err
}

func TestLocalAuthDisabled(t *testing.T) {
	local := newTestLocalAuth(t, func(cfg *config.LocalAuthConfig) {
		cfg.Enabled = false
	})

	if local.Enabled() {
		t.Fatal("the login must report itself as disabled")
	}

	err := signIn(local, "203.0.113.7", "breakglass", "correct-horse-battery")
	if err == nil {
		t.Fatal("a disabled login must refuse every attempt")
	}
}

func TestLocalAuthNetworkRestriction(t *testing.T) {
	allowed := &net.IPNet{IP: net.ParseIP("198.51.100.0"), Mask: net.CIDRMask(24, 32)}
	local := newTestLocalAuth(t, func(cfg *config.LocalAuthConfig) {
		cfg.AllowedCIDRs = []*net.IPNet{allowed}
	})

	err := signIn(local, "203.0.113.7", "breakglass", "correct-horse-battery")
	if err == nil {
		t.Fatal("an address outside the allowlist must be rejected")
	}
	if got := apierr.FromError(err).Code; got != "network_not_allowed" {
		t.Fatalf("code = %q, want network_not_allowed", got)
	}
	if status := apierr.FromError(err).Kind.Status(); status != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", status)
	}

	// The same attempt from an allowed network must reach the credential check.
	err = signIn(local, "198.51.100.7", "breakglass", "wrong-password")
	if got := apierr.FromError(err).Code; got != "invalid_credentials" {
		t.Fatalf("code = %q, want invalid_credentials", got)
	}
}

func TestLocalAuthRejectsUnparseableRemoteAddress(t *testing.T) {
	allowed := &net.IPNet{IP: net.ParseIP("198.51.100.0"), Mask: net.CIDRMask(24, 32)}
	local := newTestLocalAuth(t, func(cfg *config.LocalAuthConfig) {
		cfg.AllowedCIDRs = []*net.IPNet{allowed}
	})

	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/local/login", nil)
	r.RemoteAddr = "not-an-address"

	_, err := local.Authenticate(context.Background(), httptest.NewRecorder(),
		r, "breakglass", "correct-horse-battery")
	if err == nil {
		t.Fatal("an unparseable address must be rejected by the network policy")
	}
}

func TestLocalAuthUsesTrustedProxyAddress(t *testing.T) {
	service, _ := newTestService(t)
	cfg := newTestConfig()
	cfg.Server.TrustProxy = true
	cfg.LocalAuth = config.LocalAuthConfig{
		Enabled:      true,
		Username:     "breakglass",
		Password:     "correct-horse-battery",
		RateLimit:    5,
		RateWindow:   time.Minute,
		AllowedCIDRs: []*net.IPNet{{IP: net.ParseIP("198.51.100.0"), Mask: net.CIDRMask(24, 32)}},
	}
	local := NewLocalAuth(service, cfg)

	r := loginRequest("10.0.0.1")
	r.Header.Set("X-Forwarded-For", "198.51.100.9")

	_, err := local.Authenticate(context.Background(), httptest.NewRecorder(),
		r, "breakglass", "wrong-password")
	if err == nil {
		t.Fatal("a wrong password must still be rejected")
	}
	if got := apierr.FromError(err).Code; got == "network_not_allowed" {
		t.Fatal("the forwarded address must be used when the proxy is trusted")
	}
}

func TestLocalAuthWrongCredentialsAreIndistinguishable(t *testing.T) {
	local := newTestLocalAuth(t, nil)

	unknownUser := signIn(local, "203.0.113.7", "nobody", "correct-horse-battery")
	wrongPassword := signIn(local, "203.0.113.8", "breakglass", "wrong-password")

	if unknownUser == nil || wrongPassword == nil {
		t.Fatal("both attempts must be rejected")
	}
	if apierr.FromError(unknownUser).Code != apierr.FromError(wrongPassword).Code ||
		apierr.FromError(unknownUser).Message != apierr.FromError(wrongPassword).Message {
		t.Fatal("the error must not reveal whether the username or the password was wrong")
	}
}

func TestLocalAuthRateLimit(t *testing.T) {
	local := newTestLocalAuth(t, nil)

	for range 3 {
		err := signIn(local, "203.0.113.7", "breakglass", "wrong-password")
		if got := apierr.FromError(err).Code; got != "invalid_credentials" {
			t.Fatalf("attempt inside the limit returned %q, want invalid_credentials", got)
		}
	}

	err := signIn(local, "203.0.113.7", "breakglass", "wrong-password")
	if got := apierr.FromError(err).Code; got != "too_many_attempts" {
		t.Fatalf("code = %q, want too_many_attempts", got)
	}
	if status := apierr.FromError(err).Kind.Status(); status != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", status)
	}

	// A different address has its own counter.
	err = signIn(local, "203.0.113.99", "breakglass", "wrong-password")
	if got := apierr.FromError(err).Code; got != "invalid_credentials" {
		t.Fatalf("another address returned %q, want invalid_credentials", got)
	}
}

func TestLocalAuthAllowIsConcurrencySafe(t *testing.T) {
	local := newTestLocalAuth(t, nil)

	const workers = 64
	const limit = 3

	var mutex sync.Mutex
	allowed := 0
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if local.allow("203.0.113.7") {
				mutex.Lock()
				allowed++
				mutex.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowed != limit {
		t.Fatalf("%d attempts were allowed, want exactly the limit of %d", allowed, limit)
	}
}

func TestLocalAuthPruneAttempts(t *testing.T) {
	local := newTestLocalAuth(t, nil)

	for range 3 {
		local.allow("203.0.113.7")
	}
	local.allow("203.0.113.8")

	local.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	local.PruneAttempts()

	local.mu.Lock()
	remaining := len(local.attempts)
	local.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("%d addresses remain in the history, want 0", remaining)
	}
}

func TestLocalAuthSuccessfulSignIn(t *testing.T) {
	service, client := newTestService(t)
	cfg := newTestConfig()
	cfg.LocalAuth = config.LocalAuthConfig{
		Enabled:    true,
		Username:   "breakglass",
		Password:   "correct-horse-battery",
		RateLimit:  5,
		RateWindow: time.Minute,
		AllowedCIDRs: []*net.IPNet{
			{IP: net.ParseIP("198.51.100.0").To4(), Mask: net.CIDRMask(24, 32)},
		},
	}
	// The session service carries the same break-glass policy as the login, so
	// it can bind local sessions to the allowed networks.
	service = NewService(client, cfg)
	local := NewLocalAuth(service, cfg)

	recorder := httptest.NewRecorder()
	user, err := local.Authenticate(context.Background(), recorder,
		loginRequest("198.51.100.7"), "breakglass", "correct-horse-battery")
	if err != nil {
		t.Fatalf("signing in: %v", err)
	}

	if user.Subject != "local:breakglass" {
		t.Fatalf("subject = %q, want the local subject", user.Subject)
	}
	if !user.Local {
		t.Fatal("the account must be marked as a local one")
	}
	if user.Role != entuser.RoleADMIN {
		t.Fatalf("role = %q, want the break-glass account to be an administrator", user.Role)
	}

	credential, err := client.LocalCredential.Query().
		Where(entlocalcredential.UserIDEQ(user.ID)).
		Only(context.Background())
	if err != nil {
		t.Fatalf("reading the local credential: %v", err)
	}
	if credential.PasswordHash == "correct-horse-battery" {
		t.Fatal("the password must never be stored in plaintext")
	}
	if !credential.Enabled {
		t.Fatal("the credential must be enabled")
	}

	sessionCookie := ""
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "test_session" {
			sessionCookie = cookie.Value
		}
	}
	if sessionCookie == "" {
		t.Fatal("no session cookie was written")
	}

	outside, err := service.Authenticate(context.Background(),
		requestWithCookie("test_session", sessionCookie))
	if err != nil {
		t.Fatalf("authenticating: %v", err)
	}
	if !outside.IsAnonymous() {
		t.Fatal("a local session replayed from outside the allowed networks must not authenticate")
	}

	inside := requestWithCookie("test_session", sessionCookie)
	inside.RemoteAddr = "198.51.100.7:4000"
	principal, err := service.Authenticate(context.Background(), inside)
	if err != nil {
		t.Fatalf("authenticating: %v", err)
	}
	if principal.Kind != domain.KindMember {
		t.Fatalf("kind = %v, want a member", principal.Kind)
	}
	if !principal.IsAdmin() {
		t.Fatal("the break-glass account must hold the administrator tier")
	}
}

func TestLocalAuthSecondSignInReusesTheAccount(t *testing.T) {
	service, client := newTestService(t)
	cfg := newTestConfig()
	cfg.LocalAuth = config.LocalAuthConfig{
		Enabled:    true,
		Username:   "breakglass",
		Password:   "correct-horse-battery",
		RateLimit:  5,
		RateWindow: time.Minute,
		AllowedCIDRs: []*net.IPNet{
			{IP: net.ParseIP("198.51.100.0").To4(), Mask: net.CIDRMask(24, 32)},
		},
	}
	local := NewLocalAuth(service, cfg)

	first, err := local.Authenticate(context.Background(), httptest.NewRecorder(),
		loginRequest("198.51.100.7"), "breakglass", "correct-horse-battery")
	if err != nil {
		t.Fatalf("first sign-in: %v", err)
	}
	second, err := local.Authenticate(context.Background(), httptest.NewRecorder(),
		loginRequest("198.51.100.7"), "breakglass", "correct-horse-battery")
	if err != nil {
		t.Fatalf("second sign-in: %v", err)
	}

	if first.ID != second.ID {
		t.Fatal("repeated sign-ins must reuse the same account")
	}

	credentials, err := client.LocalCredential.Query().Count(context.Background())
	if err != nil {
		t.Fatalf("counting the credentials: %v", err)
	}
	if credentials != 1 {
		t.Fatalf("created %d credential rows, want 1", credentials)
	}
}

func TestLocalAuthUsernameIsReported(t *testing.T) {
	local := newTestLocalAuth(t, nil)
	if local.Username() != "breakglass" {
		t.Fatalf("username = %q, want the configured one", local.Username())
	}
}
