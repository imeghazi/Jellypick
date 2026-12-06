package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// Party is a movie night: a set of participants, the proposals they submit and
// the votes and vetos they cast.
type Party struct {
	ent.Schema
}

// Fields returns the column set of the parties table.
func (Party) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").
			MaxLen(120),
		field.Int("owner_id").
			Immutable().
			Comment("Foreign key to the member who created the party."),
		field.Enum("status").
			Values(
				string(domain.StatusOpen),
				string(domain.StatusVetoing),
				string(domain.StatusVoting),
				string(domain.StatusClosed),
			).
			Default(string(domain.StatusOpen)).
			Comment("Lifecycle stage driving which actions are allowed."),
		field.Int("max_proposals").
			Default(domain.DefaultMaxProposals).
			Min(1).
			Max(domain.MaxQuota).
			Comment("Number of proposals each participant may submit."),
		field.Int("max_vetos").
			Default(domain.DefaultMaxVetos).
			Min(0).
			Max(domain.MaxQuota).
			Comment("Number of proposals each participant may veto."),
		field.String("invite_token_hash").
			Optional().
			MaxLen(128).
			Unique().
			Comment("SHA-256 of the invite link token; the plaintext only ever appears in the generated URL."),
		field.Bool("invite_enabled").
			Default(true).
			Comment("When false the invite link is rejected, without destroying it."),
		field.Time("invite_rotated_at").
			Optional().
			Comment("When the current invite token was generated."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now),
		field.Time("closed_at").
			Optional().
			Comment("Set once the party reaches the CLOSED status."),
	}
}

// Edges declares the relations owned by a party.
func (Party) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).
			Ref("owned_parties").
			Field("owner_id").
			Unique().
			Required().
			Immutable().
			Comment("Member who created the party and holds its management rights."),
		edge.To("participants", PartyParticipant.Type).
			Comment("Members and guests taking part."),
		edge.To("guests", GuestIdentity.Type).
			Comment("Non-member identities created through the invite link."),
		edge.To("proposals", Proposal.Type).
			Comment("Movies proposed during the OPEN stage."),
		edge.To("votes", Vote.Type).
			Comment("Rankings cast by the participants, denormalized for safe querying."),
		edge.To("vetos", Veto.Type).
			Comment("Vetos cast by the participants, denormalized for safe querying."),
	}
}
