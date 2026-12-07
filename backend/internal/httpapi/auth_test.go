package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// authTestServer bundles a server with the pieces a test needs to drive it.
type authTestServer struct {
	// server is the handler under test.
	server *Server
	// client is the database behind the server.
	client *ent.Client
	// auth resolves sessions.
	auth *authn.Service
	// cfg is the configuration in use.
	cfg *config.Config
}

// newAuthTestServer builds a server with the given configuration tweaks.
func newAuthTestServer(t *testing.T, mutate func(*config.Config)) authTestServer {
	t.Helper()

	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Database.Driver = config.DriverSQLite
	cfg.Database.URL = "file:" + dir + "/jellypick.db"
	cfg.Database.AutoMigrate = true
	cfg.Session.TTL = time.Hour
	cfg.Session.CookieName = "jellypick_session"
	cfg.Server.PublicBaseURL = "http://localhost:8080"
	cfg.Version = "test-version"
	// The rate limit is set even when the mechanism is disabled, so enabling it in
	// a test never trips an unset limit.
	cfg.LocalAuth.RateLimit = 5
	cfg.LocalAuth.RateWindow = 15 * time.Minute
	// The documentation networks the test requests come from count as the
	// local network, since the break-glass login refuses to run without one.
	cfg.LocalAuth.AllowedCIDRs = testNetworks()
	if mutate != nil {
		mutate(cfg)
	}

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	auth := authn.NewService(client, cfg)
	local := authn.NewLocalAuth(auth, cfg)
	oidcClient, err := authn.NewOIDCClient(context.Background(), cfg)
	if err != nil {
		t.Fatalf("building the provider client: %v", err)
	}

	// The tests exercise the API only, so no interface is embedded.
	server, err := New(cfg, client, discardLogger(), auth, oidcClient, local, nil)
	if err != nil {
		t.Fatalf("building the test server: %v", err)
	}

	// Proposals read the movie from the catalogue, so every test server
	// answers from a small fake one.
	installCatalogue(t, server)

	return authTestServer{
		server: server,
		client: client,
		auth:   auth,
		cfg:    cfg,
	}
}

// do performs a request against the server and returns the recorder.
func (a authTestServer) do(r *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	a.server.Handler().ServeHTTP(recorder, r)
	return recorder
}

// get performs a GET request.
func (a authTestServer) get(path string) *httptest.ResponseRecorder {
	return a.do(httptest.NewRequest(http.MethodGet, path, nil))
}

// post performs a POST request with a JSON body.
func (a authTestServer) post(path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return a.do(r)
}

// csrfToken obtains the double-submit token by making a safe request, which is
// what a browser does when it loads the page.
func (a authTestServer) csrfToken(t *testing.T) string {
	t.Helper()

	recorder := a.get(apiPrefix + "/auth/config")
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == authn.CSRFCookieName {
			return cookie.Value
		}
	}
	t.Fatal("the CSRF cookie was not issued")
	return ""
}

// withCSRF attaches both halves of the double-submit pair to a request: the cookie
// the browser stored and the header the script echoes back.
func (a authTestServer) withCSRF(t *testing.T, r *http.Request) *http.Request {
	t.Helper()

	token := a.csrfToken(t)
	r.AddCookie(&http.Cookie{Name: authn.CSRFCookieName, Value: token})
	r.Header.Set(authn.CSRFHeader, token)
	return r
}

