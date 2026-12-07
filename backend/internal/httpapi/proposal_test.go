package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/domain"
	"github.com/imeghazi/jellypick/backend/internal/tmdb"
)

// deleteAs performs an authenticated, CSRF-protected DELETE request.
func (a authTestServer) deleteAs(t *testing.T, userID int, path string) *httptest.ResponseRecorder {
	t.Helper()

	r := a.withSession(t, userID, httptest.NewRequest(http.MethodDelete, path, nil))
	return a.do(a.withCSRF(t, r))
}

// proposeBody builds the body of a proposal request: the identifier alone, as
// the interface sends it.
func proposeBody(tmdbID int) string {
	return `{"tmdb_id":` + strconv.Itoa(tmdbID) + `}`
}

// catalogue is the fake provider every test server answers proposals from.
var catalogue = map[int]struct{ title, poster string }{
	1:   {"First", ""},
	2:   {"Second", ""},
	12:  {"Alien", ""},
	98:  {"Fargo", ""},
	603: {"The Matrix", "/matrix.jpg"},
	604: {"The Matrix Reloaded", ""},
}

// installCatalogue points the server's provider client at a fake that knows the
// movies of the catalogue above and answers 404 for any other.
func installCatalogue(t *testing.T, server *Server) {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/movie/"))
		movie, known := catalogue[id]
		if err != nil || !known {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":%d,"title":%q,"poster_path":%q}`, id, movie.title, movie.poster)
	}))
	t.Cleanup(fake.Close)

	server.tmdb = tmdb.NewClientAt(config.TMDBConfig{
		APIKey:    "test-key",
		Locale:    "en-US",
		ImageBase: "https://images.example/w500",
	}, fake.URL, nil, discardLogger())
}

// proposalsPath builds the path of the proposal collection of a party.
func proposalsPath(partyID int) string {
	return partyPath("/%d/proposals", partyID)
}

// proposalPath builds the path of one proposal.
func proposalPath(partyID, proposalID int) string {
	return partyPath("/%d/proposals/%d", partyID, proposalID)
}

// propose drives the propose endpoint and fails the test when it is refused.
func (a authTestServer) propose(t *testing.T, userID, partyID, tmdbID int) *httptest.ResponseRecorder {
	t.Helper()

	recorder := a.postAs(t, userID, proposalsPath(partyID), proposeBody(tmdbID))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %q)", recorder.Code, recorder.Body.String())
	}
	return recorder
}

// guestSession joins a party as a guest and returns the session cookie the join
// wrote, so a test can drive the party as that guest.
func (a authTestServer) guestSession(t *testing.T, party *ent.Party, token, displayName string) *http.Cookie {
	t.Helper()

	recorder := a.postAnonymous(t, partyPath("/%d/join", party.ID), joinBody(token, displayName))
	if recorder.Code != http.StatusOK {
		t.Fatalf("joining as a guest: status = %d (body %q)", recorder.Code, recorder.Body.String())
	}

	cookie := cookieByName(t, recorder, a.cfg.Session.CookieName)
	if cookie == nil {
		t.Fatal("the join did not write a session cookie")
	}
	return cookie
}

// getWith performs an authenticated GET with a cookie that is not a member
// session.
func (a authTestServer) getWith(t *testing.T, cookie *http.Cookie, path string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.AddCookie(cookie)
	return a.do(r)
}

// tmdbTestServer builds a server whose provider proxy answers from a fake, so a
// test can check the proxy without reaching the real provider.
func tmdbTestServer(t *testing.T, movieBody, personBody, detailsBody string) (authTestServer, *httptest.Server) {
	t.Helper()

	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.TMDB.APIKey = "test-key"
		cfg.TMDB.Locale = "en-US"
		cfg.TMDB.ImageBase = "https://images.example/w500"
	})

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/movie":
			_, _ = w.Write([]byte(orEmpty(movieBody, `{"results":[]}`)))
		case "/search/person":
			_, _ = w.Write([]byte(orEmpty(personBody, `{"results":[]}`)))
		default:
			_, _ = w.Write([]byte(orEmpty(detailsBody, `{}`)))
		}
	}))
	t.Cleanup(fake.Close)

	server.server.tmdb = tmdb.NewClientAt(server.cfg.TMDB, fake.URL, nil, discardLogger())
	return server, fake
}

