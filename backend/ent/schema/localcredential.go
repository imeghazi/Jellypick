package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// LocalCredential stores the password of a break-glass account. It exists only
// so the instance stays reachable when the identity provider is unavailable.
type LocalCredential struct {
	ent.Schema
}

// Fields returns the column set of the local_credentials table.
func (LocalCredential) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").
			MaxLen(120).
			Unique().
			Comment("Login name for the break-glass form."),
		field.String("password_hash").
			MaxLen(255).
			Comment("Argon2id encoded hash, never the plaintext password."),
		field.Bool("enabled").
			Default(true).
			Comment("Allows disabling an account without deleting its user row."),
		field.Int("user_id").
			Immutable().
			Comment("Foreign key to the member owning this credential."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now),
	}
}

// Edges binds the credential to exactly one member.
func (LocalCredential) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("local_credential").
			Field("user_id").
			Unique().
			Required().
			Immutable(),
	}
}