// cookieByName extracts a cookie from a recorder.
func cookieByName(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// createMember inserts a member account.
func (a authTestServer) createMember(t *testing.T, subject, displayName string, role entuser.Role) *ent.User {
	t.Helper()

	member, err := a.client.User.Create().
		SetSubject(subject).
		SetDisplayName(displayName).
		SetRole(role).
		Save(context.Background())
	if err != nil {
		t.Fatalf("creating the member account: %v", err)
	}
	return member
}

// sessionFor opens a session for a member and returns the cookie carrying it.
func (a authTestServer) sessionFor(t *testing.T, userID int) *http.Cookie {
	t.Helper()

	recorder := httptest.NewRecorder()
	if _, err := a.auth.OpenSession(context.Background(), recorder,
		authn.SessionRequest{UserID: userID}); err != nil {
		t.Fatalf("opening the session: %v", err)
	}

	cookie := cookieByName(t, recorder, a.cfg.Session.CookieName)
	if cookie == nil {
		t.Fatal("the session cookie was not written")
	}
	return cookie
}

func TestAuthConfigReportsTheProviderWhenEnabled(t *testing.T) {
	server := newOIDCTestServer(t)

	var body authConfigResponse
	decodeBody(t, server.get(apiPrefix+"/auth/config"), &body)

	if !body.OIDCEnabled {
		t.Fatal("the provider must report itself as enabled")
	}
	if body.OIDCProviderName != "Test Provider" {
		t.Fatalf("provider name = %q, want the configured label", body.OIDCProviderName)
	}
}

func TestAuthConfigReportsDisabledMechanisms(t *testing.T) {
	server := newAuthTestServer(t, nil)
	recorder := server.get(apiPrefix + "/auth/config")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body authConfigResponse
	decodeBody(t, recorder, &body)
	if body.OIDCEnabled {
		t.Fatal("the provider must report itself as disabled")
	}
	if body.LocalEnabled {
		t.Fatal("the break-glass login must report itself as disabled")
	}
}

func TestAuthConfigReportsLocalEnabled(t *testing.T) {
	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.LocalAuth.Enabled = true
		cfg.LocalAuth.Username = "breakglass"
		cfg.LocalAuth.Password = "correct-horse-battery"
	})

	var body authConfigResponse
	decodeBody(t, server.get(apiPrefix+"/auth/config"), &body)

	if !body.LocalEnabled {
		t.Fatal("the break-glass login must report itself as enabled")
	}
}

func TestAuthConfigIssuesTheCSRFCookie(t *testing.T) {
	server := newAuthTestServer(t, nil)
	recorder := server.get(apiPrefix + "/auth/config")

	if cookieByName(t, recorder, authn.CSRFCookieName) == nil {
		t.Fatal("every response must carry the CSRF cookie")
	}
}

func TestMeRequiresAuthentication(t *testing.T) {
	server := newAuthTestServer(t, nil)
	recorder := server.get(apiPrefix + "/me")

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "authentication_required" {
		t.Fatalf("code = %q, want authentication_required", body.Error.Code)
	}
}

func TestMeReportsAMember(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-me", "Alice", entuser.RoleMEMBER)

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/me", nil)
	r.AddCookie(server.sessionFor(t, member.ID))

	var body meResponse
	decodeBody(t, server.do(r), &body)

	if body.Kind != domain.KindMember.String() {
		t.Fatalf("kind = %q, want a member", body.Kind)
	}
	if body.UserID != member.ID {
		t.Fatalf("user id = %d, want %d", body.UserID, member.ID)
	}
	if body.DisplayName != "Alice" {
		t.Fatalf("display name = %q, want the stored one", body.DisplayName)
	}
	if body.IsAdmin {
		t.Fatal("a plain member must not report the admin tier")
	}
}

func TestMeReportsAnAdministrator(t *testing.T) {
	server := newAuthTestServer(t, nil)
	admin := server.createMember(t, "sub-admin", "Root", entuser.RoleADMIN)

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/me", nil)
	r.AddCookie(server.sessionFor(t, admin.ID))

	var body meResponse
	decodeBody(t, server.do(r), &body)

	if !body.IsAdmin {
		t.Fatal("an administrator must report the admin tier")
	}
	if body.GlobalRole != string(domain.UserRoleAdmin) {
		t.Fatalf("global role = %q, want ADMIN", body.GlobalRole)
	}
}

