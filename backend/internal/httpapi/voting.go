package httpapi

import (
	"net/http"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/voting"
)

// vetoRequest is the body accepted when a movie is vetoed.
type vetoRequest struct {
	// ProposalID identifies the movie to remove.
	ProposalID int `json:"proposal_id"`
}

// ballotRequest is the body accepted when a ranking is submitted.
type ballotRequest struct {
	// Rankings lists the proposal identifiers in preference order, so the first
	// entry is the most preferred movie.
	Rankings []int `json:"rankings"`
}

// vetoResponse is the public view of a veto.
type vetoResponse struct {
	// ID is the veto identifier.
	ID int `json:"id"`
	// ProposalID identifies the movie that was vetoed.
	ProposalID int `json:"proposal_id"`
	// Title is the title of the vetoed movie.
	Title string `json:"title"`
	// Author is the display name of who proposed the movie.
	Author string `json:"author"`
	// Vetoer is the display name of who vetoed the movie.
	Vetoer string `json:"vetoer"`
	// CreatedAt is when the veto was cast.
	CreatedAt time.Time `json:"created_at"`
}

// rankedResponse is one position of a ranking.
type rankedResponse struct {
	// Rank is the position, 1 being the first choice.
	Rank int `json:"rank"`
	// ProposalID identifies the ranked movie.
	ProposalID int `json:"proposal_id"`
	// Title is the title of the ranked movie.
	Title string `json:"title"`
	// Author is the display name of who proposed the movie.
	Author string `json:"author"`
}

// ballotResponse is one participant's ranking.
type ballotResponse struct {
	// ParticipantID is the participant row that cast the ranking.
	ParticipantID int `json:"participant_id"`
	// Participant is the display name of the rater.
	Participant string `json:"participant"`
	// Rankings lists the ranked movies, most preferred first.
	Rankings []rankedResponse `json:"rankings"`
}

// resultResponse is one row of the outcome of a party.
type resultResponse struct {
	// ProposalID identifies the movie.
	ProposalID int `json:"proposal_id"`
	// Title is the title of the movie.
	Title string `json:"title"`
	// Author is the display name of who proposed the movie.
	Author string `json:"author"`
	// Score is the Borda score accumulated from every ballot.
	Score int `json:"score"`
	// Rank is the position among the ranked movies, and zero for a vetoed movie.
	Rank int `json:"rank"`
	// Vetoed reports whether the movie was removed during the veto stage.
	Vetoed bool `json:"vetoed"`
}

// handleListVetoes returns the movies vetoed in a party.
func (s *Server) handleListVetoes(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	items, apiErr := s.voting.ListVetoes(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]vetoResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, vetoResponseFrom(item))
	}
	writeJSON(w, http.StatusOK, responses)
}

// handleCastVeto removes one of the party's movies during the veto stage.
func (s *Server) handleCastVeto(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body vetoRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	item, apiErr := s.voting.CastVeto(r.Context(), principalFrom(r.Context()), partyID, body.ProposalID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusCreated, vetoResponseFrom(*item))
}

// handleCastBallot stores the caller's ranking, replacing any previous one.
func (s *Server) handleCastBallot(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body ballotRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	ranked, apiErr := s.voting.CastBallot(r.Context(), principalFrom(r.Context()), partyID, body.Rankings)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, rankedResponsesFrom(ranked))
}

// handleMyBallot returns the ranking the caller already submitted.
func (s *Server) handleMyBallot(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	ranked, apiErr := s.voting.MyBallot(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, rankedResponsesFrom(ranked))
}

// handleListBallots returns every ranking cast in a party, which is what a
// closed party shows while its outcome is being reviewed.
func (s *Server) handleListBallots(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	ballots, apiErr := s.voting.Ballots(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]ballotResponse, 0, len(ballots))
	for _, item := range ballots {
		responses = append(responses, ballotResponse{
			ParticipantID: item.ParticipantID,
			Participant:   item.Participant,
			Rankings:      rankedResponsesFrom(item.Rankings),
		})
	}
	writeJSON(w, http.StatusOK, responses)
}

// handleResults returns the outcome of a party, best first.
func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	items, apiErr := s.voting.Results(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]resultResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, resultResponse{
			ProposalID: item.ProposalID,
			Title:      item.Title,
			Author:     item.Author,
			Score:      item.Score,
			Rank:       item.Rank,
			Vetoed:     item.Vetoed,
		})
	}
	writeJSON(w, http.StatusOK, responses)
}

// vetoResponseFrom turns a stored veto into the public view.
func vetoResponseFrom(item voting.VetoItem) vetoResponse {
	return vetoResponse{
		ID:         item.ID,
		ProposalID: item.ProposalID,
		Title:      item.Title,
		Author:     item.Author,
		Vetoer:     item.Vetoer,
		CreatedAt:  item.CreatedAt,
	}
}

// rankedResponsesFrom turns a ranking into the public view, keeping the empty
// case an empty array rather than a null.
func rankedResponsesFrom(ranked []voting.RankedProposal) []rankedResponse {
	responses := make([]rankedResponse, 0, len(ranked))
	for _, item := range ranked {
		responses = append(responses, rankedResponse{
			Rank:       item.Rank,
			ProposalID: item.ProposalID,
			Title:      item.Title,
			Author:     item.Author,
		})
	}
	return responses
}
