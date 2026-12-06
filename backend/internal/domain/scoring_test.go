package domain

import (
	"testing"
)

// TestTallyBordaCount checks the Borda weighting: with N eligible proposals the
// first choice earns N points, the second N-1, and so on. A partial ballot only
// earns points for the proposals it mentions.
func TestTallyBordaCount(t *testing.T) {
	proposals := []ScorableProposal{
		{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4},
	}
	ballots := []Ballot{
		// Complete ballot: 4, 3, 2, 1 points.
		{ParticipantID: 10, Rankings: []int{1, 2, 3, 4}},
		// Partial ballot: only the first three are ranked.
		{ParticipantID: 11, Rankings: []int{1, 2, 3}},
	}

	results := Tally(proposals, ballots)

	want := []Result{
		{ProposalID: 1, Score: 8, Rank: 1},
		{ProposalID: 2, Score: 6, Rank: 2},
		{ProposalID: 3, Score: 4, Rank: 3},
		{ProposalID: 4, Score: 1, Rank: 4},
	}
	assertResults(t, results, want)
}

// TestTallyExcludesVetoed checks that a vetoed proposal takes no part in the
// count and is reported after the ranked ones with a zero score.
func TestTallyExcludesVetoed(t *testing.T) {
	proposals := []ScorableProposal{
		{ID: 1}, {ID: 2, Vetoed: true}, {ID: 3},
	}
	ballots := []Ballot{
		{ParticipantID: 10, Rankings: []int{1, 3}},
	}

	results := Tally(proposals, ballots)

	want := []Result{
		{ProposalID: 1, Score: 2, Rank: 1},
		{ProposalID: 3, Score: 1, Rank: 2},
		{ProposalID: 2, Score: 0, Rank: 0, Vetoed: true},
	}
	assertResults(t, results, want)
}

// TestTallyBreaksTiesByID checks that equal scores produce a stable order, since
// the outcome is stored and read back.
func TestTallyBreaksTiesByID(t *testing.T) {
	proposals := []ScorableProposal{{ID: 30}, {ID: 10}, {ID: 20}}
	ballots := []Ballot{
		{ParticipantID: 10, Rankings: []int{10, 20, 30}},
		{ParticipantID: 11, Rankings: []int{30, 20, 10}},
	}

	results := Tally(proposals, ballots)

	// Two ballots over three proposals award 3+2+1 to everyone, so all tie.
	for _, result := range results {
		if result.Score != 4 {
			t.Fatalf("proposal %d scored %d, want the tied value 4", result.ProposalID, result.Score)
		}
	}

	want := []Result{
		{ProposalID: 10, Score: 4, Rank: 1},
		{ProposalID: 20, Score: 4, Rank: 2},
		{ProposalID: 30, Score: 4, Rank: 3},
	}
	assertResults(t, results, want)
}

// TestTallyWithoutVotes checks that a party whose participants never voted still
// reports every proposal, ordered by identifier.
func TestTallyWithoutVotes(t *testing.T) {
	proposals := []ScorableProposal{{ID: 2}, {ID: 1}}

	results := Tally(proposals, nil)

	want := []Result{
		{ProposalID: 1, Score: 0, Rank: 1},
		{ProposalID: 2, Score: 0, Rank: 2},
	}
	assertResults(t, results, want)
}

// TestTallyEmpty checks the degenerate inputs.
func TestTallyEmpty(t *testing.T) {
	if results := Tally(nil, nil); len(results) != 0 {
		t.Errorf("Tally(nil, nil) returned %d results, want 0", len(results))
	}

	results := Tally([]ScorableProposal{{ID: 1, Vetoed: true}}, nil)
	want := []Result{{ProposalID: 1, Score: 0, Rank: 0, Vetoed: true}}
	assertResults(t, results, want)
}

// TestTallyIgnoresDuplicateRankings checks that a proposal mentioned twice in one
// ballot only earns points for its first position.
func TestTallyIgnoresDuplicateRankings(t *testing.T) {
	proposals := []ScorableProposal{{ID: 1}, {ID: 2}}
	ballots := []Ballot{
		{ParticipantID: 10, Rankings: []int{1, 1, 2}},
	}

	results := Tally(proposals, ballots)

	want := []Result{
		{ProposalID: 1, Score: 2, Rank: 1},
		{ProposalID: 2, Score: 1, Rank: 2},
	}
	assertResults(t, results, want)
}

// TestTallyIgnoresIneligibleRankings checks that a ballot mentioning a vetoed
// proposal does not crash and does not score it.
func TestTallyIgnoresIneligibleRankings(t *testing.T) {
	proposals := []ScorableProposal{{ID: 1}, {ID: 2, Vetoed: true}, {ID: 3}}
	ballots := []Ballot{
		{ParticipantID: 10, Rankings: []int{2, 1, 3}},
	}

	results := Tally(proposals, ballots)

	for _, result := range results {
		if result.ProposalID == 2 && result.Score != 0 {
			t.Errorf("the vetoed proposal scored %d, want 0", result.Score)
		}
	}
	if len(results) != 3 {
		t.Fatalf("Tally returned %d results, want 3", len(results))
	}
}

// assertResults compares the outcome against the expected rows, checking the
// order, the scores and the rank positions.
func assertResults(t *testing.T, got, want []Result) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("Tally returned %d results, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("result %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
