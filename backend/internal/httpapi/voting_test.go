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

// putAs performs an authenticated, CSRF-protected PUT request.
func (a authTestServer) putAs(t *testing.T, userID int, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := a.withSession(t, userID, httptest.NewRequest(http.MethodPut, path, strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	return a.do(a.withCSRF(t, r))
}

// postAsCookie performs an authenticated, CSRF-protected POST with a cookie that
// is not a member session, which is how a guest drives a write endpoint.
func (a authTestServer) postAsCookie(t *testing.T, cookie *http.Cookie, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.AddCookie(cookie)
	r.Header.Set("Content-Type", "application/json")
	return a.do(a.withCSRF(t, r))
}

// putAsCookie performs an authenticated, CSRF-protected PUT with a cookie that
// is not a member session.
func (a authTestServer) putAsCookie(t *testing.T, cookie *http.Cookie, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	r.AddCookie(cookie)
	r.Header.Set("Content-Type", "application/json")
	return a.do(a.withCSRF(t, r))
}

// vetoesPath builds the path of the veto collection of a party.
func vetoesPath(partyID int) string {
	return partyPath("/%d/vetoes", partyID)
}

// ballotPath builds the path of the ranking of a party.
func ballotPath(partyID int) string {
	return partyPath("/%d/ballot", partyID)
}

// ballotsPath builds the path of every ranking of a party.
func ballotsPath(partyID int) string {
	return partyPath("/%d/ballots", partyID)
}

// resultsPath builds the path of the outcome of a party.
func resultsPath(partyID int) string {
	return partyPath("/%d/results", partyID)
}

// vetoBody builds the body of a veto request.
func vetoBody(proposalID int) string {
	return fmt.Sprintf(`{"proposal_id":%d}`, proposalID)
}

// ballotBody builds the body of a ranking request from proposal identifiers.
func ballotBody(ids ...int) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%d", id))
	}
	return `{"rankings":[` + strings.Join(parts, ",") + `]}`
}

