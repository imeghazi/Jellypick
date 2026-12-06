// Package admin holds the oversight operations an administrator performs:
// reading every party, adjusting member accounts and ending sessions.
//
// The administrator is a member account tier, never a party role, so an admin
// who does not take part in a party still sees it here. Every entry point asks
// the policy first, and the answers never expose a party the policy refused.
package admin

import (
	"context"
	"log/slog"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entproposal "github.com/imeghazi/jellypick/backend/ent/proposal"
	entsession "github.com/imeghazi/jellypick/backend/ent/session"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	entveto "github.com/imeghazi/jellypick/backend/ent/veto"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// unknownAccount stands in for a session whose account row is gone. The foreign
// keys make this unreachable in practice, so it only guards a corrupt database.
const unknownAccount = "Unknown"

// Service reads and writes the tables an administrator oversees.
type Service struct {
	// client is the database access layer.
	client *ent.Client
	// auth revokes the sessions an administrator ends.
	auth *authn.Service
	// logger receives the failures worth reporting that are not the caller's fault.
	logger *slog.Logger
}

// New builds an admin service over the given database client and session store.
func New(client *ent.Client, auth *authn.Service, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{client: client, auth: auth, logger: logger}
}

// PartySummary is one party as an administrator sees it, whatever their place
// inside it.
type PartySummary struct {
	// ID identifies the party.
	ID int
	// Name is the party name.
	Name string
	// Status is the current lifecycle stage.
	Status domain.PartyStatus
	// Owner is the display name of the member who created it.
	Owner string
	// Participants counts everyone taking part.
	Participants int
	// Proposals counts the movies submitted.
	Proposals int
	// CreatedAt is when the party was created.
	CreatedAt time.Time
	// ClosedAt is when the party reached its final stage, zero while it runs.
	ClosedAt time.Time
}

// ProposalView is one movie of a party as an administrator sees it.
type ProposalView struct {
	// ID identifies the movie.
	ID int
	// Title is the movie title.
	Title string
	// Author is the display name of who proposed it.
	Author string
	// Vetos counts the veto votes cast against it.
	Vetos int
}

// ParticipantView is one person taking part in a party.
type ParticipantView struct {
	// ID is the participant row identifier.
	ID int
	// Name is the display name shown inside the party.
	Name string
	// Role is the place inside the party.
	Role domain.PartyRole
	// Member reports whether the participant is a member account rather than a guest.
	Member bool
}

// PartyDetail is one party with its people and its movies.
type PartyDetail struct {
	// Party is the summary of the party.
	Party PartySummary
	// Participants lists everyone taking part.
	Participants []ParticipantView
	// Proposals lists the movies submitted.
	Proposals []ProposalView
}

// UserSummary is one member account.
type UserSummary struct {
	// ID identifies the account.
	ID int
	// DisplayName is the name shown inside a party.
	DisplayName string
	// Email is the address the provider reported, empty when it reported none.
	Email string
	// Role is the account tier.
	Role domain.UserRole
	// Local reports whether the account came from the break-glass credentials
	// rather than the identity provider.
	Local bool
	// Sessions counts the sessions currently open for the account.
	Sessions int
	// CreatedAt is when the account was first seen.
	CreatedAt time.Time
}

// SessionSummary is one open session.
type SessionSummary struct {
	// ID identifies the session.
	ID int
	// Account is the display name of the account holding it.
	Account string
	// Kind is whether the session belongs to a member or a guest.
	Kind domain.Kind
	// IP is the client address recorded when the session opened.
	IP string
	// UserAgent is the client user agent recorded when the session opened.
	UserAgent string
	// CreatedAt is when the session opened.
	CreatedAt time.Time
	// LastSeenAt is the last time the session was used.
	LastSeenAt time.Time
	// ExpiresAt is the absolute end of the session.
	ExpiresAt time.Time
}

// ListParties returns every party, newest first, with its owner and counts.
//
// It refuses an anonymous caller with 401 and a caller without the admin tier
// with 403 admin_required.
func (s *Service) ListParties(ctx context.Context, principal authn.Principal) ([]PartySummary, *apierr.Error) {
	if refusal := s.authorize(ctx, principal, domain.ActionOverseeParties); refusal != nil {
		return nil, refusal
	}

	rows, err := s.client.Party.Query().
		Order(ent.Desc(entparty.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the parties failed", "error", err.Error())
		return nil, apierr.Internal("the parties could not be loaded")
	}

	owners, ownerErr := s.memberNames(ctx)
	if ownerErr != nil {
		return nil, ownerErr
	}

	summaries := make([]PartySummary, 0, len(rows))
	for _, row := range rows {
		participants, countErr := s.client.PartyParticipant.Query().
			Where(entparticipant.PartyIDEQ(row.ID)).
			Count(ctx)
		if countErr != nil {
			s.logger.Error("counting the participants failed",
				"party_id", row.ID, "error", countErr.Error())
			return nil, apierr.Internal("the parties could not be loaded")
		}

		proposals, countErr := s.client.Proposal.Query().
			Where(entproposal.PartyIDEQ(row.ID)).
			Count(ctx)
		if countErr != nil {
			s.logger.Error("counting the proposals failed",
				"party_id", row.ID, "error", countErr.Error())
			return nil, apierr.Internal("the parties could not be loaded")
		}

		summaries = append(summaries, PartySummary{
			ID:           row.ID,
			Name:         row.Name,
			Status:       domain.PartyStatus(row.Status),
			Owner:        owners[row.OwnerID],
			Participants: participants,
			Proposals:    proposals,
			CreatedAt:    row.CreatedAt,
			ClosedAt:     row.ClosedAt,
		})
	}
	return summaries, nil
}

// GetParty returns one party with its participants and its movies.
//
// It refuses an anonymous caller with 401, a caller without the admin tier with
// 403 admin_required and a party that does not exist with 404 party_not_found.
func (s *Service) GetParty(ctx context.Context, principal authn.Principal, partyID int) (PartyDetail, *apierr.Error) {
	if refusal := s.authorize(ctx, principal, domain.ActionOverseeParties); refusal != nil {
		return PartyDetail{}, refusal
	}

	row, err := s.client.Party.Get(ctx, partyID)
	if err != nil {
		if ent.IsNotFound(err) {
			return PartyDetail{}, apierr.NotFound("party_not_found",
				"no party carries that identifier")
		}
		s.logger.Error("loading the party failed", "party_id", partyID, "error", err.Error())
		return PartyDetail{}, apierr.Internal("the party could not be loaded")
	}

	summary, detailErr := s.summarize(ctx, row)
	if detailErr != nil {
		return PartyDetail{}, detailErr
	}

	detail := PartyDetail{Party: summary}

	participants, partErr := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID)).
		Order(ent.Asc(entparticipant.FieldID)).
		All(ctx)
	if partErr != nil {
		s.logger.Error("loading the participants failed",
			"party_id", partyID, "error", partErr.Error())
		return PartyDetail{}, apierr.Internal("the party could not be loaded")
	}

	members, memberErr := s.memberNames(ctx)
	if memberErr != nil {
		return PartyDetail{}, memberErr
	}
	guests, guestErr := s.guestNames(ctx)
	if guestErr != nil {
		return PartyDetail{}, guestErr
	}

	detail.Participants = make([]ParticipantView, 0, len(participants))
	for _, participant := range participants {
		name := unknownAccount
		member := false
		if participant.UserID > 0 {
			if resolved, ok := members[participant.UserID]; ok {
				name, member = resolved, true
			}
		} else if participant.GuestID > 0 {
			if resolved, ok := guests[participant.GuestID]; ok {
				name = resolved
			}
		}

		detail.Participants = append(detail.Participants, ParticipantView{
			ID:     participant.ID,
			Name:   name,
			Role:   domain.PartyRole(participant.Role),
			Member: member,
		})
	}

	proposals, proposalErr := s.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(partyID)).
		Order(ent.Asc(entproposal.FieldID)).
		All(ctx)
	if proposalErr != nil {
		s.logger.Error("loading the proposals failed",
			"party_id", partyID, "error", proposalErr.Error())
		return PartyDetail{}, apierr.Internal("the party could not be loaded")
	}

	vetoes, vetoErr := s.vetoCounts(ctx, partyID)
	if vetoErr != nil {
		return PartyDetail{}, vetoErr
	}

	// The author column points at a participant row, so the names resolved above
	// already cover it.
	byParticipant := make(map[int]string, len(detail.Participants))
	for _, participant := range detail.Participants {
		byParticipant[participant.ID] = participant.Name
	}

	detail.Proposals = make([]ProposalView, 0, len(proposals))
	for _, proposal := range proposals {
		name, ok := byParticipant[proposal.AuthorID]
		if !ok {
			s.logger.Warn("a proposal pointed at a participant that is gone",
				"party_id", partyID, "proposal_id", proposal.ID)
			name = unknownAccount
		}
		detail.Proposals = append(detail.Proposals, ProposalView{
			ID:     proposal.ID,
			Title:  proposal.Title,
			Author: name,
			Vetos:  vetoes[proposal.ID],
		})
	}
	return detail, nil
}

