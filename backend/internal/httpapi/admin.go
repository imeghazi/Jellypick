package httpapi

import (
	"net/http"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	"github.com/imeghazi/jellypick/backend/internal/admin"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// updateUserRequest is the body accepted when a member account changes tier.
type updateUserRequest struct {
	// Role is the tier to move the account to.
	Role string `json:"role"`
}

// adminPartyResponse is the public view of one party in the oversight list.
type adminPartyResponse struct {
	// ID is the party identifier.
	ID int `json:"id"`
	// Name is the party name.
	Name string `json:"name"`
	// Status is the current lifecycle stage.
	Status domain.PartyStatus `json:"status"`
	// Owner is the display name of the member who created the party.
	Owner string `json:"owner"`
	// Participants counts everyone taking part.
	Participants int `json:"participants"`
	// Proposals counts the movies submitted.
	Proposals int `json:"proposals"`
	// CreatedAt is when the party was created.
	CreatedAt time.Time `json:"created_at"`
	// ClosedAt is when the party reached its final stage, null while it runs.
	ClosedAt *time.Time `json:"closed_at"`
}

// adminParticipantResponse is one person taking part in a party.
type adminParticipantResponse struct {
	// ID is the participant row identifier.
	ID int `json:"id"`
	// Name is the display name shown inside the party.
	Name string `json:"name"`
	// Role is the place inside the party.
	Role domain.PartyRole `json:"role"`
	// Member reports whether the participant is a member account rather than a guest.
	Member bool `json:"member"`
}

// adminProposalResponse is one movie of a party as an administrator sees it.
type adminProposalResponse struct {
	// ID is the movie identifier.
	ID int `json:"id"`
	// Title is the movie title.
	Title string `json:"title"`
	// Author is the display name of who proposed the movie.
	Author string `json:"author"`
	// Vetos counts the veto votes cast against the movie.
	Vetos int `json:"vetos"`
}

// adminPartyDetailResponse is one party with its people and its movies.
type adminPartyDetailResponse struct {
	// Party is the summary of the party.
	Party adminPartyResponse `json:"party"`
	// Participants lists everyone taking part.
	Participants []adminParticipantResponse `json:"participants"`
	// Proposals lists the movies submitted.
	Proposals []adminProposalResponse `json:"proposals"`
}

// adminUserResponse is one member account.
type adminUserResponse struct {
	// ID is the account identifier.
	ID int `json:"id"`
	// DisplayName is the name shown inside a party.
	DisplayName string `json:"display_name"`
	// Email is the address the provider reported, empty when it reported none.
	Email string `json:"email"`
	// Role is the account tier.
	Role domain.UserRole `json:"role"`
	// Local reports whether the account came from the break-glass credentials.
	Local bool `json:"local"`
	// Sessions counts the sessions currently open for the account.
	Sessions int `json:"sessions"`
	// CreatedAt is when the account was first seen.
	CreatedAt time.Time `json:"created_at"`
}

// adminSessionResponse is one open session.
type adminSessionResponse struct {
	// ID is the session identifier.
	ID int `json:"id"`
	// Account is the display name of the account holding the session.
	Account string `json:"account"`
	// Kind is whether the session belongs to a member or a guest, rendered the
	// same way the signed-in account is.
	Kind string `json:"kind"`
	// IP is the client address recorded when the session opened.
	IP string `json:"ip"`
	// UserAgent is the client user agent recorded when the session opened.
	UserAgent string `json:"user_agent"`
	// CreatedAt is when the session opened.
	CreatedAt time.Time `json:"created_at"`
	// LastSeenAt is the last time the session was used.
	LastSeenAt time.Time `json:"last_seen_at"`
	// ExpiresAt is the absolute end of the session.
	ExpiresAt time.Time `json:"expires_at"`
}

// revokeResponse reports how many sessions an administrator ended.
type revokeResponse struct {
	// Revoked counts the sessions that were ended.
	Revoked int `json:"revoked"`
}

// handleAdminListParties returns every party, whatever the caller's place in it.
func (s *Server) handleAdminListParties(w http.ResponseWriter, r *http.Request) {
	parties, apiErr := s.admin.ListParties(r.Context(), principalFrom(r.Context()))
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]adminPartyResponse, 0, len(parties))
	for _, party := range parties {
		responses = append(responses, adminPartyResponseFrom(party))
	}
	writeJSON(w, http.StatusOK, responses)
}

// handleAdminGetParty returns one party with its people and its movies.
func (s *Server) handleAdminGetParty(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	detail, apiErr := s.admin.GetParty(r.Context(), principalFrom(r.Context()), partyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, adminPartyDetailResponse{
		Party:        adminPartyResponseFrom(detail.Party),
		Participants: adminParticipantsFrom(detail.Participants),
		Proposals:    adminProposalsFrom(detail.Proposals),
	})
}