func TestMeRejectsAnUnknownSession(t *testing.T) {
	server := newAuthTestServer(t, nil)

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/me", nil)
	r.AddCookie(&http.Cookie{Name: server.cfg.Session.CookieName, Value: "not-a-real-token"})

	if recorder := server.do(r); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestLogoutRevokesTheSession(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-logout", "Bob", entuser.RoleMEMBER)
	token := server.csrfToken(t)

	sessionCookie := server.sessionFor(t, member.ID)

	logout := httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/logout", nil)
	logout.AddCookie(sessionCookie)
	logout.AddCookie(&http.Cookie{Name: authn.CSRFCookieName, Value: token})
	logout.Header.Set(authn.CSRFHeader, token)

	if recorder := server.do(logout); recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	after := httptest.NewRequest(http.MethodGet, apiPrefix+"/me", nil)
	after.AddCookie(sessionCookie)
	if recorder := server.do(after); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status after logout = %d, want 401", recorder.Code)
	}
}

func TestLogoutRequiresCSRF(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-csrf", "Carol", entuser.RoleMEMBER)

	logout := httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/logout", nil)
	logout.AddCookie(server.sessionFor(t, member.ID))

	recorder := server.do(logout)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestLogoutRejectsAMismatchedCSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	member := server.createMember(t, "sub-csrf2", "Dave", entuser.RoleMEMBER)

	logout := httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/logout", nil)
	logout.AddCookie(server.sessionFor(t, member.ID))
	logout.AddCookie(&http.Cookie{Name: authn.CSRFCookieName, Value: "the-token"})
	logout.Header.Set(authn.CSRFHeader, "a-different-token")

	if recorder := server.do(logout); recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestLocalLoginIsDisabledByDefault(t *testing.T) {
	server := newAuthTestServer(t, nil)

	r := server.withCSRF(t, httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/local/login",
		strings.NewReader(`{"username":"breakglass","password":"correct-horse-battery"}`)))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "local_auth_disabled" {
		t.Fatalf("code = %q, want local_auth_disabled", body.Error.Code)
	}
}

func TestLocalLoginSignsInAndOpensASession(t *testing.T) {
	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.LocalAuth.Enabled = true
		cfg.LocalAuth.Username = "breakglass"
		cfg.LocalAuth.Password = "correct-horse-battery"
	})
	r := server.withCSRF(t, httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/local/login",
		strings.NewReader(`{"username":"breakglass","password":"correct-horse-battery"}`)))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = "198.51.100.7:51234"

	recorder := server.do(r)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body meResponse
	decodeBody(t, recorder, &body)
	if !body.IsAdmin {
		t.Fatal("the break-glass account must hold the administrator tier")
	}

	sessionCookie := cookieByName(t, recorder, server.cfg.Session.CookieName)
	if sessionCookie == nil {
		t.Fatal("no session cookie was written")
	}

	me := httptest.NewRequest(http.MethodGet, apiPrefix+"/me", nil)
	me.AddCookie(sessionCookie)
	if recorder := server.do(me); recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 after signing in", recorder.Code)
	}
}

func TestLocalLoginRejectsAWrongPassword(t *testing.T) {
	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.LocalAuth.Enabled = true
		cfg.LocalAuth.Username = "breakglass"
		cfg.LocalAuth.Password = "correct-horse-battery"
	})
	r := server.withCSRF(t, httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/local/login",
		strings.NewReader(`{"username":"breakglass","password":"wrong"}`)))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_credentials" {
		t.Fatalf("code = %q, want invalid_credentials", body.Error.Code)
	}
}

