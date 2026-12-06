// Package guest admits non-member participants through a party invite link and
// re-opens their session from the recovery code handed out at join time.
//
// A guest identity belongs to exactly one party and lives on the device cookie
// only as a marker: the device token is not a credential, so revoking a guest's
// sessions ends their access completely and the recovery code is the sole way
// back in.
package guest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entguestdevice "github.com/imeghazi/jellypick/backend/ent/guestdevice"
	entguestidentity "github.com/imeghazi/jellypick/backend/ent/guestidentity"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entproposal "github.com/imeghazi/jellypick/backend/ent/proposal"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// Service reads and writes the guest identity tables.
type Service struct {
	// client is the database access layer.
	client *ent.Client
	// auth opens the sessions and writes the cookies a guest needs.
	auth *authn.Service
	// proxies decides whether the forwarding headers describe the caller.
	proxies authn.ProxyPolicy
	// logger receives the failures worth reporting that are not the caller's fault.
	logger *slog.Logger
	// now supplies the timestamps, replaced in tests.
	now func() time.Time
}

// New builds a guest service over the given database client.
func New(client *ent.Client, auth *authn.Service, proxies authn.ProxyPolicy, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{client: client, auth: auth, proxies: proxies, logger: logger, now: time.Now}
}

// JoinInput carries what a caller sends when following an invite link.
type JoinInput struct {
	// PartyID is the party the invite link points at.
	PartyID int
	// InviteToken is the plaintext token carried by the link.
	InviteToken string
	// DisplayName is the name the caller wants shown inside the party.
	DisplayName string
}

// Joined is the outcome of a successful join.
type Joined struct {
	// Party is the party the caller joined.
	Party *ent.Party
	// Role is the caller's role inside the party.
	Role domain.PartyRole
	// Guest is the guest identity created for a caller without an account, nil
	// when a member account joined instead.
	Guest *ent.GuestIdentity
	// RecoveryCode is the plaintext recovery code, returned once and only when a
	// guest identity was created, because only its hash is stored.
	RecoveryCode string
	// Participants counts every participant row after the join.
	Participants int
	// Proposals counts the movies submitted so far.
	Proposals int
}

// Join admits the caller to the party the invite link names.
//
// A caller holding a member account becomes a plain member; everyone else is
// given a guest identity scoped to that party, a recovery code and a session.
// The invite token is the only credential an anonymous caller can present, so it
// is verified before anything about the party is disclosed.
func (s *Service) Join(ctx context.Context, w http.ResponseWriter, req *http.Request,
	principal authn.Principal, input JoinInput) (Joined, *apierr.Error) {
	actor := principal.Actor(domain.PartyRoleNone)
	if err := domain.Authorize(actor, domain.ActionJoinParty, domain.Context{}); err != nil {
		return Joined{}, err
	}

	name, nameErr := normalizeDisplayName(input.DisplayName)
	if nameErr != nil {
		return Joined{}, nameErr
	}

	// A missing party and a wrong token get the same answer, and nothing else
	// about the party is disclosed before the token checks out, so the
	// sequential identifiers cannot be probed through this route.
	invalid := apierr.Forbidden("invalid_invite", "that invite link is no longer valid")

	party, err := s.client.Party.Get(ctx, input.PartyID)
	if err != nil {
		if ent.IsNotFound(err) {
			return Joined{}, invalid
		}
		s.logger.Error("loading the party failed", "party_id", input.PartyID, "error", err.Error())
		return Joined{}, apierr.Internal("the party could not be loaded")
	}

	if !authn.TokensMatch(authn.HashToken(input.InviteToken), party.InviteTokenHash) {
		return Joined{}, invalid
	}
	if !party.InviteEnabled {
		return Joined{}, apierr.Forbidden("invite_disabled",
			"the host has closed the invite link")
	}
	if party.Status != entparty.Status(domain.StatusOpen) {
		return Joined{}, apierr.Conflict("party_not_open",
			"this party has already moved past the proposal stage")
	}

	taken, takenErr := s.isParticipant(ctx, input.PartyID, principal)
	if takenErr != nil {
		return Joined{}, takenErr
	}
	if taken {
		return Joined{}, apierr.Conflict("already_a_participant",
			"you already take part in this party")
	}

	if principal.IsMember() {
		return s.joinAsMember(ctx, party, principal.UserID)
	}
	return s.joinAsGuest(ctx, w, req, party, name)
}

