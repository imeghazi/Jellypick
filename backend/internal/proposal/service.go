// Package proposal holds the operations that submit, list and withdraw the
// movies a party is deciding on.
//
// Like the party service, every entry point resolves the caller's place inside
// the party before asking the policy whether the action is allowed, so no
// handler has to remember to authorize.
package proposal

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entguestidentity "github.com/imeghazi/jellypick/backend/ent/guestidentity"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entproposal "github.com/imeghazi/jellypick/backend/ent/proposal"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	entveto "github.com/imeghazi/jellypick/backend/ent/veto"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// unknownAuthor stands in for a proposal whose participant row no longer
// resolves to an account. The foreign keys make this unreachable in practice,
// so it only guards against a corrupt database.
const unknownAuthor = "Unknown"

// Service reads and writes the proposal table.
type Service struct {
	// client is the database access layer.
	client *ent.Client
	// logger receives the failures worth reporting that are not the caller's fault.
	logger *slog.Logger
}

// New builds a proposal service over the given database client.
func New(client *ent.Client, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{client: client, logger: logger}
}

// ProposeInput carries a movie taken from the metadata provider search.
//
// The title and the poster path are stored exactly as the search reported them,
// so a proposal does not depend on the provider being reachable again later and
// the party keeps its list when the provider is unconfigured.
type ProposeInput struct {
	// TMDBID is the provider identifier of the movie.
	TMDBID int
	// Title is the movie title. It is only used when Resolve is nil.
	Title string
	// PosterPath is the relative poster path, empty when the movie has none.
	// It is only used when Resolve is nil.
	PosterPath string
	// Resolve looks the movie up in the catalogue. When set, the title and the
	// poster come from it rather than from the caller, so a participant cannot
	// store a made-up title or poster path. It is called after the cheap checks
	// and outside the write transaction, so a slow provider never holds the
	// database lock.
	Resolve func(ctx context.Context, tmdbID int) (title, posterPath string, err *apierr.Error)
}

// Item is one proposal as shown inside a party.
type Item struct {
	// Proposal is the stored row.
	Proposal *ent.Proposal
	// Author is the display name of the participant who submitted it.
	Author string
	// Vetos counts the veto votes already cast against it.
	Vetos int
}