// orEmpty returns a fallback when a canned body was not supplied.
func orEmpty(body, fallback string) string {
	if strings.TrimSpace(body) == "" {
		return fallback
	}
	return body
}

func TestProposeRequiresASignedInCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)

	recorder := server.post(proposalsPath(party.ID), proposeBody(1))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestProposeRequiresACSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	r := server.withSession(t, owner.ID,
		httptest.NewRequest(http.MethodPost, proposalsPath(party.ID),
			strings.NewReader(proposeBody(1))))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestProposeReturnsTheCreatedProposal(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.propose(t, owner.ID, party.ID, 603)

	var body proposalResponse
	decodeBody(t, recorder, &body)

	if body.ID < 1 {
		t.Errorf("id = %d, want a generated identifier", body.ID)
	}
	if body.TmdbID != 603 {
		t.Errorf("tmdb_id = %d, want 603", body.TmdbID)
	}
	if body.Title != "The Matrix" {
		t.Errorf("title = %q, want the catalogue title", body.Title)
	}
	if body.PosterPath != "/matrix.jpg" {
		t.Errorf("poster_path = %q, want the catalogue poster", body.PosterPath)
	}
	if body.Author != "Host" {
		t.Errorf("author = %q, want the display name of the owner", body.Author)
	}
	if body.Vetos != 0 {
		t.Errorf("vetos = %d, want none yet", body.Vetos)
	}
	if body.CreatedAt.IsZero() {
		t.Error("created_at is zero")
	}
}

func TestProposeResolvesThePosterURL(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.propose(t, owner.ID, party.ID, 603)

	var body proposalResponse
	decodeBody(t, recorder, &body)

	if body.PosterURL != "https://images.example/w500/matrix.jpg" {
		t.Errorf("poster_url = %q, want the configured image base", body.PosterURL)
	}
}

func TestProposeOmitsThePosterURLWhenTheMovieHasNone(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.propose(t, owner.ID, party.ID, 604)

	var body proposalResponse
	decodeBody(t, recorder, &body)

	if body.PosterURL != "" {
		t.Errorf("poster_url = %q, want it omitted", body.PosterURL)
	}
}

func TestProposeRejectsAMalformedBody(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID), `{"tmdb_id":`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestProposeRejectsAMovieWithoutAnIdentifier(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID), proposeBody(0))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_tmdb_id" {
		t.Errorf("code = %q, want invalid_tmdb_id", body.Error.Code)
	}
}

func TestProposeRejectsASecondProposalOfTheSameMovie(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)
	server.propose(t, owner.ID, party.ID, 603)

	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID), proposeBody(603))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "already_proposed" {
		t.Errorf("code = %q, want already_proposed", body.Error.Code)
	}
}

func TestProposeRejectsAPartyThatMovedPastTheProposalStage(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusVOTING, true)
	owner := ownerOf(t, server, party)

	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID), proposeBody(603))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "party_not_open" {
		t.Errorf("code = %q, want party_not_open", body.Error.Code)
	}
}

func TestProposeStopsAtTheQuota(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-quota-http", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, 1)

	server.propose(t, owner.ID, party.ID, 1)

	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID), proposeBody(2))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "proposal_quota_reached" {
		t.Errorf("code = %q, want proposal_quota_reached", body.Error.Code)
	}
}

func TestProposeDoesNotRevealAPartyTheCallerIsNotIn(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	stranger := server.createMember(t, "sub-stranger-http", "Bob", entuser.RoleMEMBER)

	recorder := server.postAs(t, stranger.ID, proposalsPath(party.ID), proposeBody(603))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "party_not_found" {
		t.Errorf("code = %q, want party_not_found", body.Error.Code)
	}
}