// partyWithVotingQuota creates a party owned by a member with explicit quotas
// and an invite link, written straight to the database so the limits are exact.
func partyWithVotingQuota(t *testing.T, server authTestServer, ownerID, maxProposals, maxVetos int) *ent.Party {
	t.Helper()

	party, err := server.client.Party.Create().
		SetName("Movie night").
		SetOwnerID(ownerID).
		SetStatus(entparty.StatusOPEN).
		SetMaxProposals(maxProposals).
		SetMaxVetos(maxVetos).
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

// addProposalRow writes a proposal straight to the database, because the propose
// endpoint only accepts movies while a party is still open.
func addProposalRow(t *testing.T, server authTestServer, partyID, authorRowID, tmdbID int, title string) *ent.Proposal {
	t.Helper()

	row, err := server.client.Proposal.Create().
		SetTmdbID(tmdbID).
		SetTitle(title).
		SetPartyID(partyID).
		SetAuthorID(authorRowID).
		Save(context.Background())
	if err != nil {
		t.Fatalf("creating the proposal: %v", err)
	}
	return row
}

// participantRowOf loads the participant row a member holds inside a party.
func participantRowOf(t *testing.T, server authTestServer, partyID, userID int) *ent.PartyParticipant {
	t.Helper()

	row, err := server.client.PartyParticipant.Query().
		Where(
			entparticipant.PartyIDEQ(partyID),
			entparticipant.UserIDEQ(userID),
		).
		Only(context.Background())
	if err != nil {
		t.Fatalf("loading the participant row: %v", err)
	}
	return row
}

// setPartyStatus moves a party to another lifecycle stage.
func setPartyStatus(t *testing.T, server authTestServer, partyID int, status entparty.Status) {
	t.Helper()

	if _, err := server.client.Party.UpdateOneID(partyID).
		SetStatus(status).
		Save(context.Background()); err != nil {
		t.Fatalf("advancing the party: %v", err)
	}
}

// enableInvite issues an invite token for a party and returns the plain token,
// so a guest can join it.
func enableInvite(t *testing.T, server authTestServer, partyID int) string {
	t.Helper()

	token, hash, err := authn.NewToken()
	if err != nil {
		t.Fatalf("generating the invite token: %v", err)
	}
	if _, err := server.client.Party.UpdateOneID(partyID).
		SetInviteTokenHash(hash).
		SetInviteEnabled(true).
		Save(context.Background()); err != nil {
		t.Fatalf("enabling the invite link: %v", err)
	}
	return token
}

func TestCastVetoStoresTheRemoval(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	setPartyStatus(t, server, party.ID, entparty.StatusVETOING)

	recorder := server.postAs(t, owner.ID, vetoesPath(party.ID), vetoBody(movie.ID))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body vetoResponse
	decodeBody(t, recorder, &body)
	if body.ProposalID != movie.ID {
		t.Errorf("proposal id = %d, want %d", body.ProposalID, movie.ID)
	}
	if body.Title != "The Matrix" {
		t.Errorf("title = %q, want The Matrix", body.Title)
	}
	if body.Vetoer != "Host" {
		t.Errorf("vetoer = %q, want Host", body.Vetoer)
	}
	if body.CreatedAt.IsZero() {
		t.Error("the veto time must be stamped")
	}
}

func TestCastVetoRequiresAuthentication(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-anon", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	recorder := server.postAnonymous(t, vetoesPath(party.ID), vetoBody(1))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCastVetoRequiresCSRF(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-csrf", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	r := server.withSession(t, owner.ID, httptest.NewRequest(http.MethodPost,
		vetoesPath(party.ID), strings.NewReader(vetoBody(1))))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCastVetoRefusesAMovieOfAnotherParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-foreign", "Host", entuser.RoleMEMBER)
	first := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	second := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	row := participantRowOf(t, server, first.ID, owner.ID)
	foreign := addProposalRow(t, server, second.ID, row.ID, 603, "The Matrix")
	setPartyStatus(t, server, first.ID, entparty.StatusVETOING)

	recorder := server.postAs(t, owner.ID, vetoesPath(first.ID), vetoBody(foreign.ID))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCastVetoRefusesAStranger(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-stranger", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	setPartyStatus(t, server, party.ID, entparty.StatusVETOING)

	stranger := server.createMember(t, "sub-stranger-veto", "Bob", entuser.RoleMEMBER)

	recorder := server.postAs(t, stranger.ID, vetoesPath(party.ID), vetoBody(movie.ID))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestListVetoesIsEmptyWhenNothingWasVetoed(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-empty", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	recorder := server.getAs(t, owner.ID, vetoesPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}
	if strings.TrimSpace(recorder.Body.String()) != "[]" {
		t.Errorf("body = %q, want an empty array", recorder.Body.String())
	}
}

func TestListVetoesReturnsEveryRemoval(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-list", "Host", entuser.RoleMEMBER)
	party := partyWithVotingQuota(t, server, owner.ID, domain.DefaultMaxProposals, 2)
	row := participantRowOf(t, server, party.ID, owner.ID)
	first := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	second := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	setPartyStatus(t, server, party.ID, entparty.StatusVETOING)

	server.postAs(t, owner.ID, vetoesPath(party.ID), vetoBody(first.ID))
	server.postAs(t, owner.ID, vetoesPath(party.ID), vetoBody(second.ID))

	recorder := server.getAs(t, owner.ID, vetoesPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []vetoResponse
	decodeBody(t, recorder, &body)
	if len(body) != 2 {
		t.Fatalf("veto count = %d, want 2", len(body))
	}
	if body[0].Title != "The Matrix" || body[1].Title != "Alien" {
		t.Errorf("titles = %q / %q, want The Matrix / Alien", body[0].Title, body[1].Title)
	}
}

func TestListVetoesRefuseAnAnonymousCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-veto-anonlist", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	recorder := server.get(vetoesPath(party.ID))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCastBallotStoresTheRanking(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	first := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	second := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	recorder := server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(second.ID, first.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []rankedResponse
	decodeBody(t, recorder, &body)
	if len(body) != 2 {
		t.Fatalf("ranking length = %d, want 2", len(body))
	}
	if body[0].Rank != 1 || body[0].ProposalID != second.ID {
		t.Errorf("first choice = rank %d movie %d, want rank 1 movie %d", body[0].Rank, body[0].ProposalID, second.ID)
	}
	if body[1].Rank != 2 || body[1].ProposalID != first.ID {
		t.Errorf("second choice = rank %d movie %d, want rank 2 movie %d", body[1].Rank, body[1].ProposalID, first.ID)
	}
}

func TestCastBallotRequiresCSRF(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-csrf", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	r := server.withSession(t, owner.ID, httptest.NewRequest(http.MethodPut,
		ballotPath(party.ID), strings.NewReader(ballotBody(movie.ID))))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(r)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestCastBallotRefusesAnEmptyRanking(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-empty", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	recorder := server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody())
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "ranking_required" {
		t.Errorf("code = %q, want ranking_required", body.Error.Code)
	}
}

func TestCastBallotRefusesARepeatedMovie(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-dup", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	recorder := server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(movie.ID, movie.ID))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "duplicate_ranking" {
		t.Errorf("code = %q, want duplicate_ranking", body.Error.Code)
	}
}

func TestCastBallotRefusesAVetoedMovie(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-vetoed", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	setPartyStatus(t, server, party.ID, entparty.StatusVETOING)

	server.postAs(t, owner.ID, vetoesPath(party.ID), vetoBody(movie.ID))
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	recorder := server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(movie.ID))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "proposal_vetoed" {
		t.Errorf("code = %q, want proposal_vetoed", body.Error.Code)
	}
}