func TestLocalLoginRequiresCSRF(t *testing.T) {
	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.LocalAuth.Enabled = true
		cfg.LocalAuth.Username = "breakglass"
		cfg.LocalAuth.Password = "correct-horse-battery"
	})

	r := httptest.NewRequest(http.MethodPost, apiPrefix+"/auth/local/login",
		strings.NewReader(`{"username":"breakglass","password":"correct-horse-battery"}`))
	r.Header.Set("Content-Type", "application/json")

	if recorder := server.do(r); recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestOIDCLoginIsDisabledByDefault(t *testing.T) {
	server := newAuthTestServer(t, nil)
	recorder := server.get(apiPrefix + "/auth/oidc/login")

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

// newFakeProvider starts a local server that answers the discovery request the
// provider client makes at startup, so the authorization code flow can be
// exercised without a real identity provider. The token exchange endpoints are
// deliberately absent: the tests only reach the checks that run before it.
func newFakeProvider(t *testing.T) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                issuerOf(r),
			"authorization_endpoint":                "http://127.0.0.1:1/authorize",
			"token_endpoint":                        "http://127.0.0.1:1/token",
			"jwks_uri":                              "http://127.0.0.1:1/jwks",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})

	listener := httptest.NewUnstartedServer(mux)
	listener.Start()
	t.Cleanup(listener.Close)
	return listener.URL
}

// issuerOf reports the base URL of the request, which the discovery document has
// to echo as its issuer for the client to accept it.
func issuerOf(r *http.Request) string {
	host := r.Host
	if host == "" {
		host = r.URL.Host
	}
	return "http://" + host
}

// newOIDCTestServer builds a server wired to the fake provider.
func newOIDCTestServer(t *testing.T) authTestServer {
	t.Helper()

	issuer := newFakeProvider(t)
	return newAuthTestServer(t, func(cfg *config.Config) {
		cfg.OIDC.Enabled = true
		cfg.OIDC.IssuerURL = issuer
		cfg.OIDC.ClientID = "jellypick"
		cfg.OIDC.ClientSecret = "test-secret"
		cfg.OIDC.ProviderName = "Test Provider"
	})
}

func TestOIDCLoginRedirectsToTheProvider(t *testing.T) {
	server := newOIDCTestServer(t)
	recorder := server.get(apiPrefix + "/auth/oidc/login?return_to=/parties/7")

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body %q)", recorder.Code, recorder.Body.String())
	}

	location := recorder.Header().Get("Location")
	if !strings.Contains(location, "/authorize") {
		t.Fatalf("the redirect target %q is not the authorization endpoint", location)
	}
	if cookieByName(t, recorder, authn.OIDCStateCookieName) == nil {
		t.Fatal("the state cookie must bind the attempt to this browser")
	}
}

func TestOIDCCallbackRejectsAMissingStateCookie(t *testing.T) {
	server := newOIDCTestServer(t)
	recorder := server.get(apiPrefix + "/auth/oidc/callback?code=abc&state=xyz")

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "state_missing" {
		t.Fatalf("code = %q, want state_missing", body.Error.Code)
	}
}

func TestOIDCCallbackRejectsAMismatchedState(t *testing.T) {
	server := newOIDCTestServer(t)

	recorder := server.do(func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, apiPrefix+"/auth/oidc/callback?code=abc&state=xyz", nil)
		r.AddCookie(&http.Cookie{Name: authn.OIDCStateCookieName, Value: "a-different-state|verifier|/parties/7"})
		return r
	}())

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "state_mismatch" {
		t.Fatalf("code = %q, want state_mismatch", body.Error.Code)
	}
}

func TestOIDCCallbackRejectsAMalformedState(t *testing.T) {
	server := newOIDCTestServer(t)

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/auth/oidc/callback?code=abc&state=xyz", nil)
	r.AddCookie(&http.Cookie{Name: authn.OIDCStateCookieName, Value: "no-separator"})

	recorder := server.do(r)
	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "state_invalid" {
		t.Fatalf("code = %q, want state_invalid", body.Error.Code)
	}
}

