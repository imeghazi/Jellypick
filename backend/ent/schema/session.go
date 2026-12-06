package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Session is a server-side session backing one authenticated cookie. Members
// and guests share the same mechanism, which makes revocation immediate and
// identical for both.
type Session struct {
	ent.Schema
}

// Fields returns the column set of the sessions table.
func (Session) Fields() []ent.Field {
	return []ent.Field{
		field.String("token_hash").
			MaxLen(128).
			Unique().
			Comment("SHA-256 of the opaque cookie value; the plaintext never reaches the database."),
		field.Time("expires_at").
			Comment("Absolute end of the session, extended on activity."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("last_seen_at").
			Default(time.Now).
			UpdateDefault(time.Now),
		field.String("ip").
			Optional().
			MaxLen(64).
			Comment("Client address recorded at creation, for auditing."),
		field.String("user_agent").
			Optional().
			MaxLen(256).
			Comment("Client user agent recorded at creation, for auditing."),
		field.Int("user_id").
			Optional().
			Comment("Foreign key to the member, set only for a member session."),
		field.Int("guest_id").
			Optional().
			Comment("Foreign key to the guest identity, set only for a guest session."),
	}
}

// Edges declares that a session belongs to either a member or a guest. The
// application layer guarantees exactly one of the two is set; the database
// cannot express that constraint portably.
func (Session) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("sessions").
			Field("user_id").
			Unique().
			Comment("Set for a member session."),
		edge.From("guest_identity", GuestIdentity.Type).
			Ref("sessions").
			Field("guest_id").
			Unique().
			Comment("Set for a guest session."),
	}
}