func TestCastBallotRefusesOutsideTheVotingStage(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-stage", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")

	recorder := server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(movie.ID))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body errorEnvelope
	decodeBody(t, recorder, &body)
	if body.Error.Code != "party_not_voting" {
		t.Errorf("code = %q, want party_not_voting", body.Error.Code)
	}
}

func TestMyBallotIsEmptyBeforeRanking(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-mine", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	recorder := server.getAs(t, owner.ID, ballotPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}
	if strings.TrimSpace(recorder.Body.String()) != "[]" {
		t.Errorf("body = %q, want an empty array", recorder.Body.String())
	}
}

func TestMyBallotReturnsOnlyTheCallersRanking(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-only", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	first := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	second := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	bob := server.createMember(t, "sub-bob-ballot", "Bob", entuser.RoleMEMBER)
	enrollMember(t, server, party.ID, bob.ID)

	server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(first.ID, second.ID))
	server.putAs(t, bob.ID, ballotPath(party.ID), ballotBody(second.ID, first.ID))

	recorder := server.getAs(t, owner.ID, ballotPath(party.ID))
	var body []rankedResponse
	decodeBody(t, recorder, &body)
	if len(body) != 2 {
		t.Fatalf("ranking length = %d, want 2", len(body))
	}
	if body[0].ProposalID != first.ID {
		t.Errorf("first choice = movie %d, want %d", body[0].ProposalID, first.ID)
	}
}