func TestOIDCCallbackReportsADenial(t *testing.T) {
	server := newOIDCTestServer(t)

	r := httptest.NewRequest(http.MethodGet,
		apiPrefix+"/auth/oidc/callback?error=access_denied&state=xyz", nil)
	r.AddCookie(&http.Cookie{Name: authn.OIDCStateCookieName, Value: "xyz|verifier|/"})

	recorder := server.do(r)
	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "provider_denied" {
		t.Fatalf("code = %q, want provider_denied", body.Error.Code)
	}
}

func TestSafeReturnTo(t *testing.T) {
	tests := []struct {
		candidate string
		want      string
	}{
		{candidate: "", want: "/"},
		{candidate: "/parties/42", want: "/parties/42"},
		{candidate: "//evil.example.com", want: "/"},
		{candidate: "https://evil.example.com", want: "/"},
		{candidate: "parties", want: "/"},
	}

	for _, test := range tests {
		if got := safeReturnTo(test.candidate); got != test.want {
			t.Fatalf("safeReturnTo(%q) = %q, want %q", test.candidate, got, test.want)
		}
	}
}

// testNetworks covers the documentation ranges the test requests use.
func testNetworks() []*net.IPNet {
	var networks []*net.IPNet
	for _, cidr := range []string{"192.0.2.0/24", "198.51.100.0/24"} {
		_, network, _ := net.ParseCIDR(cidr)
		networks = append(networks, network)
	}
	return networks
}

func TestSafeReturnToRefusesBytesTheCookieDrops(t *testing.T) {
	for _, candidate := range []string{
		"/\\/evil.example",
		"/\\evil.example",
		"/\t/evil.example",
		"/\n/evil.example",
		"/ /evil.example",
		"/a;b",
		"/a|b",
		"/caf\u00e9",
	} {
		if got := safeReturnTo(candidate); got != "/" {
			t.Errorf("safeReturnTo(%q) = %q, want /", candidate, got)
		}
	}
	if got := safeReturnTo("/parties/7?tab=results"); got != "/parties/7?tab=results" {
		t.Errorf("a plain path with a query must pass, got %q", got)
	}
}

// TestOIDCLoginCookieCannotCarryAProtocolRelativeURL replays the attack: the
// destination is stored in the state cookie, so whatever survives the cookie
// writer must still be a same-origin path.
func TestOIDCLoginCookieCannotCarryAProtocolRelativeURL(t *testing.T) {
	server := newOIDCTestServer(t)

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/auth/oidc/login?return_to=%2F%5C%2Fevil.example", nil)
	recorder := server.do(r)

	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name != authn.OIDCStateCookieName {
			continue
		}
		_, _, returnTo, ok := decodeOIDCState(cookie.Value)
		if !ok {
			t.Fatalf("state cookie %q is malformed", cookie.Value)
		}
		if returnTo != "/" {
			t.Fatalf("stored destination = %q, want /", returnTo)
		}
		return
	}
	t.Fatal("the login did not set the state cookie")
}

func TestAuthConfigHidesLocalLoginOutsideTheNetwork(t *testing.T) {
	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.LocalAuth.Enabled = true
		cfg.LocalAuth.Username = "breakglass"
		cfg.LocalAuth.Password = "correct-horse-battery"
	})

	r := httptest.NewRequest(http.MethodGet, apiPrefix+"/auth/config", nil)
	r.RemoteAddr = "203.0.113.50:4000"
	recorder := server.do(r)

	var body authConfigResponse
	decodeBody(t, recorder, &body)
	if body.LocalEnabled {
		t.Fatal("the local login must not be offered outside the allowed networks")
	}
}

func TestSecurityHeadersAreSet(t *testing.T) {
	server := newAuthTestServer(t, nil)

	recorder := server.do(httptest.NewRequest(http.MethodGet, apiPrefix+"/health", nil))
	header := recorder.Header()
	if !strings.Contains(header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("CSP = %q, want frame-ancestors 'none'", header.Get("Content-Security-Policy"))
	}
	if header.Get("X-Frame-Options") != "DENY" || header.Get("Referrer-Policy") != "same-origin" {
		t.Errorf("headers = %v", header)
	}
}