// ListUsers returns every member account, newest first.
func (s *Service) ListUsers(ctx context.Context, principal authn.Principal) ([]UserSummary, *apierr.Error) {
	if refusal := s.authorize(ctx, principal, domain.ActionManageUsers); refusal != nil {
		return nil, refusal
	}

	rows, err := s.client.User.Query().
		Order(ent.Desc(entuser.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the member accounts failed", "error", err.Error())
		return nil, apierr.Internal("the member accounts could not be loaded")
	}

	sessions, sessionErr := s.sessionCounts(ctx)
	if sessionErr != nil {
		return nil, sessionErr
	}

	summaries := make([]UserSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, UserSummary{
			ID:          row.ID,
			DisplayName: row.DisplayName,
			Email:       row.Email,
			Role:        domain.UserRole(row.Role),
			Local:       row.Local,
			Sessions:    sessions[row.ID],
			CreatedAt:   row.CreatedAt,
		})
	}
	return summaries, nil
}

// SetUserRole moves a member account between the member and administrator tiers.
//
// An administrator may not remove their own tier, which would otherwise let the
// last administrator lock everybody out of the oversight endpoints.
func (s *Service) SetUserRole(ctx context.Context, principal authn.Principal, userID int, role domain.UserRole) (*ent.User, *apierr.Error) {
	if refusal := s.authorize(ctx, principal, domain.ActionManageUsers); refusal != nil {
		return nil, refusal
	}

	if role != domain.UserRoleMember && role != domain.UserRoleAdmin {
		return nil, apierr.BadRequest("invalid_role",
			"an account is either a member or an administrator")
	}

	row, err := s.client.User.Get(ctx, userID)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apierr.NotFound("user_not_found",
				"no member account carries that identifier")
		}
		s.logger.Error("loading the member account failed",
			"user_id", userID, "error", err.Error())
		return nil, apierr.Internal("the member account could not be loaded")
	}

	if row.ID == principal.UserID && role != domain.UserRoleAdmin {
		return nil, apierr.Conflict("cannot_demote_self",
			"an administrator cannot give up their own tier")
	}

	updated, err := s.client.User.UpdateOneID(row.ID).
		SetRole(entuser.Role(role)).
		Save(ctx)
	if err != nil {
		s.logger.Error("updating the member account failed",
			"user_id", userID, "error", err.Error())
		return nil, apierr.Internal("the member account could not be updated")
	}
	return updated, nil
}