func TestListBallotsGroupsEveryRanking(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballots", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	first := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	second := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	bob := server.createMember(t, "sub-bob-ballots", "Bob", entuser.RoleMEMBER)
	enrollMember(t, server, party.ID, bob.ID)

	server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(first.ID, second.ID))
	server.putAs(t, bob.ID, ballotPath(party.ID), ballotBody(second.ID))

	sealed := server.getAs(t, owner.ID, ballotsPath(party.ID))
	if sealed.Code != http.StatusConflict {
		t.Fatalf("ballots while voting: status = %d, want 409 (body %q)", sealed.Code, sealed.Body.String())
	}
	if sealed = server.getAs(t, owner.ID, resultsPath(party.ID)); sealed.Code != http.StatusConflict {
		t.Fatalf("results while voting: status = %d, want 409 (body %q)", sealed.Code, sealed.Body.String())
	}
	setPartyStatus(t, server, party.ID, entparty.StatusCLOSED)

	recorder := server.getAs(t, owner.ID, ballotsPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []ballotResponse
	decodeBody(t, recorder, &body)
	if len(body) != 2 {
		t.Fatalf("ballot count = %d, want 2", len(body))
	}
	if body[0].Participant != "Host" || len(body[0].Rankings) != 2 {
		t.Errorf("first ballot = %q with %d rankings, want Host with 2", body[0].Participant, len(body[0].Rankings))
	}
	if body[1].Participant != "Bob" || len(body[1].Rankings) != 1 {
		t.Errorf("second ballot = %q with %d rankings, want Bob with 1", body[1].Participant, len(body[1].Rankings))
	}
}

func TestResultsReturnsTheOutcomeBestFirst(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-results", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	first := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	second := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	third := addProposalRow(t, server, party.ID, row.ID, 98, "Fargo")
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	bob := server.createMember(t, "sub-bob-results", "Bob", entuser.RoleMEMBER)
	enrollMember(t, server, party.ID, bob.ID)

	server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(first.ID, second.ID, third.ID))
	server.putAs(t, bob.ID, ballotPath(party.ID), ballotBody(second.ID, third.ID, first.ID))
	setPartyStatus(t, server, party.ID, entparty.StatusCLOSED)

	recorder := server.getAs(t, owner.ID, resultsPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []resultResponse
	decodeBody(t, recorder, &body)
	if len(body) != 3 {
		t.Fatalf("result count = %d, want 3", len(body))
	}

	// The host gives 3/2/1 and Bob 3/2/1 the other way round: Alien 5, Matrix 4, Fargo 3.
	want := []resultResponse{
		{ProposalID: second.ID, Title: "Alien", Score: 5, Rank: 1},
		{ProposalID: first.ID, Title: "The Matrix", Score: 4, Rank: 2},
		{ProposalID: third.ID, Title: "Fargo", Score: 3, Rank: 3},
	}
	for i, expected := range want {
		if body[i].ProposalID != expected.ProposalID || body[i].Score != expected.Score || body[i].Rank != expected.Rank {
			t.Errorf("position %d = movie %d score %d rank %d, want movie %d score %d rank %d",
				i, body[i].ProposalID, body[i].Score, body[i].Rank, expected.ProposalID, expected.Score, expected.Rank)
		}
		if body[i].Vetoed {
			t.Errorf("position %d must not be reported as vetoed", i)
		}
	}
	if body[0].Author != "Host" {
		t.Errorf("author = %q, want Host", body[0].Author)
	}
}

func TestResultsReportTheVetoedMoviesLast(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-results-veto", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	first := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	second := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	third := addProposalRow(t, server, party.ID, row.ID, 98, "Fargo")
	setPartyStatus(t, server, party.ID, entparty.StatusVETOING)

	server.postAs(t, owner.ID, vetoesPath(party.ID), vetoBody(third.ID))
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	server.putAs(t, owner.ID, ballotPath(party.ID), ballotBody(first.ID, second.ID))
	setPartyStatus(t, server, party.ID, entparty.StatusCLOSED)

	recorder := server.getAs(t, owner.ID, resultsPath(party.ID))
	var body []resultResponse
	decodeBody(t, recorder, &body)
	if len(body) != 3 {
		t.Fatalf("result count = %d, want 3", len(body))
	}

	last := body[2]
	if !last.Vetoed || last.ProposalID != third.ID {
		t.Fatalf("the last position must be the vetoed movie, got %+v", last)
	}
	if last.Score != 0 || last.Rank != 0 {
		t.Errorf("vetoed movie = score %d rank %d, want 0 and 0", last.Score, last.Rank)
	}
	if body[0].ProposalID != first.ID || body[0].Rank != 1 || body[0].Score != 2 {
		t.Errorf("first = movie %d score %d rank %d, want movie %d score 2 rank 1",
			body[0].ProposalID, body[0].Score, body[0].Rank, first.ID)
	}
}

