// Package party holds the operations that create, read and manage a movie
// night: its settings, its lifecycle and its invite link.
//
// Every entry point takes the caller's principal and resolves its role inside
// the party before asking the policy whether the action is allowed, so no
// handler has to remember to authorize.
package party

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entparty "github.com/imeghazi/jellypick/backend/ent/party"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entproposal "github.com/imeghazi/jellypick/backend/ent/proposal"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// Service reads and writes the party tables.
type Service struct {
	// client is the database access layer.
	client *ent.Client
	// logger receives the failures worth reporting that are not the caller's fault.
	logger *slog.Logger
}

// New builds a party service over the given database client.
func New(client *ent.Client, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{client: client, logger: logger}
}

// CreateInput carries the settings chosen when a party is created.
type CreateInput struct {
	// Name is the party name shown to its participants.
	Name string
	// MaxProposals is the per-participant proposal quota. Zero selects the default.
	MaxProposals int
	// MaxVetos is the per-participant veto quota. Zero selects the default.
	MaxVetos int
}

// Created is the outcome of creating a party.
type Created struct {
	// Party is the stored row.
	Party *ent.Party
	// InviteToken is the plaintext invite link token. It is returned once, at
	// creation or rotation, because only its hash is stored.
	InviteToken string
}

// Create makes a new party owned by the caller and enrolls them as its owner.
//
// The party and its owner participant row are written in one transaction: a
// party without an owner would be unmanageable, and a party whose owner is not
// enrolled would hide itself from the person who created it.
func (s *Service) Create(ctx context.Context, principal authn.Principal, input CreateInput) (Created, *apierr.Error) {
	actor := principal.Actor(domain.PartyRoleNone)
	if err := domain.Authorize(actor, domain.ActionCreateParty, domain.Context{}); err != nil {
		return Created{}, err
	}
	if !principal.IsMember() {
		return Created{}, apierr.Forbidden("members_only",
			"only a member account can create a party")
	}

	name, err := normalizeName(input.Name)
	if err != nil {
		return Created{}, err
	}
	maxProposals, maxVetos, err := normalizeQuotas(input.MaxProposals, input.MaxVetos)
	if err != nil {
		return Created{}, err
	}

	inviteToken, inviteHash, tokenErr := authn.NewToken()
	if tokenErr != nil {
		s.logger.Error("generating the invite token failed", "error", tokenErr.Error())
		return Created{}, apierr.Internal("the invite link could not be created")
	}

	created, createErr := s.createWithOwner(ctx, principal.UserID, name, maxProposals, maxVetos, inviteHash)
	if createErr != nil {
		s.logger.Error("creating the party failed", "error", createErr.Error())
		return Created{}, apierr.Internal("the party could not be created")
	}

	return Created{Party: created, InviteToken: inviteToken}, nil
}

// createWithOwner writes a party and its owner participant row in one
// transaction, rolling back when either write fails.
func (s *Service) createWithOwner(ctx context.Context, ownerID int, name string,
	maxProposals, maxVetos int, inviteHash string) (*ent.Party, error) {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning the transaction: %w", err)
	}
	// Rollback is a no-op once the transaction has committed, so the deferred
	// call is safe on every path.
	defer func() { _ = tx.Rollback() }()

	newParty, err := tx.Party.Create().
		SetName(name).
		SetOwnerID(ownerID).
		SetStatus(entparty.Status(domain.StatusOpen)).
		SetMaxProposals(maxProposals).
		SetMaxVetos(maxVetos).
		SetInviteTokenHash(inviteHash).
		SetInviteEnabled(true).
		SetInviteRotatedAt(time.Now()).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating the party: %w", err)
	}

	if _, err := tx.PartyParticipant.Create().
		SetPartyID(newParty.ID).
		SetUserID(ownerID).
		SetRole(entparticipant.RoleOWNER).
		SetJoinedAt(time.Now()).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("enrolling the owner: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing the transaction: %w", err)
	}
	return newParty, nil
}

// Summary is one party as shown in a list.
type Summary struct {
	// Party is the stored row.
	Party *ent.Party
	// Role is the caller's role inside the party.
	Role domain.PartyRole
	// ParticipantID is the caller's participant row, zero when they do not take part.
	ParticipantID int
	// Participants counts every participant row, members and guests alike.
	Participants int
}