func TestListProposalsReturnsTheMovies(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	server.propose(t, owner.ID, party.ID, 603)
	server.propose(t, owner.ID, party.ID, 12)

	recorder := server.getAs(t, owner.ID, proposalsPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []proposalResponse
	decodeBody(t, recorder, &body)

	if len(body) != 2 {
		t.Fatalf("proposals = %d, want 2", len(body))
	}
	if body[0].TmdbID != 603 || body[1].TmdbID != 12 {
		t.Errorf("order = %d / %d, want the submission order", body[0].TmdbID, body[1].TmdbID)
	}
}

func TestListProposalsIsEmptyForANewParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.getAs(t, owner.ID, proposalsPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	// An empty list is reported as an array, never as a null the client would
	// have to special-case.
	if strings.TrimSpace(recorder.Body.String()) != "[]" {
		t.Errorf("body = %q, want an empty array", recorder.Body.String())
	}
}

func TestListProposalsRequiresASignedInCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)

	recorder := server.get(proposalsPath(party.ID))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestListProposalsRefusesAStranger(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	stranger := server.createMember(t, "sub-list-stranger-http", "Bob", entuser.RoleMEMBER)

	recorder := server.getAs(t, stranger.ID, proposalsPath(party.ID))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestListProposalsLetsAGuestReadTheParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)
	server.propose(t, owner.ID, party.ID, 603)

	guest := server.guestSession(t, party, token, "Guest")
	recorder := server.getWith(t, guest, proposalsPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []proposalResponse
	decodeBody(t, recorder, &body)
	if len(body) != 1 {
		t.Errorf("proposals = %d, want 1", len(body))
	}
}

func TestProposeLetsAGuestContribute(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, token := server.partyWithInvite(t, entparty.StatusOPEN, true)

	guest := server.guestSession(t, party, token, "Guest")
	r := httptest.NewRequest(http.MethodPost, proposalsPath(party.ID),
		strings.NewReader(proposeBody(12)))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(guest)

	recorder := server.do(server.withCSRF(t, r))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body proposalResponse
	decodeBody(t, recorder, &body)
	if body.Author != "Guest" {
		t.Errorf("author = %q, want the guest display name", body.Author)
	}
}