func TestResultsRefuseAStranger(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-results-stranger", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	stranger := server.createMember(t, "sub-stranger-results", "Bob", entuser.RoleMEMBER)

	recorder := server.getAs(t, stranger.ID, resultsPath(party.ID))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestResultsRefuseAnAnonymousCaller(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-results-anon", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)

	recorder := server.get(resultsPath(party.ID))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", recorder.Code, recorder.Body.String())
	}
}

func TestVotingEndpointsRefuseAMissingParty(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-results-missing", "Host", entuser.RoleMEMBER)

	for _, path := range []string{vetoesPath(4242), ballotPath(4242), ballotsPath(4242), resultsPath(4242)} {
		recorder := server.getAs(t, owner.ID, path)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404 (body %q)", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestVotingEndpointsRefuseAMalformedPartyID(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-malformed", "Host", entuser.RoleMEMBER)

	for _, path := range []string{
		apiPrefix + "/parties/not-a-number/vetoes",
		apiPrefix + "/parties/not-a-number/ballot",
		apiPrefix + "/parties/not-a-number/ballots",
		apiPrefix + "/parties/not-a-number/results",
	} {
		recorder := server.getAs(t, owner.ID, path)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400 (body %q)", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestGuestCanVetoAndRank(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-guest-vote", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	row := participantRowOf(t, server, party.ID, owner.ID)
	movie := addProposalRow(t, server, party.ID, row.ID, 603, "The Matrix")
	other := addProposalRow(t, server, party.ID, row.ID, 12, "Alien")
	token := enableInvite(t, server, party.ID)

	guest := server.guestSession(t, party, token, "Guest Bob")
	setPartyStatus(t, server, party.ID, entparty.StatusVETOING)

	recorder := server.postAsCookie(t, guest, vetoesPath(party.ID), vetoBody(movie.ID))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("veto status = %d, want 201 (body %q)", recorder.Code, recorder.Body.String())
	}

	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	recorder = server.putAsCookie(t, guest, ballotPath(party.ID), ballotBody(other.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("ballot status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var body []rankedResponse
	decodeBody(t, recorder, &body)
	if len(body) != 1 || body[0].ProposalID != other.ID {
		t.Fatalf("ranking = %+v, want the single surviving movie", body)
	}

	setPartyStatus(t, server, party.ID, entparty.StatusCLOSED)
	recorder = server.getWith(t, guest, resultsPath(party.ID))
	if recorder.Code != http.StatusOK {
		t.Fatalf("results status = %d, want 200 (body %q)", recorder.Code, recorder.Body.String())
	}

	var results []resultResponse
	decodeBody(t, recorder, &results)
	if len(results) != 2 {
		t.Fatalf("result count = %d, want 2", len(results))
	}
}

func TestCastBallotRejectsAMalformedBody(t *testing.T) {
	server := newAuthTestServer(t, nil)
	owner := server.createMember(t, "sub-owner-ballot-bad", "Host", entuser.RoleMEMBER)
	party := partyWithQuota(t, server, owner.ID, domain.DefaultMaxProposals)
	setPartyStatus(t, server, party.ID, entparty.StatusVOTING)

	r := server.withSession(t, owner.ID, httptest.NewRequest(http.MethodPut,
		ballotPath(party.ID), strings.NewReader(`{"rankings":"nope"}`)))
	r.Header.Set("Content-Type", "application/json")

	recorder := server.do(server.withCSRF(t, r))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", recorder.Code, recorder.Body.String())
	}
}