// ListSessions returns every open session, least recently used first.
func (s *Service) ListSessions(ctx context.Context, principal authn.Principal) ([]SessionSummary, *apierr.Error) {
	if refusal := s.authorize(ctx, principal, domain.ActionManageUsers); refusal != nil {
		return nil, refusal
	}

	rows, err := s.client.Session.Query().
		Order(ent.Asc(entsession.FieldLastSeenAt)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the sessions failed", "error", err.Error())
		return nil, apierr.Internal("the sessions could not be loaded")
	}

	members, memberErr := s.memberNames(ctx)
	if memberErr != nil {
		return nil, memberErr
	}
	guests, guestErr := s.guestNames(ctx)
	if guestErr != nil {
		return nil, guestErr
	}

	summaries := make([]SessionSummary, 0, len(rows))
	for _, row := range rows {
		account := unknownAccount
		kind := domain.KindAnonymous

		if row.UserID > 0 {
			kind = domain.KindMember
			if resolved, ok := members[row.UserID]; ok {
				account = resolved
			}
		} else if row.GuestID > 0 {
			kind = domain.KindGuest
			if resolved, ok := guests[row.GuestID]; ok {
				account = resolved
			}
		}

		summaries = append(summaries, SessionSummary{
			ID:         row.ID,
			Account:    account,
			Kind:       kind,
			IP:         row.IP,
			UserAgent:  row.UserAgent,
			CreatedAt:  row.CreatedAt,
			LastSeenAt: row.LastSeenAt,
			ExpiresAt:  row.ExpiresAt,
		})
	}
	return summaries, nil
}