// Recover re-opens a guest session from the recovery code handed out when the
// guest joined, returning the identity it belongs to.
func (s *Service) Recover(ctx context.Context, w http.ResponseWriter, req *http.Request,
	code string) (*ent.GuestIdentity, *apierr.Error) {
	normalized := authn.NormalizeRecoveryCode(code)
	if normalized == "" {
		return nil, apierr.BadRequest("recovery_code_required",
			"a recovery code is required")
	}

	guest, err := s.client.GuestIdentity.Query().
		Where(entguestidentity.RecoveryCodeHashEQ(authn.HashToken(normalized))).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apierr.Unauthorized("invalid_recovery_code",
				"that recovery code is not recognised")
		}
		s.logger.Error("looking up the guest identity failed", "error", err.Error())
		return nil, apierr.Internal("the guest identity could not be loaded")
	}

	if _, err := s.auth.OpenSession(ctx, w, authn.SessionRequest{
		GuestID:   guest.ID,
		IP:        authn.ClientIP(req, s.proxies),
		UserAgent: req.UserAgent(),
	}); err != nil {
		s.logger.Error("opening the guest session failed", "error", err.Error())
		return nil, apierr.Internal("the session could not be opened")
	}

	// The session is already open, so a stale timestamp is not worth failing the
	// request over.
	if _, err := s.client.GuestIdentity.UpdateOneID(guest.ID).
		SetLastSeenAt(s.now()).
		Save(ctx); err != nil {
		s.logger.Error("touching the guest identity failed", "guest_id", guest.ID, "error", err.Error())
	}

	return guest, nil
}

// joinAsMember enrols an existing member account as a plain participant.
func (s *Service) joinAsMember(ctx context.Context, party *ent.Party, userID int) (Joined, *apierr.Error) {
	if _, err := s.client.PartyParticipant.Create().
		SetPartyID(party.ID).
		SetUserID(userID).
		SetRole(entparticipant.RoleMEMBER).
		SetJoinedAt(s.now()).
		Save(ctx); err != nil {
		s.logger.Error("recording the membership failed", "party_id", party.ID, "error", err.Error())
		return Joined{}, apierr.Internal("the membership could not be recorded")
	}

	participants, proposals, err := s.counts(ctx, party.ID)
	if err != nil {
		return Joined{}, err
	}
	return Joined{
		Party:        party,
		Role:         domain.PartyRoleMember,
		Participants: participants,
		Proposals:    proposals,
	}, nil
}

// joinAsGuest creates the guest identity, its participant row and the device
// binding in one transaction, then opens the session that carries it.
func (s *Service) joinAsGuest(ctx context.Context, w http.ResponseWriter, req *http.Request,
	party *ent.Party, name string) (Joined, *apierr.Error) {
	recoveryCode, recoveryHash, err := authn.NewRecoveryCode()
	if err != nil {
		s.logger.Error("generating the recovery code failed", "error", err.Error())
		return Joined{}, apierr.Internal("the guest identity could not be created")
	}

	device, deviceToken, err := s.resolveDevice(ctx, req)
	if err != nil {
		s.logger.Error("resolving the guest device failed", "error", err.Error())
		return Joined{}, apierr.Internal("the guest device could not be recorded")
	}

	identity, err := s.writeGuest(ctx, party.ID, name, recoveryHash, device.ID)
	if err != nil {
		s.logger.Error("creating the guest identity failed", "party_id", party.ID, "error", err.Error())
		return Joined{}, apierr.Internal("the guest identity could not be created")
	}

	// Only a freshly issued token can be written out: the hash of a token the
	// browser already holds cannot be turned back into it.
	if deviceToken != "" {
		s.auth.SetDeviceCookie(w, deviceToken)
	}

	if _, err := s.auth.OpenSession(ctx, w, authn.SessionRequest{
		GuestID:   identity.ID,
		IP:        authn.ClientIP(req, s.proxies),
		UserAgent: req.UserAgent(),
	}); err != nil {
		s.logger.Error("opening the guest session failed", "error", err.Error())
		return Joined{}, apierr.Internal("the session could not be opened")
	}

	participants, proposals, countErr := s.counts(ctx, party.ID)
	if countErr != nil {
		return Joined{}, countErr
	}
	return Joined{
		Party:        party,
		Role:         domain.PartyRoleGuest,
		Guest:        identity,
		RecoveryCode: recoveryCode,
		Participants: participants,
		Proposals:    proposals,
	}, nil
}