func TestWithdrawProposalRemovesTheMovieAndRefreshesTheParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)
	firstRecorder := server.propose(t, owner.ID, party.ID, 603)
	server.propose(t, owner.ID, party.ID, 12)

	var first proposalResponse
	decodeBody(t, firstRecorder, &first)

	recorder := server.deleteAs(t, owner.ID, proposalPath(party.ID, first.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var view partyResponse
	decodeBody(t, recorder, &view)
	if view.Proposals != 1 {
		t.Errorf("proposals = %d, want 1 left", view.Proposals)
	}

	list := server.getAs(t, owner.ID, proposalsPath(party.ID))
	var remaining []proposalResponse
	decodeBody(t, list, &remaining)
	if len(remaining) != 1 || remaining[0].TmdbID != 12 {
		t.Errorf("remaining = %+v, want only the second movie", remaining)
	}
}

func TestWithdrawProposalRefusesAnotherParticipantsMovie(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-nosey-http", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	created := server.propose(t, owner.ID, party.ID, 603)

	var first proposalResponse
	decodeBody(t, created, &first)
	nosy := server.createMember(t, "sub-nosey-http-2", "Bob", entuser.RoleMEMBER)
	enrollMember(t, server, party.ID, nosy.ID)

	recorder := server.deleteAs(t, nosy.ID, proposalPath(party.ID, first.ID))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "not_your_proposal" {
		t.Errorf("code = %q, want not_your_proposal", body.Error.Code)
	}
}

func TestWithdrawProposalLetsAnAdministratorAct(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)
	created := server.propose(t, owner.ID, party.ID, 603)

	var first proposalResponse
	decodeBody(t, created, &first)
	admin := server.createMember(t, "sub-admin-http", "Root", entuser.RoleADMIN)

	recorder := server.deleteAs(t, admin.ID, proposalPath(party.ID, first.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestWithdrawProposalReportsAMissingProposal(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.deleteAs(t, owner.ID, proposalPath(party.ID, 9999))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "proposal_not_found" {
		t.Errorf("code = %q, want proposal_not_found", body.Error.Code)
	}
}

func TestWithdrawProposalRejectsAMalformedIdentifier(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.deleteAs(t, owner.ID, partyPath("/%d/proposals/not-a-number", party.ID))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "invalid_proposal_id" {
		t.Errorf("code = %q, want invalid_proposal_id", body.Error.Code)
	}
}

func TestWithdrawProposalRequiresACSRFToken(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	r := server.withSession(t, owner.ID, httptest.NewRequest(http.MethodDelete, proposalPath(party.ID, 1), nil))
	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestTMDBSearchRequiresASignedInCaller(t *testing.T) {
	server, _ := tmdbTestServer(t, "", "", "")

	recorder := server.get(apiPrefix + "/tmdb/search?q=alien")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestTMDBSearchReportsAnUnconfiguredProvider(t *testing.T) {
	server := newAuthTestServer(t, nil)
	server.server.tmdb = tmdb.NewClient(config.TMDBConfig{}, nil, discardLogger())
	member := server.createMember(t, "sub-tmdb-unset", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, apiPrefix+"/tmdb/search?q=alien")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "tmdb_not_configured" {
		t.Errorf("code = %q, want tmdb_not_configured", body.Error.Code)
	}
}

func TestTMDBSearchRequiresAQuery(t *testing.T) {
	server, _ := tmdbTestServer(t, "", "", "")
	member := server.createMember(t, "sub-tmdb-noquery", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, apiPrefix+"/tmdb/search")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "search_query_required" {
		t.Errorf("code = %q, want search_query_required", body.Error.Code)
	}
}

func TestTMDBSearchReturnsTheProviderResults(t *testing.T) {
	server, _ := tmdbTestServer(t,
		`{"results":[{"id":2,"title":"A Sequel","popularity":9.0,"poster_path":"/two.jpg"}]}`,
		`{"results":[{"known_for":[{"media_type":"movie","id":3,"title":"Someone Else","popularity":7.0},
			{"media_type":"tv","id":4,"title":"A Series","popularity":99.0}]}]}`,
		"")
	member := server.createMember(t, "sub-tmdb-search", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, apiPrefix+"/tmdb/search?q=alien")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []tmdb.Movie
	decodeBody(t, recorder, &body)

	if len(body) != 2 {
		t.Fatalf("movies = %d, want the two movies and no television entry", len(body))
	}
	if body[0].TMDBID != 2 || body[1].TMDBID != 3 {
		t.Errorf("order = %d / %d, want the most popular first", body[0].TMDBID, body[1].TMDBID)
	}
	if body[0].PosterURL != "https://images.example/w500/two.jpg" {
		t.Errorf("poster_url = %q, want the configured image base", body[0].PosterURL)
	}
}

func TestTMDBDetailsReturnsTheCredits(t *testing.T) {
	server, _ := tmdbTestServer(t, "", "", `{
		"id":42,"title":"From Below","poster_path":"/forty.jpg","runtime":118,
		"genres":[{"name":"Drama"}],
		"credits":{"crew":[{"name":"The Director","job":"Director"}],
			"cast":[{"name":"First"},{"name":"Second"}]}
	}`)
	member := server.createMember(t, "sub-tmdb-details", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, apiPrefix+"/tmdb/movies/42")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body tmdb.Details
	decodeBody(t, recorder, &body)

	if body.TMDBID != 42 || body.Title != "From Below" {
		t.Errorf("details = %+v, want the provider answer", body)
	}
	if body.Director != "The Director" {
		t.Errorf("director = %q, want The Director", body.Director)
	}
	if len(body.Actors) != 2 {
		t.Errorf("actors = %v, want the two billed ones", body.Actors)
	}
}

func TestTMDBDetailsRejectsAMalformedIdentifier(t *testing.T) {
	server, _ := tmdbTestServer(t, "", "", "")
	member := server.createMember(t, "sub-tmdb-bad", "Alice", entuser.RoleMEMBER)

	recorder := server.getAs(t, member.ID, apiPrefix+"/tmdb/movies/nope")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestTMDBSearchDoesNotLeakTheProviderKey(t *testing.T) {
	server := newAuthTestServer(t, func(cfg *config.Config) {
		cfg.TMDB.APIKey = "test-key"
		cfg.TMDB.ImageBase = "https://images.example/w500"
	})
	// A provider failure is the one answer that could carry the request URL,
	// which is where the key travels.
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failing.Close)
	server.server.tmdb = tmdb.NewClientAt(server.cfg.TMDB, failing.URL, nil, discardLogger())

	member := server.createMember(t, "sub-tmdb-key", "Alice", entuser.RoleMEMBER)
	recorder := server.getAs(t, member.ID, apiPrefix+"/tmdb/search?q=alien")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (body %q)", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "test-key") {
		t.Errorf("the answer %q leaks the provider key", recorder.Body.String())
	}
}

// ownerOf loads the member account that owns a party built by the fixture.
func ownerOf(t *testing.T, server authTestServer, party *ent.Party) *ent.User {
	t.Helper()

	row, err := server.client.User.Get(context.Background(), party.OwnerID)
	if err != nil {
		t.Fatalf("loading the owner: %v", err)
	}
	return row
}

// partyWithQuota creates a party owned by a member with the given proposal
// quota, written straight to the database so the quota is exact.
func partyWithQuota(t *testing.T, server authTestServer, ownerID, maxProposals int) *ent.Party {
	t.Helper()

	party, err := server.client.Party.Create().
		SetName("Movie night").
		SetOwnerID(ownerID).
		SetStatus(entparty.StatusOPEN).
		SetMaxProposals(maxProposals).
		SetMaxVetos(domain.DefaultMaxVetos).
		SetInviteEnabled(true).
		Save(context.Background())
	if err != nil {
		t.Fatalf("creating the party: %v", err)
	}

	if _, err := server.client.PartyParticipant.Create().
		SetPartyID(party.ID).
		SetUserID(ownerID).
		SetRole(entparticipant.RoleOWNER).
		Save(context.Background()); err != nil {
		t.Fatalf("enrolling the owner: %v", err)
	}
	return party
}

// enrollMember adds a member participant row to a party.
func enrollMember(t *testing.T, server authTestServer, partyID, userID int) {
	t.Helper()

	if _, err := server.client.PartyParticipant.Create().
		SetPartyID(partyID).
		SetUserID(userID).
		SetRole(entparticipant.RoleMEMBER).
		Save(context.Background()); err != nil {
		t.Fatalf("enrolling the member: %v", err)
	}
}

func TestProposeTakesTheTitleFromTheCatalogue(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	// A client that still sends a title of its own is refused outright rather
	// than having its title stored.
	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID),
		`{"tmdb_id":603,"title":"Made up","poster_path":"/../../evil"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	recorder = server.propose(t, owner.ID, party.ID, 603)
	var body proposalResponse
	decodeBody(t, recorder, &body)
	if body.Title != "The Matrix" || body.PosterPath != "/matrix.jpg" {
		t.Fatalf("proposal = (%q, %q), want the catalogue values", body.Title, body.PosterPath)
	}
}

func TestProposeReportsAMovieTheCatalogueDoesNotKnow(t *testing.T) {
	server := newAuthTestServer(t, nil)
	party, _ := server.partyWithInvite(t, entparty.StatusOPEN, true)
	owner := ownerOf(t, server, party)

	recorder := server.postAs(t, owner.ID, proposalsPath(party.ID), proposeBody(999999))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "movie_not_found" {
		t.Errorf("code = %q, want movie_not_found", body.Error.Code)
	}
}
