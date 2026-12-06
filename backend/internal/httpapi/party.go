package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/domain"
	"github.com/imeghazi/jellypick/backend/internal/party"
)

// inviteJoinPath is the single page application route that accepts an invite
// token. The backend builds the absolute link from it so a client never has to
// guess the shape of the frontend route.
const inviteJoinPath = "/parties/%d/join"

// createPartyRequest is the body accepted when a party is created.
type createPartyRequest struct {
	// Name is the display name of the party.
	Name string `json:"name"`
	// MaxProposals is the per-participant proposal quota, zero for the default.
	MaxProposals int `json:"max_proposals"`
	// MaxVetos is the per-participant veto quota, zero for the default.
	MaxVetos int `json:"max_vetos"`
}

// updatePartyRequest is the body accepted when a party is configured. A field
// left out of the body keeps its current value, which is why the quotas are
// pointers.
type updatePartyRequest struct {
	// Name is the new display name.
	Name *string `json:"name,omitempty"`
	// MaxProposals is the new per-participant proposal quota.
	MaxProposals *int `json:"max_proposals,omitempty"`
	// MaxVetos is the new per-participant veto quota.
	MaxVetos *int `json:"max_vetos,omitempty"`
}

// toggleInviteRequest is the body accepted when an invite link is switched.
type toggleInviteRequest struct {
	// Enabled switches the invite link on or off.
	Enabled bool `json:"enabled"`
}

// partyResponse is the public view of a party.
type partyResponse struct {
	// ID is the party identifier.
	ID int `json:"id"`
	// Name is the display name.
	Name string `json:"name"`
	// Status is the lifecycle stage.
	Status string `json:"status"`
	// OwnerID is the member who created the party.
	OwnerID int `json:"owner_id"`
	// MaxProposals is the per-participant proposal quota.
	MaxProposals int `json:"max_proposals"`
	// MaxVetos is the per-participant veto quota.
	MaxVetos int `json:"max_vetos"`
	// Role is the caller's place in the party, "NONE" when they do not take part.
	Role string `json:"role"`
	// ParticipantID is the caller's participant row, absent when they do not take
	// part in the party or when the view was built from a join outcome.
	ParticipantID int `json:"participant_id,omitempty"`
	// Participants counts every participant row.
	Participants int `json:"participants"`
	// Proposals counts the movies submitted so far, omitted on a list entry.
	Proposals int `json:"proposals,omitempty"`
	// InviteEnabled reports whether the invite link is currently accepted.
	InviteEnabled bool `json:"invite_enabled"`
	// CreatedAt is when the party was created.
	CreatedAt time.Time `json:"created_at"`
	// ClosedAt is when the party closed, absent while it is still running.
	ClosedAt *time.Time `json:"closed_at,omitempty"`
}

// createdPartyResponse adds the one-time invite token to a party view.
type createdPartyResponse struct {
	// Party is the party as every other client sees it.
	Party partyResponse `json:"party"`
	// InviteToken is the plaintext invite token, returned exactly once.
	InviteToken string `json:"invite_token"`
	// InviteURL is the absolute link a host can share.
	InviteURL string `json:"invite_url"`
}

// inviteResponse carries a freshly generated invite token.
type inviteResponse struct {
	// InviteToken is the plaintext invite token, returned exactly once.
	InviteToken string `json:"invite_token"`
	// InviteURL is the absolute link a host can share.
	InviteURL string `json:"invite_url"`
}

// handleCreateParty creates a party and enrolls the caller as its owner.
func (s *Server) handleCreateParty(w http.ResponseWriter, r *http.Request) {
	var body createPartyRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	created, apiErr := s.parties.Create(r.Context(), principalFrom(r.Context()), party.CreateInput{
		Name:         body.Name,
		MaxProposals: body.MaxProposals,
		MaxVetos:     body.MaxVetos,
	})
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	view, readErr := s.readParty(r, created.Party.ID)
	if readErr != nil {
		writeError(w, s.logger, readErr)
		return
	}

	writeJSON(w, http.StatusCreated, createdPartyResponse{
		Party:       view,
		InviteToken: created.InviteToken,
		InviteURL:   s.inviteURL(created.Party.ID, created.InviteToken),
	})
}