// Propose submits a movie to a party the caller takes part in.
//
// The movie is rejected when the party has already moved past the proposal
// stage, when the caller has used up their proposal quota, or when somebody
// else has proposed the same movie first.
func (s *Service) Propose(ctx context.Context, principal authn.Principal, partyID int, input ProposeInput) (Item, *apierr.Error) {
	_, participant, actor, err := s.reachable(ctx, principal, partyID)
	if err != nil {
		return Item{}, err
	}
	if participant == nil {
		// An administrator reaches every party without taking part in it; the
		// policy refuses them, and there is no quota to count.
		if refusal := domain.Authorize(actor, domain.ActionPropose, domain.Context{}); refusal != nil {
			return Item{}, refusal
		}
		return Item{}, apierr.Forbidden("not_a_participant", "only a participant can propose a movie")
	}

	if input.TMDBID < 1 {
		return Item{}, apierr.BadRequest("invalid_tmdb_id",
			"the movie identifier must be a positive number")
	}

	// A first pass answers the common refusals (closed party, quota, duplicate)
	// before the catalogue is asked anything.
	if refusal := s.checkPropose(ctx, s.client, actor, participant, partyID, input.TMDBID); refusal != nil {
		return Item{}, refusal
	}

	if input.Resolve != nil {
		title, posterPath, resolveErr := input.Resolve(ctx, input.TMDBID)
		if resolveErr != nil {
			return Item{}, resolveErr
		}
		input.Title, input.PosterPath = title, posterPath
	}
	title, posterPath, inputErr := normalizeInput(input)
	if inputErr != nil {
		return Item{}, inputErr
	}

	// The checks run again in the same write transaction as the insert.
	// Transactions take the write lock up front, so two concurrent proposals are
	// serialised and cannot both slip under the quota, nor land after the party
	// has advanced.
	tx, txErr := s.client.Tx(ctx)
	if txErr != nil {
		s.logger.Error("opening the proposal transaction failed", "party_id", partyID, "error", txErr.Error())
		return Item{}, apierr.Internal("the movie could not be proposed")
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()

	if refusal := s.checkPropose(ctx, client, actor, participant, partyID, input.TMDBID); refusal != nil {
		return Item{}, refusal
	}

	create := client.Proposal.Create().
		SetTmdbID(input.TMDBID).
		SetTitle(title).
		SetPartyID(partyID).
		SetAuthorID(participant.ID).
		SetCreatedAt(time.Now())
	if posterPath != "" {
		create = create.SetPosterPath(posterPath)
	}

	created, saveErr := create.Save(ctx)
	if saveErr != nil {
		s.logger.Error("creating the proposal failed",
			"party_id", partyID, "tmdb_id", input.TMDBID, "error", saveErr.Error())
		return Item{}, apierr.Internal("the movie could not be proposed")
	}
	if commitErr := tx.Commit(); commitErr != nil {
		s.logger.Error("committing the proposal failed", "party_id", partyID, "error", commitErr.Error())
		return Item{}, apierr.Internal("the movie could not be proposed")
	}

	return Item{Proposal: created, Author: s.authorName(ctx, participant)}, nil
}

// Withdraw removes a movie from a party. The author of the proposal, the party
// owner or an administrator may do so, and only while the party is still open.
func (s *Service) Withdraw(ctx context.Context, principal authn.Principal, partyID, proposalID int) (*ent.Proposal, *apierr.Error) {
	target, participant, actor, err := s.reachable(ctx, principal, partyID)
	if err != nil {
		return nil, err
	}

	targeted, getErr := s.client.Proposal.Get(ctx, proposalID)
	if getErr != nil {
		if ent.IsNotFound(getErr) {
			return nil, apierr.NotFound("proposal_not_found",
				"no proposal carries that identifier")
		}
		s.logger.Error("loading the proposal failed",
			"proposal_id", proposalID, "error", getErr.Error())
		return nil, apierr.Internal("the proposal could not be loaded")
	}
	// A proposal belonging to another party is reported as missing, exactly like
	// one that does not exist, so the identifiers cannot be used to confirm a
	// movie is proposed somewhere else.
	if targeted.PartyID != partyID {
		return nil, apierr.NotFound("proposal_not_found",
			"no proposal carries that identifier")
	}

	policyCtx := domain.Context{
		Party: domain.PartyView{
			Status:       domain.PartyStatus(target.Status),
			MaxProposals: target.MaxProposals,
			MaxVetos:     target.MaxVetos,
		},
		ProposalAuthor: participant != nil && targeted.AuthorID == participant.ID,
	}
	if err := domain.Authorize(actor, domain.ActionWithdrawProposal, policyCtx); err != nil {
		return nil, err
	}

	if err := s.client.Proposal.DeleteOneID(proposalID).Exec(ctx); err != nil {
		s.logger.Error("deleting the proposal failed",
			"proposal_id", proposalID, "error", err.Error())
		return nil, apierr.Internal("the proposal could not be withdrawn")
	}
	return targeted, nil
}

// List returns the movies proposed to a party, oldest first, which is the order
// they were submitted in.
//
// The read rule is the one the policy applies to a party: participation, or the
// administrator tier. It is enforced by reachable, so the policy is not asked
// twice for the same answer.
func (s *Service) List(ctx context.Context, principal authn.Principal, partyID int) ([]Item, *apierr.Error) {
	if _, _, _, err := s.reachable(ctx, principal, partyID); err != nil {
		return nil, err
	}

	proposals, err := s.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(partyID)).
		Order(ent.Asc(entproposal.FieldID)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the proposals failed",
			"party_id", partyID, "error", err.Error())
		return nil, apierr.Internal("the proposals could not be loaded")
	}

	ids := make([]int, 0, len(proposals))
	for _, proposal := range proposals {
		ids = append(ids, proposal.ID)
	}
	vetos, vetoErr := s.vetoCounts(ctx, ids)
	if vetoErr != nil {
		return nil, vetoErr
	}
	names, nameErr := s.authorNames(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	items := make([]Item, 0, len(proposals))
	for _, proposal := range proposals {
		items = append(items, Item{
			Proposal: proposal,
			Author:   names[proposal.AuthorID],
			Vetos:    vetos[proposal.ID],
		})
	}
	return items, nil
}

