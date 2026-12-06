// Package voting holds the two contribution stages of a party, the veto stage
// where participants remove unwanted movies and the ranking stage where they
// order the ones that survive, together with the outcome they produce.
//
// As in the other services, every entry point resolves the caller's place
// inside the party before asking the policy whether the action is allowed, so a
// handler never has to remember to authorize. A party the caller may not see
// answers the same 404 as a party that does not exist.
package voting

import (
	"context"
	"log/slog"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entparticipant "github.com/imeghazi/jellypick/backend/ent/partyparticipant"
	entproposal "github.com/imeghazi/jellypick/backend/ent/proposal"
	entveto "github.com/imeghazi/jellypick/backend/ent/veto"
	entvote "github.com/imeghazi/jellypick/backend/ent/vote"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
	"github.com/imeghazi/jellypick/backend/internal/proposal"
)

// unknownAuthor stands in for a row whose participant no longer resolves to an
// account. The foreign keys make this unreachable in practice, so it only
// guards against a corrupt database.
const unknownAuthor = "Unknown"

// Service reads and writes the veto and vote tables and computes the outcome.
type Service struct {
	// client is the database access layer.
	client *ent.Client
	// logger receives the failures worth reporting that are not the caller's fault.
	logger *slog.Logger
	// proposals resolves the display name behind each participant row.
	proposals *proposal.Service
}

// New builds a voting service over the given database client.
func New(client *ent.Client, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{client: client, logger: logger, proposals: proposal.New(client, logger)}
}

// VetoItem is one veto as shown inside a party.
type VetoItem struct {
	// ID identifies the veto row.
	ID int
	// ProposalID identifies the movie that was vetoed.
	ProposalID int
	// Title is the title of the vetoed movie.
	Title string
	// Author is the display name of who proposed the movie.
	Author string
	// Vetoer is the display name of who vetoed the movie.
	Vetoer string
	// CreatedAt is when the veto was cast.
	CreatedAt time.Time
}

// RankedProposal is one position of a ranking.
type RankedProposal struct {
	// Rank is the position, 1 being the first choice.
	Rank int
	// ProposalID identifies the ranked movie.
	ProposalID int
	// Title is the title of the ranked movie.
	Title string
	// Author is the display name of who proposed the movie.
	Author string
}

// Ballot is one participant's ranking of a party.
type Ballot struct {
	// ParticipantID identifies who cast the ranking.
	ParticipantID int
	// Participant is the display name of the rater.
	Participant string
	// Rankings lists the ranked movies, most preferred first.
	Rankings []RankedProposal
}

// ResultItem is one row of the outcome of a party.
type ResultItem struct {
	// ProposalID identifies the movie.
	ProposalID int
	// Title is the title of the movie.
	Title string
	// Author is the display name of who proposed the movie.
	Author string
	// Score is the Borda score accumulated from every ballot.
	Score int
	// Rank is the position among the ranked movies, starting at 1, and zero for
	// a vetoed movie.
	Rank int
	// Vetoed reports whether the movie was removed during the veto stage.
	Vetoed bool
}