// RevokeSession ends one session, which signs out whoever holds it.
//
// It refuses an anonymous caller with 401, a caller who neither holds the admin
// tier nor owns the session with 403, and a session that does not exist with
// 404 session_not_found.
func (s *Service) RevokeSession(ctx context.Context, principal authn.Principal, sessionID int) *apierr.Error {
	if principal.IsAnonymous() {
		return apierr.Unauthorized("authentication_required",
			"you must be signed in to perform this action")
	}

	row, err := s.client.Session.Get(ctx, sessionID)
	if err != nil {
		if ent.IsNotFound(err) {
			return apierr.NotFound("session_not_found",
				"no session carries that identifier")
		}
		s.logger.Error("loading the session failed",
			"session_id", sessionID, "error", err.Error())
		return apierr.Internal("the session could not be ended")
	}

	actor := s.actorFor(principal)
	target := row.UserID > 0 && row.UserID == principal.UserID
	if refusal := domain.Authorize(actor, domain.ActionRevokeSession,
		domain.Context{TargetIsSelf: target}); refusal != nil {
		return refusal
	}

	if err := s.auth.RevokeSession(ctx, sessionID); err != nil {
		s.logger.Error("revoking the session failed",
			"session_id", sessionID, "error", err.Error())
		return apierr.Internal("the session could not be ended")
	}
	return nil
}

// RevokeUserSessions ends every session held by a member account, which is how
// an administrator signs an account out of every browser at once.
func (s *Service) RevokeUserSessions(ctx context.Context, principal authn.Principal, userID int) (int, *apierr.Error) {
	return s.revokeAccountSessions(ctx, principal, userID, false)
}

// RevokeGuestSessions ends every session held by a guest identity.
func (s *Service) RevokeGuestSessions(ctx context.Context, principal authn.Principal, guestID int) (int, *apierr.Error) {
	return s.revokeAccountSessions(ctx, principal, guestID, true)
}

// revokeAccountSessions ends every session of one account, whether a member or
// a guest, after checking the policy for the tier.
func (s *Service) revokeAccountSessions(ctx context.Context, principal authn.Principal, accountID int, guest bool) (int, *apierr.Error) {
	if refusal := s.authorize(ctx, principal, domain.ActionManageUsers); refusal != nil {
		return 0, refusal
	}

	if guest {
		if _, err := s.client.GuestIdentity.Get(ctx, accountID); err != nil {
			if ent.IsNotFound(err) {
				return 0, apierr.NotFound("guest_not_found",
					"no guest identity carries that identifier")
			}
			s.logger.Error("loading the guest identity failed",
				"guest_id", accountID, "error", err.Error())
			return 0, apierr.Internal("the guest identity could not be loaded")
		}

		count, err := s.auth.RevokeAllForGuest(ctx, accountID)
		if err != nil {
			s.logger.Error("revoking the guest sessions failed",
				"guest_id", accountID, "error", err.Error())
			return 0, apierr.Internal("the sessions could not be ended")
		}
		return count, nil
	}

	if _, err := s.client.User.Get(ctx, accountID); err != nil {
		if ent.IsNotFound(err) {
			return 0, apierr.NotFound("user_not_found",
				"no member account carries that identifier")
		}
		s.logger.Error("loading the member account failed",
			"user_id", accountID, "error", err.Error())
		return 0, apierr.Internal("the member account could not be loaded")
	}

	count, err := s.auth.RevokeAllForUser(ctx, accountID)
	if err != nil {
		s.logger.Error("revoking the member sessions failed",
			"user_id", accountID, "error", err.Error())
		return 0, apierr.Internal("the sessions could not be ended")
	}
	return count, nil
}