// List returns the parties the caller takes part in, newest first. An
// administrator additionally sees every party on the instance.
func (s *Service) List(ctx context.Context, principal authn.Principal) ([]Summary, *apierr.Error) {
	if principal.IsAnonymous() {
		return nil, apierr.Unauthorized("authentication_required",
			"you must be signed in to list parties")
	}

	query := s.client.Party.Query()
	if !principal.IsAdmin() {
		if !principal.IsMember() {
			return nil, nil
		}
		ids, err := s.partyIDsForUser(ctx, principal.UserID)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, nil
		}
		query = query.Where(entparty.IDIn(ids...))
	}

	parties, err := query.Order(ent.Desc("created_at")).All(ctx)
	if err != nil {
		s.logger.Error("listing the parties failed", "error", err.Error())
		return nil, apierr.Internal("the parties could not be loaded")
	}

	summaries := make([]Summary, 0, len(parties))
	for _, candidate := range parties {
		row, role, err := s.membershipFor(ctx, candidate.ID, principal)
		if err != nil {
			return nil, err
		}
		count, countErr := s.client.PartyParticipant.Query().
			Where(entparticipant.PartyIDEQ(candidate.ID)).
			Count(ctx)
		if countErr != nil {
			s.logger.Error("counting the participants failed",
				"party_id", candidate.ID, "error", countErr.Error())
			return nil, apierr.Internal("the parties could not be loaded")
		}
		summaries = append(summaries, Summary{
			Party:         candidate,
			Role:          role,
			ParticipantID: participantIDOf(row),
			Participants:  count,
		})
	}
	return summaries, nil
}

// Detail is a party together with the caller's place in it.
type Detail struct {
	// Party is the stored row.
	Party *ent.Party
	// Role is the caller's role inside the party.
	Role domain.PartyRole
	// ParticipantID is the caller's participant row, zero when they do not take part.
	ParticipantID int
	// Participants counts every participant row.
	Participants int
	// Proposals counts the movies submitted so far.
	Proposals int
}

// Get loads one party and checks that the caller may read it.
func (s *Service) Get(ctx context.Context, principal authn.Principal, partyID int) (Detail, *apierr.Error) {
	target, err := s.client.Party.Get(ctx, partyID)
	if err != nil {
		if ent.IsNotFound(err) {
			return Detail{}, apierr.NotFound("party_not_found", "no party carries that identifier")
		}
		s.logger.Error("loading the party failed", "party_id", partyID, "error", err.Error())
		return Detail{}, apierr.Internal("the party could not be loaded")
	}

	row, role, roleErr := s.membershipFor(ctx, partyID, principal)
	if roleErr != nil {
		return Detail{}, roleErr
	}

	actor := principal.Actor(role)
	if err := domain.Authorize(actor, domain.ActionViewParty, domain.Context{
		Party: domain.PartyView{
			Status:       domain.PartyStatus(target.Status),
			MaxProposals: target.MaxProposals,
			MaxVetos:     target.MaxVetos,
		},
	}); err != nil {
		// A party the caller may not see is reported as missing, exactly like a
		// party that does not exist, so the sequential identifiers cannot be
		// probed to discover which parties are real.
		return Detail{}, apierr.NotFound("party_not_found", "no party carries that identifier")
	}

	proposals, err := s.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(partyID)).
		Count(ctx)
	if err != nil {
		s.logger.Error("counting the proposals failed",
			"party_id", partyID, "error", err.Error())
		return Detail{}, apierr.Internal("the party could not be loaded")
	}
	participants, err := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID)).
		Count(ctx)
	if err != nil {
		s.logger.Error("counting the participants failed",
			"party_id", partyID, "error", err.Error())
		return Detail{}, apierr.Internal("the party could not be loaded")
	}

	return Detail{
		Party:         target,
		Role:          role,
		ParticipantID: participantIDOf(row),
		Participants:  participants,
		Proposals:     proposals,
	}, nil
}

// UpdateInput carries the settings an owner may change. A nil quota leaves the
// current value alone, so an owner can still lower a quota to zero.
type UpdateInput struct {
	// Name is the new party name, empty to keep the current one.
	Name string
	// MaxProposals is the new proposal quota, nil to keep the current one.
	MaxProposals *int
	// MaxVetos is the new veto quota, nil to keep the current one.
	MaxVetos *int
}

