package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// PartyParticipant is the single place where a party resolves "who is taking
// part". Every contribution — proposal, vote or veto — hangs off this row, so
// authorization never has to guess whether an actor is a member or a guest.
type PartyParticipant struct {
	ent.Schema
}

// Fields returns the column set of the party_participants table.
func (PartyParticipant) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("role").
			Values(
				string(domain.PartyRoleOwner),
				string(domain.PartyRoleMember),
				string(domain.PartyRoleGuest),
			).
			Default(string(domain.PartyRoleMember)).
			Comment("Role inside this party, independent of the account's global role."),
		field.Time("joined_at").
			Immutable().
			Default(time.Now),
		field.Int("party_id").
			Immutable().
			Comment("Foreign key to the party."),
		field.Int("user_id").
			Optional().
			Comment("Foreign key to the member, set only for a member participant."),
		field.Int("guest_id").
			Optional().
			Comment("Foreign key to the guest identity, set only for a guest participant."),
	}
}

// Edges declares that a participant is either a member or a guest. The
// application layer guarantees exactly one of the two is set.
func (PartyParticipant) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("party", Party.Type).
			Ref("participants").
			Field("party_id").
			Unique().
			Required().
			Immutable(),
		edge.From("user", User.Type).
			Ref("participations").
			Field("user_id").
			Unique().
			Comment("Set when the participant is a member."),
		edge.From("guest", GuestIdentity.Type).
			Ref("participations").
			Field("guest_id").
			Unique().
			Comment("Set when the participant is a guest."),
		edge.To("proposals", Proposal.Type).
			Comment("Movies proposed by this participant."),
		edge.To("votes", Vote.Type).
			Comment("Rankings cast by this participant."),
		edge.To("vetos", Veto.Type).
			Comment("Vetos cast by this participant."),
	}
}

// Indexes enforces that a member or a guest can only hold one participant row
// per party. The nullable columns mean the guest index simply does not apply to
// members, and vice versa.
func (PartyParticipant) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("party_id", "user_id").
			Unique().
			StorageKey("party_participants_unique_member"),
		index.Fields("party_id", "guest_id").
			Unique().
			StorageKey("party_participants_unique_guest"),
	}
}
