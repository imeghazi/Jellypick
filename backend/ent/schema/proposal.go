package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Proposal is a movie submitted by one participant during the OPEN stage.
type Proposal struct {
	ent.Schema
}

// Fields returns the column set of the proposals table.
func (Proposal) Fields() []ent.Field {
	return []ent.Field{
		field.Int("tmdb_id").
			Positive().
			Comment("Identifier of the movie in The Movie Database."),
		field.String("title").
			MaxLen(300).
			Comment("Title captured at proposal time, so the party survives a TMDB outage."),
		field.String("poster_path").
			Optional().
			MaxLen(300).
			Comment("Relative poster path served through the TMDB image base URL."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Int("party_id").
			Immutable().
			Comment("Foreign key to the party the movie was proposed for."),
		field.Int("author_id").
			Immutable().
			Comment("Foreign key to the participant who proposed it."),
	}
}

// Edges attributes the proposal to its party and its author.
func (Proposal) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("party", Party.Type).
			Ref("proposals").
			Field("party_id").
			Unique().
			Required().
			Immutable(),
		edge.From("author", PartyParticipant.Type).
			Ref("proposals").
			Field("author_id").
			Unique().
			Required().
			Immutable(),
		edge.To("votes", Vote.Type).
			Comment("Rankings referring to this proposal."),
		edge.To("vetos", Veto.Type).
			Comment("Vetos referring to this proposal."),
	}
}

// Indexes prevents the same movie being proposed twice in one party.
func (Proposal) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("party_id", "tmdb_id").
			Unique().
			StorageKey("proposals_unique_party_tmdb"),
	}
}