// handleAdminListUsers returns every member account.
func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	users, apiErr := s.admin.ListUsers(r.Context(), principalFrom(r.Context()))
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]adminUserResponse, 0, len(users))
	for _, user := range users {
		responses = append(responses, adminUserResponse{
			ID:          user.ID,
			DisplayName: user.DisplayName,
			Email:       user.Email,
			Role:        user.Role,
			Local:       user.Local,
			Sessions:    user.Sessions,
			CreatedAt:   user.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, responses)
}

// handleAdminUpdateUser moves a member account between the two tiers.
func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	userID, apiErr := pathNumber(r, "id", "invalid_user", "The user identifier")
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body updateUserRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	updated, apiErr := s.admin.SetUserRole(r.Context(), principalFrom(r.Context()),
		userID, domain.UserRole(body.Role))
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, adminUserFrom(updated))
}

// handleAdminListSessions returns every open session.
func (s *Server) handleAdminListSessions(w http.ResponseWriter, r *http.Request) {
	sessions, apiErr := s.admin.ListSessions(r.Context(), principalFrom(r.Context()))
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	responses := make([]adminSessionResponse, 0, len(sessions))
	for _, session := range sessions {
		responses = append(responses, adminSessionResponse{
			ID:         session.ID,
			Account:    session.Account,
			Kind:       session.Kind.String(),
			IP:         session.IP,
			UserAgent:  session.UserAgent,
			CreatedAt:  session.CreatedAt,
			LastSeenAt: session.LastSeenAt,
			ExpiresAt:  session.ExpiresAt,
		})
	}
	writeJSON(w, http.StatusOK, responses)
}

// handleAdminRevokeSession ends one session, signing out whoever holds it.
func (s *Server) handleAdminRevokeSession(w http.ResponseWriter, r *http.Request) {
	sessionID, apiErr := pathNumber(r, "id", "invalid_session", "The session identifier")
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	if apiErr := s.admin.RevokeSession(r.Context(), principalFrom(r.Context()), sessionID); apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, revokeResponse{Revoked: 1})
}

// handleAdminRevokeUserSessions ends every session held by a member account.
func (s *Server) handleAdminRevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	userID, apiErr := pathNumber(r, "id", "invalid_user", "The user identifier")
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	count, apiErr := s.admin.RevokeUserSessions(r.Context(), principalFrom(r.Context()), userID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, revokeResponse{Revoked: count})
}

// handleAdminRevokeGuestSessions ends every session held by a guest identity.
func (s *Server) handleAdminRevokeGuestSessions(w http.ResponseWriter, r *http.Request) {
	guestID, apiErr := pathNumber(r, "id", "invalid_guest", "The guest identifier")
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	count, apiErr := s.admin.RevokeGuestSessions(r.Context(), principalFrom(r.Context()), guestID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, revokeResponse{Revoked: count})
}

// adminPartyResponseFrom turns a stored party into the public view, keeping an
// open party's closed_at null rather than the zero time.
func adminPartyResponseFrom(party admin.PartySummary) adminPartyResponse {
	response := adminPartyResponse{
		ID:           party.ID,
		Name:         party.Name,
		Status:       party.Status,
		Owner:        party.Owner,
		Participants: party.Participants,
		Proposals:    party.Proposals,
		CreatedAt:    party.CreatedAt,
	}
	if !party.ClosedAt.IsZero() {
		closedAt := party.ClosedAt
		response.ClosedAt = &closedAt
	}
	return response
}

// adminParticipantsFrom turns the participants of a party into the public view.
func adminParticipantsFrom(participants []admin.ParticipantView) []adminParticipantResponse {
	responses := make([]adminParticipantResponse, 0, len(participants))
	for _, participant := range participants {
		responses = append(responses, adminParticipantResponse{
			ID:     participant.ID,
			Name:   participant.Name,
			Role:   participant.Role,
			Member: participant.Member,
		})
	}
	return responses
}

// adminProposalsFrom turns the movies of a party into the public view.
func adminProposalsFrom(proposals []admin.ProposalView) []adminProposalResponse {
	responses := make([]adminProposalResponse, 0, len(proposals))
	for _, proposal := range proposals {
		responses = append(responses, adminProposalResponse{
			ID:     proposal.ID,
			Title:  proposal.Title,
			Author: proposal.Author,
			Vetos:  proposal.Vetos,
		})
	}
	return responses
}

// adminUserFrom turns a stored account into the public view. The session count
// is not part of the account, so it stays zero here.
func adminUserFrom(user *ent.User) adminUserResponse {
	return adminUserResponse{
		ID:          user.ID,
		DisplayName: user.DisplayName,
		Email:       user.Email,
		Role:        domain.UserRole(user.Role),
		Local:       user.Local,
		CreatedAt:   user.CreatedAt,
	}
}