// CastVeto removes one of the party's movies during the veto stage.
//
// It refuses an anonymous caller with 401, a party the caller may not reach and
// a movie that is not part of the party with 404, a caller who is not a
// participant or a party outside the veto stage with the codes the policy
// defines, a second veto on the same movie with 409 already_vetoed, and a
// caller who already used their veto quota with 409 veto_quota_reached.
func (s *Service) CastVeto(ctx context.Context, principal authn.Principal, partyID, proposalID int) (*VetoItem, *apierr.Error) {
	_, participant, actor, apiErr := s.reachable(ctx, principal, partyID)
	if apiErr != nil {
		return nil, apiErr
	}
	if participant == nil {
		// An administrator who does not take part has no participant row, and the
		// policy refuses them.
		if refusal := domain.Authorize(actor, domain.ActionCastVeto, domain.Context{}); refusal != nil {
			return nil, refusal
		}
		return nil, apierr.Forbidden("not_a_participant", "only a participant can veto a movie")
	}

	// The status, the quota and the insert share one write transaction, which
	// takes the lock up front, so concurrent vetoes cannot exceed the quota.
	tx, txErr := s.client.Tx(ctx)
	if txErr != nil {
		s.logger.Error("opening the veto transaction failed", "party_id", partyID, "error", txErr.Error())
		return nil, apierr.Internal("the veto could not be saved")
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()

	target, loadErr := client.Party.Get(ctx, partyID)
	if loadErr != nil {
		s.logger.Error("reloading the party failed", "party_id", partyID, "error", loadErr.Error())
		return nil, apierr.Internal("the veto could not be saved")
	}

	used, countErr := client.Veto.Query().
		Where(entveto.ParticipantIDEQ(participant.ID)).
		Count(ctx)
	if countErr != nil {
		s.logger.Error("counting the vetoes failed",
			"participant_id", participant.ID, "error", countErr.Error())
		return nil, apierr.Internal("the veto quota could not be checked")
	}

	policyCtx := domain.Context{
		Party: domain.PartyView{
			Status:       domain.PartyStatus(target.Status),
			MaxProposals: target.MaxProposals,
			MaxVetos:     target.MaxVetos,
		},
		Quota: domain.QuotaUsage{Vetos: used},
	}
	if refusal := domain.Authorize(actor, domain.ActionCastVeto, policyCtx); refusal != nil {
		return nil, refusal
	}

	row, getErr := client.Proposal.Get(ctx, proposalID)
	if getErr != nil || row.PartyID != partyID {
		if getErr == nil {
			s.logger.Warn("a veto targeted a movie of another party",
				"party_id", partyID, "proposal_id", proposalID, "owner_party_id", row.PartyID)
		}
		return nil, apierr.NotFound("proposal_not_found", "no such movie in this party")
	}

	duplicate, duplicateErr := client.Veto.Query().
		Where(
			entveto.ParticipantIDEQ(participant.ID),
			entveto.ProposalIDEQ(proposalID),
		).
		Only(ctx)
	if duplicateErr == nil && duplicate != nil {
		return nil, apierr.Conflict("already_vetoed", "you have already vetoed this movie")
	}
	if duplicateErr != nil && !ent.IsNotFound(duplicateErr) {
		s.logger.Error("looking up an existing veto failed",
			"party_id", partyID, "proposal_id", proposalID, "error", duplicateErr.Error())
		return nil, apierr.Internal("the existing veto could not be checked")
	}

	created, saveErr := client.Veto.Create().
		SetPartyID(partyID).
		SetParticipantID(participant.ID).
		SetProposalID(proposalID).
		SetCreatedAt(time.Now()).
		Save(ctx)
	if saveErr != nil {
		s.logger.Error("saving the veto failed",
			"party_id", partyID, "proposal_id", proposalID, "error", saveErr.Error())
		return nil, apierr.Internal("the veto could not be saved")
	}
	if commitErr := tx.Commit(); commitErr != nil {
		s.logger.Error("committing the veto failed", "party_id", partyID, "error", commitErr.Error())
		return nil, apierr.Internal("the veto could not be saved")
	}

	names, nameErr := s.proposals.Authors(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	return &VetoItem{
		ID:         created.ID,
		ProposalID: proposalID,
		Title:      row.Title,
		Author:     names[row.AuthorID],
		Vetoer:     names[participant.ID],
		CreatedAt:  created.CreatedAt,
	}, nil
}

// ListVetoes returns every veto cast in a party, oldest first.
//
// It refuses an anonymous caller with 401 and a party the caller may not reach
// with 404.
func (s *Service) ListVetoes(ctx context.Context, principal authn.Principal, partyID int) ([]VetoItem, *apierr.Error) {
	_, _, _, apiErr := s.reachable(ctx, principal, partyID)
	if apiErr != nil {
		return nil, apiErr
	}

	rows, listErr := s.client.Veto.Query().
		Where(entveto.PartyIDEQ(partyID)).
		Order(ent.Asc(entveto.FieldID)).
		All(ctx)
	if listErr != nil {
		s.logger.Error("loading the vetoes failed", "party_id", partyID, "error", listErr.Error())
		return nil, apierr.Internal("the vetoes could not be loaded")
	}
	if len(rows) == 0 {
		return []VetoItem{}, nil
	}

	proposals, movieErr := s.movies(ctx, partyID)
	if movieErr != nil {
		return nil, movieErr
	}
	names, nameErr := s.proposals.Authors(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	items := make([]VetoItem, 0, len(rows))
	for _, row := range rows {
		movie, ok := proposals[row.ProposalID]
		if !ok {
			s.logger.Warn("a veto pointed at a movie that is gone",
				"party_id", partyID, "proposal_id", row.ProposalID)
			continue
		}
		items = append(items, VetoItem{
			ID:         row.ID,
			ProposalID: row.ProposalID,
			Title:      movie.Title,
			Author:     names[movie.AuthorID],
			Vetoer:     names[row.ParticipantID],
			CreatedAt:  row.CreatedAt,
		})
	}
	return items, nil
}

// CastBallot replaces the caller's ranking of a party as a whole.
//
// The rankings list holds provider-independent proposal identifiers in
// preference order, so a participant may rank any subset of the movies that
// survived the veto stage. It refuses an anonymous caller with 401, a party the
// caller may not reach with 404, a party outside the voting stage with 409
// party_not_voting, an empty ranking with 400 ranking_required, a repeated
// movie with 400 duplicate_ranking, a movie that is not part of the party with
// 400 unknown_proposal and a vetoed movie with 400 proposal_vetoed.
//
// The replacement happens in one transaction: the previous ranking is deleted
// and the new one written, so a failure never leaves a half-written ballot.
func (s *Service) CastBallot(ctx context.Context, principal authn.Principal, partyID int, rankings []int) ([]RankedProposal, *apierr.Error) {
	target, participant, actor, apiErr := s.reachable(ctx, principal, partyID)
	if apiErr != nil {
		return nil, apiErr
	}

	policyCtx := domain.Context{
		Party: domain.PartyView{
			Status:       domain.PartyStatus(target.Status),
			MaxProposals: target.MaxProposals,
			MaxVetos:     target.MaxVetos,
		},
	}
	if refusal := domain.Authorize(actor, domain.ActionCastVote, policyCtx); refusal != nil {
		return nil, refusal
	}

	if len(rankings) == 0 {
		return nil, apierr.BadRequest("ranking_required",
			"a ranking needs at least one movie")
	}

	movies, movieErr := s.movies(ctx, partyID)
	if movieErr != nil {
		return nil, movieErr
	}
	vetoed, vetoErr := s.vetoedSet(ctx, partyID)
	if vetoErr != nil {
		return nil, vetoErr
	}

	seen := make(map[int]bool, len(rankings))
	for _, id := range rankings {
		if seen[id] {
			return nil, apierr.BadRequest("duplicate_ranking",
				"a movie can only be ranked once")
		}
		seen[id] = true

		if _, ok := movies[id]; !ok {
			return nil, apierr.BadRequest("unknown_proposal",
				"the ranking refers to a movie that is not part of this party")
		}
		if vetoed[id] {
			return nil, apierr.BadRequest("proposal_vetoed",
				"a movie removed during the veto stage cannot be ranked")
		}
	}

	names, nameErr := s.proposals.Authors(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	if err := s.replaceBallot(ctx, partyID, participant.ID, rankings); err != nil {
		return nil, err
	}

	ranked := make([]RankedProposal, 0, len(rankings))
	for position, id := range rankings {
		movie := movies[id]
		ranked = append(ranked, RankedProposal{
			Rank:       position + 1,
			ProposalID: id,
			Title:      movie.Title,
			Author:     names[movie.AuthorID],
		})
	}
	return ranked, nil
}

// MyBallot returns the caller's own ranking of a party, most preferred first.
// It returns an empty slice when the caller has not ranked yet.
func (s *Service) MyBallot(ctx context.Context, principal authn.Principal, partyID int) ([]RankedProposal, *apierr.Error) {
	_, participant, _, apiErr := s.reachable(ctx, principal, partyID)
	if apiErr != nil {
		return nil, apiErr
	}

	rows, listErr := s.client.Vote.Query().
		Where(
			entvote.ParticipantIDEQ(participant.ID),
			entvote.PartyIDEQ(partyID),
		).
		Order(ent.Asc(entvote.FieldRank)).
		All(ctx)
	if listErr != nil {
		s.logger.Error("loading the ballot failed",
			"party_id", partyID, "error", listErr.Error())
		return nil, apierr.Internal("the ballot could not be loaded")
	}
	if len(rows) == 0 {
		return []RankedProposal{}, nil
	}

	movies, movieErr := s.movies(ctx, partyID)
	if movieErr != nil {
		return nil, movieErr
	}
	names, nameErr := s.proposals.Authors(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	ranked := make([]RankedProposal, 0, len(rows))
	for _, row := range rows {
		movie, ok := movies[row.ProposalID]
		if !ok {
			s.logger.Warn("a ballot ranked a movie that is gone",
				"party_id", partyID, "proposal_id", row.ProposalID)
			continue
		}
		ranked = append(ranked, RankedProposal{
			Rank:       row.Rank,
			ProposalID: row.ProposalID,
			Title:      movie.Title,
			Author:     names[movie.AuthorID],
		})
	}
	return ranked, nil
}

// Ballots returns every ranking cast in a party, ordered by participant, for
// the closed party whose result is being reviewed.
func (s *Service) Ballots(ctx context.Context, principal authn.Principal, partyID int) ([]Ballot, *apierr.Error) {
	target, _, _, apiErr := s.reachable(ctx, principal, partyID)
	if apiErr != nil {
		return nil, apiErr
	}
	if refusal := requireClosed(target); refusal != nil {
		return nil, refusal
	}

	rows, listErr := s.client.Vote.Query().
		Where(entvote.PartyIDEQ(partyID)).
		Order(ent.Asc(entvote.FieldParticipantID), ent.Asc(entvote.FieldRank)).
		All(ctx)
	if listErr != nil {
		s.logger.Error("loading the ballots failed", "party_id", partyID, "error", listErr.Error())
		return nil, apierr.Internal("the ballots could not be loaded")
	}

	movies, movieErr := s.movies(ctx, partyID)
	if movieErr != nil {
		return nil, movieErr
	}
	names, nameErr := s.proposals.Authors(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	byParticipant := make(map[int]*Ballot)
	order := make([]int, 0, len(rows))
	for _, row := range rows {
		ballot, ok := byParticipant[row.ParticipantID]
		if !ok {
			ballot = &Ballot{
				ParticipantID: row.ParticipantID,
				Participant:   names[row.ParticipantID],
			}
			byParticipant[row.ParticipantID] = ballot
			order = append(order, row.ParticipantID)
		}

		movie, found := movies[row.ProposalID]
		if !found {
			s.logger.Warn("a ballot ranked a movie that is gone",
				"party_id", partyID, "proposal_id", row.ProposalID)
			continue
		}
		ballot.Rankings = append(ballot.Rankings, RankedProposal{
			Rank:       row.Rank,
			ProposalID: row.ProposalID,
			Title:      movie.Title,
			Author:     names[movie.AuthorID],
		})
	}

	ballots := make([]Ballot, 0, len(order))
	for _, id := range order {
		ballots = append(ballots, *byParticipant[id])
	}
	return ballots, nil
}

// Results computes the outcome of a party with the Borda count and returns it
// best first, the vetoed movies last.
func (s *Service) Results(ctx context.Context, principal authn.Principal, partyID int) ([]ResultItem, *apierr.Error) {
	target, _, actor, apiErr := s.reachable(ctx, principal, partyID)
	if apiErr != nil {
		return nil, apiErr
	}
	if refusal := domain.Authorize(actor, domain.ActionViewResults, domain.Context{
		Party: domain.PartyView{Status: domain.PartyStatus(target.Status)},
	}); refusal != nil {
		return nil, refusal
	}
	if refusal := requireClosed(target); refusal != nil {
		return nil, refusal
	}

	proposals, movieErr := s.movies(ctx, partyID)
	if movieErr != nil {
		return nil, movieErr
	}
	vetoed, vetoErr := s.vetoedSet(ctx, partyID)
	if vetoErr != nil {
		return nil, vetoErr
	}

	scorable := make([]domain.ScorableProposal, 0, len(proposals))
	for _, movie := range proposals {
		scorable = append(scorable, domain.ScorableProposal{
			ID:     movie.ID,
			Vetoed: vetoed[movie.ID],
		})
	}

	rows, listErr := s.client.Vote.Query().
		Where(entvote.PartyIDEQ(partyID)).
		Order(ent.Asc(entvote.FieldParticipantID), ent.Asc(entvote.FieldRank)).
		All(ctx)
	if listErr != nil {
		s.logger.Error("loading the ballots failed", "party_id", partyID, "error", listErr.Error())
		return nil, apierr.Internal("the outcome could not be computed")
	}

	ballots := groupBallots(rows)
	outcome := domain.Tally(scorable, ballots)

	names, nameErr := s.proposals.Authors(ctx, partyID)
	if nameErr != nil {
		return nil, nameErr
	}

	items := make([]ResultItem, 0, len(outcome))
	for _, result := range outcome {
		movie, ok := proposals[result.ProposalID]
		if !ok {
			continue
		}
		items = append(items, ResultItem{
			ProposalID: result.ProposalID,
			Title:      movie.Title,
			Author:     names[movie.AuthorID],
			Score:      result.Score,
			Rank:       result.Rank,
			Vetoed:     result.Vetoed,
		})
	}
	return items, nil
}

// replaceBallot deletes the participant's previous ranking and writes the new
// one, so the ballot is never half written.
func (s *Service) replaceBallot(ctx context.Context, partyID, participantID int, rankings []int) *apierr.Error {
	tx, err := s.client.Tx(ctx)
	if err != nil {
		s.logger.Error("opening the ballot transaction failed",
			"party_id", partyID, "error", err.Error())
		return apierr.Internal("the ballot could not be saved")
	}
	defer tx.Rollback()

	if _, err := tx.Vote.Delete().
		Where(
			entvote.ParticipantIDEQ(participantID),
			entvote.PartyIDEQ(partyID),
		).
		Exec(ctx); err != nil {
		s.logger.Error("clearing the previous ballot failed",
			"party_id", partyID, "error", err.Error())
		return apierr.Internal("the ballot could not be saved")
	}

	now := time.Now()
	for position, proposalID := range rankings {
		if err := tx.Vote.Create().
			SetRank(position + 1).
			SetPartyID(partyID).
			SetParticipantID(participantID).
			SetProposalID(proposalID).
			SetCreatedAt(now).
			Exec(ctx); err != nil {
			s.logger.Error("saving the ballot failed",
				"party_id", partyID, "proposal_id", proposalID, "error", err.Error())
			return apierr.Internal("the ballot could not be saved")
		}
	}

	if err := tx.Commit(); err != nil {
		s.logger.Error("committing the ballot failed", "party_id", partyID, "error", err.Error())
		return apierr.Internal("the ballot could not be saved")
	}
	return nil
}

// groupBallots turns the stored ranking rows into the ballots the tally reads,
// relying on the rows arriving ordered by participant then rank.
func groupBallots(rows []*ent.Vote) []domain.Ballot {
	ballots := make([]domain.Ballot, 0)
	for _, row := range rows {
		if len(ballots) == 0 || ballots[len(ballots)-1].ParticipantID != row.ParticipantID {
			ballots = append(ballots, domain.Ballot{ParticipantID: row.ParticipantID})
		}
		last := len(ballots) - 1
		ballots[last].Rankings = append(ballots[last].Rankings, row.ProposalID)
	}
	return ballots
}

// movies maps every proposal of a party to its stored row, keyed by identifier.
func (s *Service) movies(ctx context.Context, partyID int) (map[int]*ent.Proposal, *apierr.Error) {
	rows, err := s.client.Proposal.Query().
		Where(entproposal.PartyIDEQ(partyID)).
		Order(ent.Asc(entproposal.FieldID)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the proposals failed", "party_id", partyID, "error", err.Error())
		return nil, apierr.Internal("the movies could not be loaded")
	}

	movies := make(map[int]*ent.Proposal, len(rows))
	for _, row := range rows {
		movies[row.ID] = row
	}
	return movies, nil
}

// vetoedSet maps the proposals a party vetoed to their presence in the map.
func (s *Service) vetoedSet(ctx context.Context, partyID int) (map[int]bool, *apierr.Error) {
	rows, err := s.client.Veto.Query().
		Where(entveto.PartyIDEQ(partyID)).
		All(ctx)
	if err != nil {
		s.logger.Error("loading the vetoes failed", "party_id", partyID, "error", err.Error())
		return nil, apierr.Internal("the vetoes could not be loaded")
	}

	vetoed := make(map[int]bool, len(rows))
	for _, row := range rows {
		vetoed[row.ProposalID] = true
	}
	return vetoed, nil
}

// requireClosed keeps the ballots and the tally sealed until the party closes.
// Showing them while the vote is open would tell the late voters how to rank
// tactically, and would reveal each participant's choices before everyone has
// had their say.
func requireClosed(target *ent.Party) *apierr.Error {
	if domain.PartyStatus(target.Status) != domain.StatusClosed {
		return apierr.Conflict("party_not_closed",
			"the rankings and the result are revealed once the party is closed")
	}
	return nil
}

// reachable loads a party and resolves the caller's place in it, answering 401
// for an anonymous caller and 404 for a party the caller may not see, which is
// the same answer a party that does not exist gives.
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

// roleFor resolves the caller's participant row and role inside a party.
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
