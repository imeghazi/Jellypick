package httpapi

import (
	"net/http"

	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
	"github.com/imeghazi/jellypick/backend/internal/guest"
)

// joinPartyRequest is the body accepted when an invite link is followed.
type joinPartyRequest struct {
	// InviteToken is the plaintext token carried by the link.
	InviteToken string `json:"invite_token"`
	// DisplayName is the name the caller wants shown inside the party.
	DisplayName string `json:"display_name"`
}

// recoverGuestRequest is the body accepted when a guest session is re-opened.
type recoverGuestRequest struct {
	// RecoveryCode is the code handed out when the guest joined.
	RecoveryCode string `json:"recovery_code"`
}

// joinedResponse is the outcome of joining or recovering into a party.
//
// The same shape serves both, so the page that renders a party after a join does
// not have to know which route produced it.
type joinedResponse struct {
	// Party is the party as every other client sees it.
	Party partyResponse `json:"party"`
	// Role is the caller's place in the party.
	Role string `json:"role"`
	// RecoveryCode is the code a guest must keep to come back on another device.
	// It is returned once, at join time, and never for a member account.
	RecoveryCode string `json:"recovery_code,omitempty"`
}

// handleJoinParty admits the caller to the party the invite link names.
//
// The route is reachable without a session, which is the whole point of an invite
// link, so it is guarded by the double-submit token rather than by authentication.
func (s *Server) handleJoinParty(w http.ResponseWriter, r *http.Request) {
	partyID, apiErr := pathID(r)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	var body joinPartyRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	joined, apiErr := s.guests.Join(r.Context(), w, r, principalFrom(r.Context()), guest.JoinInput{
		PartyID:     partyID,
		InviteToken: body.InviteToken,
		DisplayName: body.DisplayName,
	})
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	// The view is built from the join outcome rather than re-read: the principal
	// in the context was resolved before the session existed, so reading the
	// party again would see a caller who is not yet a participant.
	writeJSON(w, http.StatusOK, joinedResponse{
		// The participant row is not part of the join outcome, so the client
		// re-reads the party to learn its own place in it.
		Party: partyResponseFrom(joined.Party, joined.Role, 0, joined.Participants, joined.Proposals),
		Role:  joined.Role.String(),
		// The recovery code is the only copy the guest will ever see, so it is
		// sent even though the party view above is cached by the client.
		RecoveryCode: joined.RecoveryCode,
	})
}

// handleRecoverGuest re-opens a guest session from the recovery code.
func (s *Server) handleRecoverGuest(w http.ResponseWriter, r *http.Request) {
	var body recoverGuestRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	identity, apiErr := s.guests.Recover(r.Context(), w, r, body.RecoveryCode)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	// The session cookie is now set, so the context principal is stale; the party
	// is read through the identity the recovery just authenticated.
	detail, apiErr := s.parties.Get(r.Context(), authn.Principal{
		Kind:        domain.KindGuest,
		GuestID:     identity.ID,
		DisplayName: identity.DisplayName,
	}, identity.PartyID)
	if apiErr != nil {
		writeError(w, s.logger, apiErr)
		return
	}

	writeJSON(w, http.StatusOK, joinedResponse{
		Party: partyResponseFrom(
			detail.Party, detail.Role, detail.ParticipantID, detail.Participants, detail.Proposals),
		Role: detail.Role.String(),
	})
}