// handleListParties returns the parties the caller takes part in, or every party
// for an administrator.
func (s *Server) handleListParties(w http.ResponseWriter, r *http.Request) {
	summaries, apiErr := s.parties.List(r.Context(), principalFrom(r.Context()))
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]partyResponse, 0, len(summaries))
	for _, summary := range summaries {
		responses = append(responses, partyResponseFrom(
			summary.Party, summary.Role, summary.ParticipantID, summary.Participants, 0))
	}

	writeJSON(w, http.StatusOK, responses)
}

// handleGetParty returns one party together with the caller's place in it.
func (s *Server) handleGetParty(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	detail, apiErr := s.parties.Get(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, partyResponseFrom(
		detail.Party, detail.Role, detail.ParticipantID, detail.Participants, detail.Proposals))
}

// handleUpdateParty applies the settings an owner sent.
func (s *Server) handleUpdateParty(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body updatePartyRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	_, apiErr = s.parties.Update(r.Context(), principalFrom(r.Context()), partyID,
		party.UpdateInput{Name: derefString(body.Name), MaxProposals: body.MaxProposals, MaxVetos: body.MaxVetos})
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	view, readErr := s.readParty(r, partyID)
	if readErr != nil {
		writeError(w, s.logger, readErr)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// handleAdvanceParty moves the party to the next lifecycle stage.
func (s *Server) handleAdvanceParty(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	_, apiErr = s.parties.Advance(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	view, readErr := s.readParty(r, partyID)
	if readErr != nil {
		writeError(w, s.logger, readErr)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// handleRotateInvite issues a new invite token and invalidates the previous one.
func (s *Server) handleRotateInvite(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	token, apiErr := s.parties.RotateInvite(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, inviteResponse{
		InviteToken: token,
		InviteURL:   s.inviteURL(partyID, token),
	})
}

// handleToggleInvite switches the invite link without destroying the token.
func (s *Server) handleToggleInvite(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body toggleInviteRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	_, apiErr = s.parties.ToggleInvite(r.Context(), principalFrom(r.Context()), partyID, body.Enabled)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	view, readErr := s.readParty(r, partyID)
	if readErr != nil {
		writeError(w, s.logger, readErr)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// readParty loads a party the caller may see and renders the public view, so a
// mutation answers with the same shape and the same real counts as the read.
func (s *Server) readParty(r *http.Request, partyID int) (partyResponse, *apierr.Error) {
	detail, apiErr := s.parties.Get(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		return partyResponse{}, apiErr
	}
	return partyResponseFrom(
		detail.Party, detail.Role, detail.ParticipantID, detail.Participants, detail.Proposals), nil
}

// partyResponseFrom turns a stored party into the public view.
//
// The stored closing time is a plain timestamp whose zero value means "never
// closed", so it is reported as absent instead of as a misleading date.
func partyResponseFrom(row *ent.Party, role domain.PartyRole, participantID, participants, proposals int) partyResponse {
	response := partyResponse{
		ID:            row.ID,
		Name:          row.Name,
		Status:        string(row.Status),
		OwnerID:       row.OwnerID,
		MaxProposals:  row.MaxProposals,
		MaxVetos:      row.MaxVetos,
		Role:          role.String(),
		ParticipantID: participantID,
		Participants:  participants,
		Proposals:     proposals,
		InviteEnabled: row.InviteEnabled,
		CreatedAt:     row.CreatedAt,
	}
	if !row.ClosedAt.IsZero() {
		closedAt := row.ClosedAt
		response.ClosedAt = &closedAt
	}
	return response
}

// inviteURL builds the absolute link a host shares with the people they want in
// the party. The token rides along as a query parameter so the link works on its
// own, which is the whole point of an invite-only party.
func (s *Server) inviteURL(partyID int, token string) string {
	return s.cfg.Server.PublicBaseURL +
		fmt.Sprintf(inviteJoinPath, partyID) +
		"?token=" + url.QueryEscape(token)
}

// pathID reads the party identifier from the path and reports a bad request when
// it is missing or not a number.
func pathID(r *http.Request) (int, *apierr.Error) {
	raw := r.PathValue("id")
	if raw == "" {
		return 0, apierr.BadRequest("invalid_party_id", "the party identifier is required")
	}

	partyID, err := strconv.Atoi(raw)
	if err != nil || partyID < 1 {
		return 0, apierr.BadRequest("invalid_party_id", "the party identifier must be a positive number")
	}
	return partyID, nil
}

// derefString returns the value behind a pointer, or the empty string when the
// pointer is nil, which keeps an absent field out of the update.
func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
