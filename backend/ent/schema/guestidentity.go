package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// GuestIdentity is the server-side identity of a non-member taking part in one
// party. It is scoped to a single party on purpose: a guest of one party is not
// the same principal as a guest of another.
type GuestIdentity struct {
	ent.Schema
}

// Fields returns the column set of the guest_identities table.
func (GuestIdentity) Fields() []ent.Field {
	return []ent.Field{
		field.String("display_name").
			MaxLen(120).
			Comment("Name the guest chose when joining."),
		field.String("recovery_code_hash").
			MaxLen(128).
			Unique().
			Comment("SHA-256 of the recovery code, shown once and used to restore the identity on another device."),
		field.Int("party_id").
			Comment("Foreign key to the party this guest identity belongs to."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("last_seen_at").
			Default(time.Now).
			UpdateDefault(time.Now),
	}
}

// Edges links a guest to its party, its devices and its contributions.
func (GuestIdentity) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("party", Party.Type).
			Ref("guests").
			Field("party_id").
			Unique().
			Required(),
		edge.To("devices", GuestDevice.Type).
			Comment("Every browser or device that holds this identity."),
		edge.To("sessions", Session.Type).
			Comment("Sessions currently authenticated as this guest."),
		edge.To("participations", PartyParticipant.Type).
			Comment("The participant row representing this guest inside the party."),
	}
}
