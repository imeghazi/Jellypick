package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/database"
)

// newTestServer builds a server backed by a migrated temporary database and
// carrying no embedded interface.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	return newTestServerWithSPA(t, nil)
}

// newTestServerWithSPA builds a server backed by a migrated temporary database
// and embedding the given interface files, which may be nil.
func newTestServerWithSPA(t *testing.T, spaFiles fs.FS) *Server {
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

	client, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	auth := authn.NewService(client, cfg)
	local := authn.NewLocalAuth(auth, cfg)

	server, err := New(cfg, client, discardLogger(), auth, nil, local, spaFiles)
	if err != nil {
		t.Fatalf("building the test server: %v", err)
	}

	return server
}

// discardLogger returns a logger whose output is thrown away, so the test output
// stays readable.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// decodeBody reads a response body and fails the test when it is not JSON.
func decodeBody(t *testing.T, response *httptest.ResponseRecorder, dst any) {
	t.Helper()

	if err := json.Unmarshal(response.Body.Bytes(), dst); err != nil {
		t.Fatalf("decoding the response body %q: %v", response.Body.String(), err)
	}
}

// TestHealthReportsOK checks that a freshly migrated database is reported healthy.
func TestHealthReportsOK(t *testing.T) {
	server := newTestServer(t)
	recorder := httptest.NewRecorder()

	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body healthResponse
	decodeBody(t, recorder, &body)

	if body.Status != "ok" || !body.Database {
		t.Errorf("health = (%q, %v), want (ok, true)", body.Status, body.Database)
	}
	if body.CheckedAt.IsZero() {
		t.Error("checked_at is zero")
	}
}

// TestVersionReportsBuild checks that the version endpoint exposes the build
// version and a sane uptime.
func TestVersionReportsBuild(t *testing.T) {
	server := newTestServer(t)
	recorder := httptest.NewRecorder()

	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/version", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}

	var body versionResponse
	decodeBody(t, recorder, &body)

	if body.Version != "test-version" {
		t.Errorf("version = %q, want test-version", body.Version)
	}
	if body.UptimeSeconds < 0 {
		t.Errorf("uptime = %d, want a non negative value", body.UptimeSeconds)
	}
	if body.StartedAt.IsZero() {
		t.Error("started_at is zero")
	}
}

// TestUnknownRouteReturns404 checks that an unregistered path yields the
// standard error envelope rather than an empty body.
func TestUnknownRouteReturns404(t *testing.T) {
	server := newTestServer(t)
	recorder := httptest.NewRecorder()

	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/nope", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code == "" {
		t.Error("the error envelope has no code")
	}
}

// TestWrongMethodReturns404 checks that a method not registered for a known
// path yields the JSON envelope. The catch-all fallback shadows the mux
// automatic 405, which is an acceptable trade: it keeps every API error on one
// envelope and avoids confirming which routes exist.
func TestWrongMethodReturns404(t *testing.T) {
	server := newTestServer(t)
	recorder := httptest.NewRecorder()

	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/v1/health", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "route_not_found" {
		t.Errorf("code = %q, want route_not_found", body.Error.Code)
	}
}

// TestRecoverPanics checks that a panic in a handler becomes a 500 envelope
// instead of tearing down the process.
func TestRecoverPanics(t *testing.T) {
	server := newTestServer(t)

	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})
	recorder := httptest.NewRecorder()

	server.recoverPanics(panicking).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "internal_error" {
		t.Errorf("code = %q, want internal_error", body.Error.Code)
	}
	if strings.Contains(body.Error.Message, "boom") {
		t.Error("the panic value leaked into the response")
	}
}

// TestStatusRecorderTracksStatus checks the helper used by the request logger.
func TestStatusRecorderTracksStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	tracked := &statusRecorder{ResponseWriter: recorder, status: http.StatusOK}

	tracked.WriteHeader(http.StatusTeapot)
	if tracked.status != http.StatusTeapot {
		t.Errorf("status = %d, want 418 after an explicit WriteHeader", tracked.status)
	}

	// A second WriteHeader is superfluous, as with net/http, and must not
	// overwrite the status already recorded.
	tracked.WriteHeader(http.StatusAccepted)
	if tracked.status != http.StatusTeapot {
		t.Errorf("status = %d, want the first status to win", tracked.status)
	}

	implicit := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
	if _, err := implicit.Write([]byte("hello")); err != nil {
		t.Fatalf("writing: %v", err)
	}
	if implicit.status != http.StatusOK {
		t.Errorf("status = %d, want 200 after an implicit write", implicit.status)
	}
}

// TestWriteErrorNilIsInternal checks that a nil error never produces an empty 200.
func TestWriteErrorNilIsInternal(t *testing.T) {
	server := newTestServer(t)
	recorder := httptest.NewRecorder()

	writeError(recorder, server.logger, nil)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
}