// Update changes the settings of a party the caller manages.
func (s *Service) Update(ctx context.Context, principal authn.Principal, partyID int, input UpdateInput) (*ent.Party, *apierr.Error) {
	target, actor, err := s.manageable(ctx, principal, partyID)
	if err != nil {
		return nil, err
	}
	if err := domain.Authorize(actor, domain.ActionUpdateParty, viewOf(target)); err != nil {
		return nil, err
	}

	update := s.client.Party.UpdateOneID(partyID)
	if input.Name != "" {
		name, nameErr := normalizeName(input.Name)
		if nameErr != nil {
			return nil, nameErr
		}
		update = update.SetName(name)
	}
	if input.MaxProposals != nil {
		if !domain.IsProposalQuotaValid(*input.MaxProposals) {
			return nil, apierr.BadRequest("invalid_quota", fmt.Sprintf(
				"the proposal quota must be between %d and %d",
				domain.MinProposalQuota, domain.MaxQuota))
		}
		update = update.SetMaxProposals(*input.MaxProposals)
	}
	if input.MaxVetos != nil {
		if !domain.IsVetoQuotaValid(*input.MaxVetos) {
			return nil, apierr.BadRequest("invalid_quota", fmt.Sprintf(
				"the veto quota must be between 0 and %d", domain.MaxQuota))
		}
		update = update.SetMaxVetos(*input.MaxVetos)
	}

	updated, saveErr := update.Save(ctx)
	if saveErr != nil {
		s.logger.Error("updating the party failed", "party_id", partyID, "error", saveErr.Error())
		return nil, apierr.Internal("the party could not be updated")
	}
	return updated, nil
}

// Advance moves the party to the next lifecycle stage. Moving to CLOSED is the
// final step and stamps the closing time.
func (s *Service) Advance(ctx context.Context, principal authn.Principal, partyID int) (*ent.Party, *apierr.Error) {
	target, actor, err := s.manageable(ctx, principal, partyID)
	if err != nil {
		return nil, err
	}

	from := domain.PartyStatus(target.Status)
	next, ok := domain.NextStatus(from)
	if !ok {
		return nil, apierr.Conflict("party_already_closed",
			"this party has already reached its final stage")
	}

	action := domain.ActionUpdateParty
	if next == domain.StatusClosed {
		action = domain.ActionCloseParty
	}
	if err := domain.Authorize(actor, action, viewOf(target)); err != nil {
		return nil, err
	}

	update := s.client.Party.UpdateOneID(partyID).SetStatus(entparty.Status(next))
	if next == domain.StatusClosed {
		update = update.SetClosedAt(time.Now())
	}

	updated, saveErr := update.Save(ctx)
	if saveErr != nil {
		s.logger.Error("advancing the party failed",
			"party_id", partyID, "error", saveErr.Error())
		return nil, apierr.Internal("the party could not be advanced")
	}
	return updated, nil
}

// RotateInvite issues a new invite token and returns its plaintext, invalidating
// the link that was in circulation.
func (s *Service) RotateInvite(ctx context.Context, principal authn.Principal, partyID int) (string, *apierr.Error) {
	target, actor, err := s.manageable(ctx, principal, partyID)
	if err != nil {
		return "", err
	}
	if err := domain.Authorize(actor, domain.ActionRotateInvite, viewOf(target)); err != nil {
		return "", err
	}

	token, hash, tokenErr := authn.NewToken()
	if tokenErr != nil {
		s.logger.Error("generating the invite token failed", "error", tokenErr.Error())
		return "", apierr.Internal("the invite link could not be rotated")
	}

	if _, err := s.client.Party.UpdateOneID(partyID).
		SetInviteTokenHash(hash).
		SetInviteEnabled(true).
		SetInviteRotatedAt(time.Now()).
		Save(ctx); err != nil {
		s.logger.Error("rotating the invite token failed",
			"party_id", partyID, "error", err.Error())
		return "", apierr.Internal("the invite link could not be rotated")
	}
	return token, nil
}

// ToggleInvite enables or disables the current invite link without destroying
// it, so re-enabling restores the same token.
func (s *Service) ToggleInvite(ctx context.Context, principal authn.Principal, partyID int, enabled bool) (*ent.Party, *apierr.Error) {
	target, actor, err := s.manageable(ctx, principal, partyID)
	if err != nil {
		return nil, err
	}
	if err := domain.Authorize(actor, domain.ActionToggleInvite, viewOf(target)); err != nil {
		return nil, err
	}

	updated, saveErr := s.client.Party.UpdateOneID(partyID).
		SetInviteEnabled(enabled).
		Save(ctx)
	if saveErr != nil {
		s.logger.Error("changing the invite link failed",
			"party_id", partyID, "error", saveErr.Error())
		return nil, apierr.Internal("the invite link could not be changed")
	}
	return updated, nil
}

// RoleFor resolves the caller's role inside a party, returning PartyRoleNone
// when they do not take part in it. It reports an error only when the lookup
// itself failed.
func (s *Service) RoleFor(ctx context.Context, principal authn.Principal, partyID int) (domain.PartyRole, *apierr.Error) {
	return s.roleFor(ctx, partyID, principal)
}