// authorize resolves the actor and asks the policy, so no handler has to
// remember to check the tier.
func (s *Service) authorize(ctx context.Context, principal authn.Principal, action domain.Action) *apierr.Error {
	return domain.Authorize(s.actorFor(principal), action, domain.Context{})
}

// actorFor turns a principal into the actor the policy reads.
func (s *Service) actorFor(principal authn.Principal) domain.Actor {
	return domain.Actor{
		Kind:       principal.Kind,
		GlobalRole: principal.GlobalRole,
		UserID:     principal.UserID,
		GuestID:    principal.GuestID,
		PartyRole:  domain.PartyRoleNone,
	}
}

// summarize builds the summary of one party, counting its people and movies.
func (s *Service) summarize(ctx context.Context, row *ent.Party) (PartySummary, *apierr.Error) {
	owners, nameErr := s.memberNames(ctx)
	if nameErr != nil {
		return PartySummary{}, nameErr
	}

	participants, countErr := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(row.ID)).
		Count(ctx)
	if countErr != nil {
		s.logger.Error("counting the participants failed",
			"party_id", row.ID, "error", countErr.Error())
		return PartySummary{}, apierr.Internal("the party could not be loaded")
	}

	proposals, proposalErr := s.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(row.ID)).
		Count(ctx)
	if proposalErr != nil {
		s.logger.Error("counting the proposals failed",
			"party_id", row.ID, "error", proposalErr.Error())
		return PartySummary{}, apierr.Internal("the party could not be loaded")
	}

	return PartySummary{
		ID:           row.ID,
		Name:         row.Name,
		Status:       domain.PartyStatus(row.Status),
		Owner:        owners[row.OwnerID],
		Participants: participants,
		Proposals:    proposals,
		CreatedAt:    row.CreatedAt,
		ClosedAt:     row.ClosedAt,
	}, nil
}

// memberNames maps every member account to its display name, in one query.
func (s *Service) memberNames(ctx context.Context) (map[int]string, *apierr.Error) {
	rows, err := s.client.User.Query().All(ctx)
	if err != nil {
		s.logger.Error("loading the member accounts failed", "error", err.Error())
		return nil, apierr.Internal("the member accounts could not be loaded")
	}

	names := make(map[int]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.DisplayName
	}
	return names, nil
}

// guestNames maps every guest identity to its display name, in one query.
func (s *Service) guestNames(ctx context.Context) (map[int]string, *apierr.Error) {
	rows, err := s.client.GuestIdentity.Query().All(ctx)
	if err != nil {
		s.logger.Error("loading the guest identities failed", "error", err.Error())
		return nil, apierr.Internal("the guest identities could not be loaded")
	}

	names := make(map[int]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.DisplayName
	}
	return names, nil
}

// sessionCounts maps every member account to the sessions it holds.
func (s *Service) sessionCounts(ctx context.Context) (map[int]int, *apierr.Error) {
	rows, err := s.client.Session.Query().All(ctx)
	if err != nil {
		s.logger.Error("loading the sessions failed", "error", err.Error())
		return nil, apierr.Internal("the sessions could not be loaded")
	}

	counts := make(map[int]int)
	for _, row := range rows {
		if row.UserID > 0 {
			counts[row.UserID]++
		}
	}
	return counts, nil
}

// vetoCounts maps every proposal of a party to the vetoes cast against it.
func (s *Service) vetoCounts(ctx context.Context, partyID int) (map[int]int, *apierr.Error) {
	rows, err := s.client.Veto.Query().
		Where(entveto.PartyIDEQ(partyID)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the vetoes failed",
			"party_id", partyID, "error", err.Error())
		return nil, apierr.Internal("the party could not be loaded")
	}

	counts := make(map[int]int, len(rows))
	for _, row := range rows {
		counts[row.ProposalID]++
	}
	return counts, nil
}