// checkPropose reloads the party and applies the policy, the quota and the
// duplicate check through the given client, which is either the plain client or
// a transaction.
func (s *Service) checkPropose(ctx context.Context, client *ent.Client, actor domain.Actor,
	participant *ent.PartyParticipant, partyID, tmdbID int) *apierr.Error {
	target, loadErr := client.Party.Get(ctx, partyID)
	if loadErr != nil {
		s.logger.Error("reloading the party failed", "party_id", partyID, "error", loadErr.Error())
		return apierr.Internal("the movie could not be proposed")
	}

	used, countErr := client.Proposal.Query().
		Where(
			entproposal.PartyIDEQ(partyID),
			entproposal.AuthorIDEQ(participant.ID),
		).
		Count(ctx)
	if countErr != nil {
		s.logger.Error("counting the proposals failed",
			"party_id", partyID, "error", countErr.Error())
		return apierr.Internal("the movie could not be proposed")
	}

	policyCtx := domain.Context{
		Party: domain.PartyView{
			Status:       domain.PartyStatus(target.Status),
			MaxProposals: target.MaxProposals,
			MaxVetos:     target.MaxVetos,
		},
		Quota: domain.QuotaUsage{Proposals: used},
	}
	if refusal := domain.Authorize(actor, domain.ActionPropose, policyCtx); refusal != nil {
		return refusal
	}

	return s.rejectDuplicate(ctx, client, partyID, tmdbID)
}

// rejectDuplicate reports the API error for a movie somebody already proposed,
// or nil when the party is still free to take it.
func (s *Service) rejectDuplicate(ctx context.Context, client *ent.Client, partyID, tmdbID int) *apierr.Error {
	found, err := client.Proposal.Query().
		Where(
			entproposal.PartyIDEQ(partyID),
			entproposal.TmdbIDEQ(tmdbID),
		).
		Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		s.logger.Error("looking for an existing proposal failed",
			"party_id", partyID, "tmdb_id", tmdbID, "error", err.Error())
		return apierr.Internal("the movie could not be proposed")
	}
	if err != nil {
		return nil
	}
	return apierr.WithDetails(
		apierr.Conflict("already_proposed", "that movie has already been proposed"),
		map[string]int{"proposal_id": found.ID},
	)
}

// reachable loads a party and resolves the caller's place inside it.
//
// A party the caller has no business reaching is reported as missing, exactly
// like a party that does not exist, so the sequential identifiers cannot be
// probed to discover which parties are real. An administrator passes even
// without taking part, because they may withdraw a proposal they did not write.
func (s *Service) reachable(ctx context.Context, principal authn.Principal, partyID int) (*ent.Party, *ent.PartyParticipant, domain.Actor, *apierr.Error) {
	if principal.IsAnonymous() {
		return nil, nil, domain.Actor{}, apierr.Unauthorized("authentication_required",
			"you must be signed in to perform this action")
	}

	target, err := s.client.Party.Get(ctx, partyID)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil, domain.Actor{}, apierr.NotFound("party_not_found",
				"no party carries that identifier")
		}
		s.logger.Error("loading the party failed", "party_id", partyID, "error", err.Error())
		return nil, nil, domain.Actor{}, apierr.Internal("the party could not be loaded")
	}

	participant, role, roleErr := s.roleFor(ctx, partyID, principal)
	if roleErr != nil {
		return nil, nil, domain.Actor{}, roleErr
	}

	actor := principal.Actor(role)
	if !actor.IsParticipant() && !actor.IsAdmin() {
		return nil, nil, domain.Actor{}, apierr.NotFound("party_not_found",
			"no party carries that identifier")
	}
	return target, participant, actor, nil
}

// roleFor resolves the caller's participant row inside a party, returning a nil
// row and PartyRoleNone when they do not take part in it. It reports an error
// only when the lookup itself failed.
func (s *Service) roleFor(ctx context.Context, partyID int, principal authn.Principal) (*ent.PartyParticipant, domain.PartyRole, *apierr.Error) {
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
		s.logger.Error("resolving the participant failed",
			"party_id", partyID, "error", err.Error())
		return nil, domain.PartyRoleNone, apierr.Internal("the party membership could not be resolved")
	}
	if err != nil {
		return nil, domain.PartyRoleNone, nil
	}
	return row, domain.PartyRole(row.Role), nil
}

// vetoCounts maps every proposal to the number of veto votes cast against it,
// in one query rather than one per proposal.
func (s *Service) vetoCounts(ctx context.Context, proposalIDs []int) (map[int]int, *apierr.Error) {
	counts := make(map[int]int, len(proposalIDs))
	if len(proposalIDs) == 0 {
		return counts, nil
	}

	rows, err := s.client.Veto.Query().
		Where(entveto.ProposalIDIn(proposalIDs...)).
		All(ctx)
	if err != nil {
		s.logger.Error("counting the vetos failed", "error", err.Error())
		return nil, apierr.Internal("the proposals could not be loaded")
	}
	for _, row := range rows {
		counts[row.ProposalID]++
	}
	return counts, nil
}