// manageable loads a party and resolves the caller's role, without deciding
// whether they may act. It is the shared first step of the management operations.
func (s *Service) manageable(ctx context.Context, principal authn.Principal, partyID int) (*ent.Party, domain.Actor, *apierr.Error) {
	if principal.IsAnonymous() {
		return nil, domain.Actor{}, apierr.Unauthorized("authentication_required",
			"you must be signed in to perform this action")
	}

	target, err := s.client.Party.Get(ctx, partyID)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, domain.Actor{}, apierr.NotFound("party_not_found",
				"no party carries that identifier")
		}
		s.logger.Error("loading the party failed", "party_id", partyID, "error", err.Error())
		return nil, domain.Actor{}, apierr.Internal("the party could not be loaded")
	}

	role, roleErr := s.roleFor(ctx, partyID, principal)
	if roleErr != nil {
		return nil, domain.Actor{}, roleErr
	}
	return target, principal.Actor(role), nil
}

// membershipFor resolves the caller's participant row and role inside a party,
// returning a nil row when they do not take part in it. It reports an error only
// when the lookup itself failed.
func (s *Service) membershipFor(ctx context.Context, partyID int, principal authn.Principal) (*ent.PartyParticipant, domain.PartyRole, *apierr.Error) {
	query := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID))

	if principal.IsMember() {
		query = query.Where(entparticipant.UserIDEQ(principal.UserID))
	} else if principal.IsGuest() {
		query = query.Where(entparticipant.GuestIDEQ(principal.GuestID))
	} else {
		return nil, domain.PartyRoleNone, nil
	}

	row, err := query.Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		s.logger.Error("resolving the participant role failed",
			"party_id", partyID, "error", err.Error())
		return nil, domain.PartyRoleNone, apierr.Internal("the party membership could not be resolved")
	}
	if err != nil {
		return nil, domain.PartyRoleNone, nil
	}
	return row, domain.PartyRole(row.Role), nil
}

// roleFor resolves the caller's participant role inside a party.
func (s *Service) roleFor(ctx context.Context, partyID int, principal authn.Principal) (domain.PartyRole, *apierr.Error) {
	_, role, apiErr := s.membershipFor(ctx, partyID, principal)
	return role, apiErr
}

// participantIDOf reports the participant row identifier, zero when the caller
// does not take part in the party.
func participantIDOf(row *ent.PartyParticipant) int {
	if row == nil {
		return 0
	}
	return row.ID
}

// partyIDsForUser lists the parties a member takes part in.
func (s *Service) partyIDsForUser(ctx context.Context, userID int) ([]int, *apierr.Error) {
	rows, err := s.client.PartyParticipant.Query().
		Where(entparticipant.UserIDEQ(userID)).
		IDs(ctx)
	if err != nil {
		s.logger.Error("loading the party memberships failed",
			"user_id", userID, "error", err.Error())
		return nil, apierr.Internal("the parties could not be loaded")
	}
	return rows, nil
}

// viewOf projects a stored party onto the slice the policy reads.
func viewOf(target *ent.Party) domain.Context {
	return domain.Context{
		Party: domain.PartyView{
			Status:       domain.PartyStatus(target.Status),
			MaxProposals: target.MaxProposals,
			MaxVetos:     target.MaxVetos,
		},
	}
}

// normalizeName trims a party name and rejects an empty or over-long one.
func normalizeName(raw string) (string, *apierr.Error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apierr.BadRequest("invalid_name", "the party name must not be empty")
	}
	if len(name) > domain.MaxNameLength {
		return "", apierr.BadRequest("invalid_name", fmt.Sprintf(
			"the party name must be at most %d characters", domain.MaxNameLength))
	}
	return name, nil
}

// normalizeQuotas applies the defaults and checks the bounds of both quotas.
func normalizeQuotas(maxProposals, maxVetos int) (int, int, *apierr.Error) {
	if maxProposals == 0 {
		maxProposals = domain.DefaultMaxProposals
	}
	if maxVetos == 0 {
		maxVetos = domain.DefaultMaxVetos
	}
	if !domain.IsProposalQuotaValid(maxProposals) {
		return 0, 0, apierr.BadRequest("invalid_quota", fmt.Sprintf(
			"the proposal quota must be between %d and %d",
			domain.MinProposalQuota, domain.MaxQuota))
	}
	if !domain.IsVetoQuotaValid(maxVetos) {
		return 0, 0, apierr.BadRequest("invalid_quota", fmt.Sprintf(
			"the veto quota must be between 0 and %d", domain.MaxQuota))
	}
	return maxProposals, maxVetos, nil
}
