package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// buildTestInterface returns a file system shaped like a Vite build output: an
// entry document, one hashed bundle and one hashed stylesheet.
func buildTestInterface() fstest.MapFS {
	return fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html><title>Jellypick</title>")},
		"favicon.svg":           {Data: []byte("<svg xmlns='http://www.w3.org/2000/svg'/>")},
		"assets/app-abc123.js":  {Data: []byte("console.log(1)")},
		"assets/app-abc123.css": {Data: []byte("body{margin:0}")},
	}
}

// requestTo performs a request against the server and returns the recorder.
func requestTo(t *testing.T, server *Server, method, path string) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder
}

// decodedErrorCode reads the code out of the JSON error envelope a response
// carries.
func decodedErrorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()

	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding the body %q: %v", recorder.Body.String(), err)
	}
	return envelope.Error.Code
}

// TestFallbackServesTheEntryDocumentForADeepLink checks that a path only the
// client router knows about still resolves to the application shell.
func TestFallbackServesTheEntryDocumentForADeepLink(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodGet, "/parties/42")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("content type = %q, want text/html", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != revalidateCache {
		t.Errorf("cache control = %q, want %q", got, revalidateCache)
	}
	if !strings.Contains(recorder.Body.String(), "<title>Jellypick</title>") {
		t.Errorf("body = %q, want the entry document", recorder.Body.String())
	}
}

// TestFallbackServesTheRootDocument checks that the bare origin loads the shell.
func TestFallbackServesTheRootDocument(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodGet, "/")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "<title>Jellypick</title>") {
		t.Errorf("body = %q, want the entry document", recorder.Body.String())
	}
}

// TestFallbackServesAHashedAssetWithItsCachePolicy checks that a bundle is
// served with its media type and the policy a hashed name allows.
func TestFallbackServesAHashedAssetWithItsCachePolicy(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodGet, "/assets/app-abc123.js")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
		t.Errorf("content type = %q, want text/javascript", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != immutableCache {
		t.Errorf("cache control = %q, want %q", got, immutableCache)
	}
	if recorder.Body.String() != "console.log(1)" {
		t.Errorf("body = %q, want the bundle bytes", recorder.Body.String())
	}
}

// TestFallbackAnswersAMissingAssetWithNotFound checks that a bundle nobody
// embedded is reported missing rather than answered with the application shell,
// which the browser would cache under that name.
func TestFallbackAnswersAMissingAssetWithNotFound(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodGet, "/assets/app-deadbeef.js")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
	if code := decodedErrorCode(t, recorder); code != "asset_not_found" {
		t.Errorf("code = %q, want asset_not_found", code)
	}
}

// TestFallbackKeepsTheAPIOnTheErrorEnvelope checks that an unknown API path is
// still answered with JSON rather than the application shell.
func TestFallbackKeepsTheAPIOnTheErrorEnvelope(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodGet, apiPrefix+"/nope")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
	if code := decodedErrorCode(t, recorder); code != "route_not_found" {
		t.Errorf("code = %q, want route_not_found", code)
	}
}

// TestFallbackRejectsAStateChangingRequestToTheInterface checks that only safe
// methods reach the shell.
func TestFallbackRejectsAStateChangingRequestToTheInterface(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodPost, "/parties/42")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 (body %q)", recorder.Code, recorder.Body.String())
	}
}

// TestFallbackAnswersWithoutAnEmbeddedInterface checks that a build carrying no
// frontend still answers browser paths with a useful error instead of panicking.
func TestFallbackAnswersWithoutAnEmbeddedInterface(t *testing.T) {
	server := newTestServer(t)

	recorder := requestTo(t, server, http.MethodGet, "/dashboard")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
	if code := decodedErrorCode(t, recorder); code != "interface_not_embedded" {
		t.Errorf("code = %q, want interface_not_embedded", code)
	}
}

// TestRequestPathNeverEscapesTheRoot checks that a traversal attempt collapses
// to a path inside the build output rather than reaching outside it.
func TestRequestPathNeverEscapesTheRoot(t *testing.T) {
	cases := map[string]string{
		"":                  indexName,
		"/":                 indexName,
		"/dashboard":        "dashboard",
		"/assets//app.js":   "assets/app.js",
		"/../secret":        "secret",
		"/../../etc/passwd": "etc/passwd",
		"/assets/../secret": "secret",
	}

	for path, want := range cases {
		got := requestPath(path)
		if got != want {
			t.Errorf("requestPath(%q) = %q, want %q", path, got, want)
		}
		if strings.Contains(got, "..") {
			t.Errorf("requestPath(%q) = %q, which still escapes the root", path, got)
		}
	}
}

// TestFallbackNeverReadsOutsideTheBuild checks that a traversal attempt is
// cleaned by the router and lands on the shell, never on a file outside the
// embedded build output.
func TestFallbackNeverReadsOutsideTheBuild(t *testing.T) {
	server := newTestServerWithSPA(t, buildTestInterface())

	recorder := requestTo(t, server, http.MethodGet, "/../../etc/passwd")
	if recorder.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want a redirect to the cleaned path", recorder.Code)
	}

	followed := requestTo(t, server, http.MethodGet, recorder.Header().Get("Location"))
	if followed.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", followed.Code, followed.Body.String())
	}
	if !strings.Contains(followed.Body.String(), "<title>Jellypick</title>") {
		t.Errorf("body = %q, want the entry document", followed.Body.String())
	}
}

// TestNewSPAHandlerRejectsAMissingEntryDocument checks that a build output
// without a shell is reported instead of silently serving nothing.
func TestNewSPAHandlerRejectsAMissingEntryDocument(t *testing.T) {
	_, err := newSPAHandler(fstest.MapFS{"assets/app.js": {Data: []byte("x")}}, discardLogger())
	if err == nil {
		t.Fatal("newSPAHandler returned no error for a file system without an entry document")
	}
}