// Authors maps every participant row of a party to its display name. It is
// exported so the outcome of a party can name the person behind each movie
// without resolving one author at a time.
func (s *Service) Authors(ctx context.Context, partyID int) (map[int]string, *apierr.Error) {
	return s.authorNames(ctx, partyID)
}

// authorNames maps every participant row of a party to its display name, in one
// pass per account kind rather than one query per author.
func (s *Service) authorNames(ctx context.Context, partyID int) (map[int]string, *apierr.Error) {
	rows, err := s.client.PartyParticipant.Query().
		Where(entparticipant.PartyIDEQ(partyID)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the participants failed",
			"party_id", partyID, "error", err.Error())
		return nil, apierr.Internal("the proposals could not be loaded")
	}

	memberIDs := make([]int, 0, len(rows))
	guestIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		if row.UserID > 0 {
			memberIDs = append(memberIDs, row.UserID)
		}
		if row.GuestID > 0 {
			guestIDs = append(guestIDs, row.GuestID)
		}
	}

	members, memberErr := s.memberNames(ctx, memberIDs)
	if memberErr != nil {
		s.logger.Error("loading the member accounts failed", "error", memberErr.Error())
		return nil, apierr.Internal("the proposals could not be loaded")
	}
	guests, guestErr := s.guestNames(ctx, guestIDs)
	if guestErr != nil {
		s.logger.Error("loading the guest identities failed", "error", guestErr.Error())
		return nil, apierr.Internal("the proposals could not be loaded")
	}

	names := make(map[int]string, len(rows))
	for _, row := range rows {
		if row.UserID > 0 {
			if name, ok := members[row.UserID]; ok {
				names[row.ID] = name
				continue
			}
		}
		if row.GuestID > 0 {
			if name, ok := guests[row.GuestID]; ok {
				names[row.ID] = name
				continue
			}
		}
		names[row.ID] = unknownAuthor
	}
	return names, nil
}

// memberNames resolves the display names of the given member accounts.
func (s *Service) memberNames(ctx context.Context, ids []int) (map[int]string, error) {
	names := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}

	rows, err := s.client.User.Query().
		Where(entuser.IDIn(ids...)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading the member accounts: %w", err)
	}
	for _, row := range rows {
		names[row.ID] = row.DisplayName
	}
	return names, nil
}

// guestNames resolves the display names of the given guest identities.
func (s *Service) guestNames(ctx context.Context, ids []int) (map[int]string, error) {
	names := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}

	rows, err := s.client.GuestIdentity.Query().
		Where(entguestidentity.IDIn(ids...)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading the guest identities: %w", err)
	}
	for _, row := range rows {
		names[row.ID] = row.DisplayName
	}
	return names, nil
}

// authorName resolves the display name of a single participant row, used where
// only one author is needed.
func (s *Service) authorName(ctx context.Context, participant *ent.PartyParticipant) string {
	if participant == nil {
		return unknownAuthor
	}

	if participant.UserID > 0 {
		row, err := s.client.User.Get(ctx, participant.UserID)
		if err != nil {
			s.logger.Error("loading the author failed",
				"user_id", participant.UserID, "error", err.Error())
			return unknownAuthor
		}
		return row.DisplayName
	}

	if participant.GuestID > 0 {
		row, err := s.client.GuestIdentity.Get(ctx, participant.GuestID)
		if err != nil {
			s.logger.Error("loading the author failed",
				"guest_id", participant.GuestID, "error", err.Error())
			return unknownAuthor
		}
		return row.DisplayName
	}
	return unknownAuthor
}

// normalizeInput trims the submitted movie and checks the bounds of every field
// the provider search produced.
func normalizeInput(input ProposeInput) (string, string, *apierr.Error) {
	if input.TMDBID < 1 {
		return "", "", apierr.BadRequest("invalid_tmdb_id",
			"the movie identifier must be a positive number")
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return "", "", apierr.BadRequest("invalid_title",
			"the movie title must not be empty")
	}
	if len(title) > domain.MaxTitleLength {
		return "", "", apierr.BadRequest("invalid_title", fmt.Sprintf(
			"the movie title must be at most %d characters", domain.MaxTitleLength))
	}

	posterPath := strings.TrimSpace(input.PosterPath)
	if len(posterPath) > domain.MaxPosterPathLength {
		return "", "", apierr.BadRequest("invalid_poster_path", fmt.Sprintf(
			"the poster path must be at most %d characters", domain.MaxPosterPathLength))
	}
	return title, posterPath, nil
}
