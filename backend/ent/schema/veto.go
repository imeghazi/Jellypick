package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Veto is a participant removing one proposal from the candidate list.
//
// The previous schema constrained vetos by (user, party), which silently capped
// every party at a single veto regardless of its configured max_vetos. The
// constraint here is per proposal instead, so the quota is actually usable.
type Veto struct {
	ent.Schema
}

// Fields returns the column set of the vetos table.
func (Veto) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Int("party_id").
			Immutable().
			Comment("Foreign key to the party, denormalized so a veto can never point at another party."),
		field.Int("participant_id").
			Immutable().
			Comment("Foreign key to the participant who cast the veto."),
		field.Int("proposal_id").
			Immutable().
			Comment("Foreign key to the vetoed proposal."),
	}
}

// Edges ties a veto to its party, its author and the proposal it removes.
func (Veto) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("party", Party.Type).
			Ref("vetos").
			Field("party_id").
			Unique().
			Required().
			Immutable(),
		edge.From("participant", PartyParticipant.Type).
			Ref("vetos").
			Field("participant_id").
			Unique().
			Required().
			Immutable(),
		edge.From("proposal", Proposal.Type).
			Ref("vetos").
			Field("proposal_id").
			Unique().
			Required().
			Immutable(),
	}
}

// Indexes prevents vetoing the same proposal twice.
func (Veto) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("participant_id", "proposal_id").
			Unique().
			StorageKey("vetos_unique_participant_proposal"),
	}
}