// writeGuest stores a guest identity and enrolls it in the party atomically.
func (s *Service) writeGuest(ctx context.Context, partyID int, name, recoveryHash string,
	deviceID int) (*ent.GuestIdentity, error) {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning the transaction: %w", err)
	}
	// Rollback is a no-op once the transaction has committed, so the deferred
	// call is safe on every path.
	defer func() { _ = tx.Rollback() }()

	identity, err := tx.GuestIdentity.Create().
		SetDisplayName(name).
		SetRecoveryCodeHash(recoveryHash).
		SetPartyID(partyID).
		SetCreatedAt(s.now()).
		SetLastSeenAt(s.now()).
		AddDeviceIDs(deviceID).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating the guest identity: %w", err)
	}

	if _, err := tx.PartyParticipant.Create().
		SetPartyID(partyID).
		SetGuestID(identity.ID).
		SetRole(entparticipant.RoleGUEST).
		SetJoinedAt(s.now()).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("enrolling the guest: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing the transaction: %w", err)
	}
	return identity, nil
}

// resolveDevice finds the guest device this browser already holds, issuing a new
// one when the cookie is absent or names a device the database has forgotten.
//
// The plaintext token is returned only when a new device was created.
func (s *Service) resolveDevice(ctx context.Context, req *http.Request) (*ent.GuestDevice, string, error) {
	if token, ok := s.auth.ReadDeviceToken(req); ok {
		device, err := s.client.GuestDevice.Query().
			Where(entguestdevice.TokenHashEQ(authn.HashToken(token))).
			Only(ctx)
		if err == nil {
			return device, "", nil
		}
		if !ent.IsNotFound(err) {
			return nil, "", fmt.Errorf("loading the guest device: %w", err)
		}
	}

	plaintext, hash, err := authn.NewToken()
	if err != nil {
		return nil, "", fmt.Errorf("generating the device token: %w", err)
	}

	device, err := s.client.GuestDevice.Create().
		SetTokenHash(hash).
		SetCreatedAt(s.now()).
		SetLastSeenAt(s.now()).
		Save(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("recording the guest device: %w", err)
	}
	return device, plaintext, nil
}

// isParticipant reports whether the caller already holds a participant row in
// the party.
func (s *Service) isParticipant(ctx context.Context, partyID int,
	principal authn.Principal) (bool, *apierr.Error) {
	query := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID))

	if principal.IsMember() {
		query = query.Where(entparticipant.UserIDEQ(principal.UserID))
	} else if principal.IsGuest() {
		query = query.Where(entparticipant.GuestIDEQ(principal.GuestID))
	} else {
		return false, nil
	}

	taken, err := query.Exist(ctx)
	if err != nil {
		s.logger.Error("checking the party membership failed",
			"party_id", partyID, "error", err.Error())
		return false, apierr.Internal("the party membership could not be checked")
	}
	return taken, nil
}

// countParticipants counts every participant row in the party.
func (s *Service) countParticipants(ctx context.Context, partyID int) (int, *apierr.Error) {
	count, err := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID)).
		Count(ctx)
	if err != nil {
		s.logger.Error("counting the participants failed", "party_id", partyID, "error", err.Error())
		return 0, apierr.Internal("the participant count could not be read")
	}
	return count, nil
}

// counts reads the two figures a party view reports.
func (s *Service) counts(ctx context.Context, partyID int) (int, int, *apierr.Error) {
	participants, err := s.countParticipants(ctx, partyID)
	if err != nil {
		return 0, 0, err
	}

	proposals, countErr := s.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(partyID)).
		Count(ctx)
	if countErr != nil {
		s.logger.Error("counting the proposals failed",
			"party_id", partyID, "error", countErr.Error())
		return 0, 0, apierr.Internal("the proposal count could not be read")
	}
	return participants, proposals, nil
}

// normalizeDisplayName trims the name a guest chose and rejects the ones that
// cannot be stored.
func normalizeDisplayName(raw string) (string, *apierr.Error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apierr.BadRequest("invalid_display_name",
			"a display name is required to join a party")
	}
	if len(name) > domain.MaxNameLength {
		return "", apierr.BadRequest("invalid_display_name", fmt.Sprintf(
			"a display name must be at most %d characters", domain.MaxNameLength))
	}
	return name, nil
}
