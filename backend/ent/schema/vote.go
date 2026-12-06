package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Vote is one ranked position in a participant's ranking. A ranking is replaced
// as a whole, so rank is unique per participant within a party.
type Vote struct {
	ent.Schema
}

// Fields returns the column set of the votes table.
func (Vote) Fields() []ent.Field {
	return []ent.Field{
		field.Int("rank").
			Positive().
			Comment("1 is the first choice, 2 the second, and so on."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Int("party_id").
			Immutable().
			Comment("Foreign key to the party, denormalized so a vote can never point at another party."),
		field.Int("participant_id").
			Immutable().
			Comment("Foreign key to the participant who cast the ranking position."),
		field.Int("proposal_id").
			Immutable().
			Comment("Foreign key to the ranked proposal."),
	}
}

// Edges ties a vote to its party, its author and the proposal it ranks. The
// party edge is denormalized on purpose so a vote can never silently refer to a
// proposal belonging to another party.
func (Vote) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("party", Party.Type).
			Ref("votes").
			Field("party_id").
			Unique().
			Required().
			Immutable(),
		edge.From("participant", PartyParticipant.Type).
			Ref("votes").
			Field("participant_id").
			Unique().
			Required().
			Immutable(),
		edge.From("proposal", Proposal.Type).
			Ref("votes").
			Field("proposal_id").
			Unique().
			Required().
			Immutable(),
	}
}

// Indexes enforces one ranking position per proposal and per rank.
func (Vote) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("participant_id", "proposal_id").
			Unique().
			StorageKey("votes_unique_participant_proposal"),
		index.Fields("participant_id", "rank").
			Unique().
			StorageKey("votes_unique_participant_rank"),
	}
}
