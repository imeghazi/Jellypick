package domain

import "sort"

// ScorableProposal is a proposal taking part in the outcome of a party.
type ScorableProposal struct {
	// ID identifies the proposal.
	ID int
	// Vetoed excludes the proposal from the ranking and gives it no score.
	Vetoed bool
}

// Ballot is one participant's ranking of the eligible proposals.
type Ballot struct {
	// ParticipantID identifies who cast the ballot.
	ParticipantID int
	// Rankings lists proposal identifiers in preference order: the first entry
	// is the most preferred proposal and holds rank 1.
	Rankings []int
}

// Result is one row of the outcome of a party.
type Result struct {
	// ProposalID identifies the movie.
	ProposalID int
	// Score is the Borda score accumulated from every ballot.
	Score int
	// Rank is the position among the ranked proposals, starting at 1. It is zero
	// for a vetoed proposal, which takes no part in the ordering.
	Rank int
	// Vetoed reports whether the proposal was removed during the veto stage.
	Vetoed bool
}

// Tally computes the outcome of a party using a Borda count.
//
// With N eligible proposals, a ballot gives N points to its first choice, N-1
// to its second, and so on down to 1. Positions are counted over the eligible
// proposals only, so a ballot that mentions a vetoed or repeated identifier
// still scores the remaining choices as the participant intended. Ballots may be
// partial: a proposal that no ballot mentions simply scores zero. Proposals
// vetoed during the veto stage are excluded from the count and reported
// separately with a score of zero.
//
// Ties are broken by proposal identifier so the outcome is stable across runs,
// which matters because the result is stored and re-read.
func Tally(proposals []ScorableProposal, ballots []Ballot) []Result {
	eligible := make(map[int]bool, len(proposals))
	vetoed := make(map[int]bool, len(proposals))

	for _, proposal := range proposals {
		if proposal.Vetoed {
			vetoed[proposal.ID] = true
			continue
		}
		eligible[proposal.ID] = true
	}

	size := len(eligible)
	scores := make(map[int]int, size)

	for _, ballot := range ballots {
		seen := make(map[int]bool, len(ballot.Rankings))
		position := 0
		for _, id := range ballot.Rankings {
			if !eligible[id] || seen[id] {
				continue
			}
			seen[id] = true
			scores[id] += size - position
			position++
		}
	}

	results := make([]Result, 0, len(proposals))
	for _, proposal := range proposals {
		if vetoed[proposal.ID] {
			results = append(results, Result{
				ProposalID: proposal.ID,
				Score:      0,
				Rank:       0,
				Vetoed:     true,
			})
			continue
		}
		results = append(results, Result{
			ProposalID: proposal.ID,
			Score:      scores[proposal.ID],
			Vetoed:     false,
		})
	}

	sortResults(results)
	return results
}

// sortResults orders the outcome: ranked proposals first by descending score
// then by identifier, followed by the vetoed proposals by identifier. It also
// assigns the final rank positions.
func sortResults(results []Result) {
	sort.SliceStable(results, func(i, j int) bool {
		left, right := results[i], results[j]

		if left.Vetoed != right.Vetoed {
			return !left.Vetoed
		}
		if left.Vetoed {
			return left.ProposalID < right.ProposalID
		}
		if left.Score != right.Score {
			return left.Score > right.Score
		}
		return left.ProposalID < right.ProposalID
	})

	rank := 0
	for i := range results {
		if results[i].Vetoed {
			continue
		}
		rank++
		results[i].Rank = rank
	}
}
