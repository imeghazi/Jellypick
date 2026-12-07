package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/proposal"
)

// proposeRequest is the body accepted when a movie is submitted.
//
// Only the identifier is accepted: the title and the poster are read from the
// catalogue, so a participant cannot store a made-up title or poster path.
type proposeRequest struct {
	// TmdbID is the provider identifier of the movie.
	TmdbID int `json:"tmdb_id"`
}

// proposalResponse is the public view of a proposal.
type proposalResponse struct {
	// ID is the proposal identifier.
	ID int `json:"id"`
	// TmdbID is the provider identifier of the movie.
	TmdbID int `json:"tmdb_id"`
	// Title is the movie title.
	Title string `json:"title"`
	// PosterPath is the relative poster path, absent when the movie has none.
	PosterPath string `json:"poster_path,omitempty"`
	// PosterURL is the absolute poster URL, absent when the movie has none.
	PosterURL string `json:"poster_url,omitempty"`
	// AuthorID is the participant row that submitted it.
	AuthorID int `json:"author_id"`
	// Author is the display name of that participant.
	Author string `json:"author"`
	// Vetos counts the veto votes already cast against it.
	Vetos int `json:"vetos"`
	// CreatedAt is when the movie was submitted.
	CreatedAt time.Time `json:"created_at"`
}

// handleListProposals returns the movies proposed to a party.
func (s *Server) handleListProposals(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	items, apiErr := s.proposals.List(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]proposalResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, s.proposalResponseFrom(item))
	}
	writeJSON(w, http.StatusOK, responses)
}

// handlePropose submits a movie to a party the caller takes part in.
func (s *Server) handlePropose(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body proposeRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	item, apiErr := s.proposals.Propose(r.Context(), principalFrom(r.Context()), partyID,
		proposal.ProposeInput{
			TMDBID:  body.TmdbID,
			Resolve: s.resolveMovie,
		})
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusCreated, s.proposalResponseFrom(item))
}

// resolveMovie reads the title and the poster of a movie from the catalogue.
func (s *Server) resolveMovie(ctx context.Context, tmdbID int) (string, string, *apierr.Error) {
	details, err := s.tmdb.Details(ctx, tmdbID)
	if err != nil {
		return "", "", err
	}
	return details.Title, details.PosterPath, nil
}

// handleWithdrawProposal removes a movie from a party.
func (s *Server) handleWithdrawProposal(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	proposalID, apiErr := pathNumber(r, "proposalID", "invalid_proposal_id", "the proposal identifier")
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	if _, apiErr := s.proposals.Withdraw(r.Context(), principalFrom(r.Context()), partyID, proposalID); apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	// The party view carries the proposal count, so the answer refreshes it
	// without the client having to guess what withdrawn means for the total.
	view, readErr := s.readParty(r, partyID)
	if readErr != nil {
		writeError(w, s.logger, readErr)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// handleTMDBSearch returns the movies matching a query.
func (s *Server) handleTMDBSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")

	movies, apiErr := s.tmdb.Search(r.Context(), query)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, movies)
}

// handleTMDBDetails returns the metadata of one movie.
func (s *Server) handleTMDBDetails(w http.ResponseWriter, r *http.Request) {
	tmdbID, apiErr := pathNumber(r, "tmdbID", "invalid_tmdb_id", "the movie identifier")
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	details, apiErr := s.tmdb.Details(r.Context(), tmdbID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, details)
}

// proposalResponseFrom turns a stored proposal into the public view, resolving
// the poster path against the configured image base.
func (s *Server) proposalResponseFrom(item proposal.Item) proposalResponse {
	response := proposalResponse{
		ID:         item.Proposal.ID,
		TmdbID:     item.Proposal.TmdbID,
		Title:      item.Proposal.Title,
		AuthorID:   item.Proposal.AuthorID,
		Author:     item.Author,
		Vetos:      item.Vetos,
		CreatedAt:  item.Proposal.CreatedAt,
		PosterPath: item.Proposal.PosterPath,
	}
	if item.Proposal.PosterPath != "" {
		response.PosterURL = s.tmdb.PosterURL(item.Proposal.PosterPath)
	}
	return response
}

// pathNumber reads a positive integer path parameter and reports a typed error
// when it is missing or malformed.
func pathNumber(r *http.Request, name, code, subject string) (int, *apierr.Error) {
	raw := r.PathValue(name)
	if raw == "" {
		return 0, apierr.BadRequest(code, subject+" is required")
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, apierr.BadRequest(code, subject+" must be a positive number")
	}
	return value, nil
}
